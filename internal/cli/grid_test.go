package cli

import (
	"strings"
	"testing"
)

// A grid of one column's month by its year is of numbers worked out along
// the dates first (t480): each month's last price and its change from the
// month before, January's from the December before it.
func TestCSVGridWorksItsNumbersOutAlongTheDates(t *testing.T) {
	const prices = "d,close\n2024-10-31,90\n2024-11-29,100\n2024-12-02,1\n2024-12-31,110\n2025-01-15,7\n2025-01-31,121\n2025-02-28,60.5\n"
	grid := []string{"-x", "d:month", "--by", "d:year", "--every", "month", "--last"}
	r := csvIn(prices, append(grid, "--change", "--type", "heatmap")...)
	o := optionOf(t, r)
	if got := jsonOf(path(t, o, "xAxis", "data")) + jsonOf(path(t, o, "yAxis", "data")); got != `["Jan","Feb","Mar","Apr","May","Jun","Jul","Aug","Sep","Oct","Nov","Dec"]["2024","2025"]` &&
		got != `["Jan","Feb","Nov","Dec"]["2024","2025"]` {
		t.Errorf("the grid: %s", got)
	}
	cells := jsonOf(path(t, o, "series", 0, "data"))
	for _, want := range []string{",1,10]", ",1,-50]", ",0,11.11]", ",0,10]"} {
		if !strings.Contains(cells, want) {
			t.Errorf("no cell %s in %s", want, cells)
		}
	}
	for _, want := range []string{"each number is its row's change from the row before", "worked out along d first, 5 months each its last row's from 7 rows, and then laid out"} {
		if !strings.Contains(r.stderr, want) {
			t.Errorf("no %q: %s", want, r.stderr)
		}
	}
	if !strings.Contains(jsonOf(path(t, o, "visualMap", "text")), `50%`) {
		t.Errorf("not in percent: %s", jsonOf(path(t, o, "visualMap")))
	}
	// The prices themselves, in lines and in their own unit and mark; and
	// the changes of a file with a row a month.
	r = csvIn("d;close\n31.12.2024;1.110,5 €\n15.01.2025;1.000,5 €\n31.01.2025;1.121,5 €\n28.02.2025;1.100,0 €\n", append(grid, "--type", "line")...)
	if o := chartOf(optionOf(t, r)); path(t, o, "series", 0, "name") != "2024" || !strings.Contains(jsonOf(path(t, o, "series", 1, "data")), "1121.5") || !strings.Contains(jsonOf(path(t, o, "yAxis")), "€") {
		t.Errorf("prices: %s\n%s", jsonOf(o), r.stderr)
	}
	r = csvIn("d,v\n2024-12-31,100\n2025-01-31,110\n2025-02-28,99\n", "-x", "d:month", "--by", "d:year", "--change", "--type", "heatmap")
	if got := jsonOf(path(t, optionOf(t, r), "series", 0, "data")); !strings.Contains(got, ",10]") || !strings.Contains(got, ",-10]") {
		t.Errorf("a row a month: %s", got)
	}
	for _, c := range []struct{ csv, args, want string }{
		{prices, "-x d:month --by d:year --every quarter --last", "which has no month or year to lay them out by: --every month"},
		{"d,a,b\n2024-01-01,1,2\n2024-02-01,1,2\n", "-x d:month --by d:year --every month --last", "holds one column of numbers, and 2 could be it"},
		{"d,a\nx,1\ny,2\n", "-x d:month --by d:year --change", "and d holds none"},
		{prices, "--type heatmap --change", "--change draws each row's change from the row before along x, and --type heatmap has no such rows"},
	} {
		if r := csvIn(c.csv, strings.Fields(c.args)...); r.code != exitUsage || !strings.Contains(r.stderr, c.want) {
			t.Errorf("%s: %+v", c.args, r)
		}
	}
}
