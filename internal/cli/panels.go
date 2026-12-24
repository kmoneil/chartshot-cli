package cli

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"slices"
	"strings"

	"github.com/kmoneil/chartshot-cli/internal/exitcode"
	"github.com/kmoneil/chartshot-cli/internal/report"
)

// panels lays several charts' options into one figure (t258). By hand
// such a figure is an option built and a script patched over and over,
// most of it the arithmetic of a grid of charts of different kinds
// (left = 60 + col*400, top = 70 + row*170), which csv --split does
// only for one table's series. Here
// each file is a chart as csv, an example or a hand wrote it, and the
// figure is one option, to edit, check and draw as any other.

const (
	// minCellWidth and minCellHeight are the smallest cell a chart is
	// laid in: under them an axis's labels have no room.
	minCellWidth, minCellHeight = 160, 120
	// figureBand is the room over the cells for --title, and legendRow
	// the room a row of the one legend takes under it (legendUnder).
	figureBand, legendRow = 46, 26
	// maxFigureSide is the longest side the server draws.
	maxFigureSide = 8192
)

var panelsCommand = Command{
	Name:    "panels",
	Summary: "several charts' options side by side as one figure, in one option",
	Args:    "FILE FILE...",
	Help: "Lays the charts in two files or more side by side as one figure and\n" +
		"prints its option: each chart moved into a cell of a grid, its titles,\n" +
		"legend, axes, series and colour scale with it.\n" +
		"\n" +
		"    chartshot panels sales.json costs.json mix.json -o figure.json\n" +
		"    chartshot panels a.json b.json c.json d.json --title \"Q3\" -o q3.png\n" +
		"\n" +
		"Each FILE is an option, or the server's body with one: csv's, an\n" +
		"example's, one written by hand. The cells are --across in a row (2 for\n" +
		"up to four files, 3 past that), in the files' order, each as large as\n" +
		"the largest size a file carries (csv -w -h) and 600 by 400 where none\n" +
		"does, so that a chart is laid out as it is alone. -w and -h give the\n" +
		"figure's size instead, which the cells share: a chart laid out in\n" +
		"pixels for another size is best made again for its cell's, which\n" +
		"stderr names. --title writes a title over them all, and --gap leaves\n" +
		"room between the cells.\n" +
		"\n" +
		"What is written is the server's body, the figure's option and its\n" +
		"size, for render, validate and url. -o figure.png, .svg, .gif or .txt\n" +
		"draws it in the one call, as csv does, and --set changes a key of it\n" +
		"(the figure's own title is title[0]).",
	Parts: []string{"moved", "colours", "refused"},
	More: "How a chart is moved:\n" +
		"Every place it names (left, top, right, bottom, width and height, or a\n" +
		"center and a radius) is written in the figure's pixels, a percent being\n" +
		"of the cell; a part that names none is given the place the server gives\n" +
		"one by itself; and each axis, series and colour scale counts its grid,\n" +
		"its axes or its series from the figure's. What the server lays out\n" +
		"against the image's edges it is told to lay out against the cell's: a\n" +
		"grid's labels are kept inside its cell (outerBounds), a long legend's\n" +
		"rows end at it (width), and a centred title of several lines is a title\n" +
		"a line.\n" +
		"\n" +
		"Colours and the legend:\n" +
		"A file's own colours (color) are written on its series,\n" +
		"since a figure has one list; series of files with none take the\n" +
		"figure's, a colour a name. One legend stands for the figure where\n" +
		"every chart has the same names in the same colours, and else each\n" +
		"keeps its own.\n" +
		"\n" +
		"What is refused:\n" +
		"Refused, with the reason: a file with a timeline or a slider\n" +
		"(dataZoom), and a part whose place the server chooses in a way not\n" +
		"known here (a chord, a word cloud, a calendar with a side left out),\n" +
		"until it names its place. A cell under 160 by 120 is refused too.",
	Bind: bindPanels,
}

