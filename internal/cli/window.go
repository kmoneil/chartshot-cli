package cli

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/kmoneil/chartshot-cli/internal/report"
)

// --since and --until (t377): the rows of a longer file drawn, by their
// dates, both days drawn: the last quarter of a year's prices. A month
// or a year given is taken whole, --until 2026-11 to its last day.
// --rolling's means take in the rows before --since, so its first point
// is a mean of as many as the rest: a six months' chart with a 50-day
// mean whole was otherwise drawn by computing the means on the whole
// file and zooming the axis by hand. --every's periods and --top's sums
// are the window's.

// window is --since's and --until's dates as given, "" for one not.
type window struct{ since, until string }

// given is whether either is.
func (w window) given() bool { return w.since != "" || w.until != "" }

// said is the window as the flags gave it: --since 2026-10 --until 2026-12.
func (w window) said() string {
	var parts []string
	if w.since != "" {
		parts = append(parts, "--since "+w.since)
	}
	if w.until != "" {
		parts = append(parts, "--until "+w.until)
	}
	return strings.Join(parts, " ")
}

// windowMistake is what is wrong with --since and --until as given with
// the rest, or "".
func (a csvAsk) windowMistake() string {
	switch {
	case !a.window.given():
	case a.kind == "sankey" || a.kind == dependencyKind || curveKind(a.kind) || a.kind == parallelKind || a.kind == rangeKind || a.kind == "treemap" || a.kind == "likert":
		return fmt.Sprintf("%s draws the rows within dates, and --type %s's rows are not along dates: leave it out", a.window.said(), a.kind)
	}
	return ""
}

// windowFlagMistake is what is wrong with --to as given where the type
// is not a sankey's, a date's a window's end (--until), or "".
func (a csvAsk) windowFlagMistake() string {
	if a.kind == "sankey" || a.kind == dependencyKind || a.to == "" {
		return ""
	}
	if _, ok := whenIn(a.to, time.UTC); ok || slashed.MatchString(strings.TrimSpace(a.to)) {
		return fmt.Sprintf("--to names the column a sankey's flows end at; the rows within dates are --since DATE and --until DATE, either alone: --until %s", a.to)
	}
	return ""
}

// typedFirst is an option's name as it is often typed, and the one that
// does it: a window's start is --since, where --from was taken for
// --from-zero (t377).
var typedFirst = map[string]string{"from": "since"}

// dateSpan is the date s names, read as a cell of t is: from its start
// to the start of what follows the whole of it, a year, a month or a
// day; a time is both. A date written with slashes is read in the
// order the file's were (isoMark).
func (t *csvTable) dateSpan(s string) (from, to time.Time, ok bool) {
	s = strings.TrimSpace(isoMark(strings.TrimSpace(s), t.slashOrder))
	ms, ok := whenIn(s, t.zone())
	if !ok {
		return time.Time{}, time.Time{}, false
	}
	from = time.UnixMilli(ms).In(t.zone())
	switch {
	case year.MatchString(s):
		return from, from.AddDate(1, 0, 0), true
	case parsesAs(s, "2006-01", "01.2006"):
		return from, from.AddDate(0, 1, 0), true
	case parsesAs(s, "2006-01-02", "2.1.2006"):
		return from, from.AddDate(0, 0, 1), true
	}
	return from, from.Add(time.Millisecond), true
}

// parsesAs is whether s is written in one of layouts.
func parsesAs(s string, layouts ...string) bool {
	for _, layout := range layouts {
		if _, err := time.Parse(layout, s); err == nil {
			return true
		}
	}
	return false
}

// windowed keeps of t's rows those dated within ask's window, in the
// file's order, and those before it that --rolling's means take in, how
// many of them t's lead; with the note that says what was kept, or the
// report of why nothing can be. A row's date is column xi's.
func (t *csvTable) windowed(xi int, ask csvAsk) ([]string, *report.Report) {
	w := ask.window
	if !w.given() {
		return nil, nil
	}
	if kind := t.xKind(xi); kind != "dates" {
		held := map[string]string{"time": "months, years, quarters or times of day", "numbers": "numbers", "labels": "labels"}[kind]
		return nil, csvUsage("%s draws the rows within dates, and %s's %s holds %s: -x names a column of dates", w.said(), t.shown, t.header[xi], held)
	}
	since, _, okSince := t.dateSpan(w.since)
	_, until, okUntil := t.dateSpan(w.until)
	switch {
	case w.since != "" && !okSince:
		return nil, csvUsage("--since takes a date as the file writes one (2026-10-01, or 2026-10 for the month whole), and was given `%s`", w.since)
	case w.until != "" && !okUntil:
		return nil, csvUsage("--until takes a date as the file writes one (2026-12-31, or 2026-12 for the month whole), and was given `%s`", w.until)
	case okSince && okUntil && !since.Before(until):
		return nil, csvUsage("--since %s is after --until %s", w.since, w.until)
	}
	stamps := t.stamps(xi)
	in := func(at time.Time) bool { return (!okSince || !at.Before(since)) && (!okUntil || at.Before(until)) }
	lead := t.leadFrom(stamps, since, okSince, ask)
	var rows [][]string
	var lines []int
	kept, before := 0, 0
	for r, row := range t.rows {
		switch at := stamps[r]; {
		case in(at):
			kept++
		case okSince && at.Before(since) && !at.Before(lead):
			before++
		default:
			continue
		}
		rows = append(rows, row)
		if r < len(t.lines) {
			lines = append(lines, t.lines[r])
		}
	}
	if kept == 0 {
		first, last := span(stamps)
		return nil, csvUsage("no row of %s is dated within %s: its dates run from %s to %s", t.shown, w.said(), first.Format(time.DateOnly), last.Format(time.DateOnly))
	}
	note := fmt.Sprintf("%s: %d of %d rows drawn", w.said(), kept, len(t.rows))
	if before > 0 {
		note += fmt.Sprintf(", and --rolling's means take in the %d before them", before)
	}
	t.rows, t.lines, t.lead = rows, lines, before
	return []string{note}, nil
}

