package cli

import (
	"fmt"
	"strings"
	"testing"
)

// plan is a table of tasks, each from a day to a day.
const plan = "task,start,end,owner\nDesign,2026-01-05,2026-02-09,Ana\nEngine,2026-01-19,2026-03-02,Bo\nBilling,2026-02-16,2026-04-13,Cy\n"

// A table of tasks, starts and ends has no column of numbers, and is
// drawn as a plan with no --type given: a bar from each start to its end
// along the dates, the first task at the top (t515). csv refused it, with
// nothing to draw.
func TestCSVDrawsAPlan(t *testing.T) {
	r := csvIn(plan, "--labels")
	o := chartOf(optionOf(t, r))
	if got := jsonOf(path(t, o, "series", 0, "data")); path(t, o, "series", 0, "type") != "range" ||
		got != "[[1767571200000,1770595200000],[1768780800000,1772409600000],[1771200000000,1776038400000]]" {
		t.Errorf("the spans: %s", got)
	}
	if jsonOf(path(t, o, "yAxis", "data")) != `["Design","Engine","Billing"]` || path(t, o, "yAxis", "inverse") != true || path(t, o, "xAxis", "type") != "time" {
		t.Errorf("axes: %s %s", jsonOf(path(t, o, "yAxis")), jsonOf(path(t, o, "xAxis")))
	}
	if got := path(t, o, "series", 0, "label", "formatter"); got != "{@from:d MMM} – {@to:d MMM}" {
		t.Errorf("--labels: %v", got)
	}
	if want := "range of 3 rows by task, each a bar from its start to its end, along the dates\n"; r.code != exitOK || !strings.Contains(r.stderr, want) {
		t.Errorf("exit %d, no %q in\n%s", r.code, want, r.stderr)
	}
	if got := path(t, o, "aria", "label", "description"); got != "Range chart of start to end by task, 3 rows, 5 Jan – 13 Apr 2026: the longest Billing, 16 Feb 2026 to 13 Apr 2026." {
		t.Errorf("described: %v", got)
	}
	if asked := csvIn(plan, "--labels", "--type", "range"); asked.stdout != r.stdout {
		t.Errorf("--type range draws another:\n%s", asked.stdout)
	}
	// Its names after its dates, as an export may have them; and a table
	// with a column of numbers is drawn by it as ever.
	r = csvIn("start,end,task\n2026-01-05,2026-02-09,Design\n", "--print")
	if r.stdout != "task         start         end\nDesign  2026-01-05  2026-02-09\n" {
		t.Errorf("--print:\n%s", r.stdout)
	}
	if r := csvIn("task,start,end,days\nA,2026-01-05,2026-02-09,35\n"); !strings.Contains(r.stderr, "bar of days by task") {
		t.Errorf("a table with numbers:\n%s", r.stderr)
	}
}

// Two columns of numbers under --type range are a before and an after: a
// dot at each, named in the legend, in their unit (t515).
func TestCSVDrawsABeforeAndAnAfter(t *testing.T) {
	const pages = "page,before,after\n/docs,$420,$120\n/home,$1380,$180\n"
	o := chartOf(optionOf(t, csvIn(pages, "--type", "range", "--labels", "--name", "before=Before")))
	s := path(t, o, "series", 0)
	for _, c := range []struct {
		got  any
		want string
	}{
		{path(t, s, "shape"), `"dot"`}, {path(t, s, "data"), "[[420,120],[1380,180]]"}, {path(t, s, "from", "name"), `"Before"`}, {path(t, s, "to", "name"), `"after"`},
		{path(t, s, "label", "formatter"), `"${c:,}"`}, {path(t, o, "xAxis", "axisLabel", "formatter"), `"${value}"`},
	} {
		if got := jsonOf(c.got); got != c.want {
			t.Errorf("%s, want %s", got, c.want)
		}
	}
	// With no --type they are bars side by side, as they were.
	if r := csvIn(pages); !strings.Contains(r.stderr, "bar of before, after by page") {
		t.Errorf("no --type:\n%s", r.stderr)
	}
	// Far from 0, the axis runs about them; whole numbers that could be
	// years are numbers, and years are dates.
	r := csvIn("k,a,b\nx,1200,1800\ny,1300,1700\n", "--type", "range")
	if o := chartOf(optionOf(t, r)); path(t, o, "xAxis", "scale") != true || !strings.Contains(r.stderr, "the axis runs about the numbers, not from 0: --from-zero draws it from 0") {
		t.Errorf("about its numbers: %s\n%s", jsonOf(path(t, o, "xAxis")), r.stderr)
	}
	if o := chartOf(optionOf(t, csvIn("k,a,b\nx,1200,1800\ny,1300,1700\n", "--type", "range", "--from-zero"))); strings.Contains(jsonOf(path(t, o, "xAxis")), "scale") {
		t.Errorf("--from-zero: %s", jsonOf(path(t, o, "xAxis")))
	}
	if o := chartOf(optionOf(t, csvIn("who,from,to\nTruman,1945,1953\n", "--type", "range"))); path(t, o, "xAxis", "type") != "time" {
		t.Errorf("years: %s", jsonOf(path(t, o, "xAxis")))
	}
}

