package readercopy

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/url"
	"path"
	"regexp"
	"strings"

	"golang.org/x/text/encoding/htmlindex"
)

// Limits bound the work a reader copy may do (the archive limits of ADR-0067).
type Limits struct {
	Entries       int   // most archive entries
	EntryBytes    int64 // most expanded bytes of one entry
	ExpandedBytes int64 // most expanded bytes of all entries together (as declared)
	Ratio         int64 // most expansion ratio of one entry ...
	RatioFloor    int64 // ... once it expands past this many bytes
	DocumentBytes int64 // most bytes of one document that is rewritten (held in memory)
}

// DefaultLimits match the reader's own defaults (bridge.js).
var DefaultLimits = Limits{Entries: 10000, EntryBytes: 100 << 20, ExpandedBytes: 8 << 30, Ratio: 200, RatioFloor: 1 << 20,
	DocumentBytes: 32 << 20}

// ErrLimit means the book is over an archive limit.
var ErrLimit = errors.New("the book is over the reader's archive limits")

// Kind is a book format that has a reader copy.
type Kind string

const (
	EPUB Kind = "epub"
	FB2  Kind = "fb2"
)

// KindOf returns the reader-copy kind for an edition format, or "" when the format is read from its original
// (PDF, MOBI/AZW3) or not in the web reader at all.
func KindOf(format string) Kind {
	switch strings.ToLower(format) {
	case "epub", "kepub":
		return EPUB
	case "fb2":
		return FB2
	}
	return ""
}

// Make writes the reader copy of src (size bytes) to w.
func Make(kind Kind, src io.ReaderAt, size int64, w io.Writer, lim Limits) error {
	switch kind {
	case EPUB:
		return makeEPUB(src, size, w, lim)
	case FB2:
		if size > lim.DocumentBytes {
			return ErrLimit
		}
		b := make([]byte, size)
		if _, err := src.ReadAt(b, 0); err != nil && !(errors.Is(err, io.EOF) && int64(len(b)) == size) {
			return err
		}
		out, err := neutralizeFB2(b)
		if err != nil {
			return err
		}
		_, err = w.Write(out)
		return err
	}
	return fmt.Errorf("no reader copy for %q", kind)
}

// fb2Encoding matches the XML declaration the way foliate-js reads it.
var fb2Encoding = regexp.MustCompile(`^<\?xml\s+version\s*=\s*["']1.\d+"\s+encoding\s*=\s*["']([A-Za-z0-9._-]*)["']`)

// neutralizeFB2 makes an FB2 file inert. The engine parses it as XML only, decoding it with its declared encoding;
// a file in a legacy encoding is converted to UTF-8 and its declaration changed to match.
func neutralizeFB2(b []byte) ([]byte, error) {
	if m := fb2Encoding.FindSubmatchIndex(b); m != nil {
		label := strings.ToLower(string(b[m[2]:m[3]]))
		if label != "utf-8" && label != "utf8" {
			enc, err := htmlindex.Get(label)
			if err != nil {
				return nil, fmt.Errorf("%w: unknown encoding %q", ErrUnsafe, label)
			}
			text, err := enc.NewDecoder().Bytes(b[m[3]:])
			if err != nil {
				return nil, fmt.Errorf("%w: %v", ErrUnsafe, err)
			}
			b = append(append(append([]byte{}, b[:m[2]]...), "UTF-8"...), text...)
		}
	}
	out, _, err := rewriteXML(b)
	if err != nil {
		return nil, err
	}
	if err := checkXML(out); err != nil {
		return nil, err
	}
	return out, nil
}

// docMode is how the engine reads one entry.
type docMode int

const (
	notDocument docMode = iota
	xhtmlDoc            // XML, or HTML when the engine cannot parse it as namespaced XML
	htmlDoc
	xmlDoc // SVG and other XML that a frame could display
)

// neutralizeDoc makes one content document inert, then checks the result both as the engine would first read it and
// as HTML, which is what a browser falls back to.
func neutralizeDoc(b []byte, mode docMode) ([]byte, error) {
	var out []byte
	var err error
	switch mode {
	case htmlDoc:
		out, err = rewriteHTML(b)
	case xhtmlDoc:
		var ns bool
		out, ns, err = rewriteXML(b)
		if err != nil || !ns {
			// The engine reads it as HTML (foliate-js falls back when XHTML does not parse or has no namespace).
			out, err = rewriteHTML(b)
		}
	case xmlDoc:
		out, _, err = rewriteXML(b)
	}
	if err != nil {
		return nil, err
	}
	// Whatever way a browser ends up reading the copy, nothing active may be left in it.
	if err := checkHTML(out); err != nil {
		return nil, err
	}
	if parsesAsXML(out) {
		if err := checkXML(out); err != nil {
			return nil, err
		}
	} else if mode == xmlDoc {
		return nil, fmt.Errorf("%w: the document no longer parses", ErrUnsafe)
	}
	return out, nil
}

