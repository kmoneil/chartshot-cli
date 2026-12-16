package cli

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/kmoneil/chartshot-cli/internal/api"
	"github.com/kmoneil/chartshot-cli/internal/api/apitest"
	"github.com/kmoneil/chartshot-cli/internal/cred"
	"github.com/kmoneil/chartshot-cli/internal/examples"
	"github.com/kmoneil/chartshot-cli/internal/exitcode"
	"github.com/kmoneil/chartshot-cli/internal/report"
	"github.com/kmoneil/chartshot-cli/internal/skill"
)

func TestSkillPrintsTheShortGuideATopicOrTheWhole(t *testing.T) {
	short := chartshot("skill")
	if short.code != 0 || short.stdout != skill.Short() || short.stderr != "" {
		t.Fatalf("%+v", short)
	}
	render, _ := skill.Topic("render")
	url, _ := skill.Topic("url")
	if r := chartshot("skill", "render"); r.code != 0 || r.stdout != render {
		t.Errorf("skill render: %+v", r)
	}
	if r := chartshot("skill", "render", "url"); r.code != 0 || r.stdout != render+url {
		t.Errorf("skill render url: %d, %d bytes", r.code, len(r.stdout))
	}
	// The whole guide opens by saying it is no first read (t299).
	if r := chartshot("skill", "--all"); r.code != 0 || r.stdout != wholeGuide()+skill.Text ||
		!regexp.MustCompile("^This is the whole guide \\([0-9]+ KB\\), not a first read: `chartshot skill` is the short guide, and `chartshot skill TOPIC` one topic.\n\n---\n").MatchString(r.stdout) {
		t.Errorf("skill --all: %d, %d bytes", r.code, len(r.stdout))
	}
	o := parseObject(t, "skill --json url", chartshot("skill", "--json", "url"))
	if !strings.Contains(o.raw, `"guide":"## Print a link: chartshot url\n`) {
		t.Errorf("--json: %.200s", o.raw)
	}
}

// skill diagram ends with what the server says of the Mermaid it follows,
// the release and each place it draws otherwise, so that an agent reads a
// difference as a choice and not a bug (t249). It is asked once and then
// kept, as capabilities is; no other topic asks; and without an answer
// the topic is printed alone, its own text pointing at capabilities.
func TestSkillDiagramEndsWithTheServersMermaid(t *testing.T) {
	aCacheOfItsOwn(t)
	topic, _ := skill.Topic("diagram")
	if !strings.Contains(topic, "`chartshot capabilities` names the\nrelease and each difference") {
		t.Errorf("the topic does not point at capabilities")
	}
	srv := serveRecorded(t, "capabilities")
	r := srv.chartshot("skill", "diagram")
	if r.code != 0 || r.stderr != "" || !strings.HasPrefix(r.stdout, topic) {
		t.Fatalf("%+v", r)
	}
	end := r.stdout[len(topic):]
	for _, want := range []string{
		"The server reads a source as Mermaid 12.4.1, and draws otherwise where:\n\n- Text is measured, not rendered:",
		"\n- No clock: a Gantt chart draws no line for today, so one source always\n  draws the same picture.\n",
	} {
		if !strings.Contains(end, want) {
			t.Errorf("no %q in:\n%s", want, end)
		}
	}
	for line := range strings.Lines(end) {
		if len(line) > 73 {
			t.Errorf("a line of %d bytes: %q", len(line)-1, line)
		}
	}
	if r := srv.chartshot("skill", "diagram"); r.stdout != topic+end {
		t.Errorf("the kept copy says otherwise:\n%s", r.stdout)
	}
	for _, argv := range [][]string{{"skill"}, {"skill", "render"}, {"skill", "--all"}} {
		srv.chartshot(argv...)
	}
	if got := srv.requests(); len(got) != 1 || got[0].path != "/v1/capabilities" {
		t.Errorf("sent %+v", got)
	}

	// Another topic after it is set apart as one after any other is, and
	// --json's guide is the text printed.
	csv, _ := skill.Topic("csv")
	if r := srv.chartshot("skill", "diagram", "csv"); r.stdout != topic+end+"\n"+csv {
		t.Errorf("skill diagram csv:\n%s", r.stdout)
	}
	o := parseObject(t, "skill diagram --json", srv.chartshot("skill", "diagram", "--json"))
	var got struct{ Guide string }
	if err := json.Unmarshal([]byte(o.raw), &got); err != nil || got.Guide != topic+end {
		t.Errorf("--json's guide: %v %.200s", err, o.raw)
	}

	// No answer, or one with no Mermaid in it: the topic alone, and the
	// run is no worse for it.
	for _, answer := range []string{"not_found", "render_clean"} {
		if r := serveRecorded(t, answer).chartshot("skill", "diagram"); r.code != 0 || r.stderr != "" || r.stdout != topic {
			t.Errorf("%s: %+v", answer, r)
		}
	}
}

