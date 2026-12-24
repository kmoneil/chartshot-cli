package cli

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/kmoneil/chartshot-cli/internal/report"
)

// grouped is whether the rows of one name along x are put into one:
// --count, --sum, or --mean without --every, which puts them into
// periods instead.
func (a csvAsk) grouped() bool {
	return a.every == "" && (a.count || a.sum || a.mean)
}

// averaging is how the rows put into one are averaged: "median" with
// --median, "mean" with --mean, else "" (summed or counted).
//
// A mean with --spread is "mean sd", "mean se" or "mean ci": its rows'
// spread is kept for each in place of their lowest and highest
// (lowHighs.put).
func (a csvAsk) averaging() string {
	switch {
	case a.median:
		return "median"
	case a.mean && a.spread != "":
		return "mean " + a.spread
	case a.mean:
		return "mean"
	}
	return ""
}

// groupMistake is what is wrong with --count, --sum and --mean as they
// were given together, or "".
func (a csvAsk) groupMistake() string {
	switch {
	case a.median && (a.count || a.sum):
		return "--median takes the middle of a column's numbers for each name, and --count and --sum count or add them up: give one"
	case a.median && (a.kind == "number" || a.kind == "sparkline"):
		return "--median is of the rows put into one along x, and a tile or a sparkline draws a column alone: --mean or --last"
	case a.count && (a.sum || a.mean):
		return "--count counts the rows of each name, and --sum and --mean are of a column's numbers: give one"
	case a.sum && a.mean:
		return "--sum adds up the rows of each name and --mean averages them: give one"
	case a.sum && a.every != "":
		return "--every sums each period already: leave out --sum, or give --mean to average"
	case a.count && a.y != "":
		return "--count counts rows, and -y names columns of numbers: --sum adds those up, and --by counts by a second column's names"
	case a.kind == "sankey" && (a.count || a.sum || a.mean):
		return "--count, --sum and --mean put the rows of one name into one, and a sankey adds up the rows between two names itself"
	}
	return a.nMistake()
}

// nMistake is what is wrong with -n as it was given, or "": it writes
// under each name along x how many rows --mean averaged into it, where
// the names are an axis's labels, one chart's.
func (a csvAsk) nMistake() string {
	switch {
	case !a.n:
	case !a.mean:
		return "-n writes how many rows each name's mean is of, under the name: give --mean"
	case a.every != "":
		return "-n writes under each name along x, and --every's periods are dates on a time axis, whose labels the server writes"
	case a.split || a.target != "" || a.limit != "":
		return "-n writes under each name along x on one chart of means, not with --split, --target or --limit"
	case slices.Contains([]string{"pie", "scatter", "likert", "sparkline", "number"}, a.kind):
		return "-n writes under each name along an axis, and --type " + a.kind + " has none"
	}
	return ""
}

// countOf is how many numbers the name along x was put into one from,
// as -n writes it: 12, or one for each series where they differ, 12,
// 9 in the series' order.
func (p csvPlot) countOf(name string) string {
	counts := p.t.counted[name]
	var each []string
	for _, i := range p.ys {
		n := 0
		if i < len(counts) {
			n = counts[i]
		}
		each = append(each, strconv.Itoa(n))
	}
	if len(slices.Compact(slices.Clone(each))) == 1 {
		return each[0]
	}
	return strings.Join(each, ", ")
}

// countName is the name of --count's series when --by names no column.
const countName = "count"

// nameTally is the names --count's --by counts, and which of them each
// row of the table is of: the columns its rows are put into (putInto),
// one a name.
type nameTally struct {
	names []string
	of    []int
}

// maxMade is the most cells csv makes a table of that its file does not
// hold: 64 MB of them, empty or 0.
const maxMade = 4_000_000

// madeCells is whether a table of rows by columns has more cells than csv
// makes, over one for each row of t that is in it. A file of 90 KB, each
// of its 8,000 rows another user's, took gigabytes (t557).
func (t *csvTable) madeCells(rows, columns int) bool {
	return int64(rows)*int64(columns)-int64(len(t.rows)) > maxMade
}

// ones is the table --count draws from: column xi, then a column of
// ones. Summed by name or by period, as any column is, a one a row is a
// count; and with by, a count for each name in that column, the names in
// the order they are met (nameTally).
func (t *csvTable) ones(xi int, by string, order []string) (*csvTable, *report.Report) {
	out := &csvTable{shown: t.shown, header: []string{t.header[xi], countName}, lines: t.lines, above: t.above, below: t.below, clock: t.clock, slashOrder: t.slashOrder, aims: t.aims}
	// x's cells are read with its own decimal mark: 10,5 came before 1,5,
	// as labels do, where --sum put them in order.
	out.numbers = []columnNumbers{{mark: t.mark(xi)}}
	for _, row := range t.rows {
		out.rows = append(out.rows, []string{row[xi], "1"})
	}
	if by == "" {
		return out, nil
	}
	bi, bad := t.column("--by", by)
	switch {
	case bad != nil:
		return nil, bad
	case bi == xi:
		return nil, csvUsage("--by names %s, which is along x: with --count it is a second column, whose names are counted for each of x's", by)
	}
	each := make([]string, len(t.rows))
	for r, row := range t.rows {
		each[r] = byName(row[bi])
	}
	// --order's names of this column first (byOrdered, t438).
	out.tallies = &nameTally{names: inOrder(each, order), of: make([]int, len(each))}
	at := namesAt(out.tallies.names)
	for r, name := range each {
		out.tallies.of[r] = at[name]
	}
	return out, nil
}

