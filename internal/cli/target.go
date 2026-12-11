package cli

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/kmoneil/chartshot-cli/internal/report"
)

// target is what the one column drawn is held against: a column of
// targets, drawn second, or one number; to be reached, or with atMost
// to be stayed under (a plan, a budget).
type target struct {
	// column is whether the targets are a column of the file, the
	// second of those drawn; else level is the one number.
	column bool
	level  float64
	atMost bool
}

// flag is the option the target was given with.
func (g target) flag() string {
	if g.atMost {
		return "--limit"
	}
	return "--target"
}

// The colours of a chart against a target: its bars are the palette's
// first, those that miss the target its red, and the target grey, a
// line targetWidth wide, dashed over targetUnder.
//
// targetUnder is a solid line under the dashes, the same width, so that
// they show on a bar of any colour (t138): it darkens what is under each
// gap. It was white, which on a white page is no colour; but one option
// is drawn in both themes (render --dark, url --dark), and on a dark
// page the white gaps made the line a bright stripe, the loudest mark on
// the chart, where the legend showed a grey dashed one (t171). A
// quarter of black is all but the page on a dark one, a pale grey on a
// white one, and still marks each gap on a bar.
const (
	missedColour = "#d8312e"
	targetColour = "#6b7280"
	targetUnder  = "rgba(0,0,0,0.25)"
	targetWidth  = 2
)

// askedColumns is what --ratio, --target and --limit ask to be read:
// the ratios or the target, and the columns they need as -y names
// them, "" when it is -y's own or every column of numbers.
func (t *csvTable) askedColumns(xi int, ask csvAsk) ([]ratio, *target, string, *report.Report) {
	ratios, y, bad := t.ratioColumns(ask.ratio)
	if bad != nil || ratios != nil {
		return ratios, nil, y, bad
	}
	plan, y, bad := t.targetColumns(xi, ask)
	return nil, plan, y, bad
}

// targetColumns is --target's or --limit's target, and the two columns
// to read when it is a column: the one drawn, which is -y's or the one
// column of numbers besides it, then the target's.
func (t *csvTable) targetColumns(xi int, ask csvAsk) (*target, string, *report.Report) {
	plan := &target{atMost: ask.limit != ""}
	given := ask.target + ask.limit
	if given == "" {
		return nil, "", nil
	}
	if !slices.Contains(t.header, given) {
		if level, err := strconv.ParseFloat(strings.TrimSpace(given), 64); err == nil && !math.IsInf(level, 0) && !math.IsNaN(level) {
			plan.level = level
			return plan, "", nil
		}
	}
	ti, bad := t.column(plan.flag(), given)
	if bad != nil {
		bad.Error.Detail += ", and it is no number"
		return nil, "", bad
	}
	plan.column = true
	if ask.y != "" {
		return plan, ask.y + "," + keepCommas(given), nil
	}
	var others []string
	for i := range t.header {
		if i != xi && i != ti && t.numeric(i) {
			others = append(others, t.header[i])
		}
	}
	if len(others) != 1 {
		return nil, "", csvUsage("%s holds one column of numbers against %s, and %s has %d besides it: name the one with -y",
			plan.flag(), given, t.shown, len(others))
	}
	return plan, others[0] + "," + given, nil
}

