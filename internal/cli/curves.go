package cli

import (
	"cmp"
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/kmoneil/chartshot-cli/internal/exitcode"
	"github.com/kmoneil/chartshot-cli/internal/report"
)

// --type roc and --type pr (t372): a file of rows each with a label and
// a score from each model, drawn as each model's ROC curve, or its
// precision against recall, with its AUC or average precision by its
// name. The curves were worked out by a script and the points typed into
// a line chart's JSON.

// The two kinds of curve --type draws.
const (
	rocKind = "roc"
	prKind  = "pr"
)

// curveKind is whether kind is a curve of scores against labels.
func curveKind(kind string) bool { return kind == rocKind || kind == prKind }

// curvesMistake is what is wrong with the rest for --type roc or pr, or
// with --positive for another type, or "".
func (a csvAsk) curvesMistake() string {
	if !curveKind(a.kind) {
		if a.positive != "" {
			return "--positive names the label a score should find, for --type roc and --type pr"
		}
		return ""
	}
	if a.count || a.sum || a.mean {
		return "--count, --sum and --mean put rows into one, and a curve of scores reads each row's own"
	}
	for _, f := range []struct {
		given bool
		flag  string
	}{
		{a.by != "", "--by"}, {a.split, "--split"}, {a.every != "", "--every"}, {a.name != "", "--name"}, {a.to != "", "--to"},
		{a.ranges != "" || a.share, "--ranges and --share"}, {a.labels, "--labels"}, {len(a.highlight) > 0, "--highlight"},
		{a.target != "" || a.limit != "", "--target and --limit"}, {a.ratio != "", "--ratio"}, {a.sort != "" || a.order != nil, "--sort and --order"},
		{a.rolling > 0, "--rolling"}, {a.low != "" || a.high != "" || a.lowHigh || a.spread != "" || a.points, "--low, --high, --low-high, --spread and --points"},
		{a.log != "", "--log"}, {a.fromZero, "--from-zero"}, {a.top > 0, "--top"}, {a.everyPoint, "--labels all"},
		{a.sameScale || a.across > 0, "--same-scale and --across"}, {a.totals, "--totals"}, {a.n, "-n"}, {a.window.given(), "--since and --until"},
		{len(a.marks) > 0 || a.markFrom != "", "--mark and --mark-from"}, {a.sides != nil, "--colors"},
	} {
		if f.given {
			return f.flag + " " + map[bool]string{true: "are", false: "is"}[strings.Contains(f.flag, " and ")] +
				" not a curve's: it draws each score column's " + map[bool]string{true: "true positive rate against its false", false: "precision against its recall"}[a.kind == rocKind] +
				map[bool]string{true: " positive rate", false: ""}[a.kind == rocKind] + ", a point a score"
		}
	}
	return ""
}

// labelColumns is the names of t's columns that may be its labels, where
// -x is not given: those whose cells are 0 and 1, or true and false; with
// positive, those holding it. Of these, the ones of the fewest labels,
// but one alone, which tells no two rows apart: a 1 is among the ids
// beside a label of 0 and 1, whose curve of scores against ids was drawn
// (t552). Two or more are as good as each other, and nobody's to choose.
func (t *csvTable) labelColumns(positive string) []string {
	var names []string
	fewest := math.MaxInt
	for i := range t.header {
		seen := map[string]bool{}
		for _, row := range t.rows {
			if i < len(row) && strings.TrimSpace(row[i]) != "" {
				seen[strings.ToLower(strings.TrimSpace(row[i]))] = true
			}
		}
		_, known := plainPositive(seen)
		if positive != "" {
			known = seen[strings.ToLower(strings.TrimSpace(positive))]
		}
		if !known {
			continue
		}
		labels := len(seen)
		if labels == 1 {
			labels = math.MaxInt
		}
		if labels < fewest {
			names, fewest = nil, labels
		}
		if labels == fewest {
			names = append(names, t.header[i])
		}
	}
	return names
}

