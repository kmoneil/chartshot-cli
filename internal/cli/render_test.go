package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/kmoneil/chartshot-cli/internal/api"
	"github.com/kmoneil/chartshot-cli/internal/api/apitest"
	"github.com/kmoneil/chartshot-cli/internal/exitcode"
	"github.com/kmoneil/chartshot-cli/internal/report"
	"github.com/kmoneil/chartshot-cli/internal/skill"
)

const bars = `{"xAxis":{"type":"category","data":["a","b","c"]},"yAxis":{},"series":[{"type":"bar","data":[3,1,2]}]}`

// cleanDescribed is the server's words for what render_clean drew, which
// the fake server answers every chart with: each image's alt but for its
// title (t327).
const cleanDescribed = "Bar chart, 3 bars: highest a 3, lowest b 1."

// recorded is a fake chartshot server that answers with the live API's
// recorded answers, in order, the last repeating, and keeps what it was
// sent.
type recorded struct {
	url  string
	mu   sync.Mutex
	sent []sentRequest
}

type sentRequest struct{ path, body, auth string }

func serveRecorded(t *testing.T, names ...string) *recorded {
	t.Helper()
	answers := make([]apitest.Recording, len(names))
	for i, n := range names {
		answers[i] = apitest.Load(t, n)
	}
	return serveAnswers(t, answers...)
}

// serveAnswers is serveRecorded with the answers given: a recording
// changed in the test, for an answer the live API gives but none
// recorded has.
func serveAnswers(t *testing.T, answers ...apitest.Recording) *recorded {
	t.Helper()
	s := &recorded{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		s.mu.Lock()
		s.sent = append(s.sent, sentRequest{r.URL.Path, string(body), r.Header.Get("Authorization")})
		a := answers[min(len(s.sent), len(answers))-1]
		s.mu.Unlock()
		a.Write(w)
	}))
	t.Cleanup(srv.Close)
	s.url = srv.URL
	return s
}

// serveDiagram answers /v1/validate with the recording validate and
// any other path with a diagram drawn as a PNG, whatever the order.
func serveDiagram(t *testing.T, validate string) *recorded {
	t.Helper()
	checked, drawn := apitest.Load(t, validate), apitest.Load(t, "diagram_png")
	s := &recorded{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		s.mu.Lock()
		s.sent = append(s.sent, sentRequest{r.URL.Path, string(body), r.Header.Get("Authorization")})
		s.mu.Unlock()
		if r.URL.Path == "/v1/validate" {
			checked.Write(w)
			return
		}
		drawn.Write(w)
	}))
	t.Cleanup(srv.Close)
	s.url = srv.URL
	return s
}

func (s *recorded) requests() []sentRequest {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.sent)
}

// chartshotAt runs chartshot against the server, with stdin.
func (s *recorded) chartshotAt(ctx context.Context, stdin string, argv ...string) result {
	var out, errb bytes.Buffer
	code := Main(ctx, argv, Env{
		Stdin:  strings.NewReader(stdin),
		Stdout: &out,
		Stderr: &errb,
		Getenv: func(k string) string {
			if k == api.EnvBaseURL {
				return s.url
			}
			return ""
		},
	})
	return result{code, out.String(), errb.String()}
}

func (s *recorded) chartshot(argv ...string) result {
	return s.chartshotAt(context.Background(), "", argv...)
}

