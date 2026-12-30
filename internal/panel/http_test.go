package panel

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const panelOrigin = "https://nas.example.com:8443"

func apiRequest(path, body string, session *http.Cookie) *http.Request {
	method := "POST"
	if path == "/api/state" || path == "/api/session" {
		method = "GET"
	}
	req := httptest.NewRequest(method, panelOrigin+path, strings.NewReader(body))
	req.RemoteAddr = "192.0.2.1:41123"
	req.Header.Set("Origin", panelOrigin)
	req.Header.Set("Sec-Fetch-Site", "same-origin")
	req.Header.Set("X-MewBox", "panel")
	req.Header.Set("Content-Type", "application/json; charset=utf-8")
	if session != nil {
		req.AddCookie(session)
	}
	return req
}

func servePanel(t *testing.T, s *Panel, req *http.Request, code int) *httptest.ResponseRecorder {
	t.Helper()
	w := httptest.NewRecorder()
	s.ServeHTTP(w, req)
	if w.Code != code || !json.Valid(w.Body.Bytes()) {
		t.Fatalf("%s %s returned HTTP %d, expected a JSON response with HTTP %d", req.Method, req.URL.Path, w.Code, code)
	}
	if w.Header().Get("Cache-Control") != "no-store" || w.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatal("API response does not protect sensitive state")
	}
	return w
}

func passBody(password string) string {
	body, _ := json.Marshal(map[string]string{"password": password})
	return string(body)
}
func adminLogin(t *testing.T, s *Panel, pass string) *http.Cookie {
	t.Helper()
	c, pending := loginOnly(t, s, pass)
	if pending {
		servePanel(t, s, apiRequest("/api/consent", validConsentBody, c), 200)
	}
	return c
}

func loginOnly(t *testing.T, s *Panel, pass string) (*http.Cookie, bool) {
	t.Helper()
	w := servePanel(t, s, apiRequest("/api/login", passBody(pass), nil), 200)
	cookies := w.Result().Cookies()
	if len(cookies) != 1 {
		t.Fatal("expected exactly one session cookie")
	}
	c := cookies[0]
	if c.Name != sessionName || c.Value == "" || !c.HttpOnly || !c.Secure || c.SameSite != http.SameSiteStrictMode || c.Path != "/api/" || c.MaxAge <= 0 {
		t.Fatal("incorrect session cookie restrictions")
	}
	if strings.Contains(w.Body.String(), pass) || strings.Contains(w.Body.String(), c.Value) {
		t.Fatal("login exposed credentials in its response")
	}
	var access struct {
		OK              bool
		ConsentRequired *bool
	}
	if json.Unmarshal(w.Body.Bytes(), &access) != nil || !access.OK || access.ConsentRequired == nil {
		t.Fatal("missing access status after login")
	}
	return c, *access.ConsentRequired
}

func TestPanelHTTPAuthentication(t *testing.T) {
	dir := t.TempDir()
	s, _ := serviceFixture(t, dir)
	bootPath := filepath.Join(dir, "admin-password.txt")
	boot := strings.TrimSpace(string(configBytes(t, bootPath)))
	legacyPath := filepath.Join(dir, "proxy-password.txt")
	if _, err := os.Stat(legacyPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("fresh installation must not create proxy credentials")
	}
	const proxy = "obsolete-proxy-secret"
	if err := os.WriteFile(legacyPath, []byte(proxy), 0600); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"/api/state", "/api/password", "/api/logout", "/api/proxy-password", "/api/action", "/api/delay"} {
		servePanel(t, s, apiRequest(path, "{}", nil), 401)
	}
	servePanel(t, s, apiRequest("/api/login", passBody(proxy), nil), 401)
	a, b := adminLogin(t, s, boot), adminLogin(t, s, boot)
	if a.Value == b.Value {
		t.Fatal("two logins shared the same session")
	}
	state := servePanel(t, s, apiRequest("/api/state", "", a), 200)
	if strings.Contains(state.Body.String(), proxy) || strings.Contains(state.Body.String(), boot) {
		t.Fatal("state leaked a password")
	}
	servePanel(t, s, apiRequest("/api/proxy-password", "{}", a), 404)
	servePanel(t, s, apiRequest("/api/password", passBody("too-short"), a), 400)
	const next = "Test-only-new-admin-2026"
	changed := servePanel(t, s, apiRequest("/api/password", passBody(next), a), 200)
	if cc := changed.Result().Cookies(); len(cc) != 1 || cc[0].MaxAge >= 0 {
		t.Fatal("old cookie not expired")
	}
	for _, session := range []*http.Cookie{a, b} {
		servePanel(t, s, apiRequest("/api/state", "", session), 401)
	}
	if _, err := os.Stat(bootPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("initial plaintext password was retained")
	}
	if strings.Contains(string(configBytes(t, filepath.Join(dir, "admin.json"))), next) {
		t.Fatal("new password stored in plaintext")
	}

	restarted, _ := serviceFixture(t, dir)
	servePanel(t, restarted, apiRequest("/api/login", passBody(boot), nil), 401)
	c := adminLogin(t, restarted, next)
	servePanel(t, restarted, apiRequest("/api/logout", "{}", c), 200)
	servePanel(t, restarted, apiRequest("/api/state", "", c), 401)
	servePanel(t, restarted, apiRequest("/api/login", passBody(proxy), nil), 401)
	if string(configBytes(t, legacyPath)) != proxy {
		t.Fatal("management password change modified an unused legacy file")
	}
}

