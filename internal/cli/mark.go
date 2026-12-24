package cli

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/kmoneil/chartshot-cli/internal/report"
)

// --mark (t144) draws what happened on a chart of what was measured: a
// release as a line at its date, an outage as a band over its hours,
// each with its name. It took an --over file with a markLine in it, the
// dates worked out in milliseconds by hand, and the line took the first
// series' colour and read as its data.

// markColour is a mark's line and markBand a band's fill: a grey that
// reads on a white page and on a dark one, and is no series' colour. A
// mark's name is left to the theme's own colour for text.
const (
	markColour = "#8a93a3"
	markBand   = "rgba(138,147,163,0.18)"
)

// marks is --mark as often as it is given, each time one value.
type marks []string

func (m *marks) String() string { return strings.Join(*m, ",") }

func (m *marks) Set(v string) error {
	*m = append(*m, v)
	return nil
}

// listFlag is an option of a list after commas that adds up when it is
// given again, as --mark does: --name a=A --name b=B is --name
// a=A,b=B. As a plain string, a second one put the first out unsaid: four
// of five names lost, with exit 0 (t172).
type listFlag []string

func (l *listFlag) String() string {
	if l == nil {
		return ""
	}
	return strings.Join(*l, ",")
}

func (l *listFlag) Set(v string) error {
	*l = append(*l, v)
	return nil
}

// mark is one of --mark's: where it stands along x as it was given, a
// date or a name, or two with a slash between them for a band, and the
// name written by it, "" for none; and the line of the file a comment
// --mark-from carried is on, 0 for one given by hand; and the name in
// a long table's column of names on a comment's row, whose panel alone
// it is drawn on, "" for any other (t348).
type mark struct {
	at, label string
	line      int
	name      string
}

// marksOf is --mark's values as marks, or what is wrong with one. A
// value is WHEN=LABEL, and more after commas, as --name takes them, when
// every part has its = or none has. Where some have and some have not,
// the commas are a label's (v1.0, the rewrite), and the value one mark.
func marksOf(values []string) ([]mark, string) {
	var out []mark
	for _, v := range values {
		parts := splitList(v)
		named := 0
		for _, part := range parts {
			if strings.Contains(part, "=") {
				named++
			}
		}
		if named != 0 && named != len(parts) {
			parts = []string{strings.ReplaceAll(v, nameComma, ",")}
		}
		for _, part := range parts {
			at, label, _ := strings.Cut(part, "=")
			if at = strings.TrimSpace(at); at == "" {
				return nil, fmt.Sprintf("--mark takes WHEN=LABEL, a date or a name along x and what to write by it, or START/END=LABEL for a band, and was given `%s`", part)
			}
			out = append(out, mark{at: at, label: strings.TrimSpace(label)})
		}
	}
	return out, ""
}

// markMistake is what is wrong with --mark as it was given, or with the
// rest, or "": it draws on an x axis along the bottom.
func (a csvAsk) markMistake() string {
	if a.markBad != "" || len(a.marks) == 0 && a.markFrom == "" {
		return a.markBad
	}
	flag := "--mark"
	if len(a.marks) == 0 {
		flag = "--mark-from"
	}
	return strings.Replace(a.markKindMistake(), "--mark", flag, 1)
}

// markKindMistake is what is wrong with a mark on a chart of a's kind.
func (a csvAsk) markKindMistake() string {
	const draws = "--mark draws a line or a band at a place along x, and "
	switch a.kind {
	case "pie", "sankey", "likert", "treemap":
		return draws + "a " + a.kind + " has no x axis"
	case "bar-horizontal":
		return draws + "--type bar-horizontal has its names up the side: --highlight picks out a bar"
	case "scatter":
		return "--mark takes a date or a name along x, and a scatter's x holds numbers"
	case "sparkline":
		return "--mark writes a name by its line, and a sparkline is its line alone"
	case "number":
		return "--mark draws on an x axis, and a number tile is one number"
	}
	return ""
}

// gapNote says, of a chart with a gap at the place at along x, how its
// reason is written on the chart: --mark draws a line there with the
// words over it. Each gap was said on stderr alone, and why it is one
// went into a subtitle typed by hand. Nothing where --mark was given,
// where the chart takes none, where the rows are put into periods or
// names (the gap is in one of them), or where at is not one place as
// --mark reads it.
func (a csvAsk) gapNote(at, kind string) string {
	switch {
	case at == "" || len(a.marks) > 0 || a.every != "" || a.grouped():
		return ""
	case kind != "line" && kind != "line-stacked" && kind != "bar" && kind != "stacked-bars":
		return ""
	case strings.ContainsAny(at, ",=/'\"`$\\"):
		return ""
	}
	value := at + "=WORDS"
	if strings.ContainsAny(at, " \t") {
		value = "'" + value + "'"
	}
	return fmt.Sprintf("--mark %s writes WORDS at the gap, to say on the chart why it is there", value)
}

