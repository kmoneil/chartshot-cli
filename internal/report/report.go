// Package report writes what a command has to say.
//
// A command builds one Report and returns it; Write puts it out, once, at
// the end. With --json that is one JSON object on stdout and nothing on
// stderr. Without it, the result goes to stdout (a path, a link, an option)
// and each warning and the error go to stderr, a line each.
//
// The JSON object is a public interface. Its shape is versioned by its first
// field, "chartshot": a field may be added under the same number, and none
// is renamed, removed or given a new meaning without the number going up.
package report

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/kmoneil/chartshot-cli/internal/exitcode"
)

// Schema is the version of the --json object.
const Schema = 1

// Report is everything one run has to say.
//
// The first seven fields are in every --json object, from every command.
// The fields after them belong to one command each and are absent elsewhere.
type Report struct {
	Schema  int           `json:"chartshot"`
	Command string        `json:"command"`
	Exit    exitcode.Code `json:"exit"`
	// Outputs is each file written: empty when none was, never null.
	Outputs []Output `json:"outputs"`
	// Warnings is what the renderer found in the option, or in each of a
	// render's several, where each names its input; csv's are the columns
	// it left out, each Path a column's name. Never null.
	Warnings []Warning `json:"warnings"`
	// RenderMs is how long the server took to draw, the sum of each draw
	// for several, null when nothing was drawn.
	RenderMs *int64 `json:"renderMs"`
	// Error is why the run failed, null when it did not.
	Error *Error `json:"error"`

	// Build is `version`'s answer.
	Build *Build `json:"build,omitempty"`
	// Newer is a release of chartshot newer than this one, as the server
	// last named it, on any command's report: absent when this one is
	// current, is no release, or no server has named one (t252).
	Newer *Newer `json:"newer,omitempty"`
	// Commands and Exits are `help`'s: the command table, and with no
	// command named, the exit statuses.
	Commands []Command `json:"commands,omitempty"`
	Exits    []Exit    `json:"exits,omitempty"`
	// URL is `url`'s link, and Markdown or HTML the form of it asked for.
	URL      string `json:"url,omitempty"`
	Markdown string `json:"markdown,omitempty"`
	HTML     string `json:"html,omitempty"`
	// DarkURL is the link `url --dark` pairs with URL, for a dark page.
	DarkURL string `json:"darkUrl,omitempty"`
	// Description is validate's and url's: the server's words for what
	// the option or diagram checked draws, as an output's is a render's.
	Description string `json:"description,omitempty"`
	// Examples is `examples`'s list, or the one example asked for, and
	// Option that one's option.
	Examples []Example       `json:"examples,omitempty"`
	Option   json.RawMessage `json:"option,omitempty"`
	// Source is the one example's when it is a diagram: its Mermaid.
	Source string `json:"source,omitempty"`
	// Diagram is render's, a diagram drawn as text to stdout: the text;
	// and Chart a chart's.
	Diagram string `json:"diagram,omitempty"`
	Chart   string `json:"chart,omitempty"`
	// Capabilities is the server's answer to GET /v1/capabilities, as it
	// came.
	Capabilities json.RawMessage `json:"capabilities,omitempty"`
	// Keys is capabilities --keys': the server's answer to GET
	// /v1/capabilities/keys, the keys one object reads, as it came.
	Keys json.RawMessage `json:"keys,omitempty"`
	// Guide is the part of the guide `skill` printed, and Installed the
	// path `skill --install` wrote.
	Guide     string `json:"guide,omitempty"`
	Installed string `json:"installed,omitempty"`
	// Inputs is a render of several's: a row for each input, in the
	// order given.
	Inputs []Input `json:"inputs,omitempty"`
	// Sheet is render --sheet's page of the images, its path.
	Sheet string `json:"sheet,omitempty"`
	// Notes are csv's: what it read and drew as what, then each note on
	// how the chart will read, as stderr says them without --json; and
	// --style's, of the keys a chart keeps.
	Notes []string `json:"notes,omitempty"`
	// Settings are csv's and thin's where what they write is the server's
	// body: its fields beside the option, which Option holds alone.
	Settings json.RawMessage `json:"settings,omitempty"`
	// Columns is csv --columns': each column of the file as csv reads it.
	Columns []Column `json:"columns,omitempty"`
	// Table is csv --print's: what the chart would draw, as rows.
	Table *Table `json:"table,omitempty"`

	// Label is what a page says of a render's image, under --html.
	Label Label `json:"-"`

	// Text is what stdout carries without --json, written as it stands.
	Text string `json:"-"`
	// Files are what csv -d is to write in place of Text, a file a
	// column: each one's name and what it holds.
	Files []File `json:"-"`
	// Aside is written to stderr without --json, as it stands, in place of
	// the error's own lines.
	Aside string `json:"-"`
	// Ahead is written to stderr without --json before all else: what
	// was done to the input before it was sent (--style's notes).
	Ahead string `json:"-"`
	// Notice is written to stderr without --json after all else but the
	// stack: the line that says a newer chartshot is out, at most once a
	// day.
	Notice string `json:"-"`
	// Stack is where chartshot failed of itself (CodeInternal), for a bug
	// report: written to stderr without --json, last, and never in the
	// object.
	Stack string `json:"-"`
}

