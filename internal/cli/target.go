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

// target is what the one column drawn is held against: a column of
// targets, drawn second, or one number; to be reached, or with atMost
// to be stayed under (a plan, a budget).
type target struct {
	// column is whether the targets are a column of the file, the
	// second of those drawn; else level is the one number.
	column bool
	level  float64
	atMost bool
	// ranged is --limit LOW,HIGH's: the numbers are to stay within low
	// and level, a cold room's 2 to 8 C (t229).
	ranged bool
	low    float64
	// name is what --target NUMBER=NAME calls its line, named whether one
	// was given, "" for none: 0=no effect, or 0= for no label (t351).
	name  string
	named bool
	// reference is whether the line is what a forest plot's intervals are
	// read against, written as its number and not as a target.
	reference bool
	// percent is whether the numbers held against it are drawn in %, and
	// it is written so (t489).
	percent bool
	// only is COLUMN=NUMBER's column, the one panel of --split's held
	// against the number, as it was given, and at its place in the table
	// drawn (heldAmong); "" where every panel is, or the one column drawn.
	only string
	at   int
}

// heldAmong has the target, where there is one, written in % where the
// column of t held against it is: the first of ys, those drawn, or the
// one COLUMN=NUMBER names, which it finds among them. One of several is
// a panel of --split's (t523): a cold room's 2 to 8 C was drawn across
// its compressor's current too, half of whose rows it marked red.
func (g *target) heldAmong(t *csvTable, ys []int, split bool) *report.Report {
	if g == nil || len(ys) == 0 {
		return nil
	}
	held := ys[0]
	if g.only != "" {
		i, bad := t.column(g.flag(), g.only)
		switch {
		case bad != nil:
			return bad
		case !slices.Contains(ys, i):
			return csvUsage("%s %s=%s holds %s against it, which is not drawn: -y names the columns drawn", g.flag(), g.only, g.levelText(), t.asWritten(i))
		case len(ys) == 1:
			// The one drawn, as the number alone holds it.
			g.only = ""
		case !split:
			return csvUsage("%s %s=%s holds %s alone of the %d columns drawn, and one plot is one scale for them all: give --split for a panel each",
				g.flag(), g.only, g.levelText(), t.asWritten(i), len(ys))
		}
		held, g.at = i, i
	}
	g.percent = unitNamed(t.unit(held)) == "%"
	return nil
}

// levelText is the target's number as an option takes it: 8, or a
// range's 2,8.
func (g target) levelText() string {
	level := strconv.FormatFloat(g.level, 'f', -1, 64)
	if g.ranged {
		return strconv.FormatFloat(g.low, 'f', -1, 64) + "," + level
	}
	return level
}

// holds is whether column i is held against p's target: each column
// drawn, or the one COLUMN=NUMBER names.
func (p csvPlot) holds(i int) bool {
	return p.target != nil && (p.target.only == "" || p.target.at == i)
}

// holdsEach is whether every column drawn is held against p's target,
// and none is a panel drawn plain beside the one that is.
func (p csvPlot) holdsEach() bool {
	return p.target != nil && p.target.only == ""
}

// heldY is the column a description says the misses of: the first
// drawn, or the one COLUMN=NUMBER names.
func (p csvPlot) heldY() int {
	if p.target != nil && p.target.only != "" {
		return p.target.at
	}
	return p.ys[0]
}

// isLevel is whether s is what a target of no column is given as: a
// number, or a range's LOW,HIGH.
func isLevel(s string) bool {
	_, number := finiteNumber(s)
	_, _, ranged := numberRange(s)
	return number || ranged
}

// written is the target's number at level as the axis writes its own:
// "limit 1" stood on an axis of 0% to 40%.
func (g target) written(level float64) string {
	if g.percent {
		return formatNumber(level) + "%"
	}
	return formatNumber(level)
}

// lineText is what the line at level is labelled: its name, with its
// number on each end of a range; "target 80", or "limit 8"; on a forest
// plot the number alone, as "target 0" read as an aim where the line is
// no effect (t351). "" for no label.
func (g target) lineText(level float64) string {
	switch {
	case g.named && g.name != "" && g.ranged:
		return g.name + " " + g.written(level)
	case g.named:
		return g.name
	case g.reference:
		return g.written(level)
	}
	return g.word() + " " + g.written(level)
}

// maxTargetBars is the most dates drawn as bars against a target: a
// month's days. Past it a run of dates is a line on its time axis.
const maxTargetBars = 31

// flag is the option the target was given with.
func (g target) flag() string {
	if g.atMost {
		return "--limit"
	}
	return "--target"
}

// The colours of a chart against a target: its bars are the palette's
// first, those that miss the target its red, and the target grey, a
// line targetWidth wide, dashed over targetUnder.
//
// targetUnder is a solid line under the dashes, the same width, so that
// they show on a bar of any colour (t138): it darkens what is under each
// gap. It was white, which on a white page is no colour; but one option
// is drawn in both themes (render --dark, url --dark), and on a dark
// page the white gaps made the line a bright stripe, the loudest mark on
// the chart, where the legend showed a grey dashed one (t171). A
// quarter of black is all but the page on a dark one, a pale grey on a
// white one, and still marks each gap on a bar.
const (
	missedColour = "#d8312e"
	targetColour = "#6b7280"
	targetUnder  = "rgba(0,0,0,0.25)"
	targetWidth  = 2
)

// askedColumns is what --ratio, --target and --limit ask to be read:
// the ratios or the target, and the columns they need as -y names
// them, "" when it is -y's own or every column of numbers.
func (t *csvTable) askedColumns(xi int, ask csvAsk, made []ratio) ([]ratio, *target, string, *report.Report) {
	ratios, y, bad := t.ratioColumns(xi, ask)
	if bad != nil {
		return nil, nil, "", bad
	}
	plan, held, bad := t.targetColumns(xi, ask)
	if ratios == nil {
		// A long table's, a name each, by the places of its columns.
		ratios = made
	}
	return ratios, plan, cmp.Or(y, held), bad
}

