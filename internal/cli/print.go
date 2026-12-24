package cli

import (
	"cmp"
	"encoding/json"
	"fmt"
	"math"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/kmoneil/chartshot-cli/internal/report"
)

// printRows is how many rows --print writes of a table at most, half
// from its start and half from its end: a year of hours is read by its
// summary, and --json has each row.
const printRows = 200

// printedTable is what a chart csv made draws, as a table: a row for
// each place along x, a column a series. It is read from the option
// itself, so it is what is drawn whatever made it: columns as they
// stand, rows counted or averaged, periods, a share of another column.
type printedTable struct {
	x    string
	cols []string
	rows []printedRow
	// shares is whether its numbers are a likert's, each a share of its
	// row, which a column's sum, mean, first and last are not of (t302);
	// dates whether its cells are a plan's dates, which have none (t515).
	shares, dates bool
}

type printedRow struct {
	label string
	// at orders the rows of a time or a number axis; cells holds each
	// column's number as it is written, "" for none.
	at    float64
	cells []string
}

// printMistake is what is wrong with --print as it was asked for, or "".
func printMistake(kind, out, dir string, drawn bool) string {
	switch {
	case drawn || out != "" || dir != "":
		return "--print writes the table a chart would draw on stdout, and draws and writes nothing: leave out -o, -d, --txt and --ansi"
	case kind == "number":
		return "--print reads a chart's series, and a number tile has one number, which its stderr says"
	}
	return ""
}

// printedX is what the table's first column is headed: the column
// along x, -x's or the file's first; a likert's questions, or the
// groups --by puts them in; a treemap's boxes' paths, which are not its
// first column's where its sizes are.
func printedX(kind, by, x, first string) string {
	switch kind {
	case "likert":
		return cmp.Or(by, "question")
	case "treemap":
		return cmp.Or(x, "path")
	case rocKind:
		return "false positive rate"
	case prKind:
		return "recall"
	}
	return cmp.Or(x, first)
}

// printed is csv's rep with the table of the option it made in place of
// the option: stdout's text, and --json's table.
func printed(rep report.Report, x string) report.Report {
	if rep.Error != nil {
		return rep
	}
	f, bad := asBody([]byte(rep.Text), "csv's option")
	if bad != nil {
		return *bad
	}
	o, _ := orderedObject(f.option)
	// Its times on the clock the file carries, as the axis labels them
	// (t323).
	loc, _ := zoneNamed(f.set.timeZone)
	if loc == nil {
		loc = time.UTC
	}
	t := drawnTable(o, x, loc)
	rep.Option, rep.Settings, rep.Files = nil, nil, nil
	rep.Text = report.Lines(t.text())
	rep.Table = t.report()
	return rep
}

// drawnTable is the table the option o draws, x naming what lies along
// it, its times written on loc's clock.
func drawnTable(o obj, x string, loc *time.Location) printedTable {
	b := &tableBuilder{t: printedTable{x: x}, rowAt: map[rowKey]int{}, loc: loc}
	all := anyList(keyOf(o, "series"))
	b.heads = panelHeads(o, all)
	for n, s := range all {
		s := objOf(s)
		b.seen = map[string]int{}
		// Before drawnFor: a band's foot is like its width where each
		// low is the width over it.
		if of, ok := bandOf(s); ok {
			b.band(o, all, of, n)
			continue
		}
		if stack, _ := keyOf(s, "stack").(string); strings.HasPrefix(stack, rangeStack) {
			b.floating(o, all, n)
			continue
		}
		if drawnFor(s, all, n) {
			continue
		}
		switch kind, _ := keyOf(s, "type").(string); kind {
		case "sankey":
			b.flows(s)
		case "treemap":
			b.boxes(s)
		case "parallel":
			b.lines(o, s)
		case rangeKind:
			b.spans(o, s)
		case "heatmap":
			if keyOf(s, "coordinateSystem") == "calendar" {
				b.days(s)
				continue
			}
			b.cells(o, s)
		case "candlestick":
			b.candles(o, s)
		case "scatter":
			if _, named := keyOf(s, "name").(string); !named {
				s = setKey(s, "name", b.dotsName(all, n))
			}
			b.series(o, s, n)
			b.whiskers(o, s, all, n)
		default:
			b.series(o, s, n)
			b.whiskers(o, s, all, n)
		}
	}
	t := b.t
	if b.ordered {
		slices.SortStableFunc(t.rows, func(a, b printedRow) int { return cmp.Compare(a.at, b.at) })
	}
	if b.timed {
		t.rows = toTheSecond(byPeriod(t.rows, loc), loc)
	}
	for i := range t.rows {
		t.rows[i].label = oneLine(t.rows[i].label)
	}
	for i := range t.rows {
		for len(t.rows[i].cells) < len(t.cols) {
			t.rows[i].cells = append(t.rows[i].cells, "")
		}
	}
	t.cols, t.rows = inLegendOrder(o, t.cols, t.rows)
	return t
}

