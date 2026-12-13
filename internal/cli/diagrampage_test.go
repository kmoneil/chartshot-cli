package cli

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/kmoneil/chartshot-cli/internal/exitcode"
)

// pageWrapped is what the server says of the chain printed on an A4 page
// turned on its side, as recorded: wrapped to the page's shape first.
const pageWrapped = "wrapped into 4 rows: drawn 1.25 to 1, where 1.55 to 1 was asked"

// --page goes to the server as it was given (t269), and the answer's
// printed size is said after the wrap, a note too: the file is written
// with exit 0. --json carries the size beside the image's.
func TestRenderPrintsADiagramOnAPage(t *testing.T) {
	inTempDir(t, map[string]string{"flow.mmd": chainDiagram})
	srv := serveRecorded(t, "diagram_page")
	note := "chartshot render: flow.mmd: " + pageWrapped + "\n" +
		"chartshot render: flow.mmd: its smallest text shows at 16 CSS pixels\n" +
		"chartshot render: flow.mmd: printed at 357 by 286.5 pt (100% of its size), its smallest text 12 pt\n"
	if r := srv.chartshot("render", "flow.mmd", "--page", "a4-landscape", "--legend"); r != (result{0, "flow.png\n", note}) {
		t.Fatalf("%+v", r)
	}
	if sent := srv.requests()[0]; !strings.HasSuffix(sent.body, `,"format":"png","page":"a4-landscape","legend":true}`) {
		t.Errorf("sent %s", sent.body)
	}
	o := parseObject(t, "render --json", srv.chartshot("render", "flow.mmd", "--page", "a4-landscape", "--json"))
	var got struct {
		Notes   []string
		Outputs []struct {
			Width   int
			Printed *struct{ Width, Height, Percent, SmallestText float64 }
		}
	}
	if err := json.Unmarshal([]byte(o.raw), &got); err != nil || len(got.Outputs) != 1 || got.Outputs[0].Printed == nil ||
		*got.Outputs[0].Printed != (struct{ Width, Height, Percent, SmallestText float64 }{357, 286.5, 100, 12}) || len(got.Notes) != 3 {
		t.Errorf("--json: %+v, %v: %s", got, err, o.raw)
	}
	// Without a page, no size printed is said or carried.
	plain := serveRecorded(t, "diagram_png")
	if r := plain.chartshot("render", "flow.mmd", "--json"); strings.Contains(r.stdout, "printed") || r.code != 0 {
		t.Errorf("no page: %+v", r)
	}
}

// validate warns of text a page prints under 6 pt (W0134), at the label
// that is smallest, and says the wrap; a page the server does not read
// is refused in its words.
func TestValidateSaysTextPrintedTooSmall(t *testing.T) {
	inTempDir(t, map[string]string{"flow.mmd": chainDiagram})
	srv := serveRecorded(t, "validate_diagram_small")
	r := srv.chartshot("validate", "flow.mmd", "--page", "2x1in")
	if r.code != exitcode.Warnings.Int() || r.stdout != "ok, 1 warning\n" ||
		!strings.Contains(r.stderr, "flow.mmd:2:7: warning: printed within 144 by 72 pt, at 27% of its size: its smallest text, 'Fetch', is 3.2 pt, under 6.0;") ||
		!strings.Contains(r.stderr, "chartshot validate: flow.mmd: wrapped into 3 rows: drawn 2.54 to 1, where 2.00 to 1 was asked\n") {
		t.Errorf("%+v", r)
	}
	if sent := srv.requests()[0]; !strings.HasSuffix(sent.body, `\n","page":"2x1in"}`) {
		t.Errorf("sent %s", sent.body)
	}

	bad := serveRecorded(t, "diagram_bad_page")
	r = bad.chartshot("validate", "flow.mmd", "--page", "huge")
	if r.code != exitcode.Refused.Int() || r.stdout != "" ||
		!strings.Contains(r.stderr, "page is a page to print on: letter, legal, tabloid, a3, a4 or a5, each -landscape or -portrait, slide or slide-4:3; or a size, a width and a height in in, mm, cm or pt, as 6.5x9in (bad_parameter)") {
		t.Errorf("a page the server does not read: %+v", r)
	}
}

