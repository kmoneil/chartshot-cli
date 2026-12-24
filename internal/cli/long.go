package cli

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/kmoneil/chartshot-cli/internal/report"
	"github.com/kmoneil/chartshot-cli/internal/shell"
)

// A long table has a row for each x and name (2026-01;Nord;156.733),
// where a wide one has a column for each name (2026-01;156.733;134.495).
// Exports from accounts and databases are mostly long, and a long table
// drawn as it is puts every name's row along x, one bar each, under one
// label repeated (t82). csv puts it wide: a series for each name.

// maxLongNames is the most names csv puts into series by itself: past it,
// a column of names is more likely a column of notes, and the chart a
// tangle. --by takes any number.
const maxLongNames = 12

// longTable is t put wide when it is long: x, then a column for each name
// in --by's column, or in the one column that fits when --by is not
// given, each holding the cells of the column of numbers drawn (-y's, or
// the first). It returns nil when t is not long, with a note when it may
// be and csv could not tell by which column; mi is the column of
// numbers drawn.
func (t *csvTable) longTable(xi int, ask csvAsk) (wide *csvTable, ms []int, group *grouping, notes []string, bad *report.Report) {
	bi, notes, bad := t.byColumn(xi, ask)
	if bad != nil || bi < 0 {
		return nil, nil, nil, notes, bad
	}
	ms, others, bad := t.measure(xi, bi, ask.y)
	if bad != nil || len(ms) == 0 {
		return nil, nil, nil, nil, bad
	}
	wide, names, nameless, bad := t.widen(xi, bi, ms, map[bool]string{true: ask.averaging()}[ask.grouped()], ask.byOrder)
	if bad != nil {
		return nil, nil, nil, nil, bad
	}
	var placed string
	// --order names an order, and --sort is one.
	if len(ask.order) == 0 && ask.sort == "" && t.xKind(xi) != "dates" {
		if order := t.alongOrder(xi, bi, ask.grouped()); order != nil {
			wide = wide.inOrder(0, inLower(order))
			placed = fmt.Sprintf("%s's names are put in order, %s to %s, where the file has another first: --order names another", t.header[xi], order[0], order[len(order)-1])
		}
	}
	absent := t.absentNotes(xi, bi, wide, names)
	measures := make([]string, len(ms))
	for k, m := range ms {
		measures[k] = t.header[m]
	}
	var note string
	switch {
	case len(ms) == 1:
		note = fmt.Sprintf("a row for each %s and %s, so a series for each %s (%s), of %s",
			t.header[xi], t.header[bi], t.header[bi], shortList(names), measures[0])
		if len(others) > 0 {
			note += fmt.Sprintf(" (-y %s draws another)", listedOr(shell.Words(others)))
		}
	case len(names) == 1:
		note = fmt.Sprintf("a row for each %s and %s, and %s holds one, %s: %s of it", t.header[xi], t.header[bi], t.header[bi], names[0], listed(measures))
	default:
		group = &grouping{by: t.header[bi], names: names, measures: measures, asRead: names, measuresAsRead: measures}
		if ask.ratio != "" && !ask.before {
			// A series a name, the two measures made one (ratioTable).
			note = fmt.Sprintf("a row for each %s and %s, so a series for each %s (%s), of %s as a percent of %s",
				t.header[xi], t.header[bi], t.header[bi], shortList(names), measures[0], measures[1])
			break
		}
		if bad := group.mistake(ask); bad != nil {
			return nil, nil, nil, nil, bad
		}
		note = fmt.Sprintf("a row for each %s and %s, so a panel for each %s (%s), each with %s",
			t.header[xi], t.header[bi], t.header[bi], shortList(names), listed(measures))
	}
	notes = []string{note}
	if shared := t.sharedNames(xi, bi); len(shared) > 0 && len(ms) == 1 && ask.kind == "" {
		// Names that start rows and end them are flows': a sankey's,
		// where bars of a series for each name stood mostly empty (t186).
		named := listed(shared)
		if len(shared) > 6 {
			named = shortList(shared)
		}
		notes = append(notes, fmt.Sprintf("%s %s in both %s and %s: where each row is a flow, --type sankey draws them",
			named, plural(len(shared), "is", "are"), t.header[xi], t.header[bi]))
	}
	if len(nameless) > 0 {
		notes = append(notes, doubt(fmt.Sprintf("%s no %s, so %s left out",
			plural(len(nameless), "line "+lineList(nameless)+" has", "lines "+lineList(nameless)+" have"),
			t.header[bi], plural(len(nameless), "it is", "they are"))))
	}
	if wide.lowHigh != nil {
		// A replicate with nothing in it is no part of its mean, said as
		// it is of rows put into one without --by.
		notes = append(notes, t.blanksSaid(xi, ms, ask.putInto(), false)...)
	}
	return wide, ms, group, slices.Concat(notes, nonEmpty([]string{placed}), absent), nil
}

