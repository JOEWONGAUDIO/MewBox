package panel

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"mewbox/internal/kernel"
	"mewbox/internal/subscription"
)

// This runtime only accepts plans. Even a successful test cannot dial a node.
type planStub struct {
	plan                         kernel.Plan
	pid, activations, selections int
	activateErr, selectErr       error
}

func (r *planStub) Activate(ctx context.Context, p kernel.Plan) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	r.activations++
	if r.activateErr != nil {
		err := r.activateErr
		r.activateErr = nil
		return err
	}
	r.pid = 100 + r.activations
	r.plan = p
	return nil
}
func (r *planStub) Select(_ context.Context, name string) error {
	r.selections++
	if r.selectErr != nil {
		err := r.selectErr
		r.selectErr = nil
		return err
	}
	r.plan.Selected = name
	return nil
}
func (r *planStub) Status() kernel.Status {
	return kernel.Status{Engine: r.plan.Engine, Selected: r.plan.Selected, PID: r.pid}
}
func (r *planStub) Close()                                           { r.pid = 0; r.plan = kernel.Plan{} }
func (r *planStub) Snapshot(context.Context) (kernel.Metrics, error) { return kernel.Metrics{}, nil }
func (r *planStub) Disconnect(context.Context, string) error         { return nil }
func (r *planStub) Delay(context.Context, string, int) (int, error)  { return 12, nil }
func (r *planStub) Logs() []string                                   { return nil }

const testFeed = "https://feeds.example.com/private-path/feed?token=private-token"

func fakePeers(names ...string) subscription.Result {
	res := subscription.Result{Used: 20, Total: 200, Skipped: 1}
	for _, name := range names {
		res.Nodes = append(res.Nodes, map[string]any{
			"name": name, "type": "http", "port": 9443, "server": "private-peer.example.com",
			"username": "private-user", "password": "private-password",
		})
	}
	return res
}

func serviceFixture(t *testing.T, dir string) (*Panel, *planStub) {
	t.Helper()
	// Existing service tests exercise password-only Docker installations.
	// Fresh deployments use New directly so they can test setup end to end.
	legacy := filepath.Join(dir, "admin-password.txt")
	if _, err := os.Stat(filepath.Join(dir, "admin.json")); errors.Is(err, os.ErrNotExist) {
		if _, err := os.Stat(legacy); errors.Is(err, os.ErrNotExist) {
			if err := os.WriteFile(legacy, []byte("fixture-only-initial-password\n"), 0600); err != nil {
				t.Fatal(err)
			}
		}
	}
	r := new(planStub)
	s, err := New(dir, r)
	if err != nil {
		t.Fatal(err)
	}
	s.fetch = func(_ context.Context, raw string) (subscription.Result, error) {
		if raw == testFeed {
			return fakePeers("A", "B"), nil
		}
		return fakePeers("C"), nil
	}
	return s, r
}
func commitAction(t *testing.T, s *Panel, q command) {
	t.Helper()
	q.Revision = s.cfg.Revision
	if err := s.apply(context.Background(), q); err != nil {
		t.Fatalf("%s: %v", q.Action, err)
	}
	if s.cfg.Revision != q.Revision+1 {
		t.Fatalf("%s did not advance revision exactly once", q.Action)
	}
}
func startService(t *testing.T, s *Panel) {
	t.Helper()
	commitAction(t, s, command{Action: "sub.save", Name: "First", URL: testFeed, Auto: true})
	commitAction(t, s, command{Action: "start"})
}
func setAutoStart(t *testing.T, s *Panel, enabled bool) {
	t.Helper()
	commitAction(t, s, command{Action: "autostart", Enabled: &enabled})
	if s.view()["autoStart"] != enabled {
		t.Fatal("auto start setting not reflected in snapshot")
	}
}