// scoresOf is the columns of numbers of ys that are scores: less those
// that count the rows, each a whole number once from the least to the
// most, an id's 1 to 100, whose curve said nothing of a model (t552); and
// a note of them. ys as they are where nothing else is left.
func (t *csvTable) scoresOf(ys []int) ([]int, string) {
	var scores []int
	var ids []string
	for _, i := range ys {
		if t.countsRows(i) {
			ids = append(ids, t.header[i])
		} else {
			scores = append(scores, i)
		}
	}
	if len(ids) == 0 || len(scores) == 0 {
		return ys, ""
	}
	return scores, fmt.Sprintf("%s %s the rows, and %s no score: -y %s draws %s", listed(ids), plural(len(ids), "numbers", "number"), plural(len(ids), "is", "are"), ids[0], plural(len(ids), "it", "one"))
}

// countsRows is whether column i is the rows' numbers, in any order.
func (t *csvTable) countsRows(i int) bool {
	if len(t.rows) < 3 {
		return false
	}
	met := make(map[float64]bool, len(t.rows))
	low, high := math.Inf(1), math.Inf(-1)
	for _, row := range t.rows {
		v, gap, ok := t.cell(i, row[i])
		if !ok || gap || v != math.Trunc(v) || met[v] {
			return false
		}
		met[v] = true
		low, high = min(low, v), max(high, v)
	}
	return high-low == float64(len(t.rows)-1)
}

// plainPositive is the label that is positive where the labels seen are
// 0 and 1, or true and false, as numbers or words; ok is false for any
// other labels.
func plainPositive(seen map[string]bool) (string, bool) {
	if len(seen) == 0 {
		return "", false
	}
	numbers, words := true, true
	for s := range seen {
		v, err := strconv.ParseFloat(s, 64)
		numbers = numbers && err == nil && (v == 0 || v == 1)
		words = words && (s == "true" || s == "false")
	}
	switch {
	case numbers:
		return "1", true
	case words:
		return "true", true
	}
	return "", false
}

// positiveOf is how a row's label is read, a positive or a negative, and
// the label that is positive as the file writes it: --positive's, or 1
// or true where the labels are those. The labels are refused where they
// are some other two or more with no --positive, or all one.
func (t *csvTable) positiveOf(xi int, positive string) (func(string) bool, string, *report.Report) {
	seen, order := map[string]bool{}, []string{}
	for _, row := range t.rows {
		s := strings.TrimSpace(row[xi])
		if s == "" {
			continue
		}
		if !seen[strings.ToLower(s)] {
			order = append(order, s)
		}
		seen[strings.ToLower(s)] = true
	}
	is := func(want string) func(string) bool {
		return func(s string) bool { return strings.EqualFold(strings.TrimSpace(s), want) }
	}
	if len(seen) == 0 {
		return nil, "", invalidCSV(fmt.Sprintf("%s has no labels in %s", t.shown, t.header[xi]), "-x names the column of labels, each row's truth")
	}
	if positive != "" {
		at := slices.IndexFunc(order, func(s string) bool { return strings.EqualFold(s, strings.TrimSpace(positive)) })
		switch {
		case at < 0:
			return nil, "", csvUsage("--positive %s is none of %s's labels: %s", positive, t.header[xi], listed(firstFew(order, 6)))
		case len(order) == 1:
			return nil, "", invalidCSV(fmt.Sprintf("every row's %s is %s", t.header[xi], order[0]), "a curve needs rows of both labels, the positive and the rest")
		}
		return is(order[at]), order[at], nil
	}
	plain, ok := plainPositive(seen)
	switch {
	case !ok && len(order) == 2:
		return nil, "", csvUsage("%s holds %s and %s, not 0 and 1 or true and false: --positive %s, or --positive %s, names the one a score should find", t.header[xi], order[0], order[1], order[1], order[0])
	case !ok:
		return nil, "", csvUsage("%s holds %d labels (%s): --positive NAME draws one against the rest", t.header[xi], len(order), listed(firstFew(order, 4)))
	case len(seen) == 1:
		return nil, "", invalidCSV(fmt.Sprintf("every row's %s is %s", t.header[xi], order[0]), "a curve needs rows of both labels, the positive and the rest")
	}
	if plain == "1" {
		return func(s string) bool {
			v, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
			return err == nil && v == 1
		}, "1", nil
	}
	return is("true"), "true", nil
}

