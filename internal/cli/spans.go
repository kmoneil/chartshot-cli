package cli

import (
	"cmp"
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/kmoneil/chartshot-cli/internal/report"
)

// --type range (t515): each row a span from one column to another, on a
// line of its own under its name. Two columns of dates are a plan's
// tasks, a bar from each one's start to its end along a time axis; two
// of numbers a before and an after, a dot at each and a line between. A
// table of tasks, starts and ends has no column of numbers, and csv drew
// nothing of it: it is a plan now with no --type given (planned).

// rangeKind is the name --type takes, the server's for the series.
const rangeKind = "range"

const (
	// spanStep is the pixels a row takes: a bar of 12 to 20 and the room
	// between, which a name's line fits in.
	spanStep = 24
	// spanTallest is the height rows are given room to: at 600 wide, the
	// pixels drawn without an account.
	spanTallest = 6000
)

// rangeMistake is what is wrong with the rest for --type range, or "".
func (a csvAsk) rangeMistake() string {
	if a.kind != rangeKind {
		return ""
	}
	for _, f := range []struct {
		given bool
		flag  string
	}{
		{a.count || a.sum || a.mean, "--count, --sum and --mean"}, {a.by != "", "--by"}, {a.every != "", "--every"}, {a.split, "--split"},
		{a.ranges != "" || a.share, "--ranges and --share"}, {len(a.highlight) > 0, "--highlight"}, {a.target != "" || a.limit != "", "--target and --limit"},
		{a.ratio != "", "--ratio"}, {a.sort != "" || a.order != nil, "--sort and --order"}, {a.rolling > 0, "--rolling"},
		{a.low != "" || a.high != "" || a.lowHigh || a.spread != "" || a.points, "--low, --high, --low-high, --spread and --points"},
		{a.top > 0, "--top"}, {a.bounds.given(), "--max and --min"}, {a.log != "", "--log"}, {a.sameScale || a.ownScales || a.across > 0, "--same-scale and --across"},
		{a.totals, "--totals"}, {a.n, "-n"}, {a.window.given(), "--since and --until"}, {len(a.marks) > 0 || a.markFrom != "", "--mark and --mark-from"},
		{a.sides != nil, "--colors"}, {a.rebase != 0 || a.drawdown || a.change || a.before, "--rebase, --drawdown and --change"},
	} {
		if f.given {
			return f.flag + " " + map[bool]string{true: "are", false: "is"}[strings.Contains(f.flag, " and ")] +
				" not a range's: it draws each row from one column to another, a start to an end or a before to an after"
		}
	}
	return ""
}

// planned is a, or a as --type range where no type is given and t is a
// plan: two columns of dates beside its names, -y's or the only ones,
// and no column of numbers, of which csv had nothing to draw. Not where
// anything a range does not take is asked for.
func (a csvAsk) planned(t *csvTable) csvAsk {
	b := a
	b.kind = rangeKind
	if a.kind != "" || b.rangeMistake() != "" {
		return a
	}
	xi, bad := t.xColumn(t.xAsked(b))
	if bad != nil || a.y == "" && slices.ContainsFunc(t.beside(xi), t.numeric) {
		return a
	}
	// A plan with a cell that is no date (TBD) is refused as one, which
	// names the cell.
	if ends, _ := t.spanEnds(xi, a.y); !ends.dates {
		return a
	}
	return b
}

// beside is the columns of t but xi.
func (t *csvTable) beside(xi int) []int {
	var others []int
	for i := range t.header {
		if i != xi {
			others = append(others, i)
		}
	}
	return others
}

// dated is whether column i is one of dates: every cell a date or a gap,
// one at least a date; and mostly whether half of those not gaps are.
// Whole numbers are not, though each may be read as a year, but where
// all are years of 1900 to 2100: 1,200 ms and 1,800 are no years.
func (t *csvTable) dated(i int) (every, mostly bool) {
	dates, others, numbers := 0, 0, t.numeric(i)
	for _, row := range t.rows {
		s := strings.TrimSpace(row[i])
		if t.blank(i, s) {
			continue
		}
		if _, ok := t.when(s); !ok || numbers && (s < "1900" || s > "2100") {
			others++
			continue
		}
		dates++
	}
	if numbers && others > 0 {
		return false, false
	}
	return dates > 0 && others == 0, dates > 0 && dates >= others
}

