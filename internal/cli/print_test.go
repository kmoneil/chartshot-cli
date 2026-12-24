package cli

import (
	"cmp"
	"encoding/json"
	"regexp"
	"strings"
	"testing"
	"time"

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
	// the middle answer's halves as one, in the scale's order; with
	// --totals, each side's after them (t415).
	survey := "who,q1,q2\na,Agree,Disagree\nb,Agree,Neutral\nc,Strongly agree,Agree\n"
	for more, want := range map[string]string{
		"": "question  Disagree  Neutral  Agree  Strongly agree\n" +
			"q1               0        0     67              33\n" +
			"q2              33       33     33               0\n",
		"--totals": "question  Disagree  Neutral  Agree  Strongly agree  total against  total for\n" +
			"q1               0        0     67              33              0        100\n" +
			"q2              33       33     33               0             33         33\n",
	} {
		args := []string{"--type", "likert", "--print"}
		if more != "" {
			args = append(args, more)
		}
		if r := csvIn(survey, args...); r.code != 0 || !strings.HasPrefix(r.stdout, want) {
			t.Errorf("a likert %q: exit %d\n%s%s", more, r.code, r.stdout, r.stderr)
		}
	}
}

// A row is a point drawn, not a label: a name on two bars, a slice's
// name twice, two points at one x and a date on two lines are each two
// rows, so the table's n and sum are the chart's. The rows were keyed by
// their label, and the later of a name was written over the earlier:
// four bars printed as two rows, n 2 and a sum of 15 where 27 is drawn,
// under a note on stderr that each row is drawn as its own (t263).
func TestCSVPrintHasARowForEachPointDrawn(t *testing.T) {
	long := "day,svc,region,ms\n2026-01-01,a,eu,5\n2026-01-01,b,us,7\n2026-01-02,a,us,6\n2026-01-02,b,eu,9\n"
	for _, c := range []struct {
		name, csv string
		args      []string
		want      string
	}{
		{"a name on two bars", long, []string{"-x", "svc", "-y", "ms"},
			"svc  ms\na     5\nb     7\na     6\nb     9\n\n" +
				"    n  min  at  max  at  sum  mean  first  last\n" +
				"ms  4    5  a     9  b    27  6.75      5     9\n"},
		{"the second of a name in each series' row", "name,a,b\nx,1,2\ny,3,4\nx,5,6\n", nil,
			"name  a  b\nx     1  2\ny     3  4\nx     5  6\n\n"},
		{"a slice's name twice", "name,share\nA,10\nB,20\nA,30\n", []string{"--type", "pie"},
			"name  share\nA        10\nB        20\nA        30\n\n"},
		{"two points at one x", "x,y\n1,2\n1,3\n2,5\n", []string{"--type", "scatter"},
			"x  y\n1  2\n1  3\n2  5\n\n   n  min  at  max  at  sum  mean  first  last\ny  3    2  1     5  2    10  3.33      2     5\n"},
		{"a date on two lines", "when,v\n2026-01-01,1\n2026-01-01,2\n2026-01-02,3\n", nil,
			"when        v\n2026-01-01  1\n2026-01-01  2\n2026-01-02  3\n\n"},
	} {
		r := csvIn(c.csv, append(c.args, "--print")...)
		if r.code != 0 || !strings.HasPrefix(r.stdout, c.want) {
			t.Errorf("%s: exit %d\n%s%s\nwant\n%s", c.name, r.code, r.stdout, r.stderr, c.want)
		}
	}
	var o struct {
		Table struct {
			Rows    []struct{ X string }
			Summary []struct{ N int }
		}
	}
	r := csvIn(long, "-x", "svc", "-y", "ms", "--print", "--json")
	if err := json.Unmarshal([]byte(r.stdout), &o); err != nil || len(o.Table.Rows) != 4 || o.Table.Rows[2].X != "a" || o.Table.Summary[0].N != 4 {
		t.Errorf("--json: %v: %s", err, r.stdout)
	}
}

