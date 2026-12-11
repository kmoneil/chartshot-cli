package cli

import (
	"strings"
	"testing"
)

// help csv is its usage, tasks and options and a list of its parts, a
// part at a time after (t227): four runs of fourteen said its 300 lines
// were too much to read before a first chart.
func TestHelpCSVComesAPartAtATime(t *testing.T) {
	// Each headed part of More is named, in order: a part added with no
	// name, or a heading changed, fails here and not in the help.
	if parts := partsOf(&csvCommand); len(parts) != len(csvCommand.Parts) {
		t.Fatalf("csv's help has %d parts named and %d headed", len(csvCommand.Parts), len(headingLine.FindAllString(csvCommand.More, -1)))
	}
	short := chartshot("help", "csv").stdout
	if strings.Contains(short, "\nGaps:\n") || !strings.Contains(short, "chartshot help csv PART, or all") ||
		!strings.Contains(short, "\n  gaps      Gaps\n") || !strings.Contains(short, "\n  sankey    Flows (--type sankey)\n") {
		t.Errorf("help csv:\n%s", short)
	}
	// 132 since csv draws, sets a key and prints its table (t255, t260,
	// t256), a line an option: each took a script's place.
	if lines := strings.Count(short, "\n"); lines > 132 {
		t.Errorf("help csv is %d lines", lines)
	}
	gaps := chartshot("help", "csv", "gaps").stdout
	if !strings.HasPrefix(gaps, "Gaps:\nAn empty cell,") || !strings.HasSuffix(gaps, "names them.\n") || strings.Contains(gaps, "options:") {
		t.Errorf("help csv gaps:\n%s", gaps)
	}
	// --help with a part is the same; with a file, the help without one.
	if got := chartshot("csv", "--help", "gaps").stdout; got != gaps {
		t.Errorf("csv --help gaps:\n%s", got)
	}
	if got := chartshot("csv", "sales.csv", "--help").stdout; got != short {
		t.Errorf("csv sales.csv --help:\n%s", got)
	}
	all := chartshot("help", "csv", "all").stdout
	if !strings.Contains(all, "\nGaps:\nAn empty cell,") || !strings.Contains(all, "\nFlows (--type sankey):\n") || strings.Contains(all, "PART, or all") {
		t.Errorf("help csv all:\n%s", all)
	}
	// --json carries what the text does.
	r := chartshot("help", "csv", "gaps", "--json")
	if !strings.Contains(r.stdout, `"more":"Gaps:\nAn empty cell,`) {
		t.Errorf("help csv gaps --json: %s", r.stdout)
	}
}
