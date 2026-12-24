package cli

import (
	"cmp"
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/kmoneil/chartshot-cli/internal/exitcode"
)

// weekly is a file of dates, a week a row, and three columns.
const weekly = "week,linux,macos,windows\n2026-01-05,570,365,193\n2026-01-12,627,419,213\n2026-01-19,710,459,195\n2026-01-26,700,470,200\n2026-02-02,760,480,210\n"

// monthsOf is a file of names along x.
const monthsOf = "month,signups\nJan,120\nFeb,150\nMar,170\nApr,160\nMay,210\nJun,230\n"

// msOf is a date as a time axis has it, in milliseconds.
func msOf(date string) int64 {
	for _, layout := range []string{"2006-01-02", "2006-01-02T15:04"} {
		if when, err := time.Parse(layout, date); err == nil {
			return when.UnixMilli()
		}
	}
	panic(date)
}

// --mark draws an event on a chart of dates: a line at a date with its
// name over it, and a band between two, in a grey that is no series'
// colour, on the first series alone (t144). It took an --over file with
// the dates in milliseconds. On a line, the line is drawn under the
// series, z 1, not through the peak it explains (t208); not on bars,
// nor a stack's areas, which would hide it.
func TestCSVMarksADateAndAWindow(t *testing.T) {
	const style = `"label":{"formatter":"{b}","position":"end"},"lineStyle":{"color":"#8a93a3","type":"solid","width":1},"silent":true,"symbol":"none","z":1}`
	r := csvIn(weekly, "--mark", "2026-01-12=v1.0", "--mark", "2026-01-19/2026-01-26=outage")
	o := optionOf(t, r)
	wantLine := fmt.Sprintf(`{"data":[{"name":"v1.0","xAxis":%d}],`, msOf("2026-01-12")) + style
	wantBand := fmt.Sprintf(`{"data":[[{"name":"outage","xAxis":%d},{"xAxis":%d}]],"itemStyle":{"color":"rgba(138,147,163,0.18)"},"label":{"position":"top","show":true},"silent":true}`,
		msOf("2026-01-19"), msOf("2026-01-26"))
	if got := jsonOf(path(t, o, "series", 0, "markLine")); got != wantLine {
		t.Errorf("the line:\n got %s\nwant %s", got, wantLine)
	}
	if got := jsonOf(path(t, o, "series", 0, "markArea")); got != wantBand {
		t.Errorf("the band:\n got %s\nwant %s", got, wantBand)
	}
	for n := 1; n < 3; n++ {
		s := path(t, o, "series", n).(map[string]any)
		if s["markLine"] != nil || s["markArea"] != nil {
			t.Errorf("series %d is marked too: %s", n, jsonOf(s))
		}
	}
	for _, kind := range []string{"bar", "line-stacked"} {
		if z := path(t, optionOf(t, csvIn(weekly, "--mark", "2026-01-12=v1.0", "--type", kind)), "series", 0, "markLine").(map[string]any)["z"]; z != nil {
			t.Errorf("%s: z %v", kind, z)
		}
	}
	if r.stderr != "chartshot csv: line of linux, macos, windows by week (dates, on a time axis), 5 rows\n" {
		t.Errorf("stderr %q", r.stderr)
	}

	// More after commas, a date written another way than the file's, a
	// month for its first day, and a line with no name, which says so:
	// the server writes where such a line stands, in milliseconds.
	o = optionOf(t, csvIn(weekly, "--mark", "12.01.2026=v1.0, 2026-02 = v1.1 ,2026-01-19="))
	want := fmt.Sprintf(`[{"name":"v1.0","xAxis":%d},{"name":"v1.1","xAxis":%d},{"label":{"show":false},"xAxis":%d}]`, msOf("2026-01-12"), msOf("2026-02-01"), msOf("2026-01-19"))
	if got := jsonOf(path(t, o, "series", 0, "markLine", "data")); got != want {
		t.Errorf("after commas:\n got %s\nwant %s", got, want)
	}
	o = optionOf(t, csvIn(weekly, "--mark", "2026-01-12,2026-01-19"))
	if got := path(t, o, "series", 0, "markLine", "data").([]any); len(got) != 2 {
		t.Errorf("two with no names: %s", jsonOf(got))
	}
	// A comma in a name is the name's, where the value is one mark.
	o = optionOf(t, csvIn(weekly, "--mark", "2026-01-12=v1.0, the rewrite", "--mark", "2026-01-19=a=b"))
	want = fmt.Sprintf(`[{"name":"v1.0, the rewrite","xAxis":%d},{"name":"a=b","xAxis":%d}]`, msOf("2026-01-12"), msOf("2026-01-19"))
	if got := jsonOf(path(t, o, "series", 0, "markLine", "data")); got != want {
		t.Errorf("a comma in a name:\n got %s\nwant %s", got, want)
	}
	// Bars over dates are on a time axis too, and hours are dates.
	o = optionOf(t, csvIn(weekly, "--type", "bar", "-y", "linux", "--mark", "2026-01-12=v1.0"))
	if got := path(t, o, "series", 0, "markLine", "data", 0, "xAxis"); got != float64(msOf("2026-01-12")) {
		t.Errorf("bars: %v", got)
	}
	o = optionOf(t, csvIn("hour,ms\n2026-11-30T00:00,31\n2026-11-30T01:00,35\n2026-11-30T02:00,90\n2026-11-30T03:00,33\n", "--mark", "2026-11-30T01:00/2026-11-30T02:00=incident"))
	if got := jsonOf(path(t, o, "series", 0, "markArea", "data")); got != fmt.Sprintf(`[[{"name":"incident","xAxis":%d},{"xAxis":%d}]]`, msOf("2026-11-30T01:00"), msOf("2026-11-30T02:00")) {
		t.Errorf("hours: %s", got)
	}
}

