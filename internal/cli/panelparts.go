package cli

import (
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strings"
)

// Moving one chart's option into its cell of a figure (t258): each part
// that has a place is written for the cell (panelplace.go), each part
// that counts another by its place in a list (an axis its grid, a series
// its axes, a colour scale its series) counts from the figure's, and
// what a figure has one of (its colours, its ground) is settled between
// the files.

// panelFile is one of the files panels lays out.
type panelFile struct {
	// shown is the file as a message names it: its path, or stdin.
	shown  string
	option obj
	set    settings
	// lines are the names of its series drawn as lines, whose marks in
	// a legend are spaced as no other's (legendSize).
	lines map[string]bool
}

// indexRef is a key of a part's entries that counts into another part's
// list: an x axis's gridIndex into the grids.
type indexRef struct {
	key, part string
	// unsaid is whether an entry without the key means the first, and is
	// written once the figure holds others before it.
	unsaid bool
}

// listedPart is a part of an option that is one object or a list of
// them, and how its entries are moved.
type listedPart struct {
	key string
	// box is how its entries are placed by their sides, nil for a part
	// with no sides.
	box *boxRule
	// radial is whether its entries are placed by a center and a radius,
	// and unset where the server puts one that names neither.
	radial bool
	unset  obj
	refs   []indexRef
}

// serverGrid is where the server puts a grid that names no side, and the
// grid of an option that has none: measured on its drawings, 2026-12-11
// (a grid left out, these sides written, and these with outerBounds of 0
// a side draw the same bytes).
var serverGrid = obj{{"left", "15%"}, {"top", 65}, {"right", "10%"}, {"bottom", 80}}

// panelParts are the parts panels moves, in the order the figure's
// option writes them. series, graphic and dataZoom have more to them
// than a place and a count (moved).
var panelParts = []listedPart{
	{key: "title", box: &boxRule{unset: obj{{"left", "center"}, {"top", 15}}, own: titleSize}},
	{key: "legend", box: &boxRule{unset: obj{{"left", "center"}, {"bottom", 15}}}},
	{key: "grid", box: &boxRule{unset: serverGrid, spans: true}},
	{key: "xAxis", refs: []indexRef{{"gridIndex", "grid", true}}},
	{key: "yAxis", refs: []indexRef{{"gridIndex", "grid", true}}},
	{key: "polar", radial: true, unset: obj{{"radius", "80%"}}},
	{key: "angleAxis", refs: []indexRef{{"polarIndex", "polar", true}}},
	{key: "radiusAxis", refs: []indexRef{{"polarIndex", "polar", true}}},
	{key: "radar", radial: true, unset: obj{{"radius", "50%"}}},
	{key: "singleAxis", box: &boxRule{spans: true}},
	{key: "calendar", box: &boxRule{spans: true}},
	{key: "parallel", box: &boxRule{spans: true}},
	{key: "parallelAxis", refs: []indexRef{{"parallelIndex", "parallel", true}}},
	{key: "visualMap", box: &boxRule{unset: obj{{"left", 0}, {"bottom", 0}}, own: visualMapSize}},
	{key: "dataZoom"},
	{key: "dataset", refs: []indexRef{{"fromDatasetIndex", "dataset", true}}},
	{key: "graphic"},
	{key: "series"},
}

// seriesBoxes are the kinds of series placed by their sides, each with
// where the server puts one that names none (measured likewise), or
// with none where that is not known here.
var seriesBoxes = map[string]boxRule{
	"funnel":    {unset: obj{{"left", 80}, {"top", 60}, {"right", 80}, {"bottom", 65}}, spans: true},
	"sankey":    {unset: obj{{"left", "5%"}, {"top", "5%"}, {"right", "20%"}, {"bottom", "5%"}}, spans: true},
	"treemap":   {unset: obj{{"left", 20}, {"top", 50}, {"right", 20}, {"bottom", 50}}, spans: true},
	"tree":      {spans: true},
	"graph":     {spans: true},
	"marimekko": {spans: true},
	"wordCloud": {spans: true},
}

// seriesRadials are the kinds of series placed by a center and a
// radius, each with the radius the server draws one of no radius at.
var seriesRadials = map[string]obj{
	"pie":           {{"radius", []any{0, "50%"}}},
	"gauge":         {{"radius", "75%"}},
	"sunburst":      {{"radius", []any{0, "75%"}}},
	"circlePacking": {},
	"chord":         {},
}

