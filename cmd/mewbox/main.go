// Command mewbox runs the verification suite and can serve the UI and report.
package main

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"syscall"
	"time"

	"mewbox/internal/fixture"
	"mewbox/internal/kernel"
	"mewbox/internal/panel"
	"mewbox/internal/verify"
)

//go:embed report.html
var page string

//go:embed icon.png
var reportIcon []byte

func env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func main() {
	log.SetFlags(0)
	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()
	if err := run(ctx, os.Args[1:]); err != nil {
		log.Fatal(err)
	}
}

func run(ctx context.Context, args []string) error {
	if len(args) > 1 {
		return errors.New("unexpected arguments")
	}
	mode := "verify"
	if len(args) > 0 {
		mode = args[0]
	}
	dir := env("DATA_DIR", "./data")
	switch mode {
	case "init-admin":
		return panel.InitAdmin(dir, os.Stdin)
	case "check-ports":
		return checkPorts()
	case "health":
		c := http.Client{Transport: &http.Transport{}, Timeout: 3 * time.Second}
		res, err := c.Get("http://127.0.0.1:" + env("WEB_PORT", "8080") + "/healthz")
		if err != nil {
			return err
		}
		defer res.Body.Close()
		if res.StatusCode != 200 {
			return fmt.Errorf("health HTTP %d", res.StatusCode)
		}
		return nil
	case "serve", "verify", "lab":
	default:
		return errors.New("usage: verify | serve | lab | health | init-admin | check-ports")
	}
	bin := env("CORE_DIR", filepath.Join(".local", "cores", runtime.GOOS+"-"+runtime.GOARCH))
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	if mode == "serve" {
		return live(ctx, dir, bin)
	}
	// Lab node ports are ephemeral. Never reuse a previous run's mock nodes.
	work, err := os.MkdirTemp("", "mewbox-lab-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(work)
	lab, err := fixture.Start()
	if err != nil {
		return err
	}
	defer lab.Close()
	m, err := verify.NewManager(work, bin, lab, mode == "lab")
	if err != nil {
		return err
	}
	defer m.Close()
	deadline, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	report, testErr := verify.Run(deadline, m, lab)
	for _, s := range report.Steps {
		log.Printf("%t  %s  %s", s.Passed, s.Label, s.Detail)
	}
	blob, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		return err
	}
	if err = kernel.WriteAtomic(filepath.Join(dir, "verification.json"), append(blob, '\n')); err != nil {
		return fmt.Errorf("check DATA_DIR write permissions: %w", err)
	}
	if testErr != nil {
		return testErr
	}
	log.Printf("PASS %s · %d checks", report.Platform, len(report.Steps))
	if mode == "verify" {
		return nil
	}
	return serve(ctx, report, blob, m)
}

func renderReport(r verify.Report) ([]byte, error) {
	t, err := template.New("report").Parse(page)
	if err != nil {
		return nil, err
	}
	// Only the bundled image is trusted as a data URL. The report fields
	// keep html/template's normal escaping.
	data := struct {
		verify.Report
		Icon template.URL
	}{r, template.URL("data:image/png;base64," + base64.StdEncoding.EncodeToString(reportIcon))}
	var html bytes.Buffer
	if err = t.Execute(&html, data); err != nil {
		return nil, err
	}
	return html.Bytes(), nil
}

func serve(ctx context.Context, r verify.Report, blob []byte, m *kernel.Manager) error {
	report, err := renderReport(r)
	if err != nil {
		return err
	}
	mux, err := webHandler(uiFiles, report, blob, func() bool { return m.Status().PID != 0 })
	if err != nil {
		return err
	}
	srv := http.Server{Addr: ":" + env("WEB_PORT", "8080"), Handler: mux, ReadHeaderTimeout: 5 * time.Second, WriteTimeout: 8 * time.Second, IdleTimeout: 30 * time.Second}
	log.Printf("Web %s · report /report · test-only proxy :7890 → %s", srv.Addr, r.Origin)
	go func() { <-ctx.Done(); _ = srv.Close() }()
	err = srv.ListenAndServe()
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}
