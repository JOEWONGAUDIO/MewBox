package panel

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"mewbox/internal/subscription"
)

func TestSubscriptionAvatarLifetime(t *testing.T) {
	dir := t.TempDir()
	s, _ := serviceFixture(t, dir)
	commitAction(t, s, command{Action: "sub.save", Name: "Original", URL: testFeed, Auto: true})
	p := s.cfg.find(1)
	if p.Avatar == nil || !p.Avatar.valid() {
		t.Fatal("a successful import must assign an avatar")
	}
	want := *p.Avatar
	check := func() {
		t.Helper()
		if a := s.cfg.find(1).Avatar; a == nil || *a != want {
			t.Fatalf("avatar changed: got %v, want %v", a, want)
		}
	}
	s.fetch = func(context.Context, string) (subscription.Result, error) { return fakePeers("Changed"), nil }
	commitAction(t, s, command{Action: "sub.update", ID: 1})
	check()
	s.cfg.find(1).Updated = time.Now().Add(-25 * time.Hour).UnixMilli()
	s.fetch = func(context.Context, string) (subscription.Result, error) { return fakePeers("Scheduled"), nil }
	s.autoUpdate(t.Context())
	if s.cfg.find(1).Selected != "Scheduled" {
		t.Fatal("scheduled update did not run")
	}
	check()
	s.fetch = func(context.Context, string) (subscription.Result, error) {
		return subscription.Result{}, errors.New("offline")
	}
	if err := s.apply(t.Context(), command{Revision: s.cfg.Revision, Action: "sub.update", ID: 1}); err == nil {
		t.Fatal("unexpected success")
	}
	check()
	commitAction(t, s, command{Action: "sub.save", ID: 1, Name: "Renamed"})
	check()
	commitAction(t, s, command{Action: "sub.save", ID: 1, Name: "Renamed", YAML: "proxies: [{name: Local, type: http, server: 10.0.0.1, port: 9000}]"})
	check()
	s, _ = serviceFixture(t, dir)
	check()
	commitAction(t, s, command{Action: "sub.save", Name: "Other", URL: testFeed})
	commitAction(t, s, command{Action: "sub.use", ID: 2})
	commitAction(t, s, command{Action: "sub.delete", ID: 2})
	check()
}

func TestSubscriptionAvatarAllocation(t *testing.T) {
	s, _ := serviceFixture(t, t.TempDir())
	poses, tones := map[int]bool{}, map[int]bool{}
	pairs := map[catAvatar]bool{}
	for i := 1; i <= 32; i++ {
		commitAction(t, s, command{Action: "sub.save", Name: fmt.Sprintf("Feed %d", i), URL: testFeed})
		a := s.cfg.find(i).Avatar
		if a == nil || !a.valid() || pairs[*a] {
			t.Fatalf("missing or duplicate avatar #%d: %v", i, a)
		}
		if i <= 16 && (poses[a.Pose] || tones[a.Tone]) {
			t.Fatal("reused pose or background too early")
		}
		poses[a.Pose], tones[a.Tone], pairs[*a] = true, true, true
	}
}

func TestSubscriptionAvatarMigration(t *testing.T) {
	dir := t.TempDir()
	s, _ := serviceFixture(t, dir)
	legacy := initial()
	legacy.Next, legacy.Active = 5, 1
	for id := 1; id < legacy.Next; id++ {
		legacy.Profiles = append(legacy.Profiles, profile{ID: id, Name: fmt.Sprintf("Feed %d", id), Selected: "A", Data: fakePeers("A"), IntervalHours: 24})
	}
	raw, err := json.Marshal(legacy)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(s.file, raw, 0600); err != nil {
		t.Fatal(err)
	}
	s, r := serviceFixture(t, dir)
	session := adminLogin(t, s, strings.TrimSpace(string(configBytes(t, filepath.Join(dir, "admin-password.txt")))))
	view := servePanel(t, s, apiRequest("/api/state", "", session), 200).Body.Bytes()
	if bytes.Count(view, []byte(`"avatar":null`)) != 4 || !bytes.Equal(raw, configBytes(t, s.file)) {
		t.Fatal("legacy profiles must await the first signed-in browser without writing on GET")
	}
	commitAction(t, s, command{Action: "start"})
	pid := r.pid
	before := s.cfg.Revision
	post := func(rev int64, status int) []byte {
		t.Helper()
		body := fmt.Sprintf(`{"action":"sub.avatars","revision":%d,"avatars":{"1":{"pose":0,"tone":0},"2":{"pose":9,"tone":15},"3":{"pose":9,"tone":15},"4":{"pose":-1,"tone":16}}}`, rev)
		return servePanel(t, s, apiRequest("/api/action", body, session), status).Body.Bytes()
	}
	reply := post(before, 200)
	if !bytes.Contains(reply, []byte(`"avatar":{"pose":0,"tone":0}`)) || *s.cfg.find(2).Avatar != (catAvatar{9, 15}) || r.pid != pid || r.activations != 1 {
		t.Fatal("migration did not preserve the browser's choices and running proxy")
	}
	saved := map[int]catAvatar{}
	seen := map[catAvatar]bool{}
	for _, p := range s.cfg.Profiles {
		if p.Avatar == nil || !p.Avatar.valid() || seen[*p.Avatar] {
			t.Fatal("invalid or conflicting legacy choices must be repaired")
		}
		seen[*p.Avatar] = true
		saved[p.ID] = *p.Avatar
	}
	post(before, 409)
	committed := configBytes(t, s.file)
	if err := s.apply(t.Context(), command{Action: "sub.avatars", Revision: s.cfg.Revision, Avatars: map[int]catAvatar{1: {7, 8}}}); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(committed, configBytes(t, s.file)) {
		t.Fatal("later browser overwrote the saved choices")
	}
	s, _ = serviceFixture(t, dir)
	for id, want := range saved {
		if a := s.cfg.find(id).Avatar; a == nil || *a != want {
			t.Fatalf("lost avatar #%d on restart", id)
		}
	}
}

func TestAvatarMigrationPreservesPendingRecovery(t *testing.T) {
	s, r := recoveryFixture(t)
	s.cfg.find(1).Avatar = nil
	r.Close()
	s.sample(t.Context())
	retry := s.recovery.next
	commitAction(t, s, command{Action: "sub.avatars"})
	if retry.IsZero() || s.recovery.next != retry || !s.cfg.Running || r.activations != 1 || s.cfg.find(1).Avatar == nil {
		t.Fatal("migration without a browser palette must assign a cat and leave recovery intact")
	}
}