// onAxes are the kinds of series drawn on an x and a y axis where their
// coordinateSystem does not say otherwise.
var onAxes = []string{"line", "bar", "scatter", "effectScatter", "candlestick", "boxplot", "heatmap", "pictorialBar", "lines", "violin", "ridgeline", "custom"}

// refusedParts are the keys of an option panels cannot lay in a cell,
// each with why.
var refusedParts = []kv{
	{"timeline", "a timeline, which draws one of several charts"},
	{"options", "a timeline's options"},
	{"baseOption", "a timeline's baseOption"},
	{"media", "media, which choose an option by the chart's size"},
	{"matrix", "a matrix, a layout of its own"},
}

// unmovedParts are the keys of an option a figure has no use for, an
// image having no pointer: left out and not said.
var unmovedParts = []string{"tooltip", "toolbox", "axisPointer", "brush", "thumbnail", "stateAnimation"}

// onceParts are the keys a figure has one of: the first file's that has
// each is the figure's.
var onceParts = []string{"backgroundColor", "darkMode", "useUTC", "textStyle"}

// figureOption is the figure's option as it is made, file by file.
type figureOption struct {
	lists map[string][]any
	once  obj
	// from is the file each of once came from.
	from  map[string]string
	aria  obj
	said  []string
	notes []string
	// ids are the ids of the graphic elements held, each one's own.
	ids map[string]bool
}

func newFigure() *figureOption {
	return &figureOption{lists: map[string][]any{}, from: map[string]string{}, ids: map[string]bool{}}
}

// panelMove is one file's move into its cell.
type panelMove struct {
	fig  *figureOption
	file panelFile
	cell panelCell
	// base is how many of each part the figure held before this file's,
	// and own how many the file has.
	base, own map[string]int
	// series is how many series the file has.
	series int
	// past is the first of its parts found to lie outside the cell.
	past string
}

// add moves file's option into the cell c of the figure, or says why it
// cannot be.
func (f *figureOption) add(file panelFile, c panelCell) string {
	o := file.option
	for _, r := range refusedParts {
		if keyOf(o, r.k) != nil {
			return fmt.Sprintf("%s has %s, and a figure's panels are each one chart", file.shown, r.v)
		}
	}
	o, fitted := withServerParts(file, c)
	if note := fmt.Sprintf("%s has no grid, and the server's, 65 over the plot and 80 under it, leaves too little of a panel %s high: its grid is laid out for the panel, the axes' labels inside it",
		file.shown, shownValue(pixels(c.h))); fitted && !slices.Contains(f.notes, note) {
		f.notes = append(f.notes, note)
	}
	m := &panelMove{fig: f, file: file, cell: c, base: map[string]int{}, own: map[string]int{}, series: len(listOf(keyOf(o, "series")))}
	for _, part := range panelParts {
		m.base[part.key] = len(f.lists[part.key])
		m.own[part.key] = len(listOf(keyOf(o, part.key)))
	}
	for _, part := range panelParts {
		entries, bad := m.moved(part, keyOf(o, part.key))
		if bad != "" {
			return bad
		}
		f.lists[part.key] = append(f.lists[part.key], entries...)
	}
	f.keepOnce(file)
	f.keepAria(objOf(keyOf(o, "aria")))
	f.leftOut(file)
	if m.past != "" {
		f.notes = append(f.notes, fmt.Sprintf("%s: give panels -w and -h for larger panels, or lay the chart out for %s by %s",
			m.past, shownValue(pixels(c.w)), shownValue(pixels(c.h))))
	}
	return ""
}

// unlisted is what is wrong with a part of o that is neither an object
// nor a list of them, or "": left out, as the server leaves it, the
// parts after it in its list would be counted one short by whatever
// counts them.
func unlisted(o obj) string {
	for _, part := range panelParts {
		switch v := keyOf(o, part.key).(type) {
		case nil, obj:
		case []any:
			for n, e := range v {
				if _, isObject := e.(obj); !isObject {
					return fmt.Sprintf("%s[%d] is not an object, as each of an option's %s is", part.key, n, part.key)
				}
			}
		default:
			return fmt.Sprintf("%s is not an object, nor a list of them", part.key)
		}
	}
	return ""
}