// absentNotes say of each of names, the names in t's column bi, where it
// has no row at a place along x (xi) between its first row and its last
// that another name has one at, each drawn as a gap in its series (t421):
// a date missing for every name was said (holes), and one missing for
// one name, drawn as a gap all the same, was said nowhere. The places
// are wide's rows, a row for each, in date order where x holds dates.
func (t *csvTable) absentNotes(xi, bi int, wide *csvTable, names []string) []string {
	order := make([]int, len(wide.rows))
	for w := range order {
		order[w] = w
	}
	if wide.xKind(0) == "dates" {
		slices.SortStableFunc(order, func(a, b int) int {
			ma, _ := wide.when(strings.TrimSpace(wide.rows[a][0]))
			mb, _ := wide.when(strings.TrimSpace(wide.rows[b][0]))
			return cmp.Compare(ma, mb)
		})
	}
	place := map[string]int{}
	for at, w := range order {
		place[strings.TrimSpace(wide.rows[w][0])] = at
	}
	has := make([]map[int]bool, len(names))
	for n := range has {
		has[n] = map[int]bool{}
	}
	for _, row := range t.rows {
		if n := slices.Index(names, strings.TrimSpace(row[bi])); n >= 0 {
			has[n][place[strings.TrimSpace(row[xi])]] = true
		}
	}
	var notes, where []string
	for n, name := range names {
		first, last := len(order), -1
		for at := range has[n] {
			first, last = min(first, at), max(last, at)
		}
		var missing []string
		for at := first + 1; at < last; at++ {
			if !has[n][at] {
				missing = append(missing, strings.TrimSpace(wide.rows[order[at]][0]))
			}
		}
		if len(missing) == 0 {
			continue
		}
		at := name + " for " + missing[0]
		if len(missing) > 1 {
			at += fmt.Sprintf(" and %d more", len(missing)-1)
		}
		where = append(where, at)
		shown := firstFew(missing, 3)
		notes = append(notes, doubt(fmt.Sprintf("%s has no row for %s, where another %s has one: drawn as %s",
			name, listed(shown), t.header[bi], plural(len(missing), "a gap", "gaps"))))
	}
	if len(notes) > 3 {
		// A line each was 60 of 60 names (t568).
		return []string{doubt(fmt.Sprintf("%d of the %d names in %s have no row where another has one, drawn as gaps: %s", len(where), len(names), t.header[bi], shortList(where)))}
	}
	return notes
}

// sharedNames is the names in both the columns a and b, in a's order.
func (t *csvTable) sharedNames(a, b int) []string {
	in := map[string]bool{}
	for _, row := range t.rows {
		in[strings.TrimSpace(row[b])] = true
	}
	var out []string
	for _, row := range t.rows {
		if name := strings.TrimSpace(row[a]); name != "" && in[name] && !slices.Contains(out, name) {
			out = append(out, name)
		}
	}
	return out
}

