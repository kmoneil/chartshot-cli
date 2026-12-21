package cli

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"math"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/kmoneil/chartshot-cli/internal/api"
	"github.com/kmoneil/chartshot-cli/internal/exitcode"
	"github.com/kmoneil/chartshot-cli/internal/report"
)

// diagramOptions are what render, validate and url take for a diagram in
// Mermaid beside a chart's: that the input is one whatever its name, the
// shape to wrap it toward, the page to print it on and its roles'
// legend. The text form's width and characters are chartOptions', a
// chart's too.
type diagramOptions struct {
	// mermaid reads every input as a diagram; without it, a file named
	// .mmd or .mermaid is one.
	mermaid bool
	// shape and page are --shape and --page as given: the server reads
	// them, and refuses what it does not read in its own words.
	shape, page string
	// legend is --legend: a row under a flowchart of each role it names.
	legend bool
	// wrap is --wrap: a long chain wider than -w laid out again to it,
	// in rows, where it was scaled down whole (chartshot/t169, t331).
	wrap bool
	// maxWidth is --max-width: the most width, a diagram wider scaled
	// down to it and one narrower drawn at its own (t443), where -w
	// scaled each to its width, a narrow one up: one -d call does a
	// README's diagrams. nil for none.
	maxWidth *int
}

// bindDiagram declares --mermaid, --shape, --page, --legend, --wrap and
// --max-width.
func (o *diagramOptions) bindDiagram(fs *flag.FlagSet) {
	fs.Func("max-width", "draw a diagram at most `PIXELS` wide: one wider scaled down to it, one narrower at its own width, in place of -w, which scales each to it, a narrow one up; one value for a README's diagrams", func(s string) error {
		n, err := strconv.Atoi(strings.TrimSpace(s))
		if err != nil || n <= 0 {
			return errors.New("want a whole number of pixels, such as 900")
		}
		o.maxWidth = &n
		return nil
	})
	fs.BoolVar(&o.wrap, "wrap", false, "lay a diagram's long chain wider than -w out again to it, in rows, where it is scaled down whole and its text with it: for a narrow column or a phone; needs -w, and --shape wins over it")
	fs.BoolVar(&o.mermaid, "mermaid", false, "read FILE as a diagram in Mermaid, as one named .mmd or .mermaid is read: for stdin, and other names")
	fs.StringVar(&o.shape, "shape", "", "wrap a diagram's long chain into rows or columns toward a shape, its width to its height: `W:H`, as 16:9 for a slide or 11:8.5 for a page on its side, or one number (1.78)")
	fs.StringVar(&o.page, "page", "", "print a diagram on a `PAGE`, at its own size or smaller to fit: letter, legal, tabloid, a3, a4 or a5, each -landscape or -portrait, slide or slide-4:3; or a box, as 6.5x9in or 160x100mm")
	fs.BoolVar(&o.legend, "legend", false, "draw a row under a flowchart of each role it names: the classes external, topic, compute, store and broken (api[API]:::compute)")
}

// imageMistake is what is wrong with --shape, --page, --legend or --wrap
// for the input, drawn or checked as format at width (nil for none), or
// "": each is a diagram's, and one drawn as an image's, where the server
// reads none of them for text and would pass it over without a word; and
// --wrap is to a width, which the server refuses it without.
func (o *diagramOptions) imageMistake(input, format string, width *int) string {
	for _, f := range []struct {
		given bool
		flag  string
		// chart and text are what is said for a chart, and for a diagram
		// as text: what the flag does, and what the input is or does.
		chart, text [2]string
	}{
		{o.shape != "", "--shape", [2]string{"wraps a diagram's long chain", "whose shape is its -w by -h"}, [2]string{"wraps a diagram drawn as an image", "fitted to --cols"}},
		{o.page != "", "--page", [2]string{"prints a diagram on a page", "whose size is its -w by -h"}, [2]string{"prints a diagram drawn as an image", "fitted to --cols"}},
		{o.legend, "--legend", [2]string{"draws a row under a flowchart of its roles", "whose legend is its option's"}, [2]string{"draws a row under a diagram drawn as an image", "drawn without one"}},
		{o.wrap, "--wrap", [2]string{"lays a diagram's long chain out to -w", "laid out at its -w by -h"}, [2]string{"lays a diagram drawn as an image out to -w", "fitted to --cols"}},
		{o.maxWidth != nil, "--max-width", [2]string{"draws a diagram at most so wide", "whose width is its -w"}, [2]string{"draws a diagram drawn as an image at most so wide", "fitted to --cols"}},
	} {
		switch {
		case !f.given:
		case !o.isDiagram(input):
			return fmt.Sprintf("%s %s, and %s is a chart, %s", f.flag, f.chart[0], shownInput(input), f.chart[1])
		case format == "txt":
			return fmt.Sprintf("%s %s, and %s as text is %s: leave out %s, or --txt", f.flag, f.text[0], shownInput(input), f.text[1], f.flag)
		}
	}
	switch {
	case o.maxWidth != nil && width != nil:
		// The server refuses the two together.
		return "--max-width draws a diagram at most so wide, at its own width where it is narrower, and -w scales it to a width: give one"
	case o.wrap && width == nil && o.maxWidth == nil:
		return "--wrap lays a long chain out again to a width, and no -w is given: give -w with it, the width the diagram is shown at, or --max-width"
	}
	return ""
}

