package cli

import (
	"fmt"
	"math"
	"slices"
	"strings"
)

// A line's numbers under --labels all were each written over its point,
// and where another series' line ran there it was drawn across them
// (t408): two lines of 24 trees, the lower one's 66 under the higher
// line at 600 by 400, and every number of the middle of a stack of
// three, whose band over it was thinner than a line of text; the server
// warned of each (W1202), and exit 4. Each is now written where no
// other line runs: a line's over its point, or else under it; a stack's
// under its edge, in its own band, or else over it; and one clear
// neither way is left off.

// lineNumber is a number written on a line: its point along the plot
// and up it, in pixels, its value and its text's width; which way its
// text runs from the point (edge: 1 rightward, -1 leftward, 0 centred
// over it, as edged writes the ends); whether it is written under the
// point; and its series' place in the option and its row.
type lineNumber struct {
	place, level, value, width float64
	edge                       int
	below                      bool
	series, row                int
}

// linePlot is an option's lines as drawn: each row's place along the
// plot, each series' point at each row up it (NaN for a gap), in
// pixels, and the numbers written on them.
type linePlot struct {
	places  []float64
	levels  [][]float64
	numbers []lineNumber

	// stands is where each row is on its axis, a date or its order;
	// along and length are the plot's size, and low and high the values
	// at its foot and its top, their logarithms where logs.
	stands        []float64
	along, length float64
	low, high     float64
	logs          bool
}

// up is how far up the plot the value v is, NaN for a gap.
func (pl linePlot) up(v float64) float64 {
	if pl.logs {
		v = math.Log10(v)
	}
	switch {
	case pl.high > pl.low:
		return (v - pl.low) / (pl.high - pl.low) * pl.length
	case math.IsNaN(v):
		return v
	}
	return 0
}

// numberBand is where, from a number's point, another series' line runs
// across its text, in pixels at text scale s: from lo to hi over the
// point for a number written over it, and under it for one written
// under it. The server warned (W1202) of a flat line 2 px wide from 10
// to 22 px over a point whose number is over it, and from 8 to 20 under
// one whose number is under it, at 12 px text, and of none a pixel
// nearer or further (2026-12-17). The label's distance, 5, is the
// server's and does not scale.
func numberBand(below bool, s float64) (lo, hi float64) {
	if below {
		return 5 + 2*s, 5 + 16*s
	}
	return 5 + 4*s, 5 + 18*s
}

// numberMiddle is how far up from its point the middle of a number's
// text is, at text scale s: the middle of its numberBand, under the
// point for one written under it.
func numberMiddle(below bool, s float64) float64 {
	lo, hi := numberBand(below, s)
	if below {
		return -(lo + hi) / 2
	}
	return (lo + hi) / 2
}

// strokeReach is how far past a number's text, along the plot, a line
// is across it: the server's margin about a text's glyphs (1.5) and half
// a line 2 px wide with its slack (1.5).
const strokeReach = 3.0

// lineMarks is o's lines on a canvas width by height, as the server lays
// them out: the points spread from one edge of the plot to the other
// (boundaryGap false), a stack's at its sums, and the values up an axis
// from and to round numbers, about the numbers where it is drawn so
// (scale) and else from 0. Each number shown is in numbers, written over
// its point or under it as its own label or its series' says. Not ok
// where o is not one grid of lines on one y axis.
func (p csvPlot) lineMarks(o obj, width, height int) (linePlot, bool) {
	grid, ok := keyOf(o, "grid").(obj)
	y, single := keyOf(o, "yAxis").(obj)
	series, _ := keyOf(o, "series").([]any)
	if !ok || !single || len(series) == 0 {
		return linePlot{}, false
	}
	first, _ := keyOf(series[0].(obj), "data").(compact)
	at := p.placesOf(first)
	values, texts, written := p.lineNumbers(series, len(at))
	if len(at) == 0 {
		return linePlot{}, false
	}
	levels := values
	if p.kind == "line-stacked" {
		levels = stackedLevels(values)
	}
	along, length, _ := p.barAxes(grid, width, height)
	scale := p.textScale()
	if _, reach := p.nameTurn(grid); float64(reach) > 20*scale {
		// Names turned reach further down than a line of them.
		length -= float64(reach) - 20*scale
	}
	pl := linePlot{places: make([]float64, len(at)), levels: make([][]float64, len(levels)), stands: at, along: along, length: length, logs: p.logs("y")}
	pl.low, pl.high = p.valueSpan(levels, keyOf(y, "scale") == true)
	lo, hi := slices.Min(at), slices.Max(at)
	for r := range at {
		pl.places[r] = along / 2
		if hi > lo {
			pl.places[r] = (at[r] - lo) / (hi - lo) * along
		}
	}
	for k, column := range levels {
		pl.levels[k] = make([]float64, len(column))
		for r, v := range column {
			pl.levels[k][r] = pl.up(v)
		}
	}
	for k := range series {
		pl.numbers = append(pl.numbers, pl.numbersOf(k, values[k], texts[k], written[k], scale)...)
	}
	return pl, true
}

