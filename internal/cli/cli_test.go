package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kmoneil/chartshot-cli/internal/buildinfo"
	"github.com/kmoneil/chartshot-cli/internal/exitcode"
	"github.com/kmoneil/chartshot-cli/internal/report"
)

var (
	exitOK    = exitcode.OK.Int()
	exitUsage = exitcode.Usage.Int()
)

// result is what one run left behind.
type result struct {
	code           int
	stdout, stderr string
}

func runWith(table []Command, argv ...string) result {
	var out, errb bytes.Buffer
	code := run(context.Background(), argv, Env{
		Stdin:  strings.NewReader(""),
		Stdout: &out,
		Stderr: &errb,
		Getenv: func(string) string { return "" },
	}, table)
	return unmarked(result{code, out.String(), errb.String()})
}

// unmarked is r, where no output holds the mark of a note that casts
// doubt (doubtMark), which csvAside takes off every note it says: a
// path that says its notes some other way would print it (t325).
func unmarked(r result) result {
	if strings.Contains(r.stdout+r.stderr, doubtMark) {
		panic(fmt.Sprintf("a note's mark reached the output: %q", r.stdout+r.stderr))
	}
	return r
}

func chartshot(argv ...string) result { return runWith(table, argv...) }

func TestNoArgumentsIsAUsageErrorWithTheHelp(t *testing.T) {
	r := chartshot()
	if r.code != exitUsage {
		t.Errorf("exit %d, want %d", r.code, exitUsage)
	}
	if r.stdout != "" {
		t.Errorf("stdout is the result and nothing was asked for, got %q", r.stdout)
	}
	if !strings.Contains(r.stderr, "usage: chartshot <command>") {
		t.Errorf("stderr lacks the usage:\n%s", r.stderr)
	}
}

func TestHelpListsEveryCommand(t *testing.T) {
	want := chartshot("help")
	if want.code != exitOK || want.stderr != "" {
		t.Fatalf("help: exit %d, stderr %q", want.code, want.stderr)
	}
	for _, c := range table {
		if !strings.Contains(want.stdout, "  "+c.Name+" ") || !strings.Contains(want.stdout, c.Summary) {
			t.Errorf("help does not list %q with its summary:\n%s", c.Name, want.stdout)
		}
	}
	for _, spelling := range []string{"--help", "-help", "-h"} {
		if got := chartshot(spelling); got != want {
			t.Errorf("chartshot %s differs from chartshot help: %+v", spelling, got)
		}
	}
}

func TestCommandHelpIsOneTextHoweverItIsAsked(t *testing.T) {
	for _, c := range table {
		want := chartshot("help", c.Name)
		if want.code != exitOK || want.stderr != "" {
			t.Fatalf("help %s: exit %d, stderr %q", c.Name, want.code, want.stderr)
		}
		if !strings.HasPrefix(want.stdout, "usage: chartshot "+c.Name) {
			t.Errorf("help %s does not open with its usage line:\n%s", c.Name, want.stdout)
		}
		// A help in parts has its options in one (t299).
		if !strings.Contains(want.stdout, c.Help) || (c.Parts == nil) != strings.Contains(want.stdout, "\n  --help ") {
			t.Errorf("help %s lacks its help text or --help:\n%s", c.Name, want.stdout)
		}
		for _, argv := range [][]string{{c.Name, "--help"}, {"--help", c.Name}} {
			if got := chartshot(argv...); got != want {
				t.Errorf("chartshot %s differs from chartshot help %s: %+v", strings.Join(argv, " "), c.Name, got)
			}
		}
	}
}

func TestVersion(t *testing.T) {
	want := result{exitOK, buildinfo.Line() + "\n", ""}
	for _, argv := range [][]string{{"version"}, {"--version"}, {"-version"}} {
		if got := chartshot(argv...); got != want {
			t.Errorf("chartshot %s = %+v, want %+v", argv[0], got, want)
		}
	}
	if !strings.HasPrefix(want.stdout, "chartshot ") {
		t.Errorf("the version line does not open with the name: %q", want.stdout)
	}
}

