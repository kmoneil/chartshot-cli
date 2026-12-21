package cli

import (
	"slices"
	"strings"
	"testing"
)

// help csv is its usage, its lead and an index of its parts, a part at
// a time after (t227, t299): runs said its 300 lines, and then its 13
// KB of options, were too much to read before a first chart, and a
// host that cut it never showed the list of parts at its end.
func TestHelpCSVComesAPartAtATime(t *testing.T) {
	short := chartshot("help", "csv").stdout
	if strings.Contains(short, "\nGaps:\n") || strings.Contains(short, "\noptions:\n") ||
		!strings.Contains(short, "\n  gaps       cells that are not numbers, or a fault's, as gaps") ||
		!strings.HasSuffix(short, "\n\nA part: chartshot help csv PART (options for every option, all for the whole).\n") {
		t.Errorf("help csv:\n%s", short)
	}
	gaps := chartshot("help", "csv", "gaps").stdout
	if !strings.HasPrefix(gaps, "Gaps:\nAn empty cell,") || !strings.HasSuffix(gaps, "step), has no gaps between: its line is joined across them.\n") || strings.Contains(gaps, "options:") {
		t.Errorf("help csv gaps:\n%s", gaps)
	}
	// --help with a part is the same; with a file, the help without one.
	if got := chartshot("csv", "--help", "gaps").stdout; got != gaps {
		t.Errorf("csv --help gaps:\n%s", got)
	}
	if got := chartshot("csv", "sales.csv", "--help").stdout; got != short {
		t.Errorf("csv sales.csv --help:\n%s", got)
	}
	// options is every option, as the help of a command in one part
	// lists them, and nothing else.
	options := chartshot("help", "csv", "options").stdout
	if !strings.HasPrefix(options, "options:\n  --accept ") || !strings.Contains(options, "\n  -y COLUMNS ") || !strings.HasSuffix(options, "  --help                      print this\n") {
		t.Errorf("help csv options:\n%s", options)
	}
	if got := chartshot("csv", "--help", "options").stdout; got != options {
		t.Errorf("csv --help options:\n%s", got)
	}
	all := chartshot("help", "csv", "all").stdout
	for _, part := range []string{"no network.\n\nParts of this help, by task:\n", "\n\n" + options + "\nThe file:\n", "\nGaps:\nAn empty cell,", "\nFlows (--type sankey):\n"} {
		if !strings.Contains(all, part) {
			t.Errorf("help csv all lacks %q", part)
		}
	}
	if strings.Contains(all, "A part: chartshot") {
		t.Errorf("help csv all says how to print a part:\n%s", all)
	}
	// --json carries what the text does, and every option.
	r := chartshot("help", "csv", "gaps", "--json")
	if !strings.Contains(r.stdout, `"more":"Gaps:\nAn empty cell,`) {
		t.Errorf("help csv gaps --json: %s", r.stdout)
	}
	r = chartshot("help", "csv", "--json")
	if !strings.Contains(r.stdout, `"more":"Parts of this help, by task:\n`) || !strings.Contains(r.stdout, `{"name":"-y","value":"COLUMNS",`) {
		t.Errorf("help csv --json: %s", r.stdout)
	}
	// Every help has its options alone, in parts or not, since the
	// guide says so of every command.
	if r := chartshot("help", "thin", "options"); r.code != exitOK || !strings.HasPrefix(r.stdout, "options:\n  -n ") || strings.Contains(r.stdout, "usage:") {
		t.Errorf("help thin options: %+v", r)
	}
	if r := chartshot("help", "thin", "dates"); r.code != exitUsage || !strings.Contains(r.stderr, "the help of thin is one part, and was given dates") {
		t.Errorf("help thin dates: %+v", r)
	}
	if r := chartshot("help", "csv", "option"); r.code != exitUsage || !strings.Contains(r.stderr, "no part `option` in the help of csv; did you mean `options`?") ||
		!strings.Contains(r.stderr, ", draw, options, and all") {
		t.Errorf("help csv option: %+v", r)
	}
	// An option's name is the part whose task lists it, as the parts
	// table says: --scale is under numbers (t366).
	numbers := chartshot("help", "csv", "numbers")
	if r := chartshot("help", "csv", "scale"); r.code != 0 || r.stdout != numbers.stdout {
		t.Errorf("help csv scale: %+v", r)
	}
}

// A command's first read, `chartshot help NAME`, fits what a host shows
// of a command's output, so the part an agent needs is never cut off
// (t299: help csv and the guide were cut short in whole). A
// help past it is put in parts, which its first read names. Moved with
// a reason only, as the guide's budget is.
const firstRead = 4_000

func TestEveryCommandsFirstReadFits(t *testing.T) {
	for _, c := range table {
		help := chartshot("help", c.Name).stdout
		if len(help) > firstRead {
			t.Errorf("help %s is %d bytes, past a first read's %d", c.Name, len(help), firstRead)
		}
		if len(c.Parts) == 0 {
			if c.More != "" || c.Tasks != nil {
				t.Errorf("%s has a rest or tasks and no parts", c.Name)
			}
			continue
		}
		// Each headed part of More is named, in order: a part added with
		// no name, or a heading changed, fails here and not in the help.
		if parts := partsOf(&c); len(parts) != len(c.Parts) {
			t.Errorf("%s's help has %d parts named and %d headed", c.Name, len(c.Parts), len(headingLine.FindAllString(c.More, -1)))
		}
		if slices.Contains(c.Parts, optionsPart) || slices.Contains(c.Parts, allParts) {
			t.Errorf("%s names a part %s or %s, which help prints otherwise", c.Name, optionsPart, allParts)
		}
		way := "\n\nA part: chartshot help " + c.Name + " PART (options for every option, all for the whole).\n"
		if !strings.HasSuffix(help, way) || strings.Contains(help, "\noptions:\n") {
			t.Errorf("help %s does not end by saying how to print a part, or holds its options:\n%s", c.Name, help)
		}
		for _, p := range c.Parts {
			if !strings.Contains(help, "\n  "+p+" ") {
				t.Errorf("help %s does not name its part %s", c.Name, p)
			}
		}
		// The whole is the first read, but its way out, its options and
		// every part.
		all := chartshot("help", c.Name, "all").stdout
		options := chartshot("help", c.Name, "options").stdout
		if !strings.HasPrefix(all, help[:len(help)-len(way)+2]) || !strings.Contains(all, "\n\n"+options+"\n") || !strings.HasSuffix(all, c.More+"\n") {
			t.Errorf("help %s all:\n%s", c.Name, all)
		}
	}
}