// scored is one row's score and whether its label is the positive.
type scored struct {
	score float64
	pos   bool
}

// counted are the true and false positives with each score or more:
// a point of each step, from none.
type counted struct{ tp, fp int }

// thresholds are the counts at each score, highest first, those of one
// score one step (t372: tied scores are one step), from (0, 0); with the
// positives and the negatives, and how many scores rows of both labels
// share.
func thresholds(rows []scored) (steps []counted, p, n, mixed int) {
	rows = slices.Clone(rows)
	slices.SortStableFunc(rows, func(a, b scored) int { return cmp.Compare(b.score, a.score) })
	steps = []counted{{}}
	for i := 0; i < len(rows); {
		at, c, pos, neg := rows[i].score, steps[len(steps)-1], 0, 0
		for ; i < len(rows) && rows[i].score == at; i++ {
			if rows[i].pos {
				pos++
			} else {
				neg++
			}
		}
		if pos > 0 && neg > 0 {
			mixed++
		}
		steps = append(steps, counted{c.tp + pos, c.fp + neg})
	}
	last := steps[len(steps)-1]
	return steps, last.tp, last.fp, mixed
}

// rocOf is the ROC curve of steps, its corners alone, and the area under
// it, by trapezoids: a step of tied scores is a diagonal, half its
// rectangle, as the Mann-Whitney count takes a tie as half.
func rocOf(steps []counted, p, n int) ([][2]float64, float64) {
	area := 0.0
	for i := 1; i < len(steps); i++ {
		a, b := steps[i-1], steps[i]
		area += float64(b.fp-a.fp) * float64(a.tp+b.tp) / 2
	}
	var corners []counted
	for i, s := range steps {
		if i > 0 && i < len(steps)-1 && inLine(steps[i-1], s, steps[i+1]) {
			continue
		}
		corners = append(corners, s)
	}
	points := make([][2]float64, len(corners))
	for i, c := range corners {
		points[i] = [2]float64{float64(c.fp) / float64(n), float64(c.tp) / float64(p)}
	}
	return points, area / float64(p) / float64(n)
}

// inLine is whether b lies on the line from a to c: a run of positives
// alone, or of negatives alone, is one stroke.
func inLine(a, b, c counted) bool {
	return (b.fp-a.fp)*(c.tp-a.tp) == (b.tp-a.tp)*(c.fp-a.fp)
}

// prOf is the precision-recall curve of steps as a staircase: from recall
// 0 at precision 1, at each step that finds a positive the precision
// there over the recall it adds, which is what the average precision
// sums, Σ (Rₙ − Rₙ₋₁) Pₙ. A step of negatives alone adds no recall and
// none of the area: it is left out.
func prOf(steps []counted, p int) ([][2]float64, float64) {
	points := [][2]float64{{0, 1}}
	ap, recall := 0.0, 0.0
	for i := 1; i < len(steps); i++ {
		s := steps[i]
		if s.tp == steps[i-1].tp {
			continue
		}
		r, precision := float64(s.tp)/float64(p), float64(s.tp)/float64(s.tp+s.fp)
		ap += (r - recall) * precision
		points = append(points, [2]float64{recall, precision}, [2]float64{r, precision})
		recall = r
	}
	return straight(points), ap
}

// straight is points without those on the line on to the next one, in
// the same way: a staircase's runs of one level, or one recall, are each
// one stroke.
func straight(points [][2]float64) [][2]float64 {
	var out [][2]float64
	for _, q := range points {
		n := len(out)
		if n > 0 && out[n-1] == q {
			continue
		}
		if n >= 2 {
			a, b := out[n-2], out[n-1]
			cross := (b[0]-a[0])*(q[1]-a[1]) - (b[1]-a[1])*(q[0]-a[0])
			ahead := (b[0]-a[0])*(q[0]-b[0]) + (b[1]-a[1])*(q[1]-b[1])
			if cross == 0 && ahead >= 0 {
				out[n-1] = q
				continue
			}
		}
		out = append(out, q)
	}
	return out
}

