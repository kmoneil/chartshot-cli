package cli

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strconv"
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

// textSlack is how far in pixels two numbers may cross side by side and
// still be found apart, as the server lets two boxes cross by a pixel:
// a south line's 115 and a north line's 114 crossing by 0.35 px at 750
// wide were not warned of, by 2.5 px at 700 they were (t408).
const textSlack = 1.0

// numberBox is a number by a bar: its middle along the axis the bars
// stand on and up the axis of values, in pixels, its width, and the
// place it is at in a stack, or -1.
type numberBox struct {
	place, level, width float64
	stack               int
}

// crowding is o with the numbers by its bars, or at a line's points
// under --labels all, that would run into each other at the size csv
// lays it out for (canvasWidth, canvasHeight) put right, and a note of
// it, or o and "": those csv writes unasked are left off, and --labels'
// are written where they fit, the server leaving out one of each two
// that would meet (labelLayout.hideOverlap). A line's are first placed
// clear of the other lines (lineCrowding). Not under --split or
// --target, whose numbers are each panel's and the misses'.
func (p csvPlot) crowding(o obj) (obj, string) {
	horizontal := p.kind == "bar-horizontal"
	if p.everyPoint && lineKind(p.kind) && !p.split && p.target == nil {
		return p.lineCrowding(o)
	}
	if p.split || p.target != nil || !horizontal && !(p.labels && (p.kind == "bar" || p.kind == "stacked-bars")) {
		return o, ""
	}
	width, height := p.canvasWidth(), p.canvasHeight()
	if overlaps(p.numberBoxes(o, width, height), p.textScale(), horizontal, 1) == 0 {
		return o, ""
	}
	flag := "-w"
	if horizontal {
		flag = "-h"
	}
	room := p.numbersRoom(func(w, h int) bool { return overlaps(p.numberBoxes(o, w, h), p.textScale(), horizontal, 1) == 0 }, flag)
	if room != "" {
		room += " gives each room"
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
		size := fmt.Sprintf("%d wide", width)
		if horizontal {
			size = fmt.Sprintf("%d high", height)
		}
		if room != "" {
			room = ": " + room
		}
		return o, fmt.Sprintf("--labels' numbers run into each other at %s, and the server writes one of each two that would (labelLayout.hideOverlap)%s", size, room)
	}
	if room != "" {
		room = ": " + room + ","
	}
	return o, fmt.Sprintf("the bars' numbers are left off: %d rows at %d high run them into each other%s or --labels writes those that fit", len(p.t.rows), height, room)
}

// numbersRoom is the size at which clear says no numbers run into each
// other, as -w or -h says it ("-h 950"), in fifties, flags tried in
// turn; or "". A line's -w, and else its -h, where two lines' numbers
// at one point meet at any width.
func (p csvPlot) numbersRoom(clear func(w, h int) bool, flags ...string) string {
	width, height := p.canvasWidth(), p.canvasHeight()
	for _, flag := range flags {
		for more := 50; more <= 2000; more += 50 {
			w, h, size := width+more, height, width+more
			if flag == "-h" {
				w, h, size = width, height+more, height+more
			}
			if clear(w, h) {
				return fmt.Sprintf("%s %d", flag, size/50*50)
			}
		}
	}
	return ""
}

// lineSpan is where the value axis of a line of values ends, from and
// to round numbers: about the numbers where it is drawn so (scaled), and
// else from 0.
func lineSpan(values [][]float64, scaled bool) (low, high float64) {
	lo, hi := valueEnds(values, false)
	if scaled {
		lo, hi = math.Inf(1), math.Inf(-1)
		for _, column := range values {
			for _, v := range column {
				if !math.IsNaN(v) {
					lo, hi = min(lo, v), max(hi, v)
				}
			}
		}
	}
	if hi <= lo {
		return lo, hi
	}
	step := niceInterval((hi - lo) / 5)
	return math.Floor(lo/step) * step, math.Ceil(hi/step) * step
}

