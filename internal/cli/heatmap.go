package cli

import (
	"cmp"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/kmoneil/chartshot-cli/internal/report"
)

// A heatmap's and a calendar's colours: as light as the page at 0, and
// towards red under it and blue over it, or --colors' two (t369): red
// and green, gains in green. Red and blue stay the default, which a
// colour-blind reader tells apart. A scale on one side of 0 runs from
// light to that side's colour; the default's over 0 from a pale blue.
var (
	heatSides = [2]string{"#d8312e", "#075fc9"}
	heatLight = "#f5f5f5"
	heatPale  = "#eef4fc"
)

// outlierFactor is how many times farther from 0 than the 95th
// percentile of the numbers one lies for the scale's ends to come in
// (outlierEnd).
const outlierFactor = 2

// heatmapMistake is what is wrong with --type heatmap and what was given
// with it, or "".
func (a csvAsk) heatmapMistake() string {
	if a.kind != "heatmap" {
		return ""
	}
	switch {
	case a.split:
		return "a heatmap is one grid of cells: leave out --split"
	case len(a.marks) > 0 || a.markFrom != "":
		return "--mark and --mark-from draw a line across a line or bars, and a heatmap is a grid of cells: leave it out"
	case len(a.highlight) > 0:
		return "a heatmap's colours are its numbers, and --highlight would grey some: leave it out"
	case a.log != "":
		return "--log draws a line's axes on a log scale, and a heatmap's axes are names: leave it out"
	case a.fromZero:
		return "--from-zero is a line's y axis, and a heatmap's scale starts at 0 unless its numbers lie under it: leave it out"
	case a.count && !a.acrossX():
		return "a heatmap of counts is of two columns of names: -x for one, --by for the other (--count -x hour --by weekday)"
	}
	return ""
}

// colorsMistake is what is wrong with --colors as it was given, or "".
func (a csvAsk) colorsMistake() string {
	switch {
	case a.sides == nil:
	case a.kind != "heatmap" && a.kind != "calendar":
		return "--colors names a heatmap's or a calendar's two colours, under 0 and over it: give it with --type heatmap or --type calendar"
	}
	return ""
}

// scaleSides is --colors' two colours, under 0 and over it, LOW,HIGH, or
// nil where it was not given; or what is wrong with it. A comma inside
// a colour's parentheses, rgb(0, 128, 0)'s, is its own.
func scaleSides(given string) ([]string, string) {
	if given == "" {
		return nil, ""
	}
	var sides []string
	depth, start := 0, 0
	for i, r := range given {
		switch {
		case r == '(':
			depth++
		case r == ')':
			depth--
		case r == ',' && depth == 0:
			sides, start = append(sides, strings.TrimSpace(given[start:i])), i+1
		}
	}
	sides = append(sides, strings.TrimSpace(given[start:]))
	if len(sides) != 2 || sides[0] == "" || sides[1] == "" {
		return nil, fmt.Sprintf("--colors takes two colours, the one under 0 and the one over it, LOW,HIGH (red,green for gains in green), and was given `%s`", given)
	}
	return sides, ""
}

// acrossX is whether a heatmap's table is a long one: a row for each
// name along x and name in --by's column (hour, weekday, count), put wide
// with a column a name, so that its rows lie along x and its columns up
// the side. Without, the file is the grid as it is drawn: its first
// column the names up the side, its header the names along the top.
func (a csvAsk) acrossX() bool {
	return a.byGiven || a.by != "" || len(a.held) > 0
}

