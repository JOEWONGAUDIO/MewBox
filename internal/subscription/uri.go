package subscription

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/netip"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"go.yaml.in/yaml/v3"
)

const maxLink = 16 << 10

// Decode only a single layer. Both the standard and URL alphabets occur in
// subscriptions and individual links, with and without padding.
func decode64(s string) []byte {
	encoding := base64.StdEncoding
	if strings.ContainsAny(s, "_-") {
		encoding = base64.URLEncoding
	}
	if !strings.Contains(s, "=") {
		encoding = encoding.WithPadding(base64.NoPadding)
	}
	data, err := encoding.Strict().DecodeString(s)
	if err != nil {
		return nil
	}
	return data
}

func trimList(data []byte) []byte {
	return bytes.TrimSpace(bytes.TrimPrefix(bytes.TrimSpace(data), []byte("\xef\xbb\xbf")))
}

func uriList(data []byte) []byte {
	data = trimList(data)
	if !bytes.ContainsRune(data, ':') {
		data = trimList(decode64(string(data)))
	}
	// A URL embedded in a YAML field, e.g. a provider, is not a link list.
	for line := range bytes.Lines(data) {
		line = bytes.TrimSpace(line)
		if len(line) == 0 || line[0] == '#' {
			continue
		}
		scheme, _, ok := bytes.Cut(line, []byte("://"))
		if ok && optionName(string(scheme)) {
			return data
		}
		if bytes.HasPrefix(line, []byte("proxies:")) || bytes.Contains(line, []byte(": ")) {
			return nil
		}
	}
	return nil
}

func parseLinks(data []byte) ([]fields, error) {
	var peers []fields
	for line := range bytes.Lines(data) {
		line = bytes.TrimSpace(line)
		if len(line) == 0 || line[0] == '#' {
			continue
		}
		if len(peers) >= maxPeers {
			return nil, errTooMany
		}
		var m fields
		if len(line) <= maxLink && utf8.Valid(line) {
			m = parseLink(string(line))
		}
		if m != nil && strings.TrimSpace(m.text("name")) == "" {
			// Never use the endpoint, userinfo or original link as a label.
			m["name"] = strNode(strings.ToUpper(m.text("type")) + " " + strconv.Itoa(len(peers)+1))
		}
		peers = append(peers, m)
	}
	return peers, nil
}

// Build a minimal syntax tree directly. No link content is interpolated into
// YAML, and peer() remains the sole constructor of kernel settings.
func strNode(s string) *yaml.Node {
	return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: s}
}

func object(m fields) *yaml.Node {
	n := &yaml.Node{Kind: yaml.MappingNode}
	for key, v := range m {
		n.Content = append(n.Content, strNode(key), v)
	}
	return n
}

func validText(s string) bool {
	return utf8.ValidString(s) && scalar(strNode(s)) == s
}

// Every option must be consumed. Ignoring an unsupported transport, plugin,
// certificate pin or TLS extension could produce a different connection.
type params map[string]string

func (p params) take(key string) string {
	value := p[key]
	delete(p, key)
	return value
}

func (p params) accepts(key string, choices ...string) bool {
	return slices.Contains(choices, p.take(key))
}

func verificationHint(key string) bool {
	return key == "insecure" || key == "allowInsecure" || key == "skip-cert-verify"
}

// Legacy links may ask to skip verification. Recognize and discard these
// booleans, never pass them to the core or treat them as user consent.
func (p params) discardVerificationHints() bool {
	for k := range p {
		if verificationHint(k) && !p.accepts(k, "", "0", "1", "false", "true") {
			return false
		}
	}
	return true
}