// stand is where a mark stands along x: what its xAxis is given, a
// date's milliseconds or a name, and its order there.
type stand struct {
	x     any
	order int64
}

// markedAxis is an x axis as a mark is placed on it: its first and last
// places, each as the file writes it, and how a mark's text finds one.
type markedAxis struct {
	// dates is whether it is a time axis, and names its names when it
	// is one of labels.
	dates       bool
	names       []string
	first, last stand
	// end is the last place a mark may stand: last, or the end of the
	// period last begins, on an axis of --every's or of months or years
	// (lastRunsTo).
	end       stand
	low, high string
	find      func(string) (stand, bool)
	// onLine is where the row on a line of the file stands on an axis of
	// names, where it has the name of the one given, the first of them;
	// else that one. nil on any other axis.
	onLine func(line int, first stand) stand
}

// markAxis is p's x axis for --mark: its dates on a time axis, and on an
// axis of labels its names, each found as --highlight finds one (as it
// is drawn, and a month in English too), or as a date, however it is
// written, where the file's cells are dates: a month drawn by its name.
func (p csvPlot) markAxis() markedAxis {
	cells := make([]string, len(p.t.rows))
	for r, row := range p.t.rows {
		cells[r] = strings.TrimSpace(row[p.xi])
	}
	if p.timeAxis() {
		a := datesAxis(cells, p.t.when)
		ms := p.t.lastRunsTo(p.xi, a.last.order)
		a.end = stand{ms, ms}
		return a
	}
	if p.valueX() {
		return p.numbersAxis(cells)
	}
	// A mark stands at a name as it is drawn, with -n's line under it,
	// and is found and said by the name alone.
	along, names := p.standings(), p.plainNames()
	at := func(r int) stand { return stand{along[r], int64(r)} }
	a := markedAxis{names: names, first: at(0), last: at(len(names) - 1), end: at(len(names) - 1), low: names[0], high: names[len(names)-1]}
	// A mark's text is looked up once: a thousand marks on a thousand
	// rows took seconds (found by FuzzCSV).
	rows := make(map[int]int, len(cells))
	for r, line := range p.t.lines[:min(len(p.t.lines), len(cells))] {
		rows[line] = r
	}
	a.onLine = func(line int, first stand) stand {
		// --top's Other is on the line of a row it holds, of another name.
		if r, ok := rows[line]; ok && cells[r] == cells[first.order] {
			return at(r)
		}
		return first
	}
	row := rowNamed([][]string{names, p.monthNames("")}, cells, p.t.when)
	found := map[string]int{}
	a.find = func(s string) (stand, bool) {
		r, known := found[s]
		if !known {
			r = row(s)
			found[s] = r
		}
		if r < 0 {
			return stand{}, false
		}
		return at(r), true
	}
	return a
}

// datesAxis is a time axis of cells, a column's dates as when reads
// them, for --mark: a mark on it is a date, and its ends are the first
// and last of them.
func datesAxis(cells []string, when func(string) (int64, bool)) markedAxis {
	a := markedAxis{dates: true, find: func(s string) (stand, bool) {
		ms, ok := when(s)
		return stand{ms, ms}, ok
	}}
	for r, cell := range cells {
		ms, _ := when(cell)
		if r == 0 || ms < a.first.order {
			a.first, a.low = stand{ms, ms}, cell
		}
		if r == 0 || ms > a.last.order {
			a.last, a.high = stand{ms, ms}, cell
		}
	}
	a.end = a.last
	return a
}

// lastRunsTo is the last millisecond of what the last date along x, at
// ms, stands for: --every's period, or the month or the year it is
// written as; ms for a day or a time in the file. The 15th of the last
// month drawn was refused as not among the dates, where the 15th of the
// one before it was marked (t548).
func (t *csvTable) lastRunsTo(xi int, ms int64) int64 {
	const day = 24 * time.Hour
	until := t.until
	if until.IsZero() {
		period := "month"
		switch step := t.dateStep(xi); {
		case step >= 365*day:
			period = "year"
		case step < 28*day:
			return ms
		}
		until = nextPeriod(period, time.UnixMilli(ms).In(t.zone()))
	}
	return max(ms, until.UnixMilli()-1)
}

