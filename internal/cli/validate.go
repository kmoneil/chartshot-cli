package cli

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"

	"github.com/kmoneil/chartshot-cli/internal/api"
	"github.com/kmoneil/chartshot-cli/internal/examples"
	"github.com/kmoneil/chartshot-cli/internal/exitcode"
	"github.com/kmoneil/chartshot-cli/internal/report"
)

var validateCommand = Command{
	Name:    "validate",
	Summary: "say what is wrong with a chart's option or a diagram, nothing drawn",
	Args:    "FILE...",
	Help: "Sends the chart's option, the JSON in FILE, to the server, which says what\n" +
		"is wrong with it and draws nothing. FILE - reads the option from stdin.\n" +
		"A validate counts toward the minute's limit and never the day's, so it is\n" +
		"the loop to run while an option is written; -w, -h, --dpr, --theme, --bg\n" +
		"and --svg are checked as render would send them. Whether text is drawn\n" +
		"over other text depends on the size, so give the -w and -h render will\n" +
		"use, and --svg for an SVG: text the PNG's fonts lack (emoji, Arabic) warns in\n" +
		"a PNG, and not in an SVG, whose viewer draws it. --txt (or --ansi) checks\n" +
		"it as text is drawn, at --cols and --rows, which warns of what text\n" +
		"leaves out: turned labels, and fills told apart only by colour. --gif\n" +
		"(or --apng) checks it as its entry is played: a chart with nothing to\n" +
		"play, a frame too large, a GIF's hard edges on a transparent ground.\n" +
		"\n" +
		"Each warning is a line on stderr, `severity path: message (code)`.\n" +
		"stdout is one line, `ok`, `ok, 2 warnings` or `not ok, 1 error, 2\n" +
		"warnings`. Exit 0 when there is nothing to say, 4 for warnings, 3 when a\n" +
		"warning is an error or the file is not JSON, and with --strict 5 for\n" +
		"any warning. --accept CODE, or CODE@PATH, lets a known one be: printed\n" +
		"as accepted (`ok, 2 accepted`), and not counted.\n" +
		"\n" +
		"Several FILEs are each checked, in turn and paced to the plan as\n" +
		"render's are: stdout is a line for each, `sales.json: ok, 1 warning`,\n" +
		"each warning names its FILE, a line on stderr counts them, and the\n" +
		"exit is the worst. One with an error in it does not stop the rest;\n" +
		"the day's charts spent, or a key refused, does.\n" +
		"\n" +
		"-h is the height here, so this help is --help, or `chartshot help validate`.",
	Parts: []string{"body", "style", "colours", "diagram"},
	More: bodyHelp + "\n" + styleHelp + "\n" +
		"Colours hard to read (--check-colors):\n" +
		"Every chart is checked for text close to unreadable: a colour that\n" +
		"contrasts under 3:1 with what it is drawn on is a warning, asked for or\n" +
		"not. --check-colors also warns of text under WCAG AA's 4.5:1 and of\n" +
		"series colours that look alike, to anyone or to a colour-blind reader,\n" +
		"and of a grid line that shows through a label: worth asking before a\n" +
		"chart is shipped.\n" +
		"\n" +
		"A diagram in Mermaid (--mermaid, --txt, --wrap, --shape, --page, --legend):\n" +
		"A FILE named .mmd or .mermaid is a diagram in Mermaid, and so is any FILE\n" +
		"with --mermaid: each thing wrong with it is a line on stderr as a compiler\n" +
		"writes one, `file:line:column: error: message (code)`. A diagram with an\n" +
		"error is not drawn, so `not ok` and exit 3 mean render would refuse it.\n" +
		"--txt checks it as text is drawn, at --cols and with --ascii: the server\n" +
		"lays the text out, and warns when it cannot fit the columns asked.\n" +
		"--shape and --wrap are checked as render wraps them: stderr says the\n" +
		"shape or the width reached. Given -w or --max-width, text shown under\n" +
		"8 px there is a warning.\n" +
		"--page and --legend are checked as render draws them: text a page\n" +
		"prints under 6 pt is a warning, at the label that is smallest.",
	Bind: bindValidate,
}

