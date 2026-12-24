package cli

import (
	"bytes"
	"encoding/json"
	"net/http"
	"os"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/kmoneil/chartshot-cli/internal/api"
	"github.com/kmoneil/chartshot-cli/internal/api/apitest"
	"github.com/kmoneil/chartshot-cli/internal/examples"
	"github.com/kmoneil/chartshot-cli/internal/exitcode"
)

const (
	helloDiagram  = "sequenceDiagram\n    Alice->>Bob: Hello\n    Bob-->>Alice: Hi\n"
	brokenDiagram = "sequenceDiagram\n    Alice->>: Hello\n"
	// helloDescribed is the server's words for helloDiagram drawn or
	// checked, in each recording of it: its alt where it has no title.
	helloDescribed = "Sequence diagram: 2 participants (Alice and Bob), 2 messages."
)

// recordedDiagram is what a recording of a drawn diagram holds.
func recordedDiagram(t *testing.T, name string) api.DiagramAnswer {
	t.Helper()
	var a api.DiagramAnswer
	if err := json.Unmarshal(apitest.Load(t, name).Body, &a); err != nil || len(a.Bytes()) == 0 {
		t.Fatalf("%s holds no diagram: %v", name, err)
	}
	return a
}

// A file named .mmd is a diagram: drawn through /v1/diagram to a PNG
// named as it is, its source sent as written and nothing of a chart's.
func TestRenderDrawsADiagramNamedMmd(t *testing.T) {
	inTempDir(t, map[string]string{"hello.mmd": helloDiagram})
	srv := serveRecorded(t, "diagram_png")
	r := srv.chartshot("render", "hello.mmd")
	if r != (result{0, "hello.png\n", "chartshot render: hello.mmd: its smallest text shows at 16 CSS pixels\n"}) {
		t.Fatalf("%+v", r)
	}
	sent := srv.requests()
	if len(sent) != 1 || sent[0].path != "/v1/diagram" ||
		sent[0].body != `{"source":"sequenceDiagram\n    Alice->>Bob: Hello\n    Bob-->>Alice: Hi\n","format":"png"}` {
		t.Errorf("sent %+v", sent)
	}
	want := recordedDiagram(t, "diagram_png")
	if got, err := os.ReadFile("hello.png"); err != nil || string(got) != string(want.Image) {
		t.Errorf("hello.png is not the image the server drew: %v", err)
	}

	// --json: the file, and its size as the server says it, which the
	// recording gives at a ratio of 1.
	o := parseObject(t, "render --json", srv.chartshot("render", "hello.mmd", "--dpr", "2", "--json"))
	var got struct {
		Outputs []struct {
			Path, Format  string
			Width, Height int
			PixelRatio    float64
			SmallestText  *float64
		}
	}
	if err := json.Unmarshal([]byte(o.raw), &got); err != nil {
		t.Fatal(err)
	}
	w, h := want.Size()
	if len(got.Outputs) != 1 || got.Outputs[0].Path != "hello.png" || got.Outputs[0].Format != "png" ||
		got.Outputs[0].Width != w || got.Outputs[0].Height != h || w != 450 || got.Outputs[0].PixelRatio != 1 ||
		got.Outputs[0].SmallestText == nil || *got.Outputs[0].SmallestText != 16 {
		t.Errorf("outputs %+v for a PNG of %d by %d", got.Outputs, w, h)
	}
}

// Every diagram drawn as an image says how small its words show, in CSS
// pixels as drawn, where only --page said a text size, and getting five
// diagrams readable at 900 wide was most of the work (t329).
// -w scales it (the recorded SVG is drawn 300 wide, its own 450). Under
// --dark and --narrow, each drawing says its own, named as their
// warnings are, where they read as the first's said again.
func TestADiagramSaysItsSmallestText(t *testing.T) {
	inTempDir(t, map[string]string{"hello.mmd": helloDiagram})
	svg := serveRecorded(t, "diagram_svg")
	if r := svg.chartshot("render", "hello.mmd", "--svg", "-w", "300"); r != (result{0, "hello.svg\n", "chartshot render: hello.mmd: its smallest text shows at 10.7 CSS pixels\n"}) {
		t.Errorf("-w 300: %+v", r)
	}
	twins := serveRecorded(t, "diagram_png")
	r := twins.chartshot("render", "hello.mmd", "--dark", "--narrow", "360")
	said := "chartshot render: hello.mmd: its smallest text shows at 16 CSS pixels\n" +
		"chartshot render: hello.mmd: under the dark theme: its smallest text shows at 16 CSS pixels\n" +
		"chartshot render: hello.mmd: at 360 wide: its smallest text shows at 16 CSS pixels\n" +
		"chartshot render: hello.mmd: at 360 wide: under the dark theme: its smallest text shows at 16 CSS pixels\n"
	if r.code != 0 || r.stderr != said {
		t.Errorf("--dark --narrow: %+v", r)
	}
	// A text has no text size, and says none.
	txt := serveRecorded(t, "diagram_txt")
	if r := txt.chartshot("render", "hello.mmd", "--txt", "-o", "hello.txt"); r.code != 0 || r.stderr != "" {
		t.Errorf("--txt: %+v", r)
	}
}

