package panel

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"mewbox/internal/subscription"
)

func TestSubscriptionIntervalPersistence(t *testing.T) {
	dir := t.TempDir()
	s, _ := serviceFixture(t, dir)
	commitAction(t, s, command{Action: "sub.save", Name: "First", URL: testFeed, Auto: true})
	if s.cfg.find(1).IntervalHours != 24 {
		t.Fatal("missing interval must default to one day")
	}
	admin := strings.TrimSpace(string(configBytes(t, filepath.Join(dir, "admin-password.txt"))))
	session := adminLogin(t, s, admin)
	rev := s.cfg.Revision
	edit := func(interval string, status int) []byte {
		t.Helper()
		body := fmt.Sprintf(`{"action":"sub.save","id":1,"name":"First","auto":true,"intervalHours":%s,"revision":%d}`, interval, rev)
		return servePanel(t, s, apiRequest("/api/action", body, session), status).Body.Bytes()
	}
	for _, n := range []string{"-1", "0", "1.5", "169"} {
		edit(n, 400)
		if s.cfg.Revision != rev || s.cfg.find(1).IntervalHours != 24 {
			t.Fatalf("invalid interval %s affected the stored profile", n)
		}
	}
	if !bytes.Contains(edit("168", 200), []byte(`"intervalHours":168`)) {
		t.Fatal("API did not report the saved interval")
	}
	commitAction(t, s, command{Action: "sub.save", ID: 1, Name: "Renamed", Auto: true})
	s, _ = serviceFixture(t, dir)
	if p := s.cfg.find(1); p.public()["intervalHours"] != 168 || !p.Auto || p.URL != testFeed {
		t.Fatal("editing without an interval lost the schedule or source")
	}

	legacy := bytes.Replace(configBytes(t, s.file), []byte(`"IntervalHours":168,`), nil, 1)
	if err := os.WriteFile(s.file, legacy, 0600); err != nil {
		t.Fatal(err)
	}
	s, _ = serviceFixture(t, dir)
	if p := s.cfg.find(1); p.public()["intervalHours"] != 24 || !p.Auto {
		t.Fatal("older daily schedule did not migrate")
	}
}

func TestSubscriptionSchedule(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s, _ := recoveryFixture(t)
		hour := 1
		for _, name := range []string{"Hourly", "Disabled"} {
			commitAction(t, s, command{Action: "sub.save", Name: name, URL: "https://feeds.example.com/" + name, Auto: name == "Hourly", IntervalHours: &hour})
		}
		// Start the service 59 minutes into each interval. It must not wait
		// another full hour to check the first deadline.
		for i := range s.cfg.Profiles {
			s.cfg.Profiles[i].Updated = time.Now().Add(-59 * time.Minute).UnixMilli()
		}
		var calls atomic.Int32
		s.fetch = func(_ context.Context, url string) (subscription.Result, error) {
			if url != "https://feeds.example.com/Hourly" {
				t.Error("updated disabled or daily subscription too early")
			}
			if calls.Add(1) == 1 {
				return subscription.Result{}, errors.New("offline")
			}
			return fakePeers("A", "B"), nil
		}
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		go s.Run(ctx)
		time.Sleep(time.Minute - time.Second)
		synctest.Wait()
		if calls.Load() != 0 {
			t.Fatal("updated early")
		}
		time.Sleep(time.Second)
		synctest.Wait()
		if calls.Load() != 1 {
			t.Fatal("missed the hourly deadline")
		}
		cancel()
		synctest.Wait()
		time.Sleep(time.Hour - time.Second)
		s.autoUpdate(t.Context())
		if calls.Load() != 1 {
			t.Fatal("failed fetch bypassed cooldown")
		}
		time.Sleep(time.Second)
		s.autoUpdate(t.Context())
		if calls.Load() != 2 || s.cfg.find(2).Updated != time.Now().UnixMilli() {
			t.Fatal("failed fetch was not retried after an hour")
		}
	})
}
