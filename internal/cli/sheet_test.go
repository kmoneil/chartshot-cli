package cli

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/kmoneil/chartshot-cli/internal/exitcode"
	"github.com/kmoneil/chartshot-cli/internal/report"
)

// --sheet writes a page of every input of the run: its image, linked by
// its name, its input, and its warnings or why it was not drawn (t72).
func TestSheetShowsEachInputWithItsWarnings(t *testing.T) {
	warned := strings.Replace(bars, `"yAxis":{}`, `"yAxis":{},"warn":1`, 1)
	inTempDir(t, map[string]string{"a.json": bars, "a&b #1.json": warned, "bad.json": "{"})
	aCacheOfItsOwn(t)
	srv := serveLimited(t)
	r := srv.chartshot("render", "a.json", "a&b #1.json", "bad.json", "-d", "out", "--sheet")
	if r.code != exitcode.MalformedInput.Int() || r.stdout != native("out/a.png\nout/a&b #1.png\nout/index.html\n") {
		t.Fatalf("%+v", r)
	}
	page := read(t, "out/index.html")
	for _, part := range []string{
		"<!doctype html>\n" + sheetMark,
		`<title>out: 3 charts</title>`,
		"drew 2 of 3, 1 with warnings; 1 failed: bad.json",
		`<img src="./a.png" alt="the chart drawn from a.json" width="160" height="100">`,
		// Escaped as a path and as HTML, so the name is a link to the file.
		`<img src="./a&amp;b%20%231.png" alt="the chart drawn from a&amp;b #1.json"`,
		`<li class="warning"><b>warning</b> <code>series[0].itemStyle.color</code>: &#39;#zz&#39; is not a recognised colour</li>`,
		`<figure class="failed">`,
		`<li class="error"><b>The option is not JSON</b>: bad.json, line 1, column 2`,
	} {
		if !strings.Contains(page, part) {
			t.Errorf("the sheet lacks %q:\n%s", part, page)
		}
	}
	// Nothing on it is fetched but the images beside it.
	if strings.Contains(page, "http") {
		t.Errorf("the sheet names a URL:\n%s", page)
	}
	o := parseObject(t, "--json", srv.chartshot("render", "a.json", "-d", "out", "--sheet", "--json"))
	if !strings.Contains(o.raw, `"sheet":`+jsonString(native("out/index.html"))) {
		t.Errorf("--json: %s", o.raw)
	}
}

// Under --dark an input's two images are one tile: the light one on the
// light ground and the dark one on the dark, where each was put on both
// and a light tile's text was all but gone on the dark (t173). Under
// --html, whose tags stdout is, the sheet's path is on stderr.
func TestSheetShowsADarkPairEachOnItsGround(t *testing.T) {
	warned := strings.Replace(bars, `"yAxis":{}`, `"yAxis":{},"warn":1`, 1)
	inTempDir(t, map[string]string{"a.json": bars, "w.json": warned})
	aCacheOfItsOwn(t)
	srv := serveLimited(t)
	r := srv.chartshot("render", "a.json", "w.json", "-d", "out", "--dark", "--sheet")
	if r.code != exitcode.Warnings.Int() || r.stdout != native("out/a.png\nout/a-dark.png\nout/w.png\nout/w-dark.png\nout/index.html\n") {
		t.Fatalf("%+v", r)
	}
	page := read(t, "out/index.html")
	for _, part := range []string{
		`<title>out: 2 charts</title>`,
		`<div class="ground light"><a href="./a.png"><img src="./a.png"`,
		`<div class="ground dark"><a href="./a-dark.png"><img src="./a-dark.png"`,
		`<span class="name">a.json</span> <a href="./a.png">a.png</a> <a href="./a-dark.png">a-dark.png</a>`,
	} {
		if !strings.Contains(page, part) {
			t.Errorf("the sheet lacks %q:\n%s", part, page)
		}
	}
	if strings.Contains(page, `ground dark"><a href="./a.png"`) || strings.Contains(page, `ground light"><a href="./a-dark.png"`) || strings.Count(page, `<figure class="pair">`) != 2 {
		t.Errorf("each image on its own ground, a pair a tile:\n%s", page)
	}
	// The warning both images have is said once, of neither.
	if n := strings.Count(page, `<li class="warning"><b>warning</b> <code>series[0].itemStyle.color</code>`); n != 1 {
		t.Errorf("the shared warning %d times:\n%s", n, page)
	}

	r = srv.chartshot("render", "a.json", "-d", "out2", "--dark", "--html", "--sheet")
	if r.code != 0 || !strings.HasPrefix(r.stdout, "<picture>") || strings.Contains(r.stdout, "index.html") ||
		!strings.Contains(r.stderr, "chartshot render: the sheet is "+native("out2/index.html")+"\n") {
		t.Errorf("--html: %+v", r)
	}
	if _, err := os.Stat("out2/index.html"); err != nil {
		t.Error(err)
	}
}

