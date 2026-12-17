package cli

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

// minutes is a cold room's readings a minute from 01:00, each v(i).
func minutes(n int, v func(i int) float64) string {
	var b strings.Builder
	b.WriteString("time,temp_c\n")
	start := time.Date(2026, 10, 28, 1, 0, 0, 0, time.UTC)
	for i := range n {
		fmt.Fprintf(&b, "%s,%g\n", start.Add(time.Duration(i)*time.Minute).Format("2006-01-02 15:04"), v(i))
	}
	return b.String()
}

// A run of dates against a limit stays a line on its time axis (t229):
// a minute log was bars, one a reading, that nothing could draw. The
// limit is a dashed line across, each stretch past it a red band from
// its first reading past to the first back within, and the note names
// each with how long it lasted. A month's days or fewer are bars still.
func TestCSVALimitAlongDatesIsALine(t *testing.T) {
	room := minutes(40, func(i int) float64 {
		switch {
		case i >= 10 && i < 15, i >= 38:
			return 9
		}
		return 4 + float64(i%3)/2
	})
	r := csvIn(room, "--limit", "8")
	o := optionOf(t, r)
	if path(t, o, "xAxis", "type") != "time" || path(t, o, "series", 0, "type") != "line" {
		t.Fatalf("not a line on a time axis: %s", r.stdout)
	}
	if got := jsonOf(path(t, o, "series", 0, "markLine", "data", 1)); got != `{"yAxis":8}` {
		t.Errorf("the limit: %s", got)
	}
	start := time.Date(2026, 10, 28, 1, 0, 0, 0, time.UTC).UnixMilli()
	at := func(i int) int64 { return start + int64(i)*60_000 }
	want := fmt.Sprintf(`[[{"itemStyle":{"color":"rgba(216,49,46,0.18)"},"xAxis":%d},{"xAxis":%d}],[{"itemStyle":{"color":"rgba(216,49,46,0.18)"},"xAxis":%d},{"xAxis":%d}]]`,
		at(10), at(15), at(38), at(39))
	if got := jsonOf(path(t, o, "series", 0, "markArea", "data")); got != want {
		t.Errorf("the stretches:\n got %s\nwant %s", got, want)
	}
	note := "2 stretches over the limit of 8, 7 of 40 rows, marked in red: 2026-10-28 01:10 to 01:15 (5 minutes); 2026-10-28 01:38 to 01:39, the last row (1 minute or more)"
	if !strings.Contains(r.stderr, note) {
		t.Errorf("the note: %s", r.stderr)
	}

	// A range is a band, and a stretch under it is past it too.
	cold := minutes(40, func(i int) float64 {
		if i >= 20 && i < 22 {
			return 1.5
		}
		return 4
	})
	r = csvIn(cold, "--limit", "2,8")
	o = optionOf(t, r)
	if got := jsonOf(path(t, o, "series", 0, "markArea", "data", 0)); got != `[{"yAxis":2},{"yAxis":8}]` {
		t.Errorf("the range's band: %s", got)
	}
	if got := jsonOf(path(t, o, "series", 0, "markLine", "data")); !strings.Contains(got, `"formatter":"limit 2"`) || !strings.Contains(got, `"formatter":"limit 8"`) {
		t.Errorf("the range's lines: %s", got)
	}
	// The axis reaches the limit of 8, past the numbers' 4.
	if top, _ := path(t, o, "yAxis", "max").(float64); top < 8 {
		t.Errorf("the axis ends at %v, under the limit: %s", path(t, o, "yAxis"), r.stdout)
	}
	if !strings.Contains(r.stderr, "1 stretch outside 2 to 8, 2 of 40 rows, marked in red: 2026-10-28 01:20 to 01:22 (2 minutes)") {
		t.Errorf("under the range: %s", r.stderr)
	}

	// --labels has nothing to write on a long line, and says so.
	if r := csvIn(room, "--limit", "8", "--labels"); r.code != exitUsage || !strings.Contains(r.stderr, "a line of 40 rows marks each stretch past its limit in red") {
		t.Errorf("--labels: %+v", r)
	}
	// A month's days are bars still.
	if o := optionOf(t, csvIn(minutes(maxTargetBars, func(int) float64 { return 4 }), "--limit", "8")); path(t, o, "series", 0, "type") != "bar" {
		t.Errorf("%d rows: not bars", maxTargetBars)
	}
}

