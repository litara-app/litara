package httpapi_test

import (
	"net/http"
	"net/url"
	"path/filepath"
	"testing"

	"github.com/deranjer/ebooker/apps/server/internal/apitest"
	"github.com/deranjer/ebooker/apps/server/internal/metadata"
	"github.com/deranjer/ebooker/apps/server/internal/wire"
)

// ADR-0150: unmatched series are matched in the background when exactly one online series their books are in has the
// series' name; otherwise they wait for an administrator. A book in several online series matches the one its file
// names.
func TestSeriesAutoMatch(t *testing.T) {
	const author = "Eve Writer"
	member := func(n int, title string) metadata.SeriesMember {
		return metadata.SeriesMember{Position: n, Title: title, Authors: []string{author}, Released: "2010"}
	}
	hard := &fakePeople{name: metadata.ProviderHardcover,
		refs: map[string][]metadata.SeriesRef{
			// Two books in "The Long Road", the second also in an umbrella series.
			"Road One": {{ID: "1", Name: "The Long Road"}},
			"Road Two": {{ID: "1", Name: "The Long Road"}, {ID: "2", Name: "Roadverse"}},
			// One book in three online series; its file says "Shards".
			"Eastern Front": {{ID: "3", Name: "Main Line"}, {ID: "4", Name: "Shards"}, {ID: "5", Name: "Shards Universe"}},
			// A book whose online series has another name.
			"Odd Book": {{ID: "6", Name: "Something Else"}},
		},
		series: map[string]metadata.SeriesInfo{
			"1": {Provider: "hardcover", ID: "1", Name: "The Long Road", PageURL: "https://hardcover.app/series/road", Description: "Roads.", Status: "ongoing",
				Members: []metadata.SeriesMember{member(1, "Road One"), member(2, "Road Two"), member(3, "Road Three")}},
			"4": {Provider: "hardcover", ID: "4", Name: "Shards", PageURL: "https://hardcover.app/series/shards",
				Members: []metadata.SeriesMember{member(11, "Before"), member(12, "Eastern Front")}},
		}}
	r := newReadingEnvWith(t, apitest.Options{People: map[string]metadata.PeopleProvider{"hardcover": hard}})
	e := r.e
	epub(t, filepath.Join(r.root, "a", "1.epub"), "Road One", author, "")
	epub(t, filepath.Join(r.root, "a", "2.epub"), "Road Two", author, "")
	epub(t, filepath.Join(r.root, "b", "1.epub"), "Eastern Front", author, "")
	epub(t, filepath.Join(r.root, "c", "1.epub"), "Odd Book", author, "")
	scanTwice(t, e, r.admin, r.lib)
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := e.Pool.Exec(t.Context(), sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`UPDATE titles SET series_name = 'Long Road', series_index = 1 WHERE title = 'Road One'`)
	exec(`UPDATE titles SET series_name = 'Long Road', series_index = 2 WHERE title = 'Road Two'`)
	exec(`UPDATE titles SET series_name = 'Shards', series_index = 12 WHERE title = 'Eastern Front'`)
	exec(`UPDATE titles SET series_name = 'Odd', series_index = 1 WHERE title = 'Odd Book'`)

	// Nothing is looked up while no library has online lookups on.
	if n, err := e.Reading.RunSeriesTick(t.Context()); err != nil || n != 0 || hard.calls.Load() != 0 {
		t.Fatalf("lookups off: %d %v %d", n, err, hard.calls.Load())
	}
	exec(`UPDATE library_config SET online_lookup = true WHERE library_id = $1`, r.lib)
	exec(`INSERT INTO metadata_settings (provider_order) VALUES ($1) ON CONFLICT (id) DO UPDATE SET provider_order = $1`, []string{"hardcover"})
	ctx := t.Context()
	if n, err := e.Reading.MatchDueSeries(ctx); err != nil || n < 3 { // the shared fixture's series too
		t.Fatalf("lookups: %d %v", n, err)
	}

	q := func(name string) string { return "?name=" + url.QueryEscape(name) }
	missing := func(name string) wire.MissingBooks {
		var m wire.MissingBooks
		e.Do("GET", "/series/missing"+q(name), r.userA, nil).JSON(t, &m)
		return m
	}
	// "Long Road" is "The Long Road" online: two books agree and the name matches, though one is also in "Roadverse".
	if m := missing("Long Road"); m.Match == nil || m.Match.Name != "The Long Road" || len(m.Items) != 1 || m.Items[0].Number != 3 {
		t.Fatalf("long road: %+v", m)
	}
	var details wire.DirectoryDetails
	e.Do("GET", "/series/details"+q("Long Road"), r.userA, nil).JSON(t, &details)
	if details.Match == nil || string(details.Fields[0].Value.Raw) != `"Roads."` {
		t.Fatalf("an automatic match fills empty fields: %+v", details)
	}
	// The one book of "Shards" is in three online series; the one named Shards is taken.
	if m := missing("Shards"); m.Match == nil || m.Match.Name != "Shards" || len(m.Items) != 1 || m.Items[0].Number != 11 {
		t.Fatalf("shards: %+v", m)
	}
	// "Odd" waits for a person, with what was found.
	var list wire.SeriesToConfirmList
	if resp := e.Do("GET", "/series/to-confirm", r.userA, nil); resp.StatusCode != http.StatusForbidden {
		t.Fatalf("to-confirm as a reader: %d", resp.StatusCode)
	}
	e.Do("GET", "/series/to-confirm", r.admin, nil).JSON(t, &list)
	if len(list.Items) != 1 || list.Items[0].Name != "Odd" || len(list.Items[0].Found) != 1 || list.Items[0].Found[0].Name != "Something Else" || list.Items[0].Reason == "" {
		t.Fatalf("to confirm: %+v", list)
	}
	// Nothing is due again soon, and a dismissed series leaves the list.
	if n, _ := e.Reading.MatchDueSeries(ctx); n != 0 {
		t.Fatalf("looked up again at once: %d", n)
	}
	if resp := e.Do("POST", "/series/to-confirm/dismiss"+q("Odd"), r.admin, nil); resp.StatusCode != http.StatusNoContent {
		t.Fatalf("dismiss: %d %s", resp.StatusCode, resp.Body)
	}
	e.Do("GET", "/series/to-confirm", r.admin, nil).JSON(t, &list)
	if len(list.Items) != 0 {
		t.Fatalf("after dismissing: %+v", list)
	}
	// A match an administrator removes is not made again automatically.
	resp := e.Do("PATCH", "/series/details"+q("Shards"), r.admin, map[string]any{"operationId": "6f1f1c1e-0000-4000-8000-000000000001", "baseRevision": "1",
		"changes": []map[string]any{{"field": "match", "action": "reset"}}})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("remove match: %d %s", resp.StatusCode, resp.Body)
	}
	exec(`UPDATE series_match_attempts SET next_attempt_at = now() - interval '1 day' WHERE name_key IN ('shards', 'odd')`)
	if n, _ := e.Reading.MatchDueSeries(ctx); n != 0 {
		t.Fatalf("a removed or dismissed series was looked up again: %d", n)
	}
}

