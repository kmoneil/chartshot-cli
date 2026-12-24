package cli

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

// dayRows is a file of a row a day from first to last, of value 1, those
// in skip left out.
func dayRows(first, last string, skip func(time.Time) bool) string {
	var b strings.Builder
	b.WriteString("d,v\n")
	at, _ := time.Parse(time.DateOnly, first)
	end, _ := time.Parse(time.DateOnly, last)
	for ; !at.After(end); at = at.AddDate(0, 0, 1) {
		if skip == nil || !skip(at) {
			fmt.Fprintf(&b, "%s,1\n", at.Format(time.DateOnly))
		}
	}
	return b.String()
}

// A period whose missing days are a weekend's, in a file of weekdays, is
// a whole one (t543): February from Monday the 2nd and May to Friday the
// 29th were left out as parts, half the chart.
func TestCSVKeepsAPeriodOfWeekdaysWhole(t *testing.T) {
	weekend := func(at time.Time) bool { return at.Weekday() == time.Saturday || at.Weekday() == time.Sunday }
	for _, c := range []struct {
		csv, args, want string
		left            string
	}{
		{dayRows("2026-02-02", "2026-05-29", weekend), "--every month", "[20,22,22,21]", ""},
		{dayRows("2026-02-02", "2026-05-29", weekend), "--every week", "[5,5,5,5,5,5,5,5,5,5,5,5,5,5,5,5,5]", ""},
		// A week that stops on its Thursday is a part of one still.
		{dayRows("2026-02-02", "2026-02-26", weekend), "--every week", "[5,5,5]", "at the end (to 2026-02-26)"},
		{dayRows("2026-02-03", "2026-02-27", weekend), "--every week", "[5,5,5]", "at the start (from 2026-02-03)"},
		// With weekends in the file, one missing is missing.
		{dayRows("2026-02-02", "2026-05-29", nil), "--every month", "[31,30]", "at the start (from 2026-02-02) and at the end (to 2026-05-29)"},
	} {
		r := csvIn(c.csv, strings.Fields(c.args)...)
		got := jsonOf(numbersOf(path(t, chartOf(optionOf(t, r)), "series", 0, "data")))
		if got != c.want || strings.Contains(r.stderr, "left out the part") != (c.left != "") || !strings.Contains(r.stderr, c.left) {
			t.Errorf("%s: %s, want %s\n%s", c.args, got, c.want, r.stderr)
		}
	}
}

// Days on a clock that is set forward or back are the calendar's: one
// with no midnight is itself and not the day before, one Apia never had
// is passed over, and a week that ends on a day of 25 hours is whole.
func TestCSVPutsRowsInTheDaysOfTheirClock(t *testing.T) {
	hours := func(zone, from string, n int) string {
		loc, err := time.LoadLocation(zone)
		if err != nil {
			t.Fatal(err)
		}
		at, _ := time.ParseInLocation("2006-01-02 15:04", from, loc)
		var b strings.Builder
		b.WriteString("at,v\n")
		for k := range n {
			fmt.Fprintf(&b, "%s,1\n", at.Add(time.Duration(k)*6*time.Hour).Format(time.RFC3339))
		}
		return b.String()
	}
	for _, c := range []struct {
		zone, from string
		rows       int
		args, want string
	}{
		{"America/Santiago", "2026-09-04 12:00", 14, "--every day --mean", "2026-09-04 2026-09-05 2026-09-06 2026-09-07"},
		{"America/Santiago", "2026-09-04 00:00", 16, "--every day --count", "2026-09-04 2026-09-05 2026-09-06 2026-09-07"},
		{"Pacific/Apia", "2011-12-29 00:00", 12, "--every day --count", "2011-12-29 2011-12-31 2012-01-01"},
	} {
		r := csvIn(hours(c.zone, c.from, c.rows), append(strings.Fields(c.args), "--tz", c.zone, "--print")...)
		// --print's rows, to the blank line over its figures.
		rows, _, _ := strings.Cut(r.stdout, "\n\n")
		var days []string
		for _, line := range strings.Split(rows, "\n")[1:] {
			days = append(days, strings.Join(strings.Fields(line)[:len(strings.Fields(line))-1], " "))
		}
		if got := strings.Join(days, " "); got != c.want {
			t.Errorf("%s %s: %s, want %s\n%s\n%s", c.zone, c.args, got, c.want, r.stdout, r.stderr)
		}
	}
	// New York's clock goes back on Sunday 1 November 2026.
	var b strings.Builder
	b.WriteString("at,v\n")
	loc, _ := time.LoadLocation("America/New_York")
	for d := range 21 {
		fmt.Fprintf(&b, "%s,1\n", time.Date(2026, 10, 12+d, 0, 0, 0, 0, loc).Format(time.RFC3339))
	}
	r := csvIn(b.String(), "--every", "week", "--tz", "America/New_York")
	if got := jsonOf(numbersOf(path(t, chartOf(optionOf(t, r)), "series", 0, "data"))); got != "[7,7,7]" || strings.Contains(r.stderr, "part week") {
		t.Errorf("weeks to a day of 25 hours: %s\n%s", got, r.stderr)
	}
}

// A count's part period is left out as a sum's is, and --mean, which
// --count refuses, is not named for it.
func TestCSVCountOfAPartPeriodNamesNoMean(t *testing.T) {
	for _, c := range []struct{ last, want string }{
		{"2026-01-28", "left out the part weeks at the start (from 2026-01-01) and at the end (to 2026-01-28), as a count of part of one reads as a dip\n"},
		{"2026-01-10", "the week at the start (from 2026-01-01) and at the end (to 2026-01-10) holds only part of one, and its count reads low\n"},
	} {
		if r := csvIn(dayRows("2026-01-01", c.last, nil), "--every", "week", "--count"); !strings.Contains(r.stderr, c.want) || strings.Contains(r.stderr, "--mean") {
			t.Errorf("to %s:\n%s", c.last, r.stderr)
		}
	}
}