// ofDates is whether every cell of column i is a date or a gap (dated).
func (t *csvTable) ofDates(i int) bool {
	every, _ := t.dated(i)
	return every
}

// blank is whether s, a cell of column i, holds nothing: an empty cell,
// or one written as a gap is (n/a, -).
func (t *csvTable) blank(i int, s string) bool {
	_, gap, ok := t.cell(i, s)
	return ok && gap
}

// planNames is the header of a plan's names where its first column is a
// date's and not the names': start, end, task. "" for the first column.
func (t *csvTable) planNames() string {
	if !t.ofDates(0) || !slices.ContainsFunc(t.beside(0), t.ofDates) {
		return ""
	}
	for _, i := range t.beside(0) {
		if !t.ofDates(i) && !t.numeric(i) {
			return t.header[i]
		}
	}
	return ""
}

// spanEnds is the two columns a range runs between, and whether they are
// dates, or most of their cells are.
type spanEnds struct {
	from, to int
	dates    bool
}

// spanEnds is the columns t's rows run between: the two -y names, in its
// order, or with no -y the only two of dates beside x, or of numbers
// where none is of dates. Refused for a cell that is no date, it says
// they are dates still.
func (t *csvTable) spanEnds(xi int, y string) (spanEnds, *report.Report) {
	pick := t.endsNamed
	if y == "" {
		pick = t.endsAlone
	}
	ends, bad := pick(xi, y)
	if bad != nil {
		return spanEnds{}, bad
	}
	from, to := ends[0], ends[1]
	switch {
	case t.ofDates(from) && t.ofDates(to):
		return spanEnds{from, to, true}, nil
	case t.numeric(from) && t.numeric(to):
		return spanEnds{from, to, false}, nil
	}
	_, starts := t.dated(from)
	_, stops := t.dated(to)
	return spanEnds{from, to, starts && stops}, t.notEnds(from, to, starts || stops)
}

// endsAlone is the only two columns of dates beside xi, or of numbers
// where none is of dates.
func (t *csvTable) endsAlone(xi int, _ string) ([]int, *report.Report) {
	var dates, numbers []int
	for _, i := range t.beside(xi) {
		if _, mostly := t.dated(i); mostly {
			dates = append(dates, i)
		} else if t.numeric(i) {
			numbers = append(numbers, i)
		}
	}
	if len(dates) == 0 {
		dates = numbers
	}
	if len(dates) != 2 {
		return nil, csvUsage("a range runs from one column to another, two of dates or two of numbers, and %s has %s: -y names the two, -y start,end", t.shown, t.endsFound(dates))
	}
	return dates, nil
}

// endsNamed is the two columns -y names, in its order.
func (t *csvTable) endsNamed(xi int, y string) ([]int, *report.Report) {
	var ends []int
	for _, name := range splitList(y) {
		i, bad := t.column("-y", strings.TrimSpace(name))
		switch {
		case bad != nil:
			return nil, bad
		case i == xi:
			return nil, csvUsage("-y names %s, which is the column of names", t.header[i])
		case slices.Contains(ends, i):
			return nil, csvUsage("-y names %s twice", t.header[i])
		}
		ends = append(ends, i)
	}
	if len(ends) != 2 {
		return nil, csvUsage("a range runs from one column to another, and -y names %d: -y start,end", len(ends))
	}
	return ends, nil
}

// endsFound is what t has in place of a range's two columns, as a
// refusal says it.
func (t *csvTable) endsFound(ends []int) string {
	if len(ends) == 0 {
		return "none beside its names"
	}
	names := make([]string, len(ends))
	for n, i := range ends {
		names[n] = t.header[i]
	}
	return fmt.Sprintf("%d, %s", len(ends), listed(names))
}

