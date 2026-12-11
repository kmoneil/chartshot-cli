package cli

import (
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
)

// A part of an option says where it stands against its chart's edges:
// left, top, right, bottom, width and height, or a centre and a radius,
// each in pixels, as a percent of the chart, or by a word (center). In a
// figure of panels the chart is one cell, so each is written again in
// the figure's pixels (t258). The arithmetic is exact for pixels and
// percents; a part centred by a word needs its own size, which is taken
// from its text as the server measures it.

// panelCell is one panel's part of the figure, in the figure's pixels, with
// the figure's size: what is written against the right or the bottom is
// against the figure's.
type panelCell struct {
	x, y, w, h float64
	figW, figH float64
}

// cellSpan is one direction of a cell: the keys a part is placed by along
// it, the words that place one, and where the cell lies in the figure.
type cellSpan struct {
	near, far, size string
	// mid and end are the words for the middle and the far edge: the
	// near edge's word is its key.
	mid, end string
	at, long float64
	// figure is the figure's extent along it.
	figure float64
}

func (c panelCell) across() cellSpan {
	return cellSpan{near: "left", far: "right", size: "width", mid: "center", end: "right", at: c.x, long: c.w, figure: c.figW}
}

func (c panelCell) down() cellSpan {
	return cellSpan{near: "top", far: "bottom", size: "height", mid: "middle", end: "bottom", at: c.y, long: c.h, figure: c.figH}
}

// maxLength is the longest length read as one: far past any image, and
// short enough that the sums made of lengths stay numbers JSON writes.
const maxLength = 1e9

// lengthOf is v as pixels: a number as it stands, a percent ("38%") of
// whole. ok is false for anything else: a word, and a number that is
// not finite ("NaN%") or past maxLength.
func lengthOf(v any, whole float64) (px float64, ok bool) {
	switch v := v.(type) {
	case json.Number:
		f, err := v.Float64()
		px, ok = f, err == nil
	case float64:
		px, ok = v, true
	case int:
		px, ok = float64(v), true
	case string:
		if p, isPercent := strings.CutSuffix(strings.TrimSpace(v), "%"); isPercent {
			f, err := strconv.ParseFloat(strings.TrimSpace(p), 64)
			px, ok = f/100*whole, err == nil
		}
	}
	if !ok || math.IsNaN(px) || math.Abs(px) > maxLength {
		return 0, false
	}
	return px, true
}

// pixels is a number of pixels as an option writes one: whole where it
// is, and else to a hundredth.
func pixels(v float64) any {
	r := math.Round(v*100) / 100
	if r == math.Trunc(r) && math.Abs(r) < 1e9 {
		return int(r)
	}
	return r
}

// boxRule is how one kind of part is placed by its box.
type boxRule struct {
	// unset is where the server puts one that names no place, nil where
	// that is not known here.
	unset obj
	// spans is whether its two sides give its size, as a grid's do; one
	// that does not is held by one side and as large as what is in it,
	// as a title is.
	spans bool
	// own is its size as the server draws it, for one centred by a word:
	// nil where no such part is.
	own func(o obj) (drawnSize, bool)
}

// drawnSize is a part's size as the server draws it, and how far inside its
// left and its top what is drawn begins: a title's text stands 5 inside
// the left it names.
type drawnSize struct {
	w, h         float64
	leadX, leadY float64
}

// boxed is o, a part placed by its box, written for the cell c: each of
// its sides in the figure's pixels. what names the part in the reason it
// cannot be, "" when it can.
func (c panelCell) boxed(o obj, rule boxRule, what string) (obj, string) {
	var size drawnSize
	known := false
	if rule.own != nil {
		size, known = rule.own(o)
	}
	o, bad := c.across().placed(o, rule, what, size.w, size.leadX, known)
	if bad != "" {
		return nil, bad
	}
	return c.down().placed(o, rule, what, size.h, size.leadY, known)
}

