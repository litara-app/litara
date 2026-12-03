package podcasts

import (
	"bytes"
	"encoding/xml"
	"errors"
	"strings"
	"time"
)

// OPMLFeed is one subscription listed in an OPML file.
type OPMLFeed struct {
	Title string
	URL   string
}

type opmlDoc struct {
	XMLName xml.Name `xml:"opml"`
	Version string   `xml:"version,attr"`
	Head    opmlHead `xml:"head"`
	Body    opmlBody `xml:"body"`
}

type opmlHead struct {
	Title       string `xml:"title"`
	DateCreated string `xml:"dateCreated,omitempty"`
}

type opmlBody struct {
	Outlines []opmlOutline `xml:"outline"`
}

type opmlOutline struct {
	Type     string        `xml:"type,attr,omitempty"`
	Text     string        `xml:"text,attr"`
	Title    string        `xml:"title,attr,omitempty"`
	XMLURL   string        `xml:"xmlUrl,attr,omitempty"`
	HTMLURL  string        `xml:"htmlUrl,attr,omitempty"`
	Outlines []opmlOutline `xml:"outline"`
}

// ErrNotOPML is returned for a file that is not an OPML outline.
var ErrNotOPML = errors.New("the file is not an OPML subscription list")

// MaxOPMLBytes bounds an uploaded OPML file.
const MaxOPMLBytes = 2 << 20

// maxOPMLFeeds bounds how many feeds one import subscribes to.
const maxOPMLFeeds = 1000

// ParseOPML lists the feed URLs in an OPML file, nested outlines included, each once.
func ParseOPML(data []byte) ([]OPMLFeed, error) {
	var doc opmlDoc
	if err := newDecoder(data).Decode(&doc); err != nil {
		return nil, ErrNotOPML
	}
	seen := map[string]bool{}
	var out []OPMLFeed
	var walk func([]opmlOutline)
	walk = func(os []opmlOutline) {
		for _, o := range os {
			if u := cleanURL(o.XMLURL); u != "" && !seen[u] && len(out) < maxOPMLFeeds {
				seen[u] = true
				out = append(out, OPMLFeed{Title: clip(PlainText(firstNonEmpty(o.Title, o.Text)), maxTitle), URL: u})
			}
			walk(o.Outlines)
		}
	}
	walk(doc.Body.Outlines)
	return out, nil
}

// OPMLSubscription is one podcast written to an export.
type OPMLSubscription struct {
	Title   string
	FeedURL string
	Website string
}

// WriteOPML writes an OPML 2.0 subscription list.
func WriteOPML(title string, subs []OPMLSubscription, now time.Time) []byte {
	doc := opmlDoc{Version: "2.0", Head: opmlHead{Title: title, DateCreated: now.UTC().Format(time.RFC1123Z)}}
	for _, s := range subs {
		doc.Body.Outlines = append(doc.Body.Outlines, opmlOutline{Type: "rss", Text: s.Title, Title: s.Title, XMLURL: s.FeedURL, HTMLURL: s.Website})
	}
	var b bytes.Buffer
	b.WriteString(xml.Header)
	enc := xml.NewEncoder(&b)
	enc.Indent("", "  ")
	_ = enc.Encode(doc)
	b.WriteString("\n")
	return []byte(strings.ReplaceAll(b.String(), "></outline>", "/>"))
}