// heatmapOption is p as a heatmap (t222): a cell for each name along x
// and each column, coloured by its number on a scale whose key is under
// it, from 0 or the least, or about 0 where the numbers lie both sides;
// --max and --min set its ends. A gap is no cell. --labels writes each
// cell's number, which the server writes dark or light by the cell's
// colour. Each was otherwise written by hand: a cohort's weeks, a
// confusion matrix, commits by weekday and hour.
func (p csvPlot) heatmapOption() (obj, []string, *report.Report) {
	p.t = p.t.wholeRun(p.xi, map[bool]string{true: "0"}[p.counts])
	t := p.t
	xs, ys := p.xNames(), p.names()
	if !p.across {
		xs, ys = ys, xs
	}
	unit, _ := t.axisUnit(p.ys...)
	places, mark := maxOf(t.places(p.ys)), t.mark(p.ys[0])
	var data []any
	var cells []heatCell
	for r, row := range t.rows {
		for c, i := range p.ys {
			v, gap, ok := t.cell(i, row[i])
			if !ok || gap {
				continue
			}
			at := []any{c, r, v}
			if p.across {
				at = []any{r, c, v}
			}
			data, cells = append(data, obj{{"value", at}}), append(cells, heatCell{t.header[i], strings.TrimSpace(row[p.xi]), v})
		}
	}
	if len(cells) == 0 {
		return nil, nil, invalidCSV(t.shown+" has no numbers in its cells to colour", "-y names the columns of numbers")
	}
	s := p.heatBounds(cells)
	o := p.frame(nil, p.title, 24)
	o = setKey(o, "grid", setKey(keyOf(o, "grid").(obj), "bottom", int(56*p.textScale())))
	plain := obj{{"axisTick", obj{{"show", false}}}, {"axisLine", obj{{"show", false}}}}
	narrow := ""
	if p.labels {
		var texts []string
		texts, narrow = p.cellTexts(keyOf(o, "grid").(obj), cells, xs, ys, places, func(v float64, places int) string {
			return strings.Replace(cmp.Or(unit, "{value}"), "{value}", grouped(v, places, mark, true), 1)
		})
		for n, text := range texts {
			data[n] = append(data[n].(obj), kv{"label", obj{{"formatter", text}}})
		}
	}
	x := append(obj{{"type", "category"}, {"data", compact(anys(xs))}}, plain...)
	if !p.across {
		// The file's header, along the top as it reads.
		x = append(x, kv{"position", "top"})
	}
	// The first row at the top, as the file reads.
	y := append(obj{{"type", "category"}, {"data", compact(anys(ys))}, {"inverse", true}}, plain...)
	key, keyEnds := p.heatKey(s, cells, func(v float64) string { return labelText(v, places, mark, unit) })
	series := obj{{"type", "heatmap"}}
	if apart := p.cellsApart(len(xs), len(ys)); apart > 0 {
		series = append(series, kv{"itemStyle", obj{{"borderColor", "#fff"}, {"borderWidth", apart}}})
	}
	if p.labels {
		series = append(series, kv{"label", obj{{"show", true}}})
	}
	if rows, columns, ok := cornerNames(t.header[p.xi]); ok {
		if p.across {
			rows, columns = columns, rows
		}
		x, y, o = p.cornerNamed(x, y, o, columns, rows, ys)
	}
	o = append(o, kv{"xAxis", x}, kv{"yAxis", y}, kv{"visualMap", key}, kv{"series", []any{append(series, kv{"data", data})}})
	return o, append(p.heatNotes(s, cells, keyEnds), nonEmpty([]string{narrow})...), nil
}