// targetColumns is --target's or --limit's target, and the two columns
// to read when it is a column: the one drawn, which is -y's or the one
// column of numbers besides it, then the target's.
func (t *csvTable) targetColumns(xi int, ask csvAsk) (*target, string, *report.Report) {
	plan := &target{atMost: ask.limit != ""}
	given := ask.target + ask.limit
	if given == "" {
		return nil, "", nil
	}
	if !slices.Contains(t.header, given) {
		if numbered, bad := plan.numbered(t, given, ask); numbered || bad != nil {
			return plan, "", bad
		}
	}
	if of := map[bool]string{true: "--ratio's percents", false: "a long table's series"}[ask.ratio != ""]; ask.ratio != "" || len(ask.held) > 0 {
		return nil, "", csvUsage("%s holds %s against a NUMBER, %s 5, and was given `%s`", plan.flag(), of, plan.flag(), given)
	}
	ti, bad := t.column(plan.flag(), given)
	if bad != nil {
		bad.Error.Detail += ", and it is no number"
		return nil, "", bad
	}
	if ask.split {
		// Each panel's would need its own column (t375).
		return nil, "", csvUsage("%s %s with --split: a column of targets holds one column against it, and --split draws a panel each; a NUMBER is drawn in every panel: %s 8, or draw %s without --split",
			plan.flag(), given, plan.flag(), given)
	}
	plan.column = true
	if ask.y != "" {
		return plan, ask.y + "," + keepCommas(given), nil
	}
	var others []string
	for i := range t.header {
		if i != xi && i != ti && t.numeric(i) {
			others = append(others, t.header[i])
		}
	}
	if len(others) != 1 {
		return nil, "", csvUsage("%s holds one column of numbers against %s, and %s has %d besides it: name the one with -y",
			plan.flag(), given, t.shown, len(others))
	}
	return plan, others[0] + "," + given, nil
}

// numbered reads given, which names no column, as the target's number,
// and is whether it is one: NUMBER, or --limit's LOW,HIGH, with =NAME
// after it for its line's name, and COLUMN= before it for the one
// column held.
func (g *target) numbered(t *csvTable, given string, ask csvAsk) (bool, *report.Report) {
	// COLUMN=NUMBER holds that column alone, as --unit COLUMN=UNIT gives
	// one its unit; the number is then read as any is.
	if column, rest, cut := strings.Cut(given, "="); cut && !isLevel(column) {
		if level, _, _ := strings.Cut(rest, "="); isLevel(level) {
			g.only, given = strings.TrimSpace(column), rest
		}
	}
	if g.only != "" && ask.ratio == "" && len(ask.held) == 0 {
		// Said of the file's own columns, by their names in it; a
		// ratio's or a long table's series is found once it is made
		// (heldAmong).
		if _, bad := t.column(g.flag(), g.only); bad != nil {
			return false, bad
		}
	}
	// NUMBER=NAME names the line, as --mark names its marks.
	if number, name, named := strings.Cut(given, "="); named && isLevel(number) {
		given, g.name, g.named = number, strings.TrimSpace(name), true
	}
	if level, ok := finiteNumber(given); ok {
		g.level = level
		return true, nil
	}
	low, high, ok := numberRange(given)
	switch {
	case !ok:
		return false, nil
	case !g.atMost:
		return false, csvUsage("--target %s is a range, which the numbers are to stay within: --limit %s", given, given)
	case low >= high:
		return false, csvUsage("--limit %s is LOW,HIGH, the range the numbers are to stay within, and %s is not under %s", given, formatNumber(low), formatNumber(high))
	}
	g.ranged, g.low, g.level = true, low, high
	return true, nil
}

// aims is the numbers a's --target or --limit gives, both of a range's;
// none where it names a column of t's or is not given.
func (a csvAsk) aims(t *csvTable) []float64 {
	given := a.target + a.limit
	if given == "" || slices.Contains(t.header, given) {
		return nil
	}
	g := target{atMost: a.limit != ""}
	switch numbered, _ := g.numbered(t, given, a); {
	case !numbered:
		// What is wrong with it is said where it is read (targetColumns).
		return nil
	case g.ranged:
		return []float64{g.low, g.level}
	}
	return []float64{g.level}
}

// placesApart is places, or as many more as v is to be written with to
// stay on the side of each of t's aims it lies on: 99.8996 is 99.9 to one
// place, and an SLA of 99.9 was missed and read as met (t544). One as near
// as dividing floats leaves it to its aim is on it, and no miss.
func (t *csvTable) placesApart(v float64, places int) int {
	for _, aim := range t.aims {
		side := cmp.Compare(v, aim)
		if math.Abs(v-aim) <= 1e-9*math.Abs(aim) {
			side = 0
		}
		for places < 15 && cmp.Compare(roundTo(v, places), aim) != side {
			places++
		}
	}
	return places
}

// rounded is v to places, or to those that keep it apart from t's aims.
func (t *csvTable) rounded(v float64, places int) float64 {
	return roundTo(v, t.placesApart(v, places))
}

// finiteNumber is s as a number, and false for what is none, or not a
// finite one.
func finiteNumber(s string) (float64, bool) {
	v, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	return v, err == nil && !math.IsInf(v, 0) && !math.IsNaN(v)
}

// numberRange is LOW,HIGH as two numbers, in the order given.
func numberRange(s string) (low, high float64, ok bool) {
	a, b, cut := strings.Cut(s, ",")
	low, okLow := finiteNumber(a)
	high, okHigh := finiteNumber(b)
	return low, high, cut && okLow && okHigh
}