// byColumn is the column of a long table's names: --by's, or the one
// column that fits when --by is not given; -1 when t is not long, with a
// note when it may be and csv could not tell by which column.
func (t *csvTable) byColumn(xi int, ask csvAsk) (bi int, notes []string, bad *report.Report) {
	switch {
	case ask.by != "":
		if bi, bad = t.column("--by", ask.by); bad != nil {
			return -1, nil, bad
		}
		return bi, nil, byUsage(t, xi, bi, ask.kind)
	case ask.kind == "pie" || ask.kind == "scatter" || !t.xRepeats(xi):
		return -1, nil, nil
	case ask.grouped():
		// A name on several rows is what --sum and --mean are given for,
		// not the mark of a long table: a column found here left each
		// name one row, and the call refused for having nothing to put
		// into one, of a file whose names plainly repeat (t262).
		return -1, nil, nil
	}
	fits := t.nameColumns(xi)
	switch len(fits) {
	case 0:
		return -1, nil, nil
	case 1:
		return fits[0], nil, nil
	}
	names := make([]string, len(fits))
	for n, c := range fits {
		names[n] = "--by " + shell.Word(t.header[c])
	}
	return -1, []string{fmt.Sprintf("%s repeats, as in a long table, a row for each %s and name: %s draws a series for each name in it",
		t.header[xi], t.header[xi], listedOr(names))}, nil
}

// grouping is a long table put wide where -y names more than one of its
// columns of numbers (t179): a panel for each name in the column by,
// each with a series of each measure, Umsatz and Kosten of Nord. Two
// calls of csv and a layout by hand did it before. The wide table's
// columns are each name's measures in turn, Umsatz (Nord), named by
// groupHeader.
type grouping struct {
	by       string
	names    []string
	measures []string
	// asRead is the names as the file has them, before --name renamed
	// any: what a comment of --mark-from's row says it is of; and
	// measuresAsRead the measures so.
	asRead, measuresAsRead []string
}

// measureNamed is the place of the measure called name, -1 for none: by
// the name drawn, by the file's own, or by either with its underscores as
// spaces, as csvTable.column finds a column. --rolling 15:train_loss was
// refused once the panels' names were spaced, train loss (t470).
func (g *grouping) measureNamed(name string) int {
	for _, names := range [][]string{g.measures, g.measuresAsRead} {
		if k := slices.Index(names, name); k >= 0 {
			return k
		}
	}
	return slices.IndexFunc(g.measures, func(m string) bool { return spaced(m) == spaced(name) })
}

// panelOfName is the panel of the name the file calls name, -1 for none.
func (g *grouping) panelOfName(name string) int {
	return slices.Index(g.asRead, name)
}

// groupHeader is the header of a grouped wide table's column of measure
// for name: Umsatz (Nord).
func groupHeader(measure, name string) string {
	return measure + " (" + name + ")"
}

// of is the panel and the measure of the column whose header is h, and
// -1, -1 for a header of none: a column --every or --mean made.
func (g *grouping) of(h string) (panel, measure int) {
	for n, name := range g.names {
		for k, m := range g.measures {
			if groupHeader(m, name) == h {
				return n, k
			}
		}
	}
	return -1, -1
}

