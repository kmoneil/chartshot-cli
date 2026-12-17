package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kmoneil/chartshot-cli/internal/api"
	"github.com/kmoneil/chartshot-cli/internal/api/apitest"
)

// recordedText is what a recording of a chart drawn as text holds.
func recordedText(t *testing.T, name string) api.Answer {
	t.Helper()
	var a api.Answer
	if err := json.Unmarshal(apitest.Load(t, name).Body, &a); err != nil || a.Text == "" {
		t.Fatalf("%s holds no text: %v", name, err)
	}
	return a
}

// --txt draws a chart as text (t187), as it does a diagram: to stdout
// with no -o, from a file and from stdin, with the text form's options
// in the body; to -o's .txt, which names the format alone; and under
// --json in the object, its size in columns and rows.
func TestRenderTxtPrintsTheChart(t *testing.T) {
	inTempDir(t, map[string]string{"bars.json": bars})
	srv := serveRecorded(t, "render_txt")
	text := recordedText(t, "render_txt").Text
	if r := srv.chartshot("render", "bars.json", "--txt", "--cols", "40", "--rows", "13", "--ascii"); r != (result{0, text, ""}) {
		t.Errorf("%+v", r)
	}
	if body := srv.requests()[0].body; body != `{"option":`+bars+`,"format":"txt","columns":40,"rows":13,"ascii":true}` {
		t.Errorf("sent %s", body)
	}
	if r := srv.chartshotAt(t.Context(), bars, "render", "-", "--txt"); r != (result{0, text, ""}) {
		t.Errorf("stdin: %+v", r)
	}
	for _, argv := range [][]string{{"render", "bars.json", "--txt", "-o", "bars.txt"}, {"render", "bars.json", "-o", "bars.txt"}} {
		if r := srv.chartshot(argv...); r != (result{0, "bars.txt\n", ""}) {
			t.Errorf("%v: %+v", argv, r)
		} else if got, _ := os.ReadFile("bars.txt"); string(got) != text {
			t.Errorf("%v: bars.txt holds %q", argv, got)
		}
	}
	o := parseObject(t, "render --txt --json", srv.chartshot("render", "bars.json", "--txt", "--json"))
	var got struct {
		Chart   string
		Outputs []struct {
			Path, Format  string
			Columns, Rows int
		}
	}
	if err := json.Unmarshal([]byte(o.raw), &got); err != nil || got.Chart != text || len(got.Outputs) != 0 {
		t.Errorf("chart %q, outputs %v: %v", got.Chart, got.Outputs, err)
	}
	o = parseObject(t, "render -o bars.txt --json", srv.chartshot("render", "bars.json", "-o", "bars.txt", "--json"))
	if err := json.Unmarshal([]byte(o.raw), &got); err != nil || len(got.Outputs) != 1 ||
		got.Outputs[0].Format != "txt" || got.Outputs[0].Columns != 40 || got.Outputs[0].Rows != 13 {
		t.Errorf("outputs %+v: %v", got.Outputs, err)
	}
}

// --ansi is the chart as text in colour, to stdout or -o's .ansi: its
// columns and rows are sent, and ascii never, which is plain text's.
func TestRenderAnsiPrintsTheChartInColour(t *testing.T) {
	inTempDir(t, map[string]string{"bars.json": bars, "body.json": `{"option":` + bars + `,"ascii":true}`})
	srv := serveRecorded(t, "render_ansi")
	text := recordedText(t, "render_ansi").Text
	if !strings.Contains(text, "\x1b[") {
		t.Fatalf("render_ansi holds no escapes: %q", text)
	}
	if r := srv.chartshot("render", "bars.json", "--ansi", "--cols", "40", "--rows", "10"); r != (result{0, text, ""}) {
		t.Errorf("%+v", r)
	}
	if body := srv.requests()[0].body; !strings.HasSuffix(body, `,"format":"ansi","columns":40,"rows":10}`) {
		t.Errorf("sent %s", body)
	}
	if r := srv.chartshot("render", "bars.json", "-o", "bars.ansi"); r != (result{0, "bars.ansi\n", ""}) {
		t.Errorf("-o: %+v", r)
	} else if got, _ := os.ReadFile("bars.ansi"); string(got) != text {
		t.Errorf("bars.ansi holds %q", got)
	}
	// A body's ascii is plain text's, and no reason to refuse colour.
	if r := srv.chartshot("render", "body.json", "--ansi"); r.code != 0 || strings.Contains(srv.requests()[2].body, "ascii") {
		t.Errorf("a body's ascii: %+v, sent %s", r, srv.requests()[2].body)
	}
}

