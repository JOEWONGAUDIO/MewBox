package kernel

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

type interopPorts struct {
	upstream, socks, ss int
	mixed, control      int
}

// Allocate all ports together so no two listeners share a port.
func reserveInteropPorts(t *testing.T) interopPorts {
	t.Helper()
	var p interopPorts
	for _, port := range []*int{&p.upstream, &p.socks, &p.ss, &p.mixed, &p.control} {
		ln, err := net.Listen("tcp4", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		defer ln.Close()
		*port = ln.Addr().(*net.TCPAddr).Port
	}
	return p
}

// Run a second, independent core as the upstream. Its only permitted
// destinations are the two loopback origins reserved by this test.
func startInteropPeer(t *testing.T, bin string, ports interopPorts, plain, secure int) (*process, []map[string]any) {
	t.Helper()
	const ip = "127.0.0.1"
	api := &process{candidate: candidate{controller: fmt.Sprintf("%s:%d", ip, ports.upstream), secret: rand.Text()}}
	socksPass, ssPass := rand.Text(), rand.Text()
	config := fmt.Sprintf(`allow-lan: false
external-controller: %q
secret: %q
log-level: warning
listeners:
  - name: local-socks
    type: socks
    listen: 127.0.0.1
    port: %d
    udp: false
    users: [{username: tester, password: %q}]
  - name: local-ss
    type: shadowsocks
    listen: 127.0.0.1
    port: %d
    udp: false
    cipher: aes-128-gcm
    password: %q
rules:
  - AND,((IP-CIDR,127.0.0.1/32,no-resolve),(DST-PORT,%d)),DIRECT
  - AND,((IP-CIDR,127.0.0.1/32,no-resolve),(DST-PORT,%d)),DIRECT
  - MATCH,REJECT
`, api.controller, api.secret, ports.socks, socksPass, ports.ss, ssPass, plain, secure)
	dir := t.TempDir()
	file := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(file, []byte(config), 0600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(filepath.Join(bin, "mihomo"), "-d", dir, "-f", file)
	isolate(cmd, dir)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	api.cmd, api.done = cmd, make(chan struct{})
	go func() { cmd.Wait(); close(api.done) }()
	t.Cleanup(api.shutdown)
	ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
	defer cancel()
	for api.request(ctx, "GET", "/version", nil, nil) != nil {
		select {
		case <-api.done:
			t.Fatalf("upstream stopped: %v", cmd.ProcessState)
		case <-ctx.Done():
			t.Fatal("upstream controller not ready")
		case <-time.After(30 * time.Millisecond):
		}
	}
	return api, []map[string]any{
		{"name": "local-socks", "type": "socks5", "server": ip, "port": ports.socks, "username": "tester", "password": socksPass},
		{"name": "local-ss", "type": "ss", "server": ip, "port": ports.ss, "cipher": "aes-128-gcm", "password": ssPass},
	}
}

// Query the upstream while the origin request is still open. Each observation
// must have a fresh connection ID so stale accounting cannot mask a bypass.
type interopOrigin struct {
	peer *process
	seen sync.Map
}

func (o *interopOrigin) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("Proxy-Authorization") != "" {
		http.Error(w, "proxy credentials reached origin", http.StatusBadRequest)
		return
	}
	var raw struct {
		Connections []struct {
			ID       string
			Metadata struct {
				Network, Type, InboundName, InboundUser, DestinationIP string
				DestinationPort                                        json.Number
			}
		}
	}
	if err := o.peer.request(r.Context(), "GET", "/connections", nil, &raw); err != nil {
		http.Error(w, "upstream accounting unavailable", http.StatusInternalServerError)
		return
	}
	addr := r.Context().Value(http.LocalAddrContextKey).(net.Addr)
	for _, c := range raw.Connections {
		m := c.Metadata
		if c.ID == "" || m.Network != "tcp" || net.JoinHostPort(m.DestinationIP, m.DestinationPort.String()) != addr.String() {
			continue
		}
		authSocks := m.InboundName == "local-socks" && m.Type == "Socks5" && m.InboundUser == "tester"
		ss := m.InboundName == "local-ss" && m.Type == "ShadowSocks"
		if !authSocks && !ss {
			continue
		}
		if _, used := o.seen.LoadOrStore(c.ID, true); !used {
			io.WriteString(w, m.InboundName+r.URL.Path)
			return
		}
	}
	http.Error(w, "upstream missing", http.StatusBadGateway)
}

func checkInterop(t *testing.T, dest *httptest.Server, proxy *url.URL, name string) {
	t.Helper()
	// Preserve httptest's trust pool for the TLS origin. Force a fresh socket
	// and an explicit proxy (or no proxy in the negative control).
	tr := dest.Client().Transport.(*http.Transport).Clone()
	tr.Proxy = http.ProxyURL(proxy)
	tr.DisableKeepAlives = true
	c := http.Client{Transport: tr, Timeout: 5 * time.Second, CheckRedirect: client.CheckRedirect}
	path := "/" + rand.Text()
	res, err := c.Get(dest.URL + path)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if dest.TLS != nil && (res.TLS == nil || len(res.TLS.VerifiedChains) == 0) {
		t.Fatal("missing verified origin certificate")
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, 512))
	wantCode, wantBody := http.StatusOK, name+path
	if proxy == nil {
		wantCode, wantBody = http.StatusBadGateway, "upstream missing\n"
	}
	if err != nil || res.StatusCode != wantCode || string(body) != wantBody {
		t.Fatalf("expected route %q, received HTTP %d body=%q err=%v", name, res.StatusCode, body, err)
	}
}

