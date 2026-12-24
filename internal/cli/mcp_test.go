package cli

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/kmoneil/chartshot-cli/internal/api"
	"github.com/kmoneil/chartshot-cli/internal/api/apitest"
	"github.com/kmoneil/chartshot-cli/internal/examples"
	"github.com/kmoneil/chartshot-cli/internal/mcp"
)

// mcpClient drives `chartshot mcp` over a pipe, as a client does: a
// request written, its reply read, then the next.
type mcpClient struct {
	t    *testing.T
	in   *io.PipeWriter
	out  *bufio.Reader
	done chan int
	next int

	mu     sync.Mutex
	stderr bytes.Buffer
}

// lockedWriter is stderr, written by the server and read by the test.
type lockedWriter struct{ c *mcpClient }

func (w lockedWriter) Write(p []byte) (int, error) {
	w.c.mu.Lock()
	defer w.c.mu.Unlock()
	return w.c.stderr.Write(p)
}

// startMCP runs `chartshot mcp` against the server at base.
func startMCP(t *testing.T, base string) *mcpClient {
	t.Helper()
	return startMCPAt(t, base, nil)
}

// startMCPAt runs `chartshot mcp` with args against the server at base,
// on clock where it is not nil.
func startMCPAt(t *testing.T, base string, clock *fakeClock, args ...string) *mcpClient {
	t.Helper()
	inR, inW := io.Pipe()
	outR, outW := io.Pipe()
	c := &mcpClient{t: t, in: inW, out: bufio.NewReader(outR), done: make(chan int, 1)}
	var now func() time.Time
	var sleep func(context.Context, time.Duration) error
	if clock != nil {
		now, sleep = clock.Now, clock.Sleep
	}
	go func() {
		code := Main(context.Background(), append([]string{"mcp"}, args...), Env{
			Now:    now,
			Sleep:  sleep,
			Stdin:  inR,
			Stdout: outW,
			Stderr: lockedWriter{c},
			Getenv: func(k string) string {
				if k == api.EnvBaseURL {
					return base
				}
				return ""
			},
		})
		_ = outW.Close()
		c.done <- code
	}()
	t.Cleanup(func() { _ = inW.Close() })
	return c
}

// ask sends a request and returns its reply.
func (c *mcpClient) ask(method, params string) map[string]any {
	c.t.Helper()
	c.next++
	if params == "" {
		params = "{}"
	}
	if _, err := fmt.Fprintf(c.in, `{"jsonrpc":"2.0","id":%d,"method":%q,"params":%s}`+"\n", c.next, method, params); err != nil {
		c.t.Fatal(err)
	}
	line, err := c.out.ReadBytes('\n')
	if err != nil {
		c.t.Fatalf("%s: no reply: %v", method, err)
	}
	var reply map[string]any
	if err := json.Unmarshal(line, &reply); err != nil || reply["jsonrpc"] != "2.0" || reply["id"] != float64(c.next) {
		c.t.Fatalf("%s: the reply is not its own: %s", method, line)
	}
	return reply
}

// tell sends a notification, which has no reply.
func (c *mcpClient) tell(method string) {
	c.t.Helper()
	if _, err := fmt.Fprintf(c.in, `{"jsonrpc":"2.0","method":%q}`+"\n", method); err != nil {
		c.t.Fatal(err)
	}
}

// call calls a tool, and returns its content and whether it is an error.
func (c *mcpClient) call(tool, args string) ([]map[string]any, bool) {
	c.t.Helper()
	r := c.ask("tools/call", `{"name":"`+tool+`","arguments":`+args+`}`)
	res, _ := r["result"].(map[string]any)
	if res == nil {
		c.t.Fatalf("%s: %v", tool, r)
	}
	var content []map[string]any
	for _, b := range res["content"].([]any) {
		content = append(content, b.(map[string]any))
	}
	return content, res["isError"] == true
}

// end closes stdin, as a client leaving does, and returns the exit and
// what was left on stdout and stderr.
func (c *mcpClient) end() (int, string, string) {
	c.t.Helper()
	_ = c.in.Close()
	rest, _ := io.ReadAll(c.out)
	code := <-c.done
	c.mu.Lock()
	defer c.mu.Unlock()
	return code, string(rest), c.stderr.String()
}

