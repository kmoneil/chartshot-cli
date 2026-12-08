// Package exitcode is the table of exit statuses, each with one meaning that
// never changes.
//
// The table is a public interface: scripts and agents branch on these
// numbers. A status may be added. One that has shipped is never given a
// second meaning, renumbered or renamed, and exitcode_test.go holds each to
// its number so that a change here fails there first.
//
// 0 to 5 mean what they mean to zc, the command line of the engine that
// draws the charts, so one habit serves both tools: 0 and 4 say an image
// was written.
package exitcode

import "slices"

// Code is an exit status.
type Code int

const (
	// OK: done, and nothing to report.
	OK Code = 0
	// Usage: a command, option or argument chartshot does not have.
	Usage Code = 1
	// File: a file could not be read, or the output could not be written.
	File Code = 2
	// MalformedInput: the option is not valid JSON, or has an error in it.
	MalformedInput Code = 3
	// Warnings: done, and the option has warnings.
	Warnings Code = 4
	// StrictRefusal: warnings under --strict, so nothing was written.
	StrictRefusal Code = 5
	// Refused: the server will not draw this as asked.
	Refused Code = 6
	// Limit: too many charts too fast, or none left for the day or month.
	Limit Code = 7
	// Auth: a key is needed and missing, or the server refused it.
	Auth Code = 8
	// Unavailable: the server could not be reached, or failed.
	Unavailable Code = 9
)

var table = []struct {
	code        Code
	name        string
	description string
}{
	{OK, "ok", "done, and nothing to report"},
	{Usage, "usage", "a command, option or argument chartshot does not have"},
	{File, "file", "a file could not be read, or the output could not be written"},
	{MalformedInput, "malformed_input", "the option is not valid JSON, or has an error in it"},
	{Warnings, "warnings", "done, and the option has warnings; an image asked for was written"},
	{StrictRefusal, "strict_refusal", "warnings under --strict; nothing was written"},
	{Refused, "refused", "the server will not draw this as asked: a wrong parameter, or past a limit of size"},
	{Limit, "limit", "too many charts too fast, or none left for now; the error says how long to wait"},
	{Auth, "auth", "a key is needed and missing, or the server refused it"},
	{Unavailable, "unavailable", "the server could not be reached, or failed; the same call may work later"},
}

// Int is the status as the process exits with it.
func (c Code) Int() int { return int(c) }

// Name is the status's name, as the help and `help --json` give it, or
// "unknown" for a number that is not in the table.
func (c Code) Name() string {
	for _, row := range table {
		if row.code == c {
			return row.name
		}
	}
	return "unknown"
}

// Description is one line on when the status is returned, or "" for a
// number that is not in the table.
func (c Code) Description() string {
	for _, row := range table {
		if row.code == c {
			return row.description
		}
	}
	return ""
}

// All is every status, in order. The slice is the caller's own.
func All() []Code {
	all := make([]Code, len(table))
	for i, row := range table {
		all[i] = row.code
	}
	return all
}

// problems maps each `code` the server puts in a problem document to the
// status a command exits with.
var problems = map[string]Code{
	"invalid_json":       MalformedInput,
	"invalid_diagram":    MalformedInput,
	"bad_parameter":      Refused,
	"option_too_large":   Refused,
	"option_too_complex": Refused,
	"canvas_too_large":   Refused,
	"too_many_nodes":     Refused,
	"render_too_large":   Refused,
	"render_timeout":     Refused,
	"rate_limited":       Limit,
	"quota_exhausted":    Limit,
	"unauthorized":       Auth,
	"overloaded":         Unavailable,
	"render_failed":      Unavailable,
}

// Problems is every `code` from the server this build knows, sorted.
func Problems() []string {
	codes := make([]string, 0, len(problems))
	for code := range problems {
		codes = append(codes, code)
	}
	slices.Sort(codes)
	return codes
}

// ForProblem is the status for a refusal from the server, given the `code`
// of its problem document and the HTTP status it came with.
//
// A code this build has never heard of is placed by its HTTP status, so a
// code added on the server next month still exits with the right kind of
// failure here: 401 and 403 are auth, 429 a limit, any other 4xx a refusal,
// and everything else the server's trouble.
func ForProblem(code string, status int) Code {
	if c, ok := problems[code]; ok {
		return c
	}
	switch {
	case status == 401 || status == 403:
		return Auth
	case status == 429:
		return Limit
	case status >= 400 && status < 500:
		return Refused
	default:
		return Unavailable
	}
}

// Worst is the exit of a run of several, given each one's: the highest
// failure when any failed, else Warnings when any drew with warnings,
// else OK. A failure outranks Warnings whatever its number, so 0 and 4
// still mean that every image was written.
func Worst(codes ...Code) Code {
	worst := OK
	for _, c := range codes {
		switch {
		case c == OK:
		case c == Warnings:
			if worst == OK {
				worst = Warnings
			}
		case worst == OK || worst == Warnings || c > worst:
			worst = c
		}
	}
	return worst
}
