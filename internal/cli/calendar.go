package cli

import (
	"fmt"
	"slices"
	"time"
	"unicode/utf8"

	"github.com/kmoneil/chartshot-cli/internal/report"
)

// A calendar (t370): a number a day laid out as the weeks of a year, a
// column a week and a row a weekday, its colour the number. A year of
// commits is the usual one, a column of their times counted a day,
// where the option was otherwise written by hand.

// The calendar's room, in pixels at 12 px text: left of it for the
// weekdays' names, right of it for a year's, over it for the months',
// and under the last for the scale's key. A cell is square, as wide as
// the weeks leave room for, within the least and most a day reads at.
const (
	calendarLeft    = 44
	calendarRight   = 20
	calendarMonths  = 22
	calendarGap     = 18
	calendarKey     = 64
	calendarCellMin = 8
	calendarCellMax = 28
)

// calendarMistake is what is wrong with --type calendar and what was
// given with it, or "".
func (a csvAsk) calendarMistake() string {
	if a.kind != "calendar" {
		return ""
	}
	switch {
	case a.split || a.by != "":
		return "a calendar colours one number a day: leave out --split and --by, or draw one calendar a name"
	case len(a.marks) > 0 || a.markFrom != "":
		return "--mark and --mark-from draw a line across a line or bars, and a calendar is a grid of days: leave it out"
	case len(a.highlight) > 0:
		return "a calendar's colours are its numbers, and --highlight would grey some: leave it out"
	case a.log != "" || a.fromZero:
		return "--log and --from-zero are a line's y axis, and a calendar has none: its scale's ends are --min and --max"
	case a.target != "" || a.limit != "":
		return "--target and --limit hold bars or a line against a number, and a calendar has neither: leave it out"
	case a.labels:
		return "a calendar's day is a few pixels, too small for its number: leave out --labels, and --print lists each"
	case a.rolling > 0:
		return "--rolling draws a mean along a line, and a calendar is a grid of days: leave it out"
	case a.every != "" && a.every != "day":
		return fmt.Sprintf("a calendar is a cell a day, and --every %s puts the rows into %ss: leave it out, and the rows go into days by themselves", a.every, a.every)
	}
	return ""
}

// calendarDays is a with --every day where a calendar's rows are more
// than one a day: times, or a day written twice. A column of commits'
// times is counted a day, as each cell is (--count), or summed.
func (a csvAsk) calendarDays(t *csvTable, xi int) csvAsk {
	if a.kind != "calendar" || a.every != "" || t.xKind(xi) != "dates" {
		return a
	}
	seen := map[string]bool{}
	for _, at := range t.stamps(xi) {
		day := at.Format(time.DateOnly)
		if seen[day] || !at.Equal(time.Date(at.Year(), at.Month(), at.Day(), 0, 0, 0, 0, at.Location())) {
			a.every = "day"
			return a
		}
		seen[day] = true
	}
	return a
}

// calendarDay is one day of a calendar and its number.
type calendarDay struct {
	at time.Time
	v  float64
}

// days is p's one column a day, in date order, gaps left out.
func (p csvPlot) days() []calendarDay {
	t, i := p.t, p.ys[0]
	stamps := t.stamps(p.xi)
	var days []calendarDay
	for r, row := range t.rows {
		if v, gap, ok := t.cell(i, row[i]); ok && !gap {
			days = append(days, calendarDay{stamps[r], v})
		}
	}
	slices.SortStableFunc(days, func(a, b calendarDay) int { return a.at.Compare(b.at) })
	return days
}

// calendarYears is days put into their years, each its own calendar,
// in order; or all of them one calendar where they span no more than a
// year's 53 weeks, across New Year or not (t427): a rolling year from 15
// December was drawn as two calendars, a fortnight of December and the
// rest.
func calendarYears(days []calendarDay) [][]calendarDay {
	if len(days) > 0 && weeksSpanned(days[0].at, days[len(days)-1].at) <= 53 {
		return [][]calendarDay{days}
	}
	var years [][]calendarDay
	for _, d := range days {
		if n := len(years); n == 0 || years[n-1][0].at.Year() != d.at.Year() {
			years = append(years, nil)
		}
		years[len(years)-1] = append(years[len(years)-1], d)
	}
	return years
}

// weeksSpanned is how many columns of weeks a calendar from first to
// last takes: each week that has one of its days, Sunday first.
func weeksSpanned(first, last time.Time) int {
	start := first.AddDate(0, 0, -int(first.Weekday()))
	days := int(last.Sub(start).Hours()/24) + 1
	return (days + 6) / 7
}

// calendarCell is the side of a calendar's day in pixels: the width
// left for the widest year's weeks, kept to what a day reads at.
func (p csvPlot) calendarCell(years [][]calendarDay) int {
	weeks := 1
	for _, y := range years {
		weeks = max(weeks, weeksSpanned(y[0].at, y[len(y)-1].at))
	}
	right := calendarRight
	if len(years) > 1 {
		right += 24
	}
	cell := (p.canvasWidth() - calendarLeft - right) / weeks
	return min(max(cell, calendarCellMin), calendarCellMax)
}

// calendarTop is the top of the first calendar's days: under the title
// and the line under it, whose words the months' names were drawn over
// (t487), with the months' names over them.
func (p csvPlot) calendarTop() int {
	top := 12
	if p.title != "" {
		top = 44
	}
	if p.subtitle != "" {
		top += int(subtitleRoom * p.textScale())
	}
	return top + int(float64(calendarMonths)*p.textScale())
}