func TestWrappedBreaksAtSpacesAsTheGuideDoes(t *testing.T) {
	for _, c := range []struct{ text, want string }{
		{"one two three", "- one two\n  three\n"},
		{"one", "- one\n"},
		{"unbreakable-word two", "- unbreakable-word\n  two\n"},
	} {
		if got := wrapped(c.text, 10, "- ", "  "); got != c.want {
			t.Errorf("%q: got %q, want %q", c.text, got, c.want)
		}
	}
}

func TestSkillMistakes(t *testing.T) {
	for _, c := range []struct {
		argv []string
		want string
	}{
		{[]string{"skill", "rendr"}, "chartshot skill: no topic `rendr`; did you mean `render`?\nthe topics are render, validate, url,"},
		// A command with no topic is in its help (t366).
		{[]string{"skill", "mcp"}, "chartshot skill: no topic `mcp`\nmcp is told of in `chartshot help mcp`; the topics are render,"},
		{[]string{"skill", "--all", "url"}, "--all prints every topic: give it, or the topics, not both"},
		{[]string{"skill", "--install", "x", "url"}, "--install writes the skill, and prints no part of the guide"},
		{[]string{"skill", "--instal", "x"}, "unknown option `--instal`; did you mean `--install`?"},
	} {
		r := chartshot(c.argv...)
		if r.code != exitUsage || r.stdout != "" || !strings.Contains(r.stderr, c.want) {
			t.Errorf("%q: %+v", c.argv, r)
		}
	}
}

func TestSkillInstallWritesTheStubAndNoCopy(t *testing.T) {
	dir := inTempDir(t, nil)
	r := chartshot("skill", "--install", "skills")
	want := filepath.Join("skills", "chartshot", "SKILL.md")
	if r.code != 0 || r.stdout != want+"\n" || r.stderr != "" {
		t.Fatalf("%+v", r)
	}
	if got := readString(t, filepath.Join(dir, want)); got != skill.Stub() {
		t.Errorf("wrote:\n%s", got)
	}
	// Again, over the first: an upgrade's install.
	if r := chartshot("skill", "--install", "skills"); r.code != 0 {
		t.Errorf("again: %+v", r)
	}
	if entries, err := os.ReadDir(filepath.Join(dir, "skills", "chartshot")); err != nil || len(entries) != 1 {
		t.Errorf("left behind: %v, %v", entries, err)
	}
	o := parseObject(t, "skill --install --json", chartshot("skill", "--install", "skills", "--json"))
	if !strings.Contains(o.raw, `"installed":"`+filepath.ToSlash(want)) && !strings.Contains(o.raw, `"installed":`+strconv.Quote(want)) {
		t.Errorf("--json: %s", o.raw)
	}

	// A directory that cannot be made is the output's failure.
	if err := os.WriteFile("file", nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if r := chartshot("skill", "--install", "file"); r.code != exitcode.File.Int() || !strings.Contains(r.stderr, "(unwritable_output)") {
		t.Errorf("into a file: %+v", r)
	}
}

// A link where the skill goes is how another install put it there,
// Homebrew's above all: --install refuses it rather than write into what
// it points to, and names that, whether it exists or not.
func TestSkillInstallRefusesALink(t *testing.T) {
	dir := inTempDir(t, map[string]string{"keg/skill/SKILL.md": "the keg's own\n"})
	if err := os.MkdirAll("skills", 0o755); err != nil {
		t.Fatal(err)
	}
	keg := filepath.Join(dir, "keg", "skill")
	if err := os.Symlink(keg, filepath.Join("skills", "chartshot")); err != nil {
		t.Skipf("no symlink here: %v", err)
	}
	r := chartshot("skill", "--install", "skills")
	if r.code != exitcode.File.Int() || r.stdout != "" ||
		!strings.Contains(r.stderr, "is a link to "+keg+", and --install does not write through one (unwritable_output)") ||
		!strings.Contains(r.stderr, "remove the link itself, not what it points to") {
		t.Errorf("%+v", r)
	}
	if got := readString(t, filepath.Join("keg", "skill", "SKILL.md")); got != "the keg's own\n" {
		t.Errorf("wrote through the link: %q", got)
	}

	// A link to nothing is refused too: writing through it would make
	// the folder it names, wherever that is.
	if err := os.RemoveAll(keg); err != nil {
		t.Fatal(err)
	}
	if r := chartshot("skill", "--install", "skills"); r.code != exitcode.File.Int() || !strings.Contains(r.stderr, "is a link to ") {
		t.Errorf("dangling: %+v", r)
	}
	if _, err := os.Lstat(keg); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("made what the link points to: %v", err)
	}
}

