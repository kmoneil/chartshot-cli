package cli

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/kmoneil/chartshot-cli/internal/api"
	"github.com/kmoneil/chartshot-cli/internal/exitcode"
	"github.com/kmoneil/chartshot-cli/internal/report"
)

// Where the file beside an image cannot be written, the image is there
// all the same: --json names it, with the server's warnings (t582).
func TestAnImageIsReportedWhereTheOneBesideItFails(t *testing.T) {
	inTempDir(t, map[string]string{"a.json": bars, "a-grey.png/in": "", "a-frames.png/in": ""})
	for _, tc := range []struct{ answer, file, beside, args string }{
		{"render_warnings", "a.png", "a-grey.png", "--grey"},
		{"render_gif", "a.gif", "a-frames.png", "--gif --frames 4"},
	} {
		r := serveRecorded(t, tc.answer).chartshot(append(strings.Fields("render a.json --json "+tc.args), "-o", tc.file)...)
		var o struct {
			Outputs  []report.Output
			Warnings []report.Warning
			Error    *report.Error
		}
		if err := json.Unmarshal([]byte(r.stdout), &o); err != nil {
			t.Fatal(err)
		}
		if r.code != exitcode.File.Int() || o.Error == nil || !strings.Contains(o.Error.Detail, tc.beside+" could not be written: it is a directory") ||
			len(o.Outputs) != 1 || o.Outputs[0].Path != tc.file || (len(o.Warnings) > 0) != (tc.answer == "render_warnings") {
			t.Errorf("%s: %+v", tc.args, r)
		}
		if _, err := os.Stat(tc.file); err != nil {
			t.Error(err)
		}
	}
}

// -o naming a directory is refused before a render is spent, and -o
// naming a link writes what it leads to, the link kept (t582).
func TestOutputToADirectoryAndToALink(t *testing.T) {
	inTempDir(t, map[string]string{"a.json": bars, "dir.png/in": "", "to/real.png": "old"})
	srv := serveRecorded(t, "render_clean")
	if r := srv.chartshot("render", "a.json", "-o", "dir.png"); r.code != exitcode.File.Int() || !strings.Contains(r.stderr, "dir.png could not be written: it is a directory") || len(srv.requests()) != 0 {
		t.Errorf("a directory: %+v, %d sent", r, len(srv.requests()))
	}
	if err := os.Symlink("to/real.png", "link.png"); err != nil {
		t.Skip("no links here: ", err)
	}
	if r := srv.chartshot("render", "a.json", "-o", "link.png"); r.code != 0 || r.stdout != "link.png\n" {
		t.Errorf("a link: %+v", r)
	}
	if info, err := os.Lstat("link.png"); err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Errorf("the link is a file now: %v", err)
	}
	if read(t, "to/real.png") == "old" {
		t.Error("what the link leads to was left as it was")
	}
	if left, _ := os.ReadDir("to"); len(left) != 1 {
		t.Errorf("left beside it: %v", left)
	}
}

// The largest numbers are written with an exponent, as JSON has them, in
// the option and in --print's table; and a whole number past what a chart
// holds is said (t582).
func TestCSVNumbersPastAFloats(t *testing.T) {
	const huge = "x,v\na,1e308\nb,2e307\nc,1e-300\n"
	r := csvIn(huge, "--type", "bar")
	if r.code != 0 || !strings.Contains(r.stdout, `"data": [1e+308,2e+307,1e-300]`) || !json.Valid([]byte(r.stdout)) {
		t.Errorf("%+v", r)
	}
	if r := csvIn(huge, "--print"); r.code != 0 || len(r.stdout) > 600 || !strings.Contains(r.stdout, "a  1e+308\n") || !strings.Contains(r.stdout, "1.2e+308") {
		t.Errorf("%+v", r)
	}
	for v, want := range map[float64]string{0: "0", 1e21: "1e+21", 999999999999999999999: "1e+21", 1e20: "100000000000000000000", 0.000001: "0.000001", 0.0000001: "0.0000001", 1e-13: "1e-13", -2.5: "-2.5"} {
		if got := formatNumber(v); got != want {
			t.Errorf("%g is %s, want %s", v, got, want)
		}
	}
	const said = "has more digits than a chart's numbers keep"
	for cell, drawn := range map[string]string{"9007199254740993": "9007199254740992", `"9,007,199,254,740,993"`: "9007199254740992", "-12345678901234567890": "-12345678901234567000"} {
		if r := csvIn("x,v\na,5\nb,"+cell+"\n", "--type", "bar"); r.code != 0 || !strings.Contains(r.stderr, "v: line 3's "+strings.Trim(cell, `"`)+" "+said+", about 16, and is drawn as "+drawn) {
			t.Errorf("%s: %+v", cell, r)
		}
	}
	for _, cell := range []string{"9007199254740992", "0.12345678901234567890", "1e18", "1000000000000000000000", "$1,000,000,000.00"} {
		if r := csvIn("x,v\na,5\nb,\""+cell+"\"\n", "--type", "bar"); r.code != 0 || strings.Contains(r.stderr, said) {
			t.Errorf("%s: %+v", cell, r)
		}
	}
}

