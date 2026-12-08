// Package authorname normalizes author names (ADR-0144). Form and Key mirror the author_name_form and
// author_match_key SQL functions in the init migration; a test checks the two agree.
package authorname

import (
	"regexp"
	"strings"
	"unicode"

	"golang.org/x/text/runes"
	"golang.org/x/text/transform"
	"golang.org/x/text/unicode/norm"
)

var (
	spaces   = regexp.MustCompile(`\s+`)
	suffixes = map[string]bool{"jr": true, "sr": true, "ii": true, "iii": true, "iv": true, "phd": true, "md": true, "esq": true}
)

func clean(s string) string { return strings.TrimSpace(spaces.ReplaceAllString(s, " ")) }

func suffix(s string) bool {
	return suffixes[strings.ToLower(strings.ReplaceAll(strings.TrimSpace(s), ".", ""))]
}

// Form returns a name in "First Last" order: "Campbell, Jack" is "Jack Campbell" and "King, Martin Luther, Jr." is
// "Martin Luther King Jr.". A name whose only comma comes before a suffix ("Martin Luther King, Jr."), or that has any
// other shape, keeps its order. Runs of spaces become one.
func Form(name string) string {
	c := clean(name)
	parts := strings.Split(c, ",")
	for i := range parts {
		parts[i] = strings.TrimSpace(parts[i])
	}
	for _, p := range parts {
		if p == "" {
			return c
		}
	}
	switch {
	case len(parts) == 2 && !suffix(parts[1]):
		return parts[1] + " " + parts[0]
	case len(parts) == 3 && suffix(parts[2]) && !suffix(parts[1]):
		return parts[1] + " " + parts[0] + " " + parts[2]
	}
	return c
}

// Key is the matching key of a name: its Form in lower case with periods and commas read as spaces. Names with the same
// key are one author.
func Key(name string) string {
	f := strings.NewReplacer(".", " ", ",", " ").Replace(norm.NFC.String(Form(name)))
	return strings.ToLower(clean(f))
}

var nonAlnum = regexp.MustCompile(`[^\p{L}\p{N}]+`)

// Fold is a looser form of Key for suggesting duplicates: without accents, and with letters and digits only.
func Fold(key string) string {
	t := transform.Chain(norm.NFD, runes.Remove(runes.In(unicode.Mn)), norm.NFC)
	s, _, err := transform.String(t, key)
	if err != nil {
		s = key
	}
	return nonAlnum.ReplaceAllString(strings.ToLower(s), "")
}

// Words splits a key into its words, without accents or punctuation.
func Words(key string) []string {
	t := transform.Chain(norm.NFD, runes.Remove(runes.In(unicode.Mn)), norm.NFC)
	s, _, err := transform.String(t, key)
	if err != nil {
		s = key
	}
	return strings.Fields(nonAlnum.ReplaceAllString(strings.ToLower(s), " "))
}

// Similar reports whether two authors' keys are likely the same person (ADR-0144): equal once accents, punctuation
// and spaces are ignored; the same surname with given names that agree, letting an initial stand for a name; or, for
// longer names, one or two letters apart.
func Similar(a, b string) bool {
	if a == b {
		return false
	}
	fa, fb := Fold(a), Fold(b)
	if fa == "" || fb == "" {
		return false
	}
	if fa == fb {
		return true
	}
	if givenAgree(Words(a), Words(b)) {
		return true
	}
	n := min(len([]rune(fa)), len([]rune(fb)))
	d := distance(fa, fb, 3)
	return (n >= 14 && d <= 2) || (n >= 10 && d <= 1)
}

// givenAgree: both have a surname and at least one given name, the surnames are equal, the first given names agree and
// the shorter list of given names agrees, in order, with part of the longer.
func givenAgree(a, b []string) bool {
	if len(a) < 2 || len(b) < 2 || a[len(a)-1] != b[len(b)-1] {
		return false
	}
	ga, gb := a[:len(a)-1], b[:len(b)-1]
	if len(ga) > len(gb) {
		ga, gb = gb, ga
	}
	if !agree(ga[0], gb[0]) {
		return false
	}
	j := 1
	for _, w := range ga[1:] {
		for j < len(gb) && !agree(w, gb[j]) {
			j++
		}
		if j == len(gb) {
			return false
		}
		j++
	}
	return true
}

// agree: equal, or one is a single letter that begins the other.
func agree(x, y string) bool {
	if x == y {
		return true
	}
	rx, ry := []rune(x), []rune(y)
	return (len(rx) == 1 && ry[0] == rx[0]) || (len(ry) == 1 && rx[0] == ry[0])
}

// distance is the Levenshtein distance between a and b, or limit once it reaches limit.
func distance(a, b string, limit int) int {
	ra, rb := []rune(a), []rune(b)
	if d := len(ra) - len(rb); d >= limit || -d >= limit {
		return limit
	}
	prev := make([]int, len(rb)+1)
	cur := make([]int, len(rb)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(ra); i++ {
		cur[0] = i
		best := cur[0]
		for j := 1; j <= len(rb); j++ {
			cost := 1
			if ra[i-1] == rb[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
			best = min(best, cur[j])
		}
		if best >= limit {
			return limit
		}
		prev, cur = cur, prev
	}
	return min(prev[len(rb)], limit)
}
