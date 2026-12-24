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
