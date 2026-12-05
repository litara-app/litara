package httpapi_test

import (
	"encoding/json"
	"errors"
	"slices"
	"testing"

	"github.com/google/uuid"

	"github.com/deranjer/ebooker/apps/server/internal/apitest"
	"github.com/deranjer/ebooker/apps/server/internal/metadata"
	"github.com/deranjer/ebooker/apps/server/internal/wire"
)

func (r *readingEnv) startScan(t *testing.T) wire.MetadataScan {
	t.Helper()
	x := r.e.Do("POST", "/admin/metadata/scans", r.admin, map[string]any{"libraryId": r.lib})
	if x.StatusCode != 202 {
		t.Fatalf("start: %d %s", x.StatusCode, x.Body)
	}
	var out wire.MetadataScanList
	x.JSON(t, &out)
	return out.Items[0]
}

func (r *readingEnv) runScan(t *testing.T) wire.MetadataScan {
	t.Helper()
	s := r.startScan(t)
	for more := true; more; {
		var err error
		if more, err = r.e.MetaScan.Step(t.Context(), uuid.MustParse(s.ID)); err != nil {
			t.Fatal(err)
		}
	}
	var out wire.MetadataScanList
	r.e.Do("GET", "/admin/metadata/scans", r.admin, nil).JSON(t, &out)
	return out.Items[0]
}

func (r *readingEnv) editionField(t *testing.T, field string) (string, string) {
	t.Helper()
	var rep wire.EditionMetadataReport
	r.e.Do("GET", "/admin/editions/"+r.ed.ID+"/metadata", r.admin, nil).JSON(t, &rep)
	for _, f := range rep.Fields {
		if f.Field == field {
			return string(f.Value.Raw), f.Source
		}
	}
	return "", ""
}