// Where the axis begins, on dates or under a line, the y axis stands:
// a name over a line there hung over its top number, and is written
// beside the line, inside. A band that reaches past the dates is drawn
// as far as they go, and a note says so.
func TestCSVMarksAtTheAxisEnds(t *testing.T) {
	o := optionOf(t, csvIn(weekly, "--mark", "2026-01-05=first,2026-02-02=last"))
	want := fmt.Sprintf(`[{"label":{"formatter":"{b}","position":"insideEndBottom"},"name":"first","xAxis":%d},{"name":"last","xAxis":%d}]`, msOf("2026-01-05"), msOf("2026-02-02"))
	if got := jsonOf(path(t, o, "series", 0, "markLine", "data")); got != want {
		t.Errorf("dates:\n got %s\nwant %s", got, want)
	}
	// Bars over dates stand on the same axis.
	o = optionOf(t, csvIn(weekly, "--type", "bar", "-y", "linux", "--mark", "2026-01-05=first"))
	if got := jsonOf(path(t, o, "series", 0, "markLine", "data", 0, "label")); got != `{"formatter":"{b}","position":"insideEndBottom"}` {
		t.Errorf("bars over dates: %s", got)
	}
	// Under a line of names too; a bar's first name is half a bar in.
	for kind, want := range map[string]string{
		"line": `[{"label":{"formatter":"{b}","position":"insideEndBottom"},"name":"start","xAxis":"Jan"}]`,
		"bar":  `[{"name":"start","xAxis":"Jan"}]`,
	} {
		o = optionOf(t, csvIn(monthsOf, "--type", kind, "--mark", "Jan=start"))
		if got := jsonOf(path(t, o, "series", 0, "markLine", "data")); got != want {
			t.Errorf("%s of names:\n got %s\nwant %s", kind, got, want)
		}
	}
	r := csvIn(weekly, "--mark", "2025-12-20/2026-01-12=freeze", "--mark", "2026-01-26/2026-03-01=launch")
	o = optionOf(t, r)
	want = fmt.Sprintf(`[[{"name":"freeze","xAxis":%d},{"xAxis":%d}],[{"name":"launch","xAxis":%d},{"xAxis":%d}]]`, msOf("2026-01-05"), msOf("2026-01-12"), msOf("2026-01-26"), msOf("2026-02-02"))
	if got := jsonOf(path(t, o, "series", 0, "markArea", "data")); got != want {
		t.Errorf("cut to the axis:\n got %s\nwant %s", got, want)
	}
	for _, band := range []string{"2025-12-20/2026-01-12", "2026-01-26/2026-03-01"} {
		if note := "chartshot csv: --mark's band " + band + " reaches past the dates drawn, 2026-01-05 to 2026-02-02, and is drawn as far as they go\n"; !strings.Contains(r.stderr, note) {
			t.Errorf("no note of %s: %q", band, r.stderr)
		}
	}
}

// On an axis of names a mark is a name, found as --highlight finds one,
// and a band is two with a slash between them.
func TestCSVMarksANameAlongX(t *testing.T) {
	o := optionOf(t, csvIn(monthsOf, "--mark", "Mar=launch", "--mark", "apr/May=freeze"))
	if got := jsonOf(path(t, o, "series", 0, "markLine", "data")); got != `[{"name":"launch","xAxis":"Mar"}]` {
		t.Errorf("a name: %s", got)
	}
	if got := jsonOf(path(t, o, "series", 0, "markArea", "data")); got != `[[{"name":"freeze","xAxis":"Apr"},{"xAxis":"May"}]]` {
		t.Errorf("a band of names: %s", got)
	}
	// A name with a slash in it is read whole before it is read as two.
	o = optionOf(t, csvIn("step,n\nbuild,3\ntest/lint,5\nship,2\n", "--mark", "test/lint=slow", "--mark", "build/test/lint"))
	if got := jsonOf(path(t, o, "series", 0, "markLine", "data")); got != `[{"name":"slow","xAxis":"test/lint"}]` {
		t.Errorf("a slash in a name: %s", got)
	}
	if got := jsonOf(path(t, o, "series", 0, "markArea", "data")); got != `[[{"xAxis":"build"},{"xAxis":"test/lint"}]]` {
		t.Errorf("a band to a name with a slash: %s", got)
	}
	// A place is looked up once however often it is named: the same band
	// twice is two bands, not a band and then a line where x begins; the
	// second's name a row over the first's (t420).
	o = optionOf(t, csvIn(monthsOf, "--mark", "Apr/May=freeze", "--mark", "Apr/May=again", "--mark", "Mar,Mar"))
	if got := jsonOf(path(t, o, "series", 0, "markArea", "data")); got != `[[{"name":"freeze","xAxis":"Apr"},{"xAxis":"May"}],[{"label":{"distance":21,"position":"top","show":true},"name":"again","xAxis":"Apr"},{"xAxis":"May"}]]` {
		t.Errorf("a band twice: %s", got)
	}
	if got := jsonOf(path(t, o, "series", 0, "markLine", "data")); got != `[{"label":{"show":false},"xAxis":"Mar"},{"label":{"show":false},"xAxis":"Mar"}]` {
		t.Errorf("a line twice: %s", got)
	}
	// A date that is two names along x is the first of them, as a name
	// given twice is: a band from it reaches the name between them.
	o = optionOf(t, csvIn("step,n\nstart,1\n2026-01-05,2\nship,3\n2026-01-05,4\n", "--type", "bar", "--mark", "05.01.2026/ship=built"))
	if got := jsonOf(path(t, o, "series", 0, "markArea", "data")); got != `[[{"name":"built","xAxis":"2026-01-05"},{"xAxis":"ship"}]]` {
		t.Errorf("a date twice: %s", got)
	}
	// Months drawn as names (t142) are marked by the name drawn, the
	// English one, or the date the file has.
	for _, name := range []string{"Mrz", "Mar", "2026-03", "03.2026"} {
		o = optionOf(t, csvIn(monthly, "-y", "spend", "--limit", "plan", "--locale", "de", "--mark", name+"=audit"))
		if got := jsonOf(path(t, chartOf(o), "series", 0, "markLine", "data")); got != `[{"name":"audit","xAxis":"Mrz"}]` {
			t.Errorf("--mark %s: %s", name, got)
		}
	}
}

