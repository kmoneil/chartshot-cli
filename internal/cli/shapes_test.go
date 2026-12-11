package cli

import (
	"strings"
	"testing"

	"github.com/kmoneil/chartshot-cli/internal/exitcode"
)

// A table written another way than a CSV is read as its rows, and a
// note says as what (t259).
func TestCSVReadsATableWrittenAnotherWay(t *testing.T) {
	table := "month  free  pro\nJan    1210  184\nFeb    1342  201\nMar    1503  233\n\n"
	for _, c := range []struct {
		name, in, note string
	}{
		{"a list of objects", `[{"month":"Jan","free":1210,"pro":184},{"month":"Feb","free":1342,"pro":201},{"month":"Mar","free":1503,"pro":233}]`,
			"read as JSON, 3 rows of 3 columns"},
		{"a list of lists", `[["month","free","pro"],["Jan",1210,184],["Feb",1342,201],["Mar",1503,233]]`, "read as JSON, 3 rows of 3 columns"},
		{"an object with the list in it", `{"meta": {"page": 1}, "data": [{"month":"Jan","free":1210,"pro":184},{"month":"Feb","free":1342,"pro":201},{"month":"Mar","free":1503,"pro":233}]}`,
			"read as JSON, the rows under data, 3 rows of 3 columns"},
		{"an object a line", "{\"month\":\"Jan\",\"free\":1210,\"pro\":184}\n{\"month\":\"Feb\",\"free\":1342,\"pro\":201}\n\n{\"month\":\"Mar\",\"free\":1503,\"pro\":233}\n",
			"read as JSON, an object a line, 3 rows of 3 columns"},
		{"a Markdown table", "| month | free | pro |\n|:--|--:|--:|\n| Jan | 1210 | 184 |\n| Feb | 1342 | 201 |\n| Mar | 1503 | 233 |\n", "read as a Markdown table, 3 rows of 3 columns"},
		{"columns lined up", "month   free   pro\nJan     1210   184\nFeb     1342   201\nMar     1503   233\n", "read as columns divided by spaces, 3 rows of 3 columns"},
		{"columns a space apart", "month free pro\nJan 1210 184\nFeb 1342 201\nMar 1503 233\n", "read as columns divided by spaces, 3 rows of 3 columns"},
	} {
		r := csvIn(c.in, "--print")
		if r.code != 0 || !strings.HasPrefix(r.stdout, table) || !strings.Contains(r.stderr, "chartshot csv: "+c.note+"\n") {
			t.Errorf("%s: exit %d\n%s%s", c.name, r.code, r.stdout, r.stderr)
		}
	}
	// A CSV is read as it was, with no note.
	if r := csvIn(setCSV, "--print"); !strings.HasPrefix(r.stdout, table) || strings.Contains(r.stderr, "read as") {
		t.Errorf("a CSV: %+v", r)
	}
}

func TestCSVReadsJSONCellsAsWritten(t *testing.T) {
	// A key some rows lack is an empty cell, null too; a number is as it
	// is written; a name of two words keeps its space.
	in := `[{"city":"New York","n":1.50,"tags":["a","b"]},{"city":"Oslo","n":null},{"city":"Rome","extra":true,"n":3}]`
	r := csvIn(in, "--columns")
	for _, want := range []string{"stdin: 4 columns, 3 rows", "city   labels: 3 names", "n      numbers: 1.5 to 3; 1 blank"} {
		if !strings.Contains(r.stdout, want) {
			t.Errorf("--columns lacks %q:\n%s%s", want, r.stdout, r.stderr)
		}
	}
	spaced := "NAME         CPU  MEM\napi server    12   40\nweb            9   31\n"
	if r := csvIn(spaced, "--print"); r.code != 0 || !strings.HasPrefix(r.stdout, "NAME        CPU  MEM\napi server   12   40\nweb           9   31\n") {
		t.Errorf("a name of two words: %+v", r)
	}
}

func TestCSVRefusesJSONWithNoTable(t *testing.T) {
	for _, in := range []string{`{"a": 1}`, `[1, 2, 3]`, `[]`, `{"data": {"x": 1}}`} {
		r := csvIn(in)
		if r.code != exitcode.MalformedInput.Int() || r.stdout != "" || !strings.Contains(r.stderr, "stdin is JSON with no table in it: csv reads a list of objects, a row each") {
			t.Errorf("%s: exit %d, %q", in, r.code, r.stderr)
		}
	}
	// What only begins as JSON is read as the CSV it may be, and judged so.
	if r := csvIn("[a],b\n1,2\n", "--print"); r.code != 0 {
		t.Errorf("a CSV whose header begins with a bracket: %+v", r)
	}
}
