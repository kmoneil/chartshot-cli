package cli

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

// daysTo is a file of a row a day from the first of 2026 to last.
func daysTo(last string) string {
	end, _ := time.Parse("2006-01-02", last)
	var b strings.Builder
	b.WriteString("day,n,m\n")
	for d := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC); !d.After(end); d = d.AddDate(0, 0, 1) {
		fmt.Fprintf(&b, "%s,%d,%d\n", d.Format("2006-01-02"), d.Day()%7, d.Day()%5)
	}
	return b.String()
}

// The last period along x runs to its end, as those before it do: a mark
// on 15 March of a chart by month was refused as not among the dates
// drawn, January to March, and a band to that day was cut to the 1st
// (t548). The axis runs on to the mark, and no further.
func TestCSVMarksInTheLastPeriod(t *testing.T) {
	quarter := daysTo("2026-03-31")
	months := "month,n,m\n2026-01,1,4\n2026-02,3,5\n2026-03,2,6\n"
	const none = int64(0)
	for _, c := range []struct {
		file, args string
		max        int64
		marked     string
	}{
		{quarter, "--every month --mark 2026-03-15=release", msOf("2026-03-15"), fmt.Sprintf(`"xAxis":%d`, msOf("2026-03-15"))},
		{quarter, "--every month --type bar --mark 2026-03-31=release", msOf("2026-03-31"), fmt.Sprintf(`"xAxis":%d`, msOf("2026-03-31"))},
		{quarter, "--every month --mark 2026-02-15=release", none, fmt.Sprintf(`"xAxis":%d`, msOf("2026-02-15"))},
		{quarter, "--every month --mark 2026-02-10/2026-03-20=freeze", msOf("2026-03-20"), fmt.Sprintf(`"xAxis":%d},{"xAxis":%d}`, msOf("2026-02-10"), msOf("2026-03-20"))},
		{quarter, "--every month --mark 2026-03-10/2026-03-20=freeze", msOf("2026-03-20"), fmt.Sprintf(`"xAxis":%d},{"xAxis":%d}`, msOf("2026-03-10"), msOf("2026-03-20"))},
		{quarter, "--every month --mark 2026-02-10/2026-05-20=freeze", msOf("2026-04-01") - 1, fmt.Sprintf(`"xAxis":%d},{"xAxis":%d}`, msOf("2026-02-10"), msOf("2026-04-01")-1)},
		{daysTo("2026-03-29"), "--every week --mark 2026-03-26=release", msOf("2026-03-26"), "release"},
		{months, "--mark 2026-03-15=release", msOf("2026-03-15"), "release"},
		{"year,n\n2023,1\n2024,3\n2025,2\n", "--mark 2025-07-01=release", msOf("2025-07-01"), "release"},
		// Before 1970, where a line's far end, 0, is past every date.
		{"month,n\n1969-01,1\n1969-02,3\n", "--mark 1969-02-15=landing", msOf("1969-02-15"), "landing"},
		{"month,n\n1969-01,1\n1969-02,3\n", "--mark 1969-01-15=launch", none, "launch"},
		// A day in the file stands for itself.
		{weekly, "--mark 2026-01-26/2026-03-01=launch", none, fmt.Sprintf(`{"xAxis":%d}`, msOf("2026-02-02"))},
	} {
		o := chartOf(optionOf(t, csvIn(c.file, strings.Fields(c.args)...)))
		got := none
		if end, has := path(t, o, "xAxis").(map[string]any)["max"]; has {
			ms, _ := end.(float64)
			got = int64(ms)
			if end == nil {
				t.Errorf("%s: the axis ends at null", c.args)
			}
		}
		if got != c.max || !strings.Contains(jsonOf(path(t, o, "series", 0)), c.marked) {
			t.Errorf("%s: the axis ends at %d, want %d; %s", c.args, got, c.max, jsonOf(path(t, o, "series", 0)))
		}
	}
	for _, at := range []string{"2026-04-01", "2025-12-31", "2026-04-02/2026-04-20"} {
		if r := csvIn(quarter, "--every", "month", "--mark", at+"=x"); r.code != 1 || !strings.Contains(r.stderr, "is not among the dates drawn, 2026-01 to 2026-03") {
			t.Errorf("%s: %+v", at, r)
		}
	}
	// Each panel's axis runs as far.
	o := chartOf(optionOf(t, csvIn(quarter, "--every", "month", "--split", "--mark", "2026-03-15=release")))
	for n := range 2 {
		if got := path(t, o, "xAxis", n, "max"); got != float64(msOf("2026-03-15")) {
			t.Errorf("panel %d ends at %v", n, got)
		}
	}
	// Next month's chart over this one's file ends where its own does.
	inTempDir(t, map[string]string{"last.json": csvIn(quarter, "--every", "month", "--mark", "2026-03-15=release").stdout})
	o = chartOf(optionOf(t, csvIn(daysTo("2026-05-31"), "--every", "month", "--over", "last.json")))
	if end := path(t, o, "xAxis").(map[string]any)["max"]; end != nil {
		t.Errorf("over last month's file the axis ends at %v", end)
	}
}

// Two marks on one date in a panel are one line with the words of both:
// at a gap in one series the second was not drawn, and anywhere else the
// two were written over each other (t548).
func TestCSVWritesBothMarksOfOnePlace(t *testing.T) {
	for name, c := range map[string]struct {
		file   string
		panels int
	}{
		"a gap":     {"at,Nord,West\n2026-01,10,20\n2026-02,12,\n2026-03,14,24\n", 1},
		"a value":   {"at,Nord,West\n2026-01,10,20\n2026-02,12,21\n2026-03,14,24\n", 2},
		"every gap": {"at,Nord,West\n2026-01,10,20\n2026-02,,\n2026-03,14,24\n", 2},
	} {
		r := csvIn(c.file, "--split", "--mark", "2026-02=closed", "--mark", "2026-02=strike", "--mark", "2026-01=open")
		series := jsonOf(path(t, chartOf(optionOf(t, r)), "series"))
		if n := strings.Count(series, `"name":"closed, strike"`); n != c.panels || strings.Contains(series, `"name":"strike"`) || !strings.Contains(series, `"name":"open"`) {
			t.Errorf("%s: %s", name, series)
		}
		if n := strings.Count(r.stderr, "is a gap in West alone"); n > 1 {
			t.Errorf("%s: said %d times: %s", name, n, r.stderr)
		}
	}
}
