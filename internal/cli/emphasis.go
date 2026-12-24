package cli

import (
	"cmp"
	"errors"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/kmoneil/chartshot-cli/internal/report"
)

// --highlight, --labels, --unit and --slide (t139): what was otherwise
// done to csv's option by hand, much of the work of a chart, and lost on
// the next export.

// fadedColour is what --highlight draws the rest in: a grey seen half
// through, so that it falls back on a white page and on a dark one. A
// grey of its own was brighter than the blue beside it on a dark page.
const fadedColour = "rgba(96,104,118,0.72)"

// labelsFlag is --labels: alone, the numbers csv picks (each bar's, a
// line's last, a miss's and how far), and --labels all, every point's
// number too, a line's and those that hold a target (t150).
type labelsFlag struct{ on, all bool }

// maxLabelled is the most points along x --labels all writes a number
// at on a line: past it they run into each other.
const maxLabelled = 24

func (l *labelsFlag) String() string {
	switch {
	case l == nil || !l.on:
		return "false"
	case l.all:
		return "all"
	}
	return "true"
}

func (l *labelsFlag) Set(s string) error {
	switch s {
	case "all":
		l.on, l.all = true, true
	default:
		on, err := strconv.ParseBool(s)
		if err != nil {
			return errors.New("want all, or nothing after it")
		}
		l.on, l.all = on, false
	}
	return nil
}

func (l *labelsFlag) IsBoolFlag() bool { return true }

// takesWord is whether --labels takes s, the argument after it, as its
// value: all, and nothing else, which is the CSV's name or another's.
func (l *labelsFlag) takesWord(s string) bool { return s == "all" }

// emphasisMistake is what is wrong with --mark, --highlight, --labels
// and --unit as they were given with the rest, or "".
func (a csvAsk) emphasisMistake() string {
	lit := len(a.highlight) > 0
	switch {
	case a.markMistake() != "":
		return a.markMistake()
	case lit && (a.target != "" || a.limit != ""):
		if a.low != "" {
			// A forest plot's points (t424): it spoke of bars.
			miss, clear := "under", "over"
			if a.limit != "" {
				miss, clear = clear, miss
			}
			return fmt.Sprintf("--highlight and --low and --high's line both pick out a forest plot's points: each is red where its interval lies wholly %s the line, solid where wholly %s it, and hollow where it crosses it; give one", miss, clear)
		}
		return "--highlight and --target or --limit both colour the bars: give one"
	case a.labels && a.kind == "sankey":
		return "--labels writes the numbers on bars and at a line's end, and a sankey's names carry their amounts already: leave out --labels"
	case a.labels && a.kind == "scatter":
		return "--labels writes the numbers on bars and at a line's end, and a scatter's points have no room for theirs"
	case a.unit != "" && a.ratio != "":
		return "--ratio draws percents, which say their unit: leave out --unit"
	}
	return ""
}

// unitTemplate is --unit as a value axis writes it: ms after the number,
// % right after it, $, £, ¥ and ₹ before it, and a template with
// {value} in it as it is.
func unitTemplate(unit string) string {
	unit = strings.TrimSpace(unit)
	switch {
	case unit == "" || strings.Contains(unit, "{value}"):
		return unit
	case unit == "%":
		return "{value}%"
	case strings.HasSuffix(unit, "$") || unit == "£" || unit == "¥" || unit == "₹":
		return unit + "{value}"
	}
	return "{value} " + unit
}

// unitNamed is a unit as a sentence names it: ms of the template
// {value} ms, and € as it is.
func unitNamed(unit string) string {
	return strings.TrimSpace(strings.Replace(unit, "{value}", "", 1))
}

// percentNamed is t with the columns ys whose names say they are
// percents (uptime_pct, error_percent, share %) in %, where their cells
// carry no unit, and a note naming them (t203): drawn as plain numbers,
// uptime_pct took a second drawing with --unit %. A long table's
// series are named for its names, Nord, and hold its one measure, held:
// uptime_pct; or carry it, uptime_pct (Nord). Not with --unit, which
// names the unit itself.
func (t *csvTable) percentNamed(ys []int, held []string) (*csvTable, string) {
	measure := len(held) == 1 && saysPercent(held[0])
	var named []int
	var names []string
	for _, i := range ys {
		if (measure || saysPercent(t.header[i])) && t.unit(i) == "" {
			named, names = append(named, i), append(names, t.header[i])
		}
	}
	if len(named) == 0 {
		return t, ""
	}
	whose := plural(len(named), "its name says", "their names say")
	if measure {
		names, whose = held, "its name says"
	}
	listing := listed(names)
	if len(names) > 6 {
		listing = shortList(names)
	}
	return t.withAskedUnit(named, "{value}%"), fmt.Sprintf("%s %s drawn in %%, as %s: --unit names another", listing, plural(len(names), "is", "are"), whose)
}

// partPercent is a number with a % after it, top 10%.
var partPercent = regexp.MustCompile(`[0-9]+(?:[.,][0-9]+)?\s?%`)

// saysPercent is whether a column's name says its numbers are percents:
// a word of it pct, percent or percentage, or a % in it, but one that is
// part of a quantity: slowest 1% (p99) is of milliseconds (t475), where
// Anteil 2026 % is of percents.
func saysPercent(name string) bool {
	rest := partPercent.ReplaceAllStringFunc(name, func(s string) string {
		if v, err := strconv.ParseFloat(strings.Replace(strings.TrimRight(s, "% "), ",", ".", 1), 64); err == nil && v <= 100 {
			return ""
		}
		return s
	})
	if strings.Contains(rest, "%") {
		return true
	}
	for _, word := range strings.FieldsFunc(strings.ToLower(name), func(r rune) bool { return !unicode.IsLetter(r) }) {
		if word == "pct" || word == "percent" || word == "percentage" {
			return true
		}
	}
	return false
}

