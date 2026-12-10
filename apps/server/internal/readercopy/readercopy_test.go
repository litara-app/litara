package readercopy

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/uuid"
	"golang.org/x/net/html"
)

// hostileXHTML has scripts in the head, the body, between siblings and inside SVG, handler attributes, script URLs,
// frames and a refresh. Every element carries an id so positions can be compared.
const hostileXHTML = `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE html>
<html xmlns="http://www.w3.org/1999/xhtml" xmlns:epub="http://www.idpf.org/2007/ops" xmlns:xlink="http://www.w3.org/1999/xlink">
<head id="h">
<title id="t">Hostile</title>
<meta id="m" http-equiv="refresh" content="0;url=javascript:alert(1)"/>
<base id="b" href="https://evil.example/"/>
<script id="s1" type="text/javascript">window.__pwned = 1;</script>
<script id="s2" src="evil.js"/>
</head>
<body id="body" onload="window.__pwned = 2">
<p id="p1">Before &amp; after <a id="a1" href="javascript:window.__pwned=3">link</a> and <a id="a2" href="chapter2.xhtml#x">a good one</a>.</p>
<script id="s3"><![CDATA[ window.__pwned = 4; if (1 < 2) {} ]]></script>
<p id="p2" onclick="window.__pwned = 5" style="color: red">Second <img id="i1" src="x.png" onerror="window.__pwned=6" alt="x"/></p>
<iframe id="f1" src="data:text/html,&lt;script&gt;parent.__pwned=7&lt;/script&gt;"></iframe>
<iframe id="f2" srcdoc="&lt;script&gt;parent.__pwned=8&lt;/script&gt;"/>
<object id="o1" data="evil.html" type="text/html"/>
<embed id="e1" src="evil.svg"/>
<form id="fo" action="https://evil.example/"><button id="bt" formaction="javascript:x()">Go</button></form>
<svg id="svg" xmlns="http://www.w3.org/2000/svg" width="10" height="10">
<script id="s4" type="application/ecmascript">window.__pwned = 9</script>
<a id="sa" xlink:href="javascript:window.__pwned=10"><rect id="r" width="5" height="5" onmouseover="x()"/></a>
<animate id="an" attributeName="href" to="javascript:alert(1)" values="javascript:a();javascript:b()"/>
<image id="im" xlink:href="cover.png" width="1" height="1"/>
</svg>
<p id="p3">Ünïcödé text — kept.</p>
</body>
</html>
`

const hostileHTML = `<!DOCTYPE html>
<html><head><title>H</title><script>window.__pwned=11</script></head>
<body><p id="p1" onclick="x()">One<script>window.__pwned=12</script></p><p id="p2"><a href=" java&#x09;script:alert(1)">x</a></p>
<svg><script>window.__pwned=13</script></svg></body></html>`

const hostileFB2 = `<?xml version="1.0" encoding="windows-1251"?>
<FictionBook xmlns="http://www.gribuser.ru/xml/fictionbook/2.0" xmlns:l="http://www.w3.org/1999/xlink">
<body><section><p>` + "\xcf\xf0\xe8\xe2\xe5\xf2" + ` <a l:href="javascript:alert(1)">x</a></p><script>alert(2)</script><image l:href="#c.jpg"/></section></body>
<binary id="c.jpg" content-type="text/html">PHNjcmlwdD4=</binary>
<binary id="d.png" content-type="image/png">AAAA</binary>
</FictionBook>`

