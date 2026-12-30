// Package subscription imports only peer settings from Clash profiles or URI lists.
// Result contains credentials. It belongs in the application's private storage.
package subscription

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode"
)

type Result struct {
	Nodes       []map[string]any
	Used, Total int64 // bytes, zero when not reported
	Expire      int64 // Unix seconds
	Skipped     int
	Notices     int // Provider messages are counted separately from unsupported nodes.
}

const maxBytes = 2 << 20

var (
	errAddress   = errors.New("订阅地址必须是有效的公网 HTTPS 地址，不能包含用户名、密码或片段")
	errBlocked   = errors.New("订阅地址指向内网或特殊用途地址")
	errRedirects = errors.New("订阅重定向次数过多")
	errTooLarge  = errors.New("订阅内容超过 2 MiB 限制")
)

// IsGlobalUnicast alone also admits shared, documentation and reserved ranges.
// Restrict IPv6 to the currently allocated global unicast space, excluding
// special allocations, transition mechanisms and documentation prefixes.
var special = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"), netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("168.63.129.16/32"), // Azure platform services
	netip.MustParsePrefix("192.0.0.0/24"), netip.MustParsePrefix("192.0.2.0/24"),
	netip.MustParsePrefix("192.31.196.0/24"), netip.MustParsePrefix("192.52.193.0/24"),
	netip.MustParsePrefix("192.88.99.0/24"), netip.MustParsePrefix("192.175.48.0/24"),
	netip.MustParsePrefix("198.18.0.0/15"), netip.MustParsePrefix("198.51.100.0/24"),
	netip.MustParsePrefix("203.0.113.0/24"), netip.MustParsePrefix("240.0.0.0/4"),
	netip.MustParsePrefix("2001::/23"), netip.MustParsePrefix("2001:db8::/32"),
	netip.MustParsePrefix("2002::/16"), netip.MustParsePrefix("2620:4f:8000::/48"),
	netip.MustParsePrefix("3fff::/20"),
}
var globalV6 = netip.MustParsePrefix("2000::/3")

func validIP(ip netip.Addr, local bool) bool {
	if ip.Zone() != "" || !ip.IsGlobalUnicast() {
		return false
	}
	ip = ip.Unmap()
	if ip.IsPrivate() {
		return local && ip.String() != "fd00:ec2::254" && ip.String() != "fd20:ce::254"
	}
	if ip.Is6() && !globalV6.Contains(ip) {
		return false
	}
	for _, prefix := range special {
		if prefix.Contains(ip) {
			return false
		}
	}
	return true
}

func validHost(host string, local bool) bool {
	host = strings.ToLower(strings.TrimSuffix(host, "."))
	if ip, err := netip.ParseAddr(host); err == nil {
		return validIP(ip, local)
	}
	if host == "" || len(host) > 253 || (!local && !strings.Contains(host, ".")) {
		return false
	}
	switch host {
	case "ip6-loopback", "ip6-localhost", "localhost6", "instance-data", "metadata", "metadata.google.internal",
		"metadata.goog", "metadata.tencentyun.com", "host.docker.internal", "gateway.docker.internal":
		return false
	}
	for _, suffix := range []string{"localhost", "localdomain", "internal", "home.arpa", "cluster.local", "onion"} {
		if host == suffix || strings.HasSuffix(host, "."+suffix) {
			return false
		}
	}
	if !local && (strings.HasSuffix(host, ".local") || strings.HasSuffix(host, ".lan")) {
		return false
	}
	// Reject legacy integer, short dotted, octal and hex forms of IPv4.
	numeric := true
	for _, label := range strings.Split(host, ".") {
		if label == "" || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return false
		}
		for _, r := range label {
			if !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-') {
				return false
			}
		}
		if strings.Trim(label, "0123456789") != "" && !strings.HasPrefix(label, "0x") {
			numeric = false
		}
	}
	return !numeric
}

