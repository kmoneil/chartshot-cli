package cli

import (
	"strings"
	"testing"
)

// Forms of a date with one reading are read: the year first with slashes,
// and a time with its zone as databases write it. Each was labels, and
// nothing said so (t563).
func TestCSVReadsDatesOfOneReading(t *testing.T) {
	days := `[[1792886400000,4],[1792972800000,5]]`
	for _, cells := range [][2]string{
		{"2026/10/25", "2026/10/26"},
		{"2026/10/25 0:00", "2026/10/26 12:00 AM"},
		{"2026-10-25 00:00:00 UTC", "2026-10-26 00:00:00 UTC"},
		{"2026-10-25 00:00:00+00:00", "2026-10-26 00:00:00+00:00"},
		{"2026-10-25 00:00:00 +0000", "2026-10-26 00:00:00 +0000 UTC"},
		{"2026-10-25 02:00:00+02", "2026-10-26 01:00:00+01"},
		{"2026-10-25T00:00:00.000+0000", "2026-10-26T00:00Z"},
	} {
		r := csvIn("d,n\n" + cells[0] + ",4\n" + cells[1] + ",5\n")
		o := optionOf(t, r)
		if path(t, o, "xAxis", "type") != "time" || jsonOf(path(t, o, "series", 0, "data")) != days {
			t.Errorf("%s: %s\n%s", cells, jsonOf(o), r.stderr)
		}
	}
	// Such a time is put on a clock, and one with slashes marked and
	// summed, as any other date is.
	r := csvIn("d,n\n2026-01-05 00:00:00 UTC,4\n2026-01-06 00:00:00 UTC,5\n", "--tz", "Asia/Tokyo")
	if path(t, optionOf(t, r), "timeZone") != "Asia/Tokyo" {
		t.Errorf("--tz: %s\n%s", r.stdout, r.stderr)
	}
	slashes := "d,n\n2026/1/5,4\n2026/1/6,5\n2026/2/7,7\n"
	if o := optionOf(t, csvIn(slashes, "--mark", "2026/1/6=x", "--since", "2026/1/6")); !strings.Contains(jsonOf(path(t, o, "series", 0)), `"xAxis":1767657600000`) {
		t.Errorf("--mark: %s", jsonOf(o))
	}
	if o := optionOf(t, csvIn(slashes, "--every", "month")); jsonOf(path(t, o, "series", 0, "data")) != `[[1767225600000,9],[1769904000000,7]]` {
		t.Errorf("--every: %s", jsonOf(o))
	}
	// A season or a fiscal year is no month.
	if o := optionOf(t, csvIn("season,n\n2009/10,4\n2010/11,5\n")); path(t, o, "xAxis", "type") != "category" {
		t.Errorf("seasons: %s", jsonOf(o))
	}
}