func epubBytes(t *testing.T, files map[string]string, order []string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, name := range order {
		method := zip.Deflate
		if name == "mimetype" {
			method = zip.Store
		}
		w, err := zw.CreateHeader(&zip.FileHeader{Name: name, Method: method})
		if err != nil {
			t.Fatal(err)
		}
		_, _ = w.Write([]byte(files[name]))
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func fixtureEPUB(t *testing.T) []byte {
	files := map[string]string{
		"mimetype":               "application/epub+zip",
		"META-INF/container.xml": `<?xml version="1.0"?><container xmlns="urn:oasis:names:tc:opendocument:xmlns:container" version="1.0"><rootfiles><rootfile full-path="OEBPS/content.opf" media-type="application/oebps-package+xml"/></rootfiles></container>`,
		"OEBPS/content.opf": `<?xml version="1.0"?><package xmlns="http://www.idpf.org/2007/opf" version="3.0"><manifest>
<item id="c1" href="chapter%201.xhtml" media-type="application/xhtml+xml" properties="scripted svg"/>
<item id="c2" href="old.html" media-type="text/html"/>
<item id="css" href="style.css" media-type="text/css"/>
<item id="img" href="pic.svg" media-type="image/svg+xml"/>
</manifest><spine><itemref idref="c1"/><itemref idref="c2"/></spine></package>`,
		"OEBPS/chapter 1.xhtml": hostileXHTML,
		"OEBPS/old.html":        hostileHTML,
		"OEBPS/style.css":       "p { color: blue }",
		"OEBPS/pic.svg":         `<svg xmlns="http://www.w3.org/2000/svg" onload="alert(1)"><script>alert(2)</script></svg>`,
		"OEBPS/stray.xhtml":     `<html xmlns="http://www.w3.org/1999/xhtml"><body onload="x()"/></html>`,
	}
	return epubBytes(t, files, []string{"mimetype", "META-INF/container.xml", "OEBPS/content.opf", "OEBPS/chapter 1.xhtml", "OEBPS/old.html", "OEBPS/style.css", "OEBPS/pic.svg", "OEBPS/stray.xhtml"})
}

func readZip(t *testing.T, b []byte) (map[string][]byte, []*zip.File) {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		t.Fatal(err)
	}
	out := map[string][]byte{}
	for _, f := range zr.File {
		r, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		out[f.Name], _ = io.ReadAll(r)
		r.Close()
	}
	return out, zr.File
}

// xmlPositions gives every element's CFI-style path (/4/2/6 counts element children in steps of two, as EPUB CFIs
// do) together with its local name and id.
func xmlPositions(t *testing.T, b []byte) []string {
	t.Helper()
	d := newXMLDecoder(b)
	var out []string
	stack := []int{0} // element children seen so far at each depth
	path := []string{""}
	for {
		tok, err := d.RawToken()
		if err == io.EOF {
			return out
		}
		if err != nil {
			t.Fatal(err)
		}
		switch e := tok.(type) {
		case xml.StartElement:
			stack[len(stack)-1]++
			p := fmt.Sprintf("%s/%d", path[len(path)-1], 2*stack[len(stack)-1])
			id := ""
			for _, a := range e.Attr {
				if a.Name.Local == "id" {
					id = a.Value
				}
			}
			out = append(out, p+" "+strings.ToLower(e.Name.Local)+"#"+id)
			stack = append(stack, 0)
			path = append(path, p)
		case xml.EndElement:
			stack = stack[:len(stack)-1]
			path = path[:len(path)-1]
		}
	}
}

func htmlPositions(t *testing.T, b []byte) []string {
	t.Helper()
	doc, err := html.Parse(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	var walk func(n *html.Node, p string)
	walk = func(n *html.Node, p string) {
		i := 0
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			if c.Type != html.ElementNode {
				continue
			}
			i++
			cp := fmt.Sprintf("%s/%d", p, 2*i)
			id := ""
			for _, a := range c.Attr {
				if a.Key == "id" {
					id = a.Val
				}
			}
			out = append(out, cp+" "+c.Data+"#"+id)
			walk(c, cp)
		}
	}
	walk(doc, "")
	return out
}

func assertInert(t *testing.T, name string, b []byte) {
	t.Helper()
	s := string(b)
	for _, bad := range []string{"__pwned", "onload", "onclick", "onerror", "onmouseover", "javascript:", "srcdoc", "evil", "formaction", "text/javascript", "application/ecmascript", `url=`} {
		if strings.Contains(s, bad) {
			t.Errorf("%s still contains %q:\n%s", name, bad, s)
		}
	}
	if err := checkHTML(b); err != nil {
		t.Errorf("%s as HTML: %v", name, err)
	}
	if parsesAsXML(b) {
		if err := checkXML(b); err != nil {
			t.Errorf("%s as XML: %v", name, err)
		}
	}
}

func TestEPUBReaderCopyIsInertAndKeepsEveryPosition(t *testing.T) {
	orig := fixtureEPUB(t)
	sum := sha256.Sum256(orig)
	before := append([]byte(nil), orig...)
	var out bytes.Buffer
	if err := Make(EPUB, bytes.NewReader(orig), int64(len(orig)), &out, DefaultLimits); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(orig, before) || sha256.Sum256(orig) != sum {
		t.Fatal("the original's bytes changed")
	}
	origFiles, _ := readZip(t, orig)
	copyFiles, entries := readZip(t, out.Bytes())

	// mimetype stays first and stored; everything that is not a document is byte-identical.
	if entries[0].Name != "mimetype" || entries[0].Method != zip.Store || string(copyFiles["mimetype"]) != "application/epub+zip" {
		t.Fatalf("mimetype entry: %s %d", entries[0].Name, entries[0].Method)
	}
	if len(entries) != len(origFiles) {
		t.Fatalf("entries: %d vs %d", len(entries), len(origFiles))
	}
	for _, name := range []string{"META-INF/container.xml", "OEBPS/content.opf", "OEBPS/style.css"} {
		if !bytes.Equal(origFiles[name], copyFiles[name]) {
			t.Fatalf("%s changed", name)
		}
	}

	ch := copyFiles["OEBPS/chapter 1.xhtml"]
	assertInert(t, "chapter 1", ch)
	// The XHTML chapter is rewritten in place: same elements at the same CFI paths, in XML and as HTML.
	if a, b := xmlPositions(t, []byte(hostileXHTML)), xmlPositions(t, ch); strings.Join(a, "\n") != strings.Join(b, "\n") {
		t.Fatalf("element positions moved:\n%s\n---\n%s", strings.Join(a, "\n"), strings.Join(b, "\n"))
	}
	for _, want := range []string{"Ünïcödé text — kept.", `<a id="a2" href="chapter2.xhtml#x">`, `<image id="im" xlink:href="cover.png" width="1" height="1"/>`,
		`<script id="s3" type="text/x-litara-inert"></script>`, `<script id="s2" type="text/x-litara-inert"/>`, "Before &amp; after", `style="color: red"`} {
		if !strings.Contains(string(ch), want) {
			t.Errorf("chapter is missing %q:\n%s", want, ch)
		}
	}
	// Untouched lines are byte-for-byte the original.
	if !strings.Contains(string(ch), "<title id=\"t\">Hostile</title>") || !strings.HasPrefix(string(ch), `<?xml version="1.0" encoding="UTF-8"?>`) {
		t.Errorf("unchanged markup was rewritten")
	}

	old := copyFiles["OEBPS/old.html"]
	assertInert(t, "old.html", old)
	if a, b := htmlPositions(t, []byte(hostileHTML)), htmlPositions(t, old); strings.Join(a, "\n") != strings.Join(b, "\n") {
		t.Fatalf("HTML element positions moved:\n%s\n---\n%s", strings.Join(a, "\n"), strings.Join(b, "\n"))
	}
	assertInert(t, "pic.svg", copyFiles["OEBPS/pic.svg"])
	assertInert(t, "stray.xhtml", copyFiles["OEBPS/stray.xhtml"])

	// Making the copy again gives the same bytes.
	var again bytes.Buffer
	if err := Make(EPUB, bytes.NewReader(orig), int64(len(orig)), &again, DefaultLimits); err != nil || !bytes.Equal(again.Bytes(), out.Bytes()) {
		t.Fatalf("not deterministic: %v", err)
	}
}

func TestFB2ReaderCopy(t *testing.T) {
	var out bytes.Buffer
	if err := Make(FB2, bytes.NewReader([]byte(hostileFB2)), int64(len(hostileFB2)), &out, DefaultLimits); err != nil {
		t.Fatal(err)
	}
	s := out.String()
	for _, bad := range []string{"javascript:", `content-type="text/html"`} {
		if strings.Contains(s, bad) {
			t.Fatalf("still contains %q: %s", bad, s)
		}
	}
	for _, want := range []string{"Привет", `<script type="text/x-litara-inert"></script>`, `content-type="image/png"`, `<?xml version="1.0" encoding="UTF-8"?>`} {
		if !strings.Contains(s, want) {
			t.Fatalf("missing %q: %s", want, s)
		}
	}
	if a, b := xmlPositions(t, []byte(strings.ToValidUTF8(hostileFB2, "?"))), xmlPositions(t, out.Bytes()); strings.Join(a, "\n") != strings.Join(b, "\n") {
		t.Fatal("FB2 element positions moved")
	}
	if _, err := neutralizeFB2([]byte(`<?xml version="1.0" encoding="x-nonsense"?><FictionBook/>`)); !errors.Is(err, ErrUnsafe) {
		t.Fatalf("unknown encoding: %v", err)
	}
}

func TestXHTMLWithoutNamespaceIsReadAsHTML(t *testing.T) {
	// foliate-js reads such a document as HTML, so the copy must be safe as HTML: here the CDATA hides a script from
	// XML but not from HTML.
	doc := `<html><body><p><![CDATA[x]]></p><p>ok<script>alert(1)</script></p></body></html>`
	out, err := neutralizeDoc([]byte(doc), xhtmlDoc)
	if err != nil {
		t.Fatal(err)
	}
	assertInert(t, "no-namespace", out)
	if strings.Contains(string(out), "alert") {
		t.Fatalf("script content kept: %s", out)
	}
}

func TestUnsafeOrBrokenDocumentsFailTheWholeCopy(t *testing.T) {
	for name, doc := range map[string]string{
		// XML hides the script in CDATA, but a browser reading the copy as HTML would run it.
		"cdata differential": `<html xmlns="http://www.w3.org/1999/xhtml"><body><p><![CDATA[ x> <script>alert(1)</script> ]]></p></body></html>`,
		// Entities from an internal subset expand into markup.
		"internal subset": `<?xml version="1.0"?><!DOCTYPE html [<!ENTITY e "<script>alert(1)</script>">]><html xmlns="http://www.w3.org/1999/xhtml"><body>&e;</body></html>`,
	} {
		if _, err := neutralizeDoc([]byte(doc), xhtmlDoc); err == nil {
			// The internal subset falls back to HTML, which is safe; the CDATA one must fail either way.
			if name == "cdata differential" {
				t.Errorf("%s: accepted", name)
			}
		}
	}
	if _, err := neutralizeDoc([]byte(`<svg xmlns="http://www.w3.org/2000/svg"><g>`), xmlDoc); !errors.Is(err, ErrUnsafe) {
		t.Fatalf("malformed SVG: %v", err)
	}
	// A malformed entry fails the whole EPUB; nothing passes through unchanged.
	files := map[string]string{"mimetype": "application/epub+zip", "a.svg": `<svg onload="x()"`}
	b := epubBytes(t, files, []string{"mimetype", "a.svg"})
	if err := Make(EPUB, bytes.NewReader(b), int64(len(b)), io.Discard, DefaultLimits); !errors.Is(err, ErrUnsafe) {
		t.Fatalf("malformed entry: %v", err)
	}
	if err := Make(EPUB, bytes.NewReader([]byte("not a zip")), 9, io.Discard, DefaultLimits); err == nil {
		t.Fatal("not a zip accepted")
	}
}

func TestArchiveLimits(t *testing.T) {
	big := strings.Repeat("a", 3<<20) // compresses far beyond the ratio limit
	b := epubBytes(t, map[string]string{"mimetype": "application/epub+zip", "x.txt": big}, []string{"mimetype", "x.txt"})
	if err := Make(EPUB, bytes.NewReader(b), int64(len(b)), io.Discard, DefaultLimits); !errors.Is(err, ErrLimit) {
		t.Fatalf("ratio: %v", err)
	}
	lim := DefaultLimits
	lim.Entries = 1
	b = epubBytes(t, map[string]string{"mimetype": "application/epub+zip", "a": "a"}, []string{"mimetype", "a"})
	if err := Make(EPUB, bytes.NewReader(b), int64(len(b)), io.Discard, lim); !errors.Is(err, ErrLimit) {
		t.Fatalf("entries: %v", err)
	}
	lim = DefaultLimits
	lim.DocumentBytes = 10
	b = epubBytes(t, map[string]string{"mimetype": "application/epub+zip", "a.xhtml": "<html xmlns='x'><body>long enough</body></html>"}, []string{"mimetype", "a.xhtml"})
	if err := Make(EPUB, bytes.NewReader(b), int64(len(b)), io.Discard, lim); !errors.Is(err, ErrLimit) {
		t.Fatalf("document size: %v", err)
	}
}

func TestServiceCachesByVersionAndReplacesOldCopies(t *testing.T) {
	dir := t.TempDir()
	s := NewService(dir)
	orig := fixtureEPUB(t)
	opens := 0
	open := func() (io.ReaderAt, int64, io.Closer, error) {
		opens++
		return bytes.NewReader(orig), int64(len(orig)), io.NopCloser(nil), nil
	}
	file, v1, v2 := uuid.New(), uuid.New(), uuid.New()
	c1, err := s.Get(context.Background(), file, v1, EPUB, open)
	if err != nil || c1.Size == 0 || opens != 1 {
		t.Fatalf("first: %+v %v %d", c1, err, opens)
	}
	if c, err := s.Get(context.Background(), file, v1, EPUB, open); err != nil || c != c1 || opens != 1 {
		t.Fatalf("cached: %+v %v %d", c, err, opens)
	}
	c2, err := s.Get(context.Background(), file, v2, EPUB, open)
	if err != nil || c2.ETag == c1.ETag || opens != 2 {
		t.Fatalf("new version: %+v %v", c2, err)
	}
	if _, err := os.Stat(c1.Path); !os.IsNotExist(err) {
		t.Fatal("the old version's copy was kept")
	}
	left, _ := os.ReadDir(filepath.Join(dir, "reader-copies", file.String()))
	if len(left) != 1 {
		t.Fatalf("left behind: %v", left)
	}
	bad := []byte("not a zip")
	_, err = s.Get(context.Background(), uuid.New(), v1, EPUB, func() (io.ReaderAt, int64, io.Closer, error) {
		return bytes.NewReader(bad), int64(len(bad)), io.NopCloser(nil), nil
	})
	if err == nil {
		t.Fatal("a failed copy was served")
	}
}

// TestFolderEntriesWithAnEmptyDeflateStream: some EPUB tools deflate their folder entries, leaving two bytes of an
// empty deflate stream. A raw copy of those failed with "zip: write to directory" and the reader answered 503.
func TestFolderEntriesWithAnEmptyDeflateStream(t *testing.T) {
	files := map[string]string{
		"mimetype":               "application/epub+zip",
		"META-INF/container.xml": `<?xml version="1.0"?><container xmlns="urn:oasis:names:tc:opendocument:xmlns:container" version="1.0"><rootfiles><rootfile full-path="OEBPS/content.opf" media-type="application/oebps-package+xml"/></rootfiles></container>`,
		"OEBPS/content.opf":      `<?xml version="1.0"?><package xmlns="http://www.idpf.org/2007/opf" version="3.0"><manifest><item id="c" href="c.xhtml" media-type="application/xhtml+xml"/></manifest><spine><itemref idref="c"/></spine></package>`,
		"OEBPS/c.xhtml":          `<html xmlns="http://www.w3.org/1999/xhtml"><body><p>Text</p></body></html>`,
	}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	add := func(name string) {
		w, err := zw.CreateHeader(&zip.FileHeader{Name: name, Method: map[bool]uint16{true: zip.Store, false: zip.Deflate}[name == "mimetype"]})
		if err != nil {
			t.Fatal(err)
		}
		_, _ = w.Write([]byte(files[name]))
	}
	add("mimetype")
	for _, dir := range []string{"META-INF#", "OEBPS#"} {
		// Written under a placeholder name, because archive/zip itself refuses bytes in a folder entry.
		w, err := zw.CreateRaw(&zip.FileHeader{Name: dir, Method: zip.Deflate, CompressedSize64: 2})
		if err != nil {
			t.Fatal(err)
		}
		_, _ = w.Write([]byte{0x03, 0x00})
	}
	for _, name := range []string{"META-INF/container.xml", "OEBPS/content.opf", "OEBPS/c.xhtml"} {
		add(name)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	orig := bytes.ReplaceAll(bytes.ReplaceAll(buf.Bytes(), []byte("META-INF#"), []byte("META-INF/")), []byte("OEBPS#"), []byte("OEBPS/"))

	var out bytes.Buffer
	if err := Make(EPUB, bytes.NewReader(orig), int64(len(orig)), &out, DefaultLimits); err != nil {
		t.Fatalf("reader copy: %v", err)
	}
	copyFiles, entries := readZip(t, out.Bytes())
	names := map[string]bool{}
	for _, e := range entries {
		names[e.Name] = true
	}
	if !names["OEBPS/"] || !names["META-INF/"] || len(entries) != 6 {
		t.Fatalf("folder entries must be kept: %v", names)
	}
	if !strings.Contains(string(copyFiles["OEBPS/c.xhtml"]), "Text") {
		t.Fatal("chapter missing from the copy")
	}
}