// tableBuilder puts a chart's series into a table, a series at a time.
type tableBuilder struct {
	t printedTable
	// loc is the clock its times are written on.
	loc *time.Location
	// rowAt is the row of each coming of a label, and seen how many
	// times a label has come in the series being put. A row is a point
	// drawn, not a label: a name twice along x, a slice's name twice,
	// two points at one x or a date on two lines are two rows, as two
	// are drawn, and the second of one series lies in the row of the
	// second of the next. Keyed by the label alone, the later was
	// written over the earlier, and four bars printed as two rows with
	// the sum of two (t263).
	rowAt map[rowKey]int
	seen  map[string]int
	// ordered is whether a point gave its own place along x, a time or a
	// number, by which the rows are then put in order; timed, a time.
	ordered, timed bool
	// heads is each series' column head where its panel's name is in it
	// (panelHeads), or nil.
	heads []string
	// heatCols is where the first heatmap's columns begin, those of the
	// next on the same axes too, and heated whether one was put: a
	// dependency matrix's edges and its cycle's are one grid (t373).
	heatCols int
	heated   bool
}

// rowKey is a row's label, and which coming of it the row is, from 0.
type rowKey struct {
	label string
	nth   int
}

// next is which coming of label this one is, from 0, in the series
// being put.
func (b *tableBuilder) next(label string) int {
	n := b.seen[label]
	b.seen[label] = n + 1
	return n
}

// put writes a cell: the row of a label's nth coming, made where there
// is none yet, and a column.
func (b *tableBuilder) put(label string, nth int, at float64, col int, cell string) {
	key := rowKey{label, nth}
	i, ok := b.rowAt[key]
	if !ok {
		i = len(b.t.rows)
		b.rowAt[key] = i
		b.t.rows = append(b.t.rows, printedRow{label: label, at: at})
	}
	for len(b.t.rows[i].cells) <= col {
		b.t.rows[i].cells = append(b.t.rows[i].cells, "")
	}
	b.t.rows[i].cells[col] = cell
}

// held is what the table holds so far for a label's nth coming and a
// column, "".
func (b *tableBuilder) held(label string, nth, col int) string {
	if i, ok := b.rowAt[rowKey{label, nth}]; ok && col < len(b.t.rows[i].cells) {
		return b.t.rows[i].cells[col]
	}
	return ""
}

// A series' lows and highs (--low-high's, --low and --high's) print as
// two columns of their own after it, named for it: temp low, temp high.
// The band about a line is two series stacked, the low and the width
// over it, and printed as they are they were series 2 and series 3, a
// width where the high was; whiskers on bars were not printed (t359).

// bandOf is the place of the series whose band s is half of (lowhigh.go's
// band), and false for any other series.
func bandOf(s obj) (int, bool) {
	stack, _ := keyOf(s, "stack").(string)
	n, err := strconv.Atoi(strings.TrimPrefix(stack, "low-high "))
	return n, err == nil && strings.HasPrefix(stack, "low-high ")
}

// band is the nth series, half of the band about another: its foot, the
// lows, or the width over them, printed as the highs.
func (b *tableBuilder) band(o obj, all []any, of, n int) {
	s := objOf(all[n])
	data := anyList(keyOf(s, "data"))
	end := " low"
	if index(s, "areaStyle") >= 0 && n > 0 {
		end = " high"
		feet := anyList(keyOf(objOf(all[n-1]), "data"))
		highs := make([]any, len(data))
		for k, span := range data {
			if k < len(feet) {
				highs[k] = shifted(feet[k], span)
			}
		}
		data = highs
	}
	b.series(o, obj{{"name", b.extremeName(all, of) + end}, {"type", "line"}, {"data", data}}, n)
}

// shifted is a band's high where its foot is low and its width span,
// each a number or a pair of x and number; nil where either is none.
func shifted(low, span any) any {
	lp, sp := anyList(low), anyList(span)
	if len(lp) == 2 && len(sp) == 2 {
		if v := shifted(lp[1], sp[1]); v != nil {
			return []any{lp[0], v}
		}
		return nil
	}
	l, errL := strconv.ParseFloat(cellText(low), 64)
	w, errW := strconv.ParseFloat(cellText(span), 64)
	if errL != nil || errW != nil {
		return nil
	}
	return tidy(l + w)
}

// rangeStack begins the stack of a period's bar from its lowest row to
// its highest (floatingBars).
const rangeStack = "range "

// floating is the bars of --low-high alone, the nth series the first of
// their stack: the clear base each stands on, where one has any, and its
// two halves, printed as the lows and the highs. As they are they were
// series 1, the lows, and half a bar's length twice (t554).
func (b *tableBuilder) floating(o obj, all []any, n int) {
	stack := func(n int) any { return keyOf(objOf(all[n]), "stack") }
	if n > 0 && stack(n-1) == stack(n) {
		return
	}
	var base []any
	if keyOf(objOf(all[n]), "name") == nil {
		base = anyList(keyOf(objOf(all[n]), "data"))
		n++
	}
	if n+1 >= len(all) {
		return
	}
	first, second := anyList(keyOf(objOf(all[n]), "data")), anyList(keyOf(objOf(all[n+1]), "data"))
	lows, highs := make([]any, len(first)), make([]any, len(first))
	for k := range min(len(first), len(second)) {
		// From the base to the end of both halves, over 0 or under it;
		// or across 0, a half on either side.
		from, to := valueOf(first[k]), valueOf(second[k])
		if k < len(base) && base[k] != nil {
			from, to = base[k], shifted(shifted(base[k], from), to)
		}
		lows[k], highs[k] = from, to
		if at := numberOf(from); at > numberOf(to) {
			lows[k], highs[k] = to, from
		}
	}
	for _, end := range []struct {
		word string
		data []any
	}{{" low", lows}, {" high", highs}} {
		b.seen = map[string]int{}
		b.series(o, onAxesOf(objOf(all[n]), obj{{"name", b.extremeName(all, n) + end.word}, {"type", "line"}, {"data", end.data}}), n)
	}
}

