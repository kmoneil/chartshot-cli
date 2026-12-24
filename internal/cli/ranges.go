package cli

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/kmoneil/chartshot-cli/internal/report"
)

// --ranges and --share (t135): a column of numbers along x put into
// ranges before its rows are counted (years of experience drew 19 bars,
// the last few of one or two people each), and counts as percents of
// the rows, both otherwise done in a script.

// rangesMistake is what is wrong with --ranges and --share as they were
// given, or "".
func (a csvAsk) rangesMistake() string {
	ranged := a.ranges != ""
	if _, bad := rangeEdges(a.ranges); bad != "" {
		return bad
	}
	switch {
	case (ranged || a.share) && a.kind == "sankey":
		return "a sankey's bands are the sums of its flows between names: leave out --ranges and --share"
	case a.kind == "likert":
		// likertMistake has said what of --ranges a Likert chart takes.
		return ""
	case ranged && !a.count && !a.sum && !a.mean:
		return "--ranges puts the numbers along x into ranges for their rows to be put into one: give --count to count them, or --sum or --mean of a column"
	case ranged && a.every != "":
		return "--every puts dates into periods, and --ranges numbers into ranges: give one"
	case ranged && len(a.order) > 0:
		return "--ranges draws its ranges in their order: leave out --order"
	case a.share && !a.count && a.kind != "heatmap":
		return "--share draws --count's counts as percents of the rows: give --count too"
	case a.share && a.unit != "":
		return "--share's numbers are percents: leave out --unit"
	case a.share && a.kind == "pie":
		return "a pie draws each count as its share of the whole already: leave out --share"
	}
	return ""
}

// rangeEdges is --ranges' numbers, each past the one before (3,6,11), or
// what is wrong with them; none for "".
func rangeEdges(list string) ([]float64, string) {
	if list == "" {
		return nil, ""
	}
	var edges []float64
	for s := range strings.SplitSeq(list, ",") {
		s = strings.TrimSpace(s)
		v, err := strconv.ParseFloat(s, 64)
		switch {
		case err != nil || math.IsInf(v, 0) || math.IsNaN(v):
			return nil, fmt.Sprintf("--ranges takes the numbers the ranges start at, comma-separated (3,6,11), and was given `%s`", s)
		case len(edges) > 0 && v <= edges[len(edges)-1]:
			return nil, fmt.Sprintf("--ranges takes its numbers from the least to the largest, and %s is not past %s", s, formatNumber(edges[len(edges)-1]))
		}
		edges = append(edges, v)
	}
	return edges, ""
}

// ranged is t with the numbers along x put into --ranges' ranges, the
// names of the ranges drawn, and the note that says so; without
// --ranges, t as it is, and a note when x holds so many numbers that a
// bar each is too many.
func (t *csvTable) ranged(xi int, ask csvAsk) (*csvTable, []string, []string, *report.Report) {
	edges, _ := rangeEdges(ask.ranges)
	if edges == nil {
		return t, nil, nonEmpty([]string{t.rangesNote(xi, ask)}), nil
	}
	return t.inRanges(xi, edges)
}

// inRanges is t with the number along x of each row in column xi in
// place of the name of its range, as edges divide them: under the
// first, from each to the next, and the last and over; a range holds its
// first number and not the next's. The rows are put in the order of
// those numbers first, so the ranges come in theirs. A row with nothing
// along x stays as it is, for byNames to leave out. Drawn are the ranges
// from the first number up, each, and the one under it when a row falls
// in it.
func (t *csvTable) inRanges(xi int, edges []float64) (*csvTable, []string, []string, *report.Report) {
	var values []float64
	at := make([]float64, len(t.rows))
	for r, row := range t.rows {
		s := strings.TrimSpace(row[xi])
		if s == "" {
			at[r] = math.Inf(1)
			continue
		}
		v, gap, ok := t.cell(xi, s)
		if !ok || gap {
			return nil, nil, nil, invalidCSV(fmt.Sprintf("--ranges puts numbers into ranges, and %s, line %d: %s is %q", t.shown, t.lines[r], t.header[xi], s),
				"-x names a column of numbers (years, an age, a score)")
		}
		at[r], values = v, append(values, v)
	}
	if values == nil {
		return t, nil, nil, nil
	}
	isWhole := func(v float64) bool { return v == math.Trunc(v) }
	whole := !slices.ContainsFunc(values, func(v float64) bool { return !isWhole(v) }) &&
		!slices.ContainsFunc(edges, func(v float64) bool { return !isWhole(v) })
	names := rangeNames(edges, slices.Min(values), whole, t.mark(xi))
	order := make([]int, len(t.rows))
	for r := range order {
		order[r] = r
	}
	slices.SortStableFunc(order, func(a, b int) int { return cmp.Compare(at[a], at[b]) })
	out := *t
	out.rows, out.lines = make([][]string, len(order)), make([]int, len(order))
	used := map[string]bool{}
	for n, r := range order {
		row := slices.Clone(t.rows[r])
		if !math.IsInf(at[r], 1) {
			k, found := slices.BinarySearch(edges, at[r])
			if found {
				k++
			}
			row[xi], used[names[k]] = names[k], true
		}
		out.rows[n], out.lines[n] = row, t.lines[r]
	}
	drawn := names[1:]
	if used[names[0]] {
		drawn = names
	}
	return &out, drawn, []string{rangesSaid(t.header[xi], drawn, used, whole)}, nil
}

