//go:build embed_web

// Package web binds the Vite production build to a panel release.
package web

import (
	"embed"
	"io/fs"
)

//go:embed dist/index.html all:dist/assets
var bundle embed.FS

// Bundle exposes only the release assets, never the source tree.
func Bundle() (fs.FS, error) { return fs.Sub(bundle, "dist") }
