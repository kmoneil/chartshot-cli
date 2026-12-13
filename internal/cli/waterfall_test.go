package cli

import (
	"strings"
	"testing"

	"github.com/kmoneil/chartshot-cli/internal/exitcode"
)

// profit is the embedded example's numbers (bar-waterfall) as a file
// writes them: where they start, each step, and where they end.
const profit = "Item,Amount\nRevenue,420\nCosts,-160\nSalaries,-110\nMarketing,-45\nInterest,30\nTax,-35\nProfit,100\n"

// --type waterfall floats a bar a step from the running total to the
// next (t281), as the example does by hand: a bar no colour under each,
// the whole bars, the steps up and the steps down each a series, each
// bar's amount written by it with its sign. The first row is whole;
// the last, where the steps before it end, is drawn as their total, and
// said.
func TestCSVDrawsAWaterfall(t *testing.T) {
	r := csvIn(profit, "--type", "waterfall")
	o := optionOf(t, r)
	for n, want := range []string{
		`[0,260,150,105,105,100,0]`,
		`[{"label":{"formatter":"420"},"value":420},"-","-","-","-","-",{"label":{"formatter":"100"},"value":100}]`,
		`["-","-","-","-",{"label":{"formatter":"+30"},"value":30},"-","-"]`,
		`["-",{"label":{"formatter":"−160"},"value":160},{"label":{"formatter":"−110"},"value":110},{"label":{"formatter":"−45"},"value":45},"-",{"label":{"formatter":"−35"},"value":35},"-"]`,
	} {
		if got := jsonOf(path(t, o, "series", n, "data")); got != want {
			t.Errorf("series %d:\n got %s\nwant %s", n, got, want)
		}
	}
	for n, colour := range []string{"transparent", "palette(0)", upColour, downColour} {
		if got := path(t, o, "series", n, "itemStyle", "color"); got != colour || path(t, o, "series", n, "stack") != "waterfall" {
			t.Errorf("series %d: %v, stack %v", n, got, path(t, o, "series", n, "stack"))
		}
	}
	if got := jsonOf(path(t, o, "xAxis", "data")); got != `["Revenue","Costs","Salaries","Marketing","Interest","Tax","Profit"]` {
		t.Errorf("x: %s", got)
	}
	if got := path(t, o, "aria", "label", "description"); got != "Waterfall chart of Amount by Item, from Revenue, 420, to Profit, 100, in 5 steps." {
		t.Errorf("description %v", got)
	}
	if want := "chartshot csv: waterfall of Amount by Item (labels), 7 rows\nchartshot csv: line 8, Profit, is where the steps before it end, 100, and is drawn as their total, from 0\n"; r.stderr != want {
		t.Errorf("stderr:\n%s\nwant\n%s", r.stderr, want)
	}

	// A total under the table, as an export writes one, is the closing
	// bar, not a row left out; where the rows do not add up to it,
	// stderr says so first, as of any total. With none, one is added,
	// in the chart's language.
	german := "Posten;Betrag\nUmsatz;1.250.000\nWareneinsatz;-480.000\nZinsertrag;12.300\nSumme;782.300\n"
	r = csvIn(german, "--type", "waterfall", "--locale", "de")
	if got := jsonOf(path(t, chartOf(optionOf(t, r)), "xAxis", "data")); got != `["Umsatz","Wareneinsatz","Zinsertrag","Summe"]` || strings.Contains(r.stderr, "left out") {
		t.Errorf("Summe: %s\n%s", got, r.stderr)
	}
	r = csvIn(strings.Replace(german, "782.300", "700.000", 1), "--type", "waterfall", "--locale", "de")
	if !strings.Contains(r.stderr, "chartshot csv: Betrag: line 5's total, 700.000, is 82.300 less than its cells add up to, 782.300") {
		t.Errorf("a total off:\n%s", r.stderr)
	}
	r = csvIn("Posten;Betrag\nUmsatz;100\nKosten;-40\nZinsen;5\n", "--type", "waterfall", "--locale", "de")
	if got := jsonOf(path(t, chartOf(optionOf(t, r)), "xAxis", "data")); got != `["Umsatz","Kosten","Zinsen","Gesamt"]` {
		t.Errorf("added: %s", got)
	}
	if got := jsonOf(path(t, chartOf(optionOf(t, r)), "series", 1, "data", 3, "value")); got != "65" {
		t.Errorf("added: %s", got)
	}

	for argv, want := range map[string]string{
		"--type waterfall --split":     "a waterfall is one row of steps: leave out --split",
		"--type waterfall --sort desc": "a waterfall's steps follow one another, in the file's order: leave out --sort",
	} {
		if r := csvIn(profit, strings.Fields(argv)...); r.code != exitUsage || !strings.Contains(r.stderr, want) {
			t.Errorf("%s: %+v\nwant %q", argv, r, want)
		}
	}
	if r := csvIn("a,b\nStart,10\nLoss,-30\n", "--type", "waterfall"); r.code != exitUsage ||
		!strings.Contains(r.stderr, "the waterfall's running total goes below 0 at line 3, Loss, and csv draws a waterfall at 0 and over") {
		t.Errorf("below 0: %+v", r)
	}
	if r := csvIn("a,b,c\nStart,10,1\nUp,5,2\n", "--type", "waterfall"); r.code != exitUsage || !strings.Contains(r.stderr, "a waterfall draws one column of steps, and 2 are drawn (b and c): give -y one of them") {
		t.Errorf("two columns: %+v", r)
	}
	if r := csvIn("a,b\nStart,10\nUp,\nMore,3\n", "--type", "waterfall"); r.code != exitcode.MalformedInput.Int() || !strings.Contains(r.stderr, "line 3, Up, has no amount in b") {
		t.Errorf("a gap: %+v", r)
	}
}
