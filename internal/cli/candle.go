package cli

import (
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/kmoneil/chartshot-cli/internal/report"
)

// --type candlestick (t282): a broker's export of prices, a row a day
// with its open, high, low and close and most often its volume, drawn
// as candles, the volume as bars in a panel under them, and --rolling's
// means of the close as lines over them. By hand it takes two grids and
// a colour for each bar, most of the work of the chart.

// candleWords are the headers each of a candle's columns is found by, in
// any case, the first that is there: open, high, low and close, then the
// volume. A broker's Adj Close is not the close: -y names it so.
var candleWords = [5][]string{{"open"}, {"high"}, {"low"}, {"close", "close/last", "last", "price"}, {"volume", "vol", "vol."}}

// candleMistake is what is wrong with the rest for --type candlestick,
// or "".
func (a csvAsk) candleMistake() string {
	if a.kind != "candlestick" {
		return ""
	}
	for _, f := range []struct {
		given bool
		flag  string
	}{
		{a.split, "--split"}, {a.by != "", "--by"}, {a.every != "", "--every"}, {a.count || a.sum || a.mean, "--count, --sum and --mean"},
		{a.target != "" || a.limit != "", "--target and --limit"}, {len(a.highlight) > 0, "--highlight"}, {a.sort != "", "--sort"},
		{a.top > 0, "--top"}, {a.ratio != "", "--ratio"}, {a.low != "" || a.high != "", "--low and --high"}, {a.lowHigh, "--low-high"},
		{a.log != "", "--log"}, {a.labels, "--labels"},
	} {
		if f.given {
			return "a candlestick chart draws each row's open, high, low and close as a candle, in date order, the volume under them: leave out " + f.flag
		}
	}
	return ""
}

// candleColumns is p's columns as candles read them: open, high, low and
// close, then the volume where there is one. They are -y's, in the order
// it names them, where it was given, else the columns headed so
// (candleWords); p.ys as they are where the four are not found, which
// candleOption refuses.
func (p csvPlot) candleColumns() []int {
	if p.yGiven {
		var named []int
		for _, name := range p.yOrder {
			named = append(named, p.headed(name))
		}
		if slices.Contains(named, -1) {
			return p.ys
		}
		return named
	}
	var found []int
	for k, words := range candleWords {
		at := slices.IndexFunc(words, func(w string) bool { return p.headed(w) >= 0 })
		switch {
		case at >= 0:
			found = append(found, p.headed(words[at]))
		case k < 4:
			return p.ys
		}
	}
	return found
}

// headed is the column of p.ys headed word, in any case, or -1: as the
// file heads it, or as --name renamed it. Renamed, --name close=ACME,
// the close was not found, and the chart refused (t352).
func (p csvPlot) headed(word string) int {
	for _, i := range p.ys {
		if p.isHeaded(i, word) {
			return i
		}
	}
	return -1
}

// isHeaded is whether column i is headed word, in any case, as the file
// heads it or as it is drawn.
func (p csvPlot) isHeaded(i int, word string) bool {
	return strings.EqualFold(strings.TrimSpace(p.t.fileHeader(i)), word) || strings.EqualFold(strings.TrimSpace(p.t.header[i]), word)
}

// candlesFound is whether p.ys are a candle's columns, found by their
// headers or named by -y: four or five, the first four open, high, low
// and close.
func (p csvPlot) candlesFound() bool {
	if len(p.ys) != 4 && len(p.ys) != 5 {
		return false
	}
	if p.yGiven {
		return true
	}
	for k, i := range p.ys[:4] {
		if !slices.ContainsFunc(candleWords[k], func(w string) bool { return p.isHeaded(i, w) }) {
			return false
		}
	}
	return true
}

// candleOption is the chart of p's rows as candles: each row's open,
// close, low and high (the order the server reads), up green and down
// red; its volume as bars in a panel under them, coloured as its candle;
// and --rolling's means of the close over them. Its notes say what was
// left out, and the rows whose low and high do not hold their open and
// close, which -y in another order makes.
func (p csvPlot) candleOption() (obj, []string, *report.Report) {
	t := p.t
	if !p.candlesFound() {
		return nil, nil, p.candleMiss()
	}
	// The rows before --since count: the means take them in (t377).
	rows := len(t.rows)
	if t.led != nil {
		rows += t.led.n
	}
	for _, n := range p.averages {
		if n > rows {
			return nil, nil, csvUsage("--rolling %d is a mean of %d rows, and %s has %d", n, n, t.shown, rows)
		}
	}
	candles, wrong, ups := p.candles()
	slices.Sort(wrong)
	var notes []string
	if len(wrong) > 0 {
		notes = append(notes, doubt(fmt.Sprintf("on %s, the low and the high do not hold the open and the close: -y names a candle's columns in the order open, high, low, close",
			plural(len(wrong), "line "+lineList(wrong), "lines "+lineList(wrong)))))
	}
	notes = append(notes, p.candlesLeftOut()...)
	closing := p.ys[3]
	names := []string{t.header[closing]}
	series := []any{obj{
		{"name", t.header[closing]}, {"type", "candlestick"},
		{"itemStyle", obj{{"color", upColour}, {"color0", downColour}, {"borderColor", upColour}, {"borderColor0", downColour}}},
		{"data", candles},
	}}
	for _, line := range p.candleMeans() {
		names = append(names, keyOf(line, "name").(string))
		series = append(series, line)
	}
	title := p.title
	if title == "" && t.shown != "stdin" && t.shown != "-" {
		// A broker's export is named for its ticker: AAPL.csv.
		title = strings.TrimSuffix(filepath.Base(t.shown), filepath.Ext(t.shown))
	}
	o := p.frame(names, title, 24)
	if legend, ok := keyOf(o, "legend").(obj); ok {
		// The candles and their means: the volume's panel is named in it.
		o = setKey(o, "legend", setKey(legend, "data", anys(names)))
	}
	unit, _ := t.axisUnit(closing)
	price := t.withUnit(obj{{"type", "value"}, {"scale", true}}, unit)
	dates := obj{{"type", "category"}, {"data", compact(anys(p.xNames()))}}
	if len(p.ys) == 4 {
		return append(o, kv{"xAxis", dates}, kv{"yAxis", price}, kv{"series", series}), notes, nil
	}
	return p.withVolume(o, dates, price, series, ups), notes, nil
}

