// Package panel owns authenticated configuration, runtime lifecycle and redacted views.
package panel

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"time"

	"mewbox/internal/kernel"
	"mewbox/internal/subscription"
	"mewbox/web"
)

type runtime interface {
	Logs() []string
	Activate(context.Context, kernel.Plan) error
	Select(context.Context, string) error
	Close()
	Status() kernel.Status
	Snapshot(context.Context) (kernel.Metrics, error)
	Disconnect(context.Context, string) error
	Delay(context.Context, string, int) (int, error)
}

type event struct {
	ID    int64  `json:"id"`
	Level string `json:"level"`
	Text  string `json:"text"`
	Time  int64  `json:"time"`
}

type Panel struct {
	auth                     *auth
	file                     string
	nativePort               int
	core                     runtime
	fetch                    func(context.Context, string) (subscription.Result, error)
	checkPort                int
	checkToken               string
	egress                   egressProbe
	updates                  releaseChecks
	lastCheck                int64
	lastProtocol, lastClient string

	// Only one writer can prepare a new configuration. Polls still see the last
	// committed state while a remote subscription is downloading.
	writer   sync.Mutex
	mu       sync.Mutex
	cfg      config
	seq      int64
	events   []event
	lastCore []string
	since    int64
	metrics  kernel.Metrics
	sampled  time.Time
	down, up int64
	pid      int
	stale    bool
	delays   map[string]probeResult
	recovery recovery
}

func New(dir string, core runtime) (*Panel, error) {
	return newPanel(dir, core, 0)
}

// NewNative uses the actual mixed listener port instead of a user-configured
// port mapping. The installer must initialize the administrator first.
func NewNative(dir string, core runtime, mixedPort int) (*Panel, error) {
	if mixedPort < 1024 || mixedPort > 65535 {
		return nil, errors.New("invalid native proxy port")
	}
	return newPanel(dir, core, mixedPort)
}

