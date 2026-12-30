package subscription

import (
	"net"
	"net/url"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"
)

// Older Clash profiles place ws-path and ws-headers on the peer. Resolve
// each option independently, since feeds also mix old and new syntax.
func (m fields) webSocketOptions() map[string]any {
	opts := mapping(m["ws-opts"])
	if n := m["ws-opts"]; n != nil && n.ShortTag() != "!!null" && opts == nil {
		return nil
	}
	ws := map[string]any{}
	path, ok := optionalScalar(opts["path"])
	if !ok {
		return nil
	}
	if path == "" {
		path, ok = optionalScalar(m["ws-path"])
		if !ok {
			return nil
		}
	}
	if path != "" {
		u, err := url.Parse(path)
		if err != nil || !strings.HasPrefix(path, "/") || strings.HasPrefix(path, "//") || u.Fragment != "" {
			return nil
		}
		ws["path"] = path
	}
	for _, headers := range []*yaml.Node{opts["headers"], m["ws-headers"]} {
		host, ok := webSocketHost(headers)
		if !ok {
			return nil
		}
		if host != "" {
			ws["headers"] = map[string]any{"Host": host}
			break
		}
	}
	if n := opts["max-early-data"]; n != nil {
		size, err := strconv.ParseUint(scalar(n), 10, 16)
		if err != nil {
			return nil
		}
		ws["max-early-data"] = int(size)
	}
	header, ok := optionalScalar(opts["early-data-header-name"])
	if !ok {
		return nil
	}
	if header != "" {
		// Do not allow subscriptions to repurpose arbitrary HTTP headers.
		if !strings.EqualFold(header, "Sec-WebSocket-Protocol") {
			return nil
		}
		ws["early-data-header-name"] = "Sec-WebSocket-Protocol"
	}
	if !opts.flags(ws, "v2ray-http-upgrade", "v2ray-http-upgrade-fast-open") {
		return nil
	}
	return ws
}

// Header names are case insensitive. Reject conflicting spellings rather
// than letting map iteration order decide the routing host.
func webSocketHost(headers *yaml.Node) (string, bool) {
	if headers == nil || headers.ShortTag() == "!!null" {
		return "", true
	}
	if headers.Kind != yaml.MappingNode {
		return "", false
	}
	var host string
	for key, n := range mapping(headers) {
		if !strings.EqualFold(key, "Host") {
			continue
		}
		v, ok := optionalScalar(n)
		if !ok || host != "" && v != "" && host != v {
			return "", false
		}
		if v != "" {
			host = v
		}
	}
	if host == "" {
		return "", true
	}
	h, port, err := net.SplitHostPort(host)
	if err == nil {
		n, err := strconv.ParseUint(port, 10, 16)
		return host, err == nil && n > 0 && validHost(h, true)
	}
	return host, validHost(host, true)
}
