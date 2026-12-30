package subscription

import (
	"encoding/base64"
	"errors"
	"reflect"
	"strings"
	"testing"
)

const (
	fixtureID    = "00112233-4455-6677-8899-aabbccddeeff"
	vlessLink    = "vless://" + fixtureID + "@peer.example:443?"
	vmessFixture = `{"v":"2","ps":"VMess WS","add":"peer.example","port":443,"id":"` + fixtureID + `","aid":"0","scy":"auto","net":"ws","type":"none","host":"cdn.example:443","path":"/ws?ed=2048","tls":"tls","sni":"edge.example","alpn":"http/1.1","fp":"chrome"}`
	goodLink     = "trojan://private-demo@edge.example:443?security=tls#GOOD"
	privateLink  = "hy2://private-demo@10.1.0.2:443/#Private"
)

func encoded(s string) string {
	return base64.StdEncoding.EncodeToString([]byte(s))
}

func sampleLinks() string {
	return strings.Join([]string{
		"ss://" + base64.RawURLEncoding.EncodeToString([]byte("aes-128-gcm:demo:p@ss")) + "@peer.example:8443/#%E9%A6%99%E6%B8%AF",
		"ss://chacha20-ietf-poly1305:d%40m%23o%3A%2B@edge.example:8444#ChaCha",
		"ss://2022-blake3-aes-128-gcm:AAECAwQFBgcICQoLDA0ODw%3D%3D@edge.example:8444#SIP022",
		"trojan://p%3Ass%2Bw@peer.example:443?security=tls&type=ws&path=%2Fstream&host=cdn.example&sni=edge.example&allowInsecure=0&alpn=h2%2Chttp%2F1.1#Trojan%20WS",
		"trojan://demo@peer.example:443",
		"vmess://" + encoded(vmessFixture),
		"vmess://" + base64.RawStdEncoding.EncodeToString([]byte(`{"v":2,"ps":"VMess TCP","add":"peer.example","port":"443","id":"`+fixtureID+`","aid":0,"net":"tcp","tls":"tls","sni":"edge.example","type":"none","host":"","path":""}`)),
		vlessLink + "type=grpc&mode=gun&serviceName=service&security=tls&sni=edge.example&encryption=none#VLESS%20gRPC",
		vlessLink + "security=reality&sni=edge.example&fp=chrome&flow=xtls-rprx-vision&pbk=AQIDBAUGBwgJCgsMDQ4PEBESExQVFhcYGRobHB0eHyA&sid=0011223344556677&spx=%2F&type=tcp#Reality",
		"hy2://p%40ss@peer.example/?insecure=0&sni=edge.example&obfs=salamander&obfs-password=sample#HY2",
		"hysteria2://tester:sample@peer.example:8443?sni=edge.example#Hysteria",
	}, "\r\n")
}

func TestLinkCores(t *testing.T) {
	checkCores(t, encoded(sampleLinks()))
}

func TestMoreLinkCores(t *testing.T) {
	links := []string{
		vlessLink + "security=none&encryption=none&type=tcp#Plain",
		vlessLink + "security=tls&type=ws&host=edge.example&path=%2Fsocket#WSS",
		"trojan://demo@edge.example:443?type=grpc&serviceName=stream&fp=chrome#GRPC",
		"vmess://" + encoded(`{"v":2,"ps":"RPC","add":"peer.example","port":443,"id":"`+fixtureID+`","scy":"aes-128-gcm","net":"grpc","type":"gun","path":"edge","tls":"tls"}`),
		"vmess://" + encoded(`{"v":2,"ps":"TCP","add":"peer.example","port":443,"id":"`+fixtureID+`","scy":"chacha20-poly1305","net":"tcp","tls":""}`),
	}
	for _, method := range []string{"aes-192-gcm", "aes-256-gcm", "xchacha20-ietf-poly1305", "2022-blake3-aes-256-gcm", "2022-blake3-chacha20-poly1305"} {
		links = append(links, "ss://"+method+":"+encoded(strings.Repeat("x", 32))+"@edge.example:1234#"+method)
	}
	checkCores(t, strings.Join(links, "\n"))
}