// placed is o with its place along s written in the figure's pixels.
// own is its extent along s where known, and lead how far inside its
// near edge what is drawn begins.
func (s cellSpan) placed(o obj, rule boxRule, what string, own, lead float64, known bool) (obj, string) {
	o, bad := s.filled(o, rule, what)
	if bad != "" {
		return nil, bad
	}
	if v := keyOf(o, s.size); v != nil {
		n, ok := lengthOf(v, s.long)
		if !ok {
			return nil, fmt.Sprintf("%s has the %s %s, which is neither pixels nor a percent", what, s.size, shownValue(v))
		}
		o, own, lead, known = setKey(o, s.size, pixels(n)), n, 0, true
	}
	farSet := false
	if v := keyOf(o, s.near); v != nil {
		n, isLength := lengthOf(v, s.long)
		switch {
		case isLength:
			o = setKey(o, s.near, pixels(s.at+n))
		case v == s.near:
			o = setKey(o, s.near, pixels(s.at))
		case v == s.mid && known:
			o = setKey(o, s.near, pixels(s.at+(s.long-own)/2-lead))
		case v == s.mid:
			return nil, fmt.Sprintf("%s is placed %s: %q, and its %s is not known here to find the middle of its panel: give its %s in pixels", what, s.near, s.mid, s.size, s.near)
		case v == s.end && keyOf(o, s.far) == nil:
			o, farSet = setKey(o.without(s.near), s.far, pixels(s.figure-s.at-s.long)), true
		default:
			return nil, fmt.Sprintf("%s has the %s %s, which is no place panels can move: give it in pixels or as a percent", what, s.near, shownValue(v))
		}
	}
	if v := keyOf(o, s.far); v != nil && !farSet {
		n, ok := lengthOf(v, s.long)
		if !ok {
			return nil, fmt.Sprintf("%s has the %s %s, which is neither pixels nor a percent", what, s.far, shownValue(v))
		}
		o = setKey(o, s.far, pixels(s.figure-s.at-s.long+n))
	}
	return o, ""
}

// filled is o with the sides it leaves out along s taken from where the
// server puts such a part by itself, written as the server reads them:
// a part held by one side takes them when it names neither, and one
// whose sides give its size takes each it needs.
func (s cellSpan) filled(o obj, rule boxRule, what string) (obj, string) {
	has := func(k string) bool { return keyOf(o, k) != nil }
	var wants []string
	switch {
	case !has(s.near) && !has(s.far):
		wants = []string{s.near, s.far}
		if has(s.size) || !rule.spans {
			// One side holds it: the server's, whichever that is.
			wants = wants[:1]
			if keyOf(rule.unset, s.near) == nil {
				wants = []string{s.far}
			}
		}
	case rule.spans && !has(s.size) && !has(s.near):
		wants = []string{s.near}
	case rule.spans && !has(s.size) && !has(s.far):
		wants = []string{s.far}
	}
	for _, k := range wants {
		v := keyOf(rule.unset, k)
		if v == nil {
			return nil, fmt.Sprintf("%s names no %s, and where the server puts one by itself is not known here: give it %s", what, k, sidesOf(s, rule.spans))
		}
		o = setKey(o, k, v)
	}
	return o, ""
}

// sidesOf is the keys a part names to be placed along s.
func sidesOf(s cellSpan, spans bool) string {
	if spans {
		return s.near + " and " + s.far
	}
	return s.near + " or " + s.far
}

// shownValue is a value of an option as a message writes it.
func shownValue(v any) string {
	var b strings.Builder
	writeJSON(&b, v)
	return b.String()
}