// isDiagram is whether the input is a diagram in Mermaid and not a
// chart's option: --mermaid says so, or the file's name does.
func (o *diagramOptions) isDiagram(input string) bool {
	if o.mermaid {
		return true
	}
	switch strings.ToLower(filepath.Ext(input)) {
	case ".mmd", ".mermaid":
		return true
	}
	return false
}

// chartOnlyOptions is what is wrong with a chart's options given for a
// diagram, or "": its height follows its width, and its colours are its
// theme's.
func chartOnlyOptions(input string, chart *chartOptions) string {
	switch {
	case chart.height.v != nil:
		return fmt.Sprintf("-h sets a chart's height, and %s is a diagram, whose height follows its width: give -w alone", shownInput(input))
	case chart.locale != "":
		return fmt.Sprintf("--locale is the language of a chart's axis numbers, and %s is a diagram, whose words are its own", shownInput(input))
	case chart.timeZone != "":
		return fmt.Sprintf("--tz is the clock a chart's time axis is labelled on, and %s is a diagram, which has none", shownInput(input))
	case chart.checkColors:
		return fmt.Sprintf("--check-colors reads a chart's colours, and %s is a diagram, whose colours are its theme's", shownInput(input))
	case chart.style != "":
		return fmt.Sprintf("--style is laid under a chart's option, and %s is a diagram, whose look is its --theme", shownInput(input))
	case len(chart.sets) > 0:
		return fmt.Sprintf("--set puts a key into a chart's option, and %s is a diagram, whose source is its own", shownInput(input))
	}
	return ""
}

// shownInput is an input as a message names it: the file, or stdin.
func shownInput(input string) string {
	if input == "-" {
		return "stdin"
	}
	return input
}

// request is the diagram to send: source, the Mermaid as read,
// and format, "png", "svg", "txt" or "" for none.
func (o *diagramOptions) request(chart *chartOptions, source []byte, format string) api.DiagramRequest {
	r := api.DiagramRequest{
		Source:     source,
		Format:     format,
		Width:      chart.width.v,
		PixelRatio: chart.dpr.v,
		Theme:      chart.theme,
		Background: chart.bg,
	}
	if format == "txt" {
		r.Columns, r.ASCII = chart.cols.v, chart.ascii
	} else {
		r.Shape, r.Page, r.Legend, r.Wrap = o.shape, o.page, o.legend, o.wrap
		if r.Width == nil {
			// --narrow's width, or --same-text's, is one, and the server
			// refuses the two together.
			r.MaxWidth = o.maxWidth
		}
	}
	return r
}

// noteMessages is what the server says of a diagram that is nothing to
// fix, in its words: the shape it was wrapped to as asked, "wrapped into
// 4 rows: drawn 1.25 to 1, where 1.78 to 1 was asked" (W0132). The
// server sends these as notes beside its warnings, and counts none of
// them (chartshot/t154): a diagram given a shape exits 0 and is written
// under --strict. Before, it sent the wrap among the warnings, and this
// command took it out of them by its code. A diagram left whole where a
// shape was asked (W0133) is a warning.
func noteMessages(notes []api.Warning) []string {
	said := make([]string, len(notes))
	for i, n := range notes {
		said[i] = n.Message
	}
	return said
}

// noteLines is the server's notes on a diagram as the MCP tools write
// them, a line each after their own: "note: wrapped into 4 rows: ...
// (W0132)", as the server's tools write them.
func noteLines(notes []api.Warning) string {
	var b strings.Builder
	for _, n := range notes {
		b.WriteString("note: " + n.Message)
		if n.Code != "" {
			b.WriteString(" (" + n.Code + ")")
		}
		b.WriteString("\n")
	}
	return b.String()
}

