package panel

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"mewbox/internal/kernel"
)

func proxyEdit(enabled bool, password string) command {
	return command{Action: "proxy.auth", Enabled: &enabled, Password: password}
}

func TestProxyAuthAPI(t *testing.T) {
	dir := t.TempDir()
	const legacy = "unused-legacy-password"
	if err := os.WriteFile(filepath.Join(dir, "proxy-password.txt"), []byte(legacy), 0600); err != nil {
		t.Fatal(err)
	}
	s, core := serviceFixture(t, dir)
	admin := strings.TrimSpace(string(configBytes(t, filepath.Join(dir, "admin-password.txt"))))
	const proxy = "local:专用 password"
	off, on := proxyEdit(false, ""), proxyEdit(true, proxy)
	v := s.view()
	if s.ProxyAuthEnabled() || v["proxyAuth"] != false || v["hasProxyPassword"] != false {
		t.Fatal("must not implicitly activate or reuse legacy credentials")
	}
	session := adminLogin(t, s, admin)
	rev := s.cfg.Revision
	post := func(q command, status int) {
		t.Helper()
		if q.Revision == 0 {
			q.Revision = rev
		}
		body, err := json.Marshal(q)
		if err != nil {
			t.Fatal(err)
		}
		w := servePanel(t, s, apiRequest("/api/action", string(body), session), status)
		for _, value := range []string{legacy, admin, proxy, "proxy-password", `"ProxyPassword"`, `"password"`} {
			if strings.Contains(w.Body.String(), value) {
				t.Fatal("API exposed proxy or management credentials")
			}
		}
		if status == 200 {
			rev++
		}
		if s.cfg.Revision != rev {
			t.Fatal("unexpected revision")
		}
	}
	for _, q := range []command{
		{Action: "proxy.auth"},
		{Action: "logs.clear", Password: proxy},
		{Action: "sub.save", Password: proxy, Name: "Test", URL: testFeed},
		proxyEdit(false, proxy), proxyEdit(true, ""), proxyEdit(true, admin),
		proxyEdit(true, "1234567"), proxyEdit(true, " test-value"), proxyEdit(true, "test-value "),
		proxyEdit(true, "break\nline"), proxyEdit(true, "break\u2028line"), proxyEdit(true, "break\u2029line"),
		proxyEdit(true, strings.Repeat("猫", 43)),
	} {
		post(q, 400)
	}
	if _, err := os.Stat(s.file); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("invalid input changed the saved configuration")
	}
	post(on, 200)
	if v := s.view(); !s.ProxyAuthEnabled() || v["proxyAuth"] != true || v["hasProxyPassword"] != true || core.activations != 0 {
		t.Fatal("changing the credentials started a stopped proxy or did not update flags")
	}
	if st, err := os.Stat(s.file); err != nil || st.Mode().Perm()&0077 != 0 {
		t.Fatal("configuration is not private")
	}
	stale := off
	stale.Revision = rev - 1
	post(stale, 409)
	servePanel(t, s, apiRequest("/api/proxy-password", "{}", session), 404)
	servePanel(t, s, apiRequest("/api/login", passBody(proxy), nil), 401)
	servePanel(t, s, apiRequest("/api/password", passBody(proxy), session), 400)
	post(off, 200)
	s, _ = serviceFixture(t, dir)
	session = adminLogin(t, s, admin)
	if v := s.view(); s.ProxyAuthEnabled() || v["proxyAuth"] != false || v["hasProxyPassword"] != true {
		t.Fatal("disabling should keep the saved password without requiring it")
	}
	post(proxyEdit(true, ""), 200)
	if !s.cfg.ProxyAuth || s.cfg.ProxyPassword != proxy {
		t.Fatal("did not reuse the saved proxy password")
	}
	// Corrupted credentials must not downgrade a protected proxy on restart.
	s.cfg.ProxyPassword = ""
	raw, err := json.Marshal(s.cfg)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(s.file, raw, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = New(dir, core); err == nil {
		t.Fatal("opened configuration with missing required credentials")
	}
}

func TestProxyAuthRuntime(t *testing.T) {
	dir := t.TempDir()
	s, r := serviceFixture(t, dir)
	startService(t, s)
	const secret = "first-test-secret"
	const replacement = "second-test-secret"
	assertAuth := func(want string) {
		t.Helper()
		if r.pid == 0 || r.plan.Auth != want || r.plan.Nodes[0]["password"] != "private-password" {
			t.Fatal("unexpected inbound authentication or changed upstream credentials")
		}
	}
	assertAuth("")
	s.lastCheck, s.lastClient, s.lastProtocol = 123, "127.0.0.1", "HTTP"
	commitAction(t, s, proxyEdit(true, secret))
	assertAuth("nas:" + secret)
	if s.lastCheck != 0 || s.lastClient != "" || s.lastProtocol != "" {
		t.Fatal("device check still refers to obsolete credentials")
	}
	commitAction(t, s, command{Action: "engine", Engine: kernel.Concord})
	assertAuth("nas:" + secret)
	commitAction(t, s, proxyEdit(true, replacement))
	assertAuth("nas:" + replacement)
	setAutoStart(t, s, true)
	r.Close()
	s, r = serviceFixture(t, dir)
	s.Restore(t.Context())
	assertAuth("nas:" + replacement)
	commitAction(t, s, proxyEdit(false, ""))
	assertAuth("")
	r.Close()
	s.sample(t.Context())
	if s.recovery.next.IsZero() {
		t.Fatal("no scheduled recovery")
	}
	commitAction(t, s, proxyEdit(true, ""))
	if r.pid != 0 || s.recovery.next.IsZero() {
		t.Fatal("enabling during recovery forced or canceled a retry")
	}
	s.recovery.next = time.Now()
	s.retry(t.Context())
	assertAuth("nas:" + replacement)
}

func TestProxyAuthRollback(t *testing.T) {
	s, r := serviceFixture(t, t.TempDir())
	startService(t, s)
	const committed = "keep-this-password"
	const rejected = "never-log-secret"
	commitAction(t, s, proxyEdit(true, committed))
	rev, file := s.cfg.Revision, s.file
	original := configBytes(t, file)
	for _, q := range []command{proxyEdit(true, rejected), proxyEdit(false, "")} {
		q.Revision = rev
		if q.Password != "" {
			r.activateErr = errors.New(rejected)
		} else {
			s.file = filepath.Join(file, "not-a-directory")
		}
		err := s.apply(t.Context(), q)
		if err == nil || strings.Contains(err.Error(), rejected) || s.cfg.Revision != rev ||
			!s.cfg.ProxyAuth || r.pid == 0 || r.plan.Auth != "nas:"+committed ||
			!bytes.Equal(configBytes(t, file), original) {
			t.Fatal("failure lost the original proxy credentials, changed persistence or leaked a secret")
		}
		public, err := json.Marshal(s.view())
		if err != nil || bytes.Contains(public, []byte(rejected)) || bytes.Contains(public, []byte(committed)) {
			t.Fatal("credentials leaked in the public snapshot or logs")
		}
	}
}
