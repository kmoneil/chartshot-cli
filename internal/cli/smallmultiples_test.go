package cli

import (
	"fmt"
	"strings"
	"testing"
)

// twelveRegions is a table of twelve series, a region a column, a row a
// month: a newsroom's small multiples.
var twelveRegions = func() string {
	var b strings.Builder
	b.WriteString("month")
	for n := 1; n <= 12; n++ {
		fmt.Fprintf(&b, ",r%02d", n)
	}
	b.WriteString("\n")
	for m := 1; m <= 6; m++ {
		fmt.Fprintf(&b, "2026-%02d", m)
		for n := 1; n <= 12; n++ {
			fmt.Fprintf(&b, ",%d", 10*n+m)
		}
		b.WriteString("\n")
	}
	return b.String()
}()

// --split draws up to twelve panels, in rows (t292): a newsroom's run
// could not have four across in 620 pixels, nor twelve in a phone's
// width. Panels under 240 wide are small multiples: one y scale, its
// numbers left of the first column alone, the x labels under the bottom
// row, and the height laid out for them carried in the file.
func TestCSVDrawsSmallMultiplesInRows(t *testing.T) {
	r := csvIn(twelveRegions, "-y", "r01,r02,r03,r04", "--split", "--across", "4", "-w", "620", "--type", "bar")
	o := optionOf(t, r)
	chart := chartOf(o)
	grids := path(t, chart, "grid").([]any)
	if len(grids) != 4 {
		t.Fatalf("grids: %v", grids)
	}
	for n, g := range grids {
		if got := path(t, g, "top"); got != path(t, grids[0], "top") {
			t.Errorf("panel %d is not in the one row: top %v", n, got)
		}
		y := path(t, chart, "yAxis", n).(map[string]any)
		if y["min"] != 0.0 || y["max"] != path(t, chart, "yAxis", 0, "max") {
			t.Errorf("panel %d is on a scale of its own: %v", n, y)
		}
		if shown := jsonOf(y["axisLabel"]); (n == 0) == strings.Contains(shown, `"show":false`) {
			t.Errorf("panel %d's numbers: %s", n, shown)
		}
	}
	if !strings.Contains(r.stderr, "4 panels, 4 across in 1 row, each 124 by 102: small multiples, on one y scale, its numbers left of the first column alone; --across N stands N in a row\n") {
		t.Errorf("stderr %s", r.stderr)
	}
	if got := path(t, o, "height"); got != 190.0 {
		t.Errorf("the height laid out for one row: %v", got)
	}

	r = csvIn(twelveRegions, "--split", "-w", "390")
	chart = chartOf(optionOf(t, r))
	if got := len(path(t, chart, "grid").([]any)); got != 12 {
		t.Fatalf("%d panels", got)
	}
	for n := range 12 {
		x := jsonOf(path(t, chart, "xAxis", n, "axisLabel"))
		if (n >= 10) == strings.Contains(x, `"show":false`) {
			t.Errorf("panel %d's x labels: %s", n, x)
		}
	}
	if !strings.Contains(r.stderr, "12 panels, 2 across in 6 rows") {
		t.Errorf("stderr %s", r.stderr)
	}

	// Wide enough, each panel keeps its own axis and numbers.
	r = csvIn(twelveRegions, "--split", "-w", "1200", "-h", "800")
	if strings.Contains(r.stderr, "small multiples") || !strings.Contains(r.stderr, "12 panels, 3 across in 4 rows") {
		t.Errorf("wide: %s", r.stderr)
	}
	if r := csvIn(twelveRegions, "-y", "r01,r02", "--across", "2"); r.code != exitUsage || !strings.Contains(r.stderr, "--across is how many of --split's panels stand in a row, and this is one plot: give --split") {
		t.Errorf("--across alone: %+v", r)
	}
}