func TestLinks(t *testing.T) {
	plain := sampleLinks()
	got, err := Parse([]byte(plain))
	if err != nil || len(got.Nodes) != 11 || got.Skipped != 0 {
		t.Fatalf("link import failed: %v, count %d skipped %d", err, len(got.Nodes), got.Skipped)
	}
	n := got.Nodes
	if n[0]["password"] != "demo:p@ss" || n[0]["name"] != "香港" || n[1]["password"] != "d@m#o:+" ||
		n[2]["cipher"] != "2022-blake3-aes-128-gcm" || n[3]["password"] != "p:ss+w" || n[3]["sni"] != "edge.example" || !reflect.DeepEqual(n[3]["alpn"], []string{"h2", "http/1.1"}) ||
		n[4]["name"] != "TROJAN 5" || n[5]["tls"] != true || n[5]["uuid"] != fixtureID || n[5]["servername"] != "edge.example" ||
		!reflect.DeepEqual(n[5]["ws-opts"], map[string]any{"path": "/ws?ed=2048", "headers": map[string]any{"Host": "cdn.example:443"}}) ||
		n[6]["port"] != 443 || n[6]["alterId"] != 0 || n[7]["network"] != "grpc" || n[7]["tls"] != true || !reflect.DeepEqual(n[7]["grpc-opts"], map[string]any{"grpc-service-name": "service"}) ||
		n[8]["tls"] != true || n[8]["flow"] != "xtls-rprx-vision" || n[8]["reality-opts"] == nil ||
		n[9]["port"] != 443 || n[9]["obfs-password"] != "sample" || n[10]["password"] != "tester:sample" {
		t.Error("decoded endpoint, credential, transport or TLS option mismatch")
	}
	standard := encoded(plain)
	wrapped := standard[:75] + "\r\n" + standard[75:]
	for _, raw := range []string{wrapped, standard, base64.RawStdEncoding.EncodeToString([]byte(plain)), base64.URLEncoding.EncodeToString([]byte(plain)), base64.RawURLEncoding.EncodeToString([]byte(plain)), "\ufeff# ignored\n\n" + plain + "\n"} {
		r, err := Parse([]byte(raw))
		if err != nil || !reflect.DeepEqual(got, r) {
			t.Errorf("link wrapper mismatch: %v", err)
		}
	}
}

func TestUnsupportedLinks(t *testing.T) {
	bad := []string{
		"secret-token", "unsupported://secret-token@edge.example", "ss://bogus@edge.example:443",
		"ss://none:demo@peer.example:443", "ss://2022-blake3-aes-128-gcm:notakey@peer.example:443",
		"ss://aes-128-gcm:demo@peer.example:443/?plugin=custom", "ss://aes-128-gcm:demo@peer.example:443/?dialer-proxy=forbidden",
		"trojan://demo@edge.example:443?allowInsecure=unknown", "trojan://demo@edge.example:443?security=none",
		"trojan://demo@edge.example:443?sni=evil%0A.example", "trojan://demo@edge.example:443?insecure=0&insecure=1",
		"trojan://demo@edge.example:443?type=ws&host=evil%0D%0Aheader", "trojan://demo@edge.example:443?type=ws&path=%zz",
		"trojan://demo@edge.example:443?type=ws&host=evil.example%3A65536", "trojan://demo@edge.example:443?type=ws&path=not-a-path",
		"trojan://demo@edge.example:443?type=grpc&mode=multi", "trojan://demo@edge.example:443?type=xhttp",
		"trojan://demo@edge.example:443/unexpected", "trojan://demo@edge.example:443?security=tls&security=none",
		"trojan://demo@edge.example:443#A%2CB", "trojan://demo@edge.example:443#bad%0Aname",
		"trojan://demo@edge.example:443#SmokeChoice", "trojan://demo@edge.example:443#reject", "trojan://demo@edge.example:443#DIRECT",
		"trojan://demo@edge.example:443#" + strings.Repeat("A", 257), "trojan://demo@edge.example:443#" + strings.Repeat("B", maxLink),
		"trojan://demo@127.0.0.1:443", "trojan://demo@[::1]:443", "trojan://demo@169.254.169.254:443", "trojan://demo@metadata.google.internal:443",
		"trojan://demo@edge.example:0", "trojan://demo@edge.example:65536", "trojan://demo@edge.example",
		"trojan://demo@edge.example:443?pinSHA256=bad", "trojan://demo@edge.example:443?type=tcp&headerType=http",
		"trojan://demo@edge.example:443?alpn=" + strings.Repeat("h2,", 16) + "http%2F1.1",
		vlessLink + "security=reality&fp=chrome&sni=edge.example&pbk=AQIDBAUGBwgJCgsMDQ4PEBESExQVFhcYGRobHB0eHyA===",
		"vless://invalid@edge.example:443?security=tls", vlessLink + "security=xtls", vlessLink + "security=none&sni=edge.example",
		vlessLink + "security=reality&fp=chrome&sni=edge.example&pbk=bad", vlessLink + "security=tls&pbk=unsupported",
		vlessLink + "security=none&flow=xtls-rprx-vision", vlessLink + "security=tls&type=ws&flow=xtls-rprx-vision",
		vlessLink + "security=tls&encryption=unknown", vlessLink + "security=tls&ech=on", vlessLink + "security=tls&fp=madeup",
		"hy2://demo@edge.example:443?sni=edge.example&insecure=bogus", "hy2://demo@edge.example:443?obfs=unknown", "hy2://demo@edge.example:443?obfs=salamander",
		"hy2://demo@edge.example:443?obfs-password=alone", "hy2://demo@edge.example:443?pinSHA256=bad", "hy2://demo@edge.example:443?mport=1234",
		"vmess://bogus", "vmess://" + encoded(vmessFixture+"{}"),
	}
	for _, edit := range [][2]string{
		{`"v":"2"`, `"v":3`}, {`"port":443`, `"port":443.1`}, {`"aid":"0"`, `"aid":65536`},
		{`"tls":"tls"`, `"tls":"tls","tls":"none"`}, {`"tls":"tls"`, `"tls":"xtls"`},
		{`"net":"ws"`, `"net":"quic"`}, {`"scy":"auto"`, `"scy":"unknown"`},
		{`"net":"ws"`, `"net":"ws","allowInsecure":2`}, {`"net":"ws"`, `"net":"ws","control":{"file":"bad"}`},
	} {
		bad = append(bad, "vmess://"+encoded(strings.Replace(vmessFixture, edit[0], edit[1], 1)))
	}
	for i, line := range bad {
		for _, raw := range []string{line, encoded(line)} {
			_, err := Parse([]byte(raw))
			if err == nil || strings.Contains(err.Error(), "secret-token") || strings.Contains(err.Error(), "edge.example") {
				t.Errorf("invalid link %d was not safely rejected", i)
			}
		}
	}
	bad = append(bad, "trojan://demo@edge.example:443#good")
	r, err := Parse([]byte(encoded(goodLink + "\n" + strings.Join(bad, "\n"))))
	if err != nil || len(r.Nodes) != 1 || r.Skipped != len(bad) {
		t.Errorf("wanted %d skipped links, got %d: %v", len(bad), r.Skipped, err)
	}
}

