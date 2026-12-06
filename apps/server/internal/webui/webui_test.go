package webui

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

func appFS() fstest.MapFS {
	return fstest.MapFS{
		"index.html":               {Data: []byte("<html>app</html>")},
		"assets/a.js":              {Data: []byte("x")},
		"reader/frame.html":        {Data: []byte("<html>frame</html>")},
		"reader/vendor/mod.mjs":    {Data: []byte("export {}")},
		"reader/vendor/index.html": {Data: []byte("<html>nope</html>")},
	}
}

func get(h http.Handler, method, p string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(method, p, nil))
	return w
}

func TestAppFallbackRestricted(t *testing.T) {
	h := App(appFS(), Options{})
	for _, p := range []string{"/", "/library", "/titles/abc", "/read/x/y", "/stats", "/annotations", "/authors/Ada%20Author", "/series", "/settings/devices", "/tools/scans", "/pending", "/podcasts", "/podcasts/abc"} {
		w := get(h, "GET", p)
		if w.Code != 200 || !strings.Contains(w.Body.String(), "app") {
			t.Fatalf("%s: %d", p, w.Code)
		}
		csp := w.Header().Get("Content-Security-Policy")
		if !strings.Contains(csp, "frame-src 'self';") || !strings.Contains(csp, "frame-ancestors 'none'") {
			t.Fatalf("%s CSP: %s", p, csp)
		}
		if w.Header().Get("X-Frame-Options") != "DENY" {
			t.Fatalf("%s: application pages must never be framed", p)
		}
	}
	for _, p := range []string{"/api/v1/nope", "/healthz", "/readyz", "/assets/missing.js", "/random", "/media/x", "/app-config.json", "/reader/", "/reader/missing.js", "/reader/vendor/"} {
		w := get(h, "GET", p)
		if w.Code != 404 || strings.Contains(w.Body.String(), "app") {
			t.Fatalf("%s: %d %q", p, w.Code, w.Body.String())
		}
	}
	if w := get(h, "POST", "/library"); w.Code != 405 {
		t.Fatalf("post: %d", w.Code)
	}
}

func TestReaderServedFromAppOrigin(t *testing.T) {
	h := App(appFS(), Options{})
	w := get(h, "GET", "/reader/frame.html")
	if w.Code != 200 || !strings.Contains(w.Body.String(), "frame") {
		t.Fatalf("frame: %d", w.Code)
	}
	csp := w.Header().Get("Content-Security-Policy")
	for _, want := range []string{"sandbox allow-scripts allow-same-origin", "default-src 'none'", "frame-ancestors 'self'", "connect-src blob:", "script-src 'self';"} {
		if !strings.Contains(csp, want) {
			t.Fatalf("reader CSP missing %q: %s", want, csp)
		}
	}
	for _, bad := range []string{"unsafe-eval", "script-src 'self' 'unsafe-inline'", "https:", "*", "http:"} {
		if strings.Contains(csp, bad) {
			t.Fatalf("reader CSP contains %q: %s", bad, csp)
		}
	}
	if w.Header().Get("X-Content-Type-Options") != "nosniff" || w.Header().Get("X-Frame-Options") != "" {
		t.Fatalf("reader headers: %v", w.Header())
	}
	if w.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Fatal("the reader must not enable CORS")
	}
	if get(h, "GET", "/reader/vendor/mod.mjs").Code != 200 {
		t.Fatal("module")
	}
	for _, p := range []string{"/reader/missing.js", "/reader/../index.html/x", "/reader/vendor/"} {
		w := get(h, "GET", p)
		if w.Code != 404 || strings.Contains(w.Body.String(), "app") {
			t.Fatalf("%s: %d", p, w.Code)
		}
	}
	if w := get(h, "GET", "/reader/missing.js"); !strings.Contains(w.Header().Get("Content-Security-Policy"), "sandbox") {
		t.Fatal("a reader 404 must carry the reader policy")
	}
	if get(h, "HEAD", "/reader/frame.html").Body.Len() != 0 {
		t.Fatal("HEAD body")
	}
	if get(h, "POST", "/reader/frame.html").Code != 405 {
		t.Fatal("post")
	}
}

func TestReaderOffSwitch(t *testing.T) {
	on := false
	h := App(appFS(), Options{ReaderEnabled: func(*http.Request) bool { return on }})
	for _, p := range []string{"/reader/frame.html", "/reader/vendor/mod.mjs"} {
		if w := get(h, "GET", p); w.Code != 404 || strings.Contains(w.Body.String(), "frame") {
			t.Fatalf("%s with the reader off: %d", p, w.Code)
		}
	}
	if w := get(h, "GET", "/read/x/y"); w.Code != 200 {
		t.Fatalf("the read page itself still loads (it explains that the reader is off): %d", w.Code)
	}
	on = true
	if w := get(h, "GET", "/reader/frame.html"); w.Code != 200 {
		t.Fatalf("frame with the reader on: %d", w.Code)
	}
}
