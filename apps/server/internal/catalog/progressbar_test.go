package catalog

import (
	"strconv"
	"testing"
	"time"

	"github.com/deranjer/ebooker/apps/server/internal/db/sqlcgen"
)

// ADR-0176: which bars a cover shows for each mode.
func TestProgressFor(t *testing.T) {
	t0 := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	both := sqlcgen.TitlesProgressRow{Status: "reading", Ebook: 0.62, EbookAt: t0, Audio: 0.41, AudioAt: t0.Add(time.Hour), Paper: -1}
	cases := []struct {
		mode string
		row  sqlcgen.TitlesProgressRow
		want []string
	}{
		{"ahead", both, []string{"ebook 0.62"}},
		{"audio", both, []string{"audio 0.41"}},
		{"ebook", both, []string{"ebook 0.62"}},
		{"recent", both, []string{"audio 0.41"}},
		{"both", both, []string{"ebook 0.62", "audio 0.41"}},
		{"ebook", sqlcgen.TitlesProgressRow{Status: "reading", Ebook: -1, Audio: 0.3, Paper: -1}, []string{"audio 0.3"}},
		{"ahead", sqlcgen.TitlesProgressRow{Status: "on_hold", Ebook: 0.2, EbookAt: t0, Audio: -1, Paper: 0.5, PaperAt: t0.Add(time.Hour)}, []string{"paper 0.5"}},
		{"ahead", sqlcgen.TitlesProgressRow{Status: "finished", Ebook: 0.9, Audio: -1, Paper: -1}, nil},
		{"ahead", sqlcgen.TitlesProgressRow{Status: "reading", Ebook: -1, Audio: -1, Paper: -1}, nil},
	}
	for _, c := range cases {
		p := progressFor(c.mode, c.row)
		var got []string
		if p != nil {
			for _, b := range p.Bars {
				got = append(got, b.Medium+" "+trim(b.Fraction))
			}
		}
		if len(got) != len(c.want) {
			t.Fatalf("%s %+v: got %v want %v", c.mode, c.row, got, c.want)
		}
		for i := range got {
			if got[i] != c.want[i] {
				t.Fatalf("%s %+v: got %v want %v", c.mode, c.row, got, c.want)
			}
		}
	}
}

func trim(f float64) string { return strconv.FormatFloat(f, 'g', -1, 64) }
