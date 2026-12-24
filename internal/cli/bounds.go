package cli

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/kmoneil/chartshot-cli/internal/report"
)

// --max and --min (t202): the value axis's top and bottom, given. The
// means of a score out of 10 drew on an axis to 7, where they read as
// near the top, and only {yAxis: {max: 10}} and --over fixed it. An axis to a scale's top does not mislead, where one cut above 0
// under bars would: a bar's length is its number from 0, so under bars
// --min is 0 or under.

// bounds is --max and --min, each nil when not given.
type bounds struct{ top, bottom *float64 }

// given is whether either is.
func (b bounds) given() bool { return b.top != nil || b.bottom != nil }

// noValueAxis is the types --max and --min have nothing to set on.
var noValueAxis = []string{"pie", "sankey", dependencyKind, "treemap", "number", "sparkline"}

// boundsMistake is what is wrong with --max and --min as they were
// given, or "".
func (a csvAsk) boundsMistake() string {
	b := a.bounds
	named := "--max"
	if b.top == nil {
		named = "--min"
	}
	switch {
	case !b.given():
	case slices.Contains(noValueAxis, a.kind):
		return fmt.Sprintf("%s sets the value axis's %s, and --type %s draws none", named, end(named), a.kind)
	case a.kind == "likert":
		return fmt.Sprintf("%s sets the value axis's %s, and --type likert's is the answers' shares, which it sets itself", named, end(named))
	case curveKind(a.kind):
		return fmt.Sprintf("%s sets the value axis's %s, and a curve's axes are rates, 0 to 1", named, end(named))
	case b.top != nil && b.bottom != nil && *b.top <= *b.bottom:
		return fmt.Sprintf("--max %s is not above --min %s", formatNumber(*b.top), formatNumber(*b.bottom))
	case b.bottom != nil && a.fromZero:
		return "--from-zero and --min both say where the y axis starts: give one"
	}
	return ""
}

// end is the end of the axis the flag named sets.
func end(named string) string {
	if named == "--max" {
		return "top"
	}
	return "bottom"
}

// bars is whether p draws bars, whose lengths are from 0: --target's and
// --limit's are bars too, but for a line along dates.
func (p csvPlot) bars() bool {
	return p.target != nil && !lineKind(p.kind) || slices.Contains([]string{"bar", "stacked-bars", "bar-horizontal"}, p.kind)
}

// drawnAsPoints is whether o's first series is one of points, as numbers
// close together are drawn against a target, on a scale about them: no
// length is read from 0, and they were refused --min 99 as bars (t568).
func drawnAsPoints(o obj) bool {
	series, _ := keyOf(o, "series").([]any)
	return len(series) > 0 && keyOf(objOf(series[0]), "type") == "scatter"
}

// bounded is o with --max and --min on its value axes, every panel's, and
// a note of the numbers they leave out; refused where --min is above 0
// under bars.
func (p csvPlot) bounded(o obj) (obj, []string, *report.Report) {
	if p.kind == "heatmap" || p.kind == "calendar" {
		// Their scale's ends are set where it is drawn (heatBounds), and
		// a cell past one takes its colour, as heatNotes say.
		return o, nil, nil
	}
	b := p.bounds
	if p.wholes && b.top == nil {
		// Each stack is 100%: where its shares, rounded, add up to
		// 100.00000000000001 (7.7 + 76.9 + 15.4) the server's axis ran to
		// 120% (t234). pastNotes goes by --max's alone, so a stack's
		// last digit is no number past it.
		hundred := 100.0
		b.top = &hundred
	}
	if !b.given() {
		return o, nil, nil
	}
	if b.bottom != nil && *b.bottom > 0 && p.bars() && !drawnAsPoints(o) {
		return nil, nil, csvUsage("--min %s starts the axis above 0, and a bar's length is its number from 0, so the bars would read short: under bars --min is 0 or under, or --type line draws the numbers as points", formatNumber(*b.bottom))
	}
	for _, key := range []string{"xAxis", "yAxis"} {
		if key == "xAxis" && (p.kind == "scatter" || p.valueX()) {
			// A scatter's x, and a line's along numbers (t310), is the x
			// column's, not the one --min and --max are of.
			continue
		}
		o = setKey(o, key, eachAxis(keyOf(o, key), func(axis obj) obj {
			// Not a hidden axis's (bandedTargets), which is the bars'.
			if keyOf(axis, "type") != "value" || keyOf(axis, "show") == false {
				return axis
			}
			if b.top != nil {
				axis = setKey(axis, "max", *b.top)
			}
			if b.bottom != nil {
				axis = setKey(axis, "min", *b.bottom)
			}
			return axis
		}))
	}
	return o, p.pastNotes(), nil
}

