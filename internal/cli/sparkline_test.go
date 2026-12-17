package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// A sparkline is one column's line alone, as the sparkline example draws
// one: no axis, a scale about its numbers, a dot on its last, and room
// at its foot for the mark; its file carries the size it is laid out for
// (t127: each took a script to make).
func TestCSVDrawsASparkline(t *testing.T) {
	r := csvIn(signupsCSV, "--type", "sparkline", "-y", "pro")
	body := optionOf(t, r)
	if body["width"] != 240.0 || body["height"] != 60.0 || len(body) != 3 {
		t.Errorf("the file: %s", r.stdout)
	}
	o := chartOf(body)
	for key, want := range map[string]string{
		"grid":  `{"bottom":17,"left":4,"right":8,"top":6}`,
		"xAxis": `{"boundaryGap":false,"show":false,"type":"category"}`,
		"yAxis": `{"scale":true,"show":false,"type":"value"}`,
		"series": `[{"data":[184,201,233],"lineStyle":{"width":2},` +
			`"markPoint":{"data":[{"coord":[2,233]}],"label":{"show":false},"symbol":"circle","symbolSize":6},` +
			`"name":"pro","symbol":"none","type":"line"}]`,
		// What it shows, for its alternative text, which the engine
		// draws nothing of (t206).
		"aria": `{"enabled":true,"label":{"description":"pro by month, Jan to Mar: between 184 and 233, the last 233"}}`,
	} {
		if got := jsonOf(o[key]); got != want {
			t.Errorf("%s: %s, want %s", key, got, want)
		}
	}
	if len(o) != 5 {
		t.Errorf("more than the line: %s", jsonOf(o))
	}
	if !strings.HasPrefix(r.stderr, "chartshot csv: sparkline of pro by month (labels), 3 rows\n") ||
		!strings.Contains(r.stderr, "laid out for 240 by 60, which the file carries") ||
		!strings.Contains(r.stderr, "the 17 pixels at its foot are kept clear") {
		t.Errorf("stderr %q", r.stderr)
	}
	// -w or -h gives another size, and the other stays the sparkline's.
	body = optionOf(t, csvIn(signupsCSV, "--type", "sparkline", "-y", "pro", "-w", "200"))
	if body["width"] != 200.0 || body["height"] != 60.0 {
		t.Errorf("-w 200: %v by %v", body["width"], body["height"])
	}
	// --json's option is the option, and its settings the size.
	var asked struct {
		Option, Settings json.RawMessage
	}
	r = csvIn(signupsCSV, "--type", "sparkline", "-y", "pro", "--json")
	if err := json.Unmarshal([]byte(r.stdout), &asked); err != nil || !strings.HasPrefix(string(asked.Option), `{"grid"`) ||
		string(asked.Settings) != `{"width":240,"height":60}` {
		t.Errorf("--json: %v %s", err, r.stdout)
	}
	// --unit is taken, and said in the description alone: a file whose
	// cells name no unit had sparklines whose alternative text said none,
	// and --unit was refused (t350). The line is the same.
	unit := chartOf(optionOf(t, csvIn(signupsCSV, "--type", "sparkline", "-y", "pro", "--unit", "{value} users")))
	if got := jsonOf(unit["aria"]); got != `{"enabled":true,"label":{"description":"pro by month, Jan to Mar: between 184 users and 233 users, the last 233 users"}}` {
		t.Errorf("--unit: %s", got)
	}
	if jsonOf(unit["series"]) != jsonOf(o["series"]) || jsonOf(unit["yAxis"]) != jsonOf(o["yAxis"]) {
		t.Errorf("--unit drew something: %s", jsonOf(unit))
	}
}

