// Package cli is the chartshot command line: one table of commands, and the
// code that finds a command in it, reads its options and runs it.
//
// The table is the only list of commands there is. The help is printed from
// it and a mistyped name is matched against it, so a command cannot exist
// without being listed.
package cli

import (
	"context"
	"flag"
	"fmt"
	"io"
	"strings"
)

// The two exit statuses this package needs so far. The full table, each
// status with its one meaning, belongs to internal/exitcode.
const (
	exitOK    = 0
	exitUsage = 1
)

// Env is the world a command may touch. Tests give it buffers.
type Env struct {
	Stdin  io.Reader
	Stdout io.Writer
	Stderr io.Writer
	Getenv func(string) string
}

// Command is one row of the command table.
type Command struct {
	// Name is what is typed after `chartshot`.
	Name string
	// Summary is its one line in `chartshot help`: lower case, no full stop.
	Summary string
	// Args is what follows the name in its usage line, "" for nothing.
	Args string
	// Help is the body of `chartshot help NAME`, in whole sentences.
	Help string
	// Bind declares the command's options on fs and returns what runs the
	// command once they are read. It is called afresh for each run, so a
	// command keeps no state between runs.
	Bind func(fs *flag.FlagSet) Run
}

// Run does a command's work and returns its exit status.
type Run func(ctx context.Context, inv *Invocation) int

// Invocation is one run of one command.
type Invocation struct {
	Env
	// Command is the row that is running.
	Command *Command
	// Args are the arguments that are not options, in the order given.
	Args []string
	// Table is every command, for `help`.
	Table []Command
}

// usagef reports a mistake in how the command was called, and returns the
// status for one.
func (inv *Invocation) usagef(format string, a ...any) int {
	return usageError(inv.Stderr, inv.Command.Name, fmt.Sprintf(format, a...))
}

func usageError(w io.Writer, command, message string) int {
	fmt.Fprintf(w, "chartshot %s: %s\nrun `chartshot help %s` for how it is called\n", command, message, command)
	return exitUsage
}

// table is every command, in the order `chartshot help` lists them.
var table = []Command{
	versionCommand,
	helpCommand,
}

// Main runs chartshot with the arguments after the program's name and
// returns the exit status.
func Main(ctx context.Context, argv []string, env Env) int {
	return run(ctx, argv, env, table)
}

func run(ctx context.Context, argv []string, env Env, table []Command) int {
	if len(argv) == 0 {
		// Nothing was asked for, so nothing goes to stdout.
		writeHelp(env.Stderr, table)
		return exitUsage
	}
	name, rest := argv[0], argv[1:]
	switch name {
	case "-h", "-help", "--help":
		name = "help"
	case "-version", "--version":
		name = "version"
	}
	if strings.HasPrefix(name, "-") {
		fmt.Fprintf(env.Stderr, "chartshot: unknown option `%s`%s\nrun `chartshot help` for the commands\n",
			name, didYouMean(nearest(name, []string{"--help", "--version"})))
		return exitUsage
	}
	cmd := find(table, name)
	if cmd == nil {
		return unknownCommand(env.Stderr, name, table)
	}
	fs := newFlagSet(cmd.Name)
	do := cmd.Bind(fs)
	args, help, err := parse(fs, rest)
	if err != nil {
		return usageError(env.Stderr, cmd.Name, err.Error())
	}
	if help {
		writeCommandHelp(env.Stdout, cmd)
		return exitOK
	}
	return do(ctx, &Invocation{Env: env, Command: cmd, Args: args, Table: table})
}

func newFlagSet(name string) *flag.FlagSet {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	// The flag package is used for what an option is and what value it
	// takes. It never prints: every message is written here.
	fs.SetOutput(io.Discard)
	return fs
}

func find(table []Command, name string) *Command {
	for i := range table {
		if table[i].Name == name {
			return &table[i]
		}
	}
	return nil
}

func unknownCommand(w io.Writer, name string, table []Command) int {
	names := make([]string, len(table))
	for i := range table {
		names[i] = table[i].Name
	}
	fmt.Fprintf(w, "chartshot: unknown command `%s`%s\nrun `chartshot help` for the commands\n",
		name, didYouMean(nearest(name, names)))
	return exitUsage
}
