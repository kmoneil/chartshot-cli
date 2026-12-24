package cli

import (
	"fmt"
	"strings"
	"testing"
)

// readings is two days of a sensor's rows, three a day.
const readings = "time,temp\n2026-03-01T00:00,10\n2026-03-01T08:00,14\n2026-03-01T16:00,12\n2026-03-02T00:00,9\n2026-03-02T08:00,15\n2026-03-02T16:00,13\n"

// --low-high draws each period's lowest and highest row about its mean
// (t288): on a line, a faint band in its colour under it, two lines
// stacked and unseen with the space between them filled, after the
// series so none takes another's colour, the axis begun at the band's
// foot; on bars, whiskers. stderr says what the band is.
func TestCSVDrawsEachPeriodsLowAndHigh(t *testing.T) {
	r := csvIn(readings, "--every", "day", "--mean", "--low-high")
	o := optionOf(t, r)
	one, two := msOf("2026-03-01"), msOf("2026-03-02")
	if got, want := jsonOf(path(t, o, "series", 0, "data")), fmt.Sprintf("[[%d,12],[%d,12.33]]", one, two); got != want {
		t.Errorf("the means: %s, want %s", got, want)
	}
	if got, want := jsonOf(path(t, o, "series", 1, "data")), fmt.Sprintf("[[%d,10],[%d,9]]", one, two); got != want {
		t.Errorf("the band's foot: %s, want %s", got, want)
	}
	if got, want := jsonOf(path(t, o, "series", 2, "data")), fmt.Sprintf("[[%d,4],[%d,6]]", one, two); got != want {
		t.Errorf("the band's width: %s, want %s", got, want)
	}
	for n := 1; n <= 2; n++ {
		s := path(t, o, "series", n).(map[string]any)
		if s["stack"] != "low-high 0" || s["name"] != nil || s["symbol"] != "none" || jsonOf(s["lineStyle"]) != `{"opacity":0,"width":0}` {
			t.Errorf("band %d: %s", n, jsonOf(s))
		}
	}
	if got := jsonOf(path(t, o, "series", 2, "areaStyle")); got != `{"color":"palette(0)","opacity":0.18}` {
		t.Errorf("the band's fill: %s", got)
	}
	if y := path(t, o, "yAxis").(map[string]any); y["min"] != 9.0 || y["interval"] != 1.0 {
		t.Errorf("y: %s", jsonOf(y))
	}
	if !strings.Contains(r.stderr, "chartshot csv: the band about each line runs from the lowest row of each day to the highest (--low-high)\n") {
		t.Errorf("stderr %s", r.stderr)
	}

	r = csvIn(readings, "--every", "day", "--mean", "--low-high", "--type", "bar")
	if got := jsonOf(path(t, optionOf(t, r), "series", 0, "errorBar")); got != `{"data":[[10,14],[9,15]]}` {
		t.Errorf("whiskers: %s", got)
	}
	if !strings.Contains(r.stderr, "the whisker on each bar runs from the lowest row of its day to the highest (--low-high)") {
		t.Errorf("stderr %s", r.stderr)
	}

	for argv, want := range map[string]string{
		"--low-high": "--low-high draws the lowest to the highest of the rows of one name along x, and no cell of time is on two rows: --every week",
		"--every day --mean --low-high --type pie": "--low-high draws a band about a line or whiskers on bars, and --type pie is neither",
	} {
		if r := csvIn(readings, strings.Fields(argv)...); r.code != exitUsage || !strings.Contains(r.stderr, want) {
			t.Errorf("%s: %+v\nwant %q", argv, r, want)
		}
	}
}

