package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/kmoneil/chartshot-cli/internal/api/apitest"
	"github.com/kmoneil/chartshot-cli/internal/examples"
)

// examplesAsServed answers a request for the examples as the server does
// (the same fields, Cache-Control public, max-age=3600, a 404 for a name
// it has not: checked against it 2026-12-03), with the examples built
// into chartshot. false for a request of anything else.
func examplesAsServed(t *testing.T, w http.ResponseWriter, r *http.Request) bool {
	t.Helper()
	slug, one := strings.CutPrefix(r.URL.Path, "/v1/examples/")
	if !one && r.URL.Path != "/v1/examples" {
		return false
	}
	// The list is the charts, or with ?kind=diagram the diagrams; a
	// diagram's own answer is its source, as text.
	kind := examples.KindChart
	if r.URL.Query().Get("kind") == examples.KindDiagram {
		kind = examples.KindDiagram
	}
	var list examples.Index
	for _, e := range examples.Builtin() {
		if e.IsDiagram() == (kind == examples.KindDiagram) {
			list = append(list, e)
		}
	}
	body := must(json.Marshal(list))
	if e, ok := examples.Find(slug); one && ok && e.Slug == slug && e.IsDiagram() {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Header().Set("Cache-Control", "public, max-age=3600")
		_, _ = w.Write(examples.Option(e))
		return true
	}
	if one {
		raw, ok := examples.OptionOf(slug)
		if !ok {
			apitest.Load(t, "not_found").Write(w)
			return true
		}
		// The server's ends at the closing brace.
		body = bytes.TrimSuffix(raw, []byte("\n"))
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "public, max-age=3600")
	_, _ = w.Write(body)
	return true
}

