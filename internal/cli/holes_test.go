package cli

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

// days is a file of a number a day from start, n days, less those
// skipped, the days after start that have no row.
func daysLess(start string, n int, skipped ...int) string {
	from, _ := time.Parse("2006-01-02", start)
	var b strings.Builder
	b.WriteString("day,n,m\n")
	for d := range n {
		if !containsInt(skipped, d) {
			fmt.Fprintf(&b, "%s,%d,%d\n", from.AddDate(0, 0, d).Format("2006-01-02"), 10+d%5, 20+d%3)
		}
	}
	return b.String()
}

func containsInt(list []int, n int) bool {
	for _, v := range list {
		if v == n {
			return true
		}
	}
	return false
}

// A line along a time axis breaks where its rows stop and start again,
// and says so (t376): a sensor's reading a minute with 47 minutes gone
// was drawn as a slope across them, and nothing said so. A weekday's
// rows, the weekends and holidays out, and rows at no one step have no
// holes; nor has a chart of bars.
func TestCSVBreaksALineWhereItsRowsStop(t *testing.T) {
	r := csvIn(daysLess("2026-03-02", 20, 7), "-y", "n")
	data := jsonOf(path(t, chartOf(optionOf(t, r)), "series", 0, "data"))
	if want := fmt.Sprintf("[%d,11],[%d,null],[%d,13]", msOf("2026-03-08"), msOf("2026-03-09"), msOf("2026-03-10")); !strings.Contains(data, want) {
		t.Errorf("the line's data:\n%s\nwant in it %s", data, want)
	}
	if !strings.Contains(r.stderr, "chartshot csv: 1 row missing after 2026-03-08 (line 8), where a row comes every day: the line breaks there, not drawn across it\n") {
		t.Errorf("stderr %s", r.stderr)
	}

	r = csvIn(daysLess("2026-03-02", 40, 5, 6, 12, 20, 30), "-y", "n,m", "--split")
	o := chartOf(optionOf(t, r))
	for s := range 2 {
		if got := strings.Count(jsonOf(path(t, o, "series", s, "data")), ",null]"); got != 4 {
			t.Errorf("panel %d: %d breaks, want 4", s, got)
		}
	}
	if !strings.Contains(r.stderr, "chartshot csv: 4 stretches with rows missing, where a row comes every day, and the line breaks at each, not drawn across it: 2 rows missing after 2026-03-06 (line 6), 1 row missing after 2026-03-13 (line 11), 1 row missing after 2026-03-21 (line 18) and 1 more\n") {
		t.Errorf("stderr %s", r.stderr)
	}

	r = csvIn("month,n\n2026-01,1\n2026-02,2\n2026-03,3\n2026-04,4\n2026-05,5\n2026-07,7\n2026-08,8\n")
	if !strings.Contains(r.stderr, "1 row missing after 2026-05 (line 6), where a row comes every month") {
		t.Errorf("months: %s", r.stderr)
	}

	var weekdays []int
	for d := range 28 {
		if wd := time.Date(2026, 3, 2+d, 0, 0, 0, 0, time.UTC).Weekday(); wd == time.Saturday || wd == time.Sunday {
			weekdays = append(weekdays, d)
		}
	}
	for name, file := range map[string]string{
		"weekdays":  daysLess("2026-03-02", 28, weekdays...),
		"irregular": "day,n\n2026-03-02,1\n2026-03-03,2\n2026-03-06,3\n2026-03-07,4\n2026-03-11,5\n2026-03-17,6\n2026-03-18,7\n",
	} {
		if r := csvIn(file, "-y", "n"); strings.Contains(r.stdout, "null") || strings.Contains(r.stderr, "missing") {
			t.Errorf("%s: %s", name, r.stderr)
		}
	}
	if r := csvIn(daysLess("2026-03-02", 20, 7), "-y", "n", "--type", "bar"); strings.Contains(r.stdout, "null") || strings.Contains(r.stderr, "missing") {
		t.Errorf("bars: %s", r.stderr)
	}
}

// A long table's name with no row at a date another name has, between
// its first row and its last, is drawn as a gap, and said (t421): a date
// missing for every name was said, and one missing for one name was not.
// A name that starts late breaks no line, and is not said.
func TestCSVSaysWhereANameHasNoRowAnotherHas(t *testing.T) {
	const runs = "date,runner,seconds\n2026-11-01,amd,301\n2026-11-01,arm,401\n2026-11-02,amd,302\n2026-11-02,arm,402\n" +
		"2026-11-03,arm,403\n2026-11-04,amd,304\n2026-11-04,arm,404\n2026-11-05,arm,405\n2026-11-05,x86,505\n2026-11-06,amd,306\n2026-11-06,arm,406\n2026-11-06,x86,506\n"
	r := csvIn(runs, "--by", "runner")
	if want := "chartshot csv: amd has no row for 2026-11-03 and 2026-11-05, where another runner has one: drawn as gaps\n"; r.code != 0 || !strings.Contains(r.stderr, want) {
		t.Errorf("exit %d: %s", r.code, r.stderr)
	}
	if strings.Contains(r.stderr, "x86 has no row") || strings.Contains(r.stderr, "arm has no row") {
		t.Errorf("a late start, or none missing: %s", r.stderr)
	}
}

// Rows missing end a stretch past a limit, as a blank cell does (t545): a
// reading past it at 01:59, and the next row at 04:00, was a stretch of 2
// hours 1 minute, in a red band over hours nobody measured. A time on two
// rows leaves the missing rows missing.
func TestCSVEndsAStretchWhereItsRowsStop(t *testing.T) {
	file := func(doubled bool) string {
		var b strings.Builder
		b.WriteString("at,temp\n")
		at := time.Date(2026, 10, 21, 0, 0, 0, 0, time.UTC)
		for m := range 300 {
			if m >= 120 && m < 240 {
				continue
			}
			v := 5
			if m == 118 || m == 119 {
				v = 9
			}
			row := fmt.Sprintf("%s,%d\n", at.Add(time.Duration(m)*time.Minute).Format("2006-01-02 15:04"), v)
			b.WriteString(row)
			if doubled && m == 60 {
				b.WriteString(row)
			}
		}
		return b.String()
	}
	for _, c := range []struct {
		doubled bool
		rows    string
	}{{false, "2 of 180 rows"}, {true, "2 of 181 rows"}} {
		r := csvIn(file(c.doubled), "--limit", "8", "--type", "line")
		o := chartOf(optionOf(t, r))
		if !strings.Contains(r.stderr, "1 stretch over the limit of 8, "+c.rows+", marked in red: 2026-10-21 01:58 to 01:59, then a gap (1 minute or more)\n") ||
			!strings.Contains(r.stderr, "120 rows missing after 2026-10-21 01:59") {
			t.Errorf("doubled %v: %s", c.doubled, r.stderr)
		}
		band := jsonOf(path(t, o, "series", 0, "markArea", "data", 0))
		if want := fmt.Sprint(msOf("2026-10-21T01:59")); !strings.Contains(band, want) || strings.Contains(band, fmt.Sprint(msOf("2026-10-21T04:00"))) {
			t.Errorf("doubled %v: the band is %s", c.doubled, band)
		}
		if data := jsonOf(path(t, o, "series", 0, "data")); strings.Count(data, "null") != 1 {
			t.Errorf("doubled %v: the line has %d breaks, want 1", c.doubled, strings.Count(data, "null"))
		}
	}
}
