package cli

import (
	"cmp"
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/kmoneil/chartshot-cli/internal/report"
)

// --mark-from COLUMN (t294): a column of comments carried onto the
// chart, each cell with words in it a mark at its row, the words by it,
// as --mark writes one by hand. An export's comment column (why a month
// dipped, a price change) was said on stderr as words the chart did not
// show, and copied into --mark one by one.

// commentMarks is t less the column of comments --mark-from names, x's
// place in it, and a mark at each row whose cell there has words, at the
// row's place along x as the file writes it. Those at one place are one
// mark once they are placed (placedMarks). Without
// --mark-from, t is as it was, and there are none.
func (t *csvTable) commentMarks(xi int, ask csvAsk) (*csvTable, int, []mark, *report.Report) {
	if ask.markFrom == "" {
		return t, xi, nil, nil
	}
	ci, bad := t.column("--mark-from", ask.markFrom)
	switch {
	case bad != nil:
		return nil, 0, nil, bad
	case ci == xi:
		return nil, 0, nil, csvUsage("--mark-from names %s, which is the x column: name the column of comments", t.header[ci])
	case slices.Contains(trimmed(splitList(ask.y)), t.header[ci]):
		return nil, 0, nil, csvUsage("-y draws %s, and --mark-from writes its cells as marks: give it to one", t.header[ci])
	case ask.every != "":
		return nil, 0, nil, csvUsage("--mark-from writes each comment at its row, and --every puts the rows into periods: leave out --every, or write a period's comment with --mark")
	case ask.grouped():
		return nil, 0, nil, csvUsage("--mark-from writes each comment at its row, and the rows are %s into a row a name: leave out --mark-from, or write a name's comment with --mark", ask.groupedHow())
	}
	rest, restX := t.withoutColumn(ci), xi
	if ci < xi {
		restX--
	}
	// A long table's row is of a name, and a comment on it of that name:
	// in a panel for each, drawn on its own (t348). Which column holds
	// the names is asked as the long table will ask it; what is wrong
	// with --by is said there.
	bi, _, _ := rest.byColumn(restX, ask)
	var out []mark
	for r, row := range t.rows {
		if ci >= len(row) || xi >= len(row) {
			continue
		}
		words, where := strings.TrimSpace(row[ci]), strings.TrimSpace(row[xi])
		if words == "" || where == "" {
			continue
		}
		where = isoMark(where, t.slashOrder)
		name := ""
		if bi >= 0 && bi < len(rest.rows[r]) {
			name = strings.TrimSpace(rest.rows[r][bi])
		}
		out = append(out, mark{at: where, label: words, line: t.lines[r], name: name})
	}
	return rest, restX, out, nil
}

// joinedWords is the words of a mark with more joined on, once each.
func joinedWords(label, more string) string {
	for _, words := range strings.Split(more, "; ") {
		if !slices.Contains(strings.Split(label, "; "), words) {
			label += "; " + words
		}
	}
	return label
}

// unpanelled is marks for a chart with no panel a name: a comment is on
// the chart, of whichever name its row is.
func unpanelled(marks []mark) []mark {
	out := slices.Clone(marks)
	for n := range out {
		if out[n].line > 0 {
			out[n].name = ""
		}
	}
	return out
}

// trimmed is each of list with the spaces around it cut.
func trimmed(list []string) []string {
	out := make([]string, len(list))
	for i, s := range list {
		out[i] = strings.TrimSpace(s)
	}
	return out
}

