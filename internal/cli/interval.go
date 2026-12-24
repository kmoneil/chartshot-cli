package cli

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/kmoneil/chartshot-cli/internal/report"
)

// --low and --high (t293): each row's value with an interval read from
// two columns of the file's own, a confidence interval's ends, where an
// A/B result's took statistics in one tool and the chart's JSON by
// hand. It is drawn as --low-high draws a period's lowest and highest
// (lowhigh.go): whiskers on bars, a band about a line. Against a
// --target each value is a point, not a bar from 0, and is red only
// where all of its interval lies past the line: a forest plot, read by
// whether an interval crosses the line at no effect.

// intervalMistake is what is wrong with --low and --high as they were
// given with the rest, or "".
func (a csvAsk) intervalMistake() string {
	switch {
	case a.low == "" && a.high == "":
		return ""
	case a.low == "" || a.high == "":
		return "--low and --high name the two columns of each row's interval: give both"
	case a.low == a.high:
		return fmt.Sprintf("--low and --high both name %s: give the column of the interval's low end and the one of its high end", a.low)
	case a.lowHigh:
		return "--low-high draws the lowest and highest of the rows put into one, and --low and --high read each row's own from two columns: give one"
	case a.spread != "":
		return "--spread draws the spread of the rows put into one, and --low and --high read each row's own from two columns: give one"
	case a.every != "" || a.count || a.sum || a.mean || a.by != "":
		return "--low and --high are each row's own interval, and --every, --by, --count, --sum and --mean put rows into one or into series: leave them out, or give --mean --low-high for the lowest and highest of the rows put into one"
	case a.split || a.ratio != "" || a.rolling > 0 || a.change || a.drawdown:
		return "--low and --high draw a column of the file's with its interval, in one plot: leave out --split, --ratio, --rolling, --change and --drawdown"
	case a.kind != "" && a.kind != "line" && a.kind != "bar" && a.kind != "bar-horizontal":
		return fmt.Sprintf("--low and --high draw whiskers on bars or a band about a line, and --type %s is neither: --type bar, bar-horizontal or line", a.kind)
	}
	return ""
}

// intervalColumns takes --low's and --high's columns out of t as each
// row's interval, by x as it writes it (t.interval), and is x's place
// after; or the report of a column not there, of x or -y's named, or of
// x on two rows, whose intervals would be one. A row with no number in
// either has none.
func (t *csvTable) intervalColumns(xi int, ask csvAsk) (int, *report.Report) {
	low, high := ask.low, ask.high
	if low == "" {
		return xi, nil
	}
	ends := [2]int{}
	for k, name := range []string{low, high} {
		end := map[int]string{0: "low", 1: "high"}[k]
		c, bad := t.column("--"+end, name)
		if bad != nil {
			return xi, bad
		}
		if c == xi || slices.Contains(splitNames(ask.y), name) {
			return xi, csvUsage("--%s names %s, which is %s: name the column of each row's %s end", end, name, map[bool]string{true: "x", false: "drawn by -y"}[c == xi], end)
		}
		ends[k] = c
	}
	t.interval = map[string][2]float64{}
	t.intervalEnds = [2]string{low, high}
	first := map[string]int{}
	for r, row := range t.rows {
		x := strings.TrimSpace(row[xi])
		if line, twice := first[x]; twice {
			return xi, invalidCSV(fmt.Sprintf("%s, line %d: %s is on line %d too, and --low and --high give each row its own interval", t.shown, t.lines[r], x, line),
				"one row for each place along x")
		}
		first[x] = t.lines[r]
		lo, gapLo, okLo := t.cell(ends[0], row[ends[0]])
		hi, gapHi, okHi := t.cell(ends[1], row[ends[1]])
		if okLo && okHi && !gapLo && !gapHi {
			t.interval[x] = [2]float64{lo, hi}
		}
	}
	for _, c := range []int{max(ends[0], ends[1]), min(ends[0], ends[1])} {
		*t = *t.withoutColumn(c)
		if c < xi {
			xi--
		}
	}
	return xi, nil
}

