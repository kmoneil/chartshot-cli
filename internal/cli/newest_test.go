package cli

import (
	"slices"
	"strings"
	"testing"
)

// A file written newest first, as a broker's export and a log are, draws
// the chart its reverse does (t533): put in date order, it lost its bands
// and its dots, and how its dates were read, with nothing said.
func TestCSVDrawsNewestFirstAsOldestFirst(t *testing.T) {
	const (
		band  = "day,v,lo,hi\n2026-01-01,5,4,7\n2026-01-02,6,5,8\n2026-01-03,7,5,9\n2026-01-04,6,4,8\n"
		runs  = "day,v\n2026-01-01,5\n2026-01-01,7\n2026-01-02,6\n2026-01-02,9\n2026-01-03,7\n2026-01-03,8\n"
		long  = "day,who,v\n2026-01-01,a,5\n2026-01-01,a,7\n2026-01-01,b,1\n2026-01-01,b,2\n2026-01-02,a,6\n2026-01-02,a,9\n2026-01-02,b,3\n2026-01-02,b,5\n"
		us    = "day,v\n11/23/2026,$5\n11/24/2026,$6\n11/25/2026,$9\n11/26/2026,$7\n11/27/2026,$8\n11/30/2026,$4\n12/01/2026,$6\n12/08/2026,$7\n"
		hours = "at,v\n2026-01-01 10:00,5\n2026-01-01 16:00,7\n2026-01-02 10:00,6\n2026-01-02 16:00,9\n2026-01-03 10:00,7\n2026-01-03 16:00,8\n"
	)
	for _, c := range []struct{ csv, args string }{
		{band, "-y v --low lo --high hi"},
		{band, "-y v --low lo --high hi --type bar --labels"},
		{band, "-y v --limit hi"},
		{band, "--name v=speed"},
		{band, "--split"},
		{runs, "--mean --spread sd"},
		{runs, "--mean --low-high"},
		{runs, "--mean --points --type bar"},
		{runs, "--mean -n"},
		{runs, "--low-high"},
		{long, "-x day --by who --mean --low-high"},
		{long, "-x day --by who --mean --spread se --type bar"},
		{us, "--since 11/26/2026 --rolling 3"},
		{us, "--since 11/26/2026"},
		{us, "--every week --since 11/30/2026 --rolling 2"},
		{us, "--mark 11/27/2026=fair"},
		{us, "--locale de --labels"},
		{hours, "--every day --mean --low-high"},
		{hours, "--every day --mean --points"},
		{hours, "--count --every day"},
	} {
		// The days the other way round, each day's rows as they were: the
		// names of a long table are drawn in the order they are met.
		header, rows, _ := strings.Cut(c.csv, "\n")
		var days []string
		for line := range strings.Lines(rows) {
			if n := len(days); n > 0 && strings.HasPrefix(days[n-1], line[:10]) {
				days[n-1] += line
				continue
			}
			days = append(days, line)
		}
		slices.Reverse(days)
		args := strings.Fields(c.args)
		oldest, newest := csvIn(c.csv, args...), csvIn(header+"\n"+strings.Join(days, ""), args...)
		if oldest.code != 0 && oldest.code != 4 || newest.code != oldest.code || newest.stdout != oldest.stdout {
			t.Errorf("%s: exit %d, %s%s\nnewest first: exit %d, %s%s", c.args, oldest.code, oldest.stdout, oldest.stderr, newest.code, newest.stdout, newest.stderr)
		}
	}
}

// Counted, names along x that are numbers are put in their order, as they
// are where they are summed, whatever the file's decimal mark (t533).
func TestCSVCountsDecimalCommasInOrder(t *testing.T) {
	const csv = "kW;n\n10,5;1\n1,5;1\n2,5;1\n10,5;1\n"
	for _, args := range [][]string{{"-x", "kW", "--count"}, {"-x", "kW", "--sum"}, {"-x", "kW", "--count", "--by", "n"}} {
		r := csvIn(csv, args...)
		if x := jsonOf(path(t, optionOf(t, r), "xAxis", "data")); x != `["1,5","2,5","10,5"]` {
			t.Errorf("%v: %s\n%s", args, x, r.stderr)
		}
	}
}
