package cli

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/kmoneil/chartshot-cli/internal/report"
)

// derivedMistake is what is wrong with --ratio, --sort and --order as
// they were given with the rest, or "".
func (a csvAsk) derivedMistake() string {
	switch {
	case a.sort != "" && !slices.Contains([]string{"desc", "asc", "for", "against"}, a.sort):
		return fmt.Sprintf("--sort takes desc, largest first, or asc (with --type likert, for or against too), and was given `%s`", a.sort)
	case (a.sort == "for" || a.sort == "against") && a.kind != "likert":
		// One side's share is a Likert chart's alone (t447).
		return fmt.Sprintf("--sort %s orders a Likert chart's bars by the share of answers %s, and --type likert was not given: desc or asc orders rows by their numbers", a.sort, a.sort)
	case a.sort != "" && len(a.order) > 0 && a.kind != "likert":
		return "--sort orders the rows by their numbers and --order by their names: give one"
	case len(a.order) > 0 && a.every != "":
		// It was not read at all with --every, and a name no period has
		// passed unsaid (t141). Periods have one order, a quarter's too,
		// which is a label only for want of a date's form; what is wanted
		// of periods out of it is the largest first, which --sort gives
		// the two that are not dates on a time axis.
		ranked := ""
		if a.every == "month" || a.every == "quarter" {
			ranked = "; --sort desc puts them largest first"
		}
		return "--order puts the names along x in order, and --every's periods are drawn in time order: leave out --order" + ranked
	case a.sort != "" && a.kind == "sankey":
		return "--sort orders rows along x, and a sankey's rows are flows"
	case a.target != "" && a.limit != "":
		return "--target is what the numbers should reach and --limit what they should stay under: give one"
	case (a.target != "" || a.limit != "") && a.count:
		return "--target and --limit hold a column of numbers against another or a number: leave out --count"
	case (a.target != "" || a.limit != "") && a.kind != "" && a.kind != "bar" && a.kind != "bar-horizontal" && a.kind != "line":
		return "--target and --limit draw bars against a line, or points when the numbers lie close together, or a line along dates: --type bar, bar-horizontal or line, or none"
	case a.ratio == "":
	case a.before && a.change:
		return "--ratio /previous draws each row as a percent of the row before, and --change its change from it: give one"
	case a.y != "" && !a.before && !a.ratioOfEach():
		return "--ratio names the columns it draws, one as a percent of another: leave out -y, or give --ratio /B for each of -y's as a percent of B"
	case a.count:
		return "--ratio is of two columns of numbers, and --count counts rows: --sum adds the columns up, and --ratio is then of the sums"
	case a.kind == "sankey":
		return "--ratio draws a column as a percent of another, and a sankey's rows are flows"
	}
	return ""
}

// ratio is one of --ratio's pairs: the places, among the columns read
// for them, of the column drawn and of the one it is a percent of;
// name is the series' where it is not A / B: the name in --by's column
// whose rows it is of (grouping.ratios). own is /B's, each column drawn
// over B: the series keeps its column's name, and its place.
type ratio struct {
	of, per int
	name    string
	own     bool
}

// previousWord is what --ratio's B is for the row before along x, where
// the file has no column of that name.
const previousWord = "previous"

// ratioOfEach is whether one of --ratio's pairs is /B, each column drawn
// over B, which -y may then name.
func (a csvAsk) ratioOfEach() bool {
	return slices.ContainsFunc(splitList(a.ratio), func(pair string) bool { return strings.HasPrefix(strings.TrimSpace(pair), "/") })
}

// overPrevious is a with --ratio /previous read as each row over the row
// before along x (before), where t has no column called previous: of
// the columns -y names, or every one of numbers, or A/previous's A, and
// more after commas. A funnel's steps, each as a percent of the step
// before, were worked out in a script each time (t501). What is wrong
// with it as given is said in its place.
func (a csvAsk) overPrevious(t *csvTable) (csvAsk, *report.Report) {
	pairs := splitList(a.ratio)
	rows := func(pair string) (string, bool) {
		return strings.CutSuffix(strings.TrimSpace(pair), "/"+previousWord)
	}
	if a.ratio == "" || slices.Contains(t.header, previousWord) || !slices.ContainsFunc(pairs, func(pair string) bool { _, ok := rows(pair); return ok }) {
		return a, nil
	}
	var named []string
	for _, pair := range pairs {
		of, ok := rows(pair)
		switch of = strings.TrimSpace(of); {
		case !ok:
			return a, csvUsage("--ratio /previous draws each row as a percent of the row before, and `%s` one column as a percent of another: give one", strings.TrimSpace(pair))
		case of != "":
			if _, bad := t.column("--ratio", of); bad != nil {
				return a, bad
			}
			named = append(named, keepCommas(of))
		}
	}
	switch {
	case len(named) > 0 && a.y != "":
		return a, csvUsage("--ratio %s names the columns it draws: leave out -y, or give --ratio /previous for each of -y's", a.ratio)
	case len(named) > 0 && len(named) < len(pairs):
		return a, csvUsage("--ratio /previous draws each column of numbers, or -y's, as a percent of its row before: give it alone, or A/previous for each column")
	case len(named) > 0:
		a.y = strings.Join(named, ",")
	}
	a.before = true
	return a, nil
}

