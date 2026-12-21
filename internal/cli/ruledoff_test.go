package cli

import (
	"strings"
	"testing"
)

// Where each bar has its number written, the axis of numbers has no grid
// lines, one of which ran behind a number (t506); where any has none, a
// stack's part among them, they are there to read it by.
func TestCSVLeavesOutGridLinesWhereEachBarIsNumbered(t *testing.T) {
	const (
		one  = "k,a\nx,1\ny,2\nz,3\n"
		two  = "k,a,b\nx,1,2\ny,2,3\nz,3,1\n"
		days = "day,a\n2026-01-01,4\n2026-01-02,5\n2026-01-03,6\n"
	)
	for _, c := range []struct {
		csv, args, axis string
		ruled           bool
	}{
		{one, "--labels", "yAxis", false},
		{one, "", "yAxis", true},
		{two, "--labels", "yAxis", false},
		{two, "--labels --split", "yAxis", false},
		{one, "--type bar-horizontal", "xAxis", false},
		{two, "--type bar-horizontal", "xAxis", true},
		{two, "--type bar-horizontal --split --labels", "xAxis", false},
		{two, "--type stacked-bars --labels", "yAxis", true},
		{days, "--labels all", "yAxis", false},
		{days, "--labels", "yAxis", true},
		{one, "--labels --limit 2", "yAxis", true},
	} {
		o := chartOf(optionOf(t, csvIn(c.csv, strings.Fields(c.args)...)))
		axes, many := o[c.axis].([]any)
		if !many {
			axes = []any{o[c.axis]}
		}
		for n, axis := range axes {
			line, off := axis.(map[string]any)["splitLine"].(map[string]any)
			if off && line["show"] != false || off == c.ruled {
				t.Errorf("%q: %s[%d]: %s", c.args, c.axis, n, jsonOf(axis))
			}
		}
	}
	// Numbers so close that the server leaves some out keep the lines.
	var b strings.Builder
	b.WriteString("k,a,b\n")
	for i := range 24 {
		b.WriteString("name" + string(rune('a'+i)) + ",1234567,1234568\n")
	}
	o := chartOf(optionOf(t, csvIn(b.String(), "--labels", "all")))
	if strings.Contains(jsonOf(o["series"]), `"hideOverlap":true`) == strings.Contains(jsonOf(o["yAxis"]), "splitLine") {
		t.Errorf("crowded: %s", jsonOf(o))
	}
}
