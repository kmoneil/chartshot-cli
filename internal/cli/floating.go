package cli

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/kmoneil/chartshot-cli/internal/report"
)

// --low-high alone (t430): each period's lowest to highest row drawn as
// a bar of its own, floating from the one to the other, where a mean's
// bar was the headline and the rows' reach a whisker on it. A day's
// coldest and warmest against a cold room's limit of 2 to 8 is the
// chart: the mean says nothing there.
//
// The server stacks bars as the reference does, those over 0 on those
// over 0 and those under 0 on those under, and reads no stackStrategy.
// So each bar is three stacked: an unseen base from 0 to its nearer end,
// and its two halves, the one nearer 0 first, each carrying one end's
// number; and a bar across 0 is two from 0, down to its low and up to
// its high, with no base.

// floatingMistake is what is wrong with --low-high given without --mean
// or --median, or "".
func (a csvAsk) floatingMistake() string {
	switch {
	case !a.floating:
		return ""
	case lineKind(a.kind):
		return fmt.Sprintf("--low-high alone draws a bar from each one's lowest row to its highest, and --type %s draws none: give --mean or --median for a band about the line", a.kind)
	case a.kind != "bar":
		return fmt.Sprintf("--low-high alone draws a bar standing from each one's lowest row to its highest, and --type %s is no such bar: --type bar", a.kind)
	case a.split:
		return "--low-high alone draws its bars on one plot, and --split draws panels: leave out --split, or give --mean for whiskers in each panel"
	case a.points:
		return "--points draws each row as a dot over its mean or median: give --mean or --median with --low-high"
	}
	return ""
}

// floatingOption is p's columns drawn as a bar from each period's lowest
// row to its highest, on an axis about their numbers, as candles have:
// its length is its range, no length from 0. Against a target, those
// whose lowest or highest misses it are red. Its notes say what a bar
// runs between, and which miss.
func (p csvPlot) floatingOption() (obj, []string, *report.Report) {
	switch {
	case p.groups != nil:
		return nil, nil, csvUsage("--low-high alone draws its bars on one plot, and -y names %d columns of a long table, a panel for each name in %s: give -y one of them, or --mean for whiskers in each panel",
			len(p.groups.measures), p.groups.by)
	case p.target != nil && len(p.ys) != 1:
		return nil, nil, csvUsage("%s holds one column of numbers against its target, and %d are drawn: name the one with -y", p.target.flag(), len(p.ys))
	}
	o := p.axisOption()
	o = setKey(o, "yAxis", setKey(keyOf(o, "yAxis").(obj), "scale", true))
	missed := map[int]bool{}
	if p.target != nil {
		// The axis reaches the target first: onTargetLine reads its ends.
		o = p.reaching(o, "yAxis", false)
		for _, r := range p.missedRows() {
			missed[r] = true
		}
	}
	var series []any
	first, onLine := 0, p.onTargetLine(o)
	for c, i := range p.ys {
		bars := p.floatingBars(c, i, missed, onLine)
		if c == 0 {
			first = len(bars) - 2
		}
		series = append(series, bars...)
	}
	notes := []string{fmt.Sprintf("each bar runs from the lowest row of its %s to the highest (--low-high), on an axis about them", p.lowHigh)}
	var legend []any
	for _, i := range p.ys {
		legend = append(legend, p.t.header[i])
	}
	if p.target != nil {
		// The target's line and its label on the first column's bars.
		series[first] = append(series[first].(obj), p.target.marks("yAxis", false, p.roomUnder(o, "yAxis", false))...)
		if p.labels {
			series[first], o = p.linesPastEnd(series[first].(obj), o)
		}
		var names []string
		for r := range p.t.rows {
			if missed[r] {
				names = append(names, p.xNames()[r])
			}
		}
		notes = append(notes, p.missNote(names))
		if label := p.missLabel(len(names)); label != "" {
			// Red in the legend, as one column's bars against a target
			// have it (targetOption): a series of no bars, named for it.
			legend = p.legendData(label, "rect")
			series = append(series, legendOnly(label, p.firstLow()))
		}
	}
	o = setKey(o, "series", series)
	if at := index(o, "legend"); at >= 0 {
		// The bars' names alone: their unseen bases have none.
		o[at].v = setKey(o[at].v.(obj), "data", legend)
	}
	return o, notes, nil
}