func TestAutoStartIndependentOfManualControl(t *testing.T) {
	dir := t.TempDir()
	s, r := serviceFixture(t, dir)
	if s.view()["autoStart"] != false {
		t.Fatal("new install should default to off")
	}
	if err := s.apply(t.Context(), command{Action: "autostart", Revision: s.cfg.Revision}); err == nil {
		t.Fatal("missing enabled field accepted")
	}
	setAutoStart(t, s, true)
	checkRecovery(t, s, false, false, 0)
	s, r = serviceFixture(t, dir)
	s.Restore(t.Context())
	checkRecovery(t, s, false, false, 0)
	if s.view()["autoStart"] != true || r.activations != 0 {
		t.Fatal("setting lost or launch attempted without a profile")
	}
	commitAction(t, s, command{Action: "sub.save", Name: "First", URL: testFeed})
	checkRecovery(t, s, false, false, 0)
	commitAction(t, s, command{Action: "start"})
	commitAction(t, s, command{Action: "stop"})
	checkRecovery(t, s, false, false, 0)

	s, r = serviceFixture(t, dir)
	s.Restore(t.Context())
	checkRecovery(t, s, true, true, 0)
	pid := r.pid
	setAutoStart(t, s, false)
	checkRecovery(t, s, true, true, 0)
	if r.pid != pid || r.activations != 1 {
		t.Fatal("changing auto start interrupted the running proxy")
	}
	commitAction(t, s, command{Action: "stop"})
	commitAction(t, s, command{Action: "start"})
	r.Close()
	s, r = serviceFixture(t, dir)
	s.Restore(t.Context())
	checkRecovery(t, s, false, false, 0)
	if s.view()["autoStart"] != false || r.activations != 0 {
		t.Fatal("manual start overrode explicit opt-out")
	}
}

