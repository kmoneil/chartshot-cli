package cli

import (
	"cmp"
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/kmoneil/chartshot-cli/internal/report"
)

// otherWords is Other in each language a chart is drawn in: the name of
// what --top adds the rest into, as the chart's months are named in its
// language.
var otherWords = map[string]string{"": "Other", "en": "Other", "de": "Sonstige", "fr": "Autres", "es": "Otros", "pt-br": "Outros", "ja": "その他", "zh": "其他"}

// otherWord is Other in the language lang.
func otherWord(lang string) string {
	return cmp.Or(otherWords[strings.ToLower(lang)], "Other")
}

// topMistake is what is wrong with --top as it was given, or "".
func (a csvAsk) topMistake() string {
	switch {
	case a.top == 0:
	case a.top < 1:
		return fmt.Sprintf("--top N keeps the N largest, so N is 1 or more, and was given %d", a.top)
	case a.mean || a.ratio != "":
		return "--top adds the rest into one, Other, and --mean's averages and --ratio's percents do not add up: leave one out"
	case a.target != "" || a.limit != "":
		return "--top adds the rest into Other, which has no target: leave out --target and --limit, or --top"
	case a.kind == "scatter" || a.kind == "sparkline" || a.kind == "number" || a.kind == "sankey" || a.kind == "likert":
		return "--top keeps the largest series, or the largest bars or slices of one, and --type " + a.kind + " is none of these"
	}
	return ""
}

// topped is t with only the n largest of the columns ys, by the sum of
// their numbers, and the rest added up, row by row, into one more named
// Other in lang's language (t241): a chart of more series than colours
// told the reader to fold the smallest, and no flag did. With one column,
// it is the n largest names along x, the rest one row, Other, last. One
// left over is drawn as itself, as Other would only hide its name.
func (t *csvTable) topped(xi int, ys []int, xKind string, n int, lang string) (*csvTable, []int, string, *report.Report) {
	if len(ys) > 1 {
		return t.toppedColumns(ys, n, lang)
	}
	if xKind == "dates" || xKind == "time" {
		return nil, nil, "", csvUsage("--top keeps the largest of several series, or of one the largest names along x, and %s holds %s, which are not added up", t.header[xi], map[string]string{"dates": "dates", "time": "times"}[xKind])
	}
	i := ys[0]
	sums := make([]float64, len(t.rows))
	for r, row := range t.rows {
		if sums[r] = t.sumOf(i, row); t.isOther(row[xi], lang) {
			sums[r] = math.Inf(-1)
		}
	}
	kept, folded := largest(sums, n)
	if len(folded) < 2 {
		return t, ys, topNote(n, len(t.rows), "names along x", lang, nil, nil), nil
	}
	out := *t
	out.rows, out.lines = nil, nil
	for _, r := range kept {
		// Written as Other is, a point and scaled, as the column is then
		// read (addedNumbers): the file's 5,125 beside it was 5125, and
		// --scale left them as they were (t534).
		row := slices.Clone(t.rows[r])
		row[i] = t.added(i, []int{r})
		out.rows, out.lines = append(out.rows, row), append(out.lines, t.lines[r])
	}
	other := slices.Clone(t.rows[folded[0]])
	other[xi] = otherWord(lang)
	other[i] = t.added(i, folded)
	out.rows, out.lines = append(out.rows, other), append(out.lines, t.lines[folded[0]])
	out.numbers = slices.Clone(t.numbers)
	out.numbers[i] = t.addedNumbers(i)
	names := make([]string, len(folded))
	for k, r := range folded {
		names[k] = strings.TrimSpace(t.rows[r][xi])
	}
	return &out, ys, topNote(n, len(t.rows), "names along x", lang, names, nil), nil
}

// toppedColumns is topped of several columns ys: the n largest kept in
// the file's order, and the rest one column more, last.
func (t *csvTable) toppedColumns(ys []int, n int, lang string) (*csvTable, []int, string, *report.Report) {
	sums := make([]float64, len(ys))
	for c, i := range ys {
		for _, row := range t.rows {
			sums[c] += t.sumOf(i, row)
		}
		if t.isOther(t.header[i], lang) {
			sums[c] = math.Inf(-1)
		}
	}
	kept, folded := largest(sums, n)
	if len(folded) < 2 {
		return t, ys, topNote(n, len(ys), "series", lang, nil, nil), nil
	}
	units := map[string]bool{}
	names := make([]string, len(folded))
	for k, c := range folded {
		units[cmp.Or(t.unitWord(ys[c]), "none")] = true
		names[k] = t.header[ys[c]]
	}
	if len(units) > 1 {
		return nil, nil, "", csvUsage("--top adds the smallest series into %s, and they are in different units (%s), which do not add up", otherWord(lang), strings.Join(slices.Sorted(maps.Keys(units)), ", "))
	}
	out := *t
	out.header = append(slices.Clone(t.header), otherWord(lang))
	out.numbers = make([]columnNumbers, len(t.header), len(t.header)+1)
	copy(out.numbers, t.numbers)
	out.numbers = append(out.numbers, t.addedNumbers(ys[folded[0]]))
	out.rows = make([][]string, len(t.rows))
	for r, row := range t.rows {
		out.rows[r] = append(slices.Clone(row), t.addedCells(ys[folded[0]], folded, ys, row))
	}
	drawn := make([]int, 0, len(kept)+1)
	keptNames := make([]string, 0, len(kept))
	for _, c := range kept {
		drawn, keptNames = append(drawn, ys[c]), append(keptNames, t.header[ys[c]])
	}
	return &out, append(drawn, len(t.header)), topNote(n, len(ys), "series", lang, names, keptNames), nil
}

