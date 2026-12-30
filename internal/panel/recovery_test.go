package panel

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"mewbox/internal/kernel"
	"mewbox/internal/subscription"
)

// Use real edits and persistence but no credentials on disk, DNS or sockets.
// All timing tests advance a virtual clock, including the production Run loop.
func recoveryFixture(t *testing.T) (*Panel, *planStub) {
	t.Helper()
	r := new(planStub)
	s := &Panel{
		file: filepath.Join(t.TempDir(), "config.json"), core: r, cfg: initial(),
		checkPort: 12345, checkToken: "test-device-marker",
		fetch: func(context.Context, string) (subscription.Result, error) { return fakePeers("A", "B"), nil },
	}
	startService(t, s)
	return s, r
}

func checkRecovery(t *testing.T, s *Panel, running, wanted bool, delay time.Duration) {
	t.Helper()
	v := s.view()
	var retryAt int64
	if delay > 0 {
		retryAt = time.Now().Add(delay).UnixMilli()
	}
	if v["running"] != running || v["wanted"] != wanted || v["retryAt"] != retryAt {
		t.Fatalf("running=%v wanted=%v retryAt=%v, want %t %t %d", v["running"], v["wanted"], v["retryAt"], running, wanted, retryAt)
	}
}

// Simulate an exit between observing the committed state and saving a change.
type exitAfterStatus struct{ *planStub }

func (r exitAfterStatus) Status() kernel.Status {
	status := r.planStub.Status()
	r.Close()
	return status
}

func TestAutoStartEditDuringCrash(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s, r := recoveryFixture(t)
		s.core = exitAfterStatus{r}
		setAutoStart(t, s, true)
		s.sample(t.Context())
		checkRecovery(t, s, false, true, 2*time.Second)
	})
}

func TestAutoStartEditPreservesPendingRecovery(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s, r := recoveryFixture(t)
		r.Close()
		s.sample(t.Context())
		checkRecovery(t, s, false, true, 2*time.Second)
		setAutoStart(t, s, true)
		setAutoStart(t, s, false)
		checkRecovery(t, s, false, true, 2*time.Second)
		time.Sleep(2 * time.Second)
		s.sample(t.Context())
		checkRecovery(t, s, true, true, 0)
	})
}

func TestRecoveryRestoreBudget(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		source, old := recoveryFixture(t)
		setAutoStart(t, source, true)
		old.Close()
		before := configBytes(t, source.file)
		s, r := serviceFixture(t, filepath.Dir(source.file))
		ctx := t.Context()
		rejected := errors.New("private-controller-message")
		r.activateErr = rejected
		s.Restore(ctx)
		s.Restore(ctx) // a duplicate call must not bypass the pending delay
		for i, delay := range []time.Duration{2 * time.Second, 5 * time.Second, 15 * time.Second} {
			checkRecovery(t, s, false, true, delay)
			time.Sleep(delay - time.Millisecond)
			s.sample(ctx)
			if r.activations != i+1 {
				t.Fatalf("retry %d ran early", i+1)
			}
			r.activateErr = rejected
			time.Sleep(time.Millisecond)
			s.sample(ctx)
		}
		checkRecovery(t, s, false, true, 0)
		n := len(s.events)
		for range 10 {
			time.Sleep(time.Hour)
			s.sample(ctx)
			s.Restore(ctx)
		}
		if r.activations != 4 || len(s.events) != n || s.cfg.Revision != source.cfg.Revision || !bytes.Equal(configBytes(t, s.file), before) {
			t.Fatal("retries exceeded the budget, repeated logs or touched the saved configuration")
		}
		public, err := json.Marshal(s.view())
		if err != nil || bytes.Contains(public, []byte(rejected.Error())) {
			t.Fatal("internal recovery error reached the public view")
		}
		r.activateErr = rejected
		if s.apply(ctx, command{Action: "start", Revision: s.cfg.Revision}) == nil {
			t.Fatal("manual start unexpectedly succeeded")
		}
		checkRecovery(t, s, false, true, 0)
		commitAction(t, s, command{Action: "start"})
		r.Close()
		s.sample(ctx)
		checkRecovery(t, s, false, true, 2*time.Second)
	})
}

