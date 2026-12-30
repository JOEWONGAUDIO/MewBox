package panel

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"mewbox/internal/subscription"
)

const tlsFeed = `proxies:
  - {name: '剩余流量：10 GB', type: trojan, server: peer.example, port: 443, password: demo}
  - {name: Tokyo, type: trojan, server: peer.example, port: 443, password: demo, skip-cert-verify: true}
  - {name: Berlin, type: trojan, server: peer.example, port: 443, password: demo, fingerprint: "0000000000000000000000000000000000000000000000000000000000000000"}
  - {name: Osaka, type: http, server: peer.example, port: 8080}
`

func TestSubscriptionTLSConsent(t *testing.T) {
	dir := t.TempDir()
	s, r := serviceFixture(t, dir)
	fetches := 0
	fetch := func(context.Context, string) (subscription.Result, error) {
		fetches++
		return subscription.Parse([]byte(tlsFeed))
	}
	s.fetch = fetch
	commitAction(t, s, command{Action: "sub.save", Name: "Main", URL: testFeed, Auto: true})
	commitAction(t, s, command{Action: "start"})
	check := func(want bool) {
		t.Helper()
		nodes := r.plan.Nodes
		p := s.cfg.find(1)
		if len(nodes) != 3 || p.SkipCertVerify != want || p.public()["skipCertVerify"] != want ||
			(nodes[0]["skip-cert-verify"] == true) != want || nodes[1]["skip-cert-verify"] != nil ||
			nodes[1]["fingerprint"] == nil || nodes[2]["skip-cert-verify"] != nil || p.Data.Notices != 1 ||
			p.Data.Nodes[0]["skip-cert-verify"] != nil || bytes.Contains(configBytes(t, s.file), []byte("skip-cert-verify")) {
			t.Fatalf("wrong runtime or stored verification policy, want exception=%v", want)
		}
	}
	check(false)
	login := adminLogin(t, s, strings.TrimSpace(string(configBytes(t, filepath.Join(dir, "admin-password.txt")))))
	req := fmt.Sprintf(`{"revision":%d,"action":"sub.save","id":1,"name":"Main","auto":true,"skipCertVerify":true}`, s.cfg.Revision)
	response := servePanel(t, s, apiRequest("/api/action", req, login), 200).Body.String()
	if !strings.Contains(response, `"skipCertVerify":true`) || !strings.Contains(response, `"notices":1`) || strings.Contains(response, "private-token") ||
		strings.Contains(response, "peer.example") || strings.Contains(response, "demo") || fetches != 1 || r.activations != 2 {
		t.Fatal("policy edit re-fetched a cached subscription, did not apply immediately, or leaked private information")
	}
	check(true)
	setAutoStart(t, s, true)
	s, r = serviceFixture(t, dir)
	s.fetch = fetch
	s.Restore(t.Context())
	check(true)
	s.cfg.find(1).Updated = time.Now().Add(-25 * time.Hour).UnixMilli()
	s.autoUpdate(t.Context())
	if fetches != 2 {
		t.Fatal("scheduled refresh missing")
	}
	check(true)
	commitAction(t, s, command{Action: "sub.save", Name: "Second", YAML: tlsFeed})
	commitAction(t, s, command{Action: "sub.use", ID: 2})
	if r.plan.Nodes[0]["skip-cert-verify"] != nil {
		t.Fatal("another profile inherited a TLS exception")
	}
	commitAction(t, s, command{Action: "sub.use", ID: 1})
	check(true)
	off := false
	disable := command{Action: "sub.save", Name: "Main", ID: 1, Auto: true, SkipCertVerify: &off, Revision: s.cfg.Revision}
	r.activateErr = errors.New("test rejection")
	if s.apply(t.Context(), disable) == nil {
		t.Fatal("failed activation accepted")
	}
	check(true)
	commitAction(t, s, disable)
	check(false)
	if fetches != 2 {
		t.Fatal("disabling the exception triggered a fetch")
	}
	on := true
	commitAction(t, s, command{Action: "sub.save", Name: "Main", ID: 1, SkipCertVerify: &on})
	check(true)
	commitAction(t, s, command{Action: "sub.save", Name: "Main", ID: 1, URL: "https://feeds.example.com/replacement"})
	check(false)
	commitAction(t, s, command{Action: "sub.save", Name: "Main", ID: 1, SkipCertVerify: &on})
	commitAction(t, s, command{Action: "sub.save", Name: "Main", ID: 1, YAML: tlsFeed})
	check(false)
}