// reaching is o and a with its axes of time run on to the last of the
// marks at, where one stands in the last period, past the date it is
// drawn at.
func (a markedAxis) reaching(o obj, at []placed) (obj, markedAxis) {
	last := a.last
	for _, m := range at {
		far := m.from
		if m.band {
			far = m.to
		}
		if far.order > last.order {
			last = far
		}
	}
	if last.order == a.last.order || !a.dates {
		return o, a
	}
	a.last = last
	axes := listOf(keyOf(o, "xAxis"))
	for i, x := range axes {
		axes[i] = setKey(slices.Clone(x), "max", last.x)
	}
	if len(axes) == 1 {
		return setKey(slices.Clone(o), "xAxis", axes[0]), a
	}
	list := make([]any, len(axes))
	for i, x := range axes {
		list[i] = x
	}
	return setKey(slices.Clone(o), "xAxis", list), a
}

// rowNamed is how text finds its row on an axis of labels, -1 for none:
// the first of lists, the row's names one way and another, to have it,
// and then the first of cells that is its date. Each cell's date is read
// once, not once a mark. when reads a date.
func rowNamed(lists [][]string, cells []string, when func(string) (int64, bool)) func(string) int {
	dated := map[int64]int{}
	for r, cell := range cells {
		if ms, date := when(cell); date {
			if _, has := dated[ms]; !has {
				dated[ms] = r
			}
		}
	}
	return func(s string) int {
		for _, list := range lists {
			if found := matching(list, s); found != nil {
				return found[0]
			}
		}
		if ms, ok := when(s); ok {
			if r, has := dated[ms]; has {
				return r
			}
		}
		return -1
	}
}

// placed is a mark on an axis: a line at from, or a band from it to to;
// and in a panel, which end of its line its words are written down
// from, "" for the top as ever (wordsEnd); over the plot, the row its
// words are in, 0 nearest it (markRows).
type placed struct {
	mark
	from, to stand
	band     bool
	end      string
	row      int
}

// place is where m stands on a, and a note of a band cut to the axis; or
// the report of a mark that names no place on it. A mark is read whole
// first, since a name along x may have a slash in it, and then as two
// with a slash between them.
func (a markedAxis) place(m mark) (placed, string, *report.Report) {
	drawn := "dates"
	if !a.dates && a.names == nil {
		drawn = "numbers" // numbersAxis's
	}
	if at, ok := a.find(m.at); ok {
		if m.line > 0 && a.onLine != nil {
			at = a.onLine(m.line, at)
		}
		if at.order < a.first.order || at.order > a.end.order {
			return placed{}, "", csvUsage("--mark's %s is not among the %s drawn, %s to %s", m.at, drawn, a.low, a.high)
		}
		return placed{mark: m, from: at}, "", nil
	}
	start, end, cut := strings.Cut(m.at, "/")
	start, end = strings.TrimSpace(start), strings.TrimSpace(end)
	from, ok := a.find(start)
	to, also := a.find(end)
	switch {
	case !cut:
		return placed{}, "", a.miss(m.at)
	case !ok:
		return placed{}, "", a.miss(start)
	case !also:
		return placed{}, "", a.miss(end)
	case to.order <= from.order:
		return placed{}, "", csvUsage("--mark's band %s ends at or before its start: it is START/END, and one place alone is a line", m.at)
	case to.order < a.first.order || from.order > a.end.order:
		return placed{}, "", csvUsage("--mark's band %s is not among the %s drawn, %s to %s", m.at, drawn, a.low, a.high)
	}
	note := ""
	if from.order < a.first.order || to.order > a.end.order {
		note = fmt.Sprintf("--mark's band %s reaches past the dates drawn, %s to %s, and is drawn as far as they go", m.at, a.low, a.high)
	}
	if from.order < a.first.order {
		from = a.first
	}
	if to.order > a.end.order {
		to = a.end
	}
	if to.order <= from.order {
		// Cut to the axis, it is one date: the axis's only one, or the
		// first or last, which the band reaches and does not pass.
		return placed{}, "", csvUsage("--mark's band %s is no wider than a line among the dates drawn, %s to %s: a band lies between two of them", m.at, a.low, a.high)
	}
	return placed{mark: m, from: from, to: to, band: true}, note, nil
}