// panelAsk is how panels was asked to lay the figure out.
type panelAsk struct {
	across, gap int
	title       string
	// set is -w, -h and --dpr, the figure's size and pixel ratio, and a
	// drawing's --theme and --bg.
	set settings
}

func bindPanels(fs *flag.FlagSet) Run {
	var ask panelAsk
	fs.IntVar(&ask.across, "across", 0, "how many panels stand in a row: 2 for up to four files and 3 past that, when not given")
	fs.StringVar(&ask.title, "title", "", "a `TITLE` over the whole figure")
	fs.IntVar(&ask.gap, "gap", 0, "the room between panels, in `pixels`: none when not given, each chart having its own margins")
	out := fs.String("o", "", "write the figure's option to `FILE`, .json, in place of stdout (-o - is stdout); or draw it, to a FILE named .png or .svg, played as .gif or .apng, or as text .txt (.ansi in colour)")
	sizeFlags(fs, &ask.set.width, &ask.set.height, ": the figure's, which its panels share; when not given, the panels are each as wide as the widest size a file carries, or 600",
		": the figure's; when not given, each panel is as high as the highest size a file carries, or 400")
	fs.Var(&ask.set.dpr, "dpr", "the pixel `ratio` it is drawn at, which the file carries: 2 for a PNG sharp on a high-density screen")
	bindSecondNames(fs)
	draw := bindCSVDraw(fs)
	var setKeys setFlag
	fs.Var(&setKeys, "set", setHelp)
	return func(ctx context.Context, inv *Invocation) report.Report {
		if bad := ask.mistake(inv.Args, *out); bad != "" {
			return inv.usagef("%s", bad)
		}
		var dest destination
		drawn := draw.asked(*out)
		if drawn {
			var bad string
			if dest, bad = draw.destination("figure.json", *out, "", inv.JSON, &ask.set); bad != "" {
				return inv.usagef("%s", bad)
			}
		} else if bad := draw.optionOnly(fs, "panels"); bad != "" {
			return inv.usagef("%s", bad)
		}
		ask.set.theme, ask.set.bg = draw.chart.theme, draw.chart.bg
		sets, bad := parseSets(setKeys)
		if bad != "" {
			return inv.usagef("%s", bad)
		}
		files := make([]panelFile, len(inv.Args))
		for i, name := range inv.Args {
			f, failed := readChart(ctx, inv, name)
			if failed != nil {
				return *failed
			}
			o, isObj := orderedObject(f.option)
			if !isObj {
				return noPanel(fmt.Sprintf("%s is not an option: a JSON object of a chart's keys", shownInput(name)))
			}
			files[i] = panelFile{shown: shownInput(name), option: o, set: f.set}
		}
		rep, bad := setInReport(ask.figure(files), sets)
		if bad != "" {
			return inv.usagef("%s", bad)
		}
		switch {
		case rep.Error != nil:
			return rep
		case drawn:
			return draw.draw(ctx, inv, rep, dest)
		case *out == "" || *out == "-":
			return rep
		}
		return writeOption(*out, rep)
	}
}

// mistake is what is wrong with how panels was called, or "".
func (a panelAsk) mistake(files []string, out string) string {
	switch {
	case len(files) == 0:
		return "needs the options to lay out: two files or more"
	case len(files) == 1:
		return fmt.Sprintf("lays two charts or more side by side, and was given one, %s: render draws one chart", files[0])
	case a.across < 0 || a.gap < 0:
		return "--across and --gap are counts, 0 or more"
	}
	stdins := 0
	for _, f := range files {
		if f == "-" {
			stdins++
		}
	}
	if stdins > 1 {
		return "- is stdin, which is read once: name the other options' files"
	}
	for _, s := range []struct {
		name string
		v    *int
	}{{"-w", a.set.width.v}, {"-h", a.set.height.v}} {
		if s.v != nil && (*s.v < 16 || *s.v > maxFigureSide) {
			return fmt.Sprintf("%s is the figure's size in pixels, 16 to %d, and was given %d", s.name, maxFigureSide, *s.v)
		}
	}
	for _, f := range files {
		if out != "" && out != "-" && f != "-" && sameFile(f, out) {
			return fmt.Sprintf("-o %s is an option it reads, and would be overwritten: name another file", out)
		}
	}
	return ""
}