// A diagram's link carries its page and its legend, after its shape.
func TestURLCarriesADiagramsPageAndLegend(t *testing.T) {
	inTempDir(t, map[string]string{"flow.mmd": chainDiagram})
	srv := serveDiagram(t, "validate_diagram_wrapped")
	r := srv.chartshot("url", "flow.mmd", "--shape", "16:9", "--page", "slide-4:3", "--legend")
	if r.code != 0 || !strings.HasPrefix(r.stdout, srv.url+"/v1/diagram.png?shape=16:9&page=slide-4:3&legend=1&d=flowchart%20LR%0A") {
		t.Errorf("%+v", r)
	}
	for _, sent := range srv.requests() {
		if !strings.Contains(sent.body, `"page":"slide-4:3","legend":true`) {
			t.Errorf("sent %s to %s", sent.body, sent.path)
		}
	}
}

// --page and --legend are a diagram's, and an image's: for a chart, or a
// diagram as text, which the server would draw without a word of them,
// they are said here and nothing is sent.
func TestPageAndLegendMistakesSayWhatIsWrong(t *testing.T) {
	inTempDir(t, map[string]string{"flow.mmd": chainDiagram, "option.json": bars})
	srv := serveRecorded(t, "diagram_page")
	for argv, want := range map[string]string{
		"render option.json --page a4":     "--page prints a diagram on a page, and option.json is a chart, whose size is its -w by -h",
		"validate option.json --legend":    "--legend draws a row under a flowchart of its roles, and option.json is a chart, whose legend is its option's",
		"url option.json --page a4":        "--page prints a diagram on a page, and option.json is a chart",
		"render flow.mmd --txt --page a4":  "--page prints a diagram drawn as an image, and flow.mmd as text is fitted to --cols: leave out --page, or --txt",
		"validate flow.mmd --txt --legend": "--legend draws a row under a diagram drawn as an image, and flow.mmd as text is drawn without one: leave out --legend, or --txt",
		"url flow.mmd --txt --legend":      "--legend draws a row under a diagram drawn as an image",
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

// The MCP tools take a page and a legend, and render_diagram says the
// size printed on its line, the wrap after it, as the server's tool
// does.
func TestTheMCPToolsPrintADiagramOnAPage(t *testing.T) {
	aCacheOfItsOwn(t)
	source := string(must(json.Marshal(chainDiagram)))
	srv := serveRecorded(t, "diagram_page", "validate_diagram_small")
	c := startMCP(t, srv.url)
	c.ask("initialize", `{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"t","version":"0"}}`)

	content, isError := c.call("render_diagram", `{"source":`+source+`,"page":"a4-landscape","legend":true}`)
	if want := "drawn at 476 by 400, pixel ratio 1, its smallest text 16 CSS pixels, printed at 357 by 286.5 pt (100% of its size), its smallest text 12 pt, with nothing to warn about\n" +
		"note: " + pageWrapped + " (W0132)\n"; isError || len(content) != 2 || content[1]["text"] != want {
		t.Errorf("render_diagram: %v %v", isError, content[len(content)-1])
	}
	content, isError = c.call("validate_diagram", `{"source":`+source+`,"page":"2x1in"}`)
	if isError || len(content) != 1 || !strings.HasPrefix(content[0]["text"].(string), "ok, 1 warning\n") ||
		!strings.Contains(content[0]["text"].(string), "(W0134)\nnote: wrapped into 3 rows: drawn 2.54 to 1, where 2.00 to 1 was asked (W0132)\n") {
		t.Errorf("validate_diagram: %v %v", isError, content)
	}
	sent := srv.requests()
	if !strings.HasSuffix(sent[0].body, `"page":"a4-landscape","legend":true}`) || !strings.HasSuffix(sent[1].body, `"page":"2x1in"}`) {
		t.Errorf("sent %s and %s", sent[0].body, sent[1].body)
	}
}
