// Package fixture supplies loopback-only HTTP services for real kernel tests.
package fixture

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const timeout = 5 * time.Second

type Node struct {
	Name string `json:"name"`
	Host string `json:"server"`
	Port int    `json:"port"`
}

type endpoint struct {
	server *http.Server
	ln     net.Listener
}

type Lab struct {
	origin  string
	nodes   []Node
	servers []endpoint
	ctx     context.Context
	cancel  context.CancelFunc
	relays  sync.RWMutex
	// Record the upstream's outgoing socket, not any client-supplied headers.
	routes  sync.Map // peer address -> node name
	pending sync.Map // unique path -> *atomic.Bool (seen at origin)
}

func Start() (*Lab, error) {
	l := &Lab{}
	mux := http.NewServeMux()
	mux.HandleFunc("/", l.serveOrigin)
	mux.HandleFunc("/subscription", l.subscription)
	addr, err := l.bind(mux)
	if err != nil {
		return nil, err
	}
	l.origin = addr.String()
	for _, name := range []string{"A", "B"} {
		addr, err := l.bind(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { l.relay(name, w, r) }))
		if err != nil {
			l.Close()
			return nil, err
		}
		l.nodes = append(l.nodes, Node{Name: name, Host: addr.IP.String(), Port: addr.Port})
	}
	l.serve()
	return l, nil
}

func (l *Lab) bind(h http.Handler) (*net.TCPAddr, error) {
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	s := &http.Server{Handler: h, ReadTimeout: timeout, WriteTimeout: timeout}
	l.servers = append(l.servers, endpoint{s, ln})
	return ln.Addr().(*net.TCPAddr), nil
}

// Bind every port and initialize the profile before publishing any handlers.
func (l *Lab) serve() {
	l.ctx, l.cancel = context.WithCancel(context.Background())
	for _, s := range l.servers {
		go s.server.Serve(s.ln)
	}
}

func (l *Lab) Close() {
	if l.cancel != nil {
		l.cancel()
	}
	for _, s := range l.servers {
		_ = s.server.Close()
		_ = s.ln.Close() // Also covers startup failure or Serve not scheduled yet.
	}
	// Server.Close does not wait for hijacked connections.
	l.relays.Lock()
	l.relays.Unlock()
}

func (l *Lab) Nodes() []Node           { return append([]Node(nil), l.nodes...) }
func (l *Lab) OriginURL() string       { return "http://" + l.origin }
func (l *Lab) SubscriptionURL() string { return l.OriginURL() + "/subscription" }

func (l *Lab) subscription(w http.ResponseWriter, _ *http.Request) {
	type proxy struct {
		Node
		Type string `json:"type"`
	}
	var nodes []proxy
	for _, n := range l.nodes {
		nodes = append(nodes, proxy{Node: n, Type: "http"})
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"proxies":      nodes,
		"proxy-groups": []map[string]any{{"name": "SmokeChoice", "type": "select", "proxies": []string{"DIRECT", "REJECT", "A", "B"}}},
		"rules":        []string{"MATCH,SmokeChoice"},
	})
}

func (l *Lab) serveOrigin(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Connection", "close")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if r.Method != http.MethodGet {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	route := "DIRECT"
	if node, ok := l.routes.Load(r.RemoteAddr); ok {
		route = node.(string)
	}
	if seen, ok := l.pending.Load(r.URL.Path); ok {
		seen.(*atomic.Bool).Store(true)
	} else if r.URL.Path != "/" && r.URL.Path != "/health" {
		http.NotFound(w, r)
		return
	}
	fmt.Fprint(w, route, " ", r.URL.Path)
}

// relay accepts absolute-form GET and CONNECT. The dial target is always the
// fixture's own origin, even if a client sends a misleading URL or Host.
func (l *Lab) relay(name string, w http.ResponseWriter, r *http.Request) {
	l.relays.RLock()
	defer l.relays.RUnlock()
	if l.ctx.Err() != nil {
		return
	}
	tunnel := r.Method == http.MethodConnect
	if r.Host != l.origin || (!tunnel && (r.Method != http.MethodGet || r.URL.Scheme != "http" || r.URL.Host != l.origin)) {
		http.Error(w, "fixture target only", http.StatusForbidden)
		return
	}
	dst, err := (&net.Dialer{Timeout: timeout}).DialContext(l.ctx, "tcp4", l.origin)
	if err != nil {
		http.Error(w, "origin unavailable", http.StatusBadGateway)
		return
	}
	peer := dst.LocalAddr().String()
	l.routes.Store(peer, name)
	defer l.routes.Delete(peer)
	src, buf, err := w.(http.Hijacker).Hijack()
	if err != nil {
		_ = dst.Close()
		return
	}
	closeBoth := func() {
		_ = src.Close()
		_ = dst.Close()
	}
	stop := context.AfterFunc(l.ctx, closeBoth)
	var upstream sync.WaitGroup
	defer func() {
		stop()
		closeBoth()
		upstream.Wait()
	}()
	deadline := time.Now().Add(timeout)
	_ = src.SetDeadline(deadline)
	_ = dst.SetDeadline(deadline)
	if tunnel {
		if _, err := io.WriteString(src, "HTTP/1.1 200 Connection Established\r\n\r\n"); err != nil {
			return
		}
		upstream.Add(1)
		go func() {
			defer upstream.Done()
			_, _ = io.Copy(dst, buf.Reader)
			_ = dst.(*net.TCPConn).CloseWrite()
		}()
	} else {
		r.Close = true
		if err := r.Write(dst); err != nil {
			return
		}
	}
	_, _ = io.Copy(src, dst)
}

