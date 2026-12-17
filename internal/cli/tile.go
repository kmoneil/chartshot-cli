package cli

import (
	"encoding/json"
	"fmt"
	"math"
	"strings"

	"github.com/kmoneil/chartshot-cli/internal/exitcode"
	"github.com/kmoneil/chartshot-cli/internal/report"
)

// tileWidth and tileHeight are the size a number tile is laid out for,
// the number-tile example's, which its file carries where -w and -h give
// no other, as a sparkline's does: a row of them beside a row of
// sparklines is drawn with one render and no size typed.
const tileWidth, tileHeight = 200, 60

// tileSuffix ends the name of each file -d writes a number tile into:
// gateway-number.json, beside the sparkline -d writes as gateway.json,
// so that the two of a column can share a directory.
const tileSuffix = "-number"

// numberMistake is what is wrong with a call for number tiles, or with
// --last or --full without one (t149). A tile is one number of a whole
// column, which what titles, orders, marks or puts its rows into groups
// has nothing to act on.
func (a csvAsk) numberMistake() string {
	if a.kind != "number" {
		switch {
		case a.last && a.every == "":
			// With --every, each period's last row (pricesMistake).
			return "--last writes a number tile of each column's newest number, and --type is not number; with --every PERIOD, each period's last row (a price at each month's end)"
		case a.full:
			return "--full writes a number tile's number whole, and --type is not number"
		}
		return ""
	}
	for _, f := range []struct {
		given bool
		flag  string
	}{
		{a.title != "", "--title"}, {a.subtitle != "", "--subtitle"}, {a.split, "--split"}, {a.labels, "--labels"},
		{len(a.highlight) > 0, "--highlight"}, {a.slide, "--slide"}, {a.sort != "", "--sort"}, {len(a.order) > 0, "--order"},
		{a.over != nil, "--over"}, {a.every != "", "--every"}, {a.ratio != "", "--ratio"}, {a.count, "--count"},
		{a.ranges != "", "--ranges"}, {a.share, "--share"},
	} {
		if f.given {
			return f.flag + " is not a number tile's: it is one number of a whole column, its sum, or --mean's or --last's, and nothing else"
		}
	}
	if a.last && (a.mean || a.sum) {
		return "--last writes each column's newest number, and --mean and --sum are of all its rows: give one"
	}
	return ""
}

// arranging is the ask the rows are arranged by for a chart of kind: a
// number tile's number is of all its column's rows (tileNumber), which
// are put in date order and not into one row a name.
func (a csvAsk) arranging(kind string) csvAsk {
	if kind == "number" {
		a.mean, a.sum = false, false
	}
	return a
}

// eachAlone is the report of p's columns each drawn alone, as a
// sparkline or a number tile, which -d writes a file each.
func (p csvPlot) eachAlone(ask csvAsk, counted string, read []string, leftOut []report.Warning) report.Report {
	if p.kind == "number" {
		return p.numberTiles(ask, counted, read, leftOut)
	}
	return p.sparklines(ask, counted, read, leftOut)
}

// tileNumber is column i's one number, as ask says: its sum, its mean
// (--mean), or its newest (--last), the last there is in the rows'
// order, which is date order where x holds dates; with the place along
// x it is at, for --last's. n is how many numbers it is of, 0 where the
// column holds none.
func (p csvPlot) tileNumber(i int, ask csvAsk) (v float64, at string, n int) {
	t := p.t
	var sum float64
	for _, row := range t.rows {
		c, gap, _ := t.cell(i, row[i])
		if gap {
			continue
		}
		sum, n = sum+c, n+1
		if ask.last {
			v, at = c, strings.TrimSpace(row[p.xi])
		}
	}
	switch {
	case n == 0 || ask.last:
		return v, at, n
	case ask.mean:
		return sum / float64(n), "", n
	}
	return roundTo(sum, t.places([]int{i})[0]), "", n
}

