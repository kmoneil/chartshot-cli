package report

import (
	"fmt"
	"strings"
	"testing"

	"github.com/kmoneil/chartshot-cli/internal/exitcode"
)

// A mistake made alike on each of many axes, or at each of many points,
// is one line on stderr, at the first's place, with the indexes it was
// made at and how many times; --json keeps each warning (t364). Twelve
// axes with four unknown keys each printed 48 lines, and 34 points with a
// label's position as a list 34, burying the warnings that differed.
func TestWarningsAlikeButForTheirIndexesAreOneLine(t *testing.T) {
	var ws []Warning
	for i := range 12 {
		ws = append(ws, Warning{Severity: "warning", Path: fmt.Sprintf("xAxis[%d].axisLabel.showMinLabel", i), Message: "unknown key ignored", Code: "W1001"})
	}
	ws = append(ws, Warning{Severity: "warning", Path: "series[0]", Message: "draws over series[1]", Code: "W1201"})
	for _, i := range []int{0, 1, 2, 5, 7, 8, 9} {
		ws = append(ws, Warning{Severity: "warning", Path: fmt.Sprintf("series[0].data[%d].label.position", i), Message: "expected a name, got array", Code: "W1002"})
	}
	for _, i := range []int{3, 1} {
		for _, j := range []int{0, 1} {
			ws = append(ws, Warning{Severity: "warning", Path: fmt.Sprintf("series[%d].markPoint.data[%d].symbol", i, j), Message: "expected a name", Code: "W1002"})
		}
	}
	ws = append(ws,
		Warning{Severity: "warning", Path: "series[1].data[3].label.position", Message: "expected a name, got array", Code: "W1002"},
		Warning{Severity: "warning", Path: "grid[1].left", Message: "unknown key ignored", Code: "W1001", Accepted: true},
		Warning{Severity: "warning", Path: "grid[2].left", Message: "unknown key ignored", Code: "W1001"},
	)
	r := Report{Command: "render", Exit: exitcode.Warnings, Warnings: ws}
	_, stderr := write(false, r)
	want := "warning xAxis[0-11].axisLabel.showMinLabel: unknown key ignored, 12 times (W1001)\n" +
		"warning series[0]: draws over series[1] (W1201)\n" +
		"warning series[0].data[0-2,5,7-9].label.position: expected a name, got array, 7 times (W1002)\n" +
		"warning series[1,3].markPoint.data[0,1].symbol: expected a name, 4 times (W1002)\n" +
		"warning series[1].data[3].label.position: expected a name, got array (W1002)\n" +
		"accepted grid[1].left: unknown key ignored (W1001)\n" +
		"warning grid[2].left: unknown key ignored (W1001)\n"
	if stderr != want {
		t.Errorf("stderr:\n%s\nwant:\n%s", stderr, want)
	}
	stdout, _ := write(true, r)
	if n := strings.Count(stdout, `"path":`); n != len(ws) {
		t.Errorf("--json has %d warnings, want each of %d", n, len(ws))
	}
}

// runs writes a slot's indexes as they run, sorted, each once.
func TestIndexesAreWrittenAsTheyRun(t *testing.T) {
	for _, c := range []struct {
		ns   []int
		want string
	}{
		{[]int{3}, "3"},
		{[]int{1, 0}, "0,1"},
		{[]int{2, 0, 1}, "0-2"},
		{[]int{4, 4, 5}, "4,5"},
		{[]int{0, 2, 4, 6, 8, 10, 12, 14, 16, 18}, "0,2,4,6,8,10,12,14,…"},
	} {
		if got := runs(c.ns); got != c.want {
			t.Errorf("runs(%v) = %q, want %q", c.ns, got, c.want)
		}
	}
}

// A diagram's warnings are each at their own line and in their own
// words, so they are not folded into one: the first diagramMost of a
// code in a file are said, and the rest counted, so a summary of
// another code after them is not lost (t364).
func TestADiagramsWarningsOfOneCodeAreCountedPastAFew(t *testing.T) {
	var ws []Warning
	for i := range 6 {
		ws = append(ws, Warning{Severity: "warning", File: "flow.mmd", Line: 10 + i, Column: 3,
			Message: fmt.Sprintf("the edge from 'a%d' to 'b' passes behind 'c'", i), Code: "W0126"})
	}
	ws = append(ws,
		Warning{Severity: "warning", File: "flow.mmd", Message: "6 edges pass behind a node", Code: "W0131"},
		Warning{Severity: "warning", File: "other.mmd", Line: 2, Column: 1, Message: "the edge from 'x' to 'y' passes behind 'z'", Code: "W0126"},
	)
	_, stderr := write(false, Report{Command: "render", Exit: exitcode.Warnings, Warnings: ws})
	want := "flow.mmd:10:3: warning: the edge from 'a0' to 'b' passes behind 'c' (W0126)\n" +
		"flow.mmd:11:3: warning: the edge from 'a1' to 'b' passes behind 'c' (W0126)\n" +
		"flow.mmd:12:3: warning: the edge from 'a2' to 'b' passes behind 'c' (W0126)\n" +
		"flow.mmd: warning: and 3 more like these; --json says each (W0126)\n" +
		"flow.mmd: warning: 6 edges pass behind a node (W0131)\n" +
		"other.mmd:2:1: warning: the edge from 'x' to 'y' passes behind 'z' (W0126)\n"
	if stderr != want {
		t.Errorf("stderr:\n%s\nwant:\n%s", stderr, want)
	}
	// One past the few is said, not counted as one more.
	_, stderr = write(false, Report{Command: "render", Exit: exitcode.Warnings, Warnings: ws[2:]})
	if strings.Contains(stderr, "more like these") || strings.Count(stderr, "(W0126)") != 5 {
		t.Errorf("four of one code:\n%s", stderr)
	}
}
