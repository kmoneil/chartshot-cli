package cli

import (
	"fmt"
	"strings"
	"testing"
)

// The rows of a mean, or a row's own interval, do not lie about a percent
// or a mean of means worked out from it (t538): a band of the raw numbers
// was drawn about a percent, or none was and the note said one is.
func TestCSVRefusesABandAboutWhatIsWorkedOut(t *testing.T) {
	const csv = "d,a,b\n2026-01-01,1,10\n2026-01-20,3,12\n2026-02-01,2,20\n2026-02-20,4,20\n2026-03-01,5,20\n2026-03-20,6,30\n"
	for _, about := range []string{"--low-high", "--spread sd", "--points"} {
		for _, other := range []string{"--ratio /b", "--ratio a/b", "--ratio a/previous", "--change", "--drawdown", "--rolling 2"} {
			r := csvIn(csv, strings.Fields("--every month --mean "+about+" "+other)...)
			want := strings.Fields(about)[0] + " draws the rows put into each mean about it, and " + strings.Fields(other)[0] + " draws numbers worked out from the means"
			if r.code != 1 || !strings.Contains(r.stderr, want) {
				t.Errorf("%s %s: exit %d, %s", about, other, r.code, r.stderr)
			}
		}
	}
	const ends = "d,v,lo,hi\n2026-01-01,5,4,8\n2026-01-02,10,9,12\n2026-01-03,9,7,12\n"
	for _, other := range []string{"--ratio /previous", "--change", "--drawdown", "--rolling 2"} {
		r := csvIn(ends, strings.Fields("-y v --low lo --high hi "+other)...)
		if r.code != 1 || !strings.Contains(r.stderr, "--low and --high draw a column of the file's with its interval, in one plot: leave out") {
			t.Errorf("--low --high %s: exit %d, %s", other, r.code, r.stderr)
		}
	}
}

// Where days are missing the line breaks, and its band with it, at the
// same places (t539): the gap put in the line for them left the band's
// ends a row short, and no band was drawn, though the note said one was.
func TestCSVBreaksABandWhereItsRowsStop(t *testing.T) {
	var hours, days strings.Builder
	hours.WriteString("at,v\n")
	days.WriteString("d,v,lo,hi\n")
	for d := 1; d <= 20; d++ {
		if d == 10 || d == 11 {
			continue
		}
		for h := range 4 {
			fmt.Fprintf(&hours, "2026-03-%02d %02d:00,%d\n", d, 6*h, d+h)
		}
		fmt.Fprintf(&days, "2026-03-%02d,%d,%d,%d\n", d, d, d-1, d+2)
	}
	const missing = "2 rows missing after 2026-03-09"
	for _, c := range []struct {
		csv, args string
		series    int
		note      string
	}{
		{hours.String(), "--every day --mean --low-high", 3, "the band about each line runs from the lowest row of each day"},
		{hours.String(), "--every day --mean --spread sd", 3, "the band about each line runs"},
		{days.String(), "-y v --low lo --high hi", 3, "the band about the line runs"},
		{hours.String(), "--every day --mean --low-high --points", 4, "is a dot over the line"},
	} {
		r := csvIn(c.csv, strings.Fields(c.args)...)
		series := path(t, optionOf(t, r), "series").([]any)
		if len(series) != c.series || !strings.Contains(r.stderr, missing) || !strings.Contains(r.stderr, c.note) {
			t.Errorf("%s: %d series\n%s", c.args, len(series), r.stderr)
			continue
		}
		for n, s := range series {
			s := s.(map[string]any)
			if s["type"] != "line" {
				continue
			}
			// 18 days and the gap after the 9th, at the 10th.
			data := s["data"].([]any)
			if len(data) != 19 || jsonOf(data[9]) != "[1773100800000,null]" {
				t.Errorf("%s: series %d has %d points, the 10th %s", c.args, n, len(data), jsonOf(data[9]))
				continue
			}
			for k, item := range data {
				if k != 9 && item.([]any)[1] == nil {
					t.Errorf("%s: series %d has nothing at %s", c.args, n, jsonOf(item))
				}
			}
		}
	}
}