// cellTexts is what --labels writes in each of cells, in a grid of the
// columns xs and the rows ys: its number as write has it, to as many
// decimals in each, places or the most that the cells are wide enough
// for; and a note of decimals left off, or of numbers wider than their
// cells still, with the -w that has room. A year's months of changes at
// 600 wide wrote -27.49% across its cell's edges, and 4.4% beside 4.92%
// (t492). One decimal is kept, and two where every number is under 1.
func (p csvPlot) cellTexts(grid obj, cells []heatCell, xs, ys []string, places int, write func(float64, int) string) ([]string, string) {
	size := 12 * p.textScale()
	names, most := 0.0, 0.0
	for _, name := range ys {
		names = max(names, textWidth(name, size))
	}
	for _, c := range cells {
		most = max(most, math.Abs(c.v))
	}
	left, _ := keyOf(grid, "left").(int)
	right, _ := keyOf(grid, "right").(int)
	beside := float64(left+right) + names + 8
	cell := (float64(p.canvasWidth()) - beside) / float64(max(len(xs), 1))
	// written is each text at n decimals, and the widest of them, with 2
	// pixels clear either side.
	written := func(n int) (texts []string, widest string, room float64) {
		for _, c := range cells {
			text := write(roundTo(c.v, n)+0, n)
			if w := textWidth(text, size) + 4; w > room {
				widest, room = text, w
			}
			texts = append(texts, text)
		}
		return texts, widest, room
	}
	texts, widest, room := written(places)
	if room <= cell {
		return texts, ""
	}
	wide := int(math.Ceil((room*float64(len(xs))+beside)/50)) * 50
	note := fmt.Sprintf("the cells are %.0f pixels wide, too narrow for %s", cell, widest)
	least := 1
	if most < 1 {
		least = 2
	}
	fewer := places
	for fewer > least && room > cell {
		fewer--
		texts, widest, room = written(fewer)
	}
	if fewer < places {
		note += fmt.Sprintf(", so each number is written to %s", fmt.Sprintf("%d %s", fewer, plural(fewer, "decimal", "decimals")))
	}
	if room > cell {
		note += ", and " + widest + " runs past its cell still"
	}
	return texts, fmt.Sprintf("%s: -w %d has room for every decimal", note, wide)
}

// cellsApart is the pixels of page between a heatmap's cells, columns
// across by rows down: 2, less where a cell's shorter side is under 16,
// an eighth of it, and none under 8. A year of days by 48 half hours, 4
// pixels a cell, was drawn as stripes of page, its colours washed out
// (t472). Of the size csv is told, or the server's own.
func (p csvPlot) cellsApart(columns, rows int) int {
	width, height := p.box()
	if height == 0 {
		width, height = cmp.Or(p.wide, 600), 400
	}
	// The names up the side, and the title and the key above and below.
	side := min((width-80)/max(columns, 1), (height-108)/max(rows, 1))
	return max(0, min(2, side/8))
}

