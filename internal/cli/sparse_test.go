package cli

import (
	"fmt"
	"strings"
	"testing"
)

// logged is a file of rows steps, train at each and val at those val says.
func logged(rows int, val func(step int) bool) string {
	var b strings.Builder
	b.WriteString("step,train_loss,val_loss\n")
	for s := range rows {
		v := ""
		if val(s) {
			v = fmt.Sprintf("%.3f", 3-float64(s)/float64(rows))
		}
		fmt.Fprintf(&b, "%d,%.4f,%s\n", s, 2.5-float64(s%7)/10-float64(s)/float64(rows), v)
	}
	return b.String()
}

// A column logged at every hundredth row beside one at each is a line
// joined across the rows between (t481), where it was lone dots; one that
// misses a row it should have breaks there, and a short line's gaps stay.
func TestCSVJoinsALineLoggedEveryFewRows(t *testing.T) {
	joined := func(csv string, args ...string) (bool, string) {
		t.Helper()
		r := csvIn(csv, append([]string{"--type", "line"}, args...)...)
		if r.code != 0 {
			t.Fatalf("%+v", r)
		}
		s := path(t, chartOf(optionOf(t, r)), "series", 1).(map[string]any)
		return s["connectNulls"] == true, r.stderr
	}
	every10 := func(s int) bool { return s%10 == 0 || s == 98 }
	for _, args := range [][]string{nil, {"--split"}} {
		if ok, said := joined(logged(99, every10), args...); !ok || !strings.Contains(said, "val_loss has a number every 10 rows (11 of them): joined across the rows between, which are not gaps") {
			t.Errorf("%v: %v %s", args, ok, said)
		}
	}
	for name, c := range map[string]struct {
		csv  string
		args []string
	}{
		"one missed":       {logged(99, func(s int) bool { return s%10 == 0 && s != 50 }), nil},
		"two numbers":      {logged(99, func(s int) bool { return s == 3 || s == 60 }), nil},
		"a gap in a line":  {logged(99, func(s int) bool { return s != 40 }), nil},
		"a short line":     {logged(20, func(s int) bool { return s%5 == 0 }), nil},
		"every other week": {logged(99, func(s int) bool { return s%20 < 10 }), nil},
	} {
		if ok, said := joined(c.csv, c.args...); ok || strings.Contains(said, "which are not gaps") {
			t.Errorf("%s: joined: %s", name, said)
		}
	}
}

// Numbers alone that are not evenly spaced are dots, each drawn, on an
// axis of labels too, where the server drew those at a label alone: two
// of 26 (t481).
func TestCSVDrawsEachLoneNumberOnAnAxisOfLabels(t *testing.T) {
	uneven := func(s int) bool { return s%10 == 0 && s != 50 }
	for _, args := range [][]string{{"--type", "line"}, {"--type", "line", "--split"}} {
		o := chartOf(optionOf(t, csvIn(logged(99, uneven), args...)))
		if path(t, o, "series", 1).(map[string]any)["showAllSymbol"] != true || path(t, o, "series", 0).(map[string]any)["showAllSymbol"] == true {
			t.Errorf("%v: %s", args, jsonOf(path(t, o, "series", 1)))
		}
	}
}