// --txt with no -o is the terminal's preview: the text on stdout and
// nothing else, from a file, from stdin with --mermaid, and under --json
// in the object, where no file is named.
func TestRenderTxtPrintsTheDiagram(t *testing.T) {
	inTempDir(t, map[string]string{"hello.mmd": helloDiagram})
	srv := serveRecorded(t, "diagram_txt")
	text := recordedDiagram(t, "diagram_txt").Text
	if r := srv.chartshot("render", "hello.mmd", "--txt", "--cols", "60", "--ascii"); r != (result{0, text, ""}) {
		t.Errorf("%+v", r)
	}
	if body := srv.requests()[0].body; !strings.HasSuffix(body, `,"format":"txt","columns":60,"ascii":true}`) {
		t.Errorf("sent %s", body)
	}
	if r := srv.chartshotAt(t.Context(), helloDiagram, "render", "-", "--mermaid", "--txt"); r != (result{0, text, ""}) {
		t.Errorf("stdin: %+v", r)
	}
	if r := srv.chartshot("render", "hello.mmd", "--txt", "-o", "hello.txt"); r != (result{0, "hello.txt\n", ""}) {
		t.Errorf("-o: %+v", r)
	} else if got, _ := os.ReadFile("hello.txt"); string(got) != text {
		t.Errorf("hello.txt holds %q", got)
	}
	o := parseObject(t, "render --txt --json", srv.chartshot("render", "hello.mmd", "--txt", "--json"))
	var got struct {
		Diagram string
		Outputs []any
	}
	if err := json.Unmarshal([]byte(o.raw), &got); err != nil || got.Diagram != text || len(got.Outputs) != 0 {
		t.Errorf("diagram %q, outputs %v: %v", got.Diagram, got.Outputs, err)
	}
}

// A diagram with an error is not drawn: each error is a line as a
// compiler writes one, the exit is 3, and no file is left.
func TestRenderRefusesADiagramWithAnError(t *testing.T) {
	inTempDir(t, map[string]string{"broken.mmd": brokenDiagram})
	srv := serveRecorded(t, "diagram_invalid")
	r := srv.chartshot("render", "broken.mmd")
	want := "broken.mmd:2:13: error: expected a participant after the arrow (E0100)\n" +
		"chartshot render: The diagram has an error: line 2, column 13: expected a participant after the arrow (invalid_diagram)\n" +
		"fix the diagram where each error points; it is not drawn while it has one\n" +
		"see https://charts.littleguy.dev/docs/errors#invalid_diagram\n" +
		"request recorded0request\n"
	if r != (result{exitcode.MalformedInput.Int(), "", want}) {
		t.Errorf("%+v\nwant stderr:\n%s", r, want)
	}
	if names := filesIn(t); len(names) != 1 {
		t.Errorf("left %v", names)
	}
	o := parseObject(t, "render --json", srv.chartshot("render", "broken.mmd", "--json"))
	if !strings.Contains(o.raw, `"warnings":[{"severity":"error","path":"","message":"expected a participant after the arrow","line":2,"column":13,"code":"E0100"}]`) ||
		!strings.Contains(o.raw, `"code":"invalid_diagram"`) {
		t.Errorf("%s", o.raw)
	}
}

func TestValidateChecksADiagram(t *testing.T) {
	inTempDir(t, map[string]string{"hello.mmd": helloDiagram, "broken.mermaid": brokenDiagram})
	srv := serveRecorded(t, "validate_diagram_clean", "validate_diagram_error")
	if r := srv.chartshot("validate", "hello.mmd", "-w", "300", "--theme", "forest"); r != (result{0, "ok\n", ""}) {
		t.Errorf("clean: %+v", r)
	}
	if sent := srv.requests()[0]; sent.path != "/v1/validate" ||
		sent.body != `{"source":"sequenceDiagram\n    Alice->>Bob: Hello\n    Bob-->>Alice: Hi\n","theme":"forest","width":300}` {
		t.Errorf("sent %+v", sent)
	}
	want := "broken.mermaid:2:13: error: expected a participant after the arrow (E0100)\n" +
		"chartshot validate: The diagram has an error in it: the server found 1 error (invalid_diagram)\n" +
		"fix the diagram where each error points; it is not drawn while it has one\n"
	if r := srv.chartshot("validate", "broken.mermaid"); r != (result{exitcode.MalformedInput.Int(), "not ok, 1 error\n", want}) {
		t.Errorf("with an error: %+v", r)
	}
	if r := srv.chartshotAt(t.Context(), brokenDiagram, "validate", "-", "--mermaid"); !strings.HasPrefix(r.stderr, "stdin:2:13: error: ") {
		t.Errorf("stdin: %+v", r)
	}
}

