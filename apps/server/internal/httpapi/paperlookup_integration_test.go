package httpapi_test

import (
	"net/http"
	"slices"
	"testing"

	"github.com/deranjer/ebooker/apps/server/internal/apitest"
	"github.com/deranjer/ebooker/apps/server/internal/metadata"
	"github.com/deranjer/ebooker/apps/server/internal/wire"
)

// ADR-0162: a book held only on paper can be searched online and auto-filled. Results carry only the fields a paper
// title can edit, the copy's ISBN is sent, and Auto-fill proposes values for empty fields without storing them.
func TestPaperTitleSearchOnlineAndAutoFill(t *testing.T) {
	hc := &fakeProvider{name: metadata.ProviderOpenLibrary, matches: []metadata.Match{
		{Provider: metadata.ProviderOpenLibrary, ID: "/works/OL9W", ByIdentifier: true, Fields: metadata.Fields{
			"title": raw("Paper Walls"), "authors": raw([]string{"Nell Printed"}), "publisher": raw("Quire House"),
			"description": raw("A story told in paper."), "narrators": raw([]string{"Not on paper"}), "isbn": raw("9780306406157"),
			"genres": raw([]string{"Fiction"})}},
	}}
	r := newReadingEnvWith(t, apitest.Options{Providers: map[string]metadata.Provider{hc.name: hc}})
	r.t = t
	e := r.e
	c, x := r.addCopy(r.admin, map[string]any{"newTitle": map[string]any{"title": "Paper Walls", "authors": []string{"Nell Printed"}},
		"copy": map[string]any{"isbn": "978-0-306-40615-7", "language": "en"}})
	if x.StatusCode != 200 {
		t.Fatalf("add: %d %s", x.StatusCode, x.Body)
	}
	base := "/admin/titles/" + c.TitleID + "/metadata"

	// Off until the library allows online lookup.
	var off wire.PaperProviderSearchResults
	if y := e.Do("POST", base+"/provider-search", r.admin, map[string]any{"query": map[string]any{}}); y.StatusCode != 200 {
		t.Fatalf("search while off: %d %s", y.StatusCode, y.Body)
	} else if y.JSON(t, &off); off.Enabled || len(hc.got) != 0 {
		t.Fatalf("searched while off: %+v %v", off, hc.got)
	}
	setOnline(t, e, r.admin, r.lib, func(s *wire.MetadataSettings) { s.ProviderOrder = []string{metadata.ProviderOpenLibrary} })

	// A reader may not search.
	if y := e.Do("POST", base+"/provider-search", r.userA, map[string]any{"query": map[string]any{}}); y.StatusCode != http.StatusForbidden {
		t.Fatalf("reader search: %d %s", y.StatusCode, y.Body)
	}

	var got wire.PaperProviderSearchResults
	if y := e.Do("POST", base+"/provider-search", r.admin, map[string]any{"query": map[string]any{}}); y.StatusCode != 200 {
		t.Fatalf("search: %d %s", y.StatusCode, y.Body)
	} else {
		y.JSON(t, &got)
	}
	if got.TitleID != c.TitleID || !got.Enabled || got.Query.ISBN != "9780306406157" || got.Query.Title != "Paper Walls" || len(got.Results) != 1 {
		t.Fatalf("search result: %+v", got)
	}
	if q := hc.got[len(hc.got)-1]; q.ISBN != "9780306406157" || !slices.Equal(q.Authors, []string{"Nell Printed"}) {
		t.Fatalf("query sent: %+v", q)
	}
	fields := got.Results[0].Candidates[0].Fields
	for _, k := range []string{"narrators", "isbn", "genres"} {
		if _, ok := fields[k]; ok {
			t.Fatalf("%s offered for a paper title: %v", k, fields)
		}
	}
	if _, ok := fields["publisher"]; !ok {
		t.Fatalf("publisher missing: %v", fields)
	}

	// Auto-fill proposes only empty fields and stores nothing.
	var before, after wire.MetadataReport
	e.Do("GET", base, r.admin, nil).JSON(t, &before)
	var fill wire.AutoFillResult
	if y := e.Do("POST", base+"/auto-fill", r.admin, nil); y.StatusCode != 200 {
		t.Fatalf("auto-fill: %d %s", y.StatusCode, y.Body)
	} else {
		y.JSON(t, &fill)
	}
	if fill.Outcome != "proposed" || fill.Provider != metadata.ProviderOpenLibrary || fill.Revision != before.Revision {
		t.Fatalf("auto-fill: %+v", fill)
	}
	if _, ok := fill.Proposed["publisher"]; !ok || len(fill.Proposed) != 2 {
		t.Fatalf("proposed: %v", fill.Proposed) // publisher and description; title and authors are set
	}
	e.Do("GET", base, r.admin, nil).JSON(t, &after)
	if after.Revision != before.Revision {
		t.Fatalf("auto-fill stored something: %s -> %s", before.Revision, after.Revision)
	}

	// A title with an ebook is edited through the ebook.
	ebook := r.ed.TitleID
	if _, y := r.addCopy(r.admin, map[string]any{"titleId": ebook}); y.StatusCode != 200 {
		t.Fatalf("attach a copy to the ebook: %d %s", y.StatusCode, y.Body)
	}
	if y := e.Do("POST", "/admin/titles/"+ebook+"/metadata/auto-fill", r.admin, nil); y.StatusCode != http.StatusConflict {
		t.Fatalf("auto-fill on a title with files: %d %s", y.StatusCode, y.Body)
	}
}
