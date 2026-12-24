package cli

import (
	"fmt"
	"slices"
	"strings"
	"time"
)

// A line along dates against its target (t229). A cold room's minutes
// against its limit of 8 C were drawn as bars, one a minute, 20,160 of
// them, that thin left alone and render refused for their size; and a
// line was refused with --limit. A run of dates now stays a line on its
// time axis, the limit across it as bars have it, and each stretch past
// it a red band, from its first reading past to the first back within,
// which the note names with how long it lasted.

// stretch is a run of rows past the target: from its first to its last,
// and back, the row after it, read within the target; -1 where the file
// ends past it, or a gap or a row with no target ends the run.
type stretch struct{ from, to, back int }

// missedBand is a stretch's band: the red of a miss, faint, so the line
// shows through it.
const missedBand = "rgba(216,49,46,0.18)"

// stretches is each run of rows that miss the target, in order. Rows
// missing after one (holes) end its run, as a blank cell does: a band ran
// over two hours nobody measured, from the one reading past (t545).
func (p csvPlot) stretches() []stretch {
	t, g, vi := p.t, *p.target, p.ys[0]
	var out []stretch
	open := false
	gaps, _ := p.holes()
	for r, row := range t.rows {
		v, gap, _ := t.cell(vi, row[vi])
		aim, known := g.level, !gap
		if known && g.column {
			var none bool
			aim, none, _ = t.cell(p.ys[1], row[p.ys[1]])
			known = !none
		}
		missing := false
		if known {
			missing, _ = g.past(v, aim)
		}
		switch {
		case missing && open:
			out[len(out)-1].to = r
		case missing:
			out = append(out, stretch{r, r, -1})
			open = true
		case open && known:
			out[len(out)-1].back = r
			open = false
		default:
			open = false
		}
		if len(gaps) > 0 && gaps[0].after == r {
			open, gaps = false, gaps[1:]
		}
	}
	return out
}

// targetLine is a line against its target: the target a dashed line
// across, or a stepped one of a column, and a range a band, as bars have
// them; and a note naming what misses it. A line that shows its points
// (lineSymbols) has each that misses in red, as bars have, and the note
// names them; a longer one, each stretch past it in a red band, and the
// note names the stretches.
func (p csvPlot) targetLine() (obj, []string) {
	g := *p.target
	o := p.axisOption()
	series := o[len(o)-1].v.([]any)
	values := slices.Clone(series[0].(obj))
	out := []any{}
	if g.column {
		out = append(out, steppedTargets(p.t.header[p.ys[1]], series[1].(obj))...)
	} else {
		values = append(values, g.marks("yAxis", false, p.roomUnder(o, "yAxis", false))...)
		o = p.reaching(o, "yAxis", false)
	}
	if keyOf(values, "showSymbol") == true {
		data, missed, _, _, _ := p.held()
		pairs := keyOf(values, "data").(compact)
		for r, d := range data {
			if miss, ok := d.(obj); ok && p.timeAxis() {
				data[r] = setKey(miss, "value", pairs[r])
			} else if !ok && p.timeAxis() {
				data[r] = pairs[r]
			}
		}
		values = setKey(values, "data", compact(data))
		o[len(o)-1].v = append([]any{values}, out...)
		return p.withLowHigh(o), []string{p.missNote(missed)}
	}
	runs := p.stretches()
	if bands := p.bands(runs); len(bands) > 0 {
		area, _ := keyOf(values, "markArea").(obj)
		if area == nil {
			area = obj{{"silent", true}}
		}
		held, _ := keyOf(area, "data").([]any)
		values = setKey(values, "markArea", setKey(area, "data", append(held, bands...)))
	}
	o[len(o)-1].v = append([]any{values}, out...)
	if len(runs) > 0 && !g.column {
		o = append(o[:len(o)-1:len(o)-1], kv{"visualMap", g.pastColours(p.colours[0])}, o[len(o)-1])
	}
	// With --low-high, its band about the line, which the line's own
	// colours, its means', leave unjudged: a day of 7.5 that reached 11
	// crosses a limit of 8. The band was not drawn here (t359).
	return p.withLowHigh(o), nonEmpty([]string{p.stretchNote(runs), p.bandPastNote()})
}

