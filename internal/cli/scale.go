package cli

import (
	"cmp"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/kmoneil/chartshot-cli/internal/report"
)

// A rate summed over time (t199): a column of requests a minute, a row
// every 5 minutes, summed into a tile wrote a fifth of the day's
// requests, 2.6M where 13.2M was right, and a reader trusts a tile; the
// fix was a second CSV, multiplied by a script of one's own. csv
// cannot know a column is a rate, but its name can say so (per_min,
// /s, rps), and a column in % summed is never a percent.

// prepared is t with --gaps' cells read as gaps, --scale's columns
// multiplied, and --low's and --high's taken out as each row's interval
// (intervalColumns); x's place in it after, and what stderr says of the
// scaling.
func (t *csvTable) prepared(xi int, ask csvAsk) (int, []string, *report.Report) {
	if ask.gaps {
		t.gapBadCells(xi)
	}
	notes, bad := t.scaled(xi, ask.scale)
	if bad != nil {
		return xi, nil, bad
	}
	notes = append(notes, t.unscaledUnits(ask.unit == "")...)
	if ask.rebase != 0 {
		more, bad := t.rebased(xi, ask.rebase)
		if bad != nil {
			return xi, nil, bad
		}
		notes = append(notes, more...)
	}
	if xi, bad = t.intervalColumns(xi, ask); bad != nil {
		return xi, nil, bad
	}
	// The rows within --since and --until (t377).
	more, bad := t.windowed(xi, ask)
	return xi, append(notes, more...), bad
}

// scaled is t with the columns pairs names, COLUMN=FACTOR and more after
// commas, multiplied by their factors as each cell is read (cell), and a
// note of each. A FACTOR alone multiplies every column but x and those
// named (t379): a file of a dozen columns in ms needed each named.
func (t *csvTable) scaled(xi int, pairs string) ([]string, *report.Report) {
	if strings.TrimSpace(pairs) == "" {
		return nil, nil
	}
	var notes []string
	every := 0.0
	for _, pair := range splitList(pairs) {
		column, factor, ok := strings.Cut(pair, "=")
		column, factor = strings.TrimSpace(column), strings.TrimSpace(factor)
		if !ok {
			column, factor = "", column
		}
		by, err := strconv.ParseFloat(factor, 64)
		switch {
		case !ok && err != nil:
			return nil, csvUsage("--scale takes COLUMN=FACTOR, or a FACTOR alone for every column, and was given `%s`", strings.TrimSpace(pair))
		case ok && (column == "" || factor == ""):
			return nil, csvUsage("--scale takes COLUMN=FACTOR, and was given `%s`", strings.TrimSpace(pair))
		case err != nil || by == 0 || math.IsInf(by, 0) || math.IsNaN(by):
			return nil, csvUsage("--scale %s takes a number to multiply by, not 0, and was given `%s`", cmp.Or(column, "alone"), factor)
		case !ok && every != 0:
			return nil, csvUsage("--scale gives every column a factor twice, %s and %s: give it one", formatNumber(every), formatNumber(by))
		case !ok:
			every = by
			continue
		}
		i, bad := t.column("--scale", column)
		switch {
		case bad != nil:
			return nil, bad
		case t.numbers[i].scale != 0:
			return nil, csvUsage("--scale names `%s` twice: give it one factor", t.header[i])
		}
		t.numbers[i].scale = by
		notes = append(notes, fmt.Sprintf("%s is multiplied by %s (--scale)", t.header[i], formatNumber(by)))
	}
	if every == 0 {
		return notes, nil
	}
	n := 0
	for i := range t.numbers {
		if i != xi && t.numbers[i].scale == 0 {
			t.numbers[i].scale = every
			n++
		}
	}
	if n > 0 {
		but := t.header[xi]
		if len(notes) > 0 {
			but += " and those named"
		}
		notes = append(notes, fmt.Sprintf("each column but %s is multiplied by %s (--scale)", but, formatNumber(every)))
	}
	return notes, nil
}