// The foot is what keeps the mark at the bottom right of a tile whose
// line ends there with its dot, at one pixel a unit: each least foot
// measured on the server (t393), but at 1920 by 1080, where 30 was
// enough and the room is the rule's, never less. A flat 20 moved the
// mark at 330 wide, and took a third of a 60 px tile under 270.
func TestTheFootIsWhatTheMarkNeeds(t *testing.T) {
	for _, c := range []struct{ width, height, foot int }{
		{120, 60, 17}, {200, 60, 17}, {240, 60, 17}, {269, 60, 17}, {270, 60, 19},
		{300, 60, 20}, {329, 60, 20}, {330, 60, 22}, {600, 60, 22}, {1000, 60, 22},
		{800, 800, 22}, {1200, 600, 24}, {1920, 1080, 36},
	} {
		if got := markFoot(c.width, c.height); got != c.foot {
			t.Errorf("%d by %d: %d, want %d", c.width, c.height, got, c.foot)
		}
	}
	r := csvIn(signupsCSV, "--type", "sparkline", "-y", "pro", "-w", "330")
	if got := jsonOf(path(t, chartOf(optionOf(t, r)), "grid", "bottom")); got != "22" || !strings.Contains(r.stderr, "the 22 pixels at its foot") {
		t.Errorf("-w 330: %s, %q", got, r.stderr)
	}
}

// Dates are spaced by time, on a time axis that is not shown, and the dot
// is on the last number there is: a gap after it is no number.
func TestCSVSpacesASparklinesDatesByTime(t *testing.T) {
	r := csvIn("day,n\n2026-01-01,5\n2026-01-02,7\n2026-01-09,6\n2026-01-10,\n", "--type", "sparkline")
	o := chartOf(optionOf(t, r))
	if got := jsonOf(path(t, o, "xAxis")); got != `{"show":false,"type":"time"}` {
		t.Errorf("xAxis: %s", got)
	}
	if got := jsonOf(datesOf(path(t, o, "series", 0, "data"))); got != `["2026-01-01","2026-01-02","2026-01-09","2026-01-10"]` {
		t.Errorf("dates: %s", got)
	}
	if got := jsonOf(numbersOf(path(t, o, "series", 0, "data"))); got != `[5,7,6,null]` {
		t.Errorf("numbers: %s", got)
	}
	if got := jsonOf(path(t, o, "series", 0, "markPoint", "data", 0, "coord")); got != `[1767916800000,6]` {
		t.Errorf("the dot: %s", got)
	}
	if !strings.HasPrefix(r.stderr, "chartshot csv: sparkline of n by day (dates, on a time axis), 4 rows\n") {
		t.Errorf("stderr %q", r.stderr)
	}
	// A column of gaps alone has no dot, and --every's periods are drawn
	// as any dates are.
	o = chartOf(optionOf(t, csvIn(days("2026-01-05", 14), "--type", "sparkline", "-y", "visits", "--every", "week")))
	if got := jsonOf(path(t, o, "series", 0, "data")); got != `[[1767571200000,28],[1768176000000,77]]` {
		t.Errorf("weeks: %s", got)
	}
}

// -d writes a sparkline for each column into its directory, each named
// as its column, and stdout is their paths; without it several columns
// are refused, as a pie's are.
func TestCSVWritesASparklineAColumn(t *testing.T) {
	inTempDir(t, map[string]string{"signups.csv": signupsCSV})
	r := runCSV("signups.csv", "--type", "sparkline", "-d", "tiles/row")
	want := []string{filepath.Join("tiles", "row", "free.json"), filepath.Join("tiles", "row", "pro.json"), filepath.Join("tiles", "row", "team.json")}
	if r.code != exitOK || r.stdout != strings.Join(want, "\n")+"\n" ||
		!strings.HasPrefix(r.stderr, "chartshot csv: sparkline of free, pro, team by month (labels), 3 rows\n") {
		t.Fatalf("exit %d, stdout %q, stderr %q", r.code, r.stdout, r.stderr)
	}
	for n, name := range want {
		data, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		var body map[string]any
		if err := json.Unmarshal(data, &body); err != nil {
			t.Fatalf("%s: %v\n%s", name, err, data)
		}
		series, _ := chartOf(body)["series"].([]any)
		if len(series) != 1 || path(t, series[0], "name") != []string{"free", "pro", "team"}[n] || body["width"] != 240.0 || body["height"] != 60.0 {
			t.Errorf("%s: %s", name, data)
		}
	}
	if got := jsonOf(path(t, chartOf(fileJSON(t, want[2])), "series", 0, "data")); got != `[22,25,31]` {
		t.Errorf("team: %s", got)
	}
	// --json lists them as its outputs, and holds no option.
	var asked struct {
		Outputs []struct{ Path, Format string }
		Option  json.RawMessage
	}
	r = runCSV("signups.csv", "--type", "sparkline", "-d", "tiles/row", "-y", "team,pro", "--json")
	if err := json.Unmarshal([]byte(r.stdout), &asked); err != nil || len(asked.Outputs) != 2 || asked.Option != nil ||
		asked.Outputs[0].Path != want[2] || asked.Outputs[1].Path != want[1] || asked.Outputs[0].Format != "json" {
		t.Errorf("--json: %v %s", err, r.stdout)
	}
	// One column is a file too, with -d.
	if r := runCSV("signups.csv", "--type", "sparkline", "-d", "one", "-y", "pro"); r.code != exitOK || r.stdout != filepath.Join("one", "pro.json")+"\n" {
		t.Errorf("one column: exit %d, %q", r.code, r.stdout)
	}
}