// namesAt is where each of names is among them.
func namesAt(names []string) map[string]int {
	at := make(map[string]int, len(names))
	for n, name := range names {
		at[name] = n
	}
	return at
}

// toGroup is t made ready for its rows to be put into one: the numbers
// along x put into --ranges' ranges, and with --count, the table of ones
// that is summed (ones), whose x is its first column and whose --by is
// done. drawn are the ranges drawn, and notes say what was done.
func (t *csvTable) toGroup(xi int, ask csvAsk) (_ *csvTable, _ int, by string, drawn, notes []string, _ *report.Report) {
	t, drawn, notes, bad := t.ranged(xi, ask)
	if bad != nil || !ask.count {
		return t, xi, ask.by, drawn, notes, bad
	}
	ones, bad := t.ones(xi, ask.by, ask.byOrder)
	return ones, 0, "", drawn, notes, bad
}

// byName is a cell of --by's column as a series' name: trimmed, and one
// with nothing in it said so, since a series must have a name.
func byName(cell string) string {
	if s := strings.TrimSpace(cell); s != "" {
		return s
	}
	return "(none)"
}

// byNames is t with the rows of one name in column xi put into one: the
// name, then each of the columns ys summed, or with how their mean or
// median, in its unit, the lowest and highest of each kept; a row a name, in the order the names are met. It is --every's
// table with names for periods. A row with nothing in column xi has no
// name to go under and is left out: blank is how many.
func (t *csvTable) byNames(xi int, ys []int, how string) (out *csvTable, blank int) {
	out = t.putInto(t.header[xi], ys, how)
	out.above, out.below = t.above, t.below
	// Its names are x's cells as written, read with x's decimal mark: 1,5
	// and 10,5 of a file of semicolons are numbers to inNumberOrder.
	out.numbers[0].mark = t.mark(xi)
	at := map[string]int{}
	var buckets []*bucket
	var names []string
	for r, row := range t.rows {
		name := strings.TrimSpace(row[xi])
		if name == "" {
			blank++
			continue
		}
		n, seen := at[name]
		if !seen {
			n = len(buckets)
			at[name] = n
			names = append(names, name)
			buckets = append(buckets, t.newBucket(time.Time{}, t.lines[r], ys))
		}
		buckets[n].add(t, r, ys, time.Time{})
	}
	places := t.places(ys)
	out.counted = map[string][]int{}
	for n, b := range buckets {
		out.rows = append(out.rows, b.cells(t, out, names[n], ys, places, how))
		out.lines = append(out.lines, b.line)
		// By the column each is in, x first.
		out.counted[names[n]] = append([]int{0}, b.counts...)
	}
	return out, blank
}

// blanks is the cells of one column with no number: how many each name
// along x has, of how many rows, the names in the order met, and the
// line of the first.
type blanks struct {
	names        []string
	under, of    map[string]int
	cells, first int
}

// blanksIn is column i's, a row with no name in column xi passed over.
func (t *csvTable) blanksIn(xi, i int) blanks {
	b := blanks{under: map[string]int{}, of: map[string]int{}}
	for r, row := range t.rows {
		name := strings.TrimSpace(row[xi])
		if name == "" {
			continue
		}
		b.of[name]++
		if _, gap, _ := t.cell(i, row[i]); !gap {
			continue
		}
		if b.cells == 0 {
			b.first = t.lines[r]
		}
		if b.under[name] == 0 {
			b.names = append(b.names, name)
		}
		b.cells++
		b.under[name]++
	}
	return b
}

// each is the names and how many of each one's rows are blank, three of
// them and a count of the rest.
func (b blanks) each() string {
	var said []string
	for _, name := range b.names[:min(len(b.names), 3)] {
		said = append(said, fmt.Sprintf("%s (%d of %d)", name, b.under[name], b.of[name]))
	}
	if more := len(b.names) - 3; more > 0 {
		said = append(said, count(more, "name")+" more")
	}
	return listed(said)
}