// Column is one of a CSV's columns as csv reads it (csv --columns).
type Column struct {
	Name string `json:"name"`
	// Reads is what it holds: dates, time (months, years, quarters or
	// times of day, kept as labels), numbers, answers (on a scale csv
	// knows), labels, mixed (numbers or dates, and cells that are not),
	// or empty.
	Reads string `json:"reads"`
	// Said is the rest of its line: its range, unit, names or scale.
	Said string `json:"said"`
	// Blank is its cells with nothing in them.
	Blank int `json:"blank"`
}

// Table is what a chart csv made draws, as csv --print says it: a row
// for each place along x, a value a column (null for none), and a
// summary of each column.
type Table struct {
	X       string         `json:"x"`
	Columns []string       `json:"columns"`
	Rows    []TableRow     `json:"rows"`
	Summary []TableSummary `json:"summary"`
}

// TableRow is one place along x and each column's number there.
type TableRow struct {
	X      string         `json:"x"`
	Values []*json.Number `json:"values"`
}

// TableSummary is what one column holds: how many numbers, the least
// and the largest and where along x, their sum and mean, and the first
// and the last. All but N are absent of a column with no number, and Sum
// and Mean where they are past the largest number JSON readers hold.
type TableSummary struct {
	Column string       `json:"column"`
	N      int          `json:"n"`
	Min    *json.Number `json:"min,omitempty"`
	MinAt  string       `json:"minAt,omitempty"`
	Max    *json.Number `json:"max,omitempty"`
	MaxAt  string       `json:"maxAt,omitempty"`
	Sum    *json.Number `json:"sum,omitempty"`
	Mean   *json.Number `json:"mean,omitempty"`
	First  *json.Number `json:"first,omitempty"`
	Last   *json.Number `json:"last,omitempty"`
}

// File is one of several files a command is to write into a directory.
type File struct {
	Name, Text string
}

// Output is one file a command wrote.
type Output struct {
	// Input is the option it was drawn from, in a render of several.
	Input      string  `json:"input,omitempty"`
	Path       string  `json:"path"`
	Format     string  `json:"format"`
	Bytes      int64   `json:"bytes"`
	Width      int     `json:"width"`
	Height     int     `json:"height"`
	PixelRatio float64 `json:"pixelRatio"`
	// Columns and Rows are a chart's size as text.
	Columns int `json:"columns,omitempty"`
	Rows    int `json:"rows,omitempty"`
	// SmallestText is the size a diagram's smallest text shows at, in
	// CSS pixels, as the server says it (t329).
	SmallestText *float64 `json:"smallestText,omitempty"`
	// Printed is the size a diagram given a page prints at.
	Printed *Printed `json:"printed,omitempty"`
	// Description is the server's words for what was drawn, which an
	// image's alt text is made from (t327); absent where it said none.
	Description string `json:"description,omitempty"`
}

// Label is what a page says of an image, from the option or the diagram
// that was sent for it: its alternative text; and in a table of several,
// the name of its row, "" for its file's, and the heading of its column.
type Label struct {
	Alt, Row, Heading string
}

// Printed is the size a diagram prints at on the page asked, in points,
// as the server says it: its width and height, how much of its own size
// that is, in percent, and the size its smallest text prints at.
type Printed struct {
	Width        float64 `json:"width"`
	Height       float64 `json:"height"`
	Percent      float64 `json:"percent"`
	SmallestText float64 `json:"smallestText"`
}