// miss is the report of text that names no place on a.
func (a markedAxis) miss(text string) *report.Report {
	if a.dates {
		rep := csvUsage("--mark names `%s`, which is no date, and x is a time axis", text)
		rep.Error.Hint = fmt.Sprintf("a mark on it is a date as the file writes one, %s=LABEL, or two for a band, %s/%s=LABEL", a.low, a.low, a.high)
		return rep
	}
	rep := csvUsage("--mark names `%s`, and no name along x is called that%s", text, didYouMean(nearest(text, a.names)))
	shown := a.names
	if len(shown) > 6 {
		shown = append(slices.Clone(shown[:6]), fmt.Sprintf("%d more", len(a.names)-6))
	}
	rep.Error.Hint = fmt.Sprintf("the names along x are %s; a band is two of them, %s/%s=LABEL", listed(shown), a.low, a.high)
	return rep
}

// draw is the option that draws p, and its notes, with --mark's marks
// on it: lines and bands on its first series, and on each panel's under
// --split, named in the first; and a note of each band cut to the axis.
func (p csvPlot) draw() (obj, []string, *report.Report) {
	if bad := p.logProblem(); bad != nil {
		return nil, nil, bad
	}
	o, notes, bad := p.unmarked()
	if bad != nil {
		return nil, nil, bad
	}
	notes = labelledSign(o, notes)
	if holes, step := p.holes(); len(holes) > 0 {
		notes = append(notes, p.holesNote(holes, step))
	}
	o, past, bad := p.bounded(o)
	o = p.logged(o)
	if notes = append(notes, past...); bad != nil || len(p.marks) == 0 {
		return o, notes, bad
	}
	axis := p.markAxis()
	at, more, bad := p.placedMarks(axis)
	if bad != nil {
		return nil, nil, bad
	}
	o, axis = axis.reaching(o, at)
	if p.split {
		at = together(at)
	}
	at, crowded := p.uncrowded(o, at, axis)
	notes = slices.Concat(notes, more, nonEmpty([]string{crowded}))
	// A mark at a gap that some series have and not all is drawn on
	// those alone (t182): its line across every one read as an event for
	// all, where only one had no figure.
	at, scoped, gapNotes := p.scopedMarks(at, axis.dates)
	notes = append(notes, gapNotes...)
	at, over := p.markRows(o, at, axis)
	o = p.roomOver(o, over)
	notes = append(notes, nonEmpty([]string{p.placeGapWords(o, scoped)})...)
	series, crossed := p.markedSeries(o, at, scoped, axis.first)
	if n := len(crossed); n > 0 {
		notes = append(notes, fmt.Sprintf("--mark-from %s: the %s on %s %s left off, where %s lines would run through %s words wherever on %s they were written: --footnote carries %s under the chart",
			p.markFrom, plural(n, "comment", "comments"), linesSaid(crossed), plural(n, "is", "are"), plural(n, "its panel's", "their panels'"), plural(n, "its", "their"), plural(n, "its line", "their lines"), plural(n, "it", "them")))
	}
	return setKey(o, "series", series), notes, nil
}

// markRows is at with the words of each over the plot in a row of their
// own where they would run into another's, and how many rows there are
// over it, 0 for none: two marks 25 days apart wrote '17 Sep: 7,91412
// Oct: step up', the server warned (W1201), and hideOverlap would leave
// out one of the two asked for (t420). The words are those of marks not
// in --split's panels, whose are written down their lines, nor turned
// down a line at the axis's start; a row is markRow higher, up to three.
func (p csvPlot) markRows(o obj, at []placed, axis markedAxis) ([]placed, int) {
	if p.split {
		return at, 0
	}
	along, _ := p.markRoom(o, p.canvasWidth())
	boxes := p.markBoxes(at, axis, along)
	order := make([]int, 0, len(at))
	for n, m := range at {
		if m.label != "" && !p.turned(m, axis) {
			order = append(order, n)
		}
	}
	if len(order) == 0 {
		return at, 0
	}
	slices.SortStableFunc(order, func(a, b int) int { return cmp.Compare(boxes[a].mid, boxes[b].mid) })
	out := slices.Clone(at)
	var rows [][]markBox
	for _, n := range order {
		b, row := boxes[n], 0
		for ; row < len(rows) && row < 2; row++ {
			if !slices.ContainsFunc(rows[row], func(t markBox) bool { return math.Abs(b.mid-t.mid) < b.half+t.half+markGap }) {
				break
			}
		}
		if row == len(rows) {
			rows = append(rows, nil)
		}
		rows[row], out[n].row = append(rows[row], b), row
	}
	return out, len(rows)
}

// markRow is the pixels a row of marks' words takes over the plot, and
// markDistance how far the first is from the plot's top, as the server
// writes a line's or a band's label.
const (
	markRow      = 16
	markDistance = 5
)

