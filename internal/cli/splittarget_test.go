package cli

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

// --limit with --split draws its number's line in every panel, and each
// panel's misses red, named by its column (t375): a cold room's limit
// was added to each panel's option by hand.
func TestCSVLimitWithSplitIsInEveryPanel(t *testing.T) {
	// Bars: each panel's line, its misses red.
	r := csvIn("team,a,b\nx,5,9\ny,7,3\nz,12,6\n", "--split", "--limit", "8")
	o := chartOf(optionOf(t, r))
	for c, want := range []string{`[5,7,{"itemStyle":{"color":"#d8312e"},"value":12}]`, `[{"itemStyle":{"color":"#d8312e"},"value":9},3,6]`} {
		s := path(t, o, "series", c)
		if got := jsonOf(path(t, s, "data")); got != want {
			t.Errorf("series %d: %s, want %s", c, got, want)
		}
		if got := jsonOf(path(t, s, "markLine", "label")); got != `{"formatter":"limit 8","position":"insideEndTop"}` {
			t.Errorf("series %d's line: %s", c, got)
		}
	}
	for _, want := range []string{"a: 1 of 3 is over the limit of 8, drawn in red: z\n", "b: 1 of 3 is over the limit of 8, drawn in red: x\n"} {
		if !strings.Contains(r.stderr, want) {
			t.Errorf("no %q in\n%s", want, r.stderr)
		}
	}
	// A long line along dates: a red band each stretch past the range,
	// and the line red there, by a visualMap a panel.
	var b strings.Builder
	b.WriteString("at,temp,amps\n")
	start := time.Date(2026, 10, 28, 0, 0, 0, 0, time.UTC)
	for i := range 120 {
		temp := 5.0
		if i >= 40 && i < 50 {
			temp = 9.5
		}
		fmt.Fprintf(&b, "%s,%.1f,%.1f\n", start.Add(time.Duration(i)*time.Minute).Format(time.RFC3339), temp, 6.5)
	}
	r = csvIn(b.String(), "--split", "--limit", "2,8")
	o = chartOf(optionOf(t, r))
	maps := path(t, o, "visualMap").([]any)
	if len(maps) != 1 || jsonOf(path(t, maps[0], "seriesIndex")) != "0" {
		t.Errorf("visualMap: %s", jsonOf(maps))
	}
	if bands := path(t, o, "series", 0, "markArea", "data").([]any); len(bands) != 2 {
		t.Errorf("temp's bands: %s", jsonOf(bands))
	}
	if path(t, o, "series", 1, "markLine") == nil {
		t.Error("amps' panel has no limit")
	}
	for _, want := range []string{"temp: 1 stretch outside 2 to 8, 10 of 120 rows, marked in red: 2026-10-28 00:40 to 00:50 (10 minutes)\n", "amps: none of the 120 is outside 2 to 8\n"} {
		if !strings.Contains(r.stderr, want) {
			t.Errorf("no %q in\n%s", want, r.stderr)
		}
	}
	// On one scale, each panel's axis reaches the limit.
	r = csvIn("team,a,b\nx,5,9\ny,7,3\n", "--split", "--same-scale", "--limit", "20")
	if got := jsonOf(path(t, chartOf(optionOf(t, r)), "yAxis")); strings.Count(got, `"max":25`) != 2 {
		t.Errorf("one scale: %s", got)
	}
}
