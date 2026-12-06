package readercopy

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"strings"
)

// ErrUnsafe means a document could not be made inert with certainty; the whole reader copy fails and the original
// is never passed through instead.
var ErrUnsafe = errors.New("the book has content the reader copy cannot make safe")

// xmlTokens reads raw tokens and enforces what RawToken does not: matching end tags and exactly one root element.
type xmlTokens struct {
	d     *xml.Decoder
	stack []xml.Name
	roots int
}

// utf8BOM is the byte order mark a document may start with.
const utf8BOM = string(rune(0xFEFF))

func newXMLTokens(src []byte) *xmlTokens { return &xmlTokens{d: newXMLDecoder(src)} }

func (x *xmlTokens) next() (xml.Token, error) {
	tok, err := x.d.RawToken()
	if err == io.EOF {
		if len(x.stack) > 0 || x.roots != 1 {
			return nil, errors.New("unbalanced document")
		}
		return nil, io.EOF
	}
	if err != nil {
		return nil, err
	}
	switch t := tok.(type) {
	case xml.StartElement:
		if len(x.stack) == 0 {
			if x.roots++; x.roots > 1 {
				return nil, errors.New("more than one root element")
			}
		}
		x.stack = append(x.stack, t.Name)
	case xml.EndElement:
		if len(x.stack) == 0 || x.stack[len(x.stack)-1] != t.Name {
			return nil, fmt.Errorf("unexpected end tag </%s>", t.Name.Local)
		}
		x.stack = x.stack[:len(x.stack)-1]
	case xml.CharData:
		if len(x.stack) == 0 && len(bytes.Trim(t, utf8BOM+" \t\r\n")) > 0 {
			return nil, errors.New("text outside the root element")
		}
	}
	return tok, nil
}

func newXMLDecoder(src []byte) *xml.Decoder {
	d := xml.NewDecoder(bytes.NewReader(src))
	d.Strict = true
	d.Entity = xml.HTMLEntity
	// The engines decode text as UTF-8 whatever the declaration says (or, for FB2, with an ASCII-compatible
	// declared encoding); markup is ASCII either way, so the bytes are read as they are.
	d.CharsetReader = func(_ string, r io.Reader) (io.Reader, error) { return r, nil }
	return d
}

// rewriteXML makes an XML document (XHTML, SVG, FB2) inert while keeping every byte it does not have to change:
// only the start tags of affected elements, the content of scripts and XSLT processing instructions are rewritten.
// rootNS reports whether the root element is in a namespace (the engine parses an XHTML document without one as
// HTML).
func rewriteXML(src []byte) (out []byte, rootNS bool, err error) {
	x := newXMLTokens(src)
	d := x.d
	var buf bytes.Buffer
	buf.Grow(len(src))
	prev := int64(0)
	seenRoot := false
	scriptDepth := 0 // >0 while inside a script whose content is dropped
	for {
		start := d.InputOffset()
		tok, err := x.next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, false, fmt.Errorf("%w: %v", ErrUnsafe, err)
		}
		end := d.InputOffset()
		if scriptDepth > 0 {
			switch tok.(type) {
			case xml.StartElement:
				if !selfClosing(src[start:end]) {
					scriptDepth++
				}
			case xml.EndElement:
				scriptDepth--
				if scriptDepth == 0 {
					prev = start // the script's content is dropped; its end tag stays
				}
			}
			continue
		}
		switch t := tok.(type) {
		case xml.Directive:
			// An internal DTD subset can define entities that expand into markup; the browser would build
			// elements that this reader never saw.
			if bytes.Contains(bytes.ToUpper(t), []byte("ENTITY")) || bytes.Contains(t, []byte("[")) {
				return nil, false, fmt.Errorf("%w: a document type with an internal subset", ErrUnsafe)
			}
		case xml.ProcInst:
			if inertPI(t.Target, string(t.Inst)) {
				buf.Write(src[prev:start])
				buf.WriteString("<?litara-inert?>")
				prev = end
			}
		case xml.StartElement:
			attrs := make([]attr, len(t.Attr))
			for i, a := range t.Attr {
				attrs[i] = attr{Prefix: a.Name.Space, Local: a.Name.Local, Val: a.Value}
			}
			if !seenRoot {
				seenRoot = true
				rootNS = declaresNS(t.Name.Space, attrs)
			}
			kept, changed, isScript := neutralizeElement(t.Name.Local, attrs)
			closed := selfClosing(src[start:end])
			if changed {
				buf.Write(src[prev:start])
				writeTag(&buf, t.Name, kept, closed)
				prev = end
			}
			if isScript && !closed {
				if !changed {
					buf.Write(src[prev:end])
					prev = end
				}
				scriptDepth = 1
			}
		}
	}
	if scriptDepth > 0 {
		return nil, false, fmt.Errorf("%w: unterminated script", ErrUnsafe)
	}
	if !seenRoot {
		return nil, false, fmt.Errorf("%w: no root element", ErrUnsafe)
	}
	buf.Write(src[prev:])
	return buf.Bytes(), rootNS, nil
}

