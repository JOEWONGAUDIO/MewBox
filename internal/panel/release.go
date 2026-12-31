package panel

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"
)

const (
	releaseAPI       = "https://api.github.com/repos/JOEWONGAUDIO/MewBox/releases/latest"
	releasePage      = "https://github.com/JOEWONGAUDIO/MewBox/releases/"
	releaseBodyLimit = 1 << 20
)

var (
	stableRelease         = regexp.MustCompile(`^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$`)
	errReleaseResponse    = errors.New("GitHub 发布信息无效")
	errReleaseUnavailable = errors.New("暂时无法连接 GitHub")
)

func normalizeRelease(tag string) string {
	version := strings.TrimPrefix(tag, "v")
	if len(version) > 64 || !stableRelease.MatchString(version) {
		return ""
	}
	return version
}

func newerRelease(latest, current string) bool {
	latest, current = normalizeRelease(latest), normalizeRelease(current)
	if latest == "" || current == "" {
		return false
	}
	a, b := strings.Split(latest, "."), strings.Split(current, ".")
	for i := range a {
		// Canonical decimal components have no leading zeros. Comparing their
		// lengths first preserves numeric ordering without integer overflow.
		if len(a[i]) != len(b[i]) {
			return len(a[i]) > len(b[i])
		}
		if a[i] != b[i] {
			return a[i] > b[i]
		}
	}
	return false
}

func fetchLatestRelease(ctx context.Context) (string, error) {
	// Direct HTTPS with no environment proxy, dashboard credentials, cookies
	// or installed version. RoundTrip never follows a Location header.
	tr := &http.Transport{DisableKeepAlives: true, MaxResponseHeaderBytes: 64 << 10}
	defer tr.CloseIdleConnections()
	return lookupRelease(ctx, tr)
}

func lookupRelease(ctx context.Context, tr http.RoundTripper) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	version, err := requestRelease(ctx, tr, http.MethodGet, releaseAPI)
	if err == errReleaseUnavailable && ctx.Err() == nil {
		// Anonymous API quota is shared by devices behind a public address.
		// Read only the website's latest-release redirect when the API is down.
		version, err = requestRelease(ctx, tr, http.MethodHead, releasePage+"latest")
	}
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	return version, err
}

func requestRelease(ctx context.Context, tr http.RoundTripper, method, endpoint string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, method, endpoint, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "MewBox")
	if method == http.MethodGet {
		req.Header.Set("Accept", "application/vnd.github+json")
	}
	res, err := tr.RoundTrip(req)
	if err != nil {
		return "", errReleaseUnavailable
	}
	defer res.Body.Close()
	if method == http.MethodHead {
		switch res.StatusCode {
		case 301, 302, 303, 307, 308:
			if tag, ok := strings.CutPrefix(res.Header.Get("Location"), releasePage+"tag/"); ok {
				if version := normalizeRelease(tag); version != "" {
					return version, nil
				}
			}
		}
		return "", errReleaseResponse
	}
	if res.StatusCode == 403 || res.StatusCode == 429 || res.StatusCode >= 500 {
		return "", errReleaseUnavailable
	}
	if res.StatusCode != http.StatusOK {
		return "", errReleaseResponse
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, releaseBodyLimit+1))
	if err != nil {
		return "", errReleaseUnavailable
	}
	var release struct {
		Tag        string `json:"tag_name"`
		Draft      *bool  `json:"draft"`
		Prerelease *bool  `json:"prerelease"`
	}
	if len(data) > releaseBodyLimit || json.Unmarshal(data, &release) != nil ||
		release.Draft == nil || *release.Draft || release.Prerelease == nil || *release.Prerelease {
		return "", errReleaseResponse
	}
	version := normalizeRelease(release.Tag)
	if version == "" {
		return "", errReleaseResponse
	}
	return version, nil
}
