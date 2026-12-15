package cli

import (
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/kmoneil/chartshot-cli/internal/exitcode"
	"github.com/kmoneil/chartshot-cli/internal/report"
)

// A chart's entry played (t337): render --gif writes the GIF the server
// drew, named as its input, and sends the format and --plays.
func TestRenderGIFWritesTheChartPlayed(t *testing.T) {
	inTempDir(t, map[string]string{"sales.json": bars})
	srv := serveRecorded(t, "render_gif")
	if r := srv.chartshot("render", "sales.json", "--gif", "--plays", "1", "-w", "160", "-h", "100"); r != (result{0, "sales.gif\n", ""}) {
		t.Fatalf("%+v", r)
	}
	if readString(t, "sales.gif") != string(recordedImage(t, "render_gif")) {
		t.Error("sales.gif is not the GIF the server drew")
	}
	want := `{"option":` + bars + `,"width":160,"height":100,"format":"gif","plays":1}`
	if got := srv.requests(); len(got) != 1 || got[0].body != want {
		t.Errorf("sent %+v\nwant %s", got, want)
	}
	// -o's .gif names it as --gif does.
	if r := serveRecorded(t, "render_gif").chartshot("render", "sales.json", "-o", "played.gif"); r != (result{0, "played.gif\n", ""}) {
		t.Errorf("-o played.gif: %+v", r)
	}
}

// An animated PNG's answer is image/png, which is what was asked for:
// to NAME.apng, or to -o's .png with --apng, where a viewer that plays
// none shows its first frame. --json says apng.
func TestRenderAPNGIsAPNGThatPlays(t *testing.T) {
	inTempDir(t, map[string]string{"sales.json": bars})
	srv := serveRecorded(t, "render_apng")
	if r := srv.chartshot("render", "sales.json", "--apng"); r != (result{0, "sales.apng\n", ""}) {
		t.Fatalf("--apng: %+v", r)
	}
	if body := srv.requests()[0].body; !strings.HasSuffix(body, `,"format":"apng"}`) {
		t.Errorf("sent %s", body)
	}
	r := serveRecorded(t, "render_apng").chartshot("render", "sales.json", "--apng", "-o", "sales.png", "--json")
	o := parseObject(t, "render --apng -o sales.png --json", r)
	if o.Exit != 0 || o.Error != nil || len(o.Outputs) != 1 {
		t.Fatalf("%s", r.stdout)
	}
	var out report.Output
	if err := json.Unmarshal(o.Outputs[0], &out); err != nil {
		t.Fatal(err)
	}
	if out.Path != "sales.png" || out.Format != "apng" || out.Width != 160 || out.Height != 100 {
		t.Errorf("output %+v", out)
	}
	if data := readString(t, "sales.png"); data != string(recordedImage(t, "render_apng")) || !strings.Contains(data, "acTL") {
		t.Error("sales.png is not the animated PNG the server drew")
	}
	if r := serveRecorded(t, "render_apng").chartshot("render", "sales.json", "-o", "x.apng"); r != (result{0, "x.apng\n", ""}) {
		t.Errorf("-o x.apng: %+v", r)
	}
}

// An answer in another format than the one asked for is not written:
// a still PNG where a GIF was asked, or a GIF where an animated PNG was.
func TestRenderPlayedRefusesAnotherFormat(t *testing.T) {
	inTempDir(t, map[string]string{"sales.json": bars})
	for _, c := range []struct{ flag, answer, said string }{
		{"--gif", "render_clean", "asked for GIF, and the server's answer is PNG"},
		{"--apng", "render_gif", "asked for APNG, and the server's answer is GIF"},
	} {
		r := serveRecorded(t, c.answer).chartshot("render", "sales.json", c.flag)
		if r.code != exitcode.Unavailable.Int() || !strings.Contains(r.stderr, c.said) {
			t.Errorf("%s answered by %s: %+v", c.flag, c.answer, r)
		}
	}
	if got := filesIn(t); !slices.Equal(got, []string{"sales.json"}) {
		t.Errorf("the directory holds %q", got)
	}
}