// renamed is g, and its wide table t, with the names pairs gives a
// measure or a name of g's (t191): Umsatz=Revenue renames the measure
// in every panel and in the legend, Nord=North the panel. The pairs it
// leaves, for x's column, are returned for csvTable.renamed. One
// panel's series, Umsatz (Nord), is refused: renamed alone, it went to
// no panel (the first) and the legend went on naming Umsatz.
//
// A measure or a name --name leaves is drawn spaced, as a column's name
// is (t365): train_loss as train loss, over the panel of big_lr as big
// lr. Spaced by csvTable.renamed instead, the wide table's headers no
// longer matched g's, and every series went to the first panel (t412).
func (g *grouping) renamed(t *csvTable, xi int, pairs string) (*grouping, *csvTable, string, *report.Report) {
	if g == nil {
		return g, t, pairs, nil
	}
	out := &grouping{by: g.by, names: slices.Clone(g.names), measures: slices.Clone(g.measures), asRead: g.asRead, measuresAsRead: g.measuresAsRead}
	given := map[string]string{}
	namedMeasures, namedNames := map[int]bool{}, map[int]bool{}
	var rest []string
	if strings.TrimSpace(pairs) == "" {
		rest = []string{pairs}
	} else {
		for _, pair := range namePairs(pairs, slices.Concat(g.measures, g.names, []string{t.header[xi]})) {
			column, name, _ := strings.Cut(pair, "=")
			column, name = strings.TrimSpace(column), strings.TrimSpace(name)
			k, n := slices.Index(g.measures, column), slices.Index(g.names, column)
			switch {
			case name == "" || column == t.header[xi]:
				rest = append(rest, pair)
				continue
			case k < 0 && n < 0:
				return nil, nil, "", g.unnamed(column, t.header[xi])
			case given[column] != "":
				return nil, nil, "", csvUsage("--name names `%s` twice, %s and %s: give it one name", column, given[column], name)
			case k >= 0:
				out.measures[k], namedMeasures[k] = name, true
			default:
				out.names[n], namedNames[n] = name, true
			}
			given[column] = name
		}
		for i, pair := range rest {
			rest[i] = keepCommas(pair)
		}
	}
	if bad := out.sameNames(); bad != nil {
		return nil, nil, "", bad
	}
	out.measures, out.names = spacedApart(out.measures, namedMeasures), spacedApart(out.names, namedNames)
	header := slices.Clone(t.header)
	for i, h := range t.header {
		if n, k := g.of(h); n >= 0 {
			header[i] = groupHeader(out.measures[k], out.names[n])
		}
	}
	return out, t.headed(header), strings.Join(rest, ","), nil
}

// spacedApart is names as a chart draws them (spaced), but for those
// --name gave (named), and kept as they are where two would then be
// one: a_b and a b are not made one panel or one legend entry.
func spacedApart(names []string, named map[int]bool) []string {
	out := slices.Clone(names)
	for n := range out {
		if !named[n] {
			out[n] = spaced(out[n])
		}
	}
	seen := map[string]bool{}
	for _, name := range out {
		if seen[name] {
			return names
		}
		seen[name] = true
	}
	return out
}

// nameWritten is panel n's name as stderr says it: as the file writes
// it where csv only spaced it, and as --name gave it where it did, as
// csvTable.asWritten says a column (t365).
func (g *grouping) nameWritten(n int) string {
	if n < len(g.asRead) && spaced(g.asRead[n]) == g.names[n] {
		return g.asRead[n]
	}
	return g.names[n]
}

// namesWritten is every panel's name as stderr says it (nameWritten).
func (g *grouping) namesWritten() []string {
	out := make([]string, len(g.names))
	for n := range out {
		out[n] = g.nameWritten(n)
	}
	return out
}

// unnamed is the refusal of --name for a column that is neither one of
// g's measures nor one of its names, nor x.
func (g *grouping) unnamed(column, x string) *report.Report {
	for _, name := range g.names {
		for _, m := range g.measures {
			if groupHeader(m, name) == column {
				return csvUsage("--name names `%s`, %s in %s's panel, and the legend names %s once for every panel: --name %s=NAME renames it in each, and --name %s=NAME the panel",
					column, m, name, m, shell.Word(m), shell.Word(name))
			}
		}
	}
	return csvUsage("--name names `%s`, and it is none of the columns drawn (%s), the names in %s (%s) or x (%s)%s",
		column, listed(g.measures), g.by, shortList(g.names), x, didYouMean(nearest(column, slices.Concat(g.measures, g.names, []string{x}))))
}

// sameNames is a refusal where g's measures, or its names, are no longer
// each its own: two series of one name are one colour and one legend
// entry, and two panels of one name are not told apart.
func (g *grouping) sameNames() *report.Report {
	for _, list := range [][]string{g.measures, g.names} {
		for i, a := range list {
			if j := slices.Index(list[i+1:], a); j >= 0 {
				return csvUsage("--name gives two of them one name, %s: give each its own", a)
			}
		}
	}
	return nil
}