// bandPastNote names the rows whose band crosses the target, up to six,
// where --low-high draws one about a line: its lowest or highest row
// past it, though the line, their mean, may not be. "" for none, or
// without --low-high.
func (p csvPlot) bandPastNote() string {
	if !p.byExtremes() {
		return ""
	}
	_, missed, _, _, _ := p.held()
	if len(missed) == 0 {
		return ""
	}
	how, what := p.target.missWords(p.t.header[p.ys[len(p.ys)-1]])
	n, more := len(missed), ""
	if n > 6 {
		more = fmt.Sprintf(" and %d more", n-6)
	}
	return fmt.Sprintf("%d of %d %s %s %s at its lowest or highest, where the band crosses the line: %s%s",
		n, p.heldRows(), plural(n, "has a row", "have a row"), how, what, strings.Join(missed[:min(n, 6)], ", "), more)
}

// pastColours is the visualMap that draws a line red where it is past
// its target of one number or its range, and within, the palette's first
// colour, where it is not, the colour crossing at the target itself
// (t248). Under --dark a band was #34132b on #100c2a, all but unseen;
// the red line is plain there, and over noise about the limit, where 87
// bands read as a barcode, the line's colour still reads. The bands
// stay: they show when a stretch began and ended, down to the time
// axis. Each piece is given its colour, since one with none is drawn
// #006edd in either theme and a lone piece past the target leaves the
// rest of the line undrawn; so the blue is named, by its place where it
// can be, which the dark theme lifts (paletteColours). A column of
// targets has no one edge for pieces to follow: its bands alone mark it.
func (g target) pastColours(within string) obj {
	past := missedColour
	var pieces []any
	switch {
	case g.ranged:
		pieces = []any{
			obj{{"lt", g.low}, {"color", past}},
			obj{{"gte", g.low}, {"lte", g.level}, {"color", within}},
			obj{{"gt", g.level}, {"color", past}},
		}
	case g.atMost:
		pieces = []any{obj{{"lte", g.level}, {"color", within}}, obj{{"gt", g.level}, {"color", past}}}
	default:
		pieces = []any{obj{{"lt", g.level}, {"color", past}}, obj{{"gte", g.level}, {"color", within}}}
	}
	return obj{{"show", false}, {"seriesIndex", 0}, {"dimension", 1}, {"pieces", pieces}}
}

// steppedTargets is a column of targets as a grey dashed line, stepped,
// over a solid one of targetUnder that shows it on any colour: the
// series aims, as axisOption drew it, and named.
func steppedTargets(name string, aims obj) []any {
	line := obj{{"type", "dashed"}, {"width", targetWidth}, {"color", targetColour}}
	under := obj{{"type", "solid"}, {"width", targetWidth}, {"color", targetUnder}}
	data := aims[len(aims)-1]
	return []any{
		obj{{"type", "line"}, {"step", "middle"}, {"symbol", "none"}, {"lineStyle", under}, data},
		obj{{"name", name}, {"type", "line"}, {"step", "middle"}, {"symbol", "none"},
			{"lineStyle", line}, {"itemStyle", obj{{"color", targetColour}}}, data},
	}
}

// standings is where each of p's rows stands along x, as the xAxis of a mark
// or a band is given it: its date's milliseconds, its number on an axis
// of numbers, else its name, or where a row before it has that name its
// place among them. The server takes a name for its first row, and a peak
// in the sixth week of Mon to Sun was marked in the first (t546); and
// 1,900, a number as its file writes it, for none (t571).
func (p csvPlot) standings() []any {
	out := make([]any, len(p.t.rows))
	switch {
	case p.timeAxis():
		for r, row := range p.t.rows {
			out[r], _ = p.t.when(row[p.xi])
		}
	case p.valueX():
		for r, row := range p.t.rows {
			out[r], _, _ = p.t.cell(p.xi, strings.TrimSpace(row[p.xi]))
		}
	default:
		met := map[string]bool{}
		for r, name := range p.xNames() {
			if out[r] = name; met[name] {
				out[r] = r
			}
			met[name] = true
		}
	}
	return out
}