// The done line: a client lists the three tools, draws a chart and reads
// its warnings, over a pipe.
func TestAnMCPClientListsDrawsAndReadsTheWarnings(t *testing.T) {
	srv := serveRecorded(t, "render_warnings")
	c := startMCP(t, srv.url)

	init := c.ask("initialize", `{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"test","version":"0"}}`)
	if at(init, "result", "serverInfo", "name") != "chartshot" || !strings.HasPrefix(at(init, "result", "instructions").(string), "chartshot draws charts with its own charting engine") {
		t.Errorf("initialize: %v", init)
	}
	c.tell("notifications/initialized")

	var names []string
	for _, tool := range at(c.ask("tools/list", ""), "result", "tools").([]any) {
		names = append(names, at(tool, "name").(string))
		if at(tool, "inputSchema", "type") != "object" || at(tool, "description") == "" {
			t.Errorf("%v", tool)
		}
	}
	if !slices.Equal(names, []string{"render_chart", "validate_chart", "chart_reference", "render_diagram", "validate_diagram"}) {
		t.Errorf("tools %q", names)
	}

	content, isError := c.call("render_chart", `{"option":`+bars+`,"width":320,"height":200,"pixelRatio":2,"timeZone":"Europe/Berlin","checkColors":true}`)
	if isError || len(content) != 2 || content[0]["type"] != "image" || content[0]["mimeType"] != "image/png" {
		t.Fatalf("%v", content)
	}
	png, err := base64.StdEncoding.DecodeString(content[0]["data"].(string))
	if err != nil || !bytes.HasPrefix(png, []byte("\x89PNG\r\n\x1a\n")) {
		t.Errorf("not a PNG: %v", err)
	}
	want := "drawn at 160 by 100, pixel ratio 1, with 2 warnings: " + warningsHint +
		"warning series[0].itemStyle.color: '#zz' is not a recognised colour (W1003)\n" +
		"warning bogus: unknown key ignored (W1001)\n"
	if content[1]["text"] != want {
		t.Errorf("text:\n%s\nwant:\n%s", content[1]["text"], want)
	}
	sent := srv.requests()
	if len(sent) != 1 || sent[0].path != "/v1/chart" ||
		sent[0].body != `{"option":`+bars+`,"width":320,"height":200,"pixelRatio":2,"format":"png","timeZone":"Europe/Berlin","checkColors":true}` {
		t.Errorf("sent %+v", sent)
	}
	if code, rest, stderr := c.end(); code != 0 || rest != "" || stderr != "" {
		t.Errorf("exit %d, stdout %q, stderr %q", code, rest, stderr)
	}
}

// render_chart's format apng is the chart's entry played, in an image
// block that is a PNG: a host that plays none shows its still, the
// finished chart, and the line under it says so, as the server's /mcp
// does (t387). validate_chart checks it as one.
func TestRenderChartPlaysTheEntryAsAnAnimatedPNG(t *testing.T) {
	srv := serveRecorded(t, "render_apng", "validate_gif")
	c := startMCP(t, srv.url)
	content, isError := c.call("render_chart", `{"option":`+bars+`,"format":"apng"}`)
	if isError || len(content) != 2 || content[0]["type"] != "image" || content[0]["mimeType"] != "image/png" {
		t.Fatalf("%v %v", isError, content)
	}
	if apng, err := base64.StdEncoding.DecodeString(content[0]["data"].(string)); err != nil || !bytes.Equal(apng, recordedImage(t, "render_apng")) || !bytes.Contains(apng, []byte("acTL")) {
		t.Errorf("not the animated PNG: %v", err)
	}
	if want := "drawn at 160 by 100, pixel ratio 1, as an animated PNG of the chart's entry, which shows the finished chart where it does not play, with nothing to warn about\n"; content[1]["text"] != want {
		t.Errorf("text:\n%s\nwant:\n%s", content[1]["text"], want)
	}
	if _, isError = c.call("validate_chart", `{"option":`+bars+`,"format":"apng"}`); isError {
		t.Errorf("validate_chart refused apng")
	}
	sent := srv.requests()
	if len(sent) != 2 || !strings.HasSuffix(sent[0].body, `,"format":"apng"}`) || sent[1].path != "/v1/validate" || !strings.HasSuffix(sent[1].body, `,"format":"apng"}`) {
		t.Errorf("sent %+v", sent)
	}
}

