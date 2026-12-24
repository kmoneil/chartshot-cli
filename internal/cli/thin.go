package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/kmoneil/chartshot-cli/internal/exitcode"
	"github.com/kmoneil/chartshot-cli/internal/report"
)

// minThin is the fewest points -n takes: a line's first and last, and a
// run's highest and lowest between them.
const minThin = 4

// thinHeadroom is what thin with no -n leaves under the 64 KB the server
// takes without an account, room for an edit after it: filled to within
// 33 bytes, a label added by hand took an option past it, and it was
// thinned again with an -n guessed (t375).
const thinHeadroom = 2 << 10

var thinCommand = Command{
	Name:    "thin",
	Summary: "an option with its long lines cut to fewer points, to fit the size limit",
	Args:    "FILE",
	Help: "Prints the option in FILE with each line of more than -n points cut to\n" +
		"about that many, so an option past the 64 KB the server takes without an\n" +
		"account fits:\n" +
		"\n" +
		"    chartshot thin big.json -o small.json\n" +
		"    chartshot thin big.json | chartshot render - -o big.png\n" +
		"\n" +
		"It changes the chart's numbers, and says so on stderr for each line it\n" +
		"cut. A line keeps its first and last point, and in each run of points\n" +
		"between, its highest and lowest, so every peak and dip is still drawn;\n" +
		"where it breaks (a null), it still breaks, and a row a mark or a band\n" +
		"stands at is kept. Lines on one category axis, and lines of one stack, are\n" +
		"cut to the same rows, the axis's labels with them, so stacked lines still\n" +
		"add up; where they break at more rows than twice -n has room for, stderr\n" +
		"says how many breaks are joined across. Bars, scatter and other series are\n" +
		"left as they are: fewer bars would be other bars, so sum them into fewer\n" +
		"(for a CSV, csv --every).\n" +
		"\n" +
		"With no -n, each line keeps the most points that fit 62 KB, so an edit\n" +
		"after (a title, a label) still fits the 64 KB; an option that fits\n" +
		"already is printed as it is. csv cuts a line itself where it draws an\n" +
		"image, and writes its option whole. The size is the option's written\n" +
		"compact, with no space between its parts, as render, validate and url\n" +
		"send it. The output is the option with each top-level key on a line and\n" +
		"its value written compact. -o writes it to a file, whole or not at all,\n" +
		"and never the file it reads. With no -n, an option still past 64 KB\n" +
		"(its bars, or lines too many to cut) exits 4.",
	Bind: bindThin,
}

func bindThin(fs *flag.FlagSet) Run {
	n := fs.Int("n", 0, "about how many `points` each long line keeps: the most that fit 62 KB, 2 KB under the 64 KB, when not given")
	out := fs.String("o", "", "write the option to `file`, not stdout; not the file it reads")
	return func(ctx context.Context, inv *Invocation) report.Report {
		switch len(inv.Args) {
		case 0:
			return inv.usagef("needs the option to thin: a file, or - for stdin")
		case 1:
		default:
			return inv.usagef("thins one option a call, and was given %d: %s", len(inv.Args), strings.Join(inv.Args, " "))
		}
		if *n != 0 && *n < minThin {
			return inv.usagef("-n is %d or more, the points a line keeps, and was given %d", minThin, *n)
		}
		if bad := optionOutput(inv, inv.Args[0], *out); bad != nil {
			return *bad
		}
		f, bad := readChart(ctx, inv, inv.Args[0])
		if bad != nil {
			return *bad
		}
		// A body's option is thinned, and its settings kept (t136).
		thinned := thinReport(f.option, *n)
		// Asked to fit, and still past: it said so, and exited 0 (t237).
		// With -n, the size may be an account's.
		past := thinned.Error == nil && *n == 0 && sentSize(thinned.Text) > freeOption
		rep := inBody(thinned, f.rest())
		if past {
			rep.Exit = exitcode.Warnings
		}
		if rep.Error != nil || *out == "" || *out == "-" {
			return rep
		}
		return writeOption(*out, rep)
	}
}

// optionOutput refuses an -o that would overwrite the input, or that
// names an image: what thin writes is an option.
func optionOutput(inv *Invocation, in, out string) *report.Report {
	if out == "" || out == "-" {
		return nil
	}
	switch strings.ToLower(filepath.Ext(out)) {
	case ".png", ".svg", ".gif", ".apng":
		rep := inv.usagef("-o %s names an image, and thin writes the option, which is JSON: render draws it", out)
		return &rep
	}
	if in != "-" && sameFile(in, out) {
		rep := inv.usagef("-o %s is the option it reads, and would be overwritten: name another file", out)
		return &rep
	}
	return nil
}