func configBytes(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestServiceSwitchRestoreAndStop(t *testing.T) {
	dir := t.TempDir()
	s, r := serviceFixture(t, dir)
	ctx := context.Background()
	if s.apply(ctx, command{Action: "start", Revision: s.cfg.Revision}) == nil || r.pid != 0 {
		t.Fatal("started without a subscription")
	}
	startService(t, s)
	if r.plan.Selected != "A" || r.plan.Engine != kernel.Concord {
		t.Fatal("the first activation should use Concord and the first node")
	}
	firstPID := r.pid
	stale := s.cfg.Revision
	commitAction(t, s, command{Action: "select", Name: "B"})
	if r.selections != 1 || r.pid != firstPID || r.plan.Selected != "B" {
		t.Fatal("node switch should use the existing process")
	}
	if err := s.apply(ctx, command{Action: "select", Revision: stale, Name: "A"}); !errors.Is(err, errChanged) || r.selections != 1 || r.plan.Selected != "B" {
		t.Fatal("an older device overwrote a committed selection")
	}
	commitAction(t, s, command{Action: "favorite", Name: "B"})
	commitAction(t, s, command{Action: "sub.save", Name: "Second", URL: "https://feeds.example.com/second"})
	if r.pid != firstPID {
		t.Fatal("inactive subscription or favorite restarted the process")
	}
	commitAction(t, s, command{Action: "sub.use", ID: 2})
	if r.plan.Selected != "C" || r.pid == firstPID {
		t.Fatal("active profile switch not applied")
	}
	commitAction(t, s, command{Action: "sub.use", ID: 1})
	commitAction(t, s, command{Action: "engine", Engine: kernel.Mihomo})
	commitAction(t, s, command{Action: "mode", Mode: "global"})
	if r.plan.Selected != "B" || r.plan.Engine != kernel.Mihomo || r.plan.Mode != "global" {
		t.Fatal("kernel or mode switch lost selection")
	}

	setAutoStart(t, s, true)
	rev := s.cfg.Revision
	r.Close()
	restored, second := serviceFixture(t, dir)
	restored.Restore(ctx)
	if restored.cfg.Revision != rev || second.pid == 0 || second.plan.Engine != kernel.Mihomo || second.plan.Selected != "B" || second.plan.Mode != "global" {
		t.Fatal("restart lost the saved Mihomo selection or route")
	}
	if second.plan.Nodes[0]["port"] != 9443 || !slices.Equal(restored.cfg.find(1).Favorites, []string{"B"}) {
		t.Fatal("restart lost integer port or favorites")
	}
	setAutoStart(t, restored, false)
	commitAction(t, restored, command{Action: "stop"})
	if second.pid != 0 || restored.cfg.Running {
		t.Fatal("stop did not persist")
	}
	stopped, third := serviceFixture(t, dir)
	stopped.Restore(ctx)
	if third.activations != 0 || stopped.view()["running"] != false {
		t.Fatal("stopped configuration was auto-started")
	}
}

func TestServiceFailureIsolation(t *testing.T) {
	dir := t.TempDir()
	s, r := serviceFixture(t, dir)
	startService(t, s)
	before := configBytes(t, s.file)
	file := s.file
	rev, pid := s.cfg.Revision, r.pid
	ctx := context.Background()
	attempted := func(q command) {
		t.Helper()
		q.Revision = rev
		if err := s.apply(ctx, q); err == nil {
			t.Fatalf("%s unexpectedly succeeded", q.Action)
		}
		b, err := json.Marshal(s.cfg)
		if err != nil || !bytes.Equal(b, before) || !bytes.Equal(configBytes(t, file), before) {
			t.Fatalf("%s changed the committed configuration", q.Action)
		}
	}
	r.selectErr = errors.New("private-controller-error")
	attempted(command{Action: "select", Name: "B"})
	r.activateErr = &kernel.RollbackError{Cause: errors.New("private-controller-error")}
	attempted(command{Action: "engine", Engine: kernel.Mihomo})
	s.fetch = func(context.Context, string) (subscription.Result, error) {
		return subscription.Result{}, errors.New("download unavailable")
	}
	attempted(command{Action: "sub.update", ID: 1})
	if r.pid != pid || r.plan.Selected != "A" || r.plan.Engine != kernel.Concord {
		t.Fatal("failure displaced the working route")
	}

	// Treat an existing regular file as the parent directory. Atomic writes
	// must fail deterministically, including when tests run as root.
	s.file = filepath.Join(file, "not-a-directory")
	attempted(command{Action: "select", Name: "B"})
	if r.pid == 0 || r.pid == pid || r.plan.Selected != "A" || r.selections != 2 {
		t.Fatal("failed persistence did not restore the previous active route")
	}
	attempted(command{Action: "stop"})
	if r.pid == 0 || r.plan.Selected != "A" {
		t.Fatal("failed persistence after stop did not restart the previous plan")
	}
	r.activateErr = errors.New("private-controller-error")
	attempted(command{Action: "select", Name: "B"})
	if r.pid != 0 || s.view()["running"] != false {
		t.Fatal("failed recovery must close the uncommitted proxy")
	}

	public, err := json.Marshal(s.view())
	if err != nil {
		t.Fatal(err)
	}
	admin := strings.TrimSpace(string(configBytes(t, filepath.Join(dir, "admin-password.txt"))))
	for _, secret := range []string{"private-path", "private-token", "private-peer.example.com", "private-user", "private-password", "private-controller-error", admin} {
		if bytes.Contains(public, []byte(secret)) {
			t.Fatal("the public state exposed a private field")
		}
	}
	if !bytes.Contains(public, []byte("feeds.example.com")) {
		t.Fatal("subscription hostname missing")
	}
	if info, err := os.Stat(file); err != nil || info.Mode().Perm()&0077 != 0 {
		t.Fatal("config.json is accessible to other users")
	}
}

func TestServiceScheduledUpdates(t *testing.T) {
	s, r := serviceFixture(t, t.TempDir())
	startService(t, s)
	commitAction(t, s, command{Action: "select", Name: "B"})
	commitAction(t, s, command{Action: "favorite", Name: "B"})
	ctx := context.Background()
	count := 0
	s.fetch = func(context.Context, string) (subscription.Result, error) {
		count++
		if count == 1 {
			return subscription.Result{}, errors.New("offline")
		}
		return fakePeers("C", "D"), nil
	}
	s.autoUpdate(ctx)
	if count != 0 {
		t.Fatal("fresh subscription updated early")
	}
	s.cfg.find(1).Updated = time.Now().Add(-25 * time.Hour).UnixMilli()
	rev, pid := s.cfg.Revision, r.pid
	s.autoUpdate(ctx)
	if count != 1 || s.cfg.Revision != rev || r.pid != pid || r.plan.Selected != "B" {
		t.Fatal("failed update disturbed active subscription")
	}
	s.autoUpdate(ctx)
	if count != 1 {
		t.Fatal("automatic failure was retried immediately")
	}
	commitAction(t, s, command{Action: "sub.update", ID: 1})
	if count != 2 || s.cfg.Revision != rev+1 || r.pid == pid || r.plan.Selected != "C" || len(s.cfg.find(1).Favorites) != 0 {
		t.Fatal("manual refresh during backoff did not replace a removed node and prune its favorite")
	}
}

func TestPanelRuleFiltering(t *testing.T) {
	fallback := Rule{ID: 4, Type: "MATCH", Target: nodePolicy, Enabled: true}
	base := []Rule{
		{ID: 1, Type: "DOMAIN-SUFFIX", Value: "example.com", Target: "DIRECT", Enabled: true},
		{ID: 2, Type: "NETWORK", Value: "UDP", Target: "REJECT", Enabled: false},
		{ID: 3, Type: "IP-CIDR", Value: "10.0.0.0/8", Target: "REJECT", Enabled: true},
		fallback,
	}
	lines, err := ruleLines(base)
	if err != nil || !slices.Equal(lines, []string{"DOMAIN-SUFFIX,example.com,DIRECT", "IP-CIDR,10.0.0.0/8,REJECT,no-resolve", "MATCH," + kernel.Group}) {
		t.Fatalf("bad generated rules: %q %v", lines, err)
	}
	for _, bad := range []Rule{
		{5, "DOMAIN", "bad,other", "DIRECT", true},
		{5, "DOMAIN-SUFFIX", "EXAMPLE.COM", "DIRECT", true},
		{5, "NETWORK", "ANY", "REJECT", true},
		{5, "IP-CIDR", "10.0.0.0/35", "DIRECT", true},
		{5, "DST-PORT", "65536", "DIRECT", true},
		{5, "DOMAIN", "test.example", "other", true},
		{5, "MATCH", "", "DIRECT", true},
		{1, "DOMAIN", "test.example", "REJECT", true},
	} {
		if _, err := ruleLines([]Rule{base[0], bad, fallback}); err == nil {
			t.Errorf("accepted invalid rule %+v", bad)
		}
	}
	fallback.Enabled = false
	for _, bad := range [][]Rule{nil, base[:3], {fallback}} {
		if _, err := ruleLines(bad); err == nil {
			t.Error("missing or disabled fallback accepted")
		}
	}
}

// Keep this fixture independent of the current Go structs so a schema or
// credential format change cannot silently invalidate an existing data volume.
func TestExistingDataVolume(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{
		"admin.json":         `{"Salt":"fixture-salt-0001","Digest":"CdISj/XKUe002hzg/YmJJxyAEN8zdd2os4zxRiIV2Og="}`,
		"proxy-password.txt": "example-fixture-proxy\n",
		"config.json": `{
			"Revision":17,"Engine":"concord","Mode":"rule","Running":true,"Active":2,"Next":3,
			"Profiles":[{"ID":2,"Name":"Existing","Selected":"B","Favorites":["B"],
				"Data":{"Nodes":[{"name":"B","type":"http","server":"example.test","port":9001}]}}],
			"Rules":[{"id":8,"type":"DOMAIN-SUFFIX","value":"example.org","target":"DIRECT","enabled":true},
				{"id":9,"type":"MATCH","value":"","target":"节点选择","enabled":true}],
			"Host":"192.168.0.15","Port":17890}`,
	}
	for name, data := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	s, r := serviceFixture(t, dir)
	s.Restore(t.Context())
	session := adminLogin(t, s, "example-fixture-admin")
	if session.Name != "mewbox_session" {
		t.Fatal("wrong session cookie name")
	}
	servePanel(t, s, apiRequest("/api/state", "", session), 200)
	servePanel(t, s, apiRequest("/api/proxy-password", "{}", session), 404)
	if s.view()["autoStart"] != true || s.cfg.Revision != 17 || s.cfg.Host != "192.168.0.15" || s.cfg.Port != 17890 ||
		r.plan.Engine != kernel.Concord || r.plan.Selected != "B" ||
		!slices.Equal(r.plan.Rules, []string{"DOMAIN-SUFFIX,example.org,DIRECT", "MATCH,SmokeChoice"}) {
		t.Fatal("previous address, rules or active route not restored")
	}
	for name, data := range files {
		if string(configBytes(t, filepath.Join(dir, name))) != data {
			t.Fatalf("restore unexpectedly rewrote %s", name)
		}
	}
}