// withAskedUnit is t with template, --unit's, as the unit of the columns
// ys, in place of what their cells were written with.
func (t *csvTable) withAskedUnit(ys []int, template string) *csvTable {
	if template == "" {
		return t
	}
	out := *t
	// A table of periods or of names may keep no numbers of its own.
	out.numbers = make([]columnNumbers, max(len(t.numbers), len(t.header)))
	copy(out.numbers, t.numbers)
	for _, i := range ys {
		out.numbers[i].asked = template
	}
	return &out
}

// askedUnit is the template --unit gave every one of the columns ys, or
// "" when it gave none.
func (t *csvTable) askedUnit(ys []int) string {
	if len(ys) == 0 || ys[0] >= len(t.numbers) {
		return ""
	}
	asked := t.numbers[ys[0]].asked
	for _, i := range ys[1:] {
		if i >= len(t.numbers) || t.numbers[i].asked != asked {
			return ""
		}
	}
	return asked
}

// labelText is v as a label writes it: to places decimals, its whole
// part grouped by threes as the file writes its numbers (mark), and in
// the axis's template when it has one.
func labelText(v float64, places int, mark rune, template string) string {
	text := grouped3(v, places, mark)
	if template == "" {
		return text
	}
	return strings.Replace(template, "{value}", text, 1)
}

// rawText is what the server's {c} prints of v in template: the number
// as the JSON has it, with no mark between its threes.
func rawText(v float64, template string) string {
	if template == "" {
		return formatNumber(v)
	}
	return strings.Replace(template, "{value}", formatNumber(v), 1)
}

// lineKind is whether kind is drawn as lines.
func lineKind(kind string) bool {
	return kind == "line" || kind == "line-stacked"
}

// labelPosition is where a bar's number goes: over it, past its end
// when it lies along x, or inside its part of a stack.
func (p csvPlot) labelPosition() string {
	switch p.kind {
	case "bar-horizontal":
		return "right"
	case "stacked-bars":
		return "inside"
	}
	return "top"
}

// labelled is the series s of column i, and its data as drawn, with the
// numbers --labels asks for: on each bar, or at a line's end. Horizontal
// bars of one series have theirs unasked. A number is written as
// labelText writes it, the same as on the axis (48,200 where the
// server's {c} prints 48200): once for the series when {c} would print
// each so, else on each bar. --labels all writes a line's at each point,
// as a bar's are. A chart against a target labels its misses only, or
// with --labels all every point (held).
func (p csvPlot) labelled(s obj, data compact, i int, unit string) (obj, compact) {
	asked := p.labels && !p.holds(i)
	if lineKind(p.kind) && (!asked || !p.everyPoint) {
		if name, _ := keyOf(s, "name").(string); asked || p.endsAsked[name] && !p.holds(i) {
			s = append(s, kv{"endLabel", obj{{"show", true}, {"formatter", p.lastText(i, unit)}}})
		}
		return s, data
	}
	if lineKind(p.kind) {
		// A line's labels hang on its points' symbols: with none, as a
		// stack has, its numbers were written and none drawn (t176). Each
		// symbol, as each label is asked for: the server's 'auto' leaves
		// out the ones off the labelled categories, and their labels, where
		// they crowd (W1215, t405).
		s = setKey(setKey(s.without("symbol"), "showSymbol", true), "showAllSymbol", true)
	}
	label := obj{{"show", true}, {"position", p.labelPosition()}}
	if at := slices.IndexFunc(s, func(e kv) bool { return e.k == "label" }); at >= 0 {
		label, s = slices.Clone(s[at].v.(obj)), s.without("label")
	} else if !asked {
		return s, data
	}
	places, whole := p.labelPlaces(i)
	texts := make([]string, len(data))
	under := make([]bool, len(data))
	// On a time axis a point is [date, number], all of which {c} prints:
	// each bar's is written on it.
	same := !p.timeAxis() && !p.valueX()
	for r, v := range data {
		if pair, ok := v.(compact); ok && len(pair) == 2 {
			v = p.pointValue(pair)
		}
		if f, ok := v.(float64); ok {
			texts[r], under[r] = p.written(i, f, places, whole, unit), f < 0
			same = same && texts[r] == rawText(f, unit)
		}
	}
	if same {
		if unit != "" {
			label = append(label, kv{"formatter", strings.Replace(unit, "{value}", "{c}", 1)})
		}
		texts = make([]string, len(data))
	} else if format := p.labelFormat(i, data, places, whole); format != "" {
		// One format for the series where it prints what each text does
		// (t516): a value edited in the JSON keeps its label right.
		label = append(label, kv{"formatter", strings.Replace(cmp.Or(unit, "{value}"), "{value}", format, 1)})
		texts = make([]string, len(data))
	}
	return append(s, kv{"label", label}), p.edged(p.ownLabels(data, texts, under))
}

// ownLabels is data with each item's own label where it has one: its
// text, where it is not the series' (labelled), and past its end where
// it is under 0 (under, underEnd).
func (p csvPlot) ownLabels(data compact, texts []string, under []bool) compact {
	out := slices.Clone(data)
	for r, v := range data {
		item := obj{}
		if texts[r] != "" {
			item = append(item, kv{"formatter", texts[r]})
		}
		if at := p.underEnd(); under[r] && at != "" {
			item = append(item, kv{"position", at})
		}
		if len(item) > 0 {
			out[r] = obj{{"value", v}, {"label", item}}
		}
	}
	return out
}