func TestRecoveryCrashLoopAndStableWindow(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s, r := recoveryFixture(t)
		ctx := t.Context()
		commitAction(t, s, command{Action: "select", Name: "B"})
		for i, delay := range []time.Duration{2 * time.Second, 5 * time.Second, 15 * time.Second} {
			plan, revision := r.plan, s.cfg.Revision
			r.Close()
			s.sample(ctx)
			checkRecovery(t, s, false, true, delay)
			time.Sleep(delay)
			s.sample(ctx)
			checkRecovery(t, s, true, true, 0)
			if !reflect.DeepEqual(r.plan, plan) || s.cfg.Revision != revision {
				t.Fatal("recovery changed the route, credentials, device check or revision")
			}
			time.Sleep(59 * time.Second)
			s.sample(ctx)
			if i == 1 {
				// A different PID interrupts the stable window, but a reload
				// is not an explicit user request to reset the retry budget.
				commitAction(t, s, command{Action: "engine", Engine: kernel.Concord})
				time.Sleep(2 * time.Second)
				s.sample(ctx)
			}
		}
		r.Close()
		s.sample(ctx)
		time.Sleep(time.Hour)
		s.sample(ctx)
		checkRecovery(t, s, false, true, 0)

		commitAction(t, s, command{Action: "restart"})
		r.Close()
		s.sample(ctx)
		checkRecovery(t, s, false, true, 2*time.Second)
		time.Sleep(2 * time.Second)
		s.sample(ctx)
		time.Sleep(time.Minute - time.Millisecond)
		s.sample(ctx)
		if s.recovery.attempts != 1 {
			t.Fatal("retry budget reset before 60 continuous seconds")
		}
		time.Sleep(time.Millisecond)
		s.sample(ctx)
		r.Close()
		s.sample(ctx)
		checkRecovery(t, s, false, true, 2*time.Second)
	})
}

func TestRecoveryStoppedEditsAndManualStop(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s, r := recoveryFixture(t)
		ctx := t.Context()
		r.Close()
		s.sample(ctx)
		r.activateErr = errors.New("offline")
		time.Sleep(2 * time.Second)
		s.sample(ctx)
		checkRecovery(t, s, false, true, 5*time.Second)
		commitAction(t, s, command{Action: "stop"})
		checkRecovery(t, s, false, false, 0)
		time.Sleep(time.Minute)
		s.retry(ctx)
		s.sample(ctx)
		if r.activations != 2 || s.recovery.attempts != 0 {
			t.Fatal("stop failed to cancel and reset recovery")
		}

		commitAction(t, s, command{Action: "start"})
		r.Close() // the edit, not the next sample, observes this crash
		commitAction(t, s, command{Action: "favorite", Name: "A"})
		time.Sleep(time.Minute)
		s.sample(ctx)
		checkRecovery(t, s, false, false, 0)
		if r.activations != 3 || !strings.Contains(s.events[len(s.events)-2].Text, "取消自动恢复") {
			t.Fatal("editing a stopped configuration silently started the proxy or lost the notice")
		}
	})
}

func TestRecoveryFailedCommitAndRollback(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s, r := recoveryFixture(t)
		original, revision, ctx := s.file, s.cfg.Revision, t.Context()
		before := configBytes(t, original)
		r.Close()
		s.sample(ctx)
		r.activateErr = errors.New("offline")
		time.Sleep(2 * time.Second)
		s.sample(ctx)
		s.file = filepath.Join(original, "not-a-directory")
		for _, q := range []command{{Action: "stop"}, {Action: "favorite", Name: "A"}, {Action: "start"}} {
			q.Revision = revision
			if err := s.apply(ctx, q); err == nil {
				t.Fatalf("%s succeeded without persistence", q.Action)
			}
			checkRecovery(t, s, false, true, 5*time.Second)
		}
		time.Sleep(5 * time.Second)
		s.sample(ctx)
		checkRecovery(t, s, true, true, 0)
		r.activateErr = errors.New("rollback failed")
		if s.apply(ctx, command{Action: "select", Name: "B", Revision: revision}) == nil {
			t.Fatal("uncommitted selection succeeded")
		}
		checkRecovery(t, s, false, true, 15*time.Second)
		s.file = original
		time.Sleep(15 * time.Second)
		s.sample(ctx)
		checkRecovery(t, s, true, true, 0)
		if r.plan.Selected != "A" || s.cfg.Revision != revision || !bytes.Equal(configBytes(t, original), before) {
			t.Fatal("recovered the tentative plan instead of the persisted one")
		}
	})
}

