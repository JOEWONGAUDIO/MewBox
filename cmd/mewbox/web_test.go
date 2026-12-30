package main

import (
	"bytes"
	"encoding/base64"
	"html"
	"image/png"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"mewbox/internal/verify"
)

func TestReportIcon(t *testing.T) {
	config, err := png.DecodeConfig(bytes.NewReader(reportIcon))
	if err != nil || config.Width != 64 || config.Height != 64 {
		t.Fatal("expected a 64x64 embedded PNG")
	}
	page, err := renderReport(verify.Report{Platform: "<script>probe()</script>"})
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(page, []byte("<script>")) || !bytes.Contains(page, []byte("本地测试")) {
		t.Fatal("expected escaped report data and local test label")
	}
	doc := html.UnescapeString(string(page))
	icon := "data:image/png;base64," + base64.StdEncoding.EncodeToString(reportIcon)
	if !strings.Contains(doc, `<img src="`+icon+`"`) || !strings.Contains(doc, `rel="icon" type="image/png" sizes="64x64" href="`+icon+`"`) {
		t.Fatal("report header and favicon must both include the embedded PNG")
	}
}

func TestWebRoutes(t *testing.T) {
	const preview = "<script>window.demo = true</script>"
	const report = "<h1>Report</h1>"
	const blob = `{"passed":true}`
	for _, test := range []struct {
		name  string
		files fstest.MapFS
		home  string
	}{
		{"Go only", fstest.MapFS{}, report},
		{"UI built", fstest.MapFS{"ui/index.html": {Data: []byte(preview)}}, preview},
	} {
		t.Run(test.name, func(t *testing.T) {
			healthy := true
			h, err := webHandler(test.files, []byte(report), []byte(blob), func() bool { return healthy })
			if err != nil {
				t.Fatal(err)
			}
			request := func(method, path string, code int, body string) http.Header {
				t.Helper()
				w := httptest.NewRecorder()
				h.ServeHTTP(w, httptest.NewRequest(method, path, nil))
				if w.Code != code || (body != "" && w.Body.String() != body) {
					t.Fatalf("%s %s: got %d %q, want %d %q", method, path, w.Code, w.Body.String(), code, body)
				}
				return w.Header()
			}
			home := request("GET", "/", 200, test.home)
			details := request("GET", "/report", 200, report)
			csp := details.Get("Content-Security-Policy")
			if !strings.Contains(csp, "default-src 'none'") || !strings.Contains(csp, "img-src data:;") ||
				strings.Contains(csp, "script-src") || strings.Contains(csp, "connect-src") {
				t.Error("report should allow embedded images and block scripts and network connections")
			}
			policy := home.Get("Content-Security-Policy")
			if test.home == preview {
				for _, directive := range []string{
					"default-src 'none'", "connect-src 'none'", "form-action 'none'", "base-uri 'none'",
					"frame-ancestors 'none'", "script-src 'unsafe-inline'", "style-src 'unsafe-inline'",
					"img-src data:", "font-src data:",
				} {
					if !strings.Contains(policy, directive) {
						t.Errorf("missing CSP directive %q", directive)
					}
				}
			} else if policy != details.Get("Content-Security-Policy") {
				t.Error("fallback should retain the report's stricter CSP")
			}
			if got := request("GET", "/api/report", 200, blob).Get("Content-Type"); got != "application/json" {
				t.Errorf("report content type: %s", got)
			}
			request("GET", "/healthz", 200, "ok\n")
			healthy = false
			request("GET", "/healthz", 503, "core unavailable\n")
			request("POST", "/", 405, "")
			request("GET", "/ui/index.html", 404, "")
			request("GET", "/unknown", 404, "")
		})
	}
}