// tileSaid is what column i's tile says, in full, for its alternative
// text (described): gateway: 13,232,585, the sum of its 288 rows, where
// the tile writes 13.2M (t206); each multiplied by 5, under --scale.
func (p csvPlot) tileSaid(name string, i int, v float64, at string, n int, ask csvAsk) string {
	whole := ask
	whole.full = true
	text, _ := p.tileText(i, v, whole, shortFrom)
	rows := fmt.Sprintf("%d %s", n, plural(n, "row", "rows"))
	how := "the sum of its " + rows
	each := ", each"
	switch {
	case ask.last:
		how, each = "the newest, at "+at, ","
	case ask.mean:
		how = "the mean of its " + rows
	}
	// --scale's factor is said: the sum of 288 rows was five times the
	// sum the file's cells add up to (t278).
	if i < len(p.t.numbers) && p.t.numbers[i].scale != 0 {
		how += each + " multiplied by " + formatNumber(p.t.numbers[i].scale)
	}
	return name + ": " + text + ", " + how
}

// described is the option's aria entry that carries text, what an image
// of it shows, which render's alternative text is (altText) and the
// engine draws nothing of.
func described(text string) kv {
	return kv{"aria", obj{{"enabled", true}, {"label", obj{{"description", text}}}}}
}

// tileText is column i's number v as its tile writes it: as a label
// writes it, grouped by threes in the file's own marks and with the
// file's unit (2,646,517 ms); short past a million (2.6M ms), as the
// example writes 1.2M, unless full; from shortFrom on. An average keeps
// a place more than its cells had, and enough for two figures where it
// is under one, as an average's label does. short is whether it was
// written short.
func (p csvPlot) tileText(i int, v float64, ask csvAsk, from float64) (text string, short bool) {
	t := p.t
	unit, _ := t.axisUnit(i)
	places := t.places([]int{i})[0]
	if ask.mean {
		places = max(places+1, 1-magnitude(v))
	}
	digits := grouped3(v, places, t.mark(i))
	if s, ok := shortNumber(v, t.mark(i), from); ok && !ask.full {
		digits, short = s, true
	}
	if unit == "" {
		return digits, short
	}
	return strings.Replace(unit, "{value}", digits, 1), short
}

// The numbers a tile writes short: past a million; and in a set of
// tiles (-d) with one past a million, past a hundred thousand too, so
// that 886,165 beside 13,232,585 is 886K beside 13.2M, one style for
// the set (t180). A smaller number stays whole: 4,512 ms is not 4.5K.
const (
	shortFrom    = 1e6
	shortFromSet = 1e5
)

// shortNumber is v short, from from on: 2.6M, 26.5M, 886K, 1.2B, to
// three figures, a decimal under a hundred and kept where it is 0
// (3.0M, where 3M dropped 36,300), written with the file's decimal mark
// (2,6M); false under from, which is written whole.
func shortNumber(v float64, mark rune, from float64) (string, bool) {
	if math.Abs(v) < from {
		return "", false
	}
	units := []struct {
		at     float64
		suffix string
	}{{1e3, "K"}, {1e6, "M"}, {1e9, "B"}, {1e12, "T"}}
	u := 0
	for k, unit := range units {
		if math.Abs(v) >= unit.at {
			u = k
		}
	}
	x := v / units[u].at
	if math.Round(math.Abs(x)) >= 1000 && u+1 < len(units) {
		// 999.96M rounds to a thousand: 1.0B.
		u++
		x = v / units[u].at
	}
	places := 1
	if math.Abs(roundTo(x, 1)) >= 100 {
		places = 0
	}
	return grouped(x, places, mark, true) + units[u].suffix, true
}

// tileOption is the number tile of text at width by height: the number
// alone, centred, as the number-tile example draws it, three quarters of
// the height above the foot kept clear for the mark drawn there without
// an account, as a sparkline's beside it is (markFoot): 32 high at 200
// by 60. A number too long for the width is drawn smaller, to fit it.
func tileOption(text string, width, height int) obj {
	room := max(height-markFoot(width, height), 12)
	size := min(room*3/4, tileFit(text, width))
	top := room*3/20 + (room*3/4-size)/2
	return obj{{"title", obj{{"text", text}, {"left", "center"}, {"top", top}, {"textStyle", obj{{"fontSize", size}}}}}}
}