// A heatmap's cells are a row a label along x, one a column: a label
// twice along x is two rows, and a row's cells stay in it.
// A series drawn for another's sake is no column: a legend's swatch, the
// line under a target's that shows it on any colour; and a column of
// targets across each bar's band is its months', not its 22 band ends
// from -0.5 to 10.5, summed to twice the plan (t275). --rolling's
// numbers behind their mean are named as the column is.
func TestCSVPrintLeavesOutWhatIsDrawnForAnother(t *testing.T) {
	const spend = "Monat,Ausgaben,Plan\n2026-01,50,55\n2026-02,60,\n2026-03,58,60\n"
	want := "Monat  Ausgaben  Plan\nJan          50    55\nFeb          60\nMar          58    60\n\n"
	for _, args := range [][]string{{"--limit", "Plan"}, {"--target", "Plan"}, {"--target", "Plan", "--type", "bar-horizontal"}} {
		r := csvIn(spend, append([]string{"-y", "Ausgaben", "--print"}, args...)...)
		if r.code != 0 || !strings.HasPrefix(r.stdout, want) || !strings.Contains(r.stdout, "\nPlan      2   55  Jan   60  Mar  115") {
			t.Errorf("%q: exit %d\n%s%s", args, r.code, r.stdout, r.stderr)
		}
	}
	if r := csvIn(spend, "-y", "Ausgaben", "--target", "Plan", "--type", "line", "--print"); r.code != 0 || !strings.HasPrefix(r.stdout, "Monat    Ausgaben  Plan\n2026-01        50    55\n") {
		t.Errorf("a line's targets: exit %d\n%s%s", r.code, r.stdout, r.stderr)
	}
	r := csvIn("step,loss\n1,2.3\n2,1.9\n3,2.1\n", "--rolling", "2", "--print")
	if r.code != 0 || !strings.HasPrefix(r.stdout, "step  loss (2-point mean)  loss\n1                           2.3\n2                     2.1   1.9\n") {
		t.Errorf("--rolling: exit %d\n%s%s", r.code, r.stdout, r.stderr)
	}
}

// A long table's measures in a panel for each name are headed with the
// panel's name: Umsatz, Kosten, Umsatz [3], Kosten [4] said nowhere
// which region [3] was (t274). One measure is headed by the names
// alone, and --split's panels by their columns', as they were.
func TestCSVPrintHeadsAPanelsSeriesWithItsName(t *testing.T) {
	const regions = "Monat,Region,Umsatz,Kosten\n2026-01,Nord,10,5\n2026-01,Süd,12,6\n2026-02,Nord,11,5\n2026-02,Süd,13,7\n"
	for _, more := range [][]string{nil, {"--type", "bar"}} {
		r := csvIn(regions, append([]string{"-y", "Umsatz,Kosten", "--by", "Region", "--print"}, more...)...)
		if r.code != 0 || !strings.Contains(r.stdout, "Nord Umsatz  Nord Kosten  Süd Umsatz  Süd Kosten\n") {
			t.Errorf("%q: exit %d\n%s%s", more, r.code, r.stdout, r.stderr)
		}
	}
	if r := csvIn(regions, "-y", "Umsatz", "--by", "Region", "--print"); !strings.HasPrefix(r.stdout, "Monat    Nord  Süd\n") {
		t.Errorf("one measure:\n%s%s", r.stdout, r.stderr)
	}
	if r := csvIn(setCSV, "--split", "--print"); !strings.HasPrefix(r.stdout, "month  free  pro\n") {
		t.Errorf("--split:\n%s%s", r.stdout, r.stderr)
	}
}

