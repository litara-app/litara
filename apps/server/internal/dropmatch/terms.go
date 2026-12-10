// Package dropmatch matches book drop files with online metadata before they are imported (ADR-0161). Each file gets
// the search terms an online lookup will use, read from the file or its name; an administrator can change them, run
// auto-match (the full scan's rule: an identifier, else an exact title and every author) or choose a candidate. An
// import carries the match into the library, and it is applied once a scan has added the file to the catalog.
package dropmatch

import (
	"context"
	"path"
	"regexp"
	"strings"

	"github.com/deranjer/ebooker/apps/server/internal/authorname"
	"github.com/deranjer/ebooker/apps/server/internal/ebookmeta"
	"github.com/deranjer/ebooker/apps/server/internal/inspect"
	"github.com/deranjer/ebooker/apps/server/internal/metadata"
)

// Where search terms came from.
const (
	FromFile   = "file"   // the book's own metadata
	FromName   = "name"   // its file or folder name
	FromEdited = "edited" // typed by an administrator
)

// Terms are what an online lookup of one drop file sends.
type Terms struct {
	Title   string
	Authors []string
	ISBN    string
	ASIN    string
	From    string
}

// Query is the lookup the terms make.
func (t Terms) Query() metadata.Query {
	return metadata.Query{Title: t.Title, Authors: t.Authors, ISBN: t.ISBN, ASIN: t.ASIN}
}

// Inspector reads an audio file's tags (ffprobe).
type Inspector interface {
	Inspect(ctx context.Context, path string) (*inspect.Result, error)
}

var audioExt = map[string]bool{".mp3": true, ".m4a": true, ".m4b": true, ".aac": true, ".flac": true, ".ogg": true, ".opus": true, ".wav": true}

// IsAudio reports whether a drop file is an audiobook file, which is searched with Audnexus too.
func IsAudio(rel string) bool { return audioExt[strings.ToLower(path.Ext(rel))] }

// ReadTerms reads the search terms of one file: its embedded metadata when that has a title, else its name.
func ReadTerms(ctx context.Context, abs, rel string, insp Inspector) Terms {
	ext := strings.ToLower(path.Ext(rel))
	var t Terms
	switch {
	case ext == ".epub" || ext == ".fb2" || ext == ".cbz":
		if m, err := ebookmeta.Read(abs, strings.TrimPrefix(ext, ".")); err == nil && m.Source != "filename" {
			t = Terms{Title: m.Title, Authors: m.Authors}
			t.ISBN, _ = metadata.SplitIdentifier(m.Identifier)
		}
	case audioExt[ext] && insp != nil:
		if r, err := insp.Inspect(ctx, abs); err == nil && r != nil {
			tags := r.Format.Tags
			t.Title = tag(tags, "album", "title")
			if a := tag(tags, "album_artist", "artist", "author", "composer"); a != "" {
				t.Authors = splitAuthors(a)
			}
			if _, asin := metadata.SplitIdentifier(tag(tags, "asin", "audible_asin")); asin != "" {
				t.ASIN = asin
			}
			if isbn, _ := metadata.SplitIdentifier(tag(tags, "isbn")); isbn != "" {
				t.ISBN = isbn
			}
		}
	}
	if strings.TrimSpace(t.Title) != "" {
		t.Title = strings.TrimSpace(t.Title)
		t.From = FromFile
		if t.Authors == nil {
			t.Authors = []string{}
		}
		return t
	}
	return NameTerms(rel)
}

func tag(tags map[string]string, names ...string) string {
	for _, want := range names {
		for k, v := range tags {
			if strings.EqualFold(k, want) && strings.TrimSpace(v) != "" {
				return strings.TrimSpace(v)
			}
		}
	}
	return ""
}

var (
	copySuffix = regexp.MustCompile(`\s*\(\d+\)$`)                                    // " (2)" added to a repeated upload
	partName   = regexp.MustCompile(`(?i)^(part|track|disc|cd|chapter)?[\s._-]*\d+$`) // "Part 1", "01"
	isbnInName = regexp.MustCompile(`\b(97[89]\d{10}|\d{9}[\dXx])\b`)
)

// NameTerms makes search terms from a file's name: "Author - Title" when the name has that shape, else the name as the
// title. A file whose name is only a part or track number takes its folder's name.
func NameTerms(rel string) Terms {
	base := path.Base(rel)
	stem := strings.TrimSuffix(base, path.Ext(base))
	stem = copySuffix.ReplaceAllString(stem, "")
	stem = strings.TrimSpace(strings.NewReplacer("_", " ").Replace(stem))
	if dir := path.Dir(rel); dir != "." && (partName.MatchString(stem) || stem == "") {
		stem = strings.TrimSpace(strings.NewReplacer("_", " ").Replace(path.Base(dir)))
	}
	t := Terms{From: FromName, Authors: []string{}}
	if m := isbnInName.FindString(stem); m != "" {
		t.ISBN, _ = metadata.SplitIdentifier(m)
		stem = strings.TrimSpace(strings.Trim(strings.Replace(stem, m, "", 1), " -_."))
	}
	if a, b, ok := strings.Cut(stem, " - "); ok && strings.TrimSpace(a) != "" && strings.TrimSpace(b) != "" {
		t.Authors = splitAuthors(a)
		t.Title = strings.TrimSpace(b)
		return t
	}
	t.Title = stem
	return t
}

func splitAuthors(s string) []string {
	out := []string{}
	for _, p := range regexp.MustCompile(`\s*(?:;|&|,\s*and\s+|\s+and\s+|/)\s*`).Split(s, -1) {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, authorname.Form(p))
		}
	}
	return out
}