// Warning is one thing the renderer found: in a chart's option, at its
// path in the JSON; in a diagram, at its line and column in the source.
// The fields after Input are the server's own.
type Warning struct {
	// Input is the option it was found in, in a render of several.
	Input    string `json:"input,omitempty"`
	Severity string `json:"severity"`
	Path     string `json:"path"`
	// Series is the name of the series Path is in, which series[10] alone
	// left to be counted out; absent where it has none (t464).
	Series  string `json:"series,omitempty"`
	Message string `json:"message"`
	// Line and Column are where in a diagram's source, from 1, and Code
	// the kind of finding: a diagram's ("E0100"), and a chart's
	// ("W1001") from a server since chartshot/t166.
	Line   int    `json:"line,omitempty"`
	Column int    `json:"column,omitempty"`
	Code   string `json:"code,omitempty"`
	// Accepted is whether --accept took it as known (t298): still
	// reported, and not counted for exit 4 or --strict.
	Accepted bool `json:"accepted,omitempty"`
	// File is the diagram's file as it was given, for its line on stderr.
	File string `json:"-"`
}

// Input is one input of a render of several: what became of it.
type Input struct {
	// Input is the option's file, as it was given.
	Input string `json:"input"`
	// Result is one of the Result constants.
	Result string `json:"result"`
	// Exit is this input's exit status, as if it had been drawn alone;
	// for one not asked for, the exit of the failure that stopped the run.
	Exit exitcode.Code `json:"exit"`
	// Output is the image's file: written (drawn), or there and not
	// drawn again (unchanged), "" otherwise.
	Output string `json:"output"`
	// Why is why an unchanged one was not drawn again: what is sent is
	// as it was when it was drawn, or, with no record of that, its image
	// is newer than it. "" for any other.
	Why string `json:"why,omitempty"`
	// Warnings is what the server found in this option. Never null.
	Warnings []Warning `json:"warnings"`
	// Error is why it was not drawn, null when it was.
	Error *Error `json:"error"`
	// Twin is the image file of a drawing of the input after its first,
	// --dark's or --narrow's, "" for the first. Its lines on stderr name
	// it beside the input, which the first's name too: a dark image
	// refused read as the input failing (t354).
	Twin string `json:"-"`
}

// Named is the input as stderr names it: its file, and the image of a
// drawing after the first, "sales.json (img/sales-dark.png)".
func (in Input) Named() string {
	if in.Twin == "" {
		return in.Input
	}
	return in.Input + " (" + in.Twin + ")"
}

// The results of an Input.
const (
	// ResultDrawn: the image was written, with or without warnings.
	ResultDrawn = "drawn"
	// ResultUnchanged: --changed, and what would be sent for the image is
	// what drew it, or with no record of that it is newer than its input,
	// so it was not asked for again.
	ResultUnchanged = "unchanged"
	// UnchangedSent and UnchangedNewer are an unchanged one's Why.
	UnchangedSent  = "sent as when drawn"
	UnchangedNewer = "newer by file time"
	// ResultFailed: asked for, or read, and not drawn.
	ResultFailed = "failed"
	// ResultNotAsked: the run stopped before it came to this one.
	ResultNotAsked = "not_asked"
	// ResultChecked: a validate of several, and the server answered
	// what is wrong with it, an error in it or nothing: its exit says
	// which.
	ResultChecked = "checked"
)

// Error is why a run failed: the server's problem document, or the same
// shape made here for what never reached the server.
type Error struct {
	// Code is stable and is what to branch on: the server's (bad_parameter,
	// rate_limited) or one of this program's own (the Code constants).
	Code string `json:"code"`
	// Title is the kind of failure in a few words.
	Title string `json:"title"`
	// Detail is this failure in a sentence.
	Detail string `json:"detail"`
	// Hint is what to do next, "" when there is nothing to add.
	Hint string `json:"hint"`
	// Status is the HTTP status, 0 when no answer came from the server.
	Status int `json:"status"`
	// RetryAfter is the seconds to wait before asking again, 0 for none.
	RetryAfter int `json:"retryAfter"`
	// Docs is the page that explains the code, "" when there is none.
	Docs string `json:"docs"`
	// RequestID is the server's name for the request, to give with a bug.
	RequestID string `json:"requestId"`
}