// rangesSaid is the note that says what ranges column was put into:
// "years is put into 4 ranges: 0–2, 3–5, 6–10 and 11+", and which of
// them no row falls in.
func rangesSaid(column string, drawn []string, used map[string]bool, whole bool) string {
	note := fmt.Sprintf("%s is put into %d %s: %s", column, len(drawn), plural(len(drawn), "range", "ranges"), listed(drawn))
	if !whole {
		note += "; each holds its first number and not the next's"
	}
	var empty []string
	for _, name := range drawn {
		if !used[name] {
			empty = append(empty, name)
		}
	}
	if len(empty) > 0 {
		note += fmt.Sprintf("; no row falls in %s", listed(empty))
	}
	return note
}

// rangeNames is the name of each range edges divide numbers into, the
// least of them low: of whole numbers, as a person writes them, 0–2,
// 3–5, 6–10 and 11+; of any others, under 3, 3 to 6 and 11 and over.
func rangeNames(edges []float64, low float64, whole bool, mark rune) []string {
	num := func(v float64) string {
		if math.Abs(v) >= 10000 {
			return grouped3(v, placesOf(v), mark)
		}
		// Not 1,990: a year is written whole.
		text := strconv.FormatFloat(v, 'f', -1, 64)
		if mark == ',' {
			text = strings.Replace(text, ".", ",", 1)
		}
		return text
	}
	names := make([]string, len(edges)+1)
	for k := range names {
		switch {
		case k == len(edges) && whole:
			names[k] = num(edges[k-1]) + "+"
		case k == len(edges):
			names[k] = num(edges[k-1]) + " and over"
		case k == 0 && whole && low >= 0 && low < edges[0]:
			names[k] = wholeSpan(low, edges[0]-1, num)
		case k == 0:
			names[k] = "under " + num(edges[0])
		case whole:
			names[k] = wholeSpan(edges[k-1], edges[k]-1, num)
		default:
			names[k] = num(edges[k-1]) + " to " + num(edges[k])
		}
	}
	return names
}

// wholeSpan is a range of whole numbers from a to b, as a person writes it:
// 3–5, or 3 where it holds one.
func wholeSpan(a, b float64, num func(float64) string) string {
	if a >= b {
		return num(a)
	}
	return num(a) + "–" + num(b)
}

// withEmpty is t, its rows put into one by the ranges along x, with a
// row for each of the ranges drawn that no row fell in: a count or a sum
// of 0, and a mean of nothing, so that an empty range is on the axis
// and not left out of it. t as it is when every range has a row.
func (t *csvTable) withEmpty(xi int, ys []int, drawn []string, mean bool) *csvTable {
	at := map[string]int{}
	for r, row := range t.rows {
		at[strings.TrimSpace(row[xi])] = r
	}
	if len(drawn) == 0 || len(at) >= len(drawn) {
		return t
	}
	out := *t
	out.rows, out.lines = nil, nil
	line := 0
	for _, name := range drawn {
		if r, ok := at[name]; ok {
			out.rows, out.lines = append(out.rows, t.rows[r]), append(out.lines, t.lines[r])
			line = t.lines[r]
			continue
		}
		row := make([]string, len(t.header))
		row[xi] = name
		for _, i := range ys {
			if !mean {
				row[i] = "0"
			}
		}
		out.rows, out.lines = append(out.rows, row), append(out.lines, line)
	}
	return &out
}

