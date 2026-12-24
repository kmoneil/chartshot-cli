package cli

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
)

// --low-high (t288): each period's lowest and highest row drawn about
// its mean, a day's coldest and warmest beside its average, which runs
// worked out outside the tool. A value with a low and a high is drawn
// the one way whatever they come from: on a line, a band from low to
// high in the line's colour, faint, under it; on bars, an error bar.
// Neither is a series in the legend.

// lowHighMistake is what is wrong with --low-high as it was given with
// the rest, or "".
//
// --spread and --points, which draw about a mean as it does (spread.go),
// are held to its plot and its types.
func (a csvAsk) lowHighMistake() string {
	if bad := a.floatingMistake(); bad != "" {
		return bad
	}
	flag, about := "--low-high", "a band about a line or whiskers on bars"
	switch {
	case a.spread != "":
		flag = "--spread"
	case a.points:
		flag, about = "--points", "dots over a line or bars"
	case !a.lowHigh:
		return ""
	}
	switch {
	case !a.mean:
		return "--low-high draws the lowest and highest of the rows put into one about their mean or median: give --mean or --median, with --every PERIOD or for the rows of one name"
	case a.kind != "" && a.kind != "line" && a.kind != "bar":
		return fmt.Sprintf("%s draws %s, and --type %s is neither: --type line or bar", flag, about, a.kind)
	}
	for _, f := range []struct {
		given bool
		flag  string
	}{{a.ratio != "", "--ratio"}, {a.change, "--change"}, {a.drawdown, "--drawdown"}, {a.rolling > 0, "--rolling"}} {
		if f.given {
			// The file's own numbers stood about a percent, or none did
			// and the note said they do (t538).
			return fmt.Sprintf("%s draws the rows put into each mean about it, and %s draws numbers worked out from the means, which those rows do not lie about: leave one out", flag, f.flag)
		}
	}
	return ""
}

// byExtremes is whether a row misses its target by its group's lowest
// or highest, as --low-high draws them, and not by its mean alone: a
// spread's ends (--spread) are no row's, and a mean whose standard
// deviation reaches past a limit has no reading past it.
func (p csvPlot) byExtremes() bool {
	return p.lowHigh != "" && p.t.lowHigh != nil && p.spread == ""
}

// lowHighOpacity is how faint a line's band is: its colour at this opacity.
const lowHighOpacity = 0.18

// withLowHigh is o with each drawn series' lows and highs: a band under
// a line, two lines stacked and unseen with the space between them
// filled, after every series so that none takes another's colour; or
// an error bar on each of a series of bars. The band and the bars are
// the series' colour: its own, where it was given one, else the
// theme's for its place. o as it is without --low-high.
func (p csvPlot) withLowHigh(o obj) obj {
	o = p.withPoints(o)
	if (p.lowHigh == "" || p.t.lowHigh == nil) && p.t.interval == nil {
		return o
	}
	series := slices.Clone(keyOf(o, "series").([]any))
	var bands []any
	least := math.Inf(1)
	for n, i := range p.ys[:min(len(p.ys), len(series))] {
		s := series[n].(obj)
		data := dataList(keyOf(s, "data"))
		lows, highs, ok := p.lowsAndHighs(i, data)
		switch {
		case !ok:
		case lineKind(p.kind):
			bands = append(bands, band(n, paletteOf(series, n), s, data, lows, highs)...)
			least = min(least, lowest(lows))
		default:
			series[n] = setKey(s, "errorBar", obj{{"data", whiskers(lows, highs)}})
		}
	}
	o = setKey(o, "series", append(series, bands...))
	if len(bands) > 0 {
		o = p.bandFoot(o, least)
	}
	return p.whiskerClear(o)
}

// whiskerClear is o with each bar's number, where --labels writes it at
// the bar's end, past the end of the bar's whisker: the whisker runs
// from the row's low to its high through the bar's end, and struck the
// number through (t383). A number over its bar goes past the high, one
// under a bar below 0 past the low. Each is moved the pixels from the
// one to the other on the axis as the server lays it out (valuePixels),
// and the axis is a step longer at an end where the farthest number has
// no room past its whisker: past the top, it ran into the title.
func (p csvPlot) whiskerClear(o obj) obj {
	series, _ := keyOf(o, "series").([]any)
	moves, values := whiskerMoves(series)
	low, high, ok := p.valueEnds(o, values)
	if len(moves) == 0 || !ok || p.logs("y") {
		return o
	}
	room := 5 + 16*p.textScale()
	if p.kind == "bar-horizontal" {
		room = 5 + 60*p.textScale()
	}
	px := p.pixelsBetween(o, low, high)
	// The farthest whisker's end each way that a number goes past.
	upTo, downTo := math.Inf(-1), math.Inf(1)
	for _, m := range moves {
		if m.to > m.from {
			upTo = max(upTo, m.to)
		} else {
			downTo = min(downTo, m.to)
		}
	}
	step := niceInterval((high - low) / 5)
	key := map[bool]string{true: "xAxis", false: "yAxis"}[p.kind == "bar-horizontal"]
	if axis, isObj := keyOf(o, key).(obj); isObj {
		if p.bounds.top == nil && !math.IsInf(upTo, -1) && px(high)-px(upTo) < room {
			high += step
			axis = setKey(axis, "max", high)
		}
		if p.bounds.bottom == nil && !math.IsInf(downTo, 1) && px(downTo)-px(low) < room {
			low -= step
			axis = setKey(axis, "min", low)
		}
		o = setKey(o, key, axis)
	}
	px = p.pixelsBetween(o, low, high)
	series = slices.Clone(series)
	for _, m := range moves {
		s := series[m.n].(obj)
		data := slices.Clone(dataList(keyOf(s, "data")))
		data[m.k] = withItemLabel(data[m.k], int(math.Ceil(math.Abs(px(m.to)-px(m.from))))+5)
		series[m.n] = setKey(s, "data", data)
	}
	return setKey(o, "series", series)
}

