package subscription

import (
	"bytes"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"io"
	"strconv"
	"strings"
	"unicode"

	"go.yaml.in/yaml/v3"
)

const maxPeers = 1000

var errTooMany = errors.New("单份订阅最多支持 1000 个节点")

// Parse imports a manually supplied profile. Only this path permits explicit
// private peer IPs. It never resolves a peer or fetches a provider.
func Parse(raw []byte) (Result, error) { return parse(raw, true) }

func parse(raw []byte, local bool) (Result, error) {
	if len(raw) > maxBytes {
		return Result{}, errTooLarge
	}
	if list := uriList(raw); list != nil {
		peers, err := parseLinks(list)
		if err != nil {
			return Result{}, err
		}
		return filter(peers, local)
	}
	decoder := yaml.NewDecoder(bytes.NewReader(raw))
	var document yaml.Node
	if decoder.Decode(&document) != nil || len(document.Content) != 1 || decoder.Decode(new(yaml.Node)) != io.EOF {
		return Result{}, errors.New("需要有效的 Clash YAML、节点链接列表或其 Base64 编码")
	}
	root := document.Content[0]
	budget := 80000
	if !safeTree(root, 0, &budget) {
		return Result{}, errors.New("订阅包含重复字段、锚点、别名或过于复杂的 YAML 结构")
	}
	peers := mapping(root)["proxies"]
	if peers == nil || peers.Kind != yaml.SequenceNode || len(peers.Content) == 0 {
		return Result{}, errors.New("未找到可识别的节点链接或非空的 proxies 列表")
	}
	if len(peers.Content) > maxPeers {
		return Result{}, errTooMany
	}
	sources := make([]fields, 0, len(peers.Content))
	for _, peer := range peers.Content {
		sources = append(sources, mapping(peer))
	}
	return filter(sources, local)
}

// All formats share name, address and field restrictions. Invalid URI lines
// arrive as nil entries so a partial import reports an accurate skip count.
func filter(peers []fields, local bool) (Result, error) {
	reserved := map[string]bool{
		"smokechoice": true, "节点选择": true, "direct": true, "reject": true, "reject-drop": true,
		"global": true, "pass": true, "pass-rule": true, "compatible": true, "match": true, "default": true,
	}
	var result Result
	for _, source := range peers {
		name := strings.TrimSpace(source.text("name"))
		if IsProviderNotice(name) {
			result.Notices++
			continue
		}
		key := strings.ToLower(name)
		if name == "" || len(name) > 256 || strings.ContainsRune(name, ',') || reserved[key] {
			result.Skipped++
			continue
		}
		node := source.peer(name, local)
		if node == nil {
			result.Skipped++
			continue
		}
		reserved[key] = true
		result.Nodes = append(result.Nodes, node)
	}
	if len(result.Nodes) == 0 {
		return Result{}, errors.New("没有可用节点，请检查协议、地址、名称和认证字段")
	}
	return result, nil
}

// Traverse the syntax tree without expanding aliases or decoding arbitrary
// scalar types. Clash credentials such as a numeric password stay strings.
func safeTree(n *yaml.Node, depth int, budget *int) bool {
	(*budget)--
	if *budget < 0 || depth > 16 || n.Kind == yaml.AliasNode || n.Anchor != "" || n.ShortTag() == "!!merge" {
		return false
	}
	if n.Kind == yaml.MappingNode {
		keys := make(map[string]bool, len(n.Content)/2)
		for i := 0; i < len(n.Content); i += 2 {
			key := n.Content[i]
			if key.Kind != yaml.ScalarNode || keys[key.Value] {
				return false
			}
			keys[key.Value] = true
		}
	}
	for _, child := range n.Content {
		if !safeTree(child, depth+1, budget) {
			return false
		}
	}
	return true
}

type fields map[string]*yaml.Node

func mapping(n *yaml.Node) fields {
	if n == nil || n.Kind != yaml.MappingNode {
		return nil
	}
	m := make(fields, len(n.Content)/2)
	for i := 0; i < len(n.Content); i += 2 {
		m[n.Content[i].Value] = n.Content[i+1]
	}
	return m
}

