package kernel

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"syscall"
	"time"

	"go.yaml.in/yaml/v3"
)

type Engine string

const (
	Mihomo  Engine = "mihomo"
	Concord Engine = "concord"
)

type candidate struct {
	mixed                           string
	binary, dir, secret, controller string
	args                            []string
	members                         []string
	endpoints                       map[string]probeEndpoint
	private                         bool
	authenticated                   bool
}
type process struct {
	candidate
	cmd     *exec.Cmd
	done    chan struct{}
	version string
}

func (m *Manager) prepare(ctx context.Context, s State) (candidate, error) {
	var c candidate
	if s.Engine != Mihomo && s.Engine != Concord {
		return c, errors.New("unknown engine")
	}
	p, err := Parse(s.Raw, s.Selected)
	if err != nil {
		return c, err
	}
	// The optional LAN demo is limited to the lab's single HTTP origin.
	if m.OriginPort != 0 {
		p.Rules = []string{fmt.Sprintf("AND,((IP-CIDR,127.0.0.1/32,no-resolve),(DST-PORT,%d)),%s", m.OriginPort, Group), "MATCH,REJECT"}
	}
	return prepareCore(ctx, m.Dir, m.BinDir, s.Engine, m.Control, config{
		Nodes: p.Nodes, Groups: p.Groups, Rules: p.Rules,
		Mode: "rule", Mixed: m.Mixed, AllowLAN: m.LAN, LogLevel: "warning",
	})
}

func prepareCore(ctx context.Context, dir, binDir string, engine Engine, control int, cfg config) (candidate, error) {
	var c candidate
	if engine != Mihomo && engine != Concord {
		return c, errors.New("unknown engine")
	}
	c.members = cfg.Groups[0].Members
	if nodes, ok := cfg.Nodes.([]map[string]any); ok {
		c.endpoints = make(map[string]probeEndpoint, len(nodes))
		for _, n := range nodes {
			name, _ := n["name"].(string)
			c.endpoints[name] = endpointFor(n)
		}
	}
	c.mixed = fmt.Sprintf("127.0.0.1:%d", cfg.Mixed)
	c.authenticated = len(cfg.Authentication) > 0
	c.binary = filepath.Join(binDir, string(engine))
	c.controller = fmt.Sprintf("127.0.0.1:%d", control)
	key := make([]byte, 24)
	if _, err := rand.Read(key); err != nil {
		return c, err
	}
	c.secret = hex.EncodeToString(key)
	var err error
	c.dir, err = os.MkdirTemp(dir, string(engine)+"-")
	if err != nil {
		return c, err
	}
	success := false
	defer func() {
		if !success {
			os.RemoveAll(c.dir)
		}
	}()
	cfg.Control, cfg.Secret = c.controller, c.secret
	b, err := yaml.Marshal(cfg)
	if err != nil {
		return c, err
	}
	path := filepath.Join(c.dir, "profile.yaml")
	if err = os.WriteFile(path, b, 0600); err != nil {
		return c, err
	}
	var check []string
	if engine == Mihomo {
		c.args = []string{"-d", c.dir, "-f", path}
		check = append([]string{"-t"}, c.args...)
	} else {
		c.args = []string{"run", "-d", c.dir, "-c", path}
		check = []string{"-t", "-c", path}
	}
	timeout, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(timeout, c.binary, check...)
	isolate(cmd, c.dir)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return c, fmt.Errorf("%s check: %w (%s%s)", engine, err, out, stderr.String())
	}
	if engine == Concord {
		var report struct {
			Warnings []struct{ Level, Code, Message string }
		}
		if err = json.Unmarshal(out, &report); err != nil {
			return c, fmt.Errorf("Concord validation result: %w (%s)", err, out)
		}
		for _, w := range report.Warnings {
			if w.Level != "info" {
				return c, fmt.Errorf("Concord warning %s: %s", w.Code, w.Message)
			}
		}
	}
	success = true
	return c, nil
}

// Avoid inheriting proxy variables and controller overrides from the host.
func isolate(cmd *exec.Cmd, dir string) {
	cmd.Dir = dir
	cmd.Env = []string{"HOME=" + dir, "LANG=C", "PATH=/usr/local/bin:/usr/bin:/bin", "TMPDIR=" + os.TempDir()}
}

func (c candidate) start(ctx context.Context, choice string) (*process, error) {
	cmd := exec.Command(c.binary, c.args...)
	isolate(cmd, c.dir)
	// Raw core output can include credentials and target addresses. Capture
	// only the verification lab's synthetic traffic, never a live profile.
	var logfile string
	if !c.private {
		logfile = filepath.Join(c.dir, "core.log")
		log, err := os.OpenFile(logfile, os.O_CREATE|os.O_WRONLY, 0600)
		if err != nil {
			os.RemoveAll(c.dir)
			return nil, err
		}
		defer log.Close()
		cmd.Stderr, cmd.Stdout = log, log
	} else {
		// Some cores keep their API alive even if the mixed port cannot
		// bind. Never treat an unrelated existing listener as ready.
		for _, address := range []string{c.mixed, c.controller} {
			ln, err := net.Listen("tcp4", address)
			if err != nil {
				os.RemoveAll(c.dir)
				return nil, err
			}
			ln.Close()
		}
	}
	p := &process{candidate: c, cmd: cmd, done: make(chan struct{})}
	if err := p.launch(); err != nil {
		os.RemoveAll(c.dir)
		return nil, err
	}
	if err := p.waitReady(ctx, choice); err != nil {
		var content []byte
		if !c.private {
			content, _ = os.ReadFile(logfile)
		}
		if len(content) > 1000 {
			content = content[len(content)-1000:]
		}
		p.stop()
		return nil, fmt.Errorf("starting %s: %w (%s)", filepath.Base(c.binary), err, content)
	}
	return p, nil
}

