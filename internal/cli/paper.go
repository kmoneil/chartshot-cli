package cli

import (
	"bytes"
	"cmp"
	"encoding/binary"
	"errors"
	"flag"
	"fmt"
	"hash/crc32"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/kmoneil/chartshot-cli/internal/api"
)

// Print sizes (t283): -w and -h take a length on paper, laid out at 96
// pixels to the inch, CSS's, so that type keeps its size in print: 12 px
// text prints at 9 pt, and a journal's 7 pt is 9.3 px. --dpi N draws at
// the pixel ratio N/96 and writes N in the PNG, which said nothing, so
// that a document read it as 72 and placed it a third too large; an SVG
// drawn at a length carries it as its width and height.

// paperUnits are the lengths -w and -h take, and the pixels in one.
var paperUnits = []struct {
	name string
	px   float64
}{{"mm", 96 / 25.4}, {"cm", 96 / 2.54}, {"in", 96}, {"pt", 96.0 / 72}}

// maxPixels is the most pixels -w or -h is read as: far past the side the
// server draws, which it says itself (maxFigureSide), and short of where
// a length is no number of them, 1e300in (t567).
const maxPixels = 1_000_000

// pixelsOf is s, -w's or -h's, in pixels, and the length on paper it
// names as it is written (89mm), "" for pixels; false where it is
// neither a whole number of pixels over 0 nor a length over 0, or is of
// more pixels than an image has (maxPixels).
func pixelsOf(s string) (px int, length string, ok bool) {
	t := strings.ToLower(strings.TrimSpace(s))
	if n, err := strconv.Atoi(strings.TrimSuffix(t, "px")); err == nil {
		return n, "", n > 0 && n <= maxPixels
	}
	for _, u := range paperUnits {
		num, found := strings.CutSuffix(t, u.name)
		if !found {
			continue
		}
		f, err := strconv.ParseFloat(strings.TrimSpace(num), 64)
		if err != nil || !(f > 0) || f*u.px > maxPixels {
			return 0, "", false
		}
		return max(1, int(math.Round(f*u.px))), strconv.FormatFloat(f, 'g', -1, 64) + u.name, true
	}
	return 0, "", false
}

// lengthFlag is -w's or -h's value: pixels, or a length on paper, which
// o keeps beside its pixels for an SVG to be sized in.
type lengthFlag struct{ o *optInt }

func (l lengthFlag) String() string {
	if l.o == nil {
		return ""
	}
	return cmp.Or(l.o.length, l.o.String())
}

func (l lengthFlag) Set(s string) error {
	px, length, ok := pixelsOf(s)
	if !ok {
		return errors.New("want pixels, 600, or a length on paper: 89mm, 8.9cm, 3.5in or 252pt")
	}
	l.o.v, l.o.length = &px, length
	return nil
}

// sizeFlags declares -w and -h, of width and height, with the help of
// each after what a length on paper is.
func sizeFlags(fs *flag.FlagSet, width, height *optInt, wide, high string) {
	fs.Var(lengthFlag{width}, "w", "the width in `pixels`, or a length on paper: 89mm, 3.5in, 252pt, at 96 pixels to the inch, so 12 px text prints at 9 pt"+wide)
	fs.Var(lengthFlag{height}, "h", "the height in `pixels`, or a length on paper"+high+" (-h is not help here: that is --help)")
}

// maxRatio is the server's largest pixel ratio, 8 on every plan
// (capabilities' maxPixelRatio) since chartshot/t170, where it was 3;
// maxDPI is the finest --dpi draws at true size, at 96 pixels to the
// inch. The plan's pixels refuse a figure too large before either does.
const (
	maxRatio = 8
	maxDPI   = maxRatio * 96
)

// bindDPI declares --dpi, for the commands that write a PNG.
func (o *chartOptions) bindDPI(fs *flag.FlagSet) {
	fs.Func("dpi", "the PNG's `dots` to the inch on paper: drawn at the pixel ratio N/96 and written in the PNG, which with -w 89mm prints at 89 mm; at most 768, the server's ratio of 8 (an SVG prints sharp at any size)", func(s string) error {
		n, err := strconv.Atoi(strings.TrimSpace(s))
		switch {
		case err != nil || n <= 0:
			return errors.New("want a whole number of dots to the inch, such as 300")
		case n > maxDPI:
			return fmt.Errorf("it is a pixel ratio of %s, and the server draws at %d at most, %d dpi: draw an SVG (-o NAME.svg), which prints sharp at any size",
				strconv.FormatFloat(float64(n)/96, 'g', 4, 64), maxRatio, maxDPI)
		}
		o.dpi = n
		return nil
	})
}

// dpiRatio is o with --dpi's pixel ratio set, or what is wrong with it
// beside --dpr, which sets the ratio too.
func (o *chartOptions) dpiRatio(dpr *optFloat) string {
	if o.dpi == 0 {
		return ""
	}
	if dpr.v != nil {
		return fmt.Sprintf("--dpi and --dpr both set the pixel ratio: give one (--dpi %d is --dpr %s)", o.dpi, strconv.FormatFloat(float64(o.dpi)/96, 'g', 4, 64))
	}
	r := float64(o.dpi) / 96
	dpr.v = &r
	return ""
}

