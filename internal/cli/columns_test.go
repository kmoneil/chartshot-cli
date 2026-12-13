package cli

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/kmoneil/chartshot-cli/internal/exitcode"
)

// csv --columns says each column as csv reads it, and draws nothing
// (t161): what it holds, its range or names, and its blanks.
func TestCSVColumnsSaysHowEachColumnReads(t *testing.T) {
	const file = "date,revenue,margin,typo,team,id,Docs,note,month\n" +
		"2026-01-05,$1234,45%,1,A,1,Agree,,Jan\n" +
		"2026-01-12,,47%,2,B,2,Strongly agree,,Feb\n" +
		",$1388,44%,x3,A,3,Disagree,,Mar\n"
	r := csvIn(file, "--columns")
	want := "stdin: 9 columns, 3 rows\n" +
		"  date     dates: 2026-01-05 to 2026-01-12, 2 dates, and as x its blank cells make it labels; 1 blank\n" +
		"  revenue  numbers: $1,234 to $1,388; 1 blank\n" +
		"  margin   numbers: 44% to 47%\n" +
		"  typo     mixed: line 4 is \"x3\", not a number (--gaps draws it, with a gap there): csv leaves the column out\n" +
		"  team     labels: 2 names, A 2 and B 1\n" +
		"  id       numbers: 1 to 3\n" +
		"  Docs     answers: Disagree to Strongly agree, 3 different answers given\n" +
		"  note     empty: no cell holds anything\n" +
		"  month    time: Jan to Mar, kept as labels\n"
	if r.code != exitOK || r.stdout != want {
		t.Errorf("exit %d, stdout:\n%s\nwant:\n%s\nstderr %q", r.code, r.stdout, want, r.stderr)
	}
	// --gaps reads the typo as a gap, as a chart would; and labels each
	// on a row of their own are said so.
	if r := csvIn(file, "--columns", "--gaps"); !strings.Contains(r.stdout, "  typo     numbers: 1 to 2, 1 cell that is not a number kept as a gap (--gaps)\n") {
		t.Errorf("--gaps: %s", r.stdout)
	}
	// A decimal comma is said where it shows: 1.200 is twelve hundred.
	if r := csvIn("d;Umsatz;n\n2026-01-05;1.200,50 €;5\n2026-01-12;900,00 €;7\n", "--columns"); !strings.Contains(r.stdout, "  Umsatz  numbers: 900 € to 1.200,5 €, a decimal comma\n  n       numbers: 5 to 7\n") {
		t.Errorf("a decimal comma: %s", r.stdout)
	}
	// A total under the table is no row of it, as a chart has it.
	if r := csvIn("m,n\n2026-01,5\n2026-02,7\nSumme,12\n", "--columns"); !strings.Contains(r.stdout, "stdin: 2 columns, 2 rows\n  m  dates: 2026-01 to 2026-02, 2 dates\n") ||
		!strings.Contains(r.stderr, "chartshot csv: left out below the data, line 4 (Summe, a total)\n") {
		t.Errorf("a total: %+v", r)
	}
	if r := csvIn("who,n\nAnn,1\nBo,2\n", "--columns"); !strings.Contains(r.stdout, "  who  labels: 2 names, each on one row\n") {
		t.Errorf("each its own: %s", r.stdout)
	}
	var asked struct {
		Columns []struct {
			Name, Reads, Said string
			Blank             int
		}
		Option json.RawMessage
	}
	r = csvIn(file, "--columns", "--json")
	if err := json.Unmarshal([]byte(r.stdout), &asked); err != nil || len(asked.Columns) != 9 || asked.Option != nil ||
		asked.Columns[1].Reads != "numbers" || asked.Columns[1].Said != "$1,234 to $1,388" || asked.Columns[1].Blank != 1 {
		t.Errorf("--json: %v %s", err, r.stdout)
	}
	for _, args := range [][]string{{"-y", "revenue"}, {"--type", "bar"}, {"-o", "x.json"}} {
		r := csvIn(file, append([]string{"--columns"}, args...)...)
		if r.code != exitUsage || r.stdout != "" || !strings.Contains(r.stderr, "--columns reads the file and draws nothing: leave out "+args[0]) {
			t.Errorf("%q: %+v", args, r)
		}
	}
}

// A date that is none, among dates, is refused by its line as a number
// that is none is (t312): one typo, 2026-13-12, made a line along 90
// nights bars of labels, exit 0, and --columns named the first good date
// as the column's cell that was not a number.
func TestCSVRefusesADateThatIsNone(t *testing.T) {
	const nights = "date,v\n2026-09-10,1\n2026-09-11,2\n2026-13-12,3\n2026-09-13,4\n"
	r := csvIn(nights)
	if r.code != exitcode.MalformedInput.Int() || !strings.Contains(r.stderr, `stdin, line 4: date is "2026-13-12", which is no date, among dates`) ||
		!strings.Contains(r.stderr, "its month 01 to 12 and its day one the month has") {
		t.Errorf("exit %d: %s", r.code, r.stderr)
	}
	if r := csvIn(nights, "--columns"); !strings.Contains(r.stdout, "  date  mixed: 2026-09-10 to 2026-09-13, 3 dates, and line 4's \"2026-13-12\", which is no date: as x csv refuses it\n") {
		t.Errorf("--columns: %s", r.stdout)
	}
	// Each named, and dotted days too; under --by as well.
	r = csvIn("d,runner,v\n30.02.2026,a,1\n01.03.2026,a,2\n2026-02-31,b,3\n02.03.2026,b,4\n", "--by", "runner")
	if r.code != exitcode.MalformedInput.Int() || !strings.Contains(r.stderr, `d holds 2 cells written as dates that are none, line 2's "30.02.2026" and line 4's "2026-02-31"`) {
		t.Errorf("two: exit %d: %s", r.code, r.stderr)
	}
	// A column of no date is labels as it was: a fiscal year, 2026-27,
	// is no month, and a column of labels may hold a date-shaped one.
	for _, labels := range []string{"y,v\n2025-26,1\n2026-27,2\n", "y,v\nalpha,1\n2026-13-12,2\n"} {
		if r := csvIn(labels); r.code != exitOK {
			t.Errorf("%q: exit %d: %s", labels, r.code, r.stderr)
		}
	}
}