func scalar(n *yaml.Node) string {
	if n == nil || n.Kind != yaml.ScalarNode || len(n.Value) > 4096 || n.ShortTag() == "!!null" || n.ShortTag() == "!!binary" {
		return ""
	}
	if strings.IndexFunc(n.Value, unicode.IsControl) >= 0 || strings.ContainsAny(n.Value, "\u2028\u2029") {
		return ""
	}
	return n.Value
}

func (m fields) text(key string) string { return scalar(m[key]) }

// A malformed value must not be mistaken for a missing option and silently
// replaced with a legacy value or a protocol default.
func optionalScalar(n *yaml.Node) (string, bool) {
	if n == nil || n.ShortTag() == "!!null" {
		return "", true
	}
	v := scalar(n)
	return v, n.Kind == yaml.ScalarNode && v == n.Value
}

func optionName(value string) bool {
	if value == "" || len(value) > 64 {
		return false
	}
	for _, c := range value {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-' || c == '_' || c == '.') {
			return false
		}
	}
	return true
}

func (m fields) flags(out map[string]any, keys ...string) bool {
	for _, k := range keys {
		if m[k] == nil {
			continue
		}
		switch strings.ToLower(m.text(k)) {
		case "true", "yes", "1":
			out[k] = true
		case "false", "no", "0":
			out[k] = false
		default:
			return false
		}
	}
	return true
}

func (m fields) peer(name string, local bool) map[string]any {
	kind := strings.ToLower(m.text("type"))
	if kind == "hy2" {
		kind = "hysteria2"
	}
	host := m.text("server")
	port, err := strconv.ParseUint(m.text("port"), 10, 16)
	if err != nil || port == 0 || !validHost(host, local) {
		return nil
	}
	// Construct a fresh config, including for nested options. Never pass through
	// controller keys, file references, scripts, proxy chains or arbitrary headers.
	out := map[string]any{"name": name, "type": kind, "server": host, "port": int(port)}
	if !m.flags(out, "udp") {
		return nil
	}
	switch kind {
	case "http", "socks5":
		if !m.flags(out, "tls") {
			return nil
		}
		if user := m.text("username"); user != "" {
			out["username"] = user
		}
		if pass := m.text("password"); pass != "" {
			out["password"] = pass
		}
	case "ss":
		if !optionName(m.text("cipher")) || m.text("password") == "" {
			return nil
		}
		out["cipher"], out["password"] = m.text("cipher"), m.text("password")
		if m.text("plugin") != "" && !m.ssPlugin(out) {
			return nil
		}
		return out
	case "trojan", "anytls", "hysteria2":
		if m.text("password") == "" {
			return nil
		}
		out["password"] = m.text("password")
		if kind == "hysteria2" && m.text("obfs") != "" {
			if m.text("obfs") != "salamander" || m.text("obfs-password") == "" {
				return nil
			}
			out["obfs"], out["obfs-password"] = "salamander", m.text("obfs-password")
		}
	case "vmess", "vless":
		id := strings.ReplaceAll(m.text("uuid"), "-", "")
		if len(id) != 32 {
			return nil
		}
		if _, err := hex.DecodeString(id); err != nil {
			return nil
		}
		out["uuid"] = id[:8] + "-" + id[8:12] + "-" + id[12:16] + "-" + id[16:20] + "-" + id[20:]
		if !m.flags(out, "tls") {
			return nil
		}
		if kind == "vmess" {
			alter := 0
			found := false
			for _, key := range []string{"alterId", "alterid", "alter-id"} {
				raw, ok := optionalScalar(m[key])
				if !ok {
					return nil
				}
				if raw == "" {
					continue
				}
				value, err := strconv.ParseUint(raw, 10, 16)
				if err != nil || found && int(value) != alter {
					return nil
				}
				alter, found = int(value), true
			}
			out["alterId"] = alter
			cipher := m.text("cipher")
			if cipher == "" {
				cipher = "auto"
			}
			if !optionName(cipher) {
				return nil
			}
			out["cipher"] = cipher
		} else {
			if flow := m.text("flow"); flow != "" {
				if flow != "xtls-rprx-vision" {
					return nil
				}
				out["flow"] = flow
			}
			if encryption := m.text("encryption"); encryption != "" && encryption != "none" {
				return nil
			}
			if m["reality-opts"] != nil && !m.reality(out) {
				return nil
			}
		}
		switch pe := m.text("packet-encoding"); pe {
		case "xudp", "packetaddr":
			out["packet-encoding"] = pe
		}
	default:
		return nil
	}
	if (kind == "trojan" || kind == "vmess" || kind == "vless") && !m.transport(out) {
		return nil
	}
	if !m.tlsOptions(out, kind) {
		return nil
	}
	return out
}