// past is whether v misses its aim, and the aim it misses: under a
// target, over a limit, or outside a range, by its nearer end.
func (g target) past(v, aim float64) (bool, float64) {
	switch {
	case g.ranged && v < g.low:
		return true, g.low
	case g.atMost:
		return v > aim, aim
	}
	return v < aim, aim
}

// labelledEnd is a number drawn with its label: its place in the
// column's data, the number, and the target's line it stands against.
type labelledEnd struct {
	at      int
	v, line float64
}

// held is the column drawn as it stands against its target: each
// number, with those that miss it in red; the names of those; the least
// and the largest of the numbers and their targets; and the numbers
// drawn with a label, each with its line.
func (p csvPlot) held() (data []any, missed []string, low, high float64, labelled []labelledEnd) {
	t, g, vi := p.t, *p.target, p.ys[0]
	low, high = math.Inf(1), math.Inf(-1)
	// With --labels, each miss says its number and how far it misses by
	// after it, to as many decimals as the numbers and the targets have;
	// with --labels all, every point says its number too (t150). A miss
	// said how far alone, and a chart of coverage no longer said
	// codec/frame was at 77.1%, its point, where it said -2.9 pts (t384).
	unit, _ := t.axisUnit(p.ys...)
	places := p.heldPlaces()
	// A forest plot's --labels writes each point's number, its estimate,
	// beside it and clear of its whisker: the points were written with no
	// label, and --labels drew nothing and said nothing (t351). How far a
	// miss lies from the line says nothing of its interval.
	forest := p.t.interval != nil && p.labels
	position := p.labelPosition()
	if forest {
		position = map[bool]string{false: "right", true: "top"}[p.kind == "bar-horizontal"]
	}
	label := func(text string) kv {
		return kv{"label", obj{{"show", true}, {"position", position}, {"formatter", text}}}
	}
	plain := func(v float64) any {
		if !p.everyPoint && !forest {
			return v
		}
		return obj{{"value", v}, label(p.written(vi, v, places, p.everyPlace(vi), unit))}
	}
	names := p.xNames()
	type end struct {
		at       int
		v, line  float64
		labelled bool
	}
	var ends []end
	for r, row := range t.rows {
		v, gap, _ := t.cell(vi, row[vi])
		if gap {
			data = append(data, nil)
			continue
		}
		low, high = p.reach(row, v, low, high)
		aim, has := p.aimOf(row)
		if !has {
			data = append(data, plain(v))
			continue
		}
		low, high = min(low, aim), max(high, aim)
		if g.ranged {
			low = min(low, g.low)
		}
		if missing, at, off := p.misses(row, v, aim); missing {
			aim = at
			missed = append(missed, names[r])
			miss := obj{{"value", v}, {"itemStyle", obj{{"color", missedColour}}}}
			switch by := missText(off, aim, places, t.mark(vi), unit); {
			case forest:
				miss = append(miss, label(p.written(vi, v, places, p.everyPlace(vi), unit)))
			case p.everyPoint || p.labels:
				// The number that misses, a day's highest and not its mean
				// within the limit, as its row has it: 6.5 (+4) of a day that
				// reached 12 (t547).
				miss = append(miss, label(p.written(vi, off, places, off == v && p.everyPlace(vi), unit)+" ("+by+")"))
			}
			ends = append(ends, end{len(data), v, aim, p.everyPoint || p.labels || p.selfLabelled()})
			data = append(data, miss)
			continue
		}
		ends = append(ends, end{len(data), v, aim, p.everyPoint || p.selfLabelled()})
		data = append(data, plain(v))
	}
	for _, e := range ends {
		if e.labelled {
			labelled = append(labelled, labelledEnd{e.at, e.v, e.line})
		}
	}
	return data, missed, low, high, labelled
}

// heldPlaces is the decimal places held writes a number against its
// target to: as many as the numbers have, and the target where it is one
// number, or a range's two: 1 against 2.5 to 8 missed by 2 (t547).
func (p csvPlot) heldPlaces() int {
	places := slices.Max(p.t.places(p.ys))
	if !p.target.column {
		places = max(places, placesOf(p.target.level), placesOf(p.target.low))
	}
	return places
}

// selfWritten is data, as held draws it, with each bar's number written
// on it as held writes a miss's, in the axis's unit and to the same
// places, where the bars write their numbers with no --labels asked
// (selfLabelled). labelled wrote each bar's text into the data, and held
// put plain numbers in its place, so the series' label printed them as
// the JSON has them: 94.567 beside a miss's 61% (-19 pts), and 77 with
// no % without --labels (t417).
func (p csvPlot) selfWritten(data []any) []any {
	if !p.selfLabelled() {
		return data
	}
	vi, places := p.ys[0], p.heldPlaces()
	unit, _ := p.t.axisUnit(p.ys...)
	out := slices.Clone(data)
	for at, d := range out {
		item, ok := d.(obj)
		if !ok {
			item = obj{{"value", d}}
		}
		v, ok := keyOf(item, "value").(float64)
		if !ok || index(item, "label") >= 0 {
			continue
		}
		out[at] = append(slices.Clone(item), kv{"label", obj{{"formatter", p.written(vi, v, places, p.everyPlace(vi), unit)}}})
	}
	return out
}

// aimOf is row's target: the one number, or its cell of the targets'
// column; false where that cell is empty.
func (p csvPlot) aimOf(row []string) (float64, bool) {
	if !p.target.column {
		return p.target.level, true
	}
	aim, none, _ := p.t.cell(p.ys[1], row[p.ys[1]])
	return aim, !none
}

// heldRows is how many rows hold a number and a target to hold it to: a
// row with neither is over nothing, and was counted among those that
// were not (t568).
func (p csvPlot) heldRows() int {
	n, vi := 0, p.heldY()
	for _, row := range p.t.rows {
		if _, gap, _ := p.t.cell(vi, row[vi]); gap {
			continue
		}
		if _, has := p.aimOf(row); has {
			n++
		}
	}
	return n
}