// notEnds is the report of two columns that are not both dates or both
// numbers: the first cell that is not as the rest are, a date where
// dates says they are, or what each is.
func (t *csvTable) notEnds(from, to int, dates bool) *report.Report {
	for _, i := range []int{from, to} {
		if t.ofDates(i) || t.numeric(i) {
			continue
		}
		if !dates {
			return notNumbers(t, i)
		}
		for r, row := range t.rows {
			s := strings.TrimSpace(row[i])
			if _, ok := t.when(s); !ok && !t.blank(i, s) {
				return invalidCSV(fmt.Sprintf("%s, line %d: %s is %q, not a date", t.shown, t.lines[r], t.header[i], s),
					"write it as 2026-01-31, or leave the cell empty where there is none yet")
			}
		}
	}
	of := func(i int) string {
		return t.header[i] + " holds " + map[bool]string{true: "dates", false: "numbers"}[t.ofDates(i)]
	}
	return csvUsage("a range runs from a date to a date, or a number to a number, and %s where %s", of(from), of(to))
}

// spans is the rows of a range as they are drawn: each one's name, and
// its two ends, milliseconds or numbers, nil for a blank; and what
// stderr says of the ones not drawn as the rest are.
type spans struct {
	names []string
	ends  []compact
	notes []string
	// stamps is each date of the rows, for their axis.
	stamps [][]string
}

// spans reads t's rows as a range between ends, named names.
func (t *csvTable) spans(ends spanEnds, names []string) (spans, *report.Report) {
	s := spans{names: names}
	var blank []string
	var backwards []int
	for r, row := range t.rows {
		pair := compact{nil, nil}
		for k, i := range []int{ends.from, ends.to} {
			cell := strings.TrimSpace(row[i])
			switch {
			case t.blank(i, cell):
			case ends.dates:
				ms, _ := t.when(cell)
				pair[k], s.stamps = ms, append(s.stamps, []string{cell})
			default:
				pair[k] = t.value(i, cell)
			}
		}
		s.ends = append(s.ends, pair)
		from, started := pair[0].(int64)
		to, ended := pair[1].(int64)
		switch {
		case pair[0] == nil || pair[1] == nil:
			blank = append(blank, names[r])
		case started && ended && to < from:
			backwards = append(backwards, t.lines[r])
		}
	}
	if len(blank) == len(t.rows) {
		return s, invalidCSV(fmt.Sprintf("%s has no row with both a %s and a %s", t.shown, t.header[ends.from], t.header[ends.to]), "-y names the two columns each row runs between")
	}
	if n := len(blank); n > 0 {
		how := map[bool]string{true: "with no bar", false: "as one dot, or none"}[ends.dates]
		said := listed(blank[:min(n, 5)])
		if n > 5 {
			said = fmt.Sprintf("%s and %d more", strings.Join(blank[:5], ", "), n-5)
		}
		s.notes = append(s.notes, doubt(fmt.Sprintf("%d %s with no %s or no %s %s drawn %s: %s",
			n, plural(n, "row", "rows"), t.header[ends.from], t.header[ends.to], plural(n, "is", "are"), how, said)))
	}
	if len(backwards) > 0 {
		s.notes = append(s.notes, doubt(fmt.Sprintf("%s before %s on %s: -y names the start first", t.header[ends.to], t.header[ends.from],
			plural(len(backwards), "line "+lineList(backwards), "lines "+lineList(backwards)))))
	}
	return s, nil
}