// curveTolerance is how far from a curve a point it is drawn without may
// be, a share of the axis: half a pixel of 1,000. Curves of curvesWhole
// points in all or fewer are drawn through each, an option well under
// the 64 KB left for an edit.
const (
	curveTolerance = 0.0005
	curvesWhole    = 3000
)

// sumOf is the sum of of over models.
func sumOf(models []model, of func(model) int) int {
	n := 0
	for _, m := range models {
		n += of(m)
	}
	return n
}

// simplified is points with those within curveTolerance of the line
// through their neighbours left out, by Douglas and Peucker's way, the
// ends kept; a curve of 100,000 rows has as many points, past what an
// option holds.
func simplified(points [][2]float64) [][2]float64 {
	if len(points) < 3 {
		return points
	}
	keep := make([]bool, len(points))
	keep[0], keep[len(points)-1] = true, true
	spans := [][2]int{{0, len(points) - 1}}
	for len(spans) > 0 {
		s := spans[len(spans)-1]
		spans = spans[:len(spans)-1]
		a, b := points[s[0]], points[s[1]]
		far, at := 0.0, -1
		for i := s[0] + 1; i < s[1]; i++ {
			if d := offLine(points[i], a, b); d > far {
				far, at = d, i
			}
		}
		if at >= 0 && far > curveTolerance {
			keep[at] = true
			spans = append(spans, [2]int{s[0], at}, [2]int{at, s[1]})
		}
	}
	var out [][2]float64
	for i, k := range keep {
		if k {
			out = append(out, points[i])
		}
	}
	return out
}

// offLine is how far q is from the segment from a to b.
func offLine(q, a, b [2]float64) float64 {
	dx, dy := b[0]-a[0], b[1]-a[1]
	if dx == 0 && dy == 0 {
		return math.Hypot(q[0]-a[0], q[1]-a[1])
	}
	t := max(0, min(1, ((q[0]-a[0])*dx+(q[1]-a[1])*dy)/(dx*dx+dy*dy)))
	return math.Hypot(q[0]-a[0]-t*dx, q[1]-a[1]-t*dy)
}

// model is one score column's curve: its name, its points, the number
// by its name, and its rows: drawn, left out for no score, and the
// scores rows of both labels share.
type model struct {
	name               string
	points             [][2]float64
	score              float64
	rows, gaps, mixed  int
	positives, corners int
}

// curvePoints are a column's points rounded to 4 places, which no image
// tells apart, for a shorter option.
func curvePoints(points [][2]float64) []any {
	out := make([]any, len(points))
	for i, p := range points {
		out[i] = []any{math.Round(p[0]*1e4) / 1e4, math.Round(p[1]*1e4) / 1e4}
	}
	return out
}

// curves is the option that draws t's score columns' curves against the
// labels in column xi, as ask's --type says, roc or pr.
func (t *csvTable) curves(xi int, ask csvAsk, around string, readNotes []string) report.Report {
	if ask.x == "" {
		switch names := t.labelColumns(ask.positive); {
		case len(names) == 0:
			return *csvUsage("%s has no column of labels that are 0 and 1, or true and false: -x names the column of labels, and --positive the one a score should find", t.shown)
		case len(names) > 1:
			return *csvUsage("%s's %s may each be the labels, and a curve holds scores against one: -x names it, as -x %s", t.shown, listed(names), names[0])
		}
	}
	isPos, positive, bad := t.positiveOf(xi, ask.positive)
	if bad != nil {
		return *bad
	}
	ys, leftOut, bad := t.columns(xi, ask.y)
	if bad != nil {
		return *bad
	}
	if ask.y == "" {
		var ids string
		ys, ids = t.scoresOf(ys)
		readNotes = append(readNotes, nonEmpty([]string{ids})...)
	}
	labelled, positives := 0, 0
	for _, row := range t.rows {
		if strings.TrimSpace(row[xi]) != "" {
			labelled++
			if isPos(row[xi]) {
				positives++
			}
		}
	}
	models, bad := t.models(xi, ys, isPos, ask.kind)
	if bad != nil {
		return *bad
	}
	o, said := curveOption(t.header[xi], positive, models, float64(positives)/float64(labelled), ask)
	o, laid, bad := dressed(o, ask)
	if bad != nil {
		return *bad
	}
	notes := slices.Concat(laid, curveNotes(models, labelled, len(t.rows), ask.kind), ask.slideNotes(0))
	text := format(o)
	summary := fmt.Sprintf("%s of %s against %s, %s the positive: %d %s, %d positive; %s",
		map[bool]string{true: "ROC curves", false: "precision against recall"}[ask.kind == rocKind],
		listed(modelNames(models)), t.header[xi], positive, labelled, plural(labelled, "row", "rows"), positives, said)
	notes = slices.Concat([]string{summary}, nonEmpty([]string{around}), readNotes, notes, ask.sizeNote(text, "numbers", true, len(models)))
	notes, aside := csvAside(notes, 1)
	rep := report.Report{Option: json.RawMessage(text), Text: text, Aside: aside, Warnings: leftOut, Notes: notes}
	if len(leftOut) > 0 {
		rep.Exit = exitcode.Warnings
	}
	return ask.carry(rep, 0)
}