func TestMistakesNameTheNearMiss(t *testing.T) {
	cases := []struct {
		argv []string
		want []string // each must be in stderr
		not  string   // must not be, when set
	}{
		{[]string{"verion"}, []string{"unknown command `verion`; did you mean `version`?", "run `chartshot help`"}, ""},
		{[]string{"hlep"}, []string{"did you mean `help`?"}, ""},
		{[]string{"ver"}, []string{"did you mean `version`?"}, ""},
		{[]string{"zzzzzz"}, []string{"unknown command `zzzzzz`\n", "run `chartshot help`"}, "did you mean"},
		{[]string{"help", "verion"}, []string{"unknown command `verion`; did you mean `version`?"}, ""},
		{[]string{"--verion"}, []string{"unknown option `--verion`; did you mean `--version`?"}, ""},
		{[]string{"--nope"}, []string{"unknown option `--nope`\n"}, "did you mean"},
		{[]string{"version", "--hlep"}, []string{"chartshot version: unknown option `--hlep`; did you mean `--help`?", "run `chartshot help version`"}, ""},
		{[]string{"version", "now"}, []string{"chartshot version: takes no arguments, and was given: now"}, ""},
		{[]string{"help", "version", "help"}, []string{"chartshot help: the help of version is one part, and was given help"}, ""},
		{[]string{"help", "csv", "dtaes"}, []string{"chartshot help: no part `dtaes` in the help of csv; did you mean `dates`?", "the parts are file, dates, numbers,"}, ""},
		{[]string{"help", "csv", "dates", "gaps"}, []string{"chartshot help: takes a command and a part of its help, and was given 3: csv dates gaps"}, ""},
	}
	for _, c := range cases {
		r := chartshot(c.argv...)
		name := "chartshot " + strings.Join(c.argv, " ")
		if r.code != exitUsage {
			t.Errorf("%s: exit %d, want %d", name, r.code, exitUsage)
		}
		if r.stdout != "" {
			t.Errorf("%s: a mistake wrote to stdout: %q", name, r.stdout)
		}
		for _, w := range c.want {
			if !strings.Contains(r.stderr, w) {
				t.Errorf("%s: stderr lacks %q:\n%s", name, w, r.stderr)
			}
		}
		if c.not != "" && strings.Contains(r.stderr, c.not) {
			t.Errorf("%s: stderr guesses where nothing is near:\n%s", name, r.stderr)
		}
	}
}

func TestTheTableIsWellFormed(t *testing.T) {
	seen := map[string]bool{}
	for _, c := range table {
		if c.Name == "" || c.Name != strings.ToLower(c.Name) || strings.ContainsAny(c.Name, " -") {
			t.Errorf("command name %q: want one lower-case word", c.Name)
		}
		if seen[c.Name] {
			t.Errorf("command %q is in the table twice", c.Name)
		}
		seen[c.Name] = true
		if c.Summary == "" || strings.HasSuffix(c.Summary, ".") || strings.Contains(c.Summary, "\n") {
			t.Errorf("%s: summary %q: want one line with no full stop", c.Name, c.Summary)
		}
		if strings.TrimSpace(c.Help) == "" || c.Help != strings.TrimSpace(c.Help) {
			t.Errorf("%s: help is empty or has space around it", c.Name)
		}
		if c.Bind == nil {
			t.Fatalf("%s: no Bind", c.Name)
		}
		fs := flag.NewFlagSet(c.Name, flag.ContinueOnError)
		if c.Bind(fs) == nil {
			t.Errorf("%s: Bind returned no Run", c.Name)
		}
		fs.VisitAll(func(f *flag.Flag) {
			if f.Name == "help" || f.Name == "json" {
				t.Errorf("%s declares --%s, which every command has already", c.Name, f.Name)
			}
			if f.Usage == "" {
				t.Errorf("%s: option %s says nothing in the help", c.Name, dashed(f.Name))
			}
		})
	}
}

