package cli

import (
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
)

// --footnote (t225): a line under the chart, small, at its bottom left,
// for its source or a note ("Fiscal year starts in April"). Runs put
// theirs in by hand as graphic text at each size, or outside the image.
// It is a graphic text of the option's, footnoteID, which --over finds
// in last month's file and draws again; the chart's bottom edge keeps
// room for it, and its lines wrap short of the watermark at the right.

// footnoteID is the id of the footnote's graphic element, by which a
// file's is told from its other graphics.
const footnoteID = "footnote"

// footnoteColour is the footnote's grey: the target line's, read on a
// white page and a dark one.
const footnoteColour = targetColour

// footnoteMistake is what is wrong with --footnote as it was given, or "".
func (a csvAsk) footnoteMistake() string {
	if a.footnote != "" && (a.kind == "sparkline" || a.kind == "number") {
		return "--footnote writes a line under a chart, and --type " + a.kind + " is drawn small, with no room for one"
	}
	return ""
}

// footnoteText is the text of the footnote in o's graphic, its lines
// one, "" for none.
func footnoteText(o obj) string {
	var lines []string
	for _, e := range listOf(keyOf(o, "graphic")) {
		if isFootnote(e) {
			style, _ := keyOf(e, "style").(obj)
			text, _ := keyOf(style, "text").(string)
			lines = append(lines, strings.Fields(text)...)
		}
	}
	return strings.Join(lines, " ")
}

// isFootnote is whether e is a line of the footnote: footnoteID, or the
// second line's footnote-2 and so on (footnoteLines).
func isFootnote(e obj) bool {
	id, _ := keyOf(e, "id").(string)
	return id == footnoteID || strings.HasPrefix(id, footnoteID+"-")
}

// footnoted is the footnote, --footnote's or else the file's (--over).
func (o *overlay) footnoted(given string) string {
	if given != "" || o == nil {
		return given
	}
	return footnoteText(o.option)
}

// footnoteLaid is ask's footnote in lines that stop short of the
// watermark, the size of their text, and the pixels they take from what
// is over them; none and 0 without one.
func (a csvAsk) footnoteLaid() (lines []string, size float64, room int) {
	if a.footnote == "" {
		return nil, 0, 0
	}
	scale, width := 1.0, 600
	if a.slide {
		scale, width = 4.0/3, 800
	}
	if w := a.givenWidth(); w > 0 {
		width = w
	}
	size = math.Round(11 * scale)
	// The watermark, charts.littleguy.dev, at the bottom right.
	lines = wrapWords(a.footnote, float64(width)-32-140*scale, size)
	return lines, size, int(math.Ceil(float64(len(lines))*size*1.3)) + 6
}

// footnoted is o with ask's footnote at its bottom left (footnoteLaid),
// and the bottom of its plot, its legend, or a sankey, a treemap, a pie
// or parallel axes raised over it: a treemap's boxes covered the words
// (t570).
func footnoted(o obj, ask csvAsk) obj {
	lines, size, room := ask.footnoteLaid()
	if room == 0 {
		return o
	}
	raise := func(v any) any {
		if n, ok := v.(int); ok {
			return n + room
		}
		return v
	}
	o = slices.Clone(o)
	graphics := withoutFootnote(listOf(keyOf(o, "graphic")))
	if at := index(o, "grid"); at >= 0 {
		// The volume's panel under the candles is of a height in pixels,
		// and what is over it moves with it: it was raised alone, into the
		// prices (t570).
		stacked := slices.ContainsFunc(listOf(o[at].v), func(g obj) bool { _, px := keyOf(g, "height").(int); return px })
		o[at].v = eachAxis(o[at].v, func(g obj) obj {
			if stacked || keyOf(g, "bottom") == lowestBottom(o[at].v) {
				g = setKey(g, "bottom", raise(keyOf(g, "bottom")))
			}
			return g
		})
		for n, g := range graphics {
			if g := objOf(g); stacked && index(g, "bottom") >= 0 {
				graphics[n] = setKey(g, "bottom", raise(keyOf(g, "bottom")))
			}
		}
	}
	if axes, ok := keyOf(o, "parallel").(obj); ok {
		o = setKey(o, "parallel", setKey(axes, "bottom", raise(keyOf(axes, "bottom"))))
	}
	if legend, ok := keyOf(o, "legend").(obj); ok && index(legend, "bottom") >= 0 {
		o = setKey(o, "legend", setKey(legend, "bottom", raise(keyOf(legend, "bottom"))))
	}
	// A heatmap's key of colours, under it.
	if key, ok := keyOf(o, "visualMap").(obj); ok && index(key, "bottom") >= 0 {
		o = setKey(o, "visualMap", setKey(key, "bottom", raise(keyOf(key, "bottom"))))
	}
	if series, ok := keyOf(o, "series").([]any); ok {
		series = slices.Clone(series)
		for n, s := range series {
			s := objOf(s)
			switch keyOf(s, "type") {
			case "sankey", "treemap":
				series[n] = setKey(s, "bottom", raise(keyOf(s, "bottom")))
			case "pie":
				series[n] = pieOver(s, room, ask)
			}
		}
		o = setKey(o, "series", series)
	}
	return setKey(o, "graphic", append(graphics, footnoteLines(lines, size)...))
}