// The codes of errors made here, for what never reached the server. A local
// check that finds what the server would have found uses the server's code
// (invalid_json), so one code has one meaning.
const (
	CodeUsage            = "usage"
	CodeUnreadableInput  = "unreadable_input"
	CodeUnwritableOutput = "unwritable_output"
	CodeInvalidJSON      = "invalid_json"
	// CodeInvalidCSV: the CSV given to `chartshot csv` is not a table of columns, or a
	// column to draw holds something other than numbers.
	CodeInvalidCSV = "invalid_csv"
	// CodeInvalidOption: the option is JSON, and the server found a warning
	// of severity error in it (validate's "ok": false).
	CodeInvalidOption = "invalid_option"
	// CodeInvalidDiagram: the diagram has an error in it, and is not
	// drawn. The server's code, for what it or a check here found.
	CodeInvalidDiagram = "invalid_diagram"
	CodeStrictRefusal  = "strict_refusal"
	// CodeLinkTooLong: the option is too large to go in a link that the
	// server would read whole.
	CodeLinkTooLong = "link_too_long"
	// CodeNetwork: nothing came back from the server.
	CodeNetwork = "network"
	// CodeBadAnswer: something came back, and it was not the server's
	// answer (a proxy's error page, a redirect).
	CodeBadAnswer = "bad_answer"
	// CodeNotAsked: a render of several stopped before this input, at a
	// failure every input after it would have met too (the day's charts
	// spent, a key refused, the server out of reach) or at --fail-fast.
	CodeNotAsked = "not_asked"
	// CodeInterrupted: an interrupt (Ctrl-C) or SIGTERM stopped the run
	// before it was done. Its exit is 9: the same call may work again.
	CodeInterrupted = "interrupted"
	// CodeInternal: chartshot failed of itself, a bug, and not because of
	// what it was given or what the server said. Its exit is 9, never 2.
	CodeInternal = "internal"
)

// Build is which chartshot ran.
type Build struct {
	Version  string `json:"version"`
	Commit   string `json:"commit"`
	Modified bool   `json:"modified"`
	Go       string `json:"go"`
	OS       string `json:"os"`
	Arch     string `json:"arch"`
}

// Newer is a newer release of chartshot than the one that ran.
type Newer struct {
	// Version is the release: "0.4.1".
	Version string `json:"version"`
	// Upgrade is how to upgrade to it: the command for the way this one
	// was installed (brew upgrade chartshot), or the page to download it
	// from.
	Upgrade string `json:"upgrade"`
}

// Command is one command as `help --json` gives it.
type Command struct {
	Name    string `json:"name"`
	Summary string `json:"summary"`
	Usage   string `json:"usage"`
	Help    string `json:"help"`
	// More is what a long help says after its options, when it has it.
	More    string   `json:"more,omitempty"`
	Options []Option `json:"options"`
}

// Option is one option of a command. Value is what follows it ("FILE"), ""
// for an option that stands alone.
type Option struct {
	Name  string `json:"name"`
	Value string `json:"value"`
	Help  string `json:"help"`
	// Aliases are the option's other names, each the same option:
	// --width for -w.
	Aliases []string `json:"aliases,omitempty"`
}

// Example is one example chart as `examples --json` gives it.
type Example struct {
	Slug string `json:"slug"`
	Name string `json:"name"`
	// Kind is "chart" or "diagram".
	Kind    string `json:"kind"`
	Type    string `json:"type"`
	Family  string `json:"family"`
	About   string `json:"about"`
	Of      string `json:"of"`
	Variant string `json:"variant"`
	Width   int    `json:"width"`
	Height  int    `json:"height"`
	// Shows is what it shows: comparison, time, whole, relationship,
	// flow, structure, distribution; empty for none said.
	Shows []string `json:"shows"`
}

// Exit is one exit status as `help --json` gives it.
type Exit struct {
	Exit        int    `json:"exit"`
	Name        string `json:"name"`
	Description string `json:"description"`
}

// Usage is the report of a command called wrongly. hint says where the
// right way is written.
func Usage(detail, hint string) Report {
	return Report{
		Exit: exitcode.Usage,
		Error: &Error{
			Code:   CodeUsage,
			Title:  "The command was called wrongly",
			Detail: detail,
			Hint:   hint,
		},
	}
}

