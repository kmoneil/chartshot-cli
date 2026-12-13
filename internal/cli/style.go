package cli

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/kmoneil/chartshot-cli/internal/report"
)

// --style (t224): one look for a set of charts written by hand, kept in
// a file and laid under each as it is sent. Two runs of a round held a
// house style over eight images, and one palette and text size over
// five, with a script of shared constants: csv --over lays a file over
// the option csv makes, and nothing did it for an option of one's own.
//
// A style is laid under a chart, where --over's file is laid over
// csv's: it fills in what the chart leaves out, and a key the chart
// sets is the chart's, so one chart of the set may differ (the one that
// needs a legend). stderr names each such key, since a chart that sets
// a colour by habit would else lose the set's without a word.

// styleHelp is the part of render's, validate's and url's help on --style.
const styleHelp = "A style under each chart (--style):\n" +
	"--style FILE lays an option, or a part of one, under the chart's: the look\n" +
	"of a set of charts in one file (colours, text sizes, the grid, where the\n" +
	"title sits). It fills in what a chart leaves out; a key the chart sets is\n" +
	"the chart's, and stderr names each that differs. Its colours, background,\n" +
	"textStyle and graphic go to every chart, and the rest to a chart that has\n" +
	"that part: a title's where there is a title, an axis's where there are\n" +
	"axes, and the grid with them. In its series, an entry with a name is that\n" +
	"series' in any chart, one with a type alone every series' of the type, and\n" +
	"one with neither every series'. A style has no data. A style that is the\n" +
	"server's body gives its settings too, where no flag or chart's file does.\n"

// styleNoData are the keys of a style that are left out wherever they
// are: a chart's numbers and names, which are no part of a look.
var styleNoData = []string{"data", "links", "nodes"}

// readStyle reads --style's file, less the data it holds, and a note of
// what that was; nil for none. inputs are the charts it is laid under.
func readStyle(ctx context.Context, inv *Invocation, name string, inputs []string) (*overlay, []string, *report.Report) {
	if name == "" {
		return nil, nil, nil
	}
	if name == "-" && slices.Contains(inputs, "-") {
		rep := inv.usagef("--style - and the chart - would both be read from stdin: give one of them as a file")
		return nil, nil, &rep
	}
	style, bad := readPart(ctx, inv, "--style", name)
	if bad != nil {
		return nil, nil, bad
	}
	var dropped []string
	style.option, _ = withoutData(style.option, "", &dropped).(obj)
	if len(dropped) == 0 {
		return style, nil, nil
	}
	return style, []string{fmt.Sprintf("left out %s's %s: a style has no data, which is each chart's own", style.shown, some(dropped, 4))}, nil
}

// withoutData is v, a value of a style at path, less every key of
// styleNoData under it, each named in dropped by its path.
func withoutData(v any, path string, dropped *[]string) any {
	switch v := v.(type) {
	case obj:
		out := make(obj, 0, len(v))
		for _, e := range v {
			at := strings.TrimPrefix(path+"."+e.k, ".")
			if slices.Contains(styleNoData, e.k) {
				*dropped = append(*dropped, at)
				continue
			}
			out = append(out, kv{e.k, withoutData(e.v, at, dropped)})
		}
		return out
	case []any:
		out := make([]any, len(v))
		for n, e := range v {
			out[n] = withoutData(e, fmt.Sprintf("%s[%d]", path, n), dropped)
		}
		return out
	}
	return v
}

// some is the first most of items, listed, and how many more there are.
func some(items []string, most int) string {
	if len(items) <= most {
		return listed(items)
	}
	return fmt.Sprintf("%s and %d more", strings.Join(items[:most], ", "), len(items)-most)
}

// styled is a chart's file with style laid under its option, and the
// note of the keys the chart keeps where the style's differ. A file
// whose option is no object is left as it is, for the server to refuse.
func styled(f chartFile, style *overlay, input string) (chartFile, []string) {
	f, kept := keptKeys(f, style)
	return f, keptNote([]string{input}, kept, style)
}