// pieOver is the pie s smaller, its top where it was, where its lowest
// label would lie on the footnote's room pixels: three lines do on a
// slide. One of a line or two is clear of it as it is.
func pieOver(s obj, room int, ask csvAsk) obj {
	center, _ := keyOf(s, "center").([]any)
	radius, _ := keyOf(s, "radius").([]any)
	if len(center) != 2 || len(radius) != 2 {
		return s
	}
	width, height, label := 600.0, 400.0, 24.0
	if ask.slide {
		width, height, label = 800, 450, 32
	}
	if w := ask.givenWidth(); w > 0 {
		width = float64(w)
	}
	if h := ask.givenHeight(); h > 0 {
		height = float64(h)
	}
	share := func(v any) float64 {
		text, _ := v.(string)
		n, _ := strconv.ParseFloat(strings.TrimSuffix(text, "%"), 64)
		return n / 100
	}
	written := func(v float64) string { return formatNumber(math.Floor(100*v)) + "%" }
	middle, outer := share(center[1])*height, share(radius[1])*min(width, height)/2
	by := (middle + outer + label - (height - 8 - float64(room))) / 2
	if by <= 0 || by >= outer {
		return s
	}
	kept := (outer - by) / outer
	s = setKey(s, "center", []any{center[0], written((middle - by) / height)})
	return setKey(s, "radius", []any{written(share(radius[0]) * kept), written(share(radius[1]) * kept)})
}

// footnoteLines is a graphic text for each of the footnote's lines, the
// last 8 pixels over the bottom edge and each before it a line higher.
// One text of two lines, held by its bottom, was placed by the server as
// if one line tall, and its second line ran past the edge, cut, with a
// warning (t277); a line of its own is placed where it is asked to be.
func footnoteLines(lines []string, size float64) []any {
	step := int(math.Round(size * 1.3))
	out := make([]any, len(lines))
	for n, line := range lines {
		id := footnoteID
		if n > 0 {
			id = fmt.Sprintf("%s-%d", footnoteID, n+1)
		}
		out[n] = obj{{"id", id}, {"type", "text"}, {"left", 16}, {"bottom", 8 + step*(len(lines)-1-n)}, {"silent", true},
			{"style", obj{{"text", line}, {"fontSize", size}, {"fill", footnoteColour}}}}
	}
	return out
}

// lowestBottom is the least bottom of the grids, the one or the panels':
// those along the bottom edge, which the footnote is under.
func lowestBottom(grids any) any {
	var least any
	for _, g := range listOf(grids) {
		if b, ok := keyOf(g, "bottom").(int); ok {
			if l, ok := least.(int); !ok || b < l {
				least = b
			}
		}
	}
	return least
}

// withoutFootnote is a graphic's elements less the footnote's.
func withoutFootnote(elements []obj) []any {
	var out []any
	for _, e := range elements {
		if !isFootnote(e) {
			out = append(out, e)
		}
	}
	return out
}

// keptOver is o, laid over by a file, with each part's bottom no lower
// than it was before (was): a file's grid, treemap or parallel axes,
// written before the footnote was, would pull the plot down over it. The
// file's numbers are kept as it writes them, and were none of them
// looked at (t570).
func keptOver(o, was obj) obj {
	pixels := func(v any) (float64, bool) {
		switch v := v.(type) {
		case int:
			return float64(v), true
		case json.Number:
			f, err := v.Float64()
			return f, err == nil
		}
		return 0, false
	}
	o = slices.Clone(o)
	for i, e := range o {
		if !slices.Contains([]string{"grid", "parallel", "series", "graphic", "legend", "visualMap"}, e.k) {
			continue
		}
		before, n := listOf(keyOf(was, e.k)), -1
		o[i].v = eachAxis(e.v, func(part obj) obj {
			n++
			if n >= len(before) || keyOf(part, "type") != keyOf(before[n], "type") || keyOf(part, "id") != keyOf(before[n], "id") {
				return part
			}
			least, ok := pixels(keyOf(before[n], "bottom"))
			if laid, also := pixels(keyOf(part, "bottom")); ok && also && laid < least {
				return setKey(part, "bottom", keyOf(before[n], "bottom"))
			}
			return part
		})
	}
	return o
}

// wrapWords is text in lines of words no wider than width at size.
func wrapWords(text string, width, size float64) []string {
	var lines []string
	line := ""
	for _, word := range strings.Fields(text) {
		switch {
		case line == "":
			line = word
		case textWidth(line+" "+word, size) <= width:
			line += " " + word
		default:
			lines = append(lines, line)
			line = word
		}
	}
	return append(lines, line)
}
