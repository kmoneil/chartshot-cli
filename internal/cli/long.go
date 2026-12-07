package cli

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/kmoneil/chartshot-cli/internal/report"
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
func (t *csvTable) longTable(xi int, ask csvAsk) (wide *csvTable, mi int, notes []string, bad *report.Report) {
	var bi int
	switch {
	case ask.by != "":
		if bi, bad = t.column("--by", ask.by); bad != nil {
			return nil, -1, nil, bad
		}
		if bad = byUsage(t, xi, bi, ask.kind); bad != nil {
			return nil, -1, nil, bad
		}
	case ask.kind == "pie" || ask.kind == "scatter" || !t.xRepeats(xi):
		return nil, -1, nil, nil
	default:
		fits := t.nameColumns(xi)
		switch len(fits) {
		case 0:
			return nil, -1, nil, nil
		case 1:
			bi = fits[0]
		default:
			names := make([]string, len(fits))
			for n, c := range fits {
				names[n] = "--by " + t.header[c]
			}
			return nil, -1, []string{fmt.Sprintf("%s repeats, as in a long table, a row for each %s and name: %s draws a series for each name in it",
				t.header[xi], t.header[xi], listedOr(names))}, nil
		}
	}
	mi, others, bad := t.measure(xi, bi, ask.y)
	if bad != nil || mi < 0 {
		return nil, -1, nil, bad
	}
	wide, names, nameless, bad := t.widen(xi, bi, mi)
	if bad != nil {
		return nil, -1, nil, bad
	}
	note := fmt.Sprintf("a row for each %s and %s, so a series for each %s (%s), of %s",
		t.header[xi], t.header[bi], t.header[bi], shortList(names), t.header[mi])
	if len(others) > 0 {
		note += fmt.Sprintf(" (-y %s draws another)", listedOr(others))
	}
	notes = []string{note}
	if len(nameless) > 0 {
		notes = append(notes, fmt.Sprintf("%s no %s, so %s left out",
			plural(len(nameless), "line "+lineList(nameless)+" has", "lines "+lineList(nameless)+" have"),
			t.header[bi], plural(len(nameless), "it is", "they are")))
	}
	return wide, mi, notes, nil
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

// measure is the column of numbers a long table's series hold: the one -y
// names, or else the first column of numbers, with the others for the
// note. -1 when there is none, for the call to go on and say so as it
// does of any table.
func (t *csvTable) measure(xi, bi int, y string) (mi int, others []string, bad *report.Report) {
	if y != "" {
		ys, bad := t.named(y, xi)
		switch {
		case bad != nil:
			return 0, nil, bad
		case len(ys) > 1:
			return 0, nil, csvUsage("a long table draws one column for each name in %s, and -y names %d: give -y one of them", t.header[bi], len(ys))
		case ys[0] == bi:
			return 0, nil, csvUsage("-y names %s, the column of names --by splits by", t.header[bi])
		}
		return ys[0], nil, nil
	}
	mi = -1
	for c := range t.header {
		if c == xi || c == bi || !t.numeric(c) {
			continue
		}
		if mi < 0 {
			mi = c
		} else {
			others = append(others, t.header[c])
		}
	}
	return mi, others, nil
}

// widen is t with a row for each x, in the order they first come, and a
// column for each name in column bi, in the order they first come,
// holding column mi's cells: empty where a name has no row for an x, a
// gap. Each new column reads its numbers as mi's do. A row with no name
// is left out, and its line is in nameless; a name twice beside one x
// is an error: --by draws one value for each.
func (t *csvTable) widen(xi, bi, mi int) (wide *csvTable, names []string, nameless []int, bad *report.Report) {
	// column is each row's column in wide, found over every row before
	// any is written, so each name has one; 0 for a row with no name.
	column := make([]int, len(t.rows))
	known := map[string]int{}
	for r, row := range t.rows {
		name := strings.TrimSpace(row[bi])
		if name == "" {
			nameless = append(nameless, t.lines[r])
			continue
		}
		if known[name] == 0 {
			names = append(names, name)
			known[name] = len(names)
		}
		column[r] = known[name]
	}
	if len(names) == 0 {
		return nil, nil, nil, invalidCSV(fmt.Sprintf("%s's %s has no names to draw a series for", t.shown, t.header[bi]), "")
	}
	wide = &csvTable{
		shown: t.shown, comma: t.comma, above: t.above, below: t.below,
		header:  append([]string{t.header[xi]}, names...),
		numbers: []columnNumbers{t.numbers[xi]},
		gapped:  map[int]bool{},
	}
	for range names {
		wide.numbers = append(wide.numbers, t.numbers[mi])
	}
	if t.gapped[mi] {
		for c := range names {
			wide.gapped[c+1] = true
		}
	}
	at := map[string]int{}
	from := map[[2]string]int{}
	for r, row := range t.rows {
		if column[r] == 0 {
			continue
		}
		x, name := strings.TrimSpace(row[xi]), strings.TrimSpace(row[bi])
		if first, twice := from[[2]string{x, name}]; twice {
			return nil, nil, nil, invalidCSV(fmt.Sprintf("%s, line %d: %s is beside %s on line %d too, and --by draws one value for each %s and name",
				t.shown, t.lines[r], name, x, first, t.header[xi]), "one row for each: sum or pick them first")
		}
		from[[2]string{x, name}] = t.lines[r]
		w, ok := at[x]
		if !ok {
			w = len(wide.rows)
			at[x] = w
			wide.rows = append(wide.rows, append([]string{row[xi]}, make([]string, len(names))...))
			wide.lines = append(wide.lines, t.lines[r])
		}
		wide.rows[w][column[r]] = row[mi]
	}
	return wide, names, nameless, nil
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

// listedOr is A, B or C.
func listedOr(items []string) string {
	if len(items) < 2 {
		return strings.Join(items, "")
	}
	return strings.Join(items[:len(items)-1], ", ") + " or " + items[len(items)-1]
}