func (p *process) stop() {
	if p == nil {
		return
	}
	p.shutdown()
	os.RemoveAll(p.dir)
}

// shutdown leaves the checked profile in its private directory so a failed
// replacement can launch the exact previous configuration.
func (p *process) shutdown() {
	_ = p.cmd.Process.Signal(syscall.SIGTERM)
	select {
	case <-p.done:
	case <-time.After(2 * time.Second):
		_ = p.cmd.Process.Kill()
		<-p.done
	}
}

var client = &http.Client{
	Transport:     &http.Transport{DisableKeepAlives: true},
	Timeout:       2 * time.Second,
	CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse },
}

func (p *process) request(ctx context.Context, method, path string, body []byte, dest any) error {
	return p.requestWith(ctx, client, method, path, body, dest, 1<<20)
}

func (p *process) do(ctx context.Context, httpClient *http.Client, method, path string, body []byte) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, method, "http://"+p.controller+path, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+p.secret)
	req.Header.Set("Content-Type", "application/json")
	return httpClient.Do(req)
}

func (p *process) requestWith(ctx context.Context, httpClient *http.Client, method, path string, body []byte, dest any, maxBytes int64) error {
	res, err := p.do(ctx, httpClient, method, path, body)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode/100 != 2 {
		return fmt.Errorf("%s %s: HTTP %d", method, path, res.StatusCode)
	}
	if dest != nil {
		return json.NewDecoder(io.LimitReader(res.Body, maxBytes)).Decode(dest)
	}
	return nil
}

// Check SOCKS5 method negotiation without disclosing a password or contacting
// a destination. A TCP listener alone does not confirm the active auth policy.
func (c candidate) checkMixed(ctx context.Context) error {
	method, err := c.negotiateMixed(ctx, []byte{5, 1, 0})
	if err != nil {
		return err
	}
	if c.authenticated {
		// If offered only "no authentication", Mihomo requests a password
		// and Concord reports no acceptable method. Neither may accept it.
		if method != 2 && method != 255 {
			return errors.New("mixed listener did not require credentials")
		}
		method, err = c.negotiateMixed(ctx, []byte{5, 2, 0, 2})
		if err != nil {
			return err
		}
	}
	if c.authenticated && method != 2 || !c.authenticated && method != 0 {
		return errors.New("mixed listener does not match SOCKS5 authentication policy")
	}
	return nil
}

func (c candidate) negotiateMixed(ctx context.Context, greeting []byte) (byte, error) {
	conn, err := (&net.Dialer{Timeout: time.Second}).DialContext(ctx, "tcp4", c.mixed)
	if err != nil {
		return 0, err
	}
	defer conn.Close()
	deadline := time.Now().Add(2 * time.Second)
	if end, ok := ctx.Deadline(); ok && end.Before(deadline) {
		deadline = end
	}
	if err := conn.SetDeadline(deadline); err != nil {
		return 0, err
	}
	if _, err := conn.Write(greeting); err != nil {
		return 0, err
	}
	var response [2]byte
	if _, err := io.ReadFull(conn, response[:]); err != nil {
		return 0, err
	}
	if response[0] != 5 {
		return 0, errors.New("invalid SOCKS5 response")
	}
	return response[1], nil
}

func (p *process) waitReady(ctx context.Context, choice string) error {
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	var version struct{ Version string }
	for {
		err := p.request(ctx, "GET", "/version", nil, &version)
		// In particular on ARM, /version may respond while the policy
		// table is still empty. Wait for both the group and listener.
		if err == nil && version.Version != "" {
			err = p.request(ctx, "GET", "/proxies/"+Group, nil, nil)
			if err == nil {
				err = p.checkMixed(ctx)
			}
			if err == nil {
				p.version = version.Version
				return p.selectNode(ctx, choice)
			}
		}
		select {
		case <-p.done:
			return fmt.Errorf("exited early: %v", p.cmd.ProcessState)
		case <-ctx.Done():
			return fmt.Errorf("controller timeout: %v", err)
		case <-time.After(50 * time.Millisecond):
		}
	}
}

func (p *process) selectNode(ctx context.Context, choice string) error {
	if !slices.Contains(p.members, choice) {
		return fmt.Errorf("unknown choice %q", choice)
	}
	path := "/proxies/" + Group
	b, _ := json.Marshal(map[string]string{"name": choice})
	if err := p.request(ctx, "PUT", path, b, nil); err != nil {
		return err
	}
	var got struct {
		Now string
		All []string
	}
	if err := p.request(ctx, "GET", path, nil, &got); err != nil {
		return err
	}
	if got.Now != choice || !slices.Equal(got.All, p.members) {
		return fmt.Errorf("expected %s in %v, got %s in %v", choice, p.members, got.Now, got.All)
	}
	return nil
}
