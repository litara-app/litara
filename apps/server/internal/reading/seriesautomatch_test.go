package reading

import "testing"

func TestDecideMatch(t *testing.T) {
	c := func(id, name string, books int) matchCandidate {
		return matchCandidate{Provider: "hardcover", ID: id, Name: name, Books: books}
	}
	cases := []struct {
		name   string
		owned  int64
		refs   []matchCandidate
		wantID string
	}{
		{"Long Road", 2, []matchCandidate{c("1", "The Long Road", 2), c("2", "Roadverse", 1)}, "1"},
		{"Assiti Shards", 1, []matchCandidate{c("3", "Ring of Fire Main Line Novels", 1), c("4", "Assiti Shards", 1), c("5", "1632 Universe/Ring of Fire", 1)}, "4"},
		{"Long Road", 3, []matchCandidate{c("1", "Long Road", 1)}, ""},                 // only one of several books agrees
		{"Odd", 1, []matchCandidate{c("6", "Something Else", 1)}, ""},                  // no name matches
		{"Twins", 2, []matchCandidate{c("7", "Twins", 2), c("8", "The Twins", 2)}, ""}, // two series of that name
		{"Mistborn", 2, nil, ""},
		{"The Expanse", 2, []matchCandidate{c("9", "Expanse", 2)}, "9"},
	}
	for _, tc := range cases {
		pick, reason := decideMatch(tc.name, tc.owned, tc.refs)
		got := ""
		if pick != nil {
			got = pick.ID
		}
		if got != tc.wantID || (pick == nil) == (reason == "") {
			t.Errorf("%s: picked %q (%s), want %q", tc.name, got, reason, tc.wantID)
		}
	}
}