// drawTable holds a command shaped as render will be, to test how options
// are read: a path, two whole numbers one of which is -h, and an option
// that stands alone.
func drawTable(got *string) []Command {
	return []Command{{
		Name:    "draw",
		Summary: "a command for the tests",
		Args:    "FILE",
		Help:    "Draws nothing.",
		Bind: func(fs *flag.FlagSet) Run {
			out := fs.String("o", "", "write the image to `file`")
			w := fs.Int("w", 600, "the width in `pixels`")
			h := fs.Int("h", 400, "the height in `pixels`")
			svg := fs.Bool("svg", false, "draw an SVG")
			theme := fs.String("theme", "default", "the `name` of a theme")
			return func(_ context.Context, inv *Invocation) report.Report {
				*got = fmt.Sprintf("o=%s w=%d h=%d svg=%t theme=%s args=%q", *out, *w, *h, *svg, *theme, inv.Args)
				return report.Report{Text: "drawn\n"}
			}
		},
	}, helpCommand}
}

func TestOptionsAreReadWhereverTheyStand(t *testing.T) {
	cases := []struct {
		argv []string
		want string
	}{
		{[]string{"a.json"}, `o= w=600 h=400 svg=false theme=default args=["a.json"]`},
		{[]string{"a.json", "-o", "a.png"}, `o=a.png w=600 h=400 svg=false theme=default args=["a.json"]`},
		{[]string{"-o", "a.png", "a.json"}, `o=a.png w=600 h=400 svg=false theme=default args=["a.json"]`},
		{[]string{"-w", "800", "a.json", "-h", "300", "--svg", "--theme", "dark"}, `o= w=800 h=300 svg=true theme=dark args=["a.json"]`},
		{[]string{"a.json", "--w=800", "-theme=dark", "--svg=false"}, `o= w=800 h=400 svg=false theme=dark args=["a.json"]`},
		{[]string{"-", "-o", "-"}, `o=- w=600 h=400 svg=false theme=default args=["-"]`},
		{[]string{"--svg", "a.json", "b.json"}, `o= w=600 h=400 svg=true theme=default args=["a.json" "b.json"]`},
		{[]string{"-o", "a.png", "--", "-odd-name.json", "--svg"}, `o=a.png w=600 h=400 svg=false theme=default args=["-odd-name.json" "--svg"]`},
		{[]string{"-o", "--svg", "a.json"}, `o=--svg w=600 h=400 svg=false theme=default args=["a.json"]`},
		// --help with a value is read as a bool option's is (t98).
		{[]string{"a.json", "--help=false"}, `o= w=600 h=400 svg=false theme=default args=["a.json"]`},
		{[]string{"--help", "a.json", "--help=0"}, `o= w=600 h=400 svg=false theme=default args=["a.json"]`},
	}
	for _, c := range cases {
		var got string
		r := runWith(drawTable(&got), append([]string{"draw"}, c.argv...)...)
		if r.code != exitOK || r.stderr != "" {
			t.Errorf("draw %s: exit %d, stderr %q", strings.Join(c.argv, " "), r.code, r.stderr)
			continue
		}
		if got != c.want {
			t.Errorf("draw %s:\n got %s\nwant %s", strings.Join(c.argv, " "), got, c.want)
		}
	}
}

