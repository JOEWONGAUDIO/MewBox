package panel

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"

	"mewbox/internal/kernel"
	"mewbox/web"
)

// Update preferences belong to the NAS. They never change a core plan, a
// subscription's refresh time or the configuration revision.
type updateRecord struct {
	Frequency   string `json:"frequency"`
	Ignored     string `json:"ignored"`
	Latest      string `json:"latest"`
	CheckedAt   int64  `json:"checkedAt"`
	AttemptedAt int64  `json:"attemptedAt"`
}

type updateStatus struct {
	updateRecord
	Available bool `json:"available"`
	Checking  bool `json:"checking"`
}

type updateRequest struct {
	Action    string `json:"action"`
	Frequency string `json:"frequency"`
	Version   string `json:"version"`
}

type releaseChecks struct {
	mu         sync.Mutex
	file       string
	record     updateRecord
	fetch      func(context.Context) (string, error)
	checking   bool
	stopAuto   context.CancelFunc
	retryAfter time.Time
}

func validFrequency(f string) bool {
	return f == "daily" || f == "weekly" || f == "monthly" || f == "never"
}

func (u *releaseChecks) init(dir string) {
	u.file = filepath.Join(dir, "updates.json")
	u.fetch = fetchLatestRelease
	data, err := os.ReadFile(u.file)
	var saved updateRecord
	switch {
	case errors.Is(err, os.ErrNotExist):
		u.record.Frequency = "weekly"
	case err == nil && json.Unmarshal(data, &saved) == nil && validFrequency(saved.Frequency) &&
		saved.Ignored == normalizeRelease(saved.Ignored) && saved.Latest == normalizeRelease(saved.Latest) &&
		saved.AttemptedAt >= saved.CheckedAt && saved.CheckedAt >= 0:
		u.record = saved
	default:
		// An unreadable preference could be an opt-out. Keep the proxy usable.
		u.record.Frequency = "never"
	}
}

func (u *releaseChecks) status() updateStatus {
	u.mu.Lock()
	defer u.mu.Unlock()
	return updateStatus{u.record, newerRelease(u.record.Latest, web.Version), u.checking}
}

func (r updateRecord) due(now time.Time) bool {
	if r.Frequency == "never" {
		return false
	}
	if r.AttemptedAt > r.CheckedAt {
		elapsed := now.Sub(time.UnixMilli(r.AttemptedAt))
		return elapsed < 0 || elapsed >= time.Hour
	}
	if r.CheckedAt == 0 {
		return true
	}
	last := time.UnixMilli(r.CheckedAt).In(now.Location())
	if now.Before(last) {
		return true
	}
	switch r.Frequency {
	case "daily":
		return !now.Before(last.AddDate(0, 0, 1))
	case "weekly":
		return !now.Before(last.AddDate(0, 0, 7))
	case "monthly":
		// January 31 is due on the last day of February, not in March.
		end := time.Date(last.Year(), last.Month()+2, 0, last.Hour(), last.Minute(), last.Second(), last.Nanosecond(), last.Location())
		return !now.Before(end.AddDate(0, 0, min(last.Day(), end.Day())-end.Day()))
	}
	return false
}

var errUpdateSave = errors.New("无法保存更新设置，请检查数据目录权限和剩余空间")
var errUpdateRequest = errors.New("请求格式无效或内容过大")

// The caller holds u.mu. Change the in-memory preference only after the
// private file has been replaced successfully.
func (u *releaseChecks) save(r updateRecord) error {
	b, err := json.Marshal(r)
	if err != nil || kernel.WriteAtomic(u.file, b) != nil {
		return errUpdateSave
	}
	u.record = r
	return nil
}

func (u *releaseChecks) edit(q updateRequest) error {
	u.mu.Lock()
	defer u.mu.Unlock()
	next := u.record
	switch q.Action {
	case "frequency":
		if !validFrequency(q.Frequency) || q.Version != "" {
			return errUpdateRequest
		}
		next.Frequency = q.Frequency
	case "ignore":
		if q.Frequency != "" || q.Version != next.Latest || !newerRelease(next.Latest, web.Version) {
			return errChanged
		}
		next.Ignored = q.Version
	default:
		return errUpdateRequest
	}
	if err := u.save(next); err != nil {
		return err
	}
	if next.Frequency == "never" && u.stopAuto != nil {
		u.stopAuto()
	}
	return nil
}

func (u *releaseChecks) check(ctx context.Context, manual bool) error {
	u.mu.Lock()
	now := time.Now()
	if !manual && (!u.record.due(now) || now.Before(u.retryAfter)) {
		u.mu.Unlock()
		return nil
	}
	if u.checking {
		u.mu.Unlock()
		return errBusy
	}
	// Share a just-completed successful check between browser tabs.
	if age := now.Sub(time.UnixMilli(u.record.CheckedAt)); manual && u.record.CheckedAt != 0 && u.record.CheckedAt == u.record.AttemptedAt && age >= 0 && age < 30*time.Second {
		u.mu.Unlock()
		return nil
	}
	probe, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	u.checking = true
	if !manual {
		u.stopAuto = cancel
	}
	u.mu.Unlock()

	latest, err := u.fetch(probe)

	u.mu.Lock()
	defer u.mu.Unlock()
	u.checking = false
	u.stopAuto = nil
	if ctx.Err() != nil || (!manual && probe.Err() == context.Canceled) {
		return nil
	}
	// Merge with preferences changed during the request. Failed checks retain
	// the last known version and never masquerade as a successful result.
	next := u.record
	next.AttemptedAt = time.Now().UnixMilli()
	if err == nil && normalizeRelease(latest) != "" {
		next.Latest = normalizeRelease(latest)
		next.CheckedAt = next.AttemptedAt
	} else {
		next.AttemptedAt = max(next.CheckedAt+1, next.AttemptedAt)
	}
	if err := u.save(next); err != nil {
		u.retryAfter = time.Now().Add(time.Hour)
		return err
	}
	u.retryAfter = time.Time{}
	return nil
}

func (s *Panel) runReleaseChecks(ctx context.Context) {
	tick := time.NewTicker(time.Minute)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			s.auth.mu.Lock()
			ready := s.auth.consented
			s.auth.mu.Unlock()
			if ready && ctx.Err() == nil {
				_ = s.updates.check(ctx, false)
			}
		}
	}
}

func (u *releaseChecks) serve(w http.ResponseWriter, r *http.Request, q updateRequest) {
	var err error
	if q.Action == "check" && q.Frequency == "" && q.Version == "" {
		err = u.check(r.Context(), true)
	} else {
		err = u.edit(q)
	}
	if err != nil {
		code := http.StatusBadRequest
		if err == errBusy || err == errChanged {
			code = http.StatusConflict
		}
		if err == errUpdateSave {
			code = http.StatusInternalServerError
		}
		fail(w, code, err.Error())
		return
	}
	reply(w, http.StatusOK, u.status())
}
