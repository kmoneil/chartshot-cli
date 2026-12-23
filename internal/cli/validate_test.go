package cli

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/kmoneil/chartshot-cli/internal/api/apitest"
	"github.com/kmoneil/chartshot-cli/internal/exitcode"
	"github.com/kmoneil/chartshot-cli/internal/report"
)

func TestValidateClean(t *testing.T) {
	inTempDir(t, map[string]string{"option.json": bars})
	srv := serveRecorded(t, "validate_clean")
	if r := srv.chartshot("validate", "option.json"); r != (result{0, "ok\n", ""}) {
		t.Errorf("%+v", r)
	}
	// No format is sent without --svg: the server checks as for a PNG, its
	// default.
	want := []sentRequest{{"/v1/validate", `{"option":` + bars + `}`, ""}}
	if got := srv.requests(); !slices.Equal(got, want) {
		t.Errorf("sent %+v\nwant %+v", got, want)
	}
	if got := filesIn(t); !slices.Equal(got, []string{"option.json"}) {
		t.Errorf("the directory holds %q", got)
	}
}

// The live API's answer of 2026-12-02, printed as the design doc shows a
// warning.
func TestValidatePrintsEachWarningWhereItIs(t *testing.T) {
	inTempDir(t, map[string]string{"option.json": bars})
	r := serveRecorded(t, "validate_warnings").chartshot("validate", "option.json")
	want := result{exitcode.Warnings.Int(), "ok, 2 warnings\n",
		"warning series[0].itemStyle.color: '#zz' is not a recognised colour (W1003)\n" +
			"warning bogus: unknown key ignored (W1001)\n" + warningsHint}
	if r != want {
		t.Errorf("got  %+v\nwant %+v", r, want)
	}

	o := parseObject(t, "validate --json", serveRecorded(t, "validate_warnings").chartshot("validate", "option.json", "--json"))
	if o.Command != "validate" || o.Exit != exitcode.Warnings.Int() || o.Error != nil || len(o.Warnings) != 2 || len(o.Outputs) != 0 {
		t.Errorf("%+v", o)
	}
	if string(o.Warnings[1]) != `{"severity":"warning","path":"bogus","message":"unknown key ignored","code":"W1001"}` {
		t.Errorf("warning 1 is %s", o.Warnings[1])
	}
}

func TestValidateErrorIsExit3EvenUnderStrict(t *testing.T) {
	inTempDir(t, map[string]string{"option.json": `{"series":[{"type":"bar","data":[1]}]}`})
	want := result{exitcode.MalformedInput.Int(), "not ok, 2 errors, 1 warning\n",
		"error series[0].xAxisIndex: bar series needs xAxis[0], but there are 0 x axes (E1113)\n" +
			"error series[0].yAxisIndex: bar series needs yAxis[0], but there are 0 y axes (E1113)\n" +
			"warning option: draws nothing: its only series has an error (W1206)\n" +
			"chartshot validate: The option has an error in it: the server found 2 errors and 1 warning (invalid_option)\n" +
			"fix the option where each error points\n"}
	for _, argv := range [][]string{{"validate", "option.json"}, {"validate", "option.json", "--strict"}} {
		if r := serveRecorded(t, "validate_error").chartshot(argv...); r != want {
			t.Errorf("%s:\ngot  %+v\nwant %+v", strings.Join(argv, " "), r, want)
		}
	}
	o := parseObject(t, "validate --json", serveRecorded(t, "validate_error").chartshot("validate", "option.json", "--json"))
	if o.Exit != exitcode.MalformedInput.Int() || o.Error == nil || o.Error.Code != report.CodeInvalidOption || len(o.Warnings) != 3 {
		t.Errorf("%+v", o)
	}
}

