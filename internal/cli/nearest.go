package cli

import (
	"slices"
	"sort"
	"strings"
	"unicode/utf8"
)

// nearest returns the candidates a mistyped word was most likely meant to
// be: those it is the start of, and those one or two keystrokes away. Only
// the closest are returned, three at most, and none when nothing is close,
// since a wrong guess costs a reader more than no guess.
//
// Leading dashes are ignored on both sides, so -jsn is near --json.
func nearest(given string, candidates []string) []string {
	g := strings.TrimLeft(given, "-")
	if g == "" {
		return nil
	}
	runes := utf8.RuneCountInString(g)
	type scored struct {
		name string
		d    int
	}
	var near []scored
	for _, c := range candidates {
		name := strings.TrimLeft(c, "-")
		d := distance(g, name)
		if runes >= 2 && strings.HasPrefix(name, g) {
			d = min(d, 1)
		}
		// A word within two edits of a word no longer than two edits is
		// near everything. Two edits are two letters swapped or changed,
		// or two dropped from a long word: --log was offered -o and --to,
		// and --logscale --locale, other words a letter or two shorter
		// (t237).
		other := utf8.RuneCountInString(name)
		if d <= 1 || d == 2 && (other == runes || min(other, runes) >= 7) {
			if d < runes && d < other {
				near = append(near, scored{c, d})
			}
		}
	}
	sort.SliceStable(near, func(i, j int) bool { return near[i].d < near[j].d })
	var out []string
	for _, s := range near {
		if s.d > near[0].d || len(out) == 3 {
			break
		}
		out = append(out, s.name)
	}
	return out
}

// didYouMean is the end of an "unknown ..." sentence: nothing, or
// "; did you mean `a` or `b`?".
func didYouMean(names []string) string {
	if len(names) == 0 {
		return ""
	}
	quoted := make([]string, len(names))
	for i, n := range names {
		quoted[i] = "`" + n + "`"
	}
	// A name with a comma in it is found where it is given whole: the
	// pieces of one are what a mistyped one is split into (t220).
	whole := ""
	if slices.ContainsFunc(names, func(n string) bool { return strings.Contains(n, ",") }) {
		whole = " (given whole, its comma and all)"
	}
	last := quoted[len(quoted)-1]
	if len(quoted) == 1 {
		return "; did you mean " + last + whole + "?"
	}
	return "; did you mean " + strings.Join(quoted[:len(quoted)-1], ", ") + " or " + last + whole + "?"
}

// distance is the number of single-character insertions, deletions and
// substitutions between two words (Levenshtein's), in characters and not
// bytes: a CSV's header can be any text, and ü is one slip, not two.
func distance(as, bs string) int {
	a, b := []rune(as), []rune(bs)
	prev := make([]int, len(b)+1)
	cur := make([]int, len(b)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(a); i++ {
		cur[0] = i
		for j := 1; j <= len(b); j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
		}
		prev, cur = cur, prev
	}
	return prev[len(b)]
}