// withoutColumn is t with column i left out, as if the file had not
// had it: its header, its cells, and what was read of its numbers.
func (t *csvTable) withoutColumn(i int) *csvTable {
	out := *t
	out.header = slices.Delete(slices.Clone(t.header), i, i+1)
	cut := func(rows [][]string) [][]string {
		left := make([][]string, len(rows))
		for r, row := range rows {
			if i < len(row) {
				row = slices.Delete(slices.Clone(row), i, i+1)
			}
			left[r] = row
		}
		return left
	}
	out.rows = cut(t.rows)
	if t.whole != nil {
		out.whole = cut(t.whole)
	}
	out.below = slices.Clone(t.below)
	for k, b := range out.below {
		if i < len(b.record) {
			out.below[k].record = slices.Delete(slices.Clone(b.record), i, i+1)
		}
	}
	if i < len(t.numbers) {
		out.numbers = slices.Delete(slices.Clone(t.numbers), i, i+1)
	}
	if t.gapped != nil {
		out.gapped = map[int]bool{}
		for c := range maps.Keys(t.gapped) {
			switch {
			case c < i:
				out.gapped[c] = t.gapped[c]
			case c > i:
				out.gapped[c-1] = t.gapped[c]
			}
		}
	}
	return &out
}

// placedMarks is p's marks placed on axis, and the notes of a band cut
// to it; or the report of a mark given by hand that names no place on
// it. A comment at a row not drawn (--last's, --top's) is left off,
// and said. The comments at one place, a long table's names' at one date,
// are one mark, their words joined, those of a panel's name its own; each
// of a name on many rows, each drawn as its own, is at its row (t546).
func (p csvPlot) placedMarks(axis markedAxis) ([]placed, []string, *report.Report) {
	var at []placed
	var notes, missed []string
	type place struct {
		x    any
		name string
	}
	comments := map[place]int{}
	for _, m := range p.marks {
		on, note, bad := axis.place(m)
		switch {
		case m.name != "" && p.groups != nil && p.markPanel(m) < 0:
			// Of a name with no panel: it would be drawn on all of them.
			missed = append(missed, strconv.Itoa(m.line))
			continue
		case bad != nil && m.line > 0:
			missed = append(missed, strconv.Itoa(m.line))
			continue
		case bad != nil:
			return nil, nil, bad
		}
		if m.line > 0 {
			here := place{on.from.x, m.name}
			if n, ok := comments[here]; ok {
				at[n].label = joinedWords(at[n].label, m.label)
				continue
			}
			comments[here] = len(at)
		}
		at, notes = append(at, on), append(notes, nonEmpty([]string{note})...)
	}
	if n := len(missed); n > 0 {
		notes = append(notes, fmt.Sprintf("--mark-from %s: the %s on %s %s %s at %s not drawn, and %s left off",
			p.markFrom, plural(n, "comment", "comments"), plural(n, "line", "lines"), listed(missed),
			plural(n, "is", "are"), plural(n, "a row", "rows"), plural(n, "is", "are")))
	}
	return at, notes, nil
}

// markBox is a mark's words as they are drawn along x: the middle in
// pixels from the plot's left edge, half their width, and whether they
// are a comment's, which may be left off, or given by hand.
type markBox struct {
	mid, half float64
	comment   bool
	// panel is the one panel it is drawn on, -1 for each: words in two
	// panels never meet.
	panel int
}

// markGap is the least room in pixels between two marks' words.
const markGap = 6

// uncrowded is at less the comments whose words would run into another
// mark's, or past the chart's edge, at the width csv lays p out for, and
// a note of those left off; at as it is when none do. Those given by
// hand are drawn whatever: they were asked for one by one. Of comments
// that would meet, the first along x is kept.
func (p csvPlot) uncrowded(o obj, at []placed, axis markedAxis) ([]placed, string) {
	width := p.canvasWidth()
	kept, past := p.roomFor(o, at, axis, width)
	if len(kept) == len(at) {
		return at, ""
	}
	var crowded, long []string
	var out []placed
	for n, m := range at {
		switch {
		case kept[n]:
			out = append(out, m)
		case past[n]:
			long = append(long, strconv.Itoa(m.line))
		default:
			crowded = append(crowded, strconv.Itoa(m.line))
		}
	}
	room := ""
	for more := 50; more <= 2000; more += 50 {
		if drawn, _ := p.roomFor(o, at, axis, width+more); len(drawn) == len(at) {
			room = fmt.Sprintf("-w %d gives each room, or ", (width+more)/50*50)
			break
		}
	}
	n := len(crowded) + len(long)
	var where []string
	if len(crowded) > 0 {
		where = append(where, "into another mark's ("+linesSaid(crowded)+")")
	}
	if len(long) > 0 {
		where = append(where, "past the chart's edge ("+linesSaid(long)+")")
	}
	return out, fmt.Sprintf("--mark-from %s: %d of %d comments %s left off at %d wide, where %s words would run %s: %s--footnote carries %s under the chart",
		p.markFrom, n, countComments(at), plural(n, "is", "are"), width, plural(n, "its", "their"), strings.Join(where, " or "), room, plural(n, "it", "them"))
}

