package cli

import (
	"strings"
	"testing"
)

// A loss at steps 0 to 2,000, unevenly spaced (t235).
const losses = "step,train_loss,val_loss\n0,2.31,2.35\n100,1.12,1.20\n200,0.61,0.70\n500,0.22,0.31\n1000,0.04,0.12\n2000,0.011,0.09\n"

// A line along a column of numbers is drawn on an axis of numbers, each
// point at its place: the steps were evenly spaced, as labels, with no
// word of it. Rows out of order are put in order, and said to be. Bars
// along numbers in order, unevenly spaced, say they are drawn evenly.
func TestCSVALineAlongNumbersIsSpacedByThem(t *testing.T) {
	r := csvIn(losses, "--type", "line")
	o := optionOf(t, r)
	if got := jsonOf(path(t, o, "xAxis")); got != `{"name":"step","nameGap":30,"nameLocation":"middle","scale":true,"type":"value"}` {
		t.Errorf("x: %s", got)
	}
	if got := jsonOf(path(t, o, "series", 0, "data", 3)); got != `[500,0.22]` {
		t.Errorf("a point: %s", got)
	}
	if !strings.Contains(r.stderr, "line of train_loss, val_loss by step (numbers, each at its place), 6 rows") {
		t.Errorf("the summary: %s", r.stderr)
	}
	r = csvIn("step,loss\n200,0.6\n0,2.3\n100,1.1\n", "--type", "line")
	if got := jsonOf(path(t, optionOf(t, r), "series", 0, "data")); got != `[[0,2.3],[100,1.1],[200,0.6]]` {
		t.Errorf("out of order: %s", got)
	}
	if !strings.Contains(r.stderr, "the rows are drawn in step's order, as a line along numbers is: in the file, line 3's 0 comes after line 2's 200") {
		t.Errorf("the order's note: %s", r.stderr)
	}
	r = csvIn(losses)
	if !strings.Contains(r.stderr, "step's numbers, 0 to 2000, are drawn evenly spaced, as names under bars: --type line draws them along an axis of numbers") {
		t.Errorf("bars: %s", r.stderr)
	}
	if r := csvIn("n,v\n1,5\n2,6\n3,7\n"); strings.Contains(r.stderr, "evenly spaced") {
		t.Errorf("evenly spaced, and said not to be: %s", r.stderr)
	}
	// A mark is a number on it.
	o = optionOf(t, csvIn(losses, "--type", "line", "--mark", "500=warmup"))
	if got := jsonOf(path(t, o, "series", 0, "markLine", "data")); got != `[{"name":"warmup","xAxis":500}]` {
		t.Errorf("a mark: %s", got)
	}
	if r := csvIn(losses, "--type", "line", "--mark", "7000=late"); !strings.Contains(r.stderr, "--mark's 7000 is not among the numbers drawn, 0 to 2000") {
		t.Errorf("a mark past the end: %s", r.stderr)
	}
}

// --log draws a line's or a scatter's axes on a log scale, for a loss
// that falls from 2.3 to 0.01; not bars, whose lengths are from 0, and
// not an axis with 0 or under on it.
func TestCSVLogAxes(t *testing.T) {
	o := optionOf(t, csvIn(losses, "--type", "line", "--log", "y"))
	if got := jsonOf(path(t, o, "yAxis")); got != `{"type":"log"}` {
		t.Errorf("y: %s", got)
	}
	o = optionOf(t, csvIn(strings.Replace(losses, "\n0,", "\n10,", 1), "--type", "scatter", "-y", "val_loss", "--log", "xy"))
	if path(t, o, "xAxis", "type") != "log" || path(t, o, "yAxis", "type") != "log" {
		t.Errorf("a scatter's: %s", jsonOf(o))
	}
	for name, c := range map[string]struct {
		csv  string
		args []string
		want string
	}{
		"no such axis":   {losses, []string{"--log", "z"}, `--log names the axes drawn on a log scale, y, x or xy, and was given "z"`},
		"bars asked":     {losses, []string{"--log", "y", "--type", "bar"}, "--type bar is neither: a bar's length is its number from 0"},
		"bars by itself": {losses, []string{"--log", "y"}, "these are drawn as bars, whose lengths are their numbers from 0, which a log axis has not: --type line"},
		"x of names":     {"team,v\nA,1\nB,10\n", []string{"--log", "x", "--type", "line"}, "--log x draws numbers along x on a log scale, and stdin's team holds names: --log y"},
		"a 0":            {losses, []string{"--log", "x", "--type", "line"}, "--log draws step on a log scale, which has no place for 0 or under, and it has 0 on line 2 of stdin"},
		"from zero":      {losses, []string{"--log", "y", "--type", "line", "--from-zero"}, "a log axis has no 0"},
		"a --min of 0":   {losses, []string{"--log", "y", "--type", "line", "--min", "0"}, "--min 0 is no place on a log axis"},
	} {
		if r := csvIn(c.csv, c.args...); r.code != exitUsage || !strings.Contains(r.stderr, c.want) {
			t.Errorf("%s: %+v\nwant stderr holding %q", name, r, c.want)
		}
	}
}
