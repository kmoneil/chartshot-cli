package cli

import (
	"encoding/json"
	"strings"
	"testing"
)

// --max-width draws a diagram at most so wide (t443): one wider scaled
// down to it, one narrower at its own width, where -w scaled each to it,
// a narrow one up, and a README's diagrams wanted a width each. It goes
// as maxWidth, mw in a link, an image's alone; with --wrap a long chain
// is laid out to it. -w with it, a diagram as text, and a chart are each
// refused here, and nothing is sent.
func TestMaxWidthDrawsADiagramAtMostSoWide(t *testing.T) {
	inTempDir(t, map[string]string{"flow.mmd": chainDiagram, "option.json": bars})
	srv := serveRecorded(t, "validate_diagram_wrap_width")
	for _, c := range []struct {
		args []string
		body string
	}{
		{[]string{"--max-width", "900"}, `\n","maxWidth":900}`},
		{[]string{"--max-width", "900", "--wrap"}, `\n","maxWidth":900,"wrap":true}`},
	} {
		srv.chartshot(append([]string{"validate", "flow.mmd"}, c.args...)...)
		sent := srv.requests()
		if last := sent[len(sent)-1]; !strings.HasSuffix(last.body, c.body) {
			t.Errorf("%v: sent %s", c.args, last.body)
		}
	}
	link := serveDiagram(t, "validate_diagram_wrap_width")
	if r := link.chartshot("url", "flow.mmd", "--max-width", "900"); !strings.HasPrefix(r.stdout, link.url+"/v1/diagram.png?mw=900&d=flowchart%20LR%0A") {
		t.Errorf("url: %+v", r)
	}
	before := len(srv.requests())
	for argv, want := range map[string]string{
		"render flow.mmd -w 300 --max-width 900":   "--max-width draws a diagram at most so wide, at its own width where it is narrower, and -w scales it to a width: give one",
		"render flow.mmd --max-width 900 --txt":    "--max-width draws a diagram drawn as an image at most so wide, and flow.mmd as text is fitted to --cols",
		"validate option.json --max-width 900":     "--max-width draws a diagram at most so wide, and option.json is a chart, whose width is its -w",
		"render flow.mmd --max-width 0 -o out.png": "want a whole number of pixels, such as 900",
	} {
		if r := srv.chartshot(strings.Fields(argv)...); r.code == 0 || !strings.Contains(r.stderr, want) {
			t.Errorf("%s: %+v", argv, r)
		}
	}
	if n := len(srv.requests()); n != before {
		t.Errorf("%d sent for refusals", n-before)
	}
	// chartshot mcp's render_diagram and validate_diagram take it, as the
	// server's /mcp lists it (t458).
	if r, bad := diagramRequest(json.RawMessage(`{"source":"pie","maxWidth":900}`), true); bad != "" || r.MaxWidth == nil || *r.MaxWidth != 900 {
		t.Errorf("mcp: %v %q", r.MaxWidth, bad)
	}
}
