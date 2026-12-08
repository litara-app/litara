package podcasts

import (
	"sort"
	"strings"
	"unicode"
)

// Best-effort matching of stored audio files to feed episodes (ADR-0143). A file matches the episode whose GUID old
// Litara named it after, or failing that the episode whose title its name holds. Every file and every episode is used
// at most once, and a file with two equally good candidates is left unmatched rather than guessed.

// matchCandidate is a feed episode a file may be matched to.
type matchCandidate struct {
	GUID  string
	Title string
}

const (
	scoreGUID     = 100 // old Litara's file name for the GUID
	scoreSame     = 90  // the same words in the same order
	scoreHolds    = 80  // the file name holds the whole title
	scoreHeld     = 70  // the title holds the whole file name
	minHeldWords  = 2   // shorter names or titles are too common to match by containment
	minJaccard    = 0.6 // share of distinct words two names must have in common
	scoreJaccard  = 60  // scaled by the share, so always below scoreHeld
	maxMatchPairs = 4_000_000
)

// matchWords lowercases s and splits it into runs of letters and digits.
func matchWords(s string) []string {
	return strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsNumber(r) })
}

// holds reports whether words a contain words b as a consecutive run.
func holds(a, b []string) bool {
	if len(b) == 0 || len(b) > len(a) {
		return false
	}
	return strings.Contains(" "+strings.Join(a, " ")+" ", " "+strings.Join(b, " ")+" ")
}

func jaccard(a, b []string) float64 {
	sa := map[string]bool{}
	for _, w := range a {
		sa[w] = true
	}
	sb := map[string]bool{}
	for _, w := range b {
		sb[w] = true
	}
	both := 0
	for w := range sb {
		if sa[w] {
			both++
		}
	}
	all := len(sa) + len(sb) - both
	if all == 0 {
		return 0
	}
	return float64(both) / float64(all)
}

func matchScore(base string, bw []string, c matchCandidate, tw []string) int {
	if c.GUID != "" && base == EpisodeFileBase(c.GUID) {
		return scoreGUID
	}
	if len(tw) == 0 || len(bw) == 0 {
		return 0
	}
	switch {
	case strings.Join(bw, " ") == strings.Join(tw, " "):
		return scoreSame
	case len(tw) >= minHeldWords && holds(bw, tw):
		return scoreHolds
	case len(bw) >= minHeldWords && holds(tw, bw):
		return scoreHeld
	}
	if j := jaccard(bw, tw); j >= minJaccard {
		return int(j * scoreJaccard)
	}
	return 0
}

// matchFiles pairs file base names (without extension) with candidates. It returns, for each file index matched, the
// candidate index it matched.
func matchFiles(bases []string, cands []matchCandidate) map[int]int {
	out := map[int]int{}
	if len(bases) == 0 || len(cands) == 0 || len(bases)*len(cands) > maxMatchPairs {
		return out
	}
	tws := make([][]string, len(cands))
	for i, c := range cands {
		tws[i] = matchWords(c.Title)
	}
	type pair struct{ f, c, score int }
	var pairs []pair
	best := make([]int, len(bases))  // each file's best score
	ties := make([]bool, len(bases)) // more than one candidate has it
	for f, base := range bases {
		bw := matchWords(base)
		for c := range cands {
			sc := matchScore(base, bw, cands[c], tws[c])
			if sc == 0 {
				continue
			}
			pairs = append(pairs, pair{f, c, sc})
			if sc > best[f] {
				best[f], ties[f] = sc, false
			} else if sc == best[f] {
				ties[f] = true
			}
		}
	}
	sort.SliceStable(pairs, func(i, j int) bool { return pairs[i].score > pairs[j].score })
	usedC := map[int]bool{}
	for _, p := range pairs {
		if _, done := out[p.f]; done || usedC[p.c] {
			continue
		}
		if ties[p.f] {
			continue // two equally good candidates: do not guess
		}
		out[p.f] = p.c
		usedC[p.c] = true
	}
	return out
}
