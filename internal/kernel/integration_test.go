package kernel_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"mewbox/internal/fixture"
	"mewbox/internal/kernel"
	"mewbox/internal/verify"
)

// A real validation succeeds, then the new process dies before opening
// its controller. Only the failed launch is simulated.
func TestEarlyExitRollback(t *testing.T) {
	dir := os.Getenv("TEST_CORE_DIR")
	if dir == "" {
		t.Skip("set TEST_CORE_DIR to run real cores")
	}
	bin := t.TempDir()
	if err := os.Symlink(filepath.Join(dir, "mihomo"), filepath.Join(bin, "mihomo")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(dir, "concord"), filepath.Join(bin, "validator")); err != nil {
		t.Fatal(err)
	}
	script := "#!/bin/sh\nif [ \"$1\" = -t ]; then exec \"$(dirname \"$0\")/validator\" \"$@\"; fi\nexit 73\n"
	if err := os.WriteFile(filepath.Join(bin, "concord"), []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	lab, err := fixture.Start()
	if err != nil {
		t.Fatal(err)
	}
	defer lab.Close()
	raw, err := verify.Download(context.Background(), lab.SubscriptionURL())
	if err != nil {
		t.Fatal(err)
	}
	m, err := verify.NewManager(t.TempDir(), bin, lab, false)
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	s := kernel.State{Engine: kernel.Mihomo, Selected: "B", Raw: raw}
	if err = m.Activate(context.Background(), s); err != nil {
		t.Fatal(err)
	}
	s.Engine = kernel.Concord
	err = m.Activate(context.Background(), s)
	var rollback *kernel.RollbackError
	if !errors.As(err, &rollback) || !strings.Contains(err.Error(), "exit status 73") || m.Status().Selected != "B" || m.Status().Engine != kernel.Mihomo {
		t.Fatalf("expected recovery after exit 73, status=%+v err=%v", m.Status(), err)
	}
}
