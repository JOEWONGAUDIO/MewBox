package panel

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
)

func egressBody(s *Panel) string {
	return fmt.Sprintf(`{"revision":%d,"running":%t,"since":%d}`, s.cfg.Revision, s.pid != 0, s.since)
}

// The only dialer used here routes the fixed production destination to an
// in-process TLS endpoint. No DNS lookup, proxy setting or WAN is required.
func localEgressFetch(t *testing.T, origin *httptest.Server, mixed string) func(context.Context, *http.Transport) (egressResult, error) {
	return func(ctx context.Context, tr *http.Transport) (egressResult, error) {
		tr.TLSClientConfig = origin.Client().Transport.(*http.Transport).TLSClientConfig.Clone()
		tr.TLSClientConfig.ServerName = "example.com" // httptest certificate
		tr.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
			switch {
			case mixed == "" && addr == "ipnet.coffee:443":
				addr = origin.Listener.Addr().String()
			case mixed != "" && addr == mixed:
			default:
				t.Error("unexpected dial or direct fallback")
				return nil, errors.New("unexpected dial")
			}
			var d net.Dialer
			return d.DialContext(ctx, network, addr)
		}
		return fetchEgress(ctx, tr)
	}
}

func TestEgressAdminOnlyAndOptionalProxyAuth(t *testing.T) {
	dir := t.TempDir()
	s, _ := serviceFixture(t, dir)
	s.egress.fetch = func(context.Context, *http.Transport) (egressResult, error) {
		t.Error("no lookup before an authenticated request with consent")
		return egressResult{}, nil
	}
	const path = "/api/egress"
	body := egressBody(s)
	servePanel(t, s, apiRequest(path, body, nil), 401)
	boot := strings.TrimSpace(string(configBytes(t, filepath.Join(dir, "admin-password.txt"))))
	session, pending := loginOnly(t, s, boot)
	if pending {
		servePanel(t, s, apiRequest(path, body, session), 403)
		servePanel(t, s, apiRequest("/api/consent", validConsentBody, session), 200)
	}
	for _, invalid := range []string{`{}`, `{"revision":1,"since":0}`, `{"revision":1,"running":false}`, `{"url":"http://localhost"}`} {
		servePanel(t, s, apiRequest(path, invalid, session), 400)
	}
	servePanel(t, s, apiRequest("/api/state", "", session), 200)
	var calls, tunnels atomic.Int32
	origin := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.Method != "GET" || r.Host != "ipnet.coffee" || r.URL.RequestURI() != "/api/v1/ip/me" {
			t.Error("query target changed")
		}
		for _, h := range []string{"Proxy-Authorization", "Authorization", "Cookie", "X-Forwarded-For", "X-MewBox", "Referer", "Origin"} {
			if r.Header.Get(h) != "" {
				t.Error("client or proxy details disclosed to provider")
			}
		}
		fmt.Fprint(w, `{"ip":"1.1.1.1","type":"residential","network":{"org":"Example","asn":"AS13335","ptr":"private"},"location":{"country_code":"jp","city":"private"}}`)
	}))
	defer origin.Close()

	check := func(via string) {
		t.Helper()
		w := servePanel(t, s, apiRequest(path, egressBody(s), session), 200)
		var got egressResult
		if json.Unmarshal(w.Body.Bytes(), &got) != nil || got.IP != "1.1.1.1" || got.ASN != "AS13335" ||
			got.Organization != "Example" || got.Country != "JP" || len(got.Types) != 1 || got.Types[0] != "住宅" ||
			got.CheckedAt <= 0 || got.Via != via || strings.Contains(w.Body.String(), "private") {
			t.Fatal("unexpected result or excess metadata")
		}
	}
	s.egress.fetch = localEgressFetch(t, origin, "")
	check("direct")
	startService(t, s)
	servePanel(t, s, apiRequest(path, body, session), 409)
	servePanel(t, s, apiRequest(path, egressBody(s), session), 503) // no registered mixed port
	var deny, authenticated atomic.Bool
	const secret = "test:密码 @%:value"
	wantAuth := "Basic " + base64.StdEncoding.EncodeToString([]byte("nas:"+secret))
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		tunnels.Add(1)
		expected := ""
		if authenticated.Load() {
			expected = wantAuth
		}
		if r.Method != "CONNECT" || r.Host != "ipnet.coffee:443" || r.Header.Get("Proxy-Authorization") != expected {
			t.Error("unexpected mixed-port destination or credentials")
			w.WriteHeader(407)
			return
		}
		if deny.Load() {
			w.WriteHeader(407)
			return
		}
		upstream, err := net.DialTimeout("tcp", origin.Listener.Addr().String(), 2*time.Second)
		if err != nil {
			t.Error(err)
			return
		}
		defer upstream.Close()
		conn, _, err := http.NewResponseController(w).Hijack()
		if err != nil {
			t.Error(err)
			return
		}
		defer conn.Close()
		_ = conn.SetDeadline(time.Now().Add(3 * time.Second))
		_, _ = io.WriteString(conn, "HTTP/1.1 200 Connection Established\r\n\r\n")
		go io.Copy(upstream, conn)
		_, _ = io.Copy(conn, upstream)
	}))
	defer proxy.Close()
	stop, err := s.StartChecks(proxy.Listener.Addr().(*net.TCPAddr).Port)
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	s.egress.fetch = localEgressFetch(t, origin, proxy.Listener.Addr().String())
	for _, mode := range []string{"rule", "global", "direct"} {
		if mode != s.cfg.Mode {
			commitAction(t, s, command{Action: "mode", Mode: mode})
		}
		check("proxy")
	}
	commitAction(t, s, proxyEdit(true, secret))
	authenticated.Store(true)
	check("proxy")
	commitAction(t, s, proxyEdit(false, ""))
	authenticated.Store(false)
	check("proxy")
	commitAction(t, s, proxyEdit(true, ""))
	authenticated.Store(true)
	deny.Store(true)
	w := servePanel(t, s, apiRequest(path, egressBody(s), session), 502)
	if !strings.Contains(w.Body.String(), "未改用 NAS 直连") ||
		strings.Contains(w.Body.String(), secret) || strings.Contains(w.Body.String(), wantAuth) ||
		calls.Load() != 6 || tunnels.Load() != 6 {
		t.Fatal("unexpected fallback, disclosure, or request count")
	}
	snapshot := servePanel(t, s, apiRequest("/api/state", "", session), 200)
	if strings.Contains(snapshot.Body.String(), "1.1.1.1") || strings.Contains(string(configBytes(t, s.file)), "1.1.1.1") {
		t.Fatal("query address leaked into the panel snapshot or configuration")
	}
	for err, message := range map[error]string{
		context.DeadlineExceeded: "超时",
		errEgressRateLimit:       "限流",
		errors.New("private"):    "查询失败",
	} {
		s.egress.fetch = func(context.Context, *http.Transport) (egressResult, error) {
			return egressResult{}, err
		}
		w := servePanel(t, s, apiRequest(path, egressBody(s), session), 502)
		if !strings.Contains(w.Body.String(), message) || strings.Contains(w.Body.String(), "private") {
			t.Error("missing safe error message")
		}
	}
}