func TestLiveProtocolInterop(t *testing.T) {
	bin := os.Getenv("TEST_CORE_DIR")
	if bin == "" {
		t.Skip("set TEST_CORE_DIR to run real cores")
	}
	origin := &interopOrigin{}
	plain, secure := httptest.NewUnstartedServer(origin), httptest.NewUnstartedServer(origin)
	defer plain.Close()
	defer secure.Close()
	ports := reserveInteropPorts(t)
	var nodes []map[string]any
	origin.peer, nodes = startInteropPeer(t, bin, ports, plain.Listener.Addr().(*net.TCPAddr).Port, secure.Listener.Addr().(*net.TCPAddr).Port)
	plain.Start()
	secure.StartTLS()

	t.Run("reject-bypass", func(t *testing.T) {
		checkInterop(t, plain, nil, "DIRECT")
		checkInterop(t, secure, nil, "DIRECT")
	})
	for _, engine := range []Engine{Mihomo, Concord} {
		t.Run(string(engine), func(t *testing.T) {
			l := NewLive(t.TempDir(), bin, ports.mixed, ports.control, false)
			defer l.Close()
			plan := Plan{Engine: engine, Mode: "global", Nodes: nodes, Selected: "local-socks"}
			if err := l.Activate(t.Context(), plan); err != nil {
				t.Fatal(err)
			}
			for _, name := range []string{"local-socks", "local-ss"} {
				t.Run(name, func(t *testing.T) {
					if err := l.Select(t.Context(), name); err != nil {
						t.Fatal(err)
					}
					for _, scheme := range []string{"http", "socks5"} {
						proxy := &url.URL{Scheme: scheme, Host: fmt.Sprintf("127.0.0.1:%d", ports.mixed)}
						t.Run(scheme+"/http", func(t *testing.T) { checkInterop(t, plain, proxy, name) })
						t.Run(scheme+"/https", func(t *testing.T) { checkInterop(t, secure, proxy, name) })
					}
				})
			}
			// The mixed port's new credentials must not override the independent
			// SOCKS credentials on the upstream or reach the HTTP/TLS origin.
			password := rand.Text()
			plan.Auth = "nas:" + password
			if err := l.Activate(t.Context(), plan); err != nil {
				t.Fatal(err)
			}
			for _, scheme := range []string{"http", "socks5"} {
				proxy := &url.URL{Scheme: scheme, Host: fmt.Sprintf("127.0.0.1:%d", ports.mixed), User: url.UserPassword("nas", password)}
				t.Run("authenticated/"+scheme+"/http", func(t *testing.T) { checkInterop(t, plain, proxy, plan.Selected) })
				t.Run("authenticated/"+scheme+"/https", func(t *testing.T) { checkInterop(t, secure, proxy, plan.Selected) })
			}
		})
	}
}