// ADR-0151: with no Hardcover token, Open Library alone matches a series when the library lists it.
func TestSeriesAutoMatchOpenLibraryOnly(t *testing.T) {
	const author = "Eve Writer"
	ol := &fakePeople{name: metadata.ProviderOpenLibrary,
		refs: map[string][]metadata.SeriesRef{"Lone One": {{ID: "OL1L", Name: "Lone Series"}}, "Lone Two": {{ID: "OL1L", Name: "Lone Series"}}},
		series: map[string]metadata.SeriesInfo{"OL1L": {Provider: "open_library", ID: "OL1L", Name: "Lone Series", PageURL: "https://openlibrary.org/series/OL1L",
			Members: []metadata.SeriesMember{
				{Position: 1, Title: "Lone One", Authors: []string{author}, Released: "2001"},
				{Position: 2, Title: "Lone Two", Authors: []string{author}, Released: "2003"},
				{Position: 3, Title: "Lone Three", Authors: []string{author}, Released: "2005"}}}}}
	r := newReadingEnvWith(t, apitest.Options{People: map[string]metadata.PeopleProvider{"open_library": ol}})
	e := r.e
	epub(t, filepath.Join(r.root, "ol", "1.epub"), "Lone One", author, "")
	epub(t, filepath.Join(r.root, "ol", "2.epub"), "Lone Two", author, "")
	scanTwice(t, e, r.admin, r.lib)
	for _, sql := range []string{
		`UPDATE titles SET series_name = 'Lone Series', series_index = 1 WHERE title = 'Lone One'`,
		`UPDATE titles SET series_name = 'Lone Series', series_index = 2 WHERE title = 'Lone Two'`,
	} {
		if _, err := e.Pool.Exec(t.Context(), sql); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := e.Pool.Exec(t.Context(), `UPDATE library_config SET online_lookup = true WHERE library_id = $1`, r.lib); err != nil {
		t.Fatal(err)
	}
	if _, err := e.Pool.Exec(t.Context(), `INSERT INTO metadata_settings (provider_order) VALUES ($1) ON CONFLICT (id) DO UPDATE SET provider_order = $1`, []string{"open_library"}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.Reading.MatchDueSeries(t.Context()); err != nil {
		t.Fatal(err)
	}
	var m wire.MissingBooks
	e.Do("GET", "/series/missing?name="+url.QueryEscape("Lone Series"), r.userA, nil).JSON(t, &m)
	if m.Match == nil || m.Match.Provider != "open_library" || len(m.Items) != 1 || m.Items[0].Number != 3 {
		t.Fatalf("open library match: %+v", m)
	}
}
