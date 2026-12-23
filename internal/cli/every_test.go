package cli

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/kmoneil/chartshot-cli/internal/exitcode"
)

func TestPeriodsStartWhereTheCalendarSays(t *testing.T) {
	day := func(s string) time.Time {
		d, err := time.Parse("2006-01-02 15:04", s)
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	for _, c := range []struct{ period, at, start, next string }{
		{"day", "2026-05-17 08:30", "2026-05-17 00:00", "2026-05-18 00:00"},
		// 1 January 2026 is a Thursday: its week began on Monday the 29th.
		{"week", "2026-01-01 00:00", "2025-12-29 00:00", "2026-01-05 00:00"},
		{"week", "2026-01-05 23:59", "2026-01-05 00:00", "2026-01-12 00:00"},
		{"week", "2026-01-04 12:00", "2025-12-29 00:00", "2026-01-05 00:00"},
		{"month", "2026-02-28 12:00", "2026-02-01 00:00", "2026-03-01 00:00"},
		{"quarter", "2026-05-17 00:00", "2026-04-01 00:00", "2026-07-01 00:00"},
		{"quarter", "2026-12-31 00:00", "2026-10-01 00:00", "2027-01-01 00:00"},
		{"year", "2026-07-04 00:00", "2026-01-01 00:00", "2027-01-01 00:00"},
	} {
		start := periodStart(c.period, day(c.at))
		if !start.Equal(day(c.start)) || !nextPeriod(c.period, start).Equal(day(c.next)) {
			t.Errorf("%s of %s: %v to %v, want %s to %s", c.period, c.at, start, nextPeriod(c.period, start), c.start, c.next)
		}
	}
}

// days is a CSV of n days from from, a row each: the day's number from 1
// as visits, and a tenth of it as signups.
func days(from string, n int) string {
	start, _ := time.Parse("2006-01-02", from)
	var b strings.Builder
	b.WriteString("date,visits,signups\n")
	for i := range n {
		fmt.Fprintf(&b, "%s,%d,%g\n", start.AddDate(0, 0, i).Format("2006-01-02"), i+1, float64(i+1)/10)
	}
	return b.String()
}

func TestCSVSumsEachWeekAndLeavesOutPartWeeks(t *testing.T) {
	// Thursday 1 January to Sunday 18 January: a part week, then two whole.
	r := csvIn(days("2026-01-01", 18), "--every", "week")
	o := optionOf(t, r)
	monday := func(s string) float64 { d, _ := time.Parse("2006-01-02", s); return float64(d.UnixMilli()) }
	// Days 5 to 11 sum to 56, and 12 to 18 to 105; signups a tenth of it.
	if got, want := jsonOf(path(t, o, "series", 0, "data")), jsonOf([]any{[]any{monday("2026-01-05"), 56}, []any{monday("2026-01-12"), 105}}); got != want {
		t.Errorf("visits %s, want %s", got, want)
	}
	if got, want := jsonOf(path(t, o, "series", 1, "data")), jsonOf([]any{[]any{monday("2026-01-05"), 5.6}, []any{monday("2026-01-12"), 10.5}}); got != want {
		t.Errorf("signups %s, want %s", got, want)
	}
	want := "chartshot csv: line of visits, signups by week (dates, on a time axis), 2 weeks summed from 18 rows\n" +
		"chartshot csv: left out the part week at the start (from 2026-01-01), as a sum of part of one reads as a dip: " +
		"--mean averages each week instead, and keeps them\n"
	if !strings.HasPrefix(r.stderr, want) {
		t.Errorf("stderr %q, want %q", r.stderr, want)
	}
	// One day short is part of a week: Tuesday 6 January to Sunday 25
	// January leaves out the week of Monday the 5th, which starts a step
	// before the first date, and keeps the two whole weeks after it: days
	// 7 to 13 sum to 70, and 14 to 20 to 119.
	r = csvIn(days("2026-01-06", 20), "--every", "week")
	if got, want := jsonOf(path(t, optionOf(t, r), "series", 0, "data")), jsonOf([]any{[]any{monday("2026-01-12"), 70}, []any{monday("2026-01-19"), 119}}); got != want {
		t.Errorf("from a Tuesday: visits %s, want %s", got, want)
	}
	if want := "left out the part week at the start (from 2026-01-06)"; !strings.Contains(r.stderr, want) {
		t.Errorf("from a Tuesday: stderr %q, want %q", r.stderr, want)
	}
	// A sum has the places its cells had: 0.1 and 0.2 are 0.3, not the
	// 0.30000000000000004 a float adds them to.
	o = optionOf(t, csvIn("date,n\n2026-01-05,0.1\n2026-01-06,0.2\n", "--every", "week", "--type", "bar"))
	if got := jsonOf(numbersOf(path(t, o, "series", 0, "data"))); got != `[0.3]` {
		t.Errorf("0.1 and 0.2: %s", got)
	}
}

func TestCSVAveragesWithMeanAndKeepsPartWeeks(t *testing.T) {
	r := csvIn(days("2026-01-01", 18), "--every", "week", "--mean", "-y", "visits")
	o := optionOf(t, r)
	// Days 1 to 4 average 2.5; 5 to 11, 8; 12 to 18, 15.
	if got := jsonOf(path(t, o, "series", 0, "data")); !strings.HasSuffix(got, `,2.5],[1767571200000,8],[1768176000000,15]]`) {
		t.Errorf("data %s", got)
	}
	if !strings.Contains(r.stderr, "3 weeks averaged from 18 rows") || strings.Contains(r.stderr, "left out") {
		t.Errorf("stderr %q", r.stderr)
	}
	// An average keeps four figures: 2,734.571... is 2735, 66.25 stays.
	o = optionOf(t, csvIn("date,n,m\n2026-01-05,2700,66\n2026-01-06,2769,66.5\n2026-01-07,2735,66.25\n", "--every", "week", "--mean", "--type", "bar"))
	if got := jsonOf(numbersOf(path(t, o, "series", 0, "data"))); got != `[2735]` {
		t.Errorf("n: %s", got)
	}
	if got := jsonOf(numbersOf(path(t, o, "series", 1, "data"))); got != `[66.25]` {
		t.Errorf("m: %s", got)
	}
}

func TestCSVLabelsMonthsQuartersAndYears(t *testing.T) {
	// A quarter is a label, and so is a month wherever x is drawn as
	// labels: bars in their numbers' order, and bars against a target,
	// standing or lying along it.
	for _, c := range []struct {
		csv, period string
		args        []string
		axis, want  string
	}{
		{days("2026-01-01", 181), "quarter", []string{"--type", "bar"}, "xAxis", `["Q1 2026","Q2 2026"]`},
		{days("2026-01-01", 90), "month", []string{"--type", "bar-horizontal", "-y", "visits", "--target", "1000"}, "yAxis", `["Jan","Feb","Mar"]`},
		{days("2025-12-01", 62), "month", []string{"--type", "bar-horizontal", "-y", "visits", "--target", "1000"}, "yAxis", `["Dec 2025","Jan 2026"]`},
		{days("2026-01-01", 90), "month", []string{"--type", "bar", "-y", "visits", "--sort", "desc"}, "xAxis", `["Mar","Feb","Jan"]`},
		{days("2026-01-01", 90), "month", []string{"-y", "visits", "--target", "1000"}, "xAxis", `["Jan","Feb","Mar"]`},
	} {
		r := csvIn(c.csv, append([]string{"--every", c.period}, c.args...)...)
		if got := jsonOf(path(t, optionOf(t, r), c.axis, "data")); got != c.want {
			t.Errorf("%s %q: %s, want %s", c.period, c.args, got, c.want)
		}
	}
	// And a pie's slices.
	o := optionOf(t, csvIn(days("2026-01-01", 59), "--every", "month", "-y", "visits", "--type", "pie"))
	if got := jsonOf(path(t, o, "series", 0, "data")); got != `[{"name":"Jan","value":496},{"name":"Feb","value":1274}]` {
		t.Errorf("pie of months: %s", got)
	}
	// Years are dates: their bars are on a time axis (t137).
	o = optionOf(t, csvIn(days("2025-01-01", 730), "--every", "year", "--type", "bar"))
	if got := jsonOf(datesOf(path(t, o, "series", 0, "data"))); path(t, o, "xAxis", "type") != "time" || got != `["2025-01-01","2026-01-01"]` {
		t.Errorf("year: %s", jsonOf(o))
	}
}

// A month is a date on a line or on bars, as a file's own months are, so
// that a locale names it: written Jan, a label, it was English in any,
// and the same file read Mrz without --every and Mar with it (t140). In
// one year the axis is labelled by month, and over two it keeps the
// server's labels, which give the year.
func TestCSVPutsEveryMonthOnATimeAxis(t *testing.T) {
	const months = `{"axisLabel":{"formatter":"{MMM}"},"minInterval":2419200000,"type":"time"}`
	for _, kind := range []string{"line", "bar", "stacked-bars"} {
		r := csvIn(days("2026-01-01", 90), "--every", "month", "--type", kind)
		o := optionOf(t, r)
		if got := axisTicks(t, o); got != months {
			t.Errorf("%s: x axis %s, want %s", kind, got, months)
		}
		if got := jsonOf(datesOf(path(t, o, "series", 0, "data"))); got != `["2026-01-01","2026-02-01","2026-03-01"]` {
			t.Errorf("%s: dates %s", kind, got)
		}
		if got := jsonOf(numbersOf(path(t, o, "series", 0, "data"))); got != `[496,1274,2325]` {
			t.Errorf("%s: sums %s", kind, got)
		}
		if want := kind + " of visits, signups by month (dates, on a time axis labelled by month), 3 months summed from 90 rows\n"; !strings.Contains(r.stderr, want) {
			t.Errorf("%s: stderr %q, want %q", kind, r.stderr, want)
		}
	}
	// The axis --every month writes is the one the file's own months get.
	own := optionOf(t, csvIn("m,n\n2026-01,1\n2026-02,2\n2026-03,3\n", "--type", "bar"))
	if got := axisTicks(t, own); got != months {
		t.Errorf("a file of months: x axis %s, want %s", got, months)
	}
	o := optionOf(t, csvIn(days("2025-12-01", 62), "--every", "month"))
	if got := axisTicks(t, o); got != `{"minInterval":2419200000,"type":"time"}` {
		t.Errorf("months of two years: x axis %s", got)
	}
	if got := jsonOf(datesOf(path(t, o, "series", 0, "data"))); got != `["2025-12-01","2026-01-01"]` {
		t.Errorf("months of two years: dates %s", got)
	}
	// --highlight takes a month by its name as by its date, so the name
	// that picked out a bar of the label Mar still does.
	byDate := csvIn(days("2026-01-01", 90), "--every", "month", "--type", "bar", "-y", "visits", "--highlight", "2026-03")
	for _, name := range []string{"Mar", "mar"} {
		r := csvIn(days("2026-01-01", 90), "--every", "month", "--type", "bar", "-y", "visits", "--highlight", name)
		if r.code != exitOK || r.stdout != byDate.stdout || !strings.Contains(r.stdout, `"itemStyle"`) {
			t.Errorf("--highlight %s: exit %d, %s; want what --highlight 2026-03 draws, %s", name, r.code, r.stdout, byDate.stdout)
		}
	}
	// Over two years a month's name alone is two bars', and it takes the year.
	r := csvIn(days("2025-12-01", 62), "--every", "month", "--type", "bar", "-y", "visits", "--highlight", "Dec 2025")
	if data := path(t, optionOf(t, r), "series", 0, "data"); r.code != exitOK || strings.Contains(jsonOf(data.([]any)[0]), "itemStyle") ||
		!strings.Contains(jsonOf(data.([]any)[1]), fadedColour) {
		t.Errorf("--highlight Dec 2025: exit %d, first bar %s", r.code, r.stdout)
	}
	if r := csvIn(days("2025-12-01", 62), "--every", "month", "--type", "bar", "-y", "visits", "--highlight", "Dec"); r.code != exitUsage {
		t.Errorf("--highlight Dec over two years: exit %d, want %d", r.code, exitUsage)
	}
	// A name that is no month along x is still a miss, and the months
	// are offered by the names the axis draws.
	if r := csvIn(days("2026-01-01", 90), "--every", "month", "--type", "bar", "-y", "visits", "--highlight", "Sep"); r.code != exitUsage ||
		!strings.Contains(r.stderr, "the names along x Jan, Feb and Mar") {
		t.Errorf("--highlight Sep: exit %d, stderr %q", r.code, r.stderr)
	}
}

func TestCSVEveryTakesRowsAsTheyCome(t *testing.T) {
	// Out of order, a day twice (two regions, say), a gap, and a week of
	// nothing but gaps.
	in := "date,n\n2026-01-13,5\n2026-01-05,1\n2026-01-05,2\n2026-01-06,\n2026-01-07,3\n2026-01-14,4\n" +
		"2026-01-19,\n2026-01-20,\n2026-01-26,7\n2026-02-01,1\n"
	r := csvIn(in, "--every", "week", "--type", "bar")
	o := optionOf(t, r)
	if got := jsonOf(datesOf(path(t, o, "series", 0, "data"))); got != `["2026-01-05","2026-01-12","2026-01-19","2026-01-26"]` {
		t.Errorf("weeks: %s", got)
	}
	if got := jsonOf(numbersOf(path(t, o, "series", 0, "data"))); got != `[6,9,null,8]` || strings.Contains(r.stderr, "left out the part") ||
		!strings.Contains(r.stderr, "n: 3 cells with no number are left out of the sums, the first on line 5\n") {
		t.Errorf("sums: %s, %q", got, r.stderr)
	}
	// Hours into days: a day begun at 08:00 is a part day.
	var hours strings.Builder
	hours.WriteString("time,load\n")
	for h := 8; h < 72; h++ {
		fmt.Fprintf(&hours, "2026-03-%02d %02d:00,1\n", 2+h/24, h%24)
	}
	r = csvIn(hours.String(), "--every", "day", "--type", "bar")
	if got := jsonOf(numbersOf(path(t, optionOf(t, r), "series", 0, "data"))); got != `[24,24]` || !strings.Contains(r.stderr, "left out the part day at the start (from 2026-03-02)") {
		t.Errorf("hours: %s, %q", got, r.stderr)
	}
}

// Dates a period apart with one on two rows are put together: --every
// day sums a day's rows of daily dates, where it refused them as a day
// apart already, and the stderr of a line along them sent there (t53).
// A date written no finer than the period is a whole one, never part.
func TestCSVEveryPutsADateOnTwoRowsIntoOne(t *testing.T) {
	for _, c := range []struct {
		csv, period, want string
	}{
		{"day,n\n2026-03-01,1\n2026-03-01,5\n2026-03-02,2\n2026-03-03,4\n", "day", `[6,2,4]`},
		{"m,n\n2026-06,1\n2026-06,5\n2026-07,2\n", "month", `[6,2]`},
		{"y,n\n2023,1\n2023,5\n2024,2\n", "year", `[6,2]`},
	} {
		r := csvIn(c.csv, "--every", c.period, "--type", "bar")
		if got := jsonOf(numbersOf(path(t, optionOf(t, r), "series", 0, "data"))); got != c.want || strings.Contains(r.stderr, "part") {
			t.Errorf("--every %s: %s, want %s; stderr %q", c.period, got, c.want, r.stderr)
		}
	}
}

// Ten days are part weeks at both ends: left out, nothing would be left,
// so they stay and stderr says their sums read low.
func TestCSVKeepsPartPeriodsWhenNothingElseIsLeft(t *testing.T) {
	r := csvIn(days("2026-01-01", 10), "--every", "week", "--type", "bar")
	if got := jsonOf(numbersOf(path(t, optionOf(t, r), "series", 0, "data"))); got != `[10,45]` {
		t.Errorf("data %s", got)
	}
	if !strings.Contains(r.stderr, "the week at the start (from 2026-01-01) and at the end (to 2026-01-10) holds only part of one, and its sum reads low: --mean averages each week instead") {
		t.Errorf("stderr %q", r.stderr)
	}
}

func TestCSVEveryMistakes(t *testing.T) {
	malformed := 3
	for _, c := range []struct {
		csv  string
		args []string
		code int
		want string
	}{
		{days("2026-01-01", 10), []string{"--every", "wek"}, exitUsage, "--every takes a period, and was given `wek`; did you mean `week`?"},
		{days("2026-01-01", 10), []string{"--every", "fortnight"}, exitUsage, "the periods are hour, day, week, month, quarter, year"},
		{days("2026-01-01", 10), []string{"--mean"}, exitUsage, "--mean averages the rows of one name along x, and no cell of date is on two rows: --every week (or hour, day, month, quarter, year) puts dates into periods"},
		{days("2026-01-01", 10), []string{"--every", "day"}, exitUsage, "--every day puts the dates into days, and they are 1 day apart already"},
		{"month,n\n2026-01,1\n2026-02,2\n2026-03,3\n", []string{"--every", "month"}, exitUsage, "--every month puts the dates into months, and they are 31 days apart already"},
		{signupsCSV, []string{"--every", "month"}, malformed, "--every puts dates into periods, and stdin's month holds months, years, quarters or times of day (invalid_csv)"},
		{"team,n\nPayments,1\n", []string{"--every", "week"}, malformed, "stdin's team holds labels"},
		// --order was not read with --every: a name no period has drew
		// the periods in time order, exit 0 (t141).
		{days("2026-01-01", 21), []string{"--every", "week", "--order", "2026-01-12"}, exitUsage, "--order puts the names along x in order, and --every's periods are drawn in time order: leave out --order\n"},
		{days("2026-01-01", 90), []string{"--every", "month", "--type", "bar", "--order", "Mar,Nope"}, exitUsage, "drawn in time order: leave out --order; --sort desc puts them largest first\n"},
		{days("2026-01-01", 181), []string{"--every", "quarter", "--order", "Q2 2026"}, exitUsage, "drawn in time order: leave out --order; --sort desc puts them largest first\n"},
	} {
		r := csvIn(c.csv, c.args...)
		if r.code != c.code || r.stdout != "" || !strings.Contains(r.stderr, c.want) {
			t.Errorf("%q: exit %d, stderr %q; want exit %d and %q", c.args, r.code, r.stderr, c.code, c.want)
		}
	}
}

// Small values keep their figures: rounding was held to six places, which
// made a week of 1e-7 a 0 and summed 8e-7 to 1e-6 (t38).
func TestCSVEveryKeepsTheFiguresOfSmallValues(t *testing.T) {
	// Monday 5 to Sunday 18 January 2026: two whole weeks. a is 1e-7 a
	// day, but 2e-7 on the 7th; b the same, a hundred thousand times less.
	var csv strings.Builder
	csv.WriteString("date,a,b\n")
	start := time.Date(2026, 1, 5, 0, 0, 0, 0, time.UTC)
	for i := range 14 {
		a, b := "0.0000001", "0.000000000001"
		if i == 2 {
			a, b = "0.0000002", "0.000000000002"
		}
		fmt.Fprintf(&csv, "%s,%s,%s\n", start.AddDate(0, 0, i).Format("2006-01-02"), a, b)
	}
	week := func(n int) float64 { return float64(start.AddDate(0, 0, 7*n).UnixMilli()) }
	for _, c := range []struct {
		args []string
		a, b []any
	}{
		{[]string{"--every", "week"},
			[]any{[]any{week(0), 8e-7}, []any{week(1), 7e-7}},
			[]any{[]any{week(0), 8e-12}, []any{week(1), 7e-12}}},
		// Four figures of an average: 8e-7 / 7 is 1.142857...e-7.
		{[]string{"--every", "week", "--mean"},
			[]any{[]any{week(0), 1.143e-7}, []any{week(1), 1e-7}},
			[]any{[]any{week(0), 1.143e-12}, []any{week(1), 1e-12}}},
	} {
		o := optionOf(t, csvIn(csv.String(), c.args...))
		if got, want := jsonOf(path(t, o, "series", 0, "data")), jsonOf(c.a); got != want {
			t.Errorf("%v a: %s, want %s", c.args, got, want)
		}
		if got, want := jsonOf(path(t, o, "series", 1, "data")), jsonOf(c.b); got != want {
			t.Errorf("%v b: %s, want %s", c.args, got, want)
		}
	}
}

// A sum past the largest number is a gap, and not drawn as 0 (t98).
func TestCSVEveryLeavesASumTooLargeAGap(t *testing.T) {
	o := optionOf(t, csvIn("date,v\n2026-01-01,1e308\n2026-01-02,1e308\n2026-02-01,5\n2026-02-02,6\n", "--every", "month"))
	if got := jsonOf(numbersOf(path(t, o, "series", 0, "data"))); got != "[null,11]" {
		t.Errorf("data: %s, want [null,11]", got)
	}
}

// A period no row fell in is counted 0 (t342): left out, a month with
// nothing filed drew as one slope from the month before to the month
// after, and --print's n, least and mean were of the months with rows.
// A sum's missing period stays out, since no reading is not a reading
// of 0.
func TestCSVCountsAPeriodWithNoRowsAsZero(t *testing.T) {
	const gap = "created,type\n2026-08-03,Bug\n2026-08-20,Task\n2026-09-02,Bug\n2026-12-01,Task\n2027-01-31,Bug\n"
	r := csvIn(gap, "-x", "created", "--count", "--every", "month", "--print")
	want := "created  count\n" +
		"2026-08      2\n" +
		"2026-09      1\n" +
		"2026-10      0\n" +
		"2026-11      0\n" +
		"2026-12      1\n" +
		"2027-01      1\n" +
		"\n" +
		"       n  min  at       max  at       sum  mean  first  last\n" +
		"count  6    0  2026-10    2  2026-08    5  0.83      2     1\n"
	if r.code != 0 || r.stdout != want || !strings.Contains(r.stderr, "6 months counted from 5 rows") {
		t.Errorf("--count: exit %d\n%s%s", r.code, r.stdout, r.stderr)
	}

	// Each series of --by has its zeros, those of a period another
	// series filled as well as those of one no series did.
	o := optionOf(t, csvIn(gap, "-x", "created", "--count", "--by", "type", "--every", "month"))
	for s, want := range []string{"[1,1,0,0,0,1]", "[1,0,0,0,1,0]"} {
		if got := jsonOf(numbersOf(path(t, o, "series", s, "data"))); got != want {
			t.Errorf("--by series %d: %s, want %s", s, got, want)
		}
	}

	// Months by name, and weeks.
	o = optionOf(t, csvIn(gap, "-x", "created", "--count", "--every", "month", "--type", "pie"))
	if got := jsonOf(path(t, o, "series", 0, "data")); !strings.Contains(got, `{"name":"Oct 2026","value":0}`) {
		t.Errorf("months by name: %s", got)
	}
	o = optionOf(t, csvIn("day,key\n2026-01-05,A\n2026-01-06,B\n2026-01-26,C\n", "-x", "day", "--count", "--every", "week", "--type", "bar"))
	if got := jsonOf(numbersOf(path(t, o, "series", 0, "data"))); got != "[2,0,0,1]" {
		t.Errorf("weeks: %s, want [2,0,0,1]", got)
	}

	// A sum leaves a month with no rows out.
	r = csvIn("created,n\n2026-08-01,2\n2026-08-31,3\n2026-12-01,4\n2026-12-31,5\n", "--every", "month", "--print")
	if r.code != 0 || !strings.HasPrefix(r.stdout, "created  n\n2026-08  5\n2026-12  9\n\n") {
		t.Errorf("--sum: exit %d\n%s%s", r.code, r.stdout, r.stderr)
	}
}

func TestRoundTo(t *testing.T) {
	for _, c := range []struct {
		v      float64
		places int
		want   float64
	}{
		{0.1 + 0.2, 1, 0.3},
		{2734.5714285714, 0, 2735},
		{66.25, 2, 66.25},
		{1.142857142857e-7, 10, 1.143e-7},
		{8.000000000000001e-7, 7, 8e-7},
		{-1.25e-9, 11, -1.25e-9},
		// Rounding would overflow: the value is left as it is, not +Inf,
		// which the table every makes would read back as no number.
		{1e305, 4, 1e305},
		{5e-320, 323, 5e-320},
		{0, 400, 0},
	} {
		if got := roundTo(c.v, c.places); got != c.want {
			t.Errorf("roundTo(%g, %d) = %g, want %g", c.v, c.places, got, c.want)
		}
	}
}

// Rows put into one keep their column's unit (t209): $45 and $50
// averaged drew as 47.5 on an axis of plain numbers, by name and by
// period alike, and a long table's too, while the note said cost is in $.
func TestCSVRowsPutIntoOneKeepTheirUnit(t *testing.T) {
	const costs = "team,cost\na,$45\na,$50\nb,$30\n"
	const shares = "team,share\na,45%\na,50%\nb,30%\n"
	const daily = "day,cost\n2026-01-05,$10\n2026-01-20,$20\n2026-02-03,$5\n2026-02-19,$9\n"
	const long = "day,region,cost\n2026-01-05,N,$10\n2026-01-20,N,$20\n2026-02-03,N,$5\n2026-01-07,S,$7\n2026-02-09,S,$8\n2026-02-19,S,$9\n"
	for _, c := range []struct {
		csv  string
		args []string
		want string
	}{
		{costs, []string{"--mean"}, `"formatter":"${value}"`},
		{costs, []string{"--sum"}, `"formatter":"${value}"`},
		{"team,cost\na,12 kr\na,8 kr\nb,5 kr\n", []string{"--sum"}, `"formatter":"{value} kr"`},
		{shares, []string{"--mean"}, `"formatter":"{value}%"`},
		// A sum of percents keeps its %, as a tile's does, and the note
		// says it is none.
		{shares, []string{"--sum"}, `"formatter":"{value}%"`},
		{daily, []string{"--every", "month"}, `"formatter":"${value}"`},
		{daily, []string{"--every", "month", "--mean"}, `"formatter":"${value}"`},
		{long, []string{"--by", "region", "--every", "month"}, `"formatter":"${value}"`},
		// --unit still names the unit, over the cells'.
		{costs, []string{"--sum", "--unit", "EUR"}, `"formatter":"{value} EUR"`},
	} {
		r := csvIn(c.csv, c.args...)
		if y := jsonOf(path(t, optionOf(t, r), "yAxis")); !strings.Contains(y, c.want) {
			t.Errorf("%v: yAxis %s, want %s\n%s", c.args, y, c.want, r.stderr)
		}
	}
	// A count is of rows, in no unit of the column's.
	if y := jsonOf(path(t, optionOf(t, csvIn(costs, "--count")), "yAxis")); strings.Contains(y, "formatter") {
		t.Errorf("--count: yAxis %s", y)
	}
	// Names along x keep x's decimal mark: a file of semicolons' 1,5 and
	// 10,5 are put in their numbers' order, as 1.5 and 10.5 are.
	o := optionOf(t, csvIn("score;n\n1,5;3\n1,5;4\n10,5;2\n2,5;1\n", "--sum"))
	if x := jsonOf(path(t, o, "xAxis", "data")); x != `["1,5","2,5","10,5"]` {
		t.Errorf("decimal commas along x: %s", x)
	}
}

// --count needs only the column it counts, and a file of that one column,
// a list of dates or names cut from an export, was refused before --count
// was read (t343): it "has one column". Each row of it is data, a total
// under it left out; without --count it is refused as before, and --by
// still asks for a second column.
func TestCSVCountsAFileOfOneColumn(t *testing.T) {
	r := csvIn("created\n2026-08-03\n2026-08-20\n2026-09-02\n", "--count", "--every", "month")
	if got := jsonOf(path(t, chartOf(optionOf(t, r)), "series", 0, "data")); got != fmt.Sprintf("[[%d,2],[%d,1]]", msOf("2026-08-01"), msOf("2026-09-01")) {
		t.Errorf("dates by month: %s\n%s", got, r.stderr)
	}
	for _, names := range []string{"team\nred\nblue\nred\n", "team\nred\nblue\nred\n\nTotal\n"} {
		r := csvIn(names, "--count")
		o := chartOf(optionOf(t, r))
		if x, data := jsonOf(path(t, o, "xAxis", "data")), jsonOf(path(t, o, "series", 0, "data")); x != `["red","blue"]` || data != "[2,1]" || strings.Contains(r.stderr, "line 4") {
			t.Errorf("%q: %s %s\n%s", names, x, data, r.stderr)
		}
	}
	if r := csvIn("team\nred\nblue\n"); r.code != exitcode.MalformedInput.Int() || !strings.Contains(r.stderr, "stdin has one column, team") {
		t.Errorf("without --count: %+v", r)
	}
	if r := csvIn("team\nred\nblue\n", "--count", "--by", "team"); r.code != exitUsage || !strings.Contains(r.stderr, "with --count it is a second column") {
		t.Errorf("--by: %+v", r)
	}
}

// A mean, a median and --low-high keep a part period at either end, as a
// sum does not, and say one of far fewer rows than the others, with the
// window that leaves it out (t474).
func TestCSVMeansSayAPartPeriod(t *testing.T) {
	readings := func(from, to string, skip func(time.Time) bool) string {
		at, _ := time.Parse(time.DateTime, from)
		end, _ := time.Parse(time.DateTime, to)
		b := strings.Builder{}
		b.WriteString("time,temp\n")
		for ; !at.After(end); at = at.Add(time.Hour) {
			if skip == nil || !skip(at) {
				fmt.Fprintf(&b, "%s,%d\n", at.Format("2006-01-02 15:04"), at.Hour()%5)
			}
		}
		return b.String()
	}
	file := readings("2026-10-18 13:00:00", "2026-11-02 00:00:00", nil)
	const both = "the first day, from 2026-10-18 13:00, is of 11 rows, and the last day, to 2026-11-02 00:00, is of 1 row, where most have 24: --since 2026-10-19 --until 2026-11-01 leave them out"
	for _, how := range []string{"--mean", "--median", "--low-high", "--mean --low-high"} {
		if r := csvIn(file, append([]string{"--every", "day"}, strings.Fields(how)...)...); r.code != 0 || !strings.Contains(r.stderr, both) {
			t.Errorf("%s: %+v", how, r)
		}
	}
	for name, r := range map[string]result{
		"the window it names":   csvIn(file, "--every", "day", "--mean", "--since", "2026-10-19", "--until", "2026-11-01"),
		"each day's last":       csvIn(file, "--every", "day", "--last"),
		"most of a day":         csvIn(readings("2026-10-18 02:00:00", "2026-10-25 22:00:00", nil), "--every", "day", "--mean"),
		"days of office hours":  csvIn(readings("2026-10-18 09:00:00", "2026-10-25 16:00:00", func(at time.Time) bool { return at.Hour() < 9 || at.Hour() > 16 }), "--every", "day", "--mean"),
		"a February at the end": csvIn(days("2025-11-01", 120), "--every", "month", "--mean"),
	} {
		if r.code != 0 || strings.Contains(r.stderr, "where most have") {
			t.Errorf("%s: %+v", name, r)
		}
	}
	if r := csvIn(days("2026-01-01", 95), "--every", "month", "--mean"); !strings.Contains(r.stderr, "the last month, to 2026-04-05, is of 5 rows, where most have 31: --until 2026-03-31 leaves it out") {
		t.Errorf("a month: %s", r.stderr)
	}
}

// Cells with no number are left out where rows are put into one, and
// said: a total drawn from half of a name's rows looked whole (t488).
func TestCSVSaysTheBlankCellsLeftOutOfATotal(t *testing.T) {
	const rows = "service,errors,calls\npay,1,5\npay,,6\npay,,7\ncart,2,8\ncart,n/a,9\nweb,3,1\nweb,4,2\n"
	for args, want := range map[string]string{
		"--sum -y errors":    "chartshot csv: errors: 3 cells with no number are left out of the sums: pay (2 of 3) and cart (1 of 2)\n",
		"--mean -y errors":   "chartshot csv: errors: 3 cells with no number are left out of the means: pay (2 of 3) and cart (1 of 2)\n",
		"--median -y errors": "left out of the medians: pay (2 of 3) and cart (1 of 2)\n",
		"--sum -y calls":     "",
		"--count":            "",
	} {
		r := csvIn(rows, strings.Fields(args)...)
		if r.code != 0 || want != "" && !strings.Contains(r.stderr, want) || want == "" && strings.Contains(r.stderr, "with no number") {
			t.Errorf("%s: %+v", args, r)
		}
	}
	var b, wide strings.Builder
	b.WriteString("day,n\n")
	for d := 1; d <= 28; d++ {
		fmt.Fprintf(&b, "2026-02-%02d,%s\n", d, map[bool]string{false: "5"}[d == 10])
	}
	if r := csvIn(b.String(), "--every", "week"); !strings.Contains(r.stderr, "chartshot csv: n: 1 cell with no number is left out of the sums, the first on line 11\n") {
		t.Errorf("--every week: %+v", r)
	}
	if r := csvIn(b.String(), "--every", "week", "--mean"); strings.Contains(r.stderr, "with no number") {
		t.Errorf("--every week --mean: %+v", r)
	}
	// Three columns are named, and the rest counted; three names likewise.
	wide.WriteString("k,a,b,c,d,e\n")
	for _, k := range []string{"p", "q", "r", "s", "t"} {
		wide.WriteString(k + ",,,,,\n" + k + ",1,1,1,1,1\n")
	}
	if r := csvIn(wide.String(), "--sum"); !strings.Contains(r.stderr, "c: 5 cells with no number are left out of the sums: p (1 of 2), q (1 of 2), r (1 of 2) and 2 names more\n") ||
		!strings.Contains(r.stderr, "2 columns more have cells with no number left out\n") || strings.Contains(r.stderr, "d: 5 cells") {
		t.Errorf("many: %+v", r)
	}
}

// fiveMinutes is a row every five minutes from start, in UTC, each with
// 1 in n: rows of them.
func fiveMinutes(start time.Time, rows int) string {
	var b strings.Builder
	b.WriteString("ts,n\n")
	for r := range rows {
		fmt.Fprintf(&b, "%s,1\n", start.Add(time.Duration(5*r)*time.Minute).Format("2006-01-02T15:04:05Z"))
	}
	return b.String()
}

// --every hour puts a day's log into its hours (t504): 24 bars of a
// row every five minutes, which was summed in a script, the periods
// being a day and longer. The hours are those of --tz's clock, each
// written with its zone, and where the clock is set back the hour that
// comes twice is two, as stderr says.
func TestCSVEveryHour(t *testing.T) {
	r := csvIn(fiveMinutes(time.Date(2026, 10, 24, 0, 0, 0, 0, time.UTC), 288), "--every", "hour", "--type", "bar")
	if r.code != 0 || !strings.Contains(r.stderr, "chartshot csv: bar of n by hour (dates, on a time axis), 24 hours summed from 288 rows\n") {
		t.Fatalf("a day: %+v", r.stderr)
	}
	data := path(t, chartOf(optionOf(t, r)), "series", 0, "data").([]any)
	first, last := data[0].([]any), data[23].([]any)
	if len(data) != 24 || first[1] != 12.0 || last[0].(float64)-first[0].(float64) != 23*3600e3 {
		t.Errorf("a day's bars: %v to %v of %d", first, last, len(data))
	}
	// Six hours of UTC about the night Berlin's clocks went back: 00:00,
	// 01:00, 02:00 in summer time, then 02:00 again, 03:00 and 04:00.
	r = csvIn(fiveMinutes(time.Date(2026, 10, 24, 22, 0, 0, 0, time.UTC), 72), "--every", "hour", "--tz", "Europe/Berlin", "--print")
	if !strings.Contains(r.stderr, "6 hours summed from 72 rows") || !strings.Contains(r.stderr, "02:00 to 02:59 came twice") || strings.Count(r.stdout, "2026-10-25 02:00  12\n") != 2 {
		t.Errorf("across the change:\n%s%s", r.stdout, r.stderr)
	}
	if got := periodX("hour", time.Date(2026, 10, 25, 1, 0, 0, 0, time.UTC).In(time.FixedZone("", 3600)), monthsAs{}, false); got != "2026-10-25T02:00:00+01:00" {
		t.Errorf("an hour off UTC is written %s", got)
	}
	data = path(t, chartOf(optionOf(t, csvIn(fiveMinutes(time.Date(2026, 10, 24, 22, 0, 0, 0, time.UTC), 72), "--every", "hour", "--tz", "Europe/Berlin"))), "series", 0, "data").([]any)
	if len(data) != 6 || data[3].([]any)[0].(float64)-data[2].([]any)[0].(float64) != 3600e3 {
		t.Errorf("across the change: %v", data)
	}
	// Rows already an hour apart have nothing to put together.
	hourly := "ts,n\n2026-10-24T00:00:00Z,1\n2026-10-24T01:00:00Z,2\n2026-10-24T02:00:00Z,3\n"
	if r := csvIn(hourly, "--every", "hour"); r.code != exitUsage || !strings.Contains(r.stderr, "--every hour puts the dates into hours, and they are") {
		t.Errorf("hourly rows: %+v", r)
	}
}