func TestEgressStateChanges(t *testing.T) {
	dir := t.TempDir()
	s, core := serviceFixture(t, dir)
	session := adminLogin(t, s, strings.TrimSpace(string(configBytes(t, filepath.Join(dir, "admin-password.txt")))))
	s.egress.mixedPort = 7892
	const path = "/api/egress"
	before := egressBody(s)
	var count atomic.Int32
	synctest.Test(t, func(t *testing.T) {
		s.egress.fetch = func(ctx context.Context, _ *http.Transport) (egressResult, error) {
			count.Add(1)
			deadline, ok := ctx.Deadline()
			if !ok || time.Until(deadline) > 10*time.Second {
				t.Error("missing query deadline")
			}
			<-ctx.Done()
			if ctx.Err() != context.Canceled {
				t.Error("direct lookup continued across core start")
			}
			return egressResult{IP: "1.1.1.1"}, nil
		}
		a, b := httptest.NewRecorder(), httptest.NewRecorder()
		go s.ServeHTTP(a, apiRequest(path, before, session))
		go s.ServeHTTP(b, apiRequest(path, before, session))
		synctest.Wait()
		startService(t, s)
		synctest.Wait()
		for _, w := range []*httptest.ResponseRecorder{a, b} {
			if w.Code != 409 || strings.Contains(w.Body.String(), "1.1.1.1") {
				t.Error("stale result returned to a waiting dashboard")
			}
		}
	})
	servePanel(t, s, apiRequest(path, before, session), 409)
	before = egressBody(s)
	core.Close() // crash before panel observation
	servePanel(t, s, apiRequest(path, before, session), 409)
	s.sample(t.Context())
	servePanel(t, s, apiRequest(path, egressBody(s), session), 409) // never auto-switch to direct while recovering
	if count.Load() != 1 {
		t.Fatal("expected exactly one query")
	}
}

