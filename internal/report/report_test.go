package report

import (
	"bytes"
	"encoding/json"
	"errors"
	"io/fs"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/kmoneil/chartshot-cli/internal/exitcode"
)

func write(asJSON bool, r Report) (stdout, stderr string) {
	var out, errb bytes.Buffer
	Write(&out, &errb, asJSON, r)
	return out.String(), errb.String()
}

func ms(n int64) *int64 { return &n }

// The golden objects below are the contract, field for field and in order.
// A change to one is a change to what scripts and agents parse.

func TestJSONOfACleanRender(t *testing.T) {
	out, errb := write(true, Report{
		Command:  "render",
		Exit:     exitcode.OK,
		Outputs:  []Output{{Path: "chart.png", Format: "png", Bytes: 18234, Width: 600, Height: 400, PixelRatio: 1}},
		RenderMs: ms(5),
		Text:     "chart.png\n",
	})
	want := `{"chartshot":1,"command":"render","exit":0,` +
		`"outputs":[{"path":"chart.png","format":"png","bytes":18234,"width":600,"height":400,"pixelRatio":1}],` +
		`"warnings":[],"renderMs":5,"error":null}` + "\n"
	if out != want {
		t.Errorf("got:\n%s\nwant:\n%s", out, want)
	}
	if errb != "" {
		t.Errorf("--json wrote to stderr: %q", errb)
	}
}

func TestJSONOfARenderWithWarnings(t *testing.T) {
	out, errb := write(true, Report{
		Command: "render",
		Exit:    exitcode.Warnings,
		Outputs: []Output{{Path: "c.svg", Format: "svg", Bytes: 2048, Width: 800, Height: 300, PixelRatio: 1.5}},
		Warnings: []Warning{
			{Severity: "warning", Path: "series[0].itemStyle.color", Message: "'#zz' is not a recognised colour"},
			{Severity: "warning", Path: "bogus", Message: "unknown key ignored"},
		},
		RenderMs: ms(0),
	})
	want := `{"chartshot":1,"command":"render","exit":4,` +
		`"outputs":[{"path":"c.svg","format":"svg","bytes":2048,"width":800,"height":300,"pixelRatio":1.5}],` +
		`"warnings":[{"severity":"warning","path":"series[0].itemStyle.color","message":"'#zz' is not a recognised colour"},` +
		`{"severity":"warning","path":"bogus","message":"unknown key ignored"}],` +
		`"renderMs":0,"error":null}` + "\n"
	if out != want {
		t.Errorf("got:\n%s\nwant:\n%s", out, want)
	}
	if errb != "" {
		t.Errorf("--json wrote to stderr: %q", errb)
	}
}

func TestJSONOfARefusal(t *testing.T) {
	out, errb := write(true, Report{
		Command: "render",
		Exit:    exitcode.Limit,
		Error: &Error{
			Code:       "rate_limited",
			Title:      "Too many charts too fast",
			Detail:     "this plan draws 30 charts a minute; try again in 20 s",
			Status:     429,
			RetryAfter: 20,
			Docs:       "https://charts.littleguy.dev/docs/errors#rate_limited",
			RequestID:  "xzRhA9fUU0ewTeKW",
		},
	})
	want := `{"chartshot":1,"command":"render","exit":7,"outputs":[],"warnings":[],"renderMs":null,` +
		`"error":{"code":"rate_limited","title":"Too many charts too fast",` +
		`"detail":"this plan draws 30 charts a minute; try again in 20 s","hint":"","status":429,"retryAfter":20,` +
		`"docs":"https://charts.littleguy.dev/docs/errors#rate_limited","requestId":"xzRhA9fUU0ewTeKW"}}` + "\n"
	if out != want {
		t.Errorf("got:\n%s\nwant:\n%s", out, want)
	}
	if errb != "" {
		t.Errorf("--json wrote to stderr: %q", errb)
	}
}

