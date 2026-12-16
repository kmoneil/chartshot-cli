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
func (a csvAsk) lowHighMistake() string {
	switch {
	case !a.lowHigh:
		return ""
	case !a.mean:
		return "--low-high draws the lowest and highest of the rows put into one about their mean or median: give --mean or --median, with --every PERIOD or for the rows of one name"
	case a.split:
		return "--low-high draws a band about each line, or whiskers on each bar, in one plot: leave out --split"
	case a.kind != "" && a.kind != "line" && a.kind != "bar":
		return fmt.Sprintf("--low-high draws a band about a line or whiskers on bars, and --type %s is neither: --type line or bar", a.kind)
	}
	return ""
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
			bands = append(bands, band(n, s, data, lows, highs)...)
			least = min(least, lowest(lows))
		default:
			series[n] = setKey(s, "errorBar", obj{{"data", whiskers(lows, highs)}})
		}
	}
	o = setKey(o, "series", append(series, bands...))
	if len(bands) > 0 {
		o = p.bandFoot(o, least)
	}
	return o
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

// band is the two series that draw the band about the n-th series s,
// whose data it follows place by place: its foot, unseen, and the width
// over it, filled in s's colour, faint.
func band(n int, s obj, data []any, lows, highs []*float64) []any {
	colour := any("palette(" + strconv.Itoa(n) + ")")
	if c, ok := keyOf(objOf(keyOf(s, "itemStyle")), "color").(string); ok {
		colour = c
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
		obj{{"type", "line"}, {"stack", stack}, {"symbol", "none"}, {"z", 1}, {"lineStyle", unseen}, {"data", under}},
		obj{{"type", "line"}, {"stack", stack}, {"symbol", "none"}, {"z", 1}, {"lineStyle", unseen},
			{"areaStyle", obj{{"color", colour}, {"opacity", lowHighOpacity}}}, {"data", over}},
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
// the table has them, a row of it for each of data's.
func (p csvPlot) lowsAndHighs(i int, data []any) (lows, highs []*float64, ok bool) {
	byPeriod := p.t.lowHigh[p.t.header[i]]
	if p.t.interval != nil && i == p.ys[0] {
		byPeriod = p.t.interval
	}
	if byPeriod == nil || len(data) != len(p.t.rows) {
		return nil, nil, false
	}
	lows, highs = make([]*float64, len(data)), make([]*float64, len(data))
	for r, row := range p.t.rows {
		if lh, found := byPeriod[strings.TrimSpace(row[p.xi])]; found {
			lows[r], highs[r] = &lh[0], &lh[1]
		}
	}
	return lows, highs, true
}

// lowHighNote says what --low-high drew about each series, "" for none.
func (p csvPlot) lowHighNote() string {
	if p.t.interval != nil {
		return p.intervalNote(false)
	}
	if p.lowHigh == "" || p.t.lowHigh == nil {
		return ""
	}
	if lineKind(p.kind) {
		return fmt.Sprintf("the band about each line runs from the lowest row of each %s to the highest (--low-high)", p.lowHigh)
	}
	return fmt.Sprintf("the whisker on each bar runs from the lowest row of its %s to the highest (--low-high)", p.lowHigh)
}
