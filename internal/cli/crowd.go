package cli

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strings"
)

// Bars' numbers that run into each other (t163): one series of
// horizontal bars has its numbers unasked, and 26 rows of them at 400
// high ran together, as --labels' did on 26 bars that stand at 400 wide;
// the server warned of each pair, and exit 4.

// textRoom is the room in pixels two numbers' lines need between their
// middles, at 12 px text, for the server to find them apart: 26 rows of
// rising bars ran theirs together at 400 high and not at 410, nor 25
// rows at 400, with the x axis's labels 20 pixels of the plot's height.
const textRoom = 11.2

// numberBox is a number by a bar: its middle along the axis the bars
// stand on and up the axis of values, in pixels, its width, and the
// place it is at in a stack, or -1.
type numberBox struct {
	place, level, width float64
	stack               int
}

// crowding is o with the numbers by its bars that would run into each
// other at the size csv lays it out for (canvasWidth, canvasHeight) put
// right, and a note of it, or o and "": those csv writes unasked are
// left off, and --labels' are written where they fit, the server leaving
// out one of each two that would meet (labelLayout.hideOverlap). Not
// under --split or --target, whose numbers are each panel's and the
// misses'.
func (p csvPlot) crowding(o obj) (obj, string) {
	horizontal := p.kind == "bar-horizontal"
	if p.split || p.target != nil || !horizontal && !(p.labels && (p.kind == "bar" || p.kind == "stacked-bars")) {
		return o, ""
	}
	width, height := p.canvasWidth(), p.canvasHeight()
	boxes := p.numberBoxes(o, width, height)
	if overlaps(boxes, p.textScale(), horizontal) == 0 {
		return o, ""
	}
	// The size each has room at: the bars' axis longer, in fifties.
	room := ""
	for more := 50; more <= 2000; more += 50 {
		w, h, flag, size := width+more, height, "-w", width+more
		if horizontal {
			w, h, flag, size = width, height+more, "-h", height+more
		}
		if overlaps(p.numberBoxes(o, w, h), p.textScale(), horizontal) == 0 {
			room = fmt.Sprintf("%s %d gives each room", flag, size/50*50)
			break
		}
	}
	series := slices.Clone(keyOf(o, "series").([]any))
	for n, s := range series {
		label, ok := keyOf(s.(obj), "label").(obj)
		switch {
		case !ok || keyOf(label, "show") != true:
		case p.labels:
			series[n] = setKey(s.(obj), "labelLayout", obj{{"hideOverlap", true}})
		default:
			series[n] = setKey(s.(obj), "label", setKey(slices.Clone(label), "show", false))
		}
	}
	o = setKey(o, "series", series)
	if p.labels {
		size, along := width, "wide"
		if horizontal {
			size, along = height, "high"
		}
		if room != "" {
			room = ": " + room
		}
		return o, fmt.Sprintf("--labels' numbers run into each other at %d %s, and the server writes one of each two that would (labelLayout.hideOverlap)%s", size, along, room)
	}
	if room != "" {
		room = ": " + room + ","
	}
	return o, fmt.Sprintf("the bars' numbers are left off: %d rows at %d high run them into each other%s or --labels writes those that fit", len(p.t.rows), height, room)
}

// canvasHeight is the height csv lays a chart out for: -h's, --slide's
// 450, or the server's 400.
func (p csvPlot) canvasHeight() int {
	switch {
	case p.given > 0:
		return p.given
	case p.slide:
		return 450
	}
	return 400
}

