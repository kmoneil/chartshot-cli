package cli

import (
	"bytes"
	"image"
	"image/png"
	"strings"
	"testing"
)

// --crop writes a region of the PNG the server drew, cut on this machine:
// its pixels are the image's own, and the report's size is the region's
// (t257).
func TestRenderCropWritesARegionOfTheImage(t *testing.T) {
	inTempDir(t, map[string]string{"option.json": bars})
	whole, err := png.Decode(bytes.NewReader(recordedImage(t, "render_clean")))
	if err != nil {
		t.Fatal(err)
	}
	full := whole.Bounds()
	srv := serveRecorded(t, "render_clean")
	r := srv.chartshot("render", "option.json", "-o", "corner.png", "--crop", "20,10,60,40", "--json")
	if r.code != 0 || !strings.Contains(r.stdout, `"path":"corner.png","format":"png"`) || !strings.Contains(r.stdout, `"width":60,"height":40`) {
		t.Fatalf("%+v", r)
	}
	if body := srv.requests()[0].body; strings.Contains(body, "crop") {
		t.Errorf("the crop was sent: %s", body)
	}
	got, err := png.Decode(strings.NewReader(readString(t, "corner.png")))
	if err != nil {
		t.Fatal(err)
	}
	if got.Bounds().Dx() != 60 || got.Bounds().Dy() != 40 {
		t.Fatalf("corner.png is %v", got.Bounds())
	}
	for _, p := range []image.Point{{0, 0}, {59, 39}, {30, 20}} {
		wr, wg, wb, wa := whole.At(full.Min.X+20+p.X, full.Min.Y+10+p.Y).RGBA()
		gr, gg, gb, ga := got.At(got.Bounds().Min.X+p.X, got.Bounds().Min.Y+p.Y).RGBA()
		if wr != gr || wg != gg || wb != gb || wa != ga {
			t.Errorf("the pixel at %v is not the image's at %v", p, p.Add(image.Pt(20, 10)))
		}
	}
	// A box past an edge ends at it.
	if r := serveRecorded(t, "render_clean").chartshot("render", "option.json", "-o", "edge.png", "--crop", "100,50,500,500"); r.code != 0 {
		t.Fatalf("past the edge: %+v", r)
	}
	edge, err := png.Decode(strings.NewReader(readString(t, "edge.png")))
	if err != nil || edge.Bounds().Dx() != full.Dx()-100 || edge.Bounds().Dy() != full.Dy()-50 {
		t.Errorf("edge.png is %v of %v: %v", edge.Bounds(), full, err)
	}
}

func TestRenderCropMistakes(t *testing.T) {
	inTempDir(t, map[string]string{"option.json": bars, "other.json": bars})
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"option.json", "-o", "a.png", "--crop", "900,0,10,10"}, "and --crop 900,0,10,10 lies outside it"},
		{[]string{"option.json", "-o", "a.png", "--crop", "1,2,3"}, "want X,Y,W,H, four numbers, as 300,0,300,120"},
		{[]string{"option.json", "-o", "a.png", "--crop", "0,0,0,10"}, "want a width and a height past 0"},
		{[]string{"option.json", "-o", "a.svg", "--crop", "0,0,10,10"}, "--crop cuts a region of a PNG's pixels: draw a .png"},
		{[]string{"option.json", "--txt", "--crop", "0,0,10,10"}, "--crop cuts a region of a PNG's pixels: draw a .png"},
		{[]string{"option.json", "other.json", "--crop", "0,0,10,10"}, "--crop cuts a region of one image, to look at it closely: draw one FILE, with -o"},
		{[]string{"option.json", "--dark", "--crop", "0,0,10,10"}, "--crop cuts a region of one image, and --dark draws two: --theme dark draws the dark one alone"},
	} {
		r := serveRecorded(t, "render_clean").chartshot(append([]string{"render"}, c.args...)...)
		if r.code != exitUsage || r.stdout != "" || !strings.Contains(r.stderr, c.want) {
			t.Errorf("%q: exit %d, stderr %q; want %q", c.args, r.code, r.stderr, c.want)
		}
	}
	if got := filesIn(t); len(got) != 2 {
		t.Errorf("the directory holds %q: a crop that failed wrote a file", got)
	}
}
