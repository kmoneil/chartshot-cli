package cli

import (
	"strings"
	"testing"
)

// A number csv works out is judged against its target as it is, and not as
// it is rounded to be written (t544): 99.8996% of requests met an SLA of
// 99.9, as 99.9%. Written with the places that tell it from the target,
// its label says why it is red; one equal to it is no miss.
func TestCSVJudgesANumberBeforeItIsRounded(t *testing.T) {
	const days = "d,v\n2026-01-01,8.0004\n2026-01-01,8.0004\n2026-01-02,8\n2026-01-02,8\n2026-01-03,7\n2026-01-03,7\n"
	for _, c := range []struct{ name, csv, args, note, label string }{
		{"a ratio", "m,ok,total\nJan,998996,1000000\nFeb,999900,1000000\nMar,999000,1000000\n", "--ratio ok/total --target 99.9 --labels",
			"1 of 3 is under the target of 99.9%, drawn in red: Jan\n", "99.8996% (-0.0004 pts)"},
		{"a change", "m,v\nJan,1000000\nFeb,1050033\nMar,1102534.65\n", "--change --limit 5 --labels",
			"1 of 2 is over the limit of 5%, drawn in red: Feb\n", "5.003% (+0.003 pts)"},
		{"a fall", "m,v\nJan,100000\nFeb,89998\nMar,90000\n", "--drawdown --target -10 --type bar --labels",
			"1 of 3 is under the target of -10%, drawn in red: Feb\n", "-10.002% (-0.002 pts)"},
		{"a day's mean", days, "--every day --mean --limit 8 --labels",
			"1 of 3 is over the limit of 8, drawn in red: 2026-01-01\n", "8.0004 (+0.0004)"},
		{"a name's mean", strings.ReplaceAll(days, "2026-01-0", "n"), "--mean --limit 8 --labels",
			"1 of 3 is over the limit of 8, drawn in red: n1\n", "8.0004 (+0.0004)"},
		{"a range's low end", strings.ReplaceAll(days, "8.0004", "1.99996"), "--every day --mean --limit 2,9 --labels",
			"1 of 3 is outside 2 to 9, drawn in red: 2026-01-01\n", "1.99996 (-0.00004)"},
	} {
		r := csvIn(c.csv, strings.Fields(c.args)...)
		if !strings.Contains(r.stderr, c.note) || !strings.Contains(r.stdout, c.label) {
			t.Errorf("%s: want %q and %q\n%s\n%s", c.name, c.label, c.note, r.stdout, r.stderr)
		}
	}
	// With no target near it, a number is written as it was.
	r := csvIn("m,ok,total\nJan,998996,1000000\nFeb,980000,1000000\n", "--ratio", "ok/total", "--target", "95")
	if got := jsonOf(path(t, chartOf(optionOf(t, r)), "series", 0, "data")); !strings.Contains(got, "99.9") || strings.Contains(got, "99.8996") {
		t.Errorf("far from its target: %s", got)
	}
	// Three figures of a ratio however small: 3 of 20 billion was 0%.
	r = csvIn("m,a,b\nJan,3,20000000000\nFeb,4,20000000000\n", "--ratio", "a/b")
	if got := jsonOf(numbersOf(path(t, chartOf(optionOf(t, r)), "series", 0, "data"))); got != "[1.5e-8,2e-8]" {
		t.Errorf("a small ratio: %s", got)
	}
}