// whiskerMove is a bar's number moved past its whisker's end: series n's
// item k, from the bar's end to the whisker's.
type whiskerMove struct {
	n, k     int
	from, to float64
}

// whiskerMoves is each labelled bar's number that its whisker runs
// through (whiskerClear), and every number the bars and their whiskers
// reach, which the axis spans.
func whiskerMoves(series []any) ([]whiskerMove, []float64) {
	var moves []whiskerMove
	var values []float64
	for n, s := range series {
		s, _ := s.(obj)
		if keyOf(s, "type") != "bar" {
			continue
		}
		shown := keyOf(objOf(keyOf(s, "label")), "show") == true
		ends := anyList(keyOf(objOf(keyOf(s, "errorBar")), "data"))
		for k, item := range dataList(keyOf(s, "data")) {
			v, ok := itemNumber(item)
			if !ok {
				continue
			}
			values = append(values, v)
			end, _ := listAt(ends, k).([]any)
			if len(end) != 2 {
				continue
			}
			lo, _ := end[0].(float64)
			hi, _ := end[1].(float64)
			values = append(values, lo, hi)
			side, _ := item.(obj)
			below := slices.Contains([]any{"bottom", "left"}, keyOf(objOf(keyOf(side, "label")), "position"))
			switch {
			case !shown:
			case below && lo < v:
				moves = append(moves, whiskerMove{n, k, v, lo})
			case !below && hi > v:
				moves = append(moves, whiskerMove{n, k, v, hi})
			}
		}
	}
	return moves, values
}

// listAt is list's item k, or nil past its end.
func listAt(list []any, k int) any {
	if k < len(list) {
		return list[k]
	}
	return nil
}

// itemNumber is a series item's number: the item, or its value.
func itemNumber(item any) (float64, bool) {
	switch v := item.(type) {
	case float64:
		return v, true
	case obj:
		f, ok := keyOf(v, "value").(float64)
		return f, ok
	}
	return 0, false
}

// withItemLabel is item, a number or an object with its value, with its
// label distance pixels from the bar's end.
func withItemLabel(item any, distance int) any {
	switch v := item.(type) {
	case float64:
		return obj{{"value", v}, {"label", obj{{"distance", distance}}}}
	case obj:
		return setKey(v, "label", setKey(objOf(keyOf(v, "label")), "distance", distance))
	}
	return item
}

// whiskers is an error bar's data, a low and a high at each place, null
// where there are none.
func whiskers(lows, highs []*float64) compact {
	bars := make(compact, len(lows))
	for k := range lows {
		if lows[k] != nil {
			bars[k] = []any{*lows[k], *highs[k]}
		}
	}
	return bars
}

// paletteOf is which of the palette's colours the n-th of series is
// drawn in, one that names none of its own: the server gives them in
// order, the same to series of one name, a measure in each panel, and
// none to a series given a colour. The one --highlight lit was drawn in
// the first with its band in the second (t568).
func paletteOf(series []any, n int) int {
	var names []any
	for _, s := range series[:n+1] {
		o := objOf(s)
		if keyOf(objOf(keyOf(o, "itemStyle")), "color") != nil {
			continue
		}
		name := keyOf(o, "name")
		if at := slices.Index(names, name); at < 0 || name == nil {
			names = append(names, name)
		}
	}
	if name := keyOf(objOf(series[n]), "name"); name != nil {
		return max(0, slices.Index(names, name))
	}
	return max(0, len(names)-1)
}

