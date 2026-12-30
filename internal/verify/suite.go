// Package verify exercises the exact same supervisor on the host and in Docker.
package verify

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"
	"mewbox/internal/fixture"
	"mewbox/internal/kernel"
)

type Step struct {
	Label  string `json:"label"`
	Detail string `json:"detail"`
	Passed bool   `json:"passed"`
}
type Report struct {
	Origin   string    `json:"origin"`
	Started  time.Time `json:"started"`
	Platform string    `json:"platform"`
	Steps    []Step    `json:"steps"`
	Passed   bool      `json:"passed"`
}

func Download(ctx context.Context, address string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", address, nil)
	if err != nil {
		return nil, err
	}
	if req.URL.Hostname() != "127.0.0.1" || req.URL.Scheme != "http" {
		return nil, errors.New("verification uses only local subscriptions")
	}
	c := http.Client{Timeout: 3 * time.Second, Transport: &http.Transport{DisableKeepAlives: true}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := c.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("subscription HTTP %d", res.StatusCode)
	}
	const max = 1 << 20
	b, err := io.ReadAll(io.LimitReader(res.Body, max+1))
	if len(b) > max {
		return nil, errors.New("oversized fixture")
	}
	return b, err
}

func NewManager(work, bin string, l *fixture.Lab, lan bool) (*kernel.Manager, error) {
	dir, err := filepath.Abs(work)
	if err != nil {
		return nil, err
	}
	cores, err := filepath.Abs(bin)
	if err != nil {
		return nil, err
	}
	u, _ := url.Parse(l.OriginURL())
	port, err := strconv.Atoi(u.Port())
	if err != nil {
		return nil, err
	}
	m := &kernel.Manager{Dir: dir, BinDir: cores, OriginPort: port, LAN: lan, Mixed: 7890}
	// Keep the controller private and off the Docker web port in lab mode too.
	ephemeral := []*int{&m.Control}
	if !lan {
		ephemeral = append(ephemeral, &m.Mixed)
	}
	for _, p := range ephemeral {
		sock, e := net.Listen("tcp4", "127.0.0.1:0")
		if e != nil {
			return nil, e
		}
		defer sock.Close()
		*p = sock.Addr().(*net.TCPAddr).Port
	}
	m.Probe = func(ctx context.Context, addr, choice string) error {
		for _, scheme := range []string{"http", "socks5"} {
			if err := l.Probe(ctx, addr, scheme, choice); err != nil {
				return fmt.Errorf("%s %s: %w", scheme, choice, err)
			}

		}
		return nil
	}
	return m, nil
}

func checkBoundaries(ctx context.Context, m *kernel.Manager, l *fixture.Lab) error {
	addr := fmt.Sprintf("127.0.0.1:%d", m.Mixed)
	for _, scheme := range []string{"http", "socks5"} {
		if err := l.ProbeBlocked(ctx, addr, scheme); err != nil {
			return fmt.Errorf("unexpected egress %s: %w", scheme, err)
		}
	}
	req, err := http.NewRequestWithContext(ctx, "GET", fmt.Sprintf("http://127.0.0.1:%d/proxies", m.Control), nil)
	if err != nil {
		return err
	}
	c := http.Client{Timeout: 3 * time.Second, Transport: &http.Transport{DisableKeepAlives: true}}
	res, err := c.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusUnauthorized && res.StatusCode != http.StatusForbidden {
		return fmt.Errorf("controller returned %d without token", res.StatusCode)
	}
	return nil
}