// ratios is pair, a ratio of g's two measures, for each of its names, as
// a wide table's columns hold them: a share of requests that failed for
// each service, against one limit, was worked out in a script (t479).
func (g *grouping) ratios(pair ratio) []ratio {
	out := make([]ratio, len(g.names))
	for n, name := range g.names {
		out[n] = ratio{of: n*len(g.measures) + pair.of, per: n*len(g.measures) + pair.per, name: name}
	}
	return out
}

// ratioTable is t, a long one, put wide for --ratio's one pair: a column
// of each of the two for each name, and the ratios of them, with what
// longTable says of it. A nil table where t is not long, or --ratio is
// not given.
func (t *csvTable) ratioTable(xi int, ask csvAsk) (wide *csvTable, ms []int, ratios []ratio, notes []string, bad *report.Report) {
	pairs, y, bad := t.ratioColumns(xi, ask)
	if bad != nil || pairs == nil {
		return nil, nil, nil, nil, bad
	}
	ask.y = y
	wide, ms, group, notes, bad := t.longTable(xi, ask)
	switch {
	case bad != nil || wide == nil:
		return nil, nil, nil, notes, bad
	case len(pairs) > 1:
		return nil, nil, nil, nil, csvUsage("--ratio draws one ratio for each name of a long table, and was given %d: give one A/B", len(pairs))
	case group != nil:
		pairs = group.ratios(pairs[0])
	}
	return wide, ms, pairs, notes, nil
}

// ratioColumns is --ratio's pairs, A/B and more after commas, and the
// columns they name as -y names columns, each once: those are read
// (and summed or averaged) as any column is, and the ratios made of
// them after. /B is a pair for each column drawn, -y's or every one of
// numbers but x and B (t501): a cohort table's twelve weeks over its
// signups were twelve pairs, each named week_1 / signups. nil for no
// --ratio, and for /previous, which is of rows (overPrevious).
func (t *csvTable) ratioColumns(xi int, ask csvAsk) ([]ratio, string, *report.Report) {
	pairs := ask.ratio
	if strings.TrimSpace(pairs) == "" || ask.before {
		return nil, "", nil
	}
	var names []string
	place := func(name string) int {
		if i := slices.Index(names, name); i >= 0 {
			return i
		}
		names = append(names, name)
		return len(names) - 1
	}
	var ratios []ratio
	for _, pair := range splitList(pairs) {
		of, per, ok := strings.Cut(pair, "/")
		of, per = strings.TrimSpace(of), strings.TrimSpace(per)
		switch {
		case !ok || per == "":
			return nil, "", csvUsage("--ratio takes A/B, column A as a percent of column B, and was given `%s`", strings.TrimSpace(pair))
		case of == per:
			return nil, "", csvUsage("--ratio names %s as a percent of itself", of)
		case of == "":
			each, bad := t.overColumn(xi, per, ask.y)
			if bad != nil {
				return nil, "", bad
			}
			for _, name := range each {
				ratios = append(ratios, ratio{of: place(name), per: place(per), own: true})
			}
			continue
		}
		for _, name := range []string{of, per} {
			if _, bad := t.column("--ratio", name); bad != nil {
				return nil, "", bad
			}
		}
		ratios = append(ratios, ratio{of: place(of), per: place(per)})
	}
	for i, name := range names {
		names[i] = keepCommas(name)
	}
	return ratios, strings.Join(names, ","), nil
}

// overColumn is the columns --ratio /B draws over B, the column per
// names: those -y names, or every column of numbers but x; and not B.
func (t *csvTable) overColumn(xi int, per, y string) ([]string, *report.Report) {
	base, bad := t.column("--ratio", per)
	if bad != nil {
		return nil, bad
	}
	var each []string
	if y != "" {
		drawn, bad := t.named(y, xi)
		if bad != nil {
			return nil, bad
		}
		for _, i := range drawn {
			if i != base {
				each = append(each, t.header[i])
			}
		}
	} else {
		for i := range t.header {
			if i != xi && i != base && t.numeric(i) {
				each = append(each, t.header[i])
			}
		}
	}
	if len(each) == 0 {
		where := t.shown + " has"
		if y != "" {
			where = "-y names"
		}
		return nil, csvUsage("--ratio /%s draws each column of numbers but x as a percent of %s, and %s none besides it", per, t.header[base], where)
	}
	return each, nil
}