// numberOf is a point's number, its own or its pair's, and 0 for none.
func numberOf(v any) float64 {
	if pair := anyList(v); len(pair) == 2 {
		v = pair[1]
	}
	n, _ := strconv.ParseFloat(cellText(v), 64)
	return n
}

// onAxesOf is line on the axes s is on.
func onAxesOf(s, line obj) obj {
	for _, k := range []string{"xAxisIndex", "yAxisIndex"} {
		if v := keyOf(s, k); v != nil {
			line = append(line, kv{k, v})
		}
	}
	return line
}

// dotsName is the head of the nth series, --points' dots, which have no
// name: the rows of the series they are over, dots a series in its
// order (withPoints).
func (b *tableBuilder) dotsName(all []any, n int) string {
	before := 0
	for _, s := range all[:n] {
		if s := objOf(s); keyOf(s, "type") == "scatter" && keyOf(s, "name") == nil {
			before++
		}
	}
	for at, s := range all[:n] {
		if _, band := bandOf(objOf(s)); band || keyOf(objOf(s), "name") == nil {
			continue
		}
		if before == 0 {
			return b.extremeName(all, at) + " rows"
		}
		before--
	}
	return "rows"
}

// candles is a candlestick's rows, each its open, high, low and close at
// its date; the option has them open, close, low, high. The open was
// printed as the date, and the close as its number (t554).
func (b *tableBuilder) candles(o, s obj) {
	name, _ := keyOf(s, "name").(string)
	first := len(b.t.cols)
	heads := []string{"open", "high", "low", cmp.Or(name, "close")}
	if name != strings.ToLower(name) {
		heads = []string{"Open", "High", "Low", name}
	}
	b.t.cols = append(b.t.cols, heads...)
	along := placesAlong(o, s)
	for i, e := range anyList(keyOf(s, "data")) {
		four := anyList(valueOf(e))
		label := pointLabel(e, i, along.labels)
		nth := b.next(label)
		for c, at := range []int{0, 3, 2, 1} {
			if at < len(four) {
				b.put(label, nth, float64(i), first+c, cellText(four[at]))
			}
		}
		if len(four) == 0 {
			b.put(label, nth, float64(i), first, "")
		}
	}
}

// whiskers is the nth series' error bars, a low and a high at each
// point, as two columns after its own; nothing for a series with none.
func (b *tableBuilder) whiskers(o, s obj, all []any, n int) {
	ends := anyList(keyOf(objOf(keyOf(s, "errorBar")), "data"))
	if len(ends) == 0 {
		return
	}
	data := anyList(keyOf(s, "data"))
	sideways := placesAlong(o, s).sideways
	for end, word := range []string{" low", " high"} {
		col := make([]any, len(data))
		for k, item := range data {
			if k >= len(ends) {
				break
			}
			pair := anyList(valueOf(ends[k]))
			if len(pair) != 2 {
				continue
			}
			col[k] = pair[end]
			if at := anyList(valueOf(item)); len(at) == 2 {
				col[k] = []any{at[0], pair[end]}
				if sideways {
					col[k] = []any{pair[end], at[1]}
				}
			}
		}
		b.seen = map[string]int{}
		b.series(o, onAxesOf(s, obj{{"name", b.extremeName(all, n) + word}, {"type", "line"}, {"data", col}}), n)
	}
}

// extremeName is what the nth series' lows and highs are named after:
// its column's head.
func (b *tableBuilder) extremeName(all []any, n int) string {
	if n < len(b.heads) && b.heads[n] != "" {
		return b.heads[n]
	}
	return columnName(objOf(all[n]), n, nil)
}

// flows is a sankey's: a row for each flow, from a name to a name.
func (b *tableBuilder) flows(s obj) {
	b.t.x = "flow"
	b.t.cols = append(b.t.cols, "value")
	for _, l := range anyList(keyOf(s, "links")) {
		l := objOf(l)
		flow := fmt.Sprintf("%v → %v", keyOf(l, "source"), keyOf(l, "target"))
		b.put(flow, b.next(flow), 0, len(b.t.cols)-1, cellText(keyOf(l, "value")))
	}
}

// boxes is a treemap's: a row for each box drawn with its size, its path
// the names of the boxes it is in and its own, joined by /. A box named
// as the one it is in holds what of that one is its own.
func (b *tableBuilder) boxes(s obj) {
	b.t.cols = append(b.t.cols, cmp.Or(fmt.Sprint(cmp.Or(keyOf(s, "name"), any(""))), "value"))
	var walk func(items []any, path string)
	walk = func(items []any, path string) {
		for _, item := range items {
			item := objOf(item)
			at := strings.TrimPrefix(path+"/"+fmt.Sprint(keyOf(item, "name")), "/")
			if kids := anyList(keyOf(item, "children")); len(kids) > 0 {
				walk(kids, at)
				continue
			}
			b.put(at, b.next(at), 0, len(b.t.cols)-1, cellText(keyOf(item, "value")))
		}
	}
	walk(anyList(keyOf(s, "data")), "")
}