// band is the two series that draw the band about the n-th series s,
// whose data it follows place by place: its foot, unseen, and the width
// over it, filled in s's colour, faint: the palette's at (paletteOf),
// where s names none of its own (t430: a second panel's band was another
// series' colour).
func band(n, at int, s obj, data []any, lows, highs []*float64) []any {
	colour := any("palette(" + strconv.Itoa(at) + ")")
	if c, ok := keyOf(objOf(keyOf(s, "lineStyle")), "color").(string); ok {
		colour = c
	}
	if c, ok := keyOf(objOf(keyOf(s, "itemStyle")), "color").(string); ok {
		colour = c
	}
	// On its series' panel, where each has one (t436): a panel's band
	// was drawn on the first panel's axes, or none at all.
	var axes obj
	for _, k := range []string{"xAxisIndex", "yAxisIndex"} {
		if v, ok := keyOf(s, k).(int); ok {
			axes = append(axes, kv{k, v})
		}
	}
	under, over := make(compact, len(data)), make(compact, len(data))
	for k, item := range data {
		low, span := any(nil), any(nil)
		if lows[k] != nil {
			// tidy: 6.6 less 4 is 2.6000000000000005, which --print
			// wrote as it is (t359).
			low, span = *lows[k], tidy(*highs[k]-*lows[k])
		}
		// A point drawn red past a target is an object, its pair its
		// value: its band's were written bare, off the time axis (t359).
		if pair := dataList(valueOf(item)); len(pair) == 2 {
			low, span = compact{pair[0], low}, compact{pair[0], span}
		}
		under[k], over[k] = low, span
	}
	stack := "low-high " + strconv.Itoa(n)
	unseen := obj{{"width", 0}, {"opacity", 0}}
	return []any{
		slices.Concat(obj{{"type", "line"}, {"stack", stack}, {"symbol", "none"}, {"z", 1}, {"lineStyle", unseen}, {"data", under}}, axes),
		slices.Concat(obj{{"type", "line"}, {"stack", stack}, {"symbol", "none"}, {"z", 1}, {"lineStyle", unseen},
			{"areaStyle", obj{{"color", colour}, {"opacity", lowHighOpacity}}}, {"data", over}}, axes),
	}
}

// lowest is the least of lows, +Inf for none.
func lowest(lows []*float64) float64 {
	least := math.Inf(1)
	for _, low := range lows {
		if low != nil {
			least = min(least, *low)
		}
	}
	return least
}

// bandFoot is o with its y axis begun at least, the band's foot, at a
// round number, with its interval, so that the ticks from there are
// even, where the axis is drawn about its numbers: a band's two lines
// are stacked, and the server reaches a stack's axis down to 0, where
// one about its numbers began near them.
func (p csvPlot) bandFoot(o obj, least float64) obj {
	y, ok := keyOf(o, "yAxis").(obj)
	if !ok || keyOf(y, "scale") != true || math.IsInf(least, 1) {
		return o
	}
	most := math.Inf(-1)
	for _, byPeriod := range p.t.lowHigh {
		for _, lh := range byPeriod {
			most = max(most, lh[1])
		}
	}
	for _, lh := range p.t.interval {
		most = max(most, lh[1])
	}
	step := niceInterval((most - least) / 5)
	return setKey(o, "yAxis", setKey(setKey(y, "min", math.Floor(least/step)*step), "interval", step))
}

// dataList is a series' data as a list, whether written compact or
// not; nil for none.
func dataList(v any) []any {
	switch d := v.(type) {
	case []any:
		return d
	case compact:
		return d
	}
	return nil
}

// lowsAndHighs is the lowest and highest of column i's rows for each
// place along x that data draws, nil where there were none; and whether
// the table has them, a row of it for each of data's but the gaps put
// where rows are missing (broken), at which the band breaks as its line
// does: one day missing took the whole band away (t539).
func (p csvPlot) lowsAndHighs(i int, data []any) (lows, highs []*float64, ok bool) {
	byPeriod := p.t.lowHigh[p.t.header[i]]
	if p.t.interval != nil && i == p.ys[0] {
		byPeriod = p.t.interval
	}
	if byPeriod == nil {
		return nil, nil, false
	}
	var gaps []hole
	if len(data) != len(p.t.rows) {
		if gaps, _ = p.holes(); len(data) != len(p.t.rows)+len(gaps) {
			return nil, nil, false
		}
	}
	lows, highs = make([]*float64, len(data)), make([]*float64, len(data))
	passed := 0
	for r, row := range p.t.rows {
		if lh, found := byPeriod[strings.TrimSpace(row[p.xi])]; found {
			lows[r+passed], highs[r+passed] = &lh[0], &lh[1]
		}
		if passed < len(gaps) && gaps[passed].after == r {
			passed++
		}
	}
	return lows, highs, true
}

// lowHighNote says what --low-high drew about each series, "" for none.
func (p csvPlot) lowHighNote() string {
	if p.t.interval != nil {
		return p.intervalNote(false)
	}
	// A spread's is spreadNote, said of any chart of a mean.
	if p.lowHigh == "" || p.spread != "" || !slices.ContainsFunc(p.ys, func(i int) bool { return p.t.lowHigh[p.t.header[i]] != nil }) {
		return ""
	}
	if lineKind(p.kind) {
		return fmt.Sprintf("the band about each line runs from the lowest row of each %s to the highest (--low-high)", p.lowHigh)
	}
	return fmt.Sprintf("the whisker on each bar runs from the lowest row of its %s to the highest (--low-high)", p.lowHigh)
}