// valueSpan is the values at the foot of the plot of levels and at its
// top: --min's and --max's, or else round ones (lineSpan); on a
// logarithmic axis, the powers of ten either side.
func (p csvPlot) valueSpan(levels [][]float64, scaled bool) (low, high float64) {
	if p.logs("y") {
		low, high = math.Inf(1), math.Inf(-1)
		for _, column := range levels {
			for _, v := range column {
				if v > 0 {
					low, high = min(low, math.Log10(v)), max(high, math.Log10(v))
				}
			}
		}
		low, high = math.Floor(low), math.Ceil(high)
	} else {
		low, high = lineSpan(levels, scaled)
	}
	bound := func(end *float64, or float64) float64 {
		switch {
		case end == nil:
			return or
		case p.logs("y"):
			return math.Log10(*end)
		}
		return *end
	}
	return bound(p.bounds.bottom, low), bound(p.bounds.top, high)
}

// numbersOf is the numbers written on series k of pl, of values: those
// written says, by where, "top" or "bottom", or "" for none.
func (pl linePlot) numbersOf(k int, values []float64, texts, written []string, scale float64) []lineNumber {
	drawn, end := drawnEnds(values)
	var out []lineNumber
	for r, v := range values {
		if math.IsNaN(v) || written[r] == "" {
			continue
		}
		n := lineNumber{place: pl.places[r], level: pl.levels[k][r], value: v, width: textWidth(texts[r], 12*scale), below: written[r] == "bottom", series: k, row: r}
		switch {
		case drawn == end:
		case r == drawn:
			n.edge = 1
		case r == end:
			n.edge = -1
		}
		out = append(out, n)
	}
	return out
}

// lineNumbers is the values of each of series, rows long (NaN for a
// gap, and for a series of another length), the text of each number as
// the server writes it, and where each is written: "top" or "bottom", as
// its own label or its series' says, or "" where it is not shown.
func (p csvPlot) lineNumbers(series []any, rows int) (values [][]float64, texts, written [][]string) {
	for _, s := range series {
		column, words, where := make([]float64, rows), make([]string, rows), make([]string, rows)
		for r := range column {
			column[r] = math.NaN()
		}
		label, _ := keyOf(s.(obj), "label").(obj)
		template, _ := keyOf(label, "formatter").(string)
		data, _ := keyOf(s.(obj), "data").(compact)
		if len(data) == rows {
			for r, item := range data {
				column[r], words[r] = p.itemNumber(item, template)
				where[r] = writtenAt(label, item)
			}
		}
		values, texts, written = append(values, column), append(texts, words), append(written, where)
	}
	return values, texts, written
}

// writtenAt is where an item's number is written: "top" or "bottom", as
// its own label says, else its series' label, or "" where it is not
// shown.
func writtenAt(label obj, item any) string {
	own := objOf(keyOf(objOf(item), "label"))
	if keyOf(label, "show") != true || keyOf(own, "show") == false {
		return ""
	}
	position, _ := keyOf(own, "position").(string)
	if position == "" {
		position, _ = keyOf(label, "position").(string)
	}
	if position == "bottom" {
		return position
	}
	return "top"
}