// underEnd is where a bar that stands under 0 has its number, past its
// end as one over 0 has: the server puts a bar's top at the axis's line
// for one under it, where its number stood away from its bar, and a
// panel's under 0 wrote all of theirs over its name (t189). Lying along
// x, left of its end (t456): right of it, -5 and -12 stood on the side
// of the bars over 0. Either way, one with no room past its end before
// the axis's is written inside it (ends). "" where the numbers are
// inside the bars, of a stack, or are a target's misses.
func (p csvPlot) underEnd() string {
	switch {
	case p.holdsEach():
		return ""
	case p.kind == "bar":
		return "bottom"
	case p.kind == "bar-horizontal":
		return "left"
	}
	return ""
}

// roundedUnder is the data of a series of bars with each bar under 0
// rounded at its end, as one over 0 is (t456): the series' radius is the
// top's, or the right's where bars lie, which the server, as the
// reference, puts at the axis's line on a bar under 0, its end square.
func (p csvPlot) roundedUnder(data compact) compact {
	radius := map[string][]any{"bar": {0, 0, 4, 4}, "bar-horizontal": {4, 0, 0, 4}}[p.kind]
	if radius == nil {
		return data
	}
	out := slices.Clone(data)
	for r, item := range data {
		if v, _ := p.numberOf(item); math.IsNaN(v) || v >= 0 {
			continue
		}
		out[r] = withKey(item, "itemStyle", setKey(objOf(keyOf(objOf(item), "itemStyle")), "borderRadius", radius))
	}
	return out
}

// edged is a line's data with --labels all's numbers kept on the plot:
// the first point's written rightward from it, and the last's leftward
// to it, where centred over them they ran half out, the first over the
// axis's labels. data as it is for anything else.
func (p csvPlot) edged(data compact) compact {
	if !lineKind(p.kind) || !p.everyPoint {
		return data
	}
	first, last := -1, -1
	for r, v := range data {
		if v != nil {
			last = r
			if first < 0 {
				first = r
			}
		}
	}
	if first == last {
		return data // no point, or one, which is centred
	}
	out := slices.Clone(data)
	for at, align := range map[int]string{first: "left", last: "right"} {
		point, ok := out[at].(obj)
		if !ok {
			point = obj{{"value", out[at]}}
		}
		out[at] = setKey(point, "label", setKey(objOf(keyOf(point, "label")), "align", align))
	}
	return out
}

// averagedPlaces is the decimal places the cells of each of the columns
// ys of t are written with, where --mean is to average them, for their
// labels to go by (labelPlaces): nil where it is not, or where what is
// drawn is ratios of them, which have places of their own.
func (a csvAsk) averagedPlaces(t *csvTable, ys []int, ratios bool) []int {
	if !a.mean || ratios {
		return nil
	}
	return t.places(ys)
}

// labelPlaces is how many decimal places a label writes column i's
// numbers to: as many as the table's have. But an average is kept to
// four figures, which is the datum and more than a label wants (5.113
// over a bar of scores from 1 to 10): its label keeps one place more
// than the cells it is of were written with, and enough for two figures
// of the least of them, so 5.1 and 0.034, and never more than the
// average itself keeps.
func (p csvPlot) labelPlaces(i int) (int, bool) {
	places := p.t.places([]int{i})[0]
	c := slices.Index(p.ys, i)
	if c < 0 || len(p.averaged) != len(p.ys) {
		if p.everyPlace(i) {
			return places, true
		}
		return p.figures(i, places)
	}
	if p.floating {
		// A floating bar's ends are rows, written as the file writes
		// them, not means (t430).
		return p.averaged[c], true
	}
	keep := p.averaged[c] + 1
	for _, row := range p.t.rows {
		if v, gap, _ := p.t.cell(i, row[i]); !gap && v != 0 {
			keep = max(keep, 1-magnitude(v))
		}
	}
	return min(places, keep), true
}

// figures is the places column i's labels are written to, its cells
// having places of them, and whether that is fewer, so each label is
// written to all of them, 456.70 beside 987.12: one precision for the
// chart, four figures of its largest number, as an axis is rounded to
// its step; a place more while two numbers would read alike or one not
// 0 as 0 (99.999 beside 99.995); and never under two places, where the
// cells have them, the cents of an amount. A table of 1234.5678,
// 987.12345 and 456.7 was labelled with every digit of each (t297).
func (p csvPlot) figures(i, places int) (int, bool) {
	var values []float64
	for _, row := range p.t.rows {
		if v, gap, _ := p.t.cell(i, row[i]); !gap {
			values = append(values, v)
		}
	}
	return figuresOf(values, places)
}

// figuresOf is figures of the numbers values, whose cells have places.
func figuresOf(values []float64, places int) (int, bool) {
	most := 0.0
	for _, v := range values {
		most = max(most, math.Abs(v))
	}
	for at := max(min(places, 2), 3-magnitude(most)); at < places; at++ {
		if apart(values, at) {
			return at, true
		}
	}
	return places, false
}

// apart is whether the numbers values, written to places, read as
// themselves: none alike that are not, and none not 0 as 0.
func apart(values []float64, places int) bool {
	seen := map[string]float64{}
	for _, v := range values {
		text := strconv.FormatFloat(roundTo(v, places), 'f', places, 64)
		if was, ok := seen[text]; ok && was != v || v != 0 && roundTo(v, places) == 0 {
			return false
		}
		seen[text] = v
	}
	return true
}

// written is column i's number v as a label writes it, to places
// decimals (labelText); with whole, to every one of them (labelPlaces),
// 6.0 beside 6.1, where a number of the file's drops the zeros it ends
// in.
func (p csvPlot) written(i int, v float64, places int, whole bool, unit string) string {
	// Rounded half away from 0, as roundTo does, and not to the even
	// digit: 1234.5 to no places is 1,235.
	text := grouped(roundTo(v, places), places, p.t.mark(i), whole)
	if unit == "" {
		return text
	}
	return strings.Replace(unit, "{value}", text, 1)
}