// rangesNote suggests --ranges where rows are put into one by a column
// of numbers that holds many: a bar a number, the last few of one row
// each. "" when it holds a dozen or fewer.
func (t *csvTable) rangesNote(xi int, ask csvAsk) string {
	if !ask.grouped() || t.xKind(xi) != "numbers" || ask.kind == "heatmap" {
		return ""
	}
	var values []float64
	for _, row := range t.rows {
		if v, gap, ok := t.cell(xi, strings.TrimSpace(row[xi])); ok && !gap {
			values = append(values, v)
		}
	}
	slices.Sort(values)
	values = slices.Compact(values)
	if len(values) <= 12 {
		return ""
	}
	low, high := values[0], values[len(values)-1]
	step := niceStep((high - low) / 6)
	var edges []string
	for e := math.Floor(low/step)*step + step; e < high && len(edges) < 8; e += step {
		edges = append(edges, formatNumber(roundTo(e, 6)))
	}
	return fmt.Sprintf("%s holds %d numbers, and each is a bar: --ranges %s puts them into ranges", t.header[xi], len(values), strings.Join(edges, ","))
}

// niceStep is the first of 1, 2 and 5 times a power of ten that is at or
// past v: a step a person counts in.
func niceStep(v float64) float64 {
	if v <= 0 || math.IsInf(v, 0) || math.IsNaN(v) {
		return 1
	}
	p := math.Pow10(int(math.Floor(math.Log10(v))))
	for _, m := range []float64{1, 2, 5} {
		if m*p >= v {
			return m * p
		}
	}
	return 10 * p
}

// asShares is t with --count's counts in the columns ys as percents of
// the rows: of all of them, or with several series (--by), of each
// series' rows, or of each bar's when they are stacked, so that a stack
// is a whole. Each to one decimal, or as many as the least that is not
// 0 needs not to be written 0, and those of a whole add up to 100 as
// they are written: a stack of 100.1% would take the axis to 120.
// t as it is without --share.
func (t *csvTable) asShares(ys []int, kind string, ask csvAsk) (*csvTable, []string) {
	if !ask.share {
		return t, nil
	}
	stacked := stackedShares(ys, kind, ask)
	wholes := shareWholes(len(t.rows), len(ys), stacked)
	shares, least := t.sharesOf(ys, wholes)
	places := min(max(1, -magnitude(least)), 6)
	for _, whole := range shares {
		for _, v := range whole {
			places = t.placesApart(v, places)
		}
	}
	out := *t
	out.header = slices.Clone(t.header)
	out.numbers = slices.Clone(t.numbers)
	out.rows = make([][]string, len(t.rows))
	for r, row := range t.rows {
		out.rows[r] = slices.Clone(row)
	}
	// A heatmap's cells are each at its own share, rounded to its nearest
	// (t432): moved so each row added to 100, as a stack's parts must for
	// its axis to end at 100%, a confusion matrix's 88.947% read 89%,
	// unsaid. Written to every place, 89.0 beside 88.2 (fixed).
	nearest := kind == "heatmap"
	for w, whole := range wholes {
		parts := toHundred(shares[w], places)
		if nearest {
			for n, v := range shares[w] {
				parts[n] = roundTo(v, places)
			}
		}
		for n, v := range parts {
			r, i := whole[n][0], ys[whole[n][1]]
			// A gap stays one: a heatmap's blank cell is no cell.
			if _, gap, _ := t.cell(i, t.rows[r][i]); !gap {
				out.rows[r][i] = strconv.FormatFloat(v, 'f', -1, 64)
			}
		}
	}
	for _, i := range ys {
		if out.header[i] == countName {
			out.header[i] = shareName
		}
		if i < len(out.numbers) {
			// The shares are csv's own numbers, not the file's.
			out.numbers[i] = t.addedNumbers(i)
			out.numbers[i].fixed = nearest || t.numbers[i].fixed
		}
	}
	what := "all the rows counted"
	switch {
	case kind == "heatmap" && stacked:
		what = "its row, each at its nearest, so a row may add to a little over or under 100"
	case kind == "heatmap":
		what = "the cells of its row, each at its nearest, so a row may add to a little over or under 100"
	case stacked:
		what = "the rows of its bar, so that each bar is a whole"
	case len(ys) > 1:
		what = "the rows of its series, so that each series is a whole"
	}
	return out.withAskedUnit(ys, "{value}%"), []string{"each count is drawn as a percent of " + what}
}

// stackedShares is whether --share makes each stack a whole: several
// series, stacked.
func stackedShares(ys []int, kind string, ask csvAsk) bool {
	// A heatmap of the file's grid: each of its rows, the cells across.
	across := kind == "heatmap" && !ask.acrossX()
	return ask.share && len(ys) > 1 && (kind == "stacked-bars" || kind == "line-stacked" || across)
}

// shareWholes is the cells of each whole --share's percents are of, as
// [row, column] of rows by columns: a column's, a series', or with
// stacked, a row's, a bar's.
func shareWholes(rows, columns int, stacked bool) [][][2]int {
	outer, inner := columns, rows
	if stacked {
		outer, inner = rows, columns
	}
	wholes := make([][][2]int, outer)
	for a := range outer {
		wholes[a] = make([][2]int, inner)
		for b := range inner {
			wholes[a][b] = [2]int{b, a}
			if stacked {
				wholes[a][b] = [2]int{a, b}
			}
		}
	}
	return wholes
}

