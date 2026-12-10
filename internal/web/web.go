// Package web embeds the dashboard, a client of the local API.
package web

import (
	"embed"
	"io/fs"
)

//go:embed static
var static embed.FS

// Files returns the dashboard assets.
func Files() (fs.FS, error) {
	return fs.Sub(static, "static")
}
