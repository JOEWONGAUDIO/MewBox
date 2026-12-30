package subscription

import (
	"reflect"
	"strings"
	"testing"
)

const wsPeer = "type: vmess, server: peer.example, port: 443, uuid: " + fixtureID + ", network: ws, "

func TestWebSocketFormats(t *testing.T) {
	const path = "/service?ed=2048&test=1"
	want := map[string]any{"path": path, "headers": map[string]any{"Host": "edge.example:443"}}
	for _, options := range []string{
		"ws-opts: {path: '" + path + "', headers: {Host: 'edge.example:443'}}",
		"ws-path: '" + path + "', ws-headers: {host: 'edge.example:443', Cookie: forbidden}",
		"ws-path: '" + path + "', ws-opts: {headers: {HOST: 'edge.example:443', Authorization: forbidden}}",
		"ws-opts: {path: '" + path + "', headers: {User-Agent: forbidden}}, ws-headers: {hOsT: 'edge.example:443'}",
		"ws-path: /old, ws-headers: {Host: old.example}, ws-opts: {path: '" + path + "', headers: {HOST: 'edge.example:443'}}",
	} {
		raw := []byte("proxies: [{name: Test, " + wsPeer + options + ", skip-cert-verify: true}]")
		for _, local := range []bool{true, false} {
			r, err := parse(raw, local)
			if err != nil || len(r.Nodes) != 1 {
				t.Fatalf("%s: %v", options, err)
			}
			n := r.Nodes[0]
			if !reflect.DeepEqual(n["ws-opts"], want) || n["ws-path"] != nil || n["ws-headers"] != nil || n["skip-cert-verify"] != nil {
				t.Errorf("unexpected normalized node for %s: %#v", options, n)
			}
		}
	}
}

const wsExtensions = `proxies:
  - {name: Early, ` + wsPeer + `alterid: 0, ws-opts: {path: /ws, max-early-data: "2048", early-data-header-name: sec-websocket-protocol}}
  - {name: Upgrade, ` + wsPeer + `ws-opts: {v2ray-http-upgrade: true, v2ray-http-upgrade-fast-open: true}}
  - {name: Root, ` + wsPeer + `ws-opts: {headers: {HOST: edge.example}}}
`

func TestWebSocketExtensions(t *testing.T) {
	r, err := Parse([]byte(wsExtensions))
	if err != nil || len(r.Nodes) != 3 {
		t.Fatal("missing WS nodes", err)
	}
	for i, want := range []map[string]any{
		{"path": "/ws", "max-early-data": 2048, "early-data-header-name": "Sec-WebSocket-Protocol"},
		{"v2ray-http-upgrade": true, "v2ray-http-upgrade-fast-open": true},
		{"headers": map[string]any{"Host": "edge.example"}},
	} {
		if got := r.Nodes[i]["ws-opts"]; !reflect.DeepEqual(got, want) {
			t.Errorf("node %d: got %#v, want %#v", i, got, want)
		}
	}
	for _, key := range []string{"alterId", "alterid", "alter-id"} {
		r, err := Parse([]byte("proxies: [{name: Test, " + wsPeer + key + ": 7}]"))
		if err != nil || r.Nodes[0]["alterId"] != 7 {
			t.Errorf("lost %s: %v", key, err)
		}
	}
}

func TestWebSocketCores(t *testing.T) {
	checkCores(t, wsExtensions)
}

func TestVMessUpgradeLink(t *testing.T) {
	link := strings.Replace(vmessFixture, `"net":"ws"`, `"net":"httpupgrade"`, 1)
	link = strings.Replace(link, "/ws?ed=2048", "/upgrade", 1)
	r, err := Parse([]byte("vmess://" + encoded(link)))
	if err != nil || len(r.Nodes) != 1 {
		t.Fatal("failed to parse VMess httpupgrade", err)
	}
	want := map[string]any{"path": "/upgrade", "headers": map[string]any{"Host": "cdn.example:443"}, "v2ray-http-upgrade": true}
	if r.Nodes[0]["network"] != "ws" || !reflect.DeepEqual(r.Nodes[0]["ws-opts"], want) {
		t.Errorf("wrong httpupgrade options: %#v", r.Nodes[0])
	}
}

func TestRejectMalformedWebSocketOptions(t *testing.T) {
	for _, options := range []string{
		"ws-path: 'https://bad.example'", "ws-path: '//bad.example'", "ws-path: relative",
		"ws-path: /fallback, ws-opts: {path: [bad]}", "ws-opts: {path: '/%zz'}",
		`ws-opts: {path: "/ok\r\nInjected: yes"}`, "ws-opts: {headers: [bad]}",
		"ws-headers: {Host: bad.example:99999}", "ws-headers: {HOST: 'edge.example/bad'}",
		"ws-opts: {headers: {Host: first.example, hOSt: second.example}}",
		`ws-headers: {Host: ok.example}, ws-opts: {headers: {host: "bad\nheader"}}`,
		"ws-opts: {max-early-data: -1}", "ws-opts: {max-early-data: 65536}",
		"ws-opts: {early-data-header-name: Authorization}", "ws-opts: {v2ray-http-upgrade: maybe}",
		"ws-opts: {v2ray-http-upgrade-fast-open: [1]}", "alter-id: 65536", "alterId: 0, alterid: 1",
	} {
		raw := "proxies:\n  - {name: Bad, " + wsPeer + options + "}\n  - {name: Good, type: http, server: peer.example, port: 8080}"
		r, err := Parse([]byte(raw))
		if err != nil || r.Skipped != 1 || len(r.Nodes) != 1 || r.Nodes[0]["name"] != "Good" {
			t.Errorf("expected one skipped node for %s, got %d skipped, %v", options, r.Skipped, err)
		}
	}
}