// serverNoted is rep with what the server said of a diagram that is
// nothing to fix as notes of command's, each naming its input: lines on
// stderr, and --json's notes.
func serverNoted(rep report.Report, command, input string, said []string) report.Report {
	notes := make([]string, len(said))
	for i, s := range said {
		notes[i] = shownInput(input) + ": " + s
	}
	return noted(rep, command, notes)
}

// readSource reads a diagram's source from the file name, or from stdin
// when name is "-", and checks that it is text, which is all that is
// checked here: the rest is the server's to find. A report is returned in
// place of the source when it cannot be read (exit 2) or is not text
// (exit 3), and then nothing has been sent.
func readSource(ctx context.Context, inv *Invocation, name string) ([]byte, *report.Report) {
	data, rep := readInput(ctx, inv, name, "diagram")
	if rep != nil {
		return nil, rep
	}
	data = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))
	shown := shownInput(name)
	e := &report.Error{
		Code:  report.CodeInvalidDiagram,
		Title: "The diagram is not text",
		Hint:  "nothing was sent to the server",
	}
	switch {
	case len(bytes.TrimSpace(data)) == 0:
		e.Title = "The diagram is empty"
		e.Detail = shown + " is empty"
	case bytes.HasPrefix(data, []byte("\xff\xfe")) || bytes.HasPrefix(data, []byte("\xfe\xff")):
		e.Detail = shown + " is UTF-16 text"
		e.Hint = "save it as UTF-8; nothing was sent to the server"
	case !utf8.Valid(data):
		e.Detail = shown + " is not UTF-8 text"
	default:
		return data, nil
	}
	return nil, &report.Report{Exit: exitcode.MalformedInput, Error: e}
}

// looksLikeMermaid is whether text that is not JSON opens as a diagram
// does: with a word (its type), a comment (%%) or front matter (---).
func looksLikeMermaid(data []byte) bool {
	text := bytes.TrimLeft(data, " \t\r\n")
	if bytes.HasPrefix(text, []byte("%%")) || bytes.HasPrefix(text, []byte("---")) {
		return true
	}
	n := 0
	for n < len(text) && (text[n] == '-' || 'a' <= text[n]|0x20 && text[n]|0x20 <= 'z' || n > 0 && '0' <= text[n] && text[n] <= '9') {
		n++
	}
	if n < 3 || text[0] == '-' {
		return false
	}
	switch string(text[:n]) {
	case "true", "false", "null", "NaN", "Infinity":
		return false
	}
	return n == len(text) || text[n] == ' ' || text[n] == '\t' || text[n] == '\r' || text[n] == '\n'
}

// mermaidHint is what to do with an input that is not JSON and looks
// like a diagram.
const mermaidHint = "if it is a diagram in Mermaid, name the file .mmd or give --mermaid; nothing was sent to the server"

// diagramHint follows the warnings of a diagram that was checked or
// drawn with them, as warningsHint follows a chart's.
const diagramHint = "the diagram draws, but not as asked where each warning points; fix each there\n"

// diagramHintFor is diagramHint, or for warnings of the whole diagram,
// at no line in it (its text too wide for --cols, t212), a hint that
// does not send the reader looking for a place.
func diagramHintFor(ws []report.Warning) string {
	if slices.ContainsFunc(ws, func(w report.Warning) bool { return w.Line > 0 }) {
		return diagramHint
	}
	return "the diagram draws, but not as asked: each warning says how\n"
}

// diagnosticsOf is the server's findings in a diagram as the report
// carries them, each naming the file it was read from.
func diagnosticsOf(ws []api.Warning, input string) []report.Warning {
	out := make([]report.Warning, len(ws))
	for i, w := range ws {
		out[i] = report.Warning{
			Severity: w.Severity, Path: w.Path, Message: w.Message,
			Line: w.Line, Column: w.Column, Code: w.Code,
			File: shownInput(input),
		}
	}
	return out
}

// diagramFailure is failure for a diagram's request: a diagram with an
// error in it is refused with where each is, and the report carries
// them as its warnings, a line each.
func diagramFailure(err error, baseURL, input string) report.Report {
	return diagramFailureIn(err, baseURL, input, "--dpr", "-w")
}

// diagramTooLarge is the hint for a diagram's source past its plan's
// size: no command cuts one, as thin cuts an option.
const diagramTooLarge = "split it into smaller diagrams, or leave out what a reader can do without"

