package panel

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
)

func TestUpdateCadence(t *testing.T) {
	last := time.Date(2028, 1, 31, 18, 55, 20, 0, time.UTC)
	for _, tc := range []struct {
		frequency string
		interval  int
	}{{"daily", 1}, {"weekly", 7}, {"monthly", 29}} {
		r := updateRecord{Frequency: tc.frequency, CheckedAt: last.UnixMilli(), AttemptedAt: last.UnixMilli()}
		due := last.AddDate(0, 0, tc.interval)
		if r.due(due.Add(-time.Millisecond)) || !r.due(due) {
			t.Fatal(tc.frequency, due)
		}
	}
	if (updateRecord{Frequency: "never"}).due(last) {
		t.Fatal("never must work before the first check")
	}
}

func TestUpdateHTTPAndPersistence(t *testing.T) {
	dir := t.TempDir()
	s, core := serviceFixture(t, dir)
	startService(t, s)
	count := core.activations
	rev := s.cfg.Revision
	const path = "/api/updates"
	calls := 0
	s.updates.fetch = func(context.Context) (string, error) { calls++; return "9.10.0", nil }
	servePanel(t, s, apiRequest(path, `{"action":"check"}`, nil), 401)
	cookie, _ := loginOnly(t, s, "fixture-only-initial-password")
	servePanel(t, s, apiRequest(path, `{"action":"check"}`, cookie), 403)
	servePanel(t, s, apiRequest("/api/consent", validConsentBody, cookie), 200)
	post := func(body string, code int) (status updateStatus) {
		t.Helper()
		w := servePanel(t, s, apiRequest(path, body, cookie), code)
		if err := json.Unmarshal(w.Body.Bytes(), &status); err != nil {
			t.Fatal(err)
		}
		return
	}
	if s.updates.status().Frequency != "weekly" {
		t.Fatal("default schedule")
	}
	post(`{"action":"frequency","frequency":"hourly"}`, 400)
	post(`{"action":"check","url":"https://example.org/"}`, 400)
	post(`{"action":"check","frequency":"never"}`, 400)
	post(`{"action":"frequency","frequency":"never"}`, 200)
	if s.updates.check(t.Context(), false) != nil || calls != 0 {
		t.Fatal("unexpected automatic check")
	}
	got := post(`{"action":"check"}`, 200)
	if !got.Available || got.Latest != "9.10.0" || got.CheckedAt == 0 || got.Checking || calls != 1 {
		t.Fatalf("%+v", got)
	}
	post(`{"action":"ignore","version":"9.10.1"}`, 409)
	post(`{"action":"ignore","version":"9.10.0"}`, 200)
	got = post(`{"action":"check"}`, 200)
	if calls != 1 || got.Ignored != "9.10.0" || got.Frequency != "never" {
		t.Fatal(got)
	}
	if s.cfg.Revision != rev || core.activations != count || core.pid == 0 {
		t.Fatal("checking releases changed the proxy")
	}
	s, _ = serviceFixture(t, dir)
	if s.updates.status() != got {
		t.Fatal("update preferences lost on restart")
	}
	var state struct {
		Updates updateStatus `json:"updates"`
	}
	if body, e := json.Marshal(s.view()); e != nil || json.Unmarshal(body, &state) != nil || state.Updates != got {
		t.Fatal("snapshot lost updates")
	}
}

func TestUpdateScheduler(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s, _ := serviceFixture(t, t.TempDir())
		var calls atomic.Int32
		s.updates.fetch = func(context.Context) (string, error) {
			switch calls.Add(1) {
			case 2:
				return "9.0.1", nil
			case 3:
				return "9.0.2", nil
			default:
				return "", errors.New("unreachable")
			}
		}
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		go s.runReleaseChecks(ctx)
		tick := func(d time.Duration) { time.Sleep(d); synctest.Wait() }
		tick(2 * time.Minute)
		if calls.Load() != 0 {
			t.Fatal("contacted GitHub before consent")
		}
		s.auth.mu.Lock()
		s.auth.consented = true
		s.auth.mu.Unlock()
		tick(time.Minute)
		if n := s.updates.status(); calls.Load() != 1 || n.CheckedAt != 0 || n.AttemptedAt == 0 {
			t.Fatal(n)
		}
		tick(59 * time.Minute)
		if calls.Load() != 1 {
			t.Fatal("early retry")
		}
		tick(time.Minute)
		if n := s.updates.status(); calls.Load() != 2 || n.Latest != "9.0.1" || n.AttemptedAt != n.CheckedAt {
			t.Fatal(n)
		}
		if err := s.updates.edit(updateRequest{Action: "ignore", Version: "9.0.1"}); err != nil {
			t.Fatal(err)
		}
		tick(7 * 24 * time.Hour)
		if n := s.updates.status(); n.Ignored == n.Latest || n.Latest != "9.0.2" || !n.Available {
			t.Fatal(n)
		}
		tick(time.Minute)
		if err := s.updates.check(ctx, true); err != nil {
			t.Fatal(err)
		}
		if n := s.updates.status(); n.Latest != "9.0.2" || n.AttemptedAt <= n.CheckedAt {
			t.Fatal("lost last good release after network failure")
		}
	})
}

func TestCancelAutomaticCheck(t *testing.T) {
	var u releaseChecks
	u.init(t.TempDir())
	started := make(chan struct{})
	u.fetch = func(ctx context.Context) (string, error) {
		close(started)
		<-ctx.Done()
		return "", ctx.Err()
	}
	done := make(chan error, 1)
	go func() { done <- u.check(t.Context(), false) }()
	<-started
	if !u.status().Checking || u.check(t.Context(), true) != errBusy {
		t.Fatal("duplicate request")
	}
	if err := u.edit(updateRequest{Action: "frequency", Frequency: "never"}); err != nil {
		t.Fatal(err)
	}
	select {
	case e := <-done:
		if e != nil || u.status().AttemptedAt != 0 || u.status().Checking {
			t.Fatal("cancellation overwrote settings")
		}
	case <-time.After(time.Second):
		t.Fatal("disabling checks did not cancel in-flight request")
	}
}

func TestUpdatePreferenceErrors(t *testing.T) {
	d := t.TempDir()
	if err := os.Mkdir(filepath.Join(d, "updates.json"), 0700); err != nil {
		t.Fatal(err)
	}
	s, _ := serviceFixture(t, d)
	if s.updates.status().Frequency != "never" {
		t.Fatal("unreadable preferences should disable checks")
	}
	if s.updates.edit(updateRequest{Action: "frequency", Frequency: "daily"}) != errUpdateSave || s.updates.status().Frequency != "never" {
		t.Fatal("in-memory setting changed after failed write")
	}
}