func parseLink(line string) fields {
	scheme, data, ok := strings.Cut(line, "://")
	if !ok {
		return nil
	}
	switch strings.ToLower(scheme) {
	case "vmess":
		return vmessJSON(decode64(data))
	case "ss", "trojan", "vless", "hy2", "hysteria2":
	default:
		return nil
	}
	u, err := url.Parse(line)
	if err != nil || u.User == nil || u.Hostname() == "" || !validText(u.Fragment) ||
		(u.EscapedPath() != "" && u.EscapedPath() != "/") {
		return nil
	}
	if strings.HasPrefix(u.Host, "[") {
		addr, err := netip.ParseAddr(u.Hostname())
		if err != nil || !addr.Is6() {
			return nil
		}
	} else if strings.Contains(u.Hostname(), ":") {
		return nil
	}
	values, err := url.ParseQuery(u.RawQuery)
	if err != nil || len(values) > 24 {
		return nil
	}
	p := params{}
	for key, values := range values {
		if len(values) != 1 || !validText(values[0]) {
			return nil
		}
		p[key] = values[0]
	}
	m := fields{"name": strNode(u.Fragment), "type": strNode(u.Scheme),
		"server": strNode(u.Hostname()), "port": strNode(u.Port())}
	user := u.User.Username()
	password, hasPassword := u.User.Password()
	if u.Scheme == "ss" {
		// SIP002 permits both Base64URL userinfo and percent-encoded
		// method:password. Plugin-bearing links are deliberately unsupported.
		if !hasPassword {
			user, password, _ = strings.Cut(string(decode64(user)), ":")
		}
		if len(p) != 0 || !validText(password) || !ssMethod(user, password) {
			return nil
		}
		m["cipher"], m["password"] = strNode(user), strNode(password)
		return m
	}
	if user == "" || !validText(user) || !p.discardVerificationHints() {
		return nil
	}
	switch u.Scheme {
	case "hy2", "hysteria2":
		if hasPassword {
			user += ":" + password
			if password == "" || !validText(user) {
				return nil
			}
		}
		if u.Port() == "" && !strings.HasSuffix(u.Host, ":") {
			m["port"] = strNode("443")
		}
		sni := p.take("sni")
		if sni != "" && !validHost(sni, true) {
			return nil
		}
		m["password"], m["sni"] = strNode(user), strNode(sni)
		obfs, secret := p.take("obfs"), p.take("obfs-password")
		if obfs != "" || secret != "" {
			if obfs != "salamander" || secret == "" {
				return nil
			}
			m["obfs"], m["obfs-password"] = strNode(obfs), strNode(secret)
		}
	case "trojan", "vless":
		if hasPassword {
			return nil
		}
		if u.Scheme == "trojan" {
			m["password"] = strNode(user)
		} else {
			m["uuid"] = strNode(user)
		}
		if !p.transport(m) {
			return nil
		}
	}
	if len(p) != 0 {
		return nil
	}
	return m
}

func ssMethod(method, password string) bool {
	switch method {
	case "aes-128-gcm", "aes-192-gcm", "aes-256-gcm", "chacha20-ietf-poly1305", "xchacha20-ietf-poly1305":
		return password != ""
	case "2022-blake3-aes-128-gcm", "2022-blake3-aes-256-gcm", "2022-blake3-chacha20-poly1305":
		key, err := base64.StdEncoding.Strict().DecodeString(password)
		return err == nil && ((method == "2022-blake3-aes-128-gcm" && len(key) == 16) ||
			(method != "2022-blake3-aes-128-gcm" && len(key) == 32))
	}
	return false
}