// thinReport is the report of thin: the option, cut, and what was done.
func thinReport(option []byte, n int) report.Report {
	o, err := parseThin(option)
	if err != nil {
		return report.Report{Exit: exitcode.MalformedInput, Error: &report.Error{
			Code:   report.CodeInvalidOption,
			Title:  "The option cannot be thinned",
			Detail: err.Error(),
			Hint:   "thin reads an option as render does: a JSON object whose series hold the data",
		}}
	}
	text, notes := o.thin(option, n)
	rep := report.Report{Option: json.RawMessage(text), Text: text, Notes: notes}
	var aside strings.Builder
	for _, note := range notes {
		aside.WriteString("chartshot thin: " + note + "\n")
	}
	rep.Aside = aside.String()
	return rep
}

// points is how many of data are points drawn, a break (a gap) not
// among them.
func points(data []json.RawMessage) int {
	n := 0
	for _, d := range data {
		if _, _, ok := pointValue(d); ok {
			n++
		}
	}
	return n
}

// thinSeries is one series of the option, as thin reads it.
type thinSeries struct {
	fields []field
	at     int // its index in the option's series
	kind   string
	name   string
	data   []json.RawMessage
	// ys is where each point is drawn, its value, or its stack's sum there
	// (stand), and gap whether it has none.
	ys  []float64
	gap []bool
	// gaps is the rows that have none, in order: where the line breaks.
	gaps []int
	// paired is data as [x, y] points, each line its own rows, or its
	// stack's.
	paired bool
	axis   int
	stack  string // the name of the stack it is in, "" for none
}

// thinStack is one stack: the series of one name on one x axis.
type thinStack struct {
	name string
	axis int
}

func (s *thinSeries) in() thinStack { return thinStack{s.stack, s.axis} }

func (s *thinSeries) label() string {
	if s.name == "" {
		return fmt.Sprintf("series[%d]", s.at)
	}
	return fmt.Sprintf("series[%d] (%s)", s.at, s.name)
}

// thinAxis is one x axis.
type thinAxis struct {
	fields   []field
	category bool
	data     []json.RawMessage
}

// thinOption is an option as thin reads it.
type thinOption struct {
	top       []field
	series    []*thinSeries
	seriesOne bool // series was one object, not a list
	axes      []*thinAxis
	axesOne   bool
	dataset   bool
}

// thinGroup is lines cut to one set of rows: the lines on one category
// axis, or one line of [x, y] points, or the lines of one stack of them.
type thinGroup struct {
	lines  []*thinSeries
	axis   int  // the x axis the lines are on, unless points
	points bool // lines of [x, y] points, each its own row
	rows   int
	marked []int // the rows its lines' marks name (markedRows)
}

func parseThin(option []byte) (*thinOption, error) {
	top, err := objectFields(option)
	if err != nil {
		return nil, errors.New("the option is not a JSON object")
	}
	o := &thinOption{top: top}
	for _, f := range top {
		switch f.name {
		case "series":
			list, one, err := objects(f.value, "series")
			if err != nil {
				return nil, err
			}
			o.seriesOne = one
			for i, fields := range list {
				o.series = append(o.series, readSeries(i, fields))
			}
		case "xAxis":
			list, one, err := objects(f.value, "xAxis")
			if err != nil {
				return nil, err
			}
			o.axesOne = one
			for _, fields := range list {
				o.axes = append(o.axes, readAxis(fields))
			}
		case "dataset":
			o.dataset = true
		}
	}
	o.stand()
	return o, nil
}

// stand puts the points of stacked series where they are drawn, on the
// sum of those before them in the stack at the same row: those over 0 on
// those over 0, and those under on those under, as the server stacks. A
// peak of a stack need be none of any one line's.
func (o *thinOption) stand() {
	sums := map[thinStack]*[2][]float64{}
	for _, s := range o.series {
		if s.stack == "" {
			continue
		}
		at := sums[s.in()]
		if at == nil {
			at = &[2][]float64{}
			sums[s.in()] = at
		}
		for i, v := range s.ys {
			if s.gap[i] {
				continue
			}
			side := &at[0]
			if v < 0 {
				side = &at[1]
			}
			if more := len(s.ys) - len(*side); more > 0 {
				*side = append(*side, make([]float64, more)...)
			}
			(*side)[i] += v
			s.ys[i] = (*side)[i]
		}
	}
}

