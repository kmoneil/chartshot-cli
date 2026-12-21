package cli

import (
	"fmt"
	"strings"
	"testing"
)

// A long table whose second name begins before its first: x keeps each
// name's own order, by number, in the week's or the year's, or by which
// row follows which, where it came as first met, 02 03 12 01 (t471).
func TestCSVKeepsALongTablesNamesInOrderAlongX(t *testing.T) {
	names := func(r result) string {
		t.Helper()
		if r.code != 0 {
			t.Fatalf("%+v", r)
		}
		return jsonOf(path(t, chartOf(optionOf(t, r)), "xAxis", "data"))
	}
	const months = "month,year,v\n02,2025,1\n03,2025,2\n12,2025,3\n01,2026,4\n02,2026,5\n"
	r := csvIn(months, "-x", "month", "--by", "year", "--type", "heatmap")
	if got := names(r); got != `["01","02","03","04","05","06","07","08","09","10","11","12"]` {
		t.Errorf("months: %s", got)
	}
	if !strings.Contains(r.stderr, "month's names are put in order, 01 to 12, where the file has another first: --order names another") {
		t.Errorf("unsaid: %s", r.stderr)
	}
	// A year's months are drawn whole, as a day's hours are.
	if got := names(csvIn("month,year,v\n3,2025,1\n5,2025,2\n", "-x", "month", "--by", "year", "--type", "heatmap")); got != `["1","2","3","4","5","6","7","8","9","10","11","12"]` {
		t.Errorf("a year of two months: %s", got)
	}
	for _, c := range []struct{ rows, args, want string }{
		{"Wed,a,1\nThu,a,2\nMon,b,1\nWed,b,3\n", "", `["Mon","Wed","Thu"]`},
		{"5,a,1\n10,a,2\n0,b,1\n5,b,3\n", "--type bar", `["0","5","10"]`},
		{"Q3 2025,a,1\nQ4 2025,a,2\nQ2 2025,b,1\nQ3 2025,b,3\n", "", `["Q2 2025","Q3 2025","Q4 2025"]`},
		{"mild,a,1\nhot,a,2\nmild,b,1\nwarm,b,2\nhot,b,3\n", "", `["mild","warm","hot"]`},
		// Orders that cannot both be kept, and names in descending
		// numbers, stay as met; --order and --sort are orders given.
		{"p,a,1\nq,a,2\nq,b,1\np,b,2\n", "", `["p","q"]`},
		{"9,a,1\n3,a,2\n9,b,1\n3,b,2\n", "--type bar", `["9","3"]`},
		{"Wed,a,1\nThu,a,2\nMon,b,1\nWed,b,3\n", "--order Thu", `["Thu","Wed","Mon"]`},
		{"Wed,a,1\nThu,a,2\nMon,b,5\nWed,b,3\n", "--sort desc", `["Thu","Wed","Mon"]`},
		{"9,a,1\n3,a,2\n9,a,4\n3,b,2\n", "--mean --type bar", `["3","9"]`},
	} {
		r := csvIn("k,who,v\n"+c.rows, append([]string{"-x", "k", "--by", "who"}, strings.Fields(c.args)...)...)
		if got := names(r); got != c.want {
			t.Errorf("%q %s: %s, want %s", c.rows, c.args, got, c.want)
		}
	}
}

// The order along x is worked out in time that grows with the rows: a
// long table of many names and many x.
func BenchmarkAlongOrder(b *testing.B) {
	t := &csvTable{header: []string{"k", "who", "v"}, numbers: make([]columnNumbers, 3)}
	for n := range 200 {
		for k := range 500 {
			t.rows = append(t.rows, []string{fmt.Sprintf("x%d", (k+n)%700), fmt.Sprint(n), "1"})
		}
	}
	for b.Loop() {
		t.alongOrder(0, 1, false)
	}
}
