package cli

import (
	"cmp"
	"fmt"
	"maps"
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
// row's place along x as the file writes it. Comments at one place, a
// long table's names', are one mark, their words joined. Without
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
	var out []mark
	at := map[string]int{}
	for r, row := range t.rows {
		if ci >= len(row) || xi >= len(row) {
			continue
		}
		words, where := strings.TrimSpace(row[ci]), strings.TrimSpace(row[xi])
		if words == "" || where == "" {
			continue
		}
		where = zonedMark(isoMark(where, t.slashOrder), t.clock)
		if n, ok := at[where]; ok {
			if !slices.Contains(strings.Split(out[n].label, "; "), words) {
				out[n].label += "; " + words
			}
			continue
		}
		at[where] = len(out)
		out = append(out, mark{at: where, label: words, line: t.lines[r]})
	}
	if ci < xi {
		xi--
	}
	return t.withoutColumn(ci), xi, out, nil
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
	out.rows = make([][]string, len(t.rows))
	for r, row := range t.rows {
		if i < len(row) {
			row = slices.Delete(slices.Clone(row), i, i+1)
		}
		out.rows[r] = row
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
// and said.
func (p csvPlot) placedMarks(axis markedAxis) ([]placed, []string, *report.Report) {
	var at []placed
	var notes, missed []string
	for _, m := range p.marks {
		on, note, bad := axis.place(m)
		switch {
		case bad != nil && m.line > 0:
			missed = append(missed, strconv.Itoa(m.line))
			continue
		case bad != nil:
			return nil, nil, bad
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
		b := markBox{mid: place(m.from), half: textWidth(m.label, 12*p.textScale()) / 2, comment: m.line > 0}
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
			ms, _ := when(strings.TrimSpace(row[p.xi]))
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
