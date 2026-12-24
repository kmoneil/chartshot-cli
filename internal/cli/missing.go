package cli

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/kmoneil/chartshot-cli/internal/report"
)

// --missing VALUES (t289): the numbers a logger writes for a fault
// (-999, 85.0), each read as a gap wherever it stands but in x. A
// sensor's -999 drawn as a reading pulled its line down to the floor,
// and --gaps, which reads a cell that is not a number as a gap, does
// not touch one that is.

// missingValue is one of --missing's numbers, as it was given and as a
// number, which a cell is compared with; or a window of dates, START/END
// or COLUMN=START/END, whose rows are read as gaps (t497): a sensor stuck
// at 4.2 for three hours writes a number no value tells from a true 4.2.
type missingValue struct {
	text string
	v    float64
	// span is whether it is a window, column the one column it is of, ""
	// for every one but x, and dates its START/END.
	span          bool
	column, dates string
}

// missingValues is --missing's numbers, or what is wrong with one.
func missingValues(given []string) ([]missingValue, string) {
	var out []missingValue
	for _, v := range given {
		for _, part := range splitList(v) {
			part = strings.TrimSpace(part)
			// A window has dates about its slash; n/a is a word.
			if strings.Contains(part, "/") && strings.ContainsAny(part, "0123456789") {
				column, dates, named := strings.Cut(part, "=")
				if !named {
					column, dates = "", part
				}
				out = append(out, missingValue{text: part, v: math.NaN(), span: true, column: strings.TrimSpace(column), dates: strings.TrimSpace(dates)})
				continue
			}
			n, err := strconv.ParseFloat(part, 64)
			if err != nil || math.IsNaN(n) || math.IsInf(n, 0) {
				return nil, fmt.Sprintf("--missing takes numbers after commas, the values a logger writes for a fault (--missing -999,85.0), or the rows within two dates, START/END, and was given `%s`", part)
			}
			out = append(out, missingValue{text: part, v: n})
		}
	}
	return out, ""
}

// withoutMissing is t with each cell but x's whose number is one of
// values emptied, a gap as any empty cell is, and a note for each column
// of how many and on which lines. It is done before the numbers are
// read for the chart, so that a fault's 85.0 gives a column of whole
// numbers no decimal place; a cell is read with the mark its column's
// numbers are read with, and compared as the file writes it, before
// --scale.
func (t *csvTable) withoutMissing(values []missingValue, decimal rune, xi int) (*csvTable, []string) {
	// The windows of dates are withoutSpans'.
	values = slices.DeleteFunc(slices.Clone(values), func(m missingValue) bool { return m.span })
	if len(values) == 0 {
		return t, nil
	}
	t.readNumbers(decimal, xi)
	out := *t
	out.rows = make([][]string, len(t.rows))
	// found is, for each column, the lines each value was found on.
	found := make([][][]string, len(t.header))
	seen := make([]bool, len(values))
	for r, row := range t.rows {
		out.rows[r] = row
		copied := false
		for i, s := range row {
			if i == xi || i >= len(t.header) {
				continue
			}
			n, gap, ok := cell(s, t.mark(i))
			at := missingAt(values, n)
			if !ok || gap || at < 0 {
				continue
			}
			if found[i] == nil {
				found[i] = make([][]string, len(values))
			}
			found[i][at] = append(found[i][at], strconv.Itoa(t.lines[r]))
			seen[at] = true
			if !copied {
				out.rows[r], copied = slices.Clone(row), true
			}
			out.rows[r][i] = ""
		}
	}
	var notes []string
	for i, each := range found {
		if each != nil {
			notes = append(notes, doubt(missingNote(t.header[i], values, each)))
		}
	}
	var unseen []string
	for at, m := range values {
		if !seen[at] {
			unseen = append(unseen, m.text)
		}
	}
	if n := len(unseen); n > 0 {
		notes = append(notes, fmt.Sprintf("--missing's %s %s in no cell but x's", listed(unseen), plural(n, "is", "are")))
	}
	return &out, notes
}

