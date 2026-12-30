package verify

import (
	"context"
	"mewbox/internal/fixture"
	"os"
	"testing"
	"time"
)

func TestVerification(t *testing.T) {
	bin := os.Getenv("TEST_CORE_DIR")
	if bin == "" {
		t.Skip("set TEST_CORE_DIR to run the dual-core contract")
	}
	lab, err := fixture.Start()
	if err != nil {
		t.Fatal(err)
	}
	defer lab.Close()
	m, err := NewManager(t.TempDir(), bin, lab, false)
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	report, err := Run(ctx, m, lab)
	for _, step := range report.Steps {
		t.Logf("%v  %s  %s", step.Passed, step.Label, step.Detail)
	}
	if err != nil || !report.Passed {
		t.Fatalf("verification failed: %v", err)
	}
}