func TestJSONOfAUsageError(t *testing.T) {
	out, _ := write(true, func() Report {
		r := Usage("unknown option `--thme`; did you mean `--theme`?", "run `chartshot help render` for how it is called")
		r.Command = "render"
		return r
	}())
	want := `{"chartshot":1,"command":"render","exit":1,"outputs":[],"warnings":[],"renderMs":null,` +
		`"error":{"code":"usage","title":"The command was called wrongly",` +
		"\"detail\":\"unknown option `--thme`; did you mean `--theme`?\",\"hint\":\"run `chartshot help render` for how it is called\"," +
		`"status":0,"retryAfter":0,"docs":"","requestId":""}}` + "\n"
	if out != want {
		t.Errorf("got:\n%s\nwant:\n%s", out, want)
	}
}

func TestJSONIsOneLineAndLeavesAnglesAlone(t *testing.T) {
	out, _ := write(true, Report{
		Command:  "validate",
		Exit:     exitcode.Warnings,
		Warnings: []Warning{{Severity: "warning", Path: "title.text", Message: "'<b>' & \"x\"\nsecond line"}},
	})
	if strings.Count(out, "\n") != 1 || !strings.HasSuffix(out, "\n") {
		t.Errorf("want one line ending in a newline, got %q", out)
	}
	if !strings.Contains(out, `'<b>' & \"x\"\nsecond line`) {
		t.Errorf("the message was not kept as written (escaped only as JSON needs): %s", out)
	}
	var back Report
	if err := json.Unmarshal([]byte(out), &back); err != nil {
		t.Fatalf("the object does not parse: %v", err)
	}
	if back.Warnings[0].Message != "'<b>' & \"x\"\nsecond line" {
		t.Errorf("the message did not survive: %q", back.Warnings[0].Message)
	}
}

// A report that cannot be encoded is still one object, with an error and
// an exit that is not one of work done, and Write returns that exit (t89).
func TestJSONThatCannotBeWrittenIsAnErrorNotDone(t *testing.T) {
	var out bytes.Buffer
	exit := Write(&out, nil, true, Report{Command: "examples", Exit: exitcode.OK, Option: json.RawMessage(`{"broken"`)})
	var back Report
	if err := json.Unmarshal(out.Bytes(), &back); err != nil {
		t.Fatalf("%v: %s", err, out.String())
	}
	if exit != exitcode.Unavailable || back.Exit != exitcode.Unavailable || back.Error == nil || back.Error.Code != CodeInternal {
		t.Errorf("returned %d: %s", exit, out.String())
	}
}

// The stack of a panic is stderr's, after the error, and never the
// object's.
func TestAStackIsTextOnly(t *testing.T) {
	r := Report{Command: "thin", Exit: exitcode.Unavailable, Stack: "goroutine 1 [running]:\n",
		Error: &Error{Code: CodeInternal, Title: "chartshot itself failed", Detail: "boom"}}
	if out, errb := write(false, r); out != "" || errb != "chartshot thin: chartshot itself failed: boom (internal)\ngoroutine 1 [running]:\n" {
		t.Errorf("stdout %q, stderr %q", out, errb)
	}
	if out, _ := write(true, r); strings.Contains(out, "goroutine") {
		t.Errorf("the stack is in the object: %s", out)
	}
}

// That a newer chartshot is out is stderr's last line, after warnings and
// the error, and in the object it is the newer field alone (t252).
func TestANewerReleaseIsSaidLast(t *testing.T) {
	r := Report{Command: "validate", Exit: exitcode.Warnings,
		Warnings: []Warning{{Severity: "warning", Path: "bogus", Message: "unknown key ignored"}},
		Newer:    &Newer{Version: "0.4.1", Upgrade: "brew upgrade chartshot"},
		Notice:   "chartshot 0.4.1 is out, and this is 0.3.2: brew upgrade chartshot\n"}
	if out, errb := write(false, r); out != "" || errb != "warning bogus: unknown key ignored\n"+r.Notice {
		t.Errorf("stdout %q, stderr %q", out, errb)
	}
	out, _ := write(true, r)
	if !strings.Contains(out, `"newer":{"version":"0.4.1","upgrade":"brew upgrade chartshot"}`) || strings.Contains(out, "is out") {
		t.Errorf("the object: %s", out)
	}
	r.Newer = nil
	if out, _ := write(true, r); strings.Contains(out, "newer") {
		t.Errorf("no newer release, and the object says one: %s", out)
	}
}