// roomOver is o with its plot lower by a row for each row of marks'
// words over it past the first, and by one more under a subtitle: the
// words of a mark written over the plot almost touched it (t420).
func (p csvPlot) roomOver(o obj, rows int) obj {
	more := max(rows-1, 0)
	if rows > 0 && p.subtitle != "" {
		more++
	}
	if more == 0 {
		return o
	}
	at := index(o, "grid")
	if at < 0 {
		return o
	}
	o = slices.Clone(o)
	o[at].v = loweredBy(o[at].v, int(float64(more*markRow)*p.textScale()))
	return o
}

// distanced is label with its words in row, over the plot (markRows).
func (p csvPlot) distanced(label obj, row int) obj {
	if row == 0 {
		return label
	}
	return setKey(slices.Clone(label), "distance", markDistance+int(float64(row*markRow)*p.textScale()))
}

// markedSeries is o's series with the marks at on them, and those at a
// gap (scoped) on the series that have it; and the lines of the file of
// the comments left off where a panel's lines would cross their words,
// in order. A panel's marks are drawn once, on its first series: a long
// table's measures share their name's panel (t179).
func (p csvPlot) markedSeries(o obj, at []placed, scoped map[int][]gapMark, first stand) ([]any, []string) {
	series := slices.Clone(keyOf(o, "series").([]any))
	type inPanel struct {
		mark
		panel int
	}
	drawn := map[inPanel]bool{}
	var crossed []string
	for n := range series {
		if n == 0 || p.split && p.firstOfPanel(n) {
			on := p.onPanel(at, n)
			if p.split {
				var off []string
				on, off = p.clearOfLines(o, on, p.panelOf(n), n == 0)
				crossed = append(crossed, off...)
			}
			series[n] = p.withMarks(series[n].(obj), on, first, n == 0)
		}
		var own []gapMark
		for _, m := range scoped[n] {
			if panel := p.markPanel(m.mark); panel >= 0 && panel != p.panelOf(n) {
				continue
			}
			if key := (inPanel{m.mark, p.panelOf(n)}); !p.split || !drawn[key] {
				drawn[key] = true
				own = append(own, m)
			}
		}
		if len(own) > 0 {
			series[n] = p.withGapMarks(series[n].(obj), own, first)
		}
	}
	slices.SortFunc(crossed, func(a, b string) int { return cmp.Or(cmp.Compare(len(a), len(b)), cmp.Compare(a, b)) })
	return series, crossed
}

// gapMark is a mark at a gap in one series: where it stands, the level
// the series' line would pass there, and how its words are written where
// that is not just over that level (placeGapWords).
type gapMark struct {
	placed
	level   float64
	written obj
}

// together is at with the lines given by hand at one place as one, their
// words after one another: a panel writes a line's words down it, where
// two marks' were over each other, or, at a gap in the panel, only the
// first was drawn (t548).
func together(at []placed) []placed {
	var out []placed
	first := map[int64]int{}
	for _, m := range at {
		if !m.band && m.line == 0 && m.label != "" {
			if n, met := first[m.from.order]; met {
				out[n].label += ", " + m.label
				continue
			}
			first[m.from.order] = len(out)
		}
		out = append(out, m)
	}
	return out
}

// scopedMarks is at less the marks drawn on some series alone, those
// by series, and a note of each: a line's mark (not a band) at a place
// where some of several series drawn have a gap and the rest a number.
// On a line chart each is a point where its series' line breaks; in
// --split's panels, the line in its panels alone.
func (p csvPlot) scopedMarks(at []placed, dates bool) ([]placed, map[int][]gapMark, []string) {
	if len(p.ys) < 2 || !(p.kind == "line" || p.split) {
		return at, nil, nil
	}
	var kept []placed
	scoped := map[int][]gapMark{}
	var notes []string
	for _, m := range at {
		gaps := map[int]float64{}
		if !m.band {
			gaps = p.gapsAt(m.from, dates)
		}
		in, out := p.gapNames(gaps)
		if len(gaps) == 0 || len(out) == 0 {
			kept = append(kept, m)
			continue
		}
		for c := range p.ys {
			if level, gap := gaps[c]; gap {
				scoped[c] = append(scoped[c], gapMark{placed: m, level: level})
			}
		}
		how := "its words where its line breaks"
		if m.label == "" {
			how = "a point where its line breaks"
		}
		if p.split {
			how = "its line in that panel"
		}
		notes = append(notes, fmt.Sprintf("--mark %s is a gap in %s alone: drawn there, %s, and not across %s",
			m.at, listed(in), how, listed(out)))
	}
	return kept, scoped, notes
}

