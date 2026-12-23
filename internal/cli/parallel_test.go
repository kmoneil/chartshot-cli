package cli

import (
	"strings"
	"testing"
)

// runs is a sweep: each run's optimiser, learning rate, depth and score,
// r6's score blank.
const runs = "run,opt,lr,depth,score\nr1,adam,0.001,4,0.91\nr2,sgd,0.01,6,0.84\nr3,adam,0.0003,8,0.93\nr4,rmsprop,0.003,4,0.88\nr5,sgd,0.03,2,0.79\nr6,adam,0.002,5,\n"

// --type parallel draws each row as a line across an axis for each
// column -y names, coloured on a scale by the last, the highest drawn
// over the rest; each axis about its own numbers, --log's on a log scale
// from a power of ten to a power of ten, and a column of names an axis
// of its names (t371). A sweep was drawn by writing the parallel option
// by hand.
func TestCSVDrawsRowsAsParallelLines(t *testing.T) {
	r := csvIn(runs, "--type", "parallel", "-y", "opt,lr,depth,score", "--log", "lr")
	o := chartOf(optionOf(t, r))
	if got := jsonOf(path(t, o, "parallelAxis")); got != `[{"data":["adam","sgd","rmsprop"],"dim":0,"name":"opt","type":"category"},{"dim":1,"max":0.1,"min":0.0001,"name":"lr","type":"log"},{"dim":2,"name":"depth","scale":true},{"dim":3,"name":"score","scale":true}]` {
		t.Errorf("axes: %s", got)
	}
	if got := jsonOf(path(t, o, "series", 0, "data", 0)); got != `{"name":"r5","value":["sgd",0.03,2,0.79]}` {
		t.Errorf("the lowest score first, under the rest: %s", got)
	}
	if got := jsonOf(path(t, o, "series", 0, "data", 4)); got != `{"name":"r3","value":["adam",0.0003,8,0.93]}` {
		t.Errorf("the highest last, over the rest: %s", got)
	}
	if jsonOf(path(t, o, "visualMap", "dimension")) != "3" || jsonOf(path(t, o, "visualMap", "min")) != "0.79" || jsonOf(path(t, o, "visualMap", "max")) != "0.93" {
		t.Errorf("scale: %s", jsonOf(path(t, o, "visualMap")))
	}
	for _, want := range []string{
		"parallel coordinates of 5 rows across 4 axes (opt, lr, depth and score), each row a line coloured by its score, from 0.79 pale to 0.93 dark, the highest drawn over the rest\n",
		"1 row left out for a blank cell, all on score: run r6\n",
		"lr on a log scale (--log)\n",
	} {
		if !strings.Contains(r.stderr, want) {
			t.Errorf("no %q in\n%s", want, r.stderr)
		}
	}
	// With no -y, each column of numbers but x; --print a row a line.
	r = csvIn(runs, "--type", "parallel", "--print")
	if lines := strings.Split(r.stdout, "\n"); len(lines) < 2 || strings.Join(strings.Fields(lines[0]), " ") != "run lr depth score" || strings.Join(strings.Fields(lines[1]), " ") != "r5 0.03 2 0.79" {
		t.Errorf("--print:\n%s", r.stdout)
	}
}

// What is wrong with a parallel chart's axes or options is said with
// what to give.
func TestCSVParallelMistakes(t *testing.T) {
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"-y", "score,opt"}, "the lines are coloured by the last axis, and opt is of names: -y names a column of numbers last, a score"},
		{[]string{"-y", "score"}, "a parallel chart draws a row across two axes or more, and has 1: -y names the columns, each an axis"},
		{[]string{"--log", "width"}, "--log names the axes on a log scale, and width is none of them: lr, depth and score"},
		{[]string{"-y", "opt,lr,score", "--log", "opt"}, "--log names opt, an axis of names, which has no scale"},
		{[]string{"--by", "opt"}, "--by's names as the lines' colours wait on the engine"},
		{[]string{"--labels"}, "--labels is not a parallel chart's: it draws each row as a line across an axis for each column, coloured by the last"},
	} {
		if r := csvIn(runs, append([]string{"--type", "parallel"}, c.args...)...); r.code == 0 || !strings.Contains(r.stderr, c.want) {
			t.Errorf("%v: exit %d\n%s", c.args, r.code, r.stderr)
		}
	}
	if r := csvIn("run,lr,score\na,0,0.5\nb,0.1,0.7\n", "--type", "parallel", "--log", "lr"); r.code == 0 || !strings.Contains(r.stderr, "stdin, line 2: lr is 0, and a log axis has nothing at 0 or under") {
		t.Errorf("--log of 0: %+v", r)
	}
}

