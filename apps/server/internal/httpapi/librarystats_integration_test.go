package httpapi_test

import (
	"net/http"
	"path/filepath"
	"testing"

	"github.com/deranjer/ebooker/apps/server/internal/wire"
)

// ADR-0125: library stats count (the fixture also holds two seeded audiobooks, with no genre, date or pages) the titles the caller can see, by genre, format, decade and year, and page band.
func TestLibraryStatsCountVisibleTitles(t *testing.T) {
	r := newReadingEnv(t)
	e := r.e
	epub(t, filepath.Join(r.root, "A", "one.epub"), "Genre One", "Ada Author", "978-0-306-40615-7")
	epub(t, filepath.Join(r.root, "A", "two.epub"), "Genre Two", "Ada Author", "978-1-56619-909-4")
	scanTwice(t, e, r.admin, r.lib)
	set := func(title, field, value string) {
		t.Helper()
		if _, err := e.Pool.Exec(t.Context(), `INSERT INTO edition_metadata_values (edition_id, field, source, value)
			SELECT ed.id, $2, 'user', $3::jsonb FROM editions ed JOIN titles t ON t.id = ed.title_id WHERE t.title = $1
			ON CONFLICT (edition_id, field, source) DO UPDATE SET value = EXCLUDED.value`, title, field, value); err != nil {
			t.Fatal(err)
		}
	}
	set("Genre One", "genres", `["Fantasy", "Adventure"]`)
	set("Genre Two", "genres", `["fantasy"]`)
	set("Genre One", "published", `"1994-05-01"`)
	set("Genre Two", "published", `"1999"`)
	set("Second Volume", "published", `"2003-01-02"`)
	set("Genre One", "page_count", `250`)
	set("Genre Two", "page_count", `1200`)

	get := func(token string) (wire.LibraryStats, int) {
		var st wire.LibraryStats
		resp := e.Do("GET", "/stats/library", token, nil)
		if resp.StatusCode == http.StatusOK {
			resp.JSON(t, &st)
		}
		return st, resp.StatusCode
	}
	st, code := get(r.userA)
	if code != 200 || st.Titles != 5 {
		t.Fatalf("totals: %d %+v", code, st)
	}
	if len(st.Genres) != 2 || st.Genres[0].Label != "Fantasy" || st.Genres[0].Count != 2 || st.Genres[1].Label != "Adventure" || st.Genres[1].Count != 1 ||
		st.GenreCount != 2 || st.WithoutGenre != 3 {
		t.Fatalf("genres: %+v", st)
	}
	if len(st.Formats) != 2 || st.Formats[0].Label != "epub" || st.Formats[0].Count != 3 || st.Formats[1].Label != "audio" || st.Formats[1].Count != 2 {
		t.Fatalf("formats: %+v", st.Formats)
	}
	if len(st.Decades) != 2 || st.Decades[0].Label != "1990s" || st.Decades[0].Count != 2 || st.Decades[1].Label != "2000s" || st.Decades[1].Count != 1 || st.WithoutPublished != 2 {
		t.Fatalf("decades: %+v without %d", st.Decades, st.WithoutPublished)
	}
	if len(st.Years) != 3 || st.Years[0].Year != 1994 || st.Years[2].Year != 2003 {
		t.Fatalf("years: %+v", st.Years)
	}
	if len(st.PageCounts) != 2 || st.PageCounts[0].Label != "200-299" || st.PageCounts[1].Label != "1000 or more" || st.WithoutPageCount != 3 {
		t.Fatalf("pages: %+v without %d", st.PageCounts, st.WithoutPageCount)
	}
	// Without a grant on the library its ebooks drop out; the seeded audiobooks sit in another library.
	if resp := e.Do("DELETE", "/admin/users/"+e.Fix.UserAID.String()+"/libraries/"+r.lib, r.admin, nil); resp.StatusCode != http.StatusNoContent {
		t.Fatalf("revoke: %d %s", resp.StatusCode, resp.Body)
	}
	if st, code := get(r.userA); code != 200 || st.Titles != 2 || len(st.Formats) != 1 || len(st.Genres) != 0 || len(st.Years) != 0 {
		t.Fatalf("after losing the grant: %d %+v", code, st)
	}
	if _, code := get(""); code != http.StatusUnauthorized {
		t.Fatalf("anonymous: %d", code)
	}
}