// withRatios is t with a column more for each of ratios, and those the
// columns drawn: ys[r.of] as a percent of ys[r.per], row by row, to
// three figures. A row with a gap in either, or nothing to be a percent
// of, has a gap, and a note counts those of the second kind. /B's are
// written in their columns' own places, under their names, and to one
// number of decimals, cells of one grid.
func (t *csvTable) withRatios(ys []int, ratios []ratio) (*csvTable, []int, []string) {
	out := *t
	out.header = slices.Clone(t.header)
	out.numbers = make([]columnNumbers, len(t.header), len(t.header)+len(ratios))
	copy(out.numbers, t.numbers)
	out.rows = make([][]string, len(t.rows))
	for r, row := range t.rows {
		out.rows[r] = slices.Clone(row)
	}
	var drawn []int
	var notes, zeroNotes, own []string
	percents, zeros, places := t.ratioPercents(ys, ratios)
	for n, pair := range ratios {
		of, per := ys[pair.of], ys[pair.per]
		at := of
		if !pair.own {
			at = len(out.header)
			out.header = append(out.header, cmp.Or(pair.name, t.header[of]+" / "+t.header[per]))
			out.numbers = append(out.numbers, columnNumbers{})
		}
		for r, v := range percents[n] {
			text := ""
			if v != nil {
				text = strconv.FormatFloat(t.rounded(*v, places[n]), 'f', -1, 64) + "%"
			}
			if pair.own {
				out.rows[r][at] = text
			} else {
				out.rows[r] = append(out.rows[r], text)
			}
		}
		name := out.header[at]
		out.numbers[at] = columnNumbers{mark: '.', percent: true, fixed: true}
		drawn = append(drawn, at)
		if pair.own {
			own = append(own, t.header[per])
		} else {
			notes = append(notes, fmt.Sprintf("%s is %s as a percent of %s", name, t.header[of], t.header[per]))
		}
		if zeros[n] > 0 {
			zeroNotes = append(zeroNotes, doubt(fmt.Sprintf("%s: %d %s 0 in %s, and nothing to be a percent of: drawn as %s",
				name, zeros[n], plural(zeros[n], "row has", "rows have"), t.header[per], plural(zeros[n], "a gap", "gaps"))))
		}
	}
	if len(ratios) > 0 && ratios[0].name != "" {
		// Said of the long table already.
		notes = nil
	} else if len(notes) > 1 {
		// One line for them all: twelve ratios said twelve lines alike,
		// and buried the rest (t301).
		notes = []string{fmt.Sprintf("each of the %d ratios, A / B, is A as a percent of B", len(notes))}
	}
	return &out, drawn, slices.Concat(notes, eachOverNotes(own), zeroNotes)
}

// ratioPercents is each of ratios' percents row by row, nil for a gap in
// either column or nothing to be a percent of; how many rows of each
// have the second; and the decimals each is written to, three figures
// of its largest: 0.45, 0.104 and 0.017, not 0.0169 beside 0.45. /B's
// columns are written to one number of them, by the largest of all.
func (t *csvTable) ratioPercents(ys []int, ratios []ratio) (percents [][]*float64, zeros, places []int) {
	percents, zeros, places = make([][]*float64, len(ratios)), make([]int, len(ratios)), make([]int, len(ratios))
	largest, ownLargest := make([]float64, len(ratios)), 0.0
	for n, pair := range ratios {
		of, per := ys[pair.of], ys[pair.per]
		percents[n] = make([]*float64, len(t.rows))
		for r, row := range t.rows {
			a, gapA, _ := t.cell(of, row[of])
			b, gapB, _ := t.cell(per, row[per])
			switch {
			case gapA || gapB:
			case b == 0:
				zeros[n]++
			default:
				v := a / b * 100
				percents[n][r], largest[n] = &v, max(largest[n], math.Abs(v))
			}
		}
		if pair.own {
			ownLargest = max(ownLargest, largest[n])
		}
	}
	for n, pair := range ratios {
		if pair.own {
			largest[n] = ownLargest
		}
		places[n] = min(max(1, 2-magnitude(largest[n])), 12)
	}
	return percents, zeros, places
}

