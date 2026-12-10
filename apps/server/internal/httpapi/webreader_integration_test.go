package httpapi_test

import (
	"archive/zip"
	"bytes"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/deranjer/ebooker/apps/server/internal/apitest"
	"github.com/deranjer/ebooker/apps/server/internal/seed"
	"github.com/deranjer/ebooker/apps/server/internal/wire"
)

type webReaderEnv struct {
	e                   *apitest.Env
	admin, userA, userB string
	byFormat            map[string]wire.Edition
	epubBytes           []byte
	root                string
}

func newWebReaderEnv(t *testing.T, opts apitest.Options) *webReaderEnv {
	t.Helper()
	opts.WebRoot = fstest.MapFS{
		"index.html":        {Data: []byte("<html>app</html>")},
		"reader/frame.html": {Data: []byte("<html>frame</html>")},
	}
	e := apitest.New(t, opts)
	root, _ := filepath.Abs(filepath.Join(e.Cfg.MediaRoot, "ebooks"))
	_ = os.MkdirAll(root, 0o755)
	w := &webReaderEnv{e: e, root: root, admin: e.Login(seed.AdminName, "cli").AccessToken, userB: e.Login(seed.UserBName, "tablet").AccessToken}
	d := setupLibrary(t, e, w.admin, root)
	if r := e.Do("PUT", "/admin/users/"+e.Fix.UserAID.String()+"/libraries/"+d.Library.ID, w.admin, nil); r.StatusCode != http.StatusNoContent {
		t.Fatalf("grant: %d %s", r.StatusCode, r.Body)
	}
	w.userA = e.Login(seed.UserAName, "phone").AccessToken
	w.epubBytes = writeZip(t, filepath.Join(root, "Saga", "scripted.epub"), map[string]string{
		"mimetype":               "application/epub+zip",
		"META-INF/container.xml": `<container xmlns="urn:oasis:names:tc:opendocument:xmlns:container"><rootfiles><rootfile full-path="OPS/package.opf" media-type="application/oebps-package+xml"/></rootfiles></container>`,
		"OPS/package.opf": `<package xmlns="http://www.idpf.org/2007/opf" xmlns:dc="http://purl.org/dc/elements/1.1/"><metadata><dc:title>Scripted</dc:title><dc:creator>Ada Author</dc:creator></metadata>` +
			`<manifest><item id="c" href="chapter.xhtml" media-type="application/xhtml+xml" properties="scripted"/></manifest><spine><itemref idref="c"/></spine></package>`,
		"OPS/chapter.xhtml": `<html xmlns="http://www.w3.org/1999/xhtml"><head><script>fetch('/api/v1/me')</script></head><body onload="x()"><p>Text</p></body></html>`,
	})
	writeZip(t, filepath.Join(root, "Comics", "issue.cbz"), map[string]string{"ComicInfo.xml": "<ComicInfo/>", "1.png": pngPage(10, 10)})
	_ = os.WriteFile(filepath.Join(root, "plain.pdf"), []byte("%PDF-1.4 minimal"), 0o644)
	scanTwice(t, e, w.admin, d.Library.ID)
	var eds wire.Editions
	e.Do("GET", "/editions?libraryId="+d.Library.ID, w.userA, nil).JSON(t, &eds)
	w.byFormat = map[string]wire.Edition{}
	for _, ed := range eds.Items {
		w.byFormat[ed.File.Format] = ed
	}
	if len(w.byFormat) != 3 {
		t.Fatalf("editions: %+v", eds)
	}
	return w
}

func readerCopyPath(ed wire.Edition) string {
	return "/files/" + ed.File.ID + "/versions/" + ed.File.ContentVersion + "/reader-copy"
}

func (w *webReaderEnv) page(t *testing.T, p string) *http.Response {
	t.Helper()
	r, err := http.Get(w.e.Server.URL + p)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = io.Copy(io.Discard, r.Body)
	r.Body.Close()
	return r
}

