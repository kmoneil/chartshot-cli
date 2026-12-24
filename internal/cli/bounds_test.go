package cli

import (
	"strings"
	"testing"
)

// --max and --min set the value axis's ends (t202): the means of a score
// out of 10 drew on an axis to 7.
func TestCSVSetsTheValueAxissEnds(t *testing.T) {
	const scores = "team,score\nfrontend,6.8\nbackend,7.1\ndevops,5.9\n"
	r := csvIn(scores, "--max", "10")
	if y := path(t, optionOf(t, r), "yAxis"); jsonOf(y) != `{"max":10,"type":"value"}` || strings.Contains(r.stderr, "cuts") {
		t.Errorf("--max 10: %s\n%s", jsonOf(y), r.stderr)
	}
	// A line's may start above 0, and does with --min, which says where
	// in place of the axis about its numbers.
	r = csvIn(scores, "--type", "line", "--min", "1", "--max", "10")
	if y := path(t, optionOf(t, r), "yAxis"); jsonOf(y) != `{"max":10,"min":1,"type":"value"}` || strings.Contains(r.stderr, "not from 0") {
		t.Errorf("a line from 1: %s\n%s", jsonOf(y), r.stderr)
	}
	// Horizontal bars' value axis is x; a scatter's x is a column's, and
	// keeps its own.
	if x := path(t, optionOf(t, csvIn(scores, "--type", "bar-horizontal", "--max", "10")), "xAxis"); jsonOf(x) != `{"max":10,"splitLine":{"show":false},"type":"value"}` {
		t.Errorf("horizontal: %s", jsonOf(x))
	}
	o := optionOf(t, csvIn("a,b\n1,2\n3,5\n4,4\n", "--type", "scatter", "--max", "10"))
	if path(t, o, "yAxis", "max") != 10.0 || strings.Contains(jsonOf(path(t, o, "xAxis")), "max") {
		t.Errorf("scatter: %s", jsonOf(o))
	}
	// So is a line's along numbers (t310): steps 0 to 3000 drew on an x
	// axis cut to 0.05 and 30, most of the loss curve off it, exit 0.
	o = optionOf(t, csvIn("step,loss\n0,2.3\n1000,0.4\n2000,0.2\n3000,0.1\n", "--type", "line", "--min", "0.05", "--max", "30"))
	if path(t, o, "yAxis", "max") != 30.0 || path(t, o, "yAxis", "min") != 0.05 || jsonOf(path(t, o, "xAxis", "min")) != "null" || jsonOf(path(t, o, "xAxis", "max")) != "null" {
		t.Errorf("a line along numbers: %s", jsonOf(o))
	}
	// Each panel's, and a stack's total is what reaches past it.
	const months = "month,a,b\nJan,3,4\nFeb,5,6\nMar,-2,1\n"
	r = csvIn(months, "--split", "--max", "8")
	if y := jsonOf(path(t, chartOf(optionOf(t, r)), "yAxis")); strings.Count(y, `"max":8`) != 2 {
		t.Errorf("panels: %s", y)
	}
	r = csvIn(months, "--type", "stacked-bars", "--max", "10")
	if !strings.Contains(r.stderr, "chartshot csv: a number is over --max 10, and the axis cuts it off at its top: the stack 11 at Feb\n") {
		t.Errorf("a stack past --max: %s", r.stderr)
	}
	r = csvIn(months, "--max", "5", "--min", "-1")
	for _, want := range []string{
		"chartshot csv: a number is over --max 5, and the axis cuts it off at its top: b 6 at Feb\n",
		"chartshot csv: a number is under --min -1, and the axis cuts it off at its bottom: a -2 at Mar\n",
	} {
		if r.code != 0 || !strings.Contains(r.stderr, want) {
			t.Errorf("lacks %q: %s", want, r.stderr)
		}
	}
	if r := csvIn(scores, "--max", "6"); !strings.Contains(r.stderr, ": 6.8 at frontend, 7.1 at backend\n") {
		t.Errorf("one series' numbers, by their names alone: %s", r.stderr)
	}
}