// days is a calendar's: a row for each day drawn with its number, in
// the order of its days, its years one after the next (t370).
func (b *tableBuilder) days(s obj) {
	col := slices.Index(b.t.cols, fmt.Sprint(keyOf(s, "name")))
	if col < 0 {
		b.t.cols = append(b.t.cols, cmp.Or(fmt.Sprint(cmp.Or(keyOf(s, "name"), any(""))), "value"))
		col = len(b.t.cols) - 1
	}
	for _, e := range anyList(keyOf(s, "data")) {
		if v := anyList(valueOf(e)); len(v) == 2 {
			day := fmt.Sprint(v[0])
			b.put(day, b.next(day), 0, col, cellText(v[1]))
		}
	}
}

// cells is a heatmap's: a row for each label along x, a column for each
// along y; or, with its x axis along the top, as csv draws a file that
// is the grid, a row for each label up the side and a column for each
// along the top, so that the table reads as the chart and the file do.
// Rows along x put the file's rows in its columns: the row cat 9,1
// printed as cat 9 4 under the file's own head, and the sums under it
// were of the file's rows (t362). A row's cells come one a column, so
// its coming is its label's place along its axis, not a count of the
// cells.
func (b *tableBuilder) cells(o, s obj) {
	xs, ys := axisLabels(o, "xAxis", 0), axisLabels(o, "yAxis", 0)
	rows, cols, byRow := xs, ys, keyOf(axisAt(o, "xAxis", 0), "position") == "top"
	if byRow {
		rows, cols = ys, xs
	}
	if onDiagonal(s) {
		// A dependency matrix's names on themselves, drawn faint to read
		// its triangle by: no number of the file's.
		return
	}
	nth, come := make([]int, len(rows)), map[string]int{}
	for i, r := range rows {
		nth[i] = come[r]
		come[r]++
	}
	if !b.heated {
		b.heatCols, b.heated = len(b.t.cols), true
		b.t.cols = append(b.t.cols, cols...)
		// Each row in the axis's order, though its first cell comes
		// later: a dependency matrix's rows are in its order, its cells
		// in the file's.
		for i, r := range rows {
			if _, ok := b.rowAt[rowKey{r, nth[i]}]; !ok {
				b.rowAt[rowKey{r, nth[i]}] = len(b.t.rows)
				b.t.rows = append(b.t.rows, printedRow{label: r})
			}
		}
	}
	first := b.heatCols
	for _, e := range anyList(keyOf(s, "data")) {
		v := anyList(valueOf(e))
		if len(v) < 3 {
			continue
		}
		r, c := placeIn(v[0], xs), placeIn(v[1], ys)
		if byRow {
			r, c = c, r
		}
		if r >= 0 && c >= 0 {
			b.put(rows[r], nth[r], 0, first+c, cellText(v[2]))
		}
	}
}

// lines are a parallel chart's: a row for each line, under its name, and
// a column for each axis, its place on it (t371).
func (b *tableBuilder) lines(o, s obj) {
	first := len(b.t.cols)
	for _, a := range anyList(keyOf(o, "parallelAxis")) {
		b.t.cols = append(b.t.cols, fmt.Sprint(cmp.Or(keyOf(objOf(a), "name"), any(""))))
	}
	for i, e := range anyList(keyOf(s, "data")) {
		name, _ := keyOf(objOf(e), "name").(string)
		if name == "" {
			name = strconv.Itoa(i + 1)
		}
		nth := b.next(name)
		for c, v := range anyList(valueOf(e)) {
			// An axis of names holds a name.
			cell, named := v.(string)
			if !named {
				cell = cellText(v)
			}
			b.put(name, nth, 0, first+c, cell)
		}
	}
}

// spans are a range's: a row for each, under its name up the side, and a
// column for each end, a date or a number (t515).
func (b *tableBuilder) spans(o, s obj) {
	first := len(b.t.cols)
	for _, end := range []string{"from", "to"} {
		name, _ := keyOf(objOf(keyOf(s, end)), "name").(string)
		b.t.cols = append(b.t.cols, cmp.Or(name, end))
	}
	names := anyList(keyOf(objOf(keyOf(o, "yAxis")), "data"))
	timed := keyOf(objOf(keyOf(o, "xAxis")), "type") == "time"
	b.t.dates = timed
	for i, e := range anyList(keyOf(s, "data")) {
		name := strconv.Itoa(i + 1)
		if i < len(names) {
			name = fmt.Sprint(names[i])
		}
		nth := b.next(name)
		for c, v := range anyList(valueOf(e)) {
			cell := cellText(v)
			if ms, err := strconv.ParseFloat(cell, 64); err == nil && timed {
				cell = timeLabel(ms, b.loc)
			}
			b.put(name, nth, 0, first+c, cell)
		}
	}
}

// onDiagonal is whether s is a heatmap of nothing but cells of 0 on its
// diagonal, one name on itself: a dependency matrix's (dependencies).
func onDiagonal(s obj) bool {
	data := anyList(keyOf(s, "data"))
	for _, e := range data {
		v := anyList(valueOf(e))
		if len(v) < 3 || cellText(v[0]) != cellText(v[1]) || cellText(v[2]) != "0" {
			return false
		}
	}
	return len(data) > 0 && (keyOf(s, "name") == "" || keyOf(s, "name") == onItself)
}