// bands is a markArea's pair for each stretch, along x from its first
// reading past to the first back within, or its last where none is.
func (p csvPlot) bands(runs []stretch) []any {
	if len(runs) == 0 {
		return nil
	}
	along := p.standings()
	var bands []any
	for _, s := range runs {
		end := s.to
		if s.back >= 0 {
			end = s.back
		}
		bands = append(bands, []any{
			obj{{"xAxis", along[s.from]}, {"itemStyle", obj{{"color", missedBand}}}},
			obj{{"xAxis", along[end]}},
		})
	}
	return bands
}

// stretchNote names the stretches past the target, up to six, each with
// when it began and ended and how long it lasted, and how many rows they
// hold.
func (p csvPlot) stretchNote(runs []stretch) string {
	t := p.t
	how, what := p.target.missWords(t.header[p.ys[len(p.ys)-1]])
	if len(runs) == 0 {
		return fmt.Sprintf("none of the %d is %s %s", p.heldRows(), how, what)
	}
	rows := 0
	var named []string
	for n, s := range runs {
		rows += s.to - s.from + 1
		if n < 6 {
			named = append(named, p.stretchText(s))
		}
	}
	more := ""
	if n := len(runs); n > 6 {
		more = fmt.Sprintf(" and %d more", n-6)
	}
	return fmt.Sprintf("%d %s %s %s, %d of %d rows, marked in red: %s%s", len(runs), plural(len(runs), "stretch", "stretches"),
		how, what, rows, p.heldRows(), strings.Join(named, "; "), more)
}

// stretchText is a stretch as the note names it: 2026-10-21 03:12 to
// 03:41 (29 minutes), from its first reading past to the first back
// within; to the end of the file, or to a gap, it lasted that long or
// more. Along anything but dates, its first and last names.
func (p csvPlot) stretchText(s stretch) string {
	names := p.plainNames()
	if !p.timeAxis() {
		if s.from == s.to {
			return names[s.from]
		}
		return names[s.from] + " to " + names[s.to]
	}
	stamps := p.t.stamps(p.xi)
	layout := clockOf(stamps)
	from := stamps[s.from]
	end, after := s.back, ""
	switch {
	case s.back < 0 && s.to == len(stamps)-1:
		end, after = s.to, ", the last row"
	case s.back < 0:
		end, after = s.to, ", then a gap"
	}
	if end == s.from {
		return from.Format(layout) + after
	}
	to := stamps[end]
	written := to.Format(layout)
	if layout != time.DateOnly && to.YearDay() == from.YearDay() && to.Year() == from.Year() {
		written = to.Format(strings.TrimPrefix(layout, time.DateOnly+" "))
	}
	or := ""
	if s.back < 0 {
		or = " or more"
	}
	return fmt.Sprintf("%s to %s%s (%s%s)", from.Format(layout), written, after, lasted(to.Sub(from)), or)
}

// clockOf is the layout the stamps are written in: to the second where
// one has seconds, the minute where one has a time of day, else the date.
func clockOf(stamps []time.Time) string {
	layout := time.DateOnly
	for _, s := range stamps {
		switch {
		case s.Second() != 0:
			return time.DateTime
		case s.Hour() != 0 || s.Minute() != 0:
			layout = "2006-01-02 15:04"
		}
	}
	return layout
}

// lasted is how long a stretch lasted as a person says it, in its two
// largest units: 29 minutes, 2 hours 10 minutes, 3 days.
func lasted(d time.Duration) string {
	unit := func(n int, one, many string) string { return fmt.Sprintf("%d %s", n, plural(n, one, many)) }
	days, hours := int(d/(24*time.Hour)), int(d%(24*time.Hour)/time.Hour)
	minutes, seconds := int(d%time.Hour/time.Minute), int(d%time.Minute/time.Second)
	parts := []string{}
	switch {
	case days > 0:
		parts = append(parts, unit(days, "day", "days"))
		if hours > 0 {
			parts = append(parts, unit(hours, "hour", "hours"))
		}
	case hours > 0:
		parts = append(parts, unit(hours, "hour", "hours"))
		if minutes > 0 {
			parts = append(parts, unit(minutes, "minute", "minutes"))
		}
	case minutes > 0:
		parts = append(parts, unit(minutes, "minute", "minutes"))
		if seconds > 0 {
			parts = append(parts, unit(seconds, "second", "seconds"))
		}
	default:
		parts = append(parts, unit(seconds, "second", "seconds"))
	}
	return strings.Join(parts, " ")
}
