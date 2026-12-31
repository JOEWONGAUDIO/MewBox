package kernel_test

import (
	"bufio"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"mewbox/internal/fixture"
	"mewbox/internal/kernel"
)

func liveFixture(t *testing.T, bin string) (*kernel.Live, kernel.Plan, *fixture.Lab, string, int) {
	t.Helper()
	if bin == "" {
		t.Skip("set TEST_CORE_DIR to run real cores")
	}
	lab, err := fixture.Start()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(lab.Close)
	ports := [2]int{}
	for i := range ports {
		ln, err := net.Listen("tcp4", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		defer ln.Close()
		ports[i] = ln.Addr().(*net.TCPAddr).Port
	}
	dir := t.TempDir()
	core := kernel.NewLive(dir, bin, ports[0], ports[1], false)
	t.Cleanup(func() {
		core.Close()
		if files, err := os.ReadDir(dir); err != nil || len(files) != 0 {
			t.Errorf("live directory not cleaned up: %v %v", files, err)
		}
	})
	p := kernel.Plan{Engine: kernel.Mihomo, Mode: "rule", Selected: "A", Rules: []string{"MATCH," + kernel.Group}}
	for _, n := range lab.Nodes() {
		p.Nodes = append(p.Nodes, map[string]any{"name": n.Name, "type": "http", "server": n.Host, "port": n.Port})
	}
	return core, p, lab, fmt.Sprintf("127.0.0.1:%d", ports[0]), ports[1]
}

// Each request uses a separate socket and explicit proxy, even for loopback.
func checkLiveRoute(t *testing.T, proxy, origin, scheme, want string) {
	t.Helper()
	checkLiveAccess(t, proxy, origin, scheme, "", want)
}

// An empty expected node means the client must be refused before forwarding.
func checkLiveAccess(t *testing.T, proxy, origin, scheme, password, want string) {
	t.Helper()
	u := &url.URL{Scheme: scheme, Host: proxy}
	if password != "" {
		u.User = url.UserPassword("nas", password)
	}
	client := http.Client{Timeout: 3 * time.Second, Transport: &http.Transport{Proxy: http.ProxyURL(u), DisableKeepAlives: true}}
	res, err := client.Get(origin)
	if err != nil {
		if scheme == "socks5" && want == "" && !errors.Is(err, os.ErrDeadlineExceeded) && !errors.Is(err, context.DeadlineExceeded) {
			return
		}
		t.Fatal(err)
	}
	defer res.Body.Close()
	if want == "" {
		if scheme != "http" || (res.StatusCode != 407 && res.StatusCode != 403) {
			t.Fatalf("%s did not refuse access: HTTP %d", scheme, res.StatusCode)
		}
		return
	}
	b, err := io.ReadAll(io.LimitReader(res.Body, 64))
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != 200 || string(b) != want+" /" {
		t.Fatalf("%s: want %q, got %d %q", scheme, want, res.StatusCode, b)
	}
}

func checkProxyCredentials(t *testing.T, proxy, origin, password, want string) {
	t.Helper()
	for _, scheme := range []string{"http", "socks5"} {
		checkLiveAccess(t, proxy, origin, scheme, password, want)
	}
	conn, err := net.DialTimeout("tcp4", proxy, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(3 * time.Second))
	dest := strings.TrimPrefix(origin, "http://")
	auth := ""
	if password != "" {
		auth = "Proxy-Authorization: Basic " + base64.StdEncoding.EncodeToString([]byte("nas:"+password)) + "\r\n"
	}
	fmt.Fprintf(conn, "CONNECT %s HTTP/1.1\r\nHost: %s\r\n%s\r\n", dest, dest, auth)
	response, err := http.ReadResponse(bufio.NewReader(conn), &http.Request{Method: "CONNECT"})
	if err != nil {
		t.Fatal(err)
	}
	if want == "" && response.StatusCode != 403 && response.StatusCode != 407 || want != "" && response.StatusCode != 200 {
		t.Fatalf("unexpected CONNECT response: HTTP %d", response.StatusCode)
	}
}

func TestLiveProxyAuth(t *testing.T) {
	live, plan, lab, proxy, _ := liveFixture(t, os.Getenv("TEST_CORE_DIR"))
	const initial = "测试:fixture #123"
	const updated = "another:password"
	for _, engine := range []kernel.Engine{kernel.Mihomo, kernel.Concord} {
		t.Run(string(engine), func(t *testing.T) {
			plan.Engine = engine
			activate := func(password string) {
				t.Helper()
				plan.Auth = ""
				if password != "" {
					plan.Auth = "nas:" + password
				}
				if err := live.Activate(t.Context(), plan); err != nil {
					t.Fatal(err)
				}
				checkProxyCredentials(t, proxy, lab.OriginURL(), password, "A")
			}
			activate("")
			activate(initial)
			checkProxyCredentials(t, proxy, lab.OriginURL(), "", "")
			checkProxyCredentials(t, proxy, lab.OriginURL(), "incorrect", "")
			activate(updated)
			checkProxyCredentials(t, proxy, lab.OriginURL(), initial, "")
			activate("")
		})
	}
	logs := strings.Join(live.Logs(), " ")
	if strings.Contains(logs, initial) || strings.Contains(logs, updated) {
		t.Fatal("proxy password leaked into kernel events")
	}
}

func checkLiveDisconnect(t *testing.T, l *kernel.Live, proxy, origin string, all bool) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	conn, err := net.DialTimeout("tcp4", proxy, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(3 * time.Second))
	dest := strings.TrimPrefix(origin, "http://")
	fmt.Fprintf(conn, "CONNECT %s HTTP/1.1\r\nHost: %s\r\n\r\n", dest, dest)
	reader := bufio.NewReader(conn)
	reply, err := http.ReadResponse(reader, &http.Request{Method: "CONNECT"})
	if err != nil {
		t.Fatal(err)
	}
	if reply.StatusCode != 200 {
		t.Fatalf("CONNECT returned %d", reply.StatusCode)
	}
	// Hold a partial request open so connection accounting can be checked.
	fmt.Fprintf(conn, "GET / HTTP/1.1\r\nHost: %s\r\n", dest)
	var id string
	for id == "" {
		m, e := l.Snapshot(ctx)
		if e != nil {
			t.Fatal(e)
		}
		for _, c := range m.Connections {
			if c.Via == "B" && c.Host == "127.0.0.1" && c.Src == "127.0.0.1" && c.Rule != "" && c.Network == "TCP" && c.Started > 0 && c.Up > 0 {
				id = c.ID
				break
			}
		}
		if id != "" {
			if m.Upload <= 0 || m.Download <= 0 {
				t.Fatalf("missing traffic totals: %+v", m)
			}
			break
		}
		if ctx.Err() != nil {
			t.Fatalf("missing tracked connection: %+v", m)
		}
		time.Sleep(15 * time.Millisecond)
	}
	target := id
	if all {
		target = "*"
	}
	if err = l.Disconnect(ctx, target); err != nil {
		t.Fatal(err)
	}
	if _, err = reader.ReadByte(); err == nil || errors.Is(err, os.ErrDeadlineExceeded) {
		t.Fatalf("expected peer to close tunnel, got %v", err)
	}
	for {
		m, e := l.Snapshot(ctx)
		if e != nil {
			t.Fatal(e)
		}
		active := false
		for _, c := range m.Connections {
			if c.ID == id {
				active = true
			}
		}
		if !active {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
}

func TestLiveKernels(t *testing.T) {
	live, p, lab, proxy, control := liveFixture(t, os.Getenv("TEST_CORE_DIR"))
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()
	for _, engine := range []kernel.Engine{kernel.Mihomo, kernel.Concord} {
		t.Run(string(engine), func(t *testing.T) {
			p.Engine, p.Mode, p.Selected = engine, "rule", "A"
			if err := live.Activate(ctx, p); err != nil {
				t.Fatal(err)
			}
			s := live.Status()
			if s.Engine != engine || s.Selected != "A" || s.PID == 0 || s.Version == "" {
				t.Fatalf("bad status %+v", s)
			}
			if runtime.GOOS == "linux" {
				m, err := live.Snapshot(ctx)
				if err != nil || m.Memory <= 0 {
					t.Fatalf("missing %s resident memory: %d bytes, %v", engine, m.Memory, err)
				}
			}
			api := http.Client{Timeout: 2 * time.Second, Transport: &http.Transport{DisableKeepAlives: true}}
			resp, err := api.Get(fmt.Sprintf("http://127.0.0.1:%d/version", control))
			if err != nil {
				t.Fatal(err)
			}
			resp.Body.Close()
			if resp.StatusCode != 401 {
				t.Fatalf("unauthenticated controller: HTTP %d", resp.StatusCode)
			}
			for _, scheme := range []string{"http", "socks5"} {
				checkLiveRoute(t, proxy, lab.OriginURL(), scheme, "A")
			}
			if err = live.Select(ctx, "B"); err != nil {
				t.Fatal(err)
			}
			if got := live.Status(); got.PID != s.PID || got.Selected != "B" {
				t.Fatalf("switch restarted or failed: %+v", got)
			}
			checkLiveRoute(t, proxy, lab.OriginURL(), "http", "B")
			checkLiveDisconnect(t, live, proxy, lab.OriginURL(), false)
			checkLiveDisconnect(t, live, proxy, lab.OriginURL(), true)
			invalid := p
			invalid.Rules = []string{"NONEXISTENT,redact-this,DIRECT"}
			err = live.Activate(ctx, invalid)
			if err == nil || strings.Contains(err.Error(), "redact-this") || live.Status().PID != s.PID {
				t.Fatalf("invalid preflight changed live process or leaked input: %v", err)
			}
			checkLiveRoute(t, proxy, lab.OriginURL(), "http", "B")
			p.Mode = "direct"
			if err = live.Activate(ctx, p); err != nil {
				t.Fatal(err)
			}
			checkLiveRoute(t, proxy, lab.OriginURL(), "http", "DIRECT")
			p.Mode = "global"
			p.Rules = []string{"MATCH,REJECT"}
			if err = live.Activate(ctx, p); err != nil {
				t.Fatal(err)
			}
			checkLiveRoute(t, proxy, lab.OriginURL(), "http", "A")
			p.Rules = []string{"MATCH," + kernel.Group}
		})
	}
	logs := strings.Join(live.Logs(), " ")
	if logs == "" || strings.Contains(logs, "redact-this") {
		t.Fatalf("unexpected event contents: %s", logs)
	}
}

func TestLiveRollback(t *testing.T) {
	src := os.Getenv("TEST_CORE_DIR")
	if src == "" {
		t.Skip("set TEST_CORE_DIR to run real cores")
	}
	bin := t.TempDir()
	for name, engine := range map[string]string{"mihomo": "mihomo", "check": "concord"} {
		if err := os.Symlink(filepath.Join(src, engine), filepath.Join(bin, name)); err != nil {
			t.Fatal(err)
		}
	}
	wrapper := "#!/bin/sh\nif [ \"$1\" = -t ]; then exec \"$(dirname \"$0\")/check\" \"$@\"; fi\necho 'private credential'; exit 73\n"
	if err := os.WriteFile(filepath.Join(bin, "concord"), []byte(wrapper), 0700); err != nil {
		t.Fatal(err)
	}
	live, p, lab, proxy, _ := liveFixture(t, bin)
	ctx := context.Background()
	const password = "rollback-private-password"
	p.Auth = "nas:" + password
	if err := live.Activate(ctx, p); err != nil {
		t.Fatal(err)
	}
	if err := live.Select(ctx, "B"); err != nil {
		t.Fatal(err)
	}
	p.Engine = kernel.Concord
	p.Auth = ""
	err := live.Activate(ctx, p)
	var rolled *kernel.RollbackError
	if !errors.As(err, &rolled) || strings.Contains(err.Error(), "credential") || live.Status().Selected != "B" || live.Status().Engine != kernel.Mihomo {
		t.Fatalf("rollback failed: status=%+v error=%v", live.Status(), err)
	}
	checkProxyCredentials(t, proxy, lab.OriginURL(), "", "")
	checkProxyCredentials(t, proxy, lab.OriginURL(), password, "B")
}