func TestCachedNoticeMigration(t *testing.T) {
	dir := t.TempDir()
	s, _ := serviceFixture(t, dir)
	notice := "大量节点超时请「更新订阅」"
	legacy := initial()
	legacy.Active, legacy.Next, legacy.AutoStart = 1, 3, true
	legacy.Profiles = []profile{
		{ID: 1, Name: "Main", URL: testFeed, IntervalHours: 24, Updated: 1234, Selected: notice,
			Favorites: []string{notice, "B"}, Data: fakePeers(notice, "更新需要在官网「激活订阅」", "禁止使用「订阅托管 / 转换」", "A", "B")},
		{ID: 2, Name: "Old", IntervalHours: 24, Selected: notice, Data: fakePeers(notice)},
	}
	raw, err := json.Marshal(legacy)
	if err != nil {
		t.Fatal(err)
	}
	raw = bytes.ReplaceAll(raw, []byte(`"SkipCertVerify":false,`), nil)
	raw = bytes.ReplaceAll(raw, []byte(`,"Notices":0`), nil)
	if err := os.WriteFile(s.file, raw, 0600); err != nil {
		t.Fatal(err)
	}
	for pass := range 2 {
		s, r := serviceFixture(t, dir)
		s.Restore(t.Context())
		p := s.cfg.find(1)
		if p.Selected != "A" || !slices.Equal(p.Favorites, []string{"B"}) || p.Data.Notices != 3 || p.Data.Skipped != 1 ||
			p.Updated != 1234 || p.SkipCertVerify || p.URL != testFeed || r.plan.Selected != "A" || len(r.plan.Nodes) != 2 ||
			len(s.cfg.find(2).Data.Nodes) != 1 {
			t.Errorf("cache migration lost selection, timestamps, favorites, or counts on pass %d", pass)
		}
		if pass == 0 && !bytes.Equal(raw, configBytes(t, s.file)) {
			t.Fatal("migration overwrote the old config during startup")
		}
		commitAction(t, s, command{Action: "sub.save", ID: 1, Name: "Renamed"})
	}
}

func TestRuntimeTLSCoverage(t *testing.T) {
	p := profile{SkipCertVerify: true}
	for _, typ := range []string{"trojan", "anytls", "hysteria2", "vmess", "vless", "http", "socks5"} {
		n := map[string]any{"type": typ}
		if typ != "trojan" && typ != "anytls" && typ != "hysteria2" {
			n["tls"] = true
		}
		p.Data.Nodes = []map[string]any{n}
		if p.runtimeNodes()[0]["skip-cert-verify"] != true || n["skip-cert-verify"] != nil {
			t.Errorf("did not isolate TLS toggle for %s", typ)
		}
	}
	opts := map[string]any{"tls": true}
	p.Data.Nodes = []map[string]any{
		{"type": "vless", "tls": true, "reality-opts": map[string]any{}},
		{"type": "vmess", "tls": false},
		{"type": "ss", "plugin": "v2ray-plugin", "plugin-opts": opts},
	}
	got := p.runtimeNodes()
	if got[0]["skip-cert-verify"] != nil || got[1]["skip-cert-verify"] != nil || got[2]["plugin-opts"].(map[string]any)["skip-cert-verify"] != true || opts["skip-cert-verify"] != nil {
		t.Fatal("TLS option changed REALITY, plaintext, or cached plugin settings")
	}
}