func bindValidate(fs *flag.FlagSet) Run {
	strict := fs.Bool("strict", false, "exit 5 when the server finds any warning")
	accept := &accepts{}
	bindAccept(fs, accept)
	svg := fs.Bool("svg", false, "check as an SVG is drawn, not a PNG")
	gif := fs.Bool("gif", false, "check a chart as its entry is played as a GIF: what does not play, and a transparent ground's hard edges")
	apng := fs.Bool("apng", false, "check a chart as its entry is played as an animated PNG")
	txt := fs.Bool("txt", false, "check as text is drawn, at --cols and --rows (a diagram's at --cols)")
	ansi := fs.Bool("ansi", false, "check a chart as text in colour is drawn")
	var diagram diagramOptions
	diagram.bindDiagram(fs)
	chart := bindChart(fs)
	chart.bindCheckColors(fs)
	chart.bindText(fs)
	chart.bindStyle(fs)
	net := bindNet(fs)
	return func(ctx context.Context, inv *Invocation) report.Report {
		if len(inv.Args) == 0 {
			return inv.usagef("needs the option or the diagram to check: a file, or - for stdin")
		}
		asked, bad := validateFormat(*svg, *gif, *apng, *txt, *ansi)
		if bad != "" {
			return inv.usagef("%s", bad)
		}
		v := validation{strict: *strict, accept: accept, asked: asked, diagram: &diagram, chart: chart}
		// What is wrong with how any of them was asked for is said before
		// anything is sent, as render's of several is.
		for _, input := range inv.Args {
			if input == "-" && len(inv.Args) > 1 {
				return inv.usagef("stdin (-) is an input alone: check it on its own")
			}
			if bad := v.mistake(input); bad != "" {
				return inv.usagef("%s", bad)
			}
		}
		c, rep := net.client(inv)
		if rep != nil {
			return *rep
		}
		var style *overlay
		var said []string
		if slices.ContainsFunc(inv.Args, func(in string) bool { return !diagram.isDiagram(in) }) {
			if style, said, rep = readStyle(ctx, inv, chart.style, inv.Args); rep != nil {
				return *rep
			}
		}
		if len(inv.Args) > 1 {
			return accept.noted(noted(v.several(ctx, inv, c, style), inv.Command.Name, said), inv.Command.Name)
		}
		return accept.noted(noted(v.one(ctx, inv, c, inv.Args[0], style), inv.Command.Name, said), inv.Command.Name)
	}
}

// validation is how validate checks each input: the format asked, the
// options a chart or a diagram is checked with, and how its warnings
// are weighed.
type validation struct {
	strict  bool
	accept  *accepts
	asked   string
	diagram *diagramOptions
	chart   *chartOptions
}

// mistake is what is wrong with checking input as asked, "" for nothing.
func (v validation) mistake(input string) string {
	chart, asked := v.chart, v.asked
	isDiagram := v.diagram.isDiagram(input)
	text := api.IsText(asked) || chart.cols.v != nil || chart.rows.v != nil || chart.ascii
	var bad string
	switch {
	case isDiagram && asked == "ansi":
		bad = fmt.Sprintf("--ansi checks a chart as text in colour is drawn, and %s is a diagram, whose text has none: give --txt", shownInput(input))
	case isDiagram && api.IsAnimated(asked):
		bad = fmt.Sprintf("--%s checks a chart's entry played, and %s is a diagram, which has none: leave it out", asked, shownInput(input))
	case isDiagram && text:
		bad = cmp.Or(chart.textMistake(asked, true, input), chartOnlyOptions(input, chart))
	case isDiagram:
		bad = chartOnlyOptions(input, chart)
	case asked != "":
		// With no format asked it is the file's, once that is read (one).
		bad = chart.textMistake(asked, false, input)
	}
	return cmp.Or(bad, v.diagram.imageMistake(input, asked, chart.width.v))
}

// one is input checked: a diagram's Mermaid, or a chart's option with
// --style laid under it.
func (v validation) one(ctx context.Context, inv *Invocation, c *api.Client, input string, style *overlay) report.Report {
	j := judging{v.strict, v.accept}
	if v.diagram.isDiagram(input) {
		source, rep := readSource(ctx, inv, input)
		if rep != nil {
			return *rep
		}
		return validateDiagram(ctx, c, v.diagram.request(v.chart, source, v.asked), inv.Command.Name, input, j)
	}
	f, rep := readChart(ctx, inv, input)
	if rep != nil {
		return *rep
	}
	f, kept := styled(f, style, input)
	if f, rep = v.chart.withSets(f, inv.Command.Name, input); rep != nil {
		return *rep
	}
	format := cmp.Or(v.asked, f.set.format)
	if bad := v.chart.textMistake(format, false, input); bad != "" {
		return inv.usagef("%s", bad)
	}
	return noted(validate(ctx, c, v.chart.with(f.set).request(f.option, format), j), inv.Command.Name,
		append(slices.Clone(kept), timelineNote(input, f.option, format)...))
}