// Under --split each panel has the marks, and the first their names,
// beside the lines: over them is where a panel's own name stands. With
// --target's line at a number, a mark is beside it in the same
// markLine, in its own style. --slide's text is larger on each.
func TestCSVMarksPanelsATargetAndASlide(t *testing.T) {
	o := chartOf(optionOf(t, csvIn(weekly, "--split", "--mark", "2026-01-12=v1.0,2026-01-05=first", "--mark", "2026-01-19/2026-01-26=outage")))
	lines := fmt.Sprintf(`[{"name":"v1.0","xAxis":%d},{"label":%%s,"name":"first","xAxis":%d}]`, msOf("2026-01-12"), msOf("2026-01-05"))
	for n, want := range []struct{ label, first, band string }{
		{`{"formatter":"{b}","position":"insideEndTop"}`, `{"formatter":"{b}","position":"insideEndBottom"}`, `{"position":"insideTop","show":true}`},
		{`{"show":false}`, `{"show":false}`, `{"position":"insideTop","show":false}`},
		{`{"show":false}`, `{"show":false}`, `{"position":"insideTop","show":false}`},
	} {
		if got := jsonOf(path(t, o, "series", n, "markLine", "label")); got != want.label {
			t.Errorf("panel %d's names: %s", n, got)
		}
		if got := jsonOf(path(t, o, "series", n, "markLine", "data")); got != fmt.Sprintf(lines, want.first) {
			t.Errorf("panel %d's lines: %s", n, got)
		}
		if got := jsonOf(path(t, o, "series", n, "markArea", "label")); got != want.band {
			t.Errorf("panel %d's band: %s", n, got)
		}
	}

	o = optionOf(t, csvIn(monthsOf, "--target", "180", "--mark", "Mar=launch", "--mark", "Jun"))
	want := `[{"label":{"show":false},"lineStyle":{"color":"rgba(0,0,0,0.25)","type":"solid","width":2},"yAxis":180},{"yAxis":180},` +
		`{"label":{"formatter":"{b}","position":"end"},"lineStyle":{"color":"#8a93a3","type":"solid","width":1},"name":"launch","xAxis":"Mar"},` +
		`{"label":{"show":false},"lineStyle":{"color":"#8a93a3","type":"solid","width":1},"xAxis":"Jun"}]`
	if got := jsonOf(path(t, o, "series", 0, "markLine", "data")); got != want {
		t.Errorf("beside a target:\n got %s\nwant %s", got, want)
	}
	if got := jsonOf(path(t, o, "series", 0, "markLine", "lineStyle")); got != `{"color":"#6b7280","type":"dashed","width":2}` {
		t.Errorf("the target's own line: %s", got)
	}

	o = chartOf(optionOf(t, csvIn(weekly, "--slide", "--mark", "2026-01-05=first,2026-01-12=v1.0", "--mark", "2026-01-19/2026-01-26=outage")))
	for what, steps := range map[string][]any{
		"a line's name":       {"series", 0, "markLine", "label", "fontSize"},
		"the first's name":    {"series", 0, "markLine", "data", 0, "label", "fontSize"},
		"a band's name":       {"series", 0, "markArea", "label", "fontSize"},
		"the legend, for one": {"legend", "textStyle", "fontSize"},
	} {
		if got := path(t, o, steps...); got != 15.0 {
			t.Errorf("--slide, %s: %v", what, got)
		}
	}
}

