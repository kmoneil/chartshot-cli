package cli

import (
	"math"
	"slices"
	"strings"
	"testing"
)

// replicates is a dose's responses, three or four each: 0's mean is
// 1.2, its standard deviation 0.3.
const replicates = "dose,response\n0,1.2\n0,1.5\n0,0.9\n1,2.4\n1,2.9\n1,2.2\n10,5.1\n10,6.3\n10,5.8\n100,8.8\n100,9.4\n100,7.9\n100,9.9\n"

// --mean --spread draws each mean's spread as --low-high draws a
// group's lowest and highest, and the note says which spread and of how
// many rows; --points each row as a dot over its bar (t368). Each was
// worked out by a script first, the chart's whiskers and dots by hand.
func TestCSVMeanWithItsSpreadAndPoints(t *testing.T) {
	for spread, want := range map[string]string{
		// 1.2 ± 0.3; ± 0.3/√3; ± t(0.975, 2) 4.3027 × 0.3/√3.
		"sd": "[0.9,1.5]", "se": "[1.02679,1.37321]", "ci": "[0.454759,1.94524]",
	} {
		r := csvIn(replicates, "--mean", "--spread", spread, "--points")
		o := chartOf(optionOf(t, r))
		if got := jsonOf(path(t, o, "series", 0, "errorBar", "data", 0)); got != want {
			t.Errorf("--spread %s: dose 0's whisker %s, want %s", spread, got, want)
		}
		if !strings.Contains(r.stderr, "(--spread "+spread+"), of 3 to 4 rows each\n") || !strings.Contains(r.stderr, "each of the 13 rows is a dot over its bar (--points)\n") {
			t.Errorf("--spread %s:\n%s", spread, r.stderr)
		}
		dots := path(t, o, "series", 1)
		if jsonOf(path(t, dots, "type")) != `"scatter"` || len(path(t, dots, "data").([]any)) != 13 || jsonOf(path(t, dots, "data", 3)) != "[1,2.4]" {
			t.Errorf("--points: %s", jsonOf(dots))
		}
	}
	// A name of one row has no spread, and is named.
	r := csvIn(replicates+"1000,12\n", "--mean", "--spread", "sd")
	if !strings.Contains(r.stderr, "of 1 to 4 rows each; 1000 has one row, and no spread\n") {
		t.Errorf("one row:\n%s", r.stderr)
	}
	// Against a limit, the mean alone is held to it: a spread's end is
	// no row's. 10's mean of 5.73 is under 6, its sd's end over it.
	r = csvIn(replicates, "--mean", "--spread", "sd", "--limit", "6")
	if !strings.Contains(r.stderr, "1 of 4 is over the limit of 6, drawn in red: 100\n") {
		t.Errorf("a limit:\n%s", r.stderr)
	}
}

// Student's t at 0.975 is the table's to 30 degrees of freedom, and past
// it near the known values.
func TestStudentT975(t *testing.T) {
	for df, want := range map[int]float64{1: 12.7062, 2: 4.3027, 10: 2.2281, 30: 2.0423, 40: 2.0211, 60: 2.0003, 120: 1.9799, 1000: 1.9623} {
		if got := studentT975(df); math.Abs(got-want) > 1e-4 {
			t.Errorf("t(0.975, %d) = %.5f, want %.4f", df, got, want)
		}
	}
}

// What is wrong with --spread and --points is said with what to give.
func TestCSVSpreadMistakes(t *testing.T) {
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"--spread", "sd"}, "--spread draws the spread of the rows put into one about their mean: give --mean"},
		{[]string{"--mean", "--spread", "mad"}, "--spread takes sd (a standard deviation either side of the mean), se (its standard error) or ci (its 95% confidence interval), and was given `mad`"},
		{[]string{"--median", "--spread", "sd"}, "--spread sd is about a mean: give --mean, or --median --low-high for each one's lowest and highest"},
		{[]string{"--mean", "--spread", "sd", "--low-high"}, "--spread and --low-high each draw whiskers about the mean"},
		{[]string{"--points"}, "--points draws each row put into one as a dot over its mean or median: give --mean or --median"},
		{[]string{"--mean", "--points", "--type", "pie"}, "--points draws dots over a line or bars, and --type pie is neither"},
		{[]string{"--mean", "--spread", "se", "--split"}, "--spread draws a band about each line, or whiskers on each bar, in one plot: leave out --split"},
	} {
		if r := csvIn(replicates, c.args...); r.code != exitUsage || !strings.Contains(r.stderr, c.want) {
			t.Errorf("%v: exit %d\n%s", c.args, r.code, r.stderr)
		}
	}
	if r := csvIn("g,a,b\nx,1,2\nx,3,4\n", "--mean", "--points"); r.code != exitUsage || !strings.Contains(r.stderr, "beside 2 bars at a place a dot would need its bar's place (a, b): --type line draws a dot over each line, or -y one column") {
		t.Errorf("two columns: %s", r.stderr)
	}
}

// --points with --by draws each name's rows as dots of its colour over
// its line, its mean with its spread (t433): grouped means with every
// replicate, a lab's figure, were refused in words of grouped bars,
// though --type line was asked.
func TestCSVPointsOverEachNamesLine(t *testing.T) {
	const doses = "dose,genotype,response\n1,WT,10\n1,WT,12\n1,KO,6\n1,KO,7\n10,WT,14\n10,WT,15\n10,KO,9\n10,KO,8\n"
	r := csvIn(doses, "-x", "dose", "-y", "response", "--by", "genotype", "--mean", "--spread", "sd", "--points", "--type", "line")
	o := optionOf(t, r)
	var dots []string
	for _, s := range path(t, o, "series").([]any) {
		if m := s.(map[string]any); m["type"] == "scatter" {
			dots = append(dots, jsonOf(m["itemStyle"].(map[string]any)["color"])+" "+jsonOf(m["data"]))
		}
	}
	if want := []string{`"palette(0)" [[1,10],[1,12],[10,14],[10,15]]`, `"palette(1)" [[1,6],[1,7],[10,9],[10,8]]`}; !slices.Equal(dots, want) {
		t.Errorf("dots: %q", dots)
	}
	if !strings.Contains(r.stderr, "each of the 8 rows is a dot over the line (--points)") {
		t.Errorf("stderr: %s", r.stderr)
	}
}