// Given strict, a draw tool returns no chart or diagram the server found
// a warning in: an error result that lists them, as render's --strict
// writes nothing, and a line in the log as each failed call has (t326).
// Without it, or with nothing to warn of, it draws as before. The check
// tools draw nothing, and take no strict.
func TestAStrictDrawToolReturnsNoDrawingWithAWarning(t *testing.T) {
	srv := serveRecorded(t, "render_warnings", "render_warnings", "render_clean")
	c := startMCP(t, srv.url)
	lines := "warning series[0].itemStyle.color: '#zz' is not a recognised colour (W1003)\nwarning bogus: unknown key ignored (W1001)\n"
	content, isError := c.call("render_chart", `{"option":`+bars+`,"strict":true}`)
	if want := "not drawn: strict, and the server found 2 warnings; fix each where it points, or call render_chart again without strict\n" + lines; !isError || len(content) != 1 || content[0]["text"] != want {
		t.Errorf("strict, warned: %v %v\nwant %q", isError, content, want)
	}
	for _, args := range []string{`{"option":` + bars + `,"strict":false}`, `{"option":` + bars + `,"strict":true}`} {
		if content, isError := c.call("render_chart", args); isError || len(content) != 2 || content[0]["type"] != "image" {
			t.Errorf("%s: %v %v", args, isError, content)
		}
	}
	// strict is not sent: it is the tool's, not the server's.
	for _, r := range srv.requests() {
		if strings.Contains(r.body, "strict") {
			t.Errorf("sent %s", r.body)
		}
	}
	for args, want := range map[string]string{
		`{"option":` + bars + `,"strict":"yes"}`: "strict is a bool, and was given a string",
		`{"option":` + bars + `,"strict":1}`:     "strict is a bool, and was given a number",
	} {
		if content, isError := c.call("render_chart", args); !isError || content[0]["text"] != want {
			t.Errorf("%s: %v %v", args, isError, content)
		}
	}
	content, isError = c.call("validate_chart", `{"option":`+bars+`,"strict":true}`)
	if !isError || !strings.Contains(content[0]["text"].(string), `unknown field "strict"`) {
		t.Errorf("validate_chart, strict: %v %v", isError, content)
	}
	if _, _, stderr := c.end(); !strings.HasPrefix(stderr, "chartshot mcp: render_chart failed: not drawn: strict, and the server found 2 warnings;") {
		t.Errorf("stderr %q", stderr)
	}

	// A diagram drawn as text too narrow for it, as the live server warns
	// of one (validate_diagram_narrow), and the same answer without.
	clean := apitest.Load(t, "diagram_txt")
	warned := clean
	warned.Body = bytes.Replace(clean.Body, []byte(`"warnings":[]`), []byte(`"warnings":[{"severity":"warning","message":"the text is 52 columns wide, not the 40 asked for","code":"W0123"}]`), 1)
	c = startMCP(t, serveAnswers(t, warned, warned, clean).url)
	content, isError = c.call("render_diagram", `{"source":"sequenceDiagram","format":"txt","columns":40,"strict":true}`)
	if text, _ := content[0]["text"].(string); !isError || len(content) != 1 ||
		!strings.HasPrefix(text, "not drawn: strict, and the server found 1 warning; fix each where it points, or call render_diagram again without strict\n") ||
		!strings.Contains(text, "the text is 52 columns wide, not the 40 asked for") {
		t.Errorf("strict, warned: %v %v", isError, content)
	}
	for _, strict := range []string{"false", "true"} {
		if content, isError := c.call("render_diagram", `{"source":"sequenceDiagram","format":"txt","strict":`+strict+`}`); isError || len(content) != 2 {
			t.Errorf("strict %s: %v %v", strict, isError, content)
		}
	}
	content, isError = c.call("validate_diagram", `{"source":"sequenceDiagram","strict":true}`)
	if !isError || !strings.Contains(content[0]["text"].(string), `unknown field "strict"`) {
		t.Errorf("validate_diagram, strict: %v %v", isError, content)
	}
}

func TestValidateChartAnswersOkOrNotAndWhere(t *testing.T) {
	srv := serveRecorded(t, "validate_clean", "validate_warnings", "validate_error")
	c := startMCP(t, srv.url)
	for _, want := range []string{
		"ok\n",
		"ok, 2 warnings\n" + warningsHint + "warning series[0].itemStyle.color: '#zz' is not a recognised colour (W1003)\nwarning bogus: unknown key ignored (W1001)\n",
		"not ok, 2 errors, 1 warning\n" + errorsHint + "error series[0].xAxisIndex: bar series needs xAxis[0], but there are 0 x axes (E1113)\n" +
			"error series[0].yAxisIndex: bar series needs yAxis[0], but there are 0 y axes (E1113)\n" +
			"warning option: draws nothing: its only series has an error (W1206)\n",
	} {
		content, isError := c.call("validate_chart", `{"option":`+bars+`}`)
		if isError || len(content) != 1 || content[0]["text"] != want {
			t.Errorf("%v, want %q", content, want)
		}
	}
	if sent := srv.requests(); len(sent) != 3 || sent[0].path != "/v1/validate" || sent[0].body != `{"option":`+bars+`}` {
		t.Errorf("sent %+v", sent)
	}
}

