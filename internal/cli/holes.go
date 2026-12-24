package cli

import (
	"fmt"
	"slices"
	"strings"
	"time"
)

// A line along a time axis was drawn straight across a stretch with no
// rows (t376): a sensor's reading a minute with 47 minutes missing read
// as a slope over them, and nothing said so. A row whose value is no
// number was drawn as a gap (t289); a row not there was not.

// hole is a stretch of a time axis with no rows where the rest come at
// one step: after the row after, at the time the next was due, and how
// many rows would have filled it.
type hole struct {
	after, rows int
	due         int64
}

// regularShare is how many of the steps between rows, at the least, lie
// within half a step of the usual one for the rows to be read as coming
// at that step: a month's 28 to 31 days do, and a few holes leave it so;
// an event's log, at no one step, has no holes.
const regularShare = 0.75

// holes is the stretches of p's time axis with no rows, where its rows
// come at a step, and the step; none where p is no line along a time
// axis, its rows are not in date order, or come at no one step. A
// stretch is a hole past one and a half steps. A row at the time of the
// one before it is no step: one written twice left the file no holes.
func (p csvPlot) holes() ([]hole, time.Duration) {
	if !p.timeAxis() || !lineKind(p.kind) || p.sideways() || p.valueX() || len(p.t.rows) < 3 {
		return nil, 0
	}
	at := make([]int64, len(p.t.rows))
	for r, row := range p.t.rows {
		ms, ok := p.t.when(strings.TrimSpace(row[p.xi]))
		if !ok || r > 0 && ms < at[r-1] {
			return nil, 0
		}
		at[r] = ms
	}
	steps := make([]int64, len(at)-1)
	for r := range steps {
		steps[r] = at[r+1] - at[r]
	}
	sorted := slices.Sorted(slices.Values(steps))
	for len(sorted) > 0 && sorted[0] == 0 {
		sorted = sorted[1:]
	}
	if len(sorted) < 2 {
		return nil, 0
	}
	step := sorted[len(sorted)/2]
	if weekdaysOnly(at, step, p.t.zone()) {
		// A market's or an office's days: a weekend is no hole, nor a
		// holiday, which a line of prices is drawn across.
		return nil, 0
	}
	regular := 0
	for _, s := range steps {
		if 2*s >= step && 2*s <= 3*step {
			regular++
		}
	}
	if float64(regular) < regularShare*float64(len(sorted)) {
		return nil, 0
	}
	var out []hole
	for r, s := range steps {
		if 2*s > 3*step {
			out = append(out, hole{after: r, due: at[r] + step, rows: max(1, int((s+step/2)/step)-1)})
		}
	}
	return out, time.Duration(step) * time.Millisecond
}

// weekdaysOnly is whether rows a day apart, as step says, are all on
// weekdays: a market's, an office's.
func weekdaysOnly(at []int64, step int64, zone *time.Location) bool {
	if time.Duration(step)*time.Millisecond != 24*time.Hour {
		return false
	}
	for _, ms := range at {
		if d := time.UnixMilli(ms).In(zone).Weekday(); d == time.Saturday || d == time.Sunday {
			return false
		}
	}
	return true
}

// broken is a series' data, an item a row, with a gap in each of holes,
// so that its line breaks there and is not drawn across it.
func broken(data compact, holes []hole) compact {
	if len(holes) == 0 || len(data) == 0 {
		return data
	}
	out := make(compact, 0, len(data)+len(holes))
	next := 0
	for r, item := range data {
		out = append(out, item)
		if next < len(holes) && holes[next].after == r {
			// At the time the next row was due: --print writes it so,
			// a row with no number.
			out = append(out, compact{holes[next].due, nil})
			next++
		}
	}
	return out
}

// holesNote says where the rows stop and start again, and that the line
// breaks there: the first three by the row before, and how many more.
func (p csvPlot) holesNote(holes []hole, step time.Duration) string {
	if len(holes) == 0 {
		return ""
	}
	said := make([]string, 0, 3)
	for _, h := range holes[:min(3, len(holes))] {
		said = append(said, fmt.Sprintf("%s missing after %s%s", plural(h.rows, "1 row", fmt.Sprintf("%d rows", h.rows)), strings.TrimSpace(p.t.rows[h.after][p.xi]), p.t.lineSaid(" (line %d)", p.t.lines[h.after])))
	}
	if more := len(holes) - len(said); more > 0 {
		said = append(said, fmt.Sprintf("%d more", more))
	}
	if len(holes) == 1 {
		return fmt.Sprintf("%s, where a row comes %s: the line breaks there, not drawn across it", said[0], everyStep(step))
	}
	return fmt.Sprintf("%d stretches with rows missing, where a row comes %s, and the line breaks at each, not drawn across it: %s", len(holes), everyStep(step), listed(said))
}

// everyStep is how often a row comes, as a person says it: every
// minute, every 5 minutes, every day; a calendar's week, month, quarter
// or year by its name, where in days it is 28 to 31 of them, or so.
func everyStep(step time.Duration) string {
	day := 24 * time.Hour
	switch {
	case step == 7*day:
		return "every week"
	case step >= 28*day && step <= 31*day:
		return "every month"
	case step >= 89*day && step <= 92*day:
		return "every quarter"
	case step >= 365*day && step <= 366*day:
		return "every year"
	}
	n, unit, _ := strings.Cut(howLong(step), " ")
	if n == "1" {
		return "every " + unit
	}
	return "every " + n + " " + unit
}