// What an animation cannot be given, and what only an animation takes,
// is said before anything is sent.
func TestPlayedMistakesSendNothing(t *testing.T) {
	inTempDir(t, map[string]string{"option.json": bars, "data.csv": "day,n\nMon,3\n"})
	srv := serveRecorded(t, "render_gif")
	for argv, want := range map[string]string{
		"render option.json --gif --svg":                      "--svg and --gif each name the format, and one image has one: give one",
		"render option.json --gif -o x.png":                   "--gif asks for a GIF, and `-o x.png` names a PNG: leave out --gif, or name the file .gif",
		"render option.json --apng -o x.gif":                  "--apng asks for an animated PNG, and `-o x.gif` names a GIF: leave out --apng, or name the file .apng",
		"render option.json --plays 1":                        "--plays is how many times an animation plays, and a PNG is drawn here: draw a .gif or an .apng",
		"render option.json --plays 1 -o x.svg":               "--plays is how many times an animation plays, and an SVG is drawn here",
		"render option.json --gif --plays 101":                "option `--plays` does not take \"101\": want a whole number from 1 to 100, or 0 to play it forever",
		"render option.json --gif --plays -1":                 "want a whole number from 1 to 100, or 0 to play it forever",
		"render option.json --gif --dpi 300":                  "--dpi is how fine a PNG prints, and a GIF plays on a screen: --dpr 2 makes it sharp on a high-density one",
		"render option.json -o x.apng --dpi 300":              "--dpi is how fine a PNG prints, and an animated PNG plays on a screen",
		"render option.json --gif --crop 0,0,10,10 -o x.gif":  "--crop cuts a region of a PNG's pixels: draw a .png",
		"render option.json --apng --crop 0,0,10,10 -o x.png": "--crop cuts a region of a PNG's pixels: draw a .png",
		"render option.json --gif --grey":                     "--grey writes a PNG's greys beside it, and a GIF is drawn here: draw a .png",
		"render option.json --apng --txt":                     "--apng and --txt each name the format",
		"url option.json --plays 2":                           "--plays is how many times an animation plays, and a PNG is drawn here: give --gif or --apng",
		"url option.json --svg --plays 2":                     "--plays is how many times an animation plays, and an SVG is drawn here: give --gif or --apng",
		"url option.json --gif --apng":                        "--svg, --gif, --apng, --txt and --ansi each name the format, and one link has one: give one",
		"validate option.json --gif --apng":                   "--gif and --apng each name the format it is checked as: give one",
		"csv data.csv --plays 1":                              "--plays is of a drawing, and csv writes the option here: name -o's file .png, .svg or .gif, or give --txt",
		"thin option.json -o x.gif":                           "-o x.gif names an image, and thin writes the option, which is JSON: render draws it",
	} {
		r := srv.chartshot(strings.Fields(argv)...)
		if r.code != exitUsage || r.stdout != "" || !strings.Contains(r.stderr, want) {
			t.Errorf("%s: %+v\nwant stderr holding %q", argv, r, want)
		}
	}
	if sent := srv.requests(); len(sent) != 0 {
		t.Errorf("sent %+v", sent)
	}
}

// A body's plays is read as its format is, and a flag wins over it.
func TestABodyCarriesPlays(t *testing.T) {
	inTempDir(t, map[string]string{
		"body.json": `{"option":` + bars + `,"format":"gif","plays":2}`,
		"bad.json":  `{"option":` + bars + `,"plays":"twice"}`,
	})
	srv := serveRecorded(t, "validate_gif")
	if r := srv.chartshot("url", "body.json", "--no-check"); r.code != 0 || !strings.Contains(r.stdout, "/v1/chart.gif?w=600&h=400&plays=2&c=") {
		t.Errorf("url of a body with plays: %+v", r)
	}
	if r := srv.chartshot("url", "body.json", "--no-check", "--plays", "0"); r.code != 0 || !strings.Contains(r.stdout, "&plays=0&c=") {
		t.Errorf("--plays 0 over the body's 2: %+v", r)
	}
	srv.chartshot("validate", "body.json")
	if got := srv.requests(); len(got) != 1 || !strings.HasSuffix(got[0].body, `,"format":"gif","plays":2}`) {
		t.Errorf("validate sent %+v", got)
	}
	r := srv.chartshot("render", "bad.json")
	if r.code != exitcode.MalformedInput.Int() || !strings.Contains(r.stderr, "bad.json's plays is a whole number of times, 0 to 100, and was \"twice\"") {
		t.Errorf("a body's plays not a number: %+v", r)
	}
}

