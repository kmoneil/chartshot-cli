package cli

import (
	"fmt"
	"math"
	"strings"
	"unicode/utf8"
)

// Names along x of a chart drawn as text (t505). Text prints level words
// alone, so the names csv turns to fit a picture (turn.go) were left out
// of the text whole: eight services' bars and no service. In text they
// stay level, each printed where a share of the columns holds the widest
// and a space; and where it does not, bars csv chose itself lie flat, a
// name beside each, and any others are said to have no room.

// textColumns is how wide text is drawn where --cols does not say.
const textColumns = 80

// cellsForNames is how many columns of text, of cells, the names along x
// share: less the grid's margins, as wide as they are in 600 pixels, and
// the y axis's labels, chars of them and a space either side. The server
// drew each of 5 to 20 names, of 3 to 14 letters, from the column this
// reckons (2026-12-21).
func cellsForNames(cells, chars int) float64 {
	return float64(cells)*(600-16-24)/600 - float64(chars) - 2
}

// widestName is the most characters any line of names has.
func widestName(names []string) int {
	widest := 0
	for _, n := range names {
		for line := range strings.Lines(n) {
			widest = max(widest, utf8.RuneCountInString(strings.TrimSpace(line)))
		}
	}
	return widest
}

// yChars is how many characters the y axis's labels of columns ys take.
func (t *csvTable) yChars(ys []int) int { return t.labelChars(ys) + t.unitChars(ys) }

// textFits is whether text has room for each of p's names along x.
func (p csvPlot) textFits() bool {
	names := p.xNames()
	return cellsForNames(p.cells, p.t.yChars(p.ys)) >= float64(len(names)*(widestName(names)+1))
}

// levelNames is the x axis x of a chart drawn as text with each name
// printed, where all have room: left to itself the server leaves every
// other one out sooner, as it spaces them in a picture.
func (p csvPlot) levelNames(x obj) obj {
	if p.cells == 0 || p.namesLeft() || !p.textFits() {
		return x
	}
	return setKey(x, "axisLabel", setKey(objOf(keyOf(x, "axisLabel")), "interval", 0))
}

// textNamesNote says that names along x have no room each in the text,
// and what has room.
func (p csvPlot) textNamesNote() string {
	names := p.xNames()
	need := float64(len(names)*(widestName(names)+1) + p.t.yChars(p.ys) + 2)
	cols := int(math.Ceil(need * 600 / (600 - 16 - 24)))
	var ways []string
	if !lineKind(p.kind) {
		ways = append(ways, "--type bar-horizontal prints each")
	}
	// The server's text is 200 columns at most.
	if cols <= 200 {
		ways = append(ways, fmt.Sprintf("--cols %d has room for them", cols))
	}
	note := fmt.Sprintf("the %d names along x have no room each in %d columns of text, and the server leaves some out", len(names), p.cells)
	if len(ways) > 0 {
		note += ": " + strings.Join(ways, ", or ")
	}
	return note
}

// textKind is kind, or bar-horizontal for bars csv chose itself and draws
// as text whose names along x, in column xi, have no room each level.
func (a csvAsk) textKind(kind string, t *csvTable, xi int, ys []int) string {
	if a.cells == 0 || a.kind != "" || kind != "bar" || a.n || a.target+a.limit != "" || len(a.marks) > 0 || a.markFrom != "" || t.xKind(xi) != "labels" {
		return kind
	}
	var names []string
	for _, row := range t.rows {
		names = append(names, strings.TrimSpace(row[xi]))
	}
	names = distinct(names)
	if allTold(names) || cellsForNames(a.cells, t.yChars(ys)) >= float64(len(names)*(widestName(names)+1)) {
		return kind
	}
	return "bar-horizontal"
}