func TestOptionMistakesSayWhatIsWrong(t *testing.T) {
	cases := []struct {
		argv []string
		want string
	}{
		{[]string{"a.json", "--thme", "dark"}, "chartshot draw: unknown option `--thme`; did you mean `--theme`?"},
		{[]string{"a.json", "-svgg"}, "unknown option `--svgg`; did you mean `--svg`?"},
		{[]string{"a.json", "-x"}, "unknown option `-x`\n"},
		{[]string{"a.json", "-o"}, "option `-o` needs a value"},
		{[]string{"a.json", "-w", "wide"}, "option `-w` does not take \"wide\": not a value it reads"},
		{[]string{"a.json", "--svg=maybe"}, "option `--svg` does not take \"maybe\""},
		// -h is the height here, so with no number after it this is a
		// missing value and not a request for help.
		{[]string{"a.json", "-h"}, "option `-h` needs a value"},
		// Not "unknown option `--help`; did you mean `--help`?" (t98).
		{[]string{"a.json", "--help=maybe"}, "option `--help` does not take \"maybe\": not a value it reads"},
	}
	for _, c := range cases {
		var got string
		r := runWith(drawTable(&got), append([]string{"draw"}, c.argv...)...)
		name := "draw " + strings.Join(c.argv, " ")
		if r.code != exitUsage || r.stdout != "" || got != "" {
			t.Errorf("%s: exit %d, stdout %q, ran %q; want a usage error and nothing run", name, r.code, r.stdout, got)
		}
		if !strings.Contains(r.stderr, c.want) || !strings.Contains(r.stderr, "run `chartshot help draw`") {
			t.Errorf("%s: stderr lacks %q or where to look:\n%s", name, c.want, r.stderr)
		}
	}
}

func TestHelpOfACommandListsItsOptions(t *testing.T) {
	var got string
	tbl := drawTable(&got)
	r := runWith(tbl, "draw", "a.json", "--help")
	if r.code != exitOK || r.stderr != "" || got != "" {
		t.Fatalf("draw --help: exit %d, stderr %q, ran %q", r.code, r.stderr, got)
	}
	want := "usage: chartshot draw FILE\n\nDraws nothing.\n\noptions:\n" +
		"  -h PIXELS     the height in pixels\n" +
		"  -o FILE       write the image to file\n" +
		"  --svg         draw an SVG\n" +
		"  --theme NAME  the name of a theme\n" +
		"  -w PIXELS     the width in pixels\n" +
		"  --json        print one JSON object on stdout, and nothing on stderr\n" +
		"  --help        print this\n"
	if r.stdout != want {
		t.Errorf("draw --help:\n got:\n%s\nwant:\n%s", r.stdout, want)
	}
	// A command with no -h of its own reads -h as help.
	if h := runWith(tbl, "help", "-h"); h.code != exitOK || !strings.HasPrefix(h.stdout, "usage: chartshot help") {
		t.Errorf("help -h: %+v", h)
	}
	// With a value that says yes, as a bool option reads one (t98).
	for _, argv := range [][]string{{"draw", "a.json", "--help=true"}, {"draw", "-help=1", "a.json"}, {"help", "-h=true"}} {
		if h := runWith(tbl, argv...); h.code != exitOK || !strings.HasPrefix(h.stdout, "usage: chartshot "+argv[0]) || got != "" {
			t.Errorf("%q: exit %d, stdout %q, ran %q", argv, h.code, h.stdout, got)
		}
	}
}

// The size has its long names too, as the API and the MCP tools name it:
// each sets what its short one does, is listed beside it, and is near
// to a slip of the long one (t71).
func TestTheSizeHasLongNames(t *testing.T) {
	fs := flag.NewFlagSet("t", flag.ContinueOnError)
	o := bindChart(fs)
	if _, _, err := parse(fs, []string{"--width", "300", "--height=200", "--pixel-ratio", "2"}); err != nil {
		t.Fatal(err)
	}
	if req := o.request(nil, "png"); req.Width == nil || *req.Width != 300 || req.Height == nil || *req.Height != 200 ||
		req.PixelRatio == nil || *req.PixelRatio != 2 {
		t.Errorf("request: %+v", req)
	}
	for _, name := range []string{"render", "validate", "url"} {
		help := chartshot("help", name, "options").stdout
		for _, row := range []string{"  -w, --width PIXELS ", "  -h, --height PIXELS ", "  --dpr, --pixel-ratio RATIO "} {
			if strings.Count(help, row) != 1 {
				t.Errorf("help %s lacks %q once:\n%s", name, row, help)
			}
		}
		if strings.Contains(help, "\n  --width") || strings.Contains(help, "\n  --height") {
			t.Errorf("help %s lists a long name on its own:\n%s", name, help)
		}
	}
	if r := chartshot("render", "a.json", "--widht", "300"); !strings.Contains(r.stderr, "unknown option `--widht`; did you mean `--width`?") {
		t.Errorf("--widht: %q", r.stderr)
	}
}

