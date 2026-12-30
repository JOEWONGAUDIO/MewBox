package panel

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"testing"
	"time"
)

func TestDelayPolicyAndFailureCache(t *testing.T) {
	dir := t.TempDir()
	s, core := serviceFixture(t, dir)
	startService(t, s)
	if s.view()["delayTimeout"] != 5 {
		t.Fatal("wrong initial timeout")
	}
	initialActivations := core.activations
	session := &http.Cookie{Name: sessionName, Value: "probe-test-session"}
	s.auth.sessions[session.Value] = time.Now().Add(time.Minute)
	servePanel(t, s, apiRequest("/api/consent", validConsentBody, session), 200)
	probe := &httpProbeStub{planStub: core}
	s.core = probe
	measure := func() string {
		t.Helper()
		req := fmt.Sprintf(`{"name":"A","revision":%d}`, s.cfg.Revision)
		resp := servePanel(t, s, apiRequest("/api/delay", req, session), 200)
		return resp.Body.String()
	}
	for _, bad := range []string{"0", "-1", "6", "10.1", "16", "null"} {
		rev := s.cfg.Revision
		req := fmt.Sprintf(`{"action":"delay.timeout","revision":%d,"delayTimeout":%s}`, rev, bad)
		servePanel(t, s, apiRequest("/api/action", req, session), 400)
		if s.cfg.Revision != rev || s.cfg.DelayTimeout != 5 {
			t.Fatal("invalid timeout changed configuration")
		}
	}
	for _, seconds := range []int{10, 5, 15} {
		commitAction(t, s, command{Action: "delay.timeout", DelayTimeout: seconds})
		if s.view()["delayTimeout"] != seconds || len(s.delays) != 0 || core.activations != initialActivations {
			t.Fatal("setting change restarted the core or kept stale data")
		}
		probe.onProbe = func() (int, error) { return 0, context.DeadlineExceeded }
		if got := measure(); got != "{\"delay\":-1,\"delayReason\":\"timeout\"}\n" || probe.timeout != seconds || s.delays["A"].Reason != "timeout" {
			t.Fatalf("bad timeout response: %s", got)
		}
		probe.onProbe = func() (int, error) { return 0, errors.New("private.example?token=do-not-display") }
		if got := measure(); got != "{\"delay\":-1,\"delayReason\":\"unavailable\"}\n" {
			t.Fatalf("unsanitized probe failure: %q", got)
		}
		probe.onProbe = func() (int, error) { return 77, nil }
		if got := measure(); got != "{\"delay\":77}\n" || s.delays["A"].Reason != "" {
			t.Fatalf("did not clear previous reason: %s", got)
		}
	}
	saved, _ := serviceFixture(t, dir)
	if saved.cfg.DelayTimeout != 15 {
		t.Fatal("lost saved timeout")
	}
	data := configBytes(t, s.file)
	legacy := bytes.Replace(data, []byte(`"DelayTimeout":15,`), nil, 1)
	if bytes.Equal(data, legacy) {
		t.Fatal("missing serialized timeout")
	}
	if err := os.WriteFile(s.file, legacy, 0600); err != nil {
		t.Fatal(err)
	}
	old, _ := serviceFixture(t, dir)
	if old.cfg.DelayTimeout != 5 || len(old.cfg.Profiles) != 1 {
		t.Fatal("legacy migration failed")
	}
}
