package cli

import (
	"cmp"
	"math"
	"slices"
)

// apart is o with its lines' end numbers (--labels) moved up or down
// until none is over another (t244): a loss's train and validation lines
// ended at 0.011 and 0.09 on an axis to 2.5, a pixel or two apart, and
// their numbers were written over each other, which the server warned
// of, so csv | render --strict failed. Each is moved no further than it
// takes, the pair about their middle, as a person sets them. Where the
// chart is one line, a stack (whose ends are its sums), or panels, o is
// as it was.
func (p csvPlot) apart(o obj) obj {
	if !p.ended() || p.everyPoint || p.target != nil || p.kind != "line" || p.split || len(p.ys) < 2 {
		return o
	}
	ends := make([]float64, len(p.ys))
	var values []float64
	for n, i := range p.ys {
		ends[n] = math.NaN()
		for _, row := range p.t.rows {
			v, gap, ok := p.t.cell(i, row[i])
			if ok && !gap {
				values = append(values, v)
				ends[n] = v
			}
		}
	}
	px := p.valuePixels(o, values)
	if px == nil {
		return o
	}
	type end struct {
		n      int
		at, to float64
	}
	var at []end
	for n, v := range ends {
		if !math.IsNaN(v) {
			at = append(at, end{n, px(v), px(v)})
		}
	}
	slices.SortFunc(at, func(a, b end) int { return cmp.Compare(a.at, b.at) })
	gap := 14 * p.textScale()
	// Each pair too close is pushed apart about its middle, and again
	// until none is: a cluster of three spreads from its own middle.
	for range len(at) * len(at) {
		moved := false
		for k := 1; k < len(at); k++ {
			if at[k].to-at[k-1].to < gap-0.5 {
				mid := (at[k].to + at[k-1].to) / 2
				at[k-1].to, at[k].to = mid-gap/2, mid+gap/2
				moved = true
			}
		}
		if !moved {
			break
		}
	}
	series := slices.Clone(keyOf(o, "series").([]any))
	for _, e := range at {
		// Up the axis is up the page, where the page's y runs down.
		dy := -int(math.Round(e.to - e.at))
		s, ok := series[e.n].(obj)
		label, isObj := keyOf(s, "endLabel").(obj)
		if dy == 0 || !ok || !isObj {
			continue
		}
		series[e.n] = setKey(s, "endLabel", setKey(label, "offset", []any{0, dy}))
	}
	return setKey(o, "series", series)
}

// valuePixels is where a number stands up the plot, in pixels from its
// bottom, on the value axis as the server lays it out for values: from
// 0, or about them where the axis is scaled, its ends rounded to a step
// of the server's (niceInterval), or --max's and --min's, on a log
// scale where --log y says. Horizontal bars' is along the plot, from its
// left, past their names. nil where there is no span to lay out.
func (p csvPlot) valuePixels(o obj, values []float64) func(float64) float64 {
	low, high, ok := p.valueEnds(o, values)
	if !ok {
		return nil
	}
	return p.pixelsBetween(o, low, high)
}

// pixelsBetween is where a number stands along the value axis of o, in
// pixels from its start, where the axis runs from low to high (logs of
// 10 on a log axis): up the plot, or along it for horizontal bars.
func (p csvPlot) pixelsBetween(o obj, low, high float64) func(float64) float64 {
	logged := p.logs("y")
	grid, _ := keyOf(o, "grid").(obj)
	height := float64(p.canvasHeight()) - edgePixels(keyOf(grid, "top"), float64(p.canvasHeight())) -
		edgePixels(keyOf(grid, "bottom"), float64(p.canvasHeight())) - 20*p.textScale()
	if p.kind == "bar-horizontal" {
		names := 0.0
		for _, name := range p.xNames() {
			names = max(names, textWidth(name, 12*p.textScale()))
		}
		height = float64(p.canvasWidth()) - edgePixels(keyOf(grid, "left"), float64(p.canvasWidth())) -
			edgePixels(keyOf(grid, "right"), float64(p.canvasWidth())) - names - 8
	}
	return func(v float64) float64 {
		if logged {
			v = math.Log10(v)
		}
		return (v - low) / (high - low) * height
	}
}

// valueEnds is the two ends of the value axis as the server lays it out
// for values (valuePixels): logs of 10 on a log axis; and whether there
// is a span between them.
func (p csvPlot) valueEnds(o obj, values []float64) (low, high float64, ok bool) {
	if len(values) == 0 {
		return 0, 0, false
	}
	low, high = slices.Min(values), slices.Max(values)
	axis, _ := keyOf(o, map[bool]string{true: "xAxis", false: "yAxis"}[p.kind == "bar-horizontal"]).(obj)
	logged := p.logs("y")
	if logged {
		if low <= 0 {
			return 0, 0, false
		}
		low, high = math.Floor(math.Log10(low)), math.Ceil(math.Log10(high))
	} else {
		if keyOf(axis, "scale") != true {
			low, high = min(0, low), max(0, high)
		}
		if high > low {
			step := niceInterval((high - low) / 5)
			low, high = math.Floor(low/step)*step, math.Ceil(high/step)*step
		}
	}
	if b := p.bounds; b.top != nil && !logged {
		high = *b.top
	}
	if b := p.bounds; b.bottom != nil && !logged {
		low = *b.bottom
	}
	return low, high, high > low
}

// ended is whether some line may end in its number: --labels, or a
// series whose end number --over's file writes out (t273).
func (p csvPlot) ended() bool {
	return p.labels || len(p.endsAsked) > 0
}