// candles is each row's candle, [open, close, low, high], dashes for a
// row short of one of them; the lines whose low and high do not hold
// the open and the close; and whether each row closed at or over its
// open, for its volume's colour.
func (p csvPlot) candles() (candles compact, wrong []int, ups []bool) {
	t := p.t
	order := []int{p.ys[0], p.ys[3], p.ys[2], p.ys[1]}
	for r, row := range t.rows {
		var v [4]float64
		whole := true
		for k, i := range order {
			n, gap, ok := t.cell(i, row[i])
			whole = whole && ok && !gap
			v[k] = n
		}
		ups = append(ups, v[1] >= v[0])
		if !whole {
			// The server reads a candle of dashes as none; null it refuses.
			candles = append(candles, []any{"-", "-", "-", "-"})
			continue
		}
		if v[2] > min(v[0], v[1]) || v[3] < max(v[0], v[1]) {
			wrong = append(wrong, t.lines[r])
		}
		candles = append(candles, []any{v[0], v[1], v[2], v[3]})
	}
	return candles, wrong, ups
}

// candleMiss is the report of a table whose candles were not found:
// -y's columns not four or five, or no columns headed open, high, low
// and close.
func (p csvPlot) candleMiss() *report.Report {
	names := p.names()
	if p.yGiven {
		return csvUsage("a candle is a row's open, high, low and close, and -y names %d %s (%s): name those four in that order, then the volume if there is one",
			len(names), plural(len(names), "column", "columns"), strings.Join(names, ", "))
	}
	rep := csvUsage("a candle is a row's open, high, low and close, and %s has no columns headed so: -y names them in that order, then the volume if there is one", p.t.shown)
	rep.Error.Hint = "its columns of numbers are " + strings.Join(names, ", ")
	return rep
}

// candlesLeftOut is a note of the file's columns of numbers that no
// candle draws, an Adj Close: -y draws it as the close. nil for none.
func (p csvPlot) candlesLeftOut() []string {
	if p.yGiven {
		return nil
	}
	all, _, _ := p.t.numberColumns(p.xi)
	var out []string
	for _, i := range all {
		if !slices.Contains(p.ys, i) {
			out = append(out, p.t.header[i])
		}
	}
	if len(out) == 0 {
		return nil
	}
	// -y takes the file's headers, not --name's.
	var asked []string
	for k, i := range p.ys {
		if k == 3 {
			i = slices.Index(p.t.header, out[0])
		}
		asked = append(asked, p.t.fileHeader(i))
	}
	return []string{fmt.Sprintf("%s %s not drawn: -y %q draws %s as the close", listed(out), plural(len(out), "is", "are"), strings.Join(asked, ","), out[0])}
}

// candleMeans is --rolling's lines over the candles: the close's mean
// over each N rows, named as --rolling names a mean, a 20-day mean, its
// first N-1 rows with none.
func (p csvPlot) candleMeans() []obj {
	t, closing := p.t, p.ys[3]
	places := t.places([]int{closing})[0]
	unit := p.candleUnit()
	// Taken in the rows before --since too, which are not drawn (t377).
	full, k := t, 0
	if t.led != nil {
		full, k = t.led.t, t.led.n
	}
	var lines []obj
	for _, n := range p.averages {
		data := make(compact, len(t.rows))
		for r := range t.rows {
			if s := full.windowMean(closing, r+k, n, places); s != "" {
				data[r], _ = strconv.ParseFloat(strings.TrimSuffix(s, "%"), 64)
			}
		}
		lines = append(lines, obj{
			{"name", fmt.Sprintf("%s (%d-%s mean)", t.header[closing], n, unit)}, {"type", "line"},
			{"showSymbol", false}, {"lineStyle", obj{{"width", 1.5}}}, {"data", data},
		})
	}
	return lines
}