// A chart the server draws with an error in it, or blank, is no chart to
// show: render_chart answers it as an error, its findings the text and
// no image, so the host hands it back to the model and shows no white
// picture (t218).
func TestRenderChartRefusesAChartWithAnErrorOrNothingDrawn(t *testing.T) {
	srv := serveRecorded(t, "render_error", "render_nothing", "render_warnings")
	c := startMCP(t, srv.url)
	for _, want := range []string{
		"not drawn: the server found 2 errors and 1 warning in the option; fix each where it points, then call render_chart again\n" +
			"error series[0].xAxisIndex: bar series needs xAxis[0], but there are 0 x axes (E1113)\n" +
			"error series[0].yAxisIndex: bar series needs yAxis[0], but there are 0 y axes (E1113)\n" +
			"warning option: draws nothing: its only series has an error (W1206)\n",
		"not drawn: the server found 1 warning in the option; fix each where it points, then call render_chart again\n" +
			"warning option: draws nothing: no series, graphic or title; series is a list of what to draw (W1206)\n",
	} {
		content, isError := c.call("render_chart", `{"option":`+bars+`}`)
		if !isError || len(content) != 1 || content[0]["type"] != "text" || content[0]["text"] != want {
			t.Errorf("isError %v, %v\nwant %q", isError, content, want)
		}
	}
	// Warnings alone are still a chart, and a success.
	if content, isError := c.call("render_chart", `{"option":`+bars+`}`); isError || len(content) != 2 || content[0]["type"] != "image" {
		t.Errorf("warnings: isError %v, %v", isError, content)
	}
}

// A chart whose every series draws nothing is a bare axis, and the server
// says so of each series (W1128, W1112), not of the chart (W1206):
// render_chart answered it as a success with the blank picture (t356).
// One series of two that draws nothing is still a chart.
func TestRenderChartRefusesAChartWhoseEverySeriesDrawsNothing(t *testing.T) {
	blank := func(warned ...string) apitest.Recording {
		rec := apitest.Load(t, "render_warnings")
		var body map[string]any
		if err := json.Unmarshal(rec.Body, &body); err != nil {
			t.Fatal(err)
		}
		ws := []any{}
		for i, path := range warned {
			ws = append(ws, map[string]any{"severity": "warning", "path": path, "code": []string{"W1128", "W1112"}[i%2],
				"message": "draws nothing: none of its rows has a number where its axes read one"})
		}
		body["warnings"] = ws
		rec.Body, _ = json.Marshal(body)
		return rec
	}
	const two = `{"xAxis":{"type":"category"},"yAxis":{},"series":[{"type":"bar","data":["a lot","more"]},{"type":"line","data":[null]}]}`
	srv := serveAnswers(t, blank("series[0]", "series[1].encode"), blank("series[0]"))
	c := startMCP(t, srv.url)
	content, isError := c.call("render_chart", `{"option":`+two+`}`)
	if text, _ := content[0]["text"].(string); !isError || len(content) != 1 ||
		!strings.HasPrefix(text, "not drawn: the server found 2 warnings in the option; fix each where it points, then call render_chart again\nwarning series[0]: draws nothing") {
		t.Errorf("every series blank: isError %v, %v", isError, content)
	}
	if content, isError := c.call("render_chart", `{"option":`+two+`}`); isError || len(content) != 2 || content[0]["type"] != "image" {
		t.Errorf("one series of two blank: isError %v, %v", isError, content)
	}
}

