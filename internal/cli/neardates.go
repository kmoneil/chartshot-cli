package cli

import (
	"cmp"
	"fmt"
	"regexp"
	"strings"
)

// A column that is dates but for a cell, or dates in a form csv does not
// read, is labels to it: bars in the file's order, evenly apart, where
// its dates would stand on a time axis, and nothing said why (t563).

// datelike is a cell that has a date's shape in a form csv does not
// read: 10/25/26, 25.10.26, 5 Jan 2026, Jan 5, 2026, 20261025, and a day
// with more after it, 2026-01-05 3:04 PM.
var datelike = regexp.MustCompile(`(?i)^(?:(?:mon|tue|wed|thu|fri|sat|sun)[a-z]*,? )?(?:` +
	`\d{1,2}/\d{1,2}/\d{2}|[0-3]\d\.[01]\d\.\d{2}|\d{1,2}-\d{1,2}-[12]\d{3}` +
	`|\d{1,2}(?:st|nd|rd|th)?[ -]` + monthNamed + `\.?,?[ -](?:\d{2}|[12]\d{3})` +
	`|` + monthNamed + `\.? \d{1,2}(?:st|nd|rd|th)?,? [12]\d{3}` +
	`|[12]\d{3}[-/.]\d{1,2}[-/.]\d{1,2}` +
	`|(?:19|20)\d{2}(?:0[1-9]|1[0-2])(?:0[1-9]|[12]\d|3[01])` +
	`)(?:[ T,].*\d:\d{2}.*)?$`)

// nearDates is the note that column xi, which a chart of kind has as
// labels, is dates but for what notDates says. "" where it is none.
func (t *csvTable) nearDates(xi int, xKind, kind string) string {
	if xKind != "labels" && xKind != "numbers" || !onTimeAxis(kind) {
		return ""
	}
	why := t.notDates(xi)
	if why == "" {
		return ""
	}
	return doubt(t.header[xi] + " holds " + why + ": they are drawn as labels in the file's order, where dates alone, in one form, are put on a time axis")
}

// heldForDates is what column xi, of xKind, holds where dates are wanted:
// the dates it is but for one cell, named, or what its cells are.
func (t *csvTable) heldForDates(xi int, xKind string) string {
	if xKind == "time" {
		return "months, years, quarters or times of day"
	}
	return cmp.Or(t.notDates(xi), xKind)
}

// notDates is what keeps column xi, dates in most of its rows, from being
// a column of them: the first cell that is no date, or is one in a form
// csv does not read. "" for one that is not, and one readSlashedDates
// spoke of.
func (t *csvTable) notDates(xi int) string {
	// How many cells are of each form, and the first of them.
	type found struct {
		n     int
		first string
	}
	var read, slashes, near, none found
	for r, row := range t.rows {
		s := strings.TrimSpace(row[xi])
		f := &none
		if _, date := t.when(s); date {
			f = &read
		} else if slashed.MatchString(s) || yearSlashed.MatchString(s) {
			f = &slashes
		} else if datelike.MatchString(s) {
			f = &near
		}
		if f.n++; f.n == 1 {
			f.first = fmt.Sprintf("line %d's %s", t.lines[r], cutCell(s))
			if s == "" {
				f.first = fmt.Sprintf("line %d, which is blank", t.lines[r])
			}
		}
	}
	rows, dates := len(t.rows), read.n+slashes.n
	switch {
	case near.n > rows/2:
		return fmt.Sprintf("dates in a form csv does not read, as %s, not 2026-10-25, 25.10.2026 or 10/25/2026", near.first)
	case dates <= rows/2:
		return ""
	case dates < rows:
		odd := none
		if none.n == 0 {
			odd = near
		}
		return fmt.Sprintf("dates on %d of its %d rows, and not on %s", dates, rows, odd.first)
	case read.n > 0 && slashes.n > 0:
		return fmt.Sprintf("dates written two ways, as %s and %s", read.first, slashes.first)
	}
	return ""
}
