package cli

import (
	"strings"
	"testing"
)

// --type heatmap draws a grid of cells coloured by their numbers (t222):
// the file's grid as it reads, or a long table's, x along the bottom and
// --by's names up the side.
func TestCSVHeatmap(t *testing.T) {
	const cohort = "cohort,w0,w1,w2\n2026-01-05,100,45,30\n2026-01-12,100,50,\n"
	o := optionOf(t, csvIn(cohort, "--type", "heatmap", "--labels", "--unit", "%"))
	if got := jsonOf(path(t, o, "xAxis")); got != `{"axisLine":{"show":false},"axisTick":{"show":false},"data":["w0","w1","w2"],"position":"top","type":"category"}` {
		t.Errorf("along the top: %s", got)
	}
	if got := jsonOf(path(t, o, "yAxis", "data")); got != `["2026-01-05","2026-01-12"]` || path(t, o, "yAxis", "inverse") != true {
		t.Errorf("up the side: %s", jsonOf(path(t, o, "yAxis")))
	}
	// A gap is no cell, and each cell has its number.
	if got := jsonOf(path(t, o, "series", 0, "data")); got != `[{"label":{"formatter":"100%"},"value":[0,0,100]},{"label":{"formatter":"45%"},"value":[1,0,45]},{"label":{"formatter":"30%"},"value":[2,0,30]},{"label":{"formatter":"100%"},"value":[0,1,100]},{"label":{"formatter":"50%"},"value":[1,1,50]}]` {
		t.Errorf("cells: %s", got)
	}
	if got := jsonOf(path(t, o, "visualMap")); got != `{"bottom":8,"calculable":false,"inRange":{"color":["#eef4fc","#075fc9"]},"itemHeight":160,"left":"center","max":100,"min":0,"orient":"horizontal","text":["100%","0%"],"type":"continuous"}` {
		t.Errorf("the key: %s", got)
	}
	// Both sides of 0: about 0, red to blue.
	r := csvIn("month,2025,2026\nJan,1.2,-0.4\nFeb,-2.3,0.8\n", "--type", "heatmap")
	o = optionOf(t, r)
	if path(t, o, "visualMap", "min") != -2.3 || path(t, o, "visualMap", "max") != 2.3 || jsonOf(path(t, o, "visualMap", "inRange", "color")) != `["#d8312e","#f5f5f5","#075fc9"]` ||
		!strings.Contains(r.stderr, "the numbers lie both sides of 0") {
		t.Errorf("about 0: %s\n%s", jsonOf(path(t, o, "visualMap")), r.stderr)
	}
	// A long table counted: x along the bottom, the day's hours, --by's
	// days up the side in the week's order, where they came Tue first.
	const commits = "weekday,hour\nTue,9\nMon,9\nTue,10\nSun,9\nWed,10\n"
	o = optionOf(t, csvIn(commits, "--type", "heatmap", "--count", "-x", "hour", "--by", "weekday"))
	if got := path(t, o, "xAxis", "data").([]any); len(got) != 24 || got[9] != "9" || got[10] != "10" || path(t, o, "xAxis", "position") != nil {
		t.Errorf("along the bottom: %s", jsonOf(path(t, o, "xAxis")))
	}
	if got := jsonOf(path(t, o, "yAxis", "data")); got != `["Mon","Tue","Wed","Sun"]` {
		t.Errorf("the days: %s", got)
	}
	// --share: each row of the grid a whole, on a scale to 100%.
	r = csvIn("actual,cat,dog\ncat,3,1\ndog,1,1\n", "--type", "heatmap", "--share", "--labels")
	o = optionOf(t, r)
	if got := jsonOf(path(t, o, "series", 0, "data", 1)); got != `{"label":{"formatter":"25%"},"value":[1,0,25]}` || path(t, o, "visualMap", "max") != 100.0 ||
		!strings.Contains(r.stderr, "a percent of its row, so that each row is a whole") {
		t.Errorf("shares: %s %s\n%s", got, jsonOf(path(t, o, "visualMap")), r.stderr)
	}
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"--target", "5"}, "--target and --limit draw bars against a line"},
		{[]string{"--split"}, "leave out --split"},
		{[]string{"--highlight", "w0"}, "--highlight would grey some"},
		{[]string{"--count"}, "a heatmap of counts is of two columns of names"},
	} {
		if r := csvIn(cohort, append([]string{"--type", "heatmap"}, c.args...)...); r.code != exitUsage || !strings.Contains(r.stderr, c.want) {
			t.Errorf("%v: exit %d\n%s", c.args, r.code, r.stderr)
		}
	}
}