// overlaps is how many pairs of boxes run into each other: near along
// the bars' axis by half their widths and up it by textRoom where the
// bars stand, and the other way about where they lie; the parts of one
// stack aside, which are t190's.
func overlaps(boxes []numberBox, scale float64, horizontal bool) int {
	room := textRoom * scale
	reach := room
	for _, b := range boxes {
		if !horizontal {
			reach = max(reach, b.width)
		}
	}
	slices.SortFunc(boxes, func(a, b numberBox) int { return cmp.Compare(a.place, b.place) })
	count := 0
	for i, a := range boxes {
		for _, b := range boxes[i+1:] {
			along := b.place - a.place
			if along >= reach {
				break
			}
			apart := math.Abs(b.level - a.level)
			wide := (a.width + b.width) / 2
			switch {
			case a.stack >= 0 && a.stack == b.stack:
			case horizontal && along < room && apart < wide, !horizontal && along < wide && apart < room:
				count++
			}
		}
	}
	return count
}

// numberBoxes is where the server writes the numbers on o's bars, on a
// canvas width by height: each place's share of the plot, the bars of
// a group beside each other as the reference spaces them, and the
// values up an axis from and to round numbers.
func (p csvPlot) numberBoxes(o obj, width, height int) []numberBox {
	grid, ok := keyOf(o, "grid").(obj)
	if !ok {
		return nil
	}
	scale := p.textScale()
	horizontal := p.kind == "bar-horizontal"
	stacked := p.kind == "stacked-bars"
	values, texts, at := p.labelledNumbers(o)
	if len(values) == 0 {
		return nil
	}
	lo, hi := valueEnds(values, stacked)
	if hi <= lo {
		return nil
	}
	step := niceInterval((hi - lo) / 5)
	low, high := math.Floor(lo/step)*step, math.Ceil(hi/step)*step
	along, length, widest := p.barAxes(grid, width, height)
	share, place := bands(at, along)
	group := float64(len(values))
	if stacked {
		group = 1
	}
	bar := min(share*0.8/(group+0.3*(group-1)), widest)
	var boxes []numberBox
	sums := [2][]float64{make([]float64, len(values[0])), make([]float64, len(values[0]))}
	for j, column := range values {
		for r, v := range column {
			if math.IsNaN(v) {
				continue
			}
			// A bar's number is over its top or past its end, which for
			// one under 0 is the axis's line.
			b := numberBox{place: place(r), level: max(v, 0), width: textWidth(texts[j][r], 12*scale), stack: -1}
			if stacked {
				side := sums[0]
				if v < 0 {
					side = sums[1]
				}
				b.level, b.stack = side[r]+v/2, r
				side[r] += v
			} else {
				b.place += (float64(j) - (group-1)/2) * bar * 1.3
			}
			b.level = (b.level - low) / (high - low) * length
			if horizontal {
				b.level += b.width / 2
			}
			boxes = append(boxes, b)
		}
	}
	return boxes
}

// bands is the width of a bar's band on an axis along pixels long with
// places at, and the middle of the band of each: as the server lays bars
// on a time axis, each band the least gap between two dates wide, half
// a band in from each end; on one of names, at is their order, and each
// band an even share.
func bands(at []float64, along float64) (band float64, place func(int) float64) {
	lo, hi := slices.Min(at), slices.Max(at)
	gap := hi - lo
	sorted := slices.Sorted(slices.Values(at))
	for n := 1; n < len(sorted); n++ {
		if d := sorted[n] - sorted[n-1]; d > 0 {
			gap = min(gap, d)
		}
	}
	if gap <= 0 {
		return along, func(int) float64 { return along / 2 }
	}
	band = along * gap / (hi - lo + gap)
	return band, func(r int) float64 { return band/2 + (at[r]-lo)/(hi-lo)*(along-band) }
}

// barAxes is how long in pixels the axis the bars stand on is in grid,
// on a canvas width by height, and the axis of their values, and the
// widest a bar is drawn: along x, the grid less its y labels' room, and
// up it, less the x axis's labels'; where they lie, up the side less
// those, and across less their names' room.
func (p csvPlot) barAxes(grid obj, width, height int) (along, length, widest float64) {
	scale := p.textScale()
	flat, drawn := p.plots(grid)
	top, _ := keyOf(grid, "top").(int)
	bottom, _ := keyOf(grid, "bottom").(int)
	up := float64(height-top-bottom) - 20*scale
	if p.kind != "bar-horizontal" {
		return float64(drawn + width - p.canvasWidth()), up, 40
	}
	names := 30.0
	if !p.timeAxis() {
		for _, n := range p.xNames() {
			names = max(names, textWidth(n, 12*scale))
		}
	}
	return up, float64(flat+width-p.canvasWidth()) - names - 8, 28
}