func (m fields) tlsOptions(out map[string]any, kind string) bool {
	sni := m.text("sni")
	if sni == "" {
		sni = m.text("servername")
	}
	if sni != "" {
		if len(sni) > 253 || strings.ContainsAny(sni, "/\\@?# ") {
			return false
		}
		key := "sni"
		if kind == "vmess" || kind == "vless" {
			key = "servername"
		}
		out[key] = sni
	}
	// A provider cannot disable peer certificate verification. Only retain
	// a conventional SHA-256 certificate pin, never certificate or key paths.
	if pin := m.text("fingerprint"); pin != "" {
		raw := strings.ReplaceAll(pin, ":", "")
		if _, err := hex.DecodeString(raw); err != nil || len(raw) != 64 {
			return false
		}
		out["fingerprint"] = raw
	}
	if fp := m.text("client-fingerprint"); fp != "" {
		if !optionName(fp) {
			return false
		}
		out["client-fingerprint"] = fp
	}
	if list := m["alpn"]; list != nil && list.Kind == yaml.SequenceNode {
		if len(list.Content) > 16 {
			return false
		}
		protocols := make([]string, 0, len(list.Content))
		for _, item := range list.Content {
			v := scalar(item)
			if v == "" || len(v) > 255 {
				return false
			}
			protocols = append(protocols, v)
		}
		if len(protocols) > 0 {
			out["alpn"] = protocols
		}
	}
	return true
}

func (m fields) reality(out map[string]any) bool {
	opts := mapping(m["reality-opts"])
	key := strings.TrimSuffix(opts.text("public-key"), "=")
	raw, err := base64.RawURLEncoding.Strict().DecodeString(key)
	if err != nil || len(raw) != 32 {
		return false
	}
	short := opts.text("short-id")
	if _, err := hex.DecodeString(short); err != nil || len(short) > 16 {
		return false
	}
	out["tls"] = true
	out["reality-opts"] = map[string]any{"public-key": key, "short-id": short}
	return true
}

func (m fields) transport(out map[string]any) bool {
	network := strings.ToLower(m.text("network"))
	switch network {
	case "", "tcp":
		return true
	case "ws", "httpupgrade":
		ws := m.webSocketOptions()
		if ws == nil {
			return false
		}
		if network == "httpupgrade" {
			network = "ws"
			ws["v2ray-http-upgrade"] = true
		}
		out["ws-opts"] = ws
	case "grpc":
		opts := mapping(m["grpc-opts"])
		out["grpc-opts"] = map[string]any{"grpc-service-name": opts.text("grpc-service-name")}
	default:
		return false
	}
	out["network"] = network
	return true
}

// Only built-in obfuscation and WebSocket modes are understood here.
func (m fields) ssPlugin(out map[string]any) bool {
	plugin := m.text("plugin")
	opts := mapping(m["plugin-opts"])
	mode := opts.text("mode")
	clean := map[string]any{"mode": mode}
	if host := opts.text("host"); host != "" {
		clean["host"] = host
	}
	switch plugin {
	case "obfs":
		if mode != "http" && mode != "tls" {
			return false
		}
	case "v2ray-plugin":
		if mode != "websocket" || !opts.flags(clean, "tls", "mux") {
			return false
		}
		if path := opts.text("path"); path != "" {
			if !strings.HasPrefix(path, "/") {
				return false
			}
			clean["path"] = path
		}
	default:
		return false
	}
	out["plugin"], out["plugin-opts"] = plugin, clean
	return true
}