// held is the column drawn as it stands against its target: each
// number, with those that miss it in red; the names of those; the least
// and the largest of the numbers and their targets; and the labelled
// bars that stop just short of their target's line (shortOfLine).
func (p csvPlot) held() (data []any, missed []string, low, high float64, short []int) {
	t, g, vi := p.t, *p.target, p.ys[0]
	low, high = math.Inf(1), math.Inf(-1)
	// With --labels, each miss says how far it misses by, to as many
	// decimals as the numbers and the targets have; with --labels all,
	// every point says its number, and a miss how far after it (t150).
	unit, _ := t.axisUnit(p.ys...)
	places := slices.Max(t.places(p.ys))
	if !g.column {
		places = max(places, placesOf(g.level))
	}
	label := func(text string) kv {
		return kv{"label", obj{{"show", true}, {"position", p.labelPosition()}, {"formatter", text}}}
	}
	plain := func(v float64) any {
		if !p.everyPoint {
			return v
		}
		return obj{{"value", v}, label(p.written(vi, v, places, unit))}
	}
	names := p.xNames()
	type end struct {
		at       int
		v, line  float64
		labelled bool
	}
	var ends []end
	for r, row := range t.rows {
		v, gap, _ := t.cell(vi, row[vi])
		if gap {
			data = append(data, nil)
			continue
		}
		low, high = min(low, v), max(high, v)
		aim, has := g.level, true
		if g.column {
			var none bool
			aim, none, _ = t.cell(p.ys[1], row[p.ys[1]])
			has = !none
		}
		if !has {
			data = append(data, plain(v))
			continue
		}
		low, high = min(low, aim), max(high, aim)
		if (g.atMost && v > aim) || (!g.atMost && v < aim) {
			missed = append(missed, names[r])
			miss := obj{{"value", v}, {"itemStyle", obj{{"color", missedColour}}}}
			switch by := missText(v, aim, places, t.mark(vi), unit); {
			case p.everyPoint:
				miss = append(miss, label(p.written(vi, v, places, unit)+" ("+by+")"))
			case p.labels:
				miss = append(miss, label(by))
			}
			ends = append(ends, end{len(data), v, aim, p.everyPoint || p.labels})
			data = append(data, miss)
			continue
		}
		ends = append(ends, end{len(data), v, aim, p.everyPoint})
		data = append(data, plain(v))
	}
	for _, e := range ends {
		if e.labelled && shortOfLine(e.v, e.line, high) {
			short = append(short, e.at)
		}
	}
	return data, missed, low, high, short
}

// shortOfLine is whether a bar of v stops short of a line at line by so
// little, a tenth of the axis's top or less, that a label past its end
// is drawn under the line: the dashed line ran through a miss's -2.9
// pts, 77.1 under 80, and the server warned of it, so csv then render
// --strict failed (t228). A bar that short of a tenth itself has no room
// inside for one, and keeps it past its end.
func shortOfLine(v, line, top float64) bool {
	tenth := top / 10
	return v > 0 && v < line && line-v <= tenth && v >= tenth
}

// inside is data with the label of each bar at short written inside its
// end, under the line it stops short of: insideTop on standing bars,
// across where it fits the bar's width and else up it, as a bar of a
// year's months is narrower than -2.9 pts, and white text past its edge
// is lost on a white page; insideRight on bars lying along x. A label
// that fits neither way stays past the end. top is the largest number
// drawn: the axis ends a little past it.
func (p csvPlot) inside(data []any, short []int, top float64) []any {
	size := 12 * p.textScale()
	plotW, plotH := float64(p.plotWidth(16, 24)-40), float64(p.canvasHeight()-120)
	barW := min(40, 0.8*plotW/float64(max(len(data), 1)))
	for _, at := range short {
		item := slices.Clone(data[at].(obj))
		v, _ := keyOf(item, "value").(float64)
		for i, e := range item {
			if e.k != "label" {
				continue
			}
			label := slices.Clone(e.v.(obj))
			text, _ := keyOf(label, "formatter").(string)
			w, length := textWidth(text, size)+8, v/(top*1.2)
			switch {
			case p.kind == "bar-horizontal" && w <= length*plotW:
				label = setKey(label, "position", "insideRight")
			case p.kind == "bar-horizontal":
			case w <= barW:
				label = setKey(label, "position", "insideTop")
			case w <= length*plotH:
				label = append(setKey(label, "position", "insideTop"), kv{"rotate", 90}, kv{"align", "right"}, kv{"verticalAlign", "middle"})
			}
			item[i].v = label
		}
		data[at] = item
	}
	return data
}

// asPoints is a series of bars as points, and o's value axis on a
// scale about its numbers and not from 0.
func asPoints(o, values obj, valueAxis string) obj {
	values = append(values.without("barMaxWidth").without("itemStyle").without("label"), kv{"symbolSize", 14})
	for i, e := range values {
		if e.k == "type" {
			values[i].v = "scatter"
		}
	}
	for i, e := range o {
		if e.k == valueAxis {
			o[i].v = append(slices.Clone(e.v.(obj)), kv{"scale", true})
		}
	}
	return values
}

