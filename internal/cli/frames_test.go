package cli

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/gif"
	"image/png"
	"slices"
	"strings"
	"testing"
)

// --frames writes some of a GIF's frames to NAME-frames.png beside it,
// made here from the GIF drawn (t495): the first, the last and those
// evenly between, in rows, stderr saying which. stdout and --json name
// both files. It is a GIF's: a PNG, `-o -` and a count out of range are
// refused.
func TestRenderWritesAGIFsFrames(t *testing.T) {
	inTempDir(t, map[string]string{"sales.json": bars})
	srv := serveRecorded(t, "render_gif")
	r := srv.chartshot("render", "sales.json", "--gif", "--frames", "4")
	if r.code != 0 || r.stdout != "sales.gif\nsales-frames.png\n" || !strings.HasPrefix(r.stderr, "sales-frames.png: frames 1, ") || !strings.HasSuffix(r.stderr, ", in rows from the top left\n") {
		t.Fatalf("%+v", r)
	}
	g, err := gif.DecodeAll(bytes.NewReader(recordedImage(t, "render_gif")))
	if err != nil {
		t.Fatal(err)
	}
	wide, high := g.Config.Width, g.Config.Height
	sheet := pngIn(t, "sales-frames.png")
	if got, want := sheet.Bounds(), image.Rect(0, 0, 2*wide+framesGap, 2*high+framesGap); got != want {
		t.Fatalf("the sheet is %v, want %v", got, want)
	}
	// Grey between the frames, and the last frame not the first.
	if got := color.NRGBAModel.Convert(sheet.At(wide+framesGap/2, high/2)); got != (color.NRGBA{R: 128, G: 128, B: 128, A: 255}) {
		t.Errorf("between frames: %v", got)
	}
	differ := false
	for y := 0; y < high && !differ; y++ {
		for x := range wide {
			if sheet.At(x, y) != sheet.At(wide+framesGap+x, high+framesGap+y) {
				differ = true
				break
			}
		}
	}
	if !differ {
		t.Error("the first frame and the last are alike")
	}

	r = srv.chartshot("render", "sales.json", "--gif", "--frames", "2", "--json")
	var got struct {
		Outputs []struct {
			Path, Format  string
			Width, Height int
		}
	}
	if err := json.Unmarshal([]byte(r.stdout), &got); err != nil || len(got.Outputs) != 2 || got.Outputs[1].Path != "sales-frames.png" ||
		got.Outputs[1].Format != "png" || got.Outputs[1].Width != 2*wide+framesGap || got.Outputs[1].Height != high {
		t.Errorf("--json: %s", r.stdout)
	}
	for argv, want := range map[string]string{
		"--gif --frames 1":      "--frames takes a count of frames, 2 to 12, and was given 1",
		"--gif --frames 13":     "--frames takes a count of frames, 2 to 12, and was given 13",
		"--frames 4":            "--frames writes some of a GIF's frames beside it, and a PNG is drawn here: draw a .gif",
		"--gif --frames 4 -o -": "--frames writes NAME-frames.png beside the GIF, and `-o -` writes the GIF to stdout: name a file",
		"--apng --frames 4":     "--frames writes some of a GIF's frames beside it, and an animated PNG is drawn here: draw a .gif",
	} {
		if r := srv.chartshot(append([]string{"render", "sales.json"}, strings.Fields(argv)...)...); r.code != 1 || !strings.Contains(r.stderr, want) {
			t.Errorf("%s: %+v", argv, r)
		}
	}
}

// The frames picked are the first, the last and those evenly between,
// each once; a frame is what changed, drawn over those before it, and
// one that asks to be cleared or undone is; and a GIF too large for its
// frames to be laid out is refused with the count that fits.
func TestFramesArePickedAndDrawnOver(t *testing.T) {
	for _, c := range []struct {
		total, count int
		want         []int
	}{{26, 4, []int{1, 9, 18, 26}}, {26, 2, []int{1, 26}}, {3, 12, []int{1, 2, 3}}, {1, 4, []int{1}}} {
		if got := framesPicked(c.total, c.count); !slices.Equal(got, c.want) {
			t.Errorf("%d of %d: %v", c.count, c.total, got)
		}
	}
	red, blue := color.RGBA{R: 255, A: 255}, color.RGBA{B: 255, A: 255}
	palette := color.Palette{color.RGBA{}, red, blue}
	frame := func(r image.Rectangle, index uint8) *image.Paletted {
		p := image.NewPaletted(r, palette)
		for i := range p.Pix {
			p.Pix[i] = index
		}
		return p
	}
	// Red over all; blue on the left half, undone after; nothing new.
	g := &gif.GIF{
		Image:    []*image.Paletted{frame(image.Rect(0, 0, 4, 2), 1), frame(image.Rect(0, 0, 2, 2), 2), frame(image.Rect(3, 1, 4, 2), 0)},
		Delay:    []int{4, 4, 4},
		Disposal: []byte{gif.DisposalNone, gif.DisposalPrevious, gif.DisposalNone},
		Config:   image.Config{ColorModel: palette, Width: 4, Height: 2},
	}
	var b bytes.Buffer
	if err := gif.EncodeAll(&b, g); err != nil {
		t.Fatal(err)
	}
	data, width, height, picked, bad := framesOf(b.Bytes(), 3)
	if bad != "" || width != 3*4+2*framesGap || height != 2 || !slices.Equal(picked, []int{1, 2, 3}) {
		t.Fatalf("%d by %d, %v: %s", width, height, picked, bad)
	}
	sheet, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	at := func(n, x int) color.Color { return color.RGBAModel.Convert(sheet.At(n*(4+framesGap)+x, 0)) }
	for _, c := range []struct {
		n, x int
		want color.RGBA
	}{{0, 0, red}, {0, 3, red}, {1, 0, blue}, {1, 3, red}, {2, 0, red}, {2, 3, red}} {
		if got := at(c.n, c.x); got != c.want {
			t.Errorf("frame %d at %d: %v, want %v", c.n+1, c.x, got, c.want)
		}
	}
	large := &gif.GIF{Image: []*image.Paletted{frame(image.Rect(0, 0, 1, 1), 1), frame(image.Rect(0, 0, 1, 1), 2), frame(image.Rect(0, 0, 1, 1), 1), frame(image.Rect(0, 0, 1, 1), 2)},
		Delay: []int{4, 4, 4, 4}, Config: image.Config{ColorModel: palette, Width: 2400, Height: 1600}}
	b.Reset()
	if err := gif.EncodeAll(&b, large); err != nil {
		t.Fatal(err)
	}
	if _, _, _, _, bad := framesOf(b.Bytes(), 4); bad != "4 frames of 2400 by 1600 are more than is laid side by side here: --frames 3, or draw it smaller" {
		t.Errorf("too large: %s", bad)
	}
	if _, _, _, _, bad := framesOf([]byte("GIF89a"), 4); !strings.HasPrefix(bad, "the server's GIF could not be read to take its frames: ") {
		t.Errorf("not a GIF: %s", bad)
	}
}