// serveExamples is a server that answers for its examples with
// examplesAsServed, unless first answers the request itself, and keeps the
// paths it was asked for.
func serveExamples(t *testing.T, first func(w http.ResponseWriter, r *http.Request) bool) *recorded {
	t.Helper()
	s := &recorded{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		s.sent = append(s.sent, sentRequest{path: r.URL.Path})
		s.mu.Unlock()
		if first != nil && first(w, r) {
			return
		}
		if !examplesAsServed(t, w, r) {
			t.Errorf("asked %s %s", r.Method, r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	s.url = srv.URL
	return s
}

// noServer is an address no server answers at: port 1 on this machine,
// which refuses the connection at once.
const noServer = "http://127.0.0.1:1"

func TestExamplesListsEachOnALine(t *testing.T) {
	aCacheOfItsOwn(t)
	r := serveExamples(t, nil).chartshot("examples")
	if r.code != 0 || r.stderr != "" {
		t.Fatalf("%+v", r)
	}
	lines := strings.Split(strings.TrimSuffix(r.stdout, "\n"), "\n")
	all := everyExample()
	if len(lines) != len(all) {
		t.Fatalf("%d lines for %d examples:\n%s", len(lines), len(all), r.stdout)
	}
	for i, e := range all {
		fields := strings.Fields(lines[i])
		if len(fields) < 3 || fields[0] != e.Slug || fields[1] != typeColumn(e) {
			t.Errorf("line %d is %q, want %s %s first", i, lines[i], e.Slug, typeColumn(e))
		}
	}
	// A chart of no series has no type: - holds its column.
	if !regexp.MustCompile(`(?m)^ *number-tile +- +One number`).MatchString(r.stdout) {
		t.Errorf("number-tile's line:\n%s", r.stdout)
	}
	if !strings.Contains(r.stdout, "  bar  ") || !strings.Contains(r.stdout, "Amounts side by side, to compare at a glance.\n") {
		t.Errorf("the bar line is not as the site has it:\n%s", r.stdout)
	}
}

func TestExamplesJSONListsThemWithTheirSizes(t *testing.T) {
	aCacheOfItsOwn(t)
	o := parseObject(t, "examples --json", serveExamples(t, nil).chartshot("examples", "--json"))
	var got struct {
		Examples []examples.Example `json:"examples"`
		Option   json.RawMessage    `json:"option"`
	}
	if err := json.Unmarshal([]byte(o.raw), &got); err != nil {
		t.Fatal(err)
	}
	if len(got.Examples) != len(everyExample()) || got.Option != nil {
		t.Fatalf("%d examples, option %s", len(got.Examples), got.Option)
	}
	for i, e := range everyExample() {
		if !reflect.DeepEqual(got.Examples[i], e) {
			t.Errorf("example %d: %+v, want %+v", i, got.Examples[i], e)
		}
	}
}

// --shows lists the examples, charts and diagrams, that show a job, as
// the site's gallery picks them (t402); --json says each one's.
func TestExamplesShowsListsThoseThatShowAJob(t *testing.T) {
	aCacheOfItsOwn(t)
	srv := serveExamples(t, nil)
	var flows []string
	for _, e := range append(examples.All(), examples.Builtin().Diagrams()...) {
		if slices.Contains(e.Shows, "flow") {
			flows = append(flows, e.Slug)
		}
	}
	if len(flows) < 5 || !slices.Contains(flows, "sankey") || !slices.Contains(flows, "flowchart-diagram") {
		t.Fatalf("the built-in examples that show flow: %q", flows)
	}
	r := srv.chartshot("examples", "--shows", "Flow")
	var got []string
	for _, line := range strings.Split(strings.TrimSuffix(r.stdout, "\n"), "\n") {
		got = append(got, strings.Fields(line)[0])
	}
	if r.code != 0 || r.stderr != "" || !slices.Equal(got, flows) {
		t.Errorf("--shows flow: %q, want %q\n%+v", got, flows, r)
	}
	o := parseObject(t, "examples --shows time --json", srv.chartshot("examples", "--shows", "time", "--kind", "chart", "--json"))
	var listed struct{ Examples []examples.Example }
	if err := json.Unmarshal([]byte(o.raw), &listed); err != nil || len(listed.Examples) == 0 {
		t.Fatalf("%v: %s", err, o.raw)
	}
	for _, e := range listed.Examples {
		if !slices.Contains(e.Shows, "time") || e.IsDiagram() {
			t.Errorf("--shows time --kind chart lists %s, which shows %q", e.Slug, e.Shows)
		}
	}
	// A kind none of whose examples show it is said, the list empty.
	if r := srv.chartshot("examples", "--shows", "distribution", "--kind", "diagram"); r.code != 0 || r.stdout != "" ||
		r.stderr != "chartshot examples: no diagram shows distribution, and charts do: leave out --kind\n" {
		t.Errorf("no diagram: %+v", r)
	}
	for argv, want := range map[string]string{
		"examples --shows tim":      "chartshot examples: no example shows `tim`; did you mean `time`?\nthe jobs are comparison, distribution, flow, relationship, structure, time and whole\n",
		"examples bar --shows time": "chartshot examples: --shows is for the list: bar is one example\n",
	} {
		if r := srv.chartshot(strings.Fields(argv)...); r.code != exitUsage || r.stdout != "" || !strings.HasPrefix(r.stderr, want) {
			t.Errorf("%s: %+v", argv, r)
		}
	}
}

// A list kept from before the server said what each example shows has
// no job to pick by, and says so.
func TestExamplesShowsOfAnOlderList(t *testing.T) {
	var older examples.Index
	for _, e := range examples.Builtin() {
		e.Shows = nil
		older = append(older, e)
	}
	if bad := jobMistake(older, "time"); bad == nil || !strings.Contains(bad.Detail, "this list of examples says none") {
		t.Errorf("%+v", bad)
	}
	if bad := jobMistake(older, ""); bad != nil {
		t.Errorf("no --shows: %+v", bad)
	}
}

func TestExamplesNamePrintsItsOption(t *testing.T) {
	aCacheOfItsOwn(t)
	srv := serveExamples(t, nil)
	bar, _ := examples.Find("bar")
	want := string(examples.Option(bar))
	for _, name := range []string{"bar", "Bar"} {
		if r := srv.chartshot("examples", name); r != (result{0, want, ""}) {
			t.Errorf("examples %s: %+v", name, r)
		}
	}
	scatter, _ := examples.Find("effect-scatter")
	if r := srv.chartshot("examples", "effectScatter"); r.stdout != string(examples.Option(scatter)) {
		t.Errorf("a type's name does not give its example: %q", r.stdout)
	}
	// An example drawn at another size says so, on stderr.
	r := srv.chartshot("examples", "themes")
	if r.code != 0 || !json.Valid([]byte(r.stdout)) || r.stderr != "chartshot examples: themes is drawn at 320 by 200: render it with -w 320 -h 200\n" {
		t.Errorf("examples themes: %+v", r)
	}

	o := parseObject(t, "examples bar --json", srv.chartshot("examples", "bar", "--json"))
	var got struct {
		Examples []examples.Example `json:"examples"`
		Option   json.RawMessage    `json:"option"`
	}
	if err := json.Unmarshal([]byte(o.raw), &got); err != nil {
		t.Fatal(err)
	}
	if len(got.Examples) != 1 || !reflect.DeepEqual(got.Examples[0], bar) || !json.Valid(got.Option) || !strings.HasPrefix(string(got.Option), `{"`) {
		t.Errorf("%s", o.raw)
	}
}

func TestExamplesNearMiss(t *testing.T) {
	aCacheOfItsOwn(t)
	srv := serveExamples(t, nil)
	for argv, want := range map[string]string{
		"examples bars":        "chartshot examples: no example, chart type or diagram type is called `bars`; did you mean `bars-and-line` or `bar`?",
		"examples sankee":      "did you mean `sankey`?",
		"examples zzzzzz":      "no example, chart type or diagram type is called `zzzzzz`\n",
		"examples bar line":    "prints one example a call, and was given 2: bar line",
		"examples bar --theme": "unknown option `--theme`",
	} {
		r := srv.chartshot(strings.Fields(argv)...)
		if r.code != exitUsage || r.stdout != "" || !strings.Contains(r.stderr, want) {
			t.Errorf("%s: %+v\nwant stderr holding %q", argv, r, want)
		}
	}
	if r := srv.chartshot("examples", "bars"); !strings.Contains(r.stderr, "run `chartshot examples` for the list") {
		t.Errorf("no pointer to the list: %s", r.stderr)
	}
}

// The server's examples are the ones given, laid out as it wrote them,
// with one chartshot has not built in; and kept for the hour it says, so
// asking again asks it nothing (t25).
func TestExamplesAreTheServersAndKept(t *testing.T) {
	aCacheOfItsOwn(t)
	later := examples.Example{Slug: "not-built-in", Name: "Not built in", Type: "scatter",
		About: "An example the server has and this chartshot does not.", Width: 600, Height: 400}
	laidOut := "{\n  \"xAxis\": {}, \"yAxis\": {},\n  \"series\": [{\"type\": \"bar\", \"data\": [1, 2]}]\n}"
	srv := serveExamples(t, func(w http.ResponseWriter, r *http.Request) bool {
		if r.URL.RawQuery != "" {
			// The diagrams' list is the server's own.
			return false
		}
		w.Header().Set("Cache-Control", "public, max-age=3600")
		switch r.URL.Path {
		case "/v1/examples":
			_, _ = w.Write(must(json.Marshal(append(charts(), later))))
		case "/v1/examples/bar":
			_, _ = w.Write([]byte(laidOut))
		case "/v1/examples/not-built-in":
			_, _ = w.Write([]byte(`{"series":[{"type":"scatter"}]}`))
		default:
			return false
		}
		return true
	})
	first := []result{srv.chartshot("examples"), srv.chartshot("examples", "bar"), srv.chartshot("examples", "not-built-in")}
	if r := first[0]; r.code != 0 || r.stderr != "" || !regexp.MustCompile(`\n  not-built-in +scatter +An example the server has and this chartshot does not\.\n`).MatchString(r.stdout) {
		t.Errorf("the list: %+v", r)
	}
	if r := first[1]; r != (result{0, laidOut + "\n", ""}) {
		t.Errorf("bar: %+v", r)
	}
	if r := first[2]; r != (result{0, `{"series":[{"type":"scatter"}]}` + "\n", ""}) {
		t.Errorf("not-built-in: %+v", r)
	}
	asked := len(srv.requests())
	if asked != 4 {
		t.Errorf("asked %d times, want 4: the two lists, then each option", asked)
	}
	again := []result{srv.chartshot("examples"), srv.chartshot("examples", "bar"), srv.chartshot("examples", "not-built-in")}
	if !slices.Equal(again, first) || len(srv.requests()) != asked {
		t.Errorf("again, as kept: asked %d more; the same: %v", len(srv.requests())-asked, slices.Equal(again, first))
	}
}

// With no server to ask, the built-in examples stand in, and stderr says
// so; under --json, where stderr is quiet, the run is as it was.
func TestExamplesWithNoServerAreTheBuiltInOnes(t *testing.T) {
	dir := aCacheOfItsOwn(t)
	none := &recorded{url: noServer}
	note := "chartshot examples: the server's examples could not be had (127.0.0.1:1 could not be reached: "
	r := none.chartshot("examples")
	if r.code != 0 || strings.Count(r.stdout, "\n") != len(everyExample()) || !strings.HasPrefix(r.stderr, note) ||
		!strings.HasSuffix(r.stderr, "), so these are the ones built into chartshot, which may be older\n") {
		t.Errorf("the list: %+v", r)
	}
	bar, _ := examples.Find("bar")
	if r := none.chartshot("examples", "bar"); r.code != 0 || r.stdout != string(examples.Option(bar)) || !strings.HasPrefix(r.stderr, note) {
		t.Errorf("bar: %+v", r)
	}
	if r := none.chartshot("examples", "themes"); !strings.HasPrefix(r.stderr, note) || !strings.HasSuffix(r.stderr, "\nchartshot examples: themes is drawn at 320 by 200: render it with -w 320 -h 200\n") {
		t.Errorf("themes: %q", r.stderr)
	}
	if r := none.chartshot("examples", "bar", "--json"); r.code != 0 || r.stderr != "" {
		t.Errorf("--json: %+v", r)
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 0 {
		t.Errorf("kept %v", entries)
	}
}

// A server whose list is not one of examples is no server; one that lists
// an example and cannot give it gives the built-in one of that name, and
// a failure for one chartshot has not built in.
func TestExamplesTheServerCannotGive(t *testing.T) {
	aCacheOfItsOwn(t)
	empty := serveExamples(t, func(w http.ResponseWriter, r *http.Request) bool {
		_, _ = w.Write([]byte("[]"))
		return true
	})
	if r := empty.chartshot("examples"); r.code != 0 || strings.Count(r.stdout, "\n") != len(everyExample()) ||
		!strings.HasPrefix(r.stderr, "chartshot examples: the server's examples could not be had (its list is not one of chart examples), ") {
		t.Errorf("an empty list: %+v", r)
	}

	later := examples.Example{Slug: "not-built-in", Name: "Not built in", Type: "scatter", Width: 600, Height: 400}
	listsOnly := serveExamples(t, func(w http.ResponseWriter, r *http.Request) bool {
		if r.URL.RawQuery != "" {
			return false
		}
		if r.URL.Path == "/v1/examples" {
			_, _ = w.Write(must(json.Marshal(append(charts(), later))))
		} else {
			apitest.Load(t, "not_found").Write(w)
		}
		return true
	})
	bar, _ := examples.Find("bar")
	if r := listsOnly.chartshot("examples", "bar"); r.code != 0 || r.stdout != string(examples.Option(bar)) ||
		!strings.HasPrefix(r.stderr, "chartshot examples: the server's examples could not be had (") {
		t.Errorf("bar: %+v", r)
	}
	if r := listsOnly.chartshot("examples", "not-built-in"); r.code == 0 || r.stdout != "" || !strings.Contains(r.stderr, "http_404") {
		t.Errorf("not-built-in: %+v", r)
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

// everyExample is every built-in example in the order `chartshot examples`
// lists them: the charts, then the diagrams.
func everyExample() []examples.Example {
	return append(examples.All(), examples.Builtin().Diagrams()...)
}

// charts is the built-in list of charts, as GET /v1/examples answers:
// the diagrams are another list's.
func charts() examples.Index {
	var list examples.Index
	for _, e := range examples.Builtin() {
		if !e.IsDiagram() {
			list = append(list, e)
		}
	}
	return list
}