func TestNearest(t *testing.T) {
	names := []string{"render", "validate", "url", "examples", "skill", "version", "help"}
	cases := []struct {
		given string
		want  string
	}{
		{"rendr", "render"},
		{"redner", "render"},
		{"validat", "validate"},
		{"val", "validate"},
		{"example", "examples"},
		{"skil", "skill"},
		{"urls", "url"},
		{"x", ""},
		{"ur", "url"},
		{"chart", ""},
		{"", ""},
	}
	// Two edits are two letters swapped or changed, or two dropped from a
	// long word, and not a word a letter or two shorter (t237).
	flags := []string{"-o", "--to", "--locale", "--height", "--title", "--labels", "--customer_id"}
	for _, c := range []struct{ given, want string }{
		{"--log", ""},
		{"--logscale", ""},
		{"--hieght", "--height"},
		{"--titel", "--title"},
		{"--custmr_id", "--customer_id"},
		{"--labls", "--labels"},
	} {
		if got := strings.Join(nearest(c.given, flags), ","); got != c.want {
			t.Errorf("nearest(%q) = %q, want %q", c.given, got, c.want)
		}
	}
	for _, c := range cases {
		got := strings.Join(nearest(c.given, names), ",")
		if got != c.want {
			t.Errorf("nearest(%q) = %q, want %q", c.given, got, c.want)
		}
	}
	// A CSV's headers are any text: a slip is a character, not a byte (t98).
	for given, want := range map[string]string{"Kuche": "Küché", "売高": "売上高", "Datum": ""} {
		if got := strings.Join(nearest(given, []string{"Küché", "売上高", "日付"}), ","); got != want {
			t.Errorf("nearest(%q) = %q, want %q", given, got, want)
		}
	}
	if got := didYouMean([]string{"a", "b", "c"}); got != "; did you mean `a`, `b` or `c`?" {
		t.Errorf("didYouMean of three = %q", got)
	}
}

// object is the --json object as a caller would read it.
type object struct {
	Chartshot int               `json:"chartshot"`
	Command   string            `json:"command"`
	Exit      int               `json:"exit"`
	Outputs   []json.RawMessage `json:"outputs"`
	Warnings  []json.RawMessage `json:"warnings"`
	Error     *report.Error     `json:"error"`
	Build     *report.Build     `json:"build"`
	Commands  []report.Command  `json:"commands"`
	Exits     []report.Exit     `json:"exits"`
	Inputs    []report.Input    `json:"inputs"`
	// raw is the line as it was printed, for a field no test reads alone.
	raw string
}

// parseObject checks that a run under --json left one line of JSON on
// stdout, nothing on stderr, and an exit status that agrees with the
// object's own.
func parseObject(t *testing.T, name string, r result) object {
	t.Helper()
	if r.stderr != "" {
		t.Errorf("%s: --json wrote to stderr: %q", name, r.stderr)
	}
	if strings.Count(r.stdout, "\n") != 1 || !strings.HasSuffix(r.stdout, "\n") {
		t.Fatalf("%s: stdout is not one line: %q", name, r.stdout)
	}
	var o object
	dec := json.NewDecoder(strings.NewReader(r.stdout))
	if err := dec.Decode(&o); err != nil {
		t.Fatalf("%s: stdout is not the object: %v\n%s", name, err, r.stdout)
	}
	if o.Chartshot != report.Schema {
		t.Errorf("%s: \"chartshot\" is %d, want %d", name, o.Chartshot, report.Schema)
	}
	if o.Exit != r.code {
		t.Errorf("%s: the object says exit %d and the process exited %d", name, o.Exit, r.code)
	}
	if o.Outputs == nil || o.Warnings == nil {
		t.Errorf("%s: outputs or warnings is null, want an array: %s", name, r.stdout)
	}
	o.raw = strings.TrimSuffix(r.stdout, "\n")
	return o
}