// gapNames is the series with a gap among gaps, by their place in ys,
// and those with none; of a long table's measures in panels, the panels
// with none, Nord and West, for the line is in a panel or not (t179).
func (p csvPlot) gapNames(gaps map[int]float64) (in, out []string) {
	gapped := map[int]bool{}
	for c, i := range p.ys {
		if _, gap := gaps[c]; gap {
			in, gapped[p.panelOf(c)] = append(in, p.t.header[i]), true
		} else if p.groups == nil {
			out = append(out, p.t.header[i])
		}
	}
	if p.groups != nil {
		for n := range p.panelCount() {
			if !gapped[n] {
				out = append(out, p.panelName(n))
			}
		}
	}
	return in, out
}

// gapsAt is the series of p, by their place in ys, with a gap at the
// place at, each with the level its line would pass there: halfway
// between the numbers either side, or the one there is. A series with
// no number at all is left out, as is a place no row stands at.
func (p csvPlot) gapsAt(at stand, dates bool) map[int]float64 {
	// The rows in their order along x.
	rows := make([]int, len(p.t.rows))
	order := make([]int64, len(p.t.rows))
	for r, row := range p.t.rows {
		rows[r], order[r] = r, int64(r)
		if dates {
			order[r], _ = p.t.when(strings.TrimSpace(row[p.xi]))
		}
	}
	slices.SortStableFunc(rows, func(a, b int) int { return int(min(max(order[a]-order[b], -1), 1)) })
	gaps := map[int]float64{}
	for c, i := range p.ys {
		var before, after *float64
		gap, here := true, false
		for _, r := range rows {
			v, blank, _ := p.t.cell(i, p.t.rows[r][i])
			switch {
			case order[r] == at.order:
				here, gap = true, gap && blank
			case blank:
			case order[r] < at.order:
				before = &v
			case after == nil:
				after = &v
			}
		}
		switch {
		case !here || !gap:
		case before != nil && after != nil:
			gaps[c] = (*before + *after) / 2
		case before != nil:
			gaps[c] = *before
		case after != nil:
			gaps[c] = *after
		}
	}
	return gaps
}

// withGapMarks is the series s with marks at its own gaps: under
// --split its panel's line, named beside it; else the series' name and
// the mark's where its line breaks, West: no figure, so that whose gap it
// is reads in any theme, the name once where the words open with it
// (t473); or a hollow point in its colour for a mark with no words.
func (p csvPlot) withGapMarks(s obj, at []gapMark, first stand) obj {
	if p.split {
		lines := make([]placed, len(at))
		for n, m := range at {
			lines[n] = m.placed
		}
		return p.withMarks(s, lines, first, true)
	}
	var points []any
	for _, m := range at {
		point := obj{{"name", m.wordsOn(s)}, {"coord", []any{m.from.x, m.level}}, {"symbolSize", 10}}
		if m.label != "" {
			// Words alone: the ring in the gap was read as a number there.
			point = setKey(point, "symbolSize", 0)
		}
		if m.written != nil {
			point = append(point, kv{"label", m.written})
		}
		points = append(points, point)
	}
	return append(slices.Clone(s), kv{"markPoint", obj{{"silent", true}, {"symbol", "emptyCircle"},
		{"label", obj{{"show", true}, {"formatter", "{b}"}, {"position", "top"}}}, {"data", points}}})
}

// wordsOn is what is written at m's gap in the series s: its words after
// the series' name, once where they open with it, or the name alone.
func (m gapMark) wordsOn(s obj) string {
	name := keyOf(s, "name").(string)
	switch {
	case m.label == "":
		return name
	case opensWith(m.label, name):
		return m.label
	}
	return name + ": " + m.label
}

// opensWith is whether words begin with name, in any case, as a word of
// its own: West in West: no figure, and not in Western.
func opensWith(words, name string) bool {
	if len(words) < len(name) || !strings.EqualFold(words[:len(name)], name) {
		return false
	}
	next, _ := utf8.DecodeRuneInString(words[len(name):])
	return !unicode.IsLetter(next) && !unicode.IsDigit(next)
}

