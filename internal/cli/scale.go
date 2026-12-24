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
	"github.com/kmoneil/chartshot-cli/internal/shell"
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
	// --missing's windows of dates, their rows read as gaps (t497).
	spans, bad := t.withoutSpans(xi, ask.missing)
	if bad != nil {
		return xi, nil, bad
	}
	notes, bad := t.scaled(xi, ask.scale)
	if bad != nil {
		return xi, nil, bad
	}
	for i, n := range t.numbers {
		if n.scale == 0 {
			continue
		}
		if bad := t.outgrown(i, "multiplied by "+formatNumber(n.scale)); bad != nil {
			return xi, nil, bad
		}
	}
	notes = append(spans, notes...)
	notes = append(notes, t.unscaledUnits(ask.unit == "")...)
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

// outgrown is the refusal of column i where a cell of it, multiplied by
// its factor, is past the largest number there is: +Inf was written in
// the option, which is then no JSON (t567). how says what the factor is.
func (t *csvTable) outgrown(i int, how string) *report.Report {
	for r, row := range t.rows {
		if v, gap, ok := t.cell(i, row[i]); ok && !gap && (math.IsInf(v, 0) || math.IsNaN(v)) {
			return t.tooLarge(r, fmt.Sprintf("%s's %s, %s, is", t.header[i], cutCell(strings.TrimSpace(row[i])), how))
		}
	}
	return nil
}