// Where csv writes a number at each bar (--labels) or point (--labels
// all), a mark at one place shades the place and is named over it: its
// line ran through the numbers there, drawn over them, and the server
// warned (t168). The place is the bar's: half the way to each beside it,
// the first from the grid's edge and the last to it (the server cuts a
// band at the first and last dates); a name's whole on an axis of names.
func TestCSVMarksAPlaceWithNumbersAsItsBand(t *testing.T) {
	half := func(a, b string) int64 { return (msOf(a) + msOf(b)) / 2 }
	o := optionOf(t, csvIn(weekly, "--type", "bar", "-y", "linux", "--labels", "--mark", "2026-01-05=first,2026-01-19=v1.0,2026-02-02=last,2026-01-17="))
	want := fmt.Sprintf(`{"data":[[{"name":"first"},{"xAxis":%d}],[{"name":"v1.0","xAxis":%d},{"xAxis":%d}],[{"name":"last","xAxis":%d},{}],[{"xAxis":%d},{"xAxis":%d}]],`+
		`"itemStyle":{"color":"rgba(138,147,163,0.18)"},"label":{"position":"top","show":true},"silent":true}`,
		half("2026-01-05", "2026-01-12"), half("2026-01-12", "2026-01-19"), half("2026-01-19", "2026-01-26"), half("2026-01-26", "2026-02-02"),
		half("2026-01-12", "2026-01-19"), half("2026-01-19", "2026-01-26"))
	if s := path(t, o, "series", 0).(map[string]any); jsonOf(s["markArea"]) != want || s["markLine"] != nil {
		t.Errorf("bars:\n got %s\nwant %s\nline %s", jsonOf(s["markArea"]), want, jsonOf(s["markLine"]))
	}
	// Under --every a date is in its period: the 25th of February is
	// February's, though March's first is nearer.
	months := "day,n\n2026-01-05,1\n2026-01-20,2\n2026-02-03,3\n2026-02-17,4\n2026-03-03,5\n2026-03-17,6\n2026-03-31,7\n"
	o = optionOf(t, csvIn(months, "--every", "month", "--type", "bar", "--labels", "--mark", "2026-02-25=launch"))
	want = fmt.Sprintf(`[[{"name":"launch","xAxis":%d},{"xAxis":%d}]]`, half("2026-01-01", "2026-02-01"), half("2026-02-01", "2026-03-01"))
	if got := jsonOf(path(t, o, "series", 0, "markArea", "data")); got != want {
		t.Errorf("a period's:\n got %s\nwant %s", got, want)
	}
	// On an axis of names, the name's; a band beside it is named over
	// itself too, as the server reads one label for them all.
	o = optionOf(t, csvIn(monthsOf, "--type", "stacked-bars", "--labels", "--mark", "Mar=launch,Apr/May=freeze"))
	if got := jsonOf(path(t, o, "series", 0, "markArea")); got != `{"data":[[{"name":"launch","xAxis":"Mar"},{"xAxis":"Mar"}],[{"name":"freeze","xAxis":"Apr"},{"xAxis":"May"}]],`+
		`"itemStyle":{"color":"rgba(138,147,163,0.18)"},"label":{"position":"top","show":true},"silent":true}` {
		t.Errorf("names: %s", got)
	}
	// A line's every number, and not its last alone, which is past its end.
	for labels, band := range map[string]bool{"all": true, "": false} {
		args := []string{"--mark", "2026-01-19=v1.0", "--labels"}
		if labels != "" {
			args = append(args, labels)
		}
		s := path(t, optionOf(t, csvIn(weekly, args...)), "series", 0).(map[string]any)
		if (s["markArea"] != nil) != band || (s["markLine"] != nil) == band {
			t.Errorf("--labels %s: band %s, line %s", labels, jsonOf(s["markArea"]), jsonOf(s["markLine"]))
		}
	}
	// Each panel has it, the first its name.
	o = chartOf(optionOf(t, csvIn(weekly, "--type", "bar", "--labels", "--split", "--mark", "2026-01-19=v1.0")))
	for n, label := range []string{`{"position":"top","show":true}`, `{"position":"top","show":false}`, `{"position":"top","show":false}`} {
		if got := jsonOf(path(t, o, "series", n, "markArea", "label")); got != label {
			t.Errorf("panel %d: %s", n, got)
		}
	}
}

// An --over file of one's own colours keeps csv's marks.
func TestCSVMarksAreKeptUnderOver(t *testing.T) {
	inTempDir(t, map[string]string{"weekly.csv": weekly, "mine.json": `{"color": ["#111111", "#222222", "#333333"], "series": [{"name": "linux", "lineStyle": {"width": 5}}]}`})
	r := chartshot("csv", "weekly.csv", "--over", "mine.json", "--mark", "2026-01-12=v1.0")
	o := optionOf(t, r)
	if got := jsonOf(path(t, o, "series", 0, "markLine", "data")); got != fmt.Sprintf(`[{"name":"v1.0","xAxis":%d}]`, msOf("2026-01-12")) ||
		path(t, o, "series", 0, "lineStyle", "width") != 5.0 || path(t, o, "color", 0) != "#111111" {
		t.Errorf("%s\n%s", got, r.stderr)
	}
}