// span is the option that draws t's rows from one column to another.
func (t *csvTable) span(xi int, ask csvAsk, around string, readNotes []string) report.Report {
	ends, bad := t.spanEnds(xi, ask.y)
	if bad != nil {
		return *bad
	}
	ys := []int{ends.from, ends.to}
	left := t.numbersLeft(xi, ends)
	t, bad = t.renamed(xi, ys, ask.name)
	if bad != nil {
		return *bad
	}
	t.lang, t.typedUnit = ask.locale(), strings.Contains(ask.unit, "{value}")
	var unitNotes []string
	if !ends.dates {
		unitNotes = append(t.numberNotes(ys), nonEmpty([]string{t.unitNote(ys, rangeKind, false)})...)
		var more []string
		if t, more, bad = t.withUnits(ys, ask, false); bad != nil {
			return *bad
		}
		unitNotes = append(unitNotes, more...)
	}
	p := csvPlot{t: t, xi: xi, ys: ys, kind: rangeKind, xKind: t.xKind(xi), title: ask.title, subtitle: ask.subtitle, labels: ask.labels,
		locale: ask.locale(), fromZero: ask.fromZero, sized: ask.slideSized(), given: ask.givenHeight(), slide: ask.slide, wide: ask.givenWidth(), cells: ask.cells}
	rows, bad := t.spans(ends, p.plainNames())
	if bad != nil {
		return *bad
	}
	o, tall, notes := p.spanOption(rows, ends.dates)
	o = withDescription(o, ledByTitle(ask.title, p.spansSaid(rows, ends.dates)))
	o, laid, bad := dressed(o, ask)
	if bad != nil {
		return *bad
	}
	ask.stack = tall
	how := "a dot at its %s and one at its %s, a line between"
	if ends.dates {
		how = "a bar from its %s to its %s, along the dates"
	}
	summary := fmt.Sprintf("range of %d %s by %s, each "+how, len(t.rows), plural(len(t.rows), "row", "rows"), t.header[xi], t.header[ends.from], t.header[ends.to])
	text := format(o)
	notes = slices.Concat([]string{summary}, nonEmpty([]string{around}), readNotes, unitNotes, rows.notes, nonEmpty([]string{left}), notes, laid,
		ask.slideNotes(tall), ask.sizeNote(text, "labels", false, 1))
	notes, aside := csvAside(notes, 1)
	return ask.carry(report.Report{Option: json.RawMessage(text), Text: text, Aside: aside, Notes: notes}, tall)
}

// numbersLeft says which columns of numbers a range leaves out, drawing
// its two ends alone; "" for none.
func (t *csvTable) numbersLeft(xi int, ends spanEnds) string {
	var names []string
	for _, i := range t.beside(xi) {
		if i != ends.from && i != ends.to && t.numeric(i) {
			names = append(names, t.header[i])
		}
	}
	if len(names) == 0 {
		return ""
	}
	return fmt.Sprintf("%s %s not drawn: a range draws its two ends alone", listed(names), plural(len(names), "is", "are"))
}