// offeredFit is what the server offers a diagram past the canvas: "a
// pixel ratio of 2.42 fits", or "a width (w) of 410 fits at this ratio",
// in its own names, w its link's parameter.
var offeredFit = regexp.MustCompile(`; a (pixel ratio|width \(w\)) of ([0-9.]+) fits( at this ratio)?$`)

// diagramFailureIn is diagramFailure with what a refusal offers named as
// the caller takes it: --dpr 2.42 and -w 410 on the command line, and
// pixelRatio and width to a tool (t237: "a width (w) of 1464" named
// neither).
func diagramFailureIn(err error, baseURL, input, ratio, width string) report.Report {
	rep := failure(err, baseURL)
	if rep.Error != nil && rep.Error.Code == "option_too_large" {
		// The server titles a diagram past its size as one, where it
		// called it an option (t238); what to do about it is said here.
		rep.Error.Hint = diagramTooLarge
	}
	if rep.Error != nil {
		rep.Error.Detail = offeredFit.ReplaceAllStringFunc(rep.Error.Detail, func(s string) string {
			m := offeredFit.FindStringSubmatch(s)
			if m[1] == "pixel ratio" {
				return "; " + ratio + " " + m[2] + " fits"
			}
			return "; " + width + " " + m[2] + " fits at this " + ratio
		})
	}
	var p *api.Problem
	if errors.As(err, &p) && len(p.Warnings) > 0 {
		rep.Warnings = diagnosticsOf(p.Warnings, input)
		if rep.Error != nil && rep.Error.Hint == "" {
			rep.Error.Hint = "fix the diagram where each error points; it is not drawn while it has one"
		}
	}
	return rep
}

// renderDiagram asks the server to draw r, read from input, and writes
// the image or the text to dest. twin opens what it says of the drawing,
// for --dark's and --narrow's (batch.twinSaid), or is "".
func renderDiagram(ctx context.Context, inv *Invocation, c *api.Client, r api.DiagramRequest, input string, dest destination, j judging, twin string) report.Report {
	file, bad := openDestination(dest)
	if bad != nil {
		return *bad
	}
	if file != nil {
		defer file.discard()
	}
	a, err := c.RenderDiagram(ctx, r)
	if err != nil {
		return diagramFailure(err, c.BaseURL, input)
	}
	if a.Format() != dest.format {
		return failure(&api.TransportError{Status: 200, Detail: fmt.Sprintf(
			"asked for %s, and the server's answer is %s", formatName(dest.format), formatName(a.Format()))}, c.BaseURL)
	}
	warnings := diagnosticsOf(a.Warnings, input)
	d := drawing{
		bytes:    a.Bytes(),
		warnings: warnings,
		renderMs: a.RenderMs,
		noun:     "diagram",
		// A diagram left whole where a shape was asked (W0133) is at no
		// line of it, as a text too wide for --cols is.
		hint:  diagramHintFor(warnings) + wrapHint(r, warnings) + moveHint(warnings, "chartshot validate"),
		label: diagramAlt(r.Source, a.Description),
	}
	d.width, d.height, d.pixelRatio = diagramSize(a, r)
	if dest.format == "txt" {
		d.text = a.Text
	}
	if a.Printed != nil {
		p := report.Printed(*a.Printed)
		d.printed = &p
		dest = dest.onPage(*a.Printed, d.width)
	}
	d.smallestText, d.description = a.SmallestText, a.Description
	rep := d.write(inv, dest, file, j)
	said := noteMessages(a.Notes)
	if rep.Error == nil {
		// How small its words show, said of every image: getting five
		// diagrams readable at 900 wide was most of the work when --page
		// was the only way to learn a size (t329).
		if a.SmallestText != nil {
			said = append(said, "its smallest text shows at "+smallestSaid(*a.SmallestText))
		}
		if a.Printed != nil {
			said = append(said, printedSaid(*a.Printed))
		}
	}
	for i := range said {
		// --dark's and --narrow's would read as the first's said again.
		said[i] = twin + said[i]
	}
	return serverNoted(rep, inv.Command.Name, input, said)
}

// smallestSaid is the size a diagram's smallest text shows at, in the
// words of the server's own tool: 9.1 CSS pixels.
func smallestSaid(px float64) string {
	return strconv.FormatFloat(px, 'f', -1, 64) + " CSS pixels"
}

// printedSaid is the size a diagram given a page prints at, in the words
// of the server's own tool: printed at 468 by 263.3 pt (62% of its size),
// its smallest text 7.4 pt.
func printedSaid(p api.Printed) string {
	pt := func(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }
	return fmt.Sprintf("printed at %s by %s pt (%s%% of its size), its smallest text %s pt", pt(p.Width), pt(p.Height), pt(p.Percent), pt(p.SmallestText))
}

