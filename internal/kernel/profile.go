// Package kernel manages foreground Clash cores for the lab and the live panel.
package kernel

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"slices"

	"go.yaml.in/yaml/v3"
)

const Group = "SmokeChoice"

type Node struct {
	Name   string `yaml:"name"`
	Type   string `yaml:"type"`
	Server string `yaml:"server"`
	Port   int    `yaml:"port"`
}

type Selector struct {
	Name    string   `yaml:"name"`
	Type    string   `yaml:"type"`
	Members []string `yaml:"proxies"`
}

type Profile struct {
	Nodes  []Node     `yaml:"proxies"`
	Groups []Selector `yaml:"proxy-groups"`
	Rules  []string   `yaml:"rules"`
}

// Decode rather than overlay arbitrary provider keys such as listeners, tun,
// external-controller or script. Only the synthetic, loopback profile is valid.
func Parse(raw []byte, selected string) (Profile, error) {
	var p Profile
	d := yaml.NewDecoder(bytes.NewReader(raw))
	d.KnownFields(true)
	if err := d.Decode(&p); err != nil {
		return p, fmt.Errorf("invalid subscription: %w", err)
	}
	if d.Decode(new(any)) != io.EOF {
		return p, errors.New("expected exactly one YAML document")
	}
	if len(p.Groups) != 1 || p.Groups[0].Name != Group || p.Groups[0].Type != "select" ||
		!slices.Equal(p.Rules, []string{"MATCH," + Group}) {
		return p, errors.New("expected lab selector and rule")
	}
	known := map[string]bool{"DIRECT": true, "REJECT": true}
	for _, n := range p.Nodes {
		if n.Name == "" || known[n.Name] || n.Server != "127.0.0.1" || n.Port < 1 || n.Port > 65535 || n.Type != "http" {
			return p, errors.New("expected unique local HTTP nodes")
		}
		known[n.Name] = true
	}
	if len(p.Groups[0].Members) == 0 {
		return p, errors.New("empty selector")
	}
	for _, name := range p.Groups[0].Members {
		if !known[name] {
			return p, fmt.Errorf("missing group member %q", name)
		}
	}
	if !slices.Contains(p.Groups[0].Members, selected) {
		return p, fmt.Errorf("selected node %q is unavailable", selected)
	}
	return p, nil
}

type config struct {
	// Lab profiles use []Node. The live panel supplies validated node maps.
	Nodes          any        `yaml:"proxies"`
	Groups         []Selector `yaml:"proxy-groups"`
	Rules          []string   `yaml:"rules"`
	Mode           string     `yaml:"mode"`
	Mixed          int        `yaml:"mixed-port"`
	AllowLAN       bool       `yaml:"allow-lan"`
	Authentication []string   `yaml:"authentication,omitempty"`
	Control        string     `yaml:"external-controller"`
	Secret         string     `yaml:"secret"`
	LogLevel       string     `yaml:"log-level"`
}