// A pair's warnings are said once where both images have them, and of
// its theme where one has; an error is of its theme; and the pair is
// redrawn where either image was.
func TestSheetPairSaysWhichImageEachWarningIsOf(t *testing.T) {
	w := func(path string) report.Warning {
		return report.Warning{Severity: "warning", Path: path, Message: path + " is wrong"}
	}
	light := report.Input{Input: "a.json", Output: "out/a.png", Result: report.ResultUnchanged, Warnings: []report.Warning{w("both"), w("light only")}}
	darkBoth := w("both")
	darkBoth.Message = darkSaid + darkBoth.Message
	dark := report.Input{Input: "a.json", Result: report.ResultFailed, Warnings: []report.Warning{w("dark only"), darkBoth},
		Error: &report.Error{Title: "The server refused it", Detail: "too dark"}}
	got := pairTile(light, dark, report.Report{}, report.Report{}, true)
	var said []string
	for _, x := range got.Warnings {
		said = append(said, x.Path+"/"+x.Theme)
	}
	if strings.Join(said, " ") != "both/ light only/light dark only/dark" {
		t.Errorf("warnings: %v", said)
	}
	if len(got.Errors) != 1 || got.Errors[0].Theme != "dark" || len(got.Shots) != 1 || got.Shots[0].Ground != "light" || got.Mark != "unchanged" {
		t.Errorf("%+v", got)
	}
	dark.Result, dark.Output, dark.Error = report.ResultDrawn, "out/a-dark.png", nil
	if got := pairTile(light, dark, report.Report{}, report.Report{}, true); got.Mark != "redrawn" || !got.Pair() || got.Shots[1].Href != "./a-dark.png" {
		t.Errorf("redrawn: %+v", got)
	}
}

// --sheet needs -d, and writes over no index.html but its own: what is
// wrong is said before anything is sent.
func TestSheetWritesOverOnlyItsOwnPage(t *testing.T) {
	inTempDir(t, map[string]string{"a.json": bars, "out/index.html": "<p>mine</p>\n"})
	aCacheOfItsOwn(t)
	srv := serveLimited(t)
	if r := srv.chartshot("render", "a.json", "--sheet"); r.code != exitcode.Usage.Int() || !strings.Contains(r.stderr, "--sheet writes index.html beside the images: give -d DIR") {
		t.Errorf("no -d: %+v", r)
	}
	r := srv.chartshot("render", "a.json", "-d", "out", "--sheet")
	if r.code != exitcode.Usage.Int() || !strings.Contains(r.stderr, "one is there that chartshot did not write") {
		t.Errorf("someone's page: %+v", r)
	}
	if charts, _, caps := srv.counts(); charts+caps != 0 || read(t, "out/index.html") != "<p>mine</p>\n" {
		t.Errorf("%d drawn, %d capabilities; the page is now %q", charts, caps, read(t, "out/index.html"))
	}
	if err := os.Remove("out/index.html"); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if r := srv.chartshot("render", "a.json", "-d", "out", "--sheet"); r.code != 0 {
			t.Errorf("its own: %+v", r)
		}
	}
}