// The line itself is red past a target of one number or a range, the
// bands kept (t248): under --dark a band all but vanished on the ground.
// Each piece names its colour, since one with none is drawn in neither
// theme's palette. Nothing past, or a column of targets, and the line
// is the theme's own.
func TestCSVALinePastItsLimitIsRed(t *testing.T) {
	const pieces = `{"dimension":1,"pieces":%s,"seriesIndex":0,"show":false}`
	room := minutes(40, func(i int) float64 {
		if i >= 10 && i < 15 {
			return 9
		}
		return 4
	})
	o := optionOf(t, csvIn(room, "--limit", "8"))
	if got, want := jsonOf(o["visualMap"]), fmt.Sprintf(pieces, `[{"color":"palette(0)","lte":8},{"color":"#d8312e","gt":8}]`); got != want {
		t.Errorf("--limit 8:\n got %s\nwant %s", got, want)
	}
	if path(t, o, "series", 0, "markArea", "data", 0, 0, "itemStyle", "color") != missedBand {
		t.Errorf("the band is gone: %s", jsonOf(path(t, o, "series", 0, "markArea")))
	}
	cold := minutes(40, func(i int) float64 {
		if i >= 20 && i < 22 {
			return 1.5
		}
		return 4
	})
	o = optionOf(t, csvIn(cold, "--limit", "2,8"))
	if got, want := jsonOf(o["visualMap"]), fmt.Sprintf(pieces, `[{"color":"#d8312e","lt":2},{"color":"palette(0)","gte":2,"lte":8},{"color":"#d8312e","gt":8}]`); got != want {
		t.Errorf("--limit 2,8:\n got %s\nwant %s", got, want)
	}
	// A target is missed under it.
	o = optionOf(t, csvIn(cold, "--target", "3"))
	if got, want := jsonOf(o["visualMap"]), fmt.Sprintf(pieces, `[{"color":"#d8312e","lt":3},{"color":"palette(0)","gte":3}]`); got != want {
		t.Errorf("--target 3:\n got %s\nwant %s", got, want)
	}
	if o := optionOf(t, csvIn(cold, "--limit", "8")); o["visualMap"] != nil {
		t.Errorf("nothing past: %s", jsonOf(o["visualMap"]))
	}
	var b strings.Builder
	b.WriteString("time,temp_c,max_c\n")
	for i := range 40 {
		fmt.Fprintf(&b, "2026-10-28 01:%02d,%d,%d\n", i, 4+i%7, 6+i%2)
	}
	if o := optionOf(t, csvIn(b.String(), "--limit", "max_c")); o["visualMap"] != nil || path(t, o, "series", 0, "markArea") == nil {
		t.Errorf("a column of limits: %s", jsonOf(o))
	}
}

// A target past every number drawn is on the axis: the server's axis
// ends at the numbers', and a target of 100 over bars of 50 to 61 was
// past its end, not drawn at all (t229). A range on bars is a band, the
// bars outside it red.
func TestCSVTheAxisReachesTheTarget(t *testing.T) {
	const teams = "team,spend\nA,52\nB,50\nC,61\n"
	o := optionOf(t, csvIn(teams, "--target", "100"))
	if got := path(t, o, "yAxis", "max"); got != 120.0 {
		t.Errorf("the axis's top: %v", got)
	}
	r := csvIn(teams, "--limit", "51,60")
	o = optionOf(t, r)
	if got := jsonOf(path(t, o, "series", 0, "data")); got != `[52,{"itemStyle":{"color":"#d8312e"},"value":50},{"itemStyle":{"color":"#d8312e"},"value":61}]` {
		t.Errorf("outside the range: %s", got)
	}
	if got := jsonOf(path(t, o, "series", 0, "markArea", "data")); got != `[[{"yAxis":51},{"yAxis":60}]]` {
		t.Errorf("the band: %s", got)
	}
	if !strings.Contains(r.stderr, "2 of 3 are outside 51 to 60, drawn in red: B, C") {
		t.Errorf("the note: %s", r.stderr)
	}
	// Bars lying along x write their numbers past their ends unasked,
	// and one just short of a line has its number inside its end, not
	// under the line: a miss, and a bar within a limit alike. Each writes
	// its own number (t417).
	for _, limit := range []string{"51,60", "51"} {
		o = optionOf(t, csvIn(teams, "--limit", limit, "--type", "bar-horizontal"))
		if got := jsonOf(path(t, o, "series", 0, "data", 1, "label")); got != `{"formatter":"50","position":"insideRight"}` {
			t.Errorf("--limit %s, sideways: B's label %s", limit, got)
		}
	}
}