// withServerParts is file's option with the parts the server draws
// though the option names none written: the grid of axes with none, at
// the place the server gives it or fitted to the cell c (fittedGrid),
// and the polar of an angle axis with none. fitted is whether the grid
// was fitted.
func withServerParts(file panelFile, c panelCell) (o obj, fitted bool) {
	o = file.option
	if keyOf(o, "grid") == nil && (keyOf(o, "xAxis") != nil || keyOf(o, "yAxis") != nil) {
		grid := fittedGrid(file, c.w, c.h)
		o, fitted = setKey(o, "grid", grid), keyOf(grid, "containLabel") == true
	}
	if keyOf(o, "polar") == nil && (keyOf(o, "angleAxis") != nil || keyOf(o, "radiusAxis") != nil) {
		o = setKey(o, "polar", obj{})
	}
	return o, fitted
}

// fittedGrid is the grid of a file with none, in a cell w by h: the
// server's (serverGrid), 65 over the plot and 80 under it, where that
// leaves half the cell to the plot; else as csv lays a chart out, room
// for the file's titles over the plot and its legend under or over it,
// and the axes' labels inside its box (containLabel). In a cell 125
// high the server's left no plot, its lines flat and its labels on each
// other, and the note blamed a grid the file did not have (t313).
func fittedGrid(f panelFile, w, h float64) obj {
	if h-65-80 >= h/2 {
		return slices.Clone(serverGrid)
	}
	top, bottom := 10.0, 10.0
	for _, t := range listOf(keyOf(f.option, "title")) {
		if size, ok := titleSize(t); ok && keyOf(t, "bottom") == nil {
			at, ok := lengthOf(keyOf(t, "top"), h)
			if !ok {
				at = 15
			}
			top = max(top, at+size.leadY+size.h+8)
		}
	}
	for _, l := range listOf(keyOf(f.option, "legend")) {
		if keyOf(l, "show") == false {
			continue
		}
		// One whose names are not written is a row of them, here.
		size, ok := legendSize(l, f.lines, legendRoom(l, w))
		if !ok {
			size = drawnSize{h: 14, leadY: 5}
		}
		if at, ok := lengthOf(keyOf(l, "top"), h); ok {
			top = max(top, at+size.leadY+size.h+8)
			continue
		}
		at, ok := lengthOf(keyOf(l, "bottom"), h)
		if !ok {
			at = 15
		}
		bottom = max(bottom, at+size.leadY+size.h+8)
	}
	return obj{{"left", 10}, {"top", pixels(top)}, {"right", 10}, {"bottom", pixels(bottom)}, {"containLabel", true}}
}

// moved is a part's entries, as the file has them in v, each moved into
// the cell.
func (m *panelMove) moved(part listedPart, v any) ([]any, string) {
	entries := listOf(v)
	if part.key == "graphic" {
		entries = graphicElements(v)
	}
	// whats is each entry as a message names it, a title's lines by the
	// title they are of.
	whats := make([]string, 0, len(entries))
	for n := range entries {
		whats = append(whats, m.named(part.key, n, len(entries)))
	}
	if part.key == "title" {
		var lines []obj
		var of []string
		for n, e := range entries {
			for _, line := range titleLines(e, m.cell.h) {
				lines, of = append(lines, line), append(of, whats[n])
			}
		}
		entries, whats = lines, of
	}
	out := make([]any, 0, len(entries))
	for n, e := range entries {
		what := whats[n]
		var bad string
		switch part.key {
		case "series":
			e, bad = m.movedSeries(e, what)
		case "graphic":
			e, bad = m.movedGraphic(e, what)
		case "dataZoom":
			e, bad = m.movedZoom(e, what)
		default:
			e, bad = m.placed(e, part, what)
		}
		if bad != "" {
			return nil, bad
		}
		if part.key == "visualMap" {
			e = m.ofSeries(e)
		}
		// A dataset made from another is made from its file's first where
		// it names none; one of a source of its own is from no other
		// (t559: the second file's drew the first's numbers).
		out = append(out, m.counted(e, part.refs, func(string) bool {
			return part.key != "dataset" || keyOf(e, "transform") != nil
		}))
	}
	return out, ""
}