func newPanel(dir string, core runtime, nativePort int) (*Panel, error) {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	a, err := newAuth(dir, nativePort != 0)
	if err != nil {
		return nil, err
	}
	// Older volumes can contain proxy-password.txt. Leave it untouched for
	// rollback. It does not enable authentication or supply the new password.
	s := &Panel{auth: a, core: core, file: filepath.Join(dir, "config.json"), fetch: subscription.Fetch, cfg: initial(), delays: map[string]probeResult{}}
	raw, err := os.ReadFile(s.file)
	if err == nil {
		// Older volumes stored only Running. A saved false must take
		// precedence even if the proxy was running at shutdown.
		var saved struct {
			config
			AutoStart *bool
		}
		d := json.NewDecoder(bytes.NewReader(raw))
		d.UseNumber()
		if d.Decode(&saved) != nil || !json.Valid(raw) {
			return nil, errors.New("invalid config.json, refusing to overwrite")
		}
		c := saved.config
		if c.DelayTimeout == 0 { // Pre-0.1.1 profiles used a fixed five seconds.
			c.DelayTimeout = kernel.DefaultDelayTimeout
		}
		for i := range c.Profiles {
			c.Profiles[i].filterCachedNotices()
			if a := c.Profiles[i].Avatar; a != nil && !a.valid() {
				c.Profiles[i].Avatar = nil
			}
			if c.Profiles[i].IntervalHours == 0 { // Saved before per-profile scheduling.
				c.Profiles[i].IntervalHours = defaultIntervalHours
			}
		}
		if c.validate() != nil {
			return nil, errors.New("invalid config.json, refusing to overwrite")
		}
		c.AutoStart = c.Running
		if saved.AutoStart != nil {
			c.AutoStart = *saved.AutoStart
		}
		c.Running = c.AutoStart && c.Active != 0
		// Preserve integer types for port, alterId and transport options in core YAML.
		for _, p := range c.Profiles {
			for _, node := range p.Data.Nodes {
				if !normalize(node) {
					return nil, errors.New("invalid node fields")
				}
			}
		}
		s.cfg = c
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	if nativePort != 0 {
		s.nativePort = nativePort
		s.cfg.Port = nativePort
	}
	s.updates.init(dir)
	s.log("info", "管理服务已启动")
	if s.cfg.AutoStart && s.cfg.Active == 0 {
		s.log("info", "没有可用订阅，已跳过自动开启代理")
	}
	return s, nil
}

func normalize(v any) bool {
	switch item := v.(type) {
	case map[string]any:
		for k, x := range item {
			if n, ok := x.(json.Number); ok {
				value, e := n.Int64()
				if e != nil {
					return false
				}
				item[k] = int(value)
			} else if !normalize(x) {
				return false
			}
		}
	case []any:
		for i, x := range item {
			if n, ok := x.(json.Number); ok {
				value, e := n.Int64()
				if e != nil {
					return false
				}
				item[i] = int(value)
			} else if !normalize(x) {
				return false
			}
		}
	}
	return true
}

func (s *Panel) log(level, text string) {
	s.seq++
	s.events = append(s.events, event{s.seq, level, text, time.Now().UnixMilli()})
	if len(s.events) > 200 {
		s.events = s.events[len(s.events)-200:]
	}
}

// Refresh process state without classifying a provisional stop during an
// edit or rollback as a crash. observe handles committed state.
func (s *Panel) readCore() {
	logs := s.core.Logs()
	// Match the suffix of the previous bounded ring to its new prefix.
	n := min(len(s.lastCore), len(logs))
	for n > 0 && !slices.Equal(s.lastCore[len(s.lastCore)-n:], logs[:n]) {
		n--
	}
	for _, line := range logs[n:] {
		_, text, ok := strings.Cut(line, " ")
		if ok {
			s.log("debug", "内核 · "+text)
		}
	}
	s.lastCore = logs
	status := s.core.Status()
	if s.pid == status.PID {
		return
	}
	s.egress.stop()
	s.pid = status.PID
	s.metrics = kernel.Metrics{}
	s.sampled = time.Time{}
	s.down, s.up, s.since = 0, 0, 0
	s.stale = false
	if status.PID != 0 {
		s.recovery.started = time.Now()
		s.since = s.recovery.started.UnixMilli()
	}
}
func (s *Panel) sample(ctx context.Context) {
	s.mu.Lock()
	if ctx.Err() != nil {
		s.mu.Unlock()
		return
	}
	s.egress.expire()
	s.observe()
	pid := s.pid
	due := s.retryDue()
	s.mu.Unlock()
	if pid == 0 {
		if due {
			s.retry(ctx)
		}
		return
	}
	m, err := s.core.Snapshot(ctx)
	at := time.Now()
	s.mu.Lock()
	defer s.mu.Unlock()
	if pid != s.pid {
		return
	}
	if err != nil {
		if !s.stale {
			s.log("warning", "暂时无法从内核获取流量数据")
		}
		s.stale = true
		return
	}
	if !s.sampled.IsZero() {
		elapsed := at.Sub(s.sampled).Seconds()
		if elapsed > 0 {
			s.down = int64(float64(max(0, m.Download-s.metrics.Download)) / elapsed)
			s.up = int64(float64(max(0, m.Upload-s.metrics.Upload)) / elapsed)
		}
	}
	s.metrics = m
	s.stale = false
	s.sampled = at
}
func (s *Panel) Run(ctx context.Context) {
	// A slow GitHub response must never delay proxy recovery or subscriptions.
	if s.auth != nil {
		updatesDone := make(chan struct{})
		go func() {
			defer close(updatesDone)
			s.runReleaseChecks(ctx)
		}()
		defer func() { <-updatesDone }()
	}
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	subscriptions := time.NewTicker(time.Minute)
	defer subscriptions.Stop()
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			s.autoUpdate(ctx)
			select {
			case <-ctx.Done():
				return
			case <-subscriptions.C:
			}
		}
	}()
	for {
		select {
		case <-ctx.Done():
			<-done
			s.mu.Lock()
			s.egress.stop()
			s.recovery.next = time.Time{}
			s.mu.Unlock()
			return
		case <-tick.C:
			s.sample(ctx)
		case <-s.retryTimer():
			s.retry(ctx)
		}
	}
}