// noPanel is the report of a file panels cannot lay in a cell.
func noPanel(detail string) report.Report {
	return report.Report{Exit: exitcode.MalformedInput, Error: &report.Error{
		Code:   report.CodeInvalidOption,
		Title:  "The option cannot be laid in a panel",
		Detail: detail,
		Hint:   "panels moves each part of a chart by the place it names; nothing was written",
	}}
}

// panelGrid is the figure's cells: how many, how large, and where.
type panelGrid struct {
	across, down  int
	cellW, cellH  int
	band, gap     int
	width, height int
}

// laidOut is the cells for files, with room under the title for the
// one legend of charts in rows, 0 where it is beside the title or there
// is none; or what is wrong with their size (grid).
func (a panelAsk) laidOut(files []panelFile, charts []panelChart) (panelGrid, int, string) {
	g, bad := a.grid(files, 0)
	if bad != "" || g.band == 0 || !oneLegend(charts) {
		return g, 0, bad
	}
	rows := a.legendUnder(charts[0].names, g.width)
	if rows == 0 {
		return g, 0, ""
	}
	g, bad = a.grid(files, rows*legendRow)
	return g, rows, bad
}

// figureLegend is the one legend that stands for the figure, from a
// chart's, at the top: beside the figure's title, where each chart had
// it beside its own; or, in rows under it, where beside it the two ran
// into each other (legendUnder). One placed otherwise stays as it is.
func figureLegend(legend obj, g panelGrid, rows int) obj {
	_, isNumber := lengthOf(keyOf(legend, "top"), 0)
	switch {
	case !isNumber || g.band == 0:
		return legend
	case rows > 0:
		return setKey(setKey(legend.without("right"), "left", 16), "top", figureBand-4)
	}
	return setKey(legend, "top", 14)
}

// legendUnder is how many rows the one legend of names takes under the
// figure's title, on a figure wide pixels wide, where beside it the two
// would run into each other; 0 where it fits beside it (t418): a long
// --title and the legend at its right were drawn over each other, exit
// 0, and the server warned. Measured as csv's besideTitle and
// legendRows measure a chart's, the title at 20 px.
func (a panelAsk) legendUnder(names []string, wide int) int {
	width := textWidth(a.title, 20) + 2*(16+5) + 8
	for k, n := range names {
		width += 30 + textWidth(n, 12)
		if k > 0 {
			width += 10
		}
	}
	if width <= float64(wide) {
		return 0
	}
	rows, at, limit := 1, 0.0, float64(wide-32)-10
	for _, n := range names {
		item := 30 + textWidth(n, 12)
		if at > 0 && at+item > limit {
			rows, at = rows+1, 0
		}
		at += item + 10
	}
	return rows
}