// cornerNames is the two halves of a grid's corner header, true \
// predicted: what its rows are and what its columns are. A confusion
// matrix says so there, and its heatmap named neither axis, so nothing
// in the image said which side was the truth (t365).
func cornerNames(header string) (rows, columns string, ok bool) {
	rows, columns, ok = strings.Cut(header, `\`)
	rows, columns = strings.TrimSpace(rows), strings.TrimSpace(columns)
	return rows, columns, ok && rows != "" && columns != "" && !strings.Contains(columns, `\`)
}

// cornerNamed is a heatmap's axes x and y named along and up, and o
// with room for the names: x's over its names along the top, or under
// them at the bottom; y's up the side past the widest of its names,
// sideNames.
func (p csvPlot) cornerNamed(x, y, o obj, along, up string, sideNames []string) (obj, obj, obj) {
	grid := keyOf(o, "grid").(obj)
	edge := map[bool]string{false: "top", true: "bottom"}[p.across]
	x = append(x, kv{"name", along}, kv{"nameLocation", "middle"}, kv{"nameGap", 28})
	grid = setKey(grid, edge, keyOf(grid, edge).(int)+22)
	widest := 0
	for _, n := range sideNames {
		widest = max(widest, utf8.RuneCountInString(n))
	}
	y = append(y, kv{"name", up}, kv{"nameLocation", "middle"}, kv{"nameGap", 7*widest + 18})
	// Past the plot's own room by more for longer names, which are
	// narrower than 7 pixels a letter, so that the name clears the edge.
	grid = setKey(grid, "left", max(keyOf(grid, "left").(int), 30+widest))
	return x, y, setKey(o, "grid", grid)
}

// calendarOrdered is the columns ys in the order of the week or the
// year where each is named for a day (Mon, Monday) or a month (Jan,
// January), in English; else as they are.
func calendarOrdered(t *csvTable, ys []int) []int {
	names := make([]string, len(ys))
	for n, i := range ys {
		names[n] = t.header[i]
	}
	places := calendarPlaces(names)
	if places == nil {
		return ys
	}
	at := make(map[int]int, len(ys))
	for n, i := range ys {
		at[i] = places[n]
	}
	return slices.SortedStableFunc(slices.Values(ys), func(a, b int) int { return at[a] - at[b] })
}

// calendarPlaces is each of names' place in the week or the year where
// they are all days by name (Mon, Monday), or all months, in English;
// nil where they are not.
func calendarPlaces(names []string) []int {
	for _, calendar := range [][]string{
		{"monday", "tuesday", "wednesday", "thursday", "friday", "saturday", "sunday"},
		{"january", "february", "march", "april", "may", "june", "july", "august", "september", "october", "november", "december"},
	} {
		var places []int
		for _, name := range names {
			n := slices.IndexFunc(calendar, func(full string) bool { return calendarName(name, full) })
			if n < 0 {
				break
			}
			places = append(places, n)
		}
		if len(places) == len(names) && len(names) > 0 {
			return places
		}
	}
	return nil
}

// calendarName is whether name is full, a day's or a month's name, or
// its first three letters (Wed, Sep), in any case.
func calendarName(name, full string) bool {
	name = strings.ToLower(strings.TrimSpace(name))
	return name == full || len(name) == 3 && strings.HasPrefix(full, name)
}

// heatCell is a heatmap's or a calendar's cell: its number, and where
// it is, its column's name (none for a calendar's) and its row's.
type heatCell struct {
	whose, at string
	v         float64
}

// said is c as stderr names it: Feb -27.5 at 2026, or 40 at 2026-03-05.
func (c heatCell) said() string {
	return strings.TrimSpace(c.whose + " " + formatNumber(roundTo(c.v, 6)) + " at " + c.at)
}

// heatScale is the scale a heatmap's or a calendar's cells are coloured
// on: its ends, and its colours from low to high.
type heatScale struct {
	low, high float64
	colours   []any
	// both is whether it runs from under 0 to over it, light at its
	// middle; least and most are the cells' numbers' ends.
	both        bool
	least, most float64
	// clipped is whether its ends came in for a number far past the
	// rest (outlierEnd); mirrored names the one of --max and --min that
	// set both ends (t394), or "".
	clipped  bool
	mirrored string
}

// middle is where a scale of both sides is as light as the page.
func (s heatScale) middle() float64 { return (s.low + s.high) / 2 }

// heatBounds is the scale of a heatmap's or a calendar's cells: from 0,
// or about 0 as far either way where they lie both sides of it, to the
// farthest; to the 95th percentile of how far they lie from 0, where
// one lies far past it (outlierEnd); --max's and --min's where given.
// One of the two given, on a scale both sides of 0, sets the other as
// far the other way: --max 8 alone set the top, the bottom stayed at
// the farthest loss, -38, and the scale's light middle, at -15, drew a
// small loss blue as a gain is (t394).
func (p csvPlot) heatBounds(cells []heatCell) heatScale {
	s := heatScale{least: cells[0].v, most: cells[0].v}
	for _, c := range cells {
		s.least, s.most = min(s.least, c.v), max(s.most, c.v)
	}
	s.low, s.high = min(0, s.least), max(0, s.most)
	if p.shares {
		s.high = 100
	}
	if s.least < 0 && s.most > 0 {
		far := max(-s.least, s.most)
		s.low, s.high = -far, far
	}
	b := p.bounds
	if end, ok := outlierEnd(cells); ok && !p.shares && !b.given() {
		s.low, s.high, s.clipped = max(s.low, -end), min(s.high, end), true
	}
	if b.top != nil {
		s.high = *b.top
	}
	if b.bottom != nil {
		s.low = *b.bottom
	}
	switch {
	case b.top != nil && b.bottom == nil && s.low < 0 && s.high > 0:
		s.low, s.mirrored = -s.high, "--max"
	case b.bottom != nil && b.top == nil && s.low < 0 && s.high > 0:
		s.high, s.mirrored = -s.low, "--min"
	}
	if s.high <= s.low {
		s.high = s.low + 1
	}
	s.both = s.low < 0 && s.high > 0
	under, over := heatSides[0], heatSides[1]
	if p.sides != nil {
		under, over = p.sides[0], p.sides[1]
	}
	switch {
	case s.both:
		s.colours = []any{under, heatLight, over}
	case s.high <= 0:
		s.colours = []any{under, heatLight}
	case p.sides == nil:
		s.colours = []any{heatPale, over}
	default:
		s.colours = []any{heatLight, over}
	}
	return s
}

// outlierEnd is how far from 0 a scale's ends lie where one number lies
// far past the rest: the 95th percentile of how far the cells' numbers
// lie from 0 (those at 0 left out, a calendar's days with none), where
// the farthest is more than outlierFactor times it. A crash month of
// -38 among months within -4 and 3 drew them all nearly as light as the
// page (t369). Where it is not so far, the scale reaches it.
func outlierEnd(cells []heatCell) (float64, bool) {
	var far []float64
	for _, c := range cells {
		if c.v != 0 {
			far = append(far, math.Abs(c.v))
		}
	}
	if len(far) == 0 {
		return 0, false
	}
	slices.Sort(far)
	end := far[int(math.Ceil(0.95*float64(len(far))))-1]
	return end, far[len(far)-1] > outlierFactor*end
}

// heatKey is the scale s's key, under the chart, and the words at its
// ends, high's first: each end written as the cells' numbers are, by
// write, with ≥ or ≤ before one that cells lie past, whose colour they
// take (8 or more).
func (p csvPlot) heatKey(s heatScale, cells []heatCell, write func(float64) string) (obj, [2]string) {
	ends := [2]string{write(s.high), write(s.low)}
	if s.most > s.high {
		ends[0] = "≥ " + ends[0]
	}
	if s.least < s.low {
		ends[1] = "≤ " + ends[1]
	}
	key := obj{{"type", "continuous"}, {"min", s.low}, {"max", s.high}, {"orient", "horizontal"}, {"left", "center"}, {"bottom", 8},
		{"itemHeight", int(160 * p.textScale())}, {"calculable", false}, {"text", []any{ends[0], ends[1]}},
		{"inRange", obj{{"color", s.colours}}}}
	if p.textScale() != 1 {
		// As large as the rest of a slide's text.
		key = append(key, kv{"textStyle", obj{{"fontSize", int(12 * p.textScale())}}})
	}
	return key, ends
}

// heatNotes say how the scale s colours cells: about which number it is
// light where it has both sides, and the cells past its ends, whose
// colour they take, each named. Under --max and --min a cell past one
// was said to be cut off at the axis's end, as a bar is, where it is
// drawn in the end's colour (t395).
func (p csvPlot) heatNotes(s heatScale, cells []heatCell, ends [2]string) []string {
	var notes []string
	if s.both {
		notes = append(notes, p.sidesNote(s))
	}
	var past []string
	far := cells[0]
	for _, c := range cells {
		if c.v > s.high || c.v < s.low {
			past = append(past, c.said())
		}
		if math.Abs(c.v) > math.Abs(far.v) {
			far = c
		}
	}
	key := strings.Join(slices.DeleteFunc([]string{ends[1], ends[0]}, func(end string) bool {
		return !strings.HasPrefix(end, "≥") && !strings.HasPrefix(end, "≤")
	}), " and ")
	n := len(past)
	switch {
	case n == 0:
		return notes
	case s.clipped:
		at, whole := formatNumber(s.high), fmt.Sprintf("--max %s", formatNumber(s.most))
		switch {
		case s.both:
			at = formatNumber(s.low) + " and " + at
			whole = fmt.Sprintf("--min %s --max %s", formatNumber(-math.Abs(far.v)), formatNumber(math.Abs(far.v)))
		case s.high <= 0:
			at, whole = formatNumber(s.low), fmt.Sprintf("--min %s", formatNumber(s.least))
		}
		cut := "its cell takes the colour of the end"
		if n > 1 {
			cut = fmt.Sprintf("the %d cells past them take the colour of their end", n)
		}
		note := fmt.Sprintf("%s lies more than %d times as far from 0 as 95%% of the numbers, so the scale ends where they do, at %s, and %s, the key saying %s (%s draws every number on the scale)",
			far.said(), outlierFactor, at, cut, key, whole)
		if n > 1 {
			note += ": " + shortList(past)
		}
		return append(notes, doubt(note))
	}
	return append(notes, doubt(fmt.Sprintf("%s past the scale's ends, and %s the colour of the end, the key saying %s: %s",
		plural(n, "a number lies", fmt.Sprintf("%d numbers lie", n)), plural(n, "its cell takes", "their cells take"), key, shortList(past))))
}

// sidesNote says the scale s runs from one colour under 0 to another
// over it, and where it is as light as the page: at 0, where one of
// --max and --min given set both ends, so (t394); else, where both
// given are not as far either side of 0, at their middle, which draws
// the numbers between it and 0 as the other side's.
func (p csvPlot) sidesNote(s heatScale) string {
	under, over := "red", "blue"
	if p.sides != nil {
		under, over = p.sides[0], p.sides[1]
	}
	lead := "the numbers lie both sides of 0"
	if s.least >= 0 || s.most <= 0 {
		lead = "the scale's ends lie both sides of 0"
	}
	if m := roundTo(s.middle(), 6); m != 0 {
		between, as := fmt.Sprintf("0 and %s is drawn %s, as one under 0 is", formatNumber(m), under), formatNumber(max(-s.low, s.high))
		if m < 0 {
			between = fmt.Sprintf("%s and 0 is drawn %s, as one over 0 is", formatNumber(m), over)
		}
		return doubt(fmt.Sprintf("%s, and --min %s and --max %s are not as far either side of it, so the scale is as light as the page at %s, their middle: a number between %s (--min -%s --max %[6]s keeps it light at 0)",
			lead, formatNumber(s.low), formatNumber(s.high), formatNumber(m), between, as))
	}
	note := fmt.Sprintf("%s, so the scale is %s under 0 and %s over it, and as light as the page at 0", lead, under, over)
	switch s.mirrored {
	case "--max":
		note += fmt.Sprintf(": --max %s sets its top, and its bottom as far under 0, %s", formatNumber(s.high), formatNumber(s.low))
	case "--min":
		note += fmt.Sprintf(": --min %s sets its bottom, and its top as far over 0, %s", formatNumber(s.low), formatNumber(s.high))
	}
	return note
}

// wholeRun is t with a row of empty cells for each whole number missing
// between its least x and its most, where each x is a whole number and
// they rise: a heatmap's axis of hours ran 6, 9, 10, 14, 23, the hours
// no row has closed up, and a gap in the day read as none (t309). Its
// rows are only drawn, so they carry no line of the file; each cell is
// fill, "0" for a count, else a gap. Numbers 100 or more apart are left
// as they are: no run, but names written in digits.
//
// countSaid is ask.counted of p's rows, out of rows in the file, as the
// summary says it: of a heatmap whose run along x is filled in
// (wholeRun), the places drawn and how many of them no row is at. Eighteen
// hours counted of a heatmap of 24 sent its reader looking for six
// missing (t428).
func (p csvPlot) countSaid(ask csvAsk, rows int) string {
	n := len(p.t.rows)
	if p.kind != "heatmap" {
		return ask.counted(n, rows)
	}
	drawn := len(p.t.wholeRun(p.xi, "").rows)
	said := ask.counted(drawn, rows)
	if none := drawn - n; none > 0 {
		said += fmt.Sprintf(", %d of them at no row", none)
	}
	return said
}

// A column of a day's hours, headed so, runs the whole day, 0 to 23:
// one with no row before 06 began there, and the night read as no part
// of it (t358); and one of a year's months, 1 to 12 (t471). A number filled in is written as the file writes its
// own, 08 among 07 and 09, where it was 8.
func (t *csvTable) wholeRun(xi int, fill string) *csvTable {
	var at []int
	for _, row := range t.rows {
		n, err := strconv.Atoi(strings.TrimSpace(row[xi]))
		if err != nil || len(at) > 0 && n <= at[len(at)-1] {
			return t
		}
		at = append(at, n)
	}
	if len(at) == 0 {
		return t
	}
	low, high := at[0], at[len(at)-1]
	low, high = t.wholeCycle(xi, low, high)
	// How far apart as uint64 holds it: ids of 19 digits either side of 0
	// are further than an int counts, and passed for near (t557).
	apart := uint64(high) - uint64(low)
	if len(at) < 2 && high == low || apart >= 100 || int(apart)+1 == len(at) {
		return t
	}
	width := t.zeroPadded(xi)
	out := *t
	out.rows = nil
	r := 0
	for n := low; n <= high; n++ {
		if r < len(at) && at[r] == n {
			out.rows = append(out.rows, t.rows[r])
			r++
			continue
		}
		empty := make([]string, len(t.header))
		for i := range empty {
			empty[i] = fill
		}
		empty[xi] = fmt.Sprintf("%0*d", width, n)
		out.rows = append(out.rows, empty)
	}
	return &out
}

// hourWord is a header that names a day's hours: hour, Stunde, heure.
var hourWord = regexp.MustCompile(`(?i)^\s*(hours?|hr|hour of (the )?day|stunde|uhrzeit|heure|hora)\s*$`)

// monthWord is a header that names a year's months: month, Monat, mois.
var monthWord = regexp.MustCompile(`(?i)^\s*(months?|month of (the )?year|monat|mois|mes|mese)\s*$`)

// wholeCycle is the ends column xi's numbers, from low to high, run
// between: a day's 0 to 23 where it is headed as hours and they lie
// within, a year's 1 to 12 where as months (t471); else low and high.
func (t *csvTable) wholeCycle(xi, low, high int) (from, to int) {
	switch {
	case low >= 0 && high <= 23 && hourWord.MatchString(t.header[xi]):
		return 0, 23
	case low >= 1 && high <= 12 && monthWord.MatchString(t.header[xi]):
		return 1, 12
	}
	return low, high
}

// zeroPadded is the width column xi writes its numbers to with zeros in
// front, 2 for 06 and 23; 0 where it writes none so.
func (t *csvTable) zeroPadded(xi int) int {
	width := 0
	for _, row := range t.rows {
		cell := strings.TrimSpace(row[xi])
		if len(cell) > 1 && cell[0] == '0' {
			width = max(width, len(cell))
		}
	}
	return width
}

// drawnOrder is p's columns in the order they are drawn: a heatmap's up
// the side, days or months in the calendar's order, where they came in
// the order first seen (Tue, Mon, Wed); and named so on stderr, which
// named them in the file's order (t309).
func (p csvPlot) drawnOrder() []int {
	switch {
	case p.kind == "heatmap" && p.across:
		// The week's or the year's order, and --order's names of the
		// rows first (byOrdered, t438).
		ys := calendarOrdered(p.t, p.ys)
		names := make([]string, len(ys))
		for n, i := range ys {
			names[n] = p.t.header[i]
		}
		out := make([]int, 0, len(ys))
		for _, name := range inOrder(names, p.byOrder) {
			out = append(out, ys[slices.Index(names, name)])
		}
		return out
	case p.kind == "candlestick":
		return p.candleColumns()
	}
	return p.ys
}