// models are the curves of the score columns ys against the labels in
// column xi, as kind draws them, each of the rows with a label and a
// score; drawn through fewer points where they are past curvesWhole in
// all.
func (t *csvTable) models(xi int, ys []int, isPos func(string) bool, kind string) ([]model, *report.Report) {
	var models []model
	for _, i := range ys {
		m := model{name: t.header[i]}
		var rows []scored
		for _, row := range t.rows {
			if strings.TrimSpace(row[xi]) == "" {
				continue
			}
			v, ok := t.value(i, row[i]).(float64)
			if !ok {
				m.gaps++
				continue
			}
			rows = append(rows, scored{v, isPos(row[xi])})
		}
		steps, p, n, mixed := thresholds(rows)
		if p == 0 || n == 0 {
			return nil, invalidCSV(fmt.Sprintf("%s's rows with a score are all of one label", m.name), "a curve needs rows of both labels, the positive and the rest")
		}
		m.rows, m.mixed, m.positives = len(rows), mixed, p
		if kind == rocKind {
			m.points, m.score = rocOf(steps, p, n)
		} else {
			m.points, m.score = prOf(steps, p)
		}
		m.corners = len(m.points)
		models = append(models, m)
	}
	if total := sumOf(models, func(m model) int { return len(m.points) }); total > curvesWhole {
		for i := range models {
			models[i].points = simplified(models[i].points)
		}
	}
	return models, nil
}

// modelNames are the models' names.
func modelNames(models []model) []string {
	out := make([]string, len(models))
	for i, m := range models {
		out[i] = m.name
	}
	return out
}