// grid is the cells for files, or what is wrong with their size: the
// figure's size shared out where -w or -h gives it, and else cells as
// large as the largest size a file carries; more pixels over them, for
// a legend under the title.
func (a panelAsk) grid(files []panelFile, more int) (panelGrid, string) {
	g := panelGrid{across: a.across, gap: a.gap}
	if g.across == 0 {
		g.across = 2
		if len(files) > 4 {
			g.across = 3
		}
	}
	g.across = min(g.across, len(files))
	g.down = (len(files) + g.across - 1) / g.across
	if a.title != "" {
		g.band = figureBand + more
	}
	g.cellW, g.cellH = 600, 400
	carried := false
	for _, f := range files {
		if f.set.width.v != nil && f.set.height.v != nil {
			if !carried {
				g.cellW, g.cellH, carried = 0, 0, true
			}
			g.cellW, g.cellH = max(g.cellW, *f.set.width.v), max(g.cellH, *f.set.height.v)
		}
	}
	if w := a.set.width.v; w != nil {
		g.cellW = (*w - g.gap*(g.across-1)) / g.across
	}
	if h := a.set.height.v; h != nil {
		g.cellH = (*h - g.band - g.gap*(g.down-1)) / g.down
	}
	g.width = cmpInt(a.set.width.v, g.across*g.cellW+g.gap*(g.across-1))
	g.height = cmpInt(a.set.height.v, g.band+g.down*g.cellH+g.gap*(g.down-1))
	switch {
	case g.cellW < minCellWidth || g.cellH < minCellHeight:
		return g, fmt.Sprintf("each panel would be %d by %d, and a chart needs %d by %d: give fewer --across, or a larger -w and -h",
			g.cellW, g.cellH, minCellWidth, minCellHeight)
	case g.width > maxFigureSide || g.height > maxFigureSide:
		return g, fmt.Sprintf("the figure would be %d by %d, and the server draws up to %d a side: give -w and -h, or more or fewer --across",
			g.width, g.height, maxFigureSide)
	}
	return g, ""
}

// cmpInt is *given, or otherwise where none was given.
func cmpInt(given *int, otherwise int) int {
	if given != nil {
		return *given
	}
	return otherwise
}

// cell is the n-th file's cell, in the files' order along each row.
func (g panelGrid) cell(n int) panelCell {
	col, row := n%g.across, n/g.across
	return panelCell{
		x: float64(col * (g.cellW + g.gap)), y: float64(g.band + row*(g.cellH+g.gap)),
		w: float64(g.cellW), h: float64(g.cellH),
		figW: float64(g.width), figH: float64(g.height),
	}
}

// said is the cells in a sentence, for stderr.
func (g panelGrid) said(n int) string {
	lay := fmt.Sprintf("%d across and %d down", g.across, g.down)
	switch {
	case g.down == 1:
		lay = "in a row"
	case g.across == 1:
		lay = "one over the next"
	}
	return fmt.Sprintf("%d panels, %s, each %d by %d, in a figure %d by %d", n, lay, g.cellW, g.cellH, g.width, g.height)
}

// figure is the report of the figure made of files: its option in the
// server's body, with the figure's size, and what was done said aside.
func (a panelAsk) figure(files []panelFile) report.Report {
	charts := make([]panelChart, len(files))
	for i, f := range files {
		if bad := unlisted(f.option); bad != "" {
			return noPanel(f.shown + "'s " + bad)
		}
		charts[i] = readied(f)
	}
	g, rows, bad := a.laidOut(files, charts)
	if bad != "" {
		return usage("panels", bad)
	}
	fig := newFigure()
	if a.title != "" {
		fig.lists["title"] = []any{obj{{"text", a.title}, {"left", 16}, {"top", 12}, {"textStyle", obj{{"fontSize", 20}}}}}
	}
	var legend obj
	if oneLegend(charts) {
		legend = figureLegend(listOf(keyOf(charts[0].option, "legend"))[0], g, rows)
		for i := range charts {
			charts[i].option = charts[i].option.without("legend")
		}
		fig.notes = append(fig.notes, fmt.Sprintf("one legend stands for the figure, every chart having the same names in the same colours: %s", shortList(charts[0].names)))
	}
	for i, c := range charts {
		if bad := fig.add(c.panelFile, g.cell(i)); bad != "" {
			return noPanel(bad)
		}
		if c.unread && legend == nil {
			fig.notes = append(fig.notes, fmt.Sprintf("%s's legend lists names panels cannot read from its series, so it lists every chart's: give it data, the names it shows", c.shown))
		}
	}
	if legend != nil {
		fig.lists["legend"] = []any{legend}
	}
	colours, more := figureColours(charts)
	set, carried := a.carried(files, g)
	notes := slices.Concat([]string{g.said(len(files))}, fig.notes, more, carried)
	text := format(fig.option(colours))
	var aside strings.Builder
	for _, n := range notes {
		// A note is a line, and a key or a name of a file's own that it
		// quotes may hold a newline (found by FuzzPanels).
		aside.WriteString("chartshot panels: " + strings.ReplaceAll(n, "\n", `\n`) + "\n")
	}
	return inBody(report.Report{Option: json.RawMessage(text), Text: text, Aside: aside.String(), Notes: notes}, set.fields())
}

