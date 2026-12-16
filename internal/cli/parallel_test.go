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
