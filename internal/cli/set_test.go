package cli

import (
	"encoding/json"
	"strings"
	"testing"
)

const setCSV = "month,free,pro\nJan,1210,184\nFeb,1342,201\nMar,1503,233\n"

// --set puts a key into the option csv made, and what is written is
// spaced as csv writes it: only the set keys differ (t260).
func TestCSVSetPutsKeysIntoTheOption(t *testing.T) {
	plain := csvIn(setCSV)
	r := csvIn(setCSV, "--set", "series[].smooth=true", "--set", "series[pro].lineStyle.width=4", "--set", "grid.top=80",
		"--set", `color=["#111", "#e33"]`, "--set", "title.text=Signups", "--set", "xAxis.axisLabel.rotate=30")
	if r.code != 0 {
		t.Fatalf("%+v", r)
	}
	for _, want := range []string{
		`{"name": "free", "type": "line", "showSymbol": true, "showAllSymbol": true, "lineStyle": {"width": 3}, "data": [1210,1342,1503], "smooth": true}`,
		`{"name": "pro", "type": "line", "showSymbol": true, "showAllSymbol": true, "lineStyle": {"width": 4}, "data": [184,201,233], "smooth": true}`,
		`"top": 80,`,
		`"color": ["#111", "#e33"]`,
		`"title": {"text": "Signups"}`,
		`"data": ["Jan","Feb","Mar"], "axisLabel": {"rotate": 30}}`,
	} {
		if !strings.Contains(r.stdout, want) {
			t.Errorf("the option lacks %s:\n%s", want, r.stdout)
		}
	}
	// A key set to what it holds changes nothing.
	if same := csvIn(setCSV, "--set", "series[0].name=free", "--set", "grid[].top=52"); same.stdout != plain.stdout {
		t.Errorf("a key set to its own value changed the option:\n%s\nwas\n%s", same.stdout, plain.stdout)
	}
}

// A value is JSON where the whole of it reads as JSON, and else the text.
func TestSetValueIsJSONOrText(t *testing.T) {
	for given, want := range map[string]string{
		"a=26":            `"a": 26`,
		"a=1.50":          `"a": 1.50`,
		"a=true":          `"a": true`,
		"a=null":          `"a": null`,
		`a="2026"`:        `"a": "2026"`,
		"a=Sales by week": `"a": "Sales by week"`,
		"a=":              `"a": ""`,
		"a=#075fc9":       `"a": "#075fc9"`,
		"a=1 2":           `"a": "1 2"`,
		`a={"b": [1, 2]}`: `"a": {"b": [1, 2]}`,
		"a=x=y":           `"a": "x=y"`,
		"a.b.c=1":         `"a": {"b": {"c": 1}}`,
	} {
		if r := csvIn(setCSV, "--set", given); r.code != 0 || !strings.Contains(r.stdout, want) {
			t.Errorf("--set %s: want %s in\n%s%s", given, want, r.stdout, r.stderr)
		}
	}
}

// A number in brackets is a place in the list, or a series' name where it
// is no place; and where it is one's place and another's name, neither is
// taken for the other (t580). A name may have brackets and an = in it.
func TestSetOfASeriesNamedByANumber(t *testing.T) {
	const quarters, years = "q,1,2,3\na,5,6,7\nb,8,9,1\n", "m,2023,2024,2025\na,5,6,7\nb,8,9,1\n"
	for _, tc := range []struct{ csv, given, named string }{
		{quarters, "series.2.id=here", "3"},
		{quarters, "series.1.id=here", "2"},
		{quarters, "series[3].id=here", "3"},
		{quarters, "series[0].id=here", "1"},
		{years, "series[2024].id=here", "2024"},
		{years, "series[2].id=here", "2025"},
		{"q,0,1\na,5,6\nb,8,9\n", "series[1].id=here", "1"},
		{"q,a=b,c [ms]\na,5,6\nb,8,9\n", "series[a=b].id=here", "a=b"},
		{"q,a=b,c [ms]\na,5,6\nb,8,9\n", "series[c [ms]].id=here", "c [ms]"},
	} {
		r := csvIn(tc.csv, "--type", "line", "--set", tc.given)
		var o struct {
			Series []struct{ Name, ID string }
		}
		if err := json.Unmarshal([]byte(r.stdout), &o); err != nil || r.code != 0 {
			t.Errorf("--set %s: %v, %+v", tc.given, err, r)
		}
		for _, s := range o.Series {
			if (s.ID == "here") != (s.Name == tc.named) {
				t.Errorf("--set %s: %+v, want it on %s alone", tc.given, o.Series, tc.named)
			}
		}
	}
	r := csvIn(quarters, "--type", "line", "--set", "series[2].color=red")
	if want := "series[2] is the entry numbered 2 from 0, `3`, and the one named `2`, numbered 1: series.2 or series.1 says which"; r.code != exitUsage || !strings.Contains(r.stderr, want) {
		t.Errorf("want %s: %+v", want, r)
	}
	if r := csvIn(years, "--type", "line", "--set", "series[2026].x=1"); r.code != exitUsage || !strings.Contains(r.stderr, "series has 3, numbered from 0, and none numbered 2026 or named that: its names are 2023, 2024 and 2025") {
		t.Errorf("%+v", r)
	}
}

