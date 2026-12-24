package cli

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/kmoneil/chartshot-cli/internal/report"
)

// Numbers along x (t235). A model's loss at steps 0, 100, 200 and 1,000
// was drawn with its steps evenly spaced, as labels, with no word of it,
// though the steps were numbers; only a scatter put them on an axis of
// numbers. A line along a column of numbers is now drawn on one, each
// point spaced by its size, and bars along numbers spaced unevenly say
// that they are drawn as labels, and how to have the line. --log draws
// an axis on a log scale, for a loss that falls from 2.3 to 0.01.

// valueX is whether x is an axis of numbers: a line along a column of
// numbers, in one plot or in panels. Panels of 1,575 steps were along
// their names, 1,551 of which the server said it left out (t482).
func (p csvPlot) valueX() bool {
	return p.xKind == "numbers" && p.kind == "line"
}

// maxNumberBars is the most numbers in order along x that csv draws as
// bars where no --type is given: past it a bar is a few pixels at 600
// wide, and the numbers are a run, a training's steps.
const maxNumberBars = 100

// runKind is kind, or a line for bars that csv chose along more than
// maxNumberBars numbers, each over the one before: 2,500 steps of a loss
// were 2,500 bars (t482). Not where what was asked for is of bars, a
// name picked out or the rows in their numbers' order, nor for ids out
// of order, along which a line says nothing.
func (a csvAsk) runKind(kind string, t *csvTable, xi int) string {
	if kind != "bar" || a.kind != "" || len(t.rows) <= maxNumberBars || t.xKind(xi) != "numbers" ||
		a.grouped() || a.target+a.limit+a.sort != "" || len(a.highlight) > 0 || a.top != 0 {
		return kind
	}
	before := math.Inf(-1)
	for _, row := range t.rows {
		x, gap, ok := t.cell(xi, strings.TrimSpace(row[xi]))
		if !ok || gap || x <= before {
			return kind
		}
		before = x
	}
	return "line"
}

// numbersSpan is where the axis of numbers of --split's panels begins
// and ends, the same in each: round numbers about x's, or on a
// logarithmic one the powers of ten either side.
func (p csvPlot) numbersSpan() (low, high float64) {
	if p.logs("x") {
		return p.t.logScale([]int{p.xi})
	}
	xs := make([]float64, len(p.t.rows))
	for r, row := range p.t.rows {
		xs[r], _, _ = p.t.cell(p.xi, strings.TrimSpace(row[p.xi]))
	}
	return lineSpan([][]float64{xs}, true)
}

// panelNumbers is panel n's axis of numbers along x, of panels laid out
// as l, from low to high: side by side, about one label for every 60
// pixels of a panel.
func (p csvPlot) panelNumbers(n int, l panels, low, high float64) obj {
	x := obj{{"type", "value"}, {"gridIndex", n}}
	if low < high {
		x = append(x, kv{"min", low}, kv{"max", high})
	}
	x = append(x, kv{"splitLine", obj{{"show", false}}})
	if l.cols > 1 {
		x = append(x, kv{"splitNumber", max(2, l.wide/60)}, kv{"axisLabel", obj{{"hideOverlap", true}}})
	}
	return x
}

// numberPairs is column i's numbers beside x's, each point [x, y].
func (t *csvTable) numberPairs(xi, i int) compact {
	var data compact
	for _, row := range t.rows {
		x, _, _ := t.cell(xi, strings.TrimSpace(row[xi]))
		data = append(data, compact{x, t.value(i, row[i])})
	}
	return data
}

// numbersAxis is an axis of numbers, for --mark: a mark on it is a
// number, and its ends are the least and the largest of the cells.
func (p csvPlot) numbersAxis(cells []string) markedAxis {
	t, xi := p.t, p.xi
	at := func(v float64) stand { return stand{v, int64(math.Round(v * 1e6))} }
	a := markedAxis{find: func(s string) (stand, bool) {
		v, gap, ok := t.cell(xi, strings.TrimSpace(s))
		return at(v), ok && !gap
	}}
	for r, cell := range cells {
		v, _, _ := t.cell(xi, cell)
		if r == 0 || v < a.first.x.(float64) {
			a.first, a.low = at(v), cell
		}
		if r == 0 || v > a.last.x.(float64) {
			a.last, a.high = at(v), cell
		}
	}
	a.end = a.last
	return a
}

// inLineOrder is t with its rows in the order of x's numbers, for a line
// along them, which joins its points in the file's order: one out of
// order was drawn back over itself. The note says where the file was
// out of order; none when it was not.
func (t *csvTable) inLineOrder(xi int) (*csvTable, []string) {
	at := func(r int) float64 {
		v, _, _ := t.cell(xi, strings.TrimSpace(t.rows[r][xi]))
		return v
	}
	first := 0
	for r := 1; r < len(t.rows) && first == 0; r++ {
		if at(r) < at(r-1) {
			first = r
		}
	}
	if first == 0 {
		return t, nil
	}
	note := fmt.Sprintf("the rows are drawn in %s's order, as a line along numbers is: in the file, line %d's %s comes after line %d's %s",
		t.header[xi], t.lines[first], strings.TrimSpace(t.rows[first][xi]), t.lines[first-1], strings.TrimSpace(t.rows[first-1][xi]))
	ordered := *t
	ordered.rows, ordered.lines = slices.Clone(t.rows), slices.Clone(t.lines)
	ordered.inNumberOrder(xi)
	return &ordered, []string{note}
}