func (s *Panel) autoUpdate(ctx context.Context) {
	s.mu.Lock()
	var ids []int
	now := time.Now()
	for _, p := range s.cfg.Profiles {
		if p.due(now) {
			ids = append(ids, p.ID)
		}
	}
	s.mu.Unlock()
	for _, id := range ids {
		if ctx.Err() != nil {
			return
		}
		s.mu.Lock()
		// Another device may have refreshed or edited a later entry in the batch.
		if !s.cfg.find(id).due(time.Now()) {
			s.mu.Unlock()
			continue
		}
		rev := s.cfg.Revision
		s.mu.Unlock()
		if err := s.apply(ctx, command{Action: "sub.update", ID: id, Revision: rev, scheduled: true}); err != nil {
			if errors.Is(err, errBusy) || errors.Is(err, errChanged) || ctx.Err() != nil {
				continue
			}
			s.mu.Lock()
			if s.cfg.Revision == rev {
				s.cfg.find(id).retryAfter = time.Now().Add(time.Hour)
				s.log("warning", fmt.Sprintf("订阅 #%d 自动更新失败，已保留原配置，1 小时后重试", id))
			}
			s.mu.Unlock()
		}
	}
}

// ProxyAuthEnabled reports the configured LAN access policy for the startup log.
func (s *Panel) ProxyAuthEnabled() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.cfg.ProxyAuth
}

func (s *Panel) view() map[string]any {
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.cfg
	subs := make([]map[string]any, 0, len(c.Profiles))
	for _, p := range c.Profiles {
		subs = append(subs, p.public())
	}
	nodes := []map[string]any{}
	if active := c.find(c.Active); active != nil {
		for _, n := range active.Data.Nodes {
			name, _ := n["name"].(string)
			nodes = append(nodes, map[string]any{"name": name, "protocol": n["type"], "selected": name == active.Selected, "favorite": slices.Contains(active.Favorites, name), "delay": s.delays[name].Delay, "delayReason": s.delays[name].Reason})
		}
	}
	sample := int64(0)
	if !s.sampled.IsZero() {
		sample = s.sampled.UnixMilli()
	}
	connections := s.metrics.Connections
	if connections == nil {
		connections = []kernel.Connection{}
	}
	if len(connections) > 5000 {
		connections = connections[:5000]
	}
	logs := make([]event, len(s.events))
	copy(logs, s.events)
	slices.Reverse(logs)
	return map[string]any{"revision": c.Revision, "engine": c.Engine, "running": s.pid != 0, "wanted": c.Running, "mode": c.Mode, "since": s.since,
		"appVersion": web.Version, "updates": s.updates.status(),
		"subId": c.Active, "subs": subs, "nodes": nodes, "rules": c.Rules, "host": c.Host, "port": c.Port, "logs": logs,
		"autoStart": c.AutoStart, "nativePort": s.nativePort, "delayTimeout": c.DelayTimeout,
		"proxyAuth": c.ProxyAuth, "hasProxyPassword": c.ProxyPassword != "",
		"lastCheck": s.lastCheck, "lastProtocol": s.lastProtocol, "lastClient": s.lastClient,
		"retryAt":   s.recovery.retryAt(),
		"sampledAt": sample, "stale": s.stale, "connections": connections, "count": len(s.metrics.Connections), "memory": s.metrics.Memory,
		"download": s.metrics.Download, "upload": s.metrics.Upload, "downloadRate": s.down, "uploadRate": s.up}
}

type command struct {
	DelayTimeout   int           `json:"delayTimeout"`
	Action         string        `json:"action"`
	Revision       int64         `json:"revision"`
	Name           string        `json:"name"`
	ID             int           `json:"id"`
	IDs            []string      `json:"ids"`
	Mode           string        `json:"mode"`
	Engine         kernel.Engine `json:"engine"`
	URL            string        `json:"url"`
	YAML           string        `json:"yaml"`
	Auto           bool          `json:"auto"`
	IntervalHours  *int          `json:"intervalHours"`
	SkipCertVerify *bool         `json:"skipCertVerify"`
	Enabled        *bool         `json:"enabled"`
	Password       string        `json:"password,omitempty"`
	Rules          []Rule        `json:"rules"`
	Host           string        `json:"host"`
	Port           int           `json:"port"`
	scheduled      bool

	// Legacy choices are accepted only for subscriptions without a saved avatar.
	Avatars map[int]catAvatar `json:"avatars,omitempty"`
}

