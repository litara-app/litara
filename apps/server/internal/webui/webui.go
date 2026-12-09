// Package webui serves the built web application and, under /reader/ on the
// same origin, the reader document and its pinned engines (ADR-0131, which
// supersedes ADR-0071; ADR-0067's other controls stay). API, health and media
// paths never fall through to HTML.
package webui

import (
	"io/fs"
	"net/http"
	"path"
	"strings"
)

// Options configures the application handler.
type Options struct {
	// ReaderEnabled reports whether the web reader may be served now (ADR-0131 off switch). Nil means always on.
	ReaderEnabled func(*http.Request) bool
}

// appCSP applies to application pages. Only same-origin reader documents may be framed; the pages themselves are never
// framed.
const appCSP = "default-src 'none'; script-src 'self'; style-src 'self' 'unsafe-inline'; " +
	"img-src 'self' data: blob:; font-src 'self'; connect-src 'self'; media-src 'self'; " +
	"frame-src 'self'; worker-src 'none'; object-src 'none'; base-uri 'none'; " +
	"form-action 'self'; frame-ancestors 'none'"

// readerCSP applies to the reader document and is inherited by blob section
// frames. It forbids inline/eval script and every network origin; book bytes
// arrive only through the parent's MessageChannel as blob/data URLs. The
// sandbox directive keeps the document sandboxed even if navigated directly,
// and only the application itself may frame it.
const readerCSP = "sandbox allow-scripts allow-same-origin; " +
	"default-src 'none'; script-src 'self'; " +
	"style-src 'self' 'unsafe-inline' blob:; img-src blob: data:; font-src blob: data:; " +
	"media-src blob: data:; frame-src blob: data:; worker-src 'self' blob:; " +
	"connect-src blob:; object-src 'none'; base-uri 'none'; form-action 'none'; " +
	"frame-ancestors 'self'"

// SPA navigation prefixes that may fall back to index.html.
var spaPrefixes = []string{"/library", "/titles", "/editions", "/read", "/listen", "/shelves", "/settings", "/admin", "/tools", "/login", "/setup", "/pending", "/stats", "/annotations", "/authors", "/series", "/coming", "/paper-imports", "/podcasts",
	// The AI agent consent page (ADR-0149); the OAuth endpoints beside it are registered by method and take precedence.
	"/oauth"}

// App serves the built application (root is the dist directory), including
// the reader directory under /reader/ with the reader policy.
func App(root fs.FS, opts Options) http.Handler {
	files := http.FileServerFS(root)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !readOnly(w, r) {
			return
		}
		p := path.Clean("/" + r.URL.Path)
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")

		switch {
		case p == "/" || isSPA(p):
			h.Set("Content-Security-Policy", appCSP)
			h.Set("X-Frame-Options", "DENY")
			h.Set("Cache-Control", "no-cache")
			http.ServeFileFS(w, r, root, "index.html")
		case strings.HasPrefix(p, "/reader/"):
			// Every reader response carries the reader policy, including the 404s.
			h.Set("Content-Security-Policy", readerCSP)
			h.Set("Cache-Control", "no-cache")
			if opts.ReaderEnabled != nil && !opts.ReaderEnabled(r) {
				http.NotFound(w, r)
				return
			}
			serveExisting(files, root, w, r, p)
		case strings.HasPrefix(p, "/api/"):
			http.NotFound(w, r)
		default:
			if strings.HasPrefix(p, "/assets/") {
				h.Set("Cache-Control", "public, max-age=31536000, immutable")
			}
			serveExisting(files, root, w, r, p)
		}
	})
}

func readOnly(w http.ResponseWriter, r *http.Request) bool {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return false
	}
	return true
}

func isSPA(p string) bool {
	for _, pre := range spaPrefixes {
		if p == pre || strings.HasPrefix(p, pre+"/") {
			return true
		}
	}
	return false
}

// serveExisting returns 404 (never HTML) unless the exact file exists.
func serveExisting(files http.Handler, root fs.FS, w http.ResponseWriter, r *http.Request, p string) {
	st, err := fs.Stat(root, strings.TrimPrefix(p, "/"))
	if err != nil || st.IsDir() {
		http.NotFound(w, r)
		return
	}
	files.ServeHTTP(w, r)
}