// keptNote says of the files inputs that each keeps its own keys kept
// where style's differ, or nothing where none is kept.
func keptNote(inputs, kept []string, style *overlay) []string {
	if len(kept) == 0 {
		return nil
	}
	if len(inputs) == 1 {
		return []string{fmt.Sprintf("%s keeps its own %s, where %s's differs", shownInput(inputs[0]), some(kept, 6), style.shown)}
	}
	shown := make([]string, len(inputs))
	for n, in := range inputs {
		shown[n] = shownInput(in)
	}
	return []string{fmt.Sprintf("%s keep their own %s, where %s's differs", some(shown, 3), some(kept, 6), style.shown)}
}

// keptKeys is styled's work: the file with style laid under it, and the
// keys it keeps where the style's differ.
func keptKeys(f chartFile, style *overlay) (chartFile, []string) {
	if style == nil {
		return f, nil
	}
	f.set = f.set.or(style.set)
	o, isObj := orderedObject(f.option)
	if !isObj {
		return f, nil
	}
	var kept []string
	out := slices.Clone(o)
	for _, e := range style.option {
		own := keyOf(o, e.k)
		switch {
		case e.k == "series":
			if own != nil {
				out = setKey(out, e.k, styledSeries(own, e.v, &kept))
			}
		case e.k == "graphic":
			out = setKey(out, e.k, styledGraphic(own, e.v, &kept))
		case own != nil:
			out = setKey(out, e.k, laidUnder(own, e.v, e.k, &kept))
		case styleAdds(e.k, e.v, o):
			out = append(out, e)
		}
	}
	var b strings.Builder
	writeJSON(&b, out)
	f.option = []byte(b.String())
	return f, kept
}

// styleAdds is whether a style's key k, which the chart o has none of,
// is added to it: a colour or another plain value, the text's style,
// and the grid of a chart on axes. A part the chart does not have (a
// legend, an axis, a visualMap) is not given it: an axis's style under
// a pie would draw the pie an axis.
func styleAdds(k string, v any, o obj) bool {
	switch k {
	case "color", "textStyle":
		return true
	case "grid":
		return keyOf(o, "xAxis") != nil || keyOf(o, "yAxis") != nil
	}
	switch v := v.(type) {
	case obj:
		return false
	case []any:
		return !slices.ContainsFunc(v, isObj)
	}
	return true
}

// laidUnder is own, a chart's value at path, with style's laid under
// it: two objects merged, the chart's key the chart's and the style's
// added where it has none; an object under each of a list of them (a
// chart's two y axes, a dashboard's titles); a list of objects under a
// list by place, or its first under a lone object; and anything else
// the chart's, named in kept where the style's differs.
func laidUnder(own, style any, path string, kept *[]string) any {
	var out any
	switch s := style.(type) {
	case obj:
		out = objectUnder(own, s, path, kept)
	case []any:
		if slices.ContainsFunc(s, isObj) {
			out = listUnder(own, s, path, kept)
		}
	}
	if out != nil {
		return out
	}
	if !writtenAlike(own, style) {
		*kept = append(*kept, path)
	}
	return own
}

// objectUnder is laidUnder of a style's object: merged under the
// chart's object, or laid under each object of its list; nil where own
// is neither.
func objectUnder(own any, style obj, path string, kept *[]string) any {
	switch o := own.(type) {
	case obj:
		out := slices.Clone(o)
		for _, e := range style {
			if have := keyOf(o, e.k); have != nil {
				out = setKey(out, e.k, laidUnder(have, e.v, path+"."+e.k, kept))
			} else {
				out = append(out, e)
			}
		}
		return out
	case []any:
		if !slices.ContainsFunc(o, isObj) {
			return nil
		}
		out := slices.Clone(o)
		for n, e := range o {
			if isObj(e) {
				out[n] = laidUnder(e, style, fmt.Sprintf("%s[%d]", path, n), kept)
			}
		}
		return out
	}
	return nil
}