// ValidateURL checks syntax and literal addresses without doing DNS or I/O.
// Every connection is independently resolved, checked and pinned in publicDial.
func ValidateURL(raw string) error {
	if raw == "" || len(raw) > 8192 || strings.ContainsAny(raw, "#\\") || strings.IndexFunc(raw, unicode.IsSpace) >= 0 {
		return errAddress
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Opaque != "" || u.Hostname() == "" || strings.HasSuffix(u.Host, ":") {
		return errAddress
	}
	if strings.HasPrefix(u.Host, "[") {
		ip, e := netip.ParseAddr(u.Hostname())
		if e != nil || !ip.Is6() {
			return errAddress
		}
	} else if strings.Contains(u.Hostname(), ":") {
		return errAddress
	}
	if port := u.Port(); port != "" {
		if n, e := strconv.ParseUint(port, 10, 16); e != nil || n == 0 {
			return errAddress
		}
	}
	if !validHost(u.Hostname(), false) {
		return errBlocked
	}
	return nil
}

type dialFunc func(context.Context, string, string) (net.Conn, error)
type lookupFunc func(context.Context, string, string) ([]netip.Addr, error)

// ErrDNS is deliberately independent of the private host being resolved.
var ErrDNS = errors.New("订阅域名解析失败")

// ResolvePublicPeer applies the same destination checks to optional connectivity
// diagnostics and subscription downloads. Callers must dial a returned IP.
func ResolvePublicPeer(ctx context.Context, host string) ([]netip.Addr, error) {
	return resolvePublic(ctx, host, net.DefaultResolver.LookupNetIP)
}

func resolvePublic(ctx context.Context, host string, lookup lookupFunc) ([]netip.Addr, error) {
	if !validHost(host, false) {
		return nil, errBlocked
	}
	var ips []netip.Addr
	if literal, e := netip.ParseAddr(host); e == nil {
		ips = []netip.Addr{literal}
	} else {
		var err error
		ips, err = lookup(ctx, "ip", strings.TrimSuffix(host, ".")+".")
		if err != nil || len(ips) == 0 {
			return nil, ErrDNS
		}
	}
	for _, ip := range ips {
		if !validIP(ip, false) {
			return nil, errBlocked
		}
	}
	return ips, nil
}

// Validate the entire DNS answer before the first connect. Dialing a literal
// keeps the HTTP Host header and TLS SNI intact and prevents a second lookup.
func publicDial(lookup lookupFunc, dial dialFunc) dialFunc {
	return func(ctx context.Context, network, address string) (net.Conn, error) {
		ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
		defer cancel()
		host, port, err := net.SplitHostPort(address)
		if err != nil {
			return nil, errBlocked
		}
		ips, err := resolvePublic(ctx, host, lookup)
		if err != nil {
			return nil, err
		}
		for _, ip := range ips {
			if ctx.Err() != nil {
				break
			}
			conn, e := dial(ctx, network, net.JoinHostPort(ip.Unmap().String(), port))
			if e == nil {
				return conn, nil
			}
		}
		return nil, errors.New("无法连接订阅服务器")
	}
}

// Fetch downloads one public HTTPS subscription. Peer domains in the result
// are resolved later by the selected core, independently of the download.
func Fetch(ctx context.Context, raw string) (Result, error) {
	d := net.Dialer{Timeout: 4 * time.Second}
	tr := &http.Transport{
		Proxy:                  nil,
		DisableKeepAlives:      true,
		DialContext:            publicDial(net.DefaultResolver.LookupNetIP, d.DialContext),
		TLSHandshakeTimeout:    6 * time.Second,
		ResponseHeaderTimeout:  10 * time.Second,
		MaxResponseHeaderBytes: 64 << 10,
	}
	return fetch(ctx, raw, tr)
}

func fetch(ctx context.Context, raw string, tr http.RoundTripper) (Result, error) {
	if err := ValidateURL(raw); err != nil {
		return Result{}, err
	}
	client := http.Client{
		Transport: tr,
		Timeout:   20 * time.Second,
		CheckRedirect: func(r *http.Request, via []*http.Request) error {
			if len(via) > 5 {
				return errRedirects
			}
			// net/http otherwise forwards the previous URL including its query.
			r.Header.Del("Referer")
			return ValidateURL(r.URL.String())
		},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, raw, nil)
	if err != nil {
		return Result{}, errAddress
	}
	req.Header.Set("User-Agent", "clash.meta/1.19.36")
	res, err := client.Do(req)
	if err != nil {
		// A url.Error usually includes the full secret-bearing subscription URL.
		for _, safe := range []error{errAddress, errBlocked, errRedirects} {
			if errors.Is(err, safe) {
				return Result{}, safe
			}
		}
		if errors.Is(err, context.DeadlineExceeded) {
			return Result{}, errors.New("订阅下载超时")
		}
		return Result{}, errors.New("订阅下载失败，请检查地址、证书和网络连接")
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return Result{}, fmt.Errorf("订阅服务器返回状态码 %d", res.StatusCode)
	}
	if res.ContentLength > maxBytes {
		return Result{}, errTooLarge
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, maxBytes+1))
	if err != nil {
		return Result{}, errors.New("读取订阅内容失败")
	}
	out, err := parse(body, false)
	if err != nil {
		return Result{}, err
	}
	out.usage(strings.Join(res.Header.Values("Subscription-Userinfo"), ";"))
	return out, nil
}

func (r *Result) usage(header string) {
	var upload, download int64
	for _, part := range strings.FieldsFunc(header, func(c rune) bool { return c == ';' || c == ',' }) {
		key, val, ok := strings.Cut(part, "=")
		if !ok {
			continue
		}
		v, err := strconv.ParseInt(strings.TrimSpace(val), 10, 64)
		if err != nil || v < 0 {
			continue
		}
		switch strings.ToLower(strings.TrimSpace(key)) {
		case "upload":
			upload = v
		case "download":
			download = v
		case "total":
			r.Total = v
		case "expire":
			if v <= 253402300799 {
				r.Expire = v
			}
		}
	}
	if upload <= math.MaxInt64-download {
		r.Used = upload + download
	}
}
