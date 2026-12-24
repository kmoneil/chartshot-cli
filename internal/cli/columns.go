package cli

import (
	"cmp"
	"context"
	"flag"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/kmoneil/chartshot-cli/internal/report"
)

// csv --columns (t161): each column of the file as csv reads it, and no
// option: whether a blank and the rows were taken as meant, and which
// columns hold a story, without jq or a script of one's own.

// columnsTake is the options --columns reads the file by: those that
// change how a cell is read, and --json. Any other draws, and is refused.
var columnsTake = []string{"columns", "dates", "decimal", "gaps", "json"}

// csvColumns is csv --columns: the file read as a chart is read, its
// decimal mark as --decimal says, and with --gaps its cells that are not
// numbers in a column mostly of numbers kept as gaps; each column said
// on a line of stdout, and how the file was read on stderr.
func csvColumns(ctx context.Context, inv *Invocation, fs *flag.FlagSet, decimal, dates string, gaps bool) report.Report {
	var other string
	fs.Visit(func(f *flag.Flag) {
		if other == "" && !slices.Contains(columnsTake, f.Name) {
			other = dashed(f.Name)
		}
	})
	if other != "" {
		return inv.usagef("--columns reads the file and draws nothing: leave out %s", other)
	}
	mark, bad := decimalMark(decimal)
	if bad != nil {
		return *bad
	}
	// A row of another length is left out and named, as the commands
	// to look with first (t397).
	t, bad := readCSV(ctx, inv, inv.Args[0], csvReading{dates: dates, decimal: mark, gaps: gaps, looking: true})
	if bad != nil {
		return *bad
	}
	// The rows under the table that are not data (a total, a source) are
	// left out as a chart along the first column leaves them out.
	if bad := t.footer(0); bad != nil {
		return *bad
	}
	notes := slices.Concat(nonEmpty([]string{t.readAs}), t.readDates, t.readNumbers(mark, 0), nonEmpty([]string{t.aroundNote()}))
	if gaps {
		t.gapBadCells(-1)
	}
	wide := 0
	for _, name := range t.header {
		wide = max(wide, min(len([]rune(oneLine(name))), 28))
	}
	var text strings.Builder
	fmt.Fprintf(&text, "%s: %d %s, %d %s\n", t.shown, len(t.header), plural(len(t.header), "column", "columns"), len(t.rows), plural(len(t.rows), "row", "rows"))
	var columns []report.Column
	for i, name := range t.header {
		c := t.columnRead(i)
		columns = append(columns, c)
		line := c.Reads + ": " + c.Said
		if c.Blank > 0 && c.Reads != "empty" {
			line += fmt.Sprintf("; %d blank", c.Blank)
		}
		name = oneLine(name)
		fmt.Fprintf(&text, "  %s%s  %s\n", name, strings.Repeat(" ", max(wide-len([]rune(name)), 0)), line)
	}
	notes, aside := csvAside(notes, 0)
	return t.looked(report.Report{Text: report.Lines(text.String()), Aside: aside, Notes: notes, Columns: columns})
}

// columnRead is column i as csv reads it, as xKind, numeric and the
// Likert chart's scales do, of the cells that hold something: dates,
// time, numbers, answers on a scale, labels, numbers or dates with a
// cell that is not one (mixed), or nothing at all (empty).
func (t *csvTable) columnRead(i int) report.Column {
	c := report.Column{Name: t.header[i]}
	var cells []string
	for _, row := range t.rows {
		if s := strings.TrimSpace(row[i]); s != "" {
			cells = append(cells, s)
		} else {
			c.Blank++
		}
	}
	allOf := func(ok func(string) bool) bool {
		return len(cells) > 0 && !slices.ContainsFunc(cells, func(s string) bool { return !ok(s) })
	}
	switch {
	case len(cells) == 0:
		c.Reads, c.Said = "empty", "no cell holds anything"
	case allOf(func(s string) bool { _, ok := t.when(s); return ok }):
		c.Reads, c.Said = "dates", t.datesSaid(i, c.Blank)
	case allOf(timeish.MatchString):
		c.Reads, c.Said = "time", fmt.Sprintf("%s to %s, kept as labels", cells[0], cells[len(cells)-1])
	case len(t.badDates(i)) > 0:
		// Dates, and a cell written as one that is none (t312): named,
		// where the note of a column of no numbers named the first date.
		bad := t.badDates(i)
		c.Reads, c.Said = "mixed", fmt.Sprintf("%s, and %s, which %s no date: as x csv refuses it", t.datesSaid(i, 0), badCellList(bad), plural(len(bad), "is", "are"))
	case t.numeric(i):
		c.Reads, c.Said = "numbers", t.numbersSaid(i)
	case scaleOf(distinct(cells)) != nil:
		c.Reads, c.Said = "answers", answersSaid(cells)
	case t.leftOutNote(i) != "":
		c.Reads, c.Said = "mixed", strings.TrimPrefix(t.leftOutNote(i), "left out: ")+": csv leaves the column out"
	default:
		c.Reads, c.Said = "labels", namesSaid(cells)
	}
	return c
}