// carried is the settings the figure's file carries beside its option:
// its size, the pixel ratio asked for, and each of the files' own that
// the first to carry one has, with a note where another's differs.
func (a panelAsk) carried(files []panelFile, g panelGrid) (settings, []string) {
	set := settings{width: optInt{v: &g.width}, height: optInt{v: &g.height}, dpr: a.set.dpr}
	for _, f := range files {
		if set.dpr.v == nil {
			set.dpr = f.set.dpr
		}
	}
	var notes, more []string
	set.theme, notes = oneSetting(files, a.set.theme, "theme", "default", func(s settings) string { return s.theme })
	set.bg, more = oneSetting(files, a.set.bg, "background", "auto", func(s settings) string { return s.bg })
	notes = append(notes, more...)
	set.locale, more = oneSetting(files, "", "locale", "en", func(s settings) string { return s.locale })
	notes = append(notes, more...)
	set.timeZone, more = oneSetting(onAClock(files), "", "timeZone", "UTC", func(s settings) string { return s.timeZone })
	return set, append(notes, more...)
}

// oneSetting is the setting name the figure is drawn with: the one given
// in the call, or else the first any of files carries, with a note of
// each file it is not as: one that carries another, and those that carry
// none, which alone are drawn with unset, the server's own. Only the
// first were said, and a chart in UTC beside one of --tz America/New_York
// read hours off, unsaid (t560).
func oneSetting(files []panelFile, given, name, unset string, of func(settings) string) (string, []string) {
	first := slices.IndexFunc(files, func(f panelFile) bool { return of(f.set) != "" })
	if given != "" || first < 0 {
		return given, nil
	}
	drawn := of(files[first].set)
	var notes, none []string
	for _, f := range files {
		switch theirs := of(f.set); {
		case theirs == "":
			none = append(none, f.shown)
		case !strings.EqualFold(theirs, drawn):
			notes = append(notes, fmt.Sprintf("the figure is drawn in %s's %s, %s: %s's is %s", files[first].shown, name, drawn, f.shown, theirs))
		}
	}
	if len(none) > 0 && !strings.EqualFold(drawn, unset) {
		notes = append(notes, fmt.Sprintf("the figure is drawn in %s's %s, %s: %s %s none, and alone %s drawn in %s", files[first].shown, name, drawn,
			listed(none), plural(len(none), "names", "name"), plural(len(none), "is", "are"), unset))
	}
	return drawn, notes
}

// onAClock is the files with an axis of time, which a time zone moves the
// labels of: one of names is the same chart in any. Where none has one,
// the files that carry a zone.
func onAClock(files []panelFile) []panelFile {
	var timed, zoned []panelFile
	for _, f := range files {
		if f.set.timeZone != "" {
			zoned = append(zoned, f)
		}
		if slices.ContainsFunc(f.option, func(part kv) bool {
			return strings.HasSuffix(part.k, "Axis") && slices.ContainsFunc(listOf(part.v), func(axis obj) bool { return keyOf(axis, "type") == "time" })
		}) {
			timed = append(timed, f)
		}
	}
	if len(timed) == 0 {
		return zoned
	}
	return timed
}

// panelChart is a file made ready for its move: its own colours written
// on its series, and its legends given the names they list.
type panelChart struct {
	panelFile
	// names are the names its legend lists, and colours each name's
	// colour where the file gives it one.
	names   []string
	colours map[string]string
	// legends is how many legends it has, and unread whether one of them
	// lists names that could not be read from its series.
	legends int
	unread  bool
	// palette is its own list of colours, and unwritten the kinds of its
	// series that list could not be written on.
	palette   []any
	unwritten []string
}

