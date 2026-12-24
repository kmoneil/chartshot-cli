// Package cli is the chartshot command line: one table of commands, and the
// code that finds a command in it, reads its options and runs it.
//
// The table is the only list of commands there is. The help is printed from
// it and a mistyped name is matched against it, so a command cannot exist
// without being listed. A command does not print: it returns a report, and
// the report is written here, once, as text or as the --json object. So no
// command can be without --json, or say one thing in text and another in
// JSON.
package cli

import (
	"context"
	"flag"
	"fmt"
	"io"
	"runtime/debug"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/kmoneil/chartshot-cli/internal/api"
	"github.com/kmoneil/chartshot-cli/internal/exitcode"
	"github.com/kmoneil/chartshot-cli/internal/report"
	"github.com/kmoneil/chartshot-cli/internal/shell"
)

// Env is the world a command may touch. Tests give it buffers, and a
// clock of their own.
type Env struct {
	Stdin  io.Reader
	Stdout io.Writer
	Stderr io.Writer
	Getenv func(string) string
	// Now and Sleep are the clock, nil for the real one. Sleep returns
	// early, with the context's error, when the context ends.
	Now   func() time.Time
	Sleep func(ctx context.Context, d time.Duration) error
}

// now is the time by Env's clock.
func (e Env) now() time.Time {
	if e.Now != nil {
		return e.Now()
	}
	return time.Now()
}

// sleep waits d by Env's clock, or until ctx ends. Every wait of a run
// goes through it: the pacer's, and the client's before it asks again.
func (e Env) sleep(ctx context.Context, d time.Duration) error {
	if e.Sleep != nil {
		return e.Sleep(ctx, d)
	}
	return api.Sleep(ctx, d)
}

// Command is one row of the command table.
type Command struct {
	// Name is what is typed after `chartshot`.
	Name string
	// Summary is its one line in `chartshot help`: lower case, no full stop.
	Summary string
	// Args is what follows the name in its usage line, "" for nothing.
	Args string
	// Help is the body of `chartshot help NAME`, in whole sentences:
	// where there are Parts, its lead, what a first read needs.
	Help string
	// More is the rest of a long help, under headings, a part each: ""
	// for most commands.
	More string
	// Parts names each headed part of More, in order, for `chartshot
	// help NAME PART`. Where there are some, `help NAME` is Help and an
	// index of them, its options a part of their own (options), so that
	// a first read fits what a host shows of a command's output (t227,
	// t299).
	Parts []string
	// Tasks are the rows of that index, by what a reader wants done,
	// each naming its part; where there are none, a row is a part's
	// heading.
	Tasks []Task
	// Bind declares the command's options on fs and returns what runs the
	// command once they are read. It is called afresh for each run, so a
	// command keeps no state between runs. --json and --help are every
	// command's and are not declared here.
	Bind func(fs *flag.FlagSet) Run
}

// Run does a command's work and returns what it has to say. What a command
// writes for itself is only what is not text: an image's bytes to stdout.
type Run func(ctx context.Context, inv *Invocation) report.Report

// Invocation is one run of one command.
type Invocation struct {
	Env
	// Command is the row that is running.
	Command *Command
	// Args are the arguments that are not options, in the order given.
	Args []string
	// JSON is whether --json was given.
	JSON bool
	// Table is every command, for `help`.
	Table []Command
	// loose is each of Args that stood right after an option that takes
	// no value, with the option's name (parseLoose).
	loose map[string]string
	// heard is the release of chartshot the server named in the last
	// answer that named one, nil for none: set by the run's client, from
	// any of its requests at once (t252).
	heard atomic.Pointer[string]
}

// crashed is the report of a panic: chartshot failed of itself. Its exit
// is 9, unavailable, since the table has none for a bug and the same call
// may work once it is fixed; the stack goes to stderr without --json.
// Called from the deferred function that recovered v, so the stack is
// the panic's.
func crashed(v any) report.Report {
	return report.Report{
		Exit: exitcode.Unavailable,
		Error: &report.Error{
			Code:   report.CodeInternal,
			Title:  "chartshot itself failed",
			Detail: fmt.Sprint(v),
			Hint:   "a bug in chartshot, not in what it was given: please report it, with the command, at https://github.com/kmoneil/chartshot-cli/issues",
		},
		Stack: string(debug.Stack()),
	}
}

// usagef is the report of a mistake in how the command was called.
func (inv *Invocation) usagef(format string, a ...any) report.Report {
	return usage(inv.Command.Name, fmt.Sprintf(format, a...))
}

// looseSaid says, of an argument past the files a command reads, that it
// stood after an option that takes no value, and what names it where the
// option puts rows into one: --mean q1 was refused for two CSV files, and
// -y names the column --mean averages (t423). "" where none did.
func (inv *Invocation) looseSaid(extra []string) string {
	for _, arg := range extra {
		option, ok := inv.loose[arg]
		if !ok {
			continue
		}
		if how, ok := map[string]string{"mean": "averages", "median": "takes the median of", "sum": "adds up"}[option]; ok {
			return fmt.Sprintf(": --%s takes no value, and -y %s names the column it %s", option, shell.Word(arg), how)
		}
		return fmt.Sprintf(": --%s takes no value, so %s was read as an argument of its own", option, arg)
	}
	return ""
}