// Write puts a report out: as one JSON object on stdout when asJSON, and
// otherwise as text, the result on stdout and the rest on stderr. It
// returns the exit it reported, which is the report's unless the object
// could not be written.
//
// Where stdout does not take it, what was asked for is lost, and the exit
// is 2 whatever the run came to: on a full disk an option of 0 bytes was
// exit 0, and a build took it for a chart (t527). stderr says so under
// --json too, as there is no object to say it in. A pipe whose reader has
// gone (head) ends the process before this, by its signal.
func Write(stdout, stderr io.Writer, asJSON bool, r Report) exitcode.Code {
	exit, err := r.Exit, error(nil)
	if asJSON {
		exit, err = writeJSON(stdout, r)
	} else {
		err = writeText(stdout, stderr, r)
	}
	if err == nil {
		return exit
	}
	var pe *fs.PathError
	if errors.As(err, &pe) {
		err = pe.Err
	}
	_, _ = io.WriteString(said{stderr}, errorLines(r.Command, &Error{
		Code:   CodeUnwritableOutput,
		Title:  "The output could not be written",
		Detail: "stdout could not be written: " + err.Error(),
	}))
	return exitcode.File
}

func writeJSON(w io.Writer, r Report) (exitcode.Code, error) {
	r.Schema = Schema
	if r.Outputs == nil {
		r.Outputs = []Output{}
	}
	if r.Warnings == nil {
		r.Warnings = []Warning{}
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	// Messages quote the option ("'<b>' is not a colour"); leave < > & as
	// they are instead of as <, since nothing here is HTML.
	enc.SetEscapeHTML(false)
	if err := enc.Encode(r); err != nil {
		// Encode checks a json.RawMessage (Option, Capabilities) again and
		// refuses a float that is NaN or infinite. Each is checked before
		// it is put here, so this should not happen; if it does, say so in
		// the same shape, and with an error, never the exit of work done.
		exit := r.Exit
		if exit == exitcode.OK || exit == exitcode.Warnings {
			exit = exitcode.Unavailable
		}
		_, err = fmt.Fprintf(w, `{"chartshot":%d,"command":%q,"exit":%d,"outputs":[],"warnings":[],"renderMs":null,"error":{"code":%q,"title":"The report could not be written","detail":%q,"hint":"","status":0,"retryAfter":0,"docs":"","requestId":""}}`+"\n",
			Schema, r.Command, exit.Int(), CodeInternal, err.Error())
		return exit, err
	}
	_, err := w.Write(buf.Bytes())
	return r.Exit, err
}

// writeText is Write without --json. The error is stdout's, and the rest
// is said on stderr all the same.
func writeText(stdout, stderr io.Writer, r Report) (err error) {
	stderr = said{stderr}
	if r.Text != "" {
		_, err = io.WriteString(stdout, r.Text)
	}
	_, _ = io.WriteString(stderr, Lines(r.Ahead))
	for _, line := range WarningLines(r.Warnings) {
		fmt.Fprintln(stderr, line)
	}
	switch {
	case len(r.Inputs) > 0:
		// Several: each input's error under its name, then one line
		// that counts them. The top error is the first of these, and is
		// not said twice; when none failed, it is the run's own (the
		// sheet not written, t95), and said here.
		said := false
		for _, in := range r.Inputs {
			if in.Error != nil {
				_, _ = io.WriteString(stderr, errorLines(r.Command+" "+in.Named(), in.Error))
				said = true
			}
		}
		if !said && r.Error != nil {
			_, _ = io.WriteString(stderr, errorLines(r.Command, r.Error))
		}
		_, _ = io.WriteString(stderr, Tally(r.Command, r.Inputs))
		_, _ = io.WriteString(stderr, Lines(r.Aside))
	case r.Aside != "":
		_, _ = io.WriteString(stderr, Lines(r.Aside))
	case r.Error != nil:
		_, _ = io.WriteString(stderr, errorLines(r.Command, r.Error))
	}
	_, _ = io.WriteString(stderr, Lines(r.Notice))
	_, _ = io.WriteString(stderr, r.Stack)
	return err
}

// said is stderr, with what is written to it made UTF-8: a byte that is
// none, of an option's value or a file's name as the shell gave it, is
// written U+FFFD, as --json's object has it. Each write here is whole
// lines, so no character is cut between two. stdout is left as it is: a
// path printed there is for a script to open.
type said struct{ w io.Writer }

func (s said) Write(p []byte) (int, error) {
	if utf8.Valid(p) {
		return s.w.Write(p)
	}
	if _, err := s.w.Write(bytes.ToValidUTF8(p, []byte(string(utf8.RuneError)))); err != nil {
		return 0, err
	}
	return len(p), nil
}

// WarningLine is a warning as stderr carries it, in the shape the server's
// own tools use: `severity path: message (code)`, or with several inputs
// `severity input path: message (code)`, always one line, the path of a
// named series followed by its name, `series[1].lable (Rent)`. A diagram's is
// as a compiler writes one, which an editor reads and jumps to:
// `file:line:column: severity: message (code)`; and one of the whole
// diagram, at no line (its text too wide for the columns asked, t212),
// `file: severity: message (code)`. The code is what --accept takes, and
// an accepted one's severity is `accepted` (t298).
func WarningLine(w Warning) string {
	if w.Line > 0 || w.File != "" {
		return diagramLine(w)
	}
	head := severityOf(w)
	if w.Input != "" {
		head += " " + oneLine(w.Input)
	}
	if w.Path == "" {
		return head + ": " + oneLine(w.Message) + codeOf(w)
	}
	head += " " + oneLine(w.Path)
	if w.Series != "" {
		head += " (" + oneLine(w.Series) + ")"
	}
	return head + ": " + oneLine(w.Message) + codeOf(w)
}

// severityOf is how a warning's line begins: its severity, or accepted.
func severityOf(w Warning) string {
	if w.Accepted {
		return "accepted"
	}
	return oneLine(w.Severity)
}

// codeOf is a warning's code as its line ends, " (W1001)", or "" for a
// warning with none: a chart's from a server before chartshot/t166.
func codeOf(w Warning) string {
	if w.Code == "" {
		return ""
	}
	return " (" + oneLine(w.Code) + ")"
}

// diagramLine is WarningLine for a finding in a diagram's source.
func diagramLine(w Warning) string {
	file := w.File
	if file == "" {
		file = w.Input
	}
	var b strings.Builder
	switch {
	case file != "" && w.Line > 0:
		b.WriteString(oneLine(file) + ":")
	case file != "":
		b.WriteString(oneLine(file) + ": ")
	}
	if w.Line > 0 {
		fmt.Fprintf(&b, "%d:%d: ", w.Line, max(w.Column, 1))
	}
	fmt.Fprintf(&b, "%s: %s%s", severityOf(w), oneLine(w.Message), codeOf(w))
	return b.String()
}

// Tally is the line that ends a render of several on stderr, counting
// what became of the inputs: "chartshot render: drew 18 of 20, 1 with
// warnings; 1 failed: bad.json; 1 not asked: c.json". It is "" when each
// was drawn with nothing to say, since stdout's paths say that. A
// validate's are checked, and those with an error in them not ok:
// "chartshot validate: checked 3 of 3, 2 with warnings, 1 not ok:
// b.json".
func Tally(command string, inputs []Input) string {
	var drawn, warned int
	var unchanged, failed, notAsked, notOK []string
	verb := "drew"
	if command == "validate" {
		// With none checked too (t582).
		verb = "checked"
	}
	// Unchanged by what is sent, and by file time with no record of it.
	sent, byTime := 0, 0
	for _, in := range inputs {
		switch in.Result {
		case ResultChecked:
			if in.Exit == exitcode.MalformedInput {
				notOK = append(notOK, in.Named())
			}
			fallthrough
		case ResultDrawn:
			drawn++
			// An accepted warning is not counted (t298).
			if slices.ContainsFunc(in.Warnings, func(w Warning) bool { return !w.Accepted }) {
				warned++
			}
		case ResultUnchanged:
			unchanged = append(unchanged, in.Named())
			switch in.Why {
			case UnchangedSent:
				sent++
			case UnchangedNewer:
				byTime++
			}
		case ResultFailed:
			failed = append(failed, in.Named())
		default:
			notAsked = append(notAsked, in.Named())
		}
	}
	if warned == 0 && len(unchanged)+len(failed)+len(notAsked) == 0 {
		return ""
	}
	parts := []string{fmt.Sprintf("%s %d of %d", verb, drawn, len(inputs))}
	if warned > 0 {
		parts[0] += fmt.Sprintf(", %d with warnings", warned)
	}
	if len(notOK) > 0 {
		parts[0] += fmt.Sprintf(", %d not ok: %s", len(notOK), names(notOK))
	}
	if len(unchanged) > 0 {
		part := fmt.Sprintf("%d unchanged", len(unchanged))
		switch {
		case sent > 0 && byTime > 0:
			part += fmt.Sprintf(", %d sent as when drawn and %d by file time, with no record yet of what drew them", sent, byTime)
		case byTime == len(unchanged):
			part += " by file time, with no record yet of what drew them"
		case sent == len(unchanged):
			part += ", sent as when drawn"
		}
		parts = append(parts, part)
	}
	for _, g := range []struct {
		what  string
		names []string
	}{{"failed", failed}, {"not asked", notAsked}} {
		if len(g.names) > 0 {
			parts = append(parts, fmt.Sprintf("%d %s: %s", len(g.names), g.what, names(g.names)))
		}
	}
	return "chartshot " + command + ": " + strings.Join(parts, "; ") + "\n"
}

// names is a list of inputs for one line: the first five, and how many more.
func names(list []string) string {
	const most = 5
	shown := make([]string, 0, most)
	for _, n := range list[:min(len(list), most)] {
		shown = append(shown, oneLine(n))
	}
	s := strings.Join(shown, ", ")
	if len(list) > most {
		s += fmt.Sprintf(" and %d more", len(list)-most)
	}
	return s
}

// errorLines is an error as stderr carries it: what failed, then a line
// each, where there is one, for the wait, what to do next, the page that
// explains it and the request's id.
//
//	chartshot render: A parameter is wrong: width is a whole number of pixels, from 16 to 8192 (bad_parameter)
//	see https://charts.littleguy.dev/docs/errors#bad_parameter
//	request xzRhA9fUU0ewTeKW
//
// A usage error is its detail alone, since its title and code would say
// only that it is one.
func errorLines(command string, e *Error) string {
	var b strings.Builder
	b.WriteString("chartshot")
	if command != "" {
		b.WriteString(" " + command)
	}
	b.WriteString(": ")
	switch {
	case e.Code == CodeUsage:
		b.WriteString(oneLine(e.Detail))
	case e.Title != "" && e.Detail != "":
		b.WriteString(oneLine(e.Title) + ": " + oneLine(e.Detail))
	default:
		b.WriteString(oneLine(e.Title + e.Detail))
	}
	if e.Code != CodeUsage && e.Code != "" {
		b.WriteString(" (" + oneLine(e.Code) + ")")
	}
	b.WriteString("\n")
	if e.RetryAfter > 0 {
		fmt.Fprintf(&b, "try again in %d s\n", e.RetryAfter)
	}
	if e.Hint != "" {
		// A hint may name what came from outside: a CSV's columns, a path.
		b.WriteString(oneLine(e.Hint) + "\n")
	}
	if e.Docs != "" {
		b.WriteString("see " + oneLine(e.Docs) + "\n")
	}
	if e.RequestID != "" {
		b.WriteString("request " + oneLine(e.RequestID) + "\n")
	}
	return b.String()
}

// Lines is oneLine for text of several lines, an aside, or a table on
// stdout for a reader: each line is made safe and the line ends are kept.
// They name what came from outside too: csv's columns, a file, and the
// server's own words (t578).
func Lines(s string) string {
	lines := strings.SplitAfter(s, "\n")
	for i, line := range lines {
		text, end := strings.CutSuffix(line, "\n")
		lines[i] = oneLine(text)
		if end {
			lines[i] += "\n"
		}
	}
	return strings.Join(lines, "")
}

// oneLine makes text from outside this program safe to put on one line of a
// terminal. A warning's path is made of the option's own keys and a
// message may quote its values, so either can hold a newline, which would
// break the one-line-each shape, or an escape sequence, which a terminal
// would obey. Each control character is written out as Go would quote it.
func oneLine(s string) string {
	clean := true
	for _, r := range s {
		if r < 0x20 || r == 0x7f || (r >= 0x80 && r < 0xa0) {
			clean = false
			break
		}
	}
	if clean {
		return s
	}
	var b strings.Builder
	for _, r := range s {
		switch {
		case r == '\n':
			b.WriteString(`\n`)
		case r == '\r':
			b.WriteString(`\r`)
		case r == '\t':
			b.WriteString(`\t`)
		case r < 0x20 || r == 0x7f || (r >= 0x80 && r < 0xa0):
			fmt.Fprintf(&b, `\x%02x`, r)
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}