// series is the nth series' column: a line's, bars', a scatter's points
// or a pie's slices.
func (b *tableBuilder) series(o, s obj, n int) {
	// A likert's bars are laid about their middle: an answer's share is
	// its bar's length, and the middle answer's two halves are one.
	likert := keyOf(s, "stack") == likertStack
	b.t.shares = b.t.shares || likert
	if likert && keyOf(objOf(keyOf(s, "itemStyle")), "color") == "rgba(0,0,0,0)" {
		// --totals' bars: nothing but a label at each end, the side's
		// total, a column of its own after the answers' (t415).
		b.totals(o, s)
		return
	}
	name, _ := keyOf(s, "name").(string)
	col := slices.Index(b.t.cols, name)
	if !likert || col < 0 {
		head := columnName(s, n, b.t.cols)
		if n < len(b.heads) && b.heads[n] != "" {
			head = b.heads[n]
		}
		b.t.cols = append(b.t.cols, head)
		col = len(b.t.cols) - 1
	}
	if labels, sideways, ok := bandedOn(o, s); ok {
		b.banded(s, labels, sideways, col)
		return
	}
	along := placesAlong(o, s)
	for i, e := range anyList(keyOf(s, "data")) {
		v := valueOf(e)
		if pair := anyList(v); len(pair) >= 2 {
			b.point(pair, along, col)
			continue
		}
		label := pointLabel(e, i, along.labels)
		nth := b.next(label)
		cell := cellText(v)
		if likert {
			cell = shareWith(cell, b.held(label, nth, col))
		}
		b.put(label, nth, float64(i), col, cell)
	}
}

// totals is a likert's --totals series s, a column of each bar's side's
// total, as its label writes it without its %.
func (b *tableBuilder) totals(o, s obj) {
	name, _ := keyOf(s, "name").(string)
	b.t.cols = append(b.t.cols, name)
	col := len(b.t.cols) - 1
	labels := placesAlong(o, s).labels
	for i, e := range anyList(keyOf(s, "data")) {
		text, _ := keyOf(objOf(keyOf(objOf(e), "label")), "formatter").(string)
		label := pointLabel(e, i, labels)
		b.put(label, b.next(label), 0, col, strings.TrimSuffix(text, "%"))
	}
}

// point is a point of its own place, a time, a number or an index of a
// label, and its number there: the place is its second where its bar
// lies along x, whose number was printed as the date, and the date, in
// milliseconds, summed (t554).
func (b *tableBuilder) point(pair []any, along places, col int) {
	place, v := pair[0], pair[1]
	if along.sideways {
		place, v = v, place
	}
	at, _ := strconv.ParseFloat(cellText(place), 64)
	label := cellText(place)
	switch {
	case along.timed:
		label = timeLabel(at, b.loc)
	case at >= 0 && at < float64(len(along.labels)):
		label = along.labels[int(at)]
	}
	b.ordered, b.timed = true, b.timed || along.timed
	b.put(label, b.next(label), at, col, cellText(v))
}

// pointLabel is where the ith point of a series lies along x: its own
// name (a pie's slice), its axis's label, or its place.
func pointLabel(e any, i int, labels []string) string {
	if name, ok := keyOf(objOf(e), "name").(string); ok {
		return name
	}
	if i < len(labels) {
		return labels[i]
	}
	return "row " + strconv.Itoa(i+1)
}

// likertStack is the stack a likert's bars are of, as csv writes it.
const likertStack = "answers"

// shareWith is a likert bar's length, whichever side of the middle it
// lies, added to the length the cell holds already.
func shareWith(cell, held string) string {
	v, err := strconv.ParseFloat(cell, 64)
	if err != nil {
		return held
	}
	h, _ := strconv.ParseFloat(held, 64)
	return rounded(math.Abs(v)+h, 6)
}

// inLegendOrder is a likert's columns and each row's cells in the order
// its legend lists the answers, where the bars are stacked from the
// middle out, and --totals' columns, which the legend leaves out, after
// them; any other table as it is.
func inLegendOrder(o obj, cols []string, rows []printedRow) ([]string, []printedRow) {
	var legend []string
	for _, l := range anyList(keyOf(objOf(keyOf(o, "legend")), "data")) {
		if name, ok := l.(string); ok && slices.Contains(cols, name) {
			legend = append(legend, name)
		}
	}
	for _, c := range cols {
		if c == "total against" || c == "total for" {
			legend = append(legend, c)
		}
	}
	if len(legend) != len(cols) || !slices.ContainsFunc(anyList(keyOf(o, "series")), func(s any) bool { return keyOf(objOf(s), "stack") == likertStack }) {
		return cols, rows
	}
	for i, r := range rows {
		cells := make([]string, len(legend))
		for j, name := range legend {
			if at := slices.Index(cols, name); at < len(r.cells) {
				cells[j] = r.cells[at]
			}
		}
		rows[i].cells = cells
	}
	return legend, rows
}

// anyList is v as a list, csv's compact one too, or nil.
func anyList(v any) []any {
	switch v := v.(type) {
	case []any:
		return v
	case compact:
		return []any(v)
	}
	return nil
}

// valueOf is a point's value: its own, or the value of a point written
// as an object, which carries a label or a colour beside it.
func valueOf(e any) any {
	if o, ok := e.(obj); ok {
		return keyOf(o, "value")
	}
	return e
}

// cellText is a number as the option writes it, "" for what is none: a
// gap (null, "-") or a text.
func cellText(v any) string {
	switch v := v.(type) {
	case json.Number:
		return string(v)
	case float64:
		return formatNumber(v)
	case int:
		return strconv.Itoa(v)
	case int64:
		return strconv.FormatInt(v, 10)
	}
	return ""
}

