package panel

import (
	"context"
	"fmt"
	"time"
)

// Recovery is in-memory runtime state guarded by Panel.mu. A retry always
// rebuilds the last committed plan. Neither the profile nor its revision changes.
type recovery struct {
	attempts int
	next     time.Time
	started  time.Time
}

var retryDelays = [...]time.Duration{2 * time.Second, 5 * time.Second, 15 * time.Second}

func (r recovery) retryAt() int64 {
	if r.next.IsZero() {
		return 0
	}
	return r.next.UnixMilli()
}

func (s *Panel) resetRecovery() {
	s.recovery.attempts = 0
	s.recovery.next = time.Time{}
}

func (s *Panel) scheduleRetry(reason string) {
	r := &s.recovery
	if !s.cfg.Running || s.pid != 0 || !r.next.IsZero() {
		return
	}
	if r.attempts >= len(retryDelays) {
		s.log("error", reason+"，已用完 3 次自动恢复机会。请检查配置后手动启动代理")
		return
	}
	delay := retryDelays[r.attempts]
	r.next = time.Now().Add(delay)
	s.log("warning", fmt.Sprintf("%s，%d 秒后进行第 %d 次自动恢复", reason, delay/time.Second, r.attempts+1))
}

func (s *Panel) observe() {
	previous := s.pid
	s.readCore()
	switch {
	case previous != 0 && s.pid == 0:
		s.scheduleRetry("内核意外停止")
	case s.pid != 0 && s.recovery.attempts > 0 && time.Since(s.recovery.started) >= time.Minute:
		s.resetRecovery()
	}
}

func (s *Panel) Restore(ctx context.Context) {
	s.writer.Lock()
	defer s.writer.Unlock()
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.cfg.Running || s.pid != 0 || s.recovery.attempts > 0 || !s.recovery.next.IsZero() || ctx.Err() != nil {
		return
	}
	s.restorePlan(ctx)
}

func (s *Panel) restorePlan(ctx context.Context) {
	err := s.core.Activate(ctx, s.plan(s.cfg))
	if ctx.Err() != nil {
		// A launch can finish concurrently with shutdown.
		s.core.Close()
		s.readCore()
		return
	}
	s.readCore()
	if err != nil || s.pid == 0 {
		s.scheduleRetry("无法恢复上次配置")
		return
	}
	s.log("info", "已恢复上次使用的内核和线路")
}

func (s *Panel) retryDue() bool {
	return s.cfg.Running && s.pid == 0 && !s.recovery.next.IsZero() && !time.Now().Before(s.recovery.next)
}

// Wake between samples for a deadline that would otherwise slip by up to
// one second. A busy writer leaves an overdue retry for the next sample.
func (s *Panel) retryTimer() <-chan time.Time {
	s.mu.Lock()
	defer s.mu.Unlock()
	if d := time.Until(s.recovery.next); d > 0 && d < time.Second {
		return time.After(d)
	}
	return nil
}

func (s *Panel) retry(ctx context.Context) {
	if !s.writer.TryLock() {
		return
	}
	s.mu.Lock()
	// No edit was in progress. Holding mu serializes the entire activation
	// with edits, while a stop arriving now can queue rather than fail busy.
	s.writer.Unlock()
	defer s.mu.Unlock()
	if ctx.Err() != nil || !s.retryDue() {
		return
	}
	s.recovery.next = time.Time{}
	s.recovery.attempts++
	s.restorePlan(ctx)
}