// drawnEnds is the first point of column drawn and the last, whose
// numbers edged aligns, -1 for none.
func drawnEnds(column []float64) (first, last int) {
	first, last = -1, -1
	for r, v := range column {
		if math.IsNaN(v) {
			continue
		}
		if first < 0 {
			first = r
		}
		last = r
	}
	return first, last
}

// stackedLevels is where each of values' points lies on a stack of
// them: its own and those before it added, each sign apart.
func stackedLevels(values [][]float64) [][]float64 {
	up, down := make([]float64, len(values[0])), make([]float64, len(values[0]))
	out := make([][]float64, len(values))
	for j, column := range values {
		out[j] = slices.Clone(column)
		for r, v := range column {
			switch {
			case math.IsNaN(v):
			case v < 0:
				down[r] += v
				out[j][r] = down[r]
			default:
				up[r] += v
				out[j][r] = up[r]
			}
		}
	}
	return out
}

// ends is o with the numbers of bars under 0 that have no room past
// their ends, a line of text between them and the lowest of their axis,
// written inside them (t189): the server rounds an axis's end from its
// lowest number, returns' -75 to -80, and past its bar -75 ran into the
// month under it. Each axis's bars, a panel's under --split, at the
// height of their grid on the canvas csv lays the chart out for; or
// where bars lie, its width, each number as wide as it is written: past
// its bar's end it ran into the names up the side (t456).
func (p csvPlot) ends(o obj) obj {
	// Bars of one series lying along x have their numbers unasked;
	// insideEnds passes over a series that shows none.
	if p.underEnd() == "" {
		return o
	}
	lying := p.kind == "bar-horizontal"
	key := map[bool]string{false: "yAxis", true: "xAxis"}[lying]
	grids, axes := listOf(keyOf(o, "grid")), listOf(keyOf(o, key))
	series := slices.Clone(keyOf(o, "series").([]any))
	for a, axis := range axes {
		g, _ := keyOf(axis, "gridIndex").(int)
		if g >= len(grids) {
			continue
		}
		on := func(s obj) bool { n, _ := keyOf(s, key+"Index").(int); return n == a }
		low, high, ok := p.axisEnds(axis, series, on)
		if !ok {
			continue
		}
		length := p.valueLength(grids[g])
		cramped := func(v float64, text string) bool {
			need := 5 + textRoom*p.textScale()
			if lying {
				need = 5 + textWidth(text, 12*p.textScale())
			}
			return (v-low)/(high-low)*length < need
		}
		for n, s := range series {
			if on(s.(obj)) {
				series[n] = p.insideEnds(s.(obj), cramped)
			}
		}
	}
	return setKey(o, "series", series)
}

// valueLength is how long in pixels the axis of values of the bars in
// grid is, on the canvas csv lays the chart out for: its height less the
// names' room under it, or where bars lie, its width less theirs beside
// it, in a grid that holds them (barAxes), else between its edges.
func (p csvPlot) valueLength(grid obj) float64 {
	width, height := float64(p.canvasWidth()), float64(p.canvasHeight())
	if p.kind != "bar-horizontal" {
		return height - edgePixels(keyOf(grid, "top"), height) - edgePixels(keyOf(grid, "bottom"), height) - 20*p.textScale()
	}
	if index(grid, "containLabel") >= 0 {
		_, length, _ := p.barAxes(grid, p.canvasWidth(), p.canvasHeight())
		return length
	}
	left, right := edgePixels(keyOf(grid, "left"), width), edgePixels(keyOf(grid, "right"), width)
	if px, ok := keyOf(grid, "left").(int); ok && p.slide && px > 16 {
		// --slide widens an edge in pixels a third (slideGrid).
		left = 16 + float64(px-16)*4/3
	}
	if px, ok := keyOf(grid, "right").(int); ok && p.slide && px > 24 {
		right = float64(px) * 4 / 3
	}
	return width - left - right
}