// diagramSize is a drawn diagram's size as a chart's is reported: its
// width and height in CSS pixels and the pixel ratio they were drawn
// at. The server's own when it says, else worked back from the PNG's
// pixels and the ratio asked for; 0, 0 and 0 for an SVG or a text.
func diagramSize(a *api.DiagramAnswer, r api.DiagramRequest) (width, height int, ratio float64) {
	if a.Width > 0 && a.Height > 0 {
		return a.Width, a.Height, max(a.PixelRatio, 1)
	}
	w, h := a.Size()
	if w == 0 || h == 0 {
		return 0, 0, 0
	}
	ratio = 1
	if r.PixelRatio != nil && *r.PixelRatio >= 1 {
		ratio = *r.PixelRatio
	}
	return int(math.Round(float64(w) / ratio)), int(math.Round(float64(h) / ratio)), ratio
}

// formatName is a format as a message names it.
func formatName(format string) string {
	switch format {
	case "txt":
		return "text"
	case "ansi":
		return "text in colour"
	case "":
		return "none it knows"
	}
	return strings.ToUpper(format)
}

// validateDiagram asks the server what is wrong with the diagram r, read
// from input, for command: what it says of a wrap done as --shape asked
// is a note of command's and no warning (noteMessages).
func validateDiagram(ctx context.Context, c *api.Client, r api.DiagramRequest, command, input string, j judging) report.Report {
	v, err := c.ValidateDiagram(ctx, r)
	if err != nil {
		return diagramFailure(err, c.BaseURL, input)
	}
	warnings := diagnosticsOf(v.Warnings, input)
	j.accept.weigh(warnings)
	rep := checkedDiagram(v.OK, warnings, j.strict)
	rep.Description = v.Description
	if rep.Aside != "" {
		rep.Aside += wrapHint(r, warnings)
	}
	return serverNoted(rep, command, input, noteMessages(v.Notes))
}

// wrapHint is a line under the warnings of a diagram drawn or checked at
// a width without --wrap, where one says its text is shown small there
// (W0135): the server's words name a long chain wrapped to the width,
// and this is the flag that asks for it (t331).
func wrapHint(r api.DiagramRequest, ws []report.Warning) string {
	if r.Wrap || r.Width == nil || !slices.ContainsFunc(ws, func(w report.Warning) bool { return w.Code == "W0135" }) {
		return ""
	}
	return "--wrap lays a long chain out again to -w, in rows, where it is scaled down whole\n"
}

// moveHint is a line under the warnings of diagrams drawn, where an edge
// passes behind a node (W0126) or a label (W0136): the server looks for
// the line of the text whose move clears one when it checks a diagram,
// not when it draws it, and then said only that another order may (t460).
// checker is what checks one: the command, or chartshot mcp's tool.
func moveHint(ws []report.Warning, checker string) string {
	if !slices.ContainsFunc(ws, func(w report.Warning) bool {
		return !w.Accepted && (w.Code == "W0126" || w.Code == "W0136")
	}) {
		return ""
	}
	return checker + " names the line of the diagram to move, where moving one clears a warning\n"
}

// checkedDiagram is validate's report of a diagram the server checked:
// ok is its word, and warnings what it found.
func checkedDiagram(ok bool, warnings []report.Warning, strict bool) report.Report {
	errs, others := tally(warnings)
	rep := report.Report{
		Exit:     exitcode.OK,
		Warnings: warnings,
		Text:     verdict(ok, errs, others, acceptedOf(warnings)) + "\n",
	}
	switch {
	case !ok:
		rep.Exit = exitcode.MalformedInput
		rep.Error = &report.Error{
			Code:   report.CodeInvalidDiagram,
			Title:  "The diagram has an error in it",
			Detail: "the server found " + findings(errs, others),
			Hint:   "fix the diagram where each error points; it is not drawn while it has one",
		}
	case errs+others > 0 && strict:
		rep.Exit = exitcode.StrictRefusal
		rep.Error = &report.Error{
			Code:   report.CodeStrictRefusal,
			Title:  "Warnings under --strict",
			Detail: "the server found " + findings(errs, others),
			Hint:   "fix the diagram where each warning points, or leave out --strict",
		}
	case errs+others > 0:
		rep.Exit = exitcode.Warnings
		rep.Aside = diagramHintFor(warnings)
	}
	return rep
}