var errBusy = errors.New("其他操作正在进行，请稍后重试")
var errChanged = errors.New("配置已在另一处更新，请检查后重试")

func (s *Panel) apply(ctx context.Context, q command) error {
	if q.Password != "" && (q.Action != "proxy.auth" || q.Enabled == nil || !*q.Enabled) {
		return errors.New("请求格式无效或内容过大")
	}
	if !s.writer.TryLock() {
		return errBusy
	}
	defer s.writer.Unlock()
	s.mu.Lock()
	if q.Revision != s.cfg.Revision {
		s.mu.Unlock()
		return errChanged
	}
	if q.Action == "sub.avatars" && !slices.ContainsFunc(s.cfg.Profiles, func(p profile) bool { return p.Avatar == nil }) {
		s.mu.Unlock()
		return nil
	}
	if q.scheduled && s.cfg.Running {
		// Check before every fetch, including subsequent profiles in a batch.
		s.observe()
		if s.pid == 0 {
			s.mu.Unlock()
			return nil
		}
	}
	prev := s.cfg
	next := prev
	next.Profiles = slices.Clone(prev.Profiles)
	if q.Action == "logs.clear" {
		s.events = nil
		s.mu.Unlock()
		return nil
	}
	s.mu.Unlock()
	if q.Action == "disconnect" {
		if len(q.IDs) == 0 || len(q.IDs) > 5000 {
			return errors.New("请选择要断开的连接")
		}
		for _, id := range q.IDs {
			if len(id) == 0 || len(id) > 80 || id == "*" || s.core.Disconnect(ctx, id) != nil {
				return errors.New("部分连接已结束或未能断开，请刷新后重试")
			}
		}
		s.mu.Lock()
		s.log("info", fmt.Sprintf("已断开 %d 个连接", len(q.IDs)))
		s.mu.Unlock()
		return nil
	}
	label, err := s.edit(ctx, &next, q)
	if err != nil {
		return err
	}
	if err = next.validate(); err != nil {
		return err
	}
	next.Revision++
	data, err := json.Marshal(next)
	if err != nil || len(data) > 32<<20 {
		return errors.New("配置文件过大或不可保存")
	}
	if ctx.Err() != nil {
		return errors.New("操作已取消")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.observe()
	wasRunning := s.pid != 0
	if q.scheduled && prev.Running && !wasRunning {
		// A crash during a fetch must not turn off the committed run flag.
		return nil
	}
	prevProfile, active := prev.find(prev.Active), next.find(next.Active)
	authChanged := prev.ProxyAuth != next.ProxyAuth || prev.ProxyPassword != next.ProxyPassword
	reload := authChanged || q.Action == "restart" || prev.Engine != next.Engine || prev.Active != next.Active || prev.Mode != next.Mode || !reflect.DeepEqual(prev.Rules, next.Rules) ||
		(active != nil && prevProfile != nil && (active.SkipCertVerify != prevProfile.SkipCertVerify ||
			!reflect.DeepEqual(active.Data.Nodes, prevProfile.Data.Nodes)))
	selectOnly := active != nil && prevProfile != nil && active.Selected != prevProfile.Selected
	if reload || selectOnly || next.Running != wasRunning {
		s.egress.stop()
	}
	switched := false
	switch {
	case q.Action == "sub.avatars" || q.Action == "delay.timeout" || q.Action == "autostart" || q.Action == "proxy.auth" && !wasRunning:
		// A pending retry will pick up the new credentials when it runs.
	case !next.Running && wasRunning:
		s.core.Close()
		switched = true
	case next.Running && (reload || q.Action == "start" || !wasRunning):
		if !wasRunning && q.Action != "start" && q.Action != "restart" {
			// Editing a failed restoration must never silently start a stopped proxy.
			next.Running = false
			data, _ = json.Marshal(next)
		} else {
			err = s.core.Activate(ctx, s.plan(next))
			switched = true
		}
	case next.Running && selectOnly:
		err = s.core.Select(ctx, active.Selected)
		switched = true
	}
	s.readCore()
	if err != nil {
		msg := "内核未能应用配置，请检查节点协议、规则和端口"
		if wasRunning && s.pid != 0 {
			msg += "，已保留原线路"
		} else if wasRunning {
			msg += "，恢复原线路失败，代理已停止"
			s.scheduleRetry("内核已停止")
		}
		s.log("error", msg)
		return errors.New(msg)
	}
	if err = kernel.WriteAtomic(s.file, data); err != nil {
		msg := "写入失败，请检查 /data 权限和空间"
		if s.nativePort != 0 {
			msg = "写入失败，请检查应用数据目录的权限和可用空间"
		}
		if switched {
			if wasRunning {
				rollback, cancel := context.WithTimeout(context.Background(), 30*time.Second)
				if s.core.Activate(rollback, s.plan(prev)) != nil {
					s.core.Close()
					msg += "，恢复失败，代理已停止"
				}
				cancel()
			} else {
				s.core.Close()
			}
		}
		s.readCore()
		if wasRunning && s.pid == 0 {
			s.scheduleRetry("原配置未能恢复")
		}
		s.log("error", msg)
		return errors.New(msg)
	}
	s.cfg = next
	if authChanged {
		// The previous device test says nothing about the new credentials.
		s.lastCheck, s.lastProtocol, s.lastClient = 0, "", ""
	}
	if !next.Running || q.Action == "start" || q.Action == "restart" {
		if !next.Running && q.Action != "stop" && !s.recovery.next.IsZero() {
			s.log("info", "已在停机状态下编辑配置，取消自动恢复。需要时请手动启动代理")
		}
		s.resetRecovery()
	}
	// A running core may exit even during a settings-only write. An
	// already stopped core keeps its existing retry deadline and budget.
	if next.Running && s.pid == 0 && (wasRunning || switched) {
		s.scheduleRetry("内核意外停止")
	}
	if reload || next.DelayTimeout != prev.DelayTimeout {
		clear(s.delays)
	}
	if label != "" {
		s.log("info", label)
	}
	return nil
}

func (s *Panel) edit(ctx context.Context, c *config, q command) (string, error) {
	p := c.find(c.Active)
	switch q.Action {
	case "delay.timeout":
		c.DelayTimeout = q.DelayTimeout
		return fmt.Sprintf("测速超时已设为 %d 秒", q.DelayTimeout), nil
	case "proxy.auth":
		if q.Enabled == nil {
			return "", errors.New("请指定是否开启代理认证")
		}
		wasEnabled := c.ProxyAuth
		c.ProxyAuth = *q.Enabled
		if !c.ProxyAuth {
			return "代理认证已关闭", nil
		}
		if q.Password != "" {
			if err := validateProxyPassword(q.Password); err != nil {
				return "", err
			}
			if s.auth.matchesPassword(q.Password) {
				return "", errPasswordReuse
			}
			c.ProxyPassword = q.Password
			if wasEnabled {
				return "代理密码已更新", nil
			}
		}
		return "代理认证已开启", nil
	case "autostart":
		if q.Enabled == nil {
			return "", errors.New("请指定是否自动开启代理")
		}
		c.AutoStart = *q.Enabled
		if c.AutoStart {
			return "已开启代理自启动", nil
		}
		return "已关闭代理自启动", nil
	case "start":
		if p == nil {
			return "", errors.New("请先添加订阅")
		}
		c.Running = true
		return "代理已启动", nil
	case "stop":
		c.Running = false
		return "代理已停止", nil
	case "restart":
		if p == nil {
			return "", errors.New("请先添加订阅")
		}
		c.Running = true
		return "内核已重启", nil
	case "mode":
		c.Mode = q.Mode
		return "已切换代理模式", nil
	case "engine":
		c.Engine = q.Engine
		return "已选择内核 " + string(q.Engine), nil
	case "rules":
		c.Rules = q.Rules
		return "分流规则已更新", nil
	case "address":
		if s.nativePort != 0 && q.Port != s.nativePort {
			return "", errors.New("请在应用设置中修改实际代理端口")
		}
		c.Host = q.Host
		c.Port = q.Port
		return "已更新代理显示地址", nil
	case "select", "favorite":
		if !p.has(q.Name) {
			return "", errors.New("节点不存在")
		}
		if q.Action == "select" {
			if c.Mode == "direct" {
				c.Mode = "rule"
			}
			p.Selected = q.Name
			return "已选择节点 " + q.Name, nil
		}
		p.Favorites = slices.Clone(p.Favorites)
		if i := slices.Index(p.Favorites, q.Name); i >= 0 {
			p.Favorites = slices.Delete(p.Favorites, i, i+1)
		} else {
			p.Favorites = append(p.Favorites, q.Name)
		}
		return "已更新收藏", nil
	case "sub.use":
		if c.find(q.ID) == nil {
			return "", errors.New("订阅不存在")
		}
		c.Active = q.ID
		return "已切换订阅", nil
	case "sub.avatars":
		c.migrateAvatars(q.Avatars)
		return "", nil
	case "sub.delete":
		if c.find(q.ID) == nil {
			return "", errors.New("订阅不存在")
		}
		c.Profiles = slices.DeleteFunc(c.Profiles, func(p profile) bool { return p.ID == q.ID })
		if c.Active == q.ID {
			if len(c.Profiles) > 0 {
				c.Active = c.Profiles[0].ID
			} else {
				c.Running = false
				c.Active = 0
			}
		}
		return "已删除订阅", nil
	case "sub.save", "sub.update":
		return s.subscription(ctx, c, q)
	default:
		return "", errors.New("不支持此操作")
	}
}

func (s *Panel) subscription(ctx context.Context, c *config, q command) (string, error) {
	p := c.find(q.ID)
	if q.Action == "sub.update" {
		if p == nil || p.URL == "" || q.scheduled && !p.Auto {
			return "", errors.New("该订阅没有可用的更新地址")
		}
		q.URL = p.URL
		q.YAML = ""
	} else {
		if q.ID == 0 {
			if len(c.Profiles) >= 32 {
				return "", errors.New("最多可添加 32 份订阅")
			}
			c.Profiles = append(c.Profiles, profile{ID: c.Next, IntervalHours: defaultIntervalHours})
			c.Next++
			p = &c.Profiles[len(c.Profiles)-1]
			if c.Active == 0 {
				c.Active = p.ID
			}
		}
		if p == nil {
			return "", errors.New("订阅不存在")
		}
		p.Name = strings.TrimSpace(q.Name)
		p.Auto = q.Auto
		if q.SkipCertVerify != nil {
			p.SkipCertVerify = *q.SkipCertVerify
		} else if q.YAML != "" || q.URL != "" && strings.TrimSpace(q.URL) != p.URL {
			// A replacement source never inherits an exception implicitly.
			p.SkipCertVerify = false
		}
		if q.IntervalHours != nil {
			if err := validateInterval(*q.IntervalHours); err != nil {
				return "", err
			}
			p.IntervalHours = *q.IntervalHours
		}
		if q.URL == "" && q.YAML == "" && q.ID != 0 {
			p.Auto = p.Auto && p.URL != ""
			return "订阅设置已保存", nil
		}
	}
	var res subscription.Result
	var err error
	switch {
	case q.URL != "" && q.YAML != "":
		return "", errors.New("请选择一种订阅来源")
	case q.URL != "":
		p.URL = strings.TrimSpace(q.URL)
		if err = subscription.ValidateURL(p.URL); err == nil {
			res, err = s.fetch(ctx, p.URL)
		}
	case q.YAML != "":
		p.URL = ""
		p.Auto = false
		res, err = subscription.Parse([]byte(q.YAML))
	default:
		return "", errors.New("请填写订阅地址或导入节点")
	}
	if err != nil {
		return "", err
	}
	if err = p.update(res); err != nil {
		return "", err
	}
	if q.ID == 0 {
		p.Avatar = c.newAvatar()
	}
	return fmt.Sprintf("订阅 #%d 已载入 %d 个节点，跳过 %d 个", p.ID, len(res.Nodes), res.Skipped), nil
}