// Rows that repeat one x, benchmark runs of a commit, are drawn as their
// mean or --median's middle with --low-high's whiskers from the lowest
// to the highest (t290), as a period's are; a long table's names beside
// one x on several rows too, where --by refused them, with -n's counts.
func TestCSVDrawsRepeatedRowsAsAMedianAndTheirRange(t *testing.T) {
	const runs = "commit,ms\na1,120\na1,130\na1,125\nb2,110\nb2,140\nb2,100\n"
	r := csvIn(runs, "--median", "--low-high")
	o := optionOf(t, r)
	if got := jsonOf(path(t, o, "series", 0, "data")); got != "[125,110]" {
		t.Errorf("medians: %s", got)
	}
	if got := jsonOf(path(t, o, "series", 0, "errorBar")); got != `{"data":[[120,130],[100,140]]}` {
		t.Errorf("whiskers: %s", got)
	}
	if got := path(t, o, "title", "text"); got != "median ms by commit" {
		t.Errorf("title %v", got)
	}
	for _, note := range []string{"bar of ms by commit (labels), 2 names as medians from 6 rows\n", "the whisker on each bar runs from the lowest row of its commit to the highest (--low-high)\n"} {
		if !strings.Contains(r.stderr, note) {
			t.Errorf("stderr %s\nwant %q", r.stderr, note)
		}
	}
	if got := jsonOf(path(t, optionOf(t, csvIn(runs, "--mean")), "series", 0, "data")); got != "[125,116.7]" {
		t.Errorf("means: %s", got)
	}

	const variants = "commit,variant,ms\na1,cold,120\na1,cold,130\na1,warm,80\na1,warm,90\nb2,cold,110\nb2,cold,140\nb2,warm,70\nb2,warm,75\n"
	o = optionOf(t, csvIn(variants, "--by", "variant", "--mean", "--low-high", "-n"))
	for n, want := range []string{`[125,125] {"data":[[120,130],[110,140]]}`, `[85,72.5] {"data":[[80,90],[70,75]]}`} {
		if got := jsonOf(path(t, o, "series", n, "data")) + " " + jsonOf(path(t, o, "series", n, "errorBar")); got != want {
			t.Errorf("%s: %s, want %s", path(t, o, "series", n, "name"), got, want)
		}
	}
	if got := jsonOf(path(t, o, "xAxis", "data")); got != `["a1\nn = 2","b2\nn = 2"]` {
		t.Errorf("-n: %s", got)
	}
	if r := csvIn(variants, "--by", "variant"); r.code == exitOK || !strings.Contains(r.stderr, "one row for each: --mean or --median puts them into one") {
		t.Errorf("--by alone: %+v", r)
	}
	if r := csvIn(runs, "--median", "--sum"); r.code != exitUsage || !strings.Contains(r.stderr, "--median takes the middle of a column's numbers for each name, and --count and --sum count or add them up: give one") {
		t.Errorf("--median --sum: %+v", r)
	}
}

// Against a limit, a period is past it where any of its rows is (t359):
// a cold room's day of 7.5 on average that reached 11 was said to be
// within 2 to 8, its axis ended at 10, from the means and the limit, and
// its whisker ran off the top. Under --type line, its band was dropped.
func TestCSVLowHighAgainstALimitJudgesEachPeriodsRows(t *testing.T) {
	const room = "time,temp\n2026-10-27T00:00:00Z,4\n2026-10-27T12:00:00Z,5\n2026-10-28T00:00:00Z,4\n" +
		"2026-10-28T12:00:00Z,11\n2026-10-29T00:00:00Z,4\n2026-10-29T12:00:00Z,5\n"
	r := csvIn(room, "-y", "temp", "--every", "day", "--mean", "--low-high", "--limit", "2,8")
	o := optionOf(t, r)
	if !strings.Contains(r.stderr, "chartshot csv: 1 of 3 has a row outside 2 to 8, drawn in red: 2026-10-28\n") {
		t.Errorf("the note: %s", r.stderr)
	}
	if got := jsonOf(path(t, o, "series", 0, "data", 1)); !strings.Contains(got, `"value":7.5`) || !strings.Contains(got, missedColour) {
		t.Errorf("the day that reached 11 is red: %s", got)
	}
	if y := path(t, o, "yAxis").(map[string]any); y["max"] != nil {
		t.Errorf("the axis is left to reach the whisker, 4 to 11: %s", jsonOf(y))
	}
	if r := csvIn(room, "-y", "temp", "--every", "day", "--mean", "--low-high", "--limit", "2,12"); !strings.Contains(r.stderr, "none of the 3 has a row outside 2 to 12\n") {
		t.Errorf("none past: %s", r.stderr)
	}

	// A line of thirty days: the band, and the days it crosses the limit.
	var b strings.Builder
	b.WriteString("time,temp\n")
	for d := 1; d <= 30; d++ {
		high := 6
		if d == 12 {
			high = 11
		}
		fmt.Fprintf(&b, "2026-11-%02dT00:00:00Z,4\n2026-11-%02dT12:00:00Z,%d\n", d, d, high)
	}
	r = csvIn(b.String(), "-y", "temp", "--every", "day", "--mean", "--low-high", "--limit", "2,8", "--type", "line")
	o = optionOf(t, r)
	if s := path(t, o, "series", 2).(map[string]any); s["stack"] != "low-high 0" {
		t.Errorf("the band about the line: %s", jsonOf(s))
	}
	if !strings.Contains(r.stderr, "none of the 30 is outside 2 to 8\n") ||
		!strings.Contains(r.stderr, "1 of 30 has a row outside 2 to 8 at its lowest or highest, where the band crosses the line: 2026-11-12\n") {
		t.Errorf("the line's note and the band's: %s", r.stderr)
	}
}

