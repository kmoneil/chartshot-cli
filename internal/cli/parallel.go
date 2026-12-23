package cli

import (
	"cmp"
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/kmoneil/chartshot-cli/internal/exitcode"
	"github.com/kmoneil/chartshot-cli/internal/report"
)

// --type parallel (t371): each row a line across an axis for each column
// -y names, coloured on a scale by the last: a sweep's parameters and
// its score, the best runs dark and drawn over the rest. --log names the
// axes on a log scale, a learning rate's. A sweep was drawn by writing
// the parallel option by hand.

// parallelKind is the name --type takes.
const parallelKind = "parallel"

// parallelScale is the colours of the scale the lines are coloured on by
// the last axis, its low end's first: pale enough to fall behind, not
// so pale it is lost on the page; the palette's blue, and darker.
var parallelScale = []any{"#b3cdf0", "#075fc9", "#032f66"}

// parallelMistake is what is wrong with the rest for --type parallel, or
// "".
func (a csvAsk) parallelMistake() string {
	if a.kind != parallelKind {
		return ""
	}
	if a.count || a.sum || a.mean {
		return "--count, --sum and --mean put rows into one, and a parallel chart draws each row as a line"
	}
	if a.by != "" {
		return "--by's names as the lines' colours wait on the engine, which colours a parallel chart's lines by a scale alone: they are coloured by the last axis, -y's last"
	}
	for _, f := range []struct {
		given bool
		flag  string
	}{
		{a.split, "--split"}, {a.every != "", "--every"}, {a.name != "", "--name"}, {a.to != "", "--to"},
		{a.ranges != "" || a.share, "--ranges and --share"}, {a.labels, "--labels"},
		{a.target != "" || a.limit != "", "--target and --limit"}, {a.ratio != "", "--ratio"}, {a.sort != "" || a.order != nil, "--sort and --order"},
		{a.rolling > 0, "--rolling"}, {a.low != "" || a.high != "" || a.lowHigh || a.spread != "" || a.points, "--low, --high, --low-high, --spread and --points"},
		{a.fromZero, "--from-zero"}, {a.top > 0, "--top"}, {a.everyPoint, "--labels all"}, {a.bounds.given(), "--max and --min"},
		{a.sameScale || a.across > 0, "--same-scale and --across"}, {a.totals, "--totals"}, {a.n, "-n"}, {a.window.given(), "--since and --until"},
		{len(a.marks) > 0 || a.markFrom != "", "--mark and --mark-from"}, {a.sides != nil, "--colors"},
	} {
		if f.given {
			return f.flag + " " + map[bool]string{true: "are", false: "is"}[strings.Contains(f.flag, " and ")] +
				" not a parallel chart's: it draws each row as a line across an axis for each column, coloured by the last"
		}
	}
	return ""
}

// parallelAxis is one axis: its column, and whether it is of names, a
// category axis, or on a log scale.
type parallelAxis struct {
	column     int
	names, log bool
}

// parallelAxes are the axes -y names, in its order, x among them where
// it is named; a column of names is an axis of its names. Without -y,
// every column of numbers but x, each line's name, and a warning of each
// column of numbers left out for a cell that is not one.
func (t *csvTable) parallelAxes(xi int, ask csvAsk) ([]parallelAxis, []report.Warning, *report.Report) {
	var axes []parallelAxis
	var leftOut []report.Warning
	var asked []string
	if ask.y == "" {
		ys, out, bad := t.numberColumns(xi)
		if bad != nil {
			return nil, nil, bad
		}
		for _, i := range ys {
			axes = append(axes, parallelAxis{column: i})
		}
		leftOut = out
	} else {
		asked = splitList(ask.y)
	}
	for _, name := range asked {
		i, bad := t.column("-y", strings.TrimSpace(name))
		switch {
		case bad != nil:
			return nil, nil, bad
		case slices.ContainsFunc(axes, func(a parallelAxis) bool { return a.column == i }):
			return nil, nil, csvUsage("-y names %s twice", t.header[i])
		}
		axes = append(axes, parallelAxis{column: i, names: !t.numeric(i)})
	}
	if len(axes) < 2 {
		return nil, nil, csvUsage("a parallel chart draws a row across two axes or more, and has %d: -y names the columns, each an axis", len(axes))
	}
	if axes[len(axes)-1].names {
		return nil, nil, csvUsage("the lines are coloured by the last axis, and %s is of names: -y names a column of numbers last, a score", t.header[axes[len(axes)-1].column])
	}
	return axes, leftOut, nil
}