func TestSetMistakes(t *testing.T) {
	for given, want := range map[string]string{
		"bad":              "--set takes PATH=VALUE, as title.text=Sales or series.0.smooth=true, and was given `bad`",
		"=1":               "--set takes PATH=VALUE",
		".a=1":             "--set .a=1: a dot in the path has no key by it",
		"a..b=1":           "a dot in the path has no key by it",
		"a[=1":             "a [ in the path is not closed",
		"[0].a=1":          "the path begins with a key of the option, as series[0]",
		"series.2.x=1":     "--set series[2].x: series has 2, numbered from 0, and none numbered 2",
		"series[team].x=1": "series has no entry named `team`: its names are free and pro",
		"series.smooth=1":  "series is a list of 2, and smooth is a key: series[].smooth sets it in each, series[0].smooth in the first",
		"nope[0].a=1":      "the option has no nope, and [0] takes an entry of a list it has: it has legend, grid, xAxis, yAxis, series and aria",
		"grid.top[0]=1":    "grid.top is a number, and [0] takes an entry of a list",
		"grid.top.x=1":     "grid.top is a number, not an object, and has no key x: set grid.top itself",
	} {
		r := csvIn(setCSV, "--set", given)
		if r.code != exitUsage || r.stdout != "" || !strings.Contains(r.stderr, want) {
			t.Errorf("--set %s: exit %d, stderr %q; want %q", given, r.code, r.stderr, want)
		}
	}
}

// The body csv writes keeps its settings beside the option, and -d's
// files each take the key.
func TestCSVSetInABodyAndInEachFile(t *testing.T) {
	r := csvIn(setCSV, "--split", "-w", "700", "--set", "grid[].top=118", "--set", "xAxis[1].axisLabel.rotate=30")
	if r.code != 0 || strings.Count(r.stdout, `"top": 118`) != 2 || !strings.Contains(r.stdout, `"axisLabel": {"rotate": 30}`) ||
		!strings.Contains(r.stdout, "\"width\": 700,\n  \"height\": 500\n}\n") || !strings.HasPrefix(r.stdout, "{\n  \"option\": {\n") {
		t.Fatalf("%+v", r)
	}
	inTempDir(t, map[string]string{"signups.csv": setCSV})
	if r := chartshot("csv", "signups.csv", "--type", "sparkline", "-d", "tiles", "--set", "series[0].lineStyle.width=5"); r.code != 0 {
		t.Fatalf("%+v", r)
	}
	for _, name := range []string{"tiles/free.json", "tiles/pro.json"} {
		if !strings.Contains(readString(t, name), `"width": 5`) {
			t.Errorf("%s lacks the key:\n%s", name, readString(t, name))
		}
	}
}

// render, validate and url put the key into a file's option before it is
// sent, a body's too, and a diagram has none.
func TestSetOnAFilesOption(t *testing.T) {
	inTempDir(t, map[string]string{
		"option.json": bars,
		"body.json":   `{"option": ` + bars + `, "width": 300}`,
		"flow.mmd":    "flowchart LR\n  a --> b\n",
	})
	srv := serveRecorded(t, "render_clean")
	if r := srv.chartshot("render", "option.json", "--set", "series[0].name=Units", "--set", "title.text=Sold", "-o", "a.png"); r.code != 0 {
		t.Fatalf("%+v", r)
	}
	if r := srv.chartshot("render", "body.json", "--set", "yAxis.max=5", "-o", "b.png"); r.code != 0 {
		t.Fatalf("%+v", r)
	}
	sent := srv.requests()
	if !strings.Contains(sent[0].body, `"series":[{"type":"bar","data":[3,1,2],"name":"Units"}],"title":{"text":"Sold"}}`) {
		t.Errorf("render sent %s", sent[0].body)
	}
	if !strings.Contains(sent[1].body, `"yAxis":{"max":5}`) || !strings.Contains(sent[1].body, `"width":300`) {
		t.Errorf("render of a body sent %s", sent[1].body)
	}
	val := serveRecorded(t, "validate_clean")
	if r := val.chartshot("validate", "option.json", "--set", "series[0].stack=all"); r.code != 0 || !strings.Contains(val.requests()[0].body, `"stack":"all"`) {
		t.Errorf("validate: %+v, sent %+v", r, val.requests())
	}
	if r := chartshot("url", "option.json", "--set", "title.text=Hi there"); r.code != 0 || !strings.Contains(r.stdout, "Hi%20there") {
		t.Errorf("url: %+v", r)
	}
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"render", "option.json", "--set", "series[4].x=1", "-o", "c.png"}, "chartshot render: --set series[4].x: series has 1, numbered from 0, and none numbered 4, in option.json"},
		{[]string{"validate", "option.json", "--set", "nonsense"}, "--set takes PATH=VALUE"},
		{[]string{"render", "flow.mmd", "--set", "a=1"}, "--set puts a key into a chart's option, and flow.mmd is a diagram, whose source is its own"},
	} {
		r := serveRecorded(t, "render_clean").chartshot(c.args...)
		if r.code != exitUsage || !strings.Contains(r.stderr, c.want) {
			t.Errorf("%q: exit %d, stderr %q; want %q", c.args, r.code, r.stderr, c.want)
		}
	}
	if got := filesIn(t); len(got) != 5 {
		t.Errorf("the directory holds %q", got)
	}
}