// missingAt is the place among values of the one n is, or -1.
func missingAt(values []missingValue, n float64) int {
	for at, m := range values {
		if m.v == n {
			return at
		}
	}
	return -1
}

// missingNote says how many cells of the column named were read as gaps,
// and where each value was: "--missing read 3 cells of temp as gaps:
// -999 on lines 4 and 9, 85.0 on line 12".
func missingNote(column string, values []missingValue, lines [][]string) string {
	var parts []string
	n := 0
	for at, found := range lines {
		if len(found) == 0 {
			continue
		}
		n += len(found)
		parts = append(parts, values[at].text+" on "+linesSaid(found))
	}
	return fmt.Sprintf("--missing read %d %s of %s as %s: %s", n, plural(n, "cell", "cells"), column, plural(n, "a gap", "gaps"), strings.Join(parts, ", "))
}

// withoutSpans is t with the rows --missing's windows date read as gaps,
// each cell but x's emptied, or the one column's a window names, and a
// note of how many for each; or the report of a window that cannot be
// read. A row's date is column xi's, and a window's are read as --since
// and --until are: a day whole, a time to that instant.
func (t *csvTable) withoutSpans(xi int, values []missingValue) ([]string, *report.Report) {
	var notes []string
	var stamps []time.Time
	for _, m := range values {
		if !m.span {
			continue
		}
		if stamps == nil {
			if t.xKind(xi) != "dates" {
				return nil, csvUsage("--missing %s reads the rows within two dates as gaps, and %s's %s holds no dates: -x names a column of dates", m.text, t.shown, t.header[xi])
			}
			stamps = t.stamps(xi)
		}
		note, bad := t.withoutSpan(xi, m, stamps)
		if bad != nil {
			return nil, bad
		}
		notes = append(notes, note)
	}
	return notes, nil
}

// withoutSpan is withoutSpans for the one window m, the rows dated
// stamps: its note, or why it cannot be read.
func (t *csvTable) withoutSpan(xi int, m missingValue, stamps []time.Time) (string, *report.Report) {
	start, end, _ := strings.Cut(isoMark(m.dates, t.slashOrder), "/")
	from, _, ok := t.dateSpan(start)
	_, to, also := t.dateSpan(end)
	if !ok || !also || !from.Before(to) {
		return "", csvUsage("--missing takes a window as START/END, two dates as the file writes them, the first before the second (2026-10-24T09:00/2026-10-24T12:00), and was given `%s`", m.text)
	}
	only, of := -1, "every column"
	if m.column != "" {
		i, bad := t.column("--missing", m.column)
		if bad != nil {
			return "", bad
		}
		only, of = i, t.header[i]
	}
	var lines []int
	if t.whole == nil {
		t.whole = slices.Clone(t.rows)
	}
	for r := range t.rows {
		if !stamps[r].Before(from) && stamps[r].Before(to) && t.emptied(r, xi, only) {
			lines = append(lines, t.lines[r])
		}
	}
	if len(lines) == 0 {
		return fmt.Sprintf("--missing's %s holds no row with a number to read as a gap", m.text), nil
	}
	return doubt(fmt.Sprintf("--missing read %s of %s as %s, %s to %s (lines %d to %d)", plural(len(lines), "1 row", fmt.Sprintf("%d rows", len(lines))), of,
		plural(len(lines), "a gap", "gaps"), strings.TrimSpace(start), strings.TrimSpace(end), slices.Min(lines), slices.Max(lines))), nil
}

// emptied empties row r's cells but x's, or column only's alone where it
// is one, on a copy of the row, and is whether any held something.
func (t *csvTable) emptied(r, xi, only int) bool {
	row, copied := t.rows[r], false
	for i, s := range row {
		if i == xi || i >= len(t.header) || only >= 0 && i != only || strings.TrimSpace(s) == "" {
			continue
		}
		if !copied {
			row, copied = slices.Clone(row), true
			t.rows[r] = row
		}
		row[i] = ""
	}
	return copied
}
