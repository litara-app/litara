package metadata

import "testing"

// ADR-0139: an override replaces a field's whole rule; other fields keep the server's rule and the order stays.
func TestWithOverrides(t *testing.T) {
	rules := []FieldRule{{Field: FieldTitle, Mode: ModeFill, Providers: []string{}}, {Field: FieldPublisher, Mode: ModeReplaceFile, Providers: []string{ProviderOpenLibrary}}}
	got := WithOverrides(rules, []FieldRule{{Field: FieldPublisher, Mode: ModeOff, Providers: []string{}}})
	if len(got) != 2 || got[0].Field != FieldTitle || got[0].Mode != ModeFill {
		t.Fatalf("untouched field: %+v", got)
	}
	if got[1].Mode != ModeOff || len(got[1].Providers) != 0 {
		t.Fatalf("whole rule replaced: %+v", got[1])
	}
	if rules[1].Mode != ModeReplaceFile {
		t.Fatal("the server's rules are not changed")
	}
}