// missedRows are the rows whose number misses its target, as held
// draws them in red.
func (p csvPlot) missedRows() []int {
	var rows []int
	vi := p.heldY()
	for r, row := range p.t.rows {
		v, gap, _ := p.t.cell(vi, row[vi])
		if gap {
			continue
		}
		if aim, has := p.aimOf(row); has {
			if missing, _, _ := p.misses(row, v, aim); missing {
				rows = append(rows, r)
			}
		}
	}
	return rows
}

// shortOf is the places of the bars of labelled that stop just short of
// their target's line (shortOfLine), under top, the largest drawn.
func shortOf(labelled []labelledEnd, top float64) []int {
	var short []int
	for _, e := range labelled {
		if shortOfLine(e.v, e.line, top) {
			short = append(short, e.at)
		}
	}
	return short
}

// underLines is data with the label of each point of labelled under its
// line written below the point, where above it the label would reach
// the line and below it there is more room (t339): on a slide, the
// -0.01 pts of 99.94 under a target of 99.95 was drawn under the line,
// and the server warned, where -0.04 pts far below it was not. The axis
// is scaled about the points and their targets, low to high (asPoints),
// its ends rounded out as the server rounds them (axisEnds), on the
// height of grid's plot at the size csv lays the chart out for.
func (p csvPlot) underLines(data []any, labelled []labelledEnd, low, high float64, grid obj) []any {
	step := niceInterval((high - low) / 5)
	from, to := math.Floor(low/step)*step, math.Ceil(high/step)*step
	if to <= from || len(labelled) == 0 {
		return data
	}
	height, scale := float64(p.canvasHeight()), p.textScale()
	length := height - edgePixels(keyOf(grid, "top"), height) - edgePixels(keyOf(grid, "bottom"), height) - 20*scale
	pixels := func(v float64) float64 { return (v - from) / (to - from) * length }
	// The point's half, the label's distance and its line of text.
	need := 14*scale/2 + 5 + 1.2*12*scale
	out := slices.Clone(data)
	for _, e := range labelled {
		above, below := pixels(e.line)-pixels(e.v), pixels(e.v)
		item, ok := out[e.at].(obj)
		if !ok || e.v >= e.line || above >= need || below <= above {
			continue
		}
		label, _ := keyOf(item, "label").(obj)
		out[e.at] = setKey(slices.Clone(item), "label", setKey(slices.Clone(label), "position", "bottom"))
	}
	return out
}

// shortOfLine is whether a bar of v stops short of a line at line by so
// little, a tenth of the axis's top or less, that a label past its end
// is drawn under the line: the dashed line ran through a miss's -2.9
// pts, 77.1 under 80, and the server warned of it, so csv then render
// --strict failed (t228). A bar that short of a tenth itself has no room
// inside for one, and keeps it past its end.
func shortOfLine(v, line, top float64) bool {
	tenth := top / 10
	return v > 0 && v < line && line-v <= tenth && v >= tenth
}

// inside is data with the label of each bar at short written inside its
// end, under the line it stops short of: insideTop on standing bars,
// across where it fits the bar's width and else up it, as a bar of a
// year's months is narrower than -2.9 pts, and white text past its edge
// is lost on a white page; insideRight on bars lying along x. A label
// that fits neither way stays past the end. top is the largest number
// drawn: the axis ends a little past it.
func (p csvPlot) inside(data []any, short []int, top float64) []any {
	size := 12 * p.textScale()
	plotW, plotH := float64(p.plotWidth(16, 24)-40), float64(p.canvasHeight()-120)
	barW := min(40, 0.8*plotW/float64(max(len(data), 1)))
	for _, at := range short {
		item, ok := data[at].(obj)
		if ok {
			item = slices.Clone(item)
		} else {
			item = obj{{"value", data[at]}}
		}
		if index(item, "label") < 0 {
			// Its label is the series' (selfLabelled), placed here.
			item = append(item, kv{"label", obj{}})
		}
		v, _ := keyOf(item, "value").(float64)
		for i, e := range item {
			if e.k != "label" {
				continue
			}
			label := slices.Clone(e.v.(obj))
			text, ok := keyOf(label, "formatter").(string)
			if !ok {
				text = formatNumber(v)
			}
			// Up the bar, a miss's two lines (twoLines) are one again:
			// its length is the bar's, and two lines its width.
			one := strings.ReplaceAll(text, "\n", " ")
			w, length := textWidth(text, size)+8, v/(top*1.2)
			switch {
			case p.kind == "bar-horizontal" && w <= length*plotW:
				label = setKey(label, "position", "insideRight")
			case p.kind == "bar-horizontal":
			case w <= barW:
				label = setKey(label, "position", "insideTop")
			case textWidth(one, size)+8 <= length*plotH:
				if one != text {
					label = setKey(label, "formatter", one)
				}
				label = append(setKey(label, "position", "insideTop"), kv{"rotate", 90}, kv{"align", "right"}, kv{"verticalAlign", "middle"})
			}
			item[i].v = label
		}
		data[at] = item
	}
	return data
}

