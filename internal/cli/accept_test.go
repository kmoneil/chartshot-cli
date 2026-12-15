package cli

import (
	"slices"
	"strings"
	"testing"

	"github.com/kmoneil/chartshot-cli/internal/exitcode"
	"github.com/kmoneil/chartshot-cli/internal/report"
)

// The lines render_warnings' two warnings print as, each with its code.
const (
	colourLine = "series[0].itemStyle.color: '#zz' is not a recognised colour (W1003)\n"
	bogusLine  = "bogus: unknown key ignored (W1001)\n"
)

func TestAcceptReadsACodeAndAPlace(t *testing.T) {
	var a accepts
	for _, v := range []string{"W1001", "w1003@series[0].itemStyle.color", "W0123@12"} {
		if err := a.add(v); err != nil {
			t.Errorf("%s: %v", v, err)
		}
	}
	if want := []acceptRule{{"W1001", ""}, {"W1003", "series[0].itemStyle.color"}, {"W0123", "12"}}; !slices.Equal(a.rules, want) {
		t.Errorf("rules %+v, want %+v", a.rules, want)
	}
	for v, want := range map[string]string{
		"E1113":       "E1113 is an error's code, and an error is never accepted: fix it where it points",
		"bogus":       "want a warning's code, as its line ends with it (W1001), and @ and a path or a line for one place",
		"W1001@":      "want a path or a line after the @: W1001@series[0].bogusKey, or W1001@12",
		"W10011":      "want a warning's code",
		"@series[0]":  "want a warning's code",
		"W1001 bogus": "want a warning's code",
	} {
		if err := a.add(v); err == nil || !strings.HasPrefix(err.Error(), want) {
			t.Errorf("%q: %v, want %q", v, err, want)
		}
	}
}

func TestAcceptWeighsEachWarningByItsCodeAndPlace(t *testing.T) {
	var a accepts
	for _, v := range []string{"W1001@bogus", "W0123@7", "W2005"} {
		if err := a.add(v); err != nil {
			t.Fatal(err)
		}
	}
	ws := []report.Warning{
		{Severity: "warning", Path: "bogus", Code: "W1001"},
		{Severity: "warning", Path: "series[1].bogus", Code: "W1001"},
		{Severity: "warning", Line: 7, Column: 3, Code: "W0123"},
		{Severity: "warning", Line: 8, Code: "W0123"},
		{Severity: "warning", Code: "W2005"},
		// An error is never accepted, whatever its code.
		{Severity: "error", Path: "bogus", Code: "W1001"},
		{Severity: "warning", Path: "bogus"},
	}
	if counted := a.weigh(ws); counted != 4 {
		t.Errorf("%d counted, want 4", counted)
	}
	var took []bool
	for _, w := range ws {
		took = append(took, w.Accepted)
	}
	if want := []bool{true, false, true, false, true, false, false}; !slices.Equal(took, want) {
		t.Errorf("accepted %v, want %v", took, want)
	}
	if notes := a.unmet(); len(notes) != 0 {
		t.Errorf("unmet %q", notes)
	}
	// No --accept counts every warning.
	if counted := (*accepts)(nil).weigh(ws[:2]); counted != 2 {
		t.Errorf("none given: %d counted", counted)
	}
}

