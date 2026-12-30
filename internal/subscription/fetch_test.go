package subscription

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
)

func TestValidateURL(t *testing.T) {
	for _, raw := range []string{
		"https://provider.example/path?token=abc%2Fdef", "https://provider.example:8443/s",
		"https://8.8.8.8/a", "https://[2606:4700:4700::1111]:8443/sub",
	} {
		if err := ValidateURL(raw); err != nil {
			t.Errorf("unexpected failure: %v", err)
		}
	}
	for _, raw := range []string{
		"", "http://site.example/s", "file:///profile", "https:opaque", "//provider.example",
		"https://u:secret-token@provider.example", "https://@provider.example", "https://provider.example:0",
		"https://provider.example:", "https://provider.example:65536", "https://provider.example/abc#secret-token",
		"https://[provider.example]/", "https://2606:4700:4700::1111/",
		"https://provider.example/\nsecret-token", "https://provider.example/" + strings.Repeat("a", 8192),
		"https://localhost/", "https://localhost./", "https://v.localhost/", "https://lan-host",
		"https://127.0.0.1", "https://127.0.0.1.", "https://127.1", "https://2130706433", "https://0177.0.0.1",
		"https://0x7f.0.0.1", "https://192.168.0.1", "https://100.64.1.1", "https://172.16.0.1",
		"https://0.2.3.4", "https://168.63.129.16", "https://169.254.169.254", "https://192.0.0.8",
		"https://198.18.2.3", "https://192.0.2.1", "https://203.0.113.1", "https://224.0.0.1",
		"https://240.1.1.1", "https://[::]", "https://[::1]", "https://[::ffff:10.1.2.3]",
		"https://[2001:db8::a]", "https://[64:ff9b::7f00:1]", "https://[2002:7f00:1::1]",
		"https://[fd00::1]", "https://[fe80::1%25eth0]", "https://[ff01::3]",
	} {
		if err := ValidateURL(raw); err == nil || strings.Contains(err.Error(), "secret-token") {
			t.Errorf("not safely rejected: %.50s", raw)
		}
	}
}

func TestDNSRebinding(t *testing.T) {
	public := netip.MustParseAddr("8.8.8.8")
	private := netip.MustParseAddr("::ffff:169.254.169.254")
	resolutions := 0
	attempts := 0
	dial := publicDial(func(_ context.Context, network, host string) ([]netip.Addr, error) {
		resolutions++
		if host != "provider.example." || network != "ip" {
			t.Fatalf("incorrect lookup %s %s", network, host)
		}
		if resolutions == 1 {
			return []netip.Addr{public}, nil
		}
		return []netip.Addr{public, private}, nil
	}, func(_ context.Context, network, address string) (net.Conn, error) {
		attempts++
		if address != "8.8.8.8:8443" {
			t.Errorf("not pinned: %s", address)
		}
		conn, other := net.Pipe()
		other.Close()
		return conn, nil
	})
	conn, err := dial(t.Context(), "tcp", "provider.example:8443")
	if err != nil {
		t.Fatal(err)
	}
	conn.Close()
	for _, s := range []string{"provider.example:8443", "[::1]:8443", "127.0.0.1:8443"} {
		if _, err := dial(t.Context(), "tcp", s); !errors.Is(err, errBlocked) {
			t.Errorf("allowed %s", s)
		}
	}
	if attempts != 1 || resolutions != 2 {
		t.Errorf("%d connections after %d lookups", attempts, resolutions)
	}
}