// twoLines is data with each miss's label, its number and how far it
// misses by, written in two lines, the number over how far, where in one
// it is wider than a standing bar's band (t384): a month's 10.760,04 €
// (+760,04 €) ran past the plot's right edge, and two side by side ran
// into each other. A bar lying along x has its label's width along the
// numbers, and keeps one line.
func (p csvPlot) twoLines(data []any) []any {
	if p.kind == "bar-horizontal" {
		return data
	}
	band := float64(p.plotWidth(16, 24)-40) / float64(max(len(data), 1))
	size := 12 * p.textScale()
	out := slices.Clone(data)
	for at, d := range out {
		item, ok := d.(obj)
		label, _ := keyOf(item, "label").(obj)
		text, _ := keyOf(label, "formatter").(string)
		cut := strings.LastIndex(text, " (")
		if !ok || keyOf(item, "itemStyle") == nil || cut < 0 || textWidth(text, size) <= band {
			continue
		}
		out[at] = setKey(slices.Clone(item), "label", setKey(slices.Clone(label), "formatter", text[:cut]+"\n"+text[cut+1:]))
	}
	return out
}

// labelsApart is data, points on a scale about low to high (asPoints),
// with the label of each point near the plot's left or right edge written
// from it inward, and a note where two labels still run into each other
// at the size csv lays the chart out for, which the server then writes
// one of (labelLayout.hideOverlap), with the width that gives each room,
// or "". A miss's label, its number and how far it misses by, is wider
// than how far alone (t384): at 400 wide, eight misses of fourteen days
// ran together, and the first ran into the axis's numbers.
func (p csvPlot) labelsApart(data []any, low, high float64, grid obj) ([]any, string) {
	boxes := p.labelBoxes(data, low, high, grid)
	if len(boxes) == 0 {
		return data, ""
	}
	margin := float64(p.canvasWidth() - p.plotWidth(16, 24) + 40)
	meet := func(w float64) bool {
		middles, _ := labelPlaces(boxes, len(data), w-margin)
		return labelsMeet(boxes, middles, p.textScale())
	}
	width := float64(p.canvasWidth())
	_, aligned := labelPlaces(boxes, len(data), width-margin)
	out := slices.Clone(data)
	for at, side := range aligned {
		item := slices.Clone(out[at].(obj))
		out[at] = setKey(item, "label", append(slices.Clone(keyOf(item, "label").(obj)), kv{"align", side}))
	}
	if !meet(width) {
		return out, ""
	}
	room := ""
	for more := 50.0; more <= 2000; more += 50 {
		if !meet(width + more) {
			room = fmt.Sprintf(": -w %d gives each room", int(width+more)/50*50)
			break
		}
	}
	return out, fmt.Sprintf("--labels' numbers run into each other at %d wide, and the server writes one of each two that would (labelLayout.hideOverlap)%s", int(width), room)
}

// labelBox is a point's label: the point's place in its data, the
// label's middle up the plot from its bottom, and its width, in pixels.
type labelBox struct {
	at          int
	level, wide float64
}

// labelBoxes is the labels of data, points on a scale about low to high,
// on the height of grid's plot at the size csv lays the chart out for:
// over each point, or under it where underLines put it.
func (p csvPlot) labelBoxes(data []any, low, high float64, grid obj) []labelBox {
	step := niceInterval((high - low) / 5)
	from, to := math.Floor(low/step)*step, math.Ceil(high/step)*step
	if to <= from {
		return nil
	}
	scale := p.textScale()
	height := float64(p.canvasHeight())
	length := height - edgePixels(keyOf(grid, "top"), height) - edgePixels(keyOf(grid, "bottom"), height) - 20*scale
	// The point's half, the label's distance and half its line of text.
	off := 14*scale/2 + 5 + 6*scale
	var boxes []labelBox
	for at, d := range data {
		item, _ := d.(obj)
		label, _ := keyOf(item, "label").(obj)
		text, ok := keyOf(label, "formatter").(string)
		v, _ := keyOf(item, "value").(float64)
		if !ok || keyOf(label, "show") != true {
			continue
		}
		level := (v-from)/(to-from)*length + off
		if keyOf(label, "position") == "bottom" {
			level -= 2 * off
		}
		boxes = append(boxes, labelBox{at, level, textWidth(text, 12*scale)})
	}
	return boxes
}

// labelPlaces is the middle along x of each of boxes, labels of n points
// in bands across a plot so wide, and those that would run past its left
// edge, into the axis's numbers, or its right, written from their point
// inward: left or right, by the place of the point in its data.
func labelPlaces(boxes []labelBox, n int, plot float64) (middles []float64, aligned map[int]string) {
	band := plot / float64(n)
	aligned = map[int]string{}
	for _, b := range boxes {
		x := (float64(b.at) + 0.5) * band
		switch {
		case x-b.wide/2 < 0:
			x, aligned[b.at] = x+b.wide/2, "left"
		case x+b.wide/2 > plot+24:
			x, aligned[b.at] = x-b.wide/2, "right"
		}
		middles = append(middles, x)
	}
	return middles, aligned
}

// labelsMeet is whether two of boxes, at middles along x, run into each
// other: nearer along x than half their widths and a little, and up the
// plot than a line of text.
func labelsMeet(boxes []labelBox, middles []float64, scale float64) bool {
	for i := range boxes {
		for j := i + 1; j < len(boxes); j++ {
			if math.Abs(middles[i]-middles[j]) < (boxes[i].wide+boxes[j].wide)/2+4 && math.Abs(boxes[i].level-boxes[j].level) < textRoom*scale {
				return true
			}
		}
	}
	return false
}

// selfLabelled is whether each bar writes its number past its end with
// no --labels asked: one column's bars lying along x do (style), and one
// just short of a limit had it under the line (t229).
func (p csvPlot) selfLabelled() bool {
	return p.kind == "bar-horizontal" && len(p.ys) == 1
}

// asPoints is a series of bars as points, and o's value axis on a
// scale about its numbers and not from 0.
func asPoints(o, values obj, valueAxis string) obj {
	values = append(values.without("barMaxWidth").without("itemStyle").without("label"), kv{"symbolSize", 14})
	for i, e := range values {
		if e.k == "type" {
			values[i].v = "scatter"
		}
	}
	for i, e := range o {
		if e.k == valueAxis {
			o[i].v = append(slices.Clone(e.v.(obj)), kv{"scale", true})
		}
	}
	return values
}