// readied is file made ready for its move: see panelChart.
func readied(file panelFile) panelChart {
	c := panelChart{panelFile: file, colours: map[string]string{}}
	o := file.option
	series := listOf(keyOf(o, "series"))
	c.palette, _ = keyOf(o, "color").([]any)
	if len(c.palette) > 0 {
		series, c.unwritten = ownColours(series, c.palette)
	}
	var drawnNames []string
	c.lines = map[string]bool{}
	for _, s := range series {
		for _, n := range namesOf(s) {
			if keyOf(s, "type") == "line" {
				c.lines[n.name] = true
			}
			if _, seen := c.colours[n.name]; !seen {
				drawnNames = append(drawnNames, n.name)
				c.colours[n.name] = n.colour
			}
		}
	}
	if len(series) > 0 {
		list := make([]any, len(series))
		for i, s := range series {
			list[i] = s
		}
		o = setKey(o, "series", list)
	}
	legends := listOf(keyOf(o, "legend"))
	c.legends = len(legends)
	if c.legends > 0 {
		list := make([]any, len(legends))
		for i, l := range legends {
			switch {
			case keyOf(l, "data") != nil:
			case len(drawnNames) > 0:
				// A legend with no names lists every series of its chart,
				// which in a figure is every chart's.
				l = setKey(l, "data", anys(drawnNames))
			default:
				c.unread = true
			}
			list[i] = l
		}
		o = setKey(o, "legend", list)
		c.names = legendNames(list[0].(obj))
	}
	c.option = o
	return c
}

// namedColour is a name a legend can list, and the colour its series
// or its slice names for itself, "" for none.
type namedColour struct{ name, colour string }

// byData are the kinds of series whose legend lists their data's names,
// a slice each, and not the series'.
var byData = []string{"pie", "funnel", "radar"}

// namesOf is the names s gives a legend: its own, or for a kind whose
// legend lists what it holds, each of those: a pie's slices, a graph's
// categories, a stream chart's streams, the third of each of its data.
func namesOf(s obj) []namedColour {
	kind, _ := keyOf(s, "type").(string)
	colourIn := func(o obj) string {
		c, _ := keyOf(objOf(keyOf(o, "itemStyle")), "color").(string)
		if c == "" {
			c, _ = keyOf(objOf(keyOf(o, "lineStyle")), "color").(string)
		}
		return c
	}
	var out []namedColour
	named := func(v any) {
		item, _ := v.(obj)
		if name, _ := keyOf(item, "name").(string); name != "" {
			out = append(out, namedColour{name, colourIn(item)})
		}
	}
	data, _ := keyOf(s, "data").([]any)
	switch {
	case slices.Contains(byData, kind):
		for _, d := range data {
			named(d)
		}
	case kind == "graph" && keyOf(s, "categories") != nil:
		categories, _ := keyOf(s, "categories").([]any)
		for _, c := range categories {
			named(c)
		}
	case kind == "themeRiver":
		for _, d := range data {
			if row, _ := d.([]any); len(row) == 3 {
				if name, isText := row[2].(string); isText && !slices.ContainsFunc(out, func(n namedColour) bool { return n.name == name }) {
					out = append(out, namedColour{name: name})
				}
			}
		}
	default:
		named(s)
	}
	return out
}

// oneLegend is whether one legend can stand for the figure: every chart
// has one legend, and they list the same names, each in the same colour
// in every chart.
func oneLegend(charts []panelChart) bool {
	first := charts[0]
	if len(first.names) == 0 {
		return false
	}
	for _, c := range charts {
		if c.legends != 1 || len(c.names) != len(first.names) {
			return false
		}
		for _, n := range c.names {
			if !slices.Contains(first.names, n) || c.colours[n] != first.colours[n] {
				return false
			}
		}
	}
	return true
}

