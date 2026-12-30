package kernel

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func mixedListener(t *testing.T, method byte) string {
	t.Helper()
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	t.Cleanup(func() {
		ln.Close()
		<-done
	})
	go func() {
		defer close(done)
		conn, err := ln.Accept()
		if err != nil {
			t.Error(err)
			return
		}
		defer conn.Close()
		conn.SetDeadline(time.Now().Add(time.Second))
		var greeting [3]byte
		if _, err := io.ReadFull(conn, greeting[:]); err != nil || greeting != [3]byte{5, 1, 0} {
			t.Errorf("expected a SOCKS5 greeting offering no authentication only, got %v (%v)", greeting, err)
			return
		}
		if _, err := conn.Write([]byte{5, method}); err != nil {
			t.Error(err)
		}
	}()
	return ln.Addr().String()
}

func TestMixedRejectsCredentialChallenge(t *testing.T) {
	for _, method := range []byte{2, 255} {
		c := candidate{mixed: mixedListener(t, method)}
		if c.checkMixed(t.Context()) == nil {
			t.Errorf("method %d should not be ready", method)
		}
	}
}

func TestMixedRequiresCredentialChallenge(t *testing.T) {
	c := candidate{mixed: mixedListener(t, 0), authenticated: true}
	if c.checkMixed(t.Context()) == nil {
		t.Error("password-protected listener accepted anonymous clients")
	}
}

// Reproduce the startup window seen on QEMU ARM64: /version succeeds
// before the configured group exists. No select may be sent in that gap.
func TestReadyWaitsForGroup(t *testing.T) {
	var gets, puts atomic.Int32
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/version":
			fmt.Fprint(w, `{"version":"test"}`)
		case r.URL.Path != "/proxies/"+Group:
			t.Errorf("unexpected path %s", r.URL.Path)
			w.WriteHeader(400)
		case r.Method == "PUT":
			if gets.Load() < 2 {
				t.Error("selection before group initialization")
			}
			puts.Add(1)
			w.WriteHeader(204)
		case gets.Add(1) == 1:
			w.WriteHeader(404)
		default:
			fmt.Fprint(w, `{"all":["A","B"],"now":"B"}`)
		}
	}))
	defer api.Close()
	p := process{candidate: candidate{mixed: mixedListener(t, 0), controller: strings.TrimPrefix(api.URL, "http://"), members: []string{"A", "B"}}}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := p.waitReady(ctx, "B"); err != nil {
		t.Fatal(err)
	}
	if puts.Load() != 1 || p.version != "test" {
		t.Fatalf("unexpected status: %d writes, version %s", puts.Load(), p.version)
	}
}

func TestProfileBoundary(t *testing.T) {
	const valid = `proxies:
  - {name: A, type: http, server: 127.0.0.1, port: 18181}
proxy-groups:
  - {name: SmokeChoice, type: select, proxies: [DIRECT, A]}
rules:
  - MATCH,SmokeChoice
`
	if _, err := Parse([]byte(valid), "A"); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{
		valid + "secret: x",
		valid + "authentication: [nas:foreign-password]",
		valid + "tun: {enable: true}",
		valid + "---\nmode: global\n",
		strings.ReplaceAll(valid, "127.0.0.1", "192.0.2.1"),
		strings.ReplaceAll(valid, "18181", "65536"),
		strings.ReplaceAll(valid, "[DIRECT, A]", "[DIRECT]"),
	} {
		if _, err := Parse([]byte(bad), "A"); err == nil {
			t.Fatalf("accepted invalid lab profile %s", bad)
		}
	}
}
