package httpapi

import (
	"bytes"
	"io/fs"
	"net/http"
	"path"
	"strings"
	"time"
)

func serveWorkbench(bundle fs.FS) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.NotFound(w, r)
			return
		}
		name := strings.TrimPrefix(r.URL.Path, "/")
		prefix, _, _ := strings.Cut(name, "/")
		cache := "no-cache"
		switch prefix {
		case "api", "mcp", "entry":
			// The browser fallback must never turn an unknown transport route into a successful HTML response.
			http.NotFound(w, r)
			return
		case "assets":
			if !fs.ValidPath(name) || name == "assets" {
				http.NotFound(w, r)
				return
			}
			cache = "public, max-age=31536000, immutable"
		default:
			if name != "" && name != "index.html" && (path.Ext(name) != "" || !fs.ValidPath(strings.TrimSuffix(name, "/"))) {
				http.NotFound(w, r)
				return
			}
			name = "index.html"
		}
		data, err := fs.ReadFile(bundle, name)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Cache-Control", cache)
		w.Header().Set("X-Content-Type-Options", "nosniff")
		http.ServeContent(w, r, name, time.Time{}, bytes.NewReader(data))
	}
}