// A TLS server on loopback with injected resolution tests redirects, SNI and
// certificate verification without requiring a public network or live account.
func TestFetchHTTPS(t *testing.T) {
	t.Setenv("HTTPS_PROXY", "http://127.0.0.1:1")
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.TLS.ServerName != "example.com" || r.Host != "example.com" || !strings.Contains(r.UserAgent(), "clash.meta") {
			t.Error("request metadata mismatch")
		}
		switch r.URL.Path {
		case "/begin":
			http.Redirect(w, r, "/final", http.StatusFound)
		case "/final":
			if r.Referer() != "" || r.URL.RawQuery != "" {
				t.Error("redirect leaked credentials")
			}
			w.Header().Set("Subscription-Userinfo", "Upload=3; download=7; total=4096; Expire = 1820000000")
			io.WriteString(w, sample+" - {name: Private, type: http, server: 10.0.0.1, port: 8080}\n")
		case "/links", "/base64":
			w.Header().Set("Subscription-Userinfo", "upload=1; download=11; total=1024; expire=1820000000")
			links := sampleLinks() + "\n" + privateLink + "\n" + "unsupported://secret-token"
			if r.URL.Path == "/base64" {
				links = encoded(links)
			}
			io.WriteString(w, links)
		default:
			t.Error("unexpected path")
		}
	}))
	defer srv.Close()
	tr := srv.Client().Transport.(*http.Transport).Clone()
	tr.DisableKeepAlives = true
	tr.DialContext = publicDial(func(_ context.Context, network, host string) ([]netip.Addr, error) {
		return []netip.Addr{netip.MustParseAddr("8.8.8.8")}, nil
	}, func(ctx context.Context, network, target string) (net.Conn, error) {
		if target != "8.8.8.8:443" {
			return nil, errors.New("unexpected destination")
		}
		return (&net.Dialer{}).DialContext(ctx, network, srv.Listener.Addr().String())
	})
	r, err := fetch(t.Context(), "https://example.com/begin?token=secret-token", tr)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Nodes) != 11 || r.Skipped != 1 || r.Used != 10 || r.Total != 4096 || r.Expire != 1820000000 {
		t.Error("imported subscription or usage mismatch")
	}
	for _, path := range []string{"/links", "/base64"} {
		r, err := fetch(t.Context(), "https://example.com"+path, tr)
		if err != nil || len(r.Nodes) != 11 || r.Skipped != 2 || r.Used != 12 || r.Total != 1024 || r.Expire != 1820000000 {
			t.Errorf("URI list over TLS (%s): wrong peers or usage, %v", path, err)
		}
	}
}

type transportFunc func(*http.Request) (*http.Response, error)

func (f transportFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestRedirectPolicy(t *testing.T) {
	for _, location := range []string{"http://provider.example", "https://u:secret-token@provider.example", "//127.0.0.1:8080", "https://[::1]/secret-token", "https://subscriber.example/loop"} {
		requests := 0
		tr := transportFunc(func(r *http.Request) (*http.Response, error) {
			requests++
			return &http.Response{Request: r, Header: http.Header{"Location": {location}}, StatusCode: http.StatusTemporaryRedirect, Body: http.NoBody}, nil
		})
		_, err := fetch(t.Context(), "https://provider.example/?token=secret-token", tr)
		want := 1
		if strings.HasSuffix(location, "/loop") {
			want = 6
		}
		if err == nil || strings.Contains(err.Error(), "secret-token") || requests != want {
			t.Errorf("requests=%d, error=%v", requests, err)
		}
	}
}

func TestFailureRedaction(t *testing.T) {
	for _, test := range []struct {
		status int
		data   string
		err    error
	}{
		{0, "", errors.New("invalid certificate secret-token")},
		{403, "secret-token", nil},
		{200, "invalid: [secret-token", nil},
		{200, strings.Repeat("a", maxBytes+1), nil},
	} {
		tr := transportFunc(func(r *http.Request) (*http.Response, error) {
			if test.err != nil {
				return nil, test.err
			}
			return &http.Response{Request: r, StatusCode: test.status, ContentLength: -1, Body: io.NopCloser(strings.NewReader(test.data))}, nil
		})
		_, err := fetch(t.Context(), "https://provider.example/?token=secret-token", tr)
		if err == nil || strings.Contains(err.Error(), "secret-token") || strings.Contains(err.Error(), "provider.example") {
			t.Errorf("unsafe error: %v", err)
		}
		if len(test.data) > maxBytes && !errors.Is(err, errTooLarge) {
			t.Error("oversized streaming response accepted")
		}
	}
}

func TestMalformedUsage(t *testing.T) {
	var result Result
	result.usage("not-a-field; expire=1810000000000; download=9223372036854775807; upload=15; total=-1")
	if result.Used != 0 || result.Expire != 0 || result.Total != 0 {
		t.Fatal("invalid subscription counters accepted")
	}
}