// objects is a key's value as a list of objects: a list, or one object
// alone (one is true).
func objects(raw json.RawMessage, key string) ([][]field, bool, error) {
	raw = bytes.TrimSpace(raw)
	if len(raw) > 0 && raw[0] == '{' {
		fields, err := objectFields(raw)
		return [][]field{fields}, true, err
	}
	var items []json.RawMessage
	if err := json.Unmarshal(raw, &items); err != nil {
		return nil, false, fmt.Errorf("%s is neither an object nor a list of them", key)
	}
	list := make([][]field, len(items))
	for i, item := range items {
		fields, err := objectFields(item)
		if err != nil {
			return nil, false, fmt.Errorf("%s[%d] is not an object", key, i)
		}
		list[i] = fields
	}
	return list, false, nil
}

func readSeries(at int, fields []field) *thinSeries {
	s := &thinSeries{fields: fields, at: at}
	for _, f := range fields {
		switch f.name {
		case "type":
			_ = json.Unmarshal(f.value, &s.kind)
		case "name":
			_ = json.Unmarshal(f.value, &s.name)
		case "xAxisIndex":
			_ = json.Unmarshal(f.value, &s.axis)
		case "stack":
			_ = json.Unmarshal(f.value, &s.stack)
		case "data":
			_ = json.Unmarshal(f.value, &s.data)
		}
	}
	s.ys, s.gap = make([]float64, len(s.data)), make([]bool, len(s.data))
	for i, d := range s.data {
		v, paired, ok := pointValue(d)
		if s.ys[i], s.gap[i] = v, !ok; !ok {
			s.gaps = append(s.gaps, i)
		}
		s.paired = s.paired || paired
	}
	return s
}

// pointValue is a data item's value: a number, a number in a string, an
// [x, y] point's y (paired), or an object's value, as any of those. ok is
// false for a gap: null, "-", or what is not a number.
func pointValue(raw json.RawMessage) (v float64, paired, ok bool) {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 {
		return 0, false, false
	}
	switch raw[0] {
	case '[':
		var point []json.RawMessage
		if json.Unmarshal(raw, &point) != nil || len(point) < 2 {
			return 0, true, false
		}
		v, _, ok := pointValue(point[1])
		return v, true, ok
	case '{':
		var item struct {
			Value json.RawMessage `json:"value"`
		}
		if json.Unmarshal(raw, &item) != nil || item.Value == nil {
			return 0, false, false
		}
		return pointValue(item.Value)
	case '"':
		var s string
		_ = json.Unmarshal(raw, &s)
		f, err := strconv.ParseFloat(s, 64)
		return f, false, err == nil
	}
	f, err := strconv.ParseFloat(string(raw), 64)
	return f, false, err == nil
}

func readAxis(fields []field) *thinAxis {
	a := &thinAxis{fields: fields, category: true}
	for _, f := range fields {
		switch f.name {
		case "type":
			var kind string
			_ = json.Unmarshal(f.value, &kind)
			a.category = kind == "category"
		case "data":
			_ = json.Unmarshal(f.value, &a.data)
		}
	}
	return a
}

// thin is the option with each long line cut to about n points (for 0,
// the most that fit 62 KB, or 64 KB where none fits that), and a note on
// each thing done or not done.
func (o *thinOption) thin(option []byte, n int) (string, []string) {
	groups, left := o.groups()
	most := 0
	for _, g := range groups {
		most = max(most, g.rows)
	}
	asked, chose := n != 0, ""
	if !asked {
		if size := sentSize(string(option)); size <= freeOption {
			return string(option), append(left, fmt.Sprintf("the option is %d bytes, within the 64 KB the server takes without an account: nothing cut", size))
		}
		var fits bool
		n, fits = o.fit(groups, most, freeOption-thinHeadroom)
		chose = fmt.Sprintf("-n %d, about the most that fit 62 KB, 2 KB under the 64 KB left for an edit", n)
		if !fits {
			n, fits = o.fit(groups, most, freeOption)
			chose = fmt.Sprintf("-n %d, about the most that fit 64 KB: with each line at %d points it is past 62 KB, and an edit after may take it past", n, minThin)
		}
		if !fits {
			why := "no line here can be cut"
			if slices.ContainsFunc(groups, func(g *thinGroup) bool { return g.rows > minThin }) {
				why = fmt.Sprintf("with each line at %d points it is still past it", minThin)
			}
			return string(option), append(left, fmt.Sprintf("nothing cut: the option is %d bytes, past the 64 KB the server takes without an account, and %s: "+
				"draw fewer series, or sum their points into fewer", sentSize(string(option)), why))
		}
	}
	if !slices.ContainsFunc(groups, func(g *thinGroup) bool { return g.rows > n }) {
		no := "no line has"
		if slices.ContainsFunc(o.series, func(s *thinSeries) bool { return s.kind == "line" && len(s.data) > n }) {
			no = "no other line has"
		}
		return string(option), append(left, fmt.Sprintf("%s more than %d points: nothing cut", no, n), sizeOf(sentSize(string(option))))
	}
	c := o.cut(groups, n)
	text, notes := o.text(c), c.notes(groups)
	notes = append(notes, left...)
	if !asked {
		notes = append(notes, chose)
	}
	return text, append(notes, sizeOf(sentSize(text)))
}