// step is one command a console block of the guide shows, and what the
// block shows coming of it.
type step struct {
	line  int
	shown string
	argv  []string
	stdin string
	// to is the file stdout is sent to, "" for the terminal.
	to string
	// echo is `echo $?`: the last command's exit status.
	echo bool
	want []string
}

// consoleSteps reads the guide's ```console blocks: a `$ ` line is a
// command, a heredoc after it its stdin, and the lines up to the next
// command what it prints, stdout and then stderr. A shown line that ends
// in ... stands for any line that starts with what comes before it.
func consoleSteps(t *testing.T, where, text string) []step {
	t.Helper()
	var (
		steps  []step
		fenced bool
		lang   string
	)
	lines := strings.Split(text, "\n")
	for i := 0; i < len(lines); i++ {
		line := lines[i]
		if rest, ok := strings.CutPrefix(line, "```"); ok {
			fenced, lang = !fenced, rest
			continue
		}
		if !fenced || lang != "console" {
			continue
		}
		command, ok := strings.CutPrefix(line, "$ ")
		if !ok {
			if len(steps) == 0 {
				t.Fatalf("%s:%d: a console block's first line is no command", where, i+1)
			}
			steps[len(steps)-1].want = append(steps[len(steps)-1].want, line)
			continue
		}
		words, err := shellWords(command)
		if err != nil {
			t.Fatalf("%s:%d: %v", where, i+1, err)
		}
		s := step{line: i + 1, shown: command}
		for j := 0; j < len(words); j++ {
			switch w := words[j]; {
			case w == ">" && j+1 < len(words):
				s.to = words[j+1]
				j++
			case strings.HasPrefix(w, "<<"):
				end := strings.TrimPrefix(w, "<<")
				var body []string
				for i++; i < len(lines) && lines[i] != end; i++ {
					body = append(body, lines[i])
				}
				s.stdin = strings.Join(body, "\n") + "\n"
			default:
				s.argv = append(s.argv, w)
			}
		}
		switch {
		case len(s.argv) == 2 && s.argv[0] == "echo" && s.argv[1] == "$?":
			s.echo = true
		case len(s.argv) > 0 && s.argv[0] == "chartshot":
			s.argv = s.argv[1:]
		default:
			t.Fatalf("%s:%d: `%s` is not chartshot", where, s.line, command)
		}
		steps = append(steps, s)
	}
	return steps
}