// everyPlace is whether a label writes column i's numbers to every
// decimal place the column has: csv made them all to one, as an
// average (--mean) or a ratio, and 0.45% beside 0.104% was one chart in
// two precisions (t180).
func (p csvPlot) everyPlace(i int) bool {
	if i < len(p.t.numbers) && p.t.numbers[i].fixed {
		return true
	}
	return slices.Contains(p.ys, i) && len(p.averaged) == len(p.ys)
}

// lastText is column i's last number, as its line's end label writes it.
func (p csvPlot) lastText(i int, unit string) string {
	t := p.t
	for r := len(t.rows) - 1; r >= 0; r-- {
		if v, gap, _ := t.cell(i, t.rows[r][i]); !gap {
			places, whole := p.endPlaces(i, v)
			return p.written(i, v, places, whole, unit)
		}
	}
	return ""
}

// endPlaces is the decimal places column i's end label writes its last
// number v to: as labelPlaces has them for an average or a column csv
// made, and else the figures of v itself. labelPlaces keeps a place more
// while two of a column's numbers would read alike, which its labels at
// each point need and an end label, one number, does not: 111.265 was
// written beside 178.24, for two of the column's earlier numbers alike to
// two places (t417).
func (p csvPlot) endPlaces(i int, v float64) (int, bool) {
	if c := slices.Index(p.ys, i); c >= 0 && len(p.averaged) == len(p.ys) || p.everyPlace(i) {
		return p.labelPlaces(i)
	}
	return figuresOf([]float64{v}, p.t.places([]int{i})[0])
}

// endRoom is the pixels right of the plot that --labels' numbers at the
// ends of lines take, 0 when there are none: --labels all writes the
// last one leftward to its point (edged).
func (p csvPlot) endRoom() int {
	if !p.ended() || p.everyPoint || p.holdsEach() || !lineKind(p.kind) {
		return 0
	}
	most := 0
	for _, i := range p.ys {
		unit, _ := p.t.axisUnit(i)
		if !p.split {
			unit, _ = p.t.axisUnit(p.ys...)
		}
		most = max(most, len([]rune(p.lastText(i, unit))))
	}
	return 7*most + 12
}

// missText is how far v misses aim by, as a label over the miss writes
// it: +2,300 over a limit, -0.69 under a target, +$2,300 with a sign
// before. A hyphen, as the minus is one character a PNG's font lacks.
// Between two percents it is in points (t203): 99.62% against 99.9% is
// -0.28 pts, where -0.28% read as a change of 0.28 percent of 99.9.
func missText(v, aim float64, places int, mark rune, template string) string {
	off := roundTo(v-aim, places)
	sign := "+"
	if off < 0 {
		sign = "-"
	}
	if template == "{value}%" {
		return sign + labelText(math.Abs(off), places, mark, "") + " pts"
	}
	return sign + labelText(math.Abs(off), places, mark, template)
}

// lit is what --highlight picks out: series, by their place among those
// drawn; or the rows of names along x, when one series is drawn as bars
// or a pie. The rest are drawn in fadedColour.
type lit struct {
	series map[int]bool
	rows   map[int]bool
}

// matching is the places in list of name: as it is written, or else in
// any case, a ratio's a / b as --ratio has it, a/b, and a column drawn
// spaced as the file writes it, p50_ms for p50 ms (t365).
func matching(list []string, name string) []int {
	var at []int
	for n, s := range list {
		if s == name {
			at = append(at, n)
		}
	}
	if at != nil {
		return at
	}
	tight := func(s string) string { return strings.ReplaceAll(spaced(s), " / ", "/") }
	for n, s := range list {
		if strings.EqualFold(tight(s), tight(name)) {
			at = append(at, n)
		}
	}
	return at
}

// matchingEither is matching in drawn, the names as --name gave them, or
// else in asRead, the same ones as the file has them (t486).
func matchingEither(drawn, asRead []string, name string) []int {
	if at := matching(drawn, name); at != nil {
		return at
	}
	return matching(asRead, name)
}

// picksRows is whether --highlight may pick out names along x: the bars
// or slices of one series; or the bars of each panel, where --split puts
// one series in each (t286).
func (p csvPlot) picksRows() bool {
	bars := p.kind == "bar" || p.kind == "bar-horizontal" || p.kind == "stacked-bars"
	return len(p.ys) == 1 && (bars || p.kind == "pie") || p.split && p.groups == nil && bars
}

// drawable is what --highlight's names pick out of p, or the report of
// what keeps p from being drawn: its shape (shapeProblem), or a name
// that picks out nothing.
func (p csvPlot) drawable(names []string) (*lit, *report.Report) {
	if bad := p.shapeProblem(); bad != nil {
		return nil, bad
	}
	return p.highlit(names)
}

// highlit is what --highlight's names pick out of p, or the report of a
// name that picks out nothing it can.
func (p csvPlot) highlit(names []string) (*lit, *report.Report) {
	if len(names) == 0 {
		return nil, nil
	}
	drawn := p.highlightable()
	along := []string(nil)
	for _, l := range p.t.labels(p.xi) {
		along = append(along, l.(string))
	}
	l := &lit{series: map[int]bool{}, rows: map[int]bool{}}
	for _, name := range names {
		// --top's Other is named in English too, whatever the chart's
		// language, as months are.
		if strings.EqualFold(name, "Other") && matching(drawn, name) == nil && matching(along, name) == nil {
			name = otherWord(p.locale)
		}
		if p.litSeriesOf(l, drawn, name) {
			continue
		}
		at := p.alongAt(along, name)
		if at == nil || !p.picksRows() {
			// Months are offered by the names they are drawn with.
			if months := p.monthNames(p.locale); months != nil {
				along = months
			}
			return nil, p.highlightMiss(name, distinct(drawn), along, at != nil)
		}
		for _, r := range at {
			l.rows[r] = true
		}
	}
	if len(l.series) == len(drawn) {
		return nil, csvUsage("--highlight names every series drawn (%s), and greys the rest, of which there are none%s",
			listed(drawn), map[bool]string{true: ": it names a bar by its name along x", false: ""}[p.picksRows()])
	}
	return l, nil
}

