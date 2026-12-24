package cli

import (
	"fmt"
	"slices"
	"strings"

	"github.com/kmoneil/chartshot-cli/internal/report"
)

// A grid of one column of dates by two of its parts, -x date:month --by
// date:year, of numbers worked out along the dates themselves (t480): the
// months' returns by year, from daily prices, are each month's last
// price and its change from the month before, December's before
// January's, and then the grid. Laid out first, a row of the grid is one
// month of every year, and neither has a meaning along it.

// alongDates is the column of dates both -x and --by name a part of,
// where --every or --change is asked of its dates; "" where not.
func (a csvAsk) alongDates() string {
	x, _, ofX := strings.Cut(a.x, ":")
	by, _, ofBy := strings.Cut(a.by, ":")
	if !ofX || !ofBy || a.every == "" && !a.change || !strings.EqualFold(strings.TrimSpace(x), strings.TrimSpace(by)) {
		return ""
	}
	return strings.TrimSpace(x)
}

// afterColon is the part COLUMN:PART names.
func afterColon(s string) string {
	_, part, _ := strings.Cut(s, ":")
	return strings.TrimSpace(part)
}

// workedAlong is t with a row for each of its dates, or of --every's
// periods, holding the one column of numbers as it is there or changed
// from the one before; and ask with that done, its parts still to be
// laid out (withParts). t and ask as they are where alongDates is "", or
// a column's own name has the colon.
func (t *csvTable) workedAlong(ask csvAsk) (*csvTable, csvAsk, *report.Report) {
	column := ask.alongDates()
	if column == "" || slices.Contains(t.header, ask.x) || slices.Contains(t.header, ask.by) {
		return t, ask, nil
	}
	if ask.every == "quarter" {
		return nil, ask, csvUsage("--every quarter's periods are written Q1 2026, which has no %s or %s to lay them out by: --every month", afterColon(ask.x), afterColon(ask.by))
	}
	first := ask
	first.x, first.by, first.kind, first.order = column, "", "line", nil
	xi, bad := t.xRead(column)
	if bad != nil {
		return nil, ask, bad
	}
	t, notes := t.withoutMissing(ask.missing, ask.decimal, xi)
	notes = append(notes, t.readNumbers(ask.decimal, xi)...)
	xi, more, bad := t.prepared(xi, first)
	if bad != nil {
		return nil, ask, bad
	}
	notes = append(notes, more...)
	ys, _, bad := t.columns(xi, ask.y)
	switch {
	case bad != nil:
		return nil, ask, bad
	case len(ys) != 1:
		return nil, ask, csvUsage("a grid of %s by %s holds one column of numbers, and %d could be it: name the one with -y", ask.x, ask.by, len(ys))
	case t.xKind(xi) != "dates":
		return nil, ask, csvUsage("-x %s and --by %s take their parts of a column of dates, and %s holds none", ask.x, ask.by, column)
	}
	rows, unit := len(t.rows), t.unit(ys[0])
	t, xi, ys, _, more, bad = t.arranged(xi, ys, "dates", first)
	if bad != nil {
		return nil, ask, bad
	}
	notes = append(notes, more...)
	if ask.rebase != 0 {
		var said []string
		if t, said, bad = t.rebased(xi, ys, ask, nil); bad != nil {
			return nil, ask, bad
		}
		unit = ""
		notes = append(notes, said...)
	}
	if ask.change {
		var said string
		t, said = t.changed(xi, ys, false)
		unit = ""
		notes = append(notes, strings.Replace(said, "each bar is its row's", "each number is its row's", 1))
	}
	out := *t
	from := t.rows
	if ask.change && len(from) > 1 {
		// The first has none before it to change from, and a year of that
		// month alone would be an empty row of the grid.
		from, out.lines = from[1:], tail(t.lines, 1)
	}
	out.header = []string{column, t.header[ys[0]]}
	out.rows = make([][]string, len(from))
	for r, row := range from {
		out.rows[r] = []string{row[xi], row[ys[0]]}
		if ask.rebase != 0 {
			out.rows[r][1] = t.added(ys[0], []int{len(t.rows) - len(from) + r})
		}
		if ask.change && row[ys[0]] != "" {
			out.rows[r][1] += "%"
		}
	}
	out.lowHigh, out.each, out.starts = nil, nil, nil
	out.readDates = append(slices.Clone(notes), fmt.Sprintf("worked out along %s first, %s, and then laid out", column, first.counted(len(t.rows), rows)))
	// Done, and its cells written with a point.
	ask.y, ask.every, ask.change, ask.last, ask.mean, ask.lowHigh = "", "", false, false, false, false
	ask.missing, ask.decimal, ask.scale, ask.rebase, ask.window = nil, '.', "", 0, window{}
	if ask.unit == "" {
		ask.unit = unit
	}
	return &out, ask, nil
}