// shellWords splits a command line as a shell would, for the quoting the
// guide uses: '...' and "..." with no escapes inside.
func shellWords(line string) ([]string, error) {
	var (
		words []string
		word  strings.Builder
		in    bool
		quote rune
	)
	for _, r := range line {
		switch {
		case quote != 0 && r == quote:
			quote = 0
		case quote != 0:
			word.WriteRune(r)
		case r == '\'' || r == '"':
			quote, in = r, true
		case r == ' ' || r == '\t' || r == '\n':
			if in {
				words = append(words, word.String())
				word.Reset()
				in = false
			}
		default:
			word.WriteRune(r)
			in = true
		}
	}
	if quote != 0 {
		return nil, fmt.Errorf("an unclosed %c in %q", quote, line)
	}
	if in {
		words = append(words, word.String())
	}
	return words, nil
}

// serveTheGuide answers as the server did when the guide's commands were
// run against it, choosing the recording by what was asked.
func serveTheGuide(t *testing.T) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		has := func(s string) bool { return bytes.Contains(body, []byte(s)) }
		var name string
		switch r.URL.Path {
		case "/v1/capabilities":
			name = "capabilities"
		case "/v1/diagram":
			switch {
			case has("->>:"):
				name = "diagram_invalid"
			case has(`"format":"txt"`):
				name = "diagram_txt"
			case has(`"format":"svg"`):
				name = "diagram_svg"
			case has(`"shape"`):
				name = "diagram_wrapped"
			default:
				name = "diagram_png"
			}
		case "/v1/validate":
			switch {
			case has(`"source"`) && has("->>:"):
				name = "validate_diagram_error"
			case has(`"source"`):
				name = "validate_diagram_clean"
			case has("#zz"):
				name = "validate_warnings"
			case !has("xAxis"):
				name = "validate_error"
			default:
				name = "validate_clean"
			}
		case "/v1/chart":
			switch {
			case has(`"width":99999`):
				name = "bad_parameter"
			case has(`"format":"svg"`):
				name = "render_svg"
			case has("#zz"):
				name = "render_warnings"
			default:
				name = "render_clean"
			}
		default:
			if examplesAsServed(t, w, r) {
				return
			}
			t.Errorf("the guide asked %s %s", r.Method, r.URL.Path)
			name = "not_found"
		}
		apitest.Load(t, name).Write(w)
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}