// highlightable is the names of p's series as --highlight names them: a
// column's, visits, and not its mean's (--rolling); a long table's
// measure, once for each panel it is in (t286).
func (p csvPlot) highlightable() []string {
	if p.groups != nil {
		drawn := make([]string, len(p.ys))
		for c := range p.ys {
			drawn[c] = p.seriesName(c)
		}
		return drawn
	}
	if raw := p.t.unrolled; raw != nil {
		q := p
		q.t = raw
		return q.names()
	}
	return p.names()
}

// highlightableAsRead is highlightable's names as the file has them,
// before --name gave any another.
func (p csvPlot) highlightableAsRead() []string {
	t := p.t
	if p.groups == nil && t.unrolled != nil {
		t = t.unrolled
	}
	asRead := make([]string, len(p.ys))
	for c, i := range p.ys {
		asRead[c] = t.fileHeader(i)
		if p.groups == nil {
			continue
		}
		if _, k := p.groups.of(p.groupHeader(i)); k >= 0 && k < len(p.groups.measuresAsRead) {
			asRead[c] = p.groups.measuresAsRead[k]
		}
	}
	return asRead
}

// litSeriesOf picks out in l the series name names among drawn, or in a
// long table's panels the panel of a name of --by's, each measure in
// it (t286); false where it names none.
func (p csvPlot) litSeriesOf(l *lit, drawn []string, name string) bool {
	if at := matchingEither(drawn, p.highlightableAsRead(), name); at != nil && p.kind != "pie" {
		for _, c := range at {
			l.series[c] = true
		}
		return true
	}
	if p.groups == nil {
		return false
	}
	at := matchingEither(p.groups.names, p.groups.asRead, name)
	for c := range p.ys {
		if at != nil && p.panelOf(c) == at[0] {
			l.series[c] = true
		}
	}
	return at != nil
}

// alongAt is the rows of name along x: as the file writes it, or as a
// month the chart's language names, or English does.
func (p csvPlot) alongAt(along []string, name string) []int {
	if at := matching(along, name); at != nil {
		return at
	}
	if at := matching(p.monthNames(p.locale), name); at != nil {
		return at
	}
	return matching(p.monthNames(""), name)
}

// highlightMiss is the report of --highlight's name that picks out
// nothing: a name along x where no bar can be picked out (along), or a
// name of nothing drawn.
func (p csvPlot) highlightMiss(name string, drawn, names []string, along bool) *report.Report {
	switch {
	case along && lineKind(p.kind) || along && p.kind == "scatter":
		return csvUsage("--highlight names %s along x, and a %s's points are not picked out one by one: it names a series, %s",
			name, map[bool]string{true: "line", false: "scatter"}[lineKind(p.kind)], listed(drawn))
	case along:
		return csvUsage("--highlight names %s along x, which picks out a bar where one series is drawn, and %d are: it names a series, %s",
			name, len(drawn), listed(drawn))
	}
	shown := names
	if len(shown) > 6 {
		shown = append(slices.Clone(shown[:6]), fmt.Sprintf("%d more", len(names)-6))
	}
	rep := csvUsage("--highlight names `%s`, and no series drawn or name along x is called that%s", name, didYouMean(nearest(name, append(slices.Clone(drawn), names...))))
	rep.Error.Hint = "the series are " + listed(drawn) + "; the names along x " + listed(shown)
	if p.groups != nil {
		rep.Error.Hint = "the series are " + listed(drawn) + ", in a panel for each of " + listed(p.groups.namesWritten()) + "; the names along x " + listed(shown)
	}
	return rep
}

// recoloured is o with the series p.lit does not pick out faded. Those it
// picks out are given no colour, so they take the theme's palette in
// order, the first its first colour: a series given a colour takes none
// of the palette's, as the reference draws it. So a dark theme lifts them
// for its ground, as it does every series csv leaves uncoloured.
func (p csvPlot) recoloured(o obj) obj {
	if p.lit == nil || len(p.lit.series) == 0 {
		return o
	}
	o = slices.Clone(o)
	for i, e := range o {
		if e.k != "series" {
			continue
		}
		series := slices.Clone(e.v.([]any))
		// --rolling's faint series after the means, each as its mean.
		of := p.seriesColumns()
		for c := range min(len(series), len(of)) {
			if !p.lit.series[of[c]] {
				s := series[c].(obj)
				series[c] = setKey(s, "itemStyle", setKey(objOf(keyOf(s, "itemStyle")), "color", fadedColour))
			}
		}
		o[i].v = series
	}
	return o
}

// seriesColumns is the place in ys of the column each of p's series
// draws: each once, then under --rolling each smoothed one again, faint
// (rawSeries), where --rolling N:COLUMN smooths some alone (t446).
func (p csvPlot) seriesColumns() []int {
	var of []int
	for c := range p.ys {
		of = append(of, c)
	}
	if raw := p.t.unrolled; raw != nil {
		for c, i := range p.ys {
			if p.t.header[i] != raw.header[i] {
				of = append(of, c)
			}
		}
	}
	return of
}

// litSeries is a series of bars with the colour of those p.lit picks
// out written on it: the theme's first, palette(0), which it is drawn
// in unwritten. Written, it is the same in each of --split's panels,
// and in panels' figure of charts that each pick out a name, where one
// name was drawn in three colours, the figure's a series (t286).
func (p csvPlot) litSeries(s obj) obj {
	if p.lit == nil || len(p.lit.rows) == 0 || p.kind == "pie" {
		return s
	}
	return setKey(s, "itemStyle", setKey(objOf(keyOf(s, "itemStyle")), "color", "palette(0)"))
}