// sizeOf is the note on the option's size after -n's thinning.
func sizeOf(size int) string {
	if size <= freeOption {
		return fmt.Sprintf("the option is %d bytes, within the 64 KB the server takes without an account", size)
	}
	return fmt.Sprintf("the option is %d bytes, past the 64 KB the server takes without an account: -n fewer points, or leave -n out for the most that fit", size)
}

// fit is about the most points a line may keep for the option to be
// size bytes or fewer, and whether any number does.
func (o *thinOption) fit(groups []*thinGroup, most, size int) (int, bool) {
	return o.fitBy(groups, most, func(text string) bool { return sentSize(text) <= size })
}

// thinnedToDraw is option with its lines cut to the most points that fit
// the 64 KB the server takes without an account, each run's highest and
// lowest kept, and a note of how many went; option as it is where it
// fits, or where no cut fits (sizeNote says so). csv draws an image of
// it so (t375): a fortnight of minutes was refused for its size, and was
// drawn in three steps, csv's option, thin, render. The size is the one
// with a key or without, so one file draws one image everywhere.
func thinnedToDraw(option string) (string, []string) {
	if sentSize(option) <= freeOption {
		return option, nil
	}
	o, err := parseThin([]byte(option))
	if err != nil {
		return option, nil
	}
	groups, _ := o.groups()
	most := 0
	for _, g := range groups {
		most = max(most, g.rows)
	}
	n, fits := o.fit(groups, most, freeOption)
	if !fits {
		return option, nil
	}
	c := o.cut(groups, n)
	whole, kept, lines, joined := 0, 0, 0, 0
	for _, g := range groups {
		if _, ok := c.kept[g]; !ok {
			continue
		}
		joined += c.joined[g]
		for _, s := range g.lines {
			whole += points(s.data)
			kept += points(c.data[s])
			lines++
		}
	}
	what := "the line is drawn at %d of its %d points"
	if lines > 1 {
		what = "the lines are drawn at %d of their %d points"
	}
	notes := []string{fmt.Sprintf(what+", the most that fit the 64 KB the server takes without an account, "+
		"each run's highest and lowest kept, so every peak and dip is drawn: -o FILE.json writes them all", kept, whole)}
	if joined > 0 {
		notes = append(notes, joinedSaid(joined)+", as the lines share rows and break at different ones: --split cuts each line by itself")
	}
	return o.text(c), notes
}

// fitBy is about the most points, up to most, a line may keep for the
// option cut so to be one that fits says does, and whether any number
// does. About: the size does not grow with n alone (a run whose highest
// is its lowest keeps one row), so the search finds an n that fits near
// the edge, not always the last.
func (o *thinOption) fitBy(groups []*thinGroup, most int, fits func(text string) bool) (int, bool) {
	lo, hi := minThin, most
	if !fits(o.text(o.cut(groups, lo))) {
		return lo, false
	}
	for lo < hi {
		mid := (lo + hi + 1) / 2
		if fits(o.text(o.cut(groups, mid))) {
			lo = mid
		} else {
			hi = mid - 1
		}
	}
	return lo, true
}

// linkPoints is about the most points each long line of option may keep
// for its link to be short enough, as short says of the option cut, and
// whether cutting them gets it there: what url says of an option too
// large for a link, where thin alone aims at 64 KB and cuts nothing of
// one under it. It is fewer than the longest line has: with every point
// kept the option is the one that was too large.
func linkPoints(option []byte, short func(option []byte) bool) (int, bool) {
	o, err := parseThin(option)
	if err != nil {
		return 0, false
	}
	groups, _ := o.groups()
	most := 0
	for _, g := range groups {
		most = max(most, g.rows)
	}
	if most <= minThin {
		return 0, false
	}
	return o.fitBy(groups, most, func(text string) bool { return short([]byte(text)) })
}