// A column of dates but for a cell, or of dates csv does not read, is
// drawn as labels, and a note names the cell (t563).
func TestCSVSaysWhatKeepsDatesLabels(t *testing.T) {
	const drawn = ": they are drawn as labels in the file's order, where dates alone, in one form, are put on a time axis\n"
	unread := func(cell string) string {
		return "d holds dates in a form csv does not read, as line 2's " + cell + ", not 2026-10-25, 25.10.2026 or 10/25/2026" + drawn
	}
	long := strings.Repeat("x", 5000)
	for cells, want := range map[string]string{
		"2026-10-25|2026-10-26|2026-10-27|TBD":       "d holds dates on 3 of its 4 rows, and not on line 5's TBD" + drawn,
		"2026-10-25|2026-10-26||2026-10-28":          "d holds dates on 3 of its 4 rows, and not on line 4, which is blank" + drawn,
		"2026-10-25|2026-10-26|" + long:              "d holds dates on 2 of its 3 rows, and not on line 4's " + long[:39] + "…" + drawn,
		"11/30/2026|12/01/2026|TBD":                  "d holds dates on 2 of its 3 rows, and not on line 4's TBD" + drawn,
		"2026-10-25|2026-10-26|5 Jan 2026":           "d holds dates on 2 of its 3 rows, and not on line 4's 5 Jan 2026" + drawn,
		"2026-01-05|01/06/2026|2026-01-07":           "d holds dates written two ways, as line 2's 2026-01-05 and line 3's 01/06/2026" + drawn,
		"2026/10/25|2026/13/25":                      "d holds dates with slashes, and line 3's 2026/13/25 is no date read year first: csv reads them as labels\n",
		"10/25/26|10/26/26":                          unread("10/25/26"),
		"25.10.26|26.10.26":                          unread("25.10.26"),
		"10-25-2026|10-26-2026":                      unread("10-25-2026"),
		"5 Jan 2026|6 January 2026":                  unread("5 Jan 2026"),
		"05-Jan-26|06-Jan-26":                        unread("05-Jan-26"),
		"Mon, 5 Jan 2026 10:00|Tue, 6 Jan 2026 9:00": unread("Mon, 5 Jan 2026 10:00"),
		"Jan 5th 2026|Jan 6th 2026":                  unread("Jan 5th 2026"),
		"20260105|20260106":                          unread("20260105"),
		"2026-01-05 3:04 PM|2026-01-05 4:04 PM":      unread("2026-01-05 3:04 PM"),
		// Neither dates nor near it.
		"1.10.12|1.11.2":                   "",
		"2024/25|2025/26":                  "",
		"2026-10-25|launch|review|release": "",
		"Mon|Tue|Wed":                      "",
		"10000001|10000002":                "",
	} {
		csv := "d,n\n"
		for _, cell := range strings.Split(cells, "|") {
			csv += `"` + cell + `",4` + "\n"
		}
		r := csvIn(csv, "--type", "bar")
		if path(t, optionOf(t, r), "xAxis", "type") != "category" {
			t.Errorf("%.60s: on a time axis", cells)
		}
		if want != "" && !strings.Contains(r.stderr, "chartshot csv: "+want) || want == "" && strings.Contains(r.stderr, "holds dates") {
			t.Errorf("%.60s: %s\nwant %s", cells, r.stderr, want)
		}
	}
	// On a chart with no time axis there is nothing to say, and what takes
	// dates alone names the cell.
	tbd := "d,n\n2026-10-25,4\n2026-10-26,5\nTBD,6\n"
	if r := csvIn(tbd, "--type", "pie"); strings.Contains(r.stderr, "holds dates") {
		t.Errorf("pie: %s", r.stderr)
	}
	for _, args := range [][]string{{"--every", "month"}, {"--since", "2026-10-26"}, {"--type", "calendar"}} {
		if r := csvIn(tbd, args...); r.code == 0 || !strings.Contains(r.stderr, "d holds dates on 2 of its 3 rows, and not on line 4's TBD") {
			t.Errorf("%s: exit %d, %s", args, r.code, r.stderr)
		}
	}
}

// A name that begins as a month does is no month: three teams were joined
// by a line (t563). Months by name are, in English and as its neighbours
// write theirs.
func TestCSVMonthsAreWholeNames(t *testing.T) {
	for names, want := range map[string]string{
		"Marketing|Decor|Mayoral":   "bar",
		"Augusta|Junction|Octavia":  "bar",
		"Jan|February|Mar.|Sept":    "line",
		"MAY 2026|JUNE 2026":        "line",
		"Januar|Februar|Juni|Juli":  "line",
		"janvier|mars|juin 26|sept": "bar", // juin never was one
		"enero|abril":               "bar",
		"octubre|noviembre":         "line",
	} {
		csv := "x,n\n" + strings.ReplaceAll(names, "|", ",4\n") + ",5\n"
		if got := path(t, optionOf(t, csvIn(csv)), "series", 0, "type"); got != want {
			t.Errorf("%s: a %s, want a %s", names, got, want)
		}
	}
}