// A range's low end has its label under its line, outside the range as
// the high end's is (t268): over it, "limit 100" was drawn on a line of
// 120 to 376, and the server warned. Where the low end is at the axis's
// bottom, or within half a step of it, its label stays over the line,
// off the axis's labels; one sideways is at the line's start, as before.
func TestCSVARangesLowLabelIsUnderItsLine(t *testing.T) {
	positions := func(o map[string]any) string {
		var at []string
		for _, d := range path(t, o, "series", 0, "markLine", "data").([]any) {
			label, _ := d.(map[string]any)["label"].(map[string]any)
			if p, ok := label["position"].(string); ok {
				at = append(at, p)
			}
		}
		if len(at) == 0 {
			// One number's label is the line's own.
			at = append(at, path(t, o, "series", 0, "markLine", "label", "position").(string))
		}
		return strings.Join(at, ",")
	}
	latency := minutes(40, func(i int) float64 { return 120 + float64(i%8)*7 + float64(i/39)*256 })
	const teams = "team,spend\nA,52\nB,47\nC,61\nD,55\nE,58\n"
	for _, c := range []struct {
		csv  string
		args []string
		want string
	}{
		{latency, []string{"--limit", "100,200"}, "insideEndBottom,insideEndTop"},
		{latency, []string{"--limit", "50,200"}, "insideEndBottom,insideEndTop"},
		// At the axis's 0, and a step of 100's tenth over it.
		{latency, []string{"--limit", "0,200"}, "insideEndTop,insideEndTop"},
		{latency, []string{"--limit", "10,200"}, "insideEndTop,insideEndTop"},
		// Under the numbers, the axis goes half a step under the low end.
		{latency, []string{"--limit", "-100,200"}, "insideEndBottom,insideEndTop"},
		{teams, []string{"--limit", "50,60"}, "insideEndBottom,insideEndTop"},
		{teams, []string{"--limit", "0,60"}, "insideEndTop,insideEndTop"},
		{teams, []string{"--limit", "50,60", "--type", "bar-horizontal"}, "start,start"},
		// One number's label is over its line.
		{latency, []string{"--limit", "200"}, "insideEndTop"},
	} {
		if got := positions(optionOf(t, csvIn(c.csv, c.args...))); got != c.want {
			t.Errorf("%s: %s, want %s", strings.Join(c.args, " "), got, c.want)
		}
	}
}

// A column of targets is drawn across each bar's whole band, on a
// hidden axis of numbers (t185); sideways, up the side, inverse as the
// names are. A file laid over with one x axis of its own, a category
// one, is laid over the bars' axis and not the hidden one.
func TestCSVTargetsSpanTheirBands(t *testing.T) {
	const spend = "month,spend,plan\n2026-01,52,55\n2026-02,58,55\n2026-03,49,60\n"
	o := optionOf(t, csvIn(spend, "--limit", "plan", "--type", "bar-horizontal"))
	if got := jsonOf(path(t, o, "yAxis", 1)); got != `{"inverse":true,"max":2.5,"min":-0.5,"show":false,"type":"value"}` {
		t.Errorf("sideways, the hidden axis: %s", got)
	}
	if got := jsonOf(path(t, o, "series", 2, "data", 0)); got != `[55,-0.5]` || path(t, o, "series", 2, "yAxisIndex") != 1.0 {
		t.Errorf("sideways, the plan: %s", jsonOf(path(t, o, "series", 2)))
	}
	inTempDir(t, map[string]string{"mine.json": `{"xAxis": {"type": "category", "axisLabel": {"color": "#333"}}}`})
	o = optionOf(t, csvIn(spend, "--limit", "plan", "--over", "mine.json"))
	if got := jsonOf(path(t, o, "xAxis", 1)); got != `{"max":2.5,"min":-0.5,"show":false,"type":"value"}` {
		t.Errorf("laid over: %s", got)
	}
	if got := jsonOf(path(t, o, "xAxis", 0, "axisLabel")); got != `{"color":"#333"}` {
		t.Errorf("the file's own axis: %s", jsonOf(path(t, o, "xAxis")))
	}
}

// A range's low end under the numbers takes a line's axis half a step
// under it, and where that is 0, the axis is from 0 and stderr does not
// say it is not (t316): --limit 2,8 drew from 0 and named --from-zero.
// Where the axis stays about the numbers, the note stays.
func TestCSVALimitThatReachesZeroSaysNoMoreItIsOff(t *testing.T) {
	r := csvIn("d,v\n2026-01-01,4\n2026-01-02,5\n2026-01-03,11\n2026-01-04,6\n2026-01-05,3.8\n", "--type", "line", "--limit", "2,8")
	if path(t, optionOf(t, r), "yAxis", "min") != 0.0 || strings.Contains(r.stderr, "not from 0") {
		t.Errorf("--limit 2,8: %s; %q", jsonOf(path(t, optionOf(t, r), "yAxis")), r.stderr)
	}
	r = csvIn("d,v\n2026-01-01,40\n2026-01-02,50\n2026-01-03,110\n2026-01-04,60\n2026-01-05,38\n", "--type", "line", "--limit", "45,80")
	if !strings.Contains(r.stderr, "the y axis runs about the numbers, 38 to 110, not from 0") {
		t.Errorf("--limit 45,80: %q", r.stderr)
	}
}

