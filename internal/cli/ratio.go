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
	case a.y != "":
		return "--ratio names the columns it draws, one as a percent of another: leave out -y"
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
// whose rows it is of (grouping.ratios).
type ratio struct {
	of, per int
	name    string
}

// ratios is pair, a ratio of g's two measures, for each of its names, as
// a wide table's columns hold them: a share of requests that failed for
// each service, against one limit, was worked out in a script (t479).
func (g *grouping) ratios(pair ratio) []ratio {
	out := make([]ratio, len(g.names))
	for n, name := range g.names {
		out[n] = ratio{n*len(g.measures) + pair.of, n*len(g.measures) + pair.per, name}
	}
	return out
}

// ratioTable is t, a long one, put wide for --ratio's one pair: a column
// of each of the two for each name, and the ratios of them, with what
// longTable says of it. A nil table where t is not long, or --ratio is
// not given.
func (t *csvTable) ratioTable(xi int, ask csvAsk) (wide *csvTable, ms []int, ratios []ratio, notes []string, bad *report.Report) {
	pairs, y, bad := t.ratioColumns(ask.ratio)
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
// them after. nil for no --ratio.
func (t *csvTable) ratioColumns(pairs string) ([]ratio, string, *report.Report) {
	if strings.TrimSpace(pairs) == "" {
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
		case !ok || of == "" || per == "":
			return nil, "", csvUsage("--ratio takes A/B, column A as a percent of column B, and was given `%s`", strings.TrimSpace(pair))
		case of == per:
			return nil, "", csvUsage("--ratio names %s as a percent of itself", of)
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

// withRatios is t with a column more for each of ratios, and those the
// columns drawn: ys[r.of] as a percent of ys[r.per], row by row, to
// three figures. A row with a gap in either, or nothing to be a percent
// of, has a gap, and a note counts those of the second kind.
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
	var notes, zeroNotes []string
	for _, pair := range ratios {
		of, per := ys[pair.of], ys[pair.per]
		zeros := 0
		// Every percent to the same decimals, three figures of the
		// largest: 0.45, 0.104 and 0.017, not 0.0169 beside 0.45.
		percents, largest := make([]*float64, len(t.rows)), 0.0
		for r, row := range t.rows {
			a, gapA, _ := t.cell(of, row[of])
			b, gapB, _ := t.cell(per, row[per])
			switch {
			case gapA || gapB:
			case b == 0:
				zeros++
			default:
				v := a / b * 100
				percents[r], largest = &v, max(largest, math.Abs(v))
			}
		}
		places := min(max(1, 2-magnitude(largest)), 6)
		for r, v := range percents {
			text := ""
			if v != nil {
				text = strconv.FormatFloat(roundTo(*v, places), 'f', -1, 64) + "%"
			}
			out.rows[r] = append(out.rows[r], text)
		}
		name := cmp.Or(pair.name, t.header[of]+" / "+t.header[per])
		out.header = append(out.header, name)
		out.numbers = append(out.numbers, columnNumbers{mark: '.', percent: true, fixed: true})
		drawn = append(drawn, len(out.header)-1)
		notes = append(notes, fmt.Sprintf("%s is %s as a percent of %s", name, t.header[of], t.header[per]))
		if zeros > 0 {
			zeroNotes = append(zeroNotes, doubt(fmt.Sprintf("%s: %d %s 0 in %s, and nothing to be a percent of: drawn as %s",
				name, zeros, plural(zeros, "row has", "rows have"), t.header[per], plural(zeros, "a gap", "gaps"))))
		}
	}
	if len(ratios) > 0 && ratios[0].name != "" {
		// Said of the long table already.
		notes = nil
	} else if len(ratios) > 1 {
		// One line for them all: twelve ratios said twelve lines alike,
		// and buried the rest (t301).
		notes = []string{fmt.Sprintf("each of the %d ratios, A / B, is A as a percent of B", len(ratios))}
	}
	return &out, drawn, append(notes, zeroNotes...)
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
func (t *csvTable) derived(xi int, ys []int, xKind string, ratios []ratio, group *grouping, ask csvAsk) (*csvTable, []int, *grouping, []string, *report.Report) {
	var notes []string
	if ratios != nil {
		t, ys, notes = t.withRatios(ys, ratios)
	}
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
	group, t, names, bad := group.renamed(t, xi, ask.name)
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
	if bad == nil && ask.change {
		var change string
		t, change = t.changed(xi, ys)
		notes = append(notes, change)
	}
	return t.afterLead(xi, ask), ys, group, notes, bad
}
