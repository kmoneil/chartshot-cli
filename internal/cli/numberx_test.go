package cli

import (
	"fmt"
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

// --log draws each of --split's panels' y axes on a log scale, where it
// refused panels and asked for --type line, which they were (t363); and
// --same-scale's one scale on a log axis is its two ends, each a power
// of 10, where its max alone left each panel's floor its own, 1 beside
// 0.01.
func TestCSVLogAxesOnPanels(t *testing.T) {
	const runs = "step,run,train,val\n0,a,8,9\n10,a,4,5\n20,a,1,2\n0,b,9,9.5\n10,b,0.5,1\n20,b,0.03,0.2\n"
	axes := func(args ...string) string {
		r := csvIn(runs, append([]string{"-x", "step", "-y", "train,val", "--by", "run", "--type", "line", "--log", "y"}, args...)...)
		o := optionOf(t, r)
		if v, sized := o["option"]; sized {
			o = v.(map[string]any)
		}
		var got []string
		for _, y := range path(t, o, "yAxis").([]any) {
			got = append(got, fmt.Sprint(path(t, y, "type"), " ", path(t, y, "min"), " ", path(t, y, "max")))
		}
		return strings.Join(got, ", ")
	}
	// --by's panels share a scale unless --same-scale=false (t367).
	if got := axes("--same-scale=false"); got != "log <nil> <nil>, log <nil> <nil>" {
		t.Errorf("each panel's own: %s", got)
	}
	if got := axes(); got != "log 0.01 10, log 0.01 10" {
		t.Errorf("--by's own: %s", got)
	}
	if got := axes("--same-scale"); got != "log 0.01 10, log 0.01 10" {
		t.Errorf("--same-scale: %s", got)
	}
	if got := axes("--same-scale", "-w", "900", "-h", "600"); got != "log 0.01 10, log 0.01 10" {
		t.Errorf("--same-scale side by side: %s", got)
	}
	// Small multiples have one scale whether --same-scale is given or not.
	six := "step,run,train\n"
	for _, run := range strings.Fields("a b c d e f") {
		six += "0," + run + ",8\n10," + run + ",1\n20," + run + ",0.05\n"
	}
	// Laid out at a size of its own, carried beside the option.
	o := optionOf(t, csvIn(six, "-x", "step", "-y", "train", "--by", "run", "--split", "--type", "line", "--log", "y"))
	if y := path(t, o, "option", "yAxis", 5); path(t, y, "type") != "log" || path(t, y, "min") != 0.01 || path(t, y, "max") != 10.0 || path(t, y, "interval") != nil {
		t.Errorf("small multiples: %s", jsonOf(y))
	}
}

// More than 100 numbers in order along x are a line on an axis of
// numbers where no --type is given (t482), and bars where there are
// fewer, where they are out of order, as ids are, and where what is
// asked for is of bars.
func TestCSVDrawsARunOfNumbersAsALine(t *testing.T) {
	steps := func(n int, at func(int) int) string {
		var b strings.Builder
		b.WriteString("step,loss,val\n")
		for i := range n {
			fmt.Fprintf(&b, "%d,%d,%d\n", at(i), i%9+1, i%7+1)
		}
		return b.String()
	}
	tens := func(i int) int { return 10 * i }
	for _, c := range []struct {
		name, csv string
		args      []string
		kind, x   string
	}{
		{"101 steps", steps(101, tens), nil, "line", "value"},
		{"100 steps", steps(100, tens), nil, "bar", "category"},
		{"--type bar", steps(101, tens), []string{"--type", "bar"}, "bar", "category"},
		{"ids", steps(101, func(i int) int { return i * 7919 % 10007 }), nil, "bar", "category"},
		{"a step twice", steps(101, func(i int) int { return i / 2 }), nil, "bar", "category"},
		{"--sort", steps(101, tens), []string{"-y", "loss", "--sort", "desc"}, "bar", "category"},
		{"--highlight", steps(101, tens), []string{"-y", "loss", "--highlight", "500"}, "bar", "category"},
	} {
		o := chartOf(optionOf(t, csvIn(c.csv, c.args...)))
		if kind, x := path(t, o, "series", 0, "type"), path(t, o, "xAxis", "type"); kind != c.kind || x != c.x {
			t.Errorf("%s: %v along %v, want %s along %s", c.name, kind, x, c.kind, c.x)
		}
	}
}

// Panels of lines along numbers are on axes of numbers, all from and to
// the same round ones, their data pairs, a mark at its number; and --log
// x has them on powers of ten (t482). They were along names, and the
// server left out 1,551 of 1,575 (W1210).
func TestCSVPanelsAlongNumbersHaveAnAxisOfThem(t *testing.T) {
	long := "step,run,loss,val\n"
	for _, run := range []string{"a", "b"} {
		for i := range 30 {
			// b stops short: its panel's axis is a's all the same.
			if run == "a" || i < 20 {
				long += fmt.Sprintf("%d,%s,%d,%d\n", 100*i+1, run, i%9+1, i%7+1)
			}
		}
	}
	wide := "step,a,b\n1,2,3\n30,3,4\n900,4,5\n"
	for _, c := range []struct {
		name, csv string
		args      []string
		axis      string
	}{
		{"--by, two measures", long, []string{"--by", "run", "-y", "loss,val", "--type", "line"}, `"max":3000,"min":0,"splitLine":{"show":false},"type":"value"}`},
		{"--split", wide, []string{"--split", "--type", "line"}, `"max":1000,"min":0,"splitLine":{"show":false},"type":"value"}`},
		{"--log x", wide, []string{"--split", "--type", "line", "--log", "x"}, `"max":1000,"min":1,"splitLine":{"show":false},"type":"log"}`},
	} {
		r := csvIn(c.csv, c.args...)
		o := chartOf(optionOf(t, r))
		for n := range 2 {
			if got := jsonOf(path(t, o, "xAxis", n)); !strings.HasSuffix(got, c.axis) {
				t.Errorf("%s: panel %d's axis %s, want %s", c.name, n, got, c.axis)
			}
		}
		if first := jsonOf(path(t, o, "series", 0, "data", 0)); !strings.HasPrefix(first, "[1,") {
			t.Errorf("%s: a point %s, want [step, number]", c.name, first)
		}
		if !strings.Contains(r.stderr, "by step (numbers, each at its place; a panel ") {
			t.Errorf("%s: %s", c.name, r.stderr)
		}
	}
	o := chartOf(optionOf(t, csvIn(wide, "--split", "--type", "line", "--mark", "30=warm")))
	for n := range 2 {
		if got := path(t, o, "series", n, "markLine", "data", 0, "xAxis"); got != 30.0 {
			t.Errorf("panel %d's mark at %v, want 30", n, got)
		}
	}
	// Out of the file's order, the points are put in the numbers'.
	o = chartOf(optionOf(t, csvIn("step,a,b\n30,3,4\n1,2,3\n900,4,5\n", "--split", "--type", "line")))
	if got := jsonOf(path(t, o, "series", 0, "data")); got != "[[1,2],[30,3],[900,4]]" {
		t.Errorf("out of order: %s", got)
	}
}