// linesSaid is the lines of the file named, "line 8" or "lines 2 and 9",
// eight at most and how many more.
func linesSaid(lines []string) string {
	shown := lines[:min(len(lines), 8)]
	if len(lines) > len(shown) {
		shown = append(slices.Clone(shown), fmt.Sprintf("%d more", len(lines)-len(shown)))
	}
	return plural(len(lines), "line", "lines") + " " + listed(shown)
}

// countComments is how many of at are --mark-from's.
func countComments(at []placed) int {
	n := 0
	for _, m := range at {
		if m.line > 0 {
			n++
		}
	}
	return n
}

// roomFor is which of at are drawn at width, true where one is: every
// mark given by hand, and each comment whose words meet none drawn and
// stay on the chart; and past, the comments left off for words that
// would reach past its edge however few marks there were.
func (p csvPlot) roomFor(o obj, at []placed, axis markedAxis, width int) (drawn, past map[int]bool) {
	along, up := p.markRoom(o, width)
	// Words over a line's end are centred on it, and those at either
	// end of the plot reach into its margin, as wide as the right one.
	edge := float64(cmp.Or(p.rightEdge(), 24))
	boxes := p.markBoxes(at, axis, along)
	drawn, past = map[int]bool{}, map[int]bool{}
	var taken []markBox
	for n, b := range boxes {
		if !b.comment {
			drawn[n] = true
			taken = append(taken, b)
		}
	}
	order := make([]int, len(at))
	for n := range order {
		order[n] = n
	}
	slices.SortStableFunc(order, func(a, b int) int { return cmp.Compare(boxes[a].mid, boxes[b].mid) })
	for _, n := range order {
		b := boxes[n]
		switch {
		case !b.comment:
			continue
		case b.mid-b.half < -edge || b.mid+b.half > along+edge || p.turned(at[n], axis) && textWidth(at[n].label, 12*p.textScale()) > up:
			past[n] = true
			continue
		}
		fits := true
		for _, t := range taken {
			if b.panel >= 0 && t.panel >= 0 && b.panel != t.panel {
				continue
			}
			if b.mid-t.mid < b.half+t.half+markGap && t.mid-b.mid < b.half+t.half+markGap {
				fits = false
			}
		}
		if fits {
			drawn[n] = true
			taken = append(taken, b)
		}
	}
	return drawn, past
}

// markBoxes is where the words of each of at are along an axis along
// pixels long: centred over its line, or its band; and at the axis's
// first place on a line or a time axis, turned down the line beside it
// (withMarks), a line of text wide.
func (p csvPlot) markBoxes(at []placed, axis markedAxis, along float64) []markBox {
	place := p.markPlace(axis, along)
	line := 8 * p.textScale()
	boxes := make([]markBox, len(at))
	for n, m := range at {
		b := markBox{mid: place(m.from), half: textWidth(m.label, 12*p.textScale()) / 2, comment: m.line > 0, panel: p.markPanel(m.mark)}
		switch {
		case m.label == "":
			b.half = 0
		case m.band:
			b.mid = (b.mid + place(m.to)) / 2
		case p.turned(m, axis):
			b.mid, b.half = b.mid+line, line
		}
		boxes[n] = b
	}
	return boxes
}

// turned is whether m's words are written down its line, not over it:
// at the axis's first place, on a line or a time axis (withMarks).
func (p csvPlot) turned(m placed, axis markedAxis) bool {
	return !m.band && !p.numbered() && m.from.order == axis.first.order && (p.timeAxis() || lineKind(p.kind))
}

