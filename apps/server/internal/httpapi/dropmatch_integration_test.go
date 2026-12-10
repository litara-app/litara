package httpapi_test

import (
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"testing"

	"github.com/google/uuid"

	"github.com/deranjer/ebooker/apps/server/internal/apitest"
	"github.com/deranjer/ebooker/apps/server/internal/metadata"
	"github.com/deranjer/ebooker/apps/server/internal/seed"
	"github.com/deranjer/ebooker/apps/server/internal/wire"
)

func dropFile(t *testing.T, bd wire.BookDrop, rel string) wire.BookDropFile {
	t.Helper()
	for _, f := range bd.Files {
		if f.Path == rel {
			return f
		}
	}
	t.Fatalf("%s is not in the drop listing", rel)
	return wire.BookDropFile{}
}

// ADR-0161: each drop file has search terms read from it that an administrator can change; auto-match keeps only
// clear matches; a person can choose a result; and the match is applied to the book once the import lands.
func TestBookDropMatchingOverHTTP(t *testing.T) {
	au := &fakeProvider{name: metadata.ProviderAudnexus, matches: []metadata.Match{{Provider: metadata.ProviderAudnexus, ID: "B0DROP0001",
		Fields: metadata.Fields{"title": raw("Dropped"), "authors": raw([]string{"Someone"}), "narrators": raw([]string{"A Narrator"})}}}}
	e := apitest.New(t, apitest.Options{Providers: map[string]metadata.Provider{au.name: au}})
	root, _ := filepath.Abs(t.TempDir())
	drop := e.BookDrop.Root
	admin := e.Login(seed.AdminName, "cli").AccessToken
	user := e.Login(seed.UserAName, "phone").AccessToken
	lib := setupLibrary(t, e, admin, root).Library.ID
	status(t, e.Do("PUT", "/admin/book-drop-settings", admin, wire.BookDropSettingsWrite{Enabled: true}), 200, "")

	audioAt(t, filepath.Join(drop, "a.mp3"), 440, "album", "Dropped", "artist", "Someone")
	audioAt(t, filepath.Join(drop, "b.mp3"), 550, "album", "Other Book", "artist", "Else")
	if err := os.WriteFile(filepath.Join(drop, "Jane Doe - A Quiet Book.pdf"), []byte("%PDF-1.4"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{"a.mp3", "b.mp3", "Jane Doe - A Quiet Book.pdf"} {
		aged(t, filepath.Join(drop, n))
	}

	// The terms come from the file's tags, or from its name.
	var bd wire.BookDrop
	e.Do("GET", "/admin/book-drop", admin, nil).JSON(t, &bd)
	a := dropFile(t, bd, "a.mp3")
	if a.Search == nil || a.Search.Title != "Dropped" || len(a.Search.Authors) != 1 || a.Search.Authors[0] != "Someone" || a.Search.From != "file" {
		t.Fatalf("terms from the file: %+v", a.Search)
	}
	if a.Match == nil || a.Match.State != "none" {
		t.Fatalf("not looked up yet: %+v", a.Match)
	}
	pdf := dropFile(t, bd, "Jane Doe - A Quiet Book.pdf")
	if pdf.Search == nil || pdf.Search.Title != "A Quiet Book" || len(pdf.Search.Authors) != 1 || pdf.Search.Authors[0] != "Jane Doe" || pdf.Search.From != "name" {
		t.Fatalf("terms from the name: %+v", pdf.Search)
	}

	// Editing the terms: admin only, a title or identifier is needed, and reset reads the file again.
	q := "/admin/book-drop/search?path=" + url.QueryEscape("b.mp3")
	if r := e.Do("PUT", q, user, wire.BookDropSearchWrite{Title: "x"}); r.StatusCode != http.StatusForbidden {
		t.Fatalf("non-admin edit: %d", r.StatusCode)
	}
	if r := e.Do("PUT", q, admin, wire.BookDropSearchWrite{Authors: []string{"Else"}}); r.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("terms with nothing to search: %d %s", r.StatusCode, r.Body)
	}
	var f wire.BookDropFile
	r := e.Do("PUT", q, admin, wire.BookDropSearchWrite{Title: "Edited", Authors: []string{"Else"}})
	r.JSON(t, &f)
	if r.StatusCode != 200 || f.Search.Title != "Edited" || f.Search.From != "edited" {
		t.Fatalf("edit: %d %s", r.StatusCode, r.Body)
	}
	e.Do("GET", "/admin/book-drop", admin, nil).JSON(t, &bd)
	if dropFile(t, bd, "b.mp3").Search.Title != "Edited" {
		t.Fatal("an edit must survive the next listing")
	}
	e.Do("PUT", q, admin, wire.BookDropSearchWrite{Reset: true}).JSON(t, &f)
	if f.Search.Title != "Other Book" || f.Search.From != "file" {
		t.Fatalf("reset: %+v", f.Search)
	}

	// With no source on, auto-match says so.
	matches := "/admin/libraries/" + lib + "/book-drop-matches"
	status(t, e.Do("POST", matches, admin, wire.BookDropAutoMatch{Files: []string{"a.mp3"}}), 409, "no_online_sources")
	setOnline(t, e, admin, lib, func(s *wire.MetadataSettings) { s.ProviderOrder = []string{metadata.ProviderAudnexus} })

	// A result with the exact title and author is a match; one that differs needs a person.
	var out wire.BookDrop
	r = e.Do("POST", matches, admin, wire.BookDropAutoMatch{Files: []string{"a.mp3", "b.mp3"}})
	r.JSON(t, &out)
	if r.StatusCode != 200 || len(out.Files) != 2 {
		t.Fatalf("auto-match: %d %s", r.StatusCode, r.Body)
	}
	m := dropFile(t, out, "a.mp3").Match
	if m == nil || m.State != "matched" || m.Rule != "title_author" || m.Provider != "audnexus" || m.Title != "Dropped" {
		t.Fatalf("a.mp3 match: %+v", m)
	}
	if m := dropFile(t, out, "b.mp3").Match; m == nil || m.State != "choose" {
		t.Fatalf("b.mp3 needs a choice: %+v", m)
	}
	if got := au.got[len(au.got)-1]; got.Title != "Other Book" || len(got.Authors) != 1 || got.Authors[0] != "Else" {
		t.Fatalf("the search used the file's terms: %+v", got)
	}

	// Choosing: search, then take a result.
	var res wire.BookDropProviderResults
	r = e.Do("POST", "/admin/libraries/"+lib+"/book-drop-search", admin, wire.BookDropProviderSearch{Path: "b.mp3"})
	r.JSON(t, &res)
	if r.StatusCode != 200 || !res.Enabled || res.Query.Title != "Other Book" || len(res.Results) != 1 || len(res.Results[0].Candidates) != 1 {
		t.Fatalf("search: %d %s", r.StatusCode, r.Body)
	}
	choose := "/admin/libraries/" + lib + "/book-drop-match"
	status(t, e.Do("PUT", choose, admin, wire.BookDropChoose{Path: "b.mp3", Provider: "audnexus", CandidateID: "B0NOTOFFER"}), 409, "candidate_gone")
	r = e.Do("PUT", choose, admin, wire.BookDropChoose{Path: "b.mp3", Provider: "audnexus", CandidateID: "B0DROP0001"})
	r.JSON(t, &f)
	if r.StatusCode != 200 || f.Match.State != "matched" || f.Match.Rule != "chosen" {
		t.Fatalf("choose: %d %s", r.StatusCode, r.Body)
	}
	r = e.Do("DELETE", "/admin/book-drop/match?path=b.mp3", admin, nil)
	r.JSON(t, &f)
	if r.StatusCode != 200 || f.Match.State != "none" {
		t.Fatalf("clear: %d %s", r.StatusCode, r.Body)
	}

	// Importing a.mp3 carries its match; the scan that adds the book applies it. Narrators come from Audnexus by the
	// recommended order, and the file has none.
	var p wire.ImportPlan
	r = e.Do("POST", "/admin/libraries/"+lib+"/book-drop-imports", admin, map[string]any{"files": []string{"a.mp3", "b.mp3"}})
	r.JSON(t, &p)
	if r.StatusCode != http.StatusCreated {
		t.Fatalf("plan: %d %s", r.StatusCode, r.Body)
	}
	base := "/admin/libraries/" + lib + "/imports/" + p.ID
	_ = e.Do("POST", base+"/approve", admin, nil)
	_ = e.Do("POST", base+"/execute", admin, nil)
	e.RunQueued()
	var pending int
	_ = e.Pool.QueryRow(t.Context(), `SELECT count(*) FROM book_drop_pending`).Scan(&pending)
	if pending != 1 {
		t.Fatalf("only the matched file waits to be applied: %d", pending)
	}
	scanTwice(t, e, admin, lib)
	n, err := e.DropMatch.ApplyPending(t.Context(), uuid.MustParse(lib))
	if err != nil || n != 1 {
		t.Fatalf("apply: %d %v", n, err)
	}
	var rec string
	if err := e.Pool.QueryRow(t.Context(), `SELECT r.id FROM recordings r JOIN titles t ON t.id = r.title_id
		WHERE r.library_id = $1 AND t.title = 'Dropped'`, lib).Scan(&rec); err != nil {
		t.Fatal(err)
	}
	var rep wire.MetadataReport
	e.Do("GET", "/admin/recordings/"+rec+"/metadata", admin, nil).JSON(t, &rep)
	got := ""
	for _, fl := range rep.Fields {
		if fl.Field == "narrators" {
			got = string(fl.Value)
		}
	}
	if got != `["A Narrator"]` {
		t.Fatalf("the match was not applied: %+v", rep.Fields)
	}
	_ = e.Pool.QueryRow(t.Context(), `SELECT count(*) FROM book_drop_pending`).Scan(&pending)
	var rows int
	_ = e.Pool.QueryRow(t.Context(), `SELECT count(*) FROM book_drop_files`).Scan(&rows)
	if pending != 0 || rows != 1 {
		t.Fatalf("after apply: pending %d, drop rows %d (only the pdf stays)", pending, rows)
	}
}