func TestValidateStrictMakesAWarningExit5(t *testing.T) {
	inTempDir(t, map[string]string{"option.json": bars})
	r := serveRecorded(t, "validate_warnings").chartshot("validate", "option.json", "--strict")
	if r.code != exitcode.StrictRefusal.Int() || r.stdout != "ok, 2 warnings\n" ||
		!strings.Contains(r.stderr, "chartshot validate: Warnings under --strict: the server found 2 warnings (strict_refusal)\n") {
		t.Errorf("%+v", r)
	}
	if r := serveRecorded(t, "validate_clean").chartshot("validate", "option.json", "--strict"); r != (result{0, "ok\n", ""}) {
		t.Errorf("clean under --strict: %+v", r)
	}
}

func TestValidateSendsTheChartOptionsAndReadsStdin(t *testing.T) {
	inTempDir(t, nil)
	srv := serveRecorded(t, "validate_clean")
	r := srv.chartshotAt(context.Background(), bars, "validate", "-", "-w", "160", "-h", "100", "--dpr", "2", "--theme", "dark", "--bg", "transparent", "--svg", "--check-colors")
	// Clean, it says the colours were checked (t502): silence read as an
	// option that did nothing.
	if r != (result{0, "ok\n", coloursClean}) {
		t.Fatalf("%+v", r)
	}
	want := `{"option":` + bars + `,"width":160,"height":100,"pixelRatio":2,"format":"svg","theme":"dark","background":"transparent","checkColors":true}`
	if got := srv.requests(); len(got) != 1 || got[0].body != want {
		t.Errorf("sent %+v\nwant %s", got, want)
	}
}

// --check-colors is render's and validate's, and csv's and panels' where
// they draw (t399): a link has no reader of its warnings.
func TestCheckColorsIsForTheCommandsWhoseWarningsAreRead(t *testing.T) {
	for name, has := range map[string]bool{"render": true, "validate": true, "csv": true, "panels": true, "url": false} {
		if got := strings.Contains(chartshot("help", name, "options").stdout, "--check-colors "); got != has {
			t.Errorf("help %s lists --check-colors: %t", name, got)
		}
	}
}

func TestValidateOfWhatIsNotJSONSendsNothing(t *testing.T) {
	inTempDir(t, map[string]string{"option.json": "{\n  \"series\": [\n}"})
	srv := serveRecorded(t, "validate_clean")
	r := srv.chartshot("validate", "option.json")
	want := "chartshot validate: The option is not JSON: option.json, line 3, column 1: invalid character '}' looking for beginning of value (invalid_json)\n"
	if r.code != exitcode.MalformedInput.Int() || r.stdout != "" || !strings.HasPrefix(r.stderr, want) {
		t.Errorf("%+v\nwant stderr to open %q", r, want)
	}
	if n := len(srv.requests()); n != 0 {
		t.Errorf("%d requests were sent", n)
	}
}

func TestValidateRateLimitedSaysHowLongToWait(t *testing.T) {
	inTempDir(t, map[string]string{"option.json": bars})
	r := serveRecorded(t, "rate_limited").chartshot("validate", "option.json", "--no-retry")
	want := result{exitcode.Limit.Int(), "",
		"chartshot validate: Too many charts too fast: this plan draws 30 charts a minute; try again in 2 s (rate_limited)\n" +
			"try again in 2 s\n" +
			"see https://charts.littleguy.dev/docs/errors#rate_limited\n" +
			"request recorded0request\n"}
	if r != want {
		t.Errorf("got  %+v\nwant %+v", r, want)
	}
	o := parseObject(t, "validate --json", serveRecorded(t, "rate_limited").chartshot("validate", "option.json", "--no-retry", "--json"))
	if o.Exit != exitcode.Limit.Int() || o.Error == nil || o.Error.Code != "rate_limited" || o.Error.RetryAfter != 2 {
		t.Errorf("%+v", o)
	}
}