// mistake is what keeps g from being drawn as panels: more names than
// panels have room for, or a --type that is not drawn in them.
// --highlight picks out a measure in every panel (t286).
func (g *grouping) mistake(ask csvAsk) *report.Report {
	asked := fmt.Sprintf("-y names %d columns of a long table, drawn in a panel for each name in %s", len(g.measures), g.by)
	switch {
	case len(g.names) > maxPanels:
		return csvUsage("%s, up to %d, and it holds %d (%s): give -y one of them, for a series each", asked, maxPanels, len(g.names), shortList(g.names))
	case ask.kind != "" && ask.kind != "line" && ask.kind != "bar" && ask.kind != "bar-horizontal":
		return csvUsage("%s, as lines or bars, and --type is %s: give -y one of them, for a series each", asked, ask.kind)
	}
	return nil
}

// longRead is what fromTable goes on with of a long table put wide: the
// columns its series hold, ms, and their names, of; its panels, or its
// ratios; what is said of it; and where along x its first gap lies.
type longRead struct {
	ms     []int
	of     []string
	group  *grouping
	ratios []ratio
	notes  []string
	gapAt  string
}

// readLong is t put wide where it is long, with ask as it goes on from
// there; a nil table, and ask as it is, where it is not.
func (t *csvTable) readLong(xi int, ask csvAsk) (wide *csvTable, laid csvAsk, long longRead, bad *report.Report) {
	if ask.ratio != "" && !ask.before {
		wide, long.ms, long.ratios, long.notes, bad = t.ratioTable(xi, ask)
	} else {
		wide, long.ms, long.group, long.notes, bad = t.longTable(xi, ask)
	}
	if bad != nil || wide == nil {
		return nil, ask, long, bad
	}
	var more []string
	more, long.gapAt, long.of = t.measuresRead(xi, long.ms, long.group)
	long.notes = append(long.notes, more...)
	ask.y = ""
	if long.ratios != nil {
		// The columns are the ratios' now, by place, and what the series
		// hold is the ratio.
		long.of = []string{long.of[0] + " / " + long.of[1]}
		ask.ratio, ask.y = "", wide.allColumns()
	}
	if long.group == nil && long.ratios == nil {
		// What the series hold, named; a panel's measures are the
		// group's to name, and a ratio is a series.
		was := long.of
		if ask.name, long.of, bad = measuresNamed(ask.name, long.of, wide.header); bad != nil {
			return nil, ask, long, bad
		}
		ask.heldNamed = !slices.Equal(was, long.of)
	}
	ask.held = long.of
	return wide, ask, long, nil
}

// allColumns names every column of t but its first, x, as -y names them.
func (t *csvTable) allColumns() string {
	names := make([]string, 0, len(t.header))
	for _, h := range t.header[1:] {
		names = append(names, keepCommas(h))
	}
	return strings.Join(names, ",")
}

// measuresRead is what is said of a long table's columns of numbers ms,
// drawn beside x: how their numbers were read, once and not once for
// each name, with whether their units differ where they share panels;
// where along x the first gap lies; and their headers.
func (t *csvTable) measuresRead(xi int, ms []int, group *grouping) (notes []string, gapAt string, of []string) {
	notes = t.numberNotes(ms)
	if group != nil {
		notes = append(notes, nonEmpty([]string{t.groupUnitNote(ms)})...)
	}
	for _, m := range ms {
		of = append(of, t.header[m])
	}
	return notes, t.gapPlace(xi, ms), of
}

// titled is the names a chart's title is made of, and those its summary
// names: a long table's series are its names, and what they hold is of;
// in a panel for each name, its measures each in every panel. names
// and of as they are for g nil.
func (g *grouping) titled(names, of []string) (titled, said []string) {
	titled, said = names, names
	if of != nil {
		titled = of
	}
	if g != nil {
		said = g.measures
	}
	return titled, said
}

