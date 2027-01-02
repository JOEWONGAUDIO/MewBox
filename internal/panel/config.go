package panel

import (
	"errors"
	"fmt"
	"maps"
	"net"
	"net/netip"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"mewbox/internal/kernel"
	"mewbox/internal/subscription"
)

// Only this private document contains the source URLs and proxy credentials.
// Never send it to the management UI, even on a failed update.
type config struct {
	DelayTimeout  int
	Revision      int64
	Engine        kernel.Engine
	Mode          string
	Running       bool // Current service's run intent, including crash recovery.
	AutoStart     bool // Applied only when the management service starts.
	Active, Next  int
	Profiles      []profile
	Rules         []Rule
	Host          string
	Port          int
	ProxyAuth     bool
	ProxyPassword string `json:",omitempty"` // Required in clear text by both cores. Never expose via the API.
}
type profile struct {
	ID                  int
	Avatar              *catAvatar `json:",omitempty"`
	Name, URL, Selected string
	Auto                bool
	SkipCertVerify      bool
	IntervalHours       int
	Updated             int64
	Favorites           []string
	Data                subscription.Result
	retryAfter          time.Time // A failed fetch never rewrites the saved subscription.
}
type Rule struct {
	ID      int64  `json:"id"`
	Type    string `json:"type"`
	Value   string `json:"value"`
	Target  string `json:"target"`
	Enabled bool   `json:"enabled"`
}

const nodePolicy = "节点选择"
const proxyUsername = "nas"

func validateProxyPassword(pass string) error {
	if pass == "" {
		return errors.New("首次开启代理认证请设置密码")
	}
	if !kernel.ValidProxyPassword(pass) {
		return errors.New("代理密码须为 8 至 128 字节，首尾不能有空格，不能包含换行或控制字符")
	}
	return nil
}

const (
	defaultIntervalHours = 24
	maxIntervalHours     = 7 * 24
)

func validateInterval(hours int) error {
	if hours < 1 || hours > maxIntervalHours {
		return fmt.Errorf("更新周期须为 1 至 %d 的整数小时", maxIntervalHours)
	}
	return nil
}

func (p *profile) due(now time.Time) bool {
	return p != nil && p.Auto && p.URL != "" && !now.Before(p.retryAfter) &&
		now.Sub(time.UnixMilli(p.Updated)) >= time.Duration(p.IntervalHours)*time.Hour
}

func initial() config {
	return config{DelayTimeout: kernel.DefaultDelayTimeout, Revision: 1, Next: 1, Engine: kernel.Concord, Mode: "rule", Port: 7890, Rules: []Rule{{1, "MATCH", "", nodePolicy, true}}}
}
func (c config) find(id int) *profile {
	for i := range c.Profiles {
		if c.Profiles[i].ID == id {
			return &c.Profiles[i]
		}
	}
	return nil
}
func (p *profile) has(name string) bool {
	if p == nil {
		return false
	}
	for _, n := range p.Data.Nodes {
		if n["name"] == name {
			return true
		}
	}
	return false
}
func (p *profile) update(data subscription.Result) error {
	if len(data.Nodes) == 0 {
		return errors.New("订阅没有可用节点")
	}
	p.Data = data
	p.Updated = time.Now().UnixMilli()
	p.retryAfter = time.Time{}
	p.reconcileSelection()
	return nil
}

func (p *profile) reconcileSelection() {
	if !p.has(p.Selected) {
		p.Selected, _ = p.Data.Nodes[0]["name"].(string)
	}
	p.Favorites = slices.DeleteFunc(slices.Clone(p.Favorites), func(n string) bool { return !p.has(n) })
}

