package main

import (
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
)

// The placeholder keeps the Go-only build usable before the first UI build.
//
//go:embed ui
var uiFiles embed.FS

const reportPolicy = "default-src 'none'; style-src 'unsafe-inline'; img-src data:; base-uri 'none'; form-action 'none'; frame-ancestors 'none'"
const previewPolicy = reportPolicy + "; script-src 'unsafe-inline'; font-src data:; connect-src 'none'"

func htmlPage(body []byte, policy string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Content-Security-Policy", policy)
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-DNS-Prefetch-Control", "off")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Cache-Control", "no-store")
		w.Write(body)
	}
}

func webHandler(files fs.FS, report, blob []byte, healthy func() bool) (http.Handler, error) {
	preview, err := fs.ReadFile(files, "ui/index.html")
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("read embedded UI: %w", err)
	}
	mux := http.NewServeMux()
	reportPage := htmlPage(report, reportPolicy)
	mux.HandleFunc("GET /report", reportPage)
	if len(preview) > 0 {
		mux.HandleFunc("GET /{$}", htmlPage(preview, previewPolicy))
	} else {
		mux.HandleFunc("GET /{$}", reportPage)
	}
	mux.HandleFunc("GET /api/report", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		w.Write(blob)
	})
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		if !healthy() {
			http.Error(w, "core unavailable", http.StatusServiceUnavailable)
			return
		}
		fmt.Fprintln(w, "ok")
	})
	return mux, nil
}