// advice is t's advice of its series ys, as kind: none for a long
// table's measures in panels, whose colours are its measures', no more
// than four.
func (g *grouping) advice(t *csvTable, ys []int, kind string, split bool, ask csvAsk) []string {
	if g != nil {
		return nil
	}
	return t.advice(ys, kind, split, ask)
}

// groupUnitNote says when a grouped table's measures, the columns ms,
// are in units unlike, each panel's one axis drawn as if one.
func (t *csvTable) groupUnitNote(ms []int) string {
	var parts []string
	seen := map[string]bool{}
	for _, m := range ms {
		u := t.unit(m)
		if seen[u] {
			continue
		}
		seen[u] = true
		parts = append(parts, t.header[m]+" in "+cmp.Or(u, "plain numbers"))
	}
	if len(parts) < 2 {
		return ""
	}
	return listed(parts) + ", on one axis in each panel: give -y the columns of one unit"
}

// byUsage refuses a --by that cannot be: x itself, or a pie's or a
// scatter's.
func byUsage(t *csvTable, xi, bi int, kind string) *report.Report {
	switch {
	case bi == xi:
		return csvUsage("--by names %s, which is the x column", t.header[bi])
	case kind == "pie":
		return csvUsage("a pie draws one column, and --by makes one for each name in %s", t.header[bi])
	case kind == "scatter":
		return csvUsage("--by puts a long table's names into lines or bars, and a scatter's points need no such table")
	}
	return nil
}

// xRepeats is whether a cell of x is on two rows or more.
func (t *csvTable) xRepeats(xi int) bool {
	seen := map[string]bool{}
	for _, row := range t.rows {
		x := strings.TrimSpace(row[xi])
		if seen[x] {
			return true
		}
		seen[x] = true
	}
	return false
}

// nameColumns are the columns a long table's names could be in: not x,
// not numbers, a name in every row, two names or more and no more than
// maxLongNames, and each name once for each x. A column of notes has
// empty cells, or a note twice beside one x.
func (t *csvTable) nameColumns(xi int) []int {
	var fits []int
	for c := range t.header {
		if c == xi || t.numeric(c) {
			continue
		}
		names, unique := t.namesIn(xi, c)
		if unique && len(names) >= 2 && len(names) <= maxLongNames && len(names) < len(t.rows) {
			fits = append(fits, c)
		}
	}
	return fits
}

// namesIn is column c's names in the order they first come, and whether
// each is in it once for each x, with none empty.
func (t *csvTable) namesIn(xi, c int) (names []string, unique bool) {
	seen := map[[2]string]bool{}
	known := map[string]bool{}
	for _, row := range t.rows {
		name := strings.TrimSpace(row[c])
		pair := [2]string{strings.TrimSpace(row[xi]), name}
		if name == "" || seen[pair] {
			return names, false
		}
		seen[pair] = true
		if !known[name] {
			known[name] = true
			names = append(names, name)
		}
	}
	return names, true
}

// measure is the columns of numbers a long table's series hold: those -y
// names, or else the first column of numbers, with the others for the
// note. None when there is none, for the call to go on and say so as it
// does of any table; but where --by's column is the only one, which was
// drawn as with no --by, and nothing said (t555). More than one draws a
// panel for each name (t179): -y Umsatz,Kosten was refused.
func (t *csvTable) measure(xi, bi int, y string) (ms []int, others []string, bad *report.Report) {
	if y != "" {
		ys, bad := t.named(y, xi)
		switch {
		case bad != nil:
			return nil, nil, bad
		case slices.Contains(ys, bi):
			return nil, nil, csvUsage("-y names %s, the column of names --by splits by", t.header[bi])
		case len(ys) > perPanel:
			return nil, nil, csvUsage("a long table draws a panel for each name in %s, with a series in each of each column -y names, up to %d, and -y names %d: give -y fewer",
				t.header[bi], perPanel, len(ys))
		}
		return ys, nil, nil
	}
	for c := range t.header {
		if c == xi || c == bi || !t.numeric(c) {
			continue
		}
		if len(ms) == 0 {
			ms = []int{c}
		} else {
			others = append(others, t.header[c])
		}
	}
	if len(ms) == 0 && t.numeric(bi) {
		return nil, nil, csvUsage("--by makes a series for each name in %s, and %s has no other column of numbers to draw: -y %s alone draws it", t.header[bi], t.shown, shell.Word(t.header[bi]))
	}
	return ms, others, nil
}

