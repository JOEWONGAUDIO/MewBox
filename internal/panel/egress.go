package panel

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// Only query the caller's address. The browser supplies neither a destination
// nor an IP. Treat network metadata as an estimate and discard all other fields.
// https://ipnet.coffee/api/docs · https://ipnet.coffee/api/openapi.json
const egressURL = "https://ipnet.coffee/api/v1/ip/me"

type egressRequest struct {
	Revision int64  `json:"revision"`
	Running  *bool  `json:"running"`
	Since    *int64 `json:"since"`
}

type egressResult struct {
	IP           string   `json:"ip"`
	Country      string   `json:"country,omitempty"`
	Organization string   `json:"organization"`
	ASN          string   `json:"asn"`
	Types        []string `json:"types"`
	Via          string   `json:"via"`
	CheckedAt    int64    `json:"checkedAt"`
}

// Protected by Panel.mu. Never put the result in the shared snapshot or logs.
type egressProbe struct {
	mixedPort int // the core's listener, independent of the published Docker port
	lookup    *egressLookup
	fetch     func(context.Context, *http.Transport) (egressResult, error)
}

// All clients of the same panel share one route. Retain only a successful
// response for that route, in memory, for a short burst of dashboard opens.
type egressLookup struct {
	request egressRequest
	cancel  context.CancelFunc
	done    chan struct{}
	waiters int
	result  egressResult
	err     error
	expires time.Time
}

func (p *egressProbe) expire() {
	if q := p.lookup; q != nil && !q.expires.IsZero() && !time.Now().Before(q.expires) {
		p.stop()
	}
}

func (p *egressProbe) stop() {
	if p.lookup != nil {
		p.lookup.cancel()
		p.lookup = nil
	}
}

func (s *Panel) sameEgress(q egressRequest) bool {
	return q.Revision == s.cfg.Revision && *q.Since == s.since &&
		*q.Running == s.cfg.Running && *q.Running == (s.pid != 0) &&
		s.pid == s.core.Status().PID
}

func (s *Panel) serveEgress(w http.ResponseWriter, r *http.Request, q egressRequest) {
	if q.Running == nil || q.Since == nil {
		fail(w, 400, "请确认当前出口后再查询")
		return
	}
	const changed = "代理状态或配置已变化，请确认当前出口后重新查询"
	s.mu.Lock()
	if !s.sameEgress(q) {
		s.mu.Unlock()
		fail(w, 409, changed)
		return
	}
	s.egress.expire()
	if old := s.egress.lookup; old != nil && !s.sameEgress(old.request) {
		s.egress.stop()
	}
	if s.egress.lookup == nil {
		s.egress.lookup = s.startEgress(q)
	}
	call := s.egress.lookup
	if call == nil {
		s.mu.Unlock()
		fail(w, 503, "本地代理尚未就绪，未尝试直连")
		return
	}
	call.waiters++
	s.mu.Unlock()

	select {
	case <-r.Context().Done():
	case <-call.done:
	}
	s.mu.Lock()
	call.waiters--
	stale := call != s.egress.lookup || !s.sameEgress(q)
	if call == s.egress.lookup && (stale || call.waiters == 0 && call.expires.IsZero()) {
		s.egress.stop()
	}
	s.mu.Unlock()
	if r.Context().Err() != nil {
		return
	}
	if stale {
		fail(w, 409, changed)
		return
	}
	if err := call.err; err != nil {
		msg := "出口查询失败，请稍后重试"
		if errors.Is(err, context.DeadlineExceeded) {
			msg = "出口查询超时，请稍后重试"
		} else if errors.Is(err, errEgressRateLimit) {
			msg = "查询服务已限流，请稍后重试"
		}
		if *q.Running {
			msg += "，未改用 NAS 直连"
		}
		fail(w, 502, msg)
		return
	}
	reply(w, 200, call.result)
}