// A run of several whose inputs did not fail, and which failed of its
// own (its sheet not written), says its error: before, text said only
// the tally, and --json the error (t95).
// A validate checks, where it could read none of its files too (t582).
func TestTallyOfAValidateChecks(t *testing.T) {
	failed := []Input{{Input: "a.json", Result: ResultFailed}, {Input: "b.json", Result: ResultFailed}}
	for command, want := range map[string]string{
		"validate": "chartshot validate: checked 0 of 2; 2 failed: a.json, b.json\n",
		"render":   "chartshot render: drew 0 of 2; 2 failed: a.json, b.json\n",
	} {
		if got := Tally(command, failed); got != want {
			t.Errorf("%q, want %q", got, want)
		}
	}
}

func TestTextOfSeveralSaysTheRunsOwnError(t *testing.T) {
	inputs := []Input{{Input: "a.json", Result: ResultUnchanged}, {Input: "b.json", Result: ResultUnchanged}}
	r := Report{Command: "render", Exit: exitcode.File, Inputs: inputs,
		Error: &Error{Code: CodeUnwritableOutput, Title: "The sheet could not be written", Detail: "out/index.html could not be written: permission denied"}}
	out, errb := write(false, r)
	if want := "chartshot render: The sheet could not be written: out/index.html could not be written: permission denied (unwritable_output)\n" +
		"chartshot render: drew 0 of 2; 2 unchanged\n"; out != "" || errb != want {
		t.Errorf("stdout %q, stderr %q; want %q", out, errb, want)
	}
	// Where an input failed, the top error is that one's, and is not
	// said twice.
	inputs[1] = Input{Input: "b.json", Result: ResultFailed, Exit: exitcode.MalformedInput, Error: &Error{Code: CodeInvalidJSON, Title: "Not JSON", Detail: "line 1"}}
	r.Error = &Error{Code: CodeInvalidJSON, Title: "Not JSON", Detail: "b.json: line 1"}
	if _, errb := write(false, r); strings.Count(errb, "Not JSON") != 1 {
		t.Errorf("stderr %q", errb)
	}
}

// What is said on stderr is UTF-8 whatever was given: a byte that is
// none is U+FFFD there, as in --json's object, and stdout's text is as
// it is, a path for a script to open (t145).
func TestTextOnStderrIsUTF8(t *testing.T) {
	const none = string(utf8.RuneError)
	r := Report{
		Command:  "csv",
		Text:     "caf\xe9.json\n",
		Aside:    "chartshot csv: all are in \x90\n",
		Warnings: []Warning{{Severity: "warning", Path: "title.text", Message: "a\xe9b is long"}},
	}
	out, errb := write(false, r)
	if out != "caf\xe9.json\n" || errb != "warning title.text: a"+none+"b is long\nchartshot csv: all are in "+none+"\n" {
		t.Errorf("stdout %q, stderr %q", out, errb)
	}
	r = Report{Command: "csv", Exit: exitcode.Usage, Error: &Error{Code: "usage", Detail: "-y names `\xff\xfe`", Hint: "its columns are \x80"}}
	if _, errb = write(false, r); !utf8.ValidString(errb) || !strings.Contains(errb, "-y names `"+none+"`") || !strings.Contains(errb, "its columns are "+none) {
		t.Errorf("an error: %q", errb)
	}
	var o struct {
		Error Error `json:"error"`
	}
	if out, _ = write(true, r); json.Unmarshal([]byte(out), &o) != nil || o.Error.Detail != "-y names `"+none+none+"`" {
		t.Errorf("--json: %q", out)
	}
}

func TestTextOfACleanResult(t *testing.T) {
	out, errb := write(false, Report{Command: "render", Text: "chart.png\n", RenderMs: ms(5)})
	if out != "chart.png\n" || errb != "" {
		t.Errorf("stdout %q, stderr %q; want the path on stdout and nothing else", out, errb)
	}
}

