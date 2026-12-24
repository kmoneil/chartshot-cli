package cli

import (
	"strings"
	"testing"
)

// A scatter's x of numbers that are all from 1000 to 2999, square feet,
// are years to a line; to a scatter they are numbers, where it refused
// them as dates and no option said otherwise (t564). They are written as
// the file has them, for the years they may be: 2026, not 2,026.
func TestCSVScatterTakesYearsAsNumbers(t *testing.T) {
	const feet = "sqft,price\n1200,250\n1500,310\n1850,365\n2400,480\n"
	r := csvIn(feet, "--type", "scatter", "--locale", "de")
	o := chartOf(optionOf(t, r))
	if r.code != 0 || jsonOf(path(t, o, "series", 0, "data")) != `[[1200,250],[1500,310],[1850,365],[2400,480]]` ||
		path(t, o, "xAxis", "type") != "value" || path(t, o, "xAxis", "axisLabel", "formatter") != "{value:d}" ||
		!strings.Contains(jsonOf(path(t, o, "aria")), "4 points: sqft 1200 to 2400, price 250 to 480.") {
		t.Errorf("exit %d: %s\n%s", r.code, jsonOf(o), r.stderr)
	}
	// A line by year keeps its time axis, and one number past the years
	// makes them numbers with their marks, as before.
	if o := optionOf(t, csvIn(feet)); path(t, o, "xAxis", "type") != "time" {
		t.Errorf("a line: %s", jsonOf(o))
	}
	if o := optionOf(t, csvIn(feet+"3100,600\n", "--type", "scatter")); path(t, o, "xAxis").(map[string]any)["axisLabel"] != nil ||
		!strings.Contains(jsonOf(path(t, o, "aria")), "sqft 1,200 to 3,100") {
		t.Errorf("past the years: %s", jsonOf(o))
	}
	// Any other date is no number.
	for _, x := range []string{"2026-01", "2026-01-05", "1.2.2026", "01.2026"} {
		if r := csvIn("x,n\n"+x+",1\n"+x+",2\n", "--type", "scatter"); r.code != 3 || !strings.Contains(r.stderr, "a scatter needs numbers along x, and stdin's x holds dates") {
			t.Errorf("%s: exit %d, %s", x, r.code, r.stderr)
		}
	}
}
