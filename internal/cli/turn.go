package cli

import (
	"fmt"
	"math"
	"strings"
)

// Names along x under bars are each drawn in their own share of the
// plot's width, and where the widest has no room in its share the
// server leaves out every other one and warns (t167): eight service
// names at 400 wide lost four, said by no one before the server did.
// csv turns them where they will not fit flat at the width it lays the
// chart out for, as far as they need: turned, the lines of text stand
// side by side, and a share holds one as wide as its line is tall. The
// server left a line's names each drawn until 2026-12-11, and now
// leaves them out and warns as it does under bars (t243), so a line's
// are turned too. Flat, its first and last stand at the plot's edges and
// they share its width among one fewer; turned, they stand as bars' do,
// each in the middle of its share (turned), since a first name ending at
// the plot's corner ran into the y axis's 0 on a slide.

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
// (slideGrid), before a grid that holds its labels makes room for the y
// axis's (plots takes that off).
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

// plots is the width the names along x share before a grid that holds
// its labels makes room for the y axis's, and as they are drawn, in
// grid, the chart's one grid, or nil for --split's panels one above the
// next. In a grid that holds its labels the drawn plot is narrower by
// the y labels' room, their digits 6.7 px each and a margin. The server
// sizes names, flat or turned, in the drawn plot: until the engine's t608
// (renderer 4de4604) it sized them flat in the wider one, and eight
// services at 600 wide, flat for that, lost four (t338).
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

// flatReach is how far names drawn flat reach down, 15 pixels a line
// of the most any has: under -n's two lines, the axis's name 30 under the
// axis was on the second, or flush with it on a slide (t320). One line's
// 15 leaves the name at 30, as it was.
func flatReach(names []string) int {
	lines := 1
	for _, n := range names {
		lines = max(lines, strings.Count(n, "\n")+1)
	}
	return 15 * lines
}

// nameTurn is how far the names along x of p's bars are turned, in
// degrees, for each to be drawn in grid (plots), and how far down they
// then reach: 0 where the widest fits flat in its share, or they are not
// names under bars, or each is told by its neighbours (allTold: years,
// quarters, months in a run), and as far down as their lines go
// (flatReach); -1
// where even upright they have no room.
// The server shows each name where 1.3 times the widest is under its
// share of the drawn plot: payments, the widest of eight services at
// 52 px, was left out at a share of 67.5 and drawn at 68.1, where 1.3
// times it is 67.6; at 640 wide they lose four and at 650 none. csv
// turns them a little before, for its measure of the width. Turned, each
// share holds one as its line is tall (turnSteps).
func (p csvPlot) nameTurn(grid obj) (degrees, height int) {
	flat, drawn := p.plots(grid)
	return p.turnIn(grid, flat, drawn)
}

// panelTurn is nameTurn for panels side by side, each l.wide: an axis of
// names a panel too narrow for them flat lost two of five, the one the
// chart was about among them, to the server's own interval (t425).
func (p csvPlot) panelTurn(l panels) (degrees, height int) {
	return p.turnIn(nil, l.wide, l.wide)
}

// turnIn is nameTurn in a plot flat pixels wide before a grid that holds
// its labels makes room for the y axis's, and drawn as drawn.
func (p csvPlot) turnIn(grid obj, flat, drawn int) (degrees, height int) {
	names := p.xNames()
	if p.namesLeft() {
		return 0, flatReach(names)
	}
	if p.cells > 0 {
		// Text prints level words alone (textnames.go).
		return map[bool]int{false: -1}[p.textFits()], flatReach(names)
	}
	scale := p.textScale()
	widest := 0.0
	for _, n := range names {
		widest = max(widest, textWidth(n, 12*scale))
	}
	if 1.3*1.02*widest < float64(drawn)/float64(p.nameShares(true)) {
		return 0, flatReach(names)
	}
	shares := float64(p.nameShares(false))
	for _, step := range turnSteps {
		turned := float64(step.degrees) * math.Pi / 180
		width := float64(drawn)
		if lineKind(p.kind) && grid != nil {
			// A grid that holds its labels moves its left edge right by
			// as far as the first name reaches left of it, where that is
			// further than the y labels do: a turned name ends under the
			// middle of its share, half a share in. At 250 wide a line's
			// plot lost a third to it, and names turned 45° for the wider
			// plot ran into each other.
			reach := textWidth(names[0], 12*scale) * math.Cos(turned)
			width = min(width, (float64(flat)-reach)/(1-1/(2*shares)))
		}
		if grid == nil && textWidth(names[0], 12*scale)*math.Cos(turned)-width/(2*shares)+8 > float64(p.splitLeft()) {
			// Panels have one left edge, set in pixels, and the server
			// moves the bottom one's right to keep a first name on the
			// chart that reaches past it: turned further, it does not.
			continue
		}
		if width/shares >= step.share*scale {
			return step.degrees, int(math.Ceil(widest*math.Sin(turned) + 14*scale*math.Cos(turned)))
		}
	}
	return -1, 0
}

