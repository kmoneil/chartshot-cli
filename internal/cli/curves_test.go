package cli

import (
	"fmt"
	"strings"
	"testing"
)

// tied is two positives and two negatives, a positive and a negative
// sharing the score 0.5: the AUC is 3.5 of 4 pairs, the tie half one.
const tied = "case,label,score\na,1,0.9\nb,0,0.5\nc,1,0.5\nd,0,0.1\n"

// --type roc draws each score column's ROC curve against the labels,
// its AUC by its name, the diagonal dashed; rows of one score are one
// step, a diagonal (t372). The curves were worked out by a script and
// their points typed into a line chart.
func TestCSVDrawsROCCurves(t *testing.T) {
	r := csvIn(tied, "--type", "roc")
	o := chartOf(optionOf(t, r))
	if got := jsonOf(path(t, o, "series", 0)); got != `{"data":[[0,0],[0,0.5],[0.5,1],[1,1]],"lineStyle":{"width":2},"name":"score (AUC 0.875)","symbol":"none","type":"line"}` {
		t.Errorf("curve: %s", got)
	}
	if jsonOf(path(t, o, "series", 1, "name")) != `"Chance"` || jsonOf(path(t, o, "series", 1, "data")) != `[[0,0],[1,1]]` ||
		jsonOf(path(t, o, "series", 1, "lineStyle", "type")) != `"dashed"` {
		t.Errorf("chance: %s", jsonOf(path(t, o, "series", 1)))
	}
	if jsonOf(path(t, o, "xAxis", "name")) != `"False positive rate"` || jsonOf(path(t, o, "yAxis", "max")) != "1" {
		t.Errorf("axes: %s %s", jsonOf(path(t, o, "xAxis")), jsonOf(path(t, o, "yAxis")))
	}
	for _, want := range []string{
		"ROC curves of score against label, 1 the positive: 4 rows, 2 positive; AUC score 0.875\n",
		"scores shared by rows of both labels, each one step (a diagonal): score 1\n",
	} {
		if !strings.Contains(r.stderr, want) {
			t.Errorf("no %q in\n%s", want, r.stderr)
		}
	}
	// A score that goes the wrong way is said to.
	r = csvIn("label,score\ntrue,0.1\nfalse,0.9\ntrue,0.2\nfalse,0.8\n", "--type", "roc")
	if !strings.Contains(r.stderr, "score's AUC is 0.000, under chance: its higher scores go with the negatives") ||
		!strings.Contains(r.stderr, "true the positive") {
		t.Errorf("under chance:\n%s", r.stderr)
	}
}

// --type pr draws precision against recall as a staircase, each step's
// precision over the recall it adds, which the average precision sums,
// and the base rate dashed.
func TestCSVDrawsPrecisionRecallCurves(t *testing.T) {
	r := csvIn(tied, "--type", "pr")
	o := chartOf(optionOf(t, r))
	if got := jsonOf(path(t, o, "series", 0, "data")); got != `[[0,1],[0.5,1],[0.5,0.6667],[1,0.6667]]` || jsonOf(path(t, o, "series", 0, "name")) != `"score (AP 0.833)"` {
		t.Errorf("curve: %s %s", got, jsonOf(path(t, o, "series", 0, "name")))
	}
	if jsonOf(path(t, o, "series", 1, "name")) != `"Base rate 0.5"` || jsonOf(path(t, o, "series", 1, "data")) != `[[0,0.5],[1,0.5]]` {
		t.Errorf("base rate: %s", jsonOf(path(t, o, "series", 1)))
	}
	if !strings.Contains(r.stderr, "precision against recall of score against label, 1 the positive: 4 rows, 2 positive; average precision score 0.833\n") {
		t.Errorf("stderr:\n%s", r.stderr)
	}
	// Labels of other words, with --positive, its case as the file has
	// it; a row with no score is left out of that column's curve.
	r = csvIn("msg,kind,a,b\nm1,spam,0.9,0.8\nm2,ham,0.2,\nm3,Spam,0.7,0.6\nm4,ham,0.6,0.1\n", "--type", "pr", "--positive", "SPAM")
	if !strings.Contains(r.stderr, "of a and b against kind, spam the positive: 4 rows, 2 positive") ||
		!strings.Contains(r.stderr, "1 of b's rows left out for no score, its curve of the other 3") {
		t.Errorf("--positive:\n%s", r.stderr)
	}
}

// A long curve is drawn through fewer points, none further than half a
// pixel of 1,000 from it, and said to be.
func TestCSVCurvesOfManyRowsAreThinned(t *testing.T) {
	var b strings.Builder
	b.WriteString("label,score\n")
	seed := uint32(7)
	for range 10000 {
		seed = seed*1664525 + 1013904223
		label := seed >> 31
		seed = seed*1664525 + 1013904223
		fmt.Fprintf(&b, "%d,%.5f\n", label, float64(seed>>8)/float64(1<<24)+0.2*float64(label))
	}
	r := csvIn(b.String(), "--type", "roc")
	o := chartOf(optionOf(t, r))
	if n := len(path(t, o, "series", 0, "data").([]any)); n > 3000 || !strings.Contains(r.stderr, "drawn through fewer of their points, none of those left out further than 0.0005 of the axis from the line: score ") {
		t.Errorf("%d points\n%s", n, r.stderr)
	}
}

