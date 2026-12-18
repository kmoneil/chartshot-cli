package cli

import (
	"fmt"
	"math"
	"strings"
	"testing"
)

// funnelCSV is three measures of three channels, one of them a long
// name: what --split's bars lying along x are for.
const funnelCSV = "channel,visits,signups,trials\n" +
	"Organic search,12100,302,184\n" +
	"Paid search and social,9800,255,152\n" +
	"Referral partners,14300,331,207\n"

// --split --type bar-horizontal (t442): each panel's names flat up its
// side, where bars standing in panels turned long names or left some
// out, its numbers along its bottom and its name over it. One left edge
// for all, past the widest name; stacked, each panel has its names, and
// no number at each bar's end unless --labels asks, as bars standing in
// panels have.
func TestCSVSplitLaysBarsAlongX(t *testing.T) {
	r := csvIn(funnelCSV, "--split", "--type", "bar-horizontal")
	o := chartOf(optionOf(t, r))
	left := float64(16 + int(math.Ceil(textWidth("Paid search and social", 12))) + 8)
	if got := jsonOf(path(t, o, "yAxis", 0, "data")); got != `["Organic search","Paid search and social","Referral partners"]` {
		t.Errorf("names: %s", got)
	}
	for n, name := range []string{"visits", "signups", "trials"} {
		y := path(t, o, "yAxis", n).(map[string]any)
		delete(y, "data")
		want := fmt.Sprintf(`{"axisLine":{"onZero":false},"gridIndex":%d,"inverse":true,"name":%q,"nameLocation":"start","nameTextStyle":{"align":"left"},"type":"category"}`, n, name)
		if got := jsonOf(y); got != want {
			t.Errorf("yAxis %d: %s, want %s", n, got, want)
		}
		if got := jsonOf(path(t, o, "xAxis", n)); got != fmt.Sprintf(`{"gridIndex":%d,"type":"value"}`, n) {
			t.Errorf("xAxis %d: %s", n, got)
		}
		if got := path(t, o, "grid", n, "left"); got != left {
			t.Errorf("grid %d left %v, want %v", n, got, left)
		}
		if s := path(t, o, "series", n).(map[string]any); s["label"] != nil || s["xAxisIndex"] != float64(n) || s["yAxisIndex"] != float64(n) {
			t.Errorf("series %d: %s", n, jsonOf(s))
		}
	}
	// Each panel's numbers under it, and the next one's name over it.
	if !strings.Contains(r.stderr, "bar-horizontal of visits, signups, trials by channel (labels; a panel each), 3 rows") ||
		!strings.Contains(r.stderr, "3 panels: laid out 750 high, for room in each") {
		t.Errorf("stderr: %s", r.stderr)
	}
	labelled := chartOf(optionOf(t, csvIn(funnelCSV, "--split", "--type", "bar-horizontal", "--labels")))
	if got := jsonOf(path(t, labelled, "series", 1, "label")); got != `{"position":"right","show":true}` {
		t.Errorf("--labels: %s", got)
	}
}

