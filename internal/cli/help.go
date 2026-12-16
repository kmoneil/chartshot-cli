package cli

import (
	"context"
	"flag"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/kmoneil/chartshot-cli/internal/exitcode"
	"github.com/kmoneil/chartshot-cli/internal/report"
)

var helpCommand = Command{
	Name:    "help",
	Summary: "list the commands, or say what one does",
	Args:    "[command [part]]",
	Help: "With no command, lists every command in a line each, and the exit\n" +
		"statuses. With one, prints how that command is called, what it does and\n" +
		"its options, which is also what `chartshot <command> --help` prints.\n" +
		"A long help (csv's, render's) is in parts: it opens with what a first\n" +
		"read needs and an index of the parts, `chartshot help csv dates` prints\n" +
		"one (`help csv scale` the one with --scale), `options` its options and\n" +
		"`all` the whole. With --json the same comes as data, each command with\n" +
		"all its options.",
	Bind: func(*flag.FlagSet) Run { return runHelp },
}

func runHelp(_ context.Context, inv *Invocation) report.Report {
	switch len(inv.Args) {
	case 0:
		rep := report.Report{Text: helpText(inv.Table)}
		for i := range inv.Table {
			rep.Commands = append(rep.Commands, describe(&inv.Table[i]))
		}
		for _, c := range exitcode.All() {
			rep.Exits = append(rep.Exits, report.Exit{Exit: c.Int(), Name: c.Name(), Description: c.Description()})
		}
		return rep
	case 1, 2:
		cmd := find(inv.Table, inv.Args[0])
		if cmd == nil {
			return unknownCommand(inv.Args[0], inv.Table)
		}
		if len(inv.Args) == 1 {
			return commandHelp(cmd, "")
		}
		part := inv.Args[1]
		if !cmd.hasPart(part) && len(cmd.Parts) == 0 {
			return inv.usagef("the help of %s is one part, and was given %s", cmd.Name, part)
		}
		if !cmd.hasPart(part) {
			if p := partOfOption(cmd, part); p != "" {
				return commandHelp(cmd, p)
			}
			names := append(slices.Clone(cmd.Parts), optionsPart, allParts)
			rep := inv.usagef("no part `%s` in the help of %s%s", part, cmd.Name, didYouMean(nearest(part, names)))
			rep.Error.Hint = "the parts are " + strings.Join(names[:len(names)-1], ", ") + ", and " + allParts
			return rep
		}
		return commandHelp(cmd, part)
	default:
		return inv.usagef("takes a command and a part of its help, and was given %d: %s", len(inv.Args), strings.Join(inv.Args, " "))
	}
}

// headingLine is a line that heads a part of a long help: a line of its
// own ending in a colon, at the start or after a blank line.
var headingLine = regexp.MustCompile(`(?:\A|\n\n)([^\n]+):\n`)

// helpPart is one headed part of a command's More.
type helpPart struct {
	name, heading, text string
}

// partsOf is the headed parts of cmd's More, each named as cmd.Parts
// names it, or nil where the two do not agree (a test holds them so).
func partsOf(cmd *Command) []helpPart {
	at := headingLine.FindAllStringSubmatchIndex(cmd.More, -1)
	if len(at) == 0 || len(at) != len(cmd.Parts) {
		return nil
	}
	parts := make([]helpPart, len(at))
	for n, m := range at {
		end := len(cmd.More)
		if n+1 < len(at) {
			end = at[n+1][0]
		}
		parts[n] = helpPart{cmd.Parts[n], cmd.More[m[2]:m[3]], strings.TrimRight(cmd.More[m[2]:end], "\n")}
	}
	return parts
}

// Task is a row of a long help's index: what a reader wants done, the
// part of the help that tells of it, and the options that do it.
type Task struct {
	Part, What, Options string
}

// optionsPart names the part of a help in parts that is its options,
// and allParts the whole.
const (
	optionsPart = "options"
	allParts    = "all"
)

// hasPart is whether `help NAME part` prints a part of cmd's help: one
// of its Parts, or its options or the whole, which every help has.
func (cmd *Command) hasPart(part string) bool {
	return part == optionsPart || part == allParts || slices.Contains(cmd.Parts, part)
}

// partOfOption is the part of cmd's help whose task lists the option
// named, scale for --scale, or "" where none does: `help csv scale` was
// asked for where the parts table lists --scale under numbers (t366).
func partOfOption(cmd *Command, name string) string {
	option := "--" + strings.TrimLeft(name, "-")
	for _, t := range cmd.Tasks {
		for o := range strings.SplitSeq(t.Options, ",") {
			if f, _, _ := strings.Cut(strings.TrimSpace(o), " "); f == option {
				return t.Part
			}
		}
	}
	return ""
}

// partIndex is what a help in parts gives after its lead: a row for
// each of its tasks, or else each of its parts, naming the part; and
// with wayOut, a last line on how to print a part, the options or the
// whole, which a first read ends with (t299).
func partIndex(cmd *Command, parts []helpPart, wayOut bool) string {
	var b strings.Builder
	var rows [][]string
	if len(cmd.Tasks) > 0 {
		b.WriteString("Parts of this help, by task:\n")
		for _, t := range cmd.Tasks {
			rows = append(rows, []string{t.Part, t.What, t.Options})
		}
	} else {
		b.WriteString("Parts of this help:\n")
		for _, p := range parts {
			rows = append(rows, []string{p.name, p.heading})
		}
	}
	var cols strings.Builder
	writeColumns(&cols, rows)
	for line := range strings.Lines(cols.String()) {
		// A task with no options of its own ends at its words.
		b.WriteString(strings.TrimRight(line, " \n") + "\n")
	}
	if wayOut {
		fmt.Fprintf(&b, "\nA part: chartshot help %s PART (%s for every option, %s for the whole).\n", cmd.Name, optionsPart, allParts)
	}
	return strings.TrimRight(b.String(), "\n")
}

