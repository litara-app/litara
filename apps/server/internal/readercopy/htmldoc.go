package readercopy

import (
	"bytes"
	"fmt"
	"strings"

	"golang.org/x/net/html"
)

// rewriteHTML makes a document the engine reads as HTML inert. It parses with the HTML5 algorithm browsers use, so
// the tree (and every CFI over it) is the browser's tree, changes attributes and script content only, and writes the
// tree back.
func rewriteHTML(src []byte) ([]byte, error) {
	doc, err := html.Parse(bytes.NewReader(src))
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrUnsafe, err)
	}
	var walk func(n *html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode {
			kept, changed, isScript := neutralizeElement(n.Data, fromHTML(n.Attr))
			if changed {
				n.Attr = toHTML(kept)
			}
			if isScript {
				for c := n.FirstChild; c != nil; {
					next := c.NextSibling
					n.RemoveChild(c) // script text only: a script's children are never elements in an HTML tree
					c = next
				}
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(doc)
	var buf bytes.Buffer
	if err := html.Render(&buf, doc); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrUnsafe, err)
	}
	return buf.Bytes(), nil
}

// checkHTML parses a finished document as HTML and fails if anything in it could still run script.
func checkHTML(src []byte) error {
	doc, err := html.Parse(bytes.NewReader(src))
	if err != nil {
		return fmt.Errorf("%w: %v", ErrUnsafe, err)
	}
	var bad error
	var walk func(n *html.Node)
	walk = func(n *html.Node) {
		if bad != nil {
			return
		}
		if n.Type == html.ElementNode {
			if _, changed, _ := neutralizeElement(n.Data, fromHTML(n.Attr)); changed {
				bad = fmt.Errorf("%w: active content remains in <%s>", ErrUnsafe, strings.ToLower(n.Data))
				return
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(doc)
	return bad
}

func fromHTML(in []html.Attribute) []attr {
	out := make([]attr, len(in))
	for i, a := range in {
		out[i] = attr{Prefix: a.Namespace, Local: a.Key, Val: a.Val}
		if a.Namespace == "" {
			if p, l, ok := strings.Cut(a.Key, ":"); ok {
				out[i] = attr{Prefix: p, Local: l, Val: a.Val}
			}
		}
	}
	return out
}

func toHTML(in []attr) []html.Attribute {
	out := make([]html.Attribute, len(in))
	for i, a := range in {
		key := a.Local
		if a.Prefix != "" {
			key = a.Prefix + ":" + a.Local
		}
		out[i] = html.Attribute{Key: key, Val: a.Val}
	}
	return out
}