// markRoom is how long p's x axis is in pixels on a canvas width wide,
// its grid's or --split's panels' less the y labels' room, and how
// high the plot is.
func (p csvPlot) markRoom(o obj, width int) (along, up float64) {
	grid, _ := keyOf(o, "grid").(obj)
	along, up, _ = p.barAxes(grid, width, p.canvasHeight())
	return along, up
}

// markPlace is where along an axis along pixels long a mark at a stand
// is drawn, from its left end: on a time axis or one of numbers, as far
// as its date or number is from the first; on one of names, a line's
// at each name from end to end, and bars' in the middle of each band.
func (p csvPlot) markPlace(axis markedAxis, along float64) func(stand) float64 {
	span := float64(axis.last.order - axis.first.order)
	bars := !lineKind(p.kind)
	if axis.names == nil {
		if !bars || span <= 0 {
			return func(s stand) float64 {
				if span <= 0 {
					return along / 2
				}
				return float64(s.order-axis.first.order) / span * along
			}
		}
		dates := make([]float64, len(p.t.rows))
		for r, row := range p.t.rows {
			ms, _ := p.t.when(strings.TrimSpace(row[p.xi]))
			dates[r] = float64(ms)
		}
		band, _ := bands(dates, along)
		return func(s stand) float64 {
			return band/2 + float64(s.order-axis.first.order)/span*(along-band)
		}
	}
	n := float64(len(axis.names))
	if bars {
		return func(s stand) float64 { return (float64(s.order) + 0.5) * along / n }
	}
	return func(s stand) float64 {
		if n <= 1 {
			return along / 2
		}
		return float64(s.order) / (n - 1) * along
	}
}

// markPanel is the panel m is drawn on alone: a comment on a long
// table's row is of the row's name, drawn in that name's panel (t348);
// -1 for a mark drawn on every panel. West's comment was written on
// North's panel, and its line drawn across all three.
func (p csvPlot) markPanel(m mark) int {
	if m.name == "" || p.groups == nil {
		return -1
	}
	return p.groups.panelOfName(m.name)
}

// onPanel is those of at drawn on the series c's panel: every one not
// of a name, and those of its name.
func (p csvPlot) onPanel(at []placed, c int) []placed {
	var out []placed
	for _, m := range at {
		if panel := p.markPanel(m.mark); panel < 0 || panel == p.panelOf(c) {
			out = append(out, m)
		}
	}
	return out
}

// Where a panel's mark writes its words: down its line from the top,
// up it from the foot, or about its middle.
const (
	wordsTop    = "insideEndTop"
	wordsFoot   = "insideStartTop"
	wordsMiddle = "insideMiddleTop"
)

// clearOfLines is at, the marks of panel, each with the end of its line
// its words are written at (wordsEnd), less the comments whose words
// the panel's lines would run through at either end; and those lines of
// the file. Those given by hand are drawn whatever, at the top.
func (p csvPlot) clearOfLines(o obj, at []placed, panel int, named bool) ([]placed, []string) {
	var out []placed
	var crossed []string
	for _, m := range at {
		if m.band || m.label == "" || !named && p.markPanel(m.mark) < 0 {
			out = append(out, m)
			continue
		}
		switch end := p.wordsEnd(o, m, panel); {
		case end == "" && m.line > 0:
			crossed = append(crossed, strconv.Itoa(m.line))
			continue
		case end != wordsTop:
			// At the top, the series' own label's place, as ever.
			m.end = end
		}
		out = append(out, m)
	}
	return out, crossed
}

