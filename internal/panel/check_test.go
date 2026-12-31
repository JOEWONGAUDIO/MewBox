package panel

import (
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"mewbox/internal/kernel"
)

func TestCheckRefusesOtherRequests(t *testing.T) {
	s, _ := serviceFixture(t, t.TempDir())
	s.checkToken = "private"
	for _, tc := range []struct{ method, host, auth string }{
		{"GET", kernel.CheckHost, ""}, {"CONNECT", kernel.CheckHost + ":80", ""},
		{"CONNECT", "localhost:8080", "Basic Y2hlY2s6cHJpdmF0ZQ=="},
		{"CONNECT", kernel.CheckHost + ":443", "Basic Y2hlY2s6cHJpdmF0ZQ=="},
	} {
		r := httptest.NewRequest(tc.method, "/", nil)
		r.Host = tc.host
		r.Header.Set("Proxy-Authorization", tc.auth)
		w := httptest.NewRecorder()
		s.serveCheck(w, r)
		if w.Code != 404 || s.lastCheck != 0 {
			t.Fatal("unexpected check acceptance")
		}
	}
	conns := []kernel.Connection{{Host: kernel.CheckHost, Inbound: "HTTP", Src: "192.0.2.1"}, {Host: kernel.CheckHost, Inbound: "Socks5", Src: "192.0.2.2"}}
	if p, c := checkSource(kernel.Metrics{Connections: conns}); p != "" || c != "" {
		t.Fatal("ambiguous source")
	}
}

func TestLiveDeviceCheck(t *testing.T) {
	bin := os.Getenv("TEST_CORE_DIR")
	if bin == "" {
		t.Skip("set TEST_CORE_DIR to run real cores")
	}
	var ports [2]int
	var listeners []net.Listener
	for i := range ports {
		ln, err := net.Listen("tcp4", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		ports[i] = ln.Addr().(*net.TCPAddr).Port
		listeners = append(listeners, ln)
		defer ln.Close()
	}
	core := kernel.NewLive(t.TempDir(), bin, ports[0], ports[1], false)
	s, _ := serviceFixture(t, t.TempDir())
	s.core = core
	stop, err := s.StartChecks(ports[0])
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	defer core.Close()
	for _, ln := range listeners {
		ln.Close()
	}
	commitAction(t, s, command{Action: "sub.save", Name: "Isolated", YAML: "proxies: [{name: MewBoxCheck, type: http, server: 10.0.0.1, port: 9000}]"})
	commitAction(t, s, command{Action: "rules", Rules: []Rule{{ID: 1, Type: "MATCH", Target: "REJECT", Enabled: true}}})
	commitAction(t, s, command{Action: "start"})
	if status := core.Status(); status.PID == 0 || status.Engine != kernel.Concord {
		t.Fatal("first activation did not start the bundled Concord core")
	}
	for _, engine := range []kernel.Engine{kernel.Concord, kernel.Mihomo} {
		if s.cfg.Engine != engine {
			commitAction(t, s, command{Action: "engine", Engine: engine})
		}
		for _, mode := range []string{"rule", "global", "direct"} {
			if s.cfg.Mode != mode {
				commitAction(t, s, command{Action: "mode", Mode: mode})
			}
			for _, scheme := range []string{"http", "socks5"} {
				t.Run(string(engine)+"/"+mode+"/"+scheme, func(t *testing.T) {
					u := &url.URL{Scheme: scheme, Host: fmt.Sprintf("127.0.0.1:%d", ports[0])}
					get := func(path string, want int) {
						t.Helper()
						client := http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{Proxy: http.ProxyURL(u), DisableKeepAlives: true}}
						req, err := http.NewRequest("GET", "http://"+kernel.CheckHost+path, nil)
						if err != nil {
							t.Fatal(err)
						}
						expected := checkMessages["zh-CN"].text()
						if scheme == "http" {
							req.Header.Set("Accept", "text/html,application/xhtml+xml")
							expected = checkMessages["zh-CN"].page()
						}
						res, err := client.Do(req)
						if err != nil {
							t.Fatal(err)
						}
						defer res.Body.Close()
						b, err := io.ReadAll(res.Body)
						if err != nil || res.StatusCode != want || want == 200 && (string(b) != expected || res.Header.Get("Cache-Control") != "no-store") {
							t.Fatalf("want %d, got %d err=%v", want, res.StatusCode, err)
						}
					}
					old := s.view()["lastCheck"]
					get("/api/state", 404)
					if s.view()["lastCheck"] != old {
						t.Fatal("invalid check recorded")
					}
					get("/", 200)
					v := s.view()
					for i := 0; i < 20 && v["lastCheck"] == old; i++ {
						time.Sleep(5 * time.Millisecond)
						v = s.view()
					}
					if v["lastCheck"] == old || v["lastProtocol"] != strings.ToUpper(scheme) || v["lastClient"] != "127.0.0.1" {
						t.Errorf("check result %v, %q, %q", v["lastCheck"], v["lastProtocol"], v["lastClient"])
					}
					b, _ := json.Marshal(v)
					if strings.Contains(string(b), s.checkToken) || strings.Contains(string(configBytes(t, s.file)), s.checkToken) {
						t.Fatal("internal check token exposed")
					}
				})
			}
		}
	}
}

func TestCheckLanguage(t *testing.T) {
	for header, want := range map[string]string{
		"": "zh-CN", "zh-Hant-HK": "zh-TW", "zh-MO": "zh-TW", "zh-Hans-TW": "zh-CN",
		"fr-FR,ja-JP;q=0.6,ko-KR;q=0.8": "ko", "pt-BR": "en", "ja;q=0,zh-CN;q=0.7": "zh-CN",
		"ja-JP,en-US;q=0.9": "ja", "en-AU": "en",
	} {
		m := checkLanguage(header)
		if m.lang != want || !strings.Contains(m.page(), `lang="`+want+`"`) || !strings.Contains(m.text(), m.heading) {
			t.Errorf("header %q resolved to %s", header, m.lang)
		}
	}
}