// An accepted warning is still printed, begun accepted, and not counted:
// with nothing else found the exit is 0, and under --strict the image is
// written (t298). One that matched nothing is said, and the exit is the
// same.
func TestRenderAcceptsAKnownWarning(t *testing.T) {
	inTempDir(t, map[string]string{"option.json": bars})
	srv := serveRecorded(t, "render_warnings")

	r := srv.chartshot("render", "option.json", "--accept", "W1001")
	if r.code != exitcode.Warnings.Int() || !strings.Contains(r.stderr, "warning "+colourLine) || !strings.Contains(r.stderr, "accepted "+bogusLine) {
		t.Errorf("one of two: %+v", r)
	}
	r = srv.chartshot("render", "option.json", "-o", "both.png", "--accept", "W1001@bogus", "--accept", "W1003")
	if r != (result{0, "both.png\n", "accepted " + colourLine + "accepted " + bogusLine}) {
		t.Errorf("both: %+v", r)
	}
	r = srv.chartshot("render", "option.json", "-o", "strict.png", "--strict", "--accept", "W1001")
	if r.code != exitcode.StrictRefusal.Int() || slices.Contains(filesIn(t), "strict.png") ||
		!strings.Contains(r.stderr, "the server found 1 warning, so nothing was written") {
		t.Errorf("--strict, one left: %+v", r)
	}
	r = srv.chartshot("render", "option.json", "-o", "strict.png", "--strict", "--accept", "W1001", "--accept", "W1003")
	if r.code != 0 || !slices.Contains(filesIn(t), "strict.png") {
		t.Errorf("--strict, both accepted: %+v", r)
	}
	r = srv.chartshot("render", "option.json", "--accept", "W1001@series[3].bogus")
	if r.code != exitcode.Warnings.Int() ||
		!strings.HasPrefix(r.stderr, "chartshot render: --accept W1001@series[3].bogus met no warning: leave it out if what it accepted is fixed\n") {
		t.Errorf("met nothing: %+v", r)
	}

	o := parseObject(t, "render --json", srv.chartshot("render", "option.json", "--accept", "W1001", "--json"))
	if o.Exit != exitcode.Warnings.Int() || string(o.Warnings[1]) != `{"severity":"warning","path":"bogus","message":"unknown key ignored","code":"W1001","accepted":true}` ||
		strings.Contains(string(o.Warnings[0]), "accepted") {
		t.Errorf("--json: %s", o.raw)
	}

	if r := srv.chartshot("render", "option.json", "--accept", "E1113"); r.code != exitUsage ||
		!strings.Contains(r.stderr, "E1113 is an error's code, and an error is never accepted") {
		t.Errorf("an error's code: %+v", r)
	}
}

// A render of several counts an input whose warnings were all accepted
// as drawn, not as drawn with warnings.
func TestRenderOfSeveralCountsNoAcceptedWarning(t *testing.T) {
	inTempDir(t, map[string]string{"a.json": bars, "b.json": bars})
	r := serveRecorded(t, "render_warnings").chartshot("render", "a.json", "b.json", "-d", "out", "--accept", "W1001", "--accept", "W1003")
	if r.code != 0 || strings.Contains(r.stderr, "with warnings") || strings.Count(r.stderr, "accepted ") != 4 {
		t.Errorf("%+v", r)
	}
}

func TestValidateAndURLAcceptAKnownWarning(t *testing.T) {
	inTempDir(t, map[string]string{"option.json": bars, "four.mmd": "sequenceDiagram\n    Client->>Gateway: request\n"})
	srv := serveRecorded(t, "validate_warnings")
	if r := srv.chartshot("validate", "option.json", "--accept", "W1001", "--accept", "W1003"); r != (result{0, "ok, 2 accepted\n", "accepted " + colourLine + "accepted " + bogusLine}) {
		t.Errorf("validate: %+v", r)
	}
	if r := srv.chartshot("validate", "option.json", "--accept", "W1003"); r.code != exitcode.Warnings.Int() || r.stdout != "ok, 1 warning, 1 accepted\n" {
		t.Errorf("validate, one of two: %+v", r)
	}
	if r := srv.chartshot("url", "option.json", "--strict", "--accept", "W1001", "--accept", "W1003"); r.code != 0 || !strings.HasPrefix(r.stdout, "http") {
		t.Errorf("url --strict: %+v", r)
	}
	if r := srv.chartshot("url", "option.json", "--no-check", "--accept", "W1001"); r.code != exitUsage ||
		!strings.Contains(r.stderr, "--accept lets a warning the server finds be, and --no-check asks for none: give one") {
		t.Errorf("url --no-check: %+v", r)
	}

	// A diagram's, by its code; this one is of the whole diagram, at no
	// line.
	d := serveRecorded(t, "validate_diagram_narrow")
	r := d.chartshot("validate", "four.mmd", "--txt", "--cols", "40", "--accept", "W0123")
	if r.code != 0 || r.stdout != "ok, 1 accepted\n" || !strings.HasPrefix(r.stderr, "four.mmd: accepted: the text is 52 columns wide") {
		t.Errorf("a diagram: %+v", r)
	}
}

func TestCSVAcceptsAKnownWarningWhenItDraws(t *testing.T) {
	inTempDir(t, map[string]string{"signups.csv": "day,signups\nMon,3\nTue,5\n"})
	srv := serveRecorded(t, "render_warnings")
	if r := srv.chartshot("csv", "signups.csv", "-o", "chart.png", "--strict", "--accept", "W1001", "--accept", "W1003"); r.code != 0 || !slices.Contains(filesIn(t), "chart.png") {
		t.Errorf("%+v", r)
	}
	if r := srv.chartshot("csv", "signups.csv", "--accept", "W1001"); r.code != exitUsage || !strings.Contains(r.stderr, "--accept") {
		t.Errorf("no drawing: %+v", r)
	}
}
