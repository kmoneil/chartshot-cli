package cli

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"math"
	"slices"
	"strconv"
	"strings"
)

// cropBox is --crop's: a region of the image, in the pixels the chart
// is laid out in (-w by -h), whatever --dpr draws each as.
type cropBox struct {
	x, y, w, h int
}

// cropFlag is --crop as given, X,Y,W,H, nil when it was not.
type cropFlag struct{ box *cropBox }

func (c *cropFlag) String() string {
	if c == nil || c.box == nil {
		return ""
	}
	return fmt.Sprintf("%d,%d,%d,%d", c.box.x, c.box.y, c.box.w, c.box.h)
}

func (c *cropFlag) Set(v string) error {
	parts := strings.Split(v, ",")
	if len(parts) != 4 {
		return fmt.Errorf("want X,Y,W,H, four numbers, as 300,0,300,120")
	}
	var n [4]int
	for i, p := range parts {
		var err error
		if n[i], err = strconv.Atoi(strings.TrimSpace(p)); err != nil || n[i] < 0 {
			return fmt.Errorf("want X,Y,W,H, four whole numbers, as 300,0,300,120")
		}
	}
	if n[2] == 0 || n[3] == 0 {
		return fmt.Errorf("want a width and a height past 0")
	}
	c.box = &cropBox{n[0], n[1], n[2], n[3]}
	return nil
}

// cropHelp is --crop's line in render's help.
const cropHelp = "write only a region of the PNG, `X,Y,W,H` from its top left in the chart's pixels (-w by -h): --crop 300,0,300,120 --dpr 3 is the top right of a 600 by 400 chart, large, to look closely at a title, a legend or an axis's labels"

// cropMistake is what is wrong with --crop as it was asked for, or "".
func (b batch) cropMistake(inputs []string) string {
	switch {
	case b.crop.box == nil:
		return ""
	case len(inputs) > 1 || b.dir != "" || b.changed || b.sheet || b.html:
		return "--crop cuts a region of one image, to look at it closely: draw one FILE, with -o"
	case b.dark:
		// The one that can be had named, where "draw one FILE" did not
		// say how to have the dark one (t319).
		return "--crop cuts a region of one image, and --dark draws two: --theme dark draws the dark one alone, with --bg for its ground (#0d1117 for GitHub's)"
	case b.svg || b.gif || b.apng || b.txt || b.ansi || slices.ContainsFunc(drawnFormats, func(f string) bool {
		return f != "png" && strings.HasSuffix(strings.ToLower(b.out), "."+f)
	}):
		return "--crop cuts a region of a PNG's pixels: draw a .png"
	}
	return ""
}

// cropped is the region box of a PNG drawn at ratio pixels a chart's
// pixel, as a PNG, and its size in the chart's pixels; or what is wrong:
// the box lies outside the image. A box that runs past an edge ends
// there.
func cropped(data []byte, box cropBox, ratio float64) (out []byte, width, height int, bad string) {
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, 0, 0, "the server's image could not be read to crop it: " + err.Error()
	}
	if ratio <= 0 {
		ratio = 1
	}
	px := func(n int) int { return int(math.Round(float64(n) * ratio)) }
	bounds := img.Bounds()
	want := image.Rect(px(box.x), px(box.y), px(box.x+box.w), px(box.y+box.h)).Add(bounds.Min)
	region := want.Intersect(bounds)
	if region.Empty() {
		return nil, 0, 0, fmt.Sprintf("the image is %d by %d, and --crop %d,%d,%d,%d lies outside it",
			int(math.Round(float64(bounds.Dx())/ratio)), int(math.Round(float64(bounds.Dy())/ratio)), box.x, box.y, box.w, box.h)
	}
	sub, ok := img.(interface {
		SubImage(image.Rectangle) image.Image
	})
	if !ok {
		return nil, 0, 0, "the server's image is of a kind that cannot be cropped"
	}
	var b bytes.Buffer
	if err := png.Encode(&b, sub.SubImage(region)); err != nil {
		return nil, 0, 0, "the cropped image could not be written: " + err.Error()
	}
	return b.Bytes(), int(math.Round(float64(region.Dx()) / ratio)), int(math.Round(float64(region.Dy()) / ratio)), ""
}