// parallelLogs marks the axes --log names as on a log scale: each one of
// the axes, of numbers, and each above 0.
func (t *csvTable) parallelLogs(axes []parallelAxis, log string) *report.Report {
	if strings.TrimSpace(log) == "" {
		return nil
	}
	for _, name := range splitList(log) {
		name = strings.TrimSpace(name)
		at := slices.IndexFunc(axes, func(a parallelAxis) bool { return t.header[a.column] == name })
		switch {
		case at < 0:
			var known []string
			for _, a := range axes {
				known = append(known, t.header[a.column])
			}
			return csvUsage("--log names the axes on a log scale, and %s is none of them: %s", name, listed(known))
		case axes[at].names:
			return csvUsage("--log names %s, an axis of names, which has no scale", name)
		}
		for r, row := range t.rows {
			if v, ok := t.value(axes[at].column, row[axes[at].column]).(float64); ok && v <= 0 {
				return invalidCSV(fmt.Sprintf("%s, line %d: %s is %s, and a log axis has nothing at 0 or under", t.shown, t.lines[r], name, formatNumber(v)),
					"leave "+name+" out of --log")
			}
		}
		axes[at].log = true
	}
	return nil
}

// parallelRow is one row's line: its name, -x's, and its places on the
// axes, each a number or a name; with its number on the last axis, which
// colours it.
type parallelRow struct {
	name   string
	values []any
	last   float64
}

// parallelGaps are the rows left out for a blank cell: their names, -x's,
// and how many on each axis, by the first blank.
type parallelGaps struct {
	names []string
	on    []int
}

// parallelRows are t's rows as lines, those with a cell missing on an
// axis left out, the lowest on the last axis first, so that the highest
// are drawn over the rest; and each axis's names in the order met, and
// its numbers' ends.
func (t *csvTable) parallelRows(xi int, axes []parallelAxis) (rows []parallelRow, names [][]string, ends [][2]float64, gaps parallelGaps) {
	names, ends = make([][]string, len(axes)), make([][2]float64, len(axes))
	gaps.on = make([]int, len(axes))
	for i := range ends {
		ends[i] = [2]float64{math.Inf(1), math.Inf(-1)}
	}
	for _, row := range t.rows {
		line := t.lineOf(row, xi, axes)
		if blank := len(line.values); blank < len(axes) {
			gaps.names = append(gaps.names, line.name)
			gaps.on[blank]++
			continue
		}
		for k, a := range axes {
			if a.names {
				if s := line.values[k].(string); !slices.Contains(names[k], s) {
					names[k] = append(names[k], s)
				}
				continue
			}
			v := line.values[k].(float64)
			ends[k] = [2]float64{min(ends[k][0], v), max(ends[k][1], v)}
		}
		rows = append(rows, line)
	}
	slices.SortStableFunc(rows, func(a, b parallelRow) int { return cmp.Compare(a.last, b.last) })
	return rows, names, ends, gaps
}

// lineOf is row's line: its place on each axis up to the first it is
// blank on, which leaves it short of them.
func (t *csvTable) lineOf(row []string, xi int, axes []parallelAxis) parallelRow {
	line := parallelRow{name: strings.TrimSpace(row[xi])}
	for k, a := range axes {
		if a.names {
			s := strings.TrimSpace(row[a.column])
			if s == "" {
				break
			}
			line.values = append(line.values, s)
			continue
		}
		v, ok := t.value(a.column, row[a.column]).(float64)
		if !ok {
			break
		}
		line.values = append(line.values, v)
		if k == len(axes)-1 {
			line.last = v
		}
	}
	return line
}