// missNote says which of the rows miss the target, up to six by name:
// with --low-high, which have a row of their period past it, their
// lowest or highest (misses).
func (p csvPlot) missNote(missed []string) string {
	t := p.t
	how, what := p.target.missWords(t.header[p.ys[len(p.ys)-1]])
	n, of := len(missed), p.heldRows()
	one, many := "is", "are"
	if p.byExtremes() {
		one, many = "has a row", "have a row"
	}
	if n == 0 {
		return fmt.Sprintf("none of the %d %s %s %s", of, one, how, what)
	}
	more := ""
	if n > 6 {
		more = fmt.Sprintf(" and %d more", n-6)
	}
	return fmt.Sprintf("%d of %d %s %s %s, drawn in red: %s%s", n, of, plural(n, one, many), how, what, strings.Join(missed[:min(n, 6)], ", "), more)
}

// missWords is how a miss stands to the target, and what the target is
// called: under the target of 80, over plan, outside 2 to 8. column is
// the targets' column's name.
func (g target) missWords(column string) (how, what string) {
	how = map[bool]string{false: "under", true: "over"}[g.atMost]
	switch {
	case g.ranged:
		return "outside", g.written(g.low) + " to " + g.written(g.level)
	case g.column:
		return how, column
	}
	return how, "the " + g.word() + " of " + strconv.FormatFloat(g.level, 'f', -1, 64) + map[bool]string{true: "%"}[g.percent]
}

// word is what the target is called: a target, or a limit.
func (g target) word() string {
	if g.atMost {
		return "limit"
	}
	return "target"
}

// oneHeld refuses a target with more than one column of numbers drawn: a
// line's was asked nothing, and drew the first alone, while stderr named
// both (t469).
func (p csvPlot) oneHeld() *report.Report {
	n := len(p.ys)
	if p.target.column {
		n--
	}
	switch {
	case p.groups != nil:
		return csvUsage("%s holds one series in each panel, and -y names %d: give -y one of them, and --split for a panel each", p.target.flag(), len(p.groups.measures))
	case n == 1:
		return nil
	case p.target.column:
		return csvUsage("%s holds one column of numbers against its target, and %d are drawn: name the one with -y", p.target.flag(), n)
	}
	return csvUsage("%s holds one column of numbers against its target, and %d are drawn: name the one with -y, or give --split for a panel each, where %s %s=%s holds that one's alone",
		p.target.flag(), n, p.target.flag(), p.t.asWritten(p.ys[0]), p.target.levelText())
}

// targetOption is the chart of one column against its target: bars,
// with the target a dashed line (stepped, when it is a column) and the
// bars that miss it in red; or, when the numbers and the target lie
// close together far from 0, points on a scale about them, since bars
// from 0 would all look alike. A note names those that miss.
func (p csvPlot) targetOption() (obj, []string, *report.Report) {
	g := *p.target
	g.reference = p.t.interval != nil
	data, missed, low, high, labelled := p.held()
	notes := []string{p.missNote(missed)}

	o := p.axisOption()
	valueAxis := "yAxis"
	if p.kind == "bar-horizontal" {
		valueAxis = "xAxis"
	}
	series := o[len(o)-1].v.([]any)
	values := slices.Clone(series[0].(obj))
	values[len(values)-1].v = compact(data)
	// Close together and far from 0: a tenth of the largest, or less,
	// between the least and the largest. Or with --low and --high, each
	// an interval, read by whether it crosses the line (a forest plot).
	points := low > 0 && high-low <= high/10 || p.t.interval != nil
	switch {
	case p.t.interval != nil:
		values = setKey(asPoints(o, values, valueAxis), "data", compact(p.forestPoints(data, low, high)))
		notes = append(notes, p.intervalNote(true))
	case points:
		grid, _ := keyOf(o, "grid").(obj)
		apart, crowd := p.labelsApart(p.underLines(data, labelled, low, high, grid), low, high, grid)
		values = setKey(asPoints(o, values, valueAxis), "data", compact(apart))
		notes = append(notes, fmt.Sprintf("the numbers lie close together, %s to %s, so they are drawn as points on a scale about them: bars from 0 would all look alike",
			strconv.FormatFloat(low, 'f', -1, 64), strconv.FormatFloat(high, 'f', -1, 64)))
		if crowd != "" {
			values = setKey(values, "labelLayout", obj{{"hideOverlap", true}})
			notes = append(notes, crowd)
		}
	default:
		values[len(values)-1].v = compact(p.inside(p.twoLines(p.selfWritten(data)), shortOf(labelled, high), high))
	}
	// The target's line crosses the bars, and a grey one is lost on
	// them: it is dashed over targetUnder, which shows on a bar of any
	// colour, and grey enough to be read on a white page and a dark. The
	// one under it is no wider than the line: wider, it was a band
	// across the page, with the line lost inside it.
	out := []any{values}
	if g.column {
		var targets []any
		o, targets = p.bandedTargets(o, series[1].(obj))
		out = append(out, targets...)
	} else {
		out[0] = append(values, g.marks(valueAxis, p.kind == "bar-horizontal", p.roomUnder(o, valueAxis, true))...)
		o = p.reaching(o, valueAxis, true)
	}
	if label := p.missLabel(len(missed)); label != "" {
		// At opacity 1: a scatter's are drawn at 0.8, and its swatch was
		// paler than the red bars it names (t276).
		out = append(out, legendOnly(label, firstPoint(dataList(keyOf(values, "data")))))
		icon := map[bool]string{false: "rect", true: "circle"}[points]
		o = setKey(o, "legend", setKey(keyOf(o, "legend").(obj), "data", p.legendData(label, icon)))
	}
	o[len(o)-1].v = out
	return p.withLowHigh(o), notes, nil
}