func TestEgressSharedAcrossDashboards(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s, _ := recoveryFixture(t)
		expires := time.Now().Add(lifetime)
		s.auth = &auth{consented: true, sessions: map[string]time.Time{"a": expires, "b": expires}}
		s.egress.mixedPort = 7892
		request := func(id string) *http.Request {
			return apiRequest("/api/egress", egressBody(s), &http.Cookie{Name: sessionName, Value: id})
		}
		var calls atomic.Int32
		release := make(chan struct{})
		s.egress.fetch = func(ctx context.Context, _ *http.Transport) (egressResult, error) {
			n := calls.Add(1)
			select {
			case <-ctx.Done():
				return egressResult{}, ctx.Err()
			case <-release:
				return egressResult{IP: fmt.Sprintf("203.0.113.%d", n)}, nil
			}
		}
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		a, b := httptest.NewRecorder(), httptest.NewRecorder()
		go s.ServeHTTP(a, request("a").WithContext(ctx))
		synctest.Wait()
		go s.ServeHTTP(b, request("b"))
		synctest.Wait()
		cancel() // The first dashboard closes while the second is still open.
		synctest.Wait()
		close(release)
		synctest.Wait()
		if calls.Load() != 1 || a.Body.Len() != 0 || b.Code != 200 || !strings.Contains(b.Body.String(), "203.0.113.1") {
			t.Fatal("request was duplicated, lost or sent to the disconnected dashboard")
		}
		time.Sleep(29 * time.Second)
		servePanel(t, s, request("unknown"), 401)
		if w := servePanel(t, s, request("a"), 200); w.Body.String() != b.Body.String() || calls.Load() != 1 {
			t.Fatal("a repeat visit should reuse the result including its original timestamp")
		}
		time.Sleep(time.Second)
		servePanel(t, s, request("b"), 200)
		if calls.Load() != 2 {
			t.Fatal("expired result reused")
		}
		commitAction(t, s, command{Action: "select", Name: "B"})
		w := servePanel(t, s, request("a"), 200)
		if calls.Load() != 3 || !strings.Contains(w.Body.String(), "203.0.113.3") {
			t.Fatal("node change reused the previous result")
		}
		time.Sleep(30 * time.Second)
		s.sample(t.Context())
		if s.egress.lookup != nil {
			t.Fatal("expired IP kept in memory without a dashboard open")
		}
		// Closing the last waiting tab must also stop the upstream request.
		var upstream context.Context
		s.egress.fetch = func(ctx context.Context, _ *http.Transport) (egressResult, error) {
			upstream = ctx
			<-ctx.Done()
			return egressResult{}, ctx.Err()
		}
		last, leave := context.WithCancel(t.Context())
		go s.ServeHTTP(httptest.NewRecorder(), request("a").WithContext(last))
		synctest.Wait()
		leave()
		synctest.Wait()
		if upstream == nil || upstream.Err() != context.Canceled || s.egress.lookup != nil {
			t.Fatal("no dashboard remains but the lookup was not cancelled")
		}
	})
}

func TestEgressBadResponses(t *testing.T) {
	for _, status := range []int{200, 302, 429, 500} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			var calls atomic.Int32
			srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				w.Header().Set("Location", "/unexpected")
				w.WriteHeader(status)
				fmt.Fprint(w, `{"ip":"1.1.1.1"}`+strings.Repeat(" ", 32<<10))
			}))
			defer srv.Close()
			_, err := localEgressFetch(t, srv, "")(t.Context(), &http.Transport{DisableKeepAlives: true})
			if err == nil || calls.Load() != 1 || errors.Is(err, errEgressRateLimit) != (status == 429) {
				t.Fatal("followed a redirect or accepted bad response")
			}
		})
	}
}

func TestEgressClassification(t *testing.T) {
	for _, raw := range []string{`not JSON`, `{}`, `{"ip":"localhost"}`, `{"ip":"127.0.0.1"}`, `{"ip":"::ffff:192.168.0.1"}`, `{"ip":"::1"}`, `{"ip":"100.64.1.2"}`, `{"ip":"fe80::1%en0"}`} {
		if _, err := parseEgress([]byte(raw)); err == nil {
			t.Error("invalid egress IP accepted")
		}
	}
	for kind, expected := range map[string]string{"residential": "住宅", "mobile": "移动网络", "datacenter": "机房", "tor": "Tor", "proxy": "代理", "vpn": "VPN", "future": "未知", "": "未知"} {
		data := fmt.Sprintf(`{"ip":"2606:4700:4700::1111","type":%q,"flags":{"datacenter":false},"network":{"org":"<script>alert(1)</script>","isp":"Residential ISP","asn":"13335"}}`, kind)
		got, err := parseEgress([]byte(data))
		if err != nil || len(got.Types) != 1 || got.Types[0] != expected || got.Organization != "Residential ISP" || got.ASN != "AS13335" {
			t.Errorf("incorrect classification or fallback for %q", kind)
		}
	}
	got, err := parseEgress([]byte(`{"ip":"1.1.1.1","network":{"org":"Name\nwith newline","as_name":"Example","asn":"AS123fake"}}`))
	if err != nil || got.ASN != "" || got.Organization != "Example" || got.Types[0] != "未知" {
		t.Error("invalid organization, ASN or invented classification")
	}
}