func TestLinkLimits(t *testing.T) {
	over := strings.Repeat(goodLink+"\n", maxPeers+1)
	for _, raw := range []string{over, encoded(over)} {
		if _, err := Parse([]byte(raw)); !errors.Is(err, errTooMany) {
			t.Errorf("missed URI count limit: %v", err)
		}
	}
	if _, err := Parse([]byte(goodLink + strings.Repeat("a", maxBytes))); !errors.Is(err, errTooLarge) {
		t.Error("missed body limit")
	}
	if _, err := Parse([]byte(encoded(encoded(goodLink)))); err == nil {
		t.Error("accepted recursive encoding")
	}
	if _, err := Parse([]byte(encoded(goodLink) + "!")); err == nil {
		t.Error("accepted partial decoding")
	}
	for _, raw := range []string{privateLink, encoded(privateLink)} {
		if _, err := Parse([]byte(raw)); err != nil {
			t.Errorf("manual import failed: %v", err)
		}
		if _, err := parse([]byte(raw), false); err == nil {
			t.Error("remote import accepted private peer")
		}
	}
}

func TestLegacyTLSHintsNeverDisableVerification(t *testing.T) {
	input := strings.Join([]string{
		"trojan://demo@edge.example:443?allowInsecure=1#Test",
		"hy2://demo@edge.example:443?sni=edge.example&insecure=1#Demo",
		vlessLink + "security=tls&skip-cert-verify=true#Edge",
		"vmess://" + encoded(strings.Replace(vmessFixture, `"net":"ws"`, `"net":"ws","allowInsecure":true`, 1)),
	}, "\n")
	for _, raw := range []string{input, encoded(input)} {
		r, err := Parse([]byte(raw))
		if err != nil || len(r.Nodes) != 4 || r.Skipped != 0 {
			t.Fatalf("legacy TLS hints rejected: %v (%d nodes)", err, len(r.Nodes))
		}
		for _, n := range r.Nodes {
			for k := range n {
				if verificationHint(k) {
					t.Fatalf("provider-controlled option passed to proxy: %s", k)
				}
			}
		}
	}
}
