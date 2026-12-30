package fixture

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func newLab(t *testing.T) *Lab {
	t.Helper()
	l, err := Start()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(l.Close)
	return l
}

func nodeAddr(n Node) string { return fmt.Sprintf("%s:%d", n.Host, n.Port) }

func TestSubscriptionAndRoutes(t *testing.T) {
	t.Setenv("NO_PROXY", "*")
	l := newLab(t)
	res, err := http.Get(l.SubscriptionURL())
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var profile struct {
		Proxies []Node                  `json:"proxies"`
		Groups  []struct{ Name string } `json:"proxy-groups"`
		Rules   []string                `json:"rules"`
	}
	if err := json.NewDecoder(res.Body).Decode(&profile); err != nil {
		t.Fatal(err)
	}
	if len(profile.Proxies) != 2 || len(profile.Groups) != 1 || profile.Groups[0].Name != "SmokeChoice" || len(profile.Rules) != 1 || profile.Rules[0] != "MATCH,SmokeChoice" {
		t.Fatalf("incorrect subscription: %+v", profile)
	}
	for i, n := range profile.Proxies {
		if n != l.Nodes()[i] {
			t.Fatalf("unexpected node: %+v", n)
		}
		proxy := nodeAddr(n)
		if err := l.Probe(context.Background(), proxy, "http", n.Name); err != nil {
			t.Fatal(err)
		}
		for _, wrong := range []string{"DIRECT", "REJECT", profile.Proxies[1-i].Name} {
			if err := l.Probe(context.Background(), proxy, "http", wrong); err == nil {
				t.Errorf("missed mismatch: %s not %s", n.Name, wrong)
			}
		}
	}
}

func TestConnect(t *testing.T) {
	l := newLab(t)
	for _, n := range l.Nodes() {
		c, err := net.DialTimeout("tcp", nodeAddr(n), timeout)
		if err != nil {
			t.Fatal(err)
		}
		defer c.Close()
		_ = c.SetDeadline(time.Now().Add(timeout))
		reader := bufio.NewReader(c)
		fmt.Fprintf(c, "CONNECT %[1]s HTTP/1.1\r\nHost: %[1]s\r\n\r\nGET /health HTTP/1.1\r\nHost: %[1]s\r\n\r\n", l.origin)
		connect, err := http.ReadResponse(reader, &http.Request{Method: http.MethodConnect})
		if err != nil {
			t.Fatal(err)
		}
		if connect.StatusCode != 200 {
			t.Fatal(connect.Status)
		}
		res, err := http.ReadResponse(reader, &http.Request{Method: http.MethodGet})
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(res.Body)
		res.Body.Close()
		if err != nil || string(body) != n.Name+" /health" {
			t.Fatalf("wrong tunnel response %q: %v", body, err)
		}
	}
}

func TestOnlyOriginAllowed(t *testing.T) {
	l := newLab(t)
	for _, method := range []string{http.MethodGet, http.MethodConnect} {
		c, err := net.DialTimeout("tcp", nodeAddr(l.Nodes()[0]), timeout)
		if err != nil {
			t.Fatal(err)
		}
		defer c.Close()
		_ = c.SetDeadline(time.Now().Add(timeout))
		target := "127.0.0.1:1"
		if method == http.MethodGet {
			target = "http://" + target + "/"
		}
		fmt.Fprintf(c, "%s %s HTTP/1.1\r\nHost: %s\r\n\r\n", method, target, l.origin)
		res, err := http.ReadResponse(bufio.NewReader(c), &http.Request{Method: method})
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.StatusCode != http.StatusForbidden {
			t.Errorf("external target returned %d", res.StatusCode)
		}
	}
}

func TestRejectNeedsHealthyServices(t *testing.T) {
	l := newLab(t)
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusBadGateway) }))
	defer proxy.Close()
	addr := proxy.Listener.Addr().String()
	if err := l.Probe(context.Background(), addr, "http", "REJECT"); err != nil {
		t.Fatal(err)
	}
	proxy.Close()
	if err := l.Probe(context.Background(), addr, "http", "REJECT"); err == nil {
		t.Fatal("offline proxy counted as REJECT")
	}
	for _, want := range []string{"DIRECT", "REJECT"} {
		fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if want == "DIRECT" {
				fmt.Fprint(w, "DIRECT ", r.URL.Path)
				return
			}
			// A 502 after forwarding is a failure, not proof of a blocked request.
			res, err := http.Get(l.OriginURL() + r.URL.Path)
			if err != nil {
				t.Error(err)
				return
			}
			res.Body.Close()
			w.WriteHeader(http.StatusBadGateway)
		}))
		if err := l.Probe(context.Background(), fake.Listener.Addr().String(), "http", want); err == nil {
			t.Errorf("false positive for %s", want)
		}
		fake.Close()
	}
}

func TestProbeBlockedAndNoEcho(t *testing.T) {
	l := newLab(t)
	proxy := nodeAddr(l.Nodes()[0])
	if err := l.ProbeBlocked(context.Background(), proxy, "http"); err != nil {
		t.Fatal(err)
	}

	res, err := http.Get(l.OriginURL() + "/unsafe-content")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	body, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusNotFound || res.Header.Get("Content-Type") != "text/plain; charset=utf-8" || string(body) != "404 page not found\n" {
		t.Errorf("unexpected response to unregistered path: %d %q", res.StatusCode, body)
	}
}

func TestCloseReleasesListeners(t *testing.T) {
	// An immediate Close can precede Serve registering a listener.
	for range 10 {
		l := newLab(t)
		l.Close()
		for _, s := range l.servers {
			addr := s.ln.Addr().String()
			ln, err := net.Listen("tcp4", addr)
			if err != nil {
				t.Fatalf("listener %s still allocated after Close: %v", addr, err)
			}
			ln.Close()
		}
	}
}

func TestCloseDrainsActiveTunnel(t *testing.T) {
	l := newLab(t)
	c, err := net.DialTimeout("tcp", nodeAddr(l.Nodes()[0]), timeout)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(timeout))
	reader := bufio.NewReader(c)
	fmt.Fprintf(c, "CONNECT %[1]s HTTP/1.1\r\nHost: %[1]s\r\n\r\n", l.origin)
	response, err := http.ReadResponse(reader, &http.Request{Method: http.MethodConnect})
	if err != nil {
		t.Fatal(err)
	}
	if response.StatusCode != http.StatusOK {
		t.Fatal(response.Status)
	}
	l.Close()
	if _, err := reader.ReadByte(); err != io.EOF {
		t.Fatalf("expected closed tunnel, got %v", err)
	}
	l.routes.Range(func(k, v any) bool {
		t.Errorf("unreleased upstream: %v (%v)", k, v)
		return false
	})
}
