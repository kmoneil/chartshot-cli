package cli

import (
	"fmt"
	"math"
	"slices"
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

// footnoted is o with ask's footnote at its bottom left, in lines that
// stop short of the watermark, and the bottom of its plot, legend or
// sankey raised over them.
func footnoted(o obj, ask csvAsk) obj {
	if ask.footnote == "" {
		return o
	}
	scale, width := 1.0, 600
	if ask.slide {
		scale, width = 4.0/3, 800
	}
	if w := ask.givenWidth(); w > 0 {
		width = w
	}
	size := math.Round(11 * scale)
	// The watermark, charts.littleguy.dev, at the bottom right.
	lines := wrapWords(ask.footnote, float64(width)-32-140*scale, size)
	room := int(math.Ceil(float64(len(lines))*size*1.3)) + 6
	raise := func(v any) any {
		if n, ok := v.(int); ok {
			return n + room
		}
		return v
	}
	o = slices.Clone(o)
	if at := index(o, "grid"); at >= 0 {
		o[at].v = eachAxis(o[at].v, func(g obj) obj {
			if keyOf(g, "bottom") == lowestBottom(o[at].v) {
				g = setKey(g, "bottom", raise(keyOf(g, "bottom")))
			}
			return g
		})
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
			if s, ok := s.(obj); ok && keyOf(s, "type") == "sankey" {
				series[n] = setKey(s, "bottom", raise(keyOf(s, "bottom")))
			}
		}
		o = setKey(o, "series", series)
	}
	return setKey(o, "graphic", append(withoutFootnote(listOf(keyOf(o, "graphic"))), footnoteLines(lines, size)...))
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

// keptOver is o, laid over by a file, with each grid's bottom no lower than
// it was before (was): a file's grid, written before the footnote was,
// would pull the plot down over it.
func keptOver(o, was obj) obj {
	before := listOf(keyOf(was, "grid"))
	at := index(o, "grid")
	if at < 0 || len(before) == 0 {
		return o
	}
	n := 0
	o = slices.Clone(o)
	o[at].v = eachAxis(o[at].v, func(g obj) obj {
		if n < len(before) {
			if b, ok := keyOf(before[n], "bottom").(int); ok {
				if laid, ok := keyOf(g, "bottom").(int); ok && laid < b {
					g = setKey(g, "bottom", b)
				}
			}
		}
		n++
		return g
	})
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