// A body's columns, rows and ascii are the server's body's (t136), used
// where no flag gives them, and a flag wins.
func TestRenderTxtTakesTheBodysTextSettings(t *testing.T) {
	inTempDir(t, map[string]string{"body.json": `{"option":` + bars + `,"columns":60,"rows":20,"ascii":true}`})
	srv := serveRecorded(t, "render_txt")
	for argv, want := range map[string]string{
		"render body.json --txt":           `,"format":"txt","columns":60,"rows":20,"ascii":true}`,
		"render body.json --txt --cols 40": `,"format":"txt","columns":40,"rows":20,"ascii":true}`,
		"render body.json -o body.png":     `,"format":"png"}`,
	} {
		before := len(srv.requests())
		srv.chartshot(strings.Fields(argv)...)
		if sent := srv.requests(); len(sent) != before+1 || !strings.HasSuffix(sent[before].body, want) {
			t.Errorf("%s: sent %v, want a body ending %s", argv, sent[before:], want)
		}
	}
	if _, bad := asBody([]byte(`{"option":{},"columns":"wide"}`), "f.json"); bad == nil ||
		bad.Error.Detail != "f.json's columns is a whole number of columns, and was \"wide\"" {
		t.Errorf("%+v", bad)
	}
}

// Several charts as text are drawn into -d's directory, each named as
// its input with .txt.
func TestRenderDrawsSeveralChartsAsText(t *testing.T) {
	inTempDir(t, map[string]string{"a.json": bars, "b.json": bars})
	srv := serveRecorded(t, "render_txt")
	text := recordedText(t, "render_txt").Text
	r := srv.chartshot("render", "a.json", "b.json", "-d", "out", "--txt")
	// The paths are this system's: out\a.txt on Windows.
	a, b := filepath.Join("out", "a.txt"), filepath.Join("out", "b.txt")
	if r.code != 0 || r.stdout != a+"\n"+b+"\n" {
		t.Errorf("%+v", r)
	}
	for _, name := range []string{a, b} {
		if got, _ := os.ReadFile(name); string(got) != text {
			t.Errorf("%s holds %q", name, got)
		}
	}
}

// validate --txt asks of the chart as text is drawn, at --cols: labels
// turned are left out of text, and it says so.
func TestValidateTxtChecksTheChartAsText(t *testing.T) {
	inTempDir(t, map[string]string{"bars.json": bars})
	srv := serveRecorded(t, "validate_txt")
	r := srv.chartshot("validate", "bars.json", "--txt", "--cols", "60")
	if r.code != 4 || r.stdout != "ok, 1 warning\n" || !strings.Contains(r.stderr, "are turned, and text output prints level text only") {
		t.Errorf("%+v", r)
	}
	if body := srv.requests()[0].body; !strings.HasSuffix(body, `,"format":"txt","columns":60}`) {
		t.Errorf("sent %s", body)
	}
	if srv.chartshot("validate", "bars.json", "--ansi"); !strings.HasSuffix(srv.requests()[1].body, `,"format":"ansi"}`) {
		t.Errorf("--ansi sent %s", srv.requests()[1].body)
	}
}

