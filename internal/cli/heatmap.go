package cli

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/kmoneil/chartshot-cli/internal/report"
)

// A heatmap's colours: one from light to the palette's first where its
// numbers lie one side of 0, and from red through light to blue where
// they lie both, centred on 0 (gains and losses).
var (
	heatScale     = []any{"#eef4fc", "#075fc9"}
	heatDiverging = []any{"#d8312e", "#f5f5f5", "#075fc9"}
)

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
// colour. Three runs of fourteen wrote one by hand: a cohort's weeks, a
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
	var values []float64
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
			item := obj{{"value", at}}
			if p.labels {
				item = append(item, kv{"label", obj{{"formatter", labelText(v, places, mark, unit)}}})
			}
			data, values = append(data, item), append(values, v)
		}
	}
	if len(values) == 0 {
		return nil, nil, invalidCSV(t.shown+" has no numbers in its cells to colour", "-y names the columns of numbers")
	}
	low, high, colours := p.heatBounds(slices.Min(values), slices.Max(values))
	o := p.frame(nil, p.title, 24)
	o = setKey(o, "grid", setKey(keyOf(o, "grid").(obj), "bottom", int(56*p.textScale())))
	plain := obj{{"axisTick", obj{{"show", false}}}, {"axisLine", obj{{"show", false}}}}
	x := append(obj{{"type", "category"}, {"data", compact(anys(xs))}}, plain...)
	if !p.across {
		// The file's header, along the top as it reads.
		x = append(x, kv{"position", "top"})
	}
	// The first row at the top, as the file reads.
	y := append(obj{{"type", "category"}, {"data", compact(anys(ys))}, {"inverse", true}}, plain...)
	key := obj{{"type", "continuous"}, {"min", low}, {"max", high}, {"orient", "horizontal"}, {"left", "center"}, {"bottom", 8},
		{"itemHeight", int(160 * p.textScale())}, {"calculable", false}, {"text", []any{labelText(high, places, mark, unit), labelText(low, places, mark, unit)}},
		{"inRange", obj{{"color", colours}}}}
	if p.textScale() != 1 {
		// As large as the rest of a slide's text.
		key = append(key, kv{"textStyle", obj{{"fontSize", int(12 * p.textScale())}}})
	}
	series := obj{{"type", "heatmap"}, {"itemStyle", obj{{"borderColor", "#fff"}, {"borderWidth", 2}}}}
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
	var notes []string
	if colours[0] == heatDiverging[0] {
		notes = append(notes, "the numbers lie both sides of 0, so the scale is red under 0 and blue over it, and as light as the page at 0")
	}
	return o, notes, nil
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
	for _, names := range [][]string{
		{"monday", "tuesday", "wednesday", "thursday", "friday", "saturday", "sunday"},
		{"january", "february", "march", "april", "may", "june", "july", "august", "september", "october", "november", "december"},
	} {
		at := make(map[int]int, len(ys))
		for _, i := range ys {
			n := slices.IndexFunc(names, func(full string) bool { return calendarName(t.header[i], full) })
			if n < 0 {
				break
			}
			at[i] = n
		}
		if len(at) == len(ys) {
			return slices.SortedStableFunc(slices.Values(ys), func(a, b int) int { return at[a] - at[b] })
		}
	}
	return ys
}

// calendarName is whether name is full, a day's or a month's name, or
// its first three letters (Wed, Sep), in any case.
func calendarName(name, full string) bool {
	name = strings.ToLower(strings.TrimSpace(name))
	return name == full || len(name) == 3 && strings.HasPrefix(full, name)
}

// heatBounds is the ends of a heatmap's scale of numbers from least to
// most, and its colours: from 0, or the least where it is under 0, to
// the most; about 0, as far either way, where they lie both sides;
// --max's and --min's where given.
func (p csvPlot) heatBounds(least, most float64) (low, high float64, colours []any) {
	low, high, colours = min(0, least), most, heatScale
	if p.shares {
		high = 100
	}
	if least < 0 && most > 0 {
		far := max(-least, most)
		low, high, colours = -far, far, heatDiverging
	}
	if b := p.bounds; b.top != nil {
		high = *b.top
	}
	if b := p.bounds; b.bottom != nil {
		low = *b.bottom
	}
	if high <= low {
		high = low + 1
	}
	return low, high, colours
}

// wholeRun is t with a row of empty cells for each whole number missing
// between its least x and its most, where each x is a whole number and
// they rise: a heatmap's axis of hours ran 6, 9, 10, 14, 23, the hours
// no row has closed up, and a gap in the day read as none (t309). Its
// rows are only drawn, so they carry no line of the file; each cell is
// fill, "0" for a count, else a gap. Numbers 100 or more apart are left
// as they are: no run, but names written in digits.
//
// A column of a day's hours, headed so, runs the whole day, 0 to 23:
// one with no row before 06 began there, and the night read as no part
// of it (t358). A number filled in is written as the file writes its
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
	if t.dayHours(xi, low, high) {
		low, high = 0, 23
	}
	if len(at) < 2 && high == low || high-low+1 == len(at) || high-low >= 100 {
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

// dayHours is whether column xi is a day's hours: headed so, its numbers
// from low to high all within 0 to 23.
func (t *csvTable) dayHours(xi, low, high int) bool {
	return low >= 0 && high <= 23 && hourWord.MatchString(t.header[xi])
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
		return calendarOrdered(p.t, p.ys)
	case p.kind == "candlestick":
		return p.candleColumns()
	}
	return p.ys
}