// spanOption is the option of rows as spans: the names up the side, the
// first at the top as the file reads, and the dates or the numbers along
// the bottom; the height the rows need where it is more than the
// image's, else 0; and its notes.
func (p csvPlot) spanOption(rows spans, dates bool) (obj, int, []string) {
	names := []string{p.t.header[p.ys[0]], p.t.header[p.ys[1]]}
	size := 12 * p.textScale()
	series := obj{{"type", "range"}, {"from", obj{{"name", names[0]}}}, {"to", obj{{"name", names[1]}}}}
	var along, label obj
	var notes, legend []string
	// room is the widest label past a span's end, 0 with no --labels, and
	// margin the names' from the axis.
	room, margin := 0, 8
	if dates {
		d := p.datesAlong(rows)
		along = d.dateAxis()
		format, sample := d.spanFormat()
		label = obj{{"show", true}, {"position", "right"}, {"formatter", "{@from:" + format + "} – {@to:" + format + "}"}}
		room = int(textWidth(sample+" – "+sample, size)*1.1) + 8
		series = append(series, kv{"barMaxWidth", 20}, kv{"itemStyle", obj{{"borderRadius", 4}}})
	} else {
		legend = names
		// Dots are no lengths from 0, as a line's points are none.
		line := p
		line.kind = "line"
		unit, _ := p.t.axisUnit(p.ys...)
		var about bool
		along, about = line.offZeroed(p.t.withUnit(obj{{"type", "value"}}, unit), p.ys)
		if about {
			notes = append(notes, "the axis runs about the numbers, not from 0: --from-zero draws it from 0")
		}
		label = obj{{"show", true}, {"formatter", strings.Replace(p.t.axisTemplate(cmp.Or(unit, "{value}")), "{value}", "{c:,}", 1)}}
		// No more than a quarter of the chart: 1e308 has 309 figures.
		chars := min(p.t.labelChars(p.ys)+p.t.unitChars(p.ys), p.canvasWidth()/28)
		room = int(textWidth(strings.Repeat("0", chars), size)) + 12
		if p.labels && p.lowNearNames(room, about) {
			margin += room
		}
		series = append(series, kv{"shape", "dot"}, kv{"symbolSize", 12})
	}
	if !p.labels {
		room = 0
	}
	o := p.frame(legend, p.title, max(24, room+8))
	side, cut := p.sideNames(rows.names, size)
	o = append(o, kv{"xAxis", along},
		kv{"yAxis", obj{{"type", "category"}, {"inverse", true}, {"axisTick", obj{{"show", false}}}, {"axisLabel", obj{{"margin", margin}}}, {"data", anys(side)}}})
	if p.labels {
		if p.slide {
			label = append(label, kv{"fontSize", slideLabel})
		}
		series = append(series, kv{"label", label})
	}
	grid := keyOf(o, "grid").(obj)
	tall, more := p.spanTall(len(rows.names), keyOf(grid, "top").(int)+keyOf(grid, "bottom").(int))
	data := make([]any, len(rows.ends))
	for r, pair := range rows.ends {
		data[r] = pair
	}
	return append(o, kv{"series", []any{append(series, kv{"data", data})}}), tall, slices.Concat(notes, cut, more)
}

// lowNearNames is whether the least of the numbers drawn, whose label
// stands left of its dot, may reach room pixels past the plot's left and
// over the names there: on an axis about the numbers or one with some
// under 0, and else where it lies within room of 0.
func (p csvPlot) lowNearNames(room int, about bool) bool {
	least, most := math.Inf(1), math.Inf(-1)
	for _, i := range p.ys {
		for _, row := range p.t.rows {
			if v, gap, ok := p.t.cell(i, row[i]); ok && !gap {
				least, most = min(least, v), max(most, v)
			}
		}
	}
	// Half the canvas is a plot narrower than any drawn here.
	return about || least < 0 || least/max(most, 1e-300)*float64(p.canvasWidth())/2 < float64(room)
}

// datesAlong is p's dates, both ends of every row, as a plot of one
// column of them: what a time axis is laid out by.
func (p csvPlot) datesAlong(rows spans) csvPlot {
	t := *p.t
	t.header, t.rows, t.numbers = []string{""}, rows.stamps, nil
	d := p
	d.t, d.xi, d.ys, d.kind, d.xKind = &t, 0, nil, "line", "dates"
	return d
}

// spanFormat is the format a span's dates are labelled in, by the finest
// part they are written to, and one so written, for its width: a year, a
// month, a day, or a time, with its day where they are of more than one.
func (p csvPlot) spanFormat() (format, sample string) {
	const day = 24 * time.Hour
	first, last := span(p.t.stamps(p.xi))
	step := p.t.dateStep(p.xi)
	dayMonth := "d MMM"
	if l := strings.ToLower(strings.TrimSpace(p.locale)); l == "ja" || l == "zh" {
		dayMonth = "MMMd日"
	}
	switch {
	case step >= 365*day:
		return "yyyy", "2026"
	case step >= 28*day && first.Year() == last.Year():
		return "MMM", "May"
	case step >= 28*day:
		return "MMM yyyy", "May 2026"
	case step >= day:
		return dayMonth, "28 May"
	case first.YearDay() == last.YearDay() && first.Year() == last.Year():
		return "HH:mm", "09:30"
	}
	return dayMonth + " HH:mm", "28 May 09:30"
}