func TestEveryCommandTakesJSON(t *testing.T) {
	for _, c := range table {
		d := describe(&c)
		n := len(d.Options)
		if n < 2 || d.Options[n-2].Name != "--json" || d.Options[n-1].Name != "--help" {
			t.Errorf("%s: its options do not end with --json and --help: %+v", c.Name, d.Options)
		}
		o := parseObject(t, c.Name+" --help --json", chartshot(c.Name, "--help", "--json"))
		if o.Command != c.Name || len(o.Commands) != 1 || o.Commands[0].Name != c.Name {
			t.Errorf("%s --help --json does not describe %s: %+v", c.Name, c.Name, o)
		}
	}
}

func TestHelpJSONIsTheCommandTable(t *testing.T) {
	o := parseObject(t, "help --json", chartshot("help", "--json"))
	if o.Command != "help" || o.Exit != exitOK || o.Error != nil {
		t.Errorf("help --json: %+v", o)
	}
	if len(o.Commands) != len(table) {
		t.Fatalf("help --json lists %d commands and the table has %d", len(o.Commands), len(table))
	}
	for i, c := range table {
		got := o.Commands[i]
		if got.Name != c.Name || got.Summary != c.Summary || got.Help != c.Help || !strings.HasPrefix(got.Usage, "chartshot "+c.Name) {
			t.Errorf("help --json: command %d is %+v, want %s as the table has it", i, got, c.Name)
		}
		for _, opt := range got.Options {
			if !strings.HasPrefix(opt.Name, "-") || opt.Help == "" {
				t.Errorf("help --json: %s: an option with no dash or no help: %+v", c.Name, opt)
			}
		}
	}
	all := exitcode.All()
	if len(o.Exits) != len(all) {
		t.Fatalf("help --json lists %d exit statuses and there are %d", len(o.Exits), len(all))
	}
	for i, c := range all {
		if o.Exits[i] != (report.Exit{Exit: c.Int(), Name: c.Name(), Description: c.Description()}) {
			t.Errorf("help --json: exit %d is %+v", i, o.Exits[i])
		}
	}
	one := parseObject(t, "help version --json", chartshot("help", "version", "--json"))
	if len(one.Commands) != 1 || one.Commands[0].Name != "version" || one.Exits != nil {
		t.Errorf("help version --json: %+v", one)
	}
}

func TestHelpTextListsEveryExitStatus(t *testing.T) {
	help := chartshot("help").stdout
	for _, c := range exitcode.All() {
		line := fmt.Sprintf("  %d  %-*s  %s\n", c.Int(), len("malformed_input"), c.Name(), c.Description())
		if !strings.Contains(help, line) {
			t.Errorf("help lacks the line for exit %d:\n%q\nin:\n%s", c.Int(), line, help)
		}
	}
}

func TestVersionJSON(t *testing.T) {
	want := parseObject(t, "version --json", chartshot("version", "--json"))
	version, commit, modified := buildinfo.Info()
	if want.Command != "version" || want.Exit != exitOK || want.Build == nil {
		t.Fatalf("version --json: %+v", want)
	}
	b := *want.Build
	if b.Version != version || b.Commit != commit || b.Modified != modified || b.Go == "" || b.OS == "" || b.Arch == "" {
		t.Errorf("version --json: build is %+v", b)
	}
	// --json may come first, and may be spelled with one dash or a value.
	for _, argv := range [][]string{{"--json", "version"}, {"-json", "version"}, {"version", "--json=true"}, {"--json", "--version"}} {
		r := chartshot(argv...)
		if got := parseObject(t, strings.Join(argv, " "), r); got.Build == nil || *got.Build != b {
			t.Errorf("chartshot %s: %s", strings.Join(argv, " "), r.stdout)
		}
	}
	if r := chartshot("version", "--json=false"); r.stdout != buildinfo.Line()+"\n" {
		t.Errorf("version --json=false is not the text: %q", r.stdout)
	}
}