// ProbeBlocked targets a second healthy local port outside the only allowed
// destination. Select DIRECT first so the test cannot pass merely because an
// upstream fixture also rejects unfamiliar destinations.
func (l *Lab) ProbeBlocked(ctx context.Context, proxyAddr, protocol string) error {
	other := &Lab{}
	addr, err := other.bind(http.HandlerFunc(other.serveOrigin))
	if err != nil {
		return err
	}
	other.origin = addr.String()
	other.serve()
	defer other.Close()
	return other.Probe(ctx, proxyAddr, protocol, "REJECT")
}

// Probe checks an end-to-end request, independently of the controller's "now".
// Every request has a fresh transport and a fresh path, even during a retry.
func (l *Lab) Probe(ctx context.Context, proxyAddr, protocol, want string) error {
	if protocol != "http" && protocol != "socks5" {
		return fmt.Errorf("unsupported protocol %q", protocol)
	}
	switch want {
	case "DIRECT", "REJECT", "A", "B":
	default:
		return fmt.Errorf("unknown route %q", want)
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	var nonce [16]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		return err
	}
	path := fmt.Sprintf("/probe/%x", nonce)
	var seen, connected atomic.Bool
	l.pending.Store(path, &seen)
	defer l.pending.Delete(path)
	tr := &http.Transport{
		Proxy:             http.ProxyURL(&url.URL{Scheme: protocol, Host: proxyAddr}),
		DisableKeepAlives: true,
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			if addr != proxyAddr {
				return nil, fmt.Errorf("proxy bypass to %s", addr)
			}
			c, err := (&net.Dialer{}).DialContext(ctx, network, addr)
			connected.Store(err == nil)
			return c, err
		},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, l.OriginURL()+path, nil)
	if err != nil {
		return err
	}
	res, err := tr.RoundTrip(req)
	if res != nil {
		defer res.Body.Close()
	}
	if want == "REJECT" {
		if !connected.Load() {
			return fmt.Errorf("cannot verify rejection, proxy unreachable: %w", err)
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if res != nil && (res.StatusCode < 400 || res.StatusCode == http.StatusProxyAuthRequired) {
			return fmt.Errorf("expected rejection, got HTTP %d", res.StatusCode)
		}
		// Rejection may be an EOF, SOCKS refusal, or HTTP error. Confirm that
		// the origin is still healthy and never saw this specific request.
		health, _ := http.NewRequestWithContext(ctx, http.MethodGet, l.OriginURL()+"/health", nil)
		check, checkErr := (&http.Transport{DisableKeepAlives: true}).RoundTrip(health)
		if checkErr != nil {
			return fmt.Errorf("origin unavailable: %w", checkErr)
		}
		check.Body.Close()
		if check.StatusCode != http.StatusOK || seen.Load() {
			return fmt.Errorf("expected REJECT, origin health=%d probe seen=%t", check.StatusCode, seen.Load())
		}
		return nil
	}
	if err != nil {
		return err
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, 256))
	if err != nil {
		return err
	}
	route, marker, ok := strings.Cut(string(body), " ")
	if !seen.Load() || res.StatusCode != http.StatusOK || !ok || marker != path {
		return fmt.Errorf("expected %s, got HTTP %d, origin seen=%t, invalid response", want, res.StatusCode, seen.Load())
	}
	if route != want {
		return &RouteMismatch{want, route}
	}
	return nil
}

// RouteMismatch means the unique probe reached our origin via the wrong node.
type RouteMismatch struct{ Expected, Actual string }

func (e *RouteMismatch) Error() string {
	return fmt.Sprintf("expected %s, observed %s", e.Expected, e.Actual)
}