// namesLeft is whether the names along x are left as they are, no room
// reckoned for each: none under bars or a line, dates on a time axis, or
// names each told by its neighbours (allTold).
func (p csvPlot) namesLeft() bool {
	return p.nameShares(true) == 0 || p.timeAxis() || p.xKind != "labels" || allTold(p.xNames())
}

// nameShares is how many shares of the plot's width the names along x
// stand in, flat or turned: one each under bars, and under a line one
// fewer while they are flat, its first and last at the plot's edges
// (measured against the server, 2026-12-11: eight names whose widest is
// 90 px were each drawn from a plot of 937 under bars and of 820 under
// a line, 1.3 times 90 in an eighth and in a seventh). 0 for a chart
// whose names are not turned.
func (p csvPlot) nameShares(flat bool) int {
	count := len(p.xNames())
	switch {
	case p.kind == "bar" || p.kind == "stacked-bars":
		return count
	case lineKind(p.kind) && flat:
		return max(count-1, min(count, 1))
	case lineKind(p.kind):
		return count
	}
	return 0
}

// widthFlat is the canvas's width at which the names along x of p, in
// grid, are each drawn flat, to the next 50.
func (p csvPlot) widthFlat(grid obj) int {
	widest := 0.0
	for _, n := range p.xNames() {
		widest = max(widest, textWidth(n, 12*p.textScale()))
	}
	_, drawn := p.plots(grid)
	need := p.canvasWidth() - drawn + int(math.Ceil(1.3*1.02*widest*float64(p.nameShares(true))))
	return (need + 49) / 50 * 50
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
	// Bars lie along y with their names flat beside them; a line has no
	// such form, and the width that has room is what there is to say.
	flat, each := "--type bar-horizontal lays them flat", "--type bar-horizontal draws each, or "
	if lineKind(p.kind) {
		flat, each = fmt.Sprintf("-w %d has room for them flat", p.widthFlat(grid)), ""
	}
	switch {
	case degrees < 0 && p.cells > 0:
		return p.textNamesNote()
	case degrees > 0:
		return fmt.Sprintf("the names along x are turned %d° for each to be drawn at %d wide: %s", degrees, p.canvasWidth(), flat)
	case degrees < 0:
		_, drawn := p.plots(grid)
		upright := turnSteps[len(turnSteps)-1].share
		need := p.canvasWidth() - drawn + int(math.Ceil(float64(p.nameShares(false))*upright*p.textScale()))
		return fmt.Sprintf("the %d names along x have no room each at %d wide, even upright, and the server leaves some out: %s-w %d",
			len(p.xNames()), p.canvasWidth(), each, (need+49)/50*50)
	}
	return ""
}

// turned is the x axis x with its names turned degrees, each drawn, and
// as it is for none. A line's axis then has a gap at its ends as bars'
// has, each name in the middle of its share.
func turned(x obj, degrees int) obj {
	if degrees <= 0 {
		return x
	}
	x = x.without("boundaryGap")
	return setKey(x, "axisLabel", setKey(setKey(objOf(keyOf(x, "axisLabel")), "interval", 0), "rotate", degrees))
}
