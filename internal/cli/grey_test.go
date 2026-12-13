package cli

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"os"
	"strings"
	"testing"
)

// pngIn is the image in the PNG file name, decoded.
func pngIn(t *testing.T, name string) image.Image {
	t.Helper()
	data, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	return img
}

// --grey writes a PNG in greys beside the one drawn, NAME-grey.png, made
// here from it (t284): each pixel at its luminance, its alpha kept, the
// same size; --dark's image has its own. stdout and --json name both.
// It is a PNG's: an SVG, text and `-o -` are refused.
func TestRenderWritesTheImageInGreys(t *testing.T) {
	inTempDir(t, map[string]string{"sales.json": bars})
	srv := serveRecorded(t, "render_clean")
	if r := srv.chartshot("render", "sales.json", "--grey"); r != (result{0, "sales.png\nsales-grey.png\n", ""}) {
		t.Fatalf("%+v", r)
	}
	drawn, grey := pngIn(t, "sales.png"), pngIn(t, "sales-grey.png")
	if drawn.Bounds() != grey.Bounds() {
		t.Fatalf("drawn %v, in greys %v", drawn.Bounds(), grey.Bounds())
	}
	coloured := 0
	for y := grey.Bounds().Min.Y; y < grey.Bounds().Max.Y; y++ {
		for x := grey.Bounds().Min.X; x < grey.Bounds().Max.X; x++ {
			was := color.NRGBAModel.Convert(drawn.At(x, y)).(color.NRGBA)
			got := color.NRGBAModel.Convert(grey.At(x, y)).(color.NRGBA)
			if got.R != got.G || got.G != got.B || got.A != was.A || got.R != luminance(was.R, was.G, was.B) {
				t.Fatalf("at %d,%d: %v, from %v", x, y, got, was)
			}
			if was.R != was.G || was.G != was.B {
				coloured++
			}
		}
	}
	if coloured == 0 {
		t.Error("the drawn image has no colour to turn grey")
	}

	r := srv.chartshot("render", "sales.json", "--grey", "--json")
	var got struct {
		Outputs []struct{ Path, Format string }
	}
	if err := json.Unmarshal([]byte(r.stdout), &got); err != nil || len(got.Outputs) != 2 || got.Outputs[1].Path != "sales-grey.png" || got.Outputs[1].Format != "png" {
		t.Errorf("--json: %s", r.stdout)
	}
	if r := srv.chartshot("render", "sales.json", "--dark", "--grey"); r != (result{0, "sales.png\nsales-grey.png\nsales-dark.png\nsales-dark-grey.png\n", ""}) {
		t.Errorf("--dark: %+v", r)
	}

	for argv, want := range map[string]string{
		"render sales.json --grey --svg":    "--grey writes a PNG's greys beside it, and an SVG is drawn here: draw a .png",
		"render sales.json --grey -o s.txt": "and text is drawn here: draw a .png",
		"render sales.json --grey -o -":     "--grey writes NAME-grey.png beside the image, and `-o -` writes the image to stdout: name a file",
	} {
		if r := srv.chartshot(strings.Fields(argv)...); r.code != exitUsage || !strings.Contains(r.stderr, want) {
			t.Errorf("%s: %+v\nwant %q", argv, r, want)
		}
	}
	// White stays white and black black; each primary is as light as
	// the eye finds it, green the lightest.
	for _, c := range []struct{ r, g, b, want uint8 }{{255, 255, 255, 255}, {0, 0, 0, 0}, {255, 0, 0, 127}, {0, 255, 0, 220}, {0, 0, 255, 76}} {
		if got := luminance(c.r, c.g, c.b); got != c.want {
			t.Errorf("luminance(%d, %d, %d) = %d, want %d", c.r, c.g, c.b, got, c.want)
		}
	}
}