// litBars is the data of the series of one column with the bars of the
// rows p.lit does not pick out faded, and those it does left in the
// series' own colour, the theme's first.
func (p csvPlot) litBars(data compact) compact {
	if p.lit == nil || len(p.lit.rows) == 0 {
		return data
	}
	out := slices.Clone(data)
	for r := range out {
		if !p.lit.rows[r] {
			out[r] = withKey(out[r], "itemStyle", obj{{"color", fadedColour}})
		}
	}
	return out
}

// withKey is a point of a series' data with the key k: a number made an
// object of its value and k, an object with k added; a gap stays one.
func withKey(v any, k string, val any) any {
	switch v := v.(type) {
	case nil:
		return nil
	case obj:
		return append(v.without(k), kv{k, val})
	}
	return obj{{"value", v}, {k, val}}
}

// litSankey is a sankey's colours, nodes and links with --highlight's
// names picked out: those names, and the flows into and out of them, in
// lit, the palette's first colour (paletteColours), and the rest faded.
func litSankey(names []string, picked []string, data, links []any, flows []flow, lit string) (colours, nodes, bands []any, bad *report.Report) {
	if len(picked) == 0 {
		return nil, data, links, nil
	}
	on := map[string]bool{}
	for _, name := range picked {
		at := matching(names, name)
		if at == nil {
			rep := csvUsage("--highlight names `%s`, and no name in the flows is called that%s", name, didYouMean(nearest(name, names)))
			rep.Error.Hint = "its names are " + strings.Join(names, ", ")
			return nil, nil, nil, rep
		}
		on[names[at[0]]] = true
	}
	nodes, bands = slices.Clone(data), slices.Clone(links)
	for n, name := range names {
		if on[name] {
			nodes[n] = append(nodes[n].(obj), kv{"itemStyle", obj{{"color", lit}}})
		}
	}
	for n, f := range flows {
		if on[f.from] || on[f.to] {
			bands[n] = append(bands[n].(obj), kv{"lineStyle", obj{{"color", lit}}})
		}
	}
	return []any{fadedColour}, nodes, bands, nil
}

// The sizes of --slide's text, for a chart drawn 800 pixels wide: a
// third larger than the server's own (a title of 18, the rest 12), as
// the image is a third wider than the 600 it draws unless told.
const (
	slideTitle   = 24
	slideSubtext = 15
	slideText    = 16
	slideLabel   = 15
)

// slideNotes is what stderr says of --slide: that the file carries the
// size it is laid out for (t136), a tall chart's (panels, many
// questions) its own height (t174), or with -w or -h given, that it is
// laid out for that size, and for a tall one, the size to draw it, the
// height a note's before it. Where the file carries no pixel ratio,
// --dpr 2 is named, here or on render (t155): a slide's PNG at 800 is
// soft on a projector.
func (a csvAsk) slideNotes(tall int) []string {
	dpr := a.carried(tall).dpr.v
	sharp := ""
	if dpr == nil {
		sharp = ": --dpr 2, here or on render, for a PNG 1600 pixels wide"
	}
	w, h := slideBox(tall)
	switch {
	case !a.slide:
		return nil
	case a.slideSized() && dpr != nil:
		return []string{fmt.Sprintf("its text is for a slide, and the file carries the size it is laid out for, %d by %d, at a pixel ratio of %s", w, h, strconv.FormatFloat(*dpr, 'g', -1, 64))}
	case a.slideSized():
		return []string{fmt.Sprintf("its text is for a slide, and the file carries the size it is laid out for, %d by %d", w, h) + sharp}
	}
	// -h given and not -w: a tall chart's width is still to give, and its
	// height, where -h is short of it, the note before this one says.
	if tall > 0 && a.set.width.v == nil {
		return []string{"its text is for a slide: render it -w 800" + sharp}
	}
	// Laid out for -w and -h where given: it said 800 by 450 of a file
	// that carries 640 by 540 (t317).
	return []string{fmt.Sprintf("its text is for a slide, laid out for %d by %d", cmp.Or(a.givenWidth(), w), cmp.Or(a.givenHeight(), h))}
}

// dressed is o as --subtitle, --slide and --over leave it: a line under
// its title, its text larger, and one's own option laid over it last,
// so that the hand's part wins; with --over's notes.
func dressed(o obj, ask csvAsk) (obj, []string, *report.Report) {
	o, bad := subtitled(o, ask.subtitle)
	if bad != nil {
		return nil, nil, bad
	}
	if ask.slide {
		o = forSlide(o)
	}
	o = footnoted(o, ask)
	laid, notes := laidOver(o, ask.over, ask)
	if ask.footnote != "" {
		laid = keptOver(laid, o)
	}
	return laid, notes, nil
}

