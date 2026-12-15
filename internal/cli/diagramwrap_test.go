package cli

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/kmoneil/chartshot-cli/internal/exitcode"
)

// widthWrapped is what the server says of the chain wrapped to 300
// pixels wide, as recorded.
const widthWrapped = "wrapped into 4 rows: drawn 476 pixels wide, where 300 was asked"

// A diagram shown at -w with its text under 8 px there is a warning
// (W0135), and under it the flag that lays a long chain out to the width;
// with --wrap it is wrapped, a note, and the body says so (t331).
func TestValidateWrapsADiagramToItsWidth(t *testing.T) {
	inTempDir(t, map[string]string{"flow.mmd": chainDiagram})
	small := serveRecorded(t, "validate_diagram_shown_small")
	r := small.chartshot("validate", "flow.mmd", "-w", "300")
	if r.code != exitcode.Warnings.Int() || r.stdout != "ok, 1 warning\n" ||
		!strings.Contains(r.stderr, "flow.mmd:2:7: warning: shown 300 pixels wide, at 16% of its size: its smallest text, 'Fetch', is 2.6 px, under 8.0;") ||
		!strings.HasSuffix(r.stderr, "(W0135)\n"+diagramHint+"--wrap lays a long chain out again to -w, in rows, where it is scaled down whole\n") {
		t.Errorf("shown small: %+v", r)
	}
	if sent := small.requests()[0]; !strings.HasSuffix(sent.body, `\n","width":300}`) {
		t.Errorf("sent %s", sent.body)
	}

	wrapped := serveRecorded(t, "validate_diagram_wrap_width")
	r = wrapped.chartshot("validate", "flow.mmd", "-w", "300", "--wrap")
	if r != (result{0, "ok\n", "chartshot validate: flow.mmd: " + widthWrapped + "\n"}) {
		t.Errorf("wrapped: %+v", r)
	}
	if sent := wrapped.requests()[0]; !strings.HasSuffix(sent.body, `\n","width":300,"wrap":true}`) {
		t.Errorf("sent %s", sent.body)
	}
}

// A diagram's link carries wrap=1 after its width.
func TestURLCarriesADiagramsWrap(t *testing.T) {
	inTempDir(t, map[string]string{"flow.mmd": chainDiagram})
	srv := serveDiagram(t, "validate_diagram_wrap_width")
	r := srv.chartshot("url", "flow.mmd", "-w", "300", "--wrap")
	if r.code != 0 || !strings.HasPrefix(r.stdout, srv.url+"/v1/diagram.png?w=300&wrap=1&d=flowchart%20LR%0A") ||
		!strings.Contains(r.stderr, widthWrapped) {
		t.Errorf("%+v", r)
	}
}

// --wrap is a diagram's, an image's, and to a width: for a chart, for a
// diagram as text, or with no -w, it is said here and nothing is sent,
// where the server would refuse the last and pass over the others.
func TestWrapMistakesSayWhatIsWrong(t *testing.T) {
	inTempDir(t, map[string]string{"flow.mmd": chainDiagram, "option.json": bars})
	srv := serveRecorded(t, "validate_diagram_wrap_width")
	for argv, want := range map[string]string{
		"render flow.mmd --wrap":           "--wrap lays a long chain out again to a width, and no -w is given: give -w with it, the width the diagram is shown at",
		"validate flow.mmd --wrap":         "--wrap lays a long chain out again to a width, and no -w is given",
		"url flow.mmd --wrap":              "--wrap lays a long chain out again to a width, and no -w is given",
		"render option.json -w 300 --wrap": "--wrap lays a diagram's long chain out to -w, and option.json is a chart, laid out at its -w by -h",
		"validate flow.mmd --txt --wrap":   "--wrap lays a diagram drawn as an image out to -w, and flow.mmd as text is fitted to --cols: leave out --wrap, or --txt",
		"url flow.mmd -w 300 --txt --wrap": "--wrap lays a diagram drawn as an image out to -w",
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

// The MCP diagram tools take wrap, as the server's do, and say the width
// reached as a note.
func TestTheMCPToolsWrapADiagramToItsWidth(t *testing.T) {
	aCacheOfItsOwn(t)
	source := string(must(json.Marshal(chainDiagram)))
	srv := serveRecorded(t, "validate_diagram_wrap_width")
	c := startMCP(t, srv.url)
	c.ask("initialize", `{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"t","version":"0"}}`)
	content, isError := c.call("validate_diagram", `{"source":`+source+`,"width":300,"wrap":true}`)
	if isError || len(content) != 1 || content[0]["text"] != "ok\nnote: "+widthWrapped+" (W0132)\n" {
		t.Errorf("validate_diagram: %v %v", isError, content)
	}
	if sent := srv.requests()[0]; !strings.HasSuffix(sent.body, `"width":300,"wrap":true}`) {
		t.Errorf("sent %s", sent.body)
	}
}