// several is each of inv's inputs checked in turn, paced to the plan as
// render's of several are, and reported as render reports several: a row
// for each, every warning naming its input, and the worst exit (t398).
// stdout is a line for each input the server answered, its verdict after
// its name. One with an error in it does not stop the rest; a failure
// every input after it would meet (the limit reached, a key refused, the
// server out of reach) does, and the rest are not asked for.
func (v validation) several(ctx context.Context, inv *Invocation, c *api.Client, style *overlay) report.Report {
	inputs := inv.Args
	var paced atomic.Pointer[pacer]
	heedTheServer(c, &paced)
	pace := batchPace(ctx, inv, c, len(inputs))
	paced.Store(pace)
	rows := make([]report.Input, len(inputs))
	reps := make([]report.Report, len(inputs))
	var verdicts strings.Builder
	stop := -1
	for i, input := range inputs {
		if stop >= 0 {
			rows[i] = notChecked(input, rows[stop], inputs[stop])
			continue
		}
		if err := pace.wait(ctx); err != nil {
			reps[i] = failure(err, c.BaseURL)
		} else {
			reps[i] = v.one(ctx, inv, c, input, style)
		}
		rows[i] = checkedRow(input, reps[i])
		if rows[i].Result == report.ResultChecked {
			verdicts.WriteString(input + ": " + reps[i].Text)
		}
		if stopsTheRun(rows[i]) {
			stop = i
		}
	}
	rep := batchReport(rows, reps)
	rep.Text = verdicts.String()
	return rep
}

// checkedRow is input's row in a validate of several, from its report:
// checked where the server answered, with an error in it or not, and
// failed where it did not or the input could not be read.
func checkedRow(input string, rep report.Report) report.Input {
	row := report.Input{Input: input, Result: report.ResultChecked, Exit: rep.Exit, Warnings: []report.Warning{}, Error: rep.Error}
	for _, w := range rep.Warnings {
		w.Input = input
		row.Warnings = append(row.Warnings, w)
	}
	if rep.Error != nil && !slices.Contains([]string{report.CodeStrictRefusal, report.CodeInvalidOption, report.CodeInvalidDiagram}, rep.Error.Code) {
		row.Result = report.ResultFailed
	}
	return row
}

// notChecked is the row of an input a validate of several stopped
// before, at the input at, whose row is stop.
func notChecked(input string, stop report.Input, at string) report.Input {
	why := "the run stopped at " + at
	if stop.Error != nil {
		why += ": " + stop.Error.Title
	}
	return report.Input{
		Input:    input,
		Result:   report.ResultNotAsked,
		Exit:     stop.Exit,
		Warnings: []report.Warning{},
		Error: &report.Error{
			Code:   report.CodeNotAsked,
			Title:  "Not asked for",
			Detail: why,
			Hint:   "check it again once that is fixed",
		},
	}
}

// validateFormat is the format validate's options ask a chart checked
// as, "" for the body's or the server's own, or what is wrong with them.
func validateFormat(svg, gif, apng, txt, ansi bool) (format, bad string) {
	var asked []string
	for _, f := range []struct {
		set  bool
		name string
	}{{svg, "svg"}, {gif, "gif"}, {apng, "apng"}, {txt, "txt"}, {ansi, "ansi"}} {
		if f.set {
			asked = append(asked, f.name)
		}
	}
	switch len(asked) {
	case 0:
		return "", ""
	case 1:
		return asked[0], ""
	}
	return "", fmt.Sprintf("--%s each name the format it is checked as: give one", strings.Join(asked, " and --"))
}