// withMarks is the series s with the marks at on it, their names written
// when named. A line's name is over its top end, above the plot. In a
// panel of --split's it is beside the line, inside: over it is where
// the panel's own name is. So it is for a line where the axis begins,
// first, when the y axis stands there (a line's, or dates'): over it,
// the name hung over the axis's top number. Beside a line that is there
// already, --target's at a number, each of these carries its own style.
func (p csvPlot) withMarks(s obj, at []placed, first stand, named bool) obj {
	s = slices.Clone(s)
	line := obj{{"color", markColour}, {"type", "solid"}, {"width", 1}}
	over := "end"
	if p.split {
		over = "insideEndTop"
	}
	was, beside := keyOf(s, "markLine").(obj)
	var lines, bands []any
	slots := false
	// A band's name is over it, clear of the series' line, as a line's
	// is: inside its top, the line ran through it and the server warned
	// (W1202, t420). In a panel it stays inside, under the panel's name.
	bandAt := "insideTop"
	if !p.split {
		bandAt = "top"
	}
	for _, m := range at {
		item := obj{{"xAxis", m.from.x}}
		if m.label != "" {
			item = append(obj{{"name", m.label}}, item...)
		}
		if band, slot, ok := p.markBand(m, item, named, bandAt); ok {
			bands, slots = append(bands, band), slots || slot
			continue
		}
		if label := p.lineLabel(m, first, named, beside, over); label != nil {
			item = append(item, kv{"label", label})
		}
		if beside {
			item = append(item, kv{"lineStyle", line})
		}
		lines = append(lines, item)
	}
	switch {
	case len(lines) == 0:
	case beside:
		s = setKey(s, "markLine", setKey(was, "data", slices.Concat(keyOf(was, "data").([]any), lines)))
	case p.kind == "line" || p.kind == "candlestick":
		// Under the line, z 1 to its 3, not through the peak it
		// explains (t176, t208), nor down a candle's middle, over its
		// wick (t420); not under an area's fill, which hides it, nor a
		// bar's.
		s = append(s, kv{"markLine", obj{{"silent", true}, {"symbol", "none"}, {"z", 1}, {"lineStyle", line}, {"label", markName(named, over)}, {"data", lines}}})
	default:
		s = append(s, kv{"markLine", obj{{"silent", true}, {"symbol", "none"}, {"lineStyle", line}, {"label", markName(named, over)}, {"data", lines}}})
	}
	if len(bands) > 0 {
		// A place's band is named over it, where its line was; the
		// server reads the markArea's label alone, and a band's name
		// goes over it as well.
		position := bandAt
		if slots {
			position = "top"
		}
		inside := obj{{"show", named}, {"position", position}}
		s = withBands(s, bands, inside)
	}
	return s
}

// markName is a mark's label: its name at position, or none shown.
func markName(shown bool, position string) obj {
	if !shown {
		return obj{{"show", false}}
	}
	return obj{{"formatter", "{b}"}, {"position", position}}
}

// markBand is m, item as a line would draw it, drawn as a band: one of
// its own, or a line's where numbers are written at each place along x
// (numbered), the stretch of its place, a slot; with its name a row up
// where markRows put it there. Not ok for a line.
func (p csvPlot) markBand(m placed, item obj, named bool, bandAt string) (band []any, slot, ok bool) {
	if m.band {
		if m.row > 0 {
			item = append(item, kv{"label", p.distanced(obj{{"show", named}, {"position", bandAt}}, m.row)})
		}
		return []any{item, obj{{"xAxis", m.to.x}}}, false, true
	}
	if !p.numbered() {
		return nil, false, false
	}
	from, to, ok := p.slot(m.from)
	if !ok {
		return nil, false, false
	}
	band = slotBand(m, from, to)
	if m.row > 0 {
		band[0] = append(band[0].(obj), kv{"label", p.distanced(obj{{"show", named}, {"position", "top"}}, m.row)})
	}
	return band, true, true
}

// lineLabel is the label of m's line where it is not the series' own
// (named, at over), nil where it is: none for a line with no name, as
// the server writes where it stands, a date in milliseconds; down the
// line at the axis's start, first; its own where the line is beside
// --target's, in a panel or at a panel's end (m.end); and a row up
// where markRows put it there. Where numbers are written at each place
// along x, the series' own.
func (p csvPlot) lineLabel(m placed, first stand, named, beside bool, over string) obj {
	// A comment of a panel's name is written in it, the first or not
	// (t348); its words at the end of its line clear of the panel's own
	// lines.
	shown := named || p.markPanel(m.mark) >= 0
	switch {
	case p.numbered():
		return nil
	case m.label == "":
		return obj{{"show", false}}
	case m.from.order == first.order && (p.timeAxis() || lineKind(p.kind)):
		return markName(shown, "insideEndBottom")
	case beside || shown != named || m.end != "":
		label := markName(shown, cmp.Or(m.end, over))
		if shown && !named {
			// Over the series' own, which shows none.
			label = append(obj{{"show", true}}, label...)
		}
		return p.distanced(label, m.row)
	case m.row > 0:
		return p.distanced(markName(shown, over), m.row)
	}
	return nil
}

