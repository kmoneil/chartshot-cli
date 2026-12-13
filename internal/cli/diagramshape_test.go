package cli

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/kmoneil/chartshot-cli/internal/exitcode"
)

// chainDiagram is eight steps in a row, far wider than a slide, and
// wrappedSaid what the server says of it wrapped toward 16:9, as
// recorded.
const (
	chainDiagram = "flowchart LR\n    a[Fetch] --> b[Parse] --> c[Check] --> d[Plan] --> e[Build] --> f[Test] --> g[Pack] --> h[Ship]\n"
	wrappedSaid  = "wrapped into 4 rows: drawn 1.25 to 1, where 1.78 to 1 was asked"
)

// --shape goes to the server as it was given. The wrap it asks for comes
// back among the server's notes (W0132), and is a note here, the shape
// reached: the image is written with exit 0, under --strict too, where a
// warning would exit 4 on every diagram given a shape and write none of
// them under --strict.
func TestRenderWrapsADiagramTowardAShape(t *testing.T) {
	inTempDir(t, map[string]string{"flow.mmd": chainDiagram})
	srv := serveRecorded(t, "diagram_wrapped")
	note := "chartshot render: flow.mmd: " + wrappedSaid + "\n" +
		"chartshot render: flow.mmd: its smallest text shows at 16 CSS pixels\n"
	if r := srv.chartshot("render", "flow.mmd", "--shape", "16:9"); r != (result{0, "flow.png\n", note}) {
		t.Fatalf("%+v", r)
	}
	if r := srv.chartshot("render", "flow.mmd", "--shape", "1.78", "--strict", "-o", "slide.png"); r != (result{0, "slide.png\n", note}) {
		t.Errorf("--strict: %+v", r)
	}
	sent := srv.requests()
	if !strings.HasSuffix(sent[0].body, `,"format":"png","shape":"16:9"}`) || !strings.HasSuffix(sent[1].body, `,"format":"png","shape":"1.78"}`) {
		t.Errorf("sent %s and %s", sent[0].body, sent[1].body)
	}
	o := parseObject(t, "render --json", srv.chartshot("render", "flow.mmd", "--shape", "16:9", "--json"))
	var got struct {
		Notes    []string
		Warnings []any
		Outputs  []struct{ Width, Height int }
	}
	if err := json.Unmarshal([]byte(o.raw), &got); err != nil || len(got.Warnings) != 0 || len(got.Outputs) != 1 || got.Outputs[0].Width != 476 ||
		len(got.Notes) != 2 || got.Notes[0] != "flow.mmd: "+wrappedSaid {
		t.Errorf("--json: %+v, %v: %s", got, err, o.raw)
	}
	// Of several, each says its own.
	if r := srv.chartshot("render", "flow.mmd", "-d", "out", "--shape", "16:9"); r.code != 0 || r.stderr != note {
		t.Errorf("-d: %+v", r)
	}
}

// validate says the shape reached the same way, and `ok`; a diagram the
// server leaves whole is a warning, of the whole diagram, with why; and
// a shape it does not read is refused in its words.
func TestValidateSaysTheShapeADiagramReached(t *testing.T) {
	inTempDir(t, map[string]string{"flow.mmd": chainDiagram, "two.mmd": "flowchart TD\n    a[Fetch the feed] --> b[Parse it]\n"})
	srv := serveRecorded(t, "validate_diagram_wrapped")
	for _, strict := range [][]string{nil, {"--strict"}} {
		r := srv.chartshot(append([]string{"validate", "flow.mmd", "--shape", "16:9"}, strict...)...)
		if r != (result{0, "ok\n", "chartshot validate: flow.mmd: " + wrappedSaid + "\n"}) {
			t.Errorf("%v: %+v", strict, r)
		}
	}
	if sent := srv.requests()[0]; sent.path != "/v1/validate" || !strings.HasSuffix(sent.body, `\n","shape":"16:9"}`) {
		t.Errorf("sent %+v", sent)
	}

	whole := serveRecorded(t, "validate_diagram_whole")
	want := "two.mmd: warning: drawn 1.13 to 1, where 1.78 to 1 was asked: wrapped, it would be further off (W0133)\n" +
		"the diagram draws, but not as asked: each warning says how\n"
	if r := whole.chartshot("validate", "two.mmd", "--shape", "16:9"); r != (result{exitcode.Warnings.Int(), "ok, 1 warning\n", want}) {
		t.Errorf("left whole: %+v", r)
	}

	bad := serveRecorded(t, "diagram_bad_shape")
	r := bad.chartshot("validate", "flow.mmd", "--shape", "wide")
	if r.code != exitcode.Refused.Int() || r.stdout != "" ||
		!strings.Contains(r.stderr, "shape is the shape to wrap a long chain toward, its width to its height: 16:9, or a number from 0.01 to 100 (1.78) (bad_parameter)") {
		t.Errorf("a shape the server does not read: %+v", r)
	}
}

