package kernel

import (
	"context"
	"crypto/tls"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestProbeReasonAndDeadline(t *testing.T) {
	cases := []struct {
		status       int
		body, reason string
	}{
		{504, "", "timeout"},
		{503, `{"message":"dial tcp: lookup private.example: no such host"}`, "dns"},
		{503, `{"message":"x509: certificate is valid for private.example"}`, "certificate"},
		{502, `{"error":"connection refused by private.example"}`, "connection"},
		{503, `{"error":"websocket: bad handshake for private.example"}`, "protocol"},
		{503, `{"message":"An error occurred in the delay test"}`, "unavailable"},
		{200, `{"delay":0}`, "unavailable"},
		{200, `{"delay":-1}`, "unavailable"},
		{200, `{"delay":42}`, ""},
		{200, `{"delay":null,"message":"private.example"}`, "unavailable"},
		{200, "<html>private.example</html>", "unavailable"},
		{401, `{"message":"authentication failed"}`, "unavailable"},
	}
	for i, c := range cases {
		seconds := []int{5, 10, 15}[i%3]
		l := fakeLive(t, func(w http.ResponseWriter, r *http.Request) {
			if q := r.URL.Query(); q.Get("timeout") != strconv.Itoa(seconds*1000) || q.Get("url") != delayTarget {
				t.Errorf("bad probe parameters %v", q)
			}
			w.WriteHeader(c.status)
			fmt.Fprint(w, c.body)
		}, "node")
		ms, err := l.Delay(t.Context(), "node", seconds)
		if c.reason == "" {
			if ms != 42 || err != nil {
				t.Fatalf("successful latency: %d %v", ms, err)
			}
		} else if err == nil || ms != 0 || DelayReason(err) != c.reason || strings.Contains(err.Error(), "private") {
			t.Fatalf("case %d: latency %d err %v, want %s", i, ms, err, c.reason)
		}
	}
	l := fakeLive(t, func(w http.ResponseWriter, r *http.Request) { t.Error("invalid timeout reached the controller") }, "node")
	for _, s := range []int{-1, 0, 1, 6, 9, 11, 14, 16, 60} {
		if _, err := l.Delay(t.Context(), "node", s); err == nil {
			t.Errorf("accepted %d seconds", s)
		}
	}
}

func TestProbeEndpointPolicy(t *testing.T) {
	n := map[string]any{"type": "trojan", "server": "127.0.0.1", "port": 443, "sni": "example.test"}
	ep := endpointFor(n)
	if ep.serverName != "example.test" || ep.diagnose(t.Context()) != probeUnavailable {
		t.Fatal("private address accepted")
	}
	for _, k := range []string{"skip-cert-verify", "fingerprint", "reality-opts"} {
		n[k] = true
		if endpointFor(n).serverName != "" {
			t.Fatalf("duplicated TLS check for %s", k)
		}
		delete(n, k)
	}
	n["type"] = "hysteria2"
	if endpointFor(n).host != "" {
		t.Fatal("a QUIC node should not be diagnosed with TCP")
	}
	n["type"] = "vmess"
	if endpointFor(n).serverName != "" {
		t.Fatal("unexpected TLS for plain WebSocket")
	}
	n["tls"] = true
	delete(n, "sni")
	n["servername"] = "ws.test"
	if endpointFor(n).serverName != "ws.test" {
		t.Fatal("ignored servername")
	}
}

func TestProbeUntrustedCertificate(t *testing.T) {
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { t.Error("unexpected application data") }))
	srv.Config.ErrorLog = log.New(io.Discard, "", 0)
	srv.StartTLS()
	defer srv.Close()
	conn, err := net.DialTimeout("tcp", srv.Listener.Addr().String(), time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	if reason := verifyPeer(ctx, conn, "mismatch.invalid"); reason != probeCertificate {
		t.Fatalf("got %q", reason)
	}
}

// The TLS server terminates the connection locally. A strict core must never
// send any Trojan request bytes to a node with an untrusted certificate.
func TestLocalTrojanVerificationPolicy(t *testing.T) {
	bin := os.Getenv("TEST_CORE_DIR")
	if bin == "" {
		t.Skip("set TEST_CORE_DIR to run real cores")
	}
	fixture := httptest.NewTLSServer(http.NotFoundHandler())
	cert := fixture.TLS.Certificates[0]
	fixture.Close()
	for _, engine := range []Engine{Mihomo, Concord} {
		t.Run(string(engine), func(t *testing.T) {
			mixed, control := delayTestPorts(t)
			l := NewLive(t.TempDir(), bin, mixed, control, false)
			defer l.Close()
			for _, compat := range []bool{false, true, false} {
				var sent atomic.Bool
				listener, err := tls.Listen("tcp", "127.0.0.1:0", &tls.Config{Certificates: []tls.Certificate{cert}})
				if err != nil {
					t.Fatal(err)
				}
				defer listener.Close()
				ended := make(chan error, 1)
				go func() {
					conn, e := listener.Accept()
					if e != nil {
						ended <- e
						return
					}
					defer conn.Close()
					conn.SetDeadline(time.Now().Add(3 * time.Second))
					var b [1]byte
					count, _ := conn.Read(b[:])
					sent.Store(count > 0)
					ended <- nil
				}()
				node := map[string]any{"type": "trojan", "name": "local", "server": "127.0.0.1", "port": listener.Addr().(*net.TCPAddr).Port, "sni": "mismatch.invalid", "password": "test-only"}
				if compat {
					node["skip-cert-verify"] = true
				}
				plan := Plan{Engine: engine, Mode: "global", Selected: "local", Nodes: []map[string]any{node}}
				if err := l.Activate(t.Context(), plan); err != nil {
					t.Fatal(err)
				}
				_, _ = l.delay(t.Context(), "local", "http://127.0.0.1:80/generate_204", 5)
				select {
				case err := <-ended:
					if err != nil {
						t.Fatal(err)
					}
				case <-time.After(2 * time.Second):
					t.Fatal("core did not connect to the local test node")
				}
				if sent.Load() != compat {
					t.Fatalf("skip=%v sent credentials=%v", compat, sent.Load())
				}
				listener.Close()
			}
		})
	}
}