// curveOption is the option of models' curves, the label column's name
// and the positive label in its description, and the dashed line no
// use of a score draws: the diagonal (roc), or the base rate (pr); and
// what stderr says of the numbers by the names.
func curveOption(label, positive string, models []model, base float64, ask csvAsk) (obj, string) {
	roc := ask.kind == rocKind
	measure, xName, yName := "AP", "Recall", "Precision"
	if roc {
		measure, xName, yName = "AUC", "False positive rate", "True positive rate"
	}
	var series, legend []any
	var said []string
	for _, m := range models {
		name := fmt.Sprintf("%s (%s %s)", m.name, measure, strconv.FormatFloat(m.score, 'f', 3, 64))
		legend = append(legend, name)
		said = append(said, fmt.Sprintf("%s %s", m.name, strconv.FormatFloat(m.score, 'f', 3, 64)))
		series = append(series, obj{{"name", name}, {"type", "line"}, {"symbol", "none"}, {"lineStyle", obj{{"width", 2}}}, {"data", compact(curvePoints(m.points))}})
	}
	grey := "rgba(128, 128, 128, 0.7)"
	chance, line := "Chance", []any{[]any{0, 0}, []any{1, 1}}
	if !roc {
		b := math.Round(base*1000) / 1000
		chance, line = fmt.Sprintf("Base rate %s", strconv.FormatFloat(b, 'f', -1, 64)), []any{[]any{0, b}, []any{1, b}}
	}
	series = append(series, obj{{"name", chance}, {"type", "line"}, {"symbol", "none"},
		{"lineStyle", obj{{"width", 1.5}, {"type", "dashed"}, {"color", grey}}}, {"itemStyle", obj{{"color", grey}}}, {"data", line}})
	legend = append(legend, chance)
	top, legendTop := 52, 12
	o := obj{}
	if ask.title != "" {
		o = append(o, kv{"title", obj{{"text", ask.title}, {"left", 16}, {"top", 12}}})
		top, legendTop = 80, 44
	}
	axis := func(name string, gap int) obj {
		return obj{{"type", "value"}, {"min", 0}, {"max", 1}, {"name", name}, {"nameLocation", "middle"}, {"nameGap", gap}}
	}
	// The plot under each row of the legend: four names at 400 wide are
	// two rows, the second over the top of the plot.
	key := obj{{"top", legendTop}, {"left", "center"}, {"data", legend}}
	measured := key
	if ask.slide {
		measured = setKey(slices.Clone(key), "textStyle", obj{{"fontSize", slideLabel}})
	}
	lines := map[string]bool{}
	for _, n := range legend {
		lines[n.(string)] = true
	}
	wide, _ := ask.likertWide(0)
	if size, ok := legendSize(measured, lines, legendRoom(measured, float64(wide))); ok {
		top += max(0, int(math.Ceil(size.h-max(14, sizeIn(measured, 12, "textStyle", "fontSize")))))
	}
	o = append(o,
		kv{"color", anys(ask.colours())},
		kv{"legend", key},
		kv{"grid", obj{{"left", 60}, {"right", 24}, {"top", top}, {"bottom", 52}}},
		kv{"xAxis", axis(xName, 30)}, kv{"yAxis", axis(yName, 40)}, kv{"series", series})
	whole := map[bool]string{true: "AUC", false: "average precision"}[roc]
	o = withDescription(o, ledByTitle(ask.givenTitle(), fmt.Sprintf("%s of %s, scores against %s with %s the positive; %s: %s; %s dashed",
		map[bool]string{true: "ROC curves", false: "Precision-recall curves"}[roc], listed(modelNames(models)), spaced(label), positive,
		whole, strings.Join(said, ", "), strings.ToLower(chance))))
	return o, fmt.Sprintf("%s %s", whole, strings.Join(said, ", "))
}

// curveNotes are what stderr says of the models' rows: those left out
// for no score, the scores shared by rows of both labels, each one step,
// a curve drawn through fewer points than it has, and an AUC under a
// half, where a lower score is the positive's.
func curveNotes(models []model, labelled, rows int, kind string) []string {
	var notes, mixed, thinned []string
	if unlabelled := rows - labelled; unlabelled > 0 {
		notes = append(notes, doubt(fmt.Sprintf("%d %s left out for no label", unlabelled, plural(unlabelled, "row", "rows"))))
	}
	for _, m := range models {
		if m.gaps > 0 {
			notes = append(notes, doubt(fmt.Sprintf("%d of %s's rows left out for no score, its curve of the other %d", m.gaps, m.name, m.rows)))
		}
		if m.mixed > 0 {
			mixed = append(mixed, fmt.Sprintf("%s %d", m.name, m.mixed))
		}
		if len(m.points) < m.corners {
			thinned = append(thinned, fmt.Sprintf("%s %d of %d", m.name, len(m.points), m.corners))
		}
		if kind == rocKind && m.score < 0.5 {
			notes = append(notes, doubt(fmt.Sprintf("%s's AUC is %s, under chance: its higher scores go with the negatives, as where a lower score means the positive", m.name, strconv.FormatFloat(m.score, 'f', 3, 64))))
		}
	}
	if len(mixed) > 0 {
		how := map[bool]string{true: "a diagonal", false: "one point"}[kind == rocKind]
		notes = append(notes, fmt.Sprintf("scores shared by rows of both labels, each one step (%s): %s", how, strings.Join(mixed, ", ")))
	}
	if len(thinned) > 0 {
		notes = append(notes, fmt.Sprintf("drawn through fewer of their points, none of those left out further than %s of the axis from the line: %s", strconv.FormatFloat(curveTolerance, 'f', -1, 64), strings.Join(thinned, ", ")))
	}
	return notes
}