// calendarHeight is the height a calendar of p's days is laid out for:
// each year's seven rows of days, the months over each, and the key
// under the last; 0 where it has none.
func (p csvPlot) calendarHeight() int {
	days := p.days()
	if len(days) == 0 {
		return 0
	}
	years := calendarYears(days)
	cell := p.calendarCell(years)
	each := 7*cell + int(float64(calendarMonths+calendarGap)*p.textScale())
	return p.calendarTop() + len(years)*each - int(float64(calendarMonths)*p.textScale()) + int(calendarKey*p.textScale())
}

// calendarOption is p as a calendar: a year's days a calendar, a cell a
// day coloured by its number on a scale whose key is under the last, as
// a heatmap's is; a day with no row is an empty cell.
func (p csvPlot) calendarOption() (obj, []string, *report.Report) {
	t := p.t
	switch {
	case p.xKind != "dates":
		held := map[string]string{"time": "months, years, quarters or times of day", "numbers": "numbers", "labels": "labels"}[p.xKind]
		return nil, nil, invalidCSV(fmt.Sprintf("a calendar lays out days, and %s's %s holds %s", t.shown, t.header[p.xi], held),
			"-x names a column of dates (2026-01-05)")
	case len(p.ys) != 1:
		return nil, nil, csvUsage("a calendar colours one number a day, and %d columns would be drawn: -y names one, or --count counts the rows", len(p.ys))
	}
	days := p.days()
	if len(days) == 0 {
		return nil, nil, invalidCSV(t.shown+" has no numbers in its cells to colour", "-y names the column of numbers")
	}
	cells := make([]heatCell, len(days))
	for d, day := range days {
		cells[d] = heatCell{at: day.at.Format(time.DateOnly), v: day.v}
	}
	s := p.heatBounds(cells)
	i := p.ys[0]
	unit, _ := t.axisUnit(i)
	places, mark := t.places([]int{i})[0], t.mark(i)
	years := calendarYears(days)
	cell := p.calendarCell(years)
	scale := p.textScale()
	text := obj{{"fontSize", int(12 * scale)}}
	var o obj
	if p.title != "" {
		o = append(o, kv{"title", obj{{"text", p.title}, {"left", 16}, {"top", 12}}})
	}
	var calendars, series []any
	top := p.calendarTop()
	for k, year := range years {
		first, last := year[0].at, year[len(year)-1].at
		c := obj{{"range", []any{first.Format(time.DateOnly), last.Format(time.DateOnly)}}, {"top", top}, {"left", calendarLeft},
			{"cellSize", []any{cell, cell}}, {"orient", "horizontal"},
			{"itemStyle", obj{{"color", "rgba(0, 0, 0, 0)"}, {"borderColor", "rgba(128, 128, 128, 0.2)"}, {"borderWidth", 1}}},
			{"splitLine", obj{{"lineStyle", obj{{"color", "rgba(128, 128, 128, 0.5)"}, {"width", 1}}}}},
			{"dayLabel", append(obj{{"nameMap", []any{"", "Mon", "", "Wed", "", "Fri", ""}}}, text...)}, {"monthLabel", text}}
		// A year is named where there are two or more calendars, or one
		// runs across New Year; one year is in the description and the
		// title's to say.
		if len(years) > 1 || first.Year() != last.Year() {
			c = append(c, kv{"yearLabel", obj{{"show", true}, {"position", "right"}, {"fontSize", int(12 * scale)}}})
		} else {
			c = append(c, kv{"yearLabel", obj{{"show", false}}})
		}
		calendars = append(calendars, c)
		data := make([]any, len(year))
		for d, day := range year {
			data[d] = []any{day.at.Format(time.DateOnly), day.v}
		}
		series = append(series, obj{{"type", "heatmap"}, {"coordinateSystem", "calendar"}, {"calendarIndex", k}, {"name", t.header[i]}, {"data", data}})
		top += 7*cell + int(float64(calendarMonths+calendarGap)*scale)
	}
	key, ends := p.heatKey(s, cells, func(v float64) string { return labelText(v, places, mark, unit) })
	o = append(o, kv{"calendar", calendars}, kv{"visualMap", key}, kv{"series", series})
	return o, p.heatNotes(s, cells, ends), nil
}

// calendarSaid is a calendar's description after lead: its first day
// and its last, and its highest day and its lowest.
func (p csvPlot) calendarSaid(lead string) string {
	days := p.days()
	if len(days) == 0 {
		return altFitted(lead+".", nil)
	}
	i := p.ys[0]
	lead += ", " + days[0].at.Format(time.DateOnly) + " to " + days[len(days)-1].at.Format(time.DateOnly)
	lo, hi := days[0], days[0]
	for _, d := range days {
		if d.v < lo.v {
			lo = d
		}
		if d.v > hi.v {
			hi = d
		}
	}
	if lo.v == hi.v {
		return altFitted(lead+": each "+p.numberSaid(i, hi.v)+".", nil)
	}
	said := func(word string, d calendarDay) string {
		return fmt.Sprintf("%s %s on %s", word, p.numberSaid(i, d.v), d.at.Format(time.DateOnly))
	}
	for _, s := range []string{said("highest", hi) + ", " + said("lowest", lo), said("highest", hi)} {
		if one := lead + ": " + s + "."; utf8.RuneCountInString(one) <= altMost {
			return one
		}
	}
	return altFitted(lead+".", nil)
}
