package cli

import (
	"fmt"
	"strings"
	"testing"
)

// A description counts what the option holds, not the table's rows: a
// row with no number draws nothing (t569).
func TestCSVDescribesAsManyAsAreDrawn(t *testing.T) {
	const gaps = "k,v\na,3\nb,0\nc,\nd,5\n"
	survey := "id,team,q\n"
	for i := range 100 {
		survey += fmt.Sprintf("%d,t%d,%s\n", i, i%4, []string{"Agree", "Neutral", "Disagree"}[i%3])
	}
	for _, c := range []struct {
		name, in, args, says string
		// drawn is how many numbers the option's series hold, where the
		// description says as many.
		drawn int
	}{
		{"a pie", gaps, "--type pie", ", 3 slices: largest d 5, 63%.", 3},
		{"bars", gaps, "", ", 3 bars: highest d 5, lowest b 0.", 3},
		{"one bar", "k,v\na,\nb,7\n", "", "Bar chart of v by k, 1 bar: b 7.", 1},
		{"bars along x", gaps, "--type bar-horizontal", ", 3 bars: highest", 3},
		{"bars of two columns, one short", "k,v,w\na,3,1\nb,0,\nc,,\nd,5,2\n", "", ", 5 bars in all.", 5},
		{"bars of two columns alike", "k,v,w\na,3,1\nb,0,3\n", "", ", 2 bars each.", 4},
		{"a scatter", "x,y\n1,2\n2,\n3,4\n", "--type scatter", ", 2 points: x 1 to 3", 2},
		{"candles", "date,open,high,low,close\n2026-01-01,1,3,1,2\n2026-01-02,,,,\n2026-01-03,2,4,1,3\n2026-01-04,3,5,2,4\n", "--type candlestick", ", 3 candles: closing at 2 first and 4 last", 0},
		{"a forest plot with a row of no interval", "k,v,lo,hi\na,1,0.5,2\nb,2,,\nc,3,2,4\n", "-y v --low lo --high hi --target 0", ", 3 rows, 2 with their intervals, against 0.", 0},
		{"a forest plot with one interval", "k,v,lo,hi\na,1,-0.5,2\nb,2,,\n", "-y v --low lo --high hi --target 0", ", 2 rows, 1 with its interval, against 0: its interval crosses it.", 0},
		{"a forest plot with them all", "k,v,lo,hi\na,1,-0.5,2\nb,2,-1,3\n", "-y v --low lo --high hi --target 0", ", 2 rows, each with its interval, against 0: every interval crosses it.", 0},
		{"a survey by team", survey, "--type likert -y q --by team", "Disagree to Agree, of 100 rows.", 0},
		{"a day's hours", "day,hour,v\n1,3,1\n1,20,5\n2,9,2\n2,20,3\n", "-x hour --by day -y v --type heatmap", ", 24 by 2 cells: ", 0},
		{"changes, none at the first", "m,v\n2026-01,10\n2026-02,11\n2026-03,13\n2026-04,16\n", "--change", " by m, Feb to Apr 2026: 10.00% to 23.08%.", 0},
		{"a line with no ends", "m,v\n2026-01,\n2026-02,3\n2026-03,4\n2026-04,\n", "", " by m, Feb to Mar 2026: 3 to 4.", 0},
		{"six marks", "m,v\n2026-01,1\n2026-02,3\n2026-03,4\n", "--mark 2026-01=a --mark 2026-02=b --mark 2026-03=c --mark 2026-01=d --mark 2026-02=e --mark 2026-03=f", " Marked: a (2026-01), b (2026-02), c (2026-03) and 3 more.", 0},
	} {
		o := chartOf(optionOf(t, csvIn(c.in, strings.Fields(c.args)...)))
		said := path(t, o, "aria", "label", "description").(string)
		if !strings.Contains(said, c.says) {
			t.Errorf("%s: %q, want %q", c.name, said, c.says)
		}
		if n := numbersHeld(path(t, o, "series").([]any)); c.drawn > 0 && n != c.drawn {
			t.Errorf("%s: %d numbers in the option, want %d", c.name, n, c.drawn)
		}
	}
	// A survey's hint counts its questions once.
	questions := "id,a,b,c,d,e,f\n1,Agree,Agree,Agree,Agree,Agree,Agree\n2,Disagree,Disagree,Disagree,Disagree,Disagree,Disagree\n"
	if r := csvIn(questions, "--count", "-x", "a"); strings.Contains(r.stderr, "more and") {
		t.Errorf("a survey: %s", r.stderr)
	}
}

// numbersHeld is how many items of the series' data hold a number.
func numbersHeld(series []any) int {
	n := 0
	for _, s := range series {
		data, _ := s.(map[string]any)["data"].([]any)
		for _, item := range data {
			if m, ok := item.(map[string]any); ok {
				item = m["value"]
			}
			if pair, ok := item.([]any); ok {
				item = pair[len(pair)-1]
			}
			if _, ok := item.(float64); ok {
				n++
			}
		}
	}
	return n
}

// The series a description names are not counted again as more of them.
func TestAltCountsNoSeriesItsLeadNames(t *testing.T) {
	parts := []altPart{{" a: 1 to 2, high 99.", " a: 1 to 2."}, {" b: 1 to 2, high 99.", " b: 1 to 2."}}
	lead := strings.Repeat("x", altMost-15) + "."
	if got := altFitted(lead, parts); got != lead+" a: 1 to 2." {
		t.Errorf("room for one: %q", got)
	}
	lead = strings.Repeat("x", altMost-3) + "."
	if got := altFitted(lead, parts); got != lead {
		t.Errorf("room for none: %q", got)
	}
	parts = append(parts, parts...)
	lead = "4 series, " + strings.Repeat("x", altMost-60) + "."
	if got := altFitted(lead, parts); !strings.HasSuffix(got, " more series.") {
		t.Errorf("series only counted: %q", got)
	}
}
