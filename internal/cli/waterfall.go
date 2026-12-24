package cli

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/kmoneil/chartshot-cli/internal/report"
)

// --type waterfall (t281): a column of steps up and down, each a bar
// floating from the running total to the next, from where they start to
// where they end. By hand it is an invisible base series under the
// steps, and the arithmetic for it in a script of one's own.

// totalWords is Total in each language a chart is drawn in, the name of
// a waterfall's closing bar where the file has none (otherWords).
var totalWords = map[string]string{"": "Total", "en": "Total", "de": "Gesamt", "fr": "Total", "es": "Total", "pt-br": "Total", "ja": "合計", "zh": "合计"}

// upColour and downColour are a waterfall's steps up and down: the
// example's green and red, as a miss is red.
const (
	upColour   = "#189772"
	downColour = missedColour
)

// fall is one bar of a waterfall: its name along x, its amount (a
// step's change, or a whole bar's height), whether it is whole, from 0
// (the first row, where the steps start, and a total), and the row of
// the file it was read from, nil for a total added.
type fall struct {
	name  string
	v     float64
	whole bool
	row   []string
	line  int
}

// waterfallMistake is what is wrong with the rest for --type waterfall,
// or "".
func (a csvAsk) waterfallMistake() string {
	if a.kind != "waterfall" {
		return ""
	}
	switch {
	case a.split:
		return "a waterfall is one row of steps: leave out --split"
	case a.by != "":
		return "a waterfall draws one column of steps, and --by draws a series for each name: leave out --by"
	case a.every != "":
		return "a waterfall's steps are its rows, a bar each, and --every puts them into periods: leave out --every"
	case len(a.highlight) > 0:
		return "a waterfall's colours say up, down and total: leave out --highlight"
	case a.target != "" || a.limit != "":
		return "a waterfall's steps end where they add up to, and --target and --limit hold them against a line: leave them out"
	case a.sort != "":
		return "a waterfall's steps follow one another, in the file's order: leave out --sort"
	case a.log != "":
		return "a waterfall's bars stand on a running total from 0, which a log scale has no place for: leave out --log"
	case a.top > 0:
		return "a waterfall's steps are each a bar, and --top would add some into one: leave out --top"
	}
	return ""
}

// waterfallSteps is p's rows as a waterfall's steps: the first whole,
// where the steps start; each from the third that is where the steps
// before it end whole too, a profit and loss table's gross profit (t550),
// with a note saying so; each total under the table (footer) at the end;
// and where the last row is no total and the file names none, a closing
// one added, named in the chart's language.
func (p csvPlot) waterfallSteps() ([]fall, []string, *report.Report) {
	t, xi, vi := p.t, p.xi, p.ys[0]
	names := p.xNames()
	var steps []fall
	size := 0.0
	for r, row := range t.rows {
		v, gap, ok := t.cell(vi, row[vi])
		if !ok || gap {
			return nil, nil, invalidCSV(fmt.Sprintf("line %d, %s, has no amount in %s, and each of a waterfall's steps is a number up or down", t.lines[r], names[r], t.header[vi]),
				"give the step its amount, 0 for none, or leave the row out")
		}
		// Where the steps end is a bar too, and never past all of them.
		if size += math.Abs(v); math.IsInf(size, 0) {
			return nil, nil, t.tooLarge(r, "the sizes of the steps up to it add up")
		}
		steps = append(steps, fall{name: names[r], v: v, whole: r == 0, row: row, line: t.lines[r]})
	}
	for _, b := range t.below {
		if !b.total || vi >= len(b.record) || xi >= len(b.record) {
			continue
		}
		if v, gap, ok := t.cell(vi, b.record[vi]); ok && !gap {
			steps = append(steps, fall{name: cmp.Or(strings.TrimSpace(b.record[xi]), b.text), v: v, whole: true, row: b.record, line: b.line})
		}
	}
	places := maxOf(t.places([]int{vi}))
	sum, notes := p.markTotals(steps[:len(t.rows)], places)
	if len(steps) > len(t.rows) || len(steps) >= 3 && steps[len(steps)-1].whole {
		return steps, notes, nil
	}
	name := cmp.Or(totalWords[strings.ToLower(p.locale)], "Total")
	return append(steps, fall{name: name, v: sum, whole: true}), notes, nil
}

// markTotals makes whole each of steps, a row each, from the third on that
// is as much as the steps before it come to, and gives where they all end
// and the note of the totals. One written with a plus is a step up, by as
// much as there is. The running total is kept to places, the amounts' own:
// four that add up to 0 came to -2.8e-14, and were refused for it (t550).
func (p csvPlot) markTotals(steps []fall, places int) (float64, []string) {
	t, vi := p.t, p.ys[0]
	running, last := 0.0, len(steps)-1
	var totals []fall
	for k := range steps {
		s := &steps[k]
		if k >= 2 && (s.v != 0 || k == last) && !strings.HasPrefix(strings.TrimSpace(s.row[vi]), "+") &&
			math.Abs(s.v-running) <= 0.5*math.Pow(10, -float64(places))+1e-9*math.Abs(running) {
			s.whole = true
			totals = append(totals, *s)
			running = s.v
			continue
		}
		running = roundTo(running+s.v, places)
	}
	unit, _ := t.axisUnit(vi)
	amount := func(s fall) string { return labelText(s.v, places, t.mark(vi), unit) }
	switch {
	case len(totals) == 0:
		return running, nil
	case len(totals) == 1 && totals[0].line == steps[last].line:
		return running, []string{fmt.Sprintf("line %d, %s, is where the steps before it end, %s, and is drawn as their total, from 0", totals[0].line, totals[0].name, amount(totals[0]))}
	}
	named := make([]string, 0, 6)
	for _, s := range totals[:min(6, len(totals))] {
		named = append(named, fmt.Sprintf("%s (line %d), %s", s.name, s.line, amount(s)))
	}
	if more := len(totals) - len(named); more > 0 {
		named = append(named, fmt.Sprintf("%d more", more))
	}
	return running, []string{doubt(fmt.Sprintf("%s where the steps before %s and %s drawn as %s, from 0, not as %s up: %s; a step up of as much is written with a plus, +%s",
		plural(len(totals), "a row is", fmt.Sprintf("%d rows are each", len(totals))), plural(len(totals), "it end,", "them end,"), plural(len(totals), "is", "are"),
		plural(len(totals), "a total", "totals"), plural(len(totals), "a step", "steps"), strings.Join(named, "; "), strings.TrimSpace(totals[0].row[vi])))}
}

