// Package metadata resolves field values from competing sources with explicit
// precedence and provenance (ADR-0047/0060): protected user edits and clears,
// then an associated sidecar, then embedded values, then provider gap-filling.
package metadata

import (
	"bytes"
	"encoding/json"
	"sort"
)

// Fields that can be edited and resolved.
const (
	FieldTitle       = "title"
	FieldAuthors     = "authors"
	FieldSeriesName  = "series_name"
	FieldSeriesIndex = "series_index"
	FieldNarrators   = "narrators"
	// Descriptive fields shared by ebooks and audiobooks (ADR-0081). They are stored as metadata values only and resolved when read.
	FieldPublisher   = "publisher"
	FieldPublished   = "published"
	FieldISBN        = "isbn"
	FieldDescription = "description"
	// Edition-only fields a sidecar may also carry for an ebook.
	FieldLanguage  = "language"
	FieldTags      = "tags"
	FieldPageCount = "page_count"
	// Further descriptive edition fields. Identifiers are provider record ids kept so a record can be found again.
	FieldSubtitle          = "subtitle"
	FieldGenres            = "genres"
	FieldMoods             = "moods"
	FieldAgeRating         = "age_rating"
	FieldASIN              = "asin"
	FieldOpenLibraryID     = "open_library_id"
	FieldGoogleBooksID     = "google_books_id"
	FieldHardcoverID       = "hardcover_id"
	FieldGoodreadsID       = "goodreads_id"
	FieldPublicRating      = "public_rating"
	FieldPublicRatingCount = "public_rating_count"
)

// Sources, highest precedence first.
const (
	SourceUser = "user"
	// SourceScan is a value a full metadata scan put over one from the file or a sidecar, because a field rule allows
	// it (ADR-0133).
	SourceScan     = "scan"
	SourceSidecar  = "sidecar"
	SourceEmbedded = "embedded"
	SourceProvider = "provider"
	// SourceFilename is the computed lowest fallback (never stored).
	SourceFilename = "filename"
)

var rank = map[string]int{SourceUser: 0, SourceScan: 1, SourceSidecar: 2, SourceEmbedded: 3, SourceProvider: 4, SourceFilename: 5}

// SubjectKind returns which row owns a field.
func SubjectKind(field string) string {
	if field == FieldNarrators {
		return "recording"
	}
	return "title"
}

// Valid reports whether field is editable.
func Valid(field string) bool {
	switch field {
	case FieldTitle, FieldAuthors, FieldSeriesName, FieldSeriesIndex, FieldNarrators, FieldPublisher, FieldPublished, FieldISBN, FieldDescription:
		return true
	}
	return false
}

// Value is one source's value for a field. A nil Raw is "no value".
type Value struct {
	Field          string
	Source         string
	Raw            json.RawMessage
	ProtectedClear bool
	// Locked marks a user value the person locked (ADR-0097).
	Locked bool
}

// Effective is the winning value for a field and the provenance behind it.
type Effective struct {
	Field     string          `json:"field"`
	Source    string          `json:"source"`
	Raw       json.RawMessage `json:"value"`
	Cleared   bool            `json:"cleared"`
	Locked    bool            `json:"locked"`
	Conflicts []Conflict      `json:"conflicts,omitempty"`
}

// Conflict records a lower-precedence value that disagrees with the winner.
type Conflict struct {
	Source string          `json:"source"`
	Raw    json.RawMessage `json:"value"`
}

func present(v Value) bool {
	return v.ProtectedClear || len(bytes.TrimSpace(v.Raw)) > 0 && string(bytes.TrimSpace(v.Raw)) != "null"
}

// canonical makes equal JSON compare equal regardless of spacing/key order.
func canonical(raw json.RawMessage) string {
	var v any
	if json.Unmarshal(raw, &v) != nil {
		return string(raw)
	}
	b, _ := json.Marshal(v)
	return string(b)
}

// Resolve picks the winner per field. A protected clear wins and yields an
// empty value that lower sources can never refill (ADR-0047). Provider values
// only fill a field that no other source provided.
func Resolve(values []Value) map[string]Effective {
	byField := map[string][]Value{}
	for _, v := range values {
		if present(v) {
			byField[v.Field] = append(byField[v.Field], v)
		}
	}
	out := map[string]Effective{}
	for f, vs := range byField {
		sort.SliceStable(vs, func(i, j int) bool { return rank[vs[i].Source] < rank[vs[j].Source] })
		win := vs[0]
		e := Effective{Field: f, Source: win.Source, Raw: win.Raw, Cleared: win.ProtectedClear, Locked: win.Locked}
		if win.ProtectedClear {
			e.Raw = nil
		}
		for _, o := range vs[1:] {
			if win.ProtectedClear || canonical(o.Raw) != canonical(win.Raw) {
				e.Conflicts = append(e.Conflicts, Conflict{Source: o.Source, Raw: o.Raw})
			}
		}
		out[f] = e
	}
	return out
}
