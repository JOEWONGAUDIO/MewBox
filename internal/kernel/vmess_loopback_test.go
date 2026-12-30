package kernel

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"mewbox/internal/subscription"
)

const vmessFixtureID = "b5b5e06f-c655-4721-a207-3e97bc6bea75"

// Only the loopback HTTP origin is reachable through this VMess listener.
func startVMessPeer(t *testing.T, bin string, origin int) *url.URL {
	t.Helper()
	port, _ := delayTestPorts(t)
	config := fmt.Sprintf(`log-level: warning
listeners:
  - name: local-vmess
    type: vmess
    listen: 127.0.0.1
    port: %d
    users: [{username: sample, uuid: %s, alterId: 0}]
    ws-path: /service
rules:
  - AND,((IP-CIDR,127.0.0.1/32,no-resolve),(DST-PORT,%d)),DIRECT
  - MATCH,REJECT
`, port, vmessFixtureID, origin)
	dir := t.TempDir()
	file := filepath.Join(dir, "profile.yaml")
	if err := os.WriteFile(file, []byte(config), 0600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(filepath.Join(bin, "mihomo"), "-d", dir, "-f", file)
	isolate(cmd, dir)
	peer := &process{cmd: cmd, done: make(chan struct{})}
	if err := peer.launch(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(peer.shutdown)
	addr := fmt.Sprintf("127.0.0.1:%d", port)
	ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
	defer cancel()
	for {
		if c, err := net.DialTimeout("tcp4", addr, 50*time.Millisecond); err == nil {
			c.Close()
			return &url.URL{Scheme: "http", Host: addr}
		}
		select {
		case <-peer.done:
			t.Fatalf("VMess peer exited: %v", cmd.ProcessState)
		case <-ctx.Done():
			t.Fatal("VMess peer not ready")
		case <-time.After(30 * time.Millisecond):
		}
	}
}

func TestVMessWSRoundTrip(t *testing.T) {
	bin := os.Getenv("TEST_CORE_DIR")
	if bin == "" {
		t.Skip("set TEST_CORE_DIR to run real cores")
	}
	var hits, upgrades atomic.Int32
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/generate_204" {
			http.NotFound(w, r)
			return
		}
		hits.Add(1)
		time.Sleep(20 * time.Millisecond) // The delay API treats a sub-millisecond probe as failed.
		w.WriteHeader(http.StatusNoContent)
	}))
	defer origin.Close()
	target := origin.URL + "/generate_204"
	peer := startVMessPeer(t, bin, origin.Listener.Addr().(*net.TCPAddr).Port)
	ws := httputil.NewSingleHostReverseProxy(peer)
	ws.Transport = &http.Transport{}
	ws.ModifyResponse = func(r *http.Response) error {
		if r.StatusCode == http.StatusSwitchingProtocols {
			upgrades.Add(1)
		}
		return nil
	}
	// Require the actual WebSocket request to match the subscription. A
	// successful controller response alone would not prove the route was used.
	gateway := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != "gateway.test" || r.RequestURI != "/service?key=demo" {
			t.Errorf("unexpected WebSocket request: %s %s", r.Host, r.RequestURI)
			http.NotFound(w, r)
			return
		}
		ws.ServeHTTP(w, r)
	}))
	defer gateway.Close()
	cases := []struct{ name, fields string }{
		{"legacy", `ws-path: "/service?key=demo", ws-headers: {Host: gateway.test}`},
		{"mixed", `ws-path: "/service?key=demo", ws-opts: {headers: {Host: gateway.test}}`},
		{"uppercase", `ws-opts: {path: "/service?key=demo", headers: {HOST: gateway.test}}`},
		{"precedence", `ws-path: /old, ws-headers: {Host: old.test}, ws-opts: {path: "/service?key=demo", headers: {Host: gateway.test}}`},
	}
	for _, engine := range []Engine{Mihomo, Concord} {
		for _, tc := range cases {
			t.Run(string(engine)+"/"+tc.name, func(t *testing.T) {
				raw := fmt.Sprintf(`proxies:
  - {name: local-ws, type: vmess, server: fixture.invalid, port: %d, uuid: %s, network: ws, %s}
`, gateway.Listener.Addr().(*net.TCPAddr).Port, vmessFixtureID, tc.fields)
				result, err := subscription.Parse([]byte(raw))
				if err != nil || len(result.Nodes) != 1 {
					t.Fatalf("parsed %d nodes: %v", len(result.Nodes), err)
				}
				// Loopback is intentionally disallowed at subscription import.
				result.Nodes[0]["server"] = "127.0.0.1"
				mixed, control := delayTestPorts(t)
				live := NewLive(t.TempDir(), bin, mixed, control, false)
				defer live.Close()
				if err := live.Activate(t.Context(), Plan{Engine: engine, Mode: "global", Selected: "local-ws", Nodes: result.Nodes}); err != nil {
					t.Fatal(err)
				}
				before, served := upgrades.Load(), hits.Load()
				ms, err := live.delay(t.Context(), "local-ws", target, 5)
				if err != nil || ms <= 0 || upgrades.Load() <= before || hits.Load() <= served {
					t.Fatalf("probe failed to reach origin through VMess: %dms, %v", ms, err)
				}
				before, served = upgrades.Load(), hits.Load()
				proxy := &url.URL{Scheme: "http", Host: fmt.Sprintf("127.0.0.1:%d", mixed)}
				c := http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{Proxy: http.ProxyURL(proxy), DisableKeepAlives: true}}
				resp, err := c.Get(target)
				if err != nil {
					t.Fatal(err)
				}
				resp.Body.Close()
				if resp.StatusCode != http.StatusNoContent || upgrades.Load() <= before || hits.Load() <= served {
					t.Fatalf("mixed-port request failed to reach origin through VMess: HTTP %d", resp.StatusCode)
				}
			})
		}
	}
}
