package panel

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const validConsentBody = `{"phrase":"我知道需要自备节点"}`

func checkSession(t *testing.T, s *Panel, c *http.Cookie, authenticated, pending bool) {
	t.Helper()
	w := servePanel(t, s, apiRequest("/api/session", "", c), 200)
	var session map[string]bool
	if json.Unmarshal(w.Body.Bytes(), &session) != nil || len(session) != 4 ||
		session["authenticated"] != authenticated || session["consentRequired"] != pending ||
		session["setupRequired"] || session["usernameRequired"] {
		t.Fatal("wrong session or consent status")
	}
}

func TestConsentRequiresAdministrator(t *testing.T) {
	dir := t.TempDir()
	s, _ := serviceFixture(t, dir)
	password := strings.TrimSpace(string(configBytes(t, filepath.Join(dir, "admin-password.txt"))))
	path := filepath.Join(dir, "consent.json")
	checkSession(t, s, nil, false, false)
	servePanel(t, s, apiRequest("/api/consent", validConsentBody, nil), 401)
	c, pending := loginOnly(t, s, password)
	if !pending {
		t.Fatal("fresh installation bypassed consent")
	}
	checkSession(t, s, c, true, true)
	for _, path := range []string{"/api/state", "/api/password", "/api/proxy-password", "/api/action", "/api/delay", "/api/egress"} {
		servePanel(t, s, apiRequest(path, "{}", c), 403)
	}
	for _, body := range []string{
		`{}`, `{"phrase":true}`, `{"phrase":"我同意"}`, `{"phrase":"我知道需要自备节点 "}`,
		`{"phrase":"我知道需要自备节点","extra":1}`, validConsentBody + "{}",
	} {
		servePanel(t, s, apiRequest("/api/consent", body, c), 400)
	}
	cross := apiRequest("/api/consent", validConsentBody, c)
	cross.Header.Set("Origin", "https://other.example.com")
	servePanel(t, s, cross, 403)
	servePanel(t, s, apiRequest("/api/logout", "{}", c), 200)
	checkSession(t, s, c, false, false)
	servePanel(t, s, apiRequest("/api/consent", validConsentBody, c), 401)
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("unsigned or declined consent persisted")
	}

	a, pending := loginOnly(t, s, password)
	if !pending {
		t.Fatal("logout accepted the notice")
	}
	b, _ := loginOnly(t, s, password)
	checkSession(t, s, b, true, true)
	rev := s.cfg.Revision
	servePanel(t, s, apiRequest("/api/consent", validConsentBody, a), 200)
	checkSession(t, s, a, true, false)
	checkSession(t, s, b, true, false)
	servePanel(t, s, apiRequest("/api/state", "", b), 200)
	servePanel(t, s, apiRequest("/api/consent", validConsentBody, b), 200)
	servePanel(t, s, apiRequest("/api/state", "", nil), 401)
	servePanel(t, s, apiRequest("/api/consent", validConsentBody, nil), 401)
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm()&0077 != 0 || string(configBytes(t, path)) != `{"version":1}` ||
		s.cfg.Revision != rev {
		t.Fatal("expected only a private version marker, without any proxy edit")
	}

	const next = "new-admin-password"
	servePanel(t, s, apiRequest("/api/password", passBody(next), a), 200)
	restarted, _ := serviceFixture(t, dir)
	checkSession(t, restarted, b, false, false)
	fresh, pending := loginOnly(t, restarted, next)
	if pending {
		t.Fatal("password change or restart lost consent")
	}
	servePanel(t, restarted, apiRequest("/api/state", "", fresh), 200)
}

func TestConsentMarkerErrors(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "consent.json")
	for _, raw := range []string{"", "bad", `{"version":0}`, `{"version":2}`, `{"version":1} extra`} {
		if err := os.WriteFile(path, []byte(raw), 0600); err != nil {
			t.Fatal(err)
		}
		if hasConsent(dir) {
			t.Fatal("invalid or different notice version unlocked management")
		}
	}
	s, _ := serviceFixture(t, dir)
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(path, 0700); err != nil {
		t.Fatal(err)
	}
	c := &http.Cookie{Name: sessionName, Value: "test-session"}
	s.auth.sessions[c.Value] = time.Now().Add(time.Minute)
	servePanel(t, s, apiRequest("/api/consent", validConsentBody, c), 500)
	checkSession(t, s, c, true, true)
	servePanel(t, s, apiRequest("/api/state", "", c), 403)
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	servePanel(t, s, apiRequest("/api/consent", validConsentBody, c), 200)
	checkSession(t, s, c, true, false)
}

func TestConcurrentConsent(t *testing.T) {
	dir := t.TempDir()
	expiry := time.Now().Add(time.Minute)
	s := &Panel{auth: &auth{dir: dir, sessions: map[string]time.Time{"a": expiry, "b": expiry}}}
	start := make(chan struct{})
	codes := make(chan int, 2)
	for _, token := range []string{"a", "b"} {
		go func() {
			r := apiRequest("/api/consent", validConsentBody, &http.Cookie{Name: sessionName, Value: token})
			w := httptest.NewRecorder()
			<-start
			s.ServeHTTP(w, r)
			codes <- w.Code
		}()
	}
	close(start)
	a, b := <-codes, <-codes
	if a != 200 || b != 200 || !hasConsent(dir) {
		t.Fatal("concurrent confirmations must be idempotent")
	}
}

func TestConsentUpgradeKeepsProxyRunning(t *testing.T) {
	dir := t.TempDir()
	old, _ := serviceFixture(t, dir)
	startService(t, old)
	setAutoStart(t, old, true)
	s, r := serviceFixture(t, dir)
	s.Restore(t.Context())
	pid, rev := r.pid, s.cfg.Revision
	if pid == 0 || hasConsent(dir) {
		t.Fatal("upgrade failed to restore the prior proxy without assuming acceptance")
	}
	c := &http.Cookie{Name: sessionName, Value: "upgraded-admin"}
	s.auth.sessions[c.Value] = time.Now().Add(time.Minute)
	servePanel(t, s, apiRequest("/api/action", `{"action":"stop"}`, c), 403)
	servePanel(t, s, apiRequest("/api/logout", "{}", c), 200)
	if r.pid != pid || s.cfg.Revision != rev || hasConsent(dir) {
		t.Fatal("declining on upgrade must leave proxy and consent unchanged")
	}
}

func TestLocalizedConsentPhrases(t *testing.T) {
	for _, phrase := range []string{"我知道需要自备节点", "我知道需要自備節點", "I need my own nodes", "ノードは自分で用意します", "노드는 직접 준비합니다"} {
		if !acceptedPhrase(phrase) || acceptedPhrase(phrase+" ") || acceptedPhrase("") {
			t.Fatalf("invalid phrase matching for %q", phrase)
		}
	}
}