// validate asks the server what is wrong with r, and weighs it as j says.
func validate(ctx context.Context, c *api.Client, r api.Request, j judging) report.Report {
	v, err := c.Validate(ctx, r)
	if err != nil {
		return animatedFailure(failure(err, c.BaseURL), r.Format)
	}
	warnings := warningsOf(v.Warnings)
	j.accept.weigh(warnings)
	errs, others := tally(warnings)
	rep := report.Report{
		Exit:        exitcode.OK,
		Warnings:    warnings,
		Text:        verdict(v.OK, errs, others, acceptedOf(warnings)) + "\n",
		Description: v.Description,
	}
	switch {
	case !v.OK:
		// An error in the option says more than a refusal under --strict
		// would, so it is 3 with --strict too.
		rep.Exit = exitcode.MalformedInput
		rep.Error = &report.Error{
			Code:   report.CodeInvalidOption,
			Title:  "The option has an error in it",
			Detail: "the server found " + findings(errs, others),
			Hint:   "fix the option where each error points",
		}
	case errs+others > 0 && j.strict:
		rep.Exit = exitcode.StrictRefusal
		rep.Error = &report.Error{
			Code:   report.CodeStrictRefusal,
			Title:  "Warnings under --strict",
			Detail: "the server found " + findings(errs, others),
			Hint:   "fix the option where each warning points, or leave out --strict",
		}
	case errs+others > 0:
		rep.Exit = exitcode.Warnings
		rep.Aside = chartHint(warnings, r.Option) + keysHint(warnings, r.Option)
	}
	if rep.Error == nil {
		rep.Aside += coloursChecked(r.CheckColors, warnings)
	}
	return rep
}

// The codes of the server's warnings of a key it does not read:
// codeUnknownKey of one no chart has, a slip, and codeKeyNotDrawn of one
// known elsewhere that it draws nothing for, W1001 too until its renderer
// 3552982 (t464).
const (
	codeUnknownKey  = "W1001"
	codeKeyNotDrawn = "W1006"
)

// keysHint is the line, after a chart's warnings, that names the command
// listing the keys of the object where the first key not read stands
// (W1001, W1006), as the server names that object: its indices left out, a
// series by its type (t440). An unknown key on a nested object was
// mended by trial. "" where there is none, or the object is a data
// item's, whose keys the server does not list; at the option's top,
// whose keys are the reference's best known; and where the server named
// the key meant (did you mean) or the one to write in its place. Quoted
// where it holds brackets, which a shell would read as a pattern.
func keysHint(ws []report.Warning, option []byte) string {
	at := slices.IndexFunc(ws, func(w report.Warning) bool {
		unread := w.Code == codeUnknownKey && !strings.Contains(w.Message, "did you mean") ||
			w.Code == codeKeyNotDrawn && !strings.Contains(w.Message, "; write ")
		return unread && !w.Accepted && strings.Contains(chartPath(w.Path), ".")
	})
	if at < 0 {
		return ""
	}
	parent := chartPath(ws[at].Path)
	parent = parent[:strings.LastIndex(parent, ".")]
	if n, ok := indexAt(parent, "series"); ok {
		kind := seriesType(option, n)
		if kind == "" {
			return ""
		}
		_, rest, _ := strings.Cut(parent, "]")
		parent = "series[type=" + kind + "]" + rest
	}
	parent = keysPath(parent)
	if slices.Contains(strings.Split(parent, "."), "data") {
		return ""
	}
	shown := parent
	if strings.ContainsAny(shown, "[]") {
		shown = "'" + shown + "'"
	}
	return fmt.Sprintf("chartshot capabilities --keys %s lists the keys %s reads\n", shown, parent)
}

// chartPath is a warning's path as in an option of one chart: what is
// under a timeline's baseOption, or one of its options, is a chart's
// (baseOption.series[0].label), and the server lists its keys as one's.
func chartPath(path string) string {
	return timelinePart.ReplaceAllString(path, "")
}

// timelinePart opens a path in a timeline's option.
var timelinePart = regexp.MustCompile(`^(baseOption|options\[\d+\])\.`)

// seriesType is the type of option's nth series, a timeline's its
// baseOption's, "" where it has none or there is no such series.
func seriesType(option []byte, n int) string {
	types, err := examples.SeriesTypes(option)
	if err != nil || n >= len(types) {
		return ""
	}
	return types[n]
}

// warningsHint follows the warnings of a chart that was checked or drawn
// with them: "ok, 2 warnings" read alone sounds like nothing is wrong
// (t10). It does not say the chart draws
// without what a warning names: text drawn over other text is drawn, and
// so is a layout cut short (t32).
const warningsHint = "the chart draws, but not as asked where each warning points; fix each there\n"

// errorsHint and nothingHint stand for warningsHint where "the chart
// draws" is not so (t218): the server draws an option with an error in
// it without what the error names, and one that draws nothing is a blank
// image.
const (
	errorsHint  = "the chart is not drawn as asked while the option has an error; fix each where it points\n"
	nothingHint = "the chart draws nothing; fix the option where each warning points\n"
)