// Old caches may contain announcements. Leave an all-notice legacy profile
// intact so a failed or expired subscription cannot block application startup.
func (p *profile) filterCachedNotices() {
	nodes := p.Data.Nodes
	keep := make([]map[string]any, 0, len(nodes))
	for _, n := range nodes {
		name, _ := n["name"].(string)
		if !subscription.IsProviderNotice(name) {
			keep = append(keep, n)
		}
	}
	if len(keep) > 0 && len(keep) != len(nodes) {
		p.Data.Notices += len(nodes) - len(keep)
		p.Data.Nodes = keep
		p.reconcileSelection()
	}
}
func validDomain(s string) bool {
	if len(s) > 253 {
		return false
	}
	for _, part := range strings.Split(s, ".") {
		if part == "" || len(part) > 63 || part[0] == '-' || part[len(part)-1] == '-' {
			return false
		}
		for _, r := range part {
			if !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '-' {
				return false
			}
		}
	}
	return true
}
func ruleLines(rules []Rule) ([]string, error) {
	if len(rules) == 0 || len(rules) > 512 {
		return nil, errors.New("请保留兜底规则，最多支持 512 条规则")
	}
	ids := map[int64]bool{}
	seen := map[string]bool{}
	lines := []string{}
	for i, r := range rules {
		v := r.Value
		last := i == len(rules)-1
		invalid := fmt.Errorf("第 %d 条规则无效", i+1)
		if r.ID <= 0 || ids[r.ID] || len(v) > 255 || strings.ContainsAny(v, ",()\r\n") || strings.IndexFunc(v, unicode.IsControl) != -1 || strings.TrimSpace(v) != v {
			return nil, invalid
		}
		ids[r.ID] = true
		if (r.Type == "MATCH") != last || last && !r.Enabled {
			return nil, errors.New("最后一条必须是启用的 MATCH 规则")
		}
		key := r.Type + "," + strings.ToLower(v)
		if seen[key] {
			return nil, errors.New("存在重复的规则条件")
		}
		seen[key] = true
		target := r.Target
		switch target {
		case nodePolicy:
			target = kernel.Group
		case "DIRECT", "REJECT":
		default:
			return nil, invalid
		}
		line := r.Type + "," + v + "," + target
		switch r.Type {
		case "DOMAIN", "DOMAIN-SUFFIX":
			if !validDomain(v) {
				return nil, invalid
			}
		case "DOMAIN-KEYWORD":
			if v == "" {
				return nil, invalid
			}
		case "NETWORK":
			if v != "TCP" && v != "UDP" {
				return nil, invalid
			}
		case "DST-PORT":
			p, err := strconv.Atoi(v)
			if err != nil || p < 1 || p > 65535 || strconv.Itoa(p) != v {
				return nil, invalid
			}
		case "IP-CIDR":
			p, err := netip.ParsePrefix(v)
			if err != nil || !p.Addr().Is4() {
				return nil, invalid
			}
			line += ",no-resolve"
		case "MATCH":
			if v != "" {
				return nil, invalid
			}
			line = "MATCH," + target
		default:
			return nil, invalid
		}
		if r.Enabled {
			lines = append(lines, line)
		}
	}
	return lines, nil
}
func (c config) validate() error {
	if !kernel.ValidDelayTimeout(c.DelayTimeout) {
		return errors.New("测速超时仅支持 5、10 或 15 秒")
	}
	if c.ProxyAuth || c.ProxyPassword != "" {
		if err := validateProxyPassword(c.ProxyPassword); err != nil {
			return err
		}
	}
	if c.Engine != kernel.Mihomo && c.Engine != kernel.Concord {
		return errors.New("未知内核")
	}
	if c.Mode != "rule" && c.Mode != "global" && c.Mode != "direct" {
		return errors.New("未知代理模式")
	}
	if c.Port < 1 || c.Port > 65535 || c.Host != "" && !net.ParseIP(c.Host).IsPrivate() {
		return errors.New("请填写私有 IP 地址和有效端口")
	}
	if c.Revision < 1 || c.Next < 1 || len(c.Profiles) > 32 {
		return errors.New("配置无效或订阅数量超出限制")
	}
	names := map[string]bool{}
	ids := map[int]bool{}
	for _, p := range c.Profiles {
		if p.ID < 1 || p.ID >= c.Next || ids[p.ID] || !p.has(p.Selected) {
			return errors.New("订阅或节点不存在")
		}
		if err := validateInterval(p.IntervalHours); err != nil {
			return err
		}
		ids[p.ID] = true
		if p.Name == "" || utf8.RuneCountInString(p.Name) > 24 || strings.IndexFunc(p.Name, unicode.IsControl) != -1 || strings.ContainsAny(p.Name, ":/\\?=&") || names[strings.ToLower(p.Name)] {
			return errors.New("订阅名称无效或已存在")
		}
		names[strings.ToLower(p.Name)] = true
		if p.URL != "" {
			if err := subscription.ValidateURL(p.URL); err != nil {
				return err
			}
		}
	}
	if c.find(c.Active) == nil && (c.Running || len(c.Profiles) > 0 || c.Active != 0) {
		return errors.New("请先添加并选择订阅")
	}
	_, err := ruleLines(c.Rules)
	return err
}
func (c config) plan() kernel.Plan {
	p := c.find(c.Active)
	lines, _ := ruleLines(c.Rules)
	plan := kernel.Plan{Engine: c.Engine, Mode: c.Mode, Selected: p.Selected, Nodes: p.runtimeNodes(), Rules: lines}
	if c.ProxyAuth {
		plan.Auth = proxyUsername + ":" + c.ProxyPassword
	}
	return plan
}

// Apply only the administrator's per-profile decision. Stored input stays
// strict, including during a failed activation or rollback to an older plan.
func (p profile) runtimeNodes() []map[string]any {
	if !p.SkipCertVerify {
		return p.Data.Nodes
	}
	nodes := slices.Clone(p.Data.Nodes)
	for i, n := range nodes {
		if n["fingerprint"] != nil || n["reality-opts"] != nil {
			continue
		}
		switch n["type"] {
		case "trojan", "hysteria2", "anytls":
			// TLS is implicit.
		case "http", "socks5", "vmess", "vless":
			if n["tls"] != true {
				continue
			}
		case "ss":
			opts, _ := n["plugin-opts"].(map[string]any)
			if n["plugin"] != "v2ray-plugin" || opts["tls"] != true || opts["fingerprint"] != nil {
				continue
			}
			nodes[i] = maps.Clone(n)
			opts = maps.Clone(opts)
			opts["skip-cert-verify"] = true
			nodes[i]["plugin-opts"] = opts
			continue
		default:
			continue
		}
		nodes[i] = maps.Clone(n)
		nodes[i]["skip-cert-verify"] = true
	}
	return nodes
}

func (p profile) public() map[string]any {
	host := ""
	if u, err := url.Parse(p.URL); err == nil {
		host = u.Hostname()
	}
	expire := ""
	if p.Data.Expire > 0 {
		expire = time.Unix(p.Data.Expire, 0).Format("2006-01-02")
	}
	return map[string]any{"id": p.ID, "avatar": p.Avatar, "name": p.Name, "host": host, "auto": p.Auto, "intervalHours": p.IntervalHours,
		"skipCertVerify": p.SkipCertVerify, "notices": p.Data.Notices,
		"updated": p.Updated, "count": len(p.Data.Nodes), "used": p.Data.Used, "total": p.Data.Total, "expire": expire, "skipped": p.Data.Skipped}
}