// parallel is the option that draws t's rows as lines across the axes
// -y names, each coloured by its number on the last.
func (t *csvTable) parallel(xi int, ask csvAsk, around string, readNotes []string) report.Report {
	axes, leftOut, bad := t.parallelAxes(xi, ask)
	if bad == nil {
		bad = t.parallelLogs(axes, ask.log)
	}
	if bad != nil {
		return *bad
	}
	rows, names, ends, gaps := t.parallelRows(xi, axes)
	if len(rows) == 0 {
		return *invalidCSV(fmt.Sprintf("%s has no row with a cell on every axis", t.shown), "-y names the columns, each an axis; a row missing one is left out")
	}
	pick, bad := t.parallelPicked(axes, rows, ends, ask.highlight)
	if bad != nil {
		return *bad
	}
	o := parallelOption(t, axes, rows, names, ends, ask, pick)
	o, laid, bad := dressed(o, ask)
	if bad != nil {
		return *bad
	}
	last := t.header[axes[len(axes)-1].column]
	low, high := ends[len(axes)-1][0], ends[len(axes)-1][1]
	var axisNames, logged []string
	for _, a := range axes {
		axisNames = append(axisNames, t.header[a.column])
		if a.log {
			logged = append(logged, t.header[a.column])
		}
	}
	summary := fmt.Sprintf("parallel coordinates of %d %s across %d axes (%s), each row a line coloured by its %s, from %s pale to %s dark, the highest drawn over the rest",
		len(rows), plural(len(rows), "row", "rows"), len(axes), listed(axisNames), last, formatNumber(low), formatNumber(high))
	if pick != nil {
		summary = fmt.Sprintf("parallel coordinates of %d %s across %d axes (%s), each row a line: the %d with %s in colour, drawn over the %d others in grey",
			len(rows), plural(len(rows), "row", "rows"), len(axes), listed(axisNames), pick.lit, pick.said, len(rows)-pick.lit)
	}
	notes := nonEmpty([]string{gaps.note(t, xi, axes)})
	if len(logged) > 0 {
		notes = append(notes, fmt.Sprintf("%s on a log scale (--log)", listed(logged)))
	}
	notes = slices.Concat(notes, laid, ask.slideNotes(0))
	text := format(o)
	notes = slices.Concat([]string{summary}, nonEmpty([]string{around}), readNotes, notes, ask.sizeNote(text, "numbers", true, len(axes)))
	notes, aside := csvAside(notes, 1)
	rep := report.Report{Option: json.RawMessage(text), Text: text, Aside: aside, Warnings: leftOut, Notes: notes}
	if len(leftOut) > 0 {
		rep.Exit = exitcode.Warnings
	}
	return ask.carry(rep, 0)
}

// note is what stderr says of the rows left out: how many, the axes
// they are blank on, and their names, -x's; or "".
func (g parallelGaps) note(t *csvTable, xi int, axes []parallelAxis) string {
	if len(g.names) == 0 {
		return ""
	}
	var on []string
	for k, n := range g.on {
		if n > 0 {
			on = append(on, fmt.Sprintf("%s %d", t.header[axes[k].column], n))
		}
	}
	where := "on " + strings.Join(on, ", ")
	if len(on) == 1 {
		where = "all on " + t.header[axes[slices.IndexFunc(g.on, func(n int) bool { return n > 0 })].column]
	}
	which := listed(g.names)
	if len(g.names) > 6 {
		which = fmt.Sprintf("%s and %d more", strings.Join(g.names[:6], ", "), len(g.names)-6)
	}
	return doubt(fmt.Sprintf("%d %s left out for a blank cell, %s: %s %s", len(g.names), plural(len(g.names), "row", "rows"), where, t.header[xi], which))
}

