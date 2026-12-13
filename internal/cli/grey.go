package cli

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"math"
	"path/filepath"
	"strings"
	"sync"

	"github.com/kmoneil/chartshot-cli/internal/exitcode"
	"github.com/kmoneil/chartshot-cli/internal/report"
)

// --grey (t284): a PNG in greys beside the one drawn, made here from it
// as --crop is, to see before print that no colour carries a meaning
// alone: two series told apart by hue alone print as one grey.

// greyHelp is --grey's help.
const greyHelp = "also write NAME-grey.png beside a PNG, each pixel at its luminance, made here from the image drawn: to see before print that no colour carries a meaning alone"

// greyPath is where --grey's image of the one at path goes: NAME-grey
// beside NAME.
func greyPath(path string) string {
	ext := filepath.Ext(path)
	return strings.TrimSuffix(path, ext) + "-grey" + ext
}

// linear is each 8-bit sRGB value as light, 0 to 1.
var linear = sync.OnceValue(func() (out [256]float64) {
	for n := range out {
		c := float64(n) / 255
		if c <= 0.04045 {
			out[n] = c / 12.92
		} else {
			out[n] = math.Pow((c+0.055)/1.055, 2.4)
		}
	}
	return out
})

// luminance is the grey, in 8-bit sRGB, as light as r, g and b are to
// the eye: each made linear, weighed as sRGB's primaries are (0.2126
// red, 0.7152 green, 0.0722 blue), and made sRGB again.
func luminance(r, g, b uint8) uint8 {
	l := linear()
	y := 0.2126*l[r] + 0.7152*l[g] + 0.0722*l[b]
	if y <= 0.0031308 {
		y *= 12.92
	} else {
		y = 1.055*math.Pow(y, 1/2.4) - 0.055
	}
	return uint8(math.Round(min(max(y, 0), 1) * 255))
}

// greyed is a PNG with each pixel at its luminance, its alpha kept, or
// what kept it from being made.
func greyed(data []byte) ([]byte, string) {
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, "the server's image could not be read to make its greys: " + err.Error()
	}
	bounds := img.Bounds()
	out := image.NewNRGBA(bounds)
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			c, _ := color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA)
			g := luminance(c.R, c.G, c.B)
			out.SetNRGBA(x, y, color.NRGBA{R: g, G: g, B: g, A: c.A})
		}
	}
	var b bytes.Buffer
	if err := png.Encode(&b, out); err != nil {
		return nil, "the image in greys could not be written: " + err.Error()
	}
	return b.Bytes(), ""
}

// writeGrey writes --grey's image of the PNG written to dest, beside
// it, and is rep with it among the outputs; or the report of what kept
// it from being written.
func writeGrey(rep report.Report, dest destination, data []byte, drawn report.Output) report.Report {
	grey, bad := greyed(data)
	if bad != "" {
		return report.Report{Exit: exitcode.File, Warnings: rep.Warnings, RenderMs: rep.RenderMs, Error: &report.Error{
			Code:   report.CodeUnwritableOutput,
			Title:  "The image in greys could not be made",
			Detail: bad,
		}}
	}
	path := greyPath(dest.path)
	file, err := create(path)
	if err == nil {
		err = file.commit(grey)
		file.discard()
	}
	if err != nil {
		return unwritable(path, err)
	}
	drawn.Path, drawn.Bytes = path, int64(len(grey))
	rep.Outputs = append(rep.Outputs, drawn)
	rep.Text += path + "\n"
	return rep
}