func TestTextOfWarningsIsOneLineEach(t *testing.T) {
	out, errb := write(false, Report{
		Command: "render",
		Exit:    exitcode.Warnings,
		Text:    "chart.png\n",
		Warnings: []Warning{
			{Severity: "warning", Path: "series[0].itemStyle.color", Message: "'#zz' is not a recognised colour"},
			{Severity: "warning", Path: "bogus", Message: "unknown key ignored"},
			{Severity: "error", Path: "series[2]", Message: "a\nb"},
			{Severity: "warning", Path: "", Message: "no series to draw"},
			{Severity: "warning", Path: "a\x1b[31mred", Message: "bell\x07 and\ttab"},
		},
	})
	want := "warning series[0].itemStyle.color: '#zz' is not a recognised colour\n" +
		"warning bogus: unknown key ignored\n" +
		"error series[2]: a\\nb\n" +
		"warning: no series to draw\n" +
		"warning a\\x1b[31mred: bell\\x07 and\\ttab\n"
	if errb != want {
		t.Errorf("stderr:\n%s\nwant:\n%s", errb, want)
	}
	if out != "chart.png\n" {
		t.Errorf("stdout %q, want the path alone", out)
	}
}

func TestTextOfErrors(t *testing.T) {
	cases := []struct {
		name string
		r    Report
		want string
	}{
		{
			"the server's refusal",
			Report{Command: "render", Exit: exitcode.Refused, Error: &Error{
				Code: "bad_parameter", Title: "A parameter is wrong",
				Detail: "width is a whole number of pixels, from 16 to 8192", Status: 400,
				Docs: "https://charts.littleguy.dev/docs/errors#bad_parameter", RequestID: "xzRhA9fUU0ewTeKW",
			}},
			"chartshot render: A parameter is wrong: width is a whole number of pixels, from 16 to 8192 (bad_parameter)\n" +
				"see https://charts.littleguy.dev/docs/errors#bad_parameter\n" +
				"request xzRhA9fUU0ewTeKW\n",
		},
		{
			"a limit, with its wait",
			Report{Command: "render", Exit: exitcode.Limit, Error: &Error{
				Code: "rate_limited", Title: "Too many charts too fast",
				Detail: "this plan draws 30 charts a minute", Status: 429, RetryAfter: 20,
				Hint: "an account draws more: https://charts.littleguy.dev/pricing",
			}},
			"chartshot render: Too many charts too fast: this plan draws 30 charts a minute (rate_limited)\n" +
				"try again in 20 s\n" +
				"an account draws more: https://charts.littleguy.dev/pricing\n",
		},
		{
			"a usage error is its detail and where to look",
			func() Report {
				r := Usage("unknown option `--thme`; did you mean `--theme`?", "run `chartshot help render` for how it is called")
				r.Command = "render"
				return r
			}(),
			"chartshot render: unknown option `--thme`; did you mean `--theme`?\n" +
				"run `chartshot help render` for how it is called\n",
		},
		{
			"no command was found",
			Usage("unknown command `rendr`; did you mean `render`?", "run `chartshot help` for the commands"),
			"chartshot: unknown command `rendr`; did you mean `render`?\n" +
				"run `chartshot help` for the commands\n",
		},
		{
			"one of this program's own",
			Report{Command: "render", Exit: exitcode.File, Error: &Error{
				Code: CodeUnreadableInput, Title: "The file could not be read", Detail: "open o.json: no such file or directory",
			}},
			"chartshot render: The file could not be read: open o.json: no such file or directory (unreadable_input)\n",
		},
		{
			"a detail from outside cannot break the line or colour the terminal",
			Report{Command: "render", Exit: exitcode.Unavailable, Error: &Error{
				Code: "render_failed", Title: "The chart could not be drawn", Detail: "boom\n\x1b[2Jgone", Status: 500,
			}},
			"chartshot render: The chart could not be drawn: boom\\n\\x1b[2Jgone (render_failed)\n",
		},
		{
			"an aside stands in for the error's lines",
			func() Report {
				r := Usage("no command given", "run `chartshot help` for the commands")
				r.Aside = "the help\n"
				return r
			}(),
			"the help\n",
		},
	}
	for _, c := range cases {
		out, errb := write(false, c.r)
		if out != "" {
			t.Errorf("%s: an error wrote to stdout: %q", c.name, out)
		}
		if errb != c.want {
			t.Errorf("%s: stderr:\n%s\nwant:\n%s", c.name, errb, c.want)
		}
	}
}