// tooLarge is the refusal of a number worked out at row r, which what
// says, past the largest there is; r is -1 where it is of every row.
func (t *csvTable) tooLarge(r int, what string) *report.Report {
	at := t.shown
	if r >= 0 && r < len(t.lines) {
		at += fmt.Sprintf(", line %d", t.lines[r])
	}
	return invalidCSV(at+": "+what+" past the largest number there is", "write the numbers in a larger unit: --scale by less than 1 does")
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
// note names it, or "": a tile's sum, --every's, --sum's. --every's
// --last takes each period's last row, and adds up none.
func (a csvAsk) summing() string {
	switch {
	case a.kind == "number" && !a.last && !a.mean:
		return "the tile adds up its rows"
	case a.every != "" && !a.mean && !a.last:
		return "--every adds up each " + a.every + "'s rows"
	case a.sum:
		return "--sum adds up each name's rows"
	}
	return ""
}

// unitOf is the unit --unit gives the column called name, as given: the
// one for every column, or its own pair's; "" when it gives none.
func (a csvAsk) unitOf(name string) string {
	if a.units == nil {
		return a.unit
	}
	for _, p := range a.units {
		if matching([]string{name}, p.column) != nil {
			return p.unit
		}
	}
	return ""
}

// summedNotes say where the columns ys are added up as ask draws them,
// and their names or --unit say a sum is the wrong number: a rate whose
// rows are not its unit apart, and percents. --unit req/min on a tile of
// requests a minute, a row every 5 minutes, wrote 2.6M req/min, a fifth
// of the day's requests and no rate, as the columns were named for
// their services (t462).
func (t *csvTable) summedNotes(xi int, ys []int, ask csvAsk) []string {
	how := ask.summing()
	if how == "" {
		return nil
	}
	instead := "--mean averages them"
	if ask.kind == "number" {
		instead = "--mean or --last draws one"
	}
	var notes, units []string
	inUnit := map[string][]int{}
	for _, i := range ys {
		if i >= len(t.numbers) || t.numbers[i].scale != 0 {
			continue
		}
		name, asked := t.header[i], unitNamed(unitTemplate(ask.unitOf(t.header[i])))
		if t.unit(i) == "%" || asked == "%" || saysPercent(name) {
			notes = append(notes, doubt(fmt.Sprintf("%s is in %%, and %s: a sum of percents is none, %s", name, how, instead)))
			continue
		}
		if note := t.rateNote(xi, []int{i}, rateOf(name), "", how, instead, false); note != "" {
			notes = append(notes, doubt(note))
			continue
		}
		if rateOf(asked) != 0 {
			if inUnit[asked] == nil {
				units = append(units, asked)
			}
			inUnit[asked] = append(inUnit[asked], i)
		}
	}
	// Said once for each unit: six services in req/min are one note.
	for _, unit := range units {
		cols := inUnit[unit]
		if note := t.rateNote(xi, cols, rateOf(unit), unit, how, instead, len(cols) == len(ys)); note != "" {
			notes = append(notes, doubt(note))
		}
	}
	return notes
}

// rateNote says that the columns cols are a rate a unit of time, as
// their name says or --unit's in, that how adds up: a total only where
// each row is the rate's unit, which the rows' dates along x say they
// are not, or say nothing of. every is whether cols are every column
// drawn, which --scale's factor alone multiplies.
func (t *csvTable) rateNote(xi int, cols []int, unit time.Duration, in, how, instead string, every bool) string {
	if unit == 0 {
		return ""
	}
	per := strings.TrimPrefix(howLong(max(unit, time.Minute)), "1 ")
	if unit == time.Second {
		per = "second"
	}
	names := make([]string, len(cols))
	for n, i := range cols {
		names[n] = t.header[i]
	}
	subject, its := names[0]+" is a rate a "+per, "its"
	if in != "" {
		listing := listed(names)
		if len(names) > 6 {
			listing = shortList(names)
		}
		subject = fmt.Sprintf("%s %s in %s, a rate a %s", listing, plural(len(names), "is", "are"), in, per)
		its = plural(len(names), "its", "their")
	}
	// --scale's words for a factor: alone for every column drawn, else a
	// pair for each.
	scale := func(by string) string {
		if every && len(cols) > 1 {
			return by
		}
		pairs := make([]string, len(names))
		for n, name := range names {
			pairs[n] = name + "=" + by
		}
		return shell.Word(strings.Join(pairs, ","))
	}
	if t.xKind(xi) == "dates" && len(t.rows) > 1 {
		if step := spacing(t.stamps(xi)); step > 0 {
			by := float64(step) / float64(unit)
			if math.Abs(by-1) < 0.01 {
				return "" // a row a minute of a rate a minute: its sum is the count
			}
			return fmt.Sprintf("%s, %s rows %s apart, and %s as if each were a %s: --scale %s counts each row's %s, or %s",
				subject, its, howLong(step), how, per, scale(formatNumber(math.Round(by*1000)/1000)), howLong(step), instead)
		}
	}
	return fmt.Sprintf("%s, and %s: a total only where each row is a %s; --scale %s counts N %ss a row, or %s",
		subject, how, per, scale("N"), per, instead)
}

// summedUnit is unit, as --unit gives it, for a sum of a column in it:
// a rate's time taken off (req of req/min, requests of requests per
// minute, none of rps), as rows added up count what the rate counts once
// --scale makes each its row's time; unit as it is where it says no rate.
func summedUnit(unit string) string {
	m := rateUnit.FindStringSubmatchIndex(unit)
	if m == nil {
		return unit
	}
	end := m[3]
	if m[4] >= 0 {
		end = m[5]
	}
	out := strings.TrimSpace(unit[:m[0]] + unit[end:])
	if unitNamed(out) == "" {
		return ""
	}
	return out
}

// unitAsSummed is unit, --unit's for some of the columns, as ask writes
// it: where it adds up rows, a rate's time taken off (summedUnit), and a
// note saying so; as it is, and "", elsewhere.
func (a csvAsk) unitAsSummed(unit string) (string, string) {
	how := a.summing()
	summed := summedUnit(unit)
	if how == "" || summed == unit {
		return unit, ""
	}
	was := unitNamed(unitTemplate(unit))
	if summed == "" {
		return "", fmt.Sprintf("%s, so the sums are written with no unit, not in %s, a rate", how, was)
	}
	return summed, fmt.Sprintf("%s, so the sums are in %s, not %s, a rate", how, unitNamed(unitTemplate(summed)), was)
}