// axisEnds is where the y axis axis ends, as given or as the server
// rounds them out from 0 and the numbers of the series on it; not ok
// where it has none.
func (p csvPlot) axisEnds(axis obj, series []any, on func(obj) bool) (low, high float64, ok bool) {
	for _, s := range series {
		if !on(s.(obj)) {
			continue
		}
		data, _ := keyOf(s.(obj), "data").(compact)
		for _, item := range data {
			if v, _ := p.numberOf(item); !math.IsNaN(v) {
				low, high = min(low, v), max(high, v)
			}
		}
	}
	if high <= low {
		return 0, 0, false
	}
	step := niceInterval((high - low) / 5)
	low, high = math.Floor(low/step)*step, math.Ceil(high/step)*step
	if v, given := keyOf(axis, "min").(float64); given {
		low = v
	}
	if v, given := keyOf(axis, "max").(float64); given {
		high = v
	}
	return low, high, high > low
}

// insideEnds is the series s with the number of each bar under 0 whose
// end has no room past it, as cramped says of its number and its text,
// written inside its end.
func (p csvPlot) insideEnds(s obj, cramped func(v float64, text string) bool) obj {
	label, _ := keyOf(s, "label").(obj)
	data, ok := keyOf(s, "data").(compact)
	if !ok || keyOf(label, "show") != true {
		return s
	}
	template, _ := keyOf(label, "formatter").(string)
	inside := map[bool]string{false: "insideBottom", true: "insideLeft"}[p.kind == "bar-horizontal"]
	out := slices.Clone(data)
	for r, item := range data {
		it, ok := item.(obj)
		if v, text := p.itemNumber(item, template); !ok || math.IsNaN(v) || v >= 0 || !cramped(v, text) {
			continue
		}
		own, _ := keyOf(it, "label").(obj)
		out[r] = setKey(slices.Clone(it), "label", setKey(slices.Clone(own), "position", inside))
	}
	return setKey(s, "data", out)
}

// listOf is a key's value as a list: one object as a list of it.
func listOf(v any) []obj {
	switch l := v.(type) {
	case obj:
		return []obj{l}
	case []any:
		out := make([]obj, 0, len(l))
		for _, e := range l {
			if o, ok := e.(obj); ok {
				out = append(out, o)
			}
		}
		return out
	}
	return nil
}

// edgePixels is a grid's edge in pixels on a canvas of height: as it is,
// or a share of it, "37.7%".
func edgePixels(v any, height float64) float64 {
	switch e := v.(type) {
	case int:
		return float64(e)
	case float64:
		return e
	case string:
		if share, err := strconv.ParseFloat(strings.TrimSuffix(e, "%"), 64); err == nil && strings.HasSuffix(e, "%") {
			return share / 100 * height
		}
	}
	return 0
}

// shortParts is o with the numbers of the parts of its stacked bars too
// short for a line of text at the height csv lays the chart out for
// left off, and a note of it, or o and "" (t190): such a number spilled
// over the part over it, whose number it ran into, or under the bar over
// the name along x, reports' 95 and 12 against an axis to 6,000. With
// none shorter than textRoom no two meet: their middles are half their
// heights apart. The size with room is said where one is.
func (p csvPlot) shortParts(o obj) (obj, string) {
	if p.kind != "stacked-bars" || !p.labels || p.split {
		return o, ""
	}
	short := p.shortOf(o, p.canvasHeight())
	count := 0
	for _, parts := range short {
		count += len(parts)
	}
	if count == 0 {
		return o, ""
	}
	room := ""
	for more := 50; more <= 2000; more += 50 {
		if left := p.shortOf(o, p.canvasHeight()+more); len(left) == 0 {
			room = fmt.Sprintf(": -h %d gives each room", (p.canvasHeight()+more)/50*50)
			break
		}
	}
	series := slices.Clone(keyOf(o, "series").([]any))
	for n, parts := range short {
		data := slices.Clone(keyOf(series[n].(obj), "data").(compact))
		for _, r := range parts {
			it, ok := data[r].(obj)
			if !ok {
				it = obj{{"value", data[r]}}
			}
			own, _ := keyOf(it, "label").(obj)
			data[r] = setKey(slices.Clone(it), "label", setKey(slices.Clone(own), "show", false))
		}
		series[n] = setKey(series[n].(obj), "data", data)
	}
	parts := "parts"
	if count == 1 {
		parts = "part"
	}
	return setKey(o, "series", series), fmt.Sprintf("--labels leaves off the numbers of %d %s of the stacks too short for a line of text at %d high%s", count, parts, p.canvasHeight(), room)
}

