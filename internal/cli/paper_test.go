package cli

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/png"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/kmoneil/chartshot-cli/internal/api"
)

// -w and -h take a length on paper, at 96 pixels to the inch: 89 mm is
// a journal's column, 336 px however it is written (t283).
func TestALengthOnPaperIsItsPixels(t *testing.T) {
	for in, want := range map[string]struct {
		px     int
		length string
	}{
		"600": {600, ""}, "600px": {600, ""}, "89mm": {336, "89mm"}, "8.9cm": {336, "8.9cm"},
		"3.5in": {336, "3.5in"}, "252pt": {336, "252pt"}, " 89 MM ": {336, "89mm"},
	} {
		px, length, ok := pixelsOf(in)
		if !ok || px != want.px || length != want.length {
			t.Errorf("%q: %d %q %v, want %d %q", in, px, length, ok, want.px, want.length)
		}
	}
	for _, in := range []string{"0mm", "-3in", "3.5x", "mm", "1e400mm", "NaNin"} {
		if _, _, ok := pixelsOf(in); ok {
			t.Errorf("%q is no length", in)
		}
	}
}

// physOf is the dots per metre a PNG's pHYs chunks say, one a chunk.
func physOf(t *testing.T, b []byte) []uint32 {
	t.Helper()
	var said []uint32
	for at := 8; at+12 <= len(b); {
		n := int(binary.BigEndian.Uint32(b[at:]))
		if string(b[at+4:at+8]) == "pHYs" {
			said = append(said, binary.BigEndian.Uint32(b[at+8:]))
		}
		at += 12 + n
	}
	return said
}

// withDPI writes a pHYs chunk, one, in place of any there was, and the
// PNG still reads.
func TestWithDPIWritesThePNGsDotsToTheInch(t *testing.T) {
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 4, 3))); err != nil {
		t.Fatal(err)
	}
	once := withDPI(b.Bytes(), 288)
	twice := withDPI(once, 192)
	if got := physOf(t, once); !slices.Equal(got, []uint32{11339}) {
		t.Errorf("288 dpi is 11339 dots a metre: %v", got)
	}
	if got := physOf(t, twice); !slices.Equal(got, []uint32{7559}) {
		t.Errorf("one pHYs, the last asked: %v", got)
	}
	if _, err := png.Decode(bytes.NewReader(twice)); err != nil {
		t.Error(err)
	}
	if got := withDPI([]byte("not a png"), 96); string(got) != "not a png" {
		t.Errorf("what is not a PNG is as it was: %q", got)
	}
}

// An SVG drawn at a length carries it, the other side in its unit; its
// viewBox its own pixels; a child's width as it was.
func TestSVGOnPaperCarriesTheLengthAsked(t *testing.T) {
	svg := []byte(`<?xml version="1.0"?><svg xmlns="http://www.w3.org/2000/svg" width="336" height="400" viewBox="0 0 336 400"><rect width="5" height="6"/></svg>`)
	got := string(svgOnPaper(svg, [2]string{"89mm", ""}, 336, 400))
	if !strings.Contains(got, `<svg xmlns="http://www.w3.org/2000/svg" width="89mm" height="105.83mm" viewBox="0 0 336 400"><rect width="5" height="6"/>`) {
		t.Errorf("%s", got)
	}
	got = string(svgOnPaper([]byte(`<svg width="300" height="252">`), [2]string{"", "2.625in"}, 300, 252))
	if got != `<svg width="3.13in" height="2.625in" viewBox="0 0 300 252">` {
		t.Errorf("a height in inches, the width in them too, a viewBox written: %s", got)
	}
	if got := string(svgOnPaper(svg, [2]string{}, 336, 400)); got != string(svg) {
		t.Errorf("in pixels, as it was: %s", got)
	}
}

