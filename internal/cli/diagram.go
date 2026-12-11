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
	"strings"
	"unicode/utf8"

	"github.com/kmoneil/chartshot-cli/internal/api"
	"github.com/kmoneil/chartshot-cli/internal/exitcode"
	"github.com/kmoneil/chartshot-cli/internal/report"
)

// diagramOptions are what render, validate and url take for a diagram in
// Mermaid beside a chart's: that the input is one whatever its name. The
// text form's width and characters are chartOptions', a chart's too.
type diagramOptions struct {
	// mermaid reads every input as a diagram; without it, a file named
	// .mmd or .mermaid is one.
	mermaid bool
}

// bindMermaid declares --mermaid.
func (o *diagramOptions) bindMermaid(fs *flag.FlagSet) {
	fs.BoolVar(&o.mermaid, "mermaid", false, "read FILE as a diagram in Mermaid, as one named .mmd or .mermaid is read: for stdin, and other names")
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
	}
	return r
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
// the image or the text to dest.
func renderDiagram(ctx context.Context, inv *Invocation, c *api.Client, r api.DiagramRequest, input string, dest destination, strict bool) report.Report {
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
	d := drawing{
		bytes:    a.Bytes(),
		warnings: diagnosticsOf(a.Warnings, input),
		renderMs: a.RenderMs,
		noun:     "diagram",
		hint:     diagramHint,
	}
	d.width, d.height, d.pixelRatio = diagramSize(a, r)
	if dest.format == "txt" {
		d.text = a.Text
	}
	return d.write(inv, dest, file, strict)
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
// from input.
func validateDiagram(ctx context.Context, c *api.Client, r api.DiagramRequest, input string, strict bool) report.Report {
	v, err := c.ValidateDiagram(ctx, r)
	if err != nil {
		return diagramFailure(err, c.BaseURL, input)
	}
	warnings := diagnosticsOf(v.Warnings, input)
	errs, others := tally(warnings)
	rep := report.Report{
		Exit:     exitcode.OK,
		Warnings: warnings,
		Text:     verdict(v.OK, errs, others) + "\n",
	}
	switch {
	case !v.OK:
		rep.Exit = exitcode.MalformedInput
		rep.Error = &report.Error{
			Code:   report.CodeInvalidDiagram,
			Title:  "The diagram has an error in it",
			Detail: "the server found " + findings(errs, others),
			Hint:   "fix the diagram where each error points; it is not drawn while it has one",
		}
	case len(warnings) > 0 && strict:
		rep.Exit = exitcode.StrictRefusal
		rep.Error = &report.Error{
			Code:   report.CodeStrictRefusal,
			Title:  "Warnings under --strict",
			Detail: "the server found " + findings(errs, others),
			Hint:   "fix the diagram where each warning points, or leave out --strict",
		}
	case len(warnings) > 0:
		rep.Exit = exitcode.Warnings
		rep.Aside = diagramHintFor(warnings)
	}
	return rep
}
