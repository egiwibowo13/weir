package web

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

var api = http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusTeapot)
})

func get(h http.Handler, method, target string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(method, target, nil))
	return rec
}

func TestHandler(t *testing.T) {
	h := handler(api, fstest.MapFS{
		"index.html":    {Data: []byte("<!doctype html><title>Weir</title>")},
		"assets/app.js": {Data: []byte("console.log(1)")},
		"favicon.svg":   {Data: []byte("<svg/>")},
		".gitkeep":      {Data: []byte("keep")},
	})

	tests := []struct {
		method, path string
		status       int
		body         string
		cache        string
	}{
		{"GET", "/admin/v1/auth/me", http.StatusTeapot, "", ""},
		{"POST", "/admin/v1/auth/login", http.StatusTeapot, "", ""},
		{"GET", "/admin/v1/nothing", http.StatusTeapot, "", ""},
		{"GET", "/admin", http.StatusTeapot, "", ""},
		{"GET", "/", http.StatusOK, "<title>Weir</title>", "no-cache"},
		{"GET", "/applications", http.StatusOK, "<title>Weir</title>", "no-cache"},
		{"GET", "/settings/admins", http.StatusOK, "<title>Weir</title>", "no-cache"},
		{"GET", "/../../etc/passwd", http.StatusOK, "<title>Weir</title>", "no-cache"},
		{"GET", "/.gitkeep", http.StatusOK, "<title>Weir</title>", "no-cache"},
		{"GET", "/assets", http.StatusOK, "<title>Weir</title>", "no-cache"},
		{"GET", "/favicon.svg", http.StatusOK, "<svg/>", "no-cache"},
		{"HEAD", "/", http.StatusOK, "", "no-cache"},
		{"GET", "/assets/app.js", http.StatusOK, "console.log(1)", "public, max-age=31536000, immutable"},
		{"GET", "/assets/old.js", http.StatusNotFound, "", ""},
		{"POST", "/applications", http.StatusMethodNotAllowed, "", ""},
	}
	for _, tt := range tests {
		rec := get(h, tt.method, tt.path)
		if rec.Code != tt.status {
			t.Errorf("%s %s: status %d, want %d", tt.method, tt.path, rec.Code, tt.status)
		}
		if !strings.Contains(rec.Body.String(), tt.body) {
			t.Errorf("%s %s: body %q", tt.method, tt.path, rec.Body.String())
		}
		if got := rec.Header().Get("Cache-Control"); got != tt.cache {
			t.Errorf("%s %s: Cache-Control %q, want %q", tt.method, tt.path, got, tt.cache)
		}
	}

	page := get(h, "GET", "/")
	if got := page.Header().Get("Content-Type"); !strings.HasPrefix(got, "text/html") {
		t.Errorf("Content-Type %q", got)
	}
	if got := page.Header().Get("Content-Security-Policy"); !strings.Contains(got, "default-src 'self'") {
		t.Errorf("Content-Security-Policy %q", got)
	}
}

// The binary must start and answer the API even without a built dashboard.
func TestHandlerWithoutBuild(t *testing.T) {
	h := handler(api, fstest.MapFS{})
	if rec := get(h, "GET", "/"); rec.Code != http.StatusNotFound || !strings.Contains(rec.Body.String(), "make build") {
		t.Errorf("status %d, body %q", rec.Code, rec.Body.String())
	}
	if rec := get(Handler(api), "GET", "/admin/v1/auth/me"); rec.Code != http.StatusTeapot {
		t.Errorf("status %d", rec.Code)
	}
}
