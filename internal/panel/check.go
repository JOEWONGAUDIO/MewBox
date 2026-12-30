package panel

import (
	"bufio"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"mewbox/internal/kernel"
)

func (s *Panel) plan(c config) kernel.Plan {
	p := c.plan()
	p.CheckPort, p.CheckToken = s.checkPort, s.checkToken
	return p
}

// StartChecks runs before Restore. Only the active core should know how to
// reach this ephemeral loopback listener. It never dials the requested host.
func (s *Panel) StartChecks(mixed int) (func(), error) {
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	s.checkPort = ln.Addr().(*net.TCPAddr).Port
	if s.checkPort == mixed {
		ln.Close()
		return nil, errors.New("proxy port conflict, retry")
	}
	s.checkToken = rand.Text()
	s.egress.mixedPort = mixed
	server := &http.Server{Handler: http.HandlerFunc(s.serveCheck), ReadHeaderTimeout: 4 * time.Second, WriteTimeout: 6 * time.Second, MaxHeaderBytes: 16384}
	server.SetKeepAlivesEnabled(false)
	go server.Serve(ln)
	return func() { _ = server.Close() }, nil
}

// The test domain is a separate origin and cannot read panel preferences.
// Only match supported tags and render fixed strings, never request headers.
type checkMessage struct {
	lang, title, heading, detail string
}

var checkMessages = map[string]checkMessage{
	"zh-CN": {"zh-CN", "接入成功", "设备已接入 NAS 代理", "检测在 NAS 内完成，外部线路是否可用还需另行验证。"},
	"zh-TW": {"zh-TW", "連線成功", "裝置已連上 NAS 代理", "檢測在 NAS 內完成，外部線路是否可用仍需另行確認。"},
	"en":    {"en", "Connected", "Connected to the NAS proxy", "This test ends at the NAS. Visit a website to check the internet connection."},
	"ja":    {"ja", "接続成功", "NAS プロキシに接続しました", "このテストは NAS 内で完了します。外部サイトへの接続は別途確認してください。"},
	"ko":    {"ko", "연결 성공", "NAS 프록시에 연결되었습니다", "이 테스트는 NAS 내부에서 완료됩니다. 외부 사이트 연결은 별도로 확인하세요."},
}

func checkLanguage(header string) checkMessage {
	if header == "" {
		return checkMessages["zh-CN"] // preserve the plain-text CLI response
	}
	pick, best := "en", 0.0
	for entry := range strings.SplitSeq(header, ",") {
		tag, params, weighted := strings.Cut(strings.TrimSpace(entry), ";")
		quality := 1.0
		if weighted {
			p, val, ok := strings.Cut(strings.TrimSpace(params), "=")
			n, err := strconv.ParseFloat(val, 64)
			if !ok || p != "q" || err != nil || !(n > 0 && n <= 1) {
				continue
			}
			quality = n
		}
		if quality <= best {
			continue
		}
		parts := strings.Split(strings.ToLower(strings.TrimSpace(tag)), "-")
		switch parts[0] {
		case "zh":
			pick = "zh-CN"
			for _, region := range parts[1:] {
				if region == "hans" {
					break
				}
				if region == "hant" || region == "tw" || region == "mo" || region == "hk" {
					pick = "zh-TW"
					break
				}
			}
		case "en", "ja", "ko":
			pick = parts[0]
		default:
			continue
		}
		best = quality
	}
	return checkMessages[pick]
}

func (m checkMessage) text() string {
	sep := ". "
	if m.lang == "zh-TW" || m.lang == "zh-CN" || m.lang == "ja" {
		sep = "。"
	}
	return m.heading + sep + m.detail + "\n"
}
func (m checkMessage) page() string {
	return fmt.Sprintf(checkFormat, m.lang, m.title, m.heading, m.detail)
}