func TestValidateUsageMistakes(t *testing.T) {
	inTempDir(t, map[string]string{"option.json": bars})
	srv := serveRecorded(t, "validate_clean")
	for argv, want := range map[string]string{
		"validate":                          "chartshot validate: needs the option or the diagram to check: a file, or - for stdin",
		"validate - option.json":            "stdin (-) is an input alone: check it on its own",
		"validate option.json d.mmd --ansi": "--ansi checks a chart as text in colour is drawn, and d.mmd is a diagram",
		"validate option.json -o out.png":   "unknown option `-o`",
		"validate option.json -h":           "option `-h` needs a value",
	} {
		r := srv.chartshot(strings.Fields(argv)...)
		if r.code != exitUsage || r.stdout != "" || !strings.Contains(r.stderr, want) || !strings.Contains(r.stderr, "run `chartshot help validate`") {
			t.Errorf("%s: %+v\nwant stderr holding %q", argv, r, want)
		}
	}
	if n := len(srv.requests()); n != 0 {
		t.Errorf("%d requests were sent", n)
	}
}

func TestVerdict(t *testing.T) {
	for _, c := range []struct {
		ok                     bool
		errs, others, accepted int
		want                   string
	}{
		{true, 0, 0, 0, "ok"},
		{true, 0, 1, 0, "ok, 1 warning"},
		{true, 0, 2, 0, "ok, 2 warnings"},
		{false, 1, 2, 0, "not ok, 1 error, 2 warnings"},
		{false, 2, 0, 0, "not ok, 2 errors"},
		{true, 0, 0, 2, "ok, 2 accepted"},
		{true, 0, 1, 1, "ok, 1 warning, 1 accepted"},
	} {
		if got := verdict(c.ok, c.errs, c.others, c.accepted); got != c.want {
			t.Errorf("verdict(%t, %d, %d, %d) = %q, want %q", c.ok, c.errs, c.others, c.accepted, got, c.want)
		}
	}
	// One --accept took is counted as neither (t298).
	errs, others := tally([]report.Warning{{Severity: "error"}, {Severity: "warning"}, {Severity: "notice"}, {Severity: "warning", Accepted: true}})
	if errs != 1 || others != 2 {
		t.Errorf("tally: %d errors, %d others", errs, others)
	}
}

func TestValidateHelpSaysHowToAskForIt(t *testing.T) {
	r := chartshot("help", "validate", "all")
	for _, part := range []string{
		"usage: chartshot validate FILE...\n",
		"-h is the height here, so this help is --help, or `chartshot help validate`.",
		"-h, --height PIXELS", "-w, --width PIXELS", "--strict", "--dpr, --pixel-ratio RATIO", "--theme NAME", "--bg COLOUR", "--timeout TIME", "--no-retry",
	} {
		if !strings.Contains(r.stdout, part) {
			t.Errorf("help validate lacks %q:\n%s", part, r.stdout)
		}
	}
	if got, want := chartshot("validate", "--help"), chartshot("help", "validate"); got != want {
		t.Errorf("validate --help differs from help validate")
	}
}