// Called with s.mu held. The first browser to open the dashboard may leave
// while another still needs the result, so cancellation follows all waiters.
func (s *Panel) startEgress(q egressRequest) *egressLookup {
	tr := &http.Transport{DisableKeepAlives: true, MaxResponseHeaderBytes: 32 << 10}
	via := "direct"
	if *q.Running {
		port := s.egress.mixedPort
		if port <= 0 || port > 65535 {
			return nil
		}
		// CONNECT through the mixed port, even in rule/direct
		// mode. The core decides how to route this domain. Never retry direct.
		proxy := &url.URL{Scheme: "http", Host: "127.0.0.1:" + strconv.Itoa(port)}
		if s.cfg.ProxyAuth {
			proxy.User = url.UserPassword(proxyUsername, s.cfg.ProxyPassword)
		}
		tr.Proxy = http.ProxyURL(proxy)
		via = "proxy"
	}
	fetch := s.egress.fetch
	if fetch == nil {
		fetch = fetchEgress
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	call := &egressLookup{request: q, done: make(chan struct{}), cancel: cancel}
	go func() {
		defer cancel()
		result, err := fetch(ctx, tr)
		s.mu.Lock()
		defer s.mu.Unlock()
		if ctx.Err() != nil {
			err = ctx.Err()
		}
		if err == nil {
			now := time.Now()
			result.Via, result.CheckedAt = via, now.UnixMilli()
			call.result, call.expires = result, now.Add(30*time.Second)
		}
		call.err = err
		close(call.done)
	}()
	return call
}

var (
	errEgressResponse  = errors.New("出口查询响应无效")
	errEgressRateLimit = errors.New("出口查询服务已限流")
)

func fetchEgress(ctx context.Context, tr *http.Transport) (egressResult, error) {
	// This transport belongs to one query. Stop outstanding dials as well
	// when the route changes during CONNECT or the TLS handshake.
	defer tr.CloseIdleConnections()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, egressURL, nil)
	if err != nil {
		return egressResult{}, err
	}
	req.Header.Set("Accept", "application/json")
	// RoundTrip neither follows redirects nor consults the default client,
	// its cookie jar, or the host's HTTP_PROXY / HTTPS_PROXY settings.
	res, err := tr.RoundTrip(req)
	if err != nil {
		return egressResult{}, err
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusTooManyRequests {
		return egressResult{}, errEgressRateLimit
	}
	if res.StatusCode != http.StatusOK {
		return egressResult{}, errEgressResponse
	}
	const limit = 32 << 10
	data, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if err != nil {
		return egressResult{}, err
	}
	if len(data) > limit {
		return egressResult{}, errEgressResponse
	}
	return parseEgress(data)
}

func parseEgress(data []byte) (egressResult, error) {
	var info struct {
		IP, Type string
		Location struct {
			Country string `json:"country_code"`
		}
		Network struct {
			ASN, Org, ISP string
			ASName        string `json:"as_name"`
		}
	}
	if json.Unmarshal(data, &info) != nil {
		return egressResult{}, errEgressResponse
	}
	ip, err := netip.ParseAddr(info.IP)
	ip = ip.Unmap()
	if err != nil || ip.Zone() != "" || !ip.IsGlobalUnicast() || ip.IsPrivate() || netip.MustParsePrefix("100.64.0.0/10").Contains(ip) {
		return egressResult{}, errEgressResponse
	}

	// A missing flag or a residential-sounding provider name is not evidence
	// of a residential address. Use only the service's explicit classification.
	kind := map[string]string{
		"residential": "住宅", "mobile": "移动网络", "datacenter": "机房",
		"vpn": "VPN", "proxy": "代理", "tor": "Tor",
	}[info.Type]
	if kind == "" {
		kind = "未知"
	}
	out := egressResult{IP: ip.String(), Types: []string{kind}}
	if code := strings.ToUpper(info.Location.Country); len(code) == 2 && code[0] >= 'A' && code[0] <= 'Z' && code[1] >= 'A' && code[1] <= 'Z' {
		out.Country = code
	}
	for _, name := range []string{info.Network.Org, info.Network.ISP, info.Network.ASName} {
		name = strings.TrimSpace(name)
		if name != "" && len(name) <= 256 && strings.IndexFunc(name, func(r rune) bool {
			return !unicode.IsPrint(r) || r == '<' || r == '>'
		}) == -1 {
			out.Organization = name
			break
		}
	}
	asn := strings.TrimPrefix(strings.ToUpper(strings.TrimSpace(info.Network.ASN)), "AS")
	if n, err := strconv.ParseUint(strings.TrimSpace(asn), 10, 32); err == nil && n > 0 {
		out.ASN = "AS" + strconv.FormatUint(n, 10)
	}
	return out, nil
}
