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
		"A long help (csv's) ends with a list of its parts: with one of them,\n" +
		"`chartshot help csv dates` prints that part alone, and all every part.\n" +
		"With --json the same comes as data: each command with its options.",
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
		if len(cmd.Parts) == 0 {
			return inv.usagef("the help of %s is one part, and was given %s", cmd.Name, part)
		}
		if part != "all" && !slices.Contains(cmd.Parts, part) {
			rep := inv.usagef("no part `%s` in the help of %s%s", part, cmd.Name, didYouMean(nearest(part, cmd.Parts)))
			rep.Error.Hint = "the parts are " + strings.Join(cmd.Parts, ", ") + ", and all"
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

// partList is the list a long help gives in its parts' place: the name
// of each, and its heading.
func partList(cmd *Command, parts []helpPart) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Each part of the rest by itself: chartshot help %s PART, or all for\nevery part.\n", cmd.Name)
	rows := make([][]string, len(parts))
	for i, p := range parts {
		rows[i] = []string{p.name, p.heading}
	}
	writeColumns(&b, rows)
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

// commandHelp is the report of one command's help: where its More is in
// parts, with a list of them in More's place, or with part (a name of
// one) that part alone, and with all the whole. --json carries what the
// text does.
func commandHelp(cmd *Command, part string) report.Report {
	d := describe(cmd)
	if parts := partsOf(cmd); parts != nil && part != "all" {
		if at := slices.IndexFunc(parts, func(p helpPart) bool { return p.name == part }); at >= 0 {
			d.More = parts[at].text
			return report.Report{Text: d.More + "\n", Commands: []report.Command{d}}
		}
		d.More = partList(cmd, parts)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "usage: %s\n\n%s\n\noptions:\n", d.Usage, d.Help)
	rows := make([][]string, len(d.Options))
	for i, o := range d.Options {
		name := strings.Join(append([]string{o.Name}, o.Aliases...), ", ")
		if o.Value != "" {
			name += " " + o.Value
		}
		rows[i] = []string{name, o.Help}
	}
	writeColumns(&b, rows)
	if d.More != "" {
		b.WriteString("\n" + d.More + "\n")
	}
	return report.Report{Text: b.String(), Commands: []report.Command{d}}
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