// Checked as text, a diagram is sent with --cols and --ascii, and the
// server lays it out and warns when it cannot fit the width (t212): it
// was refused as a usage error, so a script writing into 40 columns
// learned only once it drew. --svg is a draw's, and is not sent.
func TestValidateChecksADiagramAsText(t *testing.T) {
	inTempDir(t, map[string]string{"four.mmd": "sequenceDiagram\n    Client->>Gateway: request\n    Gateway->>Service: forward\n    Service->>Database: query\n"})
	srv := serveRecorded(t, "validate_diagram_narrow", "validate_diagram_clean")
	r := srv.chartshot("validate", "four.mmd", "--txt", "--cols", "40", "--ascii")
	if r.code != exitcode.Warnings.Int() || r.stdout != "ok, 1 warning\n" ||
		r.stderr != "four.mmd: warning: the text is 52 columns wide, not the 40 asked for; its labels are wrapped as far as they go: this is the narrowest it is drawn (W0123)\n"+
			"the diagram draws, but not as asked: each warning says how\n" {
		t.Errorf("%+v", r)
	}
	if sent := srv.requests()[0]; !strings.HasSuffix(sent.body, `"format":"txt","columns":40,"ascii":true}`) {
		t.Errorf("sent %s", sent.body)
	}
	srv.chartshot("validate", "four.mmd", "--svg")
	if sent := srv.requests()[1]; strings.Contains(sent.body, `"format"`) {
		t.Errorf("--svg sent %s", sent.body)
	}
}

