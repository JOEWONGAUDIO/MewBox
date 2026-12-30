package subscription

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go.yaml.in/yaml/v3"
)

// All hostnames and credentials are fixtures. The two -t invocations only
// check configuration syntax, without starting a service or dialing a node.
const sample = `
mixed-port: 1234
external-controller: forbidden
secret: forbidden
rules: [forbidden]
tun: {enable: true}
proxies:
 - {name: 香港, type: http, server: peer.example, port: "8080", username: demo, password: 0012, dialer-proxy: forbidden, headers: {Authorization: forbidden}, ca: forbidden, private-key: forbidden, script: forbidden}
 - {name: SOCKS, type: socks5, server: peer.example, port: 1080, udp: true}
 - {name: SS, type: ss, server: peer.example, port: 8080, cipher: aes-128-gcm, password: demo}
 - {name: SS-OBFS, type: ss, server: peer.example, port: 8080, cipher: aes-128-gcm, password: demo, plugin: obfs, plugin-opts: {mode: tls, host: www.example, path: forbidden}}
 - {name: SS-WS, type: ss, server: peer.example, port: 8080, cipher: aes-128-gcm, password: demo, plugin: v2ray-plugin, plugin-opts: {mode: websocket, tls: true, path: /ws, host: www.example, headers: {Authorization: forbidden}, cert: forbidden}}
 - {name: Trojan, type: trojan, server: peer.example, port: 443, password: demo, sni: edge.example, skip-cert-verify: true, alpn: [h2, http/1.1]}
 - {name: HY2, type: hysteria2, server: peer.example, port: 443, password: demo, obfs: salamander, obfs-password: demo, sni: edge.example}
 - {name: Any, type: anytls, server: peer.example, port: 443, password: demo, sni: edge.example}
 - name: VMess-WS
   type: vmess
   server: peer.example
   port: 443
   uuid: 00112233-4455-6677-8899-aabbccddeeff
   tls: true
   network: ws
   ws-opts:
     path: /service
     headers: {Host: cdn.example, X-Secret: forbidden}
     script: forbidden
 - name: VLESS-gRPC
   type: vless
   server: peer.example
   port: 443
   uuid: 00112233445566778899aabbccddeeff
   tls: true
   network: grpc
   grpc-opts:
     grpc-service-name: service
     private-key: forbidden
 - name: VLESS-Reality
   type: vless
   server: peer.example
   port: 443
   uuid: 00112233-4455-6677-8899-aabbccddeeff
   flow: xtls-rprx-vision
   client-fingerprint: chrome
   servername: www.example
   reality-opts:
     public-key: AQIDBAUGBwgJCgsMDQ4PEBESExQVFhcYGRobHB0eHyA
     short-id: 0011223344556677
     private-key: forbidden
`

func TestFilteredProfile(t *testing.T) {
	result, err := Parse([]byte(sample))
	if err != nil || len(result.Nodes) != 11 || result.Skipped != 0 {
		t.Fatalf("expected all 11 supported nodes, got %d, %d skipped, %v", len(result.Nodes), result.Skipped, err)
	}
	if result.Nodes[0]["password"] != "0012" || result.Nodes[0]["port"] != 8080 {
		t.Fatal("numeric scalar conversion")
	}
	raw, err := yaml.Marshal(result.Nodes)
	if err != nil {
		t.Fatal(err)
	}
	for _, unsafe := range []string{"forbidden", "skip-cert-verify", "dialer-proxy", "external-controller", "private-key"} {
		if strings.Contains(string(raw), unsafe) {
			t.Errorf("unsafe key or value %s", unsafe)
		}
	}
	for _, required := range []string{"cdn.example", "/service", "grpc-service-name", "short-id", "0011223344556677"} {
		if !strings.Contains(string(raw), required) {
			t.Errorf("missing %s", required)
		}
	}
}

func TestCoreChecks(t *testing.T) {
	checkCores(t, sample)
}