func TestPanelHTTPOriginAndBody(t *testing.T) {
	s, _ := serviceFixture(t, t.TempDir())
	for _, origin := range []string{"null", "https://other.example.com:8443", "https://nas.example.com:8444", "https://someone@nas.example.com:8443", "https://nas.example.com:8443/path", "https://nas.example.com:8443?bad=1"} {
		req := apiRequest("/api/login", "{}", nil)
		req.Header.Set("Origin", origin)
		servePanel(t, s, req, 403)
	}
	req := apiRequest("/api/login", "{}", nil)
	req.Header.Del("X-MewBox")
	servePanel(t, s, req, 403)
	req = apiRequest("/api/login", "{}", nil)
	req.Header.Set("Sec-Fetch-Site", "cross-site")
	servePanel(t, s, req, 403)
	req = apiRequest("/api/login", "{}", nil)
	req.Header.Set("Content-Type", "text/plain")
	servePanel(t, s, req, 415)
	for _, body := range []string{`{"password":`, `{"password":"x","unknown":1}`, `{} {}`, passBody(strings.Repeat("x", 5000))} {
		servePanel(t, s, apiRequest("/api/login", body, nil), 400)
	}
}

func TestPanelHTTPLoginLimit(t *testing.T) {
	dir := t.TempDir()
	s, _ := serviceFixture(t, dir)
	pass := strings.TrimSpace(string(configBytes(t, filepath.Join(dir, "admin-password.txt"))))
	// Start near the threshold so this test exercises real password checks
	// without repeating the expensive password derivation six times.
	s.auth.failures["192.0.2.1"] = attempts{until: time.Now().Add(time.Minute), count: 5}
	servePanel(t, s, apiRequest("/api/login", passBody("wrong"), nil), 401)
	blocked := apiRequest("/api/login", passBody(pass), nil)
	blocked.RemoteAddr = "192.0.2.1:55000"
	if len(servePanel(t, s, blocked, 429).Result().Cookies()) != 0 {
		t.Fatal("rate-limited request created a session")
	}
	other := apiRequest("/api/login", passBody(pass), nil)
	other.RemoteAddr = "192.0.2.2:55000"
	servePanel(t, s, other, 200)
	s.auth.failures["192.0.2.1"] = attempts{until: time.Now().Add(-time.Second), count: 6}
	session := adminLogin(t, s, pass)
	s.auth.sessions[session.Value] = time.Now().Add(-time.Second)
	servePanel(t, s, apiRequest("/api/state", "", session), 401)
}

type httpProbeStub struct {
	*planStub
	timeout int
	onProbe func() (int, error)
}

func (r *httpProbeStub) Delay(_ context.Context, _ string, timeout int) (int, error) {
	r.timeout = timeout
	return r.onProbe()
}

func TestPanelHTTPRevisionAndDelay(t *testing.T) {
	s, r := serviceFixture(t, t.TempDir())
	startService(t, s)
	// Authentication is exercised separately. Use an in-memory session for
	// revision and probe behavior, including updates during a pending probe.
	session := &http.Cookie{Name: sessionName, Value: "test-session"}
	s.auth.sessions[session.Value] = time.Now().Add(time.Minute)
	servePanel(t, s, apiRequest("/api/consent", validConsentBody, session), 200)
	rev := s.cfg.Revision
	change := fmt.Sprintf(`{"action":"select","name":"B","revision":%d}`, rev)
	servePanel(t, s, apiRequest("/api/action", change, session), 200)
	servePanel(t, s, apiRequest("/api/action", change, session), 409)
	if r.selections != 1 || r.plan.Selected != "B" {
		t.Fatal("stale request affected active selection")
	}
	probe := func(name string, revision int64, code int) int {
		t.Helper()
		body := fmt.Sprintf(`{"name":%q,"revision":%d}`, name, revision)
		w := servePanel(t, s, apiRequest("/api/delay", body, session), code)
		var result struct{ Delay int }
		if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
			t.Fatal(err)
		}
		return result.Delay
	}
	probe("B", rev, 409)
	probe("unknown", s.cfg.Revision, 409)
	if len(s.delays) != 0 {
		t.Fatal("invalid probe modified cached delays")
	}
	if probe("B", s.cfg.Revision, 200) != 12 || s.delays["B"].Delay != 12 {
		t.Fatal("probe result was not cached")
	}
	stub := &httpProbeStub{planStub: r}
	s.core = stub
	stub.onProbe = func() (int, error) { return 0, errors.New("timeout") }
	if probe("A", s.cfg.Revision, 200) != -1 || s.delays["A"].Delay != -1 {
		t.Fatal("failed probe did not report an unavailable delay")
	}
	stub.onProbe = func() (int, error) {
		commitAction(t, s, command{Action: "favorite", Name: "B"})
		return 99, nil
	}
	probe("B", s.cfg.Revision, 409)
	if s.delays["B"].Delay == 99 {
		t.Fatal("a stale probe overwrote the new revision")
	}
	commitAction(t, s, command{Action: "stop"})
	probe("B", s.cfg.Revision, 409)
}