// Every command a console block of the guide shows runs, in order and in
// one directory, against a server that answers as the real one did; and
// prints what the guide shows it printing.
func TestEveryCommandTheGuideShowsDoesWhatItSays(t *testing.T) {
	t.Chdir(t.TempDir())
	if n := runConsole(t, "skill.md", skill.Text); n < 15 {
		t.Errorf("%d commands run", n)
	}
	// What the commands wrote is what they said they wrote.
	for _, name := range []string{"option.json", "chart.png", "copy.png", "ringed.json", "skills/chartshot/SKILL.md"} {
		if info, err := os.Stat(name); err != nil || info.Size() == 0 {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := os.Stat("big.png"); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("a refused render left big.png: %v", err)
	}
}

// runConsole runs the commands of text's console blocks, in order, in
// the working directory, against a server that answers as the real one
// did, and checks each prints what text shows. It returns how many ran.
func runConsole(t *testing.T, where, text string) int {
	t.Helper()
	base := serveTheGuide(t)
	env := func(k string) string {
		if k == api.EnvBaseURL {
			return base
		}
		return ""
	}
	last := 0
	steps := consoleSteps(t, where, text)
	for _, s := range steps {
		var got string
		if s.echo {
			got = fmt.Sprintln(last)
		} else {
			var stdout, stderr bytes.Buffer
			last = Main(t.Context(), s.argv, Env{Stdin: strings.NewReader(s.stdin), Stdout: &stdout, Stderr: &stderr, Getenv: env})
			if s.to != "" {
				if err := os.WriteFile(s.to, stdout.Bytes(), 0o644); err != nil {
					t.Fatal(err)
				}
				stdout.Reset()
			}
			got = strings.ReplaceAll(stdout.String()+stderr.String(), base, api.DefaultBaseURL)
			// The docs write paths with /, as every system but Windows
			// prints them.
			got = filepath.ToSlash(got)
		}
		if !shows(s.want, got) {
			t.Errorf("%s:%d: `%s` printed:\n%s\nand %s shows:\n%s", where, s.line, s.shown, got, where, strings.Join(s.want, "\n"))
		}
	}
	return len(steps)
}

// shows is whether printed is what the guide shows: line for line, a line
// that ends in ... matching any that starts with what is before it.
func shows(want []string, printed string) bool {
	var got []string
	if printed != "" {
		got = strings.Split(strings.TrimSuffix(printed, "\n"), "\n")
	}
	if len(got) != len(want) {
		return false
	}
	for i, w := range want {
		if prefix, ok := strings.CutSuffix(w, "..."); ok {
			if !strings.HasPrefix(got[i], prefix) {
				return false
			}
		} else if got[i] != w {
			return false
		}
	}
	return true
}

// mentions is every `chartshot ...` the guide writes: in a code span, or
// a line of a block with its continuation lines, without its [ ] and |.
func mentions(text string) []string {
	var out []string
	for _, span := range regexp.MustCompile("`(chartshot[^`]*)`").FindAllStringSubmatch(text, -1) {
		out = append(out, span[1])
	}
	fenced, lang := false, ""
	for _, line := range strings.Split(text, "\n") {
		if rest, ok := strings.CutPrefix(line, "```"); ok {
			fenced, lang = !fenced, rest
			continue
		}
		if !fenced {
			continue
		}
		if lang == "console" {
			line, _ = strings.CutPrefix(line, "$ ")
			if command, _, ok := strings.Cut(line, ":"); ok && !strings.Contains(command, " -") && strings.Count(command, " ") == 1 {
				// An error's first line, `chartshot render: ...`.
				continue
			}
		}
		switch {
		case strings.HasPrefix(line, "chartshot "):
			out = append(out, line)
		case lang == "" && strings.HasPrefix(line, " ") && len(out) > 0:
			out[len(out)-1] += line
		}
	}
	for i := range out {
		out[i] = strings.NewReplacer("[", " ", "]", " ", "|", " ").Replace(out[i])
	}
	return out
}

// Every command the guide names exists, with every option it gives it.
func TestEveryCommandAndOptionTheGuideNamesExists(t *testing.T) {
	seen := checkMentions(t, "skill.md", skill.Text)
	// Every command has its line among the guide's list of them.
	_, every, ok := strings.Cut(skill.Short(), "\n## Every command\n")
	if !ok {
		t.Fatal("the guide has no heading ## Every command")
	}
	for _, c := range table {
		if !strings.Contains(every, "`chartshot "+c.Name) {
			t.Errorf("command %s has no line in the guide's list", c.Name)
		}
		if !seen[c.Name] {
			t.Errorf("the guide never shows command %s", c.Name)
		}
	}
}

// checkMentions checks that every `chartshot ...` text writes is a
// command with those options, and the example or topic it names is one;
// and returns the commands it names.
func checkMentions(t *testing.T, where, text string) map[string]bool {
	t.Helper()
	seen := map[string]bool{}
	for _, m := range mentions(text) {
		shown := strings.Join(strings.Fields(m), " ")
		words, err := shellWords(m)
		if err != nil {
			t.Fatalf("%s: %v", where, err)
		}
		if len(words) < 2 || strings.ToUpper(words[1]) == words[1] {
			// `chartshot` alone, or `chartshot COMMAND`.
			continue
		}
		cmd := find(table, words[1])
		if cmd == nil {
			t.Errorf("%s: `%s`: no command %s", where, shown, words[1])
			continue
		}
		seen[cmd.Name] = true
		// What a shell would hand chartshot: up to a redirect.
		end := slices.IndexFunc(words, func(w string) bool { return w == ">" || strings.HasPrefix(w, "<<") })
		if end < 0 {
			end = len(words)
		}
		args, _, err := parse(anyValues(bind(cmd).fs), words[2:end])
		if err != nil {
			t.Errorf("%s: `%s`: %s: %v", where, shown, cmd.Name, err)
			continue
		}
		placeholder := func(w string) bool { return strings.ToUpper(w) == w }
		switch cmd.Name {
		case "examples":
			// `bars` is the guide's near miss.
			if len(args) == 1 && !placeholder(args[0]) && args[0] != "bars" {
				if _, ok := examples.Find(args[0]); !ok {
					t.Errorf("%s: `%s`: no example %s", where, shown, args[0])
				}
			}
		case "skill":
			for _, w := range args {
				if _, ok := skill.Topic(w); !ok && !placeholder(w) {
					t.Errorf("%s: `%s`: no topic %s", where, shown, w)
				}
			}
		}
	}
	return seen
}

// anyValues is fs with each option taking any value: the guide writes
// `-w PIXELS` where a number goes, and what is checked is that the options
// are the command's, and which of them take a value, by parse's own walk.
func anyValues(fs *flag.FlagSet) *flag.FlagSet {
	loose := flag.NewFlagSet(fs.Name(), flag.ContinueOnError)
	loose.SetOutput(io.Discard)
	fs.VisitAll(func(f *flag.Flag) { loose.Var(anyValue(isBool(f)), f.Name, f.Usage) })
	return loose
}

// anyValue is an option's value that takes any text; true for one that
// stands alone, as --svg does.
type anyValue bool

func (anyValue) String() string     { return "" }
func (anyValue) Set(string) error   { return nil }
func (v anyValue) IsBoolFlag() bool { return bool(v) }

// tableRows is the cells of each row of the Markdown tables in text,
// after their header and rule.
func tableRows(text string) [][]string {
	var rows [][]string
	for _, line := range strings.Split(text, "\n") {
		if !strings.HasPrefix(line, "| ") || strings.HasPrefix(line, "|---") {
			continue
		}
		var cells []string
		for _, c := range strings.Split(strings.Trim(line, "|"), " | ") {
			cells = append(cells, strings.TrimSpace(c))
		}
		rows = append(rows, cells)
	}
	return rows
}

func TestTheGuidesExitTableIsTheExitTable(t *testing.T) {
	short := skill.Short()
	section := short[strings.Index(short, "\n## Exit status\n"):strings.Index(short, "\n## Limits\n")]
	seen := 0
	for _, row := range tableRows(section) {
		n, err := strconv.Atoi(row[0])
		if err != nil {
			continue // the header
		}
		if name := exitcode.Code(n).Name(); name != row[1] {
			t.Errorf("the guide calls exit %d %q; it is %q", n, row[1], name)
		}
		seen++
	}
	if seen != len(exitcode.All()) {
		t.Errorf("the guide's table has %d exits, chartshot %d", seen, len(exitcode.All()))
	}
}

// The codes chartshot makes itself, and the status each exits with.
var ownCodes = map[string]exitcode.Code{
	report.CodeUsage:            exitcode.Usage,
	report.CodeUnreadableInput:  exitcode.File,
	report.CodeUnwritableOutput: exitcode.File,
	report.CodeInvalidJSON:      exitcode.MalformedInput,
	report.CodeInvalidCSV:       exitcode.MalformedInput,
	report.CodeInvalidOption:    exitcode.MalformedInput,
	report.CodeStrictRefusal:    exitcode.StrictRefusal,
	report.CodeLinkTooLong:      exitcode.Refused,
	report.CodeNetwork:          exitcode.Unavailable,
	report.CodeBadAnswer:        exitcode.Unavailable,
	cred.CodeInsecure:           exitcode.Auth,
	cred.CodeUnsafe:             exitcode.Auth,
	cred.CodeUnreadable:         exitcode.Auth,
}

func TestEveryErrorCodeTheGuideNamesExistsWithItsExit(t *testing.T) {
	errs, ok := skill.Topic("errors")
	if !ok {
		t.Fatal("no errors topic")
	}
	named := map[string]bool{}
	for _, row := range tableRows(errs) {
		code := strings.Trim(row[0], "`")
		if code == "Code" {
			continue
		}
		named[code] = true
		if code == report.CodeNotAsked {
			// Its exit is the failure's that stopped the run.
			if row[1] != "the stop's" {
				t.Errorf("%s: exit %q, want the stop's", code, row[1])
			}
			continue
		}
		exit, err := strconv.Atoi(row[1])
		if err != nil {
			t.Errorf("%s: exit %q", code, row[1])
			continue
		}
		want, own := ownCodes[code]
		if !own {
			if !contains(exitcode.Problems(), code) {
				t.Errorf("the guide names %s, which is no code", code)
				continue
			}
			want = exitcode.ForProblem(code, 0)
		}
		if exitcode.Code(exit) != want {
			t.Errorf("the guide says %s exits %d; it exits %d", code, exit, want)
		}
	}
	for _, code := range exitcode.Problems() {
		if !named[code] {
			t.Errorf("the server's %s is not in the guide's table", code)
		}
	}
	if !named[report.CodeNotAsked] {
		t.Errorf("chartshot's own %s is not in the guide's table", report.CodeNotAsked)
	}
	for code := range ownCodes {
		if !named[code] {
			t.Errorf("chartshot's own %s is not in the guide's table", code)
		}
	}
}

func TestEveryExampleTheChoiceTableNamesExists(t *testing.T) {
	choose, ok := skill.Topic("choose")
	if !ok {
		t.Fatal("no choose topic")
	}
	rows := 0
	for _, row := range tableRows(choose) {
		names := regexp.MustCompile("`([^`]+)`").FindAllStringSubmatch(row[len(row)-1], -1)
		if row[len(row)-1] == "Start from" {
			continue
		}
		if len(names) == 0 {
			t.Errorf("row %q names no example", row[0])
		}
		for _, n := range names {
			if _, ok := examples.Find(n[1]); !ok {
				t.Errorf("row %q: no example %s", row[0], n[1])
			}
		}
		rows++
	}
	if rows < 10 {
		t.Errorf("%d rows", rows)
	}
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// The site's name for the library its options follow is "the reference",
// and nothing chartshot shows names it: not the guide, the help or the
// examples. The names are held as SHA-256 sums, so that this file does
// not name it either.
var unnamed = map[string]bool{
	"f84035fd958129fc73b727d45359ca49a595ae8bfdfee54d7ba1fc108951bcf6": true,
	"d7e04cba6a8ba148c966860632ef3636c77935984791f36ce5457016d7c313da": true,
}

// Nothing names the library the options follow, so an agent that knows
// the format guesses that library draws the chart. Where an agent or a
// person first meets chartshot, each says what does, in the site's words,
// before anything else (t65): a trim to fit the guide's size must not take
// it out.
func TestTheFirstTextsSayWhatDrawsTheChart(t *testing.T) {
	const engine = "its own charting engine, written from scratch in Zig"
	opening := func(text, end string) string {
		if i := strings.Index(text, end); i > 0 {
			text = text[:i]
		}
		return strings.Join(strings.Fields(text), " ")
	}
	for where, text := range map[string]string{
		"the skill's description":   skill.Frontmatter,
		"the short guide's opening": opening(skill.Short(), "\n## "),
		"README's opening":          opening(theREADME(t), "<img"),
		"chartshot help":            opening(helpText(table), "usage:"),
		"the MCP instructions":      mcpInstructions,
	} {
		if !strings.Contains(strings.Join(strings.Fields(text), " "), engine) {
			t.Errorf("%s does not say the chart is drawn by %q", where, engine)
		}
	}
}

func TestNothingShownNamesTheReference(t *testing.T) {
	texts := map[string]string{"skill.md": skill.Text}
	for _, c := range table {
		texts["help "+c.Name] = c.Summary + "\n" + c.Help + "\n" + c.More
	}
	for _, e := range examples.All() {
		texts["example "+e.Slug] = e.Name + "\n" + e.About + "\n" + string(examples.Option(e))
	}
	letters := regexp.MustCompile(`[A-Za-z]+`)
	for where, text := range texts {
		for _, word := range letters.FindAllString(text, -1) {
			sum := sha256.Sum256([]byte(strings.ToLower(word)))
			if unnamed[hex.EncodeToString(sum[:])] {
				t.Errorf("%s names the reference library", where)
			}
		}
	}
}