// groups is the lines thin may cut, and a note on each long series it
// may not.
func (o *thinOption) groups() ([]*thinGroup, []string) {
	var groups []*thinGroup
	var left []string
	onAxis := map[int][]*thinSeries{}
	// The server stacks [x, y] points by their row, the first of one line
	// on the first of the other, whatever their x's. Each cut to rows of
	// its own, two of three stood on another time's point, and a stack's
	// top was a sum the data never had (t558).
	stacks, whole := map[thinStack]*thinGroup{}, map[thinStack]*thinSeries{}
	for _, s := range o.series {
		if s.stack != "" && (s.kind != "line" || !s.paired) && whole[s.in()] == nil {
			whole[s.in()] = s
		}
	}
	for _, s := range o.series {
		switch {
		case s.data == nil && o.dataset:
			left = append(left, fmt.Sprintf("%s draws from dataset, which thin leaves as it is", s.label()))
		case s.kind == "line" && s.paired && whole[s.in()] != nil:
			if len(s.data) > longSeries {
				left = append(left, fmt.Sprintf("%s, a line of %d points, is left as it is: it is stacked with %s, a %s, whose points are not cut with it",
					s.label(), len(s.data), whole[s.in()].label(), kindName(whole[s.in()].kind)))
			}
		case s.kind == "line" && s.paired:
			g := stacks[s.in()]
			if g == nil || s.stack == "" {
				g = &thinGroup{points: true}
				stacks[s.in()] = g
				groups = append(groups, g)
			}
			g.lines = append(g.lines, s)
			g.rows = max(g.rows, len(s.data))
		case s.axis < 0:
			left = append(left, o.noAxisNote(s))
		case !s.paired && (s.kind == "line" || slices.Contains(alongX, s.kind)):
			onAxis[s.axis] = append(onAxis[s.axis], s)
		default:
			left = append(left, o.leftNote(s))
		}
	}
	for _, axis := range slices.Sorted(maps.Keys(onAxis)) {
		g, notes := o.axisGroup(axis, onAxis[axis])
		if g != nil {
			groups = append(groups, g)
		}
		left = append(left, notes...)
	}
	for _, g := range groups {
		g.marked = o.markedRows(g)
	}
	slices.SortStableFunc(left, strings.Compare)
	return groups, nonEmpty(left)
}

// axisGroup is the series on x axis axis as one group, its lines cut to
// the same rows; or nil, with a note on each long series, when they may
// not be cut: the axis is not a category axis, or a series other than a
// line stands on it.
func (o *thinOption) axisGroup(axis int, members []*thinSeries) (*thinGroup, []string) {
	g := &thinGroup{axis: axis}
	if axis < len(o.axes) {
		g.rows = len(o.axes[axis].data)
	}
	for _, s := range members {
		g.rows = max(g.rows, len(s.data))
	}
	other := slices.IndexFunc(members, func(s *thinSeries) bool { return s.kind != "line" })
	switch {
	case axis < len(o.axes) && !o.axes[axis].category:
	case other >= 0 && slices.ContainsFunc(members, func(s *thinSeries) bool { return s.kind == "line" }) && g.rows > longSeries:
		return nil, []string{fmt.Sprintf("xAxis[%d]'s %d rows are left as they are: %s on it is a %s, and thin cuts only lines",
			axis, g.rows, members[other].label(), kindName(members[other].kind))}
	case other >= 0:
	default:
		g.lines = members
		return g, nil
	}
	var notes []string
	for _, s := range members {
		notes = append(notes, o.leftNote(s))
	}
	return nil, notes
}

// alongX is the series other than lines whose plain values stand one to
// a category of the x axis, so lines on that axis cannot lose rows alone.
var alongX = []string{"bar", "scatter", "effectScatter", "pictorialBar", "candlestick", "boxplot", "heatmap"}

// longSeries is the most points of a series thin leaves without a word.
const longSeries = 100

// leftNote is the note on a long series thin does not cut, "" for one
// that is short.
func (o *thinOption) leftNote(s *thinSeries) string {
	if len(s.data) <= longSeries {
		return ""
	}
	why := "thin cuts only lines"
	if s.kind == "line" {
		// Up a category y axis, or along no categories at all.
		why = fmt.Sprintf("thin cuts lines along a category x axis, or of [x, y] points, and xAxis[%d] has no categories", s.axis)
	}
	return fmt.Sprintf("%s, a %s of %d points, is left as it is: %s", s.label(), kindName(s.kind), len(s.data), why)
}

// noAxisNote is the note on a long series whose xAxisIndex is below 0,
// so names no axis to cut it beside: "" for one that is short.
func (o *thinOption) noAxisNote(s *thinSeries) string {
	if len(s.data) <= longSeries {
		return ""
	}
	return fmt.Sprintf("%s, a %s of %d points, is left as it is: its xAxisIndex %d names no axis", s.label(), kindName(s.kind), len(s.data), s.axis)
}

