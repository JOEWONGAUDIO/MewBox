package panel

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestReleaseVersions(t *testing.T) {
	for _, tag := range []string{"0.0.0", "0.1.3", "12.34.56"} {
		if normalizeRelease(tag) != tag || normalizeRelease("v"+tag) != tag {
			t.Errorf("unexpected normalization of %q", tag)
		}
	}
	for _, tag := range []string{"", "1.2", "0.1.3-0001", "1.0.0-beta", "v2.3.4+meta", "01.2.3",
		"v0.1.00", " 1.2.3", "v1.2.3\n", "1.2.3/4", "1.2.-3", "1.2." + strings.Repeat("9", 80)} {
		if normalizeRelease(tag) != "" || newerRelease(tag, "0.0.0") || newerRelease("9.9.9", tag) {
			t.Errorf("accepted invalid tag %q", tag)
		}
	}
	for _, pair := range [][2]string{{"0.1.10", "v0.1.9"}, {"v0.10.0", "0.9.99"},
		{"1.0.0", "0.99.99"}, {"1.2.18446744073709551616", "1.2.99"}} {
		if !newerRelease(pair[0], pair[1]) || newerRelease(pair[1], pair[0]) || newerRelease(pair[0], pair[0]) {
			t.Errorf("incorrect order for %v", pair)
		}
	}
	if newerRelease("v0.1.3", "0.1.3") {
		t.Error("tag prefix alone must not trigger an update")
	}
}

type releaseTransport func(*http.Request) (*http.Response, error)

func (f releaseTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func releaseReply(code int, body, location string) *http.Response {
	return &http.Response{StatusCode: code, Header: http.Header{"Location": {location}}, Body: io.NopCloser(strings.NewReader(body))}
}

func TestReleaseAPIFixedDestination(t *testing.T) {
	const good = `{"tag_name":"v0.1.10","draft":false,"prerelease":false,"body":"ignored"}`
	for _, tc := range []struct {
		name       string
		code       int
		body, want string
	}{
		{"stable", 200, good, "0.1.10"},
		{"draft", 200, strings.Replace(good, `"draft":false`, `"draft":true`, 1), ""},
		{"preview", 200, strings.Replace(good, `"prerelease":false`, `"prerelease":true`, 1), ""},
		{"missing", 200, `{"tag_name":"0.5.0"}`, ""},
		{"malformed", 200, good + "{}", ""},
		{"unstable tag", 200, strings.Replace(good, "v0.1.10", "v0.1.10-rc1", 1), ""},
		{"oversized", 200, good + strings.Repeat(" ", releaseBodyLimit), ""},
		{"unexpected redirect", 302, "", ""},
		{"no release", 404, "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			got, err := lookupRelease(t.Context(), releaseTransport(func(req *http.Request) (*http.Response, error) {
				calls++
				if req.Method != "GET" || req.URL.String() != "https://api.github.com/repos/JOEWONGAUDIO/MewBox/releases/latest" {
					t.Fatalf("unexpected request %s %s", req.Method, req.URL)
				}
				if len(req.Header) != 2 || req.Header.Get("Accept") != "application/vnd.github+json" || req.UserAgent() != "MewBox" {
					t.Fatalf("unexpected headers %v", req.Header)
				}
				if d, ok := req.Context().Deadline(); !ok || time.Until(d) > 5*time.Second {
					t.Fatal("API timeout missing")
				}
				return releaseReply(tc.code, tc.body, "https://example.org"), nil
			}))
			if calls != 1 || got != tc.want || (err == nil) != (tc.want != "") {
				t.Fatalf("got %q, %v after %d calls", got, err, calls)
			}
		})
	}
}

func TestReleaseFallback(t *testing.T) {
	const page = "https://github.com/JOEWONGAUDIO/MewBox/releases/"
	for _, tc := range []struct {
		api, page      int
		location, want string
	}{
		{403, 302, page + "tag/v1.2.3", "1.2.3"},
		{429, 302, page + "tag/1.2.3", "1.2.3"},
		{503, 307, page + "tag/v2.0.0", "2.0.0"},
		{0, 302, page + "tag/0.1.4", "0.1.4"},
		{403, 200, page + "tag/1.2.3", ""},
		{403, 302, "https://github.com.example.org/JOEWONGAUDIO/MewBox/releases/tag/1.2.3", ""},
		{403, 302, "https://github.com/another/MewBox/releases/tag/1.2.3", ""},
		{403, 302, page + "tag/1.2.3?redirect=yes", ""},
		{403, 302, page + "tag/1.2.3-rc", ""},
	} {
		calls := 0
		got, err := lookupRelease(t.Context(), releaseTransport(func(req *http.Request) (*http.Response, error) {
			calls++
			if calls == 1 {
				if tc.api == 0 {
					return nil, errors.New("API offline")
				}
				return releaseReply(tc.api, "", ""), nil
			}
			if calls != 2 || req.Method != "HEAD" || req.URL.String() != page+"latest" || len(req.Header) != 1 || req.UserAgent() != "MewBox" {
				t.Fatalf("unexpected request %s %s", req.Method, req.URL)
			}
			return releaseReply(tc.page, "", tc.location), nil
		}))
		if calls != 2 || got != tc.want || (err == nil) != (tc.want != "") {
			t.Errorf("API %d, fallback %d at %q: got %q, %v after %d calls", tc.api, tc.page, tc.location, got, err, calls)
		}
	}
}

func TestReleaseCancellationSkipsFallback(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	calls := 0
	_, err := lookupRelease(ctx, releaseTransport(func(req *http.Request) (*http.Response, error) {
		calls++
		cancel()
		return nil, req.Context().Err()
	}))
	if !errors.Is(err, context.Canceled) || calls != 1 {
		t.Fatalf("got %v after %d calls", err, calls)
	}
}