// parallelOption is the option of rows across axes: each axis its
// column's name, from its numbers' least to their most, or its names;
// the lines coloured by the last on parallelScale, its key at the right.
func parallelOption(t *csvTable, axes []parallelAxis, rows []parallelRow, names [][]string, ends [][2]float64, ask csvAsk, pick *parallelPick) obj {
	var list []any
	for k, a := range axes {
		axis := obj{{"dim", k}, {"name", t.header[a.column]}}
		switch {
		case a.names:
			axis = append(axis, kv{"type", "category"}, kv{"data", anys(names[k])})
		case a.log:
			// From the power of ten under its least to the one over its
			// most: its ends were 0.0000113 and 0.00991.
			axis = append(axis, kv{"type", "log"},
				kv{"min", math.Pow(10, math.Floor(math.Log10(ends[k][0])))}, kv{"max", math.Pow(10, math.Ceil(math.Log10(ends[k][1])))})
		default:
			// Round ends about its numbers, not from 0: a score of 0.7 to
			// 0.95 lay in the top fifth of an axis from 0.
			axis = append(axis, kv{"scale", true})
		}
		if ask.slide {
			// forSlide's text sizes, which it gives an x and a y axis.
			axis = append(axis, kv{"nameTextStyle", obj{{"fontSize", slideLabel}}}, kv{"axisLabel", obj{{"fontSize", slideText}}})
		}
		list = append(list, axis)
	}
	data := make([]any, len(rows))
	for i, r := range rows {
		data[i] = obj{{"name", r.name}, {"value", r.values}}
	}
	// Many lines each fainter, so where they crowd is darker.
	opacity := 0.8
	switch {
	case len(rows) > 200:
		opacity = 0.4
	case len(rows) > 50:
		opacity = 0.6
	}
	top := 40
	o := obj{}
	if ask.title != "" {
		o = append(o, kv{"title", obj{{"text", ask.title}, {"left", 16}, {"top", 12}}})
		top = 76
	}
	low, high := ends[len(axes)-1][0], ends[len(axes)-1][1]
	if low == high {
		low, high = low-1, high+1
	}
	key := obj{{"type", "continuous"}, {"dimension", len(axes) - 1}, {"min", low}, {"max", high},
		{"right", 12}, {"top", "middle"}, {"calculable", false}, {"text", []any{formatNumber(high), formatNumber(low)}},
		{"inRange", obj{{"color", parallelScale}}}}
	right := 110
	if pick != nil {
		// --highlight's rows in colour and the rest grey, each counted.
		key, right = pick.key(len(rows))
		right = max(right, 110)
	}
	if ask.slide {
		key = append(key, kv{"textStyle", obj{{"fontSize", slideLabel}}})
	}
	return append(o,
		kv{"parallel", obj{{"left", 48}, {"right", right}, {"top", top}, {"bottom", 28}}},
		kv{"parallelAxis", list},
		kv{"visualMap", key},
		kv{"series", []any{obj{{"type", "parallel"}, {"lineStyle", obj{{"width", 1.5}, {"opacity", opacity}}}, {"data", data}}}},
	)
}

// parallelPick is --highlight's on a parallel chart (t503): the rows
// whose number on one axis is past a value, in colour over the rest in
// grey, COLUMN >= NUMBER. 59 lines on one blue scale hid the 15 runs at
// 0.90 or better, which a sweep is drawn to find.
type parallelPick struct {
	// axis is the axis's place among the axes, op one of >=, >, <= and
	// <, and said the condition as stderr and the key write it.
	axis  int
	op    string
	value float64
	said  string
	// lit is how many rows it picks out.
	lit int
}

// parallelRest is the grey of the rows --highlight does not pick out:
// paler than fadedColour, which is one series' beside a few, where these
// are most of the lines and lie under the rest.
const parallelRest = "#c4c8cf"

// pickForm is a condition: a column, a comparison and a number.
var pickForm = regexp.MustCompile(`^(.+?)\s*(>=|<=|>|<)\s*(\S+)$`)

