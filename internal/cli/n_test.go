package cli

import (
	"strings"
	"testing"
)

// -n writes under each name along x how many rows its mean is of
// (t204): a mean by a group showed no n, and counts typed into a
// subtitle went stale.
func TestCSVWritesEachMeansCountUnderItsName(t *testing.T) {
	const scores = "team,score\nfrontend,7\nfrontend,8\nbackend,6\nbackend,9\nbackend,5\ndevops,4\n"
	o := optionOf(t, csvIn(scores, "--mean", "-n"))
	if got := jsonOf(path(t, o, "xAxis", "data")); got != `["frontend\nn = 2","backend\nn = 3","devops\nn = 1"]` {
		t.Errorf("names: %s", got)
	}
	// Along y, for horizontal bars; and in --sort's order, each name's
	// own.
	if got := jsonOf(path(t, optionOf(t, csvIn(scores, "--mean", "-n", "--type", "bar-horizontal")), "yAxis", "data")); got != `["frontend\nn = 2","backend\nn = 3","devops\nn = 1"]` {
		t.Errorf("horizontal: %s", got)
	}
	if got := jsonOf(path(t, optionOf(t, csvIn(scores, "--mean", "-n", "--sort", "asc")), "xAxis", "data")); got != `["devops\nn = 1","backend\nn = 3","frontend\nn = 2"]` {
		t.Errorf("sorted: %s", got)
	}
	// A gap is no row of a mean's; series whose counts differ have one
	// each.
	o = optionOf(t, csvIn("team,a,b\nfe,7,1\nfe,8,\nbe,6,2\n", "--mean", "-n"))
	if got := jsonOf(path(t, o, "xAxis", "data")); got != `["fe\nn = 2, 1","be\nn = 1"]` {
		t.Errorf("two series: %s", got)
	}
	// A range's, one with no rows 0.
	o = optionOf(t, csvIn("years,score\n1,7\n2,8\n7,9\n12,5\n", "--mean", "-n", "--ranges", "3,6"))
	if got := jsonOf(path(t, o, "xAxis", "data")); got != `["1–2\nn = 2","3–5\nn = 0","6+\nn = 2"]` {
		t.Errorf("ranges: %s", got)
	}
	// A mark is found by the name alone, and stands at it as drawn.
	r := csvIn(scores, "--mean", "-n", "--mark", "backend=reorg")
	if got := jsonOf(path(t, optionOf(t, r), "series", 0, "markLine", "data")); got != `[{"name":"reorg","xAxis":"backend\nn = 3"}]` {
		t.Errorf("a mark: %s\n%s", got, r.stderr)
	}
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"-n"}, "-n writes how many rows each name's mean is of, under the name: give --mean"},
		{[]string{"--sum", "-n"}, "give --mean"},
		{[]string{"--mean", "-n", "--type", "pie"}, "-n writes under each name along an axis, and --type pie has none"},
		{[]string{"--mean", "-n", "--split"}, "not with --split, --target or --limit"},
		{[]string{"--mean", "-n", "--target", "6"}, "not with --split, --target or --limit"},
	} {
		if r := csvIn(scores, c.args...); r.code == 0 || !strings.Contains(r.stderr, c.want) {
			t.Errorf("%v: %s", c.args, r.stderr)
		}
	}
	if r := csvIn("d,n\n2026-01-01,1\n2026-01-01,3\n2026-02-01,2\n", "--every", "month", "--mean", "-n"); r.code == 0 || !strings.Contains(r.stderr, "--every's periods are dates on a time axis") {
		t.Errorf("--every: %s", r.stderr)
	}
	// A name in two lines is as wide as its wider.
	if textWidth("frontend\nn = 12", 12) != textWidth("frontend", 12) {
		t.Errorf("two lines: %g", textWidth("frontend\nn = 12", 12))
	}
}

// The axis's name goes under -n's second line, where at 30 it was on it,
// and on a slide, at 40, flush under it (t320). One line keeps 30.
func TestCSVPutsTheAxisNameUnderTheCounts(t *testing.T) {
	const years = "years,score\n0–1,3\n0–1,4\n2–4,5\n5–9,6\n10+,7\n"
	gap := func(o map[string]any) any { return path(t, o, "xAxis", "nameGap") }
	if g := gap(optionOf(t, csvIn(years, "--mean", "-n", "--title", "Scores"))); g != 44.0 {
		t.Errorf("-n: %v", g)
	}
	if g := gap(chartOf(optionOf(t, csvIn(years, "--mean", "-n", "--title", "Scores", "--slide")))); g != 58.0 {
		t.Errorf("-n --slide: %v", g)
	}
	if g := gap(optionOf(t, csvIn(years, "--mean", "--title", "Scores"))); g != 30.0 {
		t.Errorf("one line: %v", g)
	}
}