// A refusal is a tool error: the server's detail, the wait, and what to
// change, in the tool's words (t238), with no command line's prefix, -w
// or link.
func TestARefusalIsAToolErrorWithTheWait(t *testing.T) {
	srv := serveRecorded(t, "canvas_too_large", "option_too_large", "payload_too_large", "diagram_too_large", "quota_exhausted.byhand")
	c := startMCP(t, srv.url)
	content, isError := c.call("render_chart", `{"option":`+bars+`,"width":4000,"height":4000}`)
	text, _ := content[0]["text"].(string)
	if !isError || text != "The image would be too large: the image would be 4000 by 4000 pixels; this plan draws up to 4 million (canvas_too_large)\ndraw it smaller: a lower width and height, or pixelRatio\n" {
		t.Errorf("%v %q", isError, text)
	}
	const fewer = "send fewer points: sum or average the data into fewer, or keep fewer of each long line's points, its highs and lows among them\n"
	for _, want := range []string{"(option_too_large)\n" + fewer, "The request is too large: the server reads no request this large, before any plan's limit (http_413)\n" + fewer} {
		content, _ = c.call("render_chart", `{"option":`+bars+`}`)
		if text, _ := content[0]["text"].(string); !strings.HasSuffix(text, want) || strings.Contains(text, "thin") {
			t.Errorf("%q, want it ending %q", text, want)
		}
	}
	content, _ = c.call("render_diagram", `{"source":"pie"}`)
	if text, _ := content[0]["text"].(string); !strings.HasPrefix(text, "The diagram is too large: the body passes 54096 bytes") || !strings.HasSuffix(text, "(option_too_large)\n"+diagramTooLarge+"\n") {
		t.Errorf("a diagram: %q", text)
	}
	content, isError = c.call("validate_chart", `{"option":`+bars+`}`)
	text, _ = content[0]["text"].(string)
	if !isError || !strings.Contains(text, "(quota_exhausted)\ntry again in 3600 s\n") {
		t.Errorf("%v %q", isError, text)
	}
}

func TestArgumentsNotTheSchemasAreRefusedAndSendNothing(t *testing.T) {
	srv := serveRecorded(t, "validate_clean")
	c := startMCP(t, srv.url)
	for args, want := range map[string]string{
		`{}`:                                         "option is the chart as a JSON object",
		`{"option":[1,2]}`:                           "option is the chart as a JSON object",
		`{"option":"{not json"}`:                     "option is the chart as a JSON object",
		`{"option":` + bars + `,"width":1.5}`:        "width is a whole number, and was given a number",
		`{"option":` + bars + `,"width":1e300}`:      "width is a whole number, and was given a number 1e300",
		`{"option":` + bars + `,"theme":2}`:          "theme is a string, and was given a number",
		`{"option":` + bars + `,"colour":"#123456"}`: `the arguments are not the inputSchema's: unknown field "colour"`,
	} {
		content, isError := c.call("validate_chart", args)
		if text, _ := content[0]["text"].(string); !isError || !strings.HasPrefix(text, want) {
			t.Errorf("%s: %v %q, want %q", args, isError, text, want)
		}
	}
	if n := len(srv.requests()); n != 0 {
		t.Errorf("%d requests sent", n)
	}
	// A whole number may be written with a point (t581).
	if _, isError := c.call("validate_chart", `{"option":`+bars+`,"width":960.0,"height":5e2}`); isError || srv.requests()[0].body != `{"option":`+bars+`,"width":960,"height":500}` {
		t.Errorf("960.0 by 5e2: %v, %+v", isError, srv.requests())
	}
	// An option sent as a string of JSON is the JSON it holds.
	quoted, _ := json.Marshal(bars)
	if _, isError := c.call("validate_chart", `{"option":`+string(quoted)+`}`); isError || srv.requests()[1].body != `{"option":`+bars+`}` {
		t.Errorf("a string option: %v, %+v", isError, srv.requests())
	}
}

// A call the client cancels is logged as interrupted: the log had the
// server out of reach (t581).
func TestACancelledMCPCallIsLoggedAsInterrupted(t *testing.T) {
	asked := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		// Read, so that the server notices the client leave.
		_, _ = io.Copy(io.Discard, r.Body)
		close(asked)
		<-r.Context().Done()
	}))
	defer srv.Close()
	c := startMCP(t, srv.URL)
	for _, line := range []string{
		`{"jsonrpc":"2.0","id":"r","method":"tools/call","params":{"name":"render_chart","arguments":{"option":` + bars + `}}}`,
		`{"jsonrpc":"2.0","method":"notifications/cancelled","params":{"requestId":"r"}}`,
	} {
		if _, err := io.WriteString(c.in, line+"\n"); err != nil {
			t.Fatal(err)
		}
		<-asked
	}
	if code, out, log := c.end(); code != 0 || out != "" || !strings.Contains(log, "render_chart failed: Interrupted: interrupted before ") {
		t.Errorf("exit %d, stdout %q, stderr %q", code, out, log)
	}
}