// widen is t with a row for each x, in the order they first come, and a
// column for each name in column bi, in the order they first come,
// holding column ms[0]'s cells: empty where a name has no row for an x,
// a gap. With more columns in ms, each name has one of each, Umsatz
// (Nord) and Kosten (Nord) (groupHeader), and with them all of one name,
// they are named as in t. Each new column reads its numbers as its own
// in t does. A row with no name is left out, and its line is in
// nameless; a name twice beside one x is an error: --by draws one value
// for each.
func (t *csvTable) widen(xi, bi int, ms []int, how string, order []string) (wide *csvTable, names []string, nameless []int, bad *report.Report) {
	names, column, nameless := t.wideColumns(bi, order)
	if len(names) == 0 {
		return nil, nil, nil, invalidCSV(fmt.Sprintf("%s's %s has no names to draw a series for", t.shown, t.header[bi]), "")
	}
	wide = t.wideHeader(xi, names, ms)
	at := map[string]int{}
	from := map[[2]string]int{}
	// runs is each cell's numbers, by its row and column in wide, where
	// how puts a name's repeats beside one x into one.
	runs := map[[2]int][]float64{}
	repeats := false
	for r, row := range t.rows {
		if column[r] == 0 {
			continue
		}
		x, name := strings.TrimSpace(row[xi]), strings.TrimSpace(row[bi])
		if first, twice := from[[2]string{x, name}]; twice && how == "" {
			return nil, nil, nil, invalidCSV(fmt.Sprintf("%s, line %d: %s is beside %s on line %d too, and --by draws one value for each %s and name",
				t.shown, t.lines[r], name, x, first, t.header[xi]), "one row for each: --mean or --median puts them into one, or sum or pick them first")
		}
		if _, twice := from[[2]string{x, name}]; twice {
			repeats = true
		}
		from[[2]string{x, name}] = t.lines[r]
		w, ok := at[x]
		if !ok {
			w = len(wide.rows)
			at[x] = w
			if t.madeCells(w+1, len(names)*len(ms)) {
				return nil, nil, nil, invalidCSV(fmt.Sprintf("%s's %s holds %s names, a series each, and few have a row beside each %s: csv makes no table of so many empty cells",
					t.shown, t.header[bi], thousands(len(names)), t.header[xi]), "--by names a column of fewer names, and -x one of fewer; or pick the rows first")
			}
			wide.rows = append(wide.rows, append([]string{row[xi]}, make([]string, len(names)*len(ms))...))
			wide.lines = append(wide.lines, t.lines[r])
		}
		for k, m := range ms {
			c := (column[r]-1)*len(ms) + k + 1
			wide.rows[w][c] = row[m]
			if v, gap, ok := t.cell(m, row[m]); how != "" && ok && !gap {
				runs[[2]int{w, c}] = append(runs[[2]int{w, c}], v)
			}
		}
	}
	if repeats {
		wide.averageRuns(runs, how, t.places(ms), len(ms))
	}
	return wide, names, nameless, nil
}

// wideColumns is the names of column bi, in the order met but those of
// order first, in its order (byOrdered); each row's column in the table
// widen makes, from 1, found over every row before any is written so
// each name has one, 0 for a row with no name; and those rows' lines.
func (t *csvTable) wideColumns(bi int, order []string) (names []string, column []int, nameless []int) {
	column = make([]int, len(t.rows))
	for r, row := range t.rows {
		if name := strings.TrimSpace(row[bi]); name != "" {
			names = append(names, name)
		} else {
			nameless = append(nameless, t.lines[r])
		}
	}
	names = inOrder(names, order)
	at := namesAt(names)
	for r, row := range t.rows {
		if n, named := at[strings.TrimSpace(row[bi])]; named {
			column[r] = n + 1
		}
	}
	return names, column, nameless
}

