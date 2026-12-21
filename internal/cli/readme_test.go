package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/kmoneil/chartshot-cli/internal/examples"
	"github.com/kmoneil/chartshot-cli/internal/exitcode"
	"github.com/kmoneil/chartshot-cli/internal/report"
)

// startDir is where the tests started, read before any of them moves to
// a directory of its own. README.md is read inside each test, not here:
// a file opened before the tests start is not one go test's cache
// watches, and a changed README would pass on an old result.
var startDir, startErr = os.Getwd()

// theREADME is the repository's README.md.
func theREADME(t *testing.T) string {
	t.Helper()
	if startErr != nil {
		t.Fatal(startErr)
	}
	for dir := startDir; ; dir = filepath.Dir(dir) {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			data, err := os.ReadFile(filepath.Join(dir, "README.md"))
			if err != nil {
				t.Fatal(err)
			}
			return string(data)
		}
		if filepath.Dir(dir) == dir {
			t.Fatal("no go.mod above " + startDir)
		}
	}
}

// sectionOf is the part of a Markdown text under a `## ` heading, up to
// the next.
func sectionOf(t *testing.T, text, heading string) string {
	t.Helper()
	start := strings.Index(text, "\n## "+heading+"\n")
	if start < 0 {
		t.Fatalf("no section %q", heading)
	}
	rest := text[start+1:]
	if end := strings.Index(rest[3:], "\n## "); end >= 0 {
		return rest[:end+4]
	}
	return rest
}

func TestEveryCommandTheREADMEShowsDoesWhatItSays(t *testing.T) {
	text := theREADME(t)
	t.Chdir(t.TempDir())
	if n := runConsole(t, "README.md", text); n < 4 {
		t.Errorf("%d commands run", n)
	}
	seen := checkMentions(t, "README.md", text)
	commands := sectionOf(t, text, "The loop")
	for _, c := range table {
		if !strings.Contains(commands, "| `chartshot "+c.Name+"` |") {
			t.Errorf("command %s has no row in the README's table", c.Name)
		}
		if !seen[c.Name] {
			t.Errorf("the README never names command %s", c.Name)
		}
	}
}

// The chart at the top of the README is what the command under it
// prints, so it is the example as it is now.
func TestTheREADMEsChartIsWhatItSaysPrintedIt(t *testing.T) {
	text := theREADME(t)
	img := regexp.MustCompile(`(?m)^<img src="[^"]+"[^>]*>$`).FindString(text)
	// The command under the chart: the quick start's url, above it, is not.
	under := text[strings.Index(text, img)+len(img):]
	shown := regexp.MustCompile("(?m)^chartshot url .*$").FindString(under)
	if img == "" || shown == "" {
		t.Fatalf("no chart, or no command: %q, %q", img, shown)
	}
	argv, err := shellWords(shown)
	if err != nil {
		t.Fatal(err)
	}
	inTempDir(t, map[string]string{"signups.json": string(examples.Option(mustFind(t, "bars-and-line")))})
	// Checked by the server in the test of url; here only the link.
	r := chartshot(append(argv[1:], "--no-check")...)
	if r.code != 0 || r.stdout != img+"\n" {
		t.Errorf("README.md's chart is not what `%s` prints now:\n%s\n%s", shown, r.stdout, r.stderr)
	}
}

func mustFind(t *testing.T, name string) examples.Example {
	t.Helper()
	e, ok := examples.Find(name)
	if !ok {
		t.Fatalf("no example %s", name)
	}
	return e
}

func TestTheREADMEsExitTableIsTheCodes(t *testing.T) {
	section := sectionOf(t, theREADME(t), "Exit status")
	var got []string
	for _, row := range tableRows(section) {
		if _, err := strconv.Atoi(row[0]); err == nil {
			got = append(got, strings.Join(row, " | "))
		}
	}
	var want []string
	for _, c := range exitcode.All() {
		want = append(want, strconv.Itoa(c.Int())+" | "+c.Name()+" | "+c.Description())
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("README.md's exit table is not the code's; it is:\n| %s |", strings.Join(want, " |\n| "))
	}
}

// Every field the README names is one the report has, and every field
// always there is named.
func TestTheREADMEsJSONFieldsAreTheReports(t *testing.T) {
	section := sectionOf(t, theREADME(t), "The JSON report")
	var full, minimal bytes.Buffer
	report.Write(&full, nil, true, report.Report{
		Outputs:  []report.Output{{Columns: 1, Rows: 1}},
		Warnings: []report.Warning{{Series: "Rent", Line: 1, Column: 1, Code: "E0100"}},
		Error:    &report.Error{},
	})
	report.Write(&minimal, nil, true, report.Report{})
	keys := map[string]bool{}
	var collect func(v any)
	collect = func(v any) {
		switch v := v.(type) {
		case map[string]any:
			for k, x := range v {
				keys[k] = true
				collect(x)
			}
		case []any:
			for _, x := range v {
				collect(x)
			}
		}
	}
	var v any
	if err := json.Unmarshal(full.Bytes(), &v); err != nil {
		t.Fatal(err)
	}
	collect(v)
	named := map[string]bool{}
	for _, line := range strings.Split(section, "\n") {
		if !strings.HasPrefix(line, "- ") {
			continue
		}
		for _, m := range regexp.MustCompile("`([a-zA-Z]+)`").FindAllStringSubmatch(line, -1) {
			named[m[1]] = true
			if !keys[m[1]] {
				t.Errorf("README.md names field %s, which the report does not have", m[1])
			}
		}
	}
	var always map[string]any
	if err := json.Unmarshal(minimal.Bytes(), &always); err != nil {
		t.Fatal(err)
	}
	for k := range always {
		if !named[k] {
			t.Errorf("README.md does not name %s, which every report has", k)
		}
	}
	if len(always) != 7 || !strings.Contains(section, "Seven fields are always there") {
		t.Errorf("every report has %d fields", len(always))
	}
}
