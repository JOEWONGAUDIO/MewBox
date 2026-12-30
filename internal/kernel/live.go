package kernel

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"
)

// Plan is assembled by the panel from approved nodes and validated rules.
// No subscription-supplied listeners or controller settings are inherited.
type Plan struct {
	Engine     Engine
	Selected   string
	Mode       string
	Nodes      []map[string]any
	Rules      []string
	Auth       string // Empty for open LAN access, otherwise "nas:<password>".
	CheckPort  int
	CheckToken string
}

const CheckHost = "check.mewbox.test"

type Live struct {
	dir, binDir    string
	mixed, control int
	lan            bool
	probes         chan struct{}

	mu       sync.RWMutex
	active   *process
	engine   Engine
	selected string
	events   []string
}

func NewLive(dir, binDir string, mixed, control int, lan bool) *Live {
	return &Live{dir: dir, binDir: binDir, mixed: mixed, control: control, lan: lan, probes: make(chan struct{}, 4)}
}

// ValidProxyPassword accepts only passwords that both cores preserve verbatim
// when reading their YAML configuration and negotiating HTTP or SOCKS5.
func ValidProxyPassword(pass string) bool {
	return len(pass) >= 8 && len(pass) <= 128 && utf8.ValidString(pass) &&
		strings.TrimSpace(pass) == pass && strings.IndexFunc(pass, unicode.IsControl) < 0 &&
		!strings.ContainsAny(pass, "\u2028\u2029")
}

func (l *Live) profile(plan Plan) (config, error) {
	var c config
	if plan.Engine != Mihomo && plan.Engine != Concord {
		return c, errors.New("未知内核")
	}
	if l.control < 1 || l.control > 65535 || l.mixed < 1 || l.mixed > 65535 || l.control == l.mixed {
		return c, errors.New("代理端口或控制端口无效")
	}
	if plan.Auth != "" {
		password, ok := strings.CutPrefix(plan.Auth, "nas:")
		if !ok || !ValidProxyPassword(password) {
			return c, errors.New("代理凭据格式无效")
		}
		c.Authentication = []string{plan.Auth}
	}
	seen := map[string]bool{Group: true, "GLOBAL": true, "DIRECT": true, "REJECT": true, "REJECT-DROP": true, "PASS": true, "COMPATIBLE": true}
	members := make([]string, 0, len(plan.Nodes))
	for _, node := range plan.Nodes {
		name, ok := node["name"].(string)
		if !ok || name == "" || seen[name] || strings.TrimSpace(name) != name || strings.IndexFunc(name, unicode.IsControl) >= 0 {
			return c, errors.New("节点名称重复或无效")
		}
		seen[name] = true
		members = append(members, name)
	}
	if !slices.Contains(members, plan.Selected) {
		return c, errors.New("所选节点不存在")
	}
	switch plan.Mode {
	case "rule":
		if len(plan.Rules) == 0 {
			return c, errors.New("缺少分流规则")
		}
		c.Rules = plan.Rules
	case "global":
		c.Rules = []string{"MATCH," + Group}
	case "direct":
		c.Rules = []string{"MATCH,DIRECT"}
	default:
		return c, errors.New("未知代理模式")
	}
	c.Nodes = plan.Nodes
	if plan.CheckPort != 0 {
		if plan.CheckPort < 1 || plan.CheckPort > 65535 || plan.CheckToken == "" || plan.CheckPort == l.mixed || plan.CheckPort == l.control {
			return c, errors.New("设备检测配置无效")
		}
		// Keep the internal HTTP endpoint out of the user-selectable group.
		name := "MewBoxCheck"
		for seen[name] {
			name += "_"
		}
		c.Nodes = append(slices.Clone(plan.Nodes), map[string]any{
			"name": name, "type": "http", "server": "127.0.0.1", "port": plan.CheckPort,
			"username": "check", "password": plan.CheckToken,
		})
		c.Rules = append([]string{"DOMAIN," + CheckHost + "," + name}, c.Rules...)
	}
	c.Groups = []Selector{{Name: Group, Type: "select", Members: members}}
	c.Mode = "rule"
	c.Mixed = l.mixed
	c.AllowLAN = l.lan
	c.LogLevel = "warning"
	return c, nil
}