func checkCores(t *testing.T, rawInput string) {
	t.Helper()
	bin := os.Getenv("TEST_CORE_DIR")
	if bin == "" {
		t.Skip("set TEST_CORE_DIR for offline core validation")
	}
	result, err := Parse([]byte(rawInput))
	if err != nil {
		t.Fatal(err)
	}
	if result.Skipped != 0 {
		t.Fatalf("unexpected skipped nodes: %d", result.Skipped)
	}
	names := make([]string, 0, len(result.Nodes))
	for _, n := range result.Nodes {
		names = append(names, n["name"].(string))
	}
	group := map[string]any{"name": "SmokeChoice", "type": "select", "proxies": names}
	profile := map[string]any{"proxies": result.Nodes, "proxy-groups": []any{group}, "rules": []string{"MATCH,SmokeChoice"}}
	raw, err := yaml.Marshal(profile)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "profile.yaml")
	if err := os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	for core, args := range map[string][]string{"mihomo": {"-t", "-d", dir, "-f", path}, "concord": {"-t", "-c", path}} {
		t.Run(core, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, filepath.Join(bin, core), args...)
			cmd.Dir = dir
			cmd.Env = []string{"HOME=" + dir, "TMPDIR=" + dir, "PATH=/usr/bin:/bin"}
			out, err := cmd.Output()
			if err != nil {
				t.Fatalf("core rejected fixture: %v %s", err, out)
			}
			if core == "concord" {
				var reply struct {
					Warnings []struct{ Level, Code, Message string }
				}
				if err := json.Unmarshal(out, &reply); err != nil {
					t.Fatal(err)
				}
				for _, w := range reply.Warnings {
					if w.Level != "info" {
						t.Errorf("%s: %s", w.Code, w.Message)
					}
				}
			}
		})
	}
}

func TestRejectMalformed(t *testing.T) {
	for _, text := range []string{
		"", "not a profile", "proxies: [secret-token", "proxies: []", "proxies: {name: bad}", "proxies: []\n" + sample,
		sample + "---\nproxies: []", sample + "a: &a [*a]", sample + "a: &a {b: secret-token}\nb: {<<: *a}",
		sample + "a: " + strings.Repeat("[", 18) + "secret-token" + strings.Repeat("]", 18),
		sample + strings.Repeat(" - null\n", maxPeers), sample + "a: [" + strings.Repeat("1,", 81000) + "]",
		"proxies: [{name: SmokeChoice, type: http, server: good.example, port: 443}]",
	} {
		if _, err := Parse([]byte(text)); err == nil || strings.Contains(err.Error(), "secret-token") {
			t.Fatalf("expected sanitized failure for %.20s, got %v", text, err)
		}
	}
	if _, err := Parse(make([]byte, maxBytes+1)); !errors.Is(err, errTooLarge) {
		t.Fatal("missing size check")
	}
}

func TestSkipBadNodes(t *testing.T) {
	original := "proxies:\n - {name: good, type: http, server: peer.example, port: 80}\n"
	text := original
	bad := []string{
		"name: GOOD, type: http", "name: DIRECT, type: http", "name: REJECT, type: http",
		"name: SmokeChoice, type: http", "name: global, type: http", "name: 'A,B', type: http",
		"name: \"A\\nB\", type: http", "name: 'A', type: direct", "name: 'B', type: random",
		"name: 'C', type: vless, uuid: invalid", "name: 'D', type: ss, cipher: aes-128-gcm, password: demo, plugin: custom",
		"name: 'E', type: trojan, password: demo, network: unrecognized",
	}
	for _, b := range bad {
		text += " - {" + b + ", server: peer.example, port: 80}\n"
	}
	for _, port := range []string{"0", "-1", "65536", "notvalid", "1.25"} {
		text += " - {name: BadPort, type: http, server: peer.example, port: " + port + "}\n"
	}
	r, err := Parse([]byte(text))
	if err != nil || len(r.Nodes) != 1 || r.Skipped != len(bad)+5 {
		t.Fatalf("unexpected skipped count %d, %v", r.Skipped, err)
	}
}

func TestPeerAddressPolicy(t *testing.T) {
	for _, host := range []string{"127.0.0.1", "localhost", "127.1", "::1", "169.254.169.254", "::ffff:127.0.0.1", "0x7f000001", "0.0.0.0", "100.100.100.200", "fe80::1", "fd00:ec2::254", "metadata.google.internal", "file:///bad", "proxy.invalid/path"} {
		for _, local := range []bool{true, false} {
			if validHost(host, local) {
				t.Errorf("forbidden host %s", host)
			}
		}
	}
	for _, host := range []string{"192.168.10.1", "172.31.0.3", "10.0.0.3", "fd12:3456::1"} {
		yaml := []byte(fmt.Sprintf("proxies: [{name: A, type: http, server: '%s', port: 1080}]", host))
		if _, err := Parse(yaml); err != nil {
			t.Errorf("manual %s: %v", host, err)
		}
		if _, err := parse(yaml, false); err == nil {
			t.Errorf("downloaded private IP accepted: %s", host)
		}
	}
}