// roomHint stands for nothingHint where a grid with no room is why
// (W1214): a chart drawn as text in a few rows has its default grid's
// sides take them all, and the nearer fix is a taller chart, not an edit
// to the option (t345).
const roomHint = "the chart draws none of its series, as it leaves them no room: make it taller or wider, or its grid's sides smaller, where each warning points\n"

// colourHint stands for warningsHint where each warning is of colours,
// text under contrast, series that look alike, or a grid line through a
// label (W1212, W1211, W1217), all that --check-colors asks for: the
// chart is drawn as asked, and "not as asked" read as wrong under every
// render that checked its colours (t364).
const colourHint = "the chart draws as asked; each warning is of what is hard to read or to tell apart: change it where it points\n"

// colourCodes are the codes of the warnings of colours, and of a line
// through a label, asked for with them (t467).
var colourCodes = []string{"W1211", "W1212", "W1217"}

// coloursChecked is the line that says --check-colors ran and found
// nothing, where asked is so and ws has no warning of colours: with
// nothing wrong it printed nothing, exit 0, and read as an option that
// did nothing (t502).
func coloursChecked(asked bool, ws []report.Warning) string {
	if !asked || slices.ContainsFunc(ws, func(w report.Warning) bool { return slices.Contains(colourCodes, w.Code) }) {
		return ""
	}
	return coloursClean
}

// coloursClean is coloursChecked's line.
const coloursClean = "colours checked: no text under 4.5:1, no series colours alike and no grid line through a label\n"

// chartHint is the line that follows the warnings of option, a chart.
func chartHint(ws []report.Warning, option []byte) string {
	switch errs, _ := tally(ws); {
	case errs > 0:
		return errorsHint
	case drawsNothing(ws, option):
		if slices.ContainsFunc(ws, func(w report.Warning) bool { return w.Code == codeNoRoom }) {
			return roomHint
		}
		return nothingHint
	case allColours(ws):
		return colourHint
	}
	return warningsHint
}

// allColours is whether each warning not accepted is of colours, and
// there is one.
func allColours(ws []report.Warning) bool {
	some := false
	for _, w := range ws {
		switch {
		case w.Accepted:
		case !slices.Contains(colourCodes, w.Code):
			return false
		default:
			some = true
		}
	}
	return some
}

// batchHint is the line that follows the warnings of a render of
// several: a diagram's where each is in a diagram, colourHint where each
// is of colours, an error's where one is; else warningsHint.
func batchHint(ws []report.Warning) string {
	errs, _ := tally(ws)
	switch {
	case len(ws) > 0 && !slices.ContainsFunc(ws, func(w report.Warning) bool { return w.Line == 0 && w.File == "" }):
		return diagramHintFor(ws) + moveHint(ws, "chartshot validate")
	case errs > 0:
		return errorsHint
	case allColours(ws):
		return colourHint
	}
	return warningsHint
}

// The codes of the server's warnings that something draws nothing: the
// chart, at the option ("draws nothing: no series, graphic or title"); a
// series, at its path (none of its rows has a number where its axes read
// one; the numeric columns it reads are not there); and a grid, at its
// path, whose sides take all of the chart's height or width, so the
// series on it draw nothing.
const (
	codeNothingDrawn       = "W1206"
	codeSeriesDrawsNothing = "W1128"
	codeSeriesColumns      = "W1112"
	codeNoRoom             = "W1214"
)

// drawsNothing is whether the server's warnings say option, a chart's
// JSON, draws nothing: W1206, or for each series one of its own or W1214
// of the grid it is drawn on. The server says W1206 of a chart whose only
// series has an error, not of one whose every series has no number to
// draw, or no room: each was answered by render_chart as a picture of a
// bare axis (t356, t345).
func drawsNothing(ws []report.Warning, option []byte) bool {
	blank, cramped := map[int]bool{}, map[int]bool{}
	for _, w := range ws {
		switch w.Code {
		case codeNothingDrawn:
			return true
		case codeSeriesDrawsNothing, codeSeriesColumns:
			if n, ok := indexAt(w.Path, "series"); ok {
				blank[n] = true
			}
		case codeNoRoom:
			if n, ok := indexAt(w.Path, "grid"); ok {
				cramped[n] = true
			}
		}
	}
	grids := seriesGrids(option)
	for n, g := range grids {
		if !blank[n] && (g < 0 || !cramped[g]) {
			return false
		}
	}
	return len(grids) > 0
}

