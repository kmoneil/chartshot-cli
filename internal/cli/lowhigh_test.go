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
		"--every day --low-high":                        "--low-high draws the lowest and highest of the rows put into one about their mean or median: give --mean or --median",
		"--low-high":                                    "give --mean or --median, with --every PERIOD or for the rows of one name",
		"--every day --mean --low-high --type pie":      "--low-high draws a band about a line or whiskers on bars, and --type pie is neither",
		"--every day --mean --low-high --split -y temp": "leave out --split",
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
