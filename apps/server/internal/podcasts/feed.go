package podcasts

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"fmt"
	"html"
	"io"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/text/encoding/htmlindex"
)

// Feed is what the server keeps from an RSS (or Atom) podcast feed. Text is plain: feed HTML is never rendered.
type Feed struct {
	Title       string
	Description string
	Author      string
	Website     string
	Artwork     string
	Episodes    []FeedEpisode
}

// FeedEpisode is one item with an audio enclosure.
type FeedEpisode struct {
	GUID        string
	Title       string
	Description string
	Published   *time.Time
	DurationMs  *int64
	AudioURL    string
	AudioType   string
}

// ErrNotAFeed is returned for a document that is neither RSS nor Atom.
var ErrNotAFeed = errors.New("the address did not return a podcast feed (RSS or Atom)")

const (
	maxTitle       = 500
	maxDescription = 20000
	maxURL         = 4096
)

type rssDoc struct {
	XMLName xml.Name   `xml:"rss"`
	Channel rssChannel `xml:"channel"`
}

type rssChannel struct {
	ITunesTitle    string    `xml:"http://www.itunes.com/dtds/podcast-1.0.dtd title"`
	Title          string    `xml:"title"`
	Link           []string  `xml:"link"`
	Description    string    `xml:"description"`
	ITunesSummary  string    `xml:"http://www.itunes.com/dtds/podcast-1.0.dtd summary"`
	ITunesAuthor   string    `xml:"http://www.itunes.com/dtds/podcast-1.0.dtd author"`
	ManagingEditor string    `xml:"managingEditor"`
	ITunesImage    hrefAttr  `xml:"http://www.itunes.com/dtds/podcast-1.0.dtd image"` // before Image: a field with no namespace matches any
	Image          rssImage  `xml:"image"`
	Items          []rssItem `xml:"item"`
}

type rssImage struct {
	URL string `xml:"url"`
}

type hrefAttr struct {
	Href string `xml:"href,attr"`
}

type rssItem struct {
	GUID           string       `xml:"guid"`
	ITunesTitle    string       `xml:"http://www.itunes.com/dtds/podcast-1.0.dtd title"` // before Title, as above
	Title          string       `xml:"title"`
	Link           string       `xml:"link"`
	Description    string       `xml:"description"`
	ITunesSummary  string       `xml:"http://www.itunes.com/dtds/podcast-1.0.dtd summary"`
	ContentEncoded string       `xml:"http://purl.org/rss/1.0/modules/content/ encoded"`
	PubDate        string       `xml:"pubDate"`
	Duration       string       `xml:"http://www.itunes.com/dtds/podcast-1.0.dtd duration"`
	Enclosure      rssEnclosure `xml:"enclosure"`
}

type rssEnclosure struct {
	URL  string `xml:"url,attr"`
	Type string `xml:"type,attr"`
}

type atomDoc struct {
	XMLName  xml.Name    `xml:"http://www.w3.org/2005/Atom feed"`
	Title    string      `xml:"title"`
	Subtitle string      `xml:"subtitle"`
	Author   atomPerson  `xml:"author"`
	Links    []atomLink  `xml:"link"`
	Logo     string      `xml:"logo"`
	Icon     string      `xml:"icon"`
	Entries  []atomEntry `xml:"entry"`
}

type atomPerson struct {
	Name string `xml:"name"`
}

type atomLink struct {
	Rel  string `xml:"rel,attr"`
	Href string `xml:"href,attr"`
	Type string `xml:"type,attr"`
}

type atomEntry struct {
	ID        string     `xml:"id"`
	Title     string     `xml:"title"`
	Summary   string     `xml:"summary"`
	Content   string     `xml:"content"`
	Published string     `xml:"published"`
	Updated   string     `xml:"updated"`
	Links     []atomLink `xml:"link"`
	Duration  string     `xml:"http://www.itunes.com/dtds/podcast-1.0.dtd duration"`
}