const checkFormat = `<!doctype html><html lang="%s"><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<title>%s · MewBox</title>
<style>*{box-sizing:border-box}body{margin:0;display:grid;place-items:center;min-height:100svh;background:#f3f6fb;color:#192d46;font:16px system-ui,sans-serif}main{margin:20px;padding:36px 26px;max-width:450px;background:white;border:1px solid #dfe6ee;border-radius:24px;text-align:center}b{display:block;margin:auto auto 24px;width:64px;border-radius:50%%;background:#e1f6ef;color:#087759;font:38px/64px system-ui}small{font-weight:600;color:#49628a}h1{font-size:22px}p{line-height:1.8;color:#536379;font-size:15px;margin-bottom:0}</style>
<main><b>✓</b><small>MewBox</small><h1>%s</h1><p>%s</p></main></html>`

func validCheck(r *http.Request) bool {
	return r.Method == "GET" && strings.EqualFold(strings.TrimSuffix(r.Host, ":80"), kernel.CheckHost) &&
		r.URL.RequestURI() == "/" && !r.URL.IsAbs() && r.ContentLength == 0 && len(r.TransferEncoding) == 0
}

// Both engines tunnel the original request using HTTP CONNECT. Answer only
// a bounded GET inside this tunnel. No user-controlled traffic is forwarded.
func (s *Panel) serveCheck(w http.ResponseWriter, r *http.Request) {
	expected := "Basic " + base64.StdEncoding.EncodeToString([]byte("check:"+s.checkToken))
	if r.Method != "CONNECT" || !strings.EqualFold(r.Host, kernel.CheckHost+":80") || s.checkToken == "" ||
		subtle.ConstantTimeCompare([]byte(r.Header.Get("Proxy-Authorization")), []byte(expected)) != 1 {
		http.NotFound(w, r)
		return
	}
	conn, rw, err := http.NewResponseController(w).Hijack()
	if err != nil {
		return
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
	if _, err = io.WriteString(conn, "HTTP/1.1 200 Connection Established\r\n\r\n"); err != nil {
		return
	}
	req, err := http.ReadRequest(bufio.NewReader(io.LimitReader(rw.Reader, 16384)))
	if err != nil || !validCheck(req) {
		_, _ = io.WriteString(conn, "HTTP/1.1 404 Not Found\r\nContent-Length: 0\r\nConnection: close\r\n\r\n")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), time.Second)
	defer cancel()
	m, err := s.core.Snapshot(ctx)
	protocol, client := "", ""
	if err == nil {
		protocol, client = checkSource(m)
	}
	msg := checkLanguage(req.Header.Get("Accept-Language"))
	kind, body := "plain", msg.text()
	if strings.Contains(req.Header.Get("Accept"), "text/html") {
		kind, body = "html", msg.page()
	}
	if _, err = fmt.Fprintf(conn, "HTTP/1.1 200 OK\r\nContent-Type: text/%s; charset=utf-8\r\nContent-Language: %s\r\nCache-Control: no-store\r\nContent-Security-Policy: default-src 'none'; style-src 'unsafe-inline'; frame-ancestors 'none'\r\nConnection: close\r\nContent-Length: %d\r\n\r\n%s", kind, msg.lang, len(body), body); err != nil {
		return
	}
	s.mu.Lock()
	s.lastCheck, s.lastProtocol, s.lastClient = time.Now().UnixMilli(), protocol, client
	s.mu.Unlock()
}

// Source metadata is best effort. Never guess which device sent a check
// when more than one connection could match.
func checkSource(m kernel.Metrics) (protocol, client string) {
	found := false
	for _, c := range m.Connections {
		if !strings.EqualFold(c.Host, kernel.CheckHost) {
			continue
		}
		if found {
			return "", ""
		}
		found = true
		if ip := net.ParseIP(c.Src); ip != nil {
			client = ip.String()
		}
		switch t := strings.ToUpper(c.Inbound); {
		case strings.Contains(t, "HTTP"):
			protocol = "HTTP"
		case strings.Contains(t, "SOCKS5"):
			protocol = "SOCKS5"
		}
	}
	return
}
