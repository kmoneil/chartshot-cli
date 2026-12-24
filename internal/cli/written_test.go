package cli

import (
	"slices"
	"strconv"
	"strings"
	"testing"
)

// writtenAlikeArgs are flags that write a column's cells again, with the
// file whose numbers they are tried on.
var writtenAlikeArgs = []struct{ csv, args string }{
	{topCSV, "--top 2"},
	{topCSV, "--top 2 --labels"},
	{topCSV, "--top 2 --type pie"},
	{topCSV, "--top 2 --rebase 100"},
	{topCSV, "--top 2 --sort desc"},
	{topCSV, "--top 4"},
	{wideCSV, "--top 2"},
	{wideCSV, "--top 2 --type stacked-bars"},
}

const (
	topCSV  = "n,v\na,5.125\nb,4.25\nc,3.5\nd,2.5\ne,1.5\n"
	wideCSV = "n,p,q,r,s\na,5.125,1.5,0.25,0.125\nb,4.25,2.5,0.5,0.375\n"
)

// Numbers written with a decimal comma draw the chart their twins with a
// point do, and --scale K the chart of a file whose numbers are K times
// them (t534, t535): a cell csv wrote itself, a sum or a mean, was read
// as the file's are, a thousand times off, or scaled again, and one of
// the file's was read as csv's own.
func TestCSVReadsWhatItWroteAsItWroteIt(t *testing.T) {
	series := func(r result) string { return jsonOf(path(t, chartOf(optionOf(t, r)), "series")) }
	for _, c := range writtenAlikeArgs {
		args := strings.Fields(c.args)
		want := csvIn(c.csv, args...)
		if want.code != 0 {
			t.Fatalf("%s: exit %d, %s", c.args, want.code, want.stderr)
		}
		comma := strings.NewReplacer(",", ";", ".", ",").Replace(c.csv)
		if got := csvIn(comma, args...); got.code != 0 || series(got) != series(want) {
			t.Errorf("%s of decimal commas:\n%s\nwant:\n%s\n%s", c.args, got.stdout, series(want), got.stderr)
		}
		if slices.Contains(args, "--rebase") {
			continue // a factor of its own, which --scale is refused beside
		}
		scaled := csvIn(c.csv, append(args, "--scale", "8")...)
		if times := csvIn(timesEight(t, c.csv), args...); scaled.code != 0 || series(scaled) != series(times) {
			t.Errorf("%s --scale 8:\n%s\nwant:\n%s\n%s", c.args, scaled.stdout, series(times), scaled.stderr)
		}
	}
}

// timesEight is csv with each of its numbers written with a point eight
// times as large, a power of two, so that no float rounds.
func timesEight(t *testing.T, csv string) string {
	t.Helper()
	lines := strings.Split(csv, "\n")
	for n, line := range lines[1:] {
		cells := strings.Split(line, ",")
		for i, cell := range cells {
			if v, err := strconv.ParseFloat(cell, 64); err == nil && strings.Contains(cell, ".") {
				cells[i] = strconv.FormatFloat(v*8, 'f', -1, 64)
			}
		}
		lines[n+1] = strings.Join(cells, ",")
	}
	return strings.Join(lines, "\n")
}