// unscaledUnits takes the unit its cells are written in off each column
// --scale multiplies by other than 1 or -1, whose numbers are no longer
// in it, and with say (no --unit given), says so and that --unit names
// the one they are in. Umsatz in € times 0.001 was said as 156,73 €, on
// an axis of €150, where the file wrote 156.733,16 € (t414).
func (t *csvTable) unscaledUnits(say bool) []string {
	var units []string
	names := map[string][]string{}
	for i := range t.numbers {
		unit, by := t.unit(i), t.numbers[i].scale
		if by == 0 || math.Abs(by) == 1 || unit == "" {
			continue
		}
		t.numbers[i].currencies, t.numbers[i].percent, t.numbers[i].before = nil, false, false
		if names[unit] == nil {
			units = append(units, unit)
		}
		names[unit] = append(names[unit], t.header[i])
	}
	if !say {
		return nil
	}
	var notes []string
	for _, unit := range units {
		n := names[unit]
		notes = append(notes, fmt.Sprintf("%s %s in %s in the file, and drawn with no unit, as --scale changes what %s numbers are in: --unit names the one %s in",
			listed(n), plural(len(n), "is", "are"), unit, plural(len(n), "its", "their"), plural(len(n), "it is", "they are")))
	}
	return notes
}

// rateUnit matches a name that says it is a rate in time, and its unit:
// requests_per_min, errors/s, rps.
var rateUnit = regexp.MustCompile(`(?i)(?:(?:^|[^a-z])per[ _-]?|/)(s|secs?|seconds?|m|mins?|minutes?|h|hrs?|hours?|d|days?)(?:[^a-z]|$)|(?:^|[^a-z])([rqt]p[smh])(?:[^a-z]|$)`)

// rateOf is the time a column named name is a rate in, a minute of
// requests_per_min; 0 where its name says none.
func rateOf(name string) time.Duration {
	m := rateUnit.FindStringSubmatch(name)
	switch {
	case m == nil:
		return 0
	case m[2] != "":
		return map[byte]time.Duration{'s': time.Second, 'm': time.Minute, 'h': time.Hour}[strings.ToLower(m[2])[2]]
	}
	return map[byte]time.Duration{'s': time.Second, 'm': time.Minute, 'h': time.Hour, 'd': 24 * time.Hour}[strings.ToLower(m[1])[0]]
}

// summing is what adds up the rows of a column as ask draws it, as a
// note names it, or "": a tile's sum, --every's, --sum's.
func (a csvAsk) summing() string {
	switch {
	case a.kind == "number" && !a.last && !a.mean:
		return "the tile adds up its rows"
	case a.every != "" && !a.mean:
		return "--every adds up each " + a.every + "'s rows"
	case a.sum:
		return "--sum adds up each name's rows"
	}
	return ""
}

// summedNotes say where the columns ys are added up as ask draws them,
// and their names say a sum is the wrong number: a rate whose rows are
// not its unit apart, and percents.
func (t *csvTable) summedNotes(xi int, ys []int, ask csvAsk) []string {
	how := ask.summing()
	if how == "" {
		return nil
	}
	instead := "--mean averages them"
	if ask.kind == "number" {
		instead = "--mean or --last draws one"
	}
	var notes []string
	for _, i := range ys {
		if i >= len(t.numbers) || t.numbers[i].scale != 0 {
			continue
		}
		name := t.header[i]
		if t.unit(i) == "%" || saysPercent(name) {
			notes = append(notes, doubt(fmt.Sprintf("%s is in %%, and %s: a sum of percents is none, %s", name, how, instead)))
			continue
		}
		if note := t.rateNote(xi, i, how, instead); note != "" {
			notes = append(notes, doubt(note))
		}
	}
	return notes
}

// rateNote says that column i is a rate, as its name says, that how adds
// up: a total only where each row is the rate's unit, which the rows'
// dates along x say they are not, or say nothing of.
func (t *csvTable) rateNote(xi, i int, how, instead string) string {
	unit := rateOf(t.header[i])
	if unit == 0 {
		return ""
	}
	name, per := t.header[i], strings.TrimPrefix(howLong(max(unit, time.Minute)), "1 ")
	if unit == time.Second {
		per = "second"
	}
	if t.xKind(xi) == "dates" && len(t.rows) > 1 {
		if step := spacing(t.stamps(xi)); step > 0 {
			by := float64(step) / float64(unit)
			if math.Abs(by-1) < 0.01 {
				return "" // a row a minute of a rate a minute: its sum is the count
			}
			return fmt.Sprintf("%s is a rate a %s, its rows %s apart, and %s as if each were a %s: --scale %s=%s counts each row's %s, or %s",
				name, per, howLong(step), how, per, name, formatNumber(math.Round(by*1000)/1000), howLong(step), instead)
		}
	}
	return fmt.Sprintf("%s is a rate a %s, and %s: a total only where each row is a %s; --scale %s=N counts N %ss a row, or %s",
		name, per, how, per, name, per, instead)
}
