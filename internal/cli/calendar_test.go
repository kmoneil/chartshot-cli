package cli

import (
	"slices"
	"strings"
	"testing"
)

// --type calendar lays a number a day out as the weeks of a year (t370):
// a column of times, counted a day, each day no row fell in a 0, the
// last day kept though part of it, and the height carried for the
// weeks' rows. A year of commits' calendar was otherwise written by hand.
func TestCSVDrawsACalendarOfDays(t *testing.T) {
	const commits = "committed,author\n2026-01-05 09:12,ann\n2026-01-05 14:40,bo\n2026-01-07 10:00,ann\n2026-02-11 08:00,cy\n"
	r := csvIn(commits, "--type", "calendar", "--count")
	o := optionOf(t, r)
	if r.code != 0 || !strings.Contains(r.stderr, "chartshot csv: calendar of count by day (days, a cell each), 38 days counted from 4 rows\n") ||
		strings.Contains(r.stderr, "left out the part") {
		t.Fatalf("%+v", r)
	}
	if h, _ := o["height"].(float64); h < 250 || h > 400 {
		t.Errorf("height carried: %v", o["height"])
	}
	c := chartOf(o)
	if got := jsonOf(path(t, c, "calendar", 0, "range")); got != `["2026-01-05","2026-02-11"]` {
		t.Errorf("range: %s", got)
	}
	data := jsonOf(path(t, c, "series", 0, "data"))
	for _, want := range []string{`["2026-01-05",2]`, `["2026-01-06",0]`, `["2026-01-07",1]`, `["2026-02-11",1]`} {
		if !strings.Contains(data, want) {
			t.Errorf("no %s in %s", want, data)
		}
	}
	if got := path(t, c, "series", 0, "coordinateSystem"); got != "calendar" {
		t.Errorf("series: %s", jsonOf(path(t, c, "series")))
	}
	if got := path(t, c, "aria", "label", "description"); got != "Calendar of count by day, 2026-01-05 to 2026-02-11: highest 2 on 2026-01-05, lowest 0 on 2026-01-06." {
		t.Errorf("description: %v", got)
	}
	// --print lists each day, as drawn.
	if r := csvIn(commits, "--type", "calendar", "--count", "--print"); !strings.HasPrefix(r.stdout, "committed   count\n2026-01-05      2\n2026-01-06      0\n") {
		t.Errorf("--print: %s", r.stdout)
	}

	// A number a day already is drawn as it is: a day with no row is an
	// empty cell, not a 0.
	c = chartOf(optionOf(t, csvIn("day,steps\n2026-03-02,8000\n2026-03-03,12000\n2026-03-09,3000\n", "--type", "calendar")))
	if got := jsonOf(path(t, c, "series", 0, "data")); got != `[["2026-03-02",8000],["2026-03-03",12000],["2026-03-09",3000]]` {
		t.Errorf("a day each: %s", got)
	}

	// Days across New Year within 53 weeks are one calendar, a rolling
	// year's strip, named by its years (t427); past 53 weeks, a calendar
	// a year, each named by its year.
	c = chartOf(optionOf(t, csvIn("day,n\n2025-12-30,1\n2025-12-31,2\n2026-01-01,3\n", "--type", "calendar")))
	if got := jsonOf(path(t, c, "calendar", 0, "range")); got != `["2025-12-30","2026-01-01"]` || len(path(t, c, "calendar").([]any)) != 1 ||
		path(t, c, "calendar", 0, "yearLabel", "show") != true {
		t.Errorf("a strip across New Year: %s", jsonOf(c))
	}
	c = chartOf(optionOf(t, csvIn("day,n\n2025-01-02,1\n2025-12-31,2\n2026-02-01,3\n", "--type", "calendar")))
	if got := jsonOf(path(t, c, "series", 1)); !strings.Contains(got, `"calendarIndex":1`) || !strings.Contains(got, `["2026-02-01",3]`) ||
		path(t, c, "calendar", 1, "yearLabel", "show") != true {
		t.Errorf("past 53 weeks, two years: %s", jsonOf(c))
	}

	for _, c := range []struct {
		csv  string
		args []string
		want string
	}{
		{commits, []string{"--count", "--split"}, "a calendar colours one number a day: leave out --split and --by"},
		{commits, []string{"--count", "--labels"}, "too small for its number"},
		{commits, []string{"--count", "--every", "week"}, "a calendar is a cell a day, and --every week puts the rows into weeks"},
		{"name,n\na,1\nb,2\n", nil, "a calendar lays out days, and stdin's name holds labels"},
		{"day,a,b\n2026-01-01,1,2\n2026-01-02,3,4\n", nil, "a calendar colours one number a day, and 2 columns would be drawn"},
	} {
		if r := csvIn(c.csv, append([]string{"--type", "calendar"}, c.args...)...); r.code == 0 || !strings.Contains(r.stderr, c.want) {
			t.Errorf("%v: %+v\nwant %q", c.args, r, c.want)
		}
	}
}

// A calendar stands lower by a line where it has a subtitle, as any plot
// does, and is as much taller: the months' names were drawn over the
// subtitle's words (t487).
func TestCSVCalendarMakesRoomForASubtitle(t *testing.T) {
	const days = "day,n\n2026-01-05,1\n2026-02-11,2\n"
	for _, slide := range [][]string{nil, {"--slide"}} {
		at := func(args ...string) (top, height float64) {
			o := optionOf(t, csvIn(days, slices.Concat([]string{"--type", "calendar", "--title", "Days"}, slide, args)...))
			height, _ = o["height"].(float64)
			return path(t, chartOf(o), "calendar", 0, "top").(float64), height
		}
		top, height := at()
		lower, taller := at("--subtitle", "Counted by day")
		if lower-top < subtitleRoom || slide == nil && taller-height != lower-top {
			t.Errorf("%v: top %v and %v, height %v and %v", slide, top, lower, height, taller)
		}
	}
}
