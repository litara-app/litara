package httpapi_test

import (
	"net/url"
	"path/filepath"
	"testing"

	"github.com/deranjer/ebooker/apps/server/internal/apitest"
	"github.com/deranjer/ebooker/apps/server/internal/metadata"
	"github.com/deranjer/ebooker/apps/server/internal/wire"
)

// ADR-0155: a matched series list suggests a series for a book filed under none, and its own number for a book filed
// under the series with another one. Nothing is changed, a locked number is never suggested, and an advance copy whose
// title ends in "-eARC" counts as the book the list names.
func TestSeriesSuggestions(t *testing.T) {
	const author = "Eric Writer"
	member := func(n int, title string) metadata.SeriesMember {
		return metadata.SeriesMember{Position: n, Title: title, Authors: []string{author}, Released: "2001"}
	}
	hard := &fakePeople{name: metadata.ProviderHardcover,
		refs: map[string][]metadata.SeriesRef{
			"1635: The Papal Stakes-eARC": {{ID: "9", Name: "Fire"}},
			"1636: Kremlin Games":         {{ID: "9", Name: "Fire"}},
		},
		series: map[string]metadata.SeriesInfo{"9": {Provider: "hardcover", ID: "9", Name: "Fire Universe", PageURL: "https://hardcover.app/series/fire",
			Members: []metadata.SeriesMember{member(1, "1632"), member(13, "1635: The Papal Stakes"), member(18, "1636: Kremlin Games")}}}}
	r := newReadingEnvWith(t, apitest.Options{People: map[string]metadata.PeopleProvider{"hardcover": hard}})
	e := r.e
	epub(t, filepath.Join(r.root, "f", "1.epub"), "1632", author, "")
	epub(t, filepath.Join(r.root, "f", "2.epub"), "1635: The Papal Stakes-eARC", author, "")
	epub(t, filepath.Join(r.root, "f", "3.epub"), "1636: Kremlin Games", author, "")
	scanTwice(t, e, r.admin, r.lib)
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := e.Pool.Exec(t.Context(), sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`UPDATE titles SET series_name = NULL, series_index = 1 WHERE title = '1632'`)
	exec(`UPDATE titles SET series_name = 'Fire', series_index = 2 WHERE title = '1635: The Papal Stakes-eARC'`)
	exec(`UPDATE titles SET series_name = 'Fire', series_index = 18 WHERE title = '1636: Kremlin Games'`)
	exec(`UPDATE library_config SET online_lookup = true WHERE library_id = $1`, r.lib)
	exec(`INSERT INTO metadata_settings (provider_order) VALUES ($1) ON CONFLICT (id) DO UPDATE SET provider_order = $1`, []string{"hardcover"})
	if _, err := e.Reading.MatchDueSeries(t.Context()); err != nil {
		t.Fatal(err)
	}
	q := "?name=" + url.QueryEscape("Fire")
	var m wire.MissingBooks
	e.Do("GET", "/series/missing"+q, r.userA, nil).JSON(t, &m)
	if m.Match == nil || len(m.Items) != 0 {
		t.Fatalf("every listed book is owned, the eARC and the unfiled one too: %+v", m)
	}
	titleID := func(title string) string {
		t.Helper()
		var id string
		if err := e.Pool.QueryRow(t.Context(), `SELECT id::text FROM titles WHERE title = $1`, title).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	suggestions := func(path string) []wire.SeriesSuggestion {
		t.Helper()
		var s wire.SeriesSuggestions
		e.Do("GET", path, r.userA, nil).JSON(t, &s)
		return s.Items
	}
	// A book filed under no series is offered the matched series, under the library's name for it.
	if s := suggestions("/titles/" + titleID("1632") + "/series-suggestions"); len(s) != 1 || s[0].Kind != "series" || s[0].Series != "Fire" ||
		s[0].Number != 1 || s[0].ProviderSeries != "Fire Universe" || s[0].Provider != "hardcover" {
		t.Fatalf("1632: %+v", s)
	}
	// A book whose number differs from the list's is offered the list's number; one that agrees is offered nothing.
	if s := suggestions("/titles/" + titleID("1635: The Papal Stakes-eARC") + "/series-suggestions"); len(s) != 1 || s[0].Kind != "number" ||
		s[0].Number != 13 || s[0].CurrentNumber == nil || *s[0].CurrentNumber != 2 {
		t.Fatalf("papal stakes: %+v", s)
	}
	if s := suggestions("/titles/" + titleID("1636: Kremlin Games") + "/series-suggestions"); len(s) != 0 {
		t.Fatalf("kremlin games agrees: %+v", s)
	}
	if s := suggestions("/series/number-suggestions" + q); len(s) != 1 || s[0].Title != "1635: The Papal Stakes-eARC" || s[0].Number != 13 {
		t.Fatalf("series page: %+v", s)
	}
	// Suggestions change nothing.
	var idx float64
	if err := e.Pool.QueryRow(t.Context(), `SELECT series_index FROM titles WHERE title = '1635: The Papal Stakes-eARC'`).Scan(&idx); err != nil || idx != 2 {
		t.Fatalf("number changed: %v %v", idx, err)
	}
	// A number a person locked is never suggested.
	exec(`INSERT INTO edition_metadata_values (edition_id, field, source, value, locked)
		SELECT e.id, 'series_index', 'user', '2', true FROM editions e JOIN titles t ON t.id = e.title_id WHERE t.title = '1635: The Papal Stakes-eARC'`)
	if s := suggestions("/series/number-suggestions" + q); len(s) != 0 {
		t.Fatalf("locked number suggested: %+v", s)
	}
}