// listUnder is laidUnder of a style's list of objects: under the
// chart's list by place, or its first under a lone object; nil where
// own is neither.
func listUnder(own any, style []any, path string, kept *[]string) any {
	switch o := own.(type) {
	case obj:
		return laidUnder(o, style[0], path, kept)
	case []any:
		out := slices.Clone(o)
		for n := range min(len(o), len(style)) {
			out[n] = laidUnder(o[n], style[n], fmt.Sprintf("%s[%d]", path, n), kept)
		}
		return out
	}
	return nil
}

// writtenAlike is whether a and b are written alike.
func writtenAlike(a, b any) bool {
	var x, y strings.Builder
	writeJSON(&x, a)
	writeJSON(&y, b)
	return x.String() == y.String()
}

// styledSeries is a chart's series with a style's laid under each: the
// entries with neither a name nor a type under every series, those with
// a type under each series of it, and those with a name under the
// series of that name (of that type too, where it gives one), the more
// particular over the less. By place means nothing across a set, and
// no series is added: they are the chart's.
func styledSeries(own, style any, kept *[]string) any {
	entries := listOf(style)
	if one, ok := style.(obj); ok {
		entries = []obj{one}
	}
	lone, isLone := own.(obj)
	list, _ := own.([]any)
	if isLone {
		list = []any{lone}
	}
	if list == nil {
		return own
	}
	out := slices.Clone(list)
	for n, e := range list {
		s, ok := e.(obj)
		if !ok {
			continue
		}
		name, _ := keyOf(s, "name").(string)
		kind, _ := keyOf(s, "type").(string)
		var look any
		for _, rank := range []int{0, 1, 2} {
			for _, entry := range entries {
				if styleRank(entry, name, kind) == rank {
					look = lay(look, entry.without("name").without("type"), "series", new([]string))
				}
			}
		}
		if look != nil {
			out[n] = laidUnder(s, look, "series "+seriesName(name, n), kept)
		}
	}
	if isLone {
		return out[0]
	}
	return out
}

// styleRank is how particular a style's series entry is to a series of
// name and kind: 0 where it names neither, 1 its type alone, 2 its
// name, and -1 where it is another series'.
func styleRank(entry obj, name, kind string) int {
	n, _ := keyOf(entry, "name").(string)
	k, _ := keyOf(entry, "type").(string)
	switch {
	case k != "" && k != kind, n != "" && n != name:
		return -1
	case n != "":
		return 2
	case k != "":
		return 1
	}
	return 0
}

// styledGraphic is a chart's graphic with a style's: an element of the
// style's whose id an element of the chart has is laid under that one
// (a source line's place and size, its words the chart's), and any
// other is added after the chart's, a mark every chart of the set has.
func styledGraphic(own, style any, kept *[]string) any {
	elements := listOf(style)
	if one, ok := style.(obj); ok {
		elements = []obj{one}
	}
	var out []any
	switch o := own.(type) {
	case obj:
		out = []any{o}
	case []any:
		out = slices.Clone(o)
	}
	for _, e := range elements {
		id := keyOf(e, "id")
		at := slices.IndexFunc(out, func(v any) bool { return id != nil && keyOf(objOf(v), "id") == id })
		if at < 0 {
			out = append(out, e)
			continue
		}
		out[at] = laidUnder(out[at], e, fmt.Sprintf("graphic %v", id), kept)
	}
	return out
}

// noted is rep with notes ahead of its own, what was done to its input
// before it was sent, said first on stderr as command and kept in the
// report. With none, rep as it is: a report without --style has no
// notes key.
func noted(rep report.Report, command string, notes []string) report.Report {
	if len(notes) == 0 {
		return rep
	}
	var ahead strings.Builder
	for _, n := range notes {
		fmt.Fprintf(&ahead, "chartshot %s: %s\n", command, n)
	}
	// Before what an input of several said of itself: the run's own.
	rep.Notes = append(slices.Clone(notes), rep.Notes...)
	rep.Ahead = ahead.String() + rep.Ahead
	return rep
}
