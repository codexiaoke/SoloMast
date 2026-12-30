//go:build !embed_web

// Package web leaves browser development to Vite.
package web

import "io/fs"

// Bundle keeps local tests and API-only builds independent of generated web files.
func Bundle() (fs.FS, error) { return nil, nil }
