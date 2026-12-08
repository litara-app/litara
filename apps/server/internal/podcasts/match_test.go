package podcasts

import "testing"

func TestMatchFiles(t *testing.T) {
	cands := []matchCandidate{
		{GUID: "https://example.com/ep/70", Title: "Show 70 - Ghosts of the Ostfront I"},
		{GUID: "hh-71", Title: "Show 71 - Ghosts of the Ostfront II"},
		{GUID: "lhs-12", Title: "Episode 12: Backups that work"},
		{GUID: "lhs-120", Title: "Episode 120: ZFS at home"},
		{GUID: "dup-a", Title: "Bonus"},
		{GUID: "dup-b", Title: "Bonus"},
	}
	bases := []string{
		"https---example-com-ep-70",                       // old Litara's GUID file name
		"Hardcore History 71 - Ghosts of the Ostfront II", // most words shared
		"Episode 12 - Backups That Work",                  // same words
		"episode 120",                                     // the title holds the file name
		"Bonus",                                           // two equally good candidates: left alone
		"Something else entirely",                         // no match
	}
	got := matchFiles(bases, cands)
	want := map[int]int{0: 0, 1: 1, 2: 2, 3: 3}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for f, c := range want {
		if got[f] != c {
			t.Errorf("file %q matched %v, want %q", bases[f], got[f], cands[c].Title)
		}
	}
}

func TestMatchWordBoundaries(t *testing.T) {
	got := matchFiles([]string{"episode 12"}, []matchCandidate{{GUID: "x", Title: "Episode 120: ZFS"}})
	if len(got) != 0 {
		t.Fatalf("episode 12 must not match episode 120: %v", got)
	}
}

func TestValidDirName(t *testing.T) {
	for _, ok := range []string{"the-daily", "Dan Carlin's Hardcore History", "Linux Home Server Show", "Café Talk (2024)"} {
		if !validDirName(ok) {
			t.Errorf("%q should be accepted", ok)
		}
	}
	for _, bad := range []string{"", ".", "..", ".hidden", "a/b", `a\\b`, "a:b", "tab\there", string(make([]byte, 256))} {
		if validDirName(bad) {
			t.Errorf("%q should be refused", bad)
		}
	}
}

func TestTitleFromName(t *testing.T) {
	cases := map[string]string{
		"the-daily":                     "The Daily",
		"Dan Carlin's Hardcore History": "Dan Carlin's Hardcore History",
		"éclat-radio":                   "Éclat Radio",
	}
	for in, want := range cases {
		if got := titleFromName(in); got != want {
			t.Errorf("titleFromName(%q) = %q, want %q", in, got, want)
		}
	}
}