func (p params) transport(m fields) bool {
	kind := m.text("type")
	if kind != "trojan" {
		id := m.text("uuid")
		if len(id) != 32 && (len(id) != 36 || id[8] != '-' || id[13] != '-' || id[18] != '-' || id[23] != '-') {
			return false
		}
	}
	network, security := p.take("type"), p.take("security")
	if kind == "trojan" && security == "" {
		security = "tls"
	}
	if kind == "vless" {
		if !p.accepts("encryption", "", "none") {
			return false
		}
		if flow := p.take("flow"); flow != "" {
			if (network != "" && network != "tcp") || security == "none" {
				return false
			}
			m["flow"] = strNode(flow)
		}
	}
	switch security {
	case "tls", "reality":
		sni, fp := p.take("sni"), p.take("fp")
		if sni != "" && !validHost(sni, true) {
			return false
		}
		if !slices.Contains([]string{"", "chrome", "firefox", "safari", "ios", "android", "edge", "random", "randomized"}, fp) {
			return false
		}
		if kind != "trojan" {
			m["tls"] = strNode("true")
		}
		m["sni"], m["client-fingerprint"] = strNode(sni), strNode(fp)
		if security == "reality" {
			if kind != "vless" || sni == "" || fp == "" || !p.accepts("spx", "", "/") {
				return false
			}
			m["reality-opts"] = object(fields{"public-key": strNode(p.take("pbk")), "short-id": strNode(p.take("sid"))})
		}
		if alpn := p.take("alpn"); alpn != "" {
			if strings.Count(alpn, ",") >= 16 {
				return false
			}
			list := &yaml.Node{Kind: yaml.SequenceNode}
			for _, protocol := range strings.Split(alpn, ",") {
				list.Content = append(list.Content, strNode(strings.TrimSpace(protocol)))
			}
			m["alpn"] = list
		}
	case "none":
		if kind == "trojan" {
			return false
		}
	default:
		return false
	}
	m["network"] = strNode(network)
	switch network {
	case "", "tcp":
		return p.accepts("headerType", "", "none")
	case "ws", "httpupgrade":
		// Validate path and Host once, alongside the equivalent YAML options.
		m["ws-opts"] = object(fields{"path": strNode(p.take("path")), "headers": object(fields{"Host": strNode(p.take("host"))})})
	case "grpc":
		if !p.accepts("mode", "", "gun") {
			return false
		}
		m["grpc-opts"] = object(fields{"grpc-service-name": strNode(p.take("serviceName"))})
	default:
		return false
	}
	return true
}

// VMess v2 is a flat JSON object. Read one pair at a time so duplicate
// security fields cannot silently replace earlier values.
func vmessJSON(raw []byte) fields {
	if !utf8.Valid(raw) {
		return nil
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	if token, err := d.Token(); err != nil || token != json.Delim('{') {
		return nil
	}
	p := params{}
	for d.More() {
		token, err := d.Token()
		key, ok := token.(string)
		if _, exists := p[key]; err != nil || !ok || exists || len(p) >= 24 {
			return nil
		}
		value, err := d.Token()
		if err != nil {
			return nil
		}
		switch v := value.(type) {
		case string:
			if !validText(v) {
				return nil
			}
			p[key] = v
		case json.Number:
			if key != "port" && key != "v" && key != "aid" && !verificationHint(key) {
				return nil
			}
			p[key] = v.String()
		case bool:
			if !verificationHint(key) {
				return nil
			}
			p[key] = strconv.FormatBool(v)
		default:
			return nil
		}
	}
	if token, err := d.Token(); err != nil || token != json.Delim('}') {
		return nil
	}
	if _, err := d.Token(); err != io.EOF || !p.accepts("v", "2") || !p.discardVerificationHints() {
		return nil
	}
	m := fields{"name": strNode(p.take("ps")), "server": strNode(p.take("add")), "type": strNode("vmess"),
		"port": strNode(p.take("port")), "uuid": strNode(p.take("id")), "alterId": strNode(p.take("aid"))}
	cipher := p.take("scy")
	if cipher != "" && cipher != "auto" && cipher != "aes-128-gcm" && cipher != "chacha20-poly1305" {
		return nil
	}
	m["cipher"] = strNode(cipher)
	network, mode, tls := strings.ToLower(p.take("net")), p.take("type"), p.take("tls")
	options := params{"type": network, "security": tls}
	if tls == "" {
		options["security"] = "none"
	}
	for _, key := range []string{"sni", "fp", "alpn", "host", "path"} {
		if value := p.take(key); value != "" {
			options[key] = value
		}
	}
	if network == "grpc" {
		options["serviceName"] = options.take("path")
		if mode == "gun" {
			mode = ""
		}
	}
	if len(p) != 0 || (mode != "" && mode != "none") || !options.transport(m) || len(options) != 0 {
		return nil
	}
	return m
}
