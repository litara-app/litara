// Package seriesname compares series names written different ways (ADR-0185): "The Children of Time Novels" and
// "Children of Time", "Expanse, The" and "The Expanse".
package seriesname

import (
	"strings"
	"unicode"
)

// filler words that name a kind of series rather than the series itself.
var filler = map[string]bool{"series": true, "novels": true, "novel": true, "saga": true, "trilogy": true, "books": true,
	"book": true, "sequence": true, "cycle": true, "duology": true, "quartet": true, "quintet": true}

// Key is a series name with case, punctuation, articles and filler words removed. Two names with the same non-empty
// key are likely one series.
func Key(name string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(strings.ReplaceAll(name, "&", " and ")) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		} else {
			b.WriteRune(' ')
		}
	}
	words := strings.Fields(b.String())
	out := make([]string, 0, len(words))
	for i, w := range words {
		if filler[w] {
			continue
		}
		// "The Expanse" and "Expanse, The": an article at either end is dropped.
		if (w == "the" || w == "a" || w == "an") && (i == 0 || i == len(words)-1) {
			continue
		}
		out = append(out, w)
	}
	return strings.Join(out, " ")
}

// Similar reports whether two different names are likely the same series.
func Similar(a, b string) bool {
	ka, kb := Key(a), Key(b)
	return ka != "" && ka == kb && !strings.EqualFold(strings.TrimSpace(a), strings.TrimSpace(b))
}
