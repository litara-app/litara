package reading

import (
	"testing"
	"time"

	"github.com/deranjer/ebooker/apps/server/internal/metadata"
)

func TestMemberState(t *testing.T) {
	now := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	cases := []struct {
		date     string
		position int32
		want     string
	}{
		{"2023", 2, "missing"},
		{"2026-11-20", 5, "new"},     // out 19 days ago
		{"2026-09-01", 5, "missing"}, // out more than 60 days ago
		{"2026-12", 5, "missing"},    // only a month: out, but not known to be recent
		{"2027-03-04", 6, "coming"},
		{"2027", 6, "coming"},
		{"", 3, "missing"}, // undated among books that are out
		{"", 9, "coming"},  // undated after every book that is out
	}
	for _, c := range cases {
		if got := memberState(c.date, c.position, 5, now); got != c.want {
			t.Errorf("memberState(%q, %d) = %s, want %s", c.date, c.position, got, c.want)
		}
	}
}

func TestNextCheck(t *testing.T) {
	now := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	series := func(status string, dates ...string) metadata.SeriesInfo {
		info := metadata.SeriesInfo{Status: status}
		for i, d := range dates {
			info.Members = append(info.Members, metadata.SeriesMember{Position: i + 1, Released: d})
		}
		return info
	}
	if d := nextCheck(series("complete", "2001", "2026-12-20"), now); d != checkCompleted {
		t.Errorf("complete: %v", d)
	}
	if d := nextCheck(series("ongoing", "2001", "2026-12-20"), now); d != checkDueSoon {
		t.Errorf("due soon: %v", d)
	}
	if d := nextCheck(series("", "2001", "2027-06-01", "2027"), now); d != checkOngoing {
		t.Errorf("ongoing: %v", d)
	}
}