// named is how a message names the n-th of count entries of a part:
// a.json's grid, or its grid 2 of several.
func (m *panelMove) named(key string, n, count int) string {
	if count == 1 {
		return fmt.Sprintf("%s's %s", m.file.shown, key)
	}
	return fmt.Sprintf("%s's %s %d", m.file.shown, key, n+1)
}

// placed is e, an entry of part, written for the cell.
func (m *panelMove) placed(e obj, part listedPart, what string) (obj, string) {
	switch {
	case part.key == "legend":
		rule := *part.box
		room := legendRoom(e, m.cell.w)
		rule.own = func(o obj) (drawnSize, bool) { return legendSize(o, m.file.lines, room) }
		if row, known := legendSize(e, m.file.lines, math.Inf(1)); known && row.w > room && keyOf(e, "width") == nil && keyOf(e, "orient") != "vertical" {
			// Rows the server starts at its chart's edge would run to the
			// figure's, over the next panel: they are given the room they
			// had alone.
			e = setKey(e, "width", pixels(room))
		}
		return m.boxed(e, rule, what)
	case part.key == "grid":
		e, bad := m.boxed(e, *part.box, what)
		if bad != "" {
			return nil, bad
		}
		return m.bounded(e, what)
	case part.box != nil:
		return m.boxed(e, *part.box, what)
	case part.radial:
		return m.cell.radial(e, part.unset, what)
	}
	return e, ""
}

// bounded is a grid with the bounds its labels are kept inside written
// for its cell. The server keeps a grid's labels and its axes' names
// inside the image, drawing the plot smaller where they would run past
// its edge (measured: outerBounds of 0 a side draws as none written,
// and of 5 a side 5 further in), and in a figure the image is every
// chart's: each grid's bounds are its own cell's, so that it is fitted
// as it is alone, and its labels never lie over the next panel. Bounds
// a grid names are moved as its sides are. A grid that keeps its labels
// inside its own sides (containLabel, outerBoundsMode same), or fits
// nothing (none), is drawn alike wherever it stands.
func (m *panelMove) bounded(grid obj, what string) (obj, string) {
	mode, _ := keyOf(grid, "outerBoundsMode").(string)
	if keyOf(grid, "containLabel") == true || mode == "same" || mode == "none" {
		return grid, ""
	}
	own, c := objOf(keyOf(grid, "outerBounds")), m.cell
	if keyOf(own, "width") != nil || keyOf(own, "height") != nil {
		return nil, what + " gives its outerBounds a width or a height, which panels does not move: give them left, top, right and bottom"
	}
	bounds := obj{}
	for _, side := range []struct {
		key       string
		at, whole float64
	}{
		{"left", c.x, c.w}, {"top", c.y, c.h}, {"right", c.figW - c.x - c.w, c.w}, {"bottom", c.figH - c.y - c.h, c.h},
	} {
		n := 0.0
		if v := keyOf(own, side.key); v != nil {
			var isLength bool
			if n, isLength = lengthOf(v, side.whole); !isLength {
				return nil, fmt.Sprintf("%s has the outerBounds %s %s, which is neither pixels nor a percent", what, side.key, shownValue(v))
			}
		}
		bounds = append(bounds, kv{side.key, pixels(side.at + n)})
	}
	return setKey(grid, "outerBounds", bounds), ""
}

// boxed is e written for the cell by its sides, with a note where its
// own sides lie outside the cell.
func (m *panelMove) boxed(e obj, rule boxRule, what string) (obj, string) {
	if rule.spans && m.past == "" {
		m.past = cmpString(m.cell.across().past(e, what), m.cell.down().past(e, what))
	}
	return m.cell.boxed(e, rule, what)
}

// cmpString is the first of ss that is not empty.
func cmpString(ss ...string) string {
	for _, s := range ss {
		if s != "" {
			return s
		}
	}
	return ""
}

// counted is e with each key of refs that counts into another part's
// list counting from the figure's: 0 in a file is the first of its own.
// uses says whether an entry with no such key counts into that part at
// all; none does into a part its file has none of.
func (m *panelMove) counted(e obj, refs []indexRef, uses func(part string) bool) obj {
	for _, r := range refs {
		base := m.base[r.part]
		switch v := keyOf(e, r.key).(type) {
		case nil:
			if r.unsaid && base > 0 && m.own[r.part] > 0 && uses(r.part) {
				e = setKey(e, r.key, base)
			}
		case []any:
			list := make([]any, len(v))
			for i, x := range v {
				list[i] = plus(x, base)
			}
			e = setKey(e, r.key, list)
		default:
			e = setKey(e, r.key, plus(v, base))
		}
	}
	return e
}

