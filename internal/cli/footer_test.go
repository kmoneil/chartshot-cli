package cli

import (
	"strings"
	"testing"
)

// Rows under a table that are not data, a total or a source, do not keep
// a column's dates from being read (t530): a broker's export with a line
// under it was drawn as labels, newest first, a share that rose falling,
// and --tz own said no time had its zone.
func TestCSVReadsDatesAboveATotal(t *testing.T) {
	const us = "Date,Close/Last\n11/30/2026,$87.10\n11/27/2026,$80.20\n11/25/2026,$61.00\n11/24/2026,$48.00\n"
	want := jsonOf(path(t, optionOf(t, csvIn(us)), "series", 0, "data"))
	if !strings.HasSuffix(want, ",87.1]]") {
		t.Fatalf("no row under the table: %s", want)
	}
	for _, under := range []string{
		"\"Date Downloaded: 12/01/2026\",\n",
		"Total,276.30\n",
		"\nTotal,276.30\nSource: the broker,\n",
	} {
		for _, args := range [][]string{nil, {"--type", "line"}, {"--dates", "month-first"}} {
			r := csvIn(us+under, args...)
			if got := jsonOf(path(t, optionOf(t, r), "series", 0, "data")); got != want || !strings.Contains(r.stderr, "Date is read month first") ||
				!strings.Contains(r.stderr, "left out below the data, line") {
				t.Errorf("%q %v: %s\n%s", under, args, got, r.stderr)
			}
		}
	}
	// A last row of a date and nothing else is a day to come, and read too.
	r := csvIn(us + "12/31/2026,\n")
	if got := jsonOf(path(t, optionOf(t, r), "series", 0, "data")); !strings.Contains(got, "[1798675200000,null]") {
		t.Errorf("a day to come: %s\n%s", got, r.stderr)
	}

	const zoned = "when,n\n2026-03-01T09:00:00+02:00,3\n2026-03-01T10:00:00-05:00,5\n"
	for _, tz := range []string{"own", "Europe/Berlin"} {
		plain := csvIn(zoned, "--tz", tz)
		r := csvIn(zoned+"Total,8\n", "--tz", tz)
		if got, want := jsonOf(path(t, chartOf(optionOf(t, r)), "series", 0, "data")), jsonOf(path(t, chartOf(optionOf(t, plain)), "series", 0, "data")); got != want || strings.Contains(r.stderr, "no column has times") {
			t.Errorf("--tz %s above a total: %s, want %s\n%s", tz, got, want, r.stderr)
		}
	}
}

// A long table's series named Total keeps its rows (t531): the last was
// left out as a total of the table, and all of them where it was sorted
// by name, and the one left was said not to add up. A total of the table,
// its x blank or its name on no other row, is still one.
func TestCSVKeepsASeriesNamedTotal(t *testing.T) {
	const dated = "[[1767225600000,8],[1769904000000,9]]"
	for _, c := range []struct{ name, csv, want string }{
		{"by date", "metric,date,value\nDesktop,2026-01-01,5\nMobile,2026-01-01,3\nTotal,2026-01-01,8\nDesktop,2026-02-01,5\nMobile,2026-02-01,4\nTotal,2026-02-01,9\n", dated},
		{"by name", "metric,date,value\nDesktop,2026-01-01,5\nDesktop,2026-02-01,5\nMobile,2026-01-01,3\nMobile,2026-02-01,4\nTotal,2026-01-01,8\nTotal,2026-02-01,9\n", dated},
		{"months by name", "metric,date,value\nDesktop,Jan,5\nDesktop,Feb,5\nMobile,Jan,3\nMobile,Feb,4\nTotal,Jan,8\nTotal,Feb,9\n", "[8,9]"},
	} {
		for _, under := range []string{"", "Total,,17\n"} {
			r := csvIn(c.csv+under, "-x", "date", "--by", "metric", "--type", "bar")
			o := optionOf(t, r)
			if got := path(t, o, "series", 2, "name"); got != "Total" {
				t.Errorf("%s: the third series is %v", c.name, got)
				continue
			}
			if got := jsonOf(path(t, o, "series", 2, "data")); got != c.want || strings.Contains(r.stderr, "left out") != (under != "") {
				t.Errorf("%s, under it %q: Total is %s\n%s", c.name, under, got, r.stderr)
			}
		}
	}
	for _, csv := range []string{
		"account,date,amount\nRent,2026-01-05,500\nFood,2026-01-06,200\nTotal,2026-01-31,700\n",
		"service,requests,errors\nledger,120,5\nauth,80,3\nTotal,200,8\nTotal,200,8\n",
	} {
		x := strings.Split(csv, ",")[1]
		if r := csvIn(csv, "-x", x, "--type", map[string]string{"date": "bar", "requests": "scatter"}[x]); r.code != 0 || !strings.Contains(r.stderr, "(Total, a total)") {
			t.Errorf("%q: exit %d, %s", csv, r.code, r.stderr)
		}
	}
}