func makeEPUB(src io.ReaderAt, size int64, w io.Writer, lim Limits) error {
	zr, err := zip.NewReader(src, size)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrUnsafe, err)
	}
	if len(zr.File) > lim.Entries {
		return ErrLimit
	}
	var total uint64
	for _, f := range zr.File {
		total += f.UncompressedSize64
		if f.UncompressedSize64 > uint64(lim.EntryBytes) || total > uint64(lim.ExpandedBytes) {
			return ErrLimit
		}
		if f.UncompressedSize64 > uint64(lim.RatioFloor) && f.UncompressedSize64 > uint64(lim.Ratio)*max(f.CompressedSize64, 1) {
			return ErrLimit
		}
	}
	types := manifestTypes(zr, lim)

	zw := zip.NewWriter(w)
	for _, f := range zr.File {
		if strings.HasSuffix(f.Name, "/") {
			// A folder entry holds no bytes, but a raw copy can carry the two bytes of an empty deflate stream, which
			// archive/zip refuses ("zip: write to directory"). Such books used to fail with a 503.
			if _, err := zw.CreateHeader(&zip.FileHeader{Name: f.Name, Comment: f.Comment, Modified: f.Modified,
				ExternalAttrs: f.ExternalAttrs, CreatorVersion: f.CreatorVersion}); err != nil {
				return err
			}
			continue
		}
		mode := entryMode(f.Name, types)
		if mode == notDocument {
			// Copied byte for byte, still compressed: fonts, images, styles, the package files and mimetype.
			hdr := f.FileHeader
			dst, err := zw.CreateRaw(&hdr)
			if err != nil {
				return err
			}
			r, err := f.OpenRaw()
			if err != nil {
				return err
			}
			if _, err := io.Copy(dst, r); err != nil {
				return err
			}
			continue
		}
		b, err := readEntry(f, lim)
		if err != nil {
			return err
		}
		out, err := neutralizeDoc(b, mode)
		if err != nil {
			return fmt.Errorf("%s: %w", f.Name, err)
		}
		hdr := &zip.FileHeader{Name: f.Name, Comment: f.Comment, Method: zip.Deflate, Modified: f.Modified, ExternalAttrs: f.ExternalAttrs, CreatorVersion: f.CreatorVersion}
		if f.Method == zip.Store {
			hdr.Method = zip.Store
		}
		dst, err := zw.CreateHeader(hdr)
		if err != nil {
			return err
		}
		if _, err := dst.Write(out); err != nil {
			return err
		}
	}
	return zw.Close()
}

func readEntry(f *zip.File, lim Limits) ([]byte, error) {
	if f.UncompressedSize64 > uint64(lim.DocumentBytes) {
		return nil, ErrLimit
	}
	r, err := f.Open()
	if err != nil {
		return nil, fmt.Errorf("%s: %w: %v", f.Name, ErrUnsafe, err)
	}
	defer r.Close()
	b, err := io.ReadAll(io.LimitReader(r, lim.DocumentBytes+1))
	if err != nil {
		return nil, fmt.Errorf("%s: %w: %v", f.Name, ErrUnsafe, err)
	}
	if int64(len(b)) > lim.DocumentBytes {
		return nil, ErrLimit
	}
	return b, nil
}

// entryMode decides how an entry is read: by its manifest media type, else by its name.
func entryMode(name string, types map[string]string) docMode {
	lower := strings.ToLower(name)
	if strings.HasPrefix(lower, "meta-inf/") || lower == "mimetype" {
		return notDocument
	}
	mt, ok := types[name]
	if !ok {
		switch path.Ext(lower) {
		case ".xhtml", ".xht":
			return xhtmlDoc
		case ".html", ".htm":
			return htmlDoc
		case ".svg", ".xml", ".xsl", ".xslt":
			return xmlDoc
		}
		return notDocument
	}
	mt = strings.ToLower(strings.TrimSpace(strings.SplitN(mt, ";", 2)[0]))
	switch {
	case mt == "application/xhtml+xml":
		return xhtmlDoc
	case mt == "text/html":
		return htmlDoc
	case mt == "application/oebps-package+xml", mt == "application/x-dtbncx+xml":
		return notDocument // read by the engine's own code, never shown in a frame
	case strings.Contains(mt, "xml"), strings.Contains(mt, "html"):
		return xmlDoc
	}
	return notDocument
}

// manifestTypes maps archive entry names to the media types the package manifest gives them. A package that cannot
// be read leaves the map empty, so every entry falls back to its name.
func manifestTypes(zr *zip.Reader, lim Limits) map[string]string {
	types := map[string]string{}
	find := func(name string) *zip.File {
		for _, f := range zr.File {
			if f.Name == name {
				return f
			}
		}
		return nil
	}
	c := find("META-INF/container.xml")
	if c == nil {
		return types
	}
	cb, err := readEntry(c, lim)
	if err != nil {
		return types
	}
	var container struct {
		Rootfiles []struct {
			FullPath  string `xml:"full-path,attr"`
			MediaType string `xml:"media-type,attr"`
		} `xml:"rootfiles>rootfile"`
	}
	if xml.Unmarshal(cb, &container) != nil {
		return types
	}
	for _, rf := range container.Rootfiles {
		if rf.MediaType != "application/oebps-package+xml" {
			continue
		}
		opf := find(rf.FullPath)
		if opf == nil {
			continue
		}
		ob, err := readEntry(opf, lim)
		if err != nil {
			continue
		}
		var pkg struct {
			Items []struct {
				Href      string `xml:"href,attr"`
				MediaType string `xml:"media-type,attr"`
			} `xml:"manifest>item"`
		}
		d := xml.NewDecoder(bytes.NewReader(ob))
		d.Strict = false
		if d.Decode(&pkg) != nil {
			continue
		}
		dir := path.Dir(rf.FullPath)
		for _, it := range pkg.Items {
			href := it.Href
			if u, err := url.PathUnescape(href); err == nil {
				href = u
			}
			if i := strings.IndexAny(href, "#?"); i >= 0 {
				href = href[:i]
			}
			name := path.Clean(path.Join(dir, href))
			types[strings.TrimPrefix(name, "/")] = it.MediaType
		}
	}
	return types
}