// A diagram's link carries its shape, and url says the shape it reached.
func TestURLCarriesADiagramsShape(t *testing.T) {
	inTempDir(t, map[string]string{"flow.mmd": chainDiagram})
	srv := serveDiagram(t, "validate_diagram_wrapped")
	r := srv.chartshot("url", "flow.mmd", "--shape", "16:9")
	if r.code != 0 || !strings.HasPrefix(r.stdout, srv.url+"/v1/diagram.png?shape=16:9&d=flowchart%20LR%0A") ||
		r.stderr != "chartshot url: flow.mmd: "+wrappedSaid+"\n" {
		t.Errorf("%+v", r)
	}
	for _, sent := range srv.requests() {
		if !strings.Contains(sent.body, `"shape":"16:9"`) {
			t.Errorf("sent %s to %s", sent.body, sent.path)
		}
	}
}

// --shape is a diagram's, and an image's: for a chart, or with a diagram
// as text, which the server would draw without a word of it, it is said
// here and nothing is sent.
func TestShapeMistakesSayWhatIsWrong(t *testing.T) {
	inTempDir(t, map[string]string{"flow.mmd": chainDiagram, "option.json": bars})
	srv := serveRecorded(t, "diagram_wrapped")
	const chart = "--shape wraps a diagram's long chain, and option.json is a chart, whose shape is its -w by -h"
	const text = "--shape wraps a diagram drawn as an image, and flow.mmd as text is fitted to --cols: leave out --shape, or --txt"
	for argv, want := range map[string]string{
		"render option.json --shape 16:9":           chart,
		"render option.json flow.mmd --shape 16:9":  chart,
		"validate option.json --shape 2":            chart,
		"url option.json --shape 16:9":              chart,
		"render flow.mmd --txt --shape 16:9":        text,
		"render flow.mmd -o flow.txt --shape 16:9":  text,
		"render flow.mmd -d out --txt --shape 16:9": text,
		"validate flow.mmd --txt --shape 16:9":      text,
		"url flow.mmd --txt --shape 16:9":           text,
	} {
		r := srv.chartshot(strings.Fields(argv)...)
		if r.code != exitUsage || r.stdout != "" || !strings.Contains(r.stderr, want) {
			t.Errorf("%s: %+v\nwant stderr holding %q", argv, r, want)
		}
	}
	if sent := srv.requests(); len(sent) != 0 {
		t.Errorf("sent %+v", sent)
	}
}

// The MCP tools take a shape, and say the shape reached after their
// line on the drawing, with nothing to warn about.
func TestTheMCPToolsWrapADiagramTowardAShape(t *testing.T) {
	aCacheOfItsOwn(t)
	source := string(must(json.Marshal(chainDiagram)))
	srv := serveRecorded(t, "diagram_wrapped", "validate_diagram_wrapped", "validate_diagram_whole")
	c := startMCP(t, srv.url)
	c.ask("initialize", `{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"t","version":"0"}}`)

	content, isError := c.call("render_diagram", `{"source":`+source+`,"shape":"16:9"}`)
	if isError || len(content) != 2 || content[0]["type"] != "image" ||
		content[1]["text"] != "drawn at 476 by 400, pixel ratio 1, its smallest text 16 CSS pixels, with nothing to warn about\nnote: "+wrappedSaid+" (W0132)\n" {
		t.Errorf("render_diagram: %v %v", isError, content[len(content)-1])
	}
	content, isError = c.call("validate_diagram", `{"source":`+source+`,"shape":"16:9"}`)
	if isError || len(content) != 1 || content[0]["text"] != "ok\nnote: "+wrappedSaid+" (W0132)\n" {
		t.Errorf("validate_diagram: %v %v", isError, content)
	}
	content, isError = c.call("validate_diagram", `{"source":`+source+`,"shape":"16:9"}`)
	if isError || len(content) != 1 || content[0]["text"] != "ok, 1 warning\nthe diagram draws, but not as asked: each warning says how\n"+
		"warning: drawn 1.13 to 1, where 1.78 to 1 was asked: wrapped, it would be further off (W0133)\n" {
		t.Errorf("validate_diagram, left whole: %v %v", isError, content)
	}
	for _, sent := range srv.requests() {
		if !strings.HasSuffix(sent.body, `"shape":"16:9"}`) {
			t.Errorf("sent %s to %s", sent.body, sent.path)
		}
	}
}