func newDecoder(data []byte) *xml.Decoder {
	d := xml.NewDecoder(bytes.NewReader(data))
	d.Strict = false
	d.Entity = xml.HTMLEntity
	d.CharsetReader = func(label string, r io.Reader) (io.Reader, error) {
		enc, err := htmlindex.Get(label)
		if err != nil {
			return nil, fmt.Errorf("unsupported feed encoding %q", label)
		}
		return enc.NewDecoder().Reader(r), nil
	}
	return d
}

// rootName returns the local name of the document element.
func rootName(data []byte) string {
	d := newDecoder(data)
	for {
		tok, err := d.Token()
		if err != nil {
			return ""
		}
		if se, ok := tok.(xml.StartElement); ok {
			return strings.ToLower(se.Name.Local)
		}
	}
}

// ParseFeed reads an RSS 2.0 or Atom podcast feed. Items without an audio enclosure are left out.
func ParseFeed(data []byte) (Feed, error) {
	switch rootName(data) {
	case "rss":
		var doc rssDoc
		if err := newDecoder(data).Decode(&doc); err != nil {
			return Feed{}, ErrNotAFeed
		}
		return fromRSS(doc.Channel), nil
	case "feed":
		var doc atomDoc
		if err := newDecoder(data).Decode(&doc); err != nil {
			return Feed{}, ErrNotAFeed
		}
		return fromAtom(doc), nil
	}
	return Feed{}, ErrNotAFeed
}

func fromRSS(c rssChannel) Feed {
	f := Feed{
		Title:       clip(PlainText(c.Title), maxTitle),
		Description: clip(PlainText(firstNonEmpty(c.ITunesSummary, c.Description)), maxDescription),
		Author:      clip(PlainText(firstNonEmpty(c.ITunesAuthor, c.ManagingEditor)), maxTitle),
		Artwork:     cleanURL(firstNonEmpty(c.ITunesImage.Href, c.Image.URL)),
	}
	for _, l := range c.Link {
		if u := cleanURL(l); u != "" {
			f.Website = u
			break
		}
	}
	for _, it := range c.Items {
		audio := cleanURL(it.Enclosure.URL)
		if audio == "" {
			continue
		}
		title := firstNonEmpty(PlainText(it.Title), PlainText(it.ITunesTitle))
		ep := FeedEpisode{
			Title:       clip(firstNonEmpty(title, "Untitled episode"), maxTitle),
			Description: clip(PlainText(firstNonEmpty(it.ContentEncoded, it.Description, it.ITunesSummary)), maxDescription),
			Published:   parseDate(it.PubDate),
			DurationMs:  ParseDuration(it.Duration),
			AudioURL:    audio,
			AudioType:   strings.TrimSpace(it.Enclosure.Type),
		}
		ep.GUID = episodeGUID(it.GUID, audio, title, it.PubDate)
		f.Episodes = append(f.Episodes, ep)
	}
	return f
}

func fromAtom(d atomDoc) Feed {
	f := Feed{
		Title:       clip(PlainText(d.Title), maxTitle),
		Description: clip(PlainText(d.Subtitle), maxDescription),
		Author:      clip(PlainText(d.Author.Name), maxTitle),
		Artwork:     cleanURL(firstNonEmpty(d.Logo, d.Icon)),
	}
	for _, l := range d.Links {
		if (l.Rel == "" || l.Rel == "alternate") && f.Website == "" {
			f.Website = cleanURL(l.Href)
		}
	}
	for _, e := range d.Entries {
		var audio, typ string
		for _, l := range e.Links {
			if l.Rel == "enclosure" {
				audio, typ = cleanURL(l.Href), l.Type
				break
			}
		}
		if audio == "" {
			continue
		}
		title := PlainText(e.Title)
		ep := FeedEpisode{
			Title:       clip(firstNonEmpty(title, "Untitled episode"), maxTitle),
			Description: clip(PlainText(firstNonEmpty(e.Content, e.Summary)), maxDescription),
			Published:   parseDate(firstNonEmpty(e.Published, e.Updated)),
			DurationMs:  ParseDuration(e.Duration),
			AudioURL:    audio,
			AudioType:   strings.TrimSpace(typ),
		}
		ep.GUID = episodeGUID(e.ID, audio, title, e.Published)
		f.Episodes = append(f.Episodes, ep)
	}
	return f
}

