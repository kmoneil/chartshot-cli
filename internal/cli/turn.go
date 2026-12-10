package cli

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"unicode"
)

// Names along x under bars are each drawn in their own share of the
// plot's width, and where the widest has no room in its share the
// server leaves out every other one and warns (t167): eight service
// names at 400 wide lost four, said by no one before the server did.
// csv turns them where they will not fit flat at the width it lays the
// chart out for, as far as they need: turned, the lines of text stand
// side by side, and a share holds one as wide as its line is tall. Lines
// on names are drawn each, and keep theirs flat.

// arial is each printable ASCII character's width in Arial, in
// thousandths of the text's size, from the space to the tilde: the
// server's engine measures with Arimo, whose widths are Arial's. Any
// other character is taken as an n's.
var arial = [95]uint16{
	278, 278, 355, 556, 556, 889, 667, 191, 333, 333, 389, 584, 278, 333, 278, 278, // space to /
	556, 556, 556, 556, 556, 556, 556, 556, 556, 556, // 0 to 9
	278, 278, 584, 584, 584, 556, 1015, // : to @
	667, 667, 722, 722, 667, 611, 778, 722, 278, 500, 667, 556, 833, // A to M
	722, 778, 667, 778, 722, 667, 611, 722, 667, 944, 667, 667, 611, // N to Z
	278, 278, 278, 469, 556, 333, // [ to `
	556, 556, 500, 556, 556, 278, 556, 556, 222, 222, 500, 222, 833, // a to m
	556, 556, 556, 556, 333, 500, 278, 556, 500, 722, 500, 500, 500, // n to z
	334, 260, 334, 584, // { to ~
}

// textWidth is s's width in pixels in text size px high, as the server
// measures it (arial).
func textWidth(s string, size float64) float64 {
	if line, rest, more := strings.Cut(s, "\n"); more {
		// A name in two lines, frontend and n = 12 under it: the wider.
		return max(textWidth(line, size), textWidth(rest, size))
	}
	units := 0
	for _, r := range s {
		if r >= ' ' && r <= '~' {
			units += int(arial[r-' '])
		} else {
			units += 556
		}
	}
	return float64(units) * size / 1000
}

// told is whether a name along x is one its neighbours give away when
// the server leaves it out, which it does not warn of: one with a digit
// (2026, Q3, C12) or a month's or a weekday's.
func told(name string) bool {
	if strings.ContainsFunc(name, unicode.IsDigit) {
		return true
	}
	for _, list := range [][]string{monthsEnglish, weekdaysEnglish} {
		for _, n := range list {
			if strings.EqualFold(n, name) || strings.EqualFold(n[:3], name) {
				return true
			}
		}
	}
	return false
}

// monthsEnglish and weekdaysEnglish are the names told takes as given
// away by their neighbours, each also by its first three letters.
var (
	monthsEnglish   = []string{"January", "February", "March", "April", "May", "June", "July", "August", "September", "October", "November", "December"}
	weekdaysEnglish = []string{"Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday", "Sunday"}
)

// turnSteps are the turns csv gives names, the least first, each with
// the share of the drawn plot in pixels its names need, at 12 px text;
// found against the server's engine, eight names at widths from 180 to
// 330: at 30° a share of 19.8 overlapped and 23.6 did not, at 45° 12.3
// and 16.1, and upright 12.3 did not.
var turnSteps = []struct {
	degrees int
	share   float64
}{{30, 23}, {45, 16}, {90, 12}}

// canvasWidth is the width p is drawn at where csv knows it: -w's, or
// --slide's 800; and else the server's 600.
func (p csvPlot) canvasWidth() int {
	switch {
	case p.wide > 0:
		return p.wide
	case p.slide:
		return 800
	}
	return 600
}

// textScale is how much larger p's text is than 12 px: a third on a
// slide (slideText), and else none.
func (p csvPlot) textScale() float64 {
	if p.slide {
		return 4.0 / 3
	}
	return 1
}