// What is wrong with how a diagram was asked for is said before anything
// is sent; and a diagram given where an option is read says how one is
// given.
func TestDiagramMistakesSayWhatIsWrong(t *testing.T) {
	inTempDir(t, map[string]string{"hello.mmd": helloDiagram, "option.json": bars, "unnamed.json": helloDiagram, "empty.mmd": " \n", "bytes.mmd": "flowchart\n\xff\xfe\n"})
	srv := serveRecorded(t, "diagram_png")
	for argv, want := range map[string]string{
		"render hello.mmd -h 200":                  "-h sets a chart's height, and hello.mmd is a diagram, whose height follows its width: give -w alone",
		"render hello.mmd --check-colors":          "--check-colors reads a chart's colours, and hello.mmd is a diagram",
		"render hello.mmd --svg --txt":             "--svg and --txt each name the format, and one image has one: give one",
		"render hello.mmd --cols 40":               "--cols, --rows and --ascii are of a drawing as text: give --txt or --ansi, or name the file .txt",
		"render hello.mmd --txt --rows 20":         "--rows is a chart's height as text, and hello.mmd is a diagram, whose height follows its columns",
		"render hello.mmd --ansi":                  "--ansi draws a chart as text in colour, and hello.mmd is a diagram, whose text has none: give --txt",
		"render hello.mmd -o hello.ansi":           "`-o hello.ansi`: .ansi is a chart's text in colour, and a diagram's text has none: name the file .txt",
		"render option.json --ansi --ascii":        "--ascii is plain text's, and --ansi draws in colour: give --txt with --ascii",
		"render option.json --txt --ansi":          "--txt and --ansi each name the format, and one image has one: give one",
		"render option.json -o option.webp":        "`-o option.webp`: the file's extension is the format, and chartshot draws .png and .svg, a chart's entry played as .gif or .apng, and as text .txt and .ansi in colour",
		"render option.json -d out --ansi --sheet": "--sheet is a page of images, and option.json would be drawn as text",
		"render option.json --txt --html":          "--dark, --narrow and --html are of images, and --txt and --ansi draw text",
		"render hello.mmd --svg -o hello.txt":      "--svg asks for an SVG, and `-o hello.txt` names text: leave out --svg, or name the file .svg",
		"render hello.mmd --txt -o hello.png":      "--txt asks for text, and `-o hello.png` names a PNG: leave out --txt, or name the file .txt",
		"render hello.mmd -o hello.pdf":            "`-o hello.pdf`: the file's extension is the format, and chartshot draws .png and .svg, and as text .txt",
		"render - --mermaid":                       "a diagram read from stdin needs `-o FILE`, or `-o -` for the image on stdout",
		"render hello.mmd --gif":                   "--gif plays a chart's entry, and hello.mmd is a diagram, which has none: draw it as a PNG or an SVG",
		"render hello.mmd -o hello.apng":           "`-o hello.apng`: .apng plays a chart's entry, and a diagram has none: name the file .png or .svg",
		"render hello.mmd --plays 2":               "--plays is how many times a chart's entry plays, and hello.mmd is a diagram, which has none",
		"validate hello.mmd --apng":                "--apng checks a chart's entry played, and hello.mmd is a diagram, which has none: leave it out",
		"render hello.mmd -d out --txt --sheet":    "--sheet is a page of images, and hello.mmd would be drawn as text",
		"validate hello.mmd -h 200":                "-h sets a chart's height, and hello.mmd is a diagram",
		"validate hello.mmd --ansi":                "--ansi checks a chart as text in colour is drawn, and hello.mmd is a diagram, whose text has none: give --txt",
		"validate hello.mmd --txt --rows 20":       "--rows is a chart's height as text, and hello.mmd is a diagram, whose height follows its columns",
		"validate hello.mmd --cols 40":             "--cols, --rows and --ascii are of a drawing as text: give --txt or --ansi",
		"validate option.json --svg --txt":         "--svg and --txt each name the format it is checked as: give one",
		"validate option.json --cols 40":           "--cols, --rows and --ascii are of a drawing as text: give --txt or --ansi",
		"examples --kind graph":                    "--kind is chart or diagram, and was given `graph`",
		"examples bar --kind chart":                "--kind is for the list: bar is one example, of the kind it is",
	} {
		r := srv.chartshot(strings.Fields(argv)...)
		if r.code != exitUsage || r.stdout != "" || !strings.Contains(r.stderr, want) {
			t.Errorf("%s: %+v\nwant stderr holding %q", argv, r, want)
		}
	}
	for argv, want := range map[string]string{
		"render unnamed.json":   "chartshot render: The option is not JSON: unnamed.json, line 1, column 1: invalid character 's' looking for beginning of value (invalid_json)\n" + mermaidHint + "\n",
		"validate unnamed.json": mermaidHint + "\n",
		"render empty.mmd":      "chartshot render: The diagram is empty: empty.mmd is empty (invalid_diagram)\nnothing was sent to the server\n",
		"validate bytes.mmd":    "chartshot validate: The diagram is not text: bytes.mmd is not UTF-8 text (invalid_diagram)\nnothing was sent to the server\n",
	} {
		r := srv.chartshot(strings.Fields(argv)...)
		if r.code != exitcode.MalformedInput.Int() || r.stdout != "" || !strings.HasSuffix(r.stderr, want) {
			t.Errorf("%s: %+v\nwant stderr ending %q", argv, r, want)
		}
	}
	if r := srv.chartshot("render", "missing.mmd"); r.code != exitcode.File.Int() ||
		r.stderr != "chartshot render: The diagram could not be read: missing.mmd could not be read: no such file or directory (unreadable_input)\n" {
		t.Errorf("missing: %+v", r)
	}
	if sent := srv.requests(); len(sent) != 0 {
		t.Errorf("sent %+v", sent)
	}
	// An option that is not JSON and does not open as a diagram keeps
	// its own hint.
	if err := os.WriteFile("cut.json", []byte(`{"series":[}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if r := srv.chartshot("render", "cut.json"); !strings.HasSuffix(r.stderr, "\nnothing was sent to the server\n") {
		t.Errorf("cut.json: %+v", r)
	}
}

func TestLooksLikeMermaid(t *testing.T) {
	for text, want := range map[string]bool{
		"sequenceDiagram\n  A->>B: hi": true,
		"flowchart LR\n":               true,
		"  stateDiagram-v2\n":          true,
		"xychart-beta":                 true,
		"%% a comment\npie":            true,
		"---\ntitle: x\n---\npie":      true,
		`{"series": []}`:               false,
		"[1, 2]":                       false,
		`"flowchart"`:                  false,
		"true":                         false,
		"null\n":                       false,
		"-1":                           false,
		"12 monkeys":                   false,
		"":                             false,
		"x: 1":                         false,
		"month,free,pro\nJan,1,2":      false,
	} {
		if got := looksLikeMermaid([]byte(text)); got != want {
			t.Errorf("looksLikeMermaid(%q) = %t", text, got)
		}
	}
}

// Several inputs may be charts and diagrams together, each drawn by its
// own kind's endpoint and named as its input.
func TestRenderDrawsChartsAndDiagramsInOneRun(t *testing.T) {
	inTempDir(t, map[string]string{"a.json": bars, "b.mmd": helloDiagram})
	charts, diagrams := apitest.Load(t, "render_clean"), apitest.Load(t, "diagram_png")
	srv := serveExamples(t, func(w http.ResponseWriter, r *http.Request) bool {
		switch r.URL.Path {
		case "/v1/chart":
			charts.Write(w)
		case "/v1/diagram":
			diagrams.Write(w)
		case "/v1/capabilities":
			apitest.Load(t, "capabilities").Write(w)
		default:
			return false
		}
		return true
	})
	aCacheOfItsOwn(t)
	r := srv.chartshot("render", "a.json", "b.mmd", "-d", "out")
	if r.code != 0 || r.stdout != native("out/a.png")+"\n"+native("out/b.png")+"\n" || r.stderr != "chartshot render: b.mmd: its smallest text shows at 16 CSS pixels\n" {
		t.Fatalf("%+v", r)
	}
	if got, _ := os.ReadFile(native("out/b.png")); string(got) != string(recordedDiagram(t, "diagram_png").Image) {
		t.Error("out/b.png is not the diagram the server drew")
	}
}

// The examples list the diagrams after the charts; one is found by its
// name or by a type no chart has, and printed as its source.
func TestExamplesHaveTheDiagrams(t *testing.T) {
	aCacheOfItsOwn(t)
	srv := serveExamples(t, nil)
	diagrams := examples.Builtin().Diagrams()
	r := srv.chartshot("examples", "--kind", "diagram")
	if lines := strings.Split(strings.TrimSuffix(r.stdout, "\n"), "\n"); r.code != 0 || r.stderr != "" || len(lines) != len(diagrams) ||
		strings.Fields(lines[0])[0] != diagrams[0].Slug {
		t.Errorf("--kind diagram: %+v", r)
	}
	if r := srv.chartshot("examples", "--kind", "chart"); strings.Count(r.stdout, "\n") != len(examples.All()) || strings.Contains(r.stdout, "-diagram ") {
		t.Errorf("--kind chart: %+v", r)
	}
	sequence, _ := examples.Find("sequence-diagram")
	for _, name := range []string{"sequence-diagram", "sequence", "Sequence Diagram"} {
		if r := srv.chartshot("examples", name); r != (result{0, string(examples.Option(sequence)), ""}) {
			t.Errorf("%s: %+v", name, r)
		}
	}
	// A type a chart has too is the chart's.
	if r := srv.chartshot("examples", "pie"); !strings.HasPrefix(r.stdout, "{") {
		t.Errorf("pie: %+v", r)
	}
	o := parseObject(t, "examples flowchart --json", srv.chartshot("examples", "flowchart", "--json"))
	var got struct {
		Examples []examples.Example
		Source   string
		Option   json.RawMessage
	}
	flow, _ := examples.Find("flowchart-diagram")
	if err := json.Unmarshal([]byte(o.raw), &got); err != nil || len(got.Examples) != 1 || !reflect.DeepEqual(got.Examples[0], flow) ||
		got.Source != string(examples.Option(flow)) || got.Option != nil {
		t.Errorf("%s: %v", o.raw, err)
	}
	// With no server, the built-in diagrams stand in as the charts do.
	none := &recorded{url: noServer}
	if r := none.chartshot("examples", "flowchart"); r.code != 0 || r.stdout != string(examples.Option(flow)) ||
		!strings.Contains(r.stderr, "so these are the ones built into chartshot") {
		t.Errorf("no server: %+v", r)
	}
}

// The MCP tools for diagrams, in the server's own words.
func TestTheMCPToolsDrawAndCheckADiagram(t *testing.T) {
	aCacheOfItsOwn(t)
	source := must(json.Marshal(helloDiagram))
	broken := must(json.Marshal(brokenDiagram))
	png := recordedDiagram(t, "diagram_png")
	w, h := png.Size()

	c := startMCP(t, serveRecorded(t, "diagram_png", "diagram_txt", "diagram_invalid", "validate_diagram_clean", "validate_diagram_error").url)
	c.ask("initialize", `{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"t","version":"0"}}`)

	content, isError := c.call("render_diagram", `{"source":`+string(source)+`}`)
	if isError || len(content) != 2 || content[0]["type"] != "image" || content[0]["mimeType"] != "image/png" ||
		content[1]["text"] != "drawn at "+itoa(w)+" by "+itoa(h)+", pixel ratio 1, its smallest text 16 CSS pixels, with nothing to warn about\n" {
		t.Errorf("png: %v %v", isError, content[len(content)-1])
	}
	content, isError = c.call("render_diagram", `{"source":`+string(source)+`,"format":"txt","columns":40}`)
	if isError || len(content) != 2 || content[0]["text"] != recordedDiagram(t, "diagram_txt").Text ||
		content[1]["text"] != "drawn as text to fit 40 columns, with nothing to warn about\nshow the drawing as it is, in a code block: its lines meet only in a monospace font\n" {
		t.Errorf("txt: %v %v", isError, content)
	}
	content, isError = c.call("render_diagram", `{"source":`+string(broken)+`}`)
	if !isError || len(content) != 1 || content[0]["text"] != "not drawn: the server found 1 error in the diagram; fix each where it points, then call render_diagram again\n"+
		"error line 2, column 13: expected a participant after the arrow (E0100)\n" {
		t.Errorf("invalid: %v %v", isError, content)
	}
	content, isError = c.call("validate_diagram", `{"source":`+string(source)+`}`)
	if isError || len(content) != 1 || content[0]["text"] != "ok\n" {
		t.Errorf("validate: %v %v", isError, content)
	}
	content, isError = c.call("validate_diagram", `{"source":`+string(broken)+`}`)
	if isError || content[0]["text"] != "not ok, 1 error\nthe diagram is not drawn while it has an error; fix each where it points\nerror line 2, column 13: expected a participant after the arrow (E0100)\n" {
		t.Errorf("validate, an error: %v %v", isError, content)
	}
	// What is wrong with the arguments is said here, and nothing is sent.
	for args, want := range map[string]string{
		`{}`:                              "source is the diagram in Mermaid, as a string",
		`{"source":"pie","format":"svg"}`: "A parameter is wrong: format is png or txt: an image here is a PNG",
		`{"source":"pie","height":100}`:   "the arguments are not the inputSchema's: unknown field \"height\"",
		`{"source":"pie","width":"wide"}`: "width is a whole number, and was given a string",
		`{"source":{"type":"pie"}}`:       "source is a string, and was given an object",
	} {
		content, isError = c.call("render_diagram", args)
		if text, _ := content[0]["text"].(string); !isError || !strings.Contains(text, want) {
			t.Errorf("%s: %v %q, want %q", args, isError, text, want)
		}
	}
	content, isError = c.call("validate_diagram", `{"source":"pie","format":"txt"}`)
	if text, _ := content[0]["text"].(string); !isError || !strings.Contains(text, "format, columns and ascii are render_diagram's") {
		t.Errorf("validate_diagram with a format: %v %q", isError, text)
	}

	// chart_reference lists the diagrams after the charts, and gives one's
	// source by its name or type.
	ref := startMCP(t, serveExamples(t, nil).url)
	ref.ask("initialize", `{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"t","version":"0"}}`)
	content, isError = ref.call("chart_reference", `{}`)
	if text, _ := content[0]["text"].(string); isError ||
		!strings.Contains(text, "\n\nA diagram in Mermaid of each type, which render_diagram draws; call chart_reference with its name or type for its source.\n\n  pie-diagram ") {
		t.Errorf("the list: %v %q", isError, text)
	}
	sequence, _ := examples.Find("sequence-diagram")
	content, isError = ref.call("chart_reference", `{"type":"Sequence Diagram"}`)
	if text, _ := content[0]["text"].(string); isError ||
		text != "sequence-diagram: "+sequence.About+" render_diagram draws it at its layout's own size. Change its labels, and keep its shape:\n\n"+string(examples.Option(sequence)) {
		t.Errorf("sequence: %v %q", isError, text)
	}
}

func itoa(n int) string { return strconv.Itoa(n) }

// A list is read for the examples of the kind asked for: one holding
// both kinds gives each its own, an example with no kind is a chart
// (a server from before there were diagrams), and a list with none of
// the kind, or an example of no slug, is no list.
func TestReadIndexKeepsTheKindAskedFor(t *testing.T) {
	both := []byte(`[{"slug":"bar","type":"bar"},{"slug":"pie","kind":"chart","type":"pie"},{"slug":"pie-diagram","kind":"diagram","type":"pie"}]`)
	if x, ok := readIndex(both, examples.KindChart); !ok || len(x) != 2 || x[0].Kind != examples.KindChart || x[1].Slug != "pie" {
		t.Errorf("charts: %+v, %t", x, ok)
	}
	if x, ok := readIndex(both, examples.KindDiagram); !ok || len(x) != 1 || x[0].Slug != "pie-diagram" {
		t.Errorf("diagrams: %+v, %t", x, ok)
	}
	for _, raw := range []string{``, `[]`, `{}`, `[{"slug":"bar","type":"bar"}]`, `[{"slug":"","kind":"diagram"}]`} {
		if x, ok := readIndex([]byte(raw), examples.KindDiagram); ok {
			t.Errorf("%s: %+v", raw, x)
		}
	}
}

// url prints a diagram's link once the server has checked it, in each
// form; one with an error has no link.
func TestURLLinksADiagram(t *testing.T) {
	inTempDir(t, map[string]string{"hello.mmd": helloDiagram, "broken.mmd": brokenDiagram, "option.json": bars})
	srv := serveDiagram(t, "validate_diagram_clean")
	const d = "d=sequenceDiagram%0A%20%20%20%20Alice-%3E%3EBob%3A%20Hello%0A%20%20%20%20Bob--%3E%3EAlice%3A%20Hi"
	link := srv.url + "/v1/diagram.png?" + d
	if r := srv.chartshot("url", "hello.mmd"); r != (result{0, link + "\n", ""}) {
		t.Errorf("%+v", r)
	}
	// Checked, then drawn once: one that validates may be too large to
	// draw, and its size is only known drawn.
	if sent := srv.requests(); len(sent) != 2 || sent[0].path != "/v1/validate" || !strings.HasPrefix(sent[0].body, `{"source":"sequenceDiagram`) || sent[1].path != "/v1/diagram" {
		t.Errorf("sent %+v", sent)
	}
	for argv, want := range map[string]string{
		"url hello.mmd --markdown":               "![" + helloDescribed + "](" + link + ")\n",
		"url hello.mmd --markdown --alt Hello":   "![Hello](" + link + ")\n",
		"url hello.mmd --html":                   `<img src="` + link + `" width="450" height="277" alt="` + helloDescribed + `">` + "\n",
		"url hello.mmd --html -w 300 --dpr 2":    `<img src="` + srv.url + `/v1/diagram.png?w=300&amp;dpr=2&amp;` + d + `" width="450" height="277" alt="` + helloDescribed + `">` + "\n",
		"url hello.mmd --html -w 300 --no-check": `<img src="` + srv.url + `/v1/diagram.png?w=300&amp;` + d + `" width="300" alt="Sequence diagram">` + "\n",
		"url hello.mmd --svg --theme forest":     srv.url + "/v1/diagram.svg?theme=forest&" + d + "\n",
		"url hello.mmd --txt --cols 40 --ascii":  srv.url + "/v1/diagram.txt?cols=40&ascii=1&" + d + "\n",
		"url hello.mmd --no-check":               link + "\n",
	} {
		if r := srv.chartshot(strings.Fields(argv)...); r != (result{0, want, ""}) {
			t.Errorf("%s: %+v\nwant %s", argv, r, want)
		}
	}
	if r := srv.chartshotAt(t.Context(), helloDiagram, "url", "-", "--mermaid", "--no-check"); r != (result{0, link + "\n", ""}) {
		t.Errorf("stdin: %+v", r)
	}
	for argv, want := range map[string]string{
		"url hello.mmd -h 200":           "-h sets a chart's height, and hello.mmd is a diagram",
		"url hello.mmd --svg --txt":      "--svg, --gif, --apng, --txt and --ansi each name the format, and one link has one: give one",
		"url hello.mmd --gif":            "--gif links to a chart's entry played, and hello.mmd is a diagram, which has none: link to it as a PNG or an SVG",
		"url hello.mmd --plays 1":        "--plays is how many times a chart's entry plays, and hello.mmd is a diagram, which has none",
		"url hello.mmd --txt --html":     "--markdown and --html are an image's, and --txt and --ansi link to text: give one",
		"url hello.mmd --cols 40":        "--cols, --rows and --ascii are of a drawing as text: give --txt or --ansi",
		"url hello.mmd --ansi":           "--ansi links to a chart as text in colour, and hello.mmd is a diagram, whose text has none: give --txt",
		"url option.json --ansi --ascii": "--ascii is plain text's, and --ansi draws in colour: give --txt with --ascii",
	} {
		r := srv.chartshot(strings.Fields(argv)...)
		if r.code != exitUsage || r.stdout != "" || !strings.Contains(r.stderr, want) {
			t.Errorf("%s: %+v\nwant stderr holding %q", argv, r, want)
		}
	}

	bad := serveRecorded(t, "validate_diagram_error")
	if r := bad.chartshot("url", "broken.mmd"); r.code != exitcode.MalformedInput.Int() || r.stdout != "" ||
		!strings.HasPrefix(r.stderr, "broken.mmd:2:13: error: expected a participant after the arrow (E0100)\nchartshot url: The diagram has an error in it: ") {
		t.Errorf("an error: %+v", r)
	}

	// Past what a link may be, in either form: refused, nothing sent.
	long := "flowchart LR\n" + strings.Repeat("    A --> B\n", 1000)
	if err := os.WriteFile("long.mmd", []byte(long), 0o644); err != nil {
		t.Fatal(err)
	}
	asked := len(srv.requests())
	if r := srv.chartshot("url", "long.mmd"); r.code != exitcode.Refused.Int() || r.stdout != "" ||
		!strings.HasPrefix(r.stderr, "chartshot url: The diagram is too large for a link: its link would be ") || len(srv.requests()) != asked {
		t.Errorf("long: %+v", r)
	}
}