// radial is o, a part placed by its center and radius, written for the
// cell c in the figure's pixels: a percent of a radius is of half the
// cell's shorter side, as the server takes it of the chart's. unset is
// where the server puts one that names neither.
func (c panelCell) radial(o, unset obj, what string) (obj, string) {
	center, _ := cmpAny(keyOf(o, "center"), keyOf(unset, "center"), []any{"50%", "50%"}).([]any)
	if len(center) != 2 {
		return nil, what + " has a center that is not two numbers, [x, y]"
	}
	x, okX := lengthOf(center[0], c.w)
	y, okY := lengthOf(center[1], c.h)
	if !okX || !okY {
		return nil, fmt.Sprintf("%s has the center %s, which is neither pixels nor percents", what, shownValue(center))
	}
	radius := cmpAny(keyOf(o, "radius"), keyOf(unset, "radius"))
	if radius == nil {
		return nil, what + " names no radius, and how large the server draws one by itself is not known here: give it radius"
	}
	half := min(c.w, c.h) / 2
	one := func(v any) (any, bool) {
		n, ok := lengthOf(v, half)
		return pixels(n), ok
	}
	var moved any
	ok := true
	if list, isList := radius.([]any); isList {
		out := make([]any, len(list))
		for i, v := range list {
			var fine bool
			out[i], fine = one(v)
			ok = ok && fine
		}
		moved = out
	} else {
		moved, ok = one(radius)
	}
	if !ok {
		return nil, fmt.Sprintf("%s has the radius %s, which is neither pixels nor a percent", what, shownValue(radius))
	}
	return setKey(setKey(o, "center", []any{pixels(c.x + x), pixels(c.y + y)}), "radius", moved), ""
}

// cmpAny is the first of vs that is not nil.
func cmpAny(vs ...any) any {
	for _, v := range vs {
		if v != nil {
			return v
		}
	}
	return nil
}

// past is what to say of a part whose box, as its option wrote it, does
// not lie in a cell c long along s: one laid out in pixels for a larger
// chart. "" where it fits, or where its sides do not say.
func (s cellSpan) past(o obj, what string) string {
	near, hasNear := lengthOf(keyOf(o, s.near), s.long)
	far, hasFar := lengthOf(keyOf(o, s.far), s.long)
	size, hasSize := lengthOf(keyOf(o, s.size), s.long)
	from, to := 0.0, s.long
	switch {
	case hasNear && hasSize:
		from, to = near, near+size
	case hasFar && hasSize:
		from, to = s.long-far-size, s.long-far
	case hasNear && hasFar:
		from, to = near, s.long-far
	case hasNear:
		from = near
	default:
		return ""
	}
	if from >= -0.5 && to <= s.long+0.5 && to-from >= 1 {
		return ""
	}
	return fmt.Sprintf("%s lies from %s to %s along a panel %s %s: it was laid out for a larger chart", what, shownValue(pixels(from)), shownValue(pixels(to)), shownValue(pixels(s.long)), map[string]string{"left": "wide", "top": "high"}[s.near])
}

// arialBold is arial for bold text, a title's: Arial Bold's widths, as
// Arimo Bold's are.
var arialBold = [95]uint16{
	278, 333, 474, 556, 556, 889, 722, 238, 333, 333, 389, 584, 278, 333, 278, 278, // space to /
	556, 556, 556, 556, 556, 556, 556, 556, 556, 556, // 0 to 9
	333, 333, 584, 584, 584, 611, 975, // : to @
	722, 722, 722, 722, 667, 611, 778, 722, 278, 556, 722, 611, 833, // A to M
	722, 778, 667, 778, 722, 667, 611, 722, 667, 944, 667, 667, 611, // N to Z
	333, 278, 333, 584, 556, 333, // [ to `
	556, 611, 556, 611, 556, 333, 611, 611, 278, 278, 556, 278, 889, // a to m
	611, 611, 611, 611, 389, 556, 333, 611, 556, 778, 556, 556, 500, // n to z
	389, 280, 389, 584, // { to ~
}

// boldWidth is textWidth for bold text.
func boldWidth(s string, size float64) float64 {
	widest := 0.0
	for line := range strings.SplitSeq(s, "\n") {
		units := 0
		for _, r := range line {
			if r >= ' ' && r <= '~' {
				units += int(arialBold[r-' '])
			} else {
				units += 611
			}
		}
		widest = max(widest, float64(units)*size/1000)
	}
	return widest
}

// linesOf is how many lines s is written in.
func linesOf(s string) float64 {
	return float64(strings.Count(s, "\n") + 1)
}

// sizeIn is the number at path in o, or otherwise where it has none.
func sizeIn(o obj, otherwise float64, path ...string) float64 {
	var v any = o
	for _, k := range path {
		v = keyOf(objOf(v), k)
	}
	if n, ok := lengthOf(v, 0); ok && n > 0 {
		return n
	}
	return otherwise
}