// A column whose name is drawn otherwise than the file writes it,
// spaced (temp_c as temp c) or given by --name, keeps its periods' lows
// and highs and their rows (t412): kept under the name it was read by,
// they were lost when it was renamed, so --low-high drew no band and no
// whiskers while saying it had, --limit judged the means alone ("none
// of the 1 has a row over the limit of 8" for a row of 8.1), and --print,
// --points and --spread lost them too, each exit 0.
func TestCSVLowHighKeepsARenamedColumnsRows(t *testing.T) {
	const raw = "time,temp_c\n2026-03-01T00:00,10\n2026-03-01T08:00,14\n2026-03-01T16:00,12\n2026-03-02T00:00,9\n2026-03-02T08:00,15\n2026-03-02T16:00,13\n"
	plain := strings.Replace(raw, "temp_c", "temp", 1)
	for name, c := range map[string]struct {
		file string
		more []string
	}{
		"spaced": {raw, nil},
		"--name": {plain, []string{"--name", "temp=Temperature"}},
		"both":   {raw, []string{"--name", "temp_c=Temperature"}},
	} {
		day := func(argv ...string) result {
			return csvIn(c.file, append(append([]string{"--every", "day", "--mean"}, argv...), c.more...)...)
		}
		o := optionOf(t, day("--low-high"))
		if got := jsonOf(path(t, o, "series", 1, "data")) + " " + jsonOf(path(t, o, "series", 2, "data")); !strings.Contains(got, ",10],[") || !strings.Contains(got, ",4],[") {
			t.Errorf("%s: the band: %s", name, got)
		}
		if got := jsonOf(path(t, optionOf(t, day("--low-high", "--type", "bar")), "series", 0, "errorBar")); got != `{"data":[[10,14],[9,15]]}` {
			t.Errorf("%s: whiskers: %s", name, got)
		}
		if r := day("--low-high", "--limit", "14"); !strings.Contains(r.stderr, "chartshot csv: 1 of 2 has a row over the limit of 14, drawn in red: 2026-03-02\n") {
			t.Errorf("%s: the limit: %s", name, r.stderr)
		}
		if r := day("--low-high", "--print"); !strings.Contains(strings.Join(strings.Fields(r.stdout), " "), "2026-03-01 12 10 14 2026-03-02 12.33 9 15") {
			t.Errorf("%s: --print:\n%s", name, r.stdout)
		}
		if got := jsonOf(path(t, optionOf(t, day("--points")), "series", 1, "data")); strings.Count(got, "],[") != 5 {
			t.Errorf("%s: --points: %s", name, got)
		}
		if s := path(t, optionOf(t, day("--spread", "sd")), "series").([]any); len(s) != 3 {
			t.Errorf("%s: --spread's band: %s", name, jsonOf(s))
		}
	}
}