// url --txt links to the chart as text, with its columns, rows and
// ASCII, and no pixel ratio, which text does not read; --ansi to it in
// colour. Each is checked as text first.
func TestURLLinksToAChartAsText(t *testing.T) {
	inTempDir(t, map[string]string{"bars.json": bars})
	srv := serveRecorded(t, "validate_clean")
	c := "c=" + api.QueryEscape(string(api.Compact([]byte(bars))))
	// In this order, as the first request is read below: a map's would
	// change from run to run.
	for _, tc := range []struct{ argv, want string }{
		{"url bars.json --txt --cols 60 --rows 20 --ascii --dpr 2", srv.url + "/v1/chart.txt?w=600&h=400&cols=60&rows=20&ascii=1&" + c + "\n"},
		{"url bars.json --ansi --theme dark", srv.url + "/v1/chart.txt?f=ansi&w=600&h=400&theme=dark&" + c + "\n"},
	} {
		if r := srv.chartshot(strings.Fields(tc.argv)...); r != (result{0, tc.want, ""}) {
			t.Errorf("%s: %+v\nwant %s", tc.argv, r, tc.want)
		}
	}
	if body := srv.requests()[0].body; !strings.Contains(body, `"format":"txt","columns":60,"rows":20,"ascii":true}`) {
		t.Errorf("checked with %s", body)
	}
}

// render_chart with format txt answers the chart as text and a note of
// its size, as the server's own tool does; validate_chart takes the
// format too; and neither takes an SVG or text in colour.
func TestTheChartToolsDrawText(t *testing.T) {
	text := recordedText(t, "render_txt")
	srv := serveRecorded(t, "render_txt", "validate_txt")
	c := startMCP(t, srv.url)
	c.ask("initialize", `{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"t","version":"0"}}`)
	content, isError := c.call("render_chart", `{"option":`+bars+`,"format":"txt","columns":40}`)
	if isError || len(content) != 2 || content[0]["text"] != text.Text ||
		content[1]["text"] != "drawn as text, 40 columns by 13 rows, with nothing to warn about\n"+textHint {
		t.Errorf("render_chart: %v %v", isError, content)
	}
	content, isError = c.call("validate_chart", `{"option":`+bars+`,"format":"txt","rows":20}`)
	if said, _ := content[0]["text"].(string); isError || !strings.HasPrefix(said, "ok, 1 warning\n") || !strings.Contains(said, "are turned") {
		t.Errorf("validate_chart: %v %v", isError, content)
	}
	if body := srv.requests()[1].body; !strings.HasSuffix(body, `,"format":"txt","rows":20}`) {
		t.Errorf("validate_chart sent %s", body)
	}
	for _, format := range []string{"svg", "ansi", "gif"} {
		content, isError = c.call("render_chart", `{"option":`+bars+`,"format":"`+format+`"}`)
		if isError != true || content[0]["text"] != "A parameter is wrong: format is png, apng or txt: an image here is a PNG, still or played, and text has no colour" {
			t.Errorf("%s: %v %v", format, isError, content)
		}
	}
	if len(srv.requests()) != 2 {
		t.Errorf("sent %d", len(srv.requests()))
	}
}