// render -w 89mm --dpi 192 sends 336 pixels at a ratio of 2 and writes
// 192 in the PNG; at a length alone, 96 to a pixel of the ratio; an
// SVG at a length carries it. --dpi past the server's ratio of 3, with
// --dpr, or for an SVG or text is refused before anything is sent.
func TestRenderDrawsForPrint(t *testing.T) {
	inTempDir(t, map[string]string{"sales.json": bars})
	srv := serveRecorded(t, "render_clean")
	if r := srv.chartshot("render", "sales.json", "-w", "89mm", "-h", "2.5in", "--dpi", "192", "-o", "a.png"); r.code != 0 {
		t.Fatalf("%+v", r)
	}
	sent := slices.DeleteFunc(srv.requests(), func(r sentRequest) bool { return r.path != "/v1/chart" })
	if len(sent) != 1 || !strings.Contains(sent[0].body, `"width":336,"height":240,"pixelRatio":2,`) {
		t.Errorf("sent %+v", sent)
	}
	written, _ := os.ReadFile("a.png")
	if got := physOf(t, written); !slices.Equal(got, []uint32{7559}) {
		t.Errorf("192 dpi written in the PNG: %v", got)
	}
	if r := srv.chartshot("render", "sales.json", "-w", "89mm", "-o", "b.png"); r.code != 0 {
		t.Fatalf("%+v", r)
	}
	written, _ = os.ReadFile("b.png")
	if got := physOf(t, written); len(got) != 1 || got[0] != 3780 {
		t.Errorf("at a length, 96 dpi at the ratio of 1 drawn: %v", got)
	}
	if r := srv.chartshot("render", "sales.json", "-o", "c.png"); r.code != 0 {
		t.Fatalf("%+v", r)
	}
	written, _ = os.ReadFile("c.png")
	if got := physOf(t, written); len(got) != 0 {
		t.Errorf("in pixels, nothing said, as the server's: %v", got)
	}

	srv = serveRecorded(t, "render_svg")
	if r := srv.chartshot("render", "sales.json", "-w", "89mm", "-o", "a.svg"); r.code != 0 {
		t.Fatalf("%+v", r)
	}
	if svg, _ := os.ReadFile("a.svg"); !bytes.Contains(svg, []byte(` width="89mm" height="`)) {
		t.Errorf("the SVG at 89 mm: %.200s", svg)
	}

	for argv, want := range map[string]string{
		"render sales.json --dpi 800":          "option `--dpi` does not take \"800\": it is a pixel ratio of 8.333, and the server draws at 8 at most, 768 dpi: draw an SVG (-o NAME.svg), which prints sharp at any size",
		"render sales.json --dpi 288 --dpr 2":  "--dpi and --dpr both set the pixel ratio: give one (--dpi 288 is --dpr 3)",
		"render sales.json --dpi 192 -o x.svg": "--dpi is how fine a PNG is, and an SVG is drawn here",
		"render sales.json --dpi 192 --txt":    "--dpi is how fine a PNG is, and text is drawn here",
		"render sales.json -w 3.5x":            "want pixels, 600, or a length on paper: 89mm, 8.9cm, 3.5in or 252pt",
		"csv - --dpi 192":                      "--dpi is of a drawing, and csv writes the option here",
	} {
		if r := srv.chartshot(strings.Fields(argv)...); r.code != exitUsage || !strings.Contains(r.stderr, want) {
			t.Errorf("%s: %+v\nwant stderr holding %q", argv, r, want)
		}
	}
}

// A diagram given a page is written to print at the size said of it
// (t491): a PNG by its dots to the inch, whatever --dpi drew it at, and
// an SVG by its width and height. Without a page it says --dpi's alone.
func TestADiagramOnAPagePrintsAtTheSizeSaid(t *testing.T) {
	half := api.Printed{Width: 180, Height: 90, Percent: 50}
	d := destination{dpi: 192}.onPage(half, 480)
	if got := d.pngDPI(2); got != 384 {
		t.Errorf("960 pixels over 2.5 in: %v dots to the inch", got)
	}
	if got := (destination{}).onPage(half, 480).pngDPI(1); got != 192 {
		t.Errorf("480 pixels over 2.5 in: %v dots to the inch", got)
	}
	if got := (destination{dpi: 192}).pngDPI(2); got != 192 {
		t.Errorf("no page: %v", got)
	}
	if got := string(svgOnPaper([]byte(`<svg width="480" height="240">`), d.paper, 480, 240)); got != `<svg width="180pt" height="90pt" viewBox="0 0 480 240">` {
		t.Errorf("an SVG: %s", got)
	}
	// A size of nothing leaves the file as it was.
	if got := (destination{dpi: 192}).onPage(api.Printed{}, 480); got.pngDPI(2) != 192 || got.paper != [2]string{} {
		t.Errorf("nothing printed: %+v", got)
	}

	inTempDir(t, map[string]string{"flow.mmd": chainDiagram})
	srv := serveRecorded(t, "diagram_page")
	if r := srv.chartshot("render", "flow.mmd", "--page", "a4-landscape"); r.code != 0 {
		t.Fatalf("%+v", r)
	}
	written, _ := os.ReadFile("flow.png")
	// 476 pixels printed 357 pt wide, its own size: 96 to the inch.
	if got := physOf(t, written); !slices.Equal(got, []uint32{3780}) {
		t.Errorf("written in the PNG: %v", got)
	}
}
