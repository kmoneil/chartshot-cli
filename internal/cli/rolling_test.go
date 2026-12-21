package cli

import (
	"fmt"
	"strings"
	"testing"
)

// --rolling N draws each series as the mean of its row and the N-1
// before it, named for it, with the numbers themselves faint behind in
// the same colour (t223): named alike, the server colours the two as
// one and the legend has one name.
func TestCSVRollingMeans(t *testing.T) {
	const loss = "step,loss\n1,2.3\n2,1.9\n3,2.1\n4,1.4\n5,1.6\n6,1.1\n"
	r := csvIn(loss, "--rolling", "3")
	o := optionOf(t, r)
	if got := jsonOf(path(t, o, "series", 0, "data")); got != `[[1,null],[2,null],[3,2.1],[4,1.8],[5,1.7],[6,1.367]]` || path(t, o, "series", 0, "name") != "loss (3-point mean)" {
		t.Errorf("the mean: %s", jsonOf(path(t, o, "series", 0)))
	}
	if got := jsonOf(path(t, o, "series", 1)); got != `{"data":[[1,2.3],[2,1.9],[3,2.1],[4,1.4],[5,1.6],[6,1.1]],"lineStyle":{"opacity":0.4,"width":1},"name":"loss (3-point mean)","showSymbol":false,"type":"line","z":1}` {
		t.Errorf("the numbers behind: %s", got)
	}
	// The axis is about the numbers, which reach past their means.
	if !strings.Contains(r.stderr, "--rolling 3: each point is the mean of its row and the 2 before it, the first 2 left out") ||
		!strings.Contains(r.stderr, "about the numbers, 1.1 to 2.3,") {
		t.Errorf("stderr:\n%s", r.stderr)
	}
	// Named for the dates' step, a gap left out of its window, and a
	// window of gaps one.
	days := "day,visits\n2026-01-01,10\n2026-01-02,20\n2026-01-03,\n2026-01-04,\n2026-01-05,40\n"
	o = optionOf(t, csvIn(days, "--rolling", "2"))
	if got := jsonOf(path(t, o, "series", 0, "data")); !strings.HasSuffix(got, `,null],[1767312000000,15],[1767398400000,20],[1767484800000,null],[1767571200000,40]]`) || path(t, o, "series", 0, "name") != "visits (2-day mean)" {
		t.Errorf("days: %s %s", path(t, o, "series", 0, "name"), got)
	}
	// A mean ends where its series does, and begins n-1 rows into its
	// numbers, where a run starts late (t311): a run that stopped at step
	// 2370 drew a mean of its last few to 2600.
	runs := "step,a,b\n0,1,\n1,2,\n2,3,5\n3,nan,6\n4,nan,7\n5,nan,8\n"
	o = optionOf(t, csvIn(runs, "--rolling", "3"))
	if got := jsonOf(path(t, o, "series", 0, "data")); got != `[[0,null],[1,null],[2,2],[3,null],[4,null],[5,null]]` {
		t.Errorf("ended: %s", got)
	}
	if got := jsonOf(path(t, o, "series", 1, "data")); got != `[[0,null],[1,null],[2,null],[3,null],[4,6],[5,7]]` {
		t.Errorf("begun late: %s", got)
	}
	uneven := "day,visits\n2026-01-01,10\n2026-01-02,20\n2026-01-05,40\n"
	if r := csvIn(uneven, "--rolling", "2"); !strings.Contains(r.stderr, "the dates are not evenly apart, so each mean's 2 rows are no one length of time") ||
		!strings.Contains(r.stderr, "its row and the one before it, the first left out") {
		t.Errorf("uneven:\n%s", r.stderr)
	}
	// --highlight names a column, and fades a mean and its numbers both.
	two := "step,train,val\n1,2.3,2.4\n2,1.9,2.2\n3,2.1,2.0\n"
	o = optionOf(t, csvIn(two, "--rolling", "2", "--highlight", "val"))
	if path(t, o, "series", 0, "itemStyle", "color") != fadedColour || path(t, o, "series", 2, "itemStyle", "color") != fadedColour || path(t, o, "series", 3, "itemStyle") != nil {
		t.Errorf("highlighted: %s", jsonOf(path(t, o, "series")))
	}
	// Laid over its own option again, the numbers stay faint and the
	// mean bold: the second series of a name is laid over the second.
	inTempDir(t, map[string]string{"mine.json": jsonOf(optionOf(t, csvIn(two, "--rolling", "2")))})
	o = optionOf(t, csvIn(two, "--rolling", "2", "--over", "mine.json"))
	if path(t, o, "series", 0, "lineStyle", "opacity") != nil || path(t, o, "series", 2, "lineStyle", "opacity") != 0.4 {
		t.Errorf("laid over: %s", jsonOf(path(t, o, "series")))
	}
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"--rolling", "1"}, "so N is 2 or more, and was given 1"},
		{[]string{"--rolling", "2", "--type", "bar"}, "--type bar is not a line"},
		{[]string{"--rolling", "2", "--target", "2"}, "--rolling draws means, and --target"},
		{[]string{"--rolling", "9"}, "--rolling 9 is a mean of 9 rows, and stdin has 3"},
	} {
		if r := csvIn(two, c.args...); r.code != exitUsage || !strings.Contains(r.stderr, c.want) {
			t.Errorf("%v: exit %d\n%s", c.args, r.code, r.stderr)
		}
	}
}