// episodeGUID is the item's own id, or a stable stand-in when the feed gives none.
func episodeGUID(guid, audio, title, date string) string {
	if g := strings.TrimSpace(guid); g != "" {
		return clip(g, 1000)
	}
	if audio != "" {
		return clip(audio, 1000)
	}
	sum := sha256.Sum256([]byte(title + "\x00" + date))
	return "litara-" + hex.EncodeToString(sum[:16])
}

func firstNonEmpty(vs ...string) string {
	for _, v := range vs {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

// cleanURL keeps an absolute http(s) URL of sane length and drops anything else.
func cleanURL(s string) string {
	s = strings.TrimSpace(s)
	if len(s) > maxURL {
		return ""
	}
	l := strings.ToLower(s)
	if !strings.HasPrefix(l, "http://") && !strings.HasPrefix(l, "https://") {
		return ""
	}
	return s
}

func clip(s string, n int) string {
	if len(s) <= n {
		return s
	}
	s = s[:n]
	for !utf8.ValidString(s) && len(s) > 0 {
		s = s[:len(s)-1]
	}
	return s
}

var dateLayouts = []string{
	time.RFC1123Z, time.RFC1123, time.RFC3339, time.RFC3339Nano,
	"Mon, 2 Jan 2006 15:04:05 -0700", "Mon, 2 Jan 2006 15:04:05 MST", "Mon, 02 Jan 2006 15:04 -0700",
	"Mon, 2 Jan 2006 15:04 MST", "2 Jan 2006 15:04:05 -0700", "02 Jan 2006 15:04:05 MST",
	"Mon, 2 January 2006 15:04:05 -0700", "Mon, 02 Jan 06 15:04:05 -0700", "2006-01-02T15:04:05", "2006-01-02",
}

func parseDate(s string) *time.Time {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	for _, l := range dateLayouts {
		if t, err := time.Parse(l, s); err == nil {
			t = t.UTC()
			return &t
		}
	}
	return nil
}

// ParseDuration reads <itunes:duration>: seconds, MM:SS or HH:MM:SS, with an optional fraction.
func ParseDuration(s string) *int64 {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	parts := strings.Split(s, ":")
	if len(parts) > 3 {
		return nil
	}
	var total float64
	for _, p := range parts {
		v, err := strconv.ParseFloat(strings.TrimSpace(p), 64)
		if err != nil || v < 0 {
			return nil
		}
		total = total*60 + v
	}
	if total <= 0 || total > 7*24*3600 {
		return nil
	}
	ms := int64(total * 1000)
	return &ms
}

var (
	reBlockTags = regexp.MustCompile(`(?i)<\s*(br|/p|/div|/li|/h[1-6])\b[^>]*>`)
	reScript    = regexp.MustCompile(`(?is)<\s*(script|style)\b.*?<\s*/\s*(script|style)\s*>`)
	reTags      = regexp.MustCompile(`(?s)<[^>]*>`)
	reSpaces    = regexp.MustCompile(`[ \t\r\f\v]+`)
	reBlank     = regexp.MustCompile(`\n\s*\n+`)
)

// PlainText turns feed HTML into plain text: tags dropped, entities decoded, paragraph breaks kept.
func PlainText(s string) string {
	if s == "" {
		return ""
	}
	s = reScript.ReplaceAllString(s, "")
	s = reBlockTags.ReplaceAllString(s, "\n")
	s = reTags.ReplaceAllString(s, "")
	s = html.UnescapeString(s)
	s = strings.ToValidUTF8(s, "")
	s = strings.Map(func(r rune) rune {
		if r == '\n' || r == '\t' || r >= 0x20 && r != 0x7f {
			return r
		}
		return -1
	}, s)
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		lines[i] = strings.TrimSpace(reSpaces.ReplaceAllString(l, " "))
	}
	s = strings.Join(lines, "\n")
	s = reBlank.ReplaceAllString(s, "\n\n")
	return strings.TrimSpace(s)
}