// A server that says no size (one from before 2026-12-08) has its PNG's
// pixels read, and worked back by the ratio asked for; an SVG has none.
func TestADiagramsSizeIsWorkedBackWhenTheServerSaysNone(t *testing.T) {
	png := []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR\x00\x00\x02\x58\x00\x00\x01\x73rest")
	two := 2.0
	for name, c := range map[string]struct {
		a     api.DiagramAnswer
		r     api.DiagramRequest
		w, h  int
		ratio float64
	}{
		"a PNG at 2":   {api.DiagramAnswer{Image: png, MimeType: "image/png"}, api.DiagramRequest{PixelRatio: &two}, 300, 186, 2},
		"a PNG":        {api.DiagramAnswer{Image: png, MimeType: "image/png"}, api.DiagramRequest{}, 600, 371, 1},
		"an SVG":       {api.DiagramAnswer{Image: []byte("<svg/>"), MimeType: "image/svg+xml"}, api.DiagramRequest{}, 0, 0, 0},
		"the server's": {api.DiagramAnswer{Image: png, MimeType: "image/png", Width: 300, Height: 185, PixelRatio: 2}, api.DiagramRequest{}, 300, 185, 2},
	} {
		if w, h, ratio := diagramSize(&c.a, c.r); w != c.w || h != c.h || ratio != c.ratio {
			t.Errorf("%s: %d by %d at %v, want %d by %d at %v", name, w, h, ratio, c.w, c.h, c.ratio)
		}
	}
}

