package httpapi_test

import (
	"net/http"
	"net/url"
	"path/filepath"
	"testing"

	"github.com/google/uuid"

	"github.com/deranjer/ebooker/apps/server/internal/apitest"
	"github.com/deranjer/ebooker/apps/server/internal/db/sqlcgen"
	"github.com/deranjer/ebooker/apps/server/internal/metadata"
	"github.com/deranjer/ebooker/apps/server/internal/wire"
)

// ADR-0164: a book keeps one main series and can be filed under further series. Other matched series that list it are
// offered as further series, their list can be previewed, and a further series' page can find the book.
func TestTitleAlsoIn(t *testing.T) {
	const author = "Eric Writer"
	member := func(n int, title string) metadata.SeriesMember {
		return metadata.SeriesMember{Position: n, Title: title, Authors: []string{author}, Released: "2001"}
	}
	hard := &fakePeople{name: metadata.ProviderHardcover,
		refs: map[string][]metadata.SeriesRef{
			"1632":              {{ID: "9", Name: "Fire"}, {ID: "8", Name: "Shards"}},
			"1634: Baltic War":  {{ID: "9", Name: "Fire"}, {ID: "8", Name: "Shards"}},
			"Time Spike":        {{ID: "8", Name: "Shards"}},
			"The Rivers of War": {{ID: "8", Name: "Shards"}},
		},
		series: map[string]metadata.SeriesInfo{
			"9": {Provider: "hardcover", ID: "9", Name: "Fire", PageURL: "https://hardcover.app/series/fire",
				Members: []metadata.SeriesMember{member(1, "1632"), member(3, "1634: Baltic War")}},
			"8": {Provider: "hardcover", ID: "8", Name: "Shards", PageURL: "https://hardcover.app/series/shards",
				Members: []metadata.SeriesMember{member(1, "1632"), member(2, "1634: Baltic War"), member(3, "Time Spike"), member(4, "The Rivers of War"), member(5, "Unowned")}},
		}}
	r := newReadingEnvWith(t, apitest.Options{People: map[string]metadata.PeopleProvider{"hardcover": hard}})
	e := r.e
	for i, title := range []string{"1632", "1634: Baltic War", "Time Spike", "The Rivers of War"} {
		epub(t, filepath.Join(r.root, "f", string(rune('a'+i))+".epub"), title, author, "")
	}
	scanTwice(t, e, r.admin, r.lib)
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := e.Pool.Exec(t.Context(), sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`UPDATE titles SET series_name = 'Fire', series_index = 1 WHERE title = '1632'`)
	exec(`UPDATE titles SET series_name = 'Fire', series_index = 3 WHERE title = '1634: Baltic War'`)
	exec(`UPDATE titles SET series_name = 'Shards', series_index = 3 WHERE title = 'Time Spike'`)
	exec(`UPDATE titles SET series_name = 'Shards', series_index = 4 WHERE title = 'The Rivers of War'`)
	exec(`UPDATE library_config SET online_lookup = true WHERE library_id = $1`, r.lib)
	exec(`INSERT INTO metadata_settings (provider_order) VALUES ($1) ON CONFLICT (id) DO UPDATE SET provider_order = $1`, []string{"hardcover"})
	if _, err := e.Reading.MatchDueSeries(t.Context()); err != nil {
		t.Fatal(err)
	}
	var baltic string
	if err := e.Pool.QueryRow(t.Context(), `SELECT id::text FROM titles WHERE title = '1634: Baltic War'`).Scan(&baltic); err != nil {
		t.Fatal(err)
	}
	q := func(name string) string { return "?name=" + url.QueryEscape(name) }
	suggestions := func() []wire.SeriesSuggestion {
		t.Helper()
		var s wire.SeriesSuggestions
		e.Do("GET", "/titles/"+baltic+"/series-suggestions", r.admin, nil).JSON(t, &s)
		return s.Items
	}
	// Filed under Fire, the book is offered Shards as a further series, with Shards' number.
	if s := suggestions(); len(s) != 1 || s[0].Kind != "series" || s[0].AddAs != "also_in" || s[0].Series != "Shards" || s[0].Number != 2 {
		t.Fatalf("suggestions: %+v", s)
	}
	// The Shards list can be previewed, with what the library has.
	var list wire.MatchedSeriesList
	e.Do("GET", "/series/matched-list"+q("shards"), r.userA, nil).JSON(t, &list)
	if list.Series != "Shards" || list.Match == nil || len(list.Items) != 5 || !list.Items[1].Owned || !list.Items[2].Owned || list.Items[4].Owned {
		t.Fatalf("matched list: %+v", list)
	}
	// Only administrators file books; the main series cannot also be a further one.
	put := func(user string, body any) apitest.Response {
		t.Helper()
		return e.Do("PUT", "/titles/"+baltic+"/also-in", user, body)
	}
	if resp := put(r.userA, map[string]any{"series": "Shards", "number": 2}); resp.StatusCode != http.StatusForbidden {
		t.Fatalf("reader: %d", resp.StatusCode)
	}
	if resp := put(r.admin, map[string]any{"series": "fire", "number": 2}); resp.StatusCode < 400 || resp.StatusCode >= 500 {
		t.Fatalf("main series as further series: %d", resp.StatusCode)
	}
	var also wire.TitleAlsoIn
	put(r.admin, map[string]any{"series": "shards", "number": 2}).JSON(t, &also)
	if len(also.Items) != 1 || also.Items[0].Series != "Shards" || also.Items[0].Number == nil || *also.Items[0].Number != 2 {
		t.Fatalf("added: %+v", also)
	}
	// The main series is untouched, the suggestion is gone, and Shards' page finds the book.
	var main string
	if err := e.Pool.QueryRow(t.Context(), `SELECT series_name FROM titles WHERE id = $1`, baltic).Scan(&main); err != nil || main != "Fire" {
		t.Fatalf("main series: %q %v", main, err)
	}
	if s := suggestions(); len(s) != 0 {
		t.Fatalf("suggestions after adding: %+v", s)
	}
	var books wire.SeriesAlsoIn
	e.Do("GET", "/series/also-in"+q("Shards"), r.userA, nil).JSON(t, &books)
	if len(books.Items) != 1 || books.Items[0].TitleID != baltic || books.Items[0].MainSeries == nil || *books.Items[0].MainSeries != "Fire" {
		t.Fatalf("series also-in: %+v", books)
	}
	e.Do("GET", "/titles/"+baltic+"/also-in", r.userA, nil).JSON(t, &also)
	if len(also.Items) != 1 {
		t.Fatalf("reader sees: %+v", also)
	}
	e.Do("DELETE", "/titles/"+baltic+"/also-in"+q("SHARDS"), r.admin, nil).JSON(t, &also)
	if len(also.Items) != 0 {
		t.Fatalf("after removing: %+v", also)
	}
	if resp := e.Do("DELETE", "/titles/"+baltic+"/also-in"+q("Shards"), r.admin, nil); resp.StatusCode != http.StatusNotFound {
		t.Fatalf("remove again: %d", resp.StatusCode)
	}
	// A further series that becomes the main one is no longer listed as a further one (ADR-0182).
	put(r.admin, map[string]any{"series": "Shards", "number": 2}).JSON(t, &also)
	shards := "Shards"
	if err := sqlcgen.New(e.Pool).UpdateTitleFields(t.Context(), sqlcgen.UpdateTitleFieldsParams{ID: uuid.MustParse(baltic), Title: "Baltic War",
		Authors: []string{}, SeriesName: &shards}); err != nil {
		t.Fatal(err)
	}
	e.Do("GET", "/titles/"+baltic+"/also-in", r.admin, nil).JSON(t, &also)
	if also.Main == nil || also.Main.Series != "Shards" || len(also.Items) != 0 {
		t.Fatalf("after promoting: %+v", also)
	}
}