// shortOf is the places of the parts too short for their number in each
// of o's series, by the series' place, on a canvas height high.
func (p csvPlot) shortOf(o obj, height int) map[int][]int {
	grid, ok := keyOf(o, "grid").(obj)
	values, _, _ := p.labelledNumbers(o)
	if !ok || len(values) == 0 {
		return nil
	}
	lo, hi := valueEnds(values, true)
	if hi <= lo {
		return nil
	}
	step := niceInterval((hi - lo) / 5)
	span := math.Ceil(hi/step)*step - math.Floor(lo/step)*step
	_, length, _ := p.barAxes(grid, p.canvasWidth(), height)
	short := map[int][]int{}
	series, _ := keyOf(o, "series").([]any)
	n := -1
	for k, s := range series {
		if label, _ := keyOf(s.(obj), "label").(obj); keyOf(label, "show") != true {
			continue
		}
		n++
		for r, v := range values[n] {
			if !math.IsNaN(v) && v != 0 && math.Abs(v)/span*length < textRoom*p.textScale() {
				short[k] = append(short[k], r)
			}
		}
	}
	return short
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

// overlaps is how many pairs of boxes run into each other, most of them
// counted, and no more looked for: near along
// the bars' axis by half their widths and up it by textRoom where the
// bars stand, and the other way about where they lie; the parts of one
// stack aside, which are t190's.
func overlaps(boxes []numberBox, scale float64, horizontal bool, most int) int {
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
			if count == most {
				return count
			}
			along := b.place - a.place
			if along >= reach {
				break
			}
			apart := math.Abs(b.level - a.level)
			// Two texts may cross by textSlack and still read as apart.
			wide := (a.width+b.width)/2 - textSlack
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
// a group beside each other as the reference spaces them (the server at
// 550 wide drew three bars 16 px wide and 19.5 apart in a band of 72),
// and the values up an axis from and to round numbers.
func (p csvPlot) numberBoxes(o obj, width, height int) []numberBox {
	grid, ok := keyOf(o, "grid").(obj)
	if !ok {
		return nil
	}
	scale := p.textScale()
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
	// The reference's band gap narrows with the bars in it, max(35 - 4
	// bars, 15) percent, and bars beside each other are 10% of one apart.
	gap := max(35-4*group, 15) / 100
	bar := min(share*(1-gap)/(group+0.1*(group-1)), widest)
	var boxes []numberBox
	sums := [2][]float64{make([]float64, len(values[0])), make([]float64, len(values[0]))}
	for j, column := range values {
		for r, v := range column {
			if math.IsNaN(v) {
				continue
			}
			b := numberBox{place: place(r), level: v, width: textWidth(texts[j][r], 12*scale), stack: -1}
			if stacked {
				side := sums[0]
				if v < 0 {
					side = sums[1]
				}
				b.level, b.stack = side[r]+v/2, r
				side[r] += v
			} else {
				b.place += (float64(j) - (group-1)/2) * bar * 1.1
				b.level = p.numberEnd(v, b.width, (high-low)/length)
			}
			b.level = (b.level - low) / (high - low) * length
			boxes = append(boxes, b)
		}
	}
	return boxes
}

// numberEnd is where up the axis of values the middle of the number of
// a bar of v, width pixels wide, is, at unit of it a pixel: past the
// bar's end, under it where it is under 0 (underEnd), else at the axis's
// line, the top of a bar under it; half the text further for its middle.
func (p csvPlot) numberEnd(v, width, unit float64) float64 {
	past := 5 + textRoom*p.textScale()/2
	if p.kind == "bar-horizontal" {
		past = 5 + width/2
	}
	switch {
	case v >= 0:
	case p.underEnd() != "":
		past = -past
	default:
		v = 0
	}
	return v + past*unit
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
			column[r], words[r] = p.itemNumber(item, template)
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