// forSlide is o with --slide's larger text, and room made for it: what
// is under the title moves down as far as the title and a line under it
// grow, and the edges that hold labels widen by a third.
func forSlide(o obj) obj {
	o = slices.Clone(o)
	grow, titled := 0, false
	if at := index(o, "title"); at >= 0 {
		title := setKey(o[at].v.(obj), "textStyle", obj{{"fontSize", slideTitle}})
		grow, titled = 8, true
		if index(title, "subtext") >= 0 {
			title = setKey(title, "subtextStyle", obj{{"fontSize", slideSubtext}})
			grow += 4
		}
		o[at].v = title
	}
	below := 0
	if at := index(o, "legend"); at >= 0 {
		legend := setKey(o[at].v.(obj), "textStyle", obj{{"fontSize", slideLabel}})
		top, atTop := keyOf(legend, "top").(int)
		switch {
		case atTop && top > 12:
			// Beside the line under the title, or under the title (on
			// the left): down as far as they grow, and under the title
			// the plot further, for the legend's own larger line.
			legend = setKey(legend, "top", top+grow)
			if index(legend, "left") >= 0 {
				grow += 4
			}
		case atTop && !titled:
			grow += 4
		case !atTop:
			below = 4
		}
		o[at].v = legend
	}
	for i, e := range o {
		switch e.k {
		case "grid":
			o[i].v = eachObj(e.v, func(_ int, g obj) obj { return slideGrid(g, grow, below) })
		case "parallel":
			o[i].v = slideGrid(slices.Clone(objOf(e.v)), grow, below)
		case "xAxis", "yAxis":
			o[i].v = eachObj(e.v, func(_ int, a obj) obj { return slideAxis(a) })
		case "series":
			o[i].v = eachObj(e.v, func(_ int, s obj) obj { return slideSeries(s, grow) })
		}
	}
	return o
}

// slideGrid is a grid with room for --slide's text: one at the top, its
// top in pixels, lower by grow, and one at the bottom higher by below
// for a legend there, and by the labels' growth where they hang under
// it, as --split's panels' do, which left the mark no corner (t192; an
// edge between panels is a share of the canvas); an edge that holds
// labels (one past the 24 pixels kept anyway, and the left where the
// grid does not fit its labels itself, or keeps room past them for an
// axis's name) a third wider. Panels side by side are placed for the
// wider labels (layout).
func slideGrid(g obj, grow, below int) obj {
	fits := index(g, "containLabel") >= 0
	for i, e := range g {
		px, ok := e.v.(int)
		switch {
		case !ok:
		case e.k == "top":
			g[i].v = px + grow
		case e.k == "bottom" && fits:
			g[i].v = px + below
		case e.k == "bottom":
			g[i].v = px + below + slideText - 12
		case e.k == "left" && (!fits || px > 16):
			g[i].v = 16 + (px-16)*4/3
		case e.k == "right" && px > 24:
			g[i].v = px * 4 / 3
		}
	}
	return g
}

// slideAxis is an axis with --slide's text: its labels, unless hidden,
// and its name.
func slideAxis(a obj) obj {
	if at := index(a, "axisLabel"); at < 0 {
		a = append(a, kv{"axisLabel", obj{{"fontSize", slideText}}})
	} else if keyOf(a[at].v.(obj), "show") != false {
		a[at].v = setKey(a[at].v.(obj), "fontSize", slideText)
	}
	if index(a, "name") >= 0 {
		// Over what the name had: a panel's starts at its line (t166).
		own, _ := keyOf(a, "nameTextStyle").(obj)
		a = setKey(a, "nameTextStyle", setKey(slices.Clone(own), "fontSize", slideLabel))
	}
	// A name under the labels, the year's (yearNamed), as far under the
	// larger labels as it was under the usual.
	if gap, ok := keyOf(a, "nameGap").(int); ok {
		a = setKey(a, "nameGap", gap*4/3)
	}
	return a
}

// slideSeries is a series with --slide's text and marks: its labels
// larger, a line a pixel wider, a point larger, bars a third wider, and
// a sankey lower by grow, with a third more room for its names.
func slideSeries(s obj, grow int) obj {
	for i, e := range s {
		switch v := e.v.(type) {
		case obj:
			s[i].v = slideStyle(e.k, v)
		case compact:
			s[i].v = slideData(v)
		case []any:
			if e.k == "data" {
				s[i].v = []any(slideData(compact(v)))
			}
		case int:
			s[i].v = slideSize(e.k, v, s, grow)
		}
	}
	if typ := keyOf(s, "type"); typ == "sankey" || typ == "pie" {
		s = setKey(s, "label", setKey(objOf(keyOf(s, "label")), "fontSize", slideLabel))
	}
	return s
}

// slideStyle is a series' key k, an object, for --slide: a label's text
// larger, and a line's width a pixel more.
func slideStyle(k string, v obj) obj {
	switch k {
	case "label", "endLabel":
		return setKey(v, "fontSize", slideLabel)
	case "upperLabel":
		// A treemap's headers, in a band as much taller.
		v = setKey(v, "fontSize", slideLabel)
		if h, ok := keyOf(v, "height").(int); ok {
			v = setKey(v, "height", h+slideLabel-12)
		}
		return v
	case "lineStyle":
		if w, ok := keyOf(v, "width").(int); ok && w > 0 {
			return setKey(v, "width", w+1)
		}
	case "markLine", "markArea":
		if at := index(v, "label"); at >= 0 {
			v = setKey(v, "label", setKey(v[at].v.(obj), "fontSize", slideLabel))
		}
		// A line's own name, of a mark where the axis begins, as large;
		// and a band's own, beside --limit's band (withBands), at the first
		// of its pair.
		if at := index(v, "data"); at >= 0 {
			v = setKey(v, "data", eachObj(v[at].v, func(_ int, item obj) obj {
				if label := objOf(keyOf(item, "label")); index(label, "formatter") >= 0 {
					return setKey(item, "label", setKey(label, "fontSize", slideLabel))
				}
				return item
			}))
			v = setKey(v, "data", eachPair(keyOf(v, "data"), func(item obj) obj {
				if label, ok := keyOf(item, "label").(obj); ok {
					return setKey(item, "label", setKey(label, "fontSize", slideLabel))
				}
				return item
			}))
		}
	}
	return v
}

// slideSize is a series' key k, a number of pixels, for --slide.
func slideSize(k string, px int, s obj, grow int) int {
	switch {
	case k == "symbolSize":
		return px + 4
	case k == "barMaxWidth" || k == "barWidth":
		return px * 4 / 3
	case k == "top" && keyOf(s, "type") == "treemap":
		// Under the title, which grows: the boxes were laid out so.
		return px + grow
	case keyOf(s, "type") != "sankey":
	case k == "top":
		return px + grow
	case k == "right", k == "left" && px > 24:
		// Room for names, which are a third wider: the first names'
		// on the left where they are written there (sankeyRoom).
		return 24 + (px-24)*4/3
	}
	return px
}

