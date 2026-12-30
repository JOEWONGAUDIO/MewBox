package kernel

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"sync/atomic"
	"testing"
	"time"
)

func delayTestPorts(t *testing.T) (int, int) {
	t.Helper()
	var ports [2]int
	for i := range ports {
		ln, err := net.Listen("tcp4", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		defer ln.Close()
		ports[i] = ln.Addr().(*net.TCPAddr).Port
	}
	return ports[0], ports[1]
}

func TestLiveDelayKernels(t *testing.T) {
	bin := os.Getenv("TEST_CORE_DIR")
	if bin == "" {
		t.Skip("set TEST_CORE_DIR to run real cores")
	}
	for _, engine := range []Engine{Mihomo, Concord} {
		t.Run(string(engine), func(t *testing.T) {
			// The same loopback server handles CONNECT, then serves the
			// origin request on that tunnel. It cannot dial other hosts.
			var reached atomic.Bool
			node := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodConnect {
					http.Error(w, "CONNECT required", http.StatusForbidden)
					return
				}
				conn, rw, err := w.(http.Hijacker).Hijack()
				if err != nil {
					return
				}
				defer conn.Close()
				conn.SetDeadline(time.Now().Add(5 * time.Second))
				io.WriteString(conn, "HTTP/1.1 200 Connection Established\r\n\r\n")
				probe, err := http.ReadRequest(rw.Reader)
				if err != nil {
					return
				}
				defer probe.Body.Close()
				if probe.Host != r.Host || probe.URL.Path != "/generate_204" {
					return
				}
				time.Sleep(40 * time.Millisecond)
				reached.Store(true)
				io.WriteString(conn, "HTTP/1.1 204 No Content\r\nConnection: close\r\n\r\n")
			}))
			defer node.Close()
			addr := node.Listener.Addr().(*net.TCPAddr)
			mixed, control := delayTestPorts(t)
			l := NewLive(t.TempDir(), bin, mixed, control, false)
			defer l.Close()
			const name = "香港 01?x=1#A"
			plan := Plan{
				Engine: engine, Mode: "global", Selected: name,
				Nodes: []map[string]any{{"type": "http", "name": name, "server": addr.IP.String(), "port": addr.Port}},
			}
			ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
			defer cancel()
			if err := l.Activate(ctx, plan); err != nil {
				t.Fatal(err)
			}
			ms, err := l.delay(ctx, name, node.URL+"/generate_204", 5)
			if err != nil || ms < 20 || !reached.Load() {
				t.Fatalf("probe got %d ms, reached=%t: %v", ms, reached.Load(), err)
			}
			t.Logf("local probe through %q: %d ms", name, ms)
		})
	}
}