// labelledNumbers is the values of o's series whose numbers are shown,
// NaN for a gap, the text of each as the server writes it, its own
// formatter's or the series' with {c} the number as the JSON has it,
// and where each place is along its axis: a date, or its order.
func (p csvPlot) labelledNumbers(o obj) (values [][]float64, texts [][]string, at []float64) {
	series, _ := keyOf(o, "series").([]any)
	for _, s := range series {
		label, _ := keyOf(s.(obj), "label").(obj)
		data, ok := keyOf(s.(obj), "data").(compact)
		if !ok || keyOf(label, "show") != true {
			continue
		}
		template, _ := keyOf(label, "formatter").(string)
		column, words := make([]float64, len(data)), make([]string, len(data))
		if at == nil {
			at = make([]float64, len(data))
			for r, item := range data {
				at[r] = float64(r)
				if date, ok := p.dateOf(item); ok {
					at[r] = date
				}
			}
		}
		for r, item := range data {
			v, text := p.numberOf(item)
			if text == "" && !math.IsNaN(v) {
				text = formatNumber(v)
				if template != "" {
					text = strings.Replace(template, "{c}", text, 1)
				}
			}
			column[r], words[r] = v, text
		}
		values, texts = append(values, column), append(texts, words)
	}
	return values, texts, at
}

// dateOf is the date of a series' data item on a time axis, in
// milliseconds: the other of its pair than its number.
func (p csvPlot) dateOf(item any) (float64, bool) {
	if it, ok := item.(obj); ok {
		item = keyOf(it, "value")
	}
	pair, ok := item.(compact)
	if !ok || len(pair) != 2 {
		return 0, false
	}
	date := pair[0]
	if p.sideways() {
		date = pair[1]
	}
	switch d := date.(type) {
	case int64:
		return float64(d), true
	case float64:
		return d, true
	}
	return 0, false
}

// numberOf is the number of a series' data item, NaN for none, and the
// text its own label writes, or "".
func (p csvPlot) numberOf(item any) (float64, string) {
	switch it := item.(type) {
	case float64:
		return it, ""
	case int:
		return float64(it), ""
	case compact:
		if len(it) == 2 {
			return p.numberOf(p.pointValue(it))
		}
	case obj:
		v, _ := p.numberOf(keyOf(it, "value"))
		label, _ := keyOf(it, "label").(obj)
		text, _ := keyOf(label, "formatter").(string)
		return v, text
	}
	return math.NaN(), ""
}

// valueEnds is the least and most of the values, from 0, or of their
// sums where they are stacked, each sign apart.
func valueEnds(values [][]float64, stacked bool) (lo, hi float64) {
	up, down := make([]float64, len(values[0])), make([]float64, len(values[0]))
	for _, column := range values {
		for r, v := range column {
			switch {
			case math.IsNaN(v):
			case !stacked:
				lo, hi = min(lo, v), max(hi, v)
			case v < 0:
				down[r] += v
				lo = min(lo, down[r])
			default:
				up[r] += v
				hi = max(hi, up[r])
			}
		}
	}
	return lo, hi
}

// niceInterval is the step between an axis's numbers the server takes
// for a fifth of its span v: 1, 2, 3, 5 or 10 times a power of ten,
// the nearest, as the reference's nice() rounds.
func niceInterval(v float64) float64 {
	exp := math.Pow10(int(math.Floor(math.Log10(v))))
	f := v / exp
	for _, step := range []struct{ under, nice float64 }{{1.5, 1}, {2.5, 2}, {4, 3}, {7, 5}} {
		if f < step.under {
			return step.nice * exp
		}
	}
	return 10 * exp
}