// leadRows is how many rows before --since, or with --every periods,
// --rolling's means take in: N-1, or over candles the longest's; 0
// without --since.
func (a csvAsk) leadRows() int {
	n := a.rolling - 1
	if a.kind == "candlestick" && len(a.averages) > 0 {
		n = slices.Max(a.averages) - 1
	}
	if a.window.since == "" {
		return 0
	}
	return max(n, 0)
}

// leadFrom is the first date of the rows before since that --rolling's
// means take in, so that the first drawn is a mean of as many as the
// rest: N-1 dates before it, or N-1 of --every's periods before its
// own; over candles, as many as the longest mean needs. since itself
// where there is no --rolling, or no since. An exponential mean's
// (ema:N) is the file's first: it weighs every row before it, and over
// N-1 of them it drew another line than the whole file's (t540).
func (t *csvTable) leadFrom(stamps []time.Time, since time.Time, okSince bool, ask csvAsk) time.Time {
	n := ask.leadRows()
	if !okSince || n == 0 {
		return since
	}
	if ask.rollEMA {
		first, _ := span(stamps)
		return first
	}
	if ask.every != "" {
		return periodBack(ask.every, periodStart(ask.every, since), n)
	}
	var dates []time.Time
	for _, at := range stamps {
		if at.Before(since) && !slices.ContainsFunc(dates, at.Equal) {
			dates = append(dates, at)
		}
	}
	if len(dates) == 0 {
		return since
	}
	slices.SortFunc(dates, time.Time.Compare)
	return dates[max(0, len(dates)-n)]
}

// periodBack is the start of the period n before the one that starts at
// start.
func periodBack(period string, start time.Time, n int) time.Time {
	switch period {
	case "hour":
		return start.Add(-time.Duration(n) * time.Hour)
	case "day":
		return start.AddDate(0, 0, -n)
	case "week":
		return start.AddDate(0, 0, -7*n)
	case "month":
		return start.AddDate(0, -n, 0)
	case "quarter":
		return start.AddDate(0, -3*n, 0)
	}
	return start.AddDate(-n, 0, 0)
}

// leading is how many of t's first rows, arranged as drawn, start before
// --since, where --rolling's means take them in and they are not drawn;
// 0 where they take in none.
func (t *csvTable) leading(xi int, ask csvAsk) int {
	from, _, ok := t.dateSpan(ask.window.since)
	if !ok || ask.leadRows() == 0 || len(t.rows) == 0 {
		return 0
	}
	starts := t.starts
	if len(starts) != len(t.rows) {
		starts = t.stamps(xi)
	}
	n := 0
	for n < len(starts) && starts[n].Before(from) {
		n++
	}
	// One kept where none would be: a window inside one of --every's
	// periods.
	return min(n, len(t.rows)-1)
}

// leadIn is the rows --rolling's means took in before --since, which are
// not drawn: the table they lead, and how many lead it.
type leadIn struct {
	t *csvTable
	n int
}

// afterLead is t, its rows arranged as drawn, without those that start
// before the window's --since, which --rolling's means took in and are
// not drawn: those first, by their dates, or their periods' starts. The
// table they led is kept (led), for a candle's means, taken as it is
// drawn.
func (t *csvTable) afterLead(xi int, ask csvAsk) *csvTable {
	if t == nil {
		return t
	}
	n := t.leading(xi, ask)
	if n == 0 {
		return t
	}
	out := *t
	out.led, out.lead = &leadIn{t, n}, 0
	out.rows, out.lines = t.rows[n:], tail(t.lines, n)
	out.starts = tail(t.starts, n)
	if t.unrolled != nil {
		unrolled := *t.unrolled
		unrolled.rows, unrolled.lines = t.unrolled.rows[n:], tail(t.unrolled.lines, n)
		out.unrolled = &unrolled
	}
	return &out
}

// tail is s past its first n, or s where it is no longer.
func tail[T any](s []T, n int) []T {
	if len(s) < n {
		return s
	}
	return s[n:]
}