// datesSaid is column i's dates, the first to the last, and how many;
// with blank cells, that as x it is read as labels, as xKind reads it.
func (t *csvTable) datesSaid(i, blank int) string {
	var stamps []int64
	for _, row := range t.rows {
		if ms, ok := t.when(row[i]); ok {
			stamps = append(stamps, ms)
		}
	}
	first, last := slices.Min(stamps), slices.Max(stamps)
	said := fmt.Sprintf("%s to %s, %d %s", dateCell(t, i, first), dateCell(t, i, last), len(distinctInts(stamps)), plural(len(distinctInts(stamps)), "date", "dates"))
	if blank > 0 {
		said += ", and as x its blank cells make it labels"
	}
	return said
}

// dateCell is the cell of column i whose date is ms, as the file writes it.
func dateCell(t *csvTable, i int, ms int64) string {
	for _, row := range t.rows {
		if at, ok := t.when(row[i]); ok && at == ms {
			return strings.TrimSpace(row[i])
		}
	}
	return ""
}

// distinctInts is vs, each once.
func distinctInts(vs []int64) []int64 {
	out := slices.Clone(vs)
	slices.Sort(out)
	return slices.Compact(out)
}

// numbersSaid is column i's numbers, the least to the largest, written
// as a label writes them, in the file's unit and marks; and how its
// cells that are not numbers are read, where --gaps keeps them as gaps.
func (t *csvTable) numbersSaid(i int) string {
	least, most := math.Inf(1), math.Inf(-1)
	for _, row := range t.rows {
		if v, gap, ok := t.cell(i, row[i]); ok && !gap {
			least, most = min(least, v), max(most, v)
		}
	}
	unit, _ := t.axisUnit(i)
	places, mark := t.places([]int{i})[0], t.mark(i)
	said := labelText(least, places, mark, unit) + " to " + labelText(most, places, mark, unit)
	if mark == ',' && (places > 0 || max(math.Abs(least), math.Abs(most)) >= 1000) {
		// Where the mark shows: 1.200 is twelve hundred.
		said += ", a decimal comma"
	}
	if n := t.numbers[i].gapped; n > 0 {
		said += fmt.Sprintf(", %d %s that %s not a number kept as a gap (--gaps)", n, plural(n, "cell", "cells"), plural(n, "is", "are"))
	}
	return said
}

// answersSaid is a column of answers on a scale: the least and the most
// given, as the file writes them, and how many different ones.
func answersSaid(cells []string) string {
	given := distinct(cells)
	scale := scaleOf(given)
	at := func(s string) int { return slices.Index(scale, strings.ToLower(s)) }
	slices.SortFunc(given, func(a, b string) int { return cmp.Compare(at(a), at(b)) })
	return fmt.Sprintf("%s to %s, %d different %s given", given[0], given[len(given)-1], len(given), plural(len(given), "answer", "answers"))
}

// namesSaid is a column of labels: how many names, and the most common
// few with their rows; or, where each is on one row, that it is so.
func namesSaid(cells []string) string {
	counts := map[string]int{}
	var names []string
	for _, s := range cells {
		if counts[s] == 0 {
			names = append(names, s)
		}
		counts[s]++
	}
	if len(names) == len(cells) {
		return fmt.Sprintf("%d %s, each on one row", len(names), plural(len(names), "name", "names"))
	}
	slices.SortStableFunc(names, func(a, b string) int { return cmp.Compare(counts[b], counts[a]) })
	var few []string
	for _, n := range names[:min(3, len(names))] {
		few = append(few, fmt.Sprintf("%s %d", n, counts[n]))
	}
	if len(names) > 3 {
		few = append(few, fmt.Sprintf("%d more", len(names)-3))
	}
	return fmt.Sprintf("%d %s, %s", len(names), plural(len(names), "name", "names"), listed(few))
}
