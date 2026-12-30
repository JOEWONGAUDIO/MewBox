package main

import (
	"bytes"
	"context"
	"errors"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestConfiguredPorts(t *testing.T) {
	t.Setenv("FPK_NATIVE", "1")
	t.Setenv("LISTEN_LAN", "1")
	for _, tt := range []struct {
		web, mixed string
		valid      bool
	}{
		{"", "", true}, {"1024", "65535", true}, {"65535", "1024", true},
		{"0", "7890", false}, {"8080", "1023", false}, {"1023", "7890", false},
		{"7890", "7890", false}, {"65536", "7890", false}, {"8080", "65536", false},
		{"abc", "7890", false}, {"8080", "127.0.0.1:7890", false},
	} {
		t.Setenv("WEB_PORT", tt.web)
		t.Setenv("MIXED_PORT", tt.mixed)
		ports, err := configuredPorts()
		if (err == nil) != tt.valid || !ports.native || !ports.lan {
			t.Fatalf("native ports %q/%q: %v", tt.web, tt.mixed, err)
		}
	}
	t.Setenv("FPK_NATIVE", "")
	t.Setenv("LISTEN_LAN", "")
	t.Setenv("WEB_PORT", "80")
	t.Setenv("MIXED_PORT", "443")
	if p, err := configuredPorts(); err != nil || p.native || p.lan || p.web != 80 || p.mixed != 443 {
		t.Fatal("ordinary service port handling changed")
	}
}

func reserveNativePorts(t *testing.T) (net.Listener, net.Listener) {
	t.Helper()
	t.Setenv("FPK_NATIVE", "1")
	t.Setenv("LISTEN_LAN", "")
	open := func(name string) net.Listener {
		ln, err := net.Listen("tcp4", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { ln.Close() })
		t.Setenv(name, strconv.Itoa(ln.Addr().(*net.TCPAddr).Port))
		return ln
	}
	return open("WEB_PORT"), open("MIXED_PORT")
}

func TestCheckPorts(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "not-created")
	t.Setenv("DATA_DIR", dir)
	web, mixed := reserveNativePorts(t)
	check := func(conflict string) {
		t.Helper()
		err := run(t.Context(), []string{"check-ports"})
		if conflict == "" && err != nil || conflict != "" && (err == nil || !strings.Contains(err.Error(), conflict)) {
			t.Fatalf("expected conflict %q, got %v", conflict, err)
		}
	}
	check("WEB_PORT")
	t.Setenv("FPK_PROBE_ONLY", "mixed")
	check("MIXED_PORT")
	web.Close()
	t.Setenv("FPK_PROBE_ONLY", "web")
	check("")
	t.Setenv("FPK_PROBE_ONLY", "")
	check("MIXED_PORT")
	mixed.Close()
	check("")
	check("") // Both sockets must have been released on all paths.
	if _, err := os.Stat(dir); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("port check touched DATA_DIR")
	}
}

func TestNativeInitCommand(t *testing.T) {
	// Exercise actual process exit codes, stdin and diagnostics. No password
	// is placed in an argument or environment variable.
	if os.Getenv("MEWBOX_TEST_INIT_CHILD") == "1" {
		os.Args = []string{os.Args[0], "init-admin"}
		main()
		return
	}
	dir := filepath.Join(t.TempDir(), "settings")
	t.Setenv("DATA_DIR", dir)
	t.Setenv("FPK_NATIVE", "1")
	const secret = "test-only-admin-key"
	invoke := func(input string, success bool) {
		t.Helper()
		cmd := exec.Command(os.Args[0], "-test.run=^TestNativeInitCommand$")
		cmd.Env = append(os.Environ(), "MEWBOX_TEST_INIT_CHILD=1")
		cmd.Stdin = strings.NewReader(input)
		out, err := cmd.CombinedOutput()
		if (err == nil) != success || bytes.Contains(out, []byte(secret)) {
			t.Fatal("incorrect init-admin exit status or credential in output")
		}
	}
	if run(t.Context(), []string{"init-admin", "unexpected"}) == nil {
		t.Fatal("init-admin accepted a CLI argument")
	}
	invoke(secret+"\n", false)
	invoke(secret, true)
	invoke(secret, false)
	raw, err := os.ReadFile(filepath.Join(dir, "admin.json"))
	if err != nil || bytes.Contains(raw, []byte(secret)) {
		t.Fatal("init-admin did not store a private verifier")
	}
}

func TestNativeServeWithoutAdmin(t *testing.T) {
	if _, err := uiFiles.ReadFile("ui/index.html"); err != nil {
		t.Skip("build UI before running serve")
	}
	dir := t.TempDir()
	t.Setenv("DATA_DIR", dir)
	web, mixed := reserveNativePorts(t)
	web.Close()
	mixed.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	if err := run(ctx, []string{"serve"}); err == nil || !strings.Contains(err.Error(), "初始化管理凭据") {
		t.Fatalf("uninitialized native startup returned %v", err)
	}
	if files, err := os.ReadDir(dir); err != nil || len(files) != 0 {
		t.Fatal("native serve created credentials")
	}
}