// intervalMistake is the report of --low and --high on a chart that
// cannot draw them: of more than one column, as a pie or a scatter, or
// as a line against a target; nil for one that can.
func (p csvPlot) intervalMistake() *report.Report {
	if p.t.interval == nil {
		return nil
	}
	drawn := p.names()
	if p.target != nil && p.target.column {
		drawn = drawn[:len(drawn)-1]
	}
	switch {
	case len(drawn) != 1:
		return csvUsage("--low and --high are the interval of one column, and %d are drawn (%s): name it with -y", len(drawn), strings.Join(drawn, ", "))
	case p.kind != "line" && p.kind != "bar" && p.kind != "bar-horizontal":
		return csvUsage("--low and --high draw whiskers on bars or a band about a line, and this is drawn as a %s: --type bar, bar-horizontal or line", p.kind)
	case p.target != nil && lineKind(p.kind):
		return csvUsage("--low and --high against %s draw a point with its interval for each row: --type bar or bar-horizontal", p.target.flag())
	}
	return nil
}

// intervalNotes are the doubts of --low's and --high's intervals as
// they are drawn: rows with a number and no interval, and numbers that
// lie outside their own, or an interval whose low is over its high,
// which may be the two columns named the other way about.
func (p csvPlot) intervalNotes() []string {
	t := p.t
	if t.interval == nil {
		return nil
	}
	vi := p.ys[0]
	var none, outside []int
	for r, row := range t.rows {
		v, gap, ok := t.cell(vi, row[vi])
		if gap || !ok || t.lines[r] == 0 {
			continue
		}
		lh, has := t.interval[strings.TrimSpace(row[p.xi])]
		switch {
		case !has:
			none = append(none, t.lines[r])
		case v < lh[0] || v > lh[1]:
			outside = append(outside, t.lines[r])
		}
	}
	slices.Sort(none)
	slices.Sort(outside)
	low, high := t.intervalEnds[0], t.intervalEnds[1]
	var notes []string
	if len(none) > 0 {
		notes = append(notes, doubt(fmt.Sprintf("%s no number in %s or %s, so no interval",
			plural(len(none), "line "+lineList(none)+" has", "lines "+lineList(none)+" have"), low, high)))
	}
	if len(outside) > 0 {
		notes = append(notes, doubt(fmt.Sprintf("on %s, %s lies outside %s to %s, the interval drawn about it: --low names the low end's column, and --high the high end's",
			plural(len(outside), "line "+lineList(outside), "lines "+lineList(outside)), t.header[vi], low, high)))
	}
	return notes
}

// misses is whether row's v misses aim, the aim it misses, and the
// number that misses it: v alone; with --low and --high all of its
// interval, on one side (a forest plot's); with --low-high any of the
// rows put into its period, its lowest or its highest, as a cold room's
// day of 7.5 on average that reached 11 was over its limit of 8, and
// was said to be within it (t359).
func (p csvPlot) misses(row []string, v, aim float64) (missing bool, at, by float64) {
	g := *p.target
	if lh, ok := p.t.interval[strings.TrimSpace(row[p.xi])]; ok {
		low, atLow := g.past(lh[0], aim)
		high, atHigh := g.past(lh[1], aim)
		return low && high && atLow == atHigh, atLow, v
	}
	if missing, at := g.past(v, aim); missing {
		return true, at, v
	}
	if lh, ok := p.extremes(row); ok {
		for _, e := range lh {
			if missing, at := g.past(e, aim); missing {
				return true, at, e
			}
		}
	}
	return false, aim, v
}

// forestPoints is data, a forest plot's points as held draws them on an
// axis about low to high, each whose interval crosses the line hollow
// (t424): a row clear of it on the side away from a miss was drawn as
// each row that crosses it, and the one clear win read as noise. Those
// past it on a miss's side are red as they were; those clear of it on
// the other side solid. A number over a point so near the line that it
// would be written across it is written from the point away from it
// (awayFromLine).
func (p csvPlot) forestPoints(data []any, low, high float64) []any {
	level := p.target.level
	out := slices.Clone(data)
	for r, row := range p.t.rows {
		if r >= len(out) || out[r] == nil {
			continue
		}
		out[r] = p.awayFromLine(out[r], low, high)
		lh, ok := p.t.interval[strings.TrimSpace(row[p.xi])]
		if !ok || min(lh[0], lh[1]) > level || max(lh[0], lh[1]) < level {
			continue
		}
		item, ok := out[r].(obj)
		if !ok {
			item = obj{{"value", out[r]}}
		}
		out[r] = append(slices.Clone(item), kv{"symbol", "emptyCircle"})
	}
	return out
}