// averageRuns is --mean's or --median's of a long table's names beside
// one x on several rows (how), runs by the row and column of wide each
// is in: their mean or median written in the cell, their lowest and
// highest kept, for --low-high, and how many each is of, for -n. A name
// on one row there is written so too, a point and scaled, as its column
// is then read: beside a mean of the file's 5,125, one of them alone was
// read as csv's own, and a mean was scaled again (t535).
func (wide *csvTable) averageRuns(runs map[[2]int][]float64, how string, places []int, measures int) {
	wide.lowHigh, wide.each = lowHighs{}, rowsOf{}
	for c := 1; c < len(wide.numbers); c++ {
		wide.numbers[c] = wide.addedNumbers(c)
	}
	for at, values := range runs {
		w, c := at[0], at[1]
		wide.rows[w][c] = wide.averaged(values, places[(c-1)%measures], how)
		wide.lowHigh.put(wide.header[c], strings.TrimSpace(wide.rows[w][0]), values, how)
		wide.each.put(wide.header[c], strings.TrimSpace(wide.rows[w][0]), values)
	}
	wide.counted = map[string][]int{}
	for w, row := range wide.rows {
		counts := make([]int, len(wide.header))
		for c := 1; c < len(counts); c++ {
			counts[c] = len(runs[[2]int{w, c}])
		}
		wide.counted[strings.TrimSpace(row[0])] = counts
	}
}

// wideHeader is the table a long one is put wide into, with no rows
// yet: x, then a column for each name and measure ms, named as in t,
// each reading its numbers as its measure does in t.
func (t *csvTable) wideHeader(xi int, names []string, ms []int) *csvTable {
	wide := &csvTable{
		shown: t.shown, comma: t.comma, above: t.above, below: t.below, clock: t.clock, slashOrder: t.slashOrder, aims: t.aims,
		header:  []string{t.header[xi]},
		numbers: []columnNumbers{t.numbers[xi]},
		gapped:  map[int]bool{},
	}
	for _, name := range names {
		for _, m := range ms {
			switch {
			case len(ms) == 1:
				wide.header = append(wide.header, name)
			case len(names) == 1:
				wide.header = append(wide.header, t.header[m])
			default:
				wide.header = append(wide.header, groupHeader(t.header[m], name))
			}
			if t.gapped[m] {
				wide.gapped[len(wide.numbers)] = true
			}
			wide.numbers = append(wide.numbers, t.numbers[m])
		}
	}
	return wide
}

// lineList is line numbers as a note gives them: 4; 4 and 9; or the
// first six and how many more.
func lineList(lines []int) string {
	each := make([]string, min(len(lines), 6))
	for i := range each {
		each[i] = strconv.Itoa(lines[i])
	}
	switch {
	case len(lines) > 6:
		return strings.Join(each, ", ") + fmt.Sprintf(" and %d more", len(lines)-6)
	case len(lines) > 1:
		return strings.Join(each[:len(each)-1], ", ") + " and " + each[len(each)-1]
	}
	return strings.Join(each, "")
}

// shortList is names, the first six and how many more.
func shortList(names []string) string {
	if len(names) > 6 {
		return strings.Join(names[:6], ", ") + fmt.Sprintf(" and %d more", len(names)-6)
	}
	return strings.Join(names, ", ")
}

// manyNames is names after commas, whole up to the maxLongNames a chart's
// series go to by themselves, and past it the first few and how many
// more: a heatmap's 48 half hours were each named in the summary (t472).
func manyNames(names []string) string {
	if len(names) > maxLongNames {
		return shortList(names)
	}
	return strings.Join(names, ", ")
}

// listedOr is A, B or C.
func listedOr(items []string) string {
	if len(items) < 2 {
		return strings.Join(items, "")
	}
	return strings.Join(items[:len(items)-1], ", ") + " or " + items[len(items)-1]
}
