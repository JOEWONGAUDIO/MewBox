package panel

import (
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"net/url"
	"strings"

	"mewbox/internal/kernel"
)

type probeResult struct {
	Delay  int    `json:"delay"`
	Reason string `json:"delayReason,omitempty"`
}

var ok = map[string]bool{"ok": true}

func reply(w http.ResponseWriter, status int, data any) {
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(data)
}
func fail(w http.ResponseWriter, status int, message string) {
	reply(w, status, map[string]string{"error": message})
}

func (s *Panel) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cross-Origin-Resource-Policy", "same-origin")
	if origin := r.Header.Get("Origin"); origin != "" {
		u, err := url.Parse(origin)
		if err != nil || u.User != nil || u.Path != "" || u.RawQuery != "" || u.Fragment != "" || (r.TLS != nil && u.Scheme != "https") || (u.Scheme != "http" && u.Scheme != "https") || !strings.EqualFold(u.Host, r.Host) {
			fail(w, 403, "拒绝跨站请求")
			return
		}
	}
	site := r.Header.Get("Sec-Fetch-Site")
	if r.Header.Get("X-MewBox") != "panel" || (site != "" && site != "same-origin" && site != "none") {
		fail(w, 403, "请从同一站点打开管理页面")
		return
	}
	token, consentRequired := s.auth.get(r)
	if r.Method == "GET" && r.URL.Path == "/api/session" {
		s.auth.mu.Lock()
		setup, named := s.auth.canSetup, s.auth.key.Username != ""
		s.auth.mu.Unlock()
		reply(w, 200, map[string]bool{
			"authenticated": token != "", "consentRequired": consentRequired,
			"setupRequired": setup, "usernameRequired": setup || named,
		})
		return
	}
	public := r.URL.Path == "/api/login" || r.URL.Path == "/api/setup"
	if !public && token == "" {
		fail(w, 401, "请先登录")
		return
	}
	if consentRequired && !public && r.URL.Path != "/api/logout" && r.URL.Path != "/api/consent" {
		fail(w, 403, "请先确认使用声明")
		return
	}
	if r.Method == "GET" && r.URL.Path == "/api/state" {
		reply(w, 200, s.view())
		return
	}
	if r.Method != "POST" {
		fail(w, 405, "不支持该请求方式")
		return
	}
	kind, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if kind != "application/json" {
		fail(w, 415, "需要 JSON 请求")
		return
	}
	var limit int64 = 4096
	if r.URL.Path == "/api/action" {
		limit = 5 << 20
	}
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, limit))
	d.DisallowUnknownFields()
	read := func(dst any) bool {
		if d.Decode(dst) != nil || d.Decode(new(any)) != io.EOF {
			fail(w, 400, "请求格式无效或内容过大")
			return false
		}
		return true
	}
	switch r.URL.Path {
	case "/api/login", "/api/setup":
		var p struct {
			Username string `json:"username"`
			Password string `json:"password"`
		}
		if !read(&p) {
			return
		}
		if r.URL.Path == "/api/setup" {
			s.auth.setup(w, r, p.Username, p.Password)
		} else {
			s.auth.login(w, r, p.Username, p.Password)
		}
	case "/api/password":
		var p struct {
			Password string `json:"password"`
		}
		if read(&p) {
			s.changePassword(w, r, token, p.Password)
		}
	case "/api/logout":
		s.auth.logout(w, r, token)
	case "/api/consent":
		var p struct {
			Phrase string `json:"phrase"`
		}
		if read(&p) {
			s.auth.accept(w, token, p.Phrase)
		}
	case "/api/action":
		var q command
		if !read(&q) {
			return
		}
		err := s.apply(r.Context(), q)
		if err != nil {
			status := 400
			if errors.Is(err, errBusy) || errors.Is(err, errChanged) {
				status = 409
			}
			fail(w, status, err.Error())
			return
		}
		reply(w, 200, s.view())
	case "/api/updates":
		var q updateRequest
		if read(&q) {
			s.updates.serve(w, r, q)
		}
	case "/api/egress":
		var q egressRequest
		if read(&q) {
			s.serveEgress(w, r, q)
		}
	case "/api/delay":
		var q struct {
			Name     string `json:"name"`
			Revision int64  `json:"revision"`
		}
		if !read(&q) {
			return
		}
		s.mu.Lock()
		timeout, pid := s.cfg.DelayTimeout, s.pid
		allowed := s.cfg.Revision == q.Revision && s.pid != 0 && s.cfg.find(s.cfg.Active).has(q.Name)
		s.mu.Unlock()
		if !allowed {
			fail(w, 409, "内核已停止或节点列表已变更")
			return
		}
		ms, err := s.core.Delay(r.Context(), q.Name, timeout)
		if r.Context().Err() != nil {
			return
		}
		result := probeResult{Delay: ms}
		if err != nil || ms <= 0 {
			result = probeResult{Delay: -1, Reason: kernel.DelayReason(err)}
		}
		s.mu.Lock()
		changed := s.cfg.Revision != q.Revision || s.pid != pid
		if !changed {
			s.delays[q.Name] = result
		}
		s.mu.Unlock()
		if changed {
			fail(w, 409, errChanged.Error())
			return
		}
		reply(w, 200, result)
	default:
		fail(w, 404, "接口不存在")
	}
}