func TestCSVSparklineMistakes(t *testing.T) {
	inTempDir(t, map[string]string{"signups.csv": signupsCSV})
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"--type", "sparkline"}, "a sparkline draws one column, and 3 are to be drawn (free, pro, team): -d DIR writes one for each into DIR, or give -y one of them"},
		{[]string{"-d", "tiles"}, "-d writes a sparkline or a number tile for each column into a directory, and --type is neither sparkline nor number"},
		{[]string{"--type", "sparkline", "-d", "tiles", "-o", "x.json"}, "-o names the one file written, and -d a directory for a file a column: give one of them"},
		{[]string{"--type", "sparkline", "-d", "tiles", "--title", "Signups"}, "--title is not a sparkline's: it is the line alone, with no title, axis, legend or label"},
		{[]string{"--type", "sparkline", "-y", "pro", "--labels"}, "--labels is not a sparkline's"},
		{[]string{"--type", "sparkline", "-y", "pro", "--highlight", "pro"}, "--highlight is not a sparkline's"},
		{[]string{"--type", "sparkline", "-y", "pro", "--target", "200"}, "--target and --limit draw bars against a line"},
		{[]string{"--type", "sparkline", "-y", "pro", "--split"}, "--split is not a sparkline's"},
	} {
		r := runCSV(append([]string{"signups.csv"}, c.args...)...)
		if r.code != exitUsage || r.stdout != "" || !strings.Contains(r.stderr, c.want) {
			t.Errorf("%q: exit %d, stdout %q, stderr %q; want exit %d and %q", c.args, r.code, r.stdout, r.stderr, exitUsage, c.want)
		}
	}
	if _, err := os.Stat("tiles"); err == nil {
		t.Errorf("a call refused made -d's directory")
	}
	// A directory that cannot be made is a file's failure, and says which.
	if err := os.WriteFile("taken", nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if r := runCSV("signups.csv", "--type", "sparkline", "-d", filepath.Join("taken", "tiles")); r.code == exitOK || r.code == exitUsage || !strings.Contains(r.stderr, "taken") {
		t.Errorf("-d under a file: exit %d, stderr %q", r.code, r.stderr)
	}
}

// A file is named as its column, less what a path or a shell would read
// as more than a name; two columns never share one.
func TestFileNames(t *testing.T) {
	got := fileNames([]string{"gateway", "p95 (ms)", "a/b", "A/B", "../etc", "..", "", "con", "NUL.x", "Umsätze €", "a-b", "a b", "a-b-2"})
	want := []string{"gateway", "p95-ms", "a-b", "A-B-2", "etc", "column", "column-2", "column-con", "column-NUL.x", "Umsätze", "a-b-3", "a-b-4", "a-b-2-2"}
	if !slices.Equal(got, want) {
		t.Errorf("fileNames:\n got %q\nwant %q", got, want)
	}
}

// runCSV runs csv with args, its file among them.
func runCSV(args ...string) result {
	return chartshot(append([]string{"csv"}, args...)...)
}

// fileJSON is the JSON object a file holds.
func fileJSON(t *testing.T, name string) map[string]any {
	t.Helper()
	data, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	var o map[string]any
	if err := json.Unmarshal(data, &o); err != nil {
		t.Fatalf("%s: %v\n%s", name, err, data)
	}
	return o
}
