package metadata

import (
	"encoding/json"
	"slices"
	"testing"
)

// ADR-0141: a rule naming no sources tries the field's recommended order among the sources that are on; a source
// outside that order is not tried; a rule naming sources keeps its own order.
func TestRecommendedOrder(t *testing.T) {
	raw := func(v any) json.RawMessage { b, _ := json.Marshal(v); return b }
	on := []string{ProviderOpenLibrary, ProviderHardcover, ProviderGoogleBooks}
	if got := DefaultOrder(FieldOpenLibraryID, on); !slices.Equal(got, []string{ProviderOpenLibrary}) {
		t.Fatalf("open library id: %v", got)
	}
	if got := DefaultOrder(FieldPublisher, on); !slices.Equal(got, []string{ProviderGoogleBooks, ProviderHardcover, ProviderOpenLibrary}) {
		t.Fatalf("publisher, sources that are off skipped: %v", got)
	}
	if got := DefaultOrder(FieldTags, on); len(got) != 0 {
		t.Fatalf("no online source sets tags: %v", got)
	}
	for _, f := range ScanFields {
		for _, p := range RecommendedProviders[f] {
			if !knownProviders[p] {
				t.Fatalf("%s names unknown source %s", f, p)
			}
		}
	}

	accepted := map[string]Match{
		ProviderOpenLibrary: {Fields: Fields{FieldPublisher: raw("Open Press"), FieldNarrators: raw([]string{"Wrong"})}},
		ProviderHardcover:   {Fields: Fields{FieldPublisher: raw("Hard Press")}},
		ProviderGoogleBooks: {Fields: Fields{FieldPublisher: raw("Google Press")}},
	}
	rules := []FieldRule{
		{Field: FieldPublisher, Mode: ModeFill, Providers: []string{}},
		{Field: FieldNarrators, Mode: ModeFill, Providers: []string{}},
		{Field: FieldTitle, Mode: ModeFill, Providers: []string{ProviderOpenLibrary}},
	}
	accepted[ProviderOpenLibrary].Fields[FieldTitle] = raw("OL title")
	accepted[ProviderHardcover].Fields[FieldTitle] = raw("HC title")
	got := PickFields(rules, on, accepted, ScanFields)
	if string(got[FieldPublisher].Raw) != `"Google Press"` {
		t.Fatalf("publisher follows the recommended order: %s", got[FieldPublisher].Raw)
	}
	if _, ok := got[FieldNarrators]; ok {
		t.Fatal("narrators are not taken from a source outside the recommended order")
	}
	if string(got[FieldTitle].Raw) != `"OL title"` {
		t.Fatalf("a rule naming sources keeps its order: %s", got[FieldTitle].Raw)
	}
}