// legendOnly is a series that draws nothing, named label, which gives
// the legend red's entry (t185), at opacity 1: a scatter's are drawn at
// 0.8, and its swatch was paler than the red bars it names (t276). One
// point of no size at at, a point the chart draws already, so that it
// moves no axis: the engine warns W1128 of a series of no data since
// eaba109, and every chart with a miss exited 4 (t461), until it passes
// one over. No data where at is nil.
func legendOnly(label string, at any) obj {
	data := []any{}
	if at != nil {
		data = []any{obj{{"value", at}, {"symbolSize", 0}}}
	}
	return obj{{"name", label}, {"type", "scatter"}, {"data", data}, {"itemStyle", obj{{"color", missedColour}, {"opacity", 1}}}}
}

// firstPoint is the value of data's first item that has a number, an
// object's own; nil for none.
func firstPoint(data []any) any {
	for _, item := range data {
		if o, ok := item.(obj); ok {
			item = keyOf(o, "value")
		}
		if item != nil && !isGap(item) {
			return item
		}
	}
	return nil
}

// missLabel is the legend's name for the red of a bar that misses (t185):
// nothing said what red meant, short of a subtitle written by hand. It is
// in the file's own words, the column's and the target's, and signs, so
// it reads in any language: spend > plan, uptime < 99.9, spend < 2, > 8.
// "" where none misses, and red is drawn nowhere.
func (p csvPlot) missLabel(misses int) string {
	if misses == 0 {
		return ""
	}
	t, g := p.t, *p.target
	name := t.header[p.ys[0]]
	switch {
	case g.ranged:
		return fmt.Sprintf("%s < %s, > %s", name, formatNumber(g.low), formatNumber(g.level))
	case g.column && g.atMost:
		return name + " > " + t.header[p.ys[1]]
	case g.column:
		return name + " < " + t.header[p.ys[1]]
	case g.atMost:
		return name + " > " + formatNumber(g.level)
	}
	return name + " < " + formatNumber(g.level)
}

// legendNames is names, and the misses' label where there is one: the
// legend is laid out for all it holds, beside the title or under it.
func (p csvPlot) legendNames(names []string) []string {
	if p.target == nil || lineKind(p.kind) {
		return names
	}
	_, missed, _, _, _ := p.held()
	if label := p.missLabel(len(missed)); label != "" {
		return append(slices.Clone(names), label)
	}
	return names
}

// legendData is the legend's names, the series' and the misses' red
// mark, drawn as icon, a bar's square or a point's circle: the bars'
// series, the targets' column, and label.
func (p csvPlot) legendData(label, icon string) []any {
	var data []any
	for _, i := range p.ys {
		data = append(data, p.t.header[i])
	}
	return append(data, obj{{"name", label}, {"icon", icon}})
}

// bandedTargets is o with a column of targets drawn as a stepped line
// across each bar's whole band (t185): on the bars' axis of names the
// line ran from the middle of the first bar to the middle of the last,
// and half of each end month had no plan. The line is on a second axis
// of numbers, hidden, from -0.5 to n-0.5 over the same plot, each
// target from its band's start to its end; and the value axis's line
// and ticks are left off, which the server draws at that axis's 0,
// through the first bar, where the other axis is one of numbers.
func (p csvPlot) bandedTargets(o obj, aims obj) (obj, []any) {
	sideways := p.kind == "bar-horizontal"
	names, values := "xAxis", "yAxis"
	if sideways {
		names, values = "yAxis", "xAxis"
	}
	data, _ := keyOf(aims, "data").(compact)
	var pairs []any
	for r, v := range data {
		if v == nil {
			pairs = append(pairs, nil)
			continue
		}
		from, to := float64(r)-0.5, float64(r)+0.5
		if sideways {
			pairs = append(pairs, compact{v, from}, compact{v, to})
		} else {
			pairs = append(pairs, compact{from, v}, compact{to, v})
		}
	}
	hidden := obj{{"type", "value"}, {"min", -0.5}, {"max", float64(len(data)) - 0.5}, {"show", false}}
	if sideways {
		hidden = append(hidden, kv{"inverse", true})
	}
	o = setKey(o, names, []any{keyOf(o, names), hidden})
	o = setKey(o, values, eachAxis(keyOf(o, values), func(axis obj) obj {
		return append(axis, kv{"axisLine", obj{{"show", false}}}, kv{"axisTick", obj{{"show", false}}})
	}))
	targets := steppedTargets(p.t.header[p.ys[1]], setKey(aims, "data", compact(pairs)))
	index := names[:1] + "AxisIndex"
	for n, s := range targets {
		targets[n] = append(s.(obj).without("step"), kv{index, 1})
	}
	return o, targets
}

// rangeBand is the band of a range the numbers are to stay within: the
// target's grey, faint, so the bars and the line over it keep their
// colours.
const rangeBand = "rgba(107,114,128,0.12)"

