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

// A forest plot's axis holds every interval, --labels writes each point's
// number, and its line is named as a reference (t351): the axis, set from
// the points and the target, ended at -0.2 and cut C's whisker to -0.5;
// --labels drew nothing; and the line read "target 0".
func TestCSVForestPlotHoldsItsIntervalsLabelsItsPointsAndNamesItsLine(t *testing.T) {
	const arms = "arm,effect,lo,hi\nA,0.5,0.1,0.9\nB,1.2,0.8,1.6\nC,0.3,-0.5,1.1\n"
	for _, c := range []struct {
		kind, valueAxis, position string
	}{{"bar", "yAxis", "right"}, {"bar-horizontal", "xAxis", "top"}} {
		o := optionOf(t, csvIn(arms, "-y", "effect", "--low", "lo", "--high", "hi", "--target", "0", "--labels", "--type", c.kind))
		if axis := path(t, o, c.valueAxis).(map[string]any); axis["min"] != nil && axis["min"].(float64) > -0.5 {
			t.Errorf("%s: the axis cuts C's interval: %s", c.kind, jsonOf(axis))
		}
		want := `[{"label":{"formatter":"0.5","position":"` + c.position + `","show":true},"value":0.5},` +
			`{"label":{"formatter":"1.2","position":"` + c.position + `","show":true},"value":1.2},` +
			`{"label":{"formatter":"0.3","position":"` + c.position + `","show":true},"value":0.3}]`
		if got := jsonOf(path(t, o, "series", 0, "data")); got != want {
			t.Errorf("%s: each point's number, clear of its whisker: %s\nwant %s", c.kind, got, want)
		}
		if got := jsonOf(path(t, o, "series", 0, "markLine", "label")); !strings.Contains(got, `"formatter":"0"`) {
			t.Errorf("%s: the line is its number: %s", c.kind, got)
		}
	}
	for target, want := range map[string]string{
		"0=no effect": `"formatter":"no effect"`,
		"0=":          `{"show":false}`,
	} {
		o := optionOf(t, csvIn(arms, "-y", "effect", "--low", "lo", "--high", "hi", "--target", target))
		if got := jsonOf(path(t, o, "series", 0, "markLine", "label")); !strings.Contains(got, want) {
			t.Errorf("--target %s: %s, want %s", target, got, want)
		}
	}
	// Against a target that is one, its name as given; a range's on each end.
	const uptime = "month,up\nJan,99.2\nFeb,99.95\n"
	if got := jsonOf(path(t, optionOf(t, csvIn(uptime, "--target", "99.9=SLO")), "series", 0, "markLine", "label")); !strings.Contains(got, `"formatter":"SLO"`) {
		t.Errorf("--target 99.9=SLO: %s", got)
	}
	if got := jsonOf(path(t, optionOf(t, csvIn(uptime, "--target", "99.9")), "series", 0, "markLine", "label")); !strings.Contains(got, `"formatter":"target 99.9"`) {
		t.Errorf("--target 99.9: %s", got)
	}
	if got := jsonOf(path(t, optionOf(t, csvIn(uptime, "--limit", "99,99.99=safe")), "series", 0, "markLine", "data")); !strings.Contains(got, `"formatter":"safe 99"`) || !strings.Contains(got, `"formatter":"safe 99.99"`) {
		t.Errorf("--limit 99,99.99=safe: %s", got)
	}
}

// --labels writes each bar's number past the end of its whisker, where
// it stood at the bar's end and the whisker, from the row's low to its
// high, struck it through (t383): over a bar past the high, under a bar
// below 0 past the low, as many pixels out as the whisker runs past the
// bar. The axis is a step longer where the farthest has no room under
// the title. Without --labels the bars are as they were.
func TestCSVLabelsStandClearOfTheirWhiskers(t *testing.T) {
	const bench = "commit,median,fastest,slowest\na1b2c3d,90.75,84.34,92.42\n9f8e7d6,89.08,87.01,93.55\n" +
		"4c5d6e7,87.96,83.93,89.9\n0a9b8c7,88.16,83.14,93.86\n"
	for _, kind := range []string{"bar", "bar-horizontal"} {
		o := optionOf(t, csvIn(bench, "-y", "median", "--low", "fastest", "--high", "slowest", "--labels", "--type", kind))
		var distances []float64
		for k := range 4 {
			d, _ := path(t, o, "series", 0, "data", k, "label", "distance").(float64)
			distances = append(distances, d)
		}
		// 1.67, 4.47, 1.94 and 5.7 past the bar: the farther, the more.
		if !(distances[0] > 5 && distances[0] < distances[2] && distances[2] < distances[1] && distances[1] < distances[3]) {
			t.Errorf("%s: distances %v", kind, distances)
		}
		axis := map[string]string{"bar": "yAxis", "bar-horizontal": "xAxis"}[kind]
		if got := path(t, o, axis, "max"); got != 120.0 {
			t.Errorf("%s: the axis runs to %v, where 93.86's number has no room under 100", kind, got)
		}
	}
	o := optionOf(t, csvIn(bench, "-y", "median", "--low", "fastest", "--high", "slowest"))
	if got := jsonOf(path(t, o, "series", 0, "data")); got != "[90.75,89.08,87.96,88.16]" || path(t, o, "yAxis", "max") != nil {
		t.Errorf("no --labels: %s %s", got, jsonOf(path(t, o, "yAxis")))
	}
	const ab = "variant,lift,low,high\nRed button,2.1,0.5,3.7\nNew copy,-2.6,-4.1,-1.1\n"
	o = optionOf(t, csvIn(ab, "-y", "lift", "--low", "low", "--high", "high", "--labels"))
	under := path(t, o, "series", 0, "data", 1, "label").(map[string]any)
	if under["position"] != "bottom" || under["distance"].(float64) <= 5 {
		t.Errorf("under a bar below 0, past the low: %s", jsonOf(under))
	}
}
