package cli

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/kmoneil/chartshot-cli/internal/examples"
)

func TestExamplesListsEachOnALine(t *testing.T) {
	r := chartshot("examples")
	if r.code != 0 || r.stderr != "" {
		t.Fatalf("%+v", r)
	}
	lines := strings.Split(strings.TrimSuffix(r.stdout, "\n"), "\n")
	all := examples.All()
	if len(lines) != len(all) {
		t.Fatalf("%d lines for %d examples:\n%s", len(lines), len(all), r.stdout)
	}
	for i, e := range all {
		fields := strings.Fields(lines[i])
		if len(fields) < 3 || fields[0] != e.Slug || fields[1] != e.Type {
			t.Errorf("line %d is %q, want %s %s first", i, lines[i], e.Slug, e.Type)
		}
	}
	if !strings.Contains(r.stdout, "  bar  ") || !strings.Contains(r.stdout, "Amounts side by side, to compare at a glance.\n") {
		t.Errorf("the bar line is not as the site has it:\n%s", r.stdout)
	}
}

func TestExamplesJSONListsThemWithTheirSizes(t *testing.T) {
	o := parseObject(t, "examples --json", chartshot("examples", "--json"))
	var got struct {
		Examples []examples.Example `json:"examples"`
		Option   json.RawMessage    `json:"option"`
	}
	if err := json.Unmarshal([]byte(o.raw), &got); err != nil {
		t.Fatal(err)
	}
	if len(got.Examples) != len(examples.All()) || got.Option != nil {
		t.Fatalf("%d examples, option %s", len(got.Examples), got.Option)
	}
	for i, e := range examples.All() {
		if got.Examples[i] != e {
			t.Errorf("example %d: %+v, want %+v", i, got.Examples[i], e)
		}
	}
}

func TestExamplesNamePrintsItsOption(t *testing.T) {
	bar, _ := examples.Find("bar")
	want := string(examples.Option(bar))
	for _, name := range []string{"bar", "Bar"} {
		if r := chartshot("examples", name); r != (result{0, want, ""}) {
			t.Errorf("examples %s: %+v", name, r)
		}
	}
	scatter, _ := examples.Find("effect-scatter")
	if r := chartshot("examples", "effectScatter"); r.stdout != string(examples.Option(scatter)) {
		t.Errorf("a type's name does not give its example: %q", r.stdout)
	}
	// An example drawn at another size says so, on stderr.
	r := chartshot("examples", "themes")
	if r.code != 0 || !json.Valid([]byte(r.stdout)) || r.stderr != "chartshot examples: themes is drawn at 320 by 200: render it with -w 320 -h 200\n" {
		t.Errorf("examples themes: %+v", r)
	}

	o := parseObject(t, "examples bar --json", chartshot("examples", "bar", "--json"))
	var got struct {
		Examples []examples.Example `json:"examples"`
		Option   json.RawMessage    `json:"option"`
	}
	if err := json.Unmarshal([]byte(o.raw), &got); err != nil {
		t.Fatal(err)
	}
	if len(got.Examples) != 1 || got.Examples[0] != bar || !json.Valid(got.Option) || !strings.HasPrefix(string(got.Option), `{"`) {
		t.Errorf("%s", o.raw)
	}
}

func TestExamplesNearMiss(t *testing.T) {
	for argv, want := range map[string]string{
		"examples bars":        "chartshot examples: no example or chart type is called `bars`; did you mean `bars-and-line` or `bar`?",
		"examples sankee":      "did you mean `sankey`?",
		"examples zzzzzz":      "no example or chart type is called `zzzzzz`\n",
		"examples bar line":    "prints one example a call, and was given 2: bar line",
		"examples bar --theme": "unknown option `--theme`",
	} {
		r := chartshot(strings.Fields(argv)...)
		if r.code != exitUsage || r.stdout != "" || !strings.Contains(r.stderr, want) {
			t.Errorf("%s: %+v\nwant stderr holding %q", argv, r, want)
		}
	}
	if r := chartshot("examples", "bars"); !strings.Contains(r.stderr, "run `chartshot examples` for the list") {
		t.Errorf("no pointer to the list: %s", r.stderr)
	}
}

// The loop the help shows: an example piped into render.
func TestAnExamplePipesIntoRender(t *testing.T) {
	inTempDir(t, nil)
	bar, _ := examples.Find("bar")
	srv := serveRecorded(t, "render_clean")
	r := srv.chartshotAt(context.Background(), string(examples.Option(bar)), "render", "-", "-o", "bar.png")
	if r != (result{0, "bar.png\n", ""}) {
		t.Errorf("%+v", r)
	}
	if sent := srv.requests(); len(sent) != 1 || !strings.HasPrefix(sent[0].body, `{"option":{`) {
		t.Errorf("sent %+v", sent)
	}
}