// withBands is s with --mark's bands, under label: a markArea of their
// own, or added to one s has, --limit's band between its two numbers,
// each band with its colour and name, as --target's stretches are. A
// second markArea of --mark's took the place of --limit's, which went
// undrawn, and its red stretches with it (t315).
func withBands(s obj, bands []any, label obj) obj {
	area, held := keyOf(s, "markArea").(obj)
	if !held {
		return append(s, kv{"markArea", obj{{"silent", true}, {"itemStyle", obj{{"color", markBand}}}, {"label", label}, {"data", bands}}})
	}
	own := make([]any, len(bands))
	for n, b := range bands {
		pair := slices.Clone(b.([]any))
		pair[0] = append(slices.Clone(pair[0].(obj)), kv{"itemStyle", obj{{"color", markBand}}})
		if index(pair[0].(obj), "label") < 0 {
			pair[0] = append(pair[0].(obj), kv{"label", label})
		}
		own[n] = pair
	}
	was, _ := keyOf(area, "data").([]any)
	return setKey(s, "markArea", setKey(area, "data", slices.Concat(was, own)))
}

// numbered is whether p writes a number at each place along x, each
// bar's (--labels) or each point's (--labels all): a mark's line there
// ran through them, drawn over them, and the server warned (t168).
func (p csvPlot) numbered() bool {
	return p.labels && (p.kind == "bar" || p.kind == "stacked-bars") || p.everyPoint && lineKind(p.kind)
}

// slot is the stretch along x of the bar or point a mark at at falls
// in, between it and half the way to each one beside it, which the
// server shades under the numbers where a line would have crossed them:
// on an axis of names, the name's (the server spans a bar's whole
// place); on a time axis, its dates, the nearest row's, or under
// --every the period's the date is in. The first row's runs from the
// grid's left edge and the last's to its right, nil: the server cuts a
// band at the first and last dates, through the bars there. On an axis
// of numbers as on one of dates: from 16 to 16, a band was nothing
// (t571). Not ok where there is but one row.
func (p csvPlot) slot(at stand) (from, to any, ok bool) {
	switch {
	case p.valueX():
		return p.numberSlot(at)
	case !p.timeAxis():
		return at.x, at.x, true
	}
	var dates []int64
	for _, row := range p.t.rows {
		if ms, ok := p.t.when(strings.TrimSpace(row[p.xi])); ok {
			dates = append(dates, ms)
		}
	}
	slices.Sort(dates)
	dates = slices.Compact(dates)
	if len(dates) < 2 {
		return nil, nil, false
	}
	// The row the mark is in: the period's, which starts at or before
	// it, or the nearest.
	n, _ := slices.BinarySearch(dates, at.order)
	switch {
	case n == len(dates) || n > 0 && dates[n] != at.order && (p.periods || at.order-dates[n-1] < dates[n]-at.order):
		n--
	}
	if n > 0 {
		from = (dates[n-1] + dates[n]) / 2
	}
	if n < len(dates)-1 {
		to = (dates[n] + dates[n+1]) / 2
	}
	return from, to, true
}

// numberSlot is slot on an axis of numbers: at's, or the nearest row's.
func (p csvPlot) numberSlot(at stand) (from, to any, ok bool) {
	var xs []float64
	for _, x := range p.standings() {
		xs = append(xs, x.(float64))
	}
	slices.Sort(xs)
	xs = slices.Compact(xs)
	x, isNumber := at.x.(float64)
	if len(xs) < 2 || !isNumber {
		return nil, nil, false
	}
	n, _ := slices.BinarySearch(xs, x)
	if n == len(xs) || n > 0 && xs[n] != x && x-xs[n-1] < xs[n]-x {
		n--
	}
	if n > 0 {
		from = (xs[n-1] + xs[n]) / 2
	}
	if n < len(xs)-1 {
		to = (xs[n] + xs[n+1]) / 2
	}
	return from, to, true
}

// slotBand is the band that marks m over the place from to to, an end
// nil at the grid's edge.
func slotBand(m placed, from, to any) []any {
	ends := []any{obj{}, obj{}}
	for n, at := range []any{from, to} {
		if at != nil {
			ends[n] = obj{{"xAxis", at}}
		}
	}
	if m.label != "" {
		ends[0] = append(obj{{"name", m.label}}, ends[0].(obj)...)
	}
	return ends
}