// A column with a number on fewer than half its rows is said, under
// --rolling, to be averaged from a few of them, lagging in steps (t431):
// a loss logged every tenth step drew a '15-point mean' of one or two
// numbers, a staircase behind its curve, and nothing said so. A column
// logged at each row is not said.
func TestCSVRollingSaysASparseColumnsMeansAreOfFew(t *testing.T) {
	var b strings.Builder
	b.WriteString("step,train_loss,val_loss\n")
	for s := 1; s <= 60; s++ {
		v := ""
		if s%10 == 0 {
			v = fmt.Sprint(3 - float64(s)/30)
		}
		fmt.Fprintf(&b, "%d,%g,%s\n", s, 2-float64(s)/60, v)
	}
	r := csvIn(b.String(), "--rolling", "15")
	if want := "val loss holds a number on 6 of its 51 rows, so each 15-row mean of it is of 1 or 2 of them, and lags in steps: drawn alone without --rolling (-y val_loss) it is as logged"; r.code != 0 || !strings.Contains(r.stderr, want) {
		t.Errorf("exit %d: %s", r.code, r.stderr)
	}
	if strings.Contains(r.stderr, "train loss holds") {
		t.Errorf("a full column said: %s", r.stderr)
	}
}

// --rolling N:COLUMN smooths the columns it names alone (t446): a
// training loss smoothed beside a validation loss logged as it was took
// a script. The rest are drawn once, as they are; a faint copy is drawn
// behind the smoothed alone, and --highlight fades each as its column.
func TestCSVRollingSmoothsTheColumnsItNames(t *testing.T) {
	const losses = "step,train_loss,val_loss\n0,2.0,2.1\n1,1.8,\n2,1.9,1.9\n3,1.5,\n4,1.6,1.7\n5,1.2,\n"
	r := csvIn(losses, "--rolling", "3:train_loss")
	o := chartOf(optionOf(t, r))
	var names []string
	for _, s := range path(t, o, "series").([]any) {
		names = append(names, path(t, s, "name").(string))
	}
	if got := strings.Join(names, " | "); got != "train loss (3-point mean) | val loss | train loss (3-point mean)" {
		t.Errorf("series: %s", got)
	}
	if got := jsonOf(numbersOf(path(t, o, "series", 1, "data"))); got != "[2.1,null,1.9,null,1.7,null]" {
		t.Errorf("val loss as logged: %s", got)
	}
	if !strings.Contains(r.stderr, "--rolling 3: each point of train_loss is the mean of its row and the 2 before it") {
		t.Errorf("stderr: %s", r.stderr)
	}
	o = chartOf(optionOf(t, csvIn(losses, "--rolling", "3:train_loss", "--highlight", "val_loss")))
	if path(t, o, "series", 0, "itemStyle", "color") != fadedColour || path(t, o, "series", 2, "itemStyle", "color") != fadedColour || path(t, o, "series", 1, "itemStyle") != nil {
		t.Errorf("--highlight: %s", jsonOf(path(t, o, "series")))
	}
	for args, want := range map[string]string{
		"--rolling 3:nope":                   "--rolling names `nope`",
		"--rolling 3:val_loss -y train_loss": "--rolling names val_loss, which is not drawn",
	} {
		if r := csvIn(losses, strings.Fields(args)...); r.code != exitUsage || !strings.Contains(r.stderr, want) {
			t.Errorf("%s: exit %d, %s", args, r.code, r.stderr)
		}
	}
}