// One question's answers are a file of one column, which --type likert
// draws as it draws several (t582).
func TestCSVLikertOfOneQuestion(t *testing.T) {
	r := csvIn("Easy to use\nagree\nagree\nneutral\ndisagree\n", "--type", "likert")
	if r.code != 0 || !strings.Contains(r.stderr, "likert of 1 question (Easy to use)") || !strings.Contains(r.stdout, `"data": ["Easy to use"]`) {
		t.Errorf("%+v", r)
	}
	if r := csvIn("v\n1\n2\n", "--type", "likert"); r.code != exitcode.MalformedInput.Int() || !strings.Contains(r.stderr, "no column whose cells are all answers on one scale") {
		t.Errorf("%+v", r)
	}
}

// A line up a category y axis is left as it is, and the run says which it
// is and why, not that no line is as long (t582).
func TestThinOfALineUpACategoryAxis(t *testing.T) {
	values := strings.TrimSuffix(strings.Repeat("1,", 300), ",")
	inTempDir(t, map[string]string{"flat.json": `{"xAxis":{"type":"value"},"yAxis":{"type":"category"},"series":[{"type":"line","data":[` + values + `]}]}`})
	r := chartshot("thin", "flat.json", "-n", "50")
	if r.code != 0 || !strings.Contains(r.stderr, "series[0], a line of 300 points, is left as it is: thin cuts lines along a category x axis, or of [x, y] points, and xAxis[0] has no categories\n") ||
		!strings.Contains(r.stderr, "no other line has more than 50 points: nothing cut\n") {
		t.Errorf("%+v", r)
	}
}

// Each of a page's two links is short enough to reach the server, or
// neither is printed (t582): the dark one's settings took it past.
func TestURLOfADiagramHoldsItsDarkLinkToTheLimit(t *testing.T) {
	inTempDir(t, nil)
	refused := false
	for n := 7000; n < api.MaxLink; n++ {
		if err := os.WriteFile("a.mmd", []byte("pie\n"+strings.Repeat("a", n)), 0o600); err != nil {
			t.Fatal(err)
		}
		light := chartshot("url", "a.mmd", "--html", "--no-check")
		if light.code != 0 {
			break
		}
		if r := chartshot("url", "a.mmd", "--html", "--no-check", "--dark"); r.code != 0 {
			refused = r.code == exitcode.Refused.Int() && r.stdout == "" && strings.Contains(r.stderr, "too large for a link")
			break
		}
	}
	if !refused {
		t.Error("no diagram's dark link was refused where its light one fits")
	}
}

// --dark --narrow's sheet says once what all of a pair's images are
// warned of (t582).
func TestSheetOfNarrowPairsSaysASharedWarningOnce(t *testing.T) {
	inTempDir(t, map[string]string{"w.json": strings.Replace(bars, `"yAxis":{}`, `"yAxis":{},"warn":1`, 1)})
	aCacheOfItsOwn(t)
	r := serveLimited(t).chartshot("render", "w.json", "-d", "out", "--dark", "--narrow", "360", "--sheet")
	if r.code != exitcode.Warnings.Int() {
		t.Fatalf("%+v", r)
	}
	page := read(t, "out/index.html")
	if n := strings.Count(page, `<li class="warning"><b>warning</b> <code>series[0].itemStyle.color</code>`); n != 2 || strings.Contains(page, darkSaid) {
		t.Errorf("%d warnings of two pairs, want it once each:\n%s", n, page)
	}
}

// --timeout takes no time past the longest there is: inf was one on one
// machine and less than nothing on another (t582).
func TestTimeoutIsATimeThereIs(t *testing.T) {
	for _, v := range []string{"inf", "+Inf", "nan", "1e300", "9223372037"} {
		var s seconds
		if err := s.Set(v); err == nil {
			t.Errorf("%s is taken, as %s", v, s.String())
		}
	}
	var s seconds
	if err := s.Set("9223372036"); err != nil || s <= 0 {
		t.Errorf("%v, %s", err, s.String())
	}
}

// --same-text keeps what it measured with --changed's record, so a page
// that has not changed costs no render at all (t582).
func TestSameTextUnderChangedMeasuresOnce(t *testing.T) {
	inTempDir(t, map[string]string{"wide.mmd": "flowchart LR\n a2000", "mid.mmd": "flowchart LR\n a1200"})
	aCacheOfItsOwn(t)
	srv := serveScaled(t, map[string]string{})
	run := func() (r result, asked int) {
		before := len(srv.requests())
		r = srv.chartshot(strings.Fields("render wide.mmd mid.mmd -d out --same-text --max-width 500 --changed")...)
		for _, q := range srv.requests()[before:] {
			if q.path == "/v1/diagram" {
				asked++
			}
		}
		return r, asked
	}
	if r, asked := run(); r.code != 0 || asked != 4 {
		t.Errorf("the first, each measured and drawn: %d, %+v", asked, r)
	}
	if r, asked := run(); r.code != 0 || asked != 0 || !strings.Contains(r.stderr, "every diagram is drawn at 25% of its own size, the scale wide.mmd takes") || !strings.Contains(r.stderr, "2 unchanged") {
		t.Errorf("unchanged: %d, %+v", asked, r)
	}
	if err := os.WriteFile("wide.mmd", []byte("flowchart LR\n a1000"), 0o600); err != nil {
		t.Fatal(err)
	}
	// The scale is mid.mmd's now, which is drawn again too.
	if r, asked := run(); r.code != 0 || asked != 3 {
		t.Errorf("one changed, measured, and both drawn: %d, %+v", asked, r)
	}
}
