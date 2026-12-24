package cli

import (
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
