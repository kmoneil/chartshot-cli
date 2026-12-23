package cli

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/gif"
	"image/png"
	"math"
	"path/filepath"
	"strings"

	"github.com/kmoneil/chartshot-cli/internal/exitcode"
	"github.com/kmoneil/chartshot-cli/internal/report"
)

// --frames (t495): a PNG of some of a GIF's frames beside it, made here
// from the GIF drawn as --grey's is from a PNG. Whoever makes an
// animation where only a still shows, a terminal or a reader of images,
// sees its first frame alone, an empty chart: this is the entry as
// stills, the first frame to the last, to look at.

// framesHelp is --frames' help.
const framesHelp = "also write NAME-frames.png beside a GIF: `N` of its frames, 2 to 12, from the first to the last and evenly apart, in rows, made here from the GIF drawn: to see an animation where only a still shows"

// The fewest and most frames --frames takes, the pixels between two on
// the sheet, and the most pixels a sheet has: 12 frames of a chart 1200
// by 800, each held at four bytes a pixel.
const (
	framesFewest = 2
	framesMost   = 12
	framesGap    = 8
	framesPixels = 12 << 20
)

// framesPath is where --frames' image of the GIF at path goes:
// NAME-frames.png beside NAME.gif.
func framesPath(path string) string {
	return strings.TrimSuffix(path, filepath.Ext(path)) + "-frames.png"
}

// framesMistake is why --frames cannot be had of a drawing in format
// written to path, "" where it can.
func framesMistake(count int, format, path string) string {
	switch {
	case count == 0:
		return ""
	case count < framesFewest || count > framesMost:
		return fmt.Sprintf("--frames takes a count of frames, %d to %d, and was given %d", framesFewest, framesMost, count)
	case format != "gif":
		return fmt.Sprintf("--frames writes some of a GIF's frames beside it, and %s is drawn here: draw a .gif", aFormat(format))
	case path == "-":
		return "--frames writes NAME-frames.png beside the GIF, and `-o -` writes the GIF to stdout: name a file"
	}
	return ""
}

// framesOf is a PNG of count of the frames of the GIF data, in rows,
// its width and height, and which frames they are, from 1; or what kept
// it from being made.
func framesOf(data []byte, count int) ([]byte, int, int, []int, string) {
	cfg, err := gif.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, 0, 0, nil, "the server's GIF could not be read to take its frames: " + err.Error()
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width*cfg.Height > framesPixels/framesFewest {
		return nil, 0, 0, nil, fmt.Sprintf("the GIF is %d by %d, too large for its frames to be laid side by side here: draw it smaller", cfg.Width, cfg.Height)
	}
	g, err := gif.DecodeAll(bytes.NewReader(data))
	if err != nil || len(g.Image) == 0 {
		return nil, 0, 0, nil, "the server's GIF could not be read to take its frames: " + fmt.Sprint(err)
	}
	picked := framesPicked(len(g.Image), count)
	cols, width, height := framesBox(len(picked), cfg.Width, cfg.Height)
	if width*height > framesPixels {
		fit := len(picked) - 1
		for ; fit > framesFewest; fit-- {
			if _, w, h := framesBox(fit, cfg.Width, cfg.Height); w*h <= framesPixels {
				break
			}
		}
		return nil, 0, 0, nil, fmt.Sprintf("%d frames of %d by %d are more than is laid side by side here: --frames %d, or draw it smaller", len(picked), cfg.Width, cfg.Height, fit)
	}
	// Grey between the frames, which may be transparent as the GIF is.
	out := image.NewNRGBA(image.Rect(0, 0, width, height))
	draw.Draw(out, out.Bounds(), image.NewUniform(color.NRGBA{R: 128, G: 128, B: 128, A: 255}), image.Point{}, draw.Src)
	whole := image.Rect(0, 0, cfg.Width, cfg.Height)
	canvas := image.NewNRGBA(whole)
	var kept *image.NRGBA
	next := 0
	for i, frame := range g.Image {
		// A frame is the part that changed, drawn over those before it,
		// and what it asks be done with it once shown.
		disposal := byte(0)
		if i < len(g.Disposal) {
			disposal = g.Disposal[i]
		}
		if disposal == gif.DisposalPrevious {
			kept = image.NewNRGBA(whole)
			copy(kept.Pix, canvas.Pix)
		}
		draw.Draw(canvas, frame.Bounds().Intersect(whole), frame, frame.Bounds().Min, draw.Over)
		if next < len(picked) && picked[next] == i+1 {
			at := image.Pt(next%cols*(cfg.Width+framesGap), next/cols*(cfg.Height+framesGap))
			draw.Draw(out, whole.Add(at), canvas, image.Point{}, draw.Src)
			next++
		}
		switch disposal {
		case gif.DisposalBackground:
			draw.Draw(canvas, frame.Bounds().Intersect(whole), image.Transparent, image.Point{}, draw.Src)
		case gif.DisposalPrevious:
			canvas, kept = kept, nil
		}
	}
	var b bytes.Buffer
	if err := png.Encode(&b, out); err != nil {
		return nil, 0, 0, nil, "the frames could not be written: " + err.Error()
	}
	return b.Bytes(), width, height, picked, ""
}

// framesBox is how many of n frames, each wide by high, are in a row,
// and the size of them all: two or three in one row, and more in rows as
// near a square as may be.
func framesBox(n, wide, high int) (cols, width, height int) {
	cols = n
	if cols > 3 {
		cols = int(math.Ceil(math.Sqrt(float64(n))))
	}
	rows := (n + cols - 1) / cols
	return cols, cols*wide + (cols-1)*framesGap, rows*high + (rows-1)*framesGap
}

// framesPicked is which of total frames count are, from 1: the first,
// the last, and those evenly between; every one where there are no more
// than count.
func framesPicked(total, count int) []int {
	if total <= count {
		count = total
	}
	picked := make([]int, 0, count)
	for k := range count {
		at := 1
		if count > 1 {
			at = 1 + int(math.Round(float64(k)*float64(total-1)/float64(count-1)))
		}
		if len(picked) == 0 || picked[len(picked)-1] != at {
			picked = append(picked, at)
		}
	}
	return picked
}

// writeFrames writes --frames' image of the GIF written to dest, beside
// it, and is rep with it among the outputs and which frames it holds
// said; or the report of what kept it from being written.
func writeFrames(rep report.Report, dest destination, data []byte, drawn report.Output) report.Report {
	sheet, width, height, picked, bad := framesOf(data, dest.frames)
	if bad != "" {
		return report.Report{Exit: exitcode.File, Warnings: rep.Warnings, RenderMs: rep.RenderMs, Error: &report.Error{
			Code:   report.CodeUnwritableOutput,
			Title:  "The GIF's frames could not be laid out",
			Detail: bad,
		}}
	}
	path := framesPath(dest.path)
	file, err := create(path)
	if err == nil {
		err = file.commit(sheet)
		file.discard()
	}
	if err != nil {
		return unwritable(path, err)
	}
	names := make([]string, len(picked))
	for i, n := range picked {
		names[i] = fmt.Sprint(n)
	}
	last := picked[len(picked)-1]
	drawn.Path, drawn.Format, drawn.Bytes, drawn.Width, drawn.Height, drawn.PixelRatio = path, "png", int64(len(sheet)), width, height, 1
	rep.Outputs = append(rep.Outputs, drawn)
	rep.Text += path + "\n"
	rep.Aside += fmt.Sprintf("%s: frames %s of %d, in rows from the top left\n", path, listed(names), last)
	return rep
}