// Rows a range cannot draw as the rest are said to be so, by name or by
// line; long names leave the plot its room, and many rows theirs.
func TestCSVRangeOfAwkwardRows(t *testing.T) {
	r := csvIn("task,start,end\nA,2026-01-05,\nB,2026-03-02,2026-02-20\nC,2026-01-05,2026-01-05\n")
	for _, want := range []string{"1 row with no start or no end is drawn with no bar: A\n", "end before start on line 3: -y names the start first\n"} {
		if !strings.Contains(r.stderr, want) {
			t.Errorf("no %q in\n%s", want, r.stderr)
		}
	}
	if got := jsonOf(path(t, chartOf(optionOf(t, r)), "series", 0, "data", 0)); got != "[1767571200000,null]" {
		t.Errorf("a blank end: %s", got)
	}
	long := strings.Repeat("A name ", 20)
	r = csvIn("task,start,end\n" + long + ",2026-01-05,2026-02-09\n")
	name := path(t, chartOf(optionOf(t, r)), "yAxis", "data", 0).(string)
	if !strings.HasSuffix(name, "…") || textWidth(name, 12) > 240 || !strings.Contains(r.stderr, "1 name of task runs past two fifths of the chart and is cut short") {
		t.Errorf("a long name: %q\n%s", name, r.stderr)
	}
	var many strings.Builder
	many.WriteString("task,start,end\n")
	for i := range 40 {
		fmt.Fprintf(&many, "Task %d,2026-01-05,2026-02-09\n", i)
	}
	r = csvIn(many.String())
	if got := jsonOf(path(t, optionOf(t, r), "height")); got != "1028" || !strings.Contains(r.stderr, "40 rows: laid out 1028 high, for room for each row") {
		t.Errorf("40 rows: %s high\n%s", got, r.stderr)
	}
	// A number of 309 figures takes no more than a quarter of the width.
	o := chartOf(optionOf(t, csvIn("k,a,b\nx,-9999999999999,1e308\ny,0,1\n", "--type", "range", "--labels")))
	if right := path(t, o, "grid", "right").(float64); right > 200 {
		t.Errorf("the right edge is %v", right)
	}
}

// What a range cannot be drawn of is said with what to give.
func TestCSVRangeMistakes(t *testing.T) {
	for _, c := range []struct {
		csv  string
		args []string
		code int
		want string
	}{
		{"task,start,end\nA,2026-01-05,TBD\nB,2026-01-06,2026-02-01\n", nil, 3, `line 2: end is "TBD", not a date`},
		{"k,a,b,c\nA,1,2,3\n", []string{"--type", "range"}, exitUsage, "stdin has 3, a, b and c: -y names the two, -y start,end"},
		{"k,a\nA,1\n", []string{"--type", "range"}, exitUsage, "stdin has 1, a: -y names the two"},
		{"k,a,b\nA,1,2\n", []string{"--type", "range", "-y", "a"}, exitUsage, "and -y names 1: -y start,end"},
		{"k,a,b\nA,1,2\n", []string{"--type", "range", "-y", "a,a"}, exitUsage, "-y names a twice"},
		{"k,a,b\nA,1,2\n", []string{"--type", "range", "-y", "k,a"}, exitUsage, "-y names k, which is the column of names"},
		{"k,a,b\nA,2026-01-05,2\n", []string{"--type", "range", "-y", "a,b"}, exitUsage, "a holds dates where b holds numbers"},
		{"k,a,b\nA,,\nB,1,\n", []string{"--type", "range", "-y", "a,b"}, 3, "stdin's b holds no numbers, only gaps"},
		{plan, []string{"--type", "range", "--sort", "desc"}, exitUsage, "--sort and --order are not a range's"},
		{plan, []string{"--type", "range", "--log", "y"}, exitUsage, "--log"},
	} {
		if r := csvIn(c.csv, c.args...); r.code != c.code || !strings.Contains(r.stderr, c.want) {
			t.Errorf("%q: exit %d, want %d and %q in\n%s", c.args, r.code, c.code, c.want, r.stderr)
		}
	}
	// A plan's own flags that a range does not take leave csv as it was.
	if r := csvIn(plan, "--count"); r.code != exitOK || !strings.Contains(r.stderr, "count") {
		t.Errorf("--count: exit %d\n%s", r.code, r.stderr)
	}
}

// A long name up the side of lying bars is cut as a range's is (t517):
// one of 140 letters took the chart's whole width, and no bar was drawn.
// A mark still finds its row by the name as the file writes it.
func TestALongNameBesideLyingBarsIsCut(t *testing.T) {
	long := strings.TrimSpace(strings.Repeat("A name ", 20))
	file := "team,closed,open\n" + long + ",42,7\nSearch,35,9\n"
	for _, args := range [][]string{{"--type", "bar-horizontal"}, {"--type", "bar-horizontal", "--split"}, {"--type", "bar-horizontal", "--slide"}} {
		r := csvIn(file, args...)
		o := chartOf(optionOf(t, r))
		var axis any = o["yAxis"]
		if list, ok := axis.([]any); ok {
			axis = list[0]
		}
		names := axis.(map[string]any)["data"].([]any)
		name, most := names[0].(string), float64(csvPlot{slide: len(args) == 3}.canvasWidth())*2/5
		if !strings.HasSuffix(name, "…") || textWidth(name, 12*most/240) > most || names[1] != "Search" ||
			!strings.Contains(r.stderr, "1 name of team runs past two fifths of the chart and is cut short: a larger -w has more room\n") {
			t.Errorf("%q: %q\n%s", args, name, r.stderr)
		}
	}
	if r := csvIn(file, "--type", "bar-horizontal", "-w", "2400"); strings.Contains(r.stderr, "cut short") || !strings.Contains(r.stdout, long) {
		t.Errorf("at 2400 wide: %s", r.stderr)
	}
	if r := csvIn("team,closed\nPayments,42\nSearch,35\n", "--type", "bar-horizontal"); strings.Contains(r.stderr, "cut short") {
		t.Errorf("short names: %s", r.stderr)
	}
}
