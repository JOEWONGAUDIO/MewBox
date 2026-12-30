package kernel

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"go.yaml.in/yaml/v3"
)

func TestLiveProfile(t *testing.T) {
	l := NewLive(t.TempDir(), "", 7890, 9090, true)
	p := Plan{Engine: Mihomo, Mode: "global", Selected: "node", Nodes: []map[string]any{{"name": "node"}}}
	c, err := l.profile(p)
	if err != nil {
		t.Fatal(err)
	}
	if !c.AllowLAN || c.Mixed != 7890 || c.Mode != "rule" || !slices.Equal(c.Rules, []string{"MATCH," + Group}) {
		t.Fatal("wrong production settings")
	}
	profile, err := yaml.Marshal(c)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(profile), "authentication:") {
		t.Fatal("mixed listener must be anonymous by default")
	}
	p.Auth = "nas:fixture:密 码 #"
	c, err = l.profile(p)
	if err != nil || !slices.Equal(c.Authentication, []string{p.Auth}) {
		t.Fatal("did not preserve the configured mixed listener password")
	}
	for _, credential := range []string{"nas", "nas:", "wrong:valid-password", "nas:1234567",
		"nas: 12345678", "nas:12345678 ", "nas:test\x00test", "nas:test\ntest", "nas:test\u2028test",
		"nas:test\u2029test", "nas:test\xfftest", "nas:" + strings.Repeat("密", 43)} {
		p.Auth = credential
		if _, err = l.profile(p); err == nil || strings.Contains(err.Error(), p.Auth) {
			t.Fatal("invalid credential was accepted or leaked")
		}
	}
	p.Auth = ""
	p.Nodes = append(p.Nodes, p.Nodes[0])
	if _, err = l.profile(p); err == nil {
		t.Fatal("accepted duplicate member")
	}
	p.Nodes = nil
	if _, err = l.profile(p); err == nil {
		t.Fatal("accepted an empty profile")
	}
	for _, id := range []string{"", "..", "/", "../configs", "?all", "1%2f2"} {
		if err = l.Disconnect(context.Background(), id); err == nil || errors.Is(err, errStopped) {
			t.Fatalf("bad connection ID %q accepted", id)
		}
	}
}

func fakeLive(t *testing.T, handler http.HandlerFunc, members ...string) *Live {
	t.Helper()
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer nonce" {
			t.Error("missing controller credentials")
		}
		handler(w, r)
	}))
	t.Cleanup(api.Close)
	l := NewLive("", "", 1, 2, false)
	l.active = &process{
		candidate: candidate{secret: "nonce", members: members, controller: strings.TrimPrefix(api.URL, "http://")},
		cmd:       &exec.Cmd{Process: &os.Process{Pid: 17}},
		done:      make(chan struct{}),
	}
	l.selected = members[0]
	return l
}

func TestLiveDelayParallelism(t *testing.T) {
	const name = "香港 01?x=1#A"
	release := make(chan struct{})
	var once sync.Once
	unblock := func() { once.Do(func() { close(release) }) }
	defer unblock()
	started := make(chan struct{}, 8)
	var concurrent atomic.Int32
	l := fakeLive(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/connections" {
			fmt.Fprint(w, `{"downloadTotal":123,"uploadTotal":45,"connections":[],"memory":90}`)
			return
		}
		if r.URL.EscapedPath() != "/proxies/"+url.PathEscape(name)+"/delay" || r.URL.Query().Get("url") != delayTarget || r.URL.Query().Get("timeout") != "5000" {
			t.Errorf("unexpected delay request: %s", r.URL)
		}
		if concurrent.Add(1) > 4 {
			t.Error("more than four parallel requests")
		}
		defer concurrent.Add(-1)
		started <- struct{}{}
		<-release
		fmt.Fprint(w, `{"delay":39}`)
	}, name)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	results := make(chan error, 8)
	for i := 0; i < 8; i++ {
		go func() {
			ms, err := l.Delay(ctx, name, 5)
			if err == nil && ms != 39 {
				err = fmt.Errorf("got %d ms", ms)
			}
			results <- err
		}()
	}
	for i := 0; i < 4; i++ {
		select {
		case <-started:
		case <-ctx.Done():
			t.Fatal("expected four concurrent probes")
		}
	}
	done := make(chan struct{})
	go func() {
		if l.Status().PID != 17 {
			t.Error("lost active status while probing")
		}
		m, err := l.Snapshot(ctx)
		if err != nil || m.Download != 123 || m.Upload != 45 || m.Memory != 90 {
			t.Errorf("lost metrics while probing: %+v %v", m, err)
		}
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("network probe blocked status or snapshot")
	}
	unblock()
	for i := 0; i < 8; i++ {
		if err := <-results; err != nil {
			t.Fatal(err)
		}
	}
}

func TestLiveSelectConfirmsController(t *testing.T) {
	var updates atomic.Int32
	l := fakeLive(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "PUT" {
			updates.Add(1)
			w.WriteHeader(204)
			return
		}
		// Pretend the PUT succeeded, but report that the old selection remains.
		fmt.Fprint(w, `{"now":"first","all":["first","second"]}`)
	}, "first", "second")
	if err := l.Select(context.Background(), "second"); err == nil || l.Status().Selected != "first" || updates.Load() != 2 {
		t.Fatal("accepted unconfirmed change or skipped restoration")
	}
}