func TestMistakesUnderJSONAreTheObject(t *testing.T) {
	cases := []struct {
		argv    []string
		command string
		detail  string
		hint    string
	}{
		{[]string{"verion", "--json"}, "", "unknown command `verion`; did you mean `version`?", "run `chartshot help` for the commands"},
		{[]string{"--json", "verion"}, "", "unknown command `verion`; did you mean `version`?", "run `chartshot help` for the commands"},
		{[]string{"--json"}, "", "no command given", "run `chartshot help` for the commands"},
		{[]string{"--jsn", "--json"}, "", "unknown option `--jsn`; did you mean `--json`?", "run `chartshot help` for the commands"},
		{[]string{"version", "--json", "--hlep"}, "version", "unknown option `--hlep`; did you mean `--help`?", "run `chartshot help version` for how it is called"},
		{[]string{"version", "now", "--json"}, "version", "takes no arguments, and was given: now", "run `chartshot help version` for how it is called"},
		{[]string{"help", "nope", "--json"}, "help", "unknown command `nope`", "run `chartshot help` for the commands"},
	}
	for _, c := range cases {
		name := "chartshot " + strings.Join(c.argv, " ")
		o := parseObject(t, name, chartshot(c.argv...))
		if o.Exit != exitUsage || o.Command != c.command {
			t.Errorf("%s: exit %d, command %q; want %d, %q", name, o.Exit, o.Command, exitUsage, c.command)
		}
		if o.Error == nil {
			t.Errorf("%s: no error in the object", name)
			continue
		}
		if o.Error.Code != report.CodeUsage || o.Error.Detail != c.detail || o.Error.Hint != c.hint || o.Error.Title == "" {
			t.Errorf("%s: error is %+v", name, *o.Error)
		}
	}
}

func TestJSONIsDecidedByTheOptionsOnceTheyAreRead(t *testing.T) {
	var got string
	tbl := drawTable(&got)
	// Here --json is the value of -o, a file name, and not the option.
	r := runWith(tbl, "draw", "a.json", "-o", "--json")
	if r.code != exitOK || r.stdout != "drawn\n" || r.stderr != "" {
		t.Errorf("draw a.json -o --json: %+v", r)
	}
	if !strings.Contains(got, "o=--json") {
		t.Errorf("-o did not take --json as its value: %s", got)
	}
	// After --, --json is an argument.
	r = runWith(tbl, "draw", "--", "--json")
	if r.stdout != "drawn\n" || !strings.Contains(got, `args=["--json"]`) {
		t.Errorf("draw -- --json: %+v, ran %s", r, got)
	}
	// And where it is the option, the text is not written.
	r = runWith(tbl, "draw", "a.json", "--json")
	o := parseObject(t, "draw a.json --json", r)
	if o.Command != "draw" || o.Exit != exitOK || o.Error != nil {
		t.Errorf("draw a.json --json: %+v", o)
	}
}

// A command that panics exits 9 with the internal error, never Go's 2
// (a file); --json is still one object, and the stack goes to stderr
// only without it (t89).
func TestAPanicIsTheInternalError(t *testing.T) {
	tbl := []Command{{
		Name:    "crash",
		Summary: "a command for the tests",
		Help:    "Panics.",
		Bind: func(*flag.FlagSet) Run {
			return func(context.Context, *Invocation) report.Report {
				var list []int
				_ = list[len(list)-1]
				return report.Report{}
			}
		},
	}}
	r := runWith(tbl, "crash")
	if r.code != exitcode.Unavailable.Int() || r.stdout != "" ||
		!strings.HasPrefix(r.stderr, "chartshot crash: chartshot itself failed: runtime error: index out of range [-1] (internal)\n"+
			"a bug in chartshot, not in what it was given: please report it, with the command, at https://github.com/kmoneil/chartshot-cli/issues\n"+
			"goroutine ") ||
		!strings.Contains(r.stderr, "TestAPanicIsTheInternalError") {
		t.Errorf("%+v", r)
	}
	o := parseObject(t, "crash --json", runWith(tbl, "crash", "--json"))
	if o.Command != "crash" || o.Exit != exitcode.Unavailable.Int() || o.Error == nil ||
		o.Error.Code != report.CodeInternal || o.Error.Detail != "runtime error: index out of range [-1]" {
		t.Errorf("%+v", o)
	}
}