// sharesOf is each cell of wholes, counts of the columns ys, as a
// percent of its whole's, and the least of them that is not 0.
func (t *csvTable) sharesOf(ys []int, wholes [][][2]int) ([][]float64, float64) {
	shares := make([][]float64, len(wholes))
	least := 100.0
	for w, whole := range wholes {
		shares[w] = make([]float64, len(whole))
		total := 0.0
		for n, at := range whole {
			shares[w][n], _, _ = t.cell(ys[at[1]], t.rows[at[0]][ys[at[1]]])
			total += shares[w][n]
		}
		for n := range whole {
			if total > 0 {
				shares[w][n] *= 100 / total
			}
			if shares[w][n] > 0 {
				least = min(least, shares[w][n])
			}
		}
	}
	return shares, least
}

// toHundred is parts, percents of one whole, to places decimals, so that
// they add up to 100 as they are written: each is rounded down, and
// those rounded down the most go up one in the last place until they do
// (the largest remainder). Parts of no whole, each 0, stay 0.
func toHundred(parts []float64, places int) []float64 {
	scale := math.Pow10(places)
	out := make([]float64, len(parts))
	order := make([]int, len(parts))
	total := 0.0
	for i, p := range parts {
		out[i], order[i] = math.Floor(p*scale+1e-9), i
		total += out[i]
	}
	if total == 0 {
		return out
	}
	slices.SortStableFunc(order, func(a, b int) int {
		return cmp.Compare(parts[b]*scale-out[b], parts[a]*scale-out[a])
	})
	short := int(math.Round(100*scale - total))
	for _, i := range order[:min(max(short, 0), len(order))] {
		out[i]++
	}
	for i := range out {
		out[i] /= scale
	}
	return out
}

// shareName is --share's series when --by names no column.
const shareName = "share"

// titleFor is the chart's title: --title, or chartTitle's; which for
// one series of rows put into one says how they were (r5 F9, F10):
// count by role, share of rows by role, mean satisfaction by years. A
// bar of means titled satisfaction reads as scores, and one titled
// count loses what was counted.
func (a csvAsk) titleFor(kind string, names []string, x string) string {
	title := chartTitle(a.title, kind, names, x)
	what := a.aggregated(kind, names)
	if a.title != "" || what == "" {
		return title
	}
	if a.every != "" {
		x = a.every
	}
	return what + " by " + x
}

// aggregated is what one series of rows put into one is, as csv's own
// title says it before "by": mean satisfaction, count, share of rows;
// "" for anything else.
func (a csvAsk) aggregated(kind string, names []string) string {
	if len(names) != 1 || kind == "scatter" {
		return ""
	}
	// --name's for the count or the share is said in its place: People,
	// where the title and the y axis said count of a series named
	// People (t279).
	switch {
	case a.share && names[0] != shareName:
		return names[0]
	case a.share:
		return "share of rows"
	case a.count && names[0] != countName:
		return names[0]
	case a.count:
		return "count"
	case a.floating:
		// Its bars run from each one's lowest to its highest (t430).
		return "low and high " + names[0]
	case a.mean && saysMean(names[0]):
		// A name that says it already is written as it is: --name's
		// 'Mean satisfaction' read 'mean Mean satisfaction' (t194).
		return names[0]
	case a.median:
		return "median " + names[0]
	case a.mean:
		return "mean " + names[0]
	}
	return ""
}

// saysMean is whether name says it is a mean: a word of it is mean,
// average or avg, in any case (Mean satisfaction, avg_latency).
func saysMean(name string) bool {
	words := strings.FieldsFunc(strings.ToLower(name), func(r rune) bool { return !unicode.IsLetter(r) })
	return slices.ContainsFunc(words, func(w string) bool { return w == "mean" || w == "average" || w == "avg" })
}

// axisNames are the names of the axes where --title takes the place of
// the title csv makes of rows put into one: what is along x, and what
// the bars are (mean satisfaction), which the title said and the image
// lost with it (t181). "" where csv's own title says them, in --over's
// file or not.
func (a csvAsk) axisNames(kind string, names []string, x string) (along, of string) {
	what := a.aggregated(kind, names)
	if what == "" && len(a.held) == 1 && len(names) == 1 && kind != "scatter" {
		// What a long table's series hold, each named for its group:
		// only the title said it (t494).
		what = names[0]
	}
	if a.leadTitle(kind, names, x) == "" || what == "" {
		return "", ""
	}
	return x, what
}