// titleSize is a title's size as the server draws it, measured on the
// server's SVG: its text bold at 18, the line under it at 12, and both 5
// inside its left and top.
func titleSize(o obj) (drawnSize, bool) {
	text, _ := keyOf(o, "text").(string)
	sub, _ := keyOf(o, "subtext").(string)
	size := sizeIn(o, 18, "textStyle", "fontSize")
	w := boldWidth(text, size)
	if weight := keyOf(objOf(keyOf(o, "textStyle")), "fontWeight"); weight == "normal" || weight == "lighter" {
		w = textWidth(text, size)
	}
	h := size * linesOf(text)
	if sub != "" {
		subSize := sizeIn(o, 12, "subtextStyle", "fontSize")
		w = max(w, textWidth(sub, subSize))
		h += sizeIn(o, 10, "itemGap") + subSize*linesOf(sub)
	}
	return drawnSize{w, h, 5, 5}, text != "" || sub != ""
}

// titleBox are the keys that draw a title in a box, which a title for
// each of its lines would draw as many.
var titleBox = []string{"backgroundColor", "borderColor", "borderWidth", "padding"}

// titleLines is a title as the titles to move in its place: itself, or
// one for each of its lines, where it has more than one (a subtext
// under its text, or a text of several) and the server centres it
// across its chart by a word. The server centres each line of such a
// title, and a title in a cell is held by its left, where its lines
// would start as one: a subtext under a centred title stood 97 pixels
// left of where it stands alone, until this. Each line is put where
// the server draws it, measured on its SVG: a line of the text its
// font's size under the one before, the subtext the text's size under
// the top (one line's, whatever the text's lines) and the gap, and a
// title that is a subtext alone the gap under its own top. cellH is its
// cell's height, for a top in percent. A title held by its bottom or by
// a word down its chart, or drawn in a box, is left whole.
func titleLines(t obj, cellH float64) []obj {
	text, _ := keyOf(t, "text").(string)
	sub, _ := keyOf(t, "subtext").(string)
	var texts, subs []string
	if text != "" {
		texts = strings.Split(text, "\n")
	}
	if sub != "" {
		subs = strings.Split(sub, "\n")
	}
	left := keyOf(t, "left")
	centred := left == "center" || (left == nil && keyOf(t, "right") == nil)
	top, held := 15.0, keyOf(t, "top") == nil && keyOf(t, "bottom") == nil
	if v := keyOf(t, "top"); v != nil {
		top, held = lengthOf(v, cellH)
	}
	if len(texts)+len(subs) < 2 || !centred || !held || slices.ContainsFunc(titleBox, func(k string) bool { return keyOf(t, k) != nil }) {
		return []obj{t}
	}
	line := func(without, key, text string, top float64) obj {
		return setKey(setKey(setKey(t.without(without), key, text), "left", "center"), "top", pixels(top))
	}
	var out []obj
	size := sizeIn(t, 18, "textStyle", "fontSize")
	for i, s := range texts {
		out = append(out, line("subtext", "text", s, top+float64(i)*size))
	}
	if len(texts) > 0 {
		top += size
	}
	subSize := sizeIn(t, 12, "subtextStyle", "fontSize")
	for i, s := range subs {
		out = append(out, line("text", "subtext", s, top+float64(i)*subSize))
	}
	return out
}

// legendRoom is how wide a row of a legend may be in a chart whole wide
// before the server starts another, measured on the server's SVG (rows
// of chosen widths, to within 4 pixels): the width it names, and else
// what its left and right leave of the chart, less 5 inside each end.
func legendRoom(o obj, whole float64) float64 {
	if w, ok := lengthOf(keyOf(o, "width"), whole); ok && w > 0 {
		return w
	}
	left, _ := lengthOf(keyOf(o, "left"), whole)
	right, _ := lengthOf(keyOf(o, "right"), whole)
	return whole - left - right - 10
}