// validate --gif checks as the GIF is drawn, and says the server's
// warning of one on a transparent ground; url --gif checks the same and
// prints the GIF's link.
func TestValidateAndURLCheckThePlayedChart(t *testing.T) {
	inTempDir(t, map[string]string{"option.json": bars})
	srv := serveRecorded(t, "validate_gif")
	r := srv.chartshot("validate", "option.json", "--gif", "-w", "160", "-h", "100", "--bg", "transparent")
	want := "warning: a GIF has no partial transparency, so on a transparent ground its soft edges are cut hard; an animated PNG keeps them soft (W2005)\n" + warningsHint
	if r != (result{exitcode.Warnings.Int(), "ok, 1 warning\n", want}) {
		t.Errorf("validate --gif:\n%+v\nwant stderr %q", r, want)
	}
	if body := srv.requests()[0].body; !strings.HasSuffix(body, `"format":"gif","background":"transparent"}`) {
		t.Errorf("validate sent %s", body)
	}
	srv = serveRecorded(t, "validate_clean")
	r = srv.chartshot("url", "option.json", "--apng", "--plays", "1", "--html", "--alt", "Sales")
	link := srv.url + "/v1/chart.apng?w=600&h=400&plays=1&c="
	if r.code != 0 || !strings.HasPrefix(r.stdout, `<img src="`+strings.ReplaceAll(link, "&", "&amp;")) || !strings.HasSuffix(r.stdout, `" width="600" height="400" alt="Sales">`+"\n") {
		t.Errorf("url --apng --html: %+v", r)
	}
	if body := srv.requests()[0].body; !strings.HasSuffix(body, `,"format":"apng","plays":1}`) {
		t.Errorf("url checked %s", body)
	}
}

// A frame is held to a quarter of a still's pixels: past it, the
// server's words name both, and the hint is an animation's, with no
// --dpi or SVG for print in it.
func TestAnAnimationTooLargeSaysSo(t *testing.T) {
	inTempDir(t, map[string]string{"option.json": bars})
	r := serveRecorded(t, "canvas_too_large_animated").chartshot("render", "option.json", "--gif", "-w", "1300", "-h", "900")
	if r.code != exitcode.Refused.Int() ||
		!strings.Contains(r.stderr, "the animation would be 1300 by 900 pixels a frame; this plan animates up to 1 million a frame, and draws a still PNG or SVG up to 4 million (canvas_too_large)\n") ||
		!strings.Contains(r.stderr, "\ndraw it smaller (-w and -h) or at a lower --dpr, or as a still PNG or SVG\n") {
		t.Errorf("render --gif too large: %+v", r)
	}
	r = serveRecorded(t, "canvas_too_large_animated").chartshot("validate", "option.json", "--apng", "-w", "1300", "-h", "900")
	if r.code != exitcode.Refused.Int() || !strings.Contains(r.stderr, "\ndraw it smaller (-w and -h) or at a lower --dpr, or as a still PNG or SVG\n") {
		t.Errorf("validate --apng too large: %+v", r)
	}
	// A still's keeps its own.
	r = serveRecorded(t, "canvas_too_large").chartshot("render", "option.json", "-w", "4000", "-h", "4000")
	if !strings.Contains(r.stderr, "\n"+hints["canvas_too_large"]+"\n") {
		t.Errorf("a still too large: %+v", r)
	}
}

// csv draws the chart played where -o names a .gif, with --plays.
func TestCSVDrawsTheChartPlayed(t *testing.T) {
	inTempDir(t, map[string]string{"data.csv": "day,n\nMon,3\nTue,1\nWed,2\n"})
	srv := serveRecorded(t, "render_gif")
	if r := srv.chartshot("csv", "data.csv", "-o", "days.gif", "--plays", "1"); r.code != 0 || r.stdout != "days.gif\n" {
		t.Fatalf("%+v", r)
	}
	var sent struct {
		Format string `json:"format"`
		Plays  *int   `json:"plays"`
	}
	if err := json.Unmarshal([]byte(srv.requests()[0].body), &sent); err != nil || sent.Format != "gif" || sent.Plays == nil || *sent.Plays != 1 {
		t.Errorf("sent %s", srv.requests()[0].body)
	}
	if readString(t, "days.gif") != string(recordedImage(t, "render_gif")) {
		t.Error("days.gif is not the GIF the server drew")
	}
}

// A sheet shows a GIF on two grounds where its corner lets the page
// show through, as it does a PNG.
func TestTransparentReadsAGIFsCorner(t *testing.T) {
	inTempDir(t, nil)
	if err := os.WriteFile("drawn.gif", recordedImage(t, "render_gif"), 0o644); err != nil {
		t.Fatal(err)
	}
	if transparent("drawn.gif") {
		t.Error("the recorded GIF, on the default ground, is read as transparent")
	}
	// The smallest GIF of one transparent pixel.
	clear := []byte("GIF89a\x01\x00\x01\x00\x80\x00\x00\x00\x00\x00\xff\xff\xff!\xf9\x04\x01\x00\x00\x00\x00,\x00\x00\x00\x00\x01\x00\x01\x00\x00\x02\x02D\x01\x00;")
	if err := os.WriteFile("clear.gif", clear, 0o644); err != nil {
		t.Fatal(err)
	}
	if !transparent("clear.gif") {
		t.Error("a GIF of one transparent pixel is read as opaque")
	}
}