// floatingBars is column i's bars, its c'th drawn, from each period's
// lowest row to its highest: the unseen base, where a bar has one, and
// the bar's two halves, in its colour, red where it misses (missed) and
// grey where --highlight picks out others. With --labels, the lowest's
// number under the bar and the highest's over it, each a row's, to the
// places the file writes them with (a mean's are one more); inside the
// bar's end where onLine says a target's line runs past it there.
func (p csvPlot) floatingBars(c, i int, missed map[int]bool, onLine func(end float64, up bool) bool) []any {
	t := p.t
	unit, _ := t.axisUnit(p.ys...)
	places, whole := p.labelPlaces(i)
	ends := t.lowHigh[t.header[i]]
	data := p.dataOf(i)
	down, up := []any{0, 0, 4, 4}, []any{4, 4, 0, 0}
	var base, first, second compact
	for r, row := range t.rows {
		lh, ok := ends[strings.TrimSpace(row[p.xi])]
		if !ok {
			base, first, second = append(base, nil), append(first, nil), append(second, nil)
			continue
		}
		at := func(v float64) any {
			if pair, ok := data[r].(compact); ok && len(pair) == 2 {
				return compact{pair[0], v}
			}
			return v
		}
		part := func(v float64, radius []any, position string, end float64) any {
			style := obj{{"borderRadius", radius}}
			if colour := p.floatingColour(c, r, missed); colour != "" {
				style = append(style, kv{"color", colour})
			}
			item := obj{{"value", at(v)}, {"itemStyle", style}}
			if onLine(end, position == "top") {
				// 2.4 under its bar was written on the line at 2.
				position = map[string]string{"top": "insideTop", "bottom": "insideBottom"}[position]
			}
			if p.labels {
				item = append(item, kv{"label", obj{{"show", true}, {"position", position}, {"formatter", p.written(i, end, places, whole, unit)}}})
			}
			return item
		}
		low, high := lh[0], lh[1]
		switch {
		case low >= 0:
			half := (high - low) / 2
			base = append(base, at(low))
			first, second = append(first, part(half, down, "bottom", low)), append(second, part(half, up, "top", high))
		case high <= 0:
			half := (low - high) / 2
			base = append(base, at(high))
			first, second = append(first, part(half, up, "top", high)), append(second, part(half, down, "bottom", low))
		default:
			base = append(base, nil)
			first, second = append(first, part(low, down, "bottom", low)), append(second, part(high, up, "top", high))
		}
	}
	stack, colour := fmt.Sprintf("%s%d", rangeStack, c), fmt.Sprintf("palette(%d)", c)
	bar := func(data compact) obj {
		return obj{{"name", t.header[i]}, {"type", "bar"}, {"stack", stack}, {"barMaxWidth", 40}, {"itemStyle", obj{{"color", colour}}}, {"data", data}}
	}
	parts := []any{bar(first), bar(second)}
	if slices.ContainsFunc(base, func(v any) bool { return v != nil }) {
		// Each bar across 0 has none: a base of nothing the server warns
		// draws nothing (W1128).
		parts = append([]any{obj{{"type", "bar"}, {"stack", stack}, {"barMaxWidth", 40}, {"itemStyle", obj{{"color", "transparent"}}}, {"data", base}}}, parts...)
	}
	return parts
}

// onTargetLine is whether a number --labels writes past a bar's end at
// end, over it (up) or under it, lies on a target's line: the line
// within a line of text of the end, at the scale o's axis is drawn at
// on the canvas csv lays the chart out for: its ends as reaching set
// them, else as the server rounds them out from the bars' (the target's
// line is none of its numbers). Never without --labels or a target, or
// against a column of targets.
func (p csvPlot) onTargetLine(o obj) func(end float64, up bool) bool {
	if p.target == nil || p.target.column || !p.labels {
		return func(float64, bool) bool { return false }
	}
	g := *p.target
	levels := []float64{g.level}
	if g.ranged {
		levels = append(levels, g.low)
	}
	lo, hi := math.Inf(1), math.Inf(-1)
	for _, i := range p.ys {
		for _, lh := range p.t.lowHigh[p.t.header[i]] {
			lo, hi = min(lo, lh[0]), max(hi, lh[1])
		}
	}
	step := niceInterval((hi - lo) / 5)
	lo, hi = math.Floor(lo/step)*step, math.Ceil(hi/step)*step
	axis := keyOf(o, "yAxis").(obj)
	if v, ok := keyOf(axis, "min").(float64); ok {
		lo = v
	}
	if v, ok := keyOf(axis, "max").(float64); ok {
		hi = v
	}
	// The number's 5 pixels off the end, its height, and the dashed
	// line's width: 179 under 200 at 5 and 11.2 pixels was missed.
	reach := (8 + textRoom*p.textScale()) * (hi - lo) / p.valueLength(keyOf(o, "grid").(obj))
	return func(end float64, up bool) bool {
		return slices.ContainsFunc(levels, func(l float64) bool {
			return up && l >= end && l <= end+reach || !up && l <= end && l >= end-reach
		})
	}
}