// wordsEnd is the end of m's line in panel that its words are written
// from, turned down it: the top (wordsTop) where no line of the panel
// runs through them, else the foot (wordsFoot), else the middle
// (wordsMiddle), else "" (t348). Nord's
// June peak ran through "inkl. Nachbuchung Juni", written at the top as
// every panel's were, and the server warned of it (W1202). Each line is
// taken beside the mark a line of text either way, toward its next
// numbers; the axis from its least to its most, or 0.
func (p csvPlot) wordsEnd(o obj, m placed, panel int) string {
	if p.log != "" {
		return wordsTop
	}
	l := p.layout(p.splitLeft())
	high, wide := float64(l.panel), float64(l.wide)
	if l.cols == 1 {
		wide = float64(p.canvasWidth() - p.splitLeft() - p.rightEdge())
	}
	scale := p.textScale()
	words := (textWidth(m.label, 12*scale) + 8) / high
	lines, low, top, ok := p.nearMark(o, m, panel, 18*scale, wide)
	if !ok {
		return wordsTop
	}
	if axis, ok := keyOf(o, "yAxis").([]any); ok && panel < len(axis) {
		y, _ := axis[panel].(obj)
		if v, ok := numberIn(keyOf(y, "min")); ok {
			low = v
		} else if keyOf(y, "scale") != true {
			low = min(low, 0)
		}
		if v, ok := numberIn(keyOf(y, "max")); ok {
			top = v
		} else if keyOf(y, "scale") != true {
			top = max(top, 0)
		}
	}
	if top <= low {
		return wordsTop
	}
	atTop, atFoot, atMiddle := false, false, false
	for _, reach := range lines {
		from, to := (reach[0]-low)/(top-low), (reach[1]-low)/(top-low)
		atTop = atTop || to > 1-words
		atFoot = atFoot || from < words
		atMiddle = atMiddle || to > (1-words)/2 && from < (1+words)/2
	}
	switch {
	case !atTop:
		return wordsTop
	case !atFoot:
		return wordsFoot
	case !atMiddle:
		return wordsMiddle
	}
	return ""
}

// nearMark is, for each line drawn in panel, the least and the most it
// reaches within beside pixels of m's line either way, a panel wide
// pixels across; the least and the most number of the panel's lines;
// and false where m stands at no row of theirs.
func (p csvPlot) nearMark(o obj, m placed, panel int, beside, wide float64) (lines [][2]float64, low, top float64, ok bool) {
	low, top = math.Inf(1), math.Inf(-1)
	series, _ := keyOf(o, "series").([]any)
	for _, s := range series {
		if at, _ := keyOf(s.(obj), "xAxisIndex").(int); at != panel {
			continue
		}
		data := dataList(keyOf(s.(obj), "data"))
		values := make([]float64, len(data))
		here := -1
		for r, item := range data {
			v, x, gap := pointAt(item)
			values[r] = v
			if !gap {
				low, top = min(low, v), max(top, v)
			}
			if placed := p.timeAxis() || p.valueX(); placed && x == m.from.x || !placed && int64(r) == m.from.order {
				here = r
			}
		}
		if here < 0 || math.IsNaN(values[here]) {
			continue
		}
		step := wide / float64(max(1, len(data)-1))
		toward := min(1, beside/step)
		v := values[here]
		reach := [2]float64{v, v}
		for _, r := range []int{here - 1, here + 1} {
			if r >= 0 && r < len(data) && !math.IsNaN(values[r]) {
				w := v + (values[r]-v)*toward
				reach = [2]float64{min(reach[0], w), max(reach[1], w)}
			}
		}
		lines = append(lines, reach)
	}
	return lines, low, top, len(lines) > 0
}

// pointAt is a series' data item's number, NaN and true for a gap, and
// on a time axis its date.
func pointAt(item any) (v float64, x any, gap bool) {
	value := valueOf(item)
	if pair := dataList(value); len(pair) == 2 {
		x, value = pair[0], pair[1]
	}
	if n, ok := numberIn(value); ok {
		return n, x, false
	}
	return math.NaN(), x, true
}

// numberIn is v as a number, where it is one.
func numberIn(v any) (float64, bool) {
	switch n := v.(type) {
	case float64:
		return n, true
	case int:
		return float64(n), true
	case int64:
		return float64(n), true
	case json.Number:
		f, err := n.Float64()
		return f, err == nil
	}
	return 0, false
}
