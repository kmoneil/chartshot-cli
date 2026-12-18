package cli

import (
	"strings"
	"testing"
)

// roomsCSV is two days of a room over 0 and a freezer under it, and a
// third whose room crosses 0.
const roomsCSV = "time,room,freezer\n" +
	"2026-12-01T00:00,3.0,-20.5\n2026-12-01T12:00,6.5,-15.0\n" +
	"2026-12-02T00:00,1.5,-19.0\n2026-12-02T12:00,9.0,-16.5\n" +
	"2026-12-03T00:00,-2.0,-21.0\n2026-12-03T12:00,4.0,-14.5\n"

// --low-high alone (t430) draws each period's lowest to its highest as a
// bar of its own, where a mean's bar with a whisker was the headline: an
// unseen base to the nearer end and two halves, the server stacking those
// over 0 and those under apart; a bar across 0 two from 0 and no base.
// Its axis is about the numbers, as candles' is.
func TestCSVLowHighAloneFloatsEachPeriodsBar(t *testing.T) {
	r := csvIn(roomsCSV, "--every", "day", "--low-high")
	o := chartOf(optionOf(t, r))
	if path(t, o, "yAxis", "scale") != true || o["title"] != nil {
		t.Errorf("axes: %s, title %v", jsonOf(path(t, o, "yAxis")), o["title"])
	}
	series := path(t, o, "series").([]any)
	if len(series) != 6 || jsonOf(path(t, o, "legend", "data")) != `["room","freezer"]` {
		t.Fatalf("series: %s", jsonOf(series))
	}
	// The room: 3 to 6.5 and 1.5 to 9 over a base, -2 to 4 from 0 each way.
	if got := jsonOf(numbersOf(path(t, o, "series", 0, "data"))); got != `[3,1.5,null]` {
		t.Errorf("room's base: %s", got)
	}
	if got := jsonOf([]any{numbersOf(path(t, o, "series", 1, "data")), numbersOf(path(t, o, "series", 2, "data"))}); got != `[[1.75,3.75,-2],[1.75,3.75,4]]` {
		t.Errorf("room's halves: %s", got)
	}
	if path(t, o, "series", 0, "itemStyle", "color") != "transparent" || path(t, o, "series", 1, "itemStyle", "color") != "palette(0)" || path(t, o, "series", 1, "name") != "room" {
		t.Errorf("room's colours: %s", jsonOf(series[:3]))
	}
	// The freezer, under 0: its base down to its high, the bar on under it.
	if got := jsonOf([]any{numbersOf(path(t, o, "series", 3, "data")), numbersOf(path(t, o, "series", 4, "data"))}); got != `[[-15,-16.5,-14.5],[-2.75,-1.25,-3.25]]` {
		t.Errorf("freezer: %s", got)
	}
	// Each bar rounded at its two ends alone.
	if got := jsonOf([]any{path(t, o, "series", 1, "data", 0, "itemStyle"), path(t, o, "series", 5, "data", 0, "itemStyle")}); got != `[{"borderRadius":[0,0,4,4]},{"borderRadius":[0,0,4,4]}]` {
		t.Errorf("corners: %s", got)
	}
	for _, want := range []string{
		"bar of room, freezer by day (dates, on a time axis labelled by weekday), 3 days each its lowest to its highest from 6 rows",
		"each bar runs from the lowest row of its day to the highest (--low-high), on an axis about them",
	} {
		if !strings.Contains(r.stderr, want) {
			t.Errorf("stderr %q lacks %q", r.stderr, want)
		}
	}
	// A column whose every bar crosses 0 has no base: one of nothing,
	// the server warns, draws nothing (W1128).
	if got := len(path(t, chartOf(optionOf(t, csvIn(roomsCSV, "--every", "day", "--low-high", "-y", "room", "--since", "2026-12-03"))), "series").([]any)); got != 2 {
		t.Errorf("across 0 alone: %d series", got)
	}
	// One column is titled for what it draws; the description says each
	// column's lowest row and highest, not the means it drew none of.
	one := chartOf(optionOf(t, csvIn(roomsCSV, "--every", "day", "--low-high", "-y", "room")))
	if path(t, one, "title", "text") != "low and high room by day" {
		t.Errorf("title: %v", path(t, one, "title"))
	}
	if got := path(t, one, "aria", "label", "description"); got != "Bar chart of room by day, each day's lowest to highest, 2026-12-01 to 2026-12-03: lowest 2026-12-03 -2.0, highest 2026-12-02 9.0." {
		t.Errorf("description: %v", got)
	}
}

