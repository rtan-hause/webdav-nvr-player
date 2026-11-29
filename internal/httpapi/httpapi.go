// Package httpapi wires the HTTP routes: health, JSON API and the single-page UI.
package httpapi

import (
	"context"
	"io/fs"
	"net/http"
	"path"
	"strings"
	"time"

	"github.com/rtan-hause/webdav-nvr-player/internal/auth"
	"github.com/rtan-hause/webdav-nvr-player/internal/httpx"
)

// Options configures the HTTP handler.
type Options struct {
	Version string
	UI      fs.FS // built web UI (index.html + assets/); may be empty in dev builds
	// Source checks the connection to the recordings server. Nil means none is configured.
	Source func(ctx context.Context) SourceStatus
	// Index serves clips. Nil (no recordings server configured) makes those routes answer 503.
	Index *Index
	// Auth signs people in and guards the API. Nil serves everything without sign-in (tests).
	Auth *auth.Manager
}

// SourceStatus is the result of a live connection check against the recordings server.
type SourceStatus struct {
	Configured bool      `json:"configured"`
	URL        string    `json:"url,omitempty"` // never includes credentials
	Username   string    `json:"username,omitempty"`
	Profile    string    `json:"profile,omitempty"`
	TimeZone   string    `json:"time_zone,omitempty"`
	OK         bool      `json:"ok"`
	Error      string    `json:"error,omitempty"`
	Folders    []string  `json:"folders,omitempty"` // top-level folders under the root
	Files      int       `json:"files"`             // files directly in the root
	CheckedAt  time.Time `json:"checked_at"`
}

// New returns the root handler.
func New(opts Options) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = w.Write([]byte("ok\n"))
	})
	mux.HandleFunc("GET /api/version", func(w http.ResponseWriter, _ *http.Request) {
		httpx.JSON(w, http.StatusOK, map[string]string{"version": opts.Version})
	})
	mux.HandleFunc("GET /api/source", func(w http.ResponseWriter, r *http.Request) {
		if opts.Source == nil {
			httpx.JSON(w, http.StatusOK, SourceStatus{CheckedAt: time.Now().UTC()})
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
		defer cancel()
		httpx.JSON(w, http.StatusOK, opts.Source(ctx))
	})
	if opts.Index != nil {
		(&api{Index: *opts.Index}).routes(mux)
	}
	if opts.Auth != nil {
		opts.Auth.Routes(mux)
	}
	// Unknown API paths must not fall through to the SPA's index.html.
	mux.HandleFunc("/api/", func(w http.ResponseWriter, _ *http.Request) {
		if opts.Index == nil {
			httpx.Error(w, http.StatusServiceUnavailable, "no recordings server configured; set WEBDAV_URL")
			return
		}
		httpx.Error(w, http.StatusNotFound, "not found")
	})
	mux.Handle("/", spa(opts.UI))
	if opts.Auth != nil {
		return opts.Auth.Protect(mux)
	}
	return mux
}

// spa serves static files from ui and falls back to index.html for client-side routes.
func spa(ui fs.FS) http.Handler {
	files := http.FileServerFS(ui)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		name := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
		if name != "" && name != "index.html" {
			if st, err := fs.Stat(ui, name); err == nil && !st.IsDir() {
				if strings.HasPrefix(name, "assets/") {
					// Vite fingerprints asset names, so they never change.
					w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
				}
				if path.Ext(name) == ".webmanifest" {
					// Not in Go's built-in types, and the image has no /etc/mime.types.
					w.Header().Set("Content-Type", "application/manifest+json")
				}
				files.ServeHTTP(w, r)
				return
			}
		}
		index, err := fs.ReadFile(ui, "index.html")
		if err != nil {
			http.Error(w, "The web UI isn't built into this binary. Run `make web` and rebuild.", http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		_, _ = w.Write(index)
	})
}