// columnName is the name of the nth series s as a column: its own, with
// its place where another column has the name (--rolling's numbers
// behind their mean), or its place alone.
func columnName(s obj, n int, taken []string) string {
	name, _ := keyOf(s, "name").(string)
	if name == "" {
		name = "series " + strconv.Itoa(n+1)
	}
	if slices.Contains(taken, name) {
		// --rolling's numbers behind their mean are the column's own.
		if own := meanNamed.ReplaceAllString(name, ""); own != name && !slices.Contains(taken, own) && faint(s) {
			return own
		}
		name += " [" + strconv.Itoa(n+1) + "]"
	}
	return name
}

// meanNamed is the end --rolling puts to a column's name: (7-day mean).
var meanNamed = regexp.MustCompile(` \(\d+-[a-z]+ mean\)$`)

// faint is whether s is drawn faint, as --rolling draws the numbers
// behind their mean (rawSeries).
func faint(s obj) bool {
	return cellText(keyOf(objOf(keyOf(s, "lineStyle")), "opacity")) == strconv.FormatFloat(rawOpacity, 'f', -1, 64)
}

// drawnFor is whether the nth of the series all is drawn for another's
// sake, and no column of the table: a legend's swatch, with no point or
// each of no size (Ausgaben > Plan, legendOnly), or the solid line under
// a target's dashed one, with no name, that shows it on any colour
// (steppedTargets), or the clear bar a waterfall's step stands on (t554).
// Printed, each was a column, series 2 the target's numbers again (t275).
func drawnFor(s obj, all []any, n int) bool {
	data, listed := keyOf(s, "data").([]any)
	if listed && !slices.ContainsFunc(data, func(item any) bool { return cellText(keyOf(objOf(item), "symbolSize")) != "0" }) {
		return true
	}
	_, named := keyOf(s, "name").(string)
	if !named && keyOf(objOf(keyOf(s, "itemStyle")), "color") == "transparent" {
		return true
	}
	if named || n+1 >= len(all) {
		return false
	}
	return reflect.DeepEqual(keyOf(s, "data"), keyOf(objOf(all[n+1]), "data"))
}

// bandedOn is the labels along the axis of names that s, a column of
// targets across each bar's band (bandedTargets), stands over, and
// whether they are up the side; ok is false for any other series. Its
// points are on a hidden axis of numbers from -0.5, two a target: its
// band's start and end.
func bandedOn(o, s obj) (labels []string, sideways, ok bool) {
	for _, kind := range []string{"xAxis", "yAxis"} {
		at, _ := strconv.Atoi(cellText(keyOf(s, kind+"Index")))
		list := anyList(keyOf(o, kind))
		if at < 1 || at >= len(list) {
			continue
		}
		axis := objOf(list[at])
		if keyOf(axis, "show") == false && keyOf(axis, "type") == "value" && cellText(keyOf(axis, "min")) == "-0.5" {
			return axisLabels(o, kind, 0), kind == "yAxis", true
		}
	}
	return nil, false, false
}

// banded is a column of targets' cells, each at its bar's label: the
// first point of each pair, its band's start, half a place before it.
// Read as points of their own, 22 of them for 11 months stood at -0.5 to
// 10.5, and summed to twice the plan (t275).
func (b *tableBuilder) banded(s obj, labels []string, sideways bool, col int) {
	start := true
	for _, e := range anyList(keyOf(s, "data")) {
		pair := anyList(valueOf(e))
		if len(pair) < 2 || !start {
			// A month with no target is a gap between pairs.
			start = true
			continue
		}
		start = false
		at, v := pair[0], pair[1]
		if sideways {
			at, v = pair[1], pair[0]
		}
		x, err := strconv.ParseFloat(cellText(at), 64)
		if r := int(math.Round(x + 0.5)); err == nil && r >= 0 && r < len(labels) {
			b.put(labels[r], b.next(labels[r]), 0, col, cellText(v))
		}
	}
}

// axisAt is the nth axis of a kind, xAxis or yAxis, an option's one
// axis or a place in its list; nil where there is none.
func axisAt(o obj, kind string, n int) obj {
	axis := keyOf(o, kind)
	if list := anyList(axis); list != nil {
		if n >= len(list) {
			return nil
		}
		axis = list[n]
	}
	return objOf(axis)
}

// axisLabels is the labels of the nth axis of a kind, xAxis or yAxis:
// its data, or nil where it has none.
func axisLabels(o obj, kind string, n int) []string {
	var labels []string
	for _, l := range anyList(keyOf(axisAt(o, kind, n), "data")) {
		switch l := valueOf(l).(type) {
		case string:
			labels = append(labels, l)
		default:
			labels = append(labels, cellText(l))
		}
	}
	return labels
}

// places is the axis a series' points have their places on: its labels,
// or whether it is of time; and whether it is the y axis, where bars lie
// along x.
type places struct {
	labels          []string
	timed, sideways bool
}

// placesAlong is the axis s has its places on: its x axis, or its y axis
// where the numbers are along x and it has labels or times.
func placesAlong(o, s obj) places {
	xi, _ := strconv.Atoi(cellText(keyOf(s, "xAxisIndex")))
	yi, _ := strconv.Atoi(cellText(keyOf(s, "yAxisIndex")))
	if labels := axisLabels(o, "xAxis", xi); labels != nil {
		return places{labels: labels}
	}
	labels, up := axisLabels(o, "yAxis", yi), keyOf(axisAt(o, "yAxis", yi), "type") == "time"
	if labels != nil || up {
		return places{labels, up, true}
	}
	return places{timed: keyOf(axisAt(o, "xAxis", xi), "type") == "time"}
}

