package cli

import (
	"math"
	"slices"
)

// --target and --limit with --split (t375): one number's line across
// every panel, as one series has it, and each panel's misses in red. A
// cold room's temperature against its limit of 2 to 8, its compressor's
// current in a panel under it, had the limit's lines and bands added to
// the option by hand. A column of targets stays one series': it would
// need pairing with each panel's. COLUMN=NUMBER is one panel's alone
// (t523): 2 to 8 C says nothing of a current in amps.

// targetPanels is o, split's option, with the target's number across
// each panel: its bars and a short line's points red where they miss
// (held), a long line red past it and each stretch past it in a red
// band (stretches); and a note for each panel of what misses, by its
// column's name. Panels on one scale keep one, reaching the target's
// number in all where it reaches past one's. Bars lying along x have
// their numbers' axis along the bottom, and the line up each panel.
func (p csvPlot) targetPanels(o obj, l panels) (obj, []string) {
	g := *p.target
	valueAxis := map[bool]string{false: "yAxis", true: "xAxis"}[p.lying()]
	series := slices.Clone(keyOf(o, "series").([]any))
	yAxes := slices.Clone(keyOf(o, valueAxis).([]any))
	bars := !lineKind(p.kind)
	var maps []any
	var notes []string
	for c, i := range p.ys {
		if !p.holds(i) {
			// A panel beside the one COLUMN=NUMBER holds is drawn plain.
			continue
		}
		one := p
		one.ys, one.split = []int{i}, false
		n := p.panelOf(c)
		axis := obj{{valueAxis, yAxes[n]}}
		s := append(slices.Clone(series[c].(obj)), g.marks(valueAxis, p.lying(), one.roomUnder(axis, valueAxis, bars))...)
		yAxes[n] = keyOf(one.reaching(axis, valueAxis, bars), valueAxis)
		name := p.t.header[i] + ": "
		if bars || keyOf(s, "showSymbol") == true {
			data, missed, _, _, _ := one.held()
			if pairs, ok := keyOf(s, "data").(compact); ok && !bars && p.timeAxis() {
				data = paired(data, pairs)
			}
			series[c] = setKey(s, "data", compact(data))
			notes = append(notes, name+one.missNote(missed))
			continue
		}
		runs := one.stretches()
		if bands := one.bands(runs); len(bands) > 0 {
			area, _ := keyOf(s, "markArea").(obj)
			if area == nil {
				area = obj{{"silent", true}}
			}
			held, _ := keyOf(area, "data").([]any)
			s = setKey(s, "markArea", setKey(area, "data", append(held, bands...)))
		}
		if len(runs) > 0 {
			maps = append(maps, setKey(g.pastColours(p.colours[c%len(p.colours)]), "seriesIndex", c))
		}
		series[c] = s
		notes = append(notes, name+one.stretchNote(runs))
	}
	if p.sameScale || l.compact {
		yAxes = oneReach(yAxes)
	}
	o = setKey(setKey(o, "series", series), valueAxis, yAxes)
	if len(maps) > 0 {
		o = append(o[:len(o)-1:len(o)-1], kv{"visualMap", maps}, o[len(o)-1])
	}
	return o, notes
}

// paired is held's data for a line on a time axis: each item's value its
// [time, number] of pairs, as the line drew it.
func paired(data []any, pairs compact) []any {
	for r, d := range data {
		switch {
		case r >= len(pairs):
		case d == nil:
		default:
			if miss, ok := d.(obj); ok {
				data[r] = setKey(miss, "value", pairs[r])
			} else {
				data[r] = pairs[r]
			}
		}
	}
	return data
}

// oneReach is panels' axes on one scale with each end as far as the
// farthest of theirs, where reaching took one's past the others' to its
// target: one scale, the target's number reached in every panel. Its
// steps are the server's again, an interval set for the old ends not
// meeting the new.
func oneReach(yAxes []any) []any {
	low, high := math.Inf(1), math.Inf(-1)
	for _, a := range yAxes {
		if v, ok := keyOf(a.(obj), "min").(float64); ok {
			low = min(low, v)
		}
		if v, ok := keyOf(a.(obj), "max").(float64); ok {
			high = max(high, v)
		}
	}
	out := make([]any, len(yAxes))
	for n, a := range yAxes {
		y := a.(obj)
		if !math.IsInf(low, 0) && keyOf(y, "min") != nil && keyOf(y, "min") != low {
			y = setKey(y, "min", low)
		}
		if !math.IsInf(high, 0) && keyOf(y, "max") != high {
			y = setKey(y, "max", high)
			if keyOf(y, "interval") != nil {
				y = setKey(y.without("interval"), "splitNumber", 2)
			}
		}
		out[n] = y
	}
	return out
}