// --highlight picks a parallel chart's rows out by a number on an axis
// (t503): those at or past it in colour, drawn over the rest in grey,
// the key counting each. 59 lines on one blue scale hid the runs at
// 0.90 or better.
func TestCSVParallelHighlightPicksRowsOut(t *testing.T) {
	const sweep = "run,lr,depth,score\na,0.1,2,0.95\nb,0.01,4,0.6\nc,0.001,8,0.91\nd,0.01,2,0.7\ne,0.1,8,0.5\n"
	r := csvIn(sweep, "--type", "parallel", "--highlight", "score >= 0.9")
	if r.code != 0 || !strings.Contains(r.stderr, "each row a line: the 2 with score >= 0.9 in colour, drawn over the 3 others in grey\n") {
		t.Fatalf("%+v", r.stderr)
	}
	o := chartOf(optionOf(t, r))
	key := path(t, o, "visualMap").(map[string]any)
	pieces := key["pieces"].([]any)
	lit, rest := pieces[0].(map[string]any), pieces[1].(map[string]any)
	if key["type"] != "piecewise" || key["dimension"] != 2.0 || lit["gte"] != 0.9 || lit["label"] != "score ≥ 0.9 (2)" || lit["color"] != parallelScale[1] ||
		rest["lt"] != 0.9 || rest["label"] != "the rest (3)" || rest["color"] != parallelRest {
		t.Errorf("the key: %v", key)
	}
	// Those picked out are last, drawn over the rest.
	data := path(t, o, "series", 0, "data").([]any)
	var order []string
	for _, d := range data {
		order = append(order, d.(map[string]any)["name"].(string))
	}
	if got := strings.Join(order, ""); got != "ebdca" {
		t.Errorf("the rows are drawn in the order %s", got)
	}
	// On another axis, and under a value.
	r = csvIn(sweep, "--type", "parallel", "--highlight", "depth<4")
	if rest := path(t, chartOf(optionOf(t, r)), "visualMap", "pieces", 1).(map[string]any); rest["gte"] != 4.0 || !strings.Contains(r.stderr, "the 2 with depth < 4 in colour") {
		t.Errorf("depth < 4: %v\n%s", rest, r.stderr)
	}
	for arg, want := range map[string]string{
		"score >= 2":    "--highlight's score >= 2 picks out none of the 5 rows, and leaves no line apart from the rest: score runs from 0.5 to 0.95",
		"score > 0":     "picks out every one of the 5 rows",
		"acc >= 0.9":    "--highlight names `acc`, and it is none of the axes: lr, depth and score",
		"score is good": "--highlight picks a parallel chart's rows out by a number on an axis, COLUMN >= NUMBER (val_acc >= 0.9; or >, <= or <), and was given `score is good`",
		"score >= high": "and `high` is no number",
	} {
		if r := csvIn(sweep, "--type", "parallel", "--highlight", arg); r.code != exitUsage || !strings.Contains(r.stderr, want) {
			t.Errorf("%s: exit %d\n%s", arg, r.code, r.stderr)
		}
	}
	if r := csvIn("run,opt,score\na,adam,0.9\nb,sgd,0.5\n", "--type", "parallel", "-y", "opt,score", "--highlight", "opt > 1"); r.code != exitUsage || !strings.Contains(r.stderr, "--highlight compares numbers, and opt is an axis of names") {
		t.Errorf("an axis of names: %+v", r)
	}
}