// placeIn is where a heatmap's cell lies along an axis: the index it
// gives, or the place of the label it names.
func placeIn(v any, labels []string) int {
	if s, ok := v.(string); ok {
		return slices.Index(labels, s)
	}
	n, err := strconv.Atoi(cellText(v))
	if err != nil || n < 0 || n >= len(labels) {
		return -1
	}
	return n
}

// byPeriod is rows along a time axis written as the periods they are,
// where each is a month's start, 2026-01, or a year's, 2026: written
// 2026-01-01, a month read as its first day where the chart said Jan
// (t302).
func byPeriod(rows []printedRow, loc *time.Location) []printedRow {
	layout := "2006"
	for _, r := range rows {
		at := time.UnixMilli(int64(r.at)).In(loc)
		if at.Day() != 1 || at.Hour() != 0 || at.Minute() != 0 || at.Second() != 0 || at.Nanosecond() != 0 {
			return rows
		}
		if at.Month() != time.January || len(rows) == 1 {
			layout = "2006-01"
		}
	}
	for i := range rows {
		rows[i].label = time.UnixMilli(int64(rows[i].at)).In(loc).Format(layout)
	}
	return rows
}

// toTheSecond is rows along a time axis, every time written with its
// seconds where any has some: three 30 seconds apart were 2026-01-01,
// 00:00 and 00:01 (t554).
func toTheSecond(rows []printedRow, loc *time.Location) []printedRow {
	layout := ""
	for _, r := range rows {
		switch t := time.UnixMilli(int64(r.at)); {
		case t.Nanosecond() != 0:
			layout = "2006-01-02 15:04:05.000"
		case t.Second() != 0 && layout == "":
			layout = "2006-01-02 15:04:05"
		}
	}
	for i := range rows {
		if layout != "" {
			rows[i].label = time.UnixMilli(int64(rows[i].at)).In(loc).Format(layout)
		}
	}
	return rows
}

// oneLine is a label of several lines as one: -n's count in brackets
// after its name, dev (n = 68), and a long name's lines joined. Written
// as it is, each line broke the table's row in two.
func oneLine(label string) string {
	lines := strings.Split(label, "\n")
	if len(lines) == 1 {
		return label
	}
	head, last := strings.Join(lines[:len(lines)-1], " "), lines[len(lines)-1]
	if strings.HasPrefix(last, "n = ") {
		return head + " (" + last + ")"
	}
	return head + " " + last
}

// timeLabel is a time of a time axis, milliseconds since 1970, as a
// date on loc's clock, with its time of day where it has one, to the
// second or its thousandths where it has those: two times are two labels.
func timeLabel(ms float64, loc *time.Location) string {
	t := time.UnixMilli(int64(ms)).In(loc)
	switch {
	case midnight(t):
		return t.Format("2006-01-02")
	case t.Nanosecond() != 0:
		return t.Format("2006-01-02 15:04:05.000")
	case t.Second() != 0:
		return t.Format("2006-01-02 15:04:05")
	}
	return t.Format("2006-01-02 15:04")
}

// columnStats is what --print says of a column under the table.
type columnStats struct {
	n   int
	sum float64
	// least and most are the cells of the least number and the largest,
	// as they are written: rounded, 0.0000004 was 0 (t554).
	least, most  string
	minAt, maxAt string
	first, last  string
	decimals     int
}

func (t printedTable) stats(col int) columnStats {
	var s columnStats
	least, most := math.Inf(1), math.Inf(-1)
	for _, r := range t.rows {
		cell := r.cells[col]
		v, err := strconv.ParseFloat(cell, 64)
		if cell == "" || err != nil {
			continue
		}
		if s.n == 0 {
			s.first = cell
		}
		s.last = cell
		s.n++
		s.sum += v
		if v < least {
			least, s.least, s.minAt = v, cell, r.label
		}
		if v > most {
			most, s.most, s.maxAt = v, cell, r.label
		}
		if dot := strings.IndexByte(cell, '.'); dot >= 0 && !strings.ContainsAny(cell, "eE") {
			s.decimals = max(s.decimals, len(cell)-dot-1)
		}
	}
	return s
}

// rounded is v to at most decimals places, and past 6 no more than its
// first six figures, with no zeros at its end; "" where it is past the
// largest number, a sum of two of 1e308, which JSON has no way to write.
func rounded(v float64, decimals int) string {
	if math.IsInf(v, 0) || math.IsNaN(v) {
		return ""
	}
	if math.Abs(v) >= 1e21 {
		// As formatNumber writes one.
		return strconv.FormatFloat(v, 'g', 6, 64)
	}
	s := strconv.FormatFloat(v, 'f', min(decimals, max(6, 5-magnitude(v))), 64)
	if strings.Contains(s, ".") {
		s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	}
	if s == "-0" {
		return "0"
	}
	return s
}