// A diagram that validates may still be past the server's size at the
// --dpr asked for: url draws it once, and prints no link for one that
// would show an error where it is opened.
func TestURLPrintsNoLinkForADiagramTooLargeToDraw(t *testing.T) {
	inTempDir(t, map[string]string{"hello.mmd": helloDiagram})
	srv := serveRecorded(t, "validate_diagram_clean", "canvas_too_large")
	r := srv.chartshot("url", "hello.mmd", "--dpr", "2")
	if r.code != exitcode.Refused.Int() || r.stdout != "" || !strings.Contains(r.stderr, "(canvas_too_large)") {
		t.Errorf("%+v", r)
	}
}

// A diagram past the canvas is offered what fits in the caller's own
// names: --dpr and -w on the command line, pixelRatio and width to a
// tool, where the server says "a width (w) of 410" (t237).
func TestADiagramTooLargeIsOfferedWhatFitsInTheCallersWords(t *testing.T) {
	inTempDir(t, map[string]string{"hello.mmd": helloDiagram})
	for name, want := range map[string]string{
		"diagram_too_large_ratio": "at a pixel ratio of 3, past this plan's 4000000 device pixels or 8192 on a side; --dpr 2.42 fits (canvas_too_large)",
		"diagram_too_large_width": "at a pixel ratio of 1, past this plan's 4000000 device pixels or 8192 on a side; -w 410 fits at this --dpr (canvas_too_large)",
	} {
		srv := serveRecorded(t, name)
		if r := srv.chartshot("render", "hello.mmd", "-o", "out.png"); r.code != exitcode.Refused.Int() || !strings.Contains(r.stderr, want) {
			t.Errorf("%s: %+v", name, r)
		}
	}
	c := startMCP(t, serveRecorded(t, "diagram_too_large_width").url)
	content, isError := c.call("render_diagram", `{"source":"sequenceDiagram\n    A->>B: hi\n"}`)
	if text, _ := content[0]["text"].(string); !isError || !strings.Contains(text, "; width 410 fits at this pixelRatio") || strings.Contains(text, "(w)") {
		t.Errorf("tool: %v %v", isError, content)
	}
}

