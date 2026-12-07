package cli

import (
	"context"
	"flag"
	"fmt"
	"strings"

	"github.com/kmoneil/chartshot-cli/internal/api"
	"github.com/kmoneil/chartshot-cli/internal/report"
)

var examplesCommand = Command{
	Name:    "examples",
	Summary: "list the example charts, or print one's option to start from",
	Args:    "[name]",
	Help: "With no name, lists the examples, a line each: its name, the type of\n" +
		"chart it draws, and what it is for. With one, prints that example's\n" +
		"option on stdout, ready to change and to send:\n" +
		"\n" +
		"    chartshot examples bar > option.json\n" +
		"    chartshot examples bar | chartshot render - -o bar.png\n" +
		"\n" +
		"The name is an example's (line-steps); a chart type's, which gives\n" +
		"that type's own example (effectScatter); or a form's, such as\n" +
		"waterfall or slope, built on a type. Each example draws with nothing\n" +
		"to warn about. They are the server's, kept in the user's cache directory\n" +
		"for as long as it says (an hour), so asking again costs nothing. When\n" +
		"the server cannot be asked, the examples built into chartshot stand in,\n" +
		"and stderr says so: they need no network, and may be older.",
	Bind: func(fs *flag.FlagSet) Run {
		net := bindNet(fs)
		return func(ctx context.Context, inv *Invocation) report.Report {
			if len(inv.Args) > 1 {
				return inv.usagef("prints one example a call, and was given %d: %s", len(inv.Args), strings.Join(inv.Args, " "))
			}
			c, rep := net.client(inv)
			if rep != nil {
				return *rep
			}
			src := &exampleSource{c: c, now: inv.now}
			if len(inv.Args) == 0 {
				rep = listExamples(ctx, src)
			} else {
				rep = oneExample(ctx, inv, src, inv.Args[0])
			}
			if note := src.note(); note != "" && rep.Error == nil {
				rep.Aside = "chartshot examples: " + note + "\n" + rep.Aside
			}
			return *rep
		}
	},
}

// listExamples is the list: a line each, and a row each under --json.
func listExamples(ctx context.Context, src *exampleSource) *report.Report {
	x, err := src.index(ctx)
	if err != nil {
		rep := failure(err, src.c.BaseURL)
		return &rep
	}
	rep := &report.Report{}
	var rows [][]string
	for _, e := range x.All() {
		rep.Examples = append(rep.Examples, report.Example(e))
		what := e.About
		if what == "" {
			what = e.Name
		}
		rows = append(rows, []string{e.Slug, e.Type, what})
	}
	var b strings.Builder
	writeColumns(&b, rows)
	rep.Text = b.String()
	return rep
}

// oneExample is the option of the example a name means, on stdout.
func oneExample(ctx context.Context, inv *Invocation, src *exampleSource, name string) *report.Report {
	x, err := src.index(ctx)
	if err != nil {
		rep := failure(err, src.c.BaseURL)
		return &rep
	}
	e, ok := x.Find(name)
	if !ok {
		rep := usage(inv.Command.Name, fmt.Sprintf("no example or chart type is called `%s`%s",
			name, didYouMean(nearest(name, x.Names()))))
		rep.Error.Hint = "run `chartshot examples` for the list"
		return &rep
	}
	option, err := src.option(ctx, e)
	if err != nil {
		rep := failure(err, src.c.BaseURL)
		return &rep
	}
	rep := &report.Report{
		Examples: []report.Example{report.Example(e)},
		Option:   option,
		Text:     string(option),
	}
	if e.Width != api.DefaultWidth || e.Height != api.DefaultHeight {
		// The option does not hold its size, and this one is drawn at
		// another than the default; said on stderr, so stdout stays the
		// option alone.
		rep.Aside = fmt.Sprintf("chartshot examples: %s is drawn at %d by %d: render it with -w %d -h %d\n",
			e.Slug, e.Width, e.Height, e.Width, e.Height)
	}
	return rep
}
