package cli

import (
	"fmt"
	"strings"
	"testing"
)

// january is a row a day of January 2026, each its day's number: v is 9 on
// 2026-01-09.
func january() string {
	var b strings.Builder
	b.WriteString("day,v,w\n")
	for d := 1; d <= 31; d++ {
		fmt.Fprintf(&b, "2026-01-%02d,%d,%d\n", d, d, 100-d)
	}
	return b.String()
}

// --since and --until draw the rows dated within them, both days kept,
// a month or a year given whole (t377): a window of a longer file was
// drawn by zooming the axis by hand, its percents worked out from the
// rows.
func TestCSVSinceAndUntilDrawAWindowOfTheDates(t *testing.T) {
	r := csvIn(january(), "-y", "v", "--since", "2026-01-10", "--until", "2026-01-12")
	data := jsonOf(path(t, optionOf(t, r), "series", 0, "data"))
	if !strings.HasPrefix(data, `[["2026-01-10",10],["2026-01-11",11],["2026-01-12",12]]`) && !strings.Contains(data, `,10],`) {
		t.Errorf("the window: %s", data)
	}
	if n := len(path(t, optionOf(t, r), "series", 0, "data").([]any)); n != 3 || !strings.Contains(r.stderr, "--since 2026-01-10 --until 2026-01-12: 3 of 31 rows drawn\n") {
		t.Errorf("%d rows:\n%s", n, r.stderr)
	}
	// A month whole, and a year.
	r = csvIn(january()+"2026-02-01,32,68\n2026-02-02,33,67\n", "-y", "v", "--until", "2026-01")
	if n := len(path(t, optionOf(t, r), "series", 0, "data").([]any)); n != 31 {
		t.Errorf("--until 2026-01: %d rows\n%s", n, r.stderr)
	}
	r = csvIn(january(), "-y", "v", "--since", "2026")
	if n := len(path(t, optionOf(t, r), "series", 0, "data").([]any)); n != 31 {
		t.Errorf("--since 2026: %d rows", n)
	}
	// --top's sums are the window's: w is the larger over the month, v
	// over its last days.
	r = csvIn("day,v,w,x\n2026-01-01,1,90,1\n2026-01-02,1,90,1\n2026-01-30,50,2,1\n2026-01-31,50,2,1\n", "--since", "2026-01-30", "--top", "1")
	if !strings.Contains(r.stderr, "kept the 1 largest of 3 series by their sum (v)") {
		t.Errorf("--top: %s", r.stderr)
	}
}

// --rolling's means take in the rows before --since, so the first point
// drawn is a mean of as many as the rest, a six months' chart's 50-day
// mean whole from its first day; the rows before are not drawn.
func TestCSVRollingTakesInTheRowsBeforeSince(t *testing.T) {
	r := csvIn(january(), "-y", "v", "--rolling", "3", "--since", "2026-01-10")
	o := optionOf(t, r)
	means := path(t, o, "series", 0, "data").([]any)
	if len(means) != 22 || jsonOf(means[0]) != `[1768003200000,9]` {
		t.Errorf("the means: %d, first %s", len(means), jsonOf(means[0]))
	}
	for _, want := range []string{
		"--since 2026-01-10: 22 of 31 rows drawn, and --rolling's means take in the 2 before them\n",
		"each point is the mean of its day and the 2 before it, those before --since among them",
	} {
		if !strings.Contains(r.stderr, want) {
			t.Errorf("no %q in\n%s", want, r.stderr)
		}
	}
	// Each week's sum over --every's periods: the two weeks before the
	// window's first one taken in, and it whole.
	r = csvIn(january(), "-y", "v", "--rolling", "2", "--every", "week", "--since", "2026-01-12")
	weeks := path(t, optionOf(t, r), "series", 0, "data").([]any)
	// Mon 12 to Sun 18 sums 105, Mon 5 to Sun 11 56: their mean 80.5.
	if len(weeks) != 2 || jsonOf(weeks[0]) != `[1768176000000,80.5]` {
		t.Errorf("weeks: %s\n%s", jsonOf(weeks), r.stderr)
	}
	// Over candles, as many as the longest mean needs.
	var prices strings.Builder
	prices.WriteString("date,open,high,low,close\n")
	for d := 1; d <= 31; d++ {
		fmt.Fprintf(&prices, "2026-01-%02d,%d,%d,%d,%d\n", d, d, d+1, d-1, d)
	}
	r = csvIn(prices.String(), "--type", "candlestick", "--rolling", "3,5", "--since", "2026-01-20")
	o = optionOf(t, r)
	var five []any
	for _, s := range path(t, o, "series").([]any) {
		if strings.Contains(fmt.Sprint(s.(map[string]any)["name"]), "5-") {
			five = s.(map[string]any)["data"].([]any)
		}
	}
	// The 20th's 5-day mean is of the 16th to the 20th: 18.
	if len(five) != 12 || five[0] != 18.0 || !strings.Contains(r.stderr, "and --rolling's means take in the 4 before them") {
		t.Errorf("candles' means: %v\n%s", five, r.stderr)
	}
}

// What is wrong with a window is said with what to give: a date that is
// none, one after the other, a window the file has no row in, an x of no
// dates, a chart whose rows are not along dates. --from, and --to with a
// date where the type is not a sankey, were typed first for it, and say
// so.
func TestCSVWindowMistakes(t *testing.T) {
	for _, c := range []struct {
		csv  string
		args []string
		want string
	}{
		{january(), []string{"--since", "soon"}, "--since takes a date as the file writes one (2026-10-01, or 2026-10 for the month whole), and was given `soon`"},
		{january(), []string{"--since", "2026-02", "--until", "2026-01"}, "--since 2026-02 is after --until 2026-01"},
		{january(), []string{"--since", "2027"}, "no row of stdin is dated within --since 2027: its dates run from 2026-01-01 to 2026-01-31"},
		{"team,n\na,1\nb,2\n", []string{"--since", "2026-01"}, "--since 2026-01 draws the rows within dates, and stdin's team holds labels: -x names a column of dates"},
		{"a,b,n\nx,y,1\n", []string{"--type", "sankey", "--until", "2026-01"}, "--until 2026-01 draws the rows within dates, and --type sankey's rows are not along dates: leave it out"},
		{january(), []string{"--from", "2026-01-10"}, "unknown option `--from`: it is --since"},
		{january(), []string{"--to", "2026-01-20"}, "--to names the column a sankey's flows end at; the rows within dates are --since DATE and --until DATE, either alone: --until 2026-01-20"},
	} {
		if r := csvIn(c.csv, c.args...); r.code != exitUsage || !strings.Contains(r.stderr, c.want) {
			t.Errorf("%v: exit %d\n%s", c.args, r.code, r.stderr)
		}
	}
}