// tileFit is the largest font size at which text fits across width,
// with 8 pixels at each side: a digit is about 0.56 of the size wide,
// a mark between threes or a space 0.28, and a letter 0.66.
func tileFit(text string, width int) int {
	var ems float64
	for _, r := range text {
		switch {
		case r >= '0' && r <= '9':
			ems += 0.56
		case r == ',' || r == '.' || r == ' ' || r == '\'':
			ems += 0.28
		default:
			ems += 0.66
		}
	}
	if ems == 0 {
		return 30
	}
	return max(int(float64(width-16)/ems), 10)
}

// numberTiles is the report of p's columns each as a number tile: the
// one column's option, or with -d a file a column, each named as its
// column with tileSuffix, for the command to write. read is the notes
// on how the file was read, counted its rows as the summary says them,
// and leftOut the columns left out.
func (p csvPlot) numberTiles(ask csvAsk, counted string, read []string, leftOut []report.Warning) report.Report {
	names := p.names()
	written := p.asWrittenNames(names)
	if len(names) > 1 && ask.dir == "" {
		return *csvUsage("a number tile is of one column, and %d are to be drawn (%s): -d DIR writes one for each into DIR, or give -y one of them",
			len(names), strings.Join(written, ", "))
	}
	set := ask.carried(0)
	rest := set.fields()
	texts := make([]string, len(p.ys))
	var files []report.File
	var said, shortened []string
	values, ats, counts := make([]float64, len(p.ys)), make([]string, len(p.ys)), make([]int, len(p.ys))
	from, inSet := float64(shortFrom), false
	for c, i := range p.ys {
		v, at, n := p.tileNumber(i, ask)
		if n == 0 {
			return *csvUsage("%s holds no numbers, and a number tile is of a column's: -y names the columns of numbers", written[c])
		}
		values[c], ats[c], counts[c] = v, at, n
		if len(p.ys) > 1 && math.Abs(v) >= shortFrom {
			from = shortFromSet
		}
	}
	for c, stem := range fileNames(written) {
		i, v, at := p.ys[c], values[c], ats[c]
		text, short := p.tileText(i, v, ask, from)
		inSet = inSet || short && math.Abs(v) < shortFrom
		aria := described(p.tileSaid(names[c], i, v, at, counts[c], ask))
		texts[c] = format(append(tileOption(text, *set.width.v, *set.height.v), aria))
		files = append(files, report.File{Name: stem + tileSuffix + ".json", Text: bodyText(texts[c], rest)})
		one := written[c] + " " + text
		if at != "" {
			one += " at " + at
		}
		said = append(said, one)
		if short {
			whole := ask
			whole.full = true
			full, _ := p.tileText(i, v, whole, from)
			shortened = append(shortened, text+" of "+full)
		}
	}
	how := "the sum of each column's"
	switch {
	case ask.last:
		how = "the newest number of each column's"
	case ask.mean:
		how = "the mean of each column's"
	}
	if len(names) == 1 {
		how = strings.Replace(how, "each column's", "its", 1)
	}
	notes := []string{fmt.Sprintf("number of %s, %s %s: %s", strings.Join(written, ", "), how, counted, strings.Join(said, ", "))}
	notes = append(notes, read...)
	if len(shortened) > 0 {
		beside := ""
		if inSet {
			beside = ", and past a hundred thousand beside them, one style for the set"
		}
		notes = append(notes, fmt.Sprintf("written short past a million%s, %s: --full writes %s whole",
			beside, strings.Join(shortened, ", "), map[bool]string{true: "it", false: "them"}[len(shortened) == 1]))
	}
	notes = append(notes, fmt.Sprintf("laid out for %d by %d, which the file carries, so render draws it so with no -w or -h; "+
		"the %d pixels at its foot are kept clear, for the mark drawn there without an account", *set.width.v, *set.height.v, markFoot(*set.width.v, *set.height.v)))
	notes, aside := csvAside(notes, 1)
	rep := report.Report{Option: json.RawMessage(texts[0]), Text: texts[0], Aside: aside, Warnings: leftOut, Notes: notes}
	if len(leftOut) > 0 {
		rep.Exit = exitcode.Warnings
	}
	rep = inBody(rep, rest)
	if ask.dir != "" {
		rep.Option, rep.Text, rep.Files = nil, "", files
	}
	return rep
}