// pickKeys are, for each comparison, a visual map's piece that holds
// the rows it picks out, and the one that holds the rest.
var pickKeys = map[string][2]string{">=": {"gte", "lt"}, ">": {"gt", "lte"}, "<=": {"lte", "gt"}, "<": {"lt", "gte"}}

// has is whether v is picked out.
func (p *parallelPick) has(v float64) bool {
	switch p.op {
	case ">=":
		return v >= p.value
	case ">":
		return v > p.value
	case "<=":
		return v <= p.value
	}
	return v < p.value
}

// parallelPicked is what --highlight's condition, given, picks out of
// rows on axes, the rows it picks put last so that they are drawn over
// the rest; nil for none given, and the report of one that cannot be
// read or picks out no row, or every one.
func (t *csvTable) parallelPicked(axes []parallelAxis, rows []parallelRow, ends [][2]float64, given []string) (*parallelPick, *report.Report) {
	if len(given) == 0 {
		return nil, nil
	}
	const form = "--highlight picks a parallel chart's rows out by a number on an axis, COLUMN >= NUMBER (val_acc >= 0.9; or >, <= or <)"
	m := pickForm.FindStringSubmatch(strings.TrimSpace(strings.Join(given, ",")))
	if m == nil {
		return nil, csvUsage("%s, and was given `%s`", form, strings.Join(given, ","))
	}
	value, err := strconv.ParseFloat(m[3], 64)
	if err != nil || math.IsNaN(value) || math.IsInf(value, 0) {
		return nil, csvUsage("%s, and `%s` is no number", form, m[3])
	}
	var known []string
	for _, a := range axes {
		known = append(known, t.header[a.column])
	}
	at := slices.IndexFunc(known, func(h string) bool { return h == m[1] || strings.EqualFold(spaced(h), spaced(m[1])) })
	switch {
	case at < 0:
		return nil, csvUsage("--highlight names `%s`, and it is none of the axes: %s%s", m[1], listed(known), didYouMean(nearest(m[1], known)))
	case axes[at].names:
		return nil, csvUsage("--highlight compares numbers, and %s is an axis of names", known[at])
	}
	pick := &parallelPick{axis: at, op: m[2], value: value, said: known[at] + " " + m[2] + " " + formatNumber(value)}
	for _, r := range rows {
		if pick.has(r.values[at].(float64)) {
			pick.lit++
		}
	}
	if pick.lit == 0 || pick.lit == len(rows) {
		return nil, csvUsage("--highlight's %s picks out %s of the %d rows, and leaves no line apart from the rest: %s runs from %s to %s",
			pick.said, map[bool]string{true: "none", false: "every one"}[pick.lit == 0], len(rows), known[at], formatNumber(ends[at][0]), formatNumber(ends[at][1]))
	}
	slices.SortStableFunc(rows, func(a, b parallelRow) int {
		return cmp.Compare(btoi(pick.has(a.values[at].(float64))), btoi(pick.has(b.values[at].(float64))))
	})
	return pick, nil
}

// key is the visual map that colours the rows pick has and greys the
// rest, of rows in all, each named in it with how many it is; and the
// room at the right its names need.
func (p *parallelPick) key(rows int) (obj, int) {
	sign := strings.NewReplacer(">=", "≥", "<=", "≤").Replace(p.said)
	lit, rest := fmt.Sprintf("%s (%d)", sign, p.lit), fmt.Sprintf("the rest (%d)", rows-p.lit)
	keys := pickKeys[p.op]
	pieces := []any{
		obj{{keys[0], p.value}, {"label", lit}, {"color", parallelScale[1]}},
		obj{{keys[1], p.value}, {"label", rest}, {"color", parallelRest}},
	}
	// The swatch and its name, and the last axis's numbers beside it.
	room := 12 + 24 + int(math.Ceil(max(textWidth(lit, 12), textWidth(rest, 12)))) + 64
	return obj{{"type", "piecewise"}, {"dimension", p.axis}, {"right", 12}, {"top", "middle"}, {"pieces", pieces}}, room
}