func kindName(kind string) string {
	if kind == "" {
		return "series with no type"
	}
	return kind
}

// nonEmpty is list without its empty strings.
func nonEmpty(list []string) []string {
	return slices.DeleteFunc(list, func(s string) bool { return s == "" })
}

// thinCut is groups cut to about n points: each line's data and each x
// axis's labels at the rows its group keeps, and how many rows each group
// cut keeps.
type thinCut struct {
	n        int
	data     map[*thinSeries][]json.RawMessage
	axisData map[int][]json.RawMessage
	kept     map[*thinGroup]int
	// joined is how many breaks of a group's lines are drawn across, for
	// want of a row (keepRows).
	joined map[*thinGroup]int
	// marked is the fields of each line whose marks stand at a row by its
	// number, moved to where the row is among those kept (marksMoved).
	marked map[*thinSeries][]field
}

// cut is groups cut to about n points; a group of n rows or fewer is
// left whole.
func (o *thinOption) cut(groups []*thinGroup, n int) thinCut {
	c := thinCut{n: n, data: map[*thinSeries][]json.RawMessage{}, axisData: map[int][]json.RawMessage{}, kept: map[*thinGroup]int{}, joined: map[*thinGroup]int{}, marked: map[*thinSeries][]field{}}
	for _, g := range groups {
		if g.rows <= n {
			continue
		}
		rows, joined := g.keepRows(n)
		c.kept[g], c.joined[g] = len(rows), joined
		for _, s := range g.lines {
			c.data[s] = pick(s.data, rows)
			if !g.points {
				c.marked[s] = marksMoved(s.fields, rows)
			}
		}
		if !g.points && g.axis < len(o.axes) && o.axes[g.axis].data != nil {
			c.axisData[g.axis] = pick(o.axes[g.axis].data, rows)
		}
	}
	return c
}

// notes is a note on each group c cut, in the order of groups: what it
// had, what it keeps, and how.
func (c thinCut) notes(groups []*thinGroup) []string {
	var notes []string
	for _, g := range groups {
		kept, ok := c.kept[g]
		if !ok {
			continue
		}
		names := make([]string, len(g.lines))
		for i, s := range g.lines {
			names[i] = s.label()
		}
		runs := max(1, (c.n-2)/(2*len(g.lines)))
		if g.points && len(g.lines) == 1 {
			notes = append(notes, fmt.Sprintf("%s: %d points to %d, the first, the last, and each of %d runs' highest and lowest", names[0], g.rows, kept, runs))
			continue
		}
		on, what := fmt.Sprintf("on xAxis[%d]", g.axis), "its line's"
		if g.points {
			on = "stacked"
		}
		if len(g.lines) > 1 {
			what = "each line's"
		}
		notes = append(notes, fmt.Sprintf("%s, %s: %d rows to %d, the first, the last, and in each of %d runs %s highest and lowest",
			listed(names), on, g.rows, kept, runs, what))
		if joined := c.joined[g]; joined > 0 {
			notes = append(notes, fmt.Sprintf("%s: %s, where lines that share rows break at different ones: a larger -n, or fewer lines together, keeps them", listed(names), joinedSaid(joined)))
		}
	}
	return notes
}

// joinedSaid is that n breaks are drawn across.
func joinedSaid(n int) string {
	return fmt.Sprintf("%d %s joined across", n, plural(n, "break is", "breaks are"))
}

// text is the option with c's cuts in it: each top-level key on a line,
// its value written compact.
func (o *thinOption) text(c thinCut) string {
	var b strings.Builder
	b.WriteString("{\n")
	for i, f := range o.top {
		value := f.value
		switch f.name {
		case "series":
			value = o.listOf(o.seriesOne, len(o.series), func(i int) []field {
				s := o.series[i]
				fields, moved := c.marked[s]
				if !moved {
					fields = s.fields
				}
				return replaced(fields, "data", c.data[s])
			})
		case "xAxis":
			value = o.listOf(o.axesOne, len(o.axes), func(i int) []field { return replaced(o.axes[i].fields, "data", c.axisData[i]) })
		}
		name, _ := json.Marshal(f.name)
		var flat bytes.Buffer
		if json.Compact(&flat, value) != nil {
			flat.Write(value)
		}
		fmt.Fprintf(&b, "  %s: %s", name, flat.Bytes())
		if i < len(o.top)-1 {
			b.WriteString(",")
		}
		b.WriteString("\n")
	}
	b.WriteString("}\n")
	return b.String()
}