func TestCSVRefusesAxisEndsThatMislead(t *testing.T) {
	const scores = "team,score\nfrontend,6.8\nbackend,7.1\n"
	for _, c := range []struct {
		args []string
		want string
	}{
		// A bar's length is its number from 0, so bars cut above it read
		// short; found or asked for.
		{[]string{"--min", "1"}, "--min 1 starts the axis above 0, and a bar's length is its number from 0"},
		{[]string{"--min", "1", "--type", "bar-horizontal"}, "--min 1 starts the axis above 0"},
		{[]string{"--min", "1", "--target", "70"}, "--min 1 starts the axis above 0"},
		{[]string{"--type", "pie", "--max", "10"}, "--max sets the value axis's top, and --type pie draws none"},
		{[]string{"--type", "number", "--min", "0"}, "--min sets the value axis's bottom, and --type number draws none"},
		{[]string{"--max", "5", "--min", "5"}, "--max 5 is not above --min 5"},
		{[]string{"--type", "line", "--from-zero", "--min", "0"}, "--from-zero and --min both say where the y axis starts: give one"},
	} {
		if r := csvIn(scores, c.args...); r.code == 0 || !strings.Contains(r.stderr, c.want) {
			t.Errorf("%v: %d %s", c.args, r.code, r.stderr)
		}
	}
	// 0 or under is a bar's: room for a negative.
	if r := csvIn(scores, "--min", "-2"); r.code != 0 {
		t.Errorf("--min -2 under bars: %s", r.stderr)
	}
}

// What --max or --min cuts off is said however it is drawn (t549): a
// day's highest at the top of its bar, its band or its whisker, a row's
// own interval, the numbers behind a rolling mean; and a target's line,
// against which bars were red with no line on the chart.
func TestCSVSaysWhatAnEndCutsOffHoweverDrawn(t *testing.T) {
	const days = "at,v\n2026-01-01T00:00,2\n2026-01-01T12:00,8\n2026-01-02T00:00,3\n2026-01-02T12:00,20\n2026-01-03T00:00,4\n2026-01-03T12:00,6\n"
	const ends = "m,v,lo,hi\nJan,5,4,8\nFeb,6,5,14\nMar,7,1,9\n"
	const daily = "d,v\n2026-01-01,1\n2026-01-02,30\n2026-01-03,1\n2026-01-04,1\n2026-01-05,1\n"
	const scores = "team,score\na,6\nb,7\n"
	const over = "a number is over --max 12, and the axis cuts it off at its top: "
	for _, c := range []struct{ csv, args, want string }{
		{days, "--every day --low-high --max 12", over + "20 at 2026-01-02\n"},
		{days, "--every day --mean --low-high --max 12", over + "20 at 2026-01-02\n"},
		{days, "--every day --mean --low-high --type line --max 12", over + "20 at 2026-01-02\n"},
		{days, "--every day --mean --points --max 12", over + "20 at 2026-01-02\n"},
		{ends, "-y v --low lo --high hi --max 12", over + "14 at Feb\n"},
		{ends, "-y v --low lo --high hi --type line --min 2", "a number is under --min 2, and the axis cuts it off at its bottom: 1 at Mar\n"},
		{daily, "--rolling 3 --max 12", over + "30 at 2026-01-02\n"},
		{scores, "--target 12 --max 9", "--target's line at 12 is over --max 9, and is not on the chart\n"},
		{scores, "--limit 2,9 --type line --min 4", "--limit's line at 2 is under --min 4, and is not on the chart\n"},
	} {
		if r := csvIn(c.csv, strings.Fields(c.args)...); r.code != 0 || !strings.Contains(r.stderr, c.want) {
			t.Errorf("%s: exit %d, no %q in\n%s", c.args, r.code, c.want, r.stderr)
		}
	}
	if r := csvIn(days, "--every", "day", "--mean", "--max", "12"); strings.Contains(r.stderr, "cuts") {
		t.Errorf("the means alone are within 12: %s", r.stderr)
	}
	// A log axis has no 0 for a line, and reaches a line past its powers.
	for _, limit := range []string{"0", "-3", "0,8"} {
		if r := csvIn(scores, "--type", "line", "--log", "y", "--limit", limit); r.code != 1 || !strings.Contains(r.stderr, "has no place on a log scale") {
			t.Errorf("--log y --limit %s: exit %d, %s", limit, r.code, r.stderr)
		}
	}
	if y := jsonOf(path(t, optionOf(t, csvIn(scores, "--type", "line", "--log", "y", "--limit", "0.05,400")), "yAxis")); !strings.Contains(y, `"max":1000`) || !strings.Contains(y, `"min":0.01`) {
		t.Errorf("a log axis to its limits: %s", y)
	}
}