// marks is the keys that draw a target of one number on its series: a
// dashed line at it, over targetUnder, written "limit 8"; for a range a
// line at each end and a band between. Its label is along the line's
// end, over it; where the line stands upright (sideways), past its top,
// at its start, so it reads across and not sideways (t228); its end is
// at the axis's labels.
//
// lowUnder has a range's low end label under its line, outside the
// range as the high end's is, where the numbers held within it are
// not: over the line, "limit 100" was drawn on a line of 120 to 376 at
// 400 by 300 and on a slide, and the server warned of it (t268). It is
// csvPlot.roomUnder, there being room on the axis for it.
func (g target) marks(valueAxis string, sideways, lowUnder bool) obj {
	line := obj{{"type", "dashed"}, {"width", targetWidth}, {"color", targetColour}}
	under := obj{{"type", "solid"}, {"width", targetWidth}, {"color", targetUnder}}
	label := func(level float64) obj {
		position := "insideEndTop"
		switch {
		case sideways:
			position = "start"
		case lowUnder && g.ranged && level == g.low:
			position = "insideEndBottom"
		}
		text := g.lineText(level)
		if text == "" {
			return obj{{"show", false}}
		}
		return obj{{"formatter", text}, {"position", position}}
	}
	if !g.ranged {
		return obj{{"markLine", obj{{"silent", true}, {"symbol", "none"}, {"lineStyle", line}, {"label", label(g.level)},
			{"data", []any{
				obj{{valueAxis, g.level}, {"lineStyle", under}, {"label", obj{{"show", false}}}},
				obj{{valueAxis, g.level}}}}}}}
	}
	var data []any
	for _, level := range []float64{g.low, g.level} {
		data = append(data,
			obj{{valueAxis, level}, {"lineStyle", under}, {"label", obj{{"show", false}}}},
			obj{{valueAxis, level}, {"label", label(level)}})
	}
	return obj{
		{"markLine", obj{{"silent", true}, {"symbol", "none"}, {"lineStyle", line}, {"data", data}}},
		{"markArea", obj{{"silent", true}, {"itemStyle", obj{{"color", rangeBand}}},
			{"data", []any{[]any{obj{{valueAxis, g.low}}, obj{{valueAxis, g.level}}}}}}},
	}
}

// reaching is o with its value axis reaching the target's number where
// the numbers drawn do not: the server's axis is the series', and a
// limit of 8 over a cold room's 3 to 6.1 C, or a target of 100 over
// bars of 50 to 61, was past its end and not drawn at all (t229). The
// axis ends half a step past it, a step of the server's for the span,
// room for its label; the bottom likewise, below a range's low end,
// where the axis is about the numbers or goes under 0. fromZero is
// whether the axis starts at 0, as bars' does.
func (p csvPlot) reaching(o obj, valueAxis string, fromZero bool) obj {
	g := *p.target
	if p.logs("y") && !g.column {
		return p.logReaching(o, valueAxis)
	}
	s, ok := p.targetAxis(o, valueAxis, fromZero)
	if !ok || g.level <= s.most && s.low >= s.least {
		return o
	}
	axis := keyOf(o, valueAxis).(obj)
	if g.level > s.most {
		axis = setKey(axis, "max", tidy(math.Ceil((g.level+s.step/2)/s.step)*s.step))
	}
	if s.lowered() {
		axis = setKey(axis, "min", tidy(math.Floor((s.low-s.step/2)/s.step)*s.step))
	}
	return setKey(o, valueAxis, axis)
}

// logReaching is reaching on a log axis, whose ends are the powers of 10
// about the numbers: the ones about the target too, where it is past them.
func (p csvPlot) logReaching(o obj, valueAxis string) obj {
	g := *p.target
	low, high := p.t.logScale(p.ys[:1])
	least := map[bool]float64{true: g.low, false: g.level}[g.ranged]
	axis := keyOf(o, valueAxis).(obj)
	if g.level > high {
		axis = setKey(axis, "max", math.Pow(10, math.Ceil(math.Log10(g.level))))
	}
	if least < low {
		axis = setKey(axis, "min", math.Pow(10, math.Floor(math.Log10(least))))
	}
	return setKey(o, valueAxis, axis)
}

// roomUnder is whether a range's low end has room under its line for its
// label (t268): half a step of the axis's, as reaching leaves past an
// end. A low end at the axis's bottom, or near it, keeps its label over
// the line: under it, "limit 0" was drawn on the axis's labels.
func (p csvPlot) roomUnder(o obj, valueAxis string, fromZero bool) bool {
	s, ok := p.targetAxis(o, valueAxis, fromZero)
	return ok && p.target.ranged && (s.lowered() || s.low-s.bottom >= s.step/2)
}

// targetAxis is what reaching and roomUnder reckon of the value axis a target
// is drawn on, and false where they reckon nothing: a target from a
// column, or a log axis.
type targetAxis struct {
	// least and most are the numbers', low the target's low end (its
	// number, but for a range).
	least, most, low float64
	// bottom is where the server's axis starts, or under it: 0 where it
	// starts from zero, else the least number; step is a step of the
	// server's for the span.
	bottom, step float64
	scaled       bool
}

// lowered is whether reaching takes the axis half a step under the low
// end, which the numbers do not reach: where the axis is about the
// numbers, or goes under 0.
func (s targetAxis) lowered() bool { return s.low < s.least && (s.scaled || s.low < 0) }

// targetAxis reckons it.
func (p csvPlot) targetAxis(o obj, valueAxis string, fromZero bool) (targetAxis, bool) {
	g := *p.target
	if g.column || p.logs("y") {
		return targetAxis{}, false
	}
	s := targetAxis{least: math.Inf(1), most: math.Inf(-1), low: g.level}
	for _, row := range p.t.rows {
		if v, gap, ok := p.t.cell(p.ys[0], row[p.ys[0]]); ok && !gap {
			s.least, s.most = p.reach(row, v, s.least, s.most)
		}
	}
	if math.IsInf(s.least, 0) {
		return targetAxis{}, false
	}
	if g.ranged {
		s.low = g.low
	}
	s.scaled = keyOf(keyOf(o, valueAxis).(obj), "scale") == true
	s.bottom = s.least
	if fromZero || !s.scaled {
		s.bottom = min(0, s.least)
	}
	lo, hi := min(s.bottom, s.low), max(s.most, g.level)
	s.step = niceInterval((hi - lo) / 5)
	return s, true
}

// tidy is v without the last digits a sum of steps leaves (1.4000000000000001).
func tidy(v float64) float64 {
	t, _ := strconv.ParseFloat(strconv.FormatFloat(v, 'g', 12, 64), 64)
	return t
}
