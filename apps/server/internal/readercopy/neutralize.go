// Package readercopy makes the reader copies of ebooks that the web reader opens instead of the originals (ADR-0131).
// A reader copy is the original with every script-capable construct made inert in place: no element is added or
// removed, so EPUB CFIs taken on the original still resolve on the copy. The original file is never changed.
package readercopy

import (
	"strings"
)

// Version changes whenever the neutralization rules change, so that copies made under older rules are made again.
const Version = 1

// InertScriptType replaces the type of every script element. Browsers run no script whose type they do not know.
const InertScriptType = "text/x-litara-inert"

// attr is one attribute of an element, independent of the parser that read it.
type attr struct {
	Prefix string // namespace prefix as written (XML), or "" (HTML)
	Local  string
	Val    string
}

func (a attr) isNamespaceDecl() bool {
	return a.Prefix == "xmlns" || (a.Prefix == "" && a.Local == "xmlns")
}

// loaderAttrs are the attributes through which an element loads or points at another document. They are removed from
// these elements; the elements themselves stay.
var loaderAttrs = map[string][]string{
	"iframe":      {"src", "srcdoc", "href"},
	"frame":       {"src", "srcdoc", "href", "longdesc"},
	"object":      {"data", "codebase", "classid", "archive", "code", "href"},
	"embed":       {"src", "code", "codebase", "href"},
	"applet":      {"code", "codebase", "archive", "object", "src"},
	"portal":      {"src"},
	"fencedframe": {"src", "config"},
	"base":        {"href"},
	"script":      {"src", "href"},
}

// alwaysRemoved are attributes no reader copy keeps on any element: they can only run script or submit somewhere.
var alwaysRemoved = map[string]bool{"srcdoc": true, "action": true, "formaction": true}

// animations can set another attribute, such as href, to a script URL.
var animations = map[string]bool{"animate": true, "set": true, "animatemotion": true, "animatetransform": true, "animatecolor": true}

// neutralizeElement makes one element's start tag inert. It returns the attributes to keep, whether anything changed,
// and whether the element is a script (whose content the caller empties). local is the element's local name.
func neutralizeElement(local string, attrs []attr) ([]attr, bool, bool) {
	name := strings.ToLower(local)
	isScript := name == "script"
	changed := false
	out := make([]attr, 0, len(attrs)+1)
	strip := map[string]bool{}
	for _, n := range loaderAttrs[name] {
		strip[n] = true
	}
	metaRefresh := false
	animatesLink := false
	if name == "meta" || animations[name] {
		for _, a := range attrs {
			l, v := strings.ToLower(a.Local), strings.ToLower(strings.TrimSpace(a.Val))
			if name == "meta" && l == "http-equiv" && (v == "refresh" || v == "set-cookie") {
				metaRefresh = true
			}
			if animations[name] && l == "attributename" && (v == "href" || strings.HasSuffix(v, ":href")) {
				animatesLink = true
			}
		}
	}
	hasType := false
	for _, a := range attrs {
		if a.isNamespaceDecl() {
			out = append(out, a)
			continue
		}
		l := strings.ToLower(a.Local)
		switch {
		case strings.HasPrefix(l, "on"),
			alwaysRemoved[l],
			strip[l],
			metaRefresh && l == "content",
			animatesLink && (l == "to" || l == "from" || l == "values" || l == "by"):
			changed = true
			continue
		case isScript && l == "type" && a.Prefix == "":
			hasType = true
			if a.Val != InertScriptType {
				a.Val = InertScriptType
				changed = true
			}
		case name == "binary" && l == "content-type" && !safeBinaryType(a.Val):
			// FB2 embedded data: only images are ever shown, through data: URLs the engine builds from this type.
			a.Val = "application/octet-stream"
			changed = true
		case dangerousValue(a.Val):
			a.Val = "#"
			changed = true
		}
		out = append(out, a)
	}
	if isScript && !hasType {
		out = append(out, attr{Local: "type", Val: InertScriptType})
		changed = true
	}
	return out, changed, isScript
}

// dangerousValue reports a value that would run script if used as a URL: javascript:, vbscript: and livescript:
// URLs, and data: URLs carrying a document (HTML, XHTML or XML other than an SVG image).
func dangerousValue(v string) bool {
	// Browsers ignore surrounding spaces and controls, and tabs and newlines anywhere, when reading a URL scheme.
	var b strings.Builder
	for _, r := range v {
		if r <= ' ' || r == 0x7f {
			continue
		}
		b.WriteRune(r)
		if b.Len() > 64 {
			break
		}
	}
	s := strings.ToLower(b.String())
	for _, scheme := range []string{"javascript:", "vbscript:", "livescript:"} {
		if strings.HasPrefix(s, scheme) {
			return true
		}
	}
	if rest, ok := strings.CutPrefix(s, "data:"); ok {
		mt := rest
		if i := strings.IndexAny(mt, ";,"); i >= 0 {
			mt = mt[:i]
		}
		return (strings.Contains(mt, "html") || strings.Contains(mt, "xml")) && mt != "image/svg+xml"
	}
	return false
}

func safeBinaryType(v string) bool {
	v = strings.ToLower(strings.TrimSpace(v))
	return v == "application/octet-stream" || (strings.HasPrefix(v, "image/") && !strings.Contains(v, "xml"))
}

// inertPI reports whether a processing instruction must be made inert: an XSLT stylesheet could build script.
func inertPI(target, inst string) bool {
	return strings.EqualFold(target, "xml-stylesheet") && strings.Contains(strings.ToLower(inst), "xsl")
}