// A body past what the server reads of any is said with what to do, not
// a bare "Payload Too Large"; and a diagram past its size is called one,
// where the server calls it an option (t238).
func TestTooLargeIsSaidOfWhatWasSent(t *testing.T) {
	inTempDir(t, map[string]string{"hello.mmd": helloDiagram, "option.json": bars})
	srv := serveRecorded(t, "payload_too_large", "diagram_too_large")
	if r := srv.chartshot("render", "option.json"); r.code != exitcode.Refused.Int() ||
		!strings.HasPrefix(r.stderr, "chartshot render: The request is too large: the server reads no request this large, before any plan's limit (http_413)\n"+hints["option_too_large"]+"\n") {
		t.Errorf("413: %+v", r)
	}
	if r := srv.chartshot("render", "hello.mmd"); !strings.HasPrefix(r.stderr, "chartshot render: The diagram is too large: the body passes 54096 bytes") ||
		!strings.Contains(r.stderr, "(option_too_large)\n"+diagramTooLarge+"\n") {
		t.Errorf("a diagram: %+v", r)
	}
}

// Under a drawing's warning that an edge passes behind a node or a label,
// render, of one and of several, and render_diagram name the check that
// says which line to move, which the server looks for in a check alone;
// a check's own report does not, nor a drawing with another warning, or
// one accepted (t460).
func TestADrawingsEdgeBehindANodeNamesTheCheckThatSaysTheMove(t *testing.T) {
	inTempDir(t, map[string]string{"a.mmd": helloDiagram, "b.mmd": helloDiagram})
	aCacheOfItsOwn(t)
	warned := func(recording, code string) apitest.Recording {
		a := apitest.Load(t, recording)
		a.Body = bytes.Replace(a.Body, []byte(`"warnings":[]`), []byte(`"warnings":[{"severity":"warning","path":"","line":2,"column":5,"message":"the edge passes behind it","code":"`+code+`"}]`), 1)
		return a
	}
	const hint = diagramHint + "chartshot validate names the line of the diagram to move, where moving one clears a warning\n"
	for _, code := range []string{"W0126", "W0136"} {
		srv := serveAnswers(t, warned("diagram_png", code))
		for _, args := range [][]string{{"render", "a.mmd", "-o", "a.png"}, {"render", "a.mmd", "b.mmd", "-d", "out"}} {
			if r := srv.chartshot(args...); r.code != exitcode.Warnings.Int() || !strings.HasSuffix(r.stderr, hint) {
				t.Errorf("%s %v: %+v", code, args, r)
			}
		}
		if r := srv.chartshot("render", "a.mmd", "-o", "a.png", "--accept", code); strings.Contains(r.stderr, "to move") {
			t.Errorf("%s accepted: %+v", code, r)
		}
		if r := serveAnswers(t, warned("validate_diagram_clean", code)).chartshot("validate", "a.mmd"); r.code != exitcode.Warnings.Int() || !strings.HasSuffix(r.stderr, diagramHint) {
			t.Errorf("%s, a check: %+v", code, r)
		}
	}
	if r := serveAnswers(t, warned("diagram_png", "W0135")).chartshot("render", "a.mmd", "-o", "a.png"); strings.Contains(r.stderr, "to move") {
		t.Errorf("another warning: %+v", r)
	}
	c := startMCP(t, serveAnswers(t, warned("diagram_png", "W0126")).url)
	content, isError := c.call("render_diagram", `{"source":"flowchart TB\n    a-->b\n"}`)
	if text, _ := content[len(content)-1]["text"].(string); isError || !strings.Contains(text, diagramHint+"validate_diagram names the line of the diagram to move, ") {
		t.Errorf("render_diagram: %v %v", isError, content[len(content)-1])
	}
}