// usage is the report of a command called wrongly, pointing at the help
// that says how: the command's, or with no command, the list.
func usage(command, detail string) report.Report {
	if command == "" {
		return report.Usage(detail, "run `chartshot help` for the commands")
	}
	return report.Usage(detail, "run `chartshot help "+command+"` for how it is called")
}

// table is every command, in the order `chartshot help` lists them.
var table = []Command{
	renderCommand,
	validateCommand,
	urlCommand,
	examplesCommand,
	csvCommand,
	panelsCommand,
	thinCommand,
	capabilitiesCommand,
	skillCommand,
	mcpCommand,
	versionCommand,
	helpCommand,
}

// Main runs chartshot with the arguments after the program's name and
// returns the exit status.
func Main(ctx context.Context, argv []string, env Env) int {
	return run(ctx, argv, env, table)
}

func run(ctx context.Context, argv []string, env Env, table []Command) int {
	rep, asJSON := dispatch(ctx, argv, env, table)
	return report.Write(env.Stdout, env.Stderr, asJSON, rep).Int()
}

// dispatch finds the command, reads its options, runs it, and returns its
// report and whether the report is wanted as JSON. A panic is the report
// of one, in the form asked for, so it never exits 2 (a file) as Go
// would, and --json still prints one object.
func dispatch(ctx context.Context, argv []string, env Env, table []Command) (rep report.Report, asJSON bool) {
	var cmd *Command
	defer func() {
		if v := recover(); v != nil {
			rep = crashed(v)
			if cmd != nil {
				rep.Command = cmd.Name
			}
		}
	}()
	// Until the options are read, --json anywhere among the arguments is
	// taken at its word, so a mistake made before then is still reported
	// in the form that was asked for.
	asJSON = scanJSON(argv)
	// `chartshot --json render ...` is read as `chartshot render ... --json`.
	leading := false
	for len(argv) > 0 {
		v, ok := jsonOption(argv[0])
		if !ok {
			break
		}
		leading, argv = v, argv[1:]
	}
	if len(argv) == 0 {
		// Nothing was asked for, so nothing goes to stdout as text: the
		// commands are listed on stderr with the failure.
		rep = usage("", "no command given")
		rep.Aside = helpText(table)
		return rep, asJSON
	}
	name, rest := argv[0], argv[1:]
	switch name {
	case "-h", "-help", "--help":
		name = "help"
	case "-version", "--version":
		name = "version"
	}
	if strings.HasPrefix(name, "-") {
		near := nearest(name, []string{"--help", "--version", "--json"})
		return usage("", fmt.Sprintf("unknown option `%s`%s", name, didYouMean(near))), asJSON
	}
	cmd = find(table, name)
	if cmd == nil {
		return unknownCommand(name, table), asJSON
	}
	b := bind(cmd)
	args, help, loose, err := parseLoose(b.fs, rest)
	switch {
	case err != nil:
		rep = usage(cmd.Name, err.Error())
	case help:
		// `csv --help dates` is `help csv dates`; a file named with
		// --help is no part.
		part := ""
		if len(args) == 1 && cmd.hasPart(args[0]) {
			part = args[0]
		}
		asJSON = leading || *b.json
		rep = commandHelp(cmd, part)
	default:
		asJSON = leading || *b.json
		inv := &Invocation{Env: env, Command: cmd, Args: args, JSON: asJSON, Table: table, loose: loose}
		rep = b.run(ctx, inv)
		inv.tellNewer(&rep)
	}
	rep.Command = cmd.Name
	return rep, asJSON
}

// bound is a command with its options declared, ready to read arguments.
type bound struct {
	fs   *flag.FlagSet
	run  Run
	json *bool
}

// bind declares a command's options, and after them the one every command
// has. Both the run and the help go through here, so the help cannot list
// an option the run does not read.
func bind(cmd *Command) bound {
	fs := flag.NewFlagSet(cmd.Name, flag.ContinueOnError)
	// The flag package is used for what an option is and what value it
	// takes. It never prints: every message is written by this package.
	fs.SetOutput(io.Discard)
	run := cmd.Bind(fs)
	asJSON := fs.Bool("json", false, "print one JSON object on stdout, and nothing on stderr")
	return bound{fs, run, asJSON}
}

// jsonOption reports whether an argument is --json in one of its
// spellings, and what it sets.
func jsonOption(arg string) (value, ok bool) {
	name, v, hasValue := strings.Cut(arg, "=")
	if name != "-json" && name != "--json" {
		return false, false
	}
	if !hasValue {
		return true, true
	}
	b, err := strconv.ParseBool(v)
	return b, err == nil
}

// scanJSON is whether --json is among the arguments, as far as can be told
// before a command has said which of them are options' values.
func scanJSON(argv []string) bool {
	asJSON := false
	for _, arg := range argv {
		if arg == "--" {
			break
		}
		if v, ok := jsonOption(arg); ok {
			asJSON = v
		}
	}
	return asJSON
}

func find(table []Command, name string) *Command {
	for i := range table {
		if table[i].Name == name {
			return &table[i]
		}
	}
	return nil
}

func unknownCommand(name string, table []Command) report.Report {
	names := make([]string, len(table))
	for i := range table {
		names[i] = table[i].Name
	}
	return usage("", fmt.Sprintf("unknown command `%s`%s", name, didYouMean(nearest(name, names))))
}
