package cli

import (
	"errors"
	"flag"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/kmoneil/chartshot-cli/internal/report"
)

// accepts is --accept's warnings, known and let be (t298): each a kind's
// code, and with @ one place, a path in an option or a line of a
// diagram; and which of them met a warning in the run, which a render's
// workers share. An accepted warning is still printed, marked so, and
// is not counted: with nothing else found the exit is 0, and under
// --strict the image is written. So `--strict --accept CODE@PATH` is
// the build that stops on anything new.
type accepts struct {
	rules []acceptRule
	mu    sync.Mutex
	met   []bool
}

// acceptRule is one --accept: a code, and at, the path or line it holds
// to, "" for anywhere.
type acceptRule struct{ code, at string }

// codeShape is a warning's code as its line ends with it: W1001, or a
// diagram's W0123.
var codeShape = regexp.MustCompile(`^[WE][0-9]{4}$`)

// bindAccept declares --accept, for the commands that weigh the server's
// warnings: render's, validate's, url's and csv's drawing.
func bindAccept(fs *flag.FlagSet, a *accepts) {
	fs.Func("accept", "a warning known and let be, by the `CODE` its line ends with (W1001), or CODE@PATH at one path of an option (W1001@series[0].bogusKey), CODE@LINE at one line of a diagram: still printed, marked accepted, and not counted for exit 4 or --strict. Give it as often as needed", a.add)
}

// add is one --accept's value read into a rule.
func (a *accepts) add(v string) error {
	code, at, _ := strings.Cut(strings.TrimSpace(v), "@")
	code = strings.ToUpper(code)
	switch {
	case !codeShape.MatchString(code):
		return errors.New("want a warning's code, as its line ends with it (W1001), and @ and a path or a line for one place")
	case code[0] == 'E':
		return fmt.Errorf("%s is an error's code, and an error is never accepted: fix it where it points", code)
	case strings.Contains(v, "@") && at == "":
		return fmt.Errorf("want a path or a line after the @: %s@series[0].bogusKey, or %s@12", code, code)
	}
	a.rules = append(a.rules, acceptRule{code: code, at: at})
	a.met = append(a.met, false)
	return nil
}

// weigh marks each of warnings that a rule accepts, and is how many of
// them still count. A warning of severity error is never accepted.
func (a *accepts) weigh(warnings []report.Warning) (counted int) {
	for i := range warnings {
		if a != nil && warnings[i].Severity != "error" && a.match(warnings[i]) {
			warnings[i].Accepted = true
			continue
		}
		counted++
	}
	return counted
}

// match is whether a rule accepts w, each rule that does marked met.
func (a *accepts) match(w report.Warning) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	found := false
	for i, r := range a.rules {
		if r.code == w.Code && (r.at == "" || r.at == w.Path && w.Line == 0 || w.Line > 0 && r.at == strconv.Itoa(w.Line)) {
			a.met[i], found = true, true
		}
	}
	return found
}

// unmet is a note for each --accept that met no warning in the run, so a
// stale one is seen; the exit does not change for it.
func (a *accepts) unmet() []string {
	if a == nil {
		return nil
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	var notes []string
	for i, r := range a.rules {
		if !a.met[i] {
			given := r.code
			if r.at != "" {
				given += "@" + r.at
			}
			notes = append(notes, fmt.Sprintf("--accept %s met no warning: leave it out if what it accepted is fixed", given))
		}
	}
	return notes
}

// judging is how a command weighs the warnings the server finds: under
// --strict, with --accept's (t298).
type judging struct {
	strict bool
	accept *accepts
}

// noted is rep with a note for each --accept that met no warning, where
// the server answered: a run that failed before it did weighed nothing,
// nor did one that left an image as it was drawn before, whose warnings
// may be what it accepts (--changed).
func (a *accepts) noted(rep report.Report, command string) report.Report {
	if slices.ContainsFunc(rep.Inputs, func(in report.Input) bool { return in.Result == report.ResultUnchanged }) {
		return rep
	}
	if rep.Error != nil && !slices.Contains([]string{report.CodeStrictRefusal, report.CodeInvalidOption, report.CodeInvalidDiagram}, rep.Error.Code) {
		return rep
	}
	return noted(rep, command, a.unmet())
}
