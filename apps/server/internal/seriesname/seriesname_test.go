package seriesname

import "testing"

func TestSimilar(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{
		{"The Children of Time Novels", "Children of Time", true},
		{"Expanse, The", "The Expanse", true},
		{"Discworld Series", "Discworld", true},
		{"Kings & Queens", "Kings and Queens", true},
		{"Children of Time", "children of time", false},
		{"Children of Time", "Children of Ruin", false},
		{"Series", "Saga", false},
	} {
		if got := Similar(c.a, c.b); got != c.want {
			t.Errorf("Similar(%q, %q) = %v", c.a, c.b, got)
		}
	}
}