// itemNumber is the number of a series' data item, NaN for none, and its
// text as the server writes it: its own label's, or the series'
// template with {c} the number as the JSON has it.
func (p csvPlot) itemNumber(item any, template string) (float64, string) {
	v, text := p.numberOf(item)
	if text == "" && !math.IsNaN(v) {
		text = formatNumber(v)
		if template != "" {
			text = strings.Replace(template, "{c}", text, 1)
		}
	}
	return v, text
}

// placesOf is where each of a series' data items is along its axis: a
// date, or its order.
func (p csvPlot) placesOf(data compact) []float64 {
	at := make([]float64, len(data))
	for r, item := range data {
		at[r] = float64(r)
		if date, ok := p.dateOf(item); ok {
			at[r] = date
		}
	}
	return at
}

// crossed is whether a line of another series than n's runs across n's
// number written under its point (below) or over it, at text scale s;
// or, under it, whether the number reaches below the plot, over the
// axis's line and its names, as a line's 0s under their points were
// (W1201, 2026-12-17).
func (pl linePlot) crossed(n lineNumber, below bool, s float64) bool {
	lo, hi := numberBand(below, s)
	foot, head := n.level+lo, n.level+hi
	if below {
		foot, head = n.level-hi, n.level-lo
		if foot < 0 {
			return true
		}
	}
	middle := n.place + float64(n.edge)*n.width/2
	left, right := middle-n.width/2-strokeReach, middle+n.width/2+strokeReach
	for k, levels := range pl.levels {
		if k != n.series && pl.runsAcross(levels, left, right, foot, head) {
			return true
		}
	}
	return false
}

// runsAcross is whether the line through levels passes between foot and
// head anywhere from left to right along the plot.
func (pl linePlot) runsAcross(levels []float64, left, right, foot, head float64) bool {
	for r := 1; r < len(levels); r++ {
		if low, high, ok := pl.passes(levels, r, left, right); ok && high > foot && low < head {
			return true
		}
	}
	return false
}

// passes is the least height and the most of the line through levels
// between its points r-1 and r, from left to right along the plot; not
// ok where no line is drawn there.
func (pl linePlot) passes(levels []float64, r int, left, right float64) (low, high float64, ok bool) {
	x0, x1, y0, y1 := pl.places[r-1], pl.places[r], levels[r-1], levels[r]
	if math.IsNaN(y0) || math.IsNaN(y1) || x1 <= x0 || x1 <= left || x0 >= right {
		return 0, 0, false
	}
	from, to := max(x0, left), min(x1, right)
	a := y0 + (y1-y0)*(from-x0)/(x1-x0)
	b := y0 + (y1-y0)*(to-x0)/(x1-x0)
	return min(a, b), max(a, b), true
}

// placeNumbers is o with each number on its lines written where no
// other line runs across it (crossed) on a canvas width by height: a
// line's over its point, else under it; a stack's under its edge, in its
// own band, else over it (a part under 0 the other way about); and one
// crossed either way left off. And how many were left off. A stack's
// series write theirs under their points, and an item its own where it
// is written otherwise.
func (p csvPlot) placeNumbers(o obj, width, height int) (obj, int) {
	pl, ok := p.lineMarks(o, width, height)
	if !ok || len(pl.numbers) == 0 {
		return o, 0
	}
	stacked, scale := p.kind == "line-stacked", p.textScale()
	series := slices.Clone(keyOf(o, "series").([]any))
	data := map[int]compact{}
	off := 0
	for _, n := range pl.numbers {
		below := stacked && n.value >= 0
		var own obj
		switch {
		case !pl.crossed(n, below, scale):
		case !pl.crossed(n, !below, scale):
			below = !below
		default:
			own = obj{{"show", false}}
			off++
		}
		if own == nil && below != stacked {
			own = obj{{"position", map[bool]string{true: "bottom", false: "top"}[below]}}
		}
		if own == nil {
			continue
		}
		items, ok := data[n.series]
		if !ok {
			items = slices.Clone(keyOf(series[n.series].(obj), "data").(compact))
			data[n.series] = items
		}
		items[n.row] = withLabel(items[n.row], own)
	}
	for k, items := range data {
		series[k] = setKey(series[k].(obj), "data", items)
	}
	if stacked {
		for k, s := range series {
			if label, ok := keyOf(s.(obj), "label").(obj); ok && keyOf(label, "show") == true {
				series[k] = setKey(s.(obj), "label", setKey(label, "position", "bottom"))
			}
		}
	}
	return setKey(o, "series", series), off
}