// A sheet that cannot be written is said in text as in --json, and when
// an input failed too, both are said (t95).
func TestAnUnwritableSheetIsSaid(t *testing.T) {
	if runtime.GOOS == "windows" || os.Getuid() == 0 {
		t.Skip("a directory of mode 555 is written to here")
	}
	inTempDir(t, map[string]string{"a.json": bars, "b.json": bars, "bad.json": "{", "out/a.png": "a", "out/b.png": "b"})
	old := time.Now().Add(-time.Hour)
	for _, in := range []string{"a.json", "b.json", "bad.json"} {
		if err := os.Chtimes(in, old, old); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Chmod("out", 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod("out", 0o755) })
	aCacheOfItsOwn(t)
	srv := serveLimited(t)
	sheetFailed := "chartshot render: The sheet could not be written: " + filepath.Join("out", "index.html") + " could not be written: "
	r := srv.chartshot("render", "a.json", "b.json", "-d", "out", "--changed", "--sheet")
	// The record of what drew them cannot be written either, and is said.
	if r.code != exitcode.File.Int() || !strings.HasPrefix(r.stderr, sheetFailed) || !strings.Contains(r.stderr, "chartshot render: drew 0 of 2; 2 unchanged by file time, with no record yet of what drew them\n") ||
		!strings.Contains(r.stderr, "the record of what drew each image could not be written, so the next --changed goes by file time: "+filepath.Join("out", ".chartshot-drawn.json")+": ") {
		t.Errorf("%+v", r)
	}
	r = srv.chartshot("render", "a.json", "bad.json", "-d", "out", "--changed", "--sheet")
	if r.code != exitcode.MalformedInput.Int() || !strings.Contains(r.stderr, "chartshot render bad.json: ") || !strings.Contains(r.stderr, "\n"+sheetFailed) {
		t.Errorf("%+v", r)
	}
}

// With --changed, the sheet still shows each input, the ones drawn again
// marked, and says the others' warnings were not asked for; each image
// at its size, read off the file where it was not drawn (t353).
func TestSheetMarksWhatChangedDrewAgain(t *testing.T) {
	inTempDir(t, map[string]string{"a.json": bars, "b.json": bars})
	aCacheOfItsOwn(t)
	srv := serveLimited(t)
	srv.chartshot("render", "a.json", "b.json", "-d", "out")
	earlier := time.Now().Add(-time.Hour)
	if err := os.Chtimes("out/a.png", earlier, earlier); err != nil {
		t.Fatal(err)
	}
	if r := srv.chartshot("render", "a.json", "b.json", "-d", "out", "--changed", "--sheet"); r.code != 0 {
		t.Fatalf("%+v", r)
	}
	page := read(t, "out/index.html")
	_, figures, _ := strings.Cut(page, "<figure>")
	a, b, _ := strings.Cut(figures, "<figure>")
	if !strings.Contains(a, `<span class="mark redrawn">redrawn</span>`) ||
		!strings.Contains(b, `<span class="mark unchanged">unchanged</span>`) ||
		!strings.Contains(b, `<img src="./b.png" alt="the chart drawn from b.json" width="160" height="100">`) ||
		!strings.Contains(b, "its warnings are not known here") {
		t.Errorf("%s", page)
	}
}

// A chart is shown on a light and a dark ground when what is behind it
// shows through: a PNG by its corner, an SVG by whether it has an opaque
// background of its own size.
func TestTransparentIsToldByTheImage(t *testing.T) {
	dir := t.TempDir()
	write := func(name string, data []byte) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, data, 0o644); err != nil {
			t.Fatal(err)
		}
		return path
	}
	pngOf := func(corner color.NRGBA) []byte {
		img := image.NewNRGBA(image.Rect(0, 0, 4, 4))
		for i := range img.Pix {
			img.Pix[i] = 255
		}
		img.SetNRGBA(0, 0, corner)
		var b bytes.Buffer
		if err := png.Encode(&b, img); err != nil {
			t.Fatal(err)
		}
		return b.Bytes()
	}
	const open = `<svg xmlns="http://www.w3.org/2000/svg" width="160" height="100" viewBox="0 0 160 100">`
	for name, want := range map[string]bool{
		write("white.png", pngOf(color.NRGBA{255, 255, 255, 255})):                                           false,
		write("clear.png", pngOf(color.NRGBA{0, 0, 0, 0})):                                                   true,
		write("dark.svg", []byte(open+`<defs></defs><rect width="160" height="100" fill="#100c2a"/></svg>`)): false,
		write("none.svg", []byte(open+`<polyline points="0 0 1 1"/></svg>`)):                                 true,
		write("rgba.svg", []byte(open+`<rect width="160" height="100" fill="rgba(0,0,0,0.000)"/></svg>`)):    true,
		write("small.svg", []byte(open+`<rect width="16" height="10" fill="#100c2a"/></svg>`)):               true,
		filepath.Join(dir, "missing.png"):                                                                    true,
	} {
		if got := transparent(name); got != want {
			t.Errorf("%s: transparent %t", filepath.Base(name), got)
		}
	}
}

func read(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
