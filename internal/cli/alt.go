package cli

import (
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

// A chart csv writes says what it shows in its aria description
// (described), which render --html and url --markdown and --html take as
// the image's alternative text where --alt is not given (altText), and
// which the engine draws nothing of: an SVG has it as its aria-label.
// Its title alone told a reader of the alt text nothing of the numbers
// (t304). It says facts only, numbers as the chart's labels write them,
// and no word of judgement (rises, falls, strong): a number says it.

// altMost is the longest description csv writes, in characters: whole
// series are left out from the end to fit, and no word is cut.
const altMost = 200

// altSeries is the most series a description says the numbers of; the
// rest are counted.
const altSeries = 3

// kindNames is each type of chart csv draws as a description names it.
var kindNames = map[string]string{
	"line":           "Line chart",
	"bar":            "Bar chart",
	"stacked-bars":   "Stacked bar chart",
	"line-stacked":   "Stacked area chart",
	"bar-horizontal": "Horizontal bar chart",
	"scatter":        "Scatter chart",
	"pie":            "Pie chart",
	"heatmap":        "Heatmap",
	"calendar":       "Calendar",
	"waterfall":      "Waterfall chart",
	"candlestick":    "Candlestick chart",
	"sankey":         "Sankey chart",
	"treemap":        "Treemap",
	"likert":         "Likert chart",
	rangeKind:        "Range chart",
}

// The leads of the descriptions csv writes that are no type's name, each
// before " of ".
const (
	rocLead        = "ROC curves"
	prLead         = "Precision-recall curves"
	forestLead     = "Forest plot"
	dependencyLead = "Dependency matrix"
)

// altLeads is every lead, which csvDescribed knows csv's own by: those of
// a curve, a forest plot and a dependency matrix were none of them, and
// last month's AUC was the alternative text of this month's (t553).
var altLeads = slices.Concat(slices.Collect(maps.Values(kindNames)), []string{rocLead, prLead, forestLead, dependencyLead})

// describe is what p's chart shows, its series named names as drawn:
// the type, what by what and the ends of x, then each series' first and
// last number, and its low or high where that is neither, in panels too;
// for names along x in no order (bars by region), how many and the
// highest and lowest; for a pie, its largest slice and its share; for a
// heatmap its highest and lowest cell and where; and for a scatter the
// range of x and of each series. "" where there is nothing to say.
func (p csvPlot) describe(names []string) string {
	t, xi := p.t, p.xi
	kind := kindNames[p.kind]
	if kind == "" || len(t.rows) == 0 || len(p.ys) == 0 {
		return ""
	}
	lead := kind + " of " + altNames(names) + " by " + t.header[xi]
	missed, marked := p.missSaid(), p.markedSaid()
	switch {
	case p.floating:
		return p.floatingSaid(lead, names, missed+marked)
	case p.target != nil && t.interval != nil:
		return p.forestSaid(names, marked)
	case p.split:
		// Each panel's series said as one chart's (t385).
		lead += fmt.Sprintf(" in %d panels", p.panelCount())
	case p.kind == "pie":
		return altFitted(lead+p.pieSaid(), nil)
	case p.kind == "heatmap":
		return p.heatmapSaid(lead)
	case p.kind == "scatter":
		return p.scatterSaid(lead, names)
	case p.kind == "calendar":
		return p.calendarSaid(lead)
	case p.kind == "waterfall":
		return altFitted(lead+p.waterfallSaid()+marked, nil)
	case p.kind == "candlestick":
		return altFitted(p.candleSaid(kind)+marked, nil)
	}
	unordered := p.unorderedX()
	if unordered {
		lead += ", " + p.marksSaid("bar", "bars")
	} else {
		lead += ", " + p.endsSaid()
	}
	var parts []altPart
	for c, i := range p.ys {
		said := p.spanSaid(i)
		if unordered {
			said = p.extremesSaid(i)
		}
		if said.full == "" {
			continue
		}
		if len(p.ys) == 1 {
			for _, s := range []string{said.full, said.short} {
				if one := lead + ": " + s + "." + missed + marked; utf8.RuneCountInString(one) <= altMost {
					return one
				}
			}
			break
		}
		name := t.header[i]
		if c < len(names) {
			name = names[c]
		}
		parts = append(parts, altPart{" " + name + ": " + said.full + ".", " " + name + ": " + said.short + "."})
	}
	return altFitted(lead+"."+missed+marked, parts)
}

// marksSaid is how many bars or points p draws, one or many of them: a
// number each, and a row with none draws none (t569). 3 bars; 3 bars
// each, where every series has as many; else how many in all.
func (p csvPlot) marksSaid(one, many string) string {
	least, most, all := len(p.t.rows), 0, 0
	for _, i := range p.ys {
		n := p.numbersIn(i)
		least, most, all = min(least, n), max(most, n), all+n
	}
	switch {
	case len(p.ys) == 1:
		return fmt.Sprintf("%d %s", all, plural(all, one, many))
	case least == most:
		return fmt.Sprintf("%d %s each", most, plural(most, one, many))
	}
	return fmt.Sprintf("%d %s in all", all, plural(all, one, many))
}

// numbersIn is how many of column i's cells hold a number.
func (p csvPlot) numbersIn(i int) int {
	n := 0
	for _, row := range p.t.rows {
		if _, gap, ok := p.t.cell(i, row[i]); ok && !gap {
			n++
		}
	}
	return n
}

// altNames is the series a description's lead names: each, three at
// most, or how many.
func altNames(names []string) string {
	if len(names) > altSeries {
		return fmt.Sprintf("%d series", len(names))
	}
	return listed(names)
}

// altPart is what a description says of one series: in full, and short,
// with its low and its high, or its lowest, left out.
type altPart struct{ full, short string }

// altFitted is lead, then as many of parts as fit in altMost, three at
// most, with a sentence for those left out; lead alone cut at a word
// where even that is too long. Each series is said short, from the last
// back, before one is left out: a chart of three series lost its third
// to 'And 1 more series.' for want of room its neighbours' highs took,
// and no reader of it knew why (t350).
//
// Where the lead names each series (altNames), those left out are not
// counted: a and b, and 2 more series, were four of two (t569).
func altFitted(lead string, parts []altPart) string {
	if len(parts) <= altSeries {
		return altFittedAs(lead, parts, "", "")
	}
	return altFittedAs(lead, parts, "series", "series")
}

// altFittedAs is altFitted with the parts called one or many where those
// left out are counted: a treemap's are boxes, not series.
func altFittedAs(lead string, parts []altPart, one, many string) string {
	for m := min(len(parts), altSeries); m >= 0; m-- {
		for k := m; k >= 0; k-- {
			if s := altJoined(lead, parts, m, k, one, many); utf8.RuneCountInString(s) <= altMost {
				return s
			}
		}
	}
	return cutAtWord(lead, altMost)
}

// altJoined is lead, then the first m of parts, the first k of those in
// full and the rest short, and a sentence counting the parts left out,
// where one says what each is.
func altJoined(lead string, parts []altPart, m, k int, one, many string) string {
	var b strings.Builder
	b.WriteString(lead)
	for c, part := range parts[:m] {
		b.WriteString(map[bool]string{true: part.full, false: part.short}[c < k])
	}
	if left := len(parts) - m; left > 0 && one != "" {
		fmt.Fprintf(&b, " And %d more %s.", left, plural(left, one, many))
	}
	return b.String()
}

// cutAtWord is s, cut at the last space before most characters with an
// ellipsis after it, where it is longer.
func cutAtWord(s string, most int) string {
	if utf8.RuneCountInString(s) <= most {
		return s
	}
	r := []rune(s)[:most-1]
	if at := strings.LastIndex(string(r), " "); at > 0 {
		r = []rune(string(r)[:at])
	}
	return strings.TrimRight(string(r), " ,;:.") + "…"
}

// xAt is the place along x of row r, as the file writes it.
func (p csvPlot) xAt(r int) string {
	return strings.TrimSpace(p.t.rows[r][p.xi])
}

// placeSaid is the place along x of row r as the axis names it, where
// its dates are labelled by month or by day: Mar 2026, 3 Dec 2026, in
// the chart's language; else as the file writes it. A description said
// 01.2026 and 2026-01 where the axis said Jan (t439).
func (p csvPlot) placeSaid(r int) string {
	at, step, ok := p.dateAt(r)
	switch {
	case ok && step == 28*24*time.Hour:
		return monthLabel(at, p.locale, true)
	case ok && step >= 24*time.Hour && step < 28*24*time.Hour:
		return daySaid(at, p.locale)
	}
	return p.xAt(r)
}

// dateAt is row r's date along x on its clock, and the step its axis is
// labelled at; false where x holds no dates, or the year alone.
func (p csvPlot) dateAt(r int) (time.Time, time.Duration, bool) {
	if p.xKind != "dates" || year.MatchString(p.xAt(r)) {
		return time.Time{}, 0, false
	}
	ms, ok := p.t.when(p.t.rows[r][p.xi])
	if !ok {
		return time.Time{}, 0, false
	}
	step, _ := p.t.ticks(p.xi)
	return time.UnixMilli(ms).In(p.t.zone()), step, true
}

// daySaid is a day as an axis names it in locale: 3 Dec 2026, 3 Dez
// 2026; in Japanese and Chinese 2026年12月3日.
func daySaid(at time.Time, locale string) string {
	if l := strings.ToLower(strings.TrimSpace(locale)); l == "ja" || l == "zh" {
		return fmt.Sprintf("%s年%d月%d日", at.Format("2006"), int(at.Month()), at.Day())
	}
	return at.Format("2") + " " + monthLabel(at, locale, false) + " " + at.Format("2006")
}

// numberedEnds is the first and the last row that hold a number of any
// series drawn, whose numbers a description says from one end to the
// other: --change has none at the first, and February's was said of
// January (t569). Every row where none does.
func (p csvPlot) numberedEnds() (first, last int) {
	holds := func(row []string) bool {
		return slices.ContainsFunc(p.ys, func(i int) bool { _, gap, ok := p.t.cell(i, row[i]); return ok && !gap })
	}
	first, last = 0, len(p.t.rows)-1
	for first < last && !holds(p.t.rows[first]) {
		first++
	}
	for last > first && !holds(p.t.rows[last]) {
		last--
	}
	if first == last && !holds(p.t.rows[first]) {
		return 0, len(p.t.rows) - 1
	}
	return first, last
}

// endsSaid is the first and last places along x with a number as the
// axis names them: Jan to May 2026, 1–7 Dec 2026, Q1 to Q4.
func (p csvPlot) endsSaid() string {
	start, last := p.numberedEnds()
	from, step, ok := p.dateAt(start)
	to, _, okLast := p.dateAt(last)
	cjk := slices.Contains([]string{"ja", "zh"}, strings.ToLower(p.locale))
	switch {
	case ok && okLast && step >= 24*time.Hour && step < 28*24*time.Hour:
		return datesName(from, to, p.locale)
	case ok && okLast && step == 28*24*time.Hour && from.Year() == to.Year() && from.Month() != to.Month() && !cjk:
		return monthLabel(from, p.locale, false) + " to " + monthLabel(to, p.locale, true)
	}
	first, final := p.placeSaid(start), p.placeSaid(last)
	if first == final {
		return first
	}
	return first + " to " + final
}

// numberSaid is column i's v as the axis writes it, where the labels
// may keep the file's way (t439): to its labels' places, in the chart's
// language's marks, and its unit as the axis places it (axisTemplate).
// 156.733,16 € was said of an axis that wrote €156,733.16.
func (p csvPlot) numberSaid(i int, v float64) string {
	unit, _ := p.t.axisUnit(i)
	if unit != "" {
		unit = p.t.axisTemplate(unit)
	}
	places, whole := p.labelPlaces(i)
	text := localeNumber(roundTo(v, places), places, whole, p.locale)
	if unit == "" {
		return text
	}
	return strings.Replace(unit, "{value}", text, 1)
}

// localeNumber is v as an axis writes it in locale, to places: 80,000.5
// in English, Japanese and Chinese; 80.000,5 in German, Spanish and
// Brazilian Portuguese; 80 000,5 in French, its threes apart by a
// no-break space, as the server writes them.
func localeNumber(v float64, places int, whole bool, locale string) string {
	switch strings.ToLower(strings.TrimSpace(locale)) {
	case "de", "es", "pt-br":
		return grouped(v, places, ',', whole)
	case "fr":
		return strings.ReplaceAll(grouped(v, places, ',', whole), ".", "\u00a0")
	}
	return grouped(v, places, '.', whole)
}

// ledByTitle is said, a description, led by the chart's title where one was
// given (t439): 'Sankey chart of Betrag by Von and Nach' left the title
// that says what it shows unsaid. Cut at a word past altMost, as a
// description is, which a link carries. said where either is "".
func ledByTitle(title, said string) string {
	if title = strings.TrimSpace(title); title == "" || said == "" {
		return said
	}
	return cutAtWord(strings.TrimRight(title, ".")+". "+said, altMost)
}

// unorderedX is whether the names along x have no order of their own:
// bars by region, where first and last say nothing; not dates or
// numbers, nor a scale's names (Poor to Excellent), nor a line's.
func (p csvPlot) unorderedX() bool {
	return !lineKind(p.kind) && p.xKind == "labels" && scaleOf(distinct(p.t.xNames(p.xi))) == nil
}

// spanSaid is column i along x: its first number and its last, then its
// low and its high where each is neither, in the order they come:
// 10 to 16, low 3 in Mar; short, without the low and the high. "" where
// it holds no number.
func (p csvPlot) spanSaid(i int) altPart {
	t := p.t
	first, last, lo, hi := -1, -1, -1, -1
	var vs = make([]float64, len(t.rows))
	for r, row := range t.rows {
		v, gap, ok := t.cell(i, row[i])
		if gap || !ok {
			continue
		}
		vs[r] = v
		if first < 0 {
			first, lo, hi = r, r, r
		}
		last = r
		if v < vs[lo] {
			lo = r
		}
		if v > vs[hi] {
			hi = r
		}
	}
	switch {
	case first < 0:
		return altPart{}
	case first == last:
		// One number, and where: 9 on 2026-06-15, not 'each 9'.
		one := p.numberSaid(i, vs[first]) + " " + p.placeWord(p.xAt(first)) + " " + p.placeSaid(first)
		return altPart{one, one}
	case vs[lo] == vs[hi]:
		each := "each " + p.numberSaid(i, vs[lo])
		return altPart{each, each}
	}
	said := p.numberSaid(i, vs[first]) + " to " + p.numberSaid(i, vs[last])
	short := said
	type extreme struct {
		r    int
		word string
	}
	var ends []extreme
	if vs[lo] < min(vs[first], vs[last]) {
		ends = append(ends, extreme{lo, "low"})
	}
	if vs[hi] > max(vs[first], vs[last]) {
		ends = append(ends, extreme{hi, "high"})
	}
	if len(ends) == 2 && ends[1].r < ends[0].r {
		ends[0], ends[1] = ends[1], ends[0]
	}
	for _, e := range ends {
		said += fmt.Sprintf(", %s %s %s %s", e.word, p.numberSaid(i, vs[e.r]), p.placeWord(p.xAt(e.r)), p.placeSaid(e.r))
	}
	return altPart{said, short}
}

// clock is a time of day alone: 08:30, 23:55:00.
var clock = regexp.MustCompile(`^([01]?\d|2[0-3]):[0-5]\d(:[0-5]\d)?$`)

// placeWord is the word a description says before s, a place along x:
// on a day (on 2026-06-15), at a time of day or a number (at 14:00, at
// 2026-06-15 14:00, at 2.5), and in a month, a year or a name (in Mar,
// in 2026-06, in West). 'high 2,614 in 2026-06-15' read wrong (t350).
func (p csvPlot) placeWord(s string) string {
	switch {
	case writtenAs("2006-01-02", s) || writtenAs("2.1.2006", s):
		return "on"
	case clock.MatchString(s) || p.xKind == "numbers":
		return "at"
	case year.MatchString(s) || writtenAs("2006-01", s) || writtenAs("01.2006", s):
		return "in"
	}
	if _, ok := whenIn(s, time.UTC); ok {
		return "at"
	}
	return "in"
}

// extremesSaid is column i's highest and lowest, and where: highest West
// 42, lowest North 7; short, the highest alone. "" where it holds no
// number.
func (p csvPlot) extremesSaid(i int) altPart {
	t := p.t
	lo, hi := -1, -1
	var vs = make([]float64, len(t.rows))
	for r, row := range t.rows {
		v, gap, ok := t.cell(i, row[i])
		if gap || !ok {
			continue
		}
		vs[r] = v
		if lo < 0 || v < vs[lo] {
			lo = r
		}
		if hi < 0 || v > vs[hi] {
			hi = r
		}
	}
	switch {
	case lo < 0:
		return altPart{}
	case p.numbersIn(i) == 1:
		one := p.placeSaid(lo) + " " + p.numberSaid(i, vs[lo])
		return altPart{one, one}
	case vs[lo] == vs[hi]:
		each := "each " + p.numberSaid(i, vs[lo])
		return altPart{each, each}
	}
	highest := fmt.Sprintf("highest %s %s", p.placeSaid(hi), p.numberSaid(i, vs[hi]))
	return altPart{highest + fmt.Sprintf(", lowest %s %s", p.placeSaid(lo), p.numberSaid(i, vs[lo])), highest}
}

// heatmapSaid is a heatmap's description after lead: its highest cell
// and its lowest, each with its row and column, named by the corner's
// halves where it names them (true cat, predicted dog). A heatmap said
// only its size, where the guide promised its numbers (t385).
func (p csvPlot) heatmapSaid(lead string) string {
	t := p.t.wholeRun(p.xi, map[bool]string{true: "0"}[p.counts])
	lead += fmt.Sprintf(", %d by %d cells", len(t.rows), len(p.ys))
	type cell struct {
		r, c int
		v    float64
	}
	var lo, hi *cell
	for r, row := range t.rows {
		for c, i := range p.ys {
			v, gap, ok := t.cell(i, row[i])
			if !ok || gap {
				continue
			}
			if lo == nil || v < lo.v {
				lo = &cell{r, c, v}
			}
			if hi == nil || v > hi.v {
				hi = &cell{r, c, v}
			}
		}
	}
	if hi == nil {
		return altFitted(lead+".", nil)
	}
	side, top, named := cornerNames(t.header[p.xi])
	where := func(at *cell) string {
		row, column := strings.TrimSpace(t.rows[at.r][p.xi]), spaced(t.header[p.ys[at.c]])
		if named {
			return fmt.Sprintf("%s %s, %s %s", side, row, top, column)
		}
		return row + ", " + column
	}
	said := func(word string, at *cell) string {
		return fmt.Sprintf("%s %s (%s)", word, p.numberSaid(p.ys[at.c], at.v), where(at))
	}
	if lo.v == hi.v {
		return altFitted(lead+": each "+p.numberSaid(p.ys[hi.c], hi.v)+".", nil)
	}
	for _, s := range []string{said("highest", hi) + ", " + said("lowest", lo), said("highest", hi)} {
		if one := lead + ": " + s + "."; utf8.RuneCountInString(one) <= altMost {
			return one
		}
	}
	return altFitted(lead+".", nil)
}

// scatterSaid is a scatter's description after lead: how many points,
// the range of x, and each series' range up the side. A scatter said
// only its count of points (t385).
func (p csvPlot) scatterSaid(lead string, names []string) string {
	t := p.t
	lead += ", " + p.marksSaid("point", "points")
	// A scatter's x is numbers: csv refuses one of names or dates.
	along := p.rangeSaid(p.xi)
	if along != "" {
		lead += ": " + t.header[p.xi] + " " + along
	}
	var parts []altPart
	for c, i := range p.ys {
		up := p.rangeSaid(i)
		if up == "" {
			continue
		}
		name := t.header[i]
		if c < len(names) {
			name = names[c]
		}
		if len(p.ys) == 1 {
			joint := map[bool]string{true: ", ", false: ": "}[along != ""]
			if one := lead + joint + name + " " + up + "."; utf8.RuneCountInString(one) <= altMost {
				return one
			}
			break
		}
		parts = append(parts, altPart{" " + name + ": " + up + ".", " " + name + ": " + up + "."})
	}
	return altFitted(lead+".", parts)
}

// rangeSaid is column i's least number to its largest, 2 to 40, or the
// one where all are alike; "" where it holds none.
func (p csvPlot) rangeSaid(i int) string {
	var vs []float64
	for _, row := range p.t.rows {
		if v, gap, ok := p.t.cell(i, row[i]); ok && !gap {
			vs = append(vs, v)
		}
	}
	if len(vs) == 0 {
		return ""
	}
	lo, hi := slices.Min(vs), slices.Max(vs)
	from, to := p.numberSaid(i, lo), p.numberSaid(i, hi)
	if i == p.xi && p.t.yearsAlone(i) {
		// 2019 as the axis has it, not 2,019.
		from, to = formatNumber(lo), formatNumber(hi)
	}
	if lo == hi {
		return from
	}
	return from + " to " + to
}

// missSaid is a sentence of the places along x that miss a chart's
// target or limit, after a space (t350): 3 of 11 over Plan: 2026-03,
// 2026-06 and 2026-10. A chart of spending against its plan said each
// series' ends and its high, and not the red bars it was drawn for. ""
// with no target, and on a forest plot, whose line is no target.
func (p csvPlot) missSaid() string {
	if p.target == nil || p.t.interval != nil || len(p.ys) == 0 {
		return ""
	}
	g, vi := *p.target, p.heldY()
	how, what := g.missWords(p.t.header[p.ys[len(p.ys)-1]])
	// The target's numbers as the labels write them, as the rest is: the
	// limit of 56.000 €, not of 56000.
	switch {
	case g.ranged:
		what = p.numberSaid(vi, g.low) + " to " + p.numberSaid(vi, g.level)
	case !g.column:
		what = "the " + g.word() + " of " + p.numberSaid(vi, g.level)
	}
	if p.byExtremes() {
		how = "with a row " + how
	}
	rows := p.missedRows()
	n := len(rows)
	if g.only != "" {
		// One panel's, of several: whose is said.
		how = "of " + p.t.header[vi] + " " + how
	}
	if n == 0 {
		return fmt.Sprintf(" None of the %d %s %s.", p.heldRows(), how, what)
	}
	// Each place as the file writes it, as the ends and the highs are.
	missed := make([]string, min(n, altSeries))
	for c := range missed {
		missed[c] = p.placeSaid(rows[c])
	}
	which := listed(missed)
	if n > altSeries {
		which = strings.Join(missed, ", ") + fmt.Sprintf(" and %d more", n-altSeries)
	}
	return fmt.Sprintf(" %d of %d %s %s: %s.", n, p.heldRows(), how, what, which)
}

// pieSaid is a pie's slices after its lead: how many, and the largest
// and its share of them all.
func (p csvPlot) pieSaid() string {
	t, i := p.t, p.ys[0]
	big, sum, n := -1, 0.0, p.numbersIn(i)
	var vs = make([]float64, len(t.rows))
	for r, row := range t.rows {
		v, gap, ok := t.cell(i, row[i])
		if gap || !ok || v <= 0 {
			continue
		}
		vs[r], sum = v, sum+v
		if big < 0 || v > vs[big] {
			big = r
		}
	}
	said := fmt.Sprintf(", %d %s", n, plural(n, "slice", "slices"))
	if big < 0 {
		return said + "."
	}
	return said + fmt.Sprintf(": largest %s %s, %d%%.", p.placeSaid(big), p.numberSaid(i, vs[big]), int(math.Round(100*vs[big]/sum)))
}

// withDescription is o with an aria description of said, unless it has
// one, or said is "".
func withDescription(o obj, said string) obj {
	if said == "" || index(o, "aria") >= 0 {
		return o
	}
	return append(o, described(said))
}

// csvWords is said, a description, from where csv's own words of a chart
// begin, one of altLeads then " of ", and whether csv wrote it: past the
// title it is led with (ledByTitle), Sales 2026. Line chart of ...
func csvWords(said string) (string, bool) {
	first := -1
	for _, lead := range altLeads {
		if strings.HasPrefix(said, lead+" of ") {
			return said, true
		}
		if at := strings.Index(said, ". "+lead+" of "); at >= 0 && (first < 0 || at < first) {
			first = at
		}
	}
	if first < 0 {
		return said, false
	}
	return said[first+2:], true
}

// retitled is o, was as --set has changed it, with the description csv
// wrote of it led by the title it has now: --set title.text drew one
// title, and the image's text said the one before it (t574). A
// description of one's own, or one --set gives, stays.
func retitled(o, was obj) obj {
	title := func(o obj) string {
		text, _ := keyOf(objOf(keyOf(o, "title")), "text").(string)
		return text
	}
	label := func(o obj) obj { return objOf(keyOf(objOf(keyOf(o, "aria")), "label")) }
	said, _ := keyOf(label(o), "description").(string)
	words, wrote := csvWords(said)
	if !wrote || title(o) == title(was) || said != keyOf(label(was), "description") {
		return o
	}
	return setKey(o, "aria", setKey(objOf(keyOf(o, "aria")), "label", setKey(label(o), "description", ledByTitle(title(o), words))))
}

// csvDescribed is an option's aria, v, without its description where csv
// wrote it, as one of altLeads then " of " (Line chart of ...): nil
// where that leaves nothing in it but enabled, and false where it was
// taken out.
func csvDescribed(v any) (any, bool) {
	aria, _ := v.(obj)
	label, _ := keyOf(aria, "label").(obj)
	said, _ := keyOf(label, "description").(string)
	if _, wrote := csvWords(said); !wrote {
		return v, true
	}
	aria = aria.without("label")
	if label = label.without("description"); len(label) > 0 {
		aria = append(aria, kv{"label", label})
	}
	if len(aria) == 0 || len(aria) == 1 && aria[0].k == "enabled" {
		return nil, false
	}
	return aria, false
}

// withoutDescription is option, JSON, without its aria description, and
// without aria where that leaves nothing in it but enabled; nil where it
// has none. A link the description would take past api.MaxLink leaves it
// out: the alt text still says it (t304).
func withoutDescription(option []byte) []byte {
	fields, err := objectFields(option)
	if err != nil {
		return nil
	}
	var out []field
	found := false
	for _, f := range fields {
		if f.name != "aria" {
			out = append(out, f)
			continue
		}
		aria, ok := without(f.value, "label", "description")
		if !ok {
			return nil
		}
		found = true
		if rest, _ := objectFields(aria); len(rest) > 1 || len(rest) == 1 && rest[0].name != "enabled" {
			out = append(out, field{name: "aria", value: aria})
		}
	}
	if !found {
		return nil
	}
	return objectOf(out)
}

// without is the object raw with its field name's field leaf taken out,
// and name too where that leaves it empty; false where there is no such
// leaf.
func without(raw json.RawMessage, name, leaf string) (json.RawMessage, bool) {
	fields, err := objectFields(raw)
	if err != nil {
		return nil, false
	}
	var out []field
	found := false
	for _, f := range fields {
		if f.name != name {
			out = append(out, f)
			continue
		}
		inner, err := objectFields(f.value)
		if err != nil {
			return nil, false
		}
		var kept []field
		for _, g := range inner {
			if g.name == leaf {
				found = true
				continue
			}
			kept = append(kept, g)
		}
		if len(kept) > 0 {
			out = append(out, field{name: name, value: objectOf(kept)})
		}
	}
	return objectOf(out), found
}

// leadTitle is the title a chart on axes' description is led by: one
// that is not csv's own, given with --title or by --over's file (t439),
// csv's own being the titled names and x's as titleFor writes them;
// "" for csv's own.
func (a csvAsk) leadTitle(kind string, titled []string, x string) string {
	own := a
	own.title = ""
	if a.title == own.titleFor(kind, titled, x) {
		return ""
	}
	return a.title
}

// givenTitle is the title the call gave with --title, which a
// description is led by (ledByTitle); "" for none, and for --over's
// file's, which csv may well have written itself: 'revenue.' led csv's
// own description of revenue. A chart on axes tells csv's own from one
// written by hand (fromTable).
func (a csvAsk) givenTitle() string {
	if a.overTitled {
		return ""
	}
	return a.title
}