// A chart's colours are its option's color list, taken by each series in
// turn, and a figure has one such list for every chart in it. So the
// list a file has of its own is written on its series, each the colour
// it has alone, where its kind takes one colour (a line, bars) or one a
// slice (a pie). Kinds coloured otherwise (a sankey's nodes, a treemap's
// tiles) take the figure's list, which is then the first such file's.

// oneColour are the kinds of series drawn in one colour of the list, and
// eachSlice those that take one for each of their data.
var (
	oneColour = []string{"line", "bar", "scatter", "effectScatter", "pictorialBar", "boxplot"}
	eachSlice = []string{"pie", "funnel"}
)

// ownColours is series with palette, their file's own colours, written
// on each: a series by its place among those of one colour, the same
// name the same colour, and a slice by its place. unwritten are the
// kinds it could not be written on.
func ownColours(series []obj, palette []any) (out []obj, unwritten []string) {
	place := map[string]int{}
	next := 0
	out = make([]obj, len(series))
	for i, s := range series {
		kind, _ := keyOf(s, "type").(string)
		switch {
		case keyOf(s, "colorBy") == "data" && !slices.Contains(eachSlice, kind):
			unwritten = append(unwritten, kind)
		case slices.Contains(oneColour, kind):
			name, _ := keyOf(s, "name").(string)
			n, seen := place[name]
			if !seen || name == "" {
				n = next
				next++
				place[name] = n
			}
			s = inColour(s, kind, palette[n%len(palette)])
		case slices.Contains(eachSlice, kind):
			s = slicesInColour(s, palette)
		default:
			if !slices.Contains(unwritten, kind) {
				unwritten = append(unwritten, kind)
			}
		}
		out[i] = s
	}
	return out, unwritten
}

// inColour is a series of one colour with that colour written, unless
// it names its own: a line's on the line and its points.
func inColour(s obj, kind string, colour any) obj {
	item, line := objOf(keyOf(s, "itemStyle")), objOf(keyOf(s, "lineStyle"))
	if keyOf(item, "color") != nil || kind == "line" && keyOf(line, "color") != nil {
		return s
	}
	if kind == "line" {
		s = setKey(s, "lineStyle", setKey(line, "color", colour))
	}
	return setKey(s, "itemStyle", setKey(item, "color", colour))
}

// slicesInColour is a pie or a funnel with each slice's colour written,
// by its place, unless it names its own.
func slicesInColour(s obj, palette []any) obj {
	data, isList := keyOf(s, "data").([]any)
	if !isList {
		return s
	}
	out := make([]any, len(data))
	for i, d := range data {
		colour := palette[i%len(palette)]
		switch d := d.(type) {
		case obj:
			item := objOf(keyOf(d, "itemStyle"))
			if keyOf(item, "color") == nil {
				out[i] = setKey(d, "itemStyle", setKey(item, "color", colour))
				continue
			}
		case json.Number:
			out[i] = obj{{"value", d}, {"itemStyle", obj{{"color", colour}}}}
			continue
		}
		out[i] = d
	}
	return setKey(s, "data", out)
}

// figureColours is the figure's own list of colours and what to say of
// it: the list of the first file with series its colours could not be
// written on, which every such series of the figure then takes.
func figureColours(charts []panelChart) (colours []any, notes []string) {
	var from panelChart
	for _, c := range charts {
		switch {
		case len(c.palette) == 0 || len(c.unwritten) == 0:
		case colours == nil:
			colours, from = c.palette, c
		case shownValue(c.palette) != shownValue(colours):
			notes = append(notes, fmt.Sprintf("%s's %s %s drawn in %s's colours, a figure having one list of them and these kinds no colour of their own to write",
				c.shown, listed(c.unwritten), plural(len(c.unwritten), "is", "are"), from.shown))
		}
	}
	return colours, notes
}