func TestRecoveryDuringAutomaticFetch(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s, r := recoveryFixture(t)
		commitAction(t, s, command{Action: "sub.save", Name: "Second", URL: "https://feeds.example.com/second", Auto: true})
		rev, ctx := s.cfg.Revision, t.Context()
		s.cfg.find(1).Updated = time.Now().Add(-25 * time.Hour).UnixMilli()
		s.cfg.find(2).Updated = s.cfg.find(1).Updated
		started, release, done := make(chan struct{}), make(chan struct{}), make(chan struct{})
		fetches := 0
		s.fetch = func(context.Context, string) (subscription.Result, error) {
			fetches++
			if fetches == 1 {
				close(started)
			}
			<-release
			return fakePeers("C"), nil
		}
		go func() { s.autoUpdate(ctx); close(done) }()
		<-started
		r.Close()
		s.sample(ctx)
		checkRecovery(t, s, false, true, 2*time.Second)
		time.Sleep(2 * time.Second)
		s.sample(ctx)
		if r.activations != 1 || s.recovery.attempts != 0 {
			t.Fatal("active writer consumed a retry")
		}
		close(release)
		<-done
		s.autoUpdate(ctx)
		if fetches != 1 {
			t.Fatal("automatic fetch started during recovery")
		}
		s.sample(ctx)
		checkRecovery(t, s, true, true, 0)
		if r.plan.Selected != "A" || s.cfg.Revision != rev {
			t.Fatal("in-flight automatic update displaced the pending recovery")
		}
	})
}

func TestRecoveryDeadlineAndShutdown(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s, r := recoveryFixture(t)
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		r.Close()
		s.sample(ctx)
		time.Sleep(250 * time.Millisecond) // deadline falls between the normal one-second samples
		done := make(chan struct{})
		go func() { s.Run(ctx); close(done) }()
		synctest.Wait()
		time.Sleep(1749 * time.Millisecond)
		synctest.Wait()
		checkRecovery(t, s, false, true, time.Millisecond)
		time.Sleep(time.Millisecond)
		synctest.Wait()
		checkRecovery(t, s, true, true, 0)
		s.mu.Lock()
		r.Close()
		s.mu.Unlock()
		time.Sleep(250 * time.Millisecond)
		synctest.Wait()
		checkRecovery(t, s, false, true, 5*time.Second)
		cancel()
		<-done
		time.Sleep(time.Hour)
		s.sample(ctx)
		s.retry(ctx)
		s.Restore(ctx)
		checkRecovery(t, s, false, true, 0)
		if r.activations != 2 {
			t.Fatal("core restarted during shutdown")
		}
	})
}

type pendingRecovery struct {
	*planStub
	started, release chan struct{}
}

func (r *pendingRecovery) Activate(_ context.Context, plan kernel.Plan) error {
	close(r.started)
	<-r.release
	// Simulate a process that reached readiness concurrently with cancellation.
	return r.planStub.Activate(context.Background(), plan)
}

func TestRecoveryStopDuringLaunch(t *testing.T) {
	for _, shutdown := range []bool{true, false} {
		synctest.Test(t, func(t *testing.T) {
			s, r := recoveryFixture(t)
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			r.Close()
			s.sample(ctx)
			time.Sleep(2 * time.Second)
			p := &pendingRecovery{r, make(chan struct{}), make(chan struct{})}
			s.core = p
			done := make(chan struct{})
			go func() { s.retry(ctx); close(done) }()
			<-p.started
			stopped := make(chan error, 1)
			if shutdown {
				cancel()
			} else {
				q := command{Action: "stop", Revision: s.cfg.Revision}
				go func() { stopped <- s.apply(ctx, q) }()
			}
			close(p.release)
			<-done
			if !shutdown {
				if err := <-stopped; err != nil {
					t.Fatal(err)
				}
			}
			checkRecovery(t, s, false, shutdown, 0)
			if r.pid != 0 {
				t.Fatal("newly started core survived a stop request")
			}
		})
	}
}