// Only log fixed, application-generated events. Core error messages may
// quote rejected subscription fields, proxy passwords or request URLs.
func (l *Live) record(message string) {
	if len(l.events) == 100 {
		l.events = l.events[1:]
	}
	l.events = append(l.events, time.Now().Format(time.RFC3339)+" "+message)
}

func (l *Live) Logs() []string {
	l.mu.RLock()
	defer l.mu.RUnlock()
	return slices.Clone(l.events)
}

func (l *Live) Status() Status {
	l.mu.RLock()
	defer l.mu.RUnlock()
	p := l.running()
	if p == nil {
		return Status{}
	}
	return Status{Engine: l.engine, Selected: l.selected, Version: p.version, PID: p.cmd.Process.Pid}
}

// Must be called with mu held.
func (l *Live) running() *process {
	if l.active == nil {
		return nil
	}
	select {
	case <-l.active.done:
		return nil
	default:
		return l.active
	}
}

func (l *Live) Close() {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.active != nil {
		l.active.stop()
		l.active = nil
		l.record("内核已停止")
	}
}

func (l *Live) installed(p *process, engine Engine, selected string) {
	l.active, l.engine, l.selected = p, engine, selected
	l.record(fmt.Sprintf("%s 已启动，载入 %d 个节点", engine, len(p.members)))
	go func() {
		<-p.done
		l.mu.Lock()
		defer l.mu.Unlock()
		if l.active == p {
			l.active = nil
			os.RemoveAll(p.dir)
			l.record("内核意外退出")
		}
	}()
}

func (l *Live) Activate(ctx context.Context, plan Plan) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	cfg, err := l.profile(plan)
	if err != nil {
		return err
	}
	if err = os.MkdirAll(l.dir, 0700); err != nil {
		return errors.New("无法创建内核工作目录")
	}
	c, err := prepareCore(ctx, l.dir, l.binDir, plan.Engine, l.control, cfg)
	if err != nil {
		l.record("配置预检未通过")
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return errors.New("内核预检失败，请检查节点协议和分流规则")
	}
	c.private = true
	if err = ctx.Err(); err != nil {
		os.RemoveAll(c.dir)
		return err
	}

	// The running process stays live through validation. Only after that
	// point must it release the two listeners for its replacement.
	previous := l.running()
	if previous != nil {
		previous.shutdown()
	} else if l.active != nil {
		l.active.stop()
	}
	l.active = nil
	p, err := c.start(ctx, plan.Selected)
	if err == nil {
		if previous != nil {
			os.RemoveAll(previous.dir)
		}
		l.installed(p, plan.Engine, plan.Selected)
		return nil
	}
	l.record("内核启动失败")
	cause := errors.New("内核启动失败，请检查端口及节点配置")
	if ctx.Err() != nil {
		cause = ctx.Err()
	}
	if previous == nil {
		return cause
	}
	recovery, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	restored, restoreErr := previous.candidate.start(recovery, l.selected)
	if restoreErr != nil {
		l.record("恢复原内核失败")
		return errors.New("切换失败且无法恢复原内核，代理已停止")
	}
	l.installed(restored, l.engine, l.selected)
	l.record("已恢复原内核和节点")
	return &RollbackError{Cause: cause}
}

func (l *Live) Select(ctx context.Context, name string) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	p := l.running()
	if p == nil {
		return errStopped
	}
	if !slices.Contains(p.members, name) {
		return errUnknownNode
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := p.selectNode(ctx, name); err != nil {
		// A timed-out PUT may have been applied. Confirm restoration on the
		// same process before reporting failure to the state owner.
		recovery, cancel := context.WithTimeout(context.Background(), 4*time.Second)
		defer cancel()
		if p.selectNode(recovery, l.selected) != nil {
			p.stop()
			l.active = nil
			l.record("无法确认节点，代理已停止")
			return errors.New("切换节点失败且无法确认当前线路，代理已停止")
		}
		l.record("切换失败，已恢复原节点")
		return errors.New("节点切换失败，已恢复原节点")
	}
	l.selected = name
	l.record("代理节点已切换")
	return nil
}