// eachOverNotes says what --ratio /B drew, a line for each B: own is the
// B of each column drawn over one, in the order drawn.
func eachOverNotes(own []string) []string {
	var notes []string
	for n, per := range own {
		if slices.Index(own, per) != n {
			continue
		}
		count := 0
		for _, other := range own {
			if other == per {
				count++
			}
		}
		what := fmt.Sprintf("each of the %d columns is drawn", count)
		if count == 1 {
			what = "the column is drawn"
		}
		notes = append(notes, fmt.Sprintf("%s as a percent of %s (--ratio /%s)", what, per, per))
	}
	return notes
}

// sorted is t with its rows in the order of their numbers in column i,
// largest first when desc; rows with a gap there come last, and rows
// alike keep their order.
func (t *csvTable) sorted(i int, desc bool) *csvTable {
	at := make([]int, len(t.rows))
	for r := range at {
		at[r] = r
	}
	slices.SortStableFunc(at, func(a, b int) int {
		va, gapA, _ := t.cell(i, t.rows[a][i])
		vb, gapB, _ := t.cell(i, t.rows[b][i])
		switch {
		case gapA || gapB:
			return cmp.Compare(btoi(gapA), btoi(gapB))
		case desc:
			return cmp.Compare(vb, va)
		}
		return cmp.Compare(va, vb)
	})
	out := *t
	out.rows, out.lines = make([][]string, len(at)), make([]int, len(at))
	for n, r := range at {
		out.rows[n], out.lines[n] = t.rows[r], t.lines[r]
	}
	return &out
}

// btoi is 1 for true and 0 for false.
func btoi(b bool) int {
	if b {
		return 1
	}
	return 0
}

// derived is t as --ratio, --sort, --name and --unit leave it, once its
// rows are arranged: the ratios in place of the columns they are of, the
// rows in the order of the first series, the series named, a long
// table's measures and panels by group (t191), and their units, found
// by the names they are drawn with (t233).
func (t *csvTable) derived(xi int, ys []int, xKind string, ratios []ratio, group *grouping, plan *target, ask csvAsk) (*csvTable, []int, *grouping, []string, *report.Report) {
	var notes []string
	if ratios != nil {
		t, ys, notes = t.withRatios(ys, ratios)
	}
	t, said, bad := t.indexed(xi, ys, plan, ask)
	if bad != nil {
		return nil, nil, nil, nil, bad
	}
	notes = append(notes, said...)
	if ask.sort != "" {
		if xKind == "dates" {
			return nil, nil, nil, nil, csvUsage("--sort puts the rows in the order of their numbers, and %s holds dates, which are drawn in date order", t.header[xi])
		}
		t = t.sorted(ys[0], ask.sort == "desc")
	}
	if ask.top > 0 {
		if group != nil {
			return nil, nil, nil, nil, csvUsage("--top adds series into Other, and a long table's measures are drawn in a panel for each name: give -y one column")
		}
		topped, drawn, said, bad := t.topped(xi, ys, xKind, ask.top, ask.locale())
		if bad != nil {
			return nil, nil, nil, nil, bad
		}
		t, ys, notes = topped, drawn, append(notes, said)
	}
	if ask.unit == "" || ask.units != nil {
		var said string
		t, said = t.percentNamed(ys, ask.held)
		notes = append(notes, nonEmpty([]string{said})...)
	}
	var names string
	group, t, names, bad = group.renamed(t, xi, ask.name)
	if bad != nil {
		return nil, nil, nil, nil, bad
	}
	// A long table's panels name and space their own columns, by measure
	// and name; the pairs left are x's.
	spacing := ys
	if group != nil {
		spacing = nil
	}
	if t, bad = t.renamed(xi, spacing, names); bad != nil {
		return nil, nil, nil, nil, bad
	}
	t, more, bad := t.withUnits(ys, ask, ask.split)
	notes = append(notes, more...)
	if bad == nil && ask.rolling > 0 && ask.kind != "candlestick" {
		// Its first rows, before --since, are taken in and not drawn.
		t.lead = t.leading(xi, ask)
		var rolling []string
		var smoothed []int
		if smoothed, bad = t.rollingColumns(ys, ask.rollOnly, group); bad == nil {
			t, rolling, bad = t.rolled(xi, smoothed, xKind, ask.rolling, len(ask.rollOnly) > 0, ask.rollEMA)
		}
		notes = append(notes, rolling...)
	}
	if bad == nil && ask.drawdown {
		var down string
		t, down = t.drawnDown(xi, ys)
		notes = append(notes, down)
	}
	if bad == nil && (ask.change || ask.before) {
		var change string
		t, change = t.changed(xi, ys, ask.before)
		notes = append(notes, change)
	}
	return t.afterLead(xi, ask), ys, group, notes, bad
}