// missNote says which of the rows miss the target, up to six by name.
func (p csvPlot) missNote(missed []string) string {
	t, g := p.t, *p.target
	how := map[bool]string{false: "under", true: "over"}[g.atMost]
	what := t.header[p.ys[len(p.ys)-1]]
	if !g.column {
		what = "the " + g.word() + " of " + strconv.FormatFloat(g.level, 'f', -1, 64)
	}
	n := len(missed)
	if n == 0 {
		return fmt.Sprintf("none of the %d is %s %s", len(t.rows), how, what)
	}
	more := ""
	if n > 6 {
		more = fmt.Sprintf(" and %d more", n-6)
	}
	return fmt.Sprintf("%d of %d %s %s %s, drawn in red: %s%s", n, len(t.rows), plural(n, "is", "are"), how, what, strings.Join(missed[:min(n, 6)], ", "), more)
}

// word is what the target is called: a target, or a limit.
func (g target) word() string {
	if g.atMost {
		return "limit"
	}
	return "target"
}

// targetOption is the chart of one column against its target: bars,
// with the target a dashed line (stepped, when it is a column) and the
// bars that miss it in red; or, when the numbers and the target lie
// close together far from 0, points on a scale about them, since bars
// from 0 would all look alike. A note names those that miss.
func (p csvPlot) targetOption() (obj, []string, *report.Report) {
	t, g := p.t, *p.target
	want := 1
	if g.column {
		want = 2
	}
	if len(p.ys) != want {
		return nil, nil, csvUsage("%s holds one column of numbers against its target, and %d are drawn: name the one with -y", g.flag(), len(p.ys)-want+1)
	}
	data, missed, low, high, short := p.held()
	notes := []string{p.missNote(missed)}

	o := p.axisOption()
	valueAxis := "yAxis"
	if p.kind == "bar-horizontal" {
		valueAxis = "xAxis"
	}
	series := o[len(o)-1].v.([]any)
	values := slices.Clone(series[0].(obj))
	values[len(values)-1].v = compact(data)
	// Close together and far from 0: a tenth of the largest, or less,
	// between the least and the largest.
	if low > 0 && high-low <= high/10 {
		values = asPoints(o, values, valueAxis)
		notes = append(notes, fmt.Sprintf("the numbers lie close together, %s to %s, so they are drawn as points on a scale about them: bars from 0 would all look alike",
			strconv.FormatFloat(low, 'f', -1, 64), strconv.FormatFloat(high, 'f', -1, 64)))
	} else {
		values[len(values)-1].v = compact(p.inside(data, short, high))
	}
	// The target's line crosses the bars, and a grey one is lost on
	// them: it is dashed over targetUnder, which shows on a bar of any
	// colour, and grey enough to be read on a white page and a dark. The
	// one under it is no wider than the line: wider, it was a band
	// across the page, with the line lost inside it.
	line := obj{{"type", "dashed"}, {"width", targetWidth}, {"color", targetColour}}
	under := obj{{"type", "solid"}, {"width", targetWidth}, {"color", targetUnder}}
	out := []any{values}
	if g.column {
		aims := series[1].(obj)
		data := aims[len(aims)-1]
		out = append(out,
			obj{{"type", "line"}, {"step", "middle"}, {"symbol", "none"}, {"lineStyle", under}, data},
			obj{{"name", t.header[p.ys[1]]}, {"type", "line"}, {"step", "middle"}, {"symbol", "none"},
				{"lineStyle", line}, {"itemStyle", obj{{"color", targetColour}}}, data})
	} else {
		// Along the line's end, over it; where the line stands upright,
		// past its top, its start, so it reads across and not sideways
		// (t228); its end is at the axis's labels.
		position := "insideEndTop"
		if p.kind == "bar-horizontal" {
			position = "start"
		}
		label := obj{{"formatter", g.word() + " " + strconv.FormatFloat(g.level, 'f', -1, 64)}, {"position", position}}
		out[0] = append(values, kv{"markLine", obj{{"silent", true}, {"symbol", "none"}, {"lineStyle", line}, {"label", label},
			{"data", []any{
				obj{{valueAxis, g.level}, {"lineStyle", under}, {"label", obj{{"show", false}}}},
				obj{{valueAxis, g.level}}}}}})
	}
	o[len(o)-1].v = out
	return o, notes, nil
}