// eachAxis is v, an axis or a list of them (--split's), with each put
// through f.
func eachAxis(v any, f func(obj) obj) any {
	switch v := v.(type) {
	case obj:
		return f(v)
	case []any:
		out := slices.Clone(v)
		for n, axis := range out {
			if axis, ok := axis.(obj); ok {
				out[n] = f(axis)
			}
		}
		return out
	}
	return v
}

// drawnEnds is how far down and up column i is drawn at row r: its number
// with the whisker, band or bar from its rows' lowest to their highest,
// a dot for each (--points), or its own interval; and the number its
// rolling mean is of, drawn faint behind (t549). false where nothing is.
func (p csvPlot) drawnEnds(i, r int) (low, high float64, ok bool) {
	t, row := p.t, p.t.rows[r]
	low, high = math.Inf(1), math.Inf(-1)
	reach := func(vs ...float64) {
		low, high = min(low, slices.Min(vs)), max(high, slices.Max(vs))
	}
	if v, gap, isNumber := t.cell(i, row[i]); isNumber && !gap {
		reach(v)
	}
	if raw := t.unrolled; raw != nil && r < len(raw.rows) && i < len(raw.header) {
		if v, gap, isNumber := raw.cell(i, raw.rows[r][i]); isNumber && !gap {
			reach(v)
		}
	}
	x := strings.TrimSpace(row[p.xi])
	if lh, has := t.lowHigh[t.header[i]][x]; has && p.lowHigh != "" {
		reach(lh[0], lh[1])
	}
	if vs := t.each[t.header[i]][x]; p.points && len(vs) > 0 {
		reach(vs...)
	}
	if lh, has := t.interval[x]; has && i == p.ys[0] {
		reach(lh[0], lh[1])
	}
	return low, high, low <= high
}

// linePast is the doubt of a --target's or --limit's number past an end
// --max or --min sets, where its line is not on the chart: the bars were
// red against a line nobody saw. "" where there is none.
func (p csvPlot) linePast() string {
	g, b := p.target, p.bounds
	if g == nil || g.column {
		return ""
	}
	levels := []float64{g.level}
	if g.ranged {
		levels = []float64{g.low, g.level}
	}
	for _, v := range levels {
		end := ""
		switch {
		case b.top != nil && v > *b.top:
			end = "over --max " + formatNumber(*b.top)
		case b.bottom != nil && v < *b.bottom:
			end = "under --min " + formatNumber(*b.bottom)
		default:
			continue
		}
		return doubt(fmt.Sprintf("%s's line at %s is %s, and is not on the chart", g.flag(), formatNumber(v), end))
	}
	return ""
}

// pastNotes name the numbers over --max and under --min, which the axis
// cuts off: a stack's by its total, as the bars or areas reach it, and
// any other's by the farthest it is drawn (drawnEnds). A number is named
// by its series where there are two or more: score 6.8 at frontend, or
// 6.8 at frontend.
func (p csvPlot) pastNotes() []string {
	var over, under []string
	add := func(whose string, r int, high, low float64) {
		at := strings.TrimSpace(p.t.rows[r][p.xi])
		if b := p.bounds; b.top != nil && high > *b.top {
			over = append(over, strings.TrimSpace(whose+" "+formatNumber(roundTo(high, 6))+" at "+at))
		}
		if b := p.bounds; b.bottom != nil && low < *b.bottom {
			under = append(under, strings.TrimSpace(whose+" "+formatNumber(roundTo(low, 6))+" at "+at))
		}
	}
	stacked := p.kind == "stacked-bars" || p.kind == "line-stacked"
	for r := range p.t.rows {
		up, down := 0.0, 0.0
		for _, i := range p.ys {
			low, high, ok := p.drawnEnds(i, r)
			switch {
			case !ok:
			case stacked:
				up, down = up+max(high, 0), down+min(low, 0)
			case len(p.ys) > 1:
				add(p.t.header[i], r, high, low)
			default:
				add("", r, high, low)
			}
		}
		if stacked {
			add("the stack", r, up, down)
		}
	}
	notes := nonEmpty([]string{p.linePast()})
	if len(over) > 0 {
		notes = append(notes, doubt(fmt.Sprintf("%s over --max %s, and the axis cuts %s off at its top: %s",
			plural(len(over), "a number is", fmt.Sprintf("%d numbers are", len(over))), formatNumber(*p.bounds.top), plural(len(over), "it", "them"), shortList(over))))
	}
	if len(under) > 0 {
		notes = append(notes, doubt(fmt.Sprintf("%s under --min %s, and the axis cuts %s off at its bottom: %s",
			plural(len(under), "a number is", fmt.Sprintf("%d numbers are", len(under))), formatNumber(*p.bounds.bottom), plural(len(under), "it", "them"), shortList(under))))
	}
	return notes
}
