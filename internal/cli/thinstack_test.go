package cli

import (
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/kmoneil/chartshot-cli/internal/exitcode"
)

// minutesIn is the time m minutes into 2026.
func minutesIn(m int) string {
	return time.Date(2026, 1, 1, 0, m, 0, 0, time.UTC).Format("2006-01-02T15:04")
}

// stackedTimes is a file of rows hours, each of its columns a wave of its
// own, no two highest on one row.
func stackedTimes(rows, columns int) string {
	var b strings.Builder
	b.WriteString("at")
	for c := range columns {
		fmt.Fprintf(&b, ",c%d", c)
	}
	for r := range rows {
		b.WriteString("\n" + minutesIn(r*60))
		for c := range columns {
			fmt.Fprintf(&b, ",%.2f", 10+5*math.Sin(float64(r*(c+3))/7+float64(c)))
		}
	}
	return b.String() + "\n"
}

// drawnStack is, for each point of the lines of o's stack named, the x's
// that stand on one another there, and their sum: what is drawn.
func drawnStack(t *testing.T, o, name string) (xs [][]string, tops []float64) {
	t.Helper()
	var option struct {
		Option json.RawMessage `json:"option"`
	}
	if json.Unmarshal([]byte(o), &option) == nil && option.Option != nil {
		o = string(option.Option)
	}
	var chart struct {
		Series []struct {
			Stack string   `json:"stack"`
			Data  [][2]any `json:"data"`
		} `json:"series"`
	}
	if err := json.Unmarshal([]byte(o), &chart); err != nil {
		t.Fatalf("%v: %.300s", err, o)
	}
	for _, s := range chart.Series {
		if s.Stack != name {
			continue
		}
		for r, p := range s.Data {
			if r == len(xs) {
				xs, tops = append(xs, nil), append(tops, 0)
			}
			xs[r] = append(xs[r], fmt.Sprintf("%.0f", p[0]))
			tops[r] += p[1].(float64)
		}
	}
	return xs, tops
}

// The server stacks points of time by their row, so a stack's lines are
// cut to the same rows (t558): cut each to its own, 353 of 999 points
// stood on another hour's, and the top of the stack there was a sum the
// file never had. So are the two lines a --low-high band is made of; and
// an image csv draws, thinned to fit, the same.
func TestThinCutsAStackToTheSameRows(t *testing.T) {
	var readings strings.Builder
	readings.WriteString("at,v\n")
	for m := range 12000 {
		fmt.Fprintf(&readings, "%s,%.2f\n", minutesIn(m*6), 10+5*math.Sin(float64(m*m%977)))
	}
	for name, c := range map[string]struct {
		file, args, stack string
	}{
		"stacked areas":     {stackedTimes(1200, 3), "--type line-stacked", "all"},
		"a --low-high band": {readings.String(), "--every hour --mean --low-high", "low-high 0"},
	} {
		t.Run(name, func(t *testing.T) {
			whole := csvIn(c.file, strings.Fields(c.args)...)
			if whole.code != int(exitcode.Warnings) { // past the 64 KB
				t.Fatalf("csv exits %d: %s", whole.code, whole.stderr)
			}
			xs, tops := drawnStack(t, whole.stdout, c.stack)
			at := map[string]float64{}
			for r := range xs {
				at[xs[r][0]] = tops[r]
			}
			inTempDir(t, map[string]string{"whole.json": whole.stdout})
			thin := chartshot("thin", "whole.json")
			drawn, notes := thinnedToDraw(whole.stdout)
			if thin.code != 0 || !strings.Contains(thin.stderr, ", stacked: 1200 rows to ") || len(notes) != 1 {
				t.Fatalf("thin exits %d: %s%q", thin.code, thin.stderr, notes)
			}
			for how, cut := range map[string]string{"thin": thin.stdout, "an image": drawn} {
				cutXs, cutTops := drawnStack(t, cut, c.stack)
				if len(cutXs) < 400 || len(cutXs) >= 1200 {
					t.Errorf("%s keeps %d of 1200 rows", how, len(cutXs))
				}
				for r, x := range cutXs {
					if len(slices.Compact(slices.Clone(x))) != 1 || len(x) != len(xs[0]) {
						t.Fatalf("%s: point %d of the lines stacked is at %v", how, r, x)
					}
					if math.Abs(at[x[0]]-cutTops[r]) > 1e-9 {
						t.Fatalf("%s: the stack is %v high at %s, and the file's %v", how, cutTops[r], x[0], at[x[0]])
					}
				}
				if slices.Max(cutTops) != slices.Max(tops) || slices.Min(cutTops) != slices.Min(tops) {
					t.Errorf("%s: the stack's top is %v to %v, and the file's %v to %v", how, slices.Min(cutTops), slices.Max(cutTops), slices.Min(tops), slices.Max(tops))
				}
			}
		})
	}
}

