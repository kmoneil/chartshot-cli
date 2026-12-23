package cli

import (
	"fmt"
	"strings"
)

// A column logged less often than the rows (t481): a validation loss
// every hundredth step beside a training loss at each. Its numbers have
// none beside them, so it was lone dots, and on an axis of labels only
// the dots at a label drawn, two of 26. Evenly spaced, the rows between
// were never going to have a number, and are no gaps: its line is joined
// across them.

// loggedEvery is how many rows apart column i's numbers stand, 2 or
// more, where they are three or more and evenly spaced, the last perhaps
// sooner (a run's last step); 0 where they are not: a row missed is then
// a gap.
func (t *csvTable) loggedEvery(i int) (every, numbers int) {
	last, short := -1, false
	for r, row := range t.rows {
		if _, gap, ok := t.cell(i, row[i]); gap || !ok {
			continue
		}
		numbers++
		if last >= 0 {
			switch step := r - last; {
			case step < 2 && every == 0, short, every > 0 && step > every:
				return 0, 0
			case every == 0:
				every = step
			case step < every:
				short = true
			}
		}
		last = r
	}
	if numbers < 3 {
		return 0, 0
	}
	return every, numbers
}

// lineData is series s, column i's, with its data: joined across the
// rows between numbers evenly spaced, else with a symbol on each number
// that stands alone (lonePoints), every one drawn: on an axis of labels
// the server draws a point's where its label is, unless told.
func (p csvPlot) lineData(s obj, i int, data compact) (obj, compact) {
	if p.joins(i) {
		return append(s, kv{"connectNulls", true}), data
	}
	marked := lonePoints(p.kind, len(p.t.rows), data)
	if len(data) > 0 && &marked[0] != &data[0] {
		s = append(s, kv{"showAllSymbol", true})
	}
	return s, marked
}

// joins is whether column i's line is joined across the rows between its
// numbers. A short line's is not, whose few gaps are seen for what they
// are; nor one against a target, whose stretches are of rows.
func (p csvPlot) joins(i int) bool {
	if p.kind != "line" || p.holds(i) {
		return false
	}
	if p.t.runsThrough(p.xi, i) {
		// A joined file's line, through the rows only another has.
		return true
	}
	if len(p.t.rows) <= shortLine {
		return false
	}
	every, _ := p.t.loggedEvery(i)
	return every > 0
}

// joinedNote says which lines are joined so, and how often each has a
// number; "" for none.
func (p csvPlot) joinedNote() string {
	var said []string
	for c, i := range p.ys {
		if every, numbers := p.t.loggedEvery(i); every > 0 && p.joins(i) && !p.t.runsThrough(p.xi, i) {
			name := p.t.asWritten(i)
			if p.groups != nil {
				name = p.seriesName(c) + " in " + p.panelWritten(p.panelOf(c))
			}
			said = append(said, fmt.Sprintf("%s has a number every %d rows (%d of them)", name, every, numbers))
		}
	}
	if len(said) == 0 {
		return ""
	}
	if len(said) > 3 {
		said = append(said[:3], fmt.Sprintf("and %d more so", len(said)-3))
	}
	return strings.Join(said, "; ") + ": joined across the rows between, which are not gaps"
}