// awayFromLine is d, a point of a forest plot lying along x on an axis
// about low to high, with its number over it written from it away from
// the line where, centred over it, the line would run through it: 1.2%
// beside a line at 0 was drawn across it, and the server warned (W1202).
// The axis is as underLines reckons it, its plot as wide as the canvas
// less the names up the side; d as it is where it has no number.
func (p csvPlot) awayFromLine(d any, low, high float64) any {
	item, ok := d.(obj)
	label, _ := keyOf(item, "label").(obj)
	text, has := keyOf(label, "formatter").(string)
	v, _ := keyOf(item, "value").(float64)
	if !ok || !has || p.kind != "bar-horizontal" {
		return d
	}
	step := niceInterval((high - low) / 5)
	from, to := math.Floor(low/step)*step, math.Ceil(high/step)*step
	longest := 0.0
	for _, name := range p.xNames() {
		longest = max(longest, textWidth(name, 12*p.textScale()))
	}
	plot := float64(p.plotWidth(16, 24)) - longest - 8
	if to <= from || plot <= 0 {
		return d
	}
	near := math.Abs(v-p.target.level) / (to - from) * plot
	if near >= textWidth(text, 12*p.textScale())/2+4 {
		return d
	}
	side := map[bool]string{true: "left", false: "right"}[v >= p.target.level]
	return setKey(slices.Clone(item), "label", setKey(slices.Clone(label), "align", side))
}

// extremes is the lowest and the highest of the rows --low-high put into
// row's period, of the column drawn against a target; false without.
func (p csvPlot) extremes(row []string) ([2]float64, bool) {
	if !p.byExtremes() || len(p.ys) == 0 {
		return [2]float64{}, false
	}
	lh, ok := p.t.lowHigh[p.t.header[p.ys[0]]][strings.TrimSpace(row[p.xi])]
	return lh, ok
}

// reach is low and high widened to v, and to row's interval with --low
// and --high, or its period's lowest and highest with --low-high, so
// that the axis reaches its ends: set from the means and the limit, the
// axis ended at 10 and a day's whisker to 11 ran off its top (t359).
func (p csvPlot) reach(row []string, v, low, high float64) (float64, float64) {
	low, high = min(low, v), max(high, v)
	if lh, ok := p.t.interval[strings.TrimSpace(row[p.xi])]; ok {
		low, high = min(low, lh[0], lh[1]), max(high, lh[0], lh[1])
	}
	if lh, ok := p.extremes(row); ok {
		low, high = min(low, lh[0]), max(high, lh[1])
	}
	return low, high
}

// intervalNote says what --low and --high drew, "" without them. points
// is whether the rows are points, against a target.
func (p csvPlot) intervalNote(points bool) string {
	if p.t.interval == nil {
		return ""
	}
	low, high := p.t.intervalEnds[0], p.t.intervalEnds[1]
	switch {
	case points:
		how, what := p.target.missWords(p.t.header[p.ys[len(p.ys)-1]])
		other := map[string]string{"under": "over", "over": "under"}[how]
		return fmt.Sprintf("each row is a point with a whisker from its %s to its %s (--low, --high), not a bar from 0: red where all of it lies %s %s, solid where all of it lies %s, and hollow where it crosses the line: a forest plot",
			low, high, how, what, other)
	case lineKind(p.kind):
		return fmt.Sprintf("the band about the line runs from each row's %s to its %s (--low, --high)", low, high)
	}
	return fmt.Sprintf("the whisker on each bar runs from its row's %s to its %s (--low, --high)", low, high)
}