// A stack's peak is kept where it is none of its lines' own, on a
// category axis too, those under 0 summed apart from those over; lines of
// one stack's name on two axes are two stacks; and a line stacked with
// bars is left whole, for the bars are.
func TestThinKeepsWhatAStackDraws(t *testing.T) {
	const rows = 1000
	// Two lines that take turns at 10 and 1, but for row 500, both 9: the
	// highest of the stack, and of neither line.
	turns := func(l int, sign float64, point func(r int, v float64) any) []any {
		data := make([]any, rows)
		for r := range data {
			v := 1.0
			if (r+l)%2 == 0 {
				v = 10
			}
			if r == 500 {
				v = 9
			}
			data[r] = point(r, sign*v)
		}
		return data
	}
	plain := func(_ int, v float64) any { return v }
	timed := func(r int, v float64) any { return []any{1767225600000 + int64(r)*3600000, v} }
	days := make([]string, rows)
	for r := range days {
		days[r] = fmt.Sprintf("d%d", r)
	}
	line := func(kind, axis string, data []any) string {
		b, _ := json.Marshal(data)
		return fmt.Sprintf(`{"type": %q, "stack": "s", %s "data": %s}`, kind, axis, b)
	}
	names, _ := json.Marshal(days)
	for name, c := range map[string]struct {
		option string
		keeps  string
		note   string
	}{
		"by category": {fmt.Sprintf(`{"xAxis": {"data": %s}, "series": [%s, %s]}`, names, line("line", "", turns(0, 1, plain)), line("line", "", turns(1, 1, plain))),
			`"d500"`, "series[0] and series[1], on xAxis[0]: 1000 rows to "},
		"under 0": {fmt.Sprintf(`{"xAxis": {"data": %s}, "series": [%s, %s, %s]}`, names, line("line", "", turns(0, -1, plain)), line("line", "", turns(0, 1, plain)), line("line", "", turns(1, -1, plain))),
			`"d500"`, "on xAxis[0]: 1000 rows to "},
		"by time": {fmt.Sprintf(`{"xAxis": {"type": "time"}, "series": [%s, %s]}`, line("line", "", turns(0, 1, timed)), line("line", "", turns(1, 1, timed))),
			`[1769025600000,9]`, "series[0] and series[1], stacked: 1000 rows to "},
		"on two axes": {fmt.Sprintf(`{"xAxis": [{"type": "time"}, {"type": "time"}], "series": [%s, %s]}`, line("line", "", turns(0, 1, timed)), line("line", `"xAxisIndex": 1,`, turns(1, 1, timed))),
			`[1767225600000,10]`, "series[1]: 1000 points to "},
		"with bars": {fmt.Sprintf(`{"xAxis": {"type": "time"}, "series": [%s, %s]}`, line("bar", "", turns(0, 1, timed)), line("line", "", turns(1, 1, timed))),
			`[1769025600000,9]`, "series[1], a line of 1000 points, is left as it is: it is stacked with series[0], a bar, whose points are not cut with it"},
	} {
		inTempDir(t, map[string]string{"o.json": c.option})
		r := chartshot("thin", "o.json", "-n", "40")
		if r.code != 0 || !strings.Contains(r.stdout, c.keeps) || !strings.Contains(r.stderr, c.note) {
			t.Errorf("%s: exits %d, keeps %s: %v, and says\n%s, want %q", name, r.code, c.keeps, strings.Contains(r.stdout, c.keeps), r.stderr, c.note)
		}
	}
}