// --print writes a series' lows and highs as two columns after it, named
// for it (t359): the band's two halves printed as series 2 and series 3,
// the width where the high was, with a sum's last digits; whiskers on
// bars were not printed.
func TestCSVPrintWritesTheLowsAndHighsByName(t *testing.T) {
	const day = "time,temp\n2026-11-01T00:00:00Z,4\n2026-11-01T12:00:00Z,6.6\n2026-11-02T00:00:00Z,4\n2026-11-02T12:00:00Z,11\n"
	want := "time        temp  temp low  temp high\n2026-11-01   5.3         4        6.6\n2026-11-02   7.5         4         11\n\n"
	for _, more := range [][]string{nil, {"--type", "bar"}, {"--limit", "2,8"}} {
		r := csvIn(day, append([]string{"-y", "temp", "--every", "day", "--mean", "--low-high", "--print"}, more...)...)
		if r.code != 0 || !strings.HasPrefix(r.stdout, want) || !strings.Contains(r.stdout, "\ntemp high  2  6.6  2026-11-01   11  2026-11-02") {
			t.Errorf("%q: exit %d\n%s%s\nwant\n%s", more, r.code, r.stdout, r.stderr, want)
		}
	}
}

// --low-high draws each panel's band, on that panel's axes and in its
// line's colour, a measure alike in each (t436, t430): a long table's
// panels drew none and said nothing, and --split was refused.
func TestCSVLowHighInPanels(t *testing.T) {
	const sites = "time,site,temp,hum\n2026-11-01T00:00:00,north,5,60\n2026-11-01T12:00:00,north,8,70\n2026-11-02T00:00:00,north,6,61\n2026-11-02T12:00:00,north,9,72\n" +
		"2026-11-01T00:00:00,south,9,60\n2026-11-01T12:00:00,south,12,70\n2026-11-02T00:00:00,south,10,61\n2026-11-02T12:00:00,south,13,72\n"
	for _, args := range [][]string{
		{"-x", "time", "-y", "temp,hum", "--by", "site", "--every", "day", "--mean", "--low-high"},
		{"-x", "time", "-y", "temp,hum", "--every", "day", "--mean", "--low-high", "--split"},
	} {
		r := csvIn(sites, args...)
		var bands []string
		for _, s := range path(t, chartOf(optionOf(t, r)), "series").([]any) {
			if m := s.(map[string]any); m["areaStyle"] != nil {
				bands = append(bands, fmt.Sprintf("%v %v %v", m["xAxisIndex"], m["yAxisIndex"], m["areaStyle"].(map[string]any)["color"]))
			}
		}
		if len(bands) == 0 || !strings.Contains(r.stderr, "the band about each line runs from the lowest row of each day to the highest (--low-high)") {
			t.Errorf("%v: bands %q\n%s", args, bands, r.stderr)
		}
		if args[4] == "--by" && strings.Join(bands, "; ") != "0 0 palette(0); 0 0 palette(1); 1 1 palette(0); 1 1 palette(1)" {
			t.Errorf("--by panels' bands: %q", bands)
		}
	}
}

// A label on a miss says the number that misses and how far it is past
// the end it misses (t547): a day of 1 and 12 on average 6.5, over a
// limit of 8 by its 12, was labelled 6.5 (+4), and a 1 under a range from
// 2.5, 1 (-2).
func TestCSVLabelsAMissByTheNumberThatMisses(t *testing.T) {
	const days = "d,v\n2026-10-27,5\n2026-10-27,6\n2026-10-28,1\n2026-10-28,12\n2026-10-29,9\n2026-10-29,10\n"
	for _, c := range []struct{ csv, args, want string }{
		{days, "--every day --mean --low-high --limit 8 --labels", "12 (+4)"},
		{days, "--every day --mean --low-high --limit 8 --labels", "9.5 (+1.5)"},
		{days, "--every day --mean --low-high --limit 2,20 --labels", "1 (-1)"},
		{"m,v\nJan,1\nFeb,3\nMar,9\n", "--limit 2.5,8 --labels", "1 (-1.5)"},
		{"m,v\nJan,1\nFeb,3\nMar,9\n", "--limit 2.5,8 --labels", "9 (+1)"},
	} {
		if r := csvIn(c.csv, strings.Fields(c.args)...); !strings.Contains(r.stdout, `"`+c.want+`"`) {
			t.Errorf("%s: no label %q in\n%s", c.args, c.want, r.stdout)
		}
	}
}