func TestCSVMarkMistakes(t *testing.T) {
	const names = "\nthe names along x are Jan, Feb, Mar, Apr, May and Jun; a band is two of them, Jan/Jun=LABEL\n"
	const dates = "\na mark on it is a date as the file writes one, 2026-01-05=LABEL, or two for a band, 2026-01-05/2026-02-02=LABEL\n"
	for _, c := range []struct {
		csv  string
		args []string
		want string
	}{
		{weekly, []string{"--mark", "=v1.0"}, "--mark takes WHEN=LABEL, a date or a name along x and what to write by it, or START/END=LABEL for a band, and was given `=v1.0`"},
		{weekly, []string{"--mark", "2026-01-12=a, =b"}, "and was given ` =b`"},
		{weekly, []string{"--mark", "release=v1.0"}, "--mark names `release`, which is no date, and x is a time axis" + dates},
		{weekly, []string{"--mark", "2026-01-12/soon=v1.0"}, "--mark names `soon`, which is no date, and x is a time axis" + dates},
		{weekly, []string{"--mark", "then/2026-01-12=v1.0"}, "--mark names `then`, which is no date"},
		{weekly, []string{"--mark", "2027-01-01=v2"}, "--mark's 2027-01-01 is not among the dates drawn, 2026-01-05 to 2026-02-02"},
		{weekly, []string{"--mark", "2025-01-01=v0"}, "--mark's 2025-01-01 is not among the dates drawn, 2026-01-05 to 2026-02-02"},
		{weekly, []string{"--mark", "2027-01-01/2027-02-01=later"}, "--mark's band 2027-01-01/2027-02-01 is not among the dates drawn, 2026-01-05 to 2026-02-02"},
		{weekly, []string{"--mark", "2026-01-19/2026-01-12=back"}, "--mark's band 2026-01-19/2026-01-12 ends at or before its start: it is START/END, and one place alone is a line"},
		{weekly, []string{"--mark", "2026-01-19/2026-01-19=none"}, "ends at or before its start"},
		// Found by FuzzCSV: cut to the dates drawn, a band of no width.
		{weekly, []string{"--mark", "2025-12-01/2026-01-05=before"}, "--mark's band 2025-12-01/2026-01-05 is no wider than a line among the dates drawn, 2026-01-05 to 2026-02-02: a band lies between two of them"},
		{weekly, []string{"--mark", "2026-02-02/2026-03-01=after"}, "is no wider than a line among the dates drawn"},
		{"day,n,m\n2026-01-05,1,2\n", []string{"--mark", "1000/2027"}, "--mark's band 1000/2027 is no wider than a line among the dates drawn, 2026-01-05 to 2026-01-05"},
		{monthsOf, []string{"--mark", "Mat=launch"}, "--mark names `Mat`, and no name along x is called that; did you mean `Mar` or `May`?" + names},
		{monthsOf, []string{"--mark", "Mar/Juni=launch"}, "--mark names `Juni`, and no name along x is called that; did you mean `Jun`?" + names},
		{monthsOf, []string{"--mark", "May/Mar=back"}, "--mark's band May/Mar ends at or before its start"},
		{monthsOf, []string{"--type", "pie", "--mark", "Mar=launch"}, "--mark draws a line or a band at a place along x, and a pie has no x axis"},
		{monthsOf, []string{"--type", "bar-horizontal", "--mark", "Mar=launch"}, "--mark draws a line or a band at a place along x, and --type bar-horizontal has its names up the side: --highlight picks out a bar"},
		{"a,b\n1,2\n3,4\n", []string{"--type", "scatter", "--mark", "1=x"}, "--mark takes a date or a name along x, and a scatter's x holds numbers"},
		{weekly, []string{"--type", "sparkline", "-y", "linux", "--mark", "2026-01-12=v1.0"}, "--mark writes a name by its line, and a sparkline is its line alone"},
		{"from,to,n\na,b,2\n", []string{"--type", "sankey", "--mark", "a=x"}, "and a sankey has no x axis"},
		{"q,a\nx,Agree\ny,Disagree\n", []string{"--type", "likert", "--mark", "x=y"}, "and a likert has no x axis"},
	} {
		if r := csvIn(c.csv, c.args...); r.code != exitcode.Usage.Int() || r.stdout != "" || !strings.Contains(r.stderr, c.want) {
			t.Errorf("%q: exit %d, stderr %q; want %q", c.args, r.code, r.stderr, c.want)
		}
	}
}

// A gap the notes speak of is one whose reason --mark writes on the
// chart, and the note says so with the place as the file writes it,
// where the reason went into a subtitle typed by hand. Nothing where
// a mark is given, where the chart takes none, or where the rows go
// into periods or names.
func TestCSVSaysAMarkWritesWhyAGapIsThere(t *testing.T) {
	const wide = "Monat;Umsatz\n01.2026;10\n02.2026;n.v.\n03.2026;12\n"
	const said = "chartshot csv: Umsatz: line 3's n.v. is no value, drawn as a gap\n" +
		"chartshot csv: --mark 02.2026=WORDS writes WORDS at the gap, to say on the chart why it is there\n"
	if r := csvIn(wide); r.code != 0 || !strings.Contains(r.stderr, said) {
		t.Errorf("a line: %+v", r)
	}
	// What it names is taken, and draws at the month.
	r := csvIn(wide, "--mark", "02.2026=no figure")
	if got := jsonOf(path(t, optionOf(t, r), "series", 0, "markLine", "data", 0, "name")); got != `"no figure"` || strings.Contains(r.stderr, "WORDS") {
		t.Errorf("--mark 02.2026: %s, %s", got, r.stderr)
	}
	// A row for each month and region: the place is the row's month.
	long := "Monat;Region;Umsatz\n2026-01;Nord;10\n2026-01;West;11\n2026-02;Nord;12\n2026-02;West;#DIV/0!\n"
	if r := csvIn(long, "--by", "Region", "-y", "Umsatz"); !strings.Contains(r.stderr, "chartshot csv: --mark 2026-02=WORDS writes WORDS at the gap") {
		t.Errorf("a long table: %+v", r)
	}
	// The first of several, across the columns drawn; a name with a space in quotes.
	if r := csvIn("q,a,b\nQ1 2026,1,2\nQ2 2026,3,NA\nQ3 2026,NA,4\n", "--type", "bar"); !strings.Contains(r.stderr, "chartshot csv: --mark 'Q2 2026=WORDS' writes WORDS at the gap") {
		t.Errorf("two columns: %+v", r)
	}
	if r := csvIn("d,a\n2026-01-05,1\n2026-01-06,1O\n2026-01-07,3\n", "--gaps"); !strings.Contains(r.stderr, "chartshot csv: --mark 2026-01-06=WORDS writes") {
		t.Errorf("--gaps: %+v", r)
	}
	for name, args := range map[string][]string{
		"horizontal bars": {"--type", "bar-horizontal"},
		"a pie":           {"--type", "pie"},
		"periods":         {"--every", "year"},
		"a file with no gap, as its notes have none": nil,
	} {
		csv := wide
		if args == nil {
			csv = "Monat;Umsatz\n01.2026;10\n02.2026;11\n"
		}
		if r := csvIn(csv, args...); r.code != 0 || strings.Contains(r.stderr, "WORDS") {
			t.Errorf("%s: %+v", name, r)
		}
	}
	// A place --mark would read as two, or as a band, is not offered.
	if r := csvIn("d,a\n01/2026,1\n02/2026,NA\n", "--type", "bar"); strings.Contains(r.stderr, "WORDS") {
		t.Errorf("a slash: %+v", r)
	}
}