// --labels against a target writes a miss's number and how far it
// misses by (t384), wider than how far alone was. Over a year's months
// of bars it is in two lines, the number over how far, where in one it
// ran past the plot's right edge; up a bar, one line. Points at 400
// wide whose labels run into each other have the server write one of
// each two, and stderr says the width that has room; the first is
// written from its point rightward, where it ran into the axis's
// numbers.
func TestCSVMissLabelsKeepTheirRoom(t *testing.T) {
	var bills strings.Builder
	bills.WriteString("Monat;Strom;Budget\n")
	for m, v := range []string{"8.230,17", "9.460,34", "9.690,51", "10.920,68", "8.150,85", "9.380,02", "9.610,19", "10.840,36", "8.070,53", "9.300,70", "9.530,87", "10.760,04"} {
		fmt.Fprintf(&bills, "2026-%02d;%s €;10.000,00 €\n", m+1, v)
	}
	o := optionOf(t, csvIn(bills.String(), "-y", "Strom", "--limit", "Budget", "--labels"))
	if got := path(t, o, "series", 0, "data", 11, "label", "formatter"); got != "10.760,04 €\n(+760,04 €)" {
		t.Errorf("two lines: %q", got)
	}
	// Wide bars keep one line.
	o = optionOf(t, csvIn("pkg,n\na,94\nb,40\n", "--target", "80", "--labels"))
	if got := path(t, o, "series", 0, "data", 1, "label", "formatter"); got != "40 (-40)" {
		t.Errorf("one line: %q", got)
	}
	const uptime = "day,uptime_pct\n2026-11-01,99.98\n2026-11-02,99.99\n2026-11-03,99.91\n2026-11-04,100\n2026-11-05,99.97\n2026-11-06,99.96\n2026-11-07,99.99\n" +
		"2026-11-08,99.94\n2026-11-09,100\n2026-11-10,99.98\n2026-11-11,99.93\n2026-11-12,99.99\n2026-11-13,100\n2026-11-14,99.97\n"
	r := csvIn(uptime, "--limit", "99.97", "--labels", "-w", "400", "-h", "300")
	o = chartOf(optionOf(t, r))
	if got := jsonOf(path(t, o, "series", 0, "labelLayout")); got != `{"hideOverlap":true}` ||
		!strings.Contains(r.stderr, "--labels' numbers run into each other at 400 wide, and the server writes one of each two that would (labelLayout.hideOverlap): -w 550 gives each room") {
		t.Errorf("at 400: %s\n%s", got, r.stderr)
	}
	if got := jsonOf(path(t, o, "series", 0, "data", 0, "label")); got != `{"align":"left","formatter":"99.98% (+0.01 pts)","position":"top","show":true}` {
		t.Errorf("the first: %s", got)
	}
	r = csvIn(uptime, "--limit", "99.97", "--labels")
	if path(t, chartOf(optionOf(t, r)), "series", 0, "labelLayout") != nil || strings.Contains(r.stderr, "run into each other") {
		t.Errorf("at 600: %s", r.stderr)
	}
}

// One column's bars lying along x write their numbers with no --labels
// asked, and against a target each is written as a miss's number is, in
// the unit and to the same places: the one that held it was printed as
// its JSON, 94.567 with no %, beside 61% (-19 pts) (t417).
func TestCSVBarsAlongXAgainstATargetWriteEachNumber(t *testing.T) {
	const cov = "pkg,cov\na,94.567\nb,61\n"
	for _, args := range [][]string{{"--labels"}, {}} {
		o := optionOf(t, csvIn(cov, append([]string{"--type", "bar-horizontal", "--target", "80", "--unit", "%"}, args...)...))
		miss := map[bool]string{true: "61% (-19 pts)", false: "61%"}[len(args) > 0]
		for n, want := range []string{"94.567%", miss} {
			if got := path(t, o, "series", 0, "data", n, "label", "formatter"); got != want {
				t.Errorf("%v, bar %d: %v, want %s", args, n, got, want)
			}
		}
	}
	// Standing bars label their misses alone, as before.
	o := optionOf(t, csvIn(cov, "--target", "80", "--labels", "--unit", "%"))
	if got := jsonOf(path(t, o, "series", 0, "data", 0)); got != "94.567" {
		t.Errorf("a standing bar that holds it: %s", got)
	}
}
