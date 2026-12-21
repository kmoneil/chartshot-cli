package cli

import (
	"fmt"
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
	// --share: each row of the grid a whole, on a scale to 100%, each
	// cell at its own share, to its nearest (t432): a 3 by 3 of ones read
	// 33.4, 33.3, 33.3, moved so each row added to 100.
	r = csvIn("actual,cat,dog\ncat,3,1\ndog,1,1\n", "--type", "heatmap", "--share", "--labels")
	o = optionOf(t, r)
	if got := jsonOf(path(t, o, "series", 0, "data", 1)); got != `{"label":{"formatter":"25%"},"value":[1,0,25]}` || path(t, o, "visualMap", "max") != 100.0 ||
		!strings.Contains(r.stderr, "a percent of its row, each at its nearest, so a row may add to a little over or under 100") {
		t.Errorf("shares: %s %s\n%s", got, jsonOf(path(t, o, "visualMap")), r.stderr)
	}
	o = optionOf(t, csvIn("a,x,y,z\np,1,1,1\nq,8,1,0\n", "--type", "heatmap", "--share", "--labels"))
	var cells []string
	for _, d := range path(t, o, "series", 0, "data").([]any) {
		cells = append(cells, jsonOf(d.(map[string]any)["label"].(map[string]any)["formatter"]))
	}
	if got := strings.Join(cells, " "); got != `"33.3%" "33.3%" "33.3%" "88.9%" "11.1%" "0.0%"` {
		t.Errorf("each at its nearest, every place: %s", got)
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

// --labels writes a grid's numbers all to as many decimals, and to fewer
// where its cells are too narrow for them, down to one, or to two where
// every number is under 1; stderr says so, with the width that has room
// (t492). -27.49% ran past its cell's edges, and 4.4% stood by 4.92%.
func TestCSVHeatmapFitsItsNumbersToTheCells(t *testing.T) {
	labels := func(r result) string {
		t.Helper()
		var texts []string
		for _, d := range path(t, chartOf(optionOf(t, r)), "series", 0, "data").([]any) {
			texts = append(texts, d.(map[string]any)["label"].(map[string]any)["formatter"].(string))
		}
		return strings.Join(texts, " ")
	}
	header, row, small := "year", "2025", "a"
	for n := range 12 {
		header += fmt.Sprintf(",m%d", n+1)
		row += []string{",-27.49%", ",4.4%", ",-0.04%"}[n%3]
		small += []string{",0.734", ",0.052", ",-0.6"}[n%3]
	}
	grid := header + "\n" + row + "\n"
	for _, c := range []struct{ name, csv, width, labels, note string }{
		{"room", grid, "900", "-27.49% 4.40% -0.04% -27.49%", ""},
		{"narrow", grid, "600", "-27.5% 4.4% 0.0% -27.5%", "too narrow for -27.49%, so each number is written to 1 decimal: -w 700 has room for every decimal\n"},
		{"too narrow", grid, "300", "-27.5% 4.4% 0.0% -27.5%", "so each number is written to 1 decimal, and -27.5% runs past its cell still: -w 700 has room for every decimal\n"},
		{"under 1", header + "\n" + small + "\n", "400", "0.73 0.05 -0.60 0.73", "so each number is written to 2 decimals"},
		{"whole", header + "\n2025" + strings.Repeat(",7", 12) + "\n", "600", "7 7 7 7", ""},
	} {
		r := csvIn(c.csv, "--type", "heatmap", "--labels", "-w", c.width)
		if got := labels(r); !strings.HasPrefix(got, c.labels) || !strings.Contains(r.stderr, c.note) || c.note == "" && strings.Contains(r.stderr, "too narrow") {
			t.Errorf("%s: %s\n%s", c.name, got, r.stderr)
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

// returns is three years of monthly returns, one a crash month's -38
// and the rest within -4 and 3.
const returns = "Year,Jan,Feb,Mar,Apr,May,Jun,Jul,Aug,Sep,Oct,Nov,Dec\n" +
	"2018,1.2,-0.8,2.1,0.4,-1.9,1.1,2.8,-0.3,0.9,-3.2,1.7,0.6\n" +
	"2019,0.8,1.9,-1.1,2.2,-3.6,2.9,0.7,-1.4,1.3,1.8,2.4,1.1\n" +
	"2020,-0.2,-4.0,-38,3.0,1.6,0.9,2.7,2.5,-2.1,-1.8,2.9,1.4\n"

// --colors LOW,HIGH names a heatmap's two sides' colours, red,green for
// gains in green, where red and blue were the only ones (t369); a scale
// on one side of 0 runs from light to that side's. A comma inside a
// colour's parentheses is its own; one colour, or --colors on a chart
// with no scale, is refused.
func TestCSVHeatmapColoursItsSidesAsAsked(t *testing.T) {
	r := csvIn(returns, "--type", "heatmap", "--colors", "red,green")
	o := optionOf(t, r)
	if got := jsonOf(path(t, o, "visualMap", "inRange", "color")); got != `["red","#f5f5f5","green"]` ||
		!strings.Contains(r.stderr, "so the scale is red under 0 and green over it, and as light as the page at 0") {
		t.Errorf("both sides: %s\n%s", got, r.stderr)
	}
	o = optionOf(t, csvIn("day,a,b\nMon,1,2\nTue,3,4\n", "--type", "heatmap", "--colors", "rgb(200, 0, 0),rgb(0, 128, 0)"))
	if got := jsonOf(path(t, o, "visualMap", "inRange", "color")); got != `["#f5f5f5","rgb(0, 128, 0)"]` {
		t.Errorf("over 0: %s", got)
	}
	// Under 0 alone: from the colour under it, at the farthest, to light
	// at 0, where it ran from light at the farthest to blue near 0.
	o = optionOf(t, csvIn("day,a,b\nMon,-1,-2\nTue,-3,-4\n", "--type", "heatmap"))
	if got := jsonOf(path(t, o, "visualMap")); !strings.Contains(got, `"inRange":{"color":["#d8312e","#f5f5f5"]}`) || !strings.Contains(got, `"max":0,"min":-4`) {
		t.Errorf("under 0: %s", got)
	}
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"--type", "heatmap", "--colors", "red"}, "--colors takes two colours, the one under 0 and the one over it, LOW,HIGH (red,green for gains in green), and was given `red`"},
		{[]string{"--type", "heatmap", "--colors", "red,green,blue"}, "--colors takes two colours"},
		{[]string{"--type", "bar", "--colors", "red,green"}, "--colors names a heatmap's or a calendar's two colours, under 0 and over it: give it with --type heatmap or --type calendar"},
	} {
		if r := csvIn(returns, c.args...); r.code != exitUsage || !strings.Contains(r.stderr, c.want) {
			t.Errorf("%v: exit %d\n%s", c.args, r.code, r.stderr)
		}
	}
}

// One number far past the rest drew the rest nearly as light as the
// page: a crash month's -38 among months within -4 and 3. Where the
// farthest from 0 is more than twice the 95th percentile of how far the
// numbers lie, the scale ends there, the cell past it takes the end's
// colour, the key's end says ≤ -4, and stderr names it with the way to
// draw every number on the scale (t369). Where it is not so far, as on
// a commit log's hours, the scale reaches it; under --max and --min, or
// --share's 100%, the ends are theirs.
func TestCSVHeatmapScaleEndsShortOfAFarNumber(t *testing.T) {
	r := csvIn(returns, "--type", "heatmap")
	o := optionOf(t, r)
	if got := jsonOf(path(t, o, "visualMap")); !strings.Contains(got, `"max":4,"min":-4`) || !strings.Contains(got, `"text":["4","≤ -4"]`) {
		t.Errorf("the key: %s", got)
	}
	if want := "Mar -38 at 2020 lies more than 2 times as far from 0 as 95% of the numbers, so the scale ends where they do, at -4 and 4, and its cell takes the colour of the end, the key saying ≤ -4 (--min -38 --max 38 draws every number on the scale)\n"; !strings.Contains(r.stderr, want) {
		t.Errorf("stderr: %s", r.stderr)
	}
	// Over 0 alone: a day of 40 commits among days of 1 to 5.
	days := "day,commits\n"
	for d := 1; d <= 28; d++ {
		days += fmt.Sprintf("2026-02-%02d,%d\n", d, 1+d%5)
	}
	days += "2026-03-01,40\n"
	r = csvIn(days, "--type", "calendar")
	if got := jsonOf(path(t, chartOf(optionOf(t, r)), "visualMap")); !strings.Contains(got, `"max":5,"min":0`) || !strings.Contains(got, `"text":["≥ 5","0"]`) ||
		!strings.Contains(r.stderr, "2026-03-01 lies more than 2 times as far from 0 as 95% of the numbers, so the scale ends where they do, at 5, and its cell takes the colour of the end, the key saying ≥ 5 (--max 40 draws every number on the scale)") {
		t.Errorf("a calendar: %s\n%s", got, r.stderr)
	}
	// Not so far: the scale reaches the farthest.
	r = csvIn("month,2025,2026\nJan,1.2,-0.4\nFeb,-2.3,0.8\n", "--type", "heatmap")
	if got := path(t, optionOf(t, r), "visualMap", "min"); got != -2.3 || strings.Contains(r.stderr, "95%") {
		t.Errorf("a near one: %v\n%s", got, r.stderr)
	}
	for _, args := range [][]string{{"--max", "40"}, {"--min", "-40"}} {
		if r := csvIn(returns, append([]string{"--type", "heatmap"}, args...)...); strings.Contains(r.stderr, "95%") || path(t, optionOf(t, r), "visualMap", "min") != -40.0 {
			t.Errorf("%v: %s\n%s", args, jsonOf(path(t, optionOf(t, r), "visualMap")), r.stderr)
		}
	}
}

// --max alone set a heatmap's top and left its bottom at the farthest
// loss: on months within -4 and 3 and one of -38, a scale of -38 to 8
// was light at -15, and drew small losses blue, as gains are, while
// stderr said it was light at 0. One of --max and --min, on a scale both
// sides of 0, sets the other as far the other way (t394); both given and
// not as far either way, stderr says where it is light, and what that
// draws. A number past --max or --min was said to be cut off at the
// axis's end, as a bar is: its cell is drawn, the colour of the end
// (t395).
func TestCSVHeatmapMaxAloneKeepsTheScaleAbout0(t *testing.T) {
	r := csvIn(returns, "--type", "heatmap", "--max", "8")
	o := optionOf(t, r)
	if got := jsonOf(path(t, o, "visualMap")); !strings.Contains(got, `"max":8,"min":-8`) || !strings.Contains(got, `"text":["8","≤ -8"]`) {
		t.Errorf("--max 8: %s", got)
	}
	for _, want := range []string{
		"the numbers lie both sides of 0, so the scale is red under 0 and blue over it, and as light as the page at 0: --max 8 sets its top, and its bottom as far under 0, -8\n",
		"a number lies past the scale's ends, and its cell takes the colour of the end, the key saying ≤ -8: Mar -38 at 2020\n",
	} {
		if !strings.Contains(r.stderr, want) {
			t.Errorf("--max 8: no %q in\n%s", want, r.stderr)
		}
	}
	if strings.Contains(r.stderr, "cuts") {
		t.Errorf("said as an axis's: %s", r.stderr)
	}
	r = csvIn(returns, "--type", "heatmap", "--min", "-5")
	if got := jsonOf(path(t, optionOf(t, r), "visualMap")); !strings.Contains(got, `"max":5,"min":-5`) || !strings.Contains(r.stderr, "--min -5 sets its bottom, and its top as far over 0, 5") {
		t.Errorf("--min -5: %s\n%s", got, r.stderr)
	}
	r = csvIn(returns, "--type", "heatmap", "--min", "-2", "--max", "8")
	if want := "the numbers lie both sides of 0, and --min -2 and --max 8 are not as far either side of it, so the scale is as light as the page at 3, their middle: a number between 0 and 3 is drawn red, as one under 0 is (--min -8 --max 8 keeps it light at 0)\n"; !strings.Contains(r.stderr, want) ||
		strings.Contains(r.stderr, "as light as the page at 0") {
		t.Errorf("--min -2 --max 8:\n%s", r.stderr)
	}
	// A calendar's day past --max likewise.
	r = csvIn("day,n\n2026-01-01,3\n2026-01-02,12\n2026-01-03,5\n", "--type", "calendar", "--max", "10")
	if !strings.Contains(r.stderr, "a number lies past the scale's ends, and its cell takes the colour of the end, the key saying ≥ 10: 12 at 2026-01-02\n") {
		t.Errorf("a calendar's: %s", r.stderr)
	}
}

// A heatmap whose hours are filled in says it counts the places drawn
// and how many no row is at (t428): '18 names counted' of 24 hours sent
// its reader looking for six missing.
func TestCSVHeatmapCountSaysThePlacesDrawn(t *testing.T) {
	var b strings.Builder
	b.WriteString("hour,day\n")
	for _, h := range []int{8, 9, 10, 12, 14, 23, 0} {
		fmt.Fprintf(&b, "%d,Mon\n%d,Tue\n", h, h)
	}
	r := csvIn(b.String(), "--type", "heatmap", "--count", "-x", "hour", "--by", "day")
	if want := "24 names counted from 14 rows, 17 of them at no row\n"; r.code != 0 || !strings.Contains(r.stderr, want) {
		t.Errorf("exit %d: %s", r.code, r.stderr)
	}
}

// --order's names that are --by's order what that column draws, the
// rest after (t438): a heatmap's rows, a week's names before the rest
// of the week, and a Likert chart's groups, which came in the order
// first met. x's names stay x's.
func TestCSVOrderNamesByColumnsNames(t *testing.T) {
	const owners = "author,area\nana,web\nbo,pkg\nana,docs\nchen,web\nbo,web\nchen,pkg\n"
	o := optionOf(t, csvIn(owners, "--type", "heatmap", "--count", "-x", "author", "--by", "area", "--order", "chen,pkg"))
	if x, y := jsonOf(path(t, o, "xAxis", "data")), jsonOf(path(t, o, "yAxis", "data")); x != `["chen","ana","bo"]` || y != `["pkg","web","docs"]` {
		t.Errorf("x %s, rows %s", x, y)
	}
	const week = "hour,day\n9,Tue\n10,Mon\n11,Sun\n12,Wed\n"
	o = optionOf(t, csvIn(week, "--type", "heatmap", "--count", "-x", "hour", "--by", "day", "--order", "Sun"))
	if got := jsonOf(path(t, o, "yAxis", "data")); got != `["Sun","Mon","Tue","Wed"]` {
		t.Errorf("a week from Sunday: %s", got)
	}
	const survey = "id,role,q\n1,ops,Agree\n2,dev,Disagree\n3,data,Agree\n4,dev,Agree\n"
	o = optionOf(t, csvIn(survey, "--type", "likert", "-y", "q", "--by", "role", "--order", "data,dev"))
	if got := jsonOf(path(t, o, "yAxis", "data")); got != `["data (n=1)","dev (n=2)","ops (n=1)"]` {
		t.Errorf("Likert groups: %s", got)
	}
}

// The page between a heatmap's cells is 2 pixels, and less between small
// ones: at 2, a year of days by half hours was stripes of page (t472).
func TestCSVHeatmapOfSmallCellsHasNoGapsBetweenThem(t *testing.T) {
	grid := func(days, slots int) string {
		var b strings.Builder
		b.WriteString("d,slot,v\n")
		for d := range days {
			for s := range slots {
				fmt.Fprintf(&b, "d%d,s%d,%d\n", d, s, d+s)
			}
		}
		return b.String()
	}
	for _, c := range []struct {
		days, slots int
		size        []string
		want        any
	}{
		{24, 7, nil, 2.0},
		{52, 7, nil, 1.0},
		{52, 7, []string{"-w", "1400", "-h", "560"}, 2.0},
		{30, 48, []string{"-w", "1400", "-h", "400"}, nil},
		{120, 7, nil, nil},
	} {
		r := csvIn(grid(c.days, c.slots), append([]string{"--type", "heatmap", "-x", "d", "--by", "slot"}, c.size...)...)
		style, _ := path(t, chartOf(optionOf(t, r)), "series", 0).(map[string]any)["itemStyle"].(map[string]any)
		if got := style["borderWidth"]; got != c.want {
			t.Errorf("%d by %d %v: %v pixels between cells, want %v", c.days, c.slots, c.size, got, c.want)
		}
		if c.slots == 48 && !strings.Contains(r.stderr, "heatmap of s0, s1, s2, s3, s4, s5 and 42 more by d") {
			t.Errorf("48 names: %.200s", r.stderr)
		}
	}
}