// chart_reference gives the server's examples, and with no server the
// built-in ones, in a first text to copy whole, with a second that says
// so.
func TestChartReferenceListsAndGivesAWorkingOption(t *testing.T) {
	aCacheOfItsOwn(t)
	bar, _ := examples.Find("bar")
	for _, base := range []string{serveExamples(t, nil).url, noServer} {
		c := startMCP(t, base)
		content, isError := c.call("chart_reference", `{}`)
		list, _ := content[0]["text"].(string)
		if isError || !strings.HasPrefix(list, "Each example is a working option;") || !strings.Contains(list, "\n  bar ") || !strings.Contains(list, "\n  line-stacked ") {
			t.Errorf("%s: %v\n%s", base, isError, list)
		}
		content, isError = c.call("chart_reference", `{"type":"bar"}`)
		text, _ := content[0]["text"].(string)
		if isError || !strings.HasPrefix(text, "bar: "+bar.About+" It is drawn at ") || !strings.HasSuffix(text, string(examples.Option(bar))) {
			t.Errorf("%s: %v\n%s", base, isError, text)
		}
		wantNote := base == noServer
		if note, _ := content[len(content)-1]["text"].(string); (len(content) == 2) != wantNote ||
			wantNote && !strings.HasPrefix(note, "The server's examples could not be had (") {
			t.Errorf("%s: %d texts, the last %q", base, len(content), note)
		}
		content, isError = c.call("chart_reference", `{"type":"barz"}`)
		if text, _ := content[0]["text"].(string); !isError || text != "no example, chart type or diagram type is called \"barz\"; did you mean `bar`?\nchart_reference with no type lists them" {
			t.Errorf("%s: %v %q", base, isError, text)
		}
		// A failed call is a line on stderr, a host's log, as well (t308).
		if code, _, stderr := c.end(); code != 0 || stderr != "chartshot mcp: chart_reference failed: no example, chart type or diagram type is called \"barz\"; did you mean `bar`?\n" {
			t.Errorf("%s: exit %d, stderr %q", base, code, stderr)
		}
	}
}

// chart_reference reads what it kept by the run's clock, as examples
// does, and not the machine's: two hours on by it, past the hour the
// server said, it asks the server again (t98).
func TestChartReferenceKeepsByTheRunsClock(t *testing.T) {
	aCacheOfItsOwn(t)
	srv := serveExamples(t, nil)
	at := time.Now()
	var ref mcp.Tool
	for _, tool := range chartTools(api.New(srv.url, "test"), func() time.Time { return at }) {
		if tool.Name == "chart_reference" {
			ref = tool
		}
	}
	asked := func() int {
		t.Helper()
		if r := ref.Call(context.Background(), json.RawMessage(`{"type":"bar"}`)); r.IsError {
			t.Fatalf("chart_reference: %+v", r.Content)
		}
		return len(srv.requests())
	}
	first := asked()
	if again := asked(); first == 0 || again != first {
		t.Errorf("within the hour: %d requests, then %d; want some, then none more", first, again)
	}
	at = at.Add(2 * time.Hour)
	if later := asked(); later == first {
		t.Errorf("two hours on by the run's clock: no request; it read the machine's")
	}
}