// plus is v, a place in a list, and base more: anything that is not a
// whole number is left as it is.
func plus(v any, base int) any {
	n, ok := v.(json.Number)
	if !ok {
		return v
	}
	i, err := n.Int64()
	if err != nil {
		return v
	}
	return int(i) + base
}

// seriesRefs are the keys of a series that count into a part's list.
var seriesRefs = []indexRef{
	{"xAxisIndex", "xAxis", true}, {"yAxisIndex", "yAxis", true}, {"polarIndex", "polar", true},
	{"radarIndex", "radar", true}, {"singleAxisIndex", "singleAxis", true}, {"calendarIndex", "calendar", true},
	{"parallelIndex", "parallel", true}, {"datasetIndex", "dataset", true},
}

// movedSeries is one series written for the cell: its own place where
// its kind has one, and its axes and the like counted from the figure's.
func (m *panelMove) movedSeries(s obj, what string) (obj, string) {
	kind, _ := keyOf(s, "type").(string)
	coord, _ := keyOf(s, "coordinateSystem").(string)
	what = fmt.Sprintf("%s (%s)", what, cmpString(kind, "no type"))
	own := coord == "" || coord == "none" || coord == "view"
	var bad string
	if rule, isBox := seriesBoxes[kind]; isBox && own {
		s, bad = m.boxed(s, rule, what)
	} else if unset, isRadial := seriesRadials[kind]; isRadial && own {
		s, bad = m.cell.radial(s, unset, what)
	}
	if bad != "" {
		return nil, bad
	}
	uses := func(part string) bool {
		switch part {
		case "xAxis", "yAxis":
			return coord == "cartesian2d" || coord == "" && slices.Contains(onAxes, kind)
		case "radar":
			return kind == "radar"
		case "singleAxis":
			return coord == "singleAxis" || kind == "themeRiver"
		case "parallel":
			return kind == "parallel"
		case "dataset":
			return keyOf(s, "data") == nil
		}
		return coord == part
	}
	return m.counted(s, seriesRefs, uses), ""
}

// ofSeries is a colour scale with the series it colours counted from
// the figure's: one that names none colours every series of its own
// chart, which in a figure has to be said.
func (m *panelMove) ofSeries(v obj) obj {
	if keyOf(v, "seriesIndex") != nil {
		return m.counted(v, []indexRef{{"seriesIndex", "series", false}}, nil)
	}
	if m.series == 0 {
		return v
	}
	own := make([]any, m.series)
	for i := range own {
		own[i] = m.base["series"] + i
	}
	return setKey(v, "seriesIndex", own)
}

// zoomRefs are the keys by which a dataZoom names its axes.
var zoomRefs = []indexRef{{"xAxisIndex", "xAxis", false}, {"yAxisIndex", "yAxis", false}, {"angleAxisIndex", "angleAxis", false}, {"radiusAxisIndex", "radiusAxis", false}}

// movedZoom is a dataZoom with its axes counted from the figure's. One
// that draws a slider is refused: a figure has no place of its own for
// it, and an image no hand to move it.
func (m *panelMove) movedZoom(z obj, what string) (obj, string) {
	if kind, _ := keyOf(z, "type").(string); kind != "inside" {
		return nil, what + " draws a slider, which a figure has no place for: leave it out, and set the window on the axis (min and max)"
	}
	named := slices.ContainsFunc(zoomRefs, func(r indexRef) bool { return keyOf(z, r.key) != nil })
	if !named {
		// One that names no axis is of the first x axis.
		z = setKey(z, "xAxisIndex", json.Number("0"))
	}
	return m.counted(z, zoomRefs, nil), ""
}

// graphicElements is an option's graphic as its elements: a list of
// them, an object holding one under elements, or one element.
func graphicElements(v any) []obj {
	if o, isObj := v.(obj); isObj {
		if inner := keyOf(o, "elements"); inner != nil {
			return listOf(inner)
		}
	}
	return listOf(v)
}