// isOther is whether name is the file's own Other, which is ranked last,
// so that what is folded is added to it: the largest of all in many a
// file, it was kept, beside a second bar called Other (t565).
func (t *csvTable) isOther(name, lang string) bool {
	return strings.EqualFold(strings.TrimSpace(name), otherWord(lang))
}

// largest is the places of the n largest of sums, in their own order,
// and the places of the rest, largest first: ties to the first.
func largest(sums []float64, n int) (kept, rest []int) {
	at := make([]int, len(sums))
	for k := range at {
		at[k] = k
	}
	slices.SortStableFunc(at, func(a, b int) int { return cmp.Compare(sums[b], sums[a]) })
	n = min(n, len(at))
	kept = slices.Sorted(slices.Values(at[:n]))
	return kept, at[n:]
}

// sumOf is the number of column i in row, 0 for a gap.
func (t *csvTable) sumOf(i int, row []string) float64 {
	if v, gap, ok := t.cell(i, row[i]); ok && !gap {
		return v
	}
	return 0
}

// added is the cell of column i's numbers in the rows folded added up,
// to the most places any is written with; "" where all are gaps.
func (t *csvTable) added(i int, folded []int) string {
	sum, some, places := 0.0, false, 0
	for _, r := range folded {
		if v, gap, ok := t.cell(i, t.rows[r][i]); ok && !gap {
			sum, some, places = sum+v, true, max(places, placesOf(v))
		}
	}
	return addedText(sum, some, places, t.numbers, i)
}

// addedCells is the cell of the columns folded (places in ys) of row
// added up, written as column first's are.
func (t *csvTable) addedCells(first int, folded, ys []int, row []string) string {
	sum, some, places := 0.0, false, 0
	for _, c := range folded {
		i := ys[c]
		if v, gap, ok := t.cell(i, row[i]); ok && !gap {
			sum, some, places = sum+v, true, max(places, placesOf(v))
		}
	}
	return addedText(sum, some, places, t.numbers, first)
}

// addedText is a sum written with a point, a percent's with its sign,
// as a column of first's numbers reads it; "" where nothing was added.
func addedText(sum float64, some bool, places int, numbers []columnNumbers, first int) string {
	if !some {
		return ""
	}
	text := strconv.FormatFloat(roundTo(sum, places), 'f', -1, 64)
	if first < len(numbers) && numbers[first].percent {
		text += "%"
	}
	return text
}

// addedNumbers is how a column of sums of column i's is read: as i's,
// with a point, and scaled already.
func (t *csvTable) addedNumbers(i int) columnNumbers {
	var read columnNumbers
	if i < len(t.numbers) {
		read = t.numbers[i]
	}
	read.mark, read.scale, read.fixed = '.', 0, false
	return read
}

// unitWord is what column i's numbers are in, as a note names it: %, a
// currency's sign, or "" for none.
func (t *csvTable) unitWord(i int) string {
	if i >= len(t.numbers) {
		return ""
	}
	switch n := t.numbers[i]; {
	case n.percent:
		return "%"
	case len(n.currencies) > 0:
		return n.currencies[0]
	}
	return ""
}

// topNote says what --top n kept of the many there were, and what it
// added into Other, in lang's word; or, where one was left over, that it
// is drawn as itself.
func topNote(n, many int, what, lang string, folded, kept []string) string {
	other := otherWord(lang)
	switch {
	case many <= n:
		return fmt.Sprintf("--top %d: there are %d %s, and none was added into %s", n, many, what, other)
	case len(folded) < 2:
		return fmt.Sprintf("--top %d: of %d %s, the one left over is drawn as itself, which %s would only rename", n, many, what, other)
	}
	shown := folded
	more := ""
	if len(shown) > 8 {
		shown, more = shown[:8], fmt.Sprintf(" and %d more", len(folded)-8)
	}
	note := fmt.Sprintf("--top %d: kept the %d largest of %d %s by their sum", n, n, many, what)
	if kept != nil {
		note += " (" + strings.Join(kept, ", ") + ")"
	}
	return note + fmt.Sprintf(", and added the other %d into %s: %s%s", len(folded), other, strings.Join(shown, ", "), more)
}