// waterfallOption is the option of p's waterfall: the bars csv lays out
// for its steps, their axes, names and size, with four series stacked in
// their place, as the example (bar-waterfall) has them. Under each step
// a bar no colour lifts it to where it starts; the whole bars, the steps
// up and the steps down are each a series of their own colour, each bar
// its amount written by it, a step's with its sign. The running total
// is to stay at 0 or over: a bar both sides of the axis is not drawn.
func (p csvPlot) waterfallOption() (obj, []string, *report.Report) {
	if len(p.ys) != 1 {
		names := make([]string, len(p.ys))
		for n, i := range p.ys {
			names[n] = p.t.header[i]
		}
		return nil, nil, csvUsage("a waterfall draws one column of steps, and %d are drawn (%s): give -y one of them", len(p.ys), listed(names))
	}
	steps, notes, bad := p.waterfallSteps()
	if bad != nil {
		return nil, nil, bad
	}
	t, vi := p.t, p.ys[0]
	unit, _ := t.axisUnit(vi)
	places, mark := maxOf(t.places(p.ys)), t.mark(vi)
	said := func(sign string, v float64) obj {
		return obj{{"value", v}, {"label", obj{{"formatter", sign + labelText(v, places, mark, unit)}}}}
	}
	n := len(steps)
	base, whole, up, down := make([]any, n), make([]any, n), make([]any, n), make([]any, n)
	running := 0.0
	for k, s := range steps {
		base[k], whole[k], up[k], down[k] = 0, "-", "-", "-"
		low := 0.0
		switch {
		case s.whole:
			whole[k], running, low = said("", s.v), s.v, s.v
		case s.v >= 0:
			base[k], up[k], low = running, said("+", s.v), running
			running = roundTo(running+s.v, places)
		default:
			running = roundTo(running+s.v, places)
			base[k], down[k], low = running, said("−", -s.v), running
		}
		if low < 0 || running < 0 {
			rep := csvUsage("the waterfall's running total goes below 0 at line %d, %s, and csv draws a waterfall at 0 and over", s.line, s.name)
			rep.Error.Hint = "--type bar draws each step as a bar from 0"
			return nil, nil, rep
		}
	}
	bars := p
	bars.kind, bars.xKind, bars.labels = "bar", "labels", false
	bars.t = t.stepsTable(steps, p.xi)
	o := bars.axisOption()
	look := slices.DeleteFunc(slices.Clone(keyOf(o, "series").([]any)[0].(obj)), func(e kv) bool {
		return e.k == "name" || e.k == "data" || e.k == "itemStyle" || e.k == "label" || e.k == "type"
	})
	series := func(name string, colour any, position string, data []any) obj {
		s := obj{{"type", "bar"}}
		if name != "" {
			s = append(s, kv{"name", name})
		}
		s = append(s, kv{"stack", "waterfall"}, kv{"itemStyle", obj{{"color", colour}}})
		if position != "" {
			s = append(s, kv{"label", obj{{"show", true}, {"position", position}}})
		}
		return append(append(s, look...), kv{"data", data})
	}
	o = setKey(o, "series", []any{
		series("", "transparent", "", base),
		series(t.header[vi], "palette(0)", "top", whole),
		series("+", upColour, "top", up),
		series("−", downColour, "bottom", down),
	})
	return o, notes, nil
}

// waterfallSaid is what the description of p's waterfall says after its
// lead: where its steps start and where they end, and how many there
// are between.
func (p csvPlot) waterfallSaid() string {
	steps, _, bad := p.waterfallSteps()
	if bad != nil || len(steps) < 2 {
		return "."
	}
	first, last, i := steps[0], steps[len(steps)-1], p.ys[0]
	n := 0
	for _, s := range steps {
		if !s.whole {
			n++
		}
	}
	return fmt.Sprintf(", from %s, %s, to %s, %s, in %d %s.", first.name, p.numberSaid(i, first.v), last.name, p.numberSaid(i, last.v), n, plural(n, "step", "steps"))
}

// stepsTable is t with a row for each step, in their order, named as
// the step is along x: the row it was read from, or for a total added,
// the last row under its name.
func (t *csvTable) stepsTable(steps []fall, xi int) *csvTable {
	out := *t
	out.rows, out.lines = make([][]string, len(steps)), make([]int, len(steps))
	for k, s := range steps {
		row := s.row
		if row == nil {
			row = slices.Clone(t.rows[len(t.rows)-1])
			row[xi] = s.name
		}
		out.rows[k], out.lines[k] = row, s.line
	}
	return &out
}