func TestWarningsComeBeforeTheError(t *testing.T) {
	_, errb := write(false, Report{
		Command:  "render",
		Exit:     exitcode.StrictRefusal,
		Warnings: []Warning{{Severity: "warning", Path: "bogus", Message: "unknown key ignored"}},
		Error:    &Error{Code: CodeStrictRefusal, Title: "Refused under --strict", Detail: "the option has 1 warning; nothing was written"},
	})
	want := "warning bogus: unknown key ignored\n" +
		"chartshot render: Refused under --strict: the option has 1 warning; nothing was written (strict_refusal)\n"
	if errb != want {
		t.Errorf("stderr:\n%s\nwant:\n%s", errb, want)
	}
}

// A hint and an aside can name what came from outside (a CSV's columns, a
// path), so they are written out as a warning's path is (t37). An aside
// keeps its own line ends.
func TestTextOfAHintAndAnAsideIsMadeSafe(t *testing.T) {
	_, errb := write(false, Report{
		Command: "csv",
		Exit:    exitcode.Usage,
		Error:   &Error{Code: CodeUsage, Detail: "-y names `nope`", Hint: "its columns are day, \x1b[31mRED\x1b[0m\nmore"},
	})
	want := "chartshot csv: -y names `nope`\n" +
		"its columns are day, \\x1b[31mRED\\x1b[0m\\nmore\n"
	if errb != want {
		t.Errorf("stderr:\n%q\nwant:\n%q", errb, want)
	}

	_, errb = write(false, Report{
		Command: "csv",
		Aside:   "chartshot csv: line of \x1b[2J by day\nchartshot csv: a note\x07\n",
	})
	want = "chartshot csv: line of \\x1b[2J by day\nchartshot csv: a note\\x07\n"
	if errb != want {
		t.Errorf("stderr:\n%q\nwant:\n%q", errb, want)
	}
}

func TestOneLine(t *testing.T) {
	cases := map[string]string{
		"plain":        "plain",
		"séries[0] 日本": "séries[0] 日本",
		"a\nb\r\nc":    `a\nb\r\nc`,
		"\x00\x7f":     `\x00\x7f`,
		"csi \u009b0m": `csi \x9b0m`,
		"":             "",
	}
	for in, want := range cases {
		if got := oneLine(in); got != want {
			t.Errorf("oneLine(%q) = %q, want %q", in, got, want)
		}
	}
}

// A finding in a diagram is a line as a compiler writes one, which an
// editor reads: the file, the line and the column, then what and its
// code. With no file to name (an MCP tool's), it opens at the line.
func TestADiagramsWarningLineIsACompilers(t *testing.T) {
	w := Warning{Severity: "error", Message: "expected a participant after the arrow", Line: 2, Column: 13, Code: "E0100", File: "flow.mmd"}
	if got, want := WarningLine(w), "flow.mmd:2:13: error: expected a participant after the arrow (E0100)"; got != want {
		t.Errorf("%q, want %q", got, want)
	}
	w.File, w.Input, w.Code, w.Column = "", "a\nb.mmd", "", 0
	if got, want := WarningLine(w), `a\nb.mmd:2:1: error: expected a participant after the arrow`; got != want {
		t.Errorf("%q, want %q", got, want)
	}
	w.Input = ""
	if got, want := WarningLine(w), "2:1: error: expected a participant after the arrow"; got != want {
		t.Errorf("%q, want %q", got, want)
	}
	// The object keeps the server's fields, and a chart's warning has
	// none of a diagram's.
	var b strings.Builder
	Write(&b, &b, true, Report{Warnings: []Warning{{Severity: "warning", Path: "bogus", Message: "unknown key ignored"}, {Severity: "error", Message: "m", Line: 2, Column: 13, Code: "E0100", File: "flow.mmd"}}})
	if want := `"warnings":[{"severity":"warning","path":"bogus","message":"unknown key ignored"},{"severity":"error","path":"","message":"m","line":2,"column":13,"code":"E0100"}]`; !strings.Contains(b.String(), want) {
		t.Errorf("%s lacks %s", b.String(), want)
	}
}