// --comment PREFIX (t296): text ready to paste into a comment in source
// code, each line begun with the prefix and a space, an empty one the
// prefix alone, and none ending in spaces; to stdout, to -o's file and
// in --json's object alike, for a chart, a diagram and csv's drawing.
// Any other format is refused, as an option csv writes is.
func TestTextForACommentInSourceCode(t *testing.T) {
	inTempDir(t, map[string]string{"bars.json": bars, "hello.mmd": "sequenceDiagram\n    Alice->>Bob: Hello\n"})
	commentedOK := func(t *testing.T, got, prefix, of string) {
		t.Helper()
		lines := strings.Split(strings.TrimSuffix(got, "\n"), "\n")
		if want := strings.Count(of, "\n"); len(lines) != want || !strings.HasSuffix(got, "\n") {
			t.Errorf("%d lines, want %d:\n%s", len(lines), want, got)
		}
		for n, line := range lines {
			bare := strings.TrimRight(strings.Split(of, "\n")[n], " ")
			want := prefix + " " + bare
			if bare == "" {
				want = strings.TrimRight(prefix, " ")
			}
			if line != want {
				t.Errorf("line %d: %q, want %q", n+1, line, want)
			}
		}
	}

	chart := recordedText(t, "render_txt").Text
	srv := serveRecorded(t, "render_txt")
	r := srv.chartshot("render", "bars.json", "--txt", "--comment", "//")
	if r.code != 0 {
		t.Fatalf("%+v", r)
	}
	commentedOK(t, r.stdout, "//", chart)
	if r := srv.chartshot("render", "bars.json", "-o", "bars.txt", "--comment", "#"); r.code != 0 {
		t.Errorf("-o bars.txt: %+v", r)
	}
	file, _ := os.ReadFile("bars.txt")
	commentedOK(t, string(file), "#", chart)
	o := parseObject(t, "render --txt --comment --json", srv.chartshot("render", "bars.json", "--txt", "--comment", "//", "--json"))
	var got struct{ Chart string }
	if err := json.Unmarshal([]byte(o.raw), &got); err != nil || got.Chart != commented(chart, "//") {
		t.Errorf("--json: %q, %v", got.Chart, err)
	}

	diagram := recordedText(t, "diagram_txt").Text
	r = serveRecorded(t, "diagram_txt").chartshot("render", "hello.mmd", "--txt", "--comment", " *")
	if r.code != 0 {
		t.Fatalf("a diagram: %+v", r)
	}
	commentedOK(t, r.stdout, " *", diagram)

	r = serveRecorded(t, "render_txt").chartshotAt(t.Context(), signupsCSV, "csv", "-", "--txt", "--comment", "#")
	if r.code != 0 {
		t.Fatalf("csv: %+v", r)
	}
	commentedOK(t, r.stdout, "#", chart)

	for _, c := range []struct {
		argv []string
		want string
	}{
		{[]string{"render", "bars.json", "--svg", "--comment", "//"}, "--comment begins each line of text with PREFIX, for a comment in source code, and an SVG is drawn here: give --txt"},
		{[]string{"render", "bars.json", "--ansi", "--comment", "//"}, "and text in colour is drawn here: give --txt"},
		{[]string{"render", "bars.json", "--comment", "//"}, "and a PNG is drawn here: give --txt"},
		{[]string{"csv", "-", "--comment", "#"}, "--comment is of a drawing, and csv writes the option here"},
	} {
		if r := serveRecorded(t).chartshotAt(t.Context(), signupsCSV, c.argv...); r.code != exitUsage || !strings.Contains(r.stderr, c.want) {
			t.Errorf("%v: %+v\nwant %q", c.argv, r, c.want)
		}
	}
	if got := commented("a  \n\n  b\n", " *"); got != " * a\n *\n *   b\n" {
		t.Errorf("commented: %q", got)
	}
}

// --cols counts --comment's prefix and its space, so the file's lines are
// as wide as asked (t434): --cols 100 --comment // asked the server for
// 100 and wrote 103. Without --cols, the server's own width is asked.
func TestColsCountTheCommentsPrefix(t *testing.T) {
	inTempDir(t, map[string]string{"bars.json": bars, "hello.mmd": "sequenceDiagram\n    Alice->>Bob: Hello\n"})
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"render", "bars.json", "--txt", "--cols", "100", "--comment", "//"}, `"columns":97`},
		{[]string{"render", "hello.mmd", "--txt", "--cols", "60", "--comment", " *"}, `"columns":57`},
		{[]string{"render", "bars.json", "--txt", "--cols", "100"}, `"columns":100`},
	} {
		srv := serveRecorded(t, "render_txt")
		if strings.HasSuffix(c.args[1], ".mmd") {
			srv = serveRecorded(t, "diagram_txt")
		}
		srv.chartshot(c.args...)
		if got := srv.requests(); len(got) != 1 || !strings.Contains(got[0].body, c.want) {
			t.Errorf("%v: sent %+v, want %s", c.args, got, c.want)
		}
	}
	srv := serveRecorded(t, "render_txt")
	srv.chartshot("render", "bars.json", "--txt", "--comment", "//")
	if got := srv.requests(); len(got) != 1 || strings.Contains(got[0].body, `"columns"`) {
		t.Errorf("no --cols: sent %+v", got)
	}
}