// plotWidth is the width in pixels the names along x share: the canvas
// between a grid's left and right edges, as --slide widens them
// (slideGrid). The server sizes the names before a grid that holds its
// labels makes room for the y axis's, so that room is not taken off.
func (p csvPlot) plotWidth(left, right int) int {
	scale := p.textScale()
	if left > 16 {
		left = 16 + int(float64(left-16)*scale)
	}
	if right > 24 {
		right = int(float64(right) * scale)
	}
	return p.canvasWidth() - left - right
}

// plots is the width the names along x share as the server sizes them
// flat, and as they are drawn, in grid, the chart's one grid, or nil for
// --split's panels one above the next. In a grid that holds its labels
// the drawn plot is narrower by the y labels' room, their digits 6.7 px
// each and a margin.
func (p csvPlot) plots(grid obj) (flat, drawn int) {
	if grid == nil {
		flat = p.plotWidth(p.splitLeft(), p.rightEdge())
		return flat, flat
	}
	flat = p.plotWidth(keyOf(grid, "left").(int), keyOf(grid, "right").(int))
	if index(grid, "containLabel") < 0 {
		return flat, flat
	}
	room := 6.7*float64(p.t.labelChars(p.ys)+p.t.unitChars(p.ys))*p.textScale() + 8
	return flat, flat - int(room)
}

// nameTurn is how far the names along x of p's bars are turned, in
// degrees, for each to be drawn in grid (plots), and how far down they
// then reach: 0 and 0 where the widest fits flat in its share, or they
// are not names under bars, or all are told by their neighbours (years,
// quarters, months); -1 where even upright they have no room.
// The server shows each name where 1.3 times the widest is under its
// share: payments, the widest of eight services at 52 px, was left out
// at a share of 67.5 and drawn at 68.1, where 1.3 times it is 67.6. csv
// turns them a little before, for its measure of the width. Turned, each
// share holds one as its line is tall (turnSteps).
func (p csvPlot) nameTurn(grid obj) (degrees, height int) {
	names := p.xNames()
	if (p.kind != "bar" && p.kind != "stacked-bars") || p.timeAxis() || p.xKind != "labels" || len(names) == 0 || !slices.ContainsFunc(names, func(n string) bool { return !told(n) }) {
		return 0, 0
	}
	scale := p.textScale()
	widest := 0.0
	for _, n := range names {
		widest = max(widest, textWidth(n, 12*scale))
	}
	flat, drawn := p.plots(grid)
	if 1.3*1.02*widest < float64(flat)/float64(len(names)) {
		return 0, 0
	}
	share := float64(drawn) / float64(len(names))
	for _, step := range turnSteps {
		if share >= step.share*scale {
			turned := float64(step.degrees) * math.Pi / 180
			return step.degrees, int(math.Ceil(widest*math.Sin(turned) + 14*scale*math.Cos(turned)))
		}
	}
	return -1, 0
}

// turnNote says the names along x of o, the option drawn, were turned
// to be each drawn, or that even upright they have no room and the
// server leaves some out, and what lays them flat or makes room; "" where
// they are flat as they are, and in panels side by side, which are so
// only where they fit.
func (p csvPlot) turnNote(o obj) string {
	if p.split && p.layout(p.splitLeft()).cols > 1 {
		return ""
	}
	grid, _ := keyOf(o, "grid").(obj)
	degrees, _ := p.nameTurn(grid)
	switch {
	case degrees > 0:
		return fmt.Sprintf("the names along x are turned %d° for each to be drawn at %d wide: --type bar-horizontal lays them flat", degrees, p.canvasWidth())
	case degrees < 0:
		count := len(p.xNames())
		_, drawn := p.plots(grid)
		upright := turnSteps[len(turnSteps)-1].share
		need := p.canvasWidth() - drawn + int(math.Ceil(float64(count)*upright*p.textScale()))
		return fmt.Sprintf("the %d names along x have no room each at %d wide, even upright, and the server leaves some out: --type bar-horizontal draws each, or -w %d",
			count, p.canvasWidth(), (need+49)/50*50)
	}
	return ""
}

// turned is the x axis x with its names turned degrees, each drawn, and
// as it is for none.
func turned(x obj, degrees int) obj {
	if degrees <= 0 {
		return x
	}
	return setKey(x, "axisLabel", setKey(setKey(objOf(keyOf(x, "axisLabel")), "interval", 0), "rotate", degrees))
}
