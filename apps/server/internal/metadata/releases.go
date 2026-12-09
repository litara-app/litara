package metadata

import (
	"context"
	"encoding/json"
	"sort"
	"strconv"
	"strings"
)

// Author releases for the Coming soon page (ADR-0150 point 7). Only author names and a date are sent.

// Release is a book a provider lists for an author, released on or after the date asked for, or announced.
type Release struct {
	Provider       string
	ID             string
	Title          string
	Authors        []string
	Released       string // YYYY-MM-DD
	CoverURL       string
	PageURL        string
	SeriesName     string
	SeriesPosition int // 0 when the book is not a whole-numbered main book of a series
}

// ReleaseProvider lists the recent and coming books of several authors in one request.
type ReleaseProvider interface {
	Name() string
	AuthorReleases(ctx context.Context, names []string, from string) ([]Release, error)
}

// MaxReleaseAuthors is how many authors one release request asks about.
const MaxReleaseAuthors = 25

const maxReleases = 250

const hardcoverReleasesQuery = `query($names: [String!]!, $from: date!) {
  books(where: {release_date: {_gte: $from}, canonical_id: {_is_null: true}, contributions: {author: {name: {_in: $names}}}},
        order_by: {release_date: asc}, limit: 250) {
    id title slug release_date cached_image
    contributions { author { name } }
    book_series { position series { name } }
  }
}`

// AuthorReleases asks Hardcover for books by any of the named authors released on or after from (YYYY-MM-DD). Names are
// matched exactly as Hardcover spells them, so a library's "Last, First" name is sent in "First Last" form by the caller.
func (h Hardcover) AuthorReleases(ctx context.Context, names []string, from string) ([]Release, error) {
	if len(names) == 0 {
		return []Release{}, nil
	}
	if len(names) > MaxReleaseAuthors {
		names = names[:MaxReleaseAuthors]
	}
	var data struct {
		Books []struct {
			ID            int             `json:"id"`
			Title         string          `json:"title"`
			Slug          string          `json:"slug"`
			ReleaseDate   string          `json:"release_date"`
			CachedImage   json.RawMessage `json:"cached_image"`
			Contributions []struct {
				Author *struct{ Name string } `json:"author"`
			} `json:"contributions"`
			BookSeries []struct {
				Position *float64               `json:"position"`
				Series   *struct{ Name string } `json:"series"`
			} `json:"book_series"`
		} `json:"books"`
	}
	if err := h.query(ctx, hardcoverReleasesQuery, map[string]any{"names": names, "from": from}, &data); err != nil {
		return nil, err
	}
	out := []Release{}
	seen := map[int]bool{}
	for _, b := range data.Books {
		if seen[b.ID] || strings.TrimSpace(b.Title) == "" || len(b.ReleaseDate) != 10 || !publishedRe.MatchString(b.ReleaseDate) {
			continue
		}
		seen[b.ID] = true
		r := Release{Provider: ProviderHardcover, ID: strconv.Itoa(b.ID), Title: clip(b.Title, 512), Released: b.ReleaseDate,
			CoverURL: cachedImageURL(b.CachedImage), PageURL: hardcoverPage("books", b.Slug), Authors: []string{}}
		for _, c := range b.Contributions {
			if c.Author != nil {
				r.Authors = append(r.Authors, c.Author.Name)
			}
		}
		if r.Authors = cleanList(r.Authors, 5); r.Authors == nil {
			r.Authors = []string{}
		}
		// The first whole-numbered series it belongs to names it; a book only in other series shows without one.
		for _, s := range b.BookSeries {
			if s.Series == nil || s.Position == nil || strings.TrimSpace(s.Series.Name) == "" {
				continue
			}
			if n, whole := wholeNumber(*s.Position); whole && n >= 1 {
				r.SeriesName, r.SeriesPosition = clip(s.Series.Name, 512), n
				break
			}
		}
		out = append(out, r)
		if len(out) == maxReleases {
			break
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Released < out[j].Released })
	return out, nil
}