// indexAt is the place in key's list that a warning's path is in, 3 for
// series[3] or series[3].data[2] under key series; false for a path in
// no such list.
func indexAt(path, key string) (int, bool) {
	rest, ok := strings.CutPrefix(path, key+"[")
	if !ok {
		return 0, false
	}
	digits, _, ok := strings.Cut(rest, "]")
	n, err := strconv.Atoi(digits)
	return n, ok && err == nil && n >= 0
}

// gridTypes are the series drawn on a grid where no coordinateSystem
// names another. A type not here is on one only where its
// coordinateSystem says cartesian2d: a series is placed on a grid only
// where that is sure, so a W1214 never makes a chart that draws
// something read as one that draws nothing.
var gridTypes = []string{"line", "bar", "scatter", "effectScatter", "pictorialBar", "candlestick", "boxplot", "heatmap"}

// seriesGrids is, for each series option holds (a list's, or one given
// as an object), the grid it is drawn on: its x axis's gridIndex, -1
// where it is on none or that is not sure. None for what is not an
// option.
func seriesGrids(option []byte) []int {
	var o struct {
		Series json.RawMessage `json:"series"`
		XAxis  json.RawMessage `json:"xAxis"`
	}
	if json.Unmarshal(option, &o) != nil {
		return nil
	}
	series, axes := rawItems(o.Series), rawItems(o.XAxis)
	grids := make([]int, len(series))
	for n, s := range series {
		grids[n] = gridOf(s, axes)
	}
	return grids
}

// gridOf is the grid a series is drawn on, from axes, the option's x
// axes: -1 where it is on none, or where that is not sure.
func gridOf(series json.RawMessage, axes []json.RawMessage) int {
	var s struct {
		Type             string  `json:"type"`
		CoordinateSystem *string `json:"coordinateSystem"`
		XAxisIndex       int     `json:"xAxisIndex"`
	}
	if json.Unmarshal(series, &s) != nil {
		return -1
	}
	onGrid := slices.Contains(gridTypes, s.Type)
	if s.CoordinateSystem != nil {
		onGrid = *s.CoordinateSystem == "cartesian2d"
	}
	if !onGrid || s.XAxisIndex < 0 || s.XAxisIndex >= len(axes) {
		return -1
	}
	var a struct {
		GridIndex int `json:"gridIndex"`
	}
	if json.Unmarshal(axes[s.XAxisIndex], &a) != nil || a.GridIndex < 0 {
		return -1
	}
	return a.GridIndex
}

// rawItems is a key's value as a list, each item in its place: a list's
// items, or an object as a list of one; none for anything else.
func rawItems(v json.RawMessage) []json.RawMessage {
	var list []json.RawMessage
	switch {
	case json.Unmarshal(v, &list) == nil:
		return list
	case bytes.HasPrefix(bytes.TrimSpace(v), []byte("{")):
		return []json.RawMessage{v}
	}
	return nil
}

// notDrawn is whether option, drawn with ws, is no chart to hand on: one
// with an error in it, or one that draws nothing.
func notDrawn(ws []report.Warning, option []byte) bool {
	errs, _ := tally(ws)
	return errs > 0 || drawsNothing(ws, option)
}

// verdict is validate's one line on stdout: "ok", "ok, 2 warnings" or
// "not ok, 1 error, 2 warnings". ok is the server's word, errs and
// others are how many warnings are of severity error and how many not,
// and accepted how many --accept took: "ok, 2 accepted".
func verdict(ok bool, errs, others, accepted int) string {
	line := "ok"
	if !ok {
		line = "not ok"
	}
	if errs > 0 {
		line += ", " + count(errs, "error")
	}
	if others > 0 {
		line += ", " + count(others, "warning")
	}
	if accepted > 0 {
		line += ", " + strconv.Itoa(accepted) + " accepted"
	}
	return line
}

// tally is how many warnings are of severity error, and how many of any
// other, those --accept took left out: they are not counted (t298).
func tally(warnings []report.Warning) (errs, others int) {
	for _, w := range warnings {
		switch {
		case w.Accepted:
		case w.Severity == "error":
			errs++
		default:
			others++
		}
	}
	return errs, others
}

// acceptedOf is how many of warnings --accept took.
func acceptedOf(warnings []report.Warning) int {
	n := 0
	for _, w := range warnings {
		if w.Accepted {
			n++
		}
	}
	return n
}

// findings is "1 error and 2 warnings", or the one of them there is.
func findings(errs, others int) string {
	switch {
	case errs > 0 && others > 0:
		return count(errs, "error") + " and " + count(others, "warning")
	case errs > 0:
		return count(errs, "error")
	default:
		return count(others, "warning")
	}
}
