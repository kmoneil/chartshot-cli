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

// --limit COLUMN=NUMBER holds one panel of --split's against the number,
// and the rest are drawn plain (t523): a cold room's 2 to 8 C lay across
// its compressor's current too, which was marked red on half its rows.
func TestCSVLimitForOneColumnIsOnePanels(t *testing.T) {
	const teams = "team,a,b\nx,5,9\ny,7,3\nz,12,6\n"
	r := csvIn(teams, "--split", "--limit", "b=8", "--labels")
	o := chartOf(optionOf(t, r))
	plain, held := path(t, o, "series", 0).(map[string]any), path(t, o, "series", 1).(map[string]any)
	if got := jsonOf(plain["data"]); got != `[5,7,12]` || plain["markLine"] != nil {
		t.Errorf("a, held against nothing: %s", jsonOf(plain))
	}
	// Its numbers are written as a panel's are, where --labels asks.
	if got := jsonOf(plain["label"]); got != `{"position":"top","show":true}` {
		t.Errorf("a's labels: %s", got)
	}
	if got := jsonOf(held["data"]); got != `[{"itemStyle":{"color":"#d8312e"},"label":{"formatter":"9 (+1)","position":"top","show":true},"value":9},3,6]` {
		t.Errorf("b: %s", got)
	}
	if got := jsonOf(path(t, held, "markLine", "label")); got != `{"formatter":"limit 8","position":"insideEndTop"}` {
		t.Errorf("b's line: %s", got)
	}
	if !strings.Contains(r.stderr, "b: 1 of 3 is over the limit of 8, drawn in red: x\n") || strings.Contains(r.stderr, "chartshot csv: a: ") {
		t.Errorf("stderr:\n%s", r.stderr)
	}
	if got := descriptionOf(t, r); !strings.Contains(got, " 1 of 3 of b over the limit of 8: x.") {
		t.Errorf("description: %s", got)
	}
	// A target likewise, and a name for its line after the number.
	r = csvIn(teams, "--split", "--target", "a=8=goal")
	o = chartOf(optionOf(t, r))
	if got := jsonOf(path(t, o, "series", 0, "markLine", "label")); got != `{"formatter":"goal","position":"insideEndTop"}` {
		t.Errorf("a's line: %s", got)
	}
	if path(t, o, "series", 1).(map[string]any)["markLine"] != nil || !strings.Contains(r.stderr, "a: 2 of 3 are under the target of 8, drawn in red: x, y\n") {
		t.Errorf("b is held too, or a not: %s\n%s", jsonOf(path(t, o, "series", 1)), r.stderr)
	}
	// A long line along dates: the one panel's band and its red.
	var b strings.Builder
	b.WriteString("at,temp_c,amps\n")
	start := time.Date(2026, 10, 28, 0, 0, 0, 0, time.UTC)
	for i := range 120 {
		temp, amps := 5.0, 6.5
		if i >= 40 && i < 50 {
			temp, amps = 9.5, 0.2
		}
		fmt.Fprintf(&b, "%s,%.1f,%.1f\n", start.Add(time.Duration(i)*time.Minute).Format(time.RFC3339), temp, amps)
	}
	r = csvIn(b.String(), "--split", "--limit", "temp_c=2,8")
	o = chartOf(optionOf(t, r))
	if maps := path(t, o, "visualMap").([]any); len(maps) != 1 || jsonOf(path(t, maps[0], "seriesIndex")) != "0" {
		t.Errorf("visualMap: %s", jsonOf(maps))
	}
	amps := path(t, o, "series", 1).(map[string]any)
	if amps["markLine"] != nil || amps["markArea"] != nil || strings.Contains(r.stderr, "amps: ") {
		t.Errorf("amps is held: %s\n%s", jsonOf(amps["markLine"]), r.stderr)
	}
	if !strings.Contains(r.stderr, "temp c: 1 stretch outside 2 to 8, 10 of 120 rows, marked in red: 2026-10-28 00:40 to 00:50 (10 minutes)\n") {
		t.Errorf("stderr:\n%s", r.stderr)
	}
	// A series of a long table is named as a column is.
	const long = "day,service,errors\nmon,api,3\nmon,web,9\ntue,api,1\ntue,web,2\n"
	if r := csvIn(long, "--by", "service", "--split", "--limit", "web=5"); !strings.Contains(r.stderr, "web: 1 of 2 is over the limit of 5, drawn in red: mon\n") || strings.Contains(r.stderr, "api: ") {
		t.Errorf("a long table's:\n%s", r.stderr)
	}
	// The one column drawn is held as the number alone holds it.
	if one, alone := csvIn(teams, "-y", "a", "--limit", "a=8"), csvIn(teams, "-y", "a", "--limit", "8"); one.stdout != alone.stdout || one.stderr != alone.stderr || one.code != 0 {
		t.Errorf("one column: %+v\nwant %+v", one, alone)
	}
	for name, c := range map[string]struct {
		args []string
		want string
	}{
		"on one plot":    {[]string{"--limit", "a=8"}, "--limit a=8 holds a alone of the 2 columns drawn, and one plot is one scale for them all: give --split for a panel each"},
		"not drawn":      {[]string{"-y", "a", "--limit", "b=2,8"}, "--limit b=2,8 holds b against it, which is not drawn: -y names the columns drawn"},
		"no such column": {[]string{"--split", "--limit", "c=8"}, "--limit names `c`, and stdin has no column called that"},
		"no number":      {[]string{"--split", "--limit", "a=high"}, "--limit names `a=high`, and stdin has no column called that, and it is no number"},
		"two, unsplit":   {[]string{"--limit", "8"}, "or give --split for a panel each, where --limit a=8 holds that one's alone"},
	} {
		if r := csvIn(teams, c.args...); r.code != exitUsage || r.stdout != "" || !strings.Contains(r.stderr, c.want) {
			t.Errorf("%s: %+v\nwant stderr holding %q", name, r, c.want)
		}
	}
}
