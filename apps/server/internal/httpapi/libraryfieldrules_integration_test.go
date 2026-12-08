package httpapi_test

import (
	"path/filepath"
	"testing"

	"github.com/deranjer/ebooker/apps/server/internal/apitest"
	"github.com/deranjer/ebooker/apps/server/internal/metadata"
	"github.com/deranjer/ebooker/apps/server/internal/wire"
)

// ADR-0139: a library may override a field's rule. The override replaces the whole rule for that library only, a
// field without one follows the server's rule, and an empty write returns every field to the server's rules.
func TestLibraryFieldRuleOverrides(t *testing.T) {
	match := func(provider, publisher string) metadata.Match {
		return metadata.Match{Provider: provider, ID: provider + "-1", Fields: metadata.Fields{
			"title": raw("Second Volume"), "authors": raw([]string{"Ada Author"}), "publisher": raw(publisher)}}
	}
	ol := &fakeProvider{name: metadata.ProviderOpenLibrary, matches: []metadata.Match{match(metadata.ProviderOpenLibrary, "Open Press")}}
	gb := &fakeProvider{name: metadata.ProviderGoogleBooks, matches: []metadata.Match{match(metadata.ProviderGoogleBooks, "Google Press")}}
	r := newReadingEnvWith(t, apitest.Options{Providers: map[string]metadata.Provider{ol.name: ol, gb.name: gb}})
	e := r.e
	path := "/admin/metadata/libraries/" + r.lib + "/field-rules"

	setOnline(t, e, r.admin, r.lib, func(m *wire.MetadataSettings) {
		m.ProviderOrder = []string{metadata.ProviderOpenLibrary, metadata.ProviderGoogleBooks}
		m.AutoFillTitleMatch = true
		m.FieldRules = []wire.MetadataFieldRule{{Field: "publisher", Mode: "replace_file", Providers: []string{metadata.ProviderOpenLibrary}}}
	})

	var got wire.LibraryFieldRules
	e.Do("GET", path, r.admin, nil).JSON(t, &got)
	if got.LibraryID != r.lib || len(got.FieldRules) != 0 {
		t.Fatalf("no overrides to start with: %+v", got)
	}
	override := wire.PutLibraryFieldRules{FieldRules: []wire.MetadataFieldRule{
		{Field: "publisher", Mode: "replace_file", Providers: []string{metadata.ProviderGoogleBooks}}}}
	if x := e.Do("PUT", path, r.admin, override); x.StatusCode != 200 {
		t.Fatalf("put: %d %s", x.StatusCode, x.Body)
	}
	e.Do("GET", path, r.admin, nil).JSON(t, &got)
	if len(got.FieldRules) != 1 || got.FieldRules[0].Providers[0] != metadata.ProviderGoogleBooks {
		t.Fatalf("stored: %+v", got)
	}
	var defaults wire.MetadataSettings
	e.Do("GET", "/admin/metadata/settings", r.admin, nil).JSON(t, &defaults)
	for _, f := range defaults.FieldRules {
		if f.Field == "publisher" && (len(f.Providers) != 1 || f.Providers[0] != metadata.ProviderOpenLibrary) {
			t.Fatalf("an override leaves the server's rule alone: %+v", f)
		}
	}

	if s := r.runScan(t); s.Updated == 0 {
		t.Fatalf("applied: %+v", s)
	}
	if v, _ := r.editionField(t, "publisher"); v != `"Google Press"` {
		t.Fatalf("the library's override wins: %s", v)
	}

	// Removing the overrides returns the field to the server's rule.
	if x := e.Do("PUT", path, r.admin, wire.PutLibraryFieldRules{FieldRules: []wire.MetadataFieldRule{}}); x.StatusCode != 200 {
		t.Fatalf("clear: %d %s", x.StatusCode, x.Body)
	}
	r.runScan(t)
	if v, _ := r.editionField(t, "publisher"); v != `"Open Press"` {
		t.Fatalf("back to the server's rule: %s", v)
	}

	// Bad rules are refused and change nothing.
	for _, bad := range []wire.MetadataFieldRule{
		{Field: "nope", Mode: "fill", Providers: []string{}},
		{Field: "publisher", Mode: "sometimes", Providers: []string{}},
		{Field: "publisher", Mode: "fill", Providers: []string{"nowhere"}},
	} {
		if x := e.Do("PUT", path, r.admin, wire.PutLibraryFieldRules{FieldRules: []wire.MetadataFieldRule{bad}}); x.StatusCode != 422 && x.StatusCode != 400 {
			t.Fatalf("refused %+v: %d %s", bad, x.StatusCode, x.Body)
		}
	}
	twice := wire.PutLibraryFieldRules{FieldRules: []wire.MetadataFieldRule{{Field: "title", Mode: "fill", Providers: []string{}}, {Field: "title", Mode: "off", Providers: []string{}}}}
	if x := e.Do("PUT", path, r.admin, twice); x.StatusCode != 422 && x.StatusCode != 400 {
		t.Fatalf("a repeated field is refused: %d %s", x.StatusCode, x.Body)
	}

	// Only an administrator with a grant on the library may read or change its overrides.
	if x := e.Do("GET", path, r.userA, nil); x.StatusCode != 403 {
		t.Fatalf("non-admin: %d", x.StatusCode)
	}
	root, _ := filepath.Abs(t.TempDir())
	var other wire.LibraryDetail
	e.Do("POST", "/admin/libraries", r.admin, map[string]any{"name": "Ungranted", "config": map[string]any{
		"mode": "managed", "rootPath": root, "followSymlinks": false, "writebackBackups": false, "providerOrder": []string{}}}).JSON(t, &other)
	ungranted := "/admin/metadata/libraries/" + other.Library.ID + "/field-rules"
	if x := e.Do("GET", ungranted, r.admin, nil); x.StatusCode != 403 {
		t.Fatalf("no grant, no read: %d %s", x.StatusCode, x.Body)
	}
	if x := e.Do("PUT", ungranted, r.admin, override); x.StatusCode != 403 {
		t.Fatalf("no grant, no write: %d %s", x.StatusCode, x.Body)
	}
}