// Against --limit, a period whose lowest or highest crosses it is red,
// the legend says what red is, and the axis reaches the limit. With
// --labels each end's number is past it, as the file writes it, inside
// where a limit's line runs there, and the lines' own labels past the
// plot's end: inside it, 'limit 2' ran into the last bar's 2.6.
func TestCSVLowHighAloneAgainstALimit(t *testing.T) {
	r := csvIn(roomsCSV, "--every", "day", "--low-high", "-y", "room", "--limit", "2,8", "--labels")
	o := chartOf(optionOf(t, r))
	series := path(t, o, "series").([]any)
	if got := jsonOf([]any{path(t, o, "series", 1, "data", 0, "itemStyle", "color"), path(t, o, "series", 1, "data", 1, "itemStyle", "color"), path(t, o, "series", 1, "data", 2, "itemStyle", "color")}); got != `[null,"#d8312e","#d8312e"]` {
		t.Errorf("misses: %s", got)
	}
	if got := jsonOf(path(t, o, "legend", "data")); got != `["room",{"icon":"rect","name":"room \u003c 2, \u003e 8"}]` || path(t, series[len(series)-1].(map[string]any), "name") != "room < 2, > 8" {
		t.Errorf("legend: %s", got)
	}
	if !strings.Contains(r.stderr, "2 of 3 have a row outside 2 to 8, drawn in red: 2026-12-02, 2026-12-03") {
		t.Errorf("stderr: %s", r.stderr)
	}
	// 3.0 is a line of text clear of the line at 2, and 1.5 past it:
	// each is written under its bar.
	labels := func(n int) []any {
		var out []any
		for _, item := range path(t, o, "series", n, "data").([]any) {
			out = append(out, path(t, item, "label", "formatter"), path(t, item, "label", "position"))
		}
		return out
	}
	if got := jsonOf(labels(1)); got != `["3.0","bottom","1.5","bottom","-2.0","bottom"]` {
		t.Errorf("lows: %s", got)
	}
	if got := jsonOf(labels(2)); got != `["6.5","top","9.0","top","4.0","top"]` {
		t.Errorf("highs: %s", got)
	}
	for _, d := range path(t, o, "series", 1, "markLine", "data").([]any) {
		if text := path(t, d, "label", "formatter"); text != nil && path(t, d, "label", "position") != "end" {
			t.Errorf("a line's label: %s", jsonOf(d))
		}
	}
	if right := path(t, o, "grid", "right").(float64); right < textWidth("limit 2", 12) {
		t.Errorf("no room past the plot: %v", right)
	}
	// 7.6 under 8: its number over the bar would be on the line.
	near := "time,room\n2026-12-01T00:00,3.0\n2026-12-01T12:00,7.6\n2026-12-02T00:00,4.0\n2026-12-02T12:00,5.0\n"
	o = chartOf(optionOf(t, csvIn(near, "--every", "day", "--low-high", "--limit", "2,8", "--labels")))
	if got := path(t, o, "series", 2, "data", 0, "label", "position"); got != "insideTop" {
		t.Errorf("7.6 under the line at 8: %v", got)
	}
}

// --low-high alone draws standing bars on one plot: a line, bars lying,
// panels and --points' dots over a mean are each refused, saying what
// draws them.
func TestCSVLowHighAloneMistakes(t *testing.T) {
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"--type", "line"}, "--low-high alone draws a bar from each one's lowest row to its highest, and --type line draws none: give --mean or --median for a band about the line"},
		{[]string{"--type", "bar-horizontal"}, "--type bar-horizontal is no such bar: --type bar"},
		{[]string{"--split"}, "--low-high alone draws its bars on one plot, and --split draws panels"},
		{[]string{"--points"}, "--points draws each row as a dot over its mean or median: give --mean or --median with --low-high"},
	} {
		r := csvIn(roomsCSV, append([]string{"--every", "day", "--low-high"}, c.args...)...)
		if r.code != exitUsage || !strings.Contains(r.stderr, c.want) {
			t.Errorf("%v: exit %d, %s", c.args, r.code, r.stderr)
		}
	}
	// --mean keeps its whiskers about the mean.
	o := chartOf(optionOf(t, csvIn(roomsCSV, "--every", "day", "--low-high", "--mean", "--type", "bar", "-y", "room")))
	if path(t, o, "series", 0, "errorBar") == nil {
		t.Errorf("--mean: %s", jsonOf(path(t, o, "series")))
	}
}