// slideData is a series' data with the label of each point that has its
// own (a miss's distance, a number grouped by threes) larger, as the
// series' is.
func slideData(data compact) compact {
	out := slices.Clone(data)
	for n, v := range data {
		if p, ok := v.(obj); ok && index(p, "label") >= 0 {
			out[n] = setKey(p, "label", setKey(keyOf(p, "label").(obj), "fontSize", slideLabel))
		}
	}
	return out
}

// eachObj is v, an object or a list of them, with each object as f
// makes it, given its place in the list.
func eachObj(v any, f func(int, obj) obj) any {
	switch v := v.(type) {
	case obj:
		return f(0, slices.Clone(v))
	case []any:
		out := slices.Clone(v)
		for n, e := range v {
			if o, ok := e.(obj); ok {
				out[n] = f(n, slices.Clone(o))
			}
		}
		return out
	}
	return v
}

// index is the place of key k in o, or -1.
func index(o obj, k string) int {
	return slices.IndexFunc(o, func(e kv) bool { return e.k == k })
}

// keyOf is the value of key k in o, or nil.
func keyOf(o obj, k string) any {
	if at := index(o, k); at >= 0 {
		return o[at].v
	}
	return nil
}

// objOf is v as an object, or an empty one.
func objOf(v any) obj {
	o, _ := v.(obj)
	return o
}

// setKey is o with key k set to v: in its place when o has it, else
// added at the end.
func setKey(o obj, k string, v any) obj {
	o = slices.Clone(o)
	if at := index(o, k); at >= 0 {
		o[at].v = v
		return o
	}
	return append(o, kv{k, v})
}

// keyed is an object put together a key at a time, each found by its name
// past the first few, where setKey copies the object and looks through it
// for each: a file of 40,000 keys took 17 seconds to read (t573).
type keyed struct {
	o  obj
	at map[string]int
}

// keyedFrom is o, copied, to set keys of.
func keyedFrom(o obj) *keyed { return &keyed{o: slices.Clone(o)} }

// place is the place of key k, or -1.
func (e *keyed) place(k string) int {
	if len(e.o) <= 16 {
		return index(e.o, k)
	}
	if e.at == nil {
		e.at = make(map[string]int, 2*len(e.o))
		for n, f := range slices.Backward(e.o) {
			e.at[f.k] = n
		}
	}
	if at, ok := e.at[k]; ok {
		return at
	}
	return -1
}

// get is the value of key k, or nil.
func (e *keyed) get(k string) any {
	if at := e.place(k); at >= 0 {
		return e.o[at].v
	}
	return nil
}

// set sets key k to v: in its place, else added at the end.
func (e *keyed) set(k string, v any) {
	if at := e.place(k); at >= 0 {
		e.o[at].v = v
		return
	}
	if e.at != nil {
		e.at[k] = len(e.o)
	}
	e.o = append(e.o, kv{k, v})
}

// eachPair is v, a markArea's data, with the first end of each pair put
// through f: where a band's own name and colour are.
func eachPair(v any, f func(obj) obj) any {
	list, ok := v.([]any)
	if !ok {
		return v
	}
	out := slices.Clone(list)
	for n, e := range list {
		if pair, ok := e.([]any); ok && len(pair) > 0 {
			if first, ok := pair[0].(obj); ok {
				pair = slices.Clone(pair)
				pair[0] = f(slices.Clone(first))
				out[n] = pair
			}
		}
	}
	return out
}

// formatted is a label's format as the server reads one, {c:,.2f}: the
// number to so many places, a comma between each three digits, and with
// ~ the zeros its decimals end in left off.
var formatted = regexp.MustCompile(`\{c:,\.(\d+)(~?)f\}`)

// labelFormat is the format that prints each of column i's numbers in
// data as written does, to places and whole or not, {c:,.1f}; "" where
// the server's would not print the same: along dates or numbers, where
// {c} is a pair; in a locale or a file that writes 1.234,5, which a
// format follows the chart in and csv's text the file; and for a number
// that rounds from halfway, past 15 figures, or to a 0 under 0, which
// two ways of rounding may write apart.
func (p csvPlot) labelFormat(i int, data compact, places int, whole bool) string {
	if p.timeAxis() || p.valueX() || p.t.mark(i) != '.' || !slices.Contains([]string{"", "en", "ja", "zh"}, strings.ToLower(strings.TrimSpace(p.locale))) {
		return ""
	}
	scale := math.Pow10(max(places, 0))
	for _, v := range data {
		f, ok := v.(float64)
		if !ok {
			continue
		}
		at := math.Abs(f) * scale
		if math.IsInf(at, 0) || math.IsNaN(at) || at >= 1e15 || math.Abs(at-math.Floor(at)-0.5) < 1e-6 || f < 0 && roundTo(f, places) == 0 {
			return ""
		}
	}
	trim := "~"
	if whole || places <= 0 {
		trim = ""
	}
	return fmt.Sprintf("{c:,.%d%sf}", max(places, 0), trim)
}

// templateText is what the server writes of v by a label's template:
// {c} the number as the JSON has it, or a format's (labelFormat).
func templateText(template string, v float64) string {
	if m := formatted.FindStringSubmatch(template); m != nil {
		places, _ := strconv.Atoi(m[1])
		return strings.Replace(template, m[0], grouped(roundTo(v, places), places, '.', m[2] == ""), 1)
	}
	return strings.Replace(template, "{c}", formatNumber(v), 1)
}