// text is the table as stdout carries it: the rows, each column as wide
// as its widest cell, and under them a line for each column of what it
// holds: how many numbers, the least and the largest and where, their
// sum and mean, the first and the last.
func (t printedTable) text() string {
	if len(t.cols) == 0 || len(t.rows) == 0 {
		return "no series of numbers to print\n"
	}
	var b strings.Builder
	names := make([]string, len(t.cols))
	for i, c := range t.cols {
		names[i] = oneLine(c)
	}
	grid := [][]string{append([]string{oneLine(t.x)}, names...)}
	cut := 0
	for i, r := range t.rows {
		if len(t.rows) > printRows && i == printRows/2 {
			cut = len(t.rows) - printRows
		}
		if len(t.rows) > printRows && i >= printRows/2 && i < len(t.rows)-printRows/2 {
			continue
		}
		grid = append(grid, append([]string{r.label}, r.cells...))
	}
	lines := aligned(grid)
	for i, l := range lines {
		b.WriteString(l + "\n")
		if cut > 0 && i == printRows/2 {
			fmt.Fprintf(&b, "... %s more rows, which --json has ...\n", thousands(cut))
		}
	}
	if t.dates {
		return b.String()
	}
	b.WriteString("\n")
	sum := [][]string{{"", "n", "min", "at", "max", "at", "sum", "mean", "first", "last"}}
	if t.shares {
		sum[0] = sum[0][:6]
	}
	for i, c := range names {
		s := t.stats(i)
		if s.n == 0 {
			sum = append(sum, append([]string{c, "0"}, make([]string, len(sum[0])-2)...))
			continue
		}
		line := []string{c, strconv.Itoa(s.n), s.least, s.minAt, s.most, s.maxAt,
			rounded(s.sum, s.decimals), rounded(s.sum/float64(s.n), s.decimals+2), s.first, s.last}
		sum = append(sum, line[:len(sum[0])])
	}
	for _, l := range aligned(sum) {
		b.WriteString(l + "\n")
	}
	return b.String()
}

// thousands is n with a comma at each thousand.
func thousands(n int) string {
	s := strconv.Itoa(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}

// aligned is a grid's lines, each column as wide as its widest cell and
// two spaces from the next: the first to the left, as names are read,
// and the rest to the right, as numbers are, but a column of names (an
// "at"), which is to the left too.
func aligned(grid [][]string) []string {
	wide := make([]int, len(grid[0]))
	for _, row := range grid {
		for i, c := range row {
			wide[i] = max(wide[i], utf8.RuneCountInString(c))
		}
	}
	lines := make([]string, len(grid))
	for r, row := range grid {
		var b strings.Builder
		for i, c := range row {
			pad := strings.Repeat(" ", wide[i]-utf8.RuneCountInString(c))
			if i > 0 {
				b.WriteString("  ")
			}
			if i == 0 || grid[0][i] == "at" {
				b.WriteString(c + pad)
			} else {
				b.WriteString(pad + c)
			}
		}
		lines[r] = strings.TrimRight(b.String(), " ")
	}
	return lines
}

// report is the table as --json carries it: every row, a number as the
// option writes it and null for none, and each column's summary.
func (t printedTable) report() *report.Table {
	out := &report.Table{X: t.x, Columns: t.cols, Rows: []report.TableRow{}, Summary: []report.TableSummary{}}
	number := func(s string) *json.Number {
		if s == "" {
			return nil
		}
		n := json.Number(s)
		return &n
	}
	for _, r := range t.rows {
		row := report.TableRow{X: r.label, Values: make([]*json.Number, len(r.cells))}
		for i, c := range r.cells {
			row.Values[i] = number(c)
		}
		out.Rows = append(out.Rows, row)
	}
	for i, c := range t.cols {
		s := t.stats(i)
		sum := report.TableSummary{Column: c, N: s.n}
		if s.n > 0 {
			sum.Min, sum.MinAt = number(s.least), s.minAt
			sum.Max, sum.MaxAt = number(s.most), s.maxAt
			if !t.shares {
				sum.Sum, sum.Mean = number(rounded(s.sum, s.decimals)), number(rounded(s.sum/float64(s.n), s.decimals+2))
				sum.First, sum.Last = number(s.first), number(s.last)
			}
		}
		out.Summary = append(out.Summary, sum)
	}
	return out
}

// panelHeads is the column head of each of the series all in panels
// whose series are named alike, a long table's measures in a panel for
// each name (--by): its panel's name, its value axis's, before its own,
// Nord Umsatz. Headed Umsatz, Kosten, Umsatz [3], Kosten [4], which
// region [3] was is nowhere (t274). nil where no two series in panels
// share a name.
func panelHeads(o obj, all []any) []string {
	heads := make([]string, len(all))
	seen := map[string]bool{}
	twice := false
	for n, s := range all {
		s := objOf(s)
		name, _ := keyOf(s, "name").(string)
		panel := panelName(o, s)
		if name == "" || panel == "" || panel == name {
			continue
		}
		heads[n] = panel + " " + name
		twice = twice || seen[name]
		seen[name] = true
	}
	if !twice {
		return nil
	}
	return heads
}

// panelName is the name of the panel s is drawn in, its y axis's, where
// there are two or more of them: its numbers' axis, or its names' where
// its bars lie along x (csv --split --type bar-horizontal), which headed
// South's visits visits [3].
func panelName(o, s obj) string {
	list := anyList(keyOf(o, "yAxis"))
	at, _ := strconv.Atoi(cellText(keyOf(s, "yAxisIndex")))
	if len(list) < 2 || at >= len(list) {
		return ""
	}
	axis := objOf(list[at])
	name, ok := keyOf(axis, "name").(string)
	if !ok {
		return ""
	}
	xs := anyList(keyOf(o, "xAxis"))
	x, _ := strconv.Atoi(cellText(keyOf(s, "xAxisIndex")))
	if keyOf(axis, "type") == "value" || x < len(xs) && keyOf(objOf(xs[x]), "type") == "value" {
		return name
	}
	return ""
}