// Side by side, the first column's names are each row's, and the plots
// after it begin past the last one's numbers alone; each panel's numbers
// as few as its width has room for (3,000 to 12,000 ran into each other
// in 120 pixels).
func TestCSVSplitBarsAlongXSideBySide(t *testing.T) {
	o := chartOf(optionOf(t, csvIn(funnelCSV, "--split", "--type", "bar-horizontal", "-w", "1100", "-h", "300")))
	if path(t, o, "yAxis", 0, "axisLabel") != nil {
		t.Errorf("the first panel's names: %s", jsonOf(path(t, o, "yAxis", 0)))
	}
	for n := 1; n < 3; n++ {
		if got := jsonOf(path(t, o, "yAxis", n, "axisLabel")); got != `{"show":false}` {
			t.Errorf("yAxis %d's names: %s", n, got)
		}
	}
	if got := jsonOf([]any{path(t, o, "xAxis", 0, "splitNumber"), path(t, o, "xAxis", 1, "splitNumber")}); got != `[4,null]` {
		t.Errorf("splitNumber: %s", got)
	}
	// The first plot past the names; the second as far past the first's
	// end as the first's last number and a gap, not as far as the names.
	if got := jsonOf([]any{path(t, o, "grid", 0, "left"), path(t, o, "grid", 1, "left")}); got != `[145,"42.5%"]` {
		t.Errorf("lefts: %s", got)
	}

	// Small multiples: one x scale, its numbers under the bottom panel of
	// each column alone.
	var b strings.Builder
	b.WriteString("region,a,b,c,d,e,f,g\n")
	for r, name := range []string{"Northern Europe", "North America", "Asia Pacific"} {
		fmt.Fprintf(&b, "%s,%d,%d,%d,%d,%d,%d,%d\n", name, 20+r, 30+r, 40+r, 50+r, 60+r, 70+r, 80+r)
	}
	r := csvIn(b.String(), "--split", "--type", "bar-horizontal")
	o = chartOf(optionOf(t, r))
	for n := range 7 {
		hidden := jsonOf(path(t, o, "xAxis", n, "axisLabel")) == `{"show":false}`
		if hidden != (n+3 < 7) {
			t.Errorf("xAxis %d: %s", n, jsonOf(path(t, o, "xAxis", n)))
		}
		if names := jsonOf(path(t, o, "yAxis", n, "axisLabel")) != `{"show":false}`; names != (n%3 == 0) {
			t.Errorf("yAxis %d: %s", n, jsonOf(path(t, o, "yAxis", n)))
		}
	}
	if !strings.Contains(r.stderr, "small multiples, on one x scale, its numbers under the bottom ones alone") {
		t.Errorf("stderr: %s", r.stderr)
	}
}

// A target's line runs up each panel with its label at the top: each
// panel's name stands a line higher, where 'limit 250' near a panel's
// left was drawn over its name.
func TestCSVSplitBarsAlongXAgainstALimit(t *testing.T) {
	r := csvIn(funnelCSV, "--split", "--type", "bar-horizontal", "--limit", "250")
	o := chartOf(optionOf(t, r))
	if got := jsonOf(path(t, o, "series", 0, "markLine", "data", 1)); got != `{"xAxis":250}` {
		t.Errorf("the line: %s", got)
	}
	if path(t, o, "yAxis", 0, "nameGap") != float64(29) || path(t, o, "grid", 0, "top") != float64(58) {
		t.Errorf("the name: %s, grid %s", jsonOf(path(t, o, "yAxis", 0)), jsonOf(path(t, o, "grid", 0)))
	}
	// The trials' axis reaches the limit, past its numbers' 207.
	if path(t, o, "xAxis", 2, "max") == nil {
		t.Errorf("trials' axis: %s", jsonOf(path(t, o, "xAxis", 2)))
	}
	if !strings.Contains(r.stderr, "trials: none of the 3 is over the limit of 250") {
		t.Errorf("stderr: %s", r.stderr)
	}
}

// A long table's panels lie along x too, its measures beside each other
// at each name, and --print heads each column by its panel's name.
func TestCSVByPanelsOfBarsAlongX(t *testing.T) {
	const long = "channel,region,visits,signups\n" +
		"Organic search,North,12100,302\nPaid search and social,North,9800,255\n" +
		"Organic search,South,8100,210\nPaid search and social,South,7800,190\n"
	o := chartOf(optionOf(t, csvIn(long, "--by", "region", "-y", "visits,signups", "--type", "bar-horizontal")))
	if path(t, o, "yAxis", 1, "name") != "South" || path(t, o, "yAxis", 1, "type") != "category" || path(t, o, "series", 3, "yAxisIndex") != float64(1) {
		t.Errorf("panels: %s and %s", jsonOf(path(t, o, "yAxis", 1)), jsonOf(path(t, o, "series", 3)))
	}
	r := csvIn(long, "--by", "region", "-y", "visits,signups", "--type", "bar-horizontal", "--print")
	if head, _, _ := strings.Cut(r.stdout, "\n"); strings.Join(strings.Fields(head), " ") != "channel North visits North signups South visits South signups" {
		t.Errorf("--print: %q", head)
	}
}