// candleUnit is what a row is, as a mean of N of them is named: a day
// where the rows are days a market is open, one to four days apart (a
// weekend, a holiday); else as --rolling names it (rollingUnit).
func (p csvPlot) candleUnit() string {
	unit := p.t.rollingUnit(p.xi, p.xKind)
	if unit != "point" || p.xKind != "dates" {
		return unit
	}
	stamps := p.t.stamps(p.xi)
	for k := 1; k < len(stamps); k++ {
		if step := stamps[k].Sub(stamps[k-1]); step < 24*time.Hour || step > 4*24*time.Hour {
			return unit
		}
	}
	return "day"
}

// volumeShare is how much of the plot's height the volume's panel takes.
const volumeShare = 0.22

// withVolume is o, the candles' frame, with the candles over a panel of
// the volume's bars, the two on one x axis whose labels the panel alone
// shows, the left edge fixed for both so that each bar is under its
// candle (each grid's own labels' width would set them apart). A bar is
// coloured as its candle, up or down, by a third number in its data.
func (p csvPlot) withVolume(o, dates, price obj, series []any, ups []bool) obj {
	t, volume := p.t, p.ys[4]
	grid := keyOf(o, "grid").(obj)
	top := keyOf(grid, "top").(int)
	plot := p.canvasHeight() - top - 44
	panel := int(float64(plot) * volumeShare)
	divisor, said := volumeScale(t, volume)
	left := 7*max(t.labelChars([]int{p.ys[3]})+t.unitChars([]int{p.ys[3]}), 4) + 24
	bars := make(compact, len(t.rows))
	for r, row := range t.rows {
		if v, gap, ok := t.cell(volume, row[volume]); ok && !gap {
			bars[r] = []any{r, roundTo(v/divisor, 3), map[bool]int{true: 1, false: -1}[ups[r]]}
		}
	}
	grids := []any{
		obj{{"left", left}, {"right", 24}, {"top", top}, {"bottom", 44 + panel + 24}},
		obj{{"left", left}, {"right", 24}, {"height", panel}, {"bottom", 44}},
	}
	o = setKey(o, "grid", grids)
	o = append(o,
		// Over the volume's panel, from the bottom as the panel is: from
		// the top, render -h 450 left it in the candles' (t352).
		kv{"graphic", []any{obj{{"type", "text"}, {"right", 24}, {"bottom", 44 + panel + 5},
			{"style", obj{{"text", said}, {"fontSize", 11}, {"fill", "#6b7480"}}}}}},
		kv{"xAxis", []any{append(slices.Clone(dates), kv{"axisLabel", obj{{"show", false}}}, kv{"axisTick", obj{{"show", false}}}),
			append(slices.Clone(dates), kv{"gridIndex", 1})}},
		kv{"yAxis", []any{price, obj{{"type", "value"}, {"gridIndex", 1}, {"splitNumber", 2}}}},
		kv{"visualMap", obj{{"type", "piecewise"}, {"show", false}, {"seriesIndex", len(series)}, {"dimension", 2},
			{"pieces", []any{obj{{"value", 1}, {"color", "rgba(24, 151, 114, 0.55)"}}, obj{{"value", -1}, {"color", "rgba(216, 49, 46, 0.55)"}}}}}},
		kv{"series", append(series, obj{{"name", t.header[volume]}, {"type", "bar"}, {"xAxisIndex", 1}, {"yAxisIndex", 1}, {"data", bars}})},
	)
	return o
}

// volumeScale is what the volume's numbers are divided by on its axis,
// and the panel's name that says so: Volume, millions.
func volumeScale(t *csvTable, i int) (float64, string) {
	most := 0.0
	for _, row := range t.rows {
		if v, gap, ok := t.cell(i, row[i]); ok && !gap {
			most = max(most, v)
		}
	}
	name := t.header[i]
	switch {
	case most >= 1e9:
		return 1e9, name + ", billions"
	case most >= 1e6:
		return 1e6, name + ", millions"
	case most >= 1e4:
		return 1e3, name + ", thousands"
	}
	return 1, name
}

// candleSaid is the alt text's sentence of candles, kind theirs: of
// the close by x, how many, its first and last, and the lowest low and
// highest high.
func (p csvPlot) candleSaid(kind string) string {
	if !p.candlesFound() {
		return ""
	}
	candles, _, _ := p.candles()
	var first, last []any
	low, high := 0.0, 0.0
	for _, c := range candles {
		v, ok := c.([]any)
		if _, number := v[0].(float64); !ok || !number {
			continue
		}
		if first == nil {
			first, low, high = v, v[2].(float64), v[3].(float64)
		}
		last, low, high = v, min(low, v[2].(float64)), max(high, v[3].(float64))
	}
	c := p.ys[3]
	if first == nil {
		return ""
	}
	return fmt.Sprintf("%s of %s by %s, %d candles: closing at %s first and %s last, between %s and %s.", kind, p.t.header[c], p.t.header[p.xi], len(candles),
		p.numberSaid(c, first[1].(float64)), p.numberSaid(c, last[1].(float64)), p.numberSaid(c, low), p.numberSaid(c, high))
}