// A heatmap of hours keeps an hour no row has, where the axis's names
// closed up round it, and a gap in the day read as none; a count's cells
// there are 0, as a day not met in an hour is, and others' are gaps.
// stderr names the days in the order drawn, Mon to Sun, where it named
// them as the file met them (t309). A column headed as a day's hours
// runs the whole day, 0 to 23, where it began at its first row's, and
// an hour filled in is written as the file writes its own (t358).
func TestCSVHeatmapKeepsTheHoursNoRowHas(t *testing.T) {
	r := csvIn("hour,weekday\n9,Mon\n10,Sun\n9,Fri\n14,Thu\n23,Wed\n6,Tue\n9,Sat\n9,Mon\n", "-x", "hour", "--by", "weekday", "--count", "--type", "heatmap")
	o := optionOf(t, r)
	if hours := path(t, o, "xAxis", "data").([]any); len(hours) != 24 || hours[0] != "0" || hours[6] != "6" || hours[23] != "23" ||
		len(path(t, o, "series", 0, "data").([]any)) != 24*7 {
		t.Errorf("hours: %s", jsonOf(path(t, o, "xAxis", "data")))
	}
	if !strings.Contains(r.stderr, "heatmap of Mon, Tue, Wed, Thu, Fri, Sat, Sun by hour") {
		t.Errorf("stderr: %q", r.stderr)
	}
	r = csvIn("hour,weekday,v\n9,Mon,3\n10,Sun,4\n14,Thu,2\n", "-x", "hour", "--by", "weekday", "-y", "v", "--type", "heatmap")
	o = optionOf(t, r)
	if hours := path(t, o, "xAxis", "data").([]any); len(hours) != 24 || len(path(t, o, "series", 0, "data").([]any)) != 3 {
		t.Errorf("a sum's gaps: %s", jsonOf(o))
	}
	// Written as the file writes its hours, 08 among 07 and 09; and a
	// column of numbers not headed as hours runs between its first and
	// its last.
	r = csvIn("hour,weekday\n06,Mon\n07,Mon\n09,Tue\n23,Wed\n", "-x", "hour", "--by", "weekday", "--count", "--type", "heatmap")
	if hours := path(t, optionOf(t, r), "xAxis", "data").([]any); len(hours) != 24 || hours[0] != "00" || hours[8] != "08" || hours[23] != "23" {
		t.Errorf("padded: %s", jsonOf(hours))
	}
	r = csvIn("week,weekday\n3,Mon\n5,Tue\n", "-x", "week", "--by", "weekday", "--count", "--type", "heatmap")
	if got := jsonOf(path(t, optionOf(t, r), "xAxis", "data")); got != `["3","4","5"]` {
		t.Errorf("weeks: %s", got)
	}
	// Numbers far apart are names written in digits, not a run.
	r = csvIn("id,weekday\n100,Mon\n900,Tue\n", "-x", "id", "--by", "weekday", "--count", "--type", "heatmap")
	if jsonOf(path(t, optionOf(t, r), "xAxis", "data")) != `["100","900"]` {
		t.Errorf("ids: %s", jsonOf(path(t, optionOf(t, r), "xAxis", "data")))
	}
}