// A warning's line is one line whatever the server's words or the file's
// name hold, with nothing a terminal would obey.
func FuzzWarningLine(f *testing.F) {
	f.Add("error", "", "expected a participant", "flow.mmd", "", "E0100", 2, 13)
	f.Add("warning", "series[0]\n.x", "a\x1b[31m", "", "a\r.json", "", 0, 0)
	f.Add("", "", "", "\u0085", "", "\x7f", -1, -1)
	f.Fuzz(func(t *testing.T, severity, path, message, file, input, code string, line, column int) {
		got := WarningLine(Warning{Severity: severity, Path: path, Message: message, File: file, Input: input, Code: code, Line: line, Column: column})
		for _, r := range got {
			if r < 0x20 || r == 0x7f || (r >= 0x80 && r < 0xa0) {
				t.Fatalf("%q holds the control character %U", got, r)
			}
		}
	})
}

// A warning in a named series says the name after its path, on one line
// whatever the name holds, and in --json as series; one line for several
// says it where they are all in that series (t464). series[10] alone left
// the series to be counted out of the option.
func TestAWarningNamesItsSeries(t *testing.T) {
	in := func(path, series string) Warning {
		return Warning{Severity: "warning", Path: path, Series: series, Message: "unknown key ignored", Code: "W1001"}
	}
	r := Report{Command: "validate", Warnings: []Warning{
		in("series[1].lable", "Boise"),
		in("series[2].lable", "two\nlines"),
		in("series[3].data[0].x", "Rent"), in("series[3].data[1].x", "Rent"),
		in("series[4].y", "Food"), in("series[5].y", "Fuel"),
		in("bogus", ""),
	}}
	r.Warnings[1].Input = "a.json"
	_, stderr := write(false, r)
	want := "warning series[1].lable (Boise): unknown key ignored (W1001)\n" +
		"warning a.json series[2].lable (two\\nlines): unknown key ignored (W1001)\n" +
		"warning series[3].data[0,1].x (Rent): unknown key ignored, 2 times (W1001)\n" +
		"warning series[4,5].y: unknown key ignored, 2 times (W1001)\n" +
		"warning bogus: unknown key ignored (W1001)\n"
	if stderr != want {
		t.Errorf("stderr:\n%s\nwant:\n%s", stderr, want)
	}
	stdout, _ := write(true, r)
	for _, part := range []string{`"path":"series[1].lable","series":"Boise","message"`, `"path":"bogus","message"`} {
		if !strings.Contains(stdout, part) {
			t.Errorf("--json lacks %s: %s", part, stdout)
		}
	}
}

// full is a stdout that takes nothing, as a file on a full disk does.
type full struct{}

func (full) Write([]byte) (int, error) {
	return 0, &fs.PathError{Op: "write", Path: "/dev/stdout", Err: errors.New("no space left on device")}
}

// A stdout that takes nothing loses what was asked for: exit 2, and why
// on stderr, under --json too, after what else the run had to say (t527).
func TestAFailedWriteToStdoutIsExit2(t *testing.T) {
	const lost = "chartshot csv: The output could not be written: stdout could not be written: no space left on device (unwritable_output)\n"
	drawn := Report{Command: "csv", Exit: exitcode.Warnings, Text: "{}\n", Warnings: []Warning{{Severity: "warning", Path: "bogus", Message: "unknown key ignored"}}}
	infinite := drawn
	infinite.Option = json.RawMessage("+Inf")
	for _, c := range []struct {
		name   string
		asJSON bool
		r      Report
		want   string
	}{
		{"text", false, drawn, "warning bogus: unknown key ignored\n" + lost},
		{"json", true, drawn, lost},
		{"json that does not encode", true, infinite, lost},
	} {
		var errb bytes.Buffer
		if got := Write(full{}, &errb, c.asJSON, c.r); got != exitcode.File || errb.String() != c.want {
			t.Errorf("%s: exit %d, stderr %q, want %q", c.name, got, errb.String(), c.want)
		}
	}
	// Nothing for stdout is nothing lost: the run's own error stands.
	var errb bytes.Buffer
	if got := Write(full{}, &errb, false, Usage("no file", "")); got != exitcode.Usage {
		t.Errorf("no text: exit %d, stderr %q", got, errb.String())
	}
}
