package cli

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/kmoneil/chartshot-cli/internal/report"
)

const ordersCSV = "day,svc,ms,ok\n" +
	"2026-01-01,a,5,9\n" +
	"2026-01-01,b,7,8\n" +
	"2026-01-02,a,6,9\n" +
	"2026-01-02,b,9.5,7\n"

// --print is the table the chart would draw, and each column's summary:
// stdout's, with csv's notes on stderr as ever, and nothing written
// (t256).
func TestCSVPrintIsTheTableTheChartWouldDraw(t *testing.T) {
	r := csvIn(setCSV, "--print")
	want := "month  free  pro\n" +
		"Jan    1210  184\n" +
		"Feb    1342  201\n" +
		"Mar    1503  233\n" +
		"\n" +
		"      n   min  at    max  at    sum     mean  first  last\n" +
		"free  3  1210  Jan  1503  Mar  4055  1351.67   1210  1503\n" +
		"pro   3   184  Jan   233  Mar   618      206    184   233\n"
	if r.code != 0 || r.stdout != want || !strings.HasPrefix(r.stderr, "chartshot csv: line of free, pro by month") {
		t.Fatalf("exit %d\n%s%s", r.code, r.stdout, r.stderr)
	}
}

func TestCSVPrintAfterWhatMakesTheSeries(t *testing.T) {
	for _, c := range []struct {
		name string
		args []string
		want string
	}{
		{"a long table's series, on a time axis", []string{"-y", "ms", "--by", "svc"},
			"day         a    b\n2026-01-01  5    7\n2026-01-02  6  9.5\n\n" +
				"   n  min  at          max  at           sum  mean  first  last\n" +
				"a  2    5  2026-01-01    6  2026-01-02    11   5.5      5     6\n" +
				"b  2    7  2026-01-01  9.5  2026-01-02  16.5  8.25      7   9.5\n"},
		{"rows counted by name", []string{"-x", "svc", "--count"}, "svc  count\na        2\nb        2\n\n"},
		{"a heatmap's cells", []string{"--type", "heatmap", "-x", "day", "--by", "svc", "-y", "ms"}, "day         a    b\n2026-01-01  5    7\n2026-01-02  6  9.5\n\n"},
		{"a pie's slices", []string{"--type", "pie", "-x", "svc", "-y", "ms", "--sum"}, "svc    ms\na      11\nb    16.5\n\n"},
	} {
		r := csvIn(ordersCSV, append(c.args, "--print")...)
		if r.code != 0 || !strings.HasPrefix(r.stdout, c.want) {
			t.Errorf("%s: exit %d\n%s%s\nwant\n%s", c.name, r.code, r.stdout, r.stderr, c.want)
		}
	}
	// Bars along y, each a point with its label beside its number.
	if r := csvIn(setCSV, "--type", "bar-horizontal", "-y", "pro", "--labels", "--highlight", "Feb", "--print"); r.code != 0 || !strings.HasPrefix(r.stdout, "month  pro\nJan    184\nFeb    201\nMar    233\n\n") {
		t.Errorf("bars along y: exit %d\n%s%s", r.code, r.stdout, r.stderr)
	}
	flows := "from,to,n\nweb,cart,5\nweb,exit,3\ncart,paid,2\n"
	if r := csvIn(flows, "--type", "sankey", "--print"); r.code != 0 || !strings.HasPrefix(r.stdout, "flow         value\nweb → cart       5\n") {
		t.Errorf("a sankey's flows: exit %d\n%s%s", r.code, r.stdout, r.stderr)
	}
	// A likert's bars lie about their middle; the table is the shares,
	// the middle answer's halves as one, in the scale's order.
	survey := "who,q1,q2\na,Agree,Disagree\nb,Agree,Neutral\nc,Strongly agree,Agree\n"
	want := "question  Disagree  Neutral  Agree  Strongly agree\n" +
		"q1               0        0     67              33\n" +
		"q2              33       33     33               0\n"
	for _, more := range [][]string{nil, {"--totals"}} {
		if r := csvIn(survey, append([]string{"--type", "likert", "--print"}, more...)...); r.code != 0 || !strings.HasPrefix(r.stdout, want) {
			t.Errorf("a likert %q: exit %d\n%s%s", more, r.code, r.stdout, r.stderr)
		}
	}
}

// Past 200 rows the text leaves out the middle and says how many; the
// summary and --json are of every row.
func TestCSVPrintOfALongTable(t *testing.T) {
	var b strings.Builder
	b.WriteString("n,v\n")
	for i := 1; i <= 1500; i++ {
		b.WriteString("r" + strings.Repeat("0", 4-len(itoa(i))) + itoa(i) + "," + itoa(i) + "\n")
	}
	r := csvIn(b.String(), "--print")
	if r.code != 0 || strings.Count(r.stdout, "\n") != 1+200+1+1+2 ||
		!strings.Contains(r.stdout, "r0100   100\n... 1,300 more rows, which --json has ...\nr1401  1401\n") ||
		!strings.HasSuffix(r.stdout, "v  1500    1  r0001  1500  r1500  1125750  750.5      1  1500\n") {
		t.Fatalf("exit %d\n%s", r.code, r.stdout)
	}
	o := parseObject(t, "csv --print --json", csvIn(b.String(), "--print", "--json"))
	var whole struct {
		Table  report.Table    `json:"table"`
		Option json.RawMessage `json:"option"`
	}
	if err := json.Unmarshal([]byte(csvIn(b.String(), "--print", "--json").stdout), &whole); err != nil {
		t.Fatal(err)
	}
	if o.Exit != 0 || len(whole.Table.Rows) != 1500 || whole.Table.X != "n" || whole.Table.Summary[0].N != 1500 ||
		whole.Table.Summary[0].MaxAt != "r1500" || whole.Option != nil {
		t.Errorf("--json: %+v, %d rows", whole.Table.Summary, len(whole.Table.Rows))
	}
}

func TestCSVPrintMistakes(t *testing.T) {
	inTempDir(t, map[string]string{"signups.csv": setCSV})
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"-o", "x.json"}, "--print writes the table a chart would draw on stdout, and draws and writes nothing: leave out -o, -d, --txt and --ansi"},
		{[]string{"-o", "x.png"}, "--print writes the table"},
		{[]string{"--txt"}, "--print writes the table"},
		{[]string{"--type", "number", "-y", "free"}, "--print reads a chart's series, and a number tile has one number"},
	} {
		r := chartshot(append([]string{"csv", "signups.csv", "--print"}, c.args...)...)
		if r.code != exitUsage || r.stdout != "" || !strings.Contains(r.stderr, c.want) {
			t.Errorf("%q: exit %d, stderr %q; want %q", c.args, r.code, r.stderr, c.want)
		}
	}
	if got := filesIn(t); len(got) != 1 {
		t.Errorf("the directory holds %q", got)
	}
}