// linesPastEnd is the series s, whose markLine is the target's, with
// each line's label past its end, right of the plot, and o's grid with
// room there for the widest: with each bar's numbers over and under it,
// 'limit 2' at the plot's end, inside it, ran into the last bar's 2.6.
func (p csvPlot) linesPastEnd(s obj, o obj) (obj, obj) {
	line, _ := keyOf(s, "markLine").(obj)
	data, _ := keyOf(line, "data").([]any)
	data = slices.Clone(data)
	widest := 0.0
	for n, d := range data {
		label, _ := keyOf(d.(obj), "label").(obj)
		if text, ok := keyOf(label, "formatter").(string); ok {
			data[n] = setKey(d.(obj), "label", setKey(label, "position", "end"))
			widest = max(widest, textWidth(text, 12))
		}
	}
	s = setKey(s, "markLine", setKey(line, "data", data))
	grid := keyOf(o, "grid").(obj)
	if right, _ := keyOf(grid, "right").(int); widest > 0 {
		o = setKey(o, "grid", setKey(grid, "right", max(right, int(widest)+12)))
	}
	return s, o
}

// firstLow is the first period's lowest row of the first column, where
// a bar is drawn already, as its data writes a place: [date, low] on a
// time axis; nil for none. A bar's half is no place on the axis.
func (p csvPlot) firstLow() any {
	i := p.ys[0]
	data := p.dataOf(i)
	for r, row := range p.t.rows {
		lh, ok := p.t.lowHigh[p.t.header[i]][strings.TrimSpace(row[p.xi])]
		if !ok {
			continue
		}
		if pair, isPair := data[r].(compact); isPair && len(pair) == 2 {
			return compact{pair[0], lh[0]}
		}
		return lh[0]
	}
	return nil
}

// floatingColour is the colour of the c'th column's bar of row r where
// it is not the column's own: red where it misses its target, grey where
// --highlight picks out other rows or columns; "" else.
func (p csvPlot) floatingColour(c, r int, missed map[int]bool) string {
	switch {
	case missed[r]:
		return missedColour
	case p.lit == nil:
		return ""
	case len(p.lit.rows) > 0 && !p.lit.rows[r], len(p.lit.series) > 0 && !p.lit.series[c]:
		return fadedColour
	}
	return ""
}

// floatingSaid is a description of floating bars after lead, then after
// the rest it says (the misses, the marks): each period's lowest to its
// highest along x, and each column's lowest row and highest, and where.
// It said the means' first and last, which the chart draws nowhere.
func (p csvPlot) floatingSaid(lead string, names []string, after string) string {
	lead += fmt.Sprintf(", each %s's lowest to highest, %s", p.lowHigh, p.endsSaid())
	var parts []altPart
	for c, i := range p.ys {
		said := p.reachSaid(i)
		if said.full == "" {
			continue
		}
		if len(p.ys) == 1 {
			for _, s := range []string{said.full, said.short} {
				if one := lead + ": " + s + "." + after; utf8.RuneCountInString(one) <= altMost {
					return one
				}
			}
			break
		}
		name := p.t.header[i]
		if c < len(names) {
			name = names[c]
		}
		parts = append(parts, altPart{" " + name + ": " + said.full + ".", " " + name + ": " + said.short + "."})
	}
	return altFitted(lead+"."+after, parts)
}

// reachSaid is column i's lowest row and its highest, of every period's,
// and where: lowest 2026-12-03 1.2, highest 2026-12-02 9.4; short, the
// highest alone. "" where it has none.
func (p csvPlot) reachSaid(i int) altPart {
	ends := p.t.lowHigh[p.t.header[i]]
	lo, hi := -1, -1
	var low, high float64
	for r, row := range p.t.rows {
		lh, ok := ends[strings.TrimSpace(row[p.xi])]
		if !ok {
			continue
		}
		if lo < 0 || lh[0] < low {
			lo, low = r, lh[0]
		}
		if hi < 0 || lh[1] > high {
			hi, high = r, lh[1]
		}
	}
	if lo < 0 {
		return altPart{}
	}
	highest := fmt.Sprintf("highest %s %s", p.placeSaid(hi), p.numberSaid(i, high))
	return altPart{fmt.Sprintf("lowest %s %s, %s", p.placeSaid(lo), p.numberSaid(i, low), highest), highest}
}
