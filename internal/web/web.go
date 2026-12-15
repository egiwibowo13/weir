// Package web embeds the built dashboard and serves it next to the admin API.
package web

import (
	"bytes"
	"embed"
	"io/fs"
	"net/http"
	"path"
	"strings"
	"time"
)

// dist is filled by the frontend build. A .gitkeep file keeps it present, so
// the binary also compiles without a dashboard.
//
//go:embed all:dist
var embedded embed.FS

// The dashboard loads nothing from other hosts. Inline styles are allowed for
// the style attributes and tags that the UI libraries write.
const contentSecurityPolicy = "default-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; " +
	"object-src 'none'; base-uri 'self'; form-action 'self'; frame-ancestors 'none'"

// Handler serves the dashboard and passes everything under /admin to api.
func Handler(api http.Handler) http.Handler {
	dist, err := fs.Sub(embedded, "dist")
	if err != nil {
		panic(err) // The directory name is a constant.
	}
	return handler(api, dist)
}

func handler(api http.Handler, dist fs.FS) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/admin" || strings.HasPrefix(r.URL.Path, "/admin/") {
			api.ServeHTTP(w, r)
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		serveFile(w, r, dist)
	})
}

func serveFile(w http.ResponseWriter, r *http.Request, dist fs.FS) {
	header := w.Header()
	header.Set("Content-Security-Policy", contentSecurityPolicy)
	header.Set("X-Content-Type-Options", "nosniff")
	// Some dashboard URLs carry one time tokens.
	header.Set("Referrer-Policy", "no-referrer")

	name := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
	asset := strings.HasPrefix(name, "assets/")
	var content []byte
	err := fs.ErrNotExist
	if name != "" && name != ".gitkeep" {
		content, err = fs.ReadFile(dist, name)
	}
	if err != nil {
		if asset {
			// A page of an older build asks for a file that is gone.
			http.NotFound(w, r)
			return
		}
		// Every other path is a page of the single page app.
		name = "index.html"
		if content, err = fs.ReadFile(dist, name); err != nil {
			http.Error(w, "The dashboard is not built. Run make build", http.StatusNotFound)
			return
		}
	}
	if asset {
		// Asset names carry a hash of their content.
		header.Set("Cache-Control", "public, max-age=31536000, immutable")
	} else {
		header.Set("Cache-Control", "no-cache")
	}
	http.ServeContent(w, r, name, time.Time{}, bytes.NewReader(content))
}
