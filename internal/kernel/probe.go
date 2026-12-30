package kernel

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"

	"mewbox/internal/subscription"
)

// Only these codes may leave the core adapter. The raw response can contain
// credentials, internal addresses, private subscription URLs or node names.
type probeFailure string

const (
	probeTimeout     probeFailure = "timeout"
	probeDNS         probeFailure = "dns"
	probeCertificate probeFailure = "certificate"
	probeConnection  probeFailure = "connection"
	probeProtocol    probeFailure = "protocol"
	probeUnavailable probeFailure = "unavailable"
	probeOpaque      probeFailure = "opaque" // request a bounded follow-up check
)

func (f probeFailure) Error() string { return string(f) }

func DelayReason(err error) string {
	if errors.Is(err, context.DeadlineExceeded) {
		return string(probeTimeout)
	}
	var f probeFailure
	if errors.As(err, &f) {
		switch f {
		case probeTimeout, probeDNS, probeCertificate, probeConnection, probeProtocol:
			return string(f)
		}
	}
	return string(probeUnavailable)
}

func (p *process) measure(ctx context.Context, hc *http.Client, path string) (int, probeFailure) {
	res, err := p.do(ctx, hc, http.MethodGet, path, nil)
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			return 0, probeTimeout
		}
		return 0, probeUnavailable
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusGatewayTimeout || res.StatusCode == http.StatusRequestTimeout {
		return 0, probeTimeout
	}
	if res.StatusCode != http.StatusOK && res.StatusCode < 500 {
		return 0, probeUnavailable
	}
	var result struct {
		Delay          *int
		Message, Error string
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 4096)).Decode(&result); err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			return 0, probeTimeout
		}
		return 0, probeUnavailable
	}
	if res.StatusCode == http.StatusOK && result.Delay != nil && *result.Delay > 0 {
		return *result.Delay, ""
	}
	msg := strings.ToLower(result.Message + " " + result.Error)
	has := func(words ...string) bool {
		for _, s := range words {
			if strings.Contains(msg, s) {
				return true
			}
		}
		return false
	}
	switch {
	case has("x509:", "invalid certificate", "certificate verify", "certificate verification", "unknown certificate", "unknown issuer", "certificate has expired", "certificate mismatch"):
		return 0, probeCertificate
	case has("no such host", "dns lookup", "lookup failed", "failed to resolve", "dns error", "name resolution"):
		return 0, probeDNS
	case has("timed out", "timeout", "deadline exceeded"):
		return 0, probeTimeout
	case has("connection refused", "connection reset", "network is unreachable", "no route to host", "connect failed"):
		return 0, probeConnection
	case has("protocol error", "unsupported protocol", "bad handshake", "handshake failed", "authentication failed", "invalid response header", "unexpected status code"):
		return 0, probeProtocol
	default:
		return 0, probeOpaque
	}
}

// Mihomo often returns only a generic 503. Store just enough information to
// check the configured entry point, never an arbitrary address from the API.
type probeEndpoint struct {
	host, port, serverName string
}

func endpointFor(n map[string]any) probeEndpoint {
	kind, _ := n["type"].(string)
	host, _ := n["server"].(string)
	port, _ := n["port"].(int)
	if host == "" || port < 1 || port > 65535 {
		return probeEndpoint{}
	}
	switch kind {
	case "http", "socks5", "ss", "vmess", "vless", "trojan", "anytls":
	default: // In particular, never diagnose a QUIC transport using TCP.
		return probeEndpoint{}
	}
	ep := probeEndpoint{host: host, port: strconv.Itoa(port)}
	if n["tls"] != true && kind != "trojan" && kind != "anytls" {
		return ep
	}
	if n["skip-cert-verify"] == true || n["fingerprint"] != nil || n["reality-opts"] != nil {
		return ep
	}
	ep.serverName, _ = n["sni"].(string)
	if ep.serverName == "" {
		ep.serverName, _ = n["servername"].(string)
	}
	if ep.serverName == "" {
		ep.serverName = host
	}
	return ep
}

func (ep probeEndpoint) diagnose(ctx context.Context) probeFailure {
	if ep.host == "" || ctx.Err() != nil {
		return probeUnavailable
	}
	ips, err := subscription.ResolvePublicPeer(ctx, ep.host)
	if errors.Is(err, subscription.ErrDNS) && ctx.Err() == nil {
		return probeDNS
	}
	// Avoid guessing which edge a core chose for a multi-address hostname.
	if err != nil || len(ips) != 1 {
		return probeUnavailable
	}
	addr := net.JoinHostPort(ips[0].Unmap().String(), ep.port)
	conn, err := (&net.Dialer{}).DialContext(ctx, "tcp", addr)
	if err != nil {
		if ctx.Err() != nil {
			return probeUnavailable
		}
		return probeConnection
	}
	defer conn.Close()
	if ep.serverName != "" {
		return verifyPeer(ctx, conn, ep.serverName)
	}
	// A working TCP connection alone cannot prove a protocol or auth error.
	return probeUnavailable
}

// No application data, passwords or subscription credentials are sent.
func verifyPeer(ctx context.Context, conn net.Conn, serverName string) probeFailure {
	err := tls.Client(conn, &tls.Config{ServerName: serverName}).HandshakeContext(ctx)
	var certificate *tls.CertificateVerificationError
	if errors.As(err, &certificate) {
		return probeCertificate
	}
	var badTLS tls.RecordHeaderError
	if errors.As(err, &badTLS) {
		return probeProtocol
	}
	return probeUnavailable
}