// helpText is what chartshot is, every command in the table and every exit
// status.
func helpText(table []Command) string {
	var b strings.Builder
	b.WriteString("chartshot: a chart described in JSON or a diagram in Mermaid in, a PNG, SVG or\n" +
		"text out, drawn by charts.littleguy.dev with its own charting engine, written\n" +
		"from scratch in Zig\n\n" +
		"usage: chartshot <command> [options] [arguments]\n" +
		"       chartshot help <command>\n\n")
	rows := make([][]string, len(table))
	for i := range table {
		rows[i] = []string{table[i].Name, table[i].Summary}
	}
	writeColumns(&b, rows)
	b.WriteString("\nAn option may come before or after a command's arguments. Every command\n" +
		"takes --json, for one JSON object on stdout in place of text.\n\n" +
		"exit status, each with one meaning that never changes:\n")
	rows = rows[:0]
	for _, c := range exitcode.All() {
		rows = append(rows, []string{fmt.Sprint(c.Int()), c.Name(), c.Description()})
	}
	writeColumns(&b, rows)
	return b.String()
}

// commandHelp is the report of one command's help. One in parts is its
// usage, its lead and the index of its parts; with part, that part
// alone, and with all the whole. Any other is its usage, what it does
// and its options. With options, any is its options alone. --json
// carries what the text does, and every option as data.
func commandHelp(cmd *Command, part string) report.Report {
	d := describe(cmd)
	head := fmt.Sprintf("usage: %s\n\n%s\n\n", d.Usage, d.Help)
	parts := partsOf(cmd)
	at := slices.IndexFunc(parts, func(p helpPart) bool { return p.name == part })
	var text string
	switch {
	case part == optionsPart:
		d.More = ""
		text = optionList(d)
	case parts == nil:
		text = head + optionList(d)
		if d.More != "" {
			text += "\n" + d.More + "\n"
		}
	case part == allParts:
		text = head + partIndex(cmd, parts, false) + "\n\n" + optionList(d) + "\n" + d.More + "\n"
	case at >= 0:
		d.More = parts[at].text
		text = d.More + "\n"
	default:
		d.More = partIndex(cmd, parts, true)
		text = head + d.More + "\n"
	}
	return report.Report{Text: text, Commands: []report.Command{d}}
}

// optionList is a help's "options:" and a line for each of d's options.
func optionList(d report.Command) string {
	var b strings.Builder
	b.WriteString("options:\n")
	rows := make([][]string, len(d.Options))
	for i, o := range d.Options {
		name := strings.Join(append([]string{o.Name}, o.Aliases...), ", ")
		if o.Value != "" {
			name += " " + o.Value
		}
		rows[i] = []string{name, o.Help}
	}
	writeColumns(&b, rows)
	return b.String()
}

// describe is a command as the help gives it, its options read from the
// same declarations the command runs with: the command's own in name
// order, then the two every command has.
func describe(cmd *Command) report.Command {
	d := report.Command{
		Name:    cmd.Name,
		Summary: cmd.Summary,
		Usage:   "chartshot " + cmd.Name,
		Help:    cmd.Help,
		More:    cmd.More,
	}
	if cmd.Args != "" {
		d.Usage += " " + cmd.Args
	}
	var common []report.Option
	fs := bind(cmd).fs
	fs.VisitAll(func(f *flag.Flag) {
		if short, ok := secondNames[f.Name]; ok && fs.Lookup(short) != nil {
			return // listed with its short name
		}
		value, text := flag.UnquoteUsage(f)
		o := report.Option{Name: dashed(f.Name), Help: text}
		for long, short := range secondNames {
			if short == f.Name && fs.Lookup(long) != nil {
				o.Aliases = append(o.Aliases, dashed(long))
			}
		}
		if !isBool(f) {
			o.Value = strings.ToUpper(value)
		}
		if f.Name == "json" {
			common = append(common, o)
			return
		}
		d.Options = append(d.Options, o)
	})
	d.Options = append(d.Options, common...)
	d.Options = append(d.Options, report.Option{Name: "--help", Help: "print this"})
	return d
}

// writeColumns prints rows of cells, each column starting at one place
// whatever the lengths of the cells above and below. The last cell of a
// row runs free.
func writeColumns(b *strings.Builder, rows [][]string) {
	var widths []int
	for _, r := range rows {
		for i, cell := range r[:len(r)-1] {
			if i == len(widths) {
				widths = append(widths, 0)
			}
			widths[i] = max(widths[i], len(cell))
		}
	}
	for _, r := range rows {
		b.WriteString(" ")
		for i, cell := range r[:len(r)-1] {
			fmt.Fprintf(b, " %-*s ", widths[i], cell)
		}
		b.WriteString(" " + r[len(r)-1] + "\n")
	}
}