// A mark at a gap that one series has, of several, is drawn on that one
// alone (t182): its line across every region read as an event for all,
// where only West had no figure. On a line chart its words are where
// West's line breaks, halfway between its numbers either side, named
// for West once (t473); in --split's panels, the line in West's alone.
func TestCSVMarksOneSeriesGapOnThatSeries(t *testing.T) {
	const regions = "Monat,Nord,West,Ost\n2026-01,10,20,30\n2026-02,12,,31\n2026-03,14,24,32\n"
	r := csvIn(regions, "--mark", "2026-02=no figure")
	o := optionOf(t, r)
	if got := jsonOf(path(t, o, "series", 1, "markPoint", "data")); got != `[{"coord":[1769904000000,22],"name":"West: no figure","symbolSize":0}]` {
		t.Errorf("West's words: %s", got)
	}
	for words, want := range map[string]string{
		"=west: n/a":    `"name":"west: n/a","symbolSize":0`,
		"=Western Ltd.": `"name":"West: Western Ltd.","symbolSize":0`,
		"":              `"name":"West","symbolSize":10`,
	} {
		if got := jsonOf(path(t, optionOf(t, csvIn(regions, "--mark", "2026-02"+words)), "series", 1, "markPoint", "data", 0)); !strings.Contains(got, want) {
			t.Errorf("%q: %s", words, got)
		}
	}
	for _, n := range []int{0, 2} {
		s := path(t, o, "series", n).(map[string]any)
		if s["markLine"] != nil || s["markPoint"] != nil {
			t.Errorf("series %d is marked: %s", n, jsonOf(s))
		}
	}
	if !strings.Contains(r.stderr, "chartshot csv: --mark 2026-02 is a gap in West alone: drawn there, its words where its line breaks, and not across Nord and Ost\n") {
		t.Errorf("stderr %q", r.stderr)
	}
	// In panels, the line in West's, named there.
	o = chartOf(optionOf(t, csvIn(regions, "--mark", "2026-02=no figure", "--split")))
	if got := jsonOf(path(t, o, "series", 1, "markLine", "data")); !strings.Contains(got, `"name":"no figure"`) || path(t, o, "series", 0, "markLine") != nil || path(t, o, "series", 2, "markLine") != nil {
		t.Errorf("panels: %s", jsonOf(path(t, o, "series")))
	}
	// A gap every series has, or a band, is across them all as before.
	o = optionOf(t, csvIn("Monat,Nord,West\n2026-01,10,20\n2026-02,,\n2026-03,14,24\n", "--mark", "2026-02=closed"))
	if path(t, o, "series", 0, "markLine") == nil || path(t, o, "series", 1, "markPoint") != nil {
		t.Errorf("a gap in all: %s", jsonOf(path(t, o, "series")))
	}
	if o := optionOf(t, csvIn(regions, "--mark", "2026-02/2026-03=freeze")); path(t, o, "series", 0, "markArea") == nil {
		t.Errorf("a band: %s", jsonOf(path(t, o, "series")))
	}
}

// The words of a mark at a gap are written clear of every line, their
// own included, and of the numbers on them: over the gap or under it, as
// near as they fit; and at the plot's ends they run inward (t493). They
// were over the gap whatever ran there, which the server warned of.
func TestCSVMarksAGapClearOfTheLines(t *testing.T) {
	label := func(table string, args ...string) string {
		t.Helper()
		o := chartOf(optionOf(t, csvIn(table, args...)))
		for n := range path(t, o, "series").([]any) {
			if point, ok := path(t, o, "series", n).(map[string]any)["markPoint"]; ok {
				return jsonOf(point.(map[string]any)["data"].([]any)[0].(map[string]any)["label"])
			}
		}
		t.Fatal("no words at the gap")
		return ""
	}
	rows := func(a, b, c string) string {
		return "day,a,b\n2026-01-01," + a + "\n2026-01-02," + b + "\n2026-01-03," + c + "\n"
	}
	for _, c := range []struct{ name, table, mark, want string }{
		{"clear over the gap", rows("50,10", "50,", "50,10"), "2026-01-02=late", "null"},
		{"a line just over it", rows("52,50", "52,", "52,50"), "2026-01-02=late", `{"position":"bottom"}`},
		{"a line through them, the foot below", rows("3,2", "3,", "3,2"), "2026-01-02=late", `{"distance":7}`},
		{"the first place", rows("90,", "90,10", "90,10"), "2026-01-01=late", `{"offset":[16,0]}`},
		{"the last place", rows("90,10", "90,10", "90,"), "2026-01-03=late", `{"offset":[-16,0]}`},
	} {
		if got := label(c.table, "--type", "line", "--mark", c.mark, "--min", "0", "--max", "100"); got != c.want {
			t.Errorf("%s: %s, want %s", c.name, got, c.want)
		}
	}
	// By the axis drawn: 4 is 5 pixels over 2 on one from 1 to 100, and 40
	// on a logarithmic one.
	low := []string{"--type", "line", "--mark", "2026-01-02=late", "--min", "1", "--max", "100"}
	table := rows("4,2", "4,", "4,2")
	if even, log := label(table, low...), label(table, append(low, "--log", "y")...); even == "null" || log != "null" {
		t.Errorf("over 2 by 4: %s, and with --log y %s", even, log)
	}
	// With no room anywhere, they stay over the gap, and stderr says at
	// what size there is some.
	full := "day,a,b,c\n2026-01-01,0,100,50\n2026-01-02,100,0,\n2026-01-03,0,100,50\n2026-01-04,100,0,50\n"
	r := csvIn(full, "--type", "line", "--mark", "2026-01-02=nothing was counted on this day", "-w", "300", "-h", "200")
	if !strings.Contains(r.stderr, "chartshot csv: --mark 2026-01-02: no place by the gap is clear of the lines for its words at 300 by 200: -w ") {
		t.Errorf("no room: %s", r.stderr)
	}
}