// pngDPI is the dots to the inch a PNG drawn at ratio says it has: shrunk,
// where a page shrank it (onPage), what prints it so; --dpi; or at a
// length on paper 96 to a pixel of the ratio; 0 for nothing said, as the
// server's PNG says nothing.
func (d destination) pngDPI(ratio float64) float64 {
	switch {
	case d.shrunk > 0:
		return 96 * cmp.Or(ratio, 1) / d.shrunk
	case d.dpi > 0:
		return float64(d.dpi)
	case d.paper != [2]string{}:
		return math.Round(96 * cmp.Or(ratio, 1))
	}
	return 0
}

// onPage is d for a diagram width pixels wide that prints as p says, on
// the page asked: the file then carries that size, which was said of it
// alone, and a PNG at --dpi 200 printed twice as wide, past the page's
// edge (t491). A PNG keeps its pixels and says them closer together, so
// it is as fine as --dpi asked or finer; an SVG is as wide and as high.
func (d destination) onPage(p api.Printed, width int) destination {
	if p.Width <= 0 || p.Height <= 0 || width <= 0 {
		return d
	}
	pt := func(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) + "pt" }
	d.shrunk = p.Width / (float64(width) * 0.75)
	d.paper = [2]string{pt(p.Width), pt(p.Height)}
	return d
}

// withDPI is png with a pHYs chunk after its IHDR saying dpi, in place
// of any it had; png as it was where it is not one.
func withDPI(png []byte, dpi float64) []byte {
	if len(png) < 33 || string(png[:8]) != "\x89PNG\r\n\x1a\n" || string(png[12:16]) != "IHDR" {
		return png
	}
	head := 8 + 12 + int(binary.BigEndian.Uint32(png[8:12]))
	if head > len(png) {
		return png
	}
	perMetre := uint32(math.Round(dpi / 0.0254))
	phys := binary.BigEndian.AppendUint32(binary.BigEndian.AppendUint32(nil, perMetre), perMetre)
	out := appendChunk(slices.Clone(png[:head]), "pHYs", append(phys, 1))
	for at := head; at < len(png); {
		if at+12 > len(png) {
			return png
		}
		end := at + 12 + int(binary.BigEndian.Uint32(png[at:at+4]))
		if end > len(png) || end < at {
			return png
		}
		if string(png[at+4:at+8]) != "pHYs" {
			out = append(out, png[at:end]...)
		}
		at = end
	}
	return out
}

// appendChunk is b with a PNG chunk of kind and data after it.
func appendChunk(b []byte, kind string, data []byte) []byte {
	b = binary.BigEndian.AppendUint32(b, uint32(len(data)))
	start := len(b)
	b = append(append(b, kind...), data...)
	return binary.BigEndian.AppendUint32(b, crc32.ChecksumIEEE(b[start:]))
}

var (
	svgWidth  = regexp.MustCompile(`\swidth="[^"]*"`)
	svgHeight = regexp.MustCompile(`\sheight="[^"]*"`)
)

// svgOnPaper is svg, w by h pixels, with its width and height the lengths
// on paper asked, the one not asked in the other's unit; its viewBox, in
// its own pixels, as it was, or written where it had none.
func svgOnPaper(svg []byte, paper [2]string, w, h int) []byte {
	start := bytes.Index(svg, []byte("<svg"))
	if start < 0 || paper == [2]string{} {
		return svg
	}
	end := bytes.IndexByte(svg[start:], '>')
	if end < 0 {
		return svg
	}
	end += start
	tag := string(svg[start:end])
	unit := strings.TrimLeft(cmp.Or(paper[0], paper[1]), "0123456789.")
	for _, a := range []struct {
		re     *regexp.Regexp
		name   string
		length string
		px     int
	}{{svgWidth, "width", paper[0], w}, {svgHeight, "height", paper[1], h}} {
		length := cmp.Or(a.length, inUnit(a.px, unit))
		if length == "" {
			continue
		}
		attr := " " + a.name + `="` + length + `"`
		if a.re.MatchString(tag) {
			tag = a.re.ReplaceAllLiteralString(tag, attr)
		} else {
			tag += attr
		}
	}
	if !strings.Contains(tag, "viewBox=") && w > 0 && h > 0 {
		tag += fmt.Sprintf(` viewBox="0 0 %d %d"`, w, h)
	}
	return slices.Concat(svg[:start], []byte(tag), svg[end:])
}

// inUnit is px pixels as a length in unit, to a hundredth; "" for none.
func inUnit(px int, unit string) string {
	for _, u := range paperUnits {
		if u.name == unit && px > 0 {
			return strconv.FormatFloat(math.Round(float64(px)/u.px*100)/100, 'f', -1, 64) + unit
		}
	}
	return ""
}