// A call is answered within 9 s when no flag says otherwise: a wait the
// server asks for that would pass it is the answer, with how long to
// wait, and --within 0 sits through it as before (t307). In a run's chat
// bot, 47 of 150 calls were answered after a host's 10 s.
func TestAnMCPCallIsAnsweredWithinItsTime(t *testing.T) {
	limited := apitest.Load(t, "rate_limited")
	limited.Header = limited.Header.Clone()
	limited.Header.Set("Retry-After", "8")
	drawn := apitest.Load(t, "render_clean")
	serve := func() (string, *int) {
		var mu sync.Mutex
		n := 0
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = io.ReadAll(r.Body)
			mu.Lock()
			n++
			first := n == 1
			mu.Unlock()
			if first {
				limited.Write(w)
				return
			}
			drawn.Write(w)
		}))
		t.Cleanup(srv.Close)
		return srv.URL, &n
	}
	for _, tc := range []struct {
		args     []string
		waited   bool
		requests int
	}{
		{nil, false, 1},
		{[]string{"--within", "12"}, true, 2},
		{[]string{"--within", "0"}, true, 2},
	} {
		base, n := serve()
		clock := &fakeClock{t: time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC)}
		c := startMCPAt(t, base, clock, tc.args...)
		c.ask("initialize", `{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"t","version":"1"}}`)
		c.tell("notifications/initialized")
		content, isError := c.call("render_chart", `{"option":`+bars+`}`)
		text, _ := content[0]["text"].(string)
		_, _, stderr := c.end()
		name := strings.Join(append([]string{"mcp"}, tc.args...), " ")
		switch {
		case *n != tc.requests:
			t.Errorf("%s: %d requests, want %d", name, *n, tc.requests)
		case tc.waited && (isError || !strings.Contains(stderr, "asked for a wait of 8s")):
			t.Errorf("%s: %v %q, stderr %q; want it drawn after the wait", name, isError, text, stderr)
		case !tc.waited && (!isError || !strings.HasSuffix(text, "(rate_limited)\ntry again in 8 s\n") || strings.Contains(stderr, "asked for a wait")):
			t.Errorf("%s: %v %q, stderr %q; want the refusal and its wait at once", name, isError, text, stderr)
		}
	}
	// --within takes a time, or 0, and nothing less.
	for _, bad := range []string{"-1", "soon"} {
		if r := chartshot("mcp", "--within", bad); r.code != exitUsage || !strings.Contains(r.stderr, "--within") {
			t.Errorf("mcp --within %s: %+v", bad, r)
		}
	}
}

// chart_reference whose time runs out on a server that does not answer
// gives the built-in example in time, and says so (t307).
func TestChartReferenceOutOfTimeGivesTheBuiltInOne(t *testing.T) {
	aCacheOfItsOwn(t)
	over := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-over:
		}
	}))
	t.Cleanup(srv.Close)
	t.Cleanup(func() { close(over) })
	c := api.New(srv.URL, "test")
	for _, tool := range withinEach(chartTools(c, time.Now), c, 200*time.Millisecond) {
		if tool.Name != "chart_reference" {
			continue
		}
		r := tool.Call(context.Background(), json.RawMessage(`{"type":"bar"}`))
		if r.IsError || len(r.Content) != 2 || !strings.Contains(r.Content[1].Text, "within 200ms") {
			t.Errorf("chart_reference: %+v", r)
		}
	}
}

// A 2026-07-28 client asks with no handshake.
func TestA2026ClientCallsWithNoHandshake(t *testing.T) {
	srv := serveRecorded(t, "validate_clean")
	c := startMCP(t, srv.url)
	r := c.ask("tools/call", `{"name":"validate_chart","arguments":{"option":`+bars+`},"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28","io.modelcontextprotocol/clientCapabilities":{}}}`)
	if at(r, "result", "resultType") != "complete" || at(r, "result", "isError") != false {
		t.Errorf("%v", r)
	}
}

// render_chart's and validate_chart's arguments are render's chart
// options, one for one, and the schema has each.
func TestTheToolsArgumentsAreRendersChartOptions(t *testing.T) {
	fs := flag.NewFlagSet("render", flag.ContinueOnError)
	chart := bindChart(fs)
	chart.bindCheckColors(fs)
	chart.bindText(fs)
	var schema struct {
		Properties map[string]any `json:"properties"`
		Required   []string       `json:"required"`
	}
	if err := json.Unmarshal(chartSchema, &schema); err != nil {
		t.Fatal(err)
	}
	// format is no one flag: --txt is its txt, and a tool has no SVG.
	args := map[string]bool{"option": true, "format": true}
	fs.VisitAll(func(f *flag.Flag) {
		if _, second := secondNames[f.Name]; second {
			return // the same option as its short name
		}
		arg, ok := chartArgFlags[f.Name]
		if !ok {
			t.Errorf("-%s is no tool argument", f.Name)
		}
		args[arg] = true
	})
	if len(args) != len(chartArgFlags)+2 {
		t.Errorf("chartArgFlags names a flag render does not have: %v", chartArgFlags)
	}
	for name := range schema.Properties {
		if !args[name] {
			t.Errorf("the schema has %s, which is no chart option", name)
		}
	}
	for name := range args {
		if schema.Properties[name] == nil {
			t.Errorf("the schema lacks %s", name)
		}
	}
	if !slices.Equal(schema.Required, []string{"option"}) {
		t.Errorf("required %v", schema.Required)
	}
}

