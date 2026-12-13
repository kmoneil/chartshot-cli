package cli

import (
	"strings"
	"testing"

	"github.com/kmoneil/chartshot-cli/internal/exitcode"
)

// An A/B result's lift with its interval, from two columns of the file
// (t293): whiskers on bars, a band about a line, and against --target 0
// points on their side, red only where all of an interval lies under
// the line: a forest plot, where the statistics' tool and the chart's
// JSON written by hand were two steps.
func TestCSVDrawsEachRowsIntervalAndAForestPlot(t *testing.T) {
	const ab = "variant,lift,low,high\nRed button,2.1,0.5,3.7\nShort form,-0.8,-2.4,0.8\nNew copy,-2.6,-4.1,-1.1\n"
	r := csvIn(ab, "--low", "low", "--high", "high")
	o := optionOf(t, r)
	if got := jsonOf(path(t, o, "series")); strings.Contains(got, `"name":"low"`) || strings.Contains(got, `"name":"high"`) {
		t.Errorf("the interval's columns are drawn as series: %s", got)
	}
	if got := jsonOf(path(t, o, "series", 0, "errorBar")); got != `{"data":[[0.5,3.7],[-2.4,0.8],[-4.1,-1.1]]}` {
		t.Errorf("whiskers: %s", got)
	}
	if !strings.Contains(r.stderr, "the whisker on each bar runs from its row's low to its high (--low, --high)\n") {
		t.Errorf("stderr %s", r.stderr)
	}

	r = csvIn(ab, "-y", "lift", "--low", "low", "--high", "high", "--type", "bar-horizontal", "--target", "0")
	o = optionOf(t, r)
	if got := path(t, o, "series", 0, "type"); got != "scatter" {
		t.Errorf("a forest plot's rows are %v, not points", got)
	}
	if got := jsonOf(path(t, o, "series", 0, "data")); got != `[2.1,-0.8,{"itemStyle":{"color":"#d8312e"},"value":-2.6}]` {
		t.Errorf("only New copy, all of whose interval is under 0, is red: %s", got)
	}
	if got := jsonOf(path(t, o, "series", 0, "errorBar")); got != `{"data":[[0.5,3.7],[-2.4,0.8],[-4.1,-1.1]]}` {
		t.Errorf("forest whiskers: %s", got)
	}
	for _, note := range []string{"1 of 3 is under the target of 0, drawn in red: New copy\n", "each row is a point with a whisker from its low to its high (--low, --high), not a bar from 0, and is red only where all of it lies under the target of 0: a forest plot\n"} {
		if !strings.Contains(r.stderr, note) {
			t.Errorf("stderr %s\nwant %q", r.stderr, note)
		}
	}

	const weeks = "week,estimate,lo95,hi95\n2026-01-05,12,10,14\n2026-01-12,13,11,15.5\n2026-01-19,15,12,18\n2026-01-26,14,,\n"
	r = csvIn(weeks, "--low", "lo95", "--high", "hi95")
	o = optionOf(t, r)
	if got := jsonOf(path(t, o, "series", 2, "data")); got != `[[1767571200000,4],[1768176000000,4.5],[1768780800000,6],[1769385600000,null]]` {
		t.Errorf("the band's width: %s", got)
	}
	if !strings.Contains(r.stderr, "line 5 has no number in lo95 or hi95, so no interval\n") {
		t.Errorf("stderr %s", r.stderr)
	}

	if r := csvIn("variant,lift,low,high\nA,2.1,3.7,0.5\nB,1,0,2\n", "--low", "low", "--high", "high"); !strings.Contains(r.stderr, "on line 2, lift lies outside low to high, the interval drawn about it") {
		t.Errorf("a number outside its interval: %s", r.stderr)
	}
	for args, want := range map[string]string{
		"--low low":                         "--low and --high name the two columns of each row's interval: give both",
		"--low low --high high --mean":      "--low and --high are each row's own interval",
		"--low low --high high --type pie":  "--type pie is neither: --type bar, bar-horizontal or line",
		"--low variant --high high":         "--low names variant, which is x",
		"--low low --high high --low-high":  "read each row's own from two columns: give one",
		"--low lo --high high":              "--low names `lo`",
		"-y lift,low --low low --high high": "--low names low, which is drawn by -y",
	} {
		r := csvIn(ab, strings.Fields(args)...)
		if r.code != exitUsage || !strings.Contains(r.stderr, want) {
			t.Errorf("%s: %+v\nwant %q", args, r, want)
		}
	}
	if r := csvIn("variant,lift,low,high\nA,2.1,0.5,3.7\nA,1,0,2\n", "--low", "low", "--high", "high"); r.code != exitcode.MalformedInput.Int() || !strings.Contains(r.stderr, "line 3: A is on line 2 too, and --low and --high give each row its own interval") {
		t.Errorf("x twice: %+v", r)
	}
}
