package httpapi_test

import (
	"encoding/json"
	"net/http"
	"net/url"
	"path/filepath"
	"testing"

	"github.com/google/uuid"

	"github.com/deranjer/ebooker/apps/server/internal/wire"
)

// ADR-0185: an administrator sees likely duplicate series, merges one into another (each book gets the new name as an
// edit on its files), the old name is remembered for books added later, a remembered name can be forgotten, and a
// series can be renamed to a new name.
func TestSeriesMergeAndRename(t *testing.T) {
	r := newReadingEnv(t)
	e := r.e
	epub(t, filepath.Join(r.root, "C", "time.epub"), "Children of Time", "Adrian Tchaikovsky", "978-0-306-40615-7")
	epub(t, filepath.Join(r.root, "C", "ruin.epub"), "Children of Ruin", "Adrian Tchaikovsky", "978-1-56619-909-4")
	epub(t, filepath.Join(r.root, "C", "memory.epub"), "Children of Memory", "Adrian Tchaikovsky", "978-0-13-468599-1")
	scanTwice(t, e, r.admin, r.lib)
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := e.Pool.Exec(t.Context(), sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`UPDATE titles SET series_name = 'Children of Time', series_index = 1 WHERE title = 'Children of Time'`)
	exec(`UPDATE titles SET series_name = 'Children of Time', series_index = 2 WHERE title = 'Children of Ruin'`)
	exec(`UPDATE titles SET series_name = 'The Children of Time Novels', series_index = 3 WHERE title = 'Children of Memory'`)
	var memory string
	if err := e.Pool.QueryRow(t.Context(), `SELECT id::text FROM titles WHERE title = 'Children of Memory'`).Scan(&memory); err != nil {
		t.Fatal(err)
	}
	// Filed under the right name as a further series, the duplicate "also in" goes away once it is the main one.
	exec(`INSERT INTO title_also_in (title_id, series_name, series_index) VALUES ($1, 'Children of Time', 3)`, memory)
	q := func(n string) string { return "?name=" + url.QueryEscape(n) }

	var dups wire.SeriesDuplicates
	e.Do("GET", "/series/duplicates"+q("The Children of Time Novels"), r.admin, nil).JSON(t, &dups)
	if len(dups.Items) != 1 || dups.Items[0].Name != "Children of Time" || dups.Items[0].Titles != 2 {
		t.Fatalf("duplicates: %+v", dups)
	}
	if resp := e.Do("GET", "/series/duplicates"+q("Children of Time"), r.userA, nil); resp.StatusCode != http.StatusForbidden {
		t.Fatalf("reader duplicates: %d", resp.StatusCode)
	}
	merge := func(from, into string) (wire.SeriesMergeResult, int) {
		t.Helper()
		var out wire.SeriesMergeResult
		resp := e.Do("POST", "/series/merge", r.admin, map[string]any{"operationId": uuid.NewString(), "from": from, "into": into})
		if resp.StatusCode == http.StatusOK {
			resp.JSON(t, &out)
		}
		return out, resp.StatusCode
	}
	// "children of time" is written the way the library writes it.
	res, code := merge("The Children of Time Novels", "children of time")
	if code != http.StatusOK || res.Moved != 1 || res.Series.Name != "Children of Time" || len(res.Series.MergedNames) != 1 || res.Series.MergedNames[0] != "The Children of Time Novels" {
		t.Fatalf("merge: %d %+v", code, res)
	}
	var main string
	var idx float64
	if err := e.Pool.QueryRow(t.Context(), `SELECT series_name, series_index FROM titles WHERE id = $1`, memory).Scan(&main, &idx); err != nil || main != "Children of Time" || idx != 3 {
		t.Fatalf("moved title: %q %v %v", main, idx, err)
	}
	// The new name is an edit on the book's edition, so a rescan keeps it.
	var edited json.RawMessage
	if err := e.Pool.QueryRow(t.Context(), `SELECT v.value FROM edition_metadata_values v JOIN editions ed ON ed.id = v.edition_id
		WHERE ed.title_id = $1 AND v.field = 'series_name' AND v.source = 'user'`, memory).Scan(&edited); err != nil || string(edited) != `"Children of Time"` {
		t.Fatalf("edition edit: %s %v", edited, err)
	}
	var also wire.TitleAlsoIn
	e.Do("GET", "/titles/"+memory+"/also-in", r.admin, nil).JSON(t, &also)
	if also.Main == nil || also.Main.Series != "Children of Time" || len(also.Items) != 0 {
		t.Fatalf("also in after merge: %+v", also)
	}
	// A book that arrives under the old name joins the series it was merged into.
	exec(`UPDATE titles SET series_name = 'the children of time novels' WHERE title = 'Children of Ruin'`)
	if err := e.Pool.QueryRow(t.Context(), `SELECT series_name FROM titles WHERE title = 'Children of Ruin'`).Scan(&main); err != nil || main != "Children of Time" {
		t.Fatalf("remembered name: %q %v", main, err)
	}
	// Forgetting the name stops that; books already moved stay.
	var det wire.DirectoryDetails
	resp := e.Do("POST", "/series/forget-name"+q("Children of Time"), r.admin, map[string]any{"operationId": uuid.NewString(), "name": "The Children of Time Novels"})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("forget: %d %s", resp.StatusCode, resp.Body)
	}
	resp.JSON(t, &det)
	if len(det.MergedNames) != 0 {
		t.Fatalf("after forgetting: %+v", det)
	}
	// Renaming to a new name moves every book; renaming to the same name is refused; readers cannot rename.
	if _, code := merge("Children of Time", "Children of Time"); code != http.StatusUnprocessableEntity {
		t.Fatalf("same name: %d", code)
	}
	if resp := e.Do("POST", "/series/merge", r.userA, map[string]any{"operationId": uuid.NewString(), "from": "Children of Time", "into": "Ruin"}); resp.StatusCode != http.StatusForbidden {
		t.Fatalf("reader merge: %d", resp.StatusCode)
	}
	res, code = merge("Children of Time", "  Children  of Time   Saga ")
	if code != http.StatusOK || res.Moved != 3 || res.Series.Name != "Children of Time Saga" {
		t.Fatalf("rename: %d %+v", code, res)
	}
	// A locked series is left alone.
	exec(`UPDATE edition_metadata_values SET locked = true WHERE field = 'series_name' AND source = 'user' AND edition_id IN (SELECT id FROM editions WHERE title_id = $1)`, memory)
	res, code = merge("Children of Time Saga", "Children of Time")
	if code != http.StatusOK || res.Moved != 2 || len(res.LockedTitles) != 1 || res.LockedTitles[0] != "Children of Memory" || len(res.Series.MergedNames) != 0 {
		t.Fatalf("locked: %d %+v", code, res)
	}
}
