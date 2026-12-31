package panel

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/iotest"
)

func TestInitAdminRejectsInvalidInput(t *testing.T) {
	dir := t.TempDir()
	for _, pass := range []string{
		"", "12345678901", strings.Repeat("密", 43), strings.Repeat("a", 129),
		" spaces-at-start", "spaces-at-end ", "no-trailing-newline\n",
		"no\rnewlines-at-all", "no\nmultiple-lines", "no\ttab-character",
		"embedded\x00nul", "embedded\x7fdel", "unicode\u0085control",
		"unicode\u2028separator", "unicode\u2029separator", "invalid\xffutf8",
	} {
		if err := InitAdmin(dir, strings.NewReader(pass)); err == nil || pass != "" && strings.Contains(err.Error(), pass) {
			t.Fatal("invalid password was accepted or echoed")
		}
	}
	if err := InitAdmin(dir, iotest.ErrReader(errors.New("private-reader-error"))); err == nil || strings.Contains(err.Error(), "private-reader-error") {
		t.Fatal("stdin error was ignored or echoed")
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 0 {
		t.Fatal("invalid input left files behind")
	}
}

func TestNativeRequiresInitializedAdmin(t *testing.T) {
	dir := t.TempDir()
	for _, port := range []int{0, 1023, 65536, 17890} {
		if _, err := NewNative(dir, new(planStub), port); err == nil {
			t.Fatal("uninitialized native instance started")
		}
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 0 {
		t.Fatal("native startup generated fallback credentials")
	}
	for _, filename := range []string{"admin-password.txt", "admin.json"} {
		path := filepath.Join(dir, filename)
		const existing = "existing-credential"
		if err := os.WriteFile(path, []byte(existing), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := NewNative(dir, new(planStub), 17890); err == nil {
			t.Fatal("native startup accepted a plaintext bootstrap or malformed verifier")
		}
		if InitAdmin(dir, strings.NewReader("replacement-password")) == nil || string(configBytes(t, path)) != existing {
			t.Fatal("initialization replaced preexisting credentials")
		}
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink("missing-target", filepath.Join(dir, "admin.json")); err != nil {
		t.Fatal(err)
	}
	if InitAdmin(dir, strings.NewReader("replacement-password")) == nil {
		t.Fatal("initialization replaced a dangling symlink")
	}
}

func TestInitAdminConcurrent(t *testing.T) {
	dir := t.TempDir()
	start := make(chan struct{})
	result := make(chan string, 2)
	for _, pass := range []string{strings.Repeat("a", 128), strings.Repeat("b", 128)} {
		go func() {
			<-start
			if InitAdmin(dir, strings.NewReader(pass)) != nil {
				result <- ""
			} else {
				result <- pass
			}
		}()
	}
	close(start)
	a, b := <-result, <-result
	if (a == "") == (b == "") {
		t.Fatal("expected exactly one successful installer")
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 1 || entries[0].Name() != "admin.json" {
		t.Fatal("unexpected plaintext, temporary files or missing verifier")
	}
	info, err := entries[0].Info()
	if err != nil || info.Mode().Perm()&0077 != 0 {
		t.Fatal("administrator verifier is not private")
	}
	var saved verifier
	raw := configBytes(t, filepath.Join(dir, "admin.json"))
	winner := a + b
	if json.Unmarshal(raw, &saved) != nil || len(saved.Salt) < 16 || !bytes.Equal(saved.Digest, derive(winner, saved.Salt)) || bytes.Contains(raw, []byte(winner)) {
		t.Fatal("verifier did not match the successful installation")
	}
}

func TestNativeAdminAndAddress(t *testing.T) {
	dir := t.TempDir()
	const initial = "设置密码" // exactly 12 UTF-8 bytes
	if err := InitAdmin(dir, strings.NewReader(initial)); err != nil {
		t.Fatal(err)
	}
	s, err := NewNative(dir, new(planStub), 17890)
	if err != nil {
		t.Fatal(err)
	}
	session := adminLogin(t, s, initial)
	checkState := func(wantPort int, wantHost string) {
		t.Helper()
		resp := servePanel(t, s, apiRequest("/api/state", "", session), 200)
		var state struct {
			NativePort, Port int
			Host             string
			Engine           string
		}
		if json.Unmarshal(resp.Body.Bytes(), &state) != nil || state.NativePort != wantPort || state.Port != wantPort || state.Host != wantHost {
			t.Fatal("native API diverged from the actual listener")
		}
		if state.Engine != "concord" {
			t.Fatal("a new native installation should default to Concord and retain it across port changes")
		}
	}
	checkState(17890, "")
	address := func(port, code int) {
		t.Helper()
		body := fmt.Sprintf(`{"action":"address","revision":%d,"host":"192.168.0.9","port":%d}`, s.cfg.Revision, port)
		resp := servePanel(t, s, apiRequest("/api/action", body, session), code)
		if strings.Contains(resp.Body.String(), "/data") || strings.Contains(resp.Body.String(), "Docker") {
			t.Fatal("native API returned a container-specific message")
		}
	}
	revision := s.cfg.Revision
	address(28990, 400)
	if s.cfg.Revision != revision {
		t.Fatal("invalid address edit changed the revision")
	}
	checkState(17890, "")
	address(17890, 200)
	checkState(17890, "192.168.0.9")
	next := "new-admin-password"
	servePanel(t, s, apiRequest("/api/password", passBody(next), session), 200)
	servePanel(t, s, apiRequest("/api/state", "", session), 401)
	if InitAdmin(dir, strings.NewReader(initial)) == nil {
		t.Fatal("installer reset the changed password")
	}
	s, err = NewNative(dir, new(planStub), 27890)
	if err != nil {
		t.Fatal(err)
	}
	session = adminLogin(t, s, next)
	checkState(27890, "192.168.0.9")
	address(17890, 400)
	address(27890, 200)
	s.file = filepath.Join(s.file, "not-a-directory")
	address(27890, 400)
	checkState(27890, "192.168.0.9")

	if _, err := os.Stat(filepath.Join(dir, "admin-password.txt")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("unexpected plaintext administrator credential")
	}
	container, err := New(dir, new(planStub))
	if err != nil {
		t.Fatal(err)
	}
	if container.view()["nativePort"] != 0 || container.view()["port"] != 27890 {
		t.Fatal("port override leaked into the mapped-port mode")
	}
	commitAction(t, container, command{Action: "address", Port: 8899})
	if container.view()["port"] != 8899 {
		t.Fatal("mapped port was not editable")
	}
}