func TestAHeatmapsTableHasARowForEachPlaceAlongX(t *testing.T) {
	o, _ := orderedObject([]byte(`{"xAxis":{"type":"category","data":["Mon","Tue","Mon"]},"yAxis":{"type":"category","data":["am","pm"]},
		"series":[{"type":"heatmap","data":[[0,0,1],[0,1,2],[1,0,3],[1,1,4],[2,0,5],[2,1,6]]}]}`))
	got := drawnTable(o, "day", time.UTC).text()
	if want := "day  am  pm\nMon   1   2\nTue   3   4\nMon   5   6\n\n"; !strings.HasPrefix(got, want) {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

// A file that is the grid prints as it is: its rows as rows, its header
// along the top, and the sums under it of the columns shown. Its rows
// printed as columns: the row cat 9,1 read cat 9 4 under the file's own
// head (t362).
func TestCSVPrintOfAHeatmapFileKeepsItsRows(t *testing.T) {
	const matrix = "true \\ predicted,cat,dog\ncat,9,1\ndog,4,6\n"
	r := csvIn(matrix, "--type", "heatmap", "--print")
	want := "true \\ predicted  cat  dog\ncat                 9    1\ndog                 4    6\n\n"
	if r.code != 0 || !strings.HasPrefix(r.stdout, want) ||
		!strings.Contains(r.stdout, "\ncat  2    4  dog    9  cat   13   6.5      9     4\n") {
		t.Errorf("exit %d\n%s%s\nwant\n%s", r.code, r.stdout, r.stderr, want)
	}
	// As the bars of the same file print it.
	bars := csvIn(matrix, "--print")
	if got, _, _ := strings.Cut(bars.stdout, "\n\n"); !strings.HasPrefix(r.stdout, got+"\n\n") {
		t.Errorf("the heatmap's table is not the bars':\n%s\n%s", r.stdout, bars.stdout)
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

// A table's rows read as the chart does (t302): -n's count beside its
// name, where its line broke each row in two; a month as a month, where
// it was its first day; and a likert's shares with no sum, mean, first
// or last, which add up shares of different questions.
func TestCSVPrintReadsAsTheChartDoes(t *testing.T) {
	r := csvIn("role,s\ndev,7\ndev,8\nops,6\nops,9\nops,5\n", "-x", "role", "-y", "s", "--mean", "-n", "--print")
	if !strings.HasPrefix(r.stdout, "role             s\ndev (n = 2)    7.5\nops (n = 3)  6.667\n\n") {
		t.Errorf("-n:\n%s", r.stdout)
	}
	if r := csvIn("m,v\n2026-01,5\n2026-02,7\n", "--print"); !strings.HasPrefix(r.stdout, "m        v\n2026-01  5\n2026-02  7\n") {
		t.Errorf("months:\n%s", r.stdout)
	}
	if r := csvIn("y,v\n2024,5\n2025,7\n", "--print"); !strings.HasPrefix(r.stdout, "y     v\n2024  5\n2025  7\n") {
		t.Errorf("years:\n%s", r.stdout)
	}
	survey := "who,q1,q2\na,Agree,Disagree\nb,Agree,Neutral\nc,Strongly agree,Agree\n"
	r = csvIn(survey, "--type", "likert", "--totals", "--print")
	if !strings.Contains(r.stdout, "\n                n  min  at  max  at\nDisagree        2    0  q1   33  q2\n") {
		t.Errorf("a likert's summary:\n%s", r.stdout)
	}
	var whole struct {
		Table report.Table `json:"table"`
	}
	if err := json.Unmarshal([]byte(csvIn(survey, "--type", "likert", "--print", "--json").stdout), &whole); err != nil || whole.Table.Summary[0].Sum != nil || whole.Table.Summary[0].Max == nil {
		t.Errorf("--json: %v %+v", err, whole.Table.Summary)
	}
}

// --print reads each point by its series' own axes (t554): a candle's
// open was printed as its date, a bar's date along x as its number, dots
// by their place under series 2, and a waterfall's clear bars as series 1.
func TestCSVPrintReadsAPointByItsAxes(t *testing.T) {
	const candles = "Date,Open,High,Low,Close,Volume\n2026-01-01,1,5,0.5,3,100\n2026-01-02,3,6,2,4,200\n2026-01-05,4,7,3,5,150\n"
	const days = "day,n\n2026-01-01,3\n2026-01-02,5\n2026-01-04,4\n"
	const teams = "team,n\nred,3\nred,5\nblue,4\nblue,8\n"
	for _, c := range []struct {
		name, csv string
		args      []string
		want      string
	}{
		{"candles", candles, []string{"--type", "candlestick"},
			"Date        Open  High  Low  Close  Volume\n2026-01-01     1     5  0.5      3     100\n2026-01-02     3     6    2      4     200\n2026-01-05     4     7    3      5     150\n\n"},
		{"bars along x by date", days, []string{"--type", "bar-horizontal"},
			"day         n\n2026-01-01  3\n2026-01-02  5\n2026-01-04  4\n\n   n  min  at          max  at          sum  mean  first  last\nn  3    3  2026-01-01    5  2026-01-02   12     4      3     4\n"},
		{"seconds", "at,n\n2026-01-01T00:00:00,3\n2026-01-01T00:00:30,5\n2026-01-01T00:01:00,4\n", nil,
			"at                   n\n2026-01-01 00:00:00  3\n2026-01-01 00:00:30  5\n2026-01-01 00:01:00  4\n\n"},
		{"small numbers", "k,v\na,0.0000004\nb,0.0000021\nc,0.0031\n", nil,
			"k          v\na  0.0000004\nb  0.0000021\nc     0.0031\n\n   n        min  at     max  at        sum        mean      first    last\nv  3  0.0000004  a   0.0031  c   0.0031025  0.00103417  0.0000004  0.0031\n"},
		{"a waterfall", "step,n\nstart,100\nup,20\ndown,-30\n", []string{"--type", "waterfall"},
			"step     n   +   −\nstart  100\nup          20\ndown            30\nTotal   90\n\n"},
		{"dots over bars", teams, []string{"--mean", "--points"},
			"team  n  n rows\nred   4       3\nred           5\nblue  6       4\nblue          8\n\n"},
		{"dots over two lines", "day,n,m\n2026-01-01,3,1\n2026-01-01,5,2\n2026-01-02,4,3\n2026-01-02,8,9\n", []string{"--mean", "--points"},
			"day         n    m  n rows  m rows\n2026-01-01  4  1.5       3       1\n2026-01-01               5       2\n2026-01-02  6    6       4       3\n2026-01-02               8       9\n\n"},
		{"lowest to highest", teams, []string{"--low-high"},
			"team  n low  n high\nred       3       5\nblue      4       8\n\n"},
		{"lowest to highest, under 0 and across it", "day,v\n2026-01-01,-1\n2026-01-01,3\n2026-01-02,-9\n2026-01-02,-2\n", []string{"--low-high"},
			"day         v low  v high\n2026-01-01     -1       3\n2026-01-02     -9      -2\n\n"},
	} {
		r := csvIn(c.csv, append(c.args, "--print")...)
		if r.code != 0 || !strings.HasPrefix(r.stdout, c.want) {
			t.Errorf("%s: exit %d\n%s%s\nwant\n%s", c.name, r.code, r.stdout, r.stderr, c.want)
		}
	}

	// A sum past the largest number is none, where --json exited 9.
	r := csvIn("k,v\na,1e308\nb,1e308\n", "--print", "--json")
	var o struct {
		Table struct {
			Summary []map[string]any
		}
	}
	if err := json.Unmarshal([]byte(r.stdout), &o); err != nil || r.code != 0 || len(o.Table.Summary) != 1 ||
		o.Table.Summary[0]["min"] != 1e308 || o.Table.Summary[0]["sum"] != nil || o.Table.Summary[0]["mean"] != nil {
		t.Errorf("a sum past every number: exit %d, %v\n%.300s", r.code, err, r.stdout)
	}
}

// Of every type, no column is one the file has no name for, and no cell
// a date in milliseconds.
func TestCSVPrintOfEveryType(t *testing.T) {
	const days = "day,a,b\n2026-01-01,3,2\n2026-01-02,5,1\n2026-01-04,4,6\n"
	files := map[string]string{
		"sankey": "from,to,n\nweb,api,2\napi,db,1\n", dependencyKind: "from,to\nweb,api\napi,db\n",
		rocKind: "label,x\n0,0.1\n1,0.9\n0,0.4\n1,0.3\n", prKind: "label,x\n0,0.1\n1,0.9\n0,0.4\n1,0.3\n",
		"treemap": "path,size\na/b,2\na/c,3\n", "likert": "who,Easy\np,Agree\nq,Disagree\nr,Strongly agree\n",
		"candlestick": "Date,Open,High,Low,Close\n2026-01-01,1,5,0.5,3\n2026-01-02,3,6,2,4\n",
		rangeKind:     "task,start,end\nx,2026-01-01,2026-01-03\ny,2026-01-02,2026-01-05\n",
	}
	args := map[string][]string{"scatter": {"-x", "a", "-y", "b"}, "calendar": {"-y", "a"}, "pie": {"-y", "a"}, "waterfall": {"-y", "a"}}
	stamp := regexp.MustCompile(`\d{12}`)
	for _, kind := range csvTypes {
		if kind == "number" || kind == "sparkline" {
			continue
		}
		csv := cmp.Or(files[kind], days)
		r := csvIn(csv, append([]string{"--type", kind, "--print"}, args[kind]...)...)
		if r.code != 0 || strings.Contains(r.stdout, "series ") || stamp.MatchString(r.stdout) || strings.Count(r.stdout, "\n") < 3 {
			t.Errorf("%s: exit %d\n%s%s", kind, r.code, r.stdout, r.stderr)
		}
	}
}
