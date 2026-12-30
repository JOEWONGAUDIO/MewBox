package kernel

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"
)

type Metrics struct {
	Download    int64        `json:"download"`
	Upload      int64        `json:"upload"`
	Memory      int64        `json:"memory"`
	Connections []Connection `json:"connections"`
}

type Connection struct {
	ID      string `json:"id"`
	Host    string `json:"host"`
	Src     string `json:"src"`
	Inbound string `json:"-"`
	Network string `json:"network"`
	Rule    string `json:"rule"`
	Via     string `json:"via"`
	Up      int64  `json:"up"`
	Down    int64  `json:"down"`
	Started int64  `json:"started"`
}

var (
	errStopped     = errors.New("代理未运行")
	errUnknownNode = errors.New("节点不存在")
	errChanged     = errors.New("内核已切换，请重试")
	connectionID   = regexp.MustCompile("^(?:[0-9]{1,20}|[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12})$")
)

func (l *Live) current() *process {
	l.mu.RLock()
	defer l.mu.RUnlock()
	return l.running()
}

func (l *Live) Snapshot(ctx context.Context) (Metrics, error) {
	p := l.current()
	if p == nil {
		return Metrics{}, errStopped
	}
	var raw struct {
		DownloadTotal, UploadTotal, Memory int64
		Connections                        []struct {
			ID, Rule         string
			Metadata         struct{ Network, Host, SourceIP, DestinationIP, Type string }
			Chains           []string
			Upload, Download int64
			Start            time.Time
		}
	}
	if err := p.requestWith(ctx, client, "GET", "/connections", nil, &raw, 16<<20); err != nil {
		return Metrics{}, errors.New("无法获取内核连接和流量")
	}
	if l.current() != p {
		return Metrics{}, errChanged
	}
	m := Metrics{Download: raw.DownloadTotal, Upload: raw.UploadTotal, Memory: raw.Memory, Connections: make([]Connection, 0, len(raw.Connections))}
	for _, item := range raw.Connections {
		host := item.Metadata.Host
		if host == "" {
			host = item.Metadata.DestinationIP
		}
		var via string
		if len(item.Chains) > 0 {
			via = item.Chains[0]
		}
		m.Connections = append(m.Connections, Connection{ID: item.ID, Host: host, Src: item.Metadata.SourceIP,
			Network: strings.ToUpper(item.Metadata.Network), Inbound: item.Metadata.Type, Rule: item.Rule, Via: via, Up: item.Upload,
			Down: item.Download, Started: item.Start.UnixMilli()})
	}
	return m, nil
}

// Disconnect accepts a concrete core connection ID or an explicit "*" for all.
func (l *Live) Disconnect(ctx context.Context, id string) error {
	path := "/connections"
	if id != "*" {
		if !connectionID.MatchString(id) {
			return errors.New("连接标识无效")
		}
		path += "/" + id
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	p := l.running()
	if p == nil {
		return errStopped
	}
	if err := p.request(ctx, "DELETE", path, nil, nil); err != nil {
		return errors.New("无法断开连接")
	}
	if id == "*" {
		l.record("已断开全部连接")
	} else {
		l.record("已断开一条连接")
	}
	return nil
}

const delayTarget = "https://www.gstatic.com/generate_204"

var delayClient = &http.Client{
	Transport:     client.Transport,
	CheckRedirect: client.CheckRedirect,
	Timeout:       7 * time.Second,
}

// Delay always uses the application's fixed target, never a client-supplied URL.
func (l *Live) Delay(ctx context.Context, name string) (int, error) {
	return l.delay(ctx, name, delayTarget)
}

// Never hold the lifecycle lock during a network probe. Recheck the process
// at completion, since the same controller port can now host a new one.
func (l *Live) delay(ctx context.Context, name, target string) (int, error) {
	p := l.current()
	if p == nil {
		return 0, errStopped
	}
	if !slices.Contains(p.members, name) {
		return 0, errUnknownNode
	}
	select {
	case l.probes <- struct{}{}:
		defer func() { <-l.probes }()
	case <-ctx.Done():
		return 0, ctx.Err()
	}
	if l.current() != p {
		return 0, errChanged
	}
	path := "/proxies/" + url.PathEscape(name) + "/delay?timeout=5000&url=" + url.QueryEscape(target)
	var result struct{ Delay *int }
	err := p.requestWith(ctx, delayClient, "GET", path, nil, &result, 4096)
	if ctx.Err() != nil {
		return 0, ctx.Err()
	}
	if l.current() != p {
		return 0, errChanged
	}
	if err != nil || result.Delay == nil || *result.Delay < 0 {
		return 0, errors.New("节点测速超时或不可用")
	}
	return *result.Delay, nil
}
