package dropmatch

import (
	"slices"
	"testing"
)

func TestNameTerms(t *testing.T) {
	cases := []struct {
		rel, title, isbn string
		authors          []string
	}{
		{"Jane Doe - A Quiet Book.epub", "A Quiet Book", "", []string{"Jane Doe"}},
		{"A Quiet Book (2).pdf", "A Quiet Book", "", []string{}},
		{"Some_Title_Here.cbz", "Some Title Here", "", []string{}},
		{"Ann Lee & Bo Ray - Two Hands.epub", "Two Hands", "", []string{"Ann Lee", "Bo Ray"}},
		{"Jane Doe - The Long Road/Part 01.mp3", "The Long Road", "", []string{"Jane Doe"}},
		{"Big Book/03.m4b", "Big Book", "", []string{}},
		{"9780306406157 - Known.epub", "Known", "9780306406157", []string{}},
	}
	for _, c := range cases {
		got := NameTerms(c.rel)
		if got.Title != c.title || got.ISBN != c.isbn || !slices.Equal(got.Authors, c.authors) || got.From != FromName {
			t.Errorf("%s: got %+v", c.rel, got)
		}
	}
}