// unevenNote says that bars along numbers in order, spaced unevenly,
// are drawn evenly, as labels, and how to have them spaced by their
// size; "" for any other chart.
func (p csvPlot) unevenNote() string {
	t := p.t
	if p.xKind != "numbers" || !p.bars() || p.split || len(t.rows) < 3 {
		return ""
	}
	xs := make([]float64, len(t.rows))
	for r, row := range t.rows {
		xs[r], _, _ = t.cell(p.xi, strings.TrimSpace(row[p.xi]))
	}
	step := xs[1] - xs[0]
	even := true
	for r := 1; r < len(xs); r++ {
		if xs[r] <= xs[r-1] {
			return ""
		}
		even = even && math.Abs(xs[r]-xs[r-1]-step) <= math.Abs(step)*1e-9
	}
	if even {
		return ""
	}
	return fmt.Sprintf("%s's numbers, %s to %s, are drawn evenly spaced, as names under bars: --type line draws them along an axis of numbers, each at its place",
		t.header[p.xi], formatNumber(xs[0]), formatNumber(xs[len(xs)-1]))
}

// logs is whether --log draws axis, x or y, on a log scale.
func (p csvPlot) logs(axis string) bool { return strings.Contains(p.log, axis) }

// logMistake is what is wrong with --log as it was given, or "".
func (a csvAsk) logMistake() string {
	switch {
	case a.log == "":
	case a.kind == parallelKind:
		// The columns of its axes, which the table checks (parallelLogs).
	case a.log != "x" && a.log != "y" && a.log != "xy" && a.log != "yx":
		return fmt.Sprintf("--log names the axes drawn on a log scale, y, x or xy, and was given %q", a.log)
	case a.kind != "" && a.kind != "line" && a.kind != "scatter":
		return "--log draws a line's or a scatter's axes on a log scale, and --type " + a.kind + " is neither: a bar's length is its number from 0, which a log axis has not"
	case a.fromZero && strings.Contains(a.log, "y"):
		return "--from-zero keeps the y axis at 0, and a log axis has no 0: give one"
	case a.bounds.bottom != nil && *a.bounds.bottom <= 0 && strings.Contains(a.log, "y"):
		return fmt.Sprintf("--min %s is no place on a log axis, which has nothing at 0 or under", formatNumber(*a.bounds.bottom))
	}
	return ""
}

// logProblem is what keeps --log from drawing p: bars, an x of names or
// dates, or a number at 0 or under on an axis drawn on a log scale,
// which has no place for it.
func (p csvPlot) logProblem() *report.Report {
	if p.log == "" {
		return nil
	}
	t := p.t
	switch {
	case p.bars():
		return csvUsage("--log draws a line's or a scatter's axes on a log scale, and these are drawn as bars, whose lengths are their numbers from 0, which a log axis has not: --type line")
	case p.logs("x") && !p.valueX() && p.kind != "scatter":
		return csvUsage("--log x draws numbers along x on a log scale, and %s's %s holds %s: --log y", t.shown, t.header[p.xi], map[string]string{"dates": "dates", "time": "months, years or quarters", "labels": "names", "numbers": "numbers drawn as names"}[p.xKind])
	}
	if g := p.target; g != nil && !g.column && p.logs("y") {
		if least := map[bool]float64{true: g.low, false: g.level}[g.ranged]; least <= 0 {
			return csvUsage("%s's line at %s has no place on a log scale, which has none for 0 or under: leave out --log, or give %s a number over 0", g.flag(), formatNumber(least), g.flag())
		}
	}
	var axes []int
	if p.logs("x") {
		axes = append(axes, p.xi)
	}
	if p.logs("y") {
		axes = append(axes, p.ys...)
	}
	for _, i := range axes {
		for r, row := range t.rows {
			if v, gap, ok := t.cell(i, strings.TrimSpace(row[i])); ok && !gap && v <= 0 {
				return csvUsage("--log draws %s on a log scale, which has no place for 0 or under, and it has %s on line %d of %s: leave out --log, or those rows",
					t.header[i], strings.TrimSpace(row[i]), t.lines[r], t.shown)
			}
		}
	}
	return nil
}

// logScale is the ends of one log axis for columns ys: the powers of 10
// at or under their least number and at or over their most, 0.01 to 10
// for 0.03 to 8. --split's panels share it under --same-scale, and when
// laid out small, as one linear scale is shared; and --log is refused
// for a number at 0 or under, so each is over 0 (logProblem).
func (t *csvTable) logScale(ys []int) (low, high float64) {
	least, most := math.Inf(1), math.Inf(-1)
	for _, i := range ys {
		for _, row := range t.rows {
			if v, gap, ok := t.cell(i, row[i]); ok && !gap && v > 0 {
				least, most = min(least, v), max(most, v)
			}
		}
	}
	if math.IsInf(least, 0) {
		return 1, 10
	}
	low, high = math.Pow(10, math.Floor(math.Log10(least))), math.Pow(10, math.Ceil(math.Log10(most)))
	if high <= low {
		high = low * 10
	}
	return low, high
}

// logged is o with the axes --log names on a log scale: each axis of
// numbers on that side, every panel's.
func (p csvPlot) logged(o obj) obj {
	for _, side := range []string{"x", "y"} {
		key := side + "Axis"
		if !p.logs(side) || index(o, key) < 0 {
			continue
		}
		o = setKey(o, key, eachAxis(keyOf(o, key), func(axis obj) obj {
			if keyOf(axis, "type") != "value" {
				return axis
			}
			return setKey(axis.without("scale"), "type", "log")
		}))
	}
	return o
}