func declaresNS(prefix string, attrs []attr) bool {
	for _, a := range attrs {
		if (prefix == "" && a.Prefix == "" && a.Local == "xmlns" && a.Val != "") ||
			(prefix != "" && a.Prefix == "xmlns" && a.Local == prefix && a.Val != "") {
			return true
		}
	}
	return false
}

func selfClosing(tag []byte) bool {
	return bytes.HasSuffix(bytes.TrimRight(tag, " \t\r\n"), []byte("/>"))
}

func writeTag(buf *bytes.Buffer, name xml.Name, attrs []attr, closed bool) {
	buf.WriteByte('<')
	writeName(buf, name.Space, name.Local)
	for _, a := range attrs {
		buf.WriteByte(' ')
		writeName(buf, a.Prefix, a.Local)
		buf.WriteString(`="`)
		writeAttrValue(buf, a.Val)
		buf.WriteByte('"')
	}
	if closed {
		buf.WriteString("/>")
	} else {
		buf.WriteByte('>')
	}
}

func writeName(buf *bytes.Buffer, prefix, local string) {
	if prefix != "" {
		buf.WriteString(prefix)
		buf.WriteByte(':')
	}
	buf.WriteString(local)
}

// writeAttrValue escapes only what a double-quoted XML attribute needs and keeps every other byte, so text in an
// ASCII-compatible legacy encoding survives unchanged.
func writeAttrValue(buf *bytes.Buffer, v string) {
	for i := 0; i < len(v); i++ {
		switch c := v[i]; c {
		case '&':
			buf.WriteString("&amp;")
		case '<':
			buf.WriteString("&lt;")
		case '"':
			buf.WriteString("&quot;")
		default:
			buf.WriteByte(c)
		}
	}
}

// checkXML parses a finished document as XML and fails if anything in it could still run script.
func checkXML(src []byte) error {
	x := newXMLTokens(src)
	for {
		tok, err := x.next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return fmt.Errorf("%w: %v", ErrUnsafe, err)
		}
		switch t := tok.(type) {
		case xml.ProcInst:
			if inertPI(t.Target, string(t.Inst)) {
				return fmt.Errorf("%w: an XSLT stylesheet", ErrUnsafe)
			}
		case xml.StartElement:
			attrs := make([]attr, len(t.Attr))
			for i, a := range t.Attr {
				attrs[i] = attr{Prefix: a.Name.Space, Local: a.Name.Local, Val: a.Value}
			}
			if _, changed, _ := neutralizeElement(t.Name.Local, attrs); changed {
				return fmt.Errorf("%w: active content remains in <%s>", ErrUnsafe, strings.ToLower(t.Name.Local))
			}
		}
	}
}

// parsesAsXML reports whether the document is well-formed XML to this reader.
func parsesAsXML(src []byte) bool {
	x := newXMLTokens(src)
	for {
		if _, err := x.next(); err == io.EOF {
			return true
		} else if err != nil {
			return false
		}
	}
}