// clearOf's words are never in the way of what is taken, nor outside the
// plot, and are the nearest that are not, over their level or under it.
func TestClearOfFindsTheNearestRoom(t *testing.T) {
	r := rand.New(rand.NewPCG(4, 93))
	const size, height = 12.0, 300.0
	fits := func(taken []heights, level float64, distance int, below bool) bool {
		s := wordsSpan(level, float64(distance), below, size)
		return s.foot >= 0 && s.head <= height && !slices.ContainsFunc(taken, func(h heights) bool { return h.head+2 > s.foot && h.foot-2 < s.head })
	}
	for range 2000 {
		level := r.Float64() * height
		var taken []heights
		for range r.IntN(12) {
			foot := r.Float64() * height
			taken = append(taken, heights{foot, foot + r.Float64()*40})
		}
		slices.SortFunc(taken, func(a, b heights) int { return cmp.Compare(a.foot, b.foot) })
		in := slices.Clone(taken)
		distance, below, ok := clearOf(in, level, size, height)
		if ok && !fits(taken, level, distance, below) {
			t.Fatalf("level %.1f among %.1f: %d, below %v is in the way", level, taken, distance, below)
		}
		for d := wordsDistance; d < int(height) && (!ok || d < distance); d++ {
			if fits(taken, level, d, false) || fits(taken, level, d, true) {
				t.Fatalf("level %.1f among %.1f: %d fits, and was given %d, %v", level, taken, d, distance, ok)
			}
		}
	}
}

// A miss's label past the end of a bar that stops just short of the
// target's line was drawn under the line, and the server warned, so csv
// then render --strict failed (t228): it is written inside the bar's
// end, across where it fits and else up the bar. One far short keeps
// its place past the end. Lying along x, inside its right end; and the
// line's own label there reads across, at its top.
func TestCSVTargetWritesANearMissInsideItsBar(t *testing.T) {
	cov := "pkg,coverage\nstore,94.6\nrender,82.3\ncodec,77.1\ncli,36.9\n"
	o := optionOf(t, csvIn(cov, "--target", "80", "--labels", "--unit", "%"))
	if got := jsonOf(path(t, o, "series", 0, "data", 2, "label")); got != `{"align":"right","formatter":"77.1% (-2.9 pts)","position":"insideTop","rotate":90,"show":true,"verticalAlign":"middle"}` {
		t.Errorf("up the bar: %s", got)
	}
	if got := path(t, o, "series", 0, "data", 3, "label", "position"); got != "top" {
		t.Errorf("far short: %v", got)
	}
	// A number alone fits across: one that holds a limit, under --labels
	// all. A miss's, its number and how far, is wider than a bar.
	o = optionOf(t, csvIn("pkg,n\na,94\nb,77\n", "--limit", "80", "--labels", "all"))
	if got := jsonOf(path(t, o, "series", 0, "data", 1, "label")); got != `{"formatter":"77","position":"insideTop","show":true}` {
		t.Errorf("across: %s", got)
	}
	o = optionOf(t, csvIn(cov, "--target", "80", "--labels", "--unit", "%", "--type", "bar-horizontal"))
	if got := path(t, o, "series", 0, "data", 2, "label", "position"); got != "insideRight" {
		t.Errorf("lying: %v", got)
	}
	if got := path(t, o, "series", 0, "markLine", "label", "position"); got != "start" {
		t.Errorf("the line's label lying: %v", got)
	}
	// Under a limit, a bar that holds it just under the line, with its
	// number: --labels all.
	o = optionOf(t, csvIn("pkg,n\na,94.6\nb,79.1\n", "--limit", "80", "--labels", "all"))
	if got := path(t, o, "series", 0, "data", 1, "label", "position"); got != "insideTop" {
		t.Errorf("under a limit: %s", jsonOf(path(t, o, "series", 0, "data")))
	}
}

