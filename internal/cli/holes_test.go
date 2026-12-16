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