func Run(ctx context.Context, m *kernel.Manager, l *fixture.Lab) (Report, error) {
	r := Report{Origin: l.OriginURL() + "/", Started: time.Now().UTC(), Platform: runtime.GOOS + "/" + runtime.GOARCH}
	step := func(label, detail string, err error) error {
		if err != nil {
			detail = err.Error()
		}
		r.Steps = append(r.Steps, Step{label, detail, err == nil})
		return err
	}
	raw, err := Download(ctx, l.SubscriptionURL())
	if err == nil {
		_, err = kernel.Parse(raw, "A")
	}
	if err = step("导入模拟订阅", "1 个策略组 · 2 个本地 HTTP 节点", err); err != nil {
		return r, err
	}
	state := kernel.State{Engine: kernel.Mihomo, Raw: raw, Selected: "DIRECT"}
	addr := fmt.Sprintf("127.0.0.1:%d", m.Mixed)
	sequence := []kernel.Engine{kernel.Mihomo, kernel.Concord, kernel.Mihomo}
	for i, engine := range sequence {
		state.Engine = engine
		display := map[kernel.Engine]string{kernel.Mihomo: "Mihomo", kernel.Concord: "Concord"}[engine]
		err = m.Activate(ctx, state)
		s := m.Status()
		if err == nil && (s.Selected != state.Selected || s.Engine != engine) {
			err = errors.New("wrong restored state")
		}
		title := "启动 Mihomo"
		if i == 1 {
			title = "Mihomo → Concord"
		}
		if i == 2 {
			title = "Concord → Mihomo"
		}
		if err = step(title, s.Version+" · "+state.Selected+" · HTTP + SOCKS5", err); err != nil {
			return r, err
		}
		if i == 2 {
			break
		}
		err = m.Select(ctx, "DIRECT")
		if err == nil {
			err = checkBoundaries(ctx, m, l)
		}
		if err = step(display+" 访问限制", "拦截非测试端口和未授权的控制请求", err); err != nil {
			return r, err
		}
		routes := []string{"REJECT", "DIRECT", "A", "B"}
		for _, node := range routes {
			err = m.Select(ctx, node)
			if err != nil {
				break
			}
			if m.Status().PID != s.PID {
				err = errors.New("node switch restarted core")
				break
			}
			state.Selected = node
		}
		if err = step(display+" 线路切换", "DIRECT → "+strings.Join(routes, " → "), err); err != nil {
			return r, err
		}

	}

	p, _ := kernel.Parse(raw, "B")
	original, _ := yaml.Marshal(p)
	p.Groups[0].Members = nil
	empty, _ := yaml.Marshal(p)
	p, _ = kernel.Parse(raw, "B")
	p.Nodes = p.Nodes[:1]
	missing, _ := yaml.Marshal(p)
	for _, bad := range []struct {
		label string
		b     []byte
	}{
		{"损坏的 YAML", []byte("proxies: [")},
		{"空策略组", empty},
		{"节点 B 缺失", missing},
		{"订阅试图修改管理端口", append([]byte("external-controller: 0.0.0.0:9999\n"), original...)},
	} {
		before := m.Status()
		failure := m.Activate(ctx, kernel.State{Engine: kernel.Concord, Raw: bad.b, Selected: "B"})
		if failure == nil || m.Status() != before || before.PID <= 0 {
			err = fmt.Errorf("invalid profile affected active process: %v", failure)
		} else {
			err = m.Probe(ctx, addr, "B")
		}
		if err = step(bad.label, "已拦截 · 原进程和线路 B 持续可用", err); err != nil {
			return r, err
		}
	}

	// Inject a data-plane fault with a healthy API. Relabeling B's socket
	// as A must be detected by the origin, not by trusting the selector.
	p, _ = kernel.Parse(raw, "A")
	p.Nodes[0].Port = p.Nodes[1].Port
	fault, _ := yaml.Marshal(p)
	failure := m.Activate(ctx, kernel.State{Engine: kernel.Concord, Selected: "A", Raw: fault})
	var rollback *kernel.RollbackError
	var mismatch *fixture.RouteMismatch
	if !errors.As(failure, &rollback) || !errors.As(rollback.Cause, &mismatch) || mismatch.Expected != "A" || mismatch.Actual != "B" || m.Status().Engine != kernel.Mihomo || m.Status().Selected != "B" {
		err = fmt.Errorf("wrong route was not safely rolled back: %v", failure)
	} else {
		err = m.Probe(ctx, addr, "B")
	}
	if err = step("实际出口错误时回滚", "控制器显示 A，源站识别为 B，已恢复 Mihomo / B", err); err != nil {
		return r, err
	}

	// Simulate an interrupted write. Discard all supervisor state and restore
	// using only the committed file. Keep the mock subscription endpoints alive.
	m.Close()
	if err = os.WriteFile(filepath.Join(m.Dir, ".pending-interrupted"), []byte("{"), 0600); err == nil {
		err = m.Restore(ctx)
	}
	if err == nil && (m.Status().Selected != "B" || m.Status().Engine != kernel.Mihomo) {
		err = errors.New("unexpected recovery state")
	}
	if err = step("中断后从磁盘恢复", "忽略未完成的写入 · 恢复 Mihomo / B", err); err != nil {
		return r, err
	}
	r.Passed = true
	return r, nil
}