// movedGraphic is a graphic element written for the cell: by its sides
// where it names them, and else by its x and y, which count from the
// chart's corner. An id two files share is each element's own in the
// figure, where one would take the other's place.
func (m *panelMove) movedGraphic(e obj, what string) (obj, string) {
	size, known := graphicSize(e)
	rule := boxRule{}
	for _, s := range []struct {
		span        cellSpan
		origin      string
		own, lead   float64
		inPositions int
	}{{m.cell.across(), "x", size.w, size.leadX, 0}, {m.cell.down(), "y", size.h, size.leadY, 1}} {
		if keyOf(e, s.span.near) != nil || keyOf(e, s.span.far) != nil {
			var bad string
			if e, bad = s.span.placed(e, rule, what, s.own, s.lead, known); bad != "" {
				return nil, bad
			}
			continue
		}
		if at, isList := keyOf(e, "position").([]any); isList && len(at) == 2 {
			n, _ := lengthOf(at[s.inPositions], 0)
			moved := slices.Clone(at)
			moved[s.inPositions] = pixels(s.span.at + n)
			e = setKey(e, "position", moved)
			continue
		}
		n, _ := lengthOf(keyOf(e, s.origin), 0)
		e = setKey(e, s.origin, pixels(s.span.at+n))
	}
	if id, isText := keyOf(e, "id").(string); isText {
		own := id
		for n := 2; m.fig.ids[own]; n++ {
			own = fmt.Sprintf("%s-%d", id, n)
		}
		m.fig.ids[own] = true
		e = setKey(e, "id", own)
	}
	return e, ""
}

// keepOnce takes from file each part a figure has one of, where the
// figure has none yet, and notes one of file's that differs from the
// figure's.
func (f *figureOption) keepOnce(file panelFile) {
	for _, k := range onceParts {
		v := keyOf(file.option, k)
		if v == nil {
			continue
		}
		had := keyOf(f.once, k)
		switch {
		case had == nil:
			f.once, f.from[k] = setKey(f.once, k, v), file.shown
		case shownValue(had) != shownValue(v):
			f.notes = append(f.notes, fmt.Sprintf("the figure's %s is %s's, a figure having one: %s's is left out", k, f.from[k], file.shown))
		}
	}
}

// keepAria joins a file's description to the figure's: the first file's
// aria, with every file's description in it.
func (f *figureOption) keepAria(aria obj) {
	if aria == nil {
		return
	}
	if f.aria == nil {
		f.aria = aria.without("label")
		if label := objOf(keyOf(aria, "label")).without("description"); len(label) > 0 {
			f.aria = setKey(f.aria, "label", label)
		}
	}
	if text, _ := keyOf(objOf(keyOf(aria, "label")), "description").(string); text != "" {
		f.said = append(f.said, strings.TrimRight(text, ". ")+".")
	}
}

// leftOut notes the keys of file's option that panels knows no place
// for, which the figure is written without.
func (f *figureOption) leftOut(file panelFile) {
	var unknown []string
	for _, e := range file.option {
		known := e.k == "color" || e.k == "aria" || strings.HasPrefix(e.k, "animation") ||
			slices.Contains(unmovedParts, e.k) || slices.Contains(onceParts, e.k) ||
			slices.ContainsFunc(panelParts, func(p listedPart) bool { return p.key == e.k })
		if !known {
			unknown = append(unknown, "`"+e.k+"`")
		}
	}
	if len(unknown) > 0 {
		f.notes = append(f.notes, fmt.Sprintf("%s's %s %s left out: no part of an option panels knows", file.shown, listed(unknown), plural(len(unknown), "is", "are")))
	}
}

// option is the figure's option: its colours, what it has one of, then
// each part's entries in the files' order.
func (f *figureOption) option(colours []any) obj {
	var o obj
	if len(colours) > 0 {
		o = append(o, kv{"color", colours})
	}
	o = append(o, f.once...)
	for _, part := range panelParts {
		if entries := f.lists[part.key]; len(entries) > 0 {
			o = append(o, kv{part.key, entries})
		}
	}
	if f.aria != nil || len(f.said) > 0 {
		aria := f.aria
		if len(f.said) > 0 {
			aria = setKey(aria, "label", setKey(objOf(keyOf(aria, "label")), "description", strings.Join(f.said, " ")))
		}
		o = append(o, kv{"aria", aria})
	}
	return o
}