// Numbers close together are drawn as points on a scale about them, and
// a miss's label just under its target's line was drawn under it, above
// the point, on a slide and at 400 by 300 (t339): it is written below
// the point where above it has no room before the line. A miss far
// under keeps its label above, clear of the axis, and at 600 by 400
// each has room above.
func TestCSVTargetWritesANearMissBelowItsPoint(t *testing.T) {
	const uptime = "day,uptime_pct,target_pct\n2026-11-01,99.98,99.95\n2026-11-02,99.99,99.95\n2026-11-03,99.91,99.95\n" +
		"2026-11-04,100,99.95\n2026-11-05,99.94,99.95\n2026-11-06,99.93,99.95\n2026-11-07,99.97,99.95\n"
	positions := func(size ...string) string {
		o := chartOf(optionOf(t, csvIn(uptime, append([]string{"--target", "target_pct", "--labels"}, size...)...)))
		var at []string
		for _, n := range []int{2, 4, 5} {
			at = append(at, fmt.Sprint(path(t, o, "series", 0, "data", n, "label", "position")))
		}
		return strings.Join(at, " ")
	}
	for size, want := range map[string]string{
		"--slide":        "top bottom top",
		"-w 400 -h 300":  "top bottom top",
		"":               "top top top",
		"-w 1000 -h 500": "top top top",
	} {
		if got := positions(strings.Fields(size)...); got != want {
			t.Errorf("%q: -0.04, -0.01 and -0.02 pts at %s, want %s", size, got, want)
		}
	}
}

// A band of --mark's is added to --limit's, each with its own colour and
// name: a second markArea took the place of --limit's, whose band between
// its numbers went undrawn, exit 0 (t315).
func TestCSVMarksABandBesideALimitsBand(t *testing.T) {
	const days = "d,v\n2026-01-01,5\n2026-01-02,9\n2026-01-03,10\n2026-01-04,4\n2026-01-05,1\n2026-01-06,5\n"
	r := csvIn(days, "--type", "line", "--limit", "2,8", "--mark", "2026-01-04/2026-01-05=outage")
	if n := strings.Count(r.stdout, `"markArea"`); n != 1 {
		t.Errorf("%d markArea keys:\n%s", n, r.stdout)
	}
	o := optionOf(t, r)
	want := fmt.Sprintf(`[[{"yAxis":2},{"yAxis":8}],[{"itemStyle":{"color":"rgba(138,147,163,0.18)"},"label":{"position":"top","show":true},"name":"outage","xAxis":%d},{"xAxis":%d}]]`, msOf("2026-01-04"), msOf("2026-01-05"))
	if got := jsonOf(path(t, o, "series", 0, "markArea", "data")); got != want {
		t.Errorf("the bands:\n got %s\nwant %s", got, want)
	}
	// The limit's band keeps its own colour, and --slide's name is as
	// large as a band's of its own.
	if got := path(t, o, "series", 0, "markArea", "itemStyle", "color"); got != "rgba(107,114,128,0.12)" {
		t.Errorf("the limit's colour: %v", got)
	}
	o = chartOf(optionOf(t, csvIn(days, "--type", "line", "--limit", "2,8", "--mark", "2026-01-04/2026-01-05=outage", "--slide")))
	if got := path(t, o, "series", 0, "markArea", "data", 1, 0, "label", "fontSize"); got != 15.0 {
		t.Errorf("--slide: %v", got)
	}
}

// Marks' names over the plot that would run into each other are written
// a row apart, the plot lower by a row for each past the first, and a
// row lower under a subtitle; a candle's mark is drawn under it (t420).
// Two marks 25 days apart wrote '17 Sep: 7,91412 Oct: step up', the
// server warned, and hideOverlap would leave out one asked for.
func TestCSVMarksNamesKeepClearOfEachOtherAndTheTitle(t *testing.T) {
	var b strings.Builder
	b.WriteString("day,n\n")
	start := time.Date(2025, 11, 1, 0, 0, 0, 0, time.UTC)
	for d := range 365 {
		fmt.Fprintf(&b, "%s,%d\n", start.AddDate(0, 0, d).Format("2006-01-02"), 100+d%7)
	}
	year := b.String()
	o := optionOf(t, csvIn(year, "--mark", "2026-09-17=17 Sep: 7,914", "--mark", "2026-10-12=12 Oct: step up"))
	if got := jsonOf(path(t, o, "series", 0, "markLine", "data", 1, "label")); got != `{"distance":21,"formatter":"{b}","position":"end"}` {
		t.Errorf("the second's name: %s", got)
	}
	if got := jsonOf(path(t, o, "series", 0, "markLine", "data", 0)); strings.Contains(got, "label") {
		t.Errorf("the first's name: %s", got)
	}
	if got := path(t, o, "grid", "top"); got != 52.0+16 {
		t.Errorf("the plot's top: %v", got)
	}
	// Far apart, one row, and the plot where it was.
	o = optionOf(t, csvIn(year, "--mark", "2026-01-17=one", "--mark", "2026-10-12=two"))
	if got := path(t, o, "grid", "top"); got != 52.0 || strings.Contains(jsonOf(path(t, o, "series", 0, "markLine", "data")), "distance") {
		t.Errorf("far apart: top %v, %s", got, jsonOf(path(t, o, "series", 0, "markLine", "data")))
	}
	// Under a subtitle, a row lower than the subtitle puts it; none
	// without a mark's name.
	o = optionOf(t, csvIn(year, "--mark", "2026-02-11=Results", "--title", "ACME", "--subtitle", "Below its high"))
	if got := path(t, o, "grid", "top"); got != 52.0+18+16 {
		t.Errorf("under a subtitle: %v", got)
	}
	o = optionOf(t, csvIn(year, "--title", "ACME", "--subtitle", "Below its high"))
	if got := path(t, o, "grid", "top"); got != 52.0+18 {
		t.Errorf("a subtitle and no mark: %v", got)
	}
	// A candle's mark is under the candle, not down its wick.
	o = optionOf(t, csvIn(brokerExport, "--type", "candlestick", "--mark", "2026-03-05=results"))
	if got := path(t, o, "series", 0, "markLine", "z"); got != 1.0 {
		t.Errorf("a candle's mark's z: %v", got)
	}
}
