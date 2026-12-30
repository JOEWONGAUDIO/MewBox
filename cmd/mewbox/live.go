package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"mewbox/internal/kernel"
	"mewbox/internal/panel"
)

type servicePorts struct {
	web, mixed  int
	native, lan bool
}

func configuredPorts() (servicePorts, error) {
	p := servicePorts{native: os.Getenv("FPK_NATIVE") == "1", lan: os.Getenv("LISTEN_LAN") == "1"}
	minPort := 1
	if p.native {
		minPort = 1024
	}
	var err error
	p.web, err = strconv.Atoi(env("WEB_PORT", "8080"))
	if err != nil || p.web < minPort || p.web > 65535 {
		return p, fmt.Errorf("WEB_PORT must be between %d and 65535", minPort)
	}
	p.mixed, err = strconv.Atoi(env("MIXED_PORT", "7890"))
	if err != nil || p.mixed < minPort || p.mixed > 65535 {
		return p, fmt.Errorf("MIXED_PORT must be between %d and 65535", minPort)
	}
	if p.web == p.mixed {
		return p, errors.New("WEB_PORT and MIXED_PORT must differ")
	}
	return p, nil
}

func (p servicePorts) listen(port int) (net.Listener, error) {
	host := "127.0.0.1"
	if p.lan {
		host = "0.0.0.0"
	}
	return net.Listen("tcp4", fmt.Sprintf("%s:%d", host, port))
}

func checkPorts() error {
	ports, err := configuredPorts()
	if err != nil {
		return err
	}
	// fnOS may ask to validate a new port while the old service is still active.
	only := os.Getenv("FPK_PROBE_ONLY")
	if only != "mixed" {
		web, err := ports.listen(ports.web)
		if err != nil {
			return fmt.Errorf("WEB_PORT unavailable: %w", err)
		}
		defer web.Close()
		if only == "web" {
			return nil
		}
	}
	proxy, err := ports.listen(ports.mixed)
	if err != nil {
		return fmt.Errorf("MIXED_PORT unavailable: %w", err)
	}
	return proxy.Close()
}

func live(ctx context.Context, dir, bin string) error {
	ports, err := configuredPorts()
	if err != nil {
		return err
	}
	html, err := uiFiles.ReadFile("ui/index.html")
	if err != nil {
		return errors.New("web UI missing, run make ui and rebuild")
	}
	listener, err := ports.listen(ports.web)
	if err != nil {
		return fmt.Errorf("WEB_PORT unavailable: %w", err)
	}
	defer listener.Close()
	bin, err = filepath.Abs(bin)
	if err != nil {
		return err
	}
	work, err := os.MkdirTemp("", "mewbox-live-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(work)
	ctl, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return err
	}
	control := ctl.Addr().(*net.TCPAddr).Port
	defer ctl.Close()
	if control == ports.mixed {
		return errors.New("control port conflict, retry")
	}
	core := kernel.NewLive(work, bin, ports.mixed, control, ports.lan)
	defer core.Close()
	var manager *panel.Panel
	if ports.native {
		manager, err = panel.NewNative(dir, core, ports.mixed)
	} else {
		manager, err = panel.New(dir, core)
	}
	if err != nil {
		return fmt.Errorf("initialize DATA_DIR: %w", err)
	}
	stopChecks, err := manager.StartChecks(ports.mixed)
	if err != nil {
		return fmt.Errorf("initialize device check: %w", err)
	}
	defer stopChecks()
	ctl.Close()
	manager.Restore(ctx)
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", htmlPage(html, strings.Replace(previewPolicy, "connect-src 'none'", "connect-src 'self'", 1)))
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { fmt.Fprintln(w, "ok") })
	mux.Handle("/api/", manager)
	svc := &http.Server{Handler: mux, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 2 * time.Minute, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 32768, BaseContext: func(net.Listener) context.Context { return ctx }}
	task, cancel := context.WithCancel(ctx)
	defer cancel()
	done := make(chan struct{})
	go func() { manager.Run(task); close(done) }()
	shutdown := make(chan struct{})
	go func() {
		<-task.Done()
		stop, finish := context.WithTimeout(context.Background(), 30*time.Second)
		defer finish()
		if svc.Shutdown(stop) != nil {
			_ = svc.Close()
		}
		close(shutdown)
	}()
	prompt := ""
	if manager.SetupRequired() {
		prompt = "首次使用，请立即在管理页面创建管理员账号和密码 · "
	}
	policy := "无需认证"
	if manager.ProxyAuthEnabled() {
		policy = "需要认证"
	}
	log.Printf("MewBox · %s · %s代理端口 %d %s，请仅向可信局域网开放", listener.Addr(), prompt, ports.mixed, policy)
	err = svc.Serve(listener)
	cancel()
	<-done
	<-shutdown
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}
