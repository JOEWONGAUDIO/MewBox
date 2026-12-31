// Package web provides the release version shared by the dashboard and server.
package web

import (
	_ "embed"
	"encoding/json"
)

//go:embed package.json
var manifest []byte

var Version = func() string {
	var pkg struct {
		Version string `json:"version"`
	}
	if err := json.Unmarshal(manifest, &pkg); err != nil || pkg.Version == "" {
		panic("missing or invalid MewBox version in web/package.json")
	}
	return pkg.Version
}()