func TestReaderCopyServesAnInertBookAndKeepsTheOriginal(t *testing.T) {
	w := newWebReaderEnv(t, apitest.Options{})
	e, ep := w.e, w.byFormat["epub"]

	r := e.Do("GET", readerCopyPath(ep), w.userA, nil)
	if r.StatusCode != http.StatusOK {
		t.Fatalf("reader copy: %d %s", r.StatusCode, r.Body)
	}
	for k, want := range map[string]string{"Content-Type": "application/octet-stream", "Content-Disposition": "attachment",
		"X-Content-Type-Options": "nosniff", "Content-Security-Policy": "sandbox; default-src 'none'", "Accept-Ranges": "bytes"} {
		if got := r.Header.Get(k); got != want {
			t.Fatalf("%s: %q, want %q", k, got, want)
		}
	}
	zr, err := zip.NewReader(bytes.NewReader(r.Body), int64(len(r.Body)))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range zr.File {
		if f.Name != "OPS/chapter.xhtml" {
			continue
		}
		rc, _ := f.Open()
		ch, _ := io.ReadAll(rc)
		rc.Close()
		if strings.Contains(string(ch), "fetch(") || strings.Contains(string(ch), "onload") || !strings.Contains(string(ch), `type="text/x-litara-inert"`) {
			t.Fatalf("chapter: %s", ch)
		}
	}
	// Ranges work, and the copy keeps its own validator.
	part := e.Do("GET", readerCopyPath(ep), w.userA, nil, "Range", "bytes=0-9")
	if part.StatusCode != http.StatusPartialContent || len(part.Body) != 10 || !bytes.Equal(part.Body, r.Body[:10]) || part.Header.Get("ETag") == "" {
		t.Fatalf("range: %d %d", part.StatusCode, len(part.Body))
	}

	// The original is untouched, still served whole, and only ever as a download.
	orig := e.Do("GET", api(*ep.File.ContentPath), w.userA, nil)
	if orig.StatusCode != http.StatusOK || !bytes.Equal(orig.Body, w.epubBytes) {
		t.Fatalf("original: %d", orig.StatusCode)
	}
	if disk, _ := os.ReadFile(filepath.Join(w.root, "Saga", "scripted.epub")); !bytes.Equal(disk, w.epubBytes) {
		t.Fatal("the original file changed on disk")
	}
	if !strings.HasPrefix(orig.Header.Get("Content-Disposition"), "attachment") || orig.Header.Get("Content-Security-Policy") != "sandbox; default-src 'none'" ||
		orig.Header.Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("original headers: %v", orig.Header)
	}

	// Same access rules as the original; PDF and comics have no reader copy.
	if x := e.Do("GET", readerCopyPath(ep), w.userB, nil); x.StatusCode != http.StatusForbidden {
		t.Fatalf("ungranted user: %d", x.StatusCode)
	}
	if x := e.Do("GET", readerCopyPath(w.byFormat["pdf"]), w.userA, nil); x.StatusCode != http.StatusNotFound || x.Code() != "no_reader_copy" {
		t.Fatalf("pdf: %d %s", x.StatusCode, x.Body)
	}
	if x := e.Do("HEAD", readerCopyPath(ep), w.userA, nil); x.StatusCode != http.StatusOK || len(x.Body) != 0 {
		t.Fatalf("head: %d", x.StatusCode)
	}
}

// Every response that carries book-derived bytes on the application origin is inert there (ADR-0131).
func TestBookDerivedResponsesCannotRunAsDocuments(t *testing.T) {
	w := newWebReaderEnv(t, apitest.Options{})
	e, cbz := w.e, w.byFormat["cbz"]
	pages := "/files/" + cbz.File.ID + "/versions/" + cbz.File.ContentVersion + "/pages"
	if x := e.Do("POST", pages, w.userA, extraction(cbz.File.ContentVersion)); x.StatusCode != http.StatusAccepted {
		t.Fatalf("prepare: %d %s", x.StatusCode, x.Body)
	}
	e.RunQueued()
	for _, p := range []string{api(*w.byFormat["epub"].File.ContentPath), api(*w.byFormat["pdf"].File.ContentPath), api(*cbz.File.ContentPath),
		readerCopyPath(w.byFormat["epub"]), pages + "/0", pages, "/me"} {
		r := e.Do("GET", p, w.userA, nil)
		if r.StatusCode != http.StatusOK {
			t.Fatalf("%s: %d %s", p, r.StatusCode, r.Body)
		}
		if r.Header.Get("X-Content-Type-Options") != "nosniff" || r.Header.Get("Content-Security-Policy") != "sandbox; default-src 'none'" {
			t.Fatalf("%s headers: %v", p, r.Header)
		}
		ct := r.Header.Get("Content-Type")
		if strings.Contains(ct, "html") || strings.Contains(ct, "xml") || strings.Contains(ct, "javascript") {
			t.Fatalf("%s: active content type %q", p, ct)
		}
	}
	if ct := e.Do("GET", pages+"/0", w.userA, nil).Header.Get("Content-Type"); !strings.HasPrefix(ct, "image/") || strings.Contains(ct, "svg") {
		t.Fatalf("a comic page is not a raster image: %q", ct)
	}
}