// A render worker's panic, on a goroutine of its own, is that input's
// row: failed, exit 9, the internal error, and the stack kept (t89).
func TestAPanicInARenderWorkerIsItsRow(t *testing.T) {
	inTempDir(t, map[string]string{"a.json": bars})
	j := job{input: "a.json", dest: destination{path: "a.png", format: "png"}}
	pace := func() *pacer { panic("no pace") }
	var row report.Input
	var rep report.Report
	done := make(chan struct{})
	go func() {
		defer close(done)
		run := &batchRun{ctx: context.Background(), inv: &Invocation{}, chart: &chartOptions{}, pace: pace}
		row, rep, _ = run.drawOne(j, func() bool { return true })
	}()
	<-done
	if row.Result != report.ResultFailed || row.Exit != exitcode.Unavailable || row.Error == nil ||
		row.Error.Code != report.CodeInternal || row.Error.Detail != "no pace" || !strings.Contains(rep.Stack, "drawReport") {
		t.Errorf("row %+v, stack %q", row, rep.Stack)
	}
	if got := batchReport([]report.Input{row}, []report.Report{rep}); got.Stack != rep.Stack || got.Exit != exitcode.Unavailable {
		t.Errorf("the run's report lost the stack or the exit: %+v", got)
	}
}

// TestMain gives the tests a home of their own: the user's config and
// cache directories are under it, so no test reads the credentials or
// the kept answers of whoever runs them, or leaves its own behind.
func TestMain(m *testing.M) {
	home, err := os.MkdirTemp("", "chartshot-cli-test-home")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	for name, value := range map[string]string{
		"HOME":            home,
		"XDG_CONFIG_HOME": filepath.Join(home, ".config"),
		"XDG_CACHE_HOME":  filepath.Join(home, ".cache"),
		"AppData":         filepath.Join(home, "AppData", "Roaming"),
		"LocalAppData":    filepath.Join(home, "AppData", "Local"),
	} {
		_ = os.Setenv(name, value)
	}
	code := m.Run()
	_ = os.RemoveAll(home)
	os.Exit(code)
}

// An option quoted with its value as one word is said as it was typed,
// with the two ways to type it (t116): `--w 800` was never typed.
func TestAnOptionQuotedWithItsValueIsSaidAsTyped(t *testing.T) {
	r := chartshot("render", "a.json", "-w 800", "-o", "x.png")
	if want := "chartshot render: unknown option `-w 800`: an option and its value are two words, -w 800, or one with =, -w=800\n"; r.code != exitUsage || !strings.HasPrefix(r.stderr, want) {
		t.Errorf("%+v\nwant %s", r, want)
	}
	if r := chartshot("render", "a.json", "--nope 1"); !strings.Contains(r.stderr, "unknown option `--nope 1`") {
		t.Errorf("%+v", r)
	}
}

// A stdout that cannot be written is exit 2 and said, with --json and
// without (t527): a file opened only to read stands for a full disk.
func TestAnUnwritableStdoutIsExit2(t *testing.T) {
	path := filepath.Join(t.TempDir(), "out.json")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"csv", "-"}, {"csv", "-", "--json"}, {"version"}, {"help", "csv"}} {
		out, err := os.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		var errb bytes.Buffer
		code := run(context.Background(), args, Env{
			Stdin:  strings.NewReader(signupsCSV),
			Stdout: out,
			Stderr: &errb,
			Getenv: func(string) string { return "" },
		}, table)
		_ = out.Close()
		if code != exitcode.File.Int() || !strings.HasSuffix(errb.String(), " (unwritable_output)\n") {
			t.Errorf("%v: exit %d, stderr %q", args, code, errb.String())
		}
	}
}
