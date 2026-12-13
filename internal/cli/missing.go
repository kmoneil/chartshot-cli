package cli

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
)

// --missing VALUES (t289): the numbers a logger writes for a fault
// (-999, 85.0), each read as a gap wherever it stands but in x. A
// sensor's -999 drawn as a reading pulled its line down to the floor,
// and --gaps, which reads a cell that is not a number as a gap, does
// not touch one that is.

// missingValue is one of --missing's numbers, as it was given and as a
// number, which a cell is compared with.
type missingValue struct {
	text string
	v    float64
}

// missingValues is --missing's numbers, or what is wrong with one.
func missingValues(given []string) ([]missingValue, string) {
	var out []missingValue
	for _, v := range given {
		for _, part := range splitList(v) {
			part = strings.TrimSpace(part)
			n, err := strconv.ParseFloat(part, 64)
			if err != nil || math.IsNaN(n) || math.IsInf(n, 0) {
				return nil, fmt.Sprintf("--missing takes numbers after commas, the values a logger writes for a fault (--missing -999,85.0), and was given `%s`", part)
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