// sideNames is the names up the side, a range's or lying bars', cut
// short past two fifths of the chart, and the note that says so: a name
// of 140 letters took the whole width, and no row was drawn. The server
// cuts none of an axis's.
func (p csvPlot) sideNames(names []string, size float64) ([]string, []string) {
	most := float64(p.canvasWidth()) * 2 / 5
	out, long := names, 0
	for r, n := range names {
		if textWidth(n, size) <= most {
			continue
		}
		if long == 0 {
			out = slices.Clone(names)
		}
		long++
		out[r] = cutToWidth(oneLine(n), most, size)
	}
	if long == 0 {
		return out, nil
	}
	return out, []string{fmt.Sprintf("%d %s of %s %s past two fifths of the chart and %s cut short: a larger -w has more room", long, plural(long, "name", "names"),
		p.t.header[p.xi], plural(long, "runs", "run"), plural(long, "is", "are"))}
}

// cutToWidth is as much of s as fits in most pixels in text size px
// high, and an ellipsis.
func cutToWidth(s string, most, size float64) string {
	at := textWidth("…", size)
	for i, r := range s {
		if at += textWidth(string(r), size); at > most {
			return strings.TrimSpace(s[:i]) + "…"
		}
	}
	return s
}

// spanTall is the height rows need, with around the pixels above and
// under them, where it is more than the image's, else 0; and what stderr
// says of it.
func (p csvPlot) spanTall(rows, around int) (int, []string) {
	need, usual := around+int(float64(rows*spanStep)*p.textScale()), 400
	if p.slide {
		usual = 450
	}
	if need <= usual {
		return 0, nil
	}
	tall := min(need, spanTallest)
	note := tallNote(fmt.Sprintf("%d rows", rows), "for each row", tall, tall, p.given == 0, p.given)
	if need > spanTallest && p.given == 0 {
		note = fmt.Sprintf("%d rows: laid out %d high, which has room for %d: draw fewer", rows, tall, (tall-around)/spanStep)
	}
	return tall, nonEmpty([]string{note})
}

// spansSaid is a description of rows: how many, the dates they run over
// or not, and the longest, its ends named.
func (p csvPlot) spansSaid(rows spans, dates bool) string {
	t := p.t
	lead := fmt.Sprintf("%s of %s to %s by %s, %d %s", kindNames[rangeKind], t.header[p.ys[0]], t.header[p.ys[1]], t.header[p.xi],
		len(rows.names), plural(len(rows.names), "row", "rows"))
	at, longest := -1, -1.0
	for r, pair := range rows.ends {
		if from, to, ok := spanOf(pair); ok && math.Abs(to-from) > longest {
			at, longest = r, math.Abs(to-from)
		}
	}
	said := func(k int) string { return p.numberSaid(p.ys[k], rows.ends[at][k].(float64)) }
	word := "widest"
	if dates {
		word = "longest"
		d := p.datesAlong(rows)
		first, last := span(d.t.stamps(0))
		lead += ", " + datesName(first, last, p.locale)
		said = func(k int) string {
			return daySaid(time.UnixMilli(rows.ends[at][k].(int64)).In(t.zone()), p.locale)
		}
	}
	if at < 0 {
		return altFitted(lead+".", nil)
	}
	return altFitted(fmt.Sprintf("%s: the %s %s, %s to %s.", lead, word, oneLine(rows.names[at]), said(0), said(1)), nil)
}

// spanOf is a row's two ends as numbers, false where either is blank.
func spanOf(pair compact) (from, to float64, ok bool) {
	var ends [2]float64
	for k, v := range pair {
		switch v := v.(type) {
		case int64:
			ends[k] = float64(v)
		case float64:
			ends[k] = v
		default:
			return 0, 0, false
		}
	}
	return ends[0], ends[1], true
}
