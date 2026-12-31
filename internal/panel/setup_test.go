package panel

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func accountBody(name, password string) string {
	data, _ := json.Marshal(map[string]string{"username": name, "password": password})
	return string(data)
}

func checkAccountMode(t *testing.T, s *Panel, setup, named bool) {
	t.Helper()
	response := servePanel(t, s, apiRequest("/api/session", "", nil), 200)
	var status map[string]bool
	if json.Unmarshal(response.Body.Bytes(), &status) != nil || len(status) != 4 ||
		status["authenticated"] || status["consentRequired"] || status["setupRequired"] != setup ||
		status["usernameRequired"] != named || s.SetupRequired() != setup {
		t.Fatal("unexpected public account mode")
	}
}

func TestDockerSetupLifecycle(t *testing.T) {
	dir := t.TempDir()
	open := func() *Panel {
		t.Helper()
		s, err := New(dir, new(planStub))
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	s := open()
	checkAccountMode(t, s, true, true)
	const name = "小猫管理员"
	const pass = "example-only-initial"
	const next = "example-only-updated"
	body := accountBody(name, pass)
	for _, path := range []string{"/api/state", "/api/action", "/api/egress", "/api/password", "/api/consent"} {
		servePanel(t, s, apiRequest(path, "{}", nil), 401)
	}
	servePanel(t, s, apiRequest("/api/login", body, nil), 409)
	request := apiRequest("/api/setup", body, nil)
	request.Header.Set("Origin", "https://other.example.com")
	servePanel(t, s, request, 403)
	request = apiRequest("/api/setup", body, nil)
	request.Header.Del("X-MewBox")
	servePanel(t, s, request, 403)
	for _, invalid := range []string{"", " starts", "ends ", "not\nvalid", "a\u2029b", strings.Repeat("猫", 22)} {
		servePanel(t, s, apiRequest("/api/setup", accountBody(invalid, pass), nil), 400)
	}
	for _, invalid := range []string{"", "short", " " + pass, pass + "\n", pass + "\t!", strings.Repeat("密", 43)} {
		servePanel(t, s, apiRequest("/api/setup", accountBody(name, invalid), nil), 400)
	}
	servePanel(t, s, apiRequest("/api/setup", body+"{}", nil), 400)
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 0 {
		t.Fatal("uninitialized Docker volume should remain empty")
	}
	s = open()
	checkAccountMode(t, s, true, true)
	w := servePanel(t, s, apiRequest("/api/setup", body, nil), 200)
	cookies := w.Result().Cookies()
	if len(cookies) != 1 || !cookies[0].HttpOnly || !cookies[0].Secure || cookies[0].SameSite != http.SameSiteStrictMode ||
		cookies[0].Name != sessionName || cookies[0].Value == "" || cookies[0].Path != "/api/" {
		t.Fatal("setup should authenticate using the normal restricted session cookie")
	}
	session := cookies[0]
	if strings.Contains(w.Body.String(), name) || strings.Contains(w.Body.String(), pass) ||
		!strings.Contains(w.Body.String(), `"consentRequired":true`) {
		t.Fatal("setup response leaked credentials or skipped consent")
	}
	checkAccountMode(t, s, false, true)
	servePanel(t, s, apiRequest("/api/setup", accountBody("other", next), nil), 409)
	servePanel(t, s, apiRequest("/api/setup", body, session), 409)
	servePanel(t, s, apiRequest("/api/state", "", session), 403)
	path := filepath.Join(dir, "admin.json")
	if b := configBytes(t, path); bytes.Contains(b, []byte(pass)) {
		t.Fatal("plaintext password in verifier file")
	}
	if st, err := os.Stat(path); err != nil || st.Mode().Perm()&0077 != 0 {
		t.Fatal("verifier readable by another user")
	}
	if _, err := os.Stat(filepath.Join(dir, "admin-password.txt")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("unexpected plaintext bootstrap file")
	}
	servePanel(t, s, apiRequest("/api/consent", validConsentBody, session), 200)
	if state := servePanel(t, s, apiRequest("/api/state", "", session), 200); !bytes.Contains(state.Body.Bytes(), []byte(`"engine":"concord"`)) {
		t.Fatal("a new Docker installation should select Concord")
	}
	servePanel(t, s, apiRequest("/api/password", accountBody("other", next), session), 400)
	servePanel(t, s, apiRequest("/api/password", passBody(next), session), 200)
	servePanel(t, s, apiRequest("/api/state", "", session), 401)

	s = open()
	checkAccountMode(t, s, false, true)
	servePanel(t, s, apiRequest("/api/setup", body, nil), 409)
	for _, invalid := range []string{body, passBody(next), accountBody("other", next)} {
		w = servePanel(t, s, apiRequest("/api/login", invalid, nil), 401)
		if !strings.Contains(w.Body.String(), "管理员账号或密码有误") || len(w.Result().Cookies()) != 0 {
			t.Fatal("incorrect credentials revealed which field was wrong or created a session")
		}
	}
	w = servePanel(t, s, apiRequest("/api/login", accountBody(name, next), nil), 200)
	state := servePanel(t, s, apiRequest("/api/state", "", w.Result().Cookies()[0]), 200)
	if strings.Contains(state.Body.String(), name) || strings.Contains(state.Body.String(), next) {
		t.Fatal("administrator credentials in shared snapshot")
	}
}

func TestDockerSetupConcurrent(t *testing.T) {
	dir := t.TempDir()
	s, err := New(dir, new(planStub))
	if err != nil {
		t.Fatal(err)
	}
	start := make(chan struct{})
	responses := make(chan *httptest.ResponseRecorder, 2)
	for _, name := range []string{"first", "second"} {
		go func() {
			w := httptest.NewRecorder()
			r := apiRequest("/api/setup", accountBody(name, "setup-only-test"), nil)
			<-start
			s.ServeHTTP(w, r)
			responses <- w
		}()
	}
	close(start)
	a, b := <-responses, <-responses
	if b.Code == 200 {
		a, b = b, a
	}
	if a.Code != 200 || len(a.Result().Cookies()) != 1 || b.Code != 409 || len(b.Result().Cookies()) != 0 {
		t.Fatal("expected exactly one authenticated installer")
	}
	var key verifier
	if json.Unmarshal(configBytes(t, filepath.Join(dir, "admin.json")), &key) != nil || key.Username == "" || key.Username != s.auth.key.Username {
		t.Fatal("inconsistent published administrator")
	}
}

func TestDockerSetupProtectsPriorData(t *testing.T) {
	for _, filename := range []string{"config.json", "consent.json", "proxy-password.txt", "admin.json", "admin-password.txt"} {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, filename), []byte("{}"), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := New(dir, new(planStub)); err == nil {
			t.Fatalf("orphaned %s allowed fresh setup", filename)
		}
	}
	dir := t.TempDir()
	s, err := New(dir, new(planStub))
	if err != nil {
		t.Fatal(err)
	}
	const existing = "existing-wizard-password"
	if err := InitAdmin(dir, strings.NewReader(existing)); err != nil {
		t.Fatal(err)
	}
	// Another installer won the race after this instance checked the directory.
	body := accountBody("other", "example-only-new")
	w := servePanel(t, s, apiRequest("/api/setup", body, nil), 500)
	if len(w.Result().Cookies()) != 0 {
		t.Fatal("failed setup issued a cookie")
	}
	native, err := NewNative(dir, new(planStub), 7890)
	if err != nil {
		t.Fatal(err)
	}
	legacy, err := New(dir, new(planStub))
	if err != nil {
		t.Fatal(err)
	}
	text, _ := serviceFixture(t, t.TempDir())
	for _, p := range []*Panel{native, legacy, text} {
		checkAccountMode(t, p, false, false)
		servePanel(t, p, apiRequest("/api/setup", body, nil), 409)
	}
	loginOnly(t, native, existing)
}
