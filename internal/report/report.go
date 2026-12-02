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
	"fmt"
	"io"
	"strings"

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
	// Outputs is each file written. Empty on a failure, never null.
	Outputs []Output `json:"outputs"`
	// Warnings is what the renderer found in the option. Never null.
	Warnings []Warning `json:"warnings"`
	// RenderMs is how long the server took to draw, null when nothing was drawn.
	RenderMs *int64 `json:"renderMs"`
	// Error is why the run failed, null when it did not.
	Error *Error `json:"error"`

	// Build is `version`'s answer.
	Build *Build `json:"build,omitempty"`
	// Commands and Exits are `help`'s: the command table, and with no
	// command named, the exit statuses.
	Commands []Command `json:"commands,omitempty"`
	Exits    []Exit    `json:"exits,omitempty"`
	// URL is `url`'s link, and Markdown or HTML the form of it asked for.
	URL      string `json:"url,omitempty"`
	Markdown string `json:"markdown,omitempty"`
	HTML     string `json:"html,omitempty"`
	// Examples is `examples`'s list, or the one example asked for, and
	// Option that one's option.
	Examples []Example       `json:"examples,omitempty"`
	Option   json.RawMessage `json:"option,omitempty"`
	// Capabilities is the server's answer to GET /v1/capabilities, as it
	// came.
	Capabilities json.RawMessage `json:"capabilities,omitempty"`
	// Guide is the part of the guide `skill` printed, and Installed the
	// path `skill --install` wrote.
	Guide     string `json:"guide,omitempty"`
	Installed string `json:"installed,omitempty"`

	// Text is what stdout carries without --json, written as it stands.
	Text string `json:"-"`
	// Aside is written to stderr without --json, as it stands, in place of
	// the error's own lines.
	Aside string `json:"-"`
}

// Output is one file a command wrote.
type Output struct {
	Path       string  `json:"path"`
	Format     string  `json:"format"`
	Bytes      int64   `json:"bytes"`
	Width      int     `json:"width"`
	Height     int     `json:"height"`
	PixelRatio float64 `json:"pixelRatio"`
}

// Warning is one thing the renderer found in the option, at its path in the
// JSON. The three fields are the server's own.
type Warning struct {
	Severity string `json:"severity"`
	Path     string `json:"path"`
	Message  string `json:"message"`
}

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
	// CodeInvalidOption: the option is JSON, and the server found a warning
	// of severity error in it (validate's "ok": false).
	CodeInvalidOption = "invalid_option"
	CodeStrictRefusal = "strict_refusal"
	// CodeLinkTooLong: the option is too large to go in a link that the
	// server would read whole.
	CodeLinkTooLong = "link_too_long"
	// CodeNetwork: nothing came back from the server.
	CodeNetwork = "network"
	// CodeBadAnswer: something came back, and it was not the server's
	// answer (a proxy's error page, a redirect).
	CodeBadAnswer = "bad_answer"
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

// Command is one command as `help --json` gives it.
type Command struct {
	Name    string   `json:"name"`
	Summary string   `json:"summary"`
	Usage   string   `json:"usage"`
	Help    string   `json:"help"`
	Options []Option `json:"options"`
}

// Option is one option of a command. Value is what follows it ("FILE"), ""
// for an option that stands alone.
type Option struct {
	Name  string `json:"name"`
	Value string `json:"value"`
	Help  string `json:"help"`
}

// Example is one example chart as `examples --json` gives it.
type Example struct {
	Slug    string `json:"slug"`
	Name    string `json:"name"`
	Type    string `json:"type"`
	Family  string `json:"family"`
	About   string `json:"about"`
	Of      string `json:"of"`
	Variant string `json:"variant"`
	Width   int    `json:"width"`
	Height  int    `json:"height"`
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
// otherwise as text, the result on stdout and the rest on stderr.
func Write(stdout, stderr io.Writer, asJSON bool, r Report) {
	if asJSON {
		writeJSON(stdout, r)
		return
	}
	writeText(stdout, stderr, r)
}

func writeJSON(w io.Writer, r Report) {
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
		// Every field is a string, a number, a bool or a slice of them, so
		// this cannot happen; if it ever does, say so in the same shape.
		fmt.Fprintf(w, `{"chartshot":%d,"command":%q,"exit":%d,"outputs":[],"warnings":[],"renderMs":null,"error":{"code":"internal","title":"The report could not be written","detail":%q,"hint":"","status":0,"retryAfter":0,"docs":"","requestId":""}}`+"\n",
			Schema, r.Command, r.Exit.Int(), err.Error())
		return
	}
	_, _ = w.Write(buf.Bytes())
}

func writeText(stdout, stderr io.Writer, r Report) {
	if r.Text != "" {
		_, _ = io.WriteString(stdout, r.Text)
	}
	for _, w := range r.Warnings {
		fmt.Fprintln(stderr, WarningLine(w))
	}
	switch {
	case r.Aside != "":
		_, _ = io.WriteString(stderr, r.Aside)
	case r.Error != nil:
		_, _ = io.WriteString(stderr, errorLines(r.Command, r.Error))
	}
}

// WarningLine is a warning as stderr carries it, in the shape the server's
// own tools use: `severity path: message`, always one line.
func WarningLine(w Warning) string {
	if w.Path == "" {
		return oneLine(w.Severity) + ": " + oneLine(w.Message)
	}
	return oneLine(w.Severity) + " " + oneLine(w.Path) + ": " + oneLine(w.Message)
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
		b.WriteString(e.Hint + "\n")
	}
	if e.Docs != "" {
		b.WriteString("see " + oneLine(e.Docs) + "\n")
	}
	if e.RequestID != "" {
		b.WriteString("request " + oneLine(e.RequestID) + "\n")
	}
	return b.String()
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