func TestMCPCalledWronglyServesNothing(t *testing.T) {
	for _, argv := range [][]string{{"mcp", "--json"}, {"mcp", "now"}} {
		var out, errb bytes.Buffer
		code := Main(context.Background(), argv, Env{
			Stdin:  strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"ping"}` + "\n"),
			Stdout: &out, Stderr: &errb, Getenv: func(string) string { return "" },
		})
		if code != exitUsage || strings.Contains(out.String(), `"id":1`) {
			t.Errorf("%q: exit %d, stdout %q", argv, code, out.String())
		}
	}
	r := chartshot("help", "mcp")
	for _, part := range []string{"claude mcp add chartshot -- chartshot mcp\n", `{"mcpServers": {"chartshot": {"command": "chartshot", "args": ["mcp"]}}}`, "CHARTSHOT_KEY"} {
		if !strings.Contains(r.stdout, part) {
			t.Errorf("help mcp lacks %q:\n%s", part, r.stdout)
		}
	}
}

// at is the value at a path of keys in a decoded reply.
func at(m any, keys ...string) any {
	for _, k := range keys {
		o, _ := m.(map[string]any)
		m = o[k]
	}
	return m
}

// A chart's and a diagram's line say their size alike: as width and
// height give it, and the image's pixels where the ratio makes more. At
// pixelRatio 2 a chart said 600 by 400 and a diagram 1200 by 800 (t308).
func TestTheToolsSayASizeAlike(t *testing.T) {
	for _, c := range []struct {
		w, h  int
		ratio float64
		want  string
	}{
		{600, 400, 1, "drawn at 600 by 400, pixel ratio 1"},
		{600, 400, 0, "drawn at 600 by 400, pixel ratio 1"},
		{600, 400, 2, "drawn at 600 by 400, pixel ratio 2, an image of 1200 by 800 pixels"},
		{450, 277, 1.5, "drawn at 450 by 277, pixel ratio 1.5, an image of 675 by 416 pixels"},
	} {
		if got := drawnAt(c.w, c.h, c.ratio); got != c.want {
			t.Errorf("%d by %d at %g: %q", c.w, c.h, c.ratio, got)
		}
	}
}

// A call's time in all runs from when it came, its wait for a turn
// counted (t355): five calls at once were answered at 9 s, 9 s and 14.6 s
// where help mcp says within 9 s, and those at 9 s said the server
// "could not be reached" while it was up and drawing the others. A call
// that waited too long to be drawn in what is left is answered at once,
// unsent; one that has time gives up at what is left, and says the
// server did not answer in time.
func TestAnMCPCallsTimeCountsItsWaitForATurn(t *testing.T) {
	var mu sync.Mutex
	asked := 0
	requests := func() int {
		mu.Lock()
		defer mu.Unlock()
		return asked
	}
	over := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.ReadAll(r.Body)
		mu.Lock()
		asked++
		mu.Unlock()
		select {
		case <-r.Context().Done():
		case <-over:
		}
	}))
	t.Cleanup(srv.Close)
	t.Cleanup(func() { close(over) })
	c := api.New(srv.URL, "test")
	render := func(d time.Duration) mcp.Tool {
		for _, tool := range withinEach(chartTools(c, time.Now), c, d) {
			if tool.Name == "render_chart" {
				return tool
			}
		}
		t.Fatal("no render_chart")
		return mcp.Tool{}
	}
	args := json.RawMessage(`{"option":` + bars + `}`)

	ctx := mcp.WithArrival(context.Background(), time.Now().Add(-8*time.Second))
	start := time.Now()
	r := render(9*time.Second).Call(ctx, args)
	if took := time.Since(start); took > time.Second || !r.IsError || !strings.Contains(r.Content[0].Text, "waited 8.0 s for its turn") || requests() != 0 {
		t.Errorf("8 s of 9 waited: %s, %d requests, %+v", took, requests(), r)
	}

	ctx = mcp.WithArrival(context.Background(), time.Now().Add(-700*time.Millisecond))
	start = time.Now()
	r = render(time.Second).Call(ctx, args)
	text := r.Content[0].Text
	if took := time.Since(start); took > 700*time.Millisecond || !r.IsError || requests() != 1 {
		t.Errorf("700 ms of 1 s waited: answered after %s, %d requests, %+v", took, requests(), r)
	}
	if !strings.Contains(text, "did not answer in time") || !strings.Contains(text, "within 1s") || strings.Contains(text, "could not be reached") {
		t.Errorf("a server slow to answer: %q", text)
	}
}