// ADR-0133: a full scan applies only matches Auto-fill would accept, as each field's rule allows. A user edit is never
// replaced, a replaced file value outlasts the next file scan, and nothing is sent for a library that is not allowed.
func TestFullMetadataScanFollowsFieldRules(t *testing.T) {
	match := func(provider, publisher string) metadata.Match {
		return metadata.Match{Provider: provider, ID: provider + "-1", Fields: metadata.Fields{
			"title": raw("Second Volume"), "authors": raw([]string{"Ada Author"}), "publisher": raw(publisher),
			"description": raw("From " + provider), "subtitle": raw("Online subtitle")}}
	}
	ol := &fakeProvider{name: metadata.ProviderOpenLibrary, matches: []metadata.Match{match(metadata.ProviderOpenLibrary, "Open Press")}}
	gb := &fakeProvider{name: metadata.ProviderGoogleBooks, matches: []metadata.Match{match(metadata.ProviderGoogleBooks, "Google Press")}}
	r := newReadingEnvWith(t, apitest.Options{Providers: map[string]metadata.Provider{ol.name: ol, gb.name: gb}})
	e := r.e

	// Nothing to scan until a source is on and the library is allowed.
	if x := e.Do("POST", "/admin/metadata/scans", r.admin, map[string]any{}); x.StatusCode != 409 {
		t.Fatalf("nothing allowed: %d %s", x.StatusCode, x.Body)
	}
	if x := e.Do("GET", "/admin/metadata/settings", r.userA, nil); x.StatusCode != 403 {
		t.Fatalf("non-admin: %d", x.StatusCode)
	}
	r.setProviderOrder(t, []string{metadata.ProviderOpenLibrary, metadata.ProviderGoogleBooks})
	allowOnline(t, e, r.admin, r.lib, false)
	if x := e.Do("POST", "/admin/metadata/scans", r.admin, map[string]any{"libraryId": r.lib}); x.StatusCode != 409 || ol.calls() != 0 {
		t.Fatalf("a library that is not allowed is never searched: %d calls=%d", x.StatusCode, ol.calls())
	}
	allowOnline(t, e, r.admin, r.lib, true)

	// A title-and-author match is not applied while that setting is off: the book waits for a person.
	before, _ := r.editionField(t, "publisher")
	s := r.runScan(t)
	if s.State != "completed" || s.NeedsReview == 0 || s.Updated != 0 || s.Done != s.Total {
		t.Fatalf("uncertain: %+v", s)
	}
	if after, _ := r.editionField(t, "publisher"); after != before {
		t.Fatalf("nothing uncertain is applied: %s -> %s", before, after)
	}
	var waiting wire.MetadataScanItemList
	e.Do("GET", "/admin/metadata/scans/"+s.ID+"/items", r.admin, nil).JSON(t, &waiting)
	if !slices.ContainsFunc(waiting.Items, func(i wire.MetadataScanItem) bool { return i.SubjectID == r.ed.ID && i.Outcome == "needs_review" }) {
		t.Fatalf("listed for review: %+v", waiting.Items)
	}

	// With it on, rules decide: publisher prefers Google Books, description is off, and an edit is never replaced.
	var rep wire.EditionMetadataReport
	e.Do("GET", "/admin/editions/"+r.ed.ID+"/metadata", r.admin, nil).JSON(t, &rep)
	if x := r.metaPut(r.admin, r.ed.ID, "subtitle", mw(rep.Revision, "My subtitle", false)); x.StatusCode != 200 {
		t.Fatalf("edit: %d %s", x.StatusCode, x.Body)
	}
	setOnline(t, e, r.admin, r.lib, func(m *wire.MetadataSettings) {
		m.AutoFillTitleMatch = true
		m.FieldRules = []wire.MetadataFieldRule{
			{Field: "publisher", Mode: "replace_file", Providers: []string{metadata.ProviderGoogleBooks}},
			{Field: "description", Mode: "off", Providers: []string{}},
			{Field: "subtitle", Mode: "replace_file", Providers: []string{}},
		}
	})
	description, _ := r.editionField(t, "description")
	if s = r.runScan(t); s.Updated == 0 {
		t.Fatalf("applied: %+v", s)
	}
	publisher, source := r.editionField(t, "publisher")
	if publisher != `"Google Press"` {
		t.Fatalf("publisher follows its rule: %s (%s)", publisher, source)
	}
	if v, src := r.editionField(t, "subtitle"); v != `"My subtitle"` || src != "user" {
		t.Fatalf("a user edit is never replaced: %s %s", v, src)
	}
	if v, _ := r.editionField(t, "description"); v != description {
		t.Fatalf("an off field is left alone: %s -> %s", description, v)
	}
	scanTwice(t, e, r.admin, r.lib)
	if v, _ := r.editionField(t, "publisher"); v != `"Google Press"` {
		t.Fatalf("a replaced value outlasts a file scan: %s", v)
	}

	// One scan at a time, and it can be cancelled.
	running := r.startScan(t)
	if x := e.Do("POST", "/admin/metadata/scans", r.admin, map[string]any{}); x.StatusCode != 409 {
		t.Fatalf("one at a time: %d %s", x.StatusCode, x.Body)
	}
	if x := e.Do("POST", "/admin/metadata/scans/"+running.ID+"/cancel", r.admin, nil); x.StatusCode != 204 {
		t.Fatalf("cancel: %d %s", x.StatusCode, x.Body)
	}
	calls := ol.calls()
	if more, err := e.MetaScan.Step(t.Context(), uuid.MustParse(running.ID)); more || err != nil || ol.calls() != calls {
		t.Fatalf("a cancelled scan does nothing: %v %v", more, err)
	}

	// A source that fails is reported for the book, not hidden.
	ol.err, gb.err, ol.matches, gb.matches = errors.New("down"), errors.New("down"), nil, nil
	if s = r.runScan(t); s.Failed == 0 || s.State != "completed" {
		t.Fatalf("outage: %+v", s)
	}
}

// The library endpoint keeps its old members for existing clients, but they only report what applies (ADR-0133).
func TestLibraryConfigReportsServerSources(t *testing.T) {
	r := newReadingEnvWith(t, apitest.Options{})
	r.setProviderOrder(t, []string{metadata.ProviderOpenLibrary})
	read := func() wire.LibraryConfig {
		var d wire.LibraryDetail
		r.e.Do("GET", "/admin/libraries/"+r.lib, r.admin, nil).JSON(t, &d)
		return d.Config
	}
	cfg := read()
	if !*cfg.OnlineLookup || !slices.Equal(cfg.ProviderOrder, []string{metadata.ProviderOpenLibrary}) {
		t.Fatalf("allowed: %+v", cfg)
	}
	// An older client sends no onlineLookup: the switch is kept and its providerOrder changes nothing.
	body, _ := json.Marshal(cfg)
	var old map[string]any
	_ = json.Unmarshal(body, &old)
	delete(old, "onlineLookup")
	old["providerOrder"] = []string{metadata.ProviderGoodreads}
	if x := r.e.Do("PUT", "/admin/libraries/"+r.lib+"/config", r.admin, old); x.StatusCode != 200 {
		t.Fatalf("old client: %d %s", x.StatusCode, x.Body)
	}
	if cfg = read(); !*cfg.OnlineLookup || !slices.Equal(cfg.ProviderOrder, []string{metadata.ProviderOpenLibrary}) {
		t.Fatalf("kept: %+v", cfg)
	}
	allowOnline(t, r.e, r.admin, r.lib, false)
	if cfg = read(); *cfg.OnlineLookup || len(cfg.ProviderOrder) != 0 {
		t.Fatalf("not allowed: %+v", cfg)
	}
}