func TestWebReaderSwitch(t *testing.T) {
	w := newWebReaderEnv(t, apitest.Options{})
	e, ep := w.e, w.byFormat["epub"]
	state := func(tok string) wire.WebReader {
		var s wire.WebReader
		r := e.Do("GET", "/web-reader", tok, nil)
		if r.StatusCode != http.StatusOK {
			t.Fatalf("state: %d %s", r.StatusCode, r.Body)
		}
		r.JSON(t, &s)
		return s
	}
	if !state(w.userA).Enabled || w.page(t, "/reader/frame.html").StatusCode != http.StatusOK {
		t.Fatal("new installs start with the reader on")
	}
	var set wire.WebReaderSettings
	e.Do("GET", "/admin/web-reader-settings", w.admin, nil).JSON(t, &set)
	if !set.Enabled || set.LockedByServer || !set.Effective {
		t.Fatalf("settings: %+v", set)
	}
	if r := e.Do("PUT", "/admin/web-reader-settings", w.userA, map[string]any{"enabled": false}); r.StatusCode != http.StatusForbidden {
		t.Fatalf("non-admin change: %d", r.StatusCode)
	}
	if r := e.Do("GET", "/admin/web-reader-settings", w.userA, nil); r.StatusCode != http.StatusForbidden {
		t.Fatalf("non-admin read: %d", r.StatusCode)
	}
	r := e.Do("PUT", "/admin/web-reader-settings", w.admin, map[string]any{"enabled": false})
	r.JSON(t, &set)
	if r.StatusCode != http.StatusOK || set.Enabled || set.Effective {
		t.Fatalf("turn off: %d %+v", r.StatusCode, set)
	}
	// Off: no reader document, no reader copies; downloads and comics still work.
	if state(w.userA).Enabled {
		t.Fatal("users still see the reader on")
	}
	if x := e.Do("GET", readerCopyPath(ep), w.userA, nil); x.StatusCode != http.StatusNotFound || x.Code() != "web_reader_off" {
		t.Fatalf("reader copy while off: %d %s", x.StatusCode, x.Body)
	}
	if p := w.page(t, "/reader/frame.html"); p.StatusCode != http.StatusNotFound {
		t.Fatalf("reader document while off: %d", p.StatusCode)
	}
	if x := e.Do("GET", api(*ep.File.ContentPath), w.userA, nil); x.StatusCode != http.StatusOK {
		t.Fatalf("download while off: %d", x.StatusCode)
	}
	cbz := w.byFormat["cbz"]
	if x := e.Do("POST", "/files/"+cbz.File.ID+"/versions/"+cbz.File.ContentVersion+"/pages", w.userA, extraction(cbz.File.ContentVersion)); x.StatusCode != http.StatusAccepted {
		t.Fatalf("comics while off: %d %s", x.StatusCode, x.Body)
	}
	e.Do("PUT", "/admin/web-reader-settings", w.admin, map[string]any{"enabled": true})
	if !state(w.userA).Enabled || e.Do("GET", readerCopyPath(ep), w.userA, nil).StatusCode != http.StatusOK || w.page(t, "/reader/frame.html").StatusCode != http.StatusOK {
		t.Fatal("turning the reader back on")
	}
}

func TestOperatorCeilingCannotBeLiftedByAnAdministrator(t *testing.T) {
	w := newWebReaderEnv(t, apitest.Options{WebReaderLockedOff: true})
	e := w.e
	var set wire.WebReaderSettings
	r := e.Do("PUT", "/admin/web-reader-settings", w.admin, map[string]any{"enabled": true})
	r.JSON(t, &set)
	if r.StatusCode != http.StatusOK || !set.LockedByServer || set.Effective || !set.Enabled {
		t.Fatalf("locked: %d %+v", r.StatusCode, set)
	}
	var s wire.WebReader
	e.Do("GET", "/web-reader", w.userA, nil).JSON(t, &s)
	if s.Enabled {
		t.Fatal("the operator ceiling was lifted")
	}
	if x := e.Do("GET", readerCopyPath(w.byFormat["epub"]), w.userA, nil); x.StatusCode != http.StatusNotFound || x.Code() != "web_reader_off" {
		t.Fatalf("reader copy: %d", x.StatusCode)
	}
	if p := w.page(t, "/reader/frame.html"); p.StatusCode != http.StatusNotFound {
		t.Fatalf("reader document: %d", p.StatusCode)
	}
}

// TestReaderCopySaysWhyTheOriginalCannotBeOpened: a book rewritten on disk since its scan used to answer a bare
// "temporarily unavailable"; the answer now names the cause (it names no path).
func TestReaderCopySaysWhyTheOriginalCannotBeOpened(t *testing.T) {
	w := newWebReaderEnv(t, apitest.Options{})
	e, ep := w.e, w.byFormat["epub"]
	p := filepath.Join(w.root, "Saga", "scripted.epub")
	if err := os.WriteFile(p, append(append([]byte{}, w.epubBytes...), 0), 0o644); err != nil {
		t.Fatal(err)
	}
	r := e.Do("GET", readerCopyPath(ep), w.userA, nil)
	if r.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("reader copy of a changed file: %d %s", r.StatusCode, r.Body)
	}
	body := string(r.Body)
	if !strings.Contains(body, "changed on disk since the last scan") || strings.Contains(body, w.root) {
		t.Fatalf("answer must name the cause and no path: %s", body)
	}
}
