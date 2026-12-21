package cli

import (
	"strings"
	"testing"
)

// A column whose name says it is in percents is drawn in % (t203), not
// as plain numbers that take a second drawing with --unit %.
func TestCSVDrawsAColumnNamedForPercentsInPercent(t *testing.T) {
	const ops = "day,uptime_pct,error percent,requests\nMon,99.62,0.28,1200\nTue,99.95,0.11,1300\nWed,99.91,0.4,1250\n"
	r := csvIn(ops, "-y", "uptime_pct,error percent")
	if y := jsonOf(path(t, optionOf(t, r), "yAxis")); !strings.Contains(y, `"formatter":"{value}%"`) ||
		!strings.Contains(r.stderr, "chartshot csv: uptime_pct and error percent are drawn in %, as their names say: --unit names another\n") {
		t.Errorf("two columns: %s\n%s", y, r.stderr)
	}
	// Not one whose name does not say so, nor with --unit, which names
	// the unit itself.
	for _, args := range [][]string{{"-y", "requests"}, {"-y", "uptime_pct", "--unit", "ms"}} {
		r := csvIn(ops, args...)
		if strings.Contains(jsonOf(path(t, optionOf(t, r), "yAxis")), "%") || strings.Contains(r.stderr, "drawn in %") {
			t.Errorf("%v: %s", args, r.stderr)
		}
	}
	// A name is read for its words: a computed column is not a percent.
	for name, says := range map[string]bool{"uptime_pct": true, "Share (%)": true, "pct_done": true, "Percentage": true, "computed": false, "spectrum": false,
		"slowest 1% (p99)": false, "top 10 %": false, "Anteil 2026 %": true, "slowest 1%, in %": true, "langsamste 0,1%": false, "%": true} {
		if saysPercent(name) != says {
			t.Errorf("saysPercent(%q) is %v", name, !says)
		}
	}
	// Renamed, its name as the file has it still says it; averaged, and
	// a long table's series, named for its names and holding the one
	// measure, too.
	if r := csvIn(ops, "-y", "uptime_pct", "--name", "uptime_pct=Uptime"); !strings.Contains(jsonOf(path(t, optionOf(t, r), "yAxis")), "{value}%") {
		t.Errorf("renamed: %s", r.stderr)
	}
	if r := csvIn("team,score_pct\na,40\na,60\nb,30\n", "--mean"); !strings.Contains(jsonOf(path(t, optionOf(t, r), "yAxis")), "{value}%") {
		t.Errorf("averaged: %s", r.stderr)
	}
	r = csvIn("day,region,uptime_pct\n2026-01-01,N,99.6\n2026-01-01,S,99.9\n2026-01-02,N,99.8\n2026-01-02,S,99.7\n", "--by", "region")
	if !strings.Contains(jsonOf(path(t, optionOf(t, r), "yAxis")), "{value}%") || !strings.Contains(r.stderr, "chartshot csv: uptime_pct is drawn in %, as its name says") {
		t.Errorf("a long table: %s", r.stderr)
	}
	// A cell's own unit is the file's word: $ is not made %.
	if r := csvIn("m,cost_pct\nJan,$4\nFeb,$5\n"); strings.Contains(r.stderr, "drawn in %") {
		t.Errorf("a column in $: %s", r.stderr)
	}
}

// A miss between percents is in points (t203): 99.62% against 99.9% is
// 0.28 points under, where -0.28% read as a change of 0.28 percent.
func TestCSVWritesAMissBetweenPercentsInPoints(t *testing.T) {
	const ops = "day,uptime\nMon,99.62%\nTue,99.95%\nWed,99.91%\n"
	data := jsonOf(path(t, optionOf(t, csvIn(ops, "--target", "99.9", "--labels")), "series", 0, "data"))
	if !strings.Contains(data, `"formatter":"99.62% (-0.28 pts)"`) || strings.Contains(data, `"formatter":"99.95%"`) {
		t.Errorf("--labels: %s", data)
	}
	data = jsonOf(path(t, optionOf(t, csvIn(ops, "--target", "99.9", "--labels", "all")), "series", 0, "data"))
	if !strings.Contains(data, `"formatter":"99.62% (-0.28 pts)"`) {
		t.Errorf("--labels all: %s", data)
	}
	// Other units' misses are in the unit.
	data = jsonOf(path(t, optionOf(t, csvIn("m,cost\nJan,$2600\nFeb,$1900\n", "--limit", "2000", "--labels")), "series", 0, "data"))
	if !strings.Contains(data, `"formatter":"$2,600 (+$600)"`) {
		t.Errorf("dollars: %s", data)
	}
}