// What is wrong with a curve's labels or options is said with what to
// give.
func TestCSVCurvesMistakes(t *testing.T) {
	for _, c := range []struct {
		csv  string
		args []string
		want string
	}{
		{"msg,kind,score\na,spam,0.9\nb,ham,0.1\n", nil, "has no column of labels that are 0 and 1, or true and false: -x names the column of labels, and --positive the one a score should find"},
		{"msg,kind,score\na,spam,0.9\nb,ham,0.1\n", []string{"-x", "kind"}, "kind holds spam and ham, not 0 and 1 or true and false: --positive ham, or --positive spam, names the one a score should find"},
		{"kind,score\na,1\nb,0\nc,2\n", []string{"-x", "kind"}, "kind holds 3 labels (a, b and c): --positive NAME draws one against the rest"},
		{"kind,score\na,1\nb,0\n", []string{"-x", "kind", "--positive", "z"}, "--positive z is none of kind's labels: a and b"},
		{"label,score\n1,0.4\n1,0.3\n", nil, "every row's label is 1"},
		{tied, []string{"--split"}, "--split is not a curve's: it draws each score column's true positive rate against its false positive rate, a point a score"},
		{tied, []string{"--max", "2"}, "--max sets the value axis's top, and a curve's axes are rates, 0 to 1"},
	} {
		if r := csvIn(c.csv, append([]string{"--type", "roc"}, c.args...)...); r.code == 0 || !strings.Contains(r.stderr, c.want) {
			t.Errorf("%v: exit %d\n%s", c.args, r.code, r.stderr)
		}
	}
	if r := csvIn(tied, "--positive", "1"); r.code != exitUsage || !strings.Contains(r.stderr, "--positive names the label a score should find, for --type roc and --type pr") {
		t.Errorf("--positive alone: %+v", r)
	}
}

// The labels are found among a file's columns, or asked for (t552): with
// --positive 1 an id column that has a 1 in it was taken for them, and
// the same model scored 0.758 in place of 0.651; and a prediction of 0
// and 1 before the label, for the label. A column that numbers the rows
// is no model's score.
func TestCSVCurvesFindTheLabels(t *testing.T) {
	var b, pred strings.Builder
	b.WriteString("id,label,score\n")
	pred.WriteString("id,pred,label,score\n")
	for n := 1; n <= 20; n++ {
		label, score := n%2, float64(n*7%20)/20
		fmt.Fprintf(&b, "%d,%d,%v\n", n, label, score)
		fmt.Fprintf(&pred, "%d,%d,%d,%v\n", n, n/11, label, score)
	}
	auc := func(r result) string {
		_, after, _ := strings.Cut(r.stderr, "; AUC ")
		line, _, _ := strings.Cut(after, "\n")
		return line
	}
	want := auc(csvIn(b.String(), "--type", "roc", "-x", "label", "-y", "score"))
	for _, args := range [][]string{nil, {"--positive", "1"}, {"-x", "label"}} {
		r := csvIn(b.String(), append([]string{"--type", "roc"}, args...)...)
		if r.code != 0 || auc(r) != want || want == "" || !strings.Contains(r.stderr, "of score against label, 1 the positive") || !strings.Contains(r.stderr, "id numbers the rows, and is no score: -y id draws it") {
			t.Errorf("%v: exit %d, AUC %q, want %q\n%s", args, r.code, auc(r), want, r.stderr)
		}
	}
	for _, args := range [][]string{nil, {"--positive", "1"}} {
		r := csvIn(pred.String(), append([]string{"--type", "roc"}, args...)...)
		if r.code != exitUsage || !strings.Contains(r.stderr, "stdin's pred and label may each be the labels, and a curve holds scores against one: -x names it, as -x pred") {
			t.Errorf("%v, two of 0 and 1: exit %d, %s", args, r.code, r.stderr)
		}
	}
	if r := csvIn(b.String(), "--type", "roc", "-y", "id,score"); r.code != 0 || !strings.Contains(r.stderr, "id 0.") {
		t.Errorf("-y id draws it: %s", r.stderr)
	}
	// Of three labels, --positive's column is still the one that repeats.
	if r := csvIn("n,kind,score\n1,spam,0.9\n2,ham,0.2\n3,other,0.7\n4,spam,0.8\n", "--type", "roc", "--positive", "spam"); r.code != 0 || !strings.Contains(r.stderr, "of score against kind, spam the positive") {
		t.Errorf("three labels: %s", r.stderr)
	}
}