// --rolling in panels (t446): a long table's runs, --by run with two
// -y, a smoothed panel each, where it was refused ('draws the means on
// one chart'); and --split's. Each mean in its run's panel, named for
// its measure as the legend has it, its numbers faint behind it there:
// named for its mean, every run's fell into the first panel.
func TestCSVRollingInPanels(t *testing.T) {
	const runs = "step,run,train,val\n0,a,2.0,2.1\n1,a,1.8,2.0\n2,a,1.6,1.9\n0,b,2.2,2.3\n1,b,1.7,2.0\n2,b,1.5,1.8\n"
	o := chartOf(optionOf(t, csvIn(runs, "--by", "run", "-y", "train,val", "--rolling", "2")))
	var got []string
	for _, s := range path(t, o, "series").([]any) {
		faint := path(t, s, "lineStyle", "opacity") != nil
		got = append(got, fmt.Sprintf("%v@%v%s", path(t, s, "name"), path(t, s, "xAxisIndex"), map[bool]string{true: " faint"}[faint]))
	}
	if want := "train@0 val@0 train@1 val@1 train@0 faint val@0 faint train@1 faint val@1 faint"; strings.Join(got, " ") != want {
		t.Errorf("series: %s\nwant %s", strings.Join(got, " "), want)
	}
	// A measure named: smoothed in each run's panel, val as logged.
	o = chartOf(optionOf(t, csvIn(runs, "--by", "run", "-y", "train,val", "--rolling", "2:train")))
	if n := len(path(t, o, "series").([]any)); n != 6 || path(t, o, "series", 4, "name") != "train" || path(t, o, "series", 5, "xAxisIndex") != float64(1) {
		t.Errorf("train in each panel: %s", jsonOf(path(t, o, "series")))
	}
	// By the file's own name where the panels space it, or --name gave
	// another (t470).
	for _, c := range [][]string{{"--rolling", "2:train_loss"}, {"--rolling", "2:train loss"}, {"--rolling", "2:train_loss", "--name", "train_loss=T"}, {"--rolling", "2:T", "--name", "train_loss=T"}} {
		r := csvIn(strings.Replace(runs, "train,val", "train_loss,val", 1), append([]string{"--by", "run", "-y", "train_loss,val"}, c...)...)
		if r.code != 0 {
			t.Errorf("%v: %+v", c, r)
		} else if n := len(path(t, chartOf(optionOf(t, r)), "series").([]any)); n != 6 {
			t.Errorf("%v: %d series", c, n)
		}
	}
	for _, name := range []string{"train_loss", "train loss", "T"} {
		r := csvIn("step,train_loss,val\n0,2.0,2.1\n1,1.8,2.0\n2,1.6,1.9\n", "--name", "train_loss=T", "--rolling", "2:"+name)
		if r.code != 0 && name != "train loss" {
			t.Errorf("--name and %s: %+v", name, r)
		}
	}
	const wide = "step,train,val\n0,2.0,2.1\n1,1.8,2.0\n2,1.6,1.9\n"
	o = chartOf(optionOf(t, csvIn(wide, "--split", "--rolling", "2:train")))
	if n := len(path(t, o, "grid").([]any)); n != 2 || path(t, o, "series", 2, "yAxisIndex") != float64(0) {
		t.Errorf("--split: %d panels, %s", n, jsonOf(path(t, o, "series")))
	}
}

// --rolling ema:N draws an exponential moving average over a span of N
// (t446), as training dashboards draw one: each number before weighs
// (N-1)/(N+1) of the next, the average of the weights given so far, so
// that it starts at the first row. 1, 2, 3 over a span of 3 is 1, 1.667
// and 2.429; a gap is passed over, 1 and 3 about it 1 and 2.333.
func TestCSVRollingExponentialMovingAverage(t *testing.T) {
	r := csvIn("step,loss,val\n0,1,1\n1,2,\n2,3,3\n", "--rolling", "ema:3")
	o := chartOf(optionOf(t, r))
	if got := jsonOf([]any{numbersOf(path(t, o, "series", 0, "data")), numbersOf(path(t, o, "series", 1, "data"))}); got != "[[1,1.667,2.429],[1,null,2.333]]" {
		t.Errorf("averages: %s", got)
	}
	if path(t, o, "series", 0, "name") != "loss (3-point EMA)" || !strings.Contains(r.stderr, "--rolling ema:3: each point is the exponential moving average of its row and those before it, each weighing 0.5 of the one after it (a span of 3)") {
		t.Errorf("%v: %s", path(t, o, "series", 0, "name"), r.stderr)
	}
	// With a column named: that column alone.
	if o := chartOf(optionOf(t, csvIn("step,loss,val\n0,1,1\n1,2,2\n2,3,3\n", "--rolling", "ema:2:loss"))); path(t, o, "series", 1, "name") != "val" {
		t.Errorf("ema:2:loss: %s", jsonOf(path(t, o, "series")))
	}
}