// listOf writes n objects as a list, or one alone when the option had one.
func (o *thinOption) listOf(one bool, n int, fieldsOf func(int) []field) json.RawMessage {
	items := make([]json.RawMessage, n)
	for i := range n {
		items[i] = objectOf(fieldsOf(i))
	}
	if one && n == 1 {
		return items[0]
	}
	return joined(items)
}

// replaced is fields with name's value made the list items, when there
// are items; fields as they are otherwise.
func replaced(fields []field, name string, items []json.RawMessage) []field {
	if items == nil {
		return fields
	}
	out := slices.Clone(fields)
	for i, f := range out {
		if f.name == name {
			out[i].value = joined(items)
		}
	}
	return out
}

func objectOf(fields []field) json.RawMessage {
	var b bytes.Buffer
	b.WriteByte('{')
	for i, f := range fields {
		if i > 0 {
			b.WriteByte(',')
		}
		name, _ := json.Marshal(f.name)
		b.Write(name)
		b.WriteByte(':')
		b.Write(f.value)
	}
	b.WriteByte('}')
	return b.Bytes()
}

func joined(items []json.RawMessage) json.RawMessage {
	var b bytes.Buffer
	b.WriteByte('[')
	for i, item := range items {
		if i > 0 {
			b.WriteByte(',')
		}
		b.Write(item)
	}
	b.WriteByte(']')
	return b.Bytes()
}

// pick is the items at rows, each in range.
func pick(items []json.RawMessage, rows []int) []json.RawMessage {
	out := make([]json.RawMessage, 0, len(rows))
	for _, r := range rows {
		if r < len(items) {
			out = append(out, items[r])
		}
	}
	return out
}

// markFields is the fields of a series that hold its marks and bands.
var markFields = []string{"markArea", "markLine", "markPoint"}

// marksMoved is a line's fields with each of its marks and bands that
// stands at a row by its number, as csv gives one of a name on many rows,
// at where that row is among rows, those kept, its own among them
// (markedRows). One at a name is as it is.
func marksMoved(fields []field, rows []int) []field {
	out := slices.Clone(fields)
	for i, f := range out {
		marks := marksIn(f)
		moved := false
		marksAt(marks, func(at any) any {
			row, ok := rowNumber(at)
			n, kept := slices.BinarySearch(rows, row)
			if !ok || !kept {
				return at
			}
			moved = true
			return n
		})
		if !moved {
			continue
		}
		var b bytes.Buffer
		e := json.NewEncoder(&b)
		e.SetEscapeHTML(false)
		if e.Encode(marks) == nil {
			out[i].value = b.Bytes()
		}
	}
	return out
}

// marksIn is f's marks, nil for a field that holds none.
func marksIn(f field) any {
	if !slices.Contains(markFields, f.name) {
		return nil
	}
	return decoded(f.value)
}

// decoded is raw's value, its numbers as they are written.
func decoded(raw json.RawMessage) any {
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	var v any
	if d.Decode(&v) != nil {
		return nil
	}
	return v
}

// rowNumber is at as the number of a row, which a name is not.
func rowNumber(at any) (int, bool) {
	number, _ := at.(json.Number)
	row, err := number.Int64()
	return int(row), err == nil
}

// marksAt gives each place along x in v, a mark's or a list of them, to
// as, and puts what it answers there.
func marksAt(v any, as func(at any) any) {
	switch v := v.(type) {
	case []any:
		for _, item := range v {
			marksAt(item, as)
		}
	case map[string]any:
		if at, ok := v["xAxis"]; ok {
			v["xAxis"] = as(at)
		}
		if coord, _ := v["coord"].([]any); len(coord) > 0 {
			coord[0] = as(coord[0])
		}
		marksAt(v["data"], as)
	}
}

// markedRows is the rows of g that a mark or a band of its lines stands
// at, by number, by name (the first row of it) or by a point's own x: a
// mark at a name cut from the axis is not drawn, and a dot at a row cut
// is off its line (t562).
func (o *thinOption) markedRows(g *thinGroup) []int {
	named := map[any]bool{}
	var rows []int
	for _, s := range g.lines {
		for _, f := range s.fields {
			marksAt(marksIn(f), func(at any) any {
				row, number := rowNumber(at)
				_, name := at.(string)
				switch {
				case name || number && g.points:
					named[at] = true
				case number && row >= 0 && row < g.rows:
					rows = append(rows, row)
				}
				return at
			})
		}
	}
	find := func(r int, x any) {
		switch x.(type) {
		case string, json.Number:
			if named[x] {
				rows = append(rows, r)
				delete(named, x)
			}
		}
	}
	switch {
	case g.points:
		for r := 0; r < len(g.lines[0].data) && len(named) > 0; r++ {
			find(r, pointX(g.lines[0].data[r]))
		}
	case g.axis < len(o.axes):
		for r := 0; r < min(len(o.axes[g.axis].data), g.rows) && len(named) > 0; r++ {
			find(r, decoded(o.axes[g.axis].data[r]))
		}
	}
	return rows
}