// inTempDir moves the test into a directory of its own, holding the files
// given, and returns the directory.
func inTempDir(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	t.Chdir(dir)
	for name, content := range files {
		if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// recordedImage is the image a recording of a drawn chart holds.
func recordedImage(t *testing.T, name string) []byte {
	t.Helper()
	var a api.Answer
	if err := json.Unmarshal(apitest.Load(t, name).Body, &a); err != nil || len(a.Image) == 0 {
		t.Fatalf("%s holds no image: %v", name, err)
	}
	return a.Image
}

// filesIn is every name in the working directory, so a test can see that
// nothing was left behind.
func filesIn(t *testing.T) []string {
	t.Helper()
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names
}

func readString(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestRenderWritesTheImageAndSaysWhere(t *testing.T) {
	inTempDir(t, map[string]string{"option.json": bars + "\n"})
	srv := serveRecorded(t, "render_clean")
	r := srv.chartshot("render", "option.json", "-o", "chart.png", "-w", "160", "-h", "100")
	if r != (result{0, "chart.png\n", ""}) {
		t.Fatalf("%+v", r)
	}
	if got := readString(t, "chart.png"); got != string(recordedImage(t, "render_clean")) {
		t.Errorf("chart.png is not the image the server drew (%d bytes)", len(got))
	}
	want := []sentRequest{{"/v1/chart", `{"option":` + bars + `,"width":160,"height":100,"format":"png"}`, ""}}
	if got := srv.requests(); !slices.Equal(got, want) {
		t.Errorf("sent %+v\nwant %+v", got, want)
	}
	if got := filesIn(t); !slices.Equal(got, []string{"chart.png", "option.json"}) {
		t.Errorf("the directory holds %q", got)
	}
}

func TestRenderWithNoOutputNamesTheImageAfterTheOption(t *testing.T) {
	inTempDir(t, map[string]string{"charts/sales.json": bars})
	if r := serveRecorded(t, "render_clean").chartshot("render", "charts/sales.json"); r != (result{0, "sales.png\n", ""}) {
		t.Errorf("render charts/sales.json: %+v", r)
	}
	srv := serveRecorded(t, "render_svg")
	if r := srv.chartshot("render", "--svg", "charts/sales.json"); r != (result{0, "sales.svg\n", ""}) {
		t.Errorf("render --svg charts/sales.json: %+v", r)
	}
	if !strings.HasPrefix(readString(t, "sales.svg"), "<svg") {
		t.Error("sales.svg is not an SVG")
	}
	if body := srv.requests()[0].body; !strings.Contains(body, `"format":"svg"`) {
		t.Errorf("asked for %s", body)
	}
}

func TestRenderWritesTheImageWithItsWarnings(t *testing.T) {
	inTempDir(t, map[string]string{"option.json": bars})
	r := serveRecorded(t, "render_warnings").chartshot("render", "option.json", "-o", "chart.png")
	want := result{exitcode.Warnings.Int(), "chart.png\n",
		"warning series[0].itemStyle.color: '#zz' is not a recognised colour (W1003)\n" +
			"warning bogus: unknown key ignored (W1001)\n" + warningsHint}
	if r != want {
		t.Fatalf("got  %+v\nwant %+v", r, want)
	}
	if readString(t, "chart.png") != string(recordedImage(t, "render_warnings")) {
		t.Error("chart.png is not the image the server drew")
	}
}

func TestRenderJSONReportsTheFileAndTheWarnings(t *testing.T) {
	inTempDir(t, map[string]string{"option.json": bars})
	r := serveRecorded(t, "render_warnings").chartshot("render", "option.json", "-o", "chart.png", "--json")
	o := parseObject(t, "render --json", r)
	if o.Command != "render" || o.Exit != exitcode.Warnings.Int() || o.Error != nil || len(o.Warnings) != 2 {
		t.Fatalf("%s", r.stdout)
	}
	var out report.Output
	if err := json.Unmarshal(o.Outputs[0], &out); err != nil {
		t.Fatal(err)
	}
	image := recordedImage(t, "render_warnings")
	// description is the server's words for what was drawn (t327).
	if want := (report.Output{Path: "chart.png", Format: "png", Bytes: int64(len(image)), Width: 160, Height: 100, PixelRatio: 1,
		Description: "Bar chart, 2 bars: highest b 2, lowest a 1."}); out != want {
		t.Errorf("output %+v, want %+v", out, want)
	}
	// record.sh pins a render's time to 2 ms, so 2 is the server's value come
	// through, where 0 would be a field lost.
	if !strings.Contains(r.stdout, `"renderMs":2,`) {
		t.Errorf("renderMs is not the recorded 2: %s", r.stdout)
	}
}

func TestStrictWritesNothingWhenThereAreWarnings(t *testing.T) {
	inTempDir(t, map[string]string{"option.json": bars, "chart.png": "the old chart"})
	r := serveRecorded(t, "render_warnings").chartshot("render", "option.json", "-o", "chart.png", "--strict")
	if r.code != exitcode.StrictRefusal.Int() || r.stdout != "" {
		t.Fatalf("%+v", r)
	}
	want := "warning series[0].itemStyle.color: '#zz' is not a recognised colour (W1003)\n" +
		"warning bogus: unknown key ignored (W1001)\n" +
		"chartshot render: Warnings under --strict: the server found 2 warnings, so nothing was written (strict_refusal)\n" +
		"fix the option where each warning points, or leave out --strict to write the image with them\n"
	if r.stderr != want {
		t.Errorf("stderr:\n%s\nwant:\n%s", r.stderr, want)
	}
	if readString(t, "chart.png") != "the old chart" {
		t.Error("chart.png was written under --strict")
	}
	if got := filesIn(t); !slices.Equal(got, []string{"chart.png", "option.json"}) {
		t.Errorf("the directory holds %q", got)
	}

	o := parseObject(t, "render --strict --json", serveRecorded(t, "render_warnings").chartshot("render", "option.json", "-o", "chart.png", "--strict", "--json"))
	if o.Exit != exitcode.StrictRefusal.Int() || o.Error == nil || o.Error.Code != report.CodeStrictRefusal || len(o.Warnings) != 2 || len(o.Outputs) != 0 {
		t.Errorf("%+v", o)
	}

	// With nothing to warn of, --strict changes nothing.
	if r := serveRecorded(t, "render_clean").chartshot("render", "option.json", "-o", "chart.png", "--strict"); r != (result{0, "chart.png\n", ""}) {
		t.Errorf("a clean render under --strict: %+v", r)
	}
}

func TestRenderReadsTheOptionFromStdin(t *testing.T) {
	inTempDir(t, nil)
	srv := serveRecorded(t, "render_clean")
	r := srv.chartshotAt(context.Background(), "\n"+bars+"\n", "render", "-", "-o", "out.png")
	if r != (result{0, "out.png\n", ""}) {
		t.Fatalf("%+v", r)
	}
	if got := srv.requests(); len(got) != 1 || got[0].body != `{"option":`+bars+`,"format":"png"}` {
		t.Errorf("sent %+v", got)
	}
}

func TestRenderToStdoutWritesTheImageAlone(t *testing.T) {
	inTempDir(t, map[string]string{"option.json": bars})
	r := serveRecorded(t, "render_clean").chartshot("render", "option.json", "-o", "-")
	if r.code != 0 || r.stderr != "" || r.stdout != string(recordedImage(t, "render_clean")) {
		t.Errorf("exit %d, stderr %q, %d bytes on stdout", r.code, r.stderr, len(r.stdout))
	}
	r = serveRecorded(t, "render_warnings").chartshot("render", "option.json", "-o", "-")
	if r.code != exitcode.Warnings.Int() || r.stdout != string(recordedImage(t, "render_warnings")) || r.stderr != "warning series[0].itemStyle.color: '#zz' is not a recognised colour (W1003)\nwarning bogus: unknown key ignored (W1001)\n"+warningsHint {
		t.Errorf("with warnings: exit %d, stderr %q, %d bytes on stdout", r.code, r.stderr, len(r.stdout))
	}
	// "the chart draws" is not said of one with an error, nor of one that
	// draws nothing (t218); the image is still written, as exit 4 says.
	// A series with no axes to stand on is not drawn, so its chart is
	// both (t250).
	r = serveRecorded(t, "render_error").chartshot("render", "option.json", "-o", "-")
	if r.code != exitcode.Warnings.Int() || r.stdout != string(recordedImage(t, "render_error")) || !strings.HasSuffix(r.stderr, "draws nothing: its only series has an error (W1206)\n"+errorsHint) {
		t.Errorf("with an error: exit %d, stderr %q", r.code, r.stderr)
	}
	r = serveRecorded(t, "render_nothing").chartshot("render", "option.json", "-o", "-")
	if r.code != exitcode.Warnings.Int() || r.stderr != "warning option: draws nothing: no series, graphic or title; series is a list of what to draw (W1206)\n"+nothingHint {
		t.Errorf("drawing nothing: exit %d, stderr %q", r.code, r.stderr)
	}
	r = serveRecorded(t, "render_svg").chartshot("render", "option.json", "--svg", "-o", "-")
	if r.code != 0 || !strings.HasPrefix(r.stdout, "<svg") {
		t.Errorf("--svg -o -: exit %d, stdout %.40q", r.code, r.stdout)
	}
	if got := filesIn(t); !slices.Equal(got, []string{"option.json"}) {
		t.Errorf("the directory holds %q", got)
	}
}

func TestRenderSendsEveryOptionGiven(t *testing.T) {
	inTempDir(t, map[string]string{"option.json": bars})
	srv := serveRecorded(t, "render_svg")
	r := srv.chartshot("render", "option.json", "-o", "chart.svg", "-w", "160", "-h", "100", "--dpr", "2", "--theme", "dark", "--bg", "transparent")
	if r != (result{0, "chart.svg\n", ""}) {
		t.Fatalf("%+v", r)
	}
	want := `{"option":` + bars + `,"width":160,"height":100,"pixelRatio":2,"format":"svg","theme":"dark","background":"transparent"}`
	if got := srv.requests(); len(got) != 1 || got[0].body != want {
		t.Errorf("sent %+v\nwant %s", got, want)
	}
	if !strings.HasPrefix(readString(t, "chart.svg"), "<svg") {
		t.Error("chart.svg is not an SVG")
	}
}

func TestRenderUsageMistakesSendNothing(t *testing.T) {
	inTempDir(t, map[string]string{"option.json": bars, "chart.png": bars})
	cases := []struct {
		argv []string
		want string
	}{
		{[]string{"render"}, "chartshot render: needs the option or the diagram to draw: a file, or - for stdin"},
		{[]string{"render", "option.json", "chart.png", "-o", "c.png"}, "-o names the file of one input, and 2 were given: draw several into a directory with -d DIR"},
		{[]string{"render", "option.json", "-d", "out", "-o", "c.png"}, "-o and -d both say where the image goes: give one"},
		{[]string{"render", "option.json", "-"}, "stdin (-) is an input alone: draw it on its own, with -o"},
		{[]string{"render", "option.json", "x/option.json"}, "option.json and x/option.json would both be drawn to option.png: draw them in two runs, or rename one"},
		{[]string{"render", "option.json", "OPTION.json", "-d", "out"}, "option.json and OPTION.json would both be drawn to " + filepath.Join("out", "OPTION.png")},
		{[]string{"render", "option.json", "option-grey.json", "-d", "out", "--grey"}, "option.json in greys and option-grey.json would both be drawn to " + filepath.Join("out", "option-grey.png") + ": rename one"},
		{[]string{"render", "Option-Dark-Grey.json", "option.json", "-d", "out", "--grey", "--dark"}, "option.json in greys and Option-Dark-Grey.json would both be drawn to " + filepath.Join("out", "option-dark-grey.png")},
		{[]string{"render", "option.json", "--jobs", "3"}, "--jobs is 1 or 2, and was given 3: the server draws two at once"},
		{[]string{"render", "-", "--changed", "-o", "c.png"}, "--changed compares a file's time with its image's, and stdin has none"},
		{[]string{"render", "option.json", "--changed", "-o", "-"}, "--changed compares an image file's time with its input's, and `-o -` writes no file"},
		{[]string{"render", "-"}, "an option read from stdin needs `-o FILE`, or `-o -` for the image on stdout"},
		{[]string{"render", "option.json", "--svg", "-o", "c.png"}, "--svg asks for an SVG, and `-o c.png` names a PNG: leave out --svg, or name the file .svg"},
		{[]string{"render", "option.json", "-o", "c.jpg"}, "`-o c.jpg`: the file's extension is the format, and chartshot draws .png and .svg"},
		{[]string{"render", "option.json", "-o", "chart"}, "`-o chart`: the file's extension is the format"},
		{[]string{"render", "chart.png", "-o", "./chart.png"}, "the image would be written over the option in chart.png"},
		{[]string{"render", "option.json", "--dpr", "NaN"}, "option `--dpr` does not take \"NaN\": want a number"},
		{[]string{"render", "option.json", "-w", "1.5"}, "option `-w` does not take \"1.5\": want pixels, 600, or a length on paper"},
		{[]string{"render", "option.json", "-h"}, "option `-h` needs a value"},
	}
	srv := serveRecorded(t, "render_clean")
	for _, c := range cases {
		name := strings.Join(c.argv, " ")
		r := srv.chartshot(c.argv...)
		if r.code != exitUsage || r.stdout != "" {
			t.Errorf("%s: exit %d, stdout %q", name, r.code, r.stdout)
		}
		if !strings.Contains(r.stderr, c.want) || !strings.Contains(r.stderr, "run `chartshot help render`") {
			t.Errorf("%s: stderr lacks %q:\n%s", name, c.want, r.stderr)
		}
	}
	// Asked for as JSON, the mistake is told as JSON, on the stdout the
	// image would have taken.
	o := parseObject(t, "render -o - --json", srv.chartshot("render", "option.json", "-o", "-", "--json"))
	if o.Exit != exitUsage || o.Error == nil || !strings.HasPrefix(o.Error.Detail, "--json and `-o -` both want stdout") {
		t.Errorf("render -o - --json: %+v", o)
	}
	if n := len(srv.requests()); n != 0 {
		t.Errorf("%d requests were sent", n)
	}
	if got := filesIn(t); !slices.Equal(got, []string{"chart.png", "option.json"}) {
		t.Errorf("the directory holds %q", got)
	}
}

// A stray character that is not ASCII is placed at its own column, where
// Go 1.26's decoder stops after its first byte and 1.27's after its last.
// Fuzzing under 1.27 found it: there, `{"a": é}` was column 8, and 뻿
// alone column 3 of a line one character long.
func TestASyntaxErrorIsPlacedAtTheCharacterWhereverTheDecoderStops(t *testing.T) {
	cases := []struct {
		data      string
		offsets   []int64
		line, col int
	}{
		{`{"a": x}`, []int64{7}, 1, 7},
		{`{"a": é}`, []int64{7, 8}, 1, 7},
		{`{"a": 뻿}`, []int64{7, 9}, 1, 7},
		{"{\n  \"b\": ﺿ\n}", []int64{10, 12}, 2, 8},
		{"\U00081cf3", []int64{1, 4}, 1, 1},
		{"\xeb", []int64{1}, 1, 1},
		{`{"é": x}`, []int64{8}, 1, 7},
	}
	for _, c := range cases {
		for _, off := range c.offsets {
			if line, col := place([]byte(c.data), &json.SyntaxError{Offset: off}); line != c.line || col != c.col {
				t.Errorf("place(%q) at offset %d: line %d, column %d, want %d, %d", c.data, off, line, col, c.line, c.col)
			}
		}
	}
}

// A bad escape in a string: Go 1.26 stops after the character that is
// wrong in it and names that one; 1.27 stops after the escape's whole
// window, which can end inside a character, and quotes the window. Each
// is placed where its message points: the character, or the backslash.
// The last case is fuzzing's, under 1.27: its window ends three bytes
// into a four-byte character.
func TestABadEscapeIsPlacedWhereEachGoSaysItIs(t *testing.T) {
	const wide = "\"\\u0\U00093bd1\""
	cases := []struct {
		data string
		at   int
		msg  string
		col  int
	}{
		{`"\u0x"`, 5, `invalid character 'x' in \u hexadecimal character escape`, 5},
		{`"\u0x"`, 6, "invalid escape sequence `\\u0x\"` in string", 2},
		{`{"a": "\u12G4"}`, 12, `invalid character 'G' in \u hexadecimal character escape`, 12},
		{`{"a": "\u12G4"}`, 13, "invalid escape sequence `\\u12G4` in string", 8},
		{`"\é"`, 3, `invalid escape sequence "\\\xc3" in string`, 2},
		{wide, 5, `invalid character 'ò' in \u hexadecimal character escape`, 5},
		{wide, 7, `invalid escape sequence "\\u0\xf2\x93\xaf" in string`, 2},
		// A message neither Go writes: the place is still a character's.
		{wide, 7, "something else", 5},
	}
	for _, c := range cases {
		if line, col := placeAt([]byte(c.data), c.at, c.msg); line != 1 || col != c.col {
			t.Errorf("placeAt(%q, %d, %q): line %d, column %d, want 1, %d", c.data, c.at, c.msg, line, col, c.col)
		}
	}
}

func TestAnOptionThatIsNotJSONSaysWhereAndSendsNothing(t *testing.T) {
	cases := []struct {
		content string
		want    string
	}{
		{`{"series": [1, 2,]}`, "option.json, line 1, column 18: invalid character ']' looking for beginning of value"},
		{"{\n  \"a\": 1,\n  \"b\" 2\n}\n", "option.json, line 3, column 7: invalid character '2' after object key"},
		{`{"a": [1, 2`, "option.json, line 1, column 12: unexpected end of JSON input"},
		{"{}\n\nx", "option.json, line 3, column 1: invalid character 'x' after top-level value"},
		// Columns are characters, not bytes.
		{`{"é": 1,}`, "option.json, line 1, column 9: invalid character '}' looking for beginning of object key string"},
		{"", "option.json is empty"},
		{" \n\t\n", "option.json is empty"},
		{"\xff\xfe{\x00}\x00", "option.json is UTF-16 text"},
	}
	srv := serveRecorded(t, "render_clean")
	for _, c := range cases {
		inTempDir(t, map[string]string{"option.json": c.content})
		r := srv.chartshot("render", "option.json")
		if r.code != exitcode.MalformedInput.Int() || r.stdout != "" {
			t.Errorf("%q: exit %d, stdout %q", c.content, r.code, r.stdout)
		}
		if want := "chartshot render: The option is not JSON: " + c.want + " (invalid_json)\n"; !strings.HasPrefix(r.stderr, want) {
			t.Errorf("%q: stderr:\n%s\nwant it to open:\n%s", c.content, r.stderr, want)
		}
		if !strings.Contains(r.stderr, "nothing was sent to the server") {
			t.Errorf("%q: stderr does not say nothing was sent:\n%s", c.content, r.stderr)
		}
		if got := filesIn(t); !slices.Equal(got, []string{"option.json"}) {
			t.Errorf("%q: the directory holds %q", c.content, got)
		}
	}
	if n := len(srv.requests()); n != 0 {
		t.Errorf("%d requests were sent", n)
	}

	inTempDir(t, map[string]string{"option.json": "{"})
	o := parseObject(t, "render --json", srv.chartshot("render", "option.json", "--json"))
	if o.Exit != exitcode.MalformedInput.Int() || o.Error == nil || o.Error.Code != report.CodeInvalidJSON {
		t.Errorf("%+v", o)
	}
}

func TestAByteOrderMarkIsNotSent(t *testing.T) {
	inTempDir(t, map[string]string{"option.json": "\xef\xbb\xbf" + bars})
	srv := serveRecorded(t, "render_clean")
	if r := srv.chartshot("render", "option.json"); r.code != 0 {
		t.Fatalf("%+v", r)
	}
	if got := srv.requests(); len(got) != 1 || !strings.HasPrefix(got[0].body, `{"option":{"xAxis"`) {
		t.Errorf("sent %+v", got)
	}
}

func TestAnOptionThatCannotBeReadIsExit2(t *testing.T) {
	inTempDir(t, map[string]string{"charts/a.json": bars})
	srv := serveRecorded(t, "render_clean")
	for argv, want := range map[string]string{
		"render missing.json": "chartshot render: The option could not be read: missing.json could not be read: no such file or directory (unreadable_input)\n",
		"render charts":       "chartshot render: The option could not be read: charts could not be read: is a directory (unreadable_input)\n",
	} {
		r := srv.chartshot(strings.Fields(argv)...)
		if r != (result{exitcode.File.Int(), "", want}) {
			t.Errorf("%s: %+v\nwant stderr %q", argv, r, want)
		}
	}
	if n := len(srv.requests()); n != 0 {
		t.Errorf("%d requests were sent", n)
	}
}

func TestAnOutputThatCannotBeWrittenCostsNoChart(t *testing.T) {
	inTempDir(t, map[string]string{"option.json": bars})
	srv := serveRecorded(t, "render_clean", "render_clean")
	// Under a file, no directory can be made.
	r := srv.chartshot("render", "option.json", "-o", "option.json/chart.png")
	if r.code != exitcode.File.Int() || r.stdout != "" ||
		!strings.HasPrefix(r.stderr, "chartshot render: The image could not be written: option.json/chart.png could not be written: ") {
		t.Errorf("%+v", r)
	}
	if n := len(srv.requests()); n != 0 {
		t.Errorf("%d requests were sent for an image that could not be written", n)
	}
	// One that is not there yet is made, as -d makes its directory (t237).
	if r := srv.chartshot("render", "option.json", "-o", "charts/today/chart.png"); r.code != 0 || r.stdout != "charts/today/chart.png\n" {
		t.Errorf("a new directory: %+v", r)
	}
	if _, err := os.Stat(filepath.Join("charts", "today", "chart.png")); err != nil {
		t.Error(err)
	}
}

func TestEachRefusalExitsAsTheTableSaysAndLeavesTheFileAlone(t *testing.T) {
	cases := []struct {
		recording string
		exit      exitcode.Code
		code      string
	}{
		{"bad_parameter", exitcode.Refused, "bad_parameter"},
		{"invalid_json", exitcode.MalformedInput, "invalid_json"},
		{"option_too_large", exitcode.Refused, "option_too_large"},
		{"option_too_complex", exitcode.Refused, "option_too_complex"},
		{"canvas_too_large", exitcode.Refused, "canvas_too_large"},
		{"too_many_nodes", exitcode.Refused, "too_many_nodes"},
		{"render_too_large.byhand", exitcode.Refused, "render_too_large"},
		{"render_timeout.byhand", exitcode.Refused, "render_timeout"},
		{"rate_limited", exitcode.Limit, "rate_limited"},
		{"quota_exhausted.byhand", exitcode.Limit, "quota_exhausted"},
		{"overloaded.byhand", exitcode.Unavailable, "overloaded"},
		{"render_failed.byhand", exitcode.Unavailable, "render_failed"},
		{"not_found", exitcode.Refused, "http_404"},
		{"html_403.byhand", exitcode.Unavailable, report.CodeBadAnswer},
		{"html_502.byhand", exitcode.Unavailable, report.CodeBadAnswer},
	}
	for _, c := range cases {
		inTempDir(t, map[string]string{"option.json": bars, "chart.png": "the old chart"})
		srv := serveRecorded(t, c.recording)
		// --no-retry, so a short wait the server asks for is not sat through.
		r := srv.chartshot("render", "option.json", "-o", "chart.png", "--no-retry")
		if r.code != c.exit.Int() || r.stdout != "" || !strings.Contains(r.stderr, "("+c.code+")\n") {
			t.Errorf("%s: %+v; want exit %d and (%s)", c.recording, r, c.exit, c.code)
		}
		if readString(t, "chart.png") != "the old chart" {
			t.Errorf("%s: chart.png was changed", c.recording)
		}
		if got := filesIn(t); !slices.Equal(got, []string{"chart.png", "option.json"}) {
			t.Errorf("%s: the directory holds %q", c.recording, got)
		}
		o := parseObject(t, c.recording+" --json", srv.chartshot("render", "option.json", "-o", "chart.png", "--no-retry", "--json"))
		if o.Exit != c.exit.Int() || o.Error == nil || o.Error.Code != c.code || len(o.Outputs) != 0 {
			t.Errorf("%s --json: %+v", c.recording, o)
		}
	}
}

func TestAnInterruptLeavesTheFileAlone(t *testing.T) {
	inTempDir(t, map[string]string{"option.json": bars, "chart.png": "the old chart"})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	r := serveRecorded(t, "render_clean").chartshotAt(ctx, "", "render", "option.json", "-o", "chart.png")
	if r.code != exitcode.Unavailable.Int() || !strings.Contains(r.stderr, "interrupted") {
		t.Errorf("%+v", r)
	}
	if readString(t, "chart.png") != "the old chart" {
		t.Error("chart.png was changed")
	}
	if got := filesIn(t); !slices.Equal(got, []string{"chart.png", "option.json"}) {
		t.Errorf("the directory holds %q", got)
	}
}

// An interrupt is said as one: not "The server could not be reached",
// and with no word of CHARTSHOT_URL, whether it came while a request was
// out or before one was sent (t94).
func TestAnInterruptIsNotTheNetwork(t *testing.T) {
	for _, err := range []error{
		context.Canceled,
		&api.TransportError{Detail: "interrupted before example.com answered", Err: context.Canceled},
	} {
		rep := failure(err, "http://example.com")
		if rep.Exit != exitcode.Unavailable || rep.Error.Code != report.CodeInterrupted || rep.Error.Title != "Interrupted" || rep.Error.Hint != "" {
			t.Errorf("%v: %+v", err, *rep.Error)
		}
	}
}

// A render of several interrupted says so of each input, where each read
// "the run stopped at a.json: The server could not be reached" (t94).
func TestAnInterruptedRunOfSeveralSaysSo(t *testing.T) {
	inTempDir(t, map[string]string{"a.json": bars, "b.json": bars, "c.json": bars})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	r := serveRecorded(t, "render_clean").chartshotAt(ctx, "", "render", "a.json", "b.json", "c.json", "-d", "out")
	if r.code != exitcode.Unavailable.Int() || !strings.Contains(r.stderr, ": Interrupted: ") || strings.Contains(r.stderr, "could not be reached") {
		t.Errorf("%+v", r)
	}
}

// Stdin that never ends is no reason to sit through an interrupt: the
// read stops, and the command says why (t94).
func TestAnInterruptStopsAReadOfStdin(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	for _, command := range []string{"validate", "thin", "csv"} {
		stdin, open := io.Pipe()
		var out, errb bytes.Buffer
		code := Main(ctx, []string{command, "-"}, Env{Stdin: stdin, Stdout: &out, Stderr: &errb, Getenv: func(string) string { return "" }})
		_ = open.Close()
		if code != exitcode.Unavailable.Int() || out.Len() != 0 ||
			errb.String() != "chartshot "+command+": Interrupted: stopped while stdin was read (interrupted)\n" {
			t.Errorf("%s: exit %d, stdout %q, stderr %q", command, code, out.String(), errb.String())
		}
	}
}

// Interrupted, examples writes nothing: the built-in list or option
// stood in for the server's, and Ctrl-C during `examples bar >
// option.json` wrote the built-in option and exited 0 (t94).
func TestAnInterruptedExamplesWritesNothing(t *testing.T) {
	aCacheOfItsOwn(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	srv := serveExamples(t, nil)
	for _, argv := range [][]string{{"examples"}, {"examples", "bar"}} {
		r := srv.chartshotAt(ctx, "", argv...)
		if r.code != exitcode.Unavailable.Int() || r.stdout != "" || !strings.Contains(r.stderr, "Interrupted") || strings.Contains(r.stderr, "built into") {
			t.Errorf("%q: %+v", argv, r)
		}
	}
}

func TestAnAnswerInAnotherFormatIsNotWritten(t *testing.T) {
	inTempDir(t, map[string]string{"option.json": bars})
	r := serveRecorded(t, "render_svg").chartshot("render", "option.json", "-o", "chart.png")
	if r.code != exitcode.Unavailable.Int() || !strings.Contains(r.stderr, "asked for PNG, and the server's answer is SVG (bad_answer)") {
		t.Errorf("%+v", r)
	}
	if got := filesIn(t); !slices.Equal(got, []string{"option.json"}) {
		t.Errorf("the directory holds %q", got)
	}
}

func TestRenderHelpSaysHowToAskForIt(t *testing.T) {
	r := chartshot("help", "render", "all")
	for _, part := range []string{
		"usage: chartshot render FILE...\n",
		"-d DIR", "--jobs N", "--fail-fast", "--changed",
		"-h is the height here, so this help is --help, or `chartshot help render`.",
		"-h, --height PIXELS", "-o FILE", "--svg", "--strict", "--dpr, --pixel-ratio RATIO", "--theme NAME", "--bg COLOUR", "--timeout TIME", "--no-retry",
	} {
		if !strings.Contains(r.stdout, part) {
			t.Errorf("help render lacks %q:\n%s", part, r.stdout)
		}
	}
	if got, want := chartshot("render", "--help"), chartshot("help", "render"); got != want {
		t.Errorf("render --help differs from help render")
	}
}

// What was looked for in the help and the guide and not found, or
// found said otherwise (t177).
func TestHelpSaysWhatWasLookedFor(t *testing.T) {
	csv, render := chartshot("help", "csv", "all").stdout, chartshot("help", "render", "all").stdout
	readme, _ := skill.Topic("render")
	diagram, _ := skill.Topic("diagram")
	for _, c := range []struct{ where, text, part string }{
		// --dpr is carried as -w and -h are, and its own line says so.
		{"help csv", csv, "Settings the file carries (--locale, -w, -h, --dpr):"},
		// A sankey's names are highlighted, which went nearly unseen.
		{"help csv", csv, "on a sankey, those names and their flows"},
		{"help csv", csv, "--highlight checkout draws that name and the flows\ninto and out of it"},
		// The last line of a diagram as text is the mark.
		{"help render", render, "its last line is the mark, charts.littleguy.dev"},
		{"skill diagram", diagram, "Its last line is the mark, `charts.littleguy.dev`"},
		// A README's pair as files is one render, not a second by hand.
		{"skill render", readme, "`render chart.json -d img --dark --dark-bg \"#0d1117\" --html` draws\n  both and prints their `<picture>`"},
	} {
		if !strings.Contains(c.text, c.part) {
			t.Errorf("%s lacks %q", c.where, c.part)
		}
	}
	if strings.Contains(readme, "draw it again `--theme dark") {
		t.Error("skill render still has the pair drawn twice by hand")
	}
}

// help csv's index of tasks names every option its headings do, each
// in a row of its part, and only options csv has (t197): it is how a
// run finds tiles or a survey before the forty options in name order.
// Every part has a row, and every row a part (t299).
func TestHelpCSVsTasksAreItsHeadings(t *testing.T) {
	d := describe(&csvCommand)
	flags := map[string]bool{}
	for _, o := range d.Options {
		for _, name := range append([]string{o.Name}, o.Aliases...) {
			flags[name] = true
		}
	}
	// An option, or --type and its type: --type sparkline or number is
	// two.
	option := regexp.MustCompile(`(?:^|[ (,])(--?[a-z][a-z-]*)`)
	types := regexp.MustCompile(`--type ([a-z-]+)(?: or ([a-z-]+))?`)
	named := func(text string) []string {
		var out []string
		for _, m := range option.FindAllStringSubmatch(text, -1) {
			out = append(out, m[1])
		}
		for _, m := range types.FindAllStringSubmatch(text, -1) {
			out = append(out, nonEmpty([]string{"--type " + m[1], "--type " + m[2]})...)
		}
		return slices.DeleteFunc(out, func(s string) bool { return s == "--type " || s == "--type" })
	}
	// What the rows of a part name, an option a line.
	rowsOf := map[string]string{}
	for _, task := range csvCommand.Tasks {
		if !slices.Contains(csvCommand.Parts, task.Part) {
			t.Errorf("a task names %s, which is no part of help csv", task.Part)
		}
		rowsOf[task.Part] += task.Options + "\n"
		for _, name := range named(task.Options) {
			if kind, ok := strings.CutPrefix(name, "--type "); ok && !slices.Contains(csvTypes, kind) {
				t.Errorf("csv has no type %s, which its tasks name", kind)
			} else if !ok && !flags[name] {
				t.Errorf("csv has no option %s, which its tasks name", name)
			}
		}
	}
	parts := partsOf(&csvCommand)
	if len(parts) < 15 {
		t.Fatalf("%d parts in help csv", len(parts))
	}
	for _, p := range parts {
		rows, ok := rowsOf[p.name]
		if !ok {
			t.Errorf("help csv's tasks have no row for the part %s", p.name)
		}
		for _, name := range named(p.heading) {
			if !regexp.MustCompile(`(^|[ \n])` + regexp.QuoteMeta(name) + `(,|\n)`).MatchString(rows) {
				t.Errorf("help csv's rows for %s lack %s, from the heading %q", p.name, name, p.heading)
			}
		}
	}
	if help := chartshot("help", "csv").stdout; !strings.Contains(help, "no network.\n\nParts of this help, by task:\n  file ") {
		t.Errorf("help csv's tasks do not follow its lead:\n%s", help)
	}
}