// legendSize is a legend's size as the server draws it, measured on the
// server's SVG: each name after its mark, 30 wide with the room between,
// a line's mark a pixel further in than a bar's, 8 between one name and
// the next, and all of it 5 inside the legend's left and top. A name
// that would end past room starts a row, 8 under the last, each row
// from the left of the widest. lines are the names drawn as lines. One
// with no names written (data) has no size known here.
func legendSize(o obj, lines map[string]bool, room float64) (drawnSize, bool) {
	names := legendNames(o)
	if len(names) == 0 {
		return drawnSize{}, false
	}
	size := sizeIn(o, 12, "textStyle", "fontSize")
	mark := sizeIn(o, 25, "itemWidth") + 5
	gap := sizeIn(o, 10, "itemGap") - 2
	row := max(sizeIn(o, 14, "itemHeight"), size)
	item := func(name string) float64 {
		w := mark + textWidth(name, size)
		if lines[name] {
			w++
		}
		return w
	}
	if keyOf(o, "orient") == "vertical" {
		w := 0.0
		for _, n := range names {
			w = max(w, item(n))
		}
		return drawnSize{w, row*float64(len(names)) + (gap+2)*float64(len(names)-1), 5, 5}, true
	}
	rows, widest, along := 1, 0.0, 0.0
	for i, n := range names {
		w := item(n)
		switch {
		case i == 0:
			along = w
		case along+gap+w > room:
			rows, along = rows+1, w
		default:
			along += gap + w
		}
		widest = max(widest, along)
	}
	return drawnSize{widest, row*float64(rows) + gap*float64(rows-1), 5, 5}, true
}

// legendNames is the names a legend's data lists, each a name or an
// object with one.
func legendNames(o obj) []string {
	list, _ := keyOf(o, "data").([]any)
	var names []string
	for _, e := range list {
		switch e := e.(type) {
		case string:
			names = append(names, e)
		case obj:
			if n, isText := keyOf(e, "name").(string); isText {
				names = append(names, n)
			}
		}
	}
	return names
}

// visualMapSize is a continuous visualMap's size as the server draws it,
// measured on the server's SVG: its bar, itemHeight long and itemWidth
// across, and a text at an end 10 from it, all of it 15 inside its left
// and top. Up the side the texts stand over and under the bar, centred
// on it. One in pieces has no size known here.
func visualMapSize(o obj) (drawnSize, bool) {
	if kind, _ := keyOf(o, "type").(string); kind != "" && kind != "continuous" {
		return drawnSize{}, false
	}
	long, thick := sizeIn(o, 140, "itemHeight"), sizeIn(o, 20, "itemWidth")
	size := sizeIn(o, 12, "textStyle", "fontSize")
	texts, _ := keyOf(o, "text").([]any)
	var ends []string
	for _, t := range texts {
		if s, isText := t.(string); isText && s != "" {
			ends = append(ends, s)
		}
	}
	if keyOf(o, "orient") == "horizontal" {
		w := long
		for _, t := range ends {
			w += 10 + textWidth(t, size)
		}
		return drawnSize{w, thick, 15, 15}, true
	}
	w := thick
	for _, t := range ends {
		w = max(w, textWidth(t, size))
	}
	// The bar is centred on its texts, so what is drawn begins where the
	// widest text does.
	return drawnSize{w, long + float64(len(ends))*(10+size), 15 - (w-thick)/2, 15}, true
}

// graphicSize is a graphic element's size where its own keys say: a
// text's by its letters, a rectangle's or an image's as written.
func graphicSize(o obj) (drawnSize, bool) {
	style, shape := objOf(keyOf(o, "style")), objOf(keyOf(o, "shape"))
	var w, h float64
	switch keyOf(o, "type") {
	case "text":
		text, _ := keyOf(style, "text").(string)
		size := sizeIn(style, 12, "fontSize")
		w = textWidth(text, size)
		if weight := keyOf(style, "fontWeight"); weight == "bold" || weight == "bolder" {
			w = boldWidth(text, size)
		}
		return drawnSize{w: w, h: size * linesOf(text)}, text != ""
	case "rect":
		w, h = sizeIn(shape, 0, "width"), sizeIn(shape, 0, "height")
	case "image":
		w, h = sizeIn(style, 0, "width"), sizeIn(style, 0, "height")
	}
	return drawnSize{w: w, h: h}, w > 0 && h > 0
}