// pointX is the x of a data item that is an [x, y] point, or an object
// whose value is one; nil for any other.
func pointX(raw json.RawMessage) any {
	v := decoded(raw)
	if item, ok := v.(map[string]any); ok {
		v = item["value"]
	}
	if point, _ := v.([]any); len(point) > 0 {
		return point[0]
	}
	return nil
}

// keepRows is the rows of g to keep, about n of them: the first and the
// last, those its marks name, and in each run of rows between, each
// line's highest and lowest, and the first gap where a line breaks; and
// what each line needs beside those to be drawn as it is (mend). Lines
// that share rows keep the same ones, and where they break at many
// different ones, keeping every break is keeping most rows: there it
// stops at twice n, and joined is how many breaks are left out.
func (g *thinGroup) keepRows(n int) (rows []int, joined int) {
	runs := max(1, (n-2)/(2*len(g.lines)))
	rows = append([]int{0, g.rows - 1}, g.marked...)
	for r := range runs {
		from, to := 1+r*(g.rows-2)/runs, 1+(r+1)*(g.rows-2)/runs
		for _, s := range g.lines {
			for _, i := range s.extremes(from, min(to, len(s.ys))) {
				if i >= 0 {
					rows = append(rows, i)
				}
			}
		}
	}
	rows = eachOnce(rows)
	for {
		more, joined := g.mend(rows)
		if room := max(0, 2*n-len(rows)); len(g.lines) > 1 && len(more) > room {
			// As many as there is room for, along the whole line.
			for i := range room {
				more[i] = more[i*len(more)/room]
			}
			more = more[:room]
		}
		if len(more) == 0 {
			return rows, joined
		}
		rows = eachOnce(append(rows, more...))
	}
}

// eachOnce is rows sorted, each once.
func eachOnce(rows []int) []int {
	slices.Sort(rows)
	return slices.Compact(rows)
}

// mend is the rows g needs beside rows, those kept of it in order: one of
// a break between two points of a line kept in turn, which would be
// joined across it, and how many of those there are; and beside a point
// left alone between two breaks the one next to it, as a line of one
// point is not drawn, and it may be the peak. A line alone needs no more
// after these; a row added for one line may part two points of another.
func (g *thinGroup) mend(rows []int) (more []int, joined int) {
	for _, s := range g.lines {
		end := len(s.ys)
		for i, r := range rows {
			if r >= end {
				break
			}
			if s.gap[r] {
				continue
			}
			last, next := -1, end
			if i > 0 {
				last = rows[i-1]
			}
			if i+1 < len(rows) {
				next = min(rows[i+1], end)
			}
			before, after := s.breaksAbout(r)
			if after < next && next < end && !s.gap[next] {
				more = append(more, after)
				joined++
			}
			switch alone := last <= before && after <= next; {
			case alone && r+1 < after:
				more = append(more, r+1)
			case alone && r-1 > before:
				more = append(more, r-1)
			}
		}
	}
	return eachOnce(more), joined
}

// breaksAbout is the rows of the line's last gap before its point at row
// r and of its first after it: -1 where it has none before, and where it
// has none after, its end.
func (s *thinSeries) breaksAbout(r int) (before, after int) {
	before, after = -1, len(s.ys)
	i, _ := slices.BinarySearch(s.gaps, r)
	if i > 0 {
		before = s.gaps[i-1]
	}
	if i < len(s.gaps) {
		after = s.gaps[i]
	}
	return before, after
}

// extremes is the rows of the line's lowest and highest points from row
// from up to to, and of its first gap there; -1 for each it has none of.
func (s *thinSeries) extremes(from, to int) [3]int {
	low, high, gap := -1, -1, -1
	for i := from; i < to; i++ {
		switch {
		case s.gap[i]:
			if gap < 0 {
				gap = i
			}
		case low < 0:
			low, high = i, i
		case s.ys[i] < s.ys[low]:
			low = i
		case s.ys[i] > s.ys[high]:
			high = i
		}
	}
	return [3]int{low, high, gap}
}