// A chart draws nothing where the server says so of it (W1206), or of
// each of its series, by code (t356): a list's or a series given alone,
// at the series or a path in it.
func TestDrawsNothingIsTheChartOrEachSeries(t *testing.T) {
	w := func(code, path string) report.Warning { return report.Warning{Code: code, Path: path} }
	for _, c := range []struct {
		name   string
		ws     []report.Warning
		option string
		want   bool
	}{
		{"the chart", []report.Warning{w("W1206", "option")}, `{"series":[{}]}`, true},
		{"its one series, an object", []report.Warning{w("W1128", "series[0]")}, `{"series":{"type":"bar"}}`, true},
		{"each of two", []report.Warning{w("W1128", "series[0]"), w("W1112", "series[1].encode")}, `{"series":[{},{}]}`, true},
		{"one of two", []report.Warning{w("W1128", "series[1]")}, `{"series":[{},{}]}`, false},
		{"one of two, twice", []report.Warning{w("W1128", "series[0]"), w("W1128", "series[0]")}, `{"series":[{},{}]}`, false},
		{"no series", nil, `{"series":[]}`, false},
		{"another warning", []report.Warning{w("W1003", "series[0].itemStyle.color")}, `{"series":[{}]}`, false},
		{"a path like a series'", []report.Warning{w("W1128", "series[x]")}, `{"series":[{}]}`, false},
	} {
		if got := drawsNothing(c.ws, []byte(c.option)); got != c.want {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}

// A grid with no room (W1214) draws none of the series on it (t345): a
// chart draws nothing where that is each series' grid, found by its x
// axis's gridIndex, and only where it is sure a series is on that grid.
func TestDrawsNothingWhereEachSeriesGridHasNoRoom(t *testing.T) {
	room := func(path string) report.Warning { return report.Warning{Code: "W1214", Path: path} }
	const one = `{"xAxis":{},"yAxis":{},"series":[{"type":"bar"},{"type":"line"}]}`
	const two = `{"grid":[{},{}],"xAxis":[{},{"gridIndex":1}],"yAxis":[{},{"gridIndex":1}],` +
		`"series":[{"type":"bar"},{"type":"line","xAxisIndex":1}]}`
	for _, c := range []struct {
		name   string
		ws     []report.Warning
		option string
		want   bool
	}{
		{"the one grid", []report.Warning{room("grid[0]")}, one, true},
		{"a series given alone", []report.Warning{room("grid[0]")}, `{"xAxis":[{}],"series":{"type":"scatter"}}`, true},
		{"each of two grids", []report.Warning{room("grid[0]"), room("grid[1]")}, two, true},
		{"one of two grids", []report.Warning{room("grid[1]")}, two, false},
		{"one grid's, the other's series blank", []report.Warning{room("grid[1]"), {Code: "W1128", Path: "series[0]"}}, two, true},
		{"another grid", []report.Warning{room("grid[1]")}, one, false},
		{"a pie beside the bars", []report.Warning{room("grid[0]")}, `{"xAxis":{},"series":[{"type":"bar"},{"type":"pie"}]}`, false},
		{"a line on polar axes", []report.Warning{room("grid[0]")}, `{"xAxis":{},"series":[{"type":"line","coordinateSystem":"polar"}]}`, false},
		{"a graph placed on the grid", []report.Warning{room("grid[0]")}, `{"xAxis":{},"series":[{"type":"graph","coordinateSystem":"cartesian2d"}]}`, true},
		{"an x axis not there", []report.Warning{room("grid[0]")}, `{"xAxis":{},"series":[{"type":"bar","xAxisIndex":1}]}`, false},
		{"no x axis", []report.Warning{room("grid[0]")}, `{"series":[{"type":"bar"}]}`, false},
		{"a path like a grid's", []report.Warning{room("grids[0]")}, one, false},
	} {
		if got := drawsNothing(c.ws, []byte(c.option)); got != c.want {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}

// A chart that draws nothing for want of room says to give it room, not
// to fix the option (t345); one whose series are blank says as before.
func TestChartHintSaysRoomWhereThatIsWhyNothingDraws(t *testing.T) {
	const option = `{"xAxis":{},"yAxis":{},"series":[{"type":"bar"}]}`
	room := []report.Warning{{Severity: "warning", Code: "W1214", Path: "grid[0]"}}
	if got := chartHint(room, []byte(option)); got != roomHint {
		t.Errorf("no room: %q", got)
	}
	blank := []report.Warning{{Severity: "warning", Code: "W1128", Path: "series[0]"}}
	if got := chartHint(blank, []byte(option)); got != nothingHint {
		t.Errorf("a blank series: %q", got)
	}
	if got := chartHint(room, []byte(`{"xAxis":{},"series":[{"type":"bar"},{"type":"pie"}]}`)); got != warningsHint {
		t.Errorf("a pie still drawn: %q", got)
	}
}

// serveValidating answers each validate by what its option holds: "warn"
// the recorded warnings, "error" the recorded error, "spent" the day's
// charts spent, and else clean; and capabilities, which a keyless run
// of several asks for its pace.
func serveValidating(t *testing.T) *recorded {
	t.Helper()
	answers := map[string]apitest.Recording{}
	for _, n := range []string{"capabilities", "validate_clean", "validate_warnings", "validate_error", "quota_exhausted.byhand"} {
		answers[n] = apitest.Load(t, n)
	}
	s := &recorded{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		s.mu.Lock()
		s.sent = append(s.sent, sentRequest{r.URL.Path, string(body), r.Header.Get("Authorization")})
		s.mu.Unlock()
		switch {
		case r.URL.Path == "/v1/capabilities":
			answers["capabilities"].Write(w)
		case bytes.Contains(body, []byte("warn")):
			answers["validate_warnings"].Write(w)
		case bytes.Contains(body, []byte("error")):
			answers["validate_error"].Write(w)
		case bytes.Contains(body, []byte("spent")):
			answers["quota_exhausted.byhand"].Write(w)
		default:
			answers["validate_clean"].Write(w)
		}
	}))
	t.Cleanup(srv.Close)
	s.url = srv.URL
	return s
}

// validate of several checks each (t398): a.json b.json was refused,
// one option a call. stdout is each answered input's verdict after its
// name, each warning names its input, each failure is said under its
// name, a line counts them, and the exit is the worst. One that is not
// JSON, or has an error in it, does not stop the rest.
func TestValidateChecksEachOfSeveral(t *testing.T) {
	inTempDir(t, map[string]string{
		"a.json":    bars,
		"warn.json": `{"warn":1}`,
		"bad.json":  `{"series":[`,
		"err.json":  `{"error":1}`,
		"z.json":    bars,
	})
	aCacheOfItsOwn(t)
	srv := serveValidating(t)
	r := srv.chartshot("validate", "a.json", "warn.json", "bad.json", "err.json", "z.json")
	if r.code != exitcode.MalformedInput.Int() || r.stdout != "a.json: ok\nwarn.json: ok, 2 warnings\nerr.json: not ok, 2 errors, 1 warning\nz.json: ok\n" {
		t.Fatalf("%+v", r)
	}
	for _, want := range []string{
		"warning warn.json series[0].itemStyle.color: '#zz' is not a recognised colour (W1003)\n",
		"error err.json series[0].xAxisIndex: bar series needs xAxis[0], but there are 0 x axes (E1113)\n",
		"chartshot validate bad.json: The option is not JSON: bad.json, line 1, column 12",
		"chartshot validate err.json: The option has an error in it: the server found 2 errors and 1 warning (invalid_option)\n",
		"chartshot validate: checked 4 of 5, 2 with warnings, 1 not ok: err.json; 1 failed: bad.json\n",
	} {
		if !strings.Contains(r.stderr, want) {
			t.Errorf("stderr lacks %q:\n%s", want, r.stderr)
		}
	}
	validates := 0
	for _, s := range srv.requests() {
		if s.path == "/v1/validate" {
			validates++
		}
	}
	if validates != 4 {
		t.Errorf("%d validates; bad.json is not JSON and was not sent", validates)
	}

	o := parseObject(t, "validate --json", srv.chartshot("validate", "a.json", "warn.json", "bad.json", "--json"))
	var results []string
	for _, in := range o.Inputs {
		results = append(results, in.Input+" "+in.Result+" "+strconv.Itoa(in.Exit.Int()))
	}
	if o.Exit != exitcode.MalformedInput.Int() || !slices.Equal(results, []string{"a.json checked 0", "warn.json checked 4", "bad.json failed 3"}) ||
		len(o.Warnings) != 2 || o.Error == nil || !strings.HasPrefix(o.Error.Detail, "bad.json: ") {
		t.Errorf("%+v\nresults %q", o, results)
	}

	// Each clean: a verdict each, and no line counting them.
	if r := srv.chartshot("validate", "a.json", "z.json"); r != (result{0, "a.json: ok\nz.json: ok\n", ""}) {
		t.Errorf("clean: %+v", r)
	}
}

// A failure each input after it would meet stops the run: the rest are
// not asked for, and the exit is the stop's.
func TestValidateOfSeveralStopsWhereTheDayIsSpent(t *testing.T) {
	inTempDir(t, map[string]string{"a.json": bars, "spent.json": `{"spent":1}`, "z.json": bars})
	aCacheOfItsOwn(t)
	srv := serveValidating(t)
	r := srv.chartshot("validate", "a.json", "spent.json", "z.json")
	if r.code != exitcode.Limit.Int() || r.stdout != "a.json: ok\n" ||
		!strings.Contains(r.stderr, "chartshot validate z.json: Not asked for: the run stopped at spent.json: ") ||
		!strings.Contains(r.stderr, "chartshot validate: checked 1 of 3; 1 failed: spent.json; 1 not asked: z.json\n") {
		t.Errorf("%+v", r)
	}
}

// The name the server gives a warning's series is on its line, in --json
// and on --sheet's page, from a check and from a drawing (t464).
func TestAWarningSaysItsSeriesName(t *testing.T) {
	inTempDir(t, map[string]string{"option.json": bars})
	aCacheOfItsOwn(t)
	named := func(recording string) apitest.Recording {
		a := apitest.Load(t, recording)
		a.Body = bytes.Replace(a.Body, []byte(`"path":"series[0].itemStyle.color",`), []byte(`"path":"series[0].itemStyle.color","series":"Q&A",`), 1)
		return a
	}
	line := "warning series[0].itemStyle.color (Q&A): '#zz' is not a recognised colour (W1003)\n"
	if r := serveAnswers(t, named("validate_warnings")).chartshot("validate", "option.json"); !strings.HasPrefix(r.stderr, line) {
		t.Errorf("validate: %q", r.stderr)
	}
	o := parseObject(t, "--json", serveAnswers(t, named("validate_warnings")).chartshot("validate", "option.json", "--json"))
	if len(o.Warnings) != 2 || !strings.Contains(string(o.Warnings[0]), `"series":"Q&A"`) || strings.Contains(string(o.Warnings[1]), `"series"`) {
		t.Errorf("--json: %s", o.raw)
	}
	r := serveAnswers(t, named("render_warnings")).chartshot("render", "option.json", "-d", "out", "--sheet")
	if !strings.Contains(r.stderr, "series[0].itemStyle.color (Q&A): ") {
		t.Errorf("render: %+v", r)
	}
	if page := read(t, "out/index.html"); !strings.Contains(page, `<code>series[0].itemStyle.color</code> (Q&amp;A): `) {
		t.Errorf("the sheet:\n%s", page)
	}
}

// --check-colors says it ran where it found nothing (t502): with other
// warnings too, not where one is of colours, and once for a render of
// several, with how many where not all are clean.
func TestACleanColourCheckIsSaid(t *testing.T) {
	other, colour := report.Warning{Code: "W1001"}, report.Warning{Code: "W1212"}
	for _, c := range []struct {
		asked bool
		ws    []report.Warning
		want  string
	}{{true, nil, coloursClean}, {true, []report.Warning{other}, coloursClean}, {true, []report.Warning{other, colour}, ""}, {false, nil, ""}} {
		if got := coloursChecked(c.asked, c.ws); got != c.want {
			t.Errorf("%v %v: %q", c.asked, c.ws, got)
		}
	}
	rows := []report.Input{{Input: "a.json"}, {Input: "b.json"}}
	if got := batchReport(rows, []report.Report{{Aside: coloursClean}, {Aside: coloursClean}}).Aside; got != coloursClean {
		t.Errorf("both clean: %q", got)
	}
	if got := batchReport(rows, []report.Report{{Aside: coloursClean}, {}}).Aside; got != "colours checked: 1 of 2 have no text under 4.5:1, no series colours alike and no grid line through a label\n" {
		t.Errorf("one clean: %q", got)
	}
	if got := batchReport(rows, []report.Report{{}, {}}).Aside; got != "" {
		t.Errorf("not asked: %q", got)
	}
}
