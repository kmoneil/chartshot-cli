package cli

import (
	"context"
	"fmt"
	"math"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"sync"
)

// --same-text gives a page's diagrams one size of text (t476). Under
// --max-width each is scaled alone: five of one README, all of 16 pixel
// text at their own size, came out at 11.5, 16, 13.1, 12 and 4.6, and
// one scale for the five was worked out by hand. Each is measured first,
// drawn as an SVG, whose root says its layout's own width beside the
// width drawn; then all are drawn at the least scale any of them took.

// svgView is an SVG root's viewBox, its layout's own width in it.
var svgView = regexp.MustCompile(`\sviewBox="\S+ \S+ ([0-9.]+) [0-9.]+"`)

// diagramScale is a diagram's own width, in pixels, and the scale it is
// drawn at in the SVG image, 1 or less; false where its root does not say.
func diagramScale(image []byte) (own, scale float64, ok bool) {
	root := svgRoot.Find(image)
	drawn, _ := svgSize(root)
	if m := svgView.FindSubmatch(root); m != nil {
		own, _ = strconv.ParseFloat(string(m[1]), 64)
	}
	if own <= 0 || drawn <= 0 {
		return 0, 0, false
	}
	return own, min(1, drawn/own), true
}

// sameTextMistake is what is wrong with --same-text for the inputs, or "".
func (b batch) sameTextMistake(inputs []string) string {
	switch {
	case !b.sameText:
	case b.maxWidth == nil:
		return "--same-text draws several diagrams at one scale, the one the widest takes to fit --max-width: give --max-width PIXELS with it"
	case len(inputs) < 2:
		return "--same-text gives several diagrams one size of text, and one is drawn: give every FILE of the page in one call, or leave it out"
	}
	return ""
}

// measured is one diagram's own width and the scale --max-width draws it
// at; ok is false where it could not be measured.
type measured struct {
	own, scale float64
	ok         bool
}

// sameWidths is the width --same-text draws each input at, by its name:
// those --max-width alone draws larger than the least scale, the others
// left to it; and what is said of the scale. An input that cannot be
// measured is left to its own draw, which says why.
func (r *batchRun) sameWidths(ctx context.Context) (map[string]int, string) {
	var inputs, paths []string
	for _, j := range r.jobs {
		if !slices.Contains(inputs, j.input) {
			inputs, paths = append(inputs, j.input), append(paths, j.dest.path)
		}
	}
	sizes := make([]measured, len(inputs))
	turns := make(chan struct{}, r.b.jobs)
	var wg sync.WaitGroup
	for i, input := range inputs {
		turns <- struct{}{}
		wg.Go(func() {
			defer func() { <-turns }()
			sizes[i] = r.measure(ctx, input, paths[i])
		})
	}
	wg.Wait()

	least, next := -1, 1.0
	for i, m := range sizes {
		if m.ok && (least < 0 || m.scale < sizes[least].scale) {
			least = i
		}
	}
	if least < 0 {
		return nil, ""
	}
	scale, widths, unmeasured := sizes[least].scale, map[string]int{}, []string{}
	for i, m := range sizes {
		switch {
		case !m.ok:
			unmeasured = append(unmeasured, filepath.Base(inputs[i]))
		case i != least:
			next = min(next, m.scale)
			if m.scale > scale*1.001 {
				widths[inputs[i]] = int(math.Ceil(m.own * scale))
			}
		}
	}
	percent := func(s float64) string { return formatNumber(math.Round(s * 100)) }
	said := fmt.Sprintf("--same-text: every diagram fits in %d pixels at its own size, so their text is one size already", *r.b.maxWidth)
	if scale < 1 {
		said = fmt.Sprintf("--same-text: every diagram is drawn at %s%% of its own size, the scale %s takes to fit in %d pixels", percent(scale), inputs[least], *r.b.maxWidth)
		if next > scale*1.1 {
			turn := "wrap that one (--wrap, for a long chain), turn it"
			if r.b.wrap {
				turn = "turn that one"
			}
			said += fmt.Sprintf("; the rest alone would be at %s%%: %s (TB for LR) or split it, and the text of all is larger", percent(next), turn)
		}
	}
	if len(unmeasured) > 0 {
		said += "; not " + listed(unmeasured) + ", which could not be measured"
	}
	return widths, said
}

// measure asks the server for one input as an SVG, as it would be drawn,
// or under --changed takes what the record beside its image at path has
// of the same: a page with nothing changed still cost a render a diagram.
func (r *batchRun) measure(ctx context.Context, input, path string) measured {
	source, bad := readSource(ctx, r.inv, input)
	if bad != nil {
		return measured{}
	}
	ask := r.b.diagramOptions.request(r.chart, source, "svg")
	hash := sentHash("diagram", ask.Body(), destination{}, nil)
	if own, scale, ok := r.record.size(path, hash); ok {
		return measured{own, scale, ok}
	}
	if r.pace().wait(ctx) != nil {
		return measured{}
	}
	a, err := r.c.RenderDiagram(ctx, ask)
	if err != nil {
		return measured{}
	}
	own, scale, ok := diagramScale(a.Image)
	if ok {
		r.record.keepSize(path, drawnScale{Sent: hash, Own: own, Scale: scale})
	}
	return measured{own, scale, ok}
}

// sized is chart at the width --same-text draws j's input at, where it
// has one; --narrow's drawing keeps its own width.
func (r *batchRun) sized(chart *chartOptions, j job) *chartOptions {
	w, ok := r.widths[j.input]
	if !ok || j.narrow {
		return chart
	}
	twin := *chart
	twin.width = optInt{v: &w}
	return &twin
}