// blanksSaid says which cells of the columns ys hold no number and are
// left out where rows are put into one, by the name each is under in
// column xi, or with byLine by the first one's line: a total with four
// of its rows blank, in the hours of an outage, was drawn as if whole
// (t488). into is what the rows are put into, "sums". A column a note,
// three at most.
func (t *csvTable) blanksSaid(xi int, ys []int, into string, byLine bool) []string {
	var notes []string
	columns := 0
	for _, i := range ys {
		b := t.blanksIn(xi, i)
		if b.cells == 0 {
			continue
		}
		if columns++; columns > 3 {
			continue
		}
		where := ": " + b.each()
		if byLine {
			where = fmt.Sprintf(", the first on line %d", b.first)
		}
		notes = append(notes, doubt(fmt.Sprintf("%s: %s with no number %s left out of the %s%s", t.asWritten(i), count(b.cells, "cell"), plural(b.cells, "is", "are"), into, where)))
	}
	if more := columns - 3; more > 0 {
		notes = append(notes, doubt(fmt.Sprintf("%s more %s cells with no number left out", count(more, "column"), plural(more, "has", "have"))))
	}
	return notes
}

// inNumberOrder puts t's rows in the order of the numbers in column xi,
// which all its cells are: names that are numbers (a score from 1 to
// 10) read along an axis in their order, not the file's.
func (t *csvTable) inNumberOrder(xi int) {
	order := make([]int, len(t.rows))
	for r := range order {
		order[r] = r
	}
	at := func(r int) float64 {
		v, _, _ := t.cell(xi, strings.TrimSpace(t.rows[r][xi]))
		return v
	}
	slices.SortStableFunc(order, func(a, b int) int { return cmp.Compare(at(a), at(b)) })
	rows, lines := make([][]string, len(order)), make([]int, len(order))
	for n, r := range order {
		rows[n], lines[n] = t.rows[r], t.lines[r]
	}
	t.rows, t.lines = rows, lines
}

// groupedHow is how the rows of one name were put into one, as the
// summary says it.
func (a csvAsk) groupedHow() string {
	switch {
	case a.count:
		return "counted"
	case a.median:
		return "as medians"
	case a.floating:
		return "each its lowest to its highest"
	case a.mean:
		return "averaged"
	}
	return "summed"
}

// putInto is what the rows of one name are put into, in a word.
func (a csvAsk) putInto() string {
	switch {
	case a.median:
		return "medians"
	case a.floating:
		return "bars"
	case a.mean:
		return "means"
	}
	return "sums"
}

// nameless is how many of t's rows have nothing along x when rows are
// put into one by name: they are left out, and not among the rows the
// summary says were counted.
func (t *csvTable) nameless(xi int, ask csvAsk) int {
	if !ask.grouped() {
		return 0
	}
	n := 0
	for _, row := range t.rows {
		if strings.TrimSpace(row[xi]) == "" {
			n++
		}
	}
	return n
}

// groupedCount is counted's words for rows put into one by name:
// "5 names counted from 312 rows".
func (a csvAsk) groupedCount(n, rows int) string {
	what := plural(n, "name", "names")
	if a.ranges != "" {
		what = plural(n, "range", "ranges")
	}
	return fmt.Sprintf("%d %s %s from %d %s", n, what, a.groupedHow(), rows, plural(rows, "row", "rows"))
}

// nothingToGroup is the usage report for --sum or --mean of a table in
// which no name along x is on two rows: there is nothing to put into
// one, and the chart would be the one without it, called something it
// is not. --count of such a table is a one for each name, which is its
// answer.
func (t *csvTable) nothingToGroup(xi int, xKind string, ask csvAsk) *report.Report {
	seen := map[string]bool{}
	for _, row := range t.rows {
		seen[strings.TrimSpace(row[xi])] = true
	}
	if len(seen) == 1 && seen[""] {
		return csvUsage("%s has nothing in any row, so there are no names to put its rows under: -x names another column", t.header[xi])
	}
	if t.tallies != nil && t.madeCells(len(seen), len(t.tallies.names)) {
		return csvUsage("--count --by counts %s names beside each of %s in %s, more than csv makes a table of: --every puts dates into periods, --ranges numbers into ranges, and -x names a column of fewer",
			thousands(len(t.tallies.names)), thousands(len(seen)), t.header[xi])
	}
	if ask.count || len(seen) < len(t.rows) {
		return nil
	}
	flag, does, done := "--sum", "adds up", "added up"
	switch {
	case ask.median:
		flag, does, done = "--median", "takes the middle of", "taken as their middle"
	case ask.floating:
		// --low-high alone puts them into one as --mean does (t430).
		flag, does, done = "--low-high", "draws the lowest to the highest of", "drawn lowest to highest"
	case ask.mean:
		flag, does, done = "--mean", "averages", "averaged"
	}
	if ask.by != "" {
		// t is the long table put wide, a row for each x: the file's own
		// names may well repeat, and it is --by that left each one row.
		return csvUsage("%s %s the rows of one name along x, and --by %s leaves one row for each name in %s, a series for each of its own: leave out --by, and each name's rows are %s",
			flag, does, ask.by, t.header[xi], done)
	}
	hint := ""
	if xKind == "dates" {
		hint = ": --every week (or hour, day, month, quarter, year) puts dates into periods"
	}
	return csvUsage("%s %s the rows of one name along x, and no cell of %s is on two rows%s", flag, does, t.header[xi], hint)
}