// withLabel is a data item with the keys of own set on its label.
func withLabel(item any, own obj) obj {
	it, ok := item.(obj)
	if !ok {
		it = obj{{"value", item}}
	}
	label := objOf(keyOf(it, "label"))
	for _, e := range own {
		label = setKey(label, e.k, e.v)
	}
	return setKey(it, "label", label)
}

// lineCrowding is o with --labels all's numbers on its lines placed
// (placeNumbers) at the size csv lays it out for, those that would run
// into each other written where they fit, the server leaving out one of
// each two that would meet (labelLayout.hideOverlap), and a note of what
// is not written with the size at which each would be; or o placed and
// "".
func (p csvPlot) lineCrowding(o obj) (obj, string) {
	width, height := p.canvasWidth(), p.canvasHeight()
	scale := p.textScale()
	clear := func(w, h int) (obj, int, int) {
		at, off := p.placeNumbers(o, w, h)
		pl, _ := p.lineMarks(at, w, h)
		return at, off, overlaps(pl.boxes(scale), scale, false)
	}
	placed, off, meet := clear(width, height)
	if off == 0 && meet == 0 {
		return placed, ""
	}
	all := p.numbersRoom(func(w, h int) bool { _, off, meet := clear(w, h); return off == 0 && meet == 0 }, "-w", "-h")
	apart := ""
	if all == "" && meet > 0 && off > 0 {
		// Where two lines cross at a point, no size clears its number:
		// say still the size that parts the rest.
		apart = p.numbersRoom(func(w, h int) bool { _, _, meet := clear(w, h); return meet == 0 }, "-w", "-h")
	}
	if meet > 0 {
		series := slices.Clone(keyOf(placed, "series").([]any))
		for n, s := range series {
			if label, ok := keyOf(s.(obj), "label").(obj); ok && keyOf(label, "show") == true {
				series[n] = setKey(s.(obj), "labelLayout", obj{{"hideOverlap", true}})
			}
		}
		placed = setKey(placed, "series", series)
	}
	return placed, lineCrowdNote(fmt.Sprintf("%d by %d", width, height), meet, off, all, apart)
}

// lineCrowdNote says what lineCrowding did at size: meet pairs of
// numbers run into each other, which the server thins, and off left off
// with no room clear of another line, or under one over the axis's
// names; all is the size with room for every one, and apart, where
// there is none, for those that meet.
func lineCrowdNote(size string, meet, off int, all, apart string) string {
	var said []string
	if meet > 0 {
		run := "--labels all's numbers run into each other at " + size + ", and the server writes one of each two that would (labelLayout.hideOverlap)"
		if apart != "" {
			run += ": " + apart + " gives them room"
		}
		said = append(said, run)
	}
	if off > 0 {
		over := fmt.Sprintf("with no room over %s or under %s clear of the other lines and the axis's names", plural(off, "its point", "their points"), plural(off, "it", "them"))
		if meet > 0 {
			said = append(said, fmt.Sprintf("%d more %s left off, %s", off, plural(off, "is", "are"), over))
		} else {
			said = append(said, fmt.Sprintf("--labels all leaves off %d %s at %s, %s", off, plural(off, "number", "numbers"), size, over))
		}
	}
	note := strings.Join(said, "; ")
	if all != "" {
		note += ": " + all + " gives each room"
	}
	return note
}

// boxes is pl's numbers as crowding's boxes: each text's middle along
// the plot and up it.
func (pl linePlot) boxes(scale float64) []numberBox {
	out := make([]numberBox, 0, len(pl.numbers))
	for _, n := range pl.numbers {
		out = append(out, numberBox{place: n.place + float64(n.edge)*n.width/2, level: n.level + numberMiddle(n.below, scale), width: n.width, stack: -1})
	}
	return out
}
