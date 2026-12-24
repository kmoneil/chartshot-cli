package cli

import (
	"encoding/json"
	"regexp"
	"slices"
	"strings"
)

// A file csv wrote, laid over the next month's numbers (--over), holds
// more of its own month than its series' data (t553): the dates its axis
// is named for, the ends of an axis and of a colour scale, whiskers, a
// calendar's days, and the line of a limit the call gives another of.
// February was named 1–5 Jan 2026, under January's whiskers. All of it is
// csv's from the CSV, and left out of a file with numbers of its own; a
// part of an option, written by hand, has none, and is laid whole.

// lastData is what of a file's option is csv's from its CSV, not laid.
type lastData struct {
	// drawn is this month's option, as csv made it.
	drawn obj
	// whole is whether the file is a whole chart, its numbers in it.
	whole bool
	// aimed is whether the call gives --target or --limit, and marked
	// --mark or --mark-from: what they draw is the call's, as --title is.
	aimed, marked bool
	// level is the axis the numbers are on; reached whether the file's
	// was taken past its numbers, to a target's line or a whisker's end.
	level   string
	reached bool
	bounds  bounds
	// left is the keys left out that this month's differ from.
	left []string
}

func newLastData(drawn, file obj, ask csvAsk) *lastData {
	l := &lastData{drawn: drawn, bounds: ask.bounds, level: "yAxis",
		aimed: ask.target != "" || ask.limit != "", marked: len(ask.marks) > 0 || ask.markFrom != ""}
	if kind := keyOf(besideOf(keyOf(drawn, "xAxis"), 0), "type"); kind == "value" || kind == "log" {
		if keyOf(besideOf(keyOf(drawn, "yAxis"), 0), "type") != kind {
			l.level = "xAxis"
		}
	}
	for _, s := range listOf(keyOf(file, "series")) {
		l.whole = l.whole || keyOf(s, "data") != nil || keyOf(s, "links") != nil
		l.reached = l.reached || keyOf(s, "errorBar") != nil ||
			slices.ContainsFunc(anyList(keyOf(objOf(keyOf(s, "markLine")), "data")), l.isLevel)
	}
	return l
}

// besideOf is the n'th of v, a list of objects or one.
func besideOf(v any, n int) obj {
	if list := listOf(v); n < len(list) {
		return list[n]
	}
	return nil
}

// jsonText is v as the option is written.
func jsonText(v any) string {
	var b strings.Builder
	writeJSON(&b, v)
	return b.String()
}

// drop is o, the file's, without its key and those of with, which go with
// it; named among those left out, as at's, where was's is another.
func (l *lastData) drop(o, was obj, at, key string, with ...string) obj {
	v := keyOf(o, key)
	if v == nil {
		return o
	}
	if name := at + "." + key; jsonText(v) != jsonText(keyOf(was, key)) && !slices.Contains(l.left, name) {
		l.left = append(l.left, name)
	}
	o = o.without(key)
	for _, k := range with {
		o = o.without(k)
	}
	return o
}

// of is the file's v, the value of the option's key, without its data.
// nil where nothing of it is left to lay.
func (l *lastData) of(key string, v any) any {
	was := keyOf(l.drawn, key)
	each := func(f func(o, was obj) obj) any {
		n := -1
		return eachAxis(v, func(o obj) obj { n++; return f(o, besideOf(was, n)) })
	}
	switch key {
	case "xAxis", "yAxis":
		return each(func(o, was obj) obj { return l.axis(o, was, key) })
	case "visualMap":
		if l.whole && l.aimed && was == nil && slices.ContainsFunc(listOf(v), func(o obj) bool { return keyOf(o, "pieces") != nil }) {
			// The red of a line past its limit, and none is past it now.
			return nil
		}
		return each(func(o, was obj) obj {
			o = l.ends(o, was, key)
			if l.whole && was != nil {
				o = l.drop(o, was, key, "pieces", "seriesIndex", "dimension")
			}
			return o
		})
	case "calendar":
		return each(func(o, was obj) obj {
			if was == nil {
				return o
			}
			return l.drop(o, was, key, "range")
		})
	case "legend":
		return l.legend(v, objOf(was))
	case "series":
		return l.series(v)
	}
	return v
}

// ends is o, an axis of numbers or a colour scale, without the ends csv
// gives it, was's, or gave it then, to reach a target or a whisker: 50,
// for a limit of 40, cut off the next month's 60. An end --max or --min
// gives now is the call's over a part written by hand too.
func (l *lastData) ends(o, was obj, at string) obj {
	for key, given := range map[string]*float64{"min": l.bounds.bottom, "max": l.bounds.top} {
		if given != nil && jsonText(keyOf(was, key)) == jsonText(*given) || l.whole && (keyOf(was, key) != nil || at == l.level && l.reached) {
			o = l.drop(o, was, at, key, "interval", "text")
		}
	}
	return o
}

// axis is o, the file's axis key, without the dates it is named for and,
// along time, where it starts and how its labels are written for them.
func (l *lastData) axis(o, was obj, key string) obj {
	kind := keyOf(o, "type")
	if kind == nil {
		kind = keyOf(was, "type")
	}
	if kind != "time" && kind != "category" {
		o = l.ends(o, was, key)
	}
	if !l.whole {
		return o
	}
	if name, _ := keyOf(o, "name").(string); datesNamed.MatchString(name) {
		o = l.drop(o, was, key, "name", "nameLocation", "nameGap")
	}
	if kind != "time" {
		return o
	}
	for _, end := range []string{"min", "max", "minInterval"} {
		// One typed as a date, "2026-01-01", is a hand's.
		if _, ok := keyOf(o, end).(json.Number); ok {
			o = l.drop(o, was, key, end)
		}
	}
	if label, ok := keyOf(o, "axisLabel").(obj); ok {
		if f := keyOf(label, "formatter"); f != nil && slices.ContainsFunc(timeLabels, func(own any) bool { return jsonText(own) == jsonText(f) }) {
			o = setKey(o, "axisLabel", l.drop(label, objOf(keyOf(was, "axisLabel")), key+".axisLabel", "formatter"))
		}
	}
	return o
}

// datesNamed is an axis's name that is its dates, as yearNamed gives it:
// 2026, 4–20 Jan 2026, 29 Dec 2025 – 4 Jan 2026, 2026年1月4日–20日.
var datesNamed = regexp.MustCompile(`^([12]\d{3}|(\d{1,2}( \pL+)?( [12]\d{3})?(–| – ))?\d{1,2} \pL+ [12]\d{3}|[12]\d{3}年\d{1,2}月\d{1,2}日(–[\d年月]+日)?)$`)

// scoreNamed is a curve's name with its score in it, or a base rate with
// its number: x (AUC 0.550), Base rate 0.5 (curves).
var scoreNamed = regexp.MustCompile(`^(.*) \((?:AUC|AP) [\d.]+\)$|^(Base rate) [\d.]+$`)

// nameNow is name, a series' in the file, as csv names it this month
// where a number of its data is in it, and else as it is: January's curve
// was drawn beside February's, of another name.
func (l *lastData) nameNow(name string) string {
	m := scoreNamed.FindStringSubmatch(name)
	if m == nil || !l.whole {
		return name
	}
	for _, s := range listOf(keyOf(l.drawn, "series")) {
		own, _ := keyOf(s, "name").(string)
		if now := scoreNamed.FindStringSubmatch(own); now != nil && now[1] == m[1] && now[2] == m[2] {
			return own
		}
	}
	return name
}

// legend is the file's legend, v, its names this month's, without the red
// entry of what missed the target the call gives now, and with this
// month's; nil where that entry was all it was drawn for, and csv draws
// none, or lists no names.
func (l *lastData) legend(v any, was obj) any {
	o, ok := v.(obj)
	names := slices.Clone(anyList(keyOf(o, "data")))
	if !ok || !l.whole || names == nil {
		return v
	}
	for n, e := range names {
		if name, ok := e.(string); ok {
			names[n] = l.nameNow(name)
		}
	}
	if !l.aimed {
		return setKey(o, "data", names)
	}
	named := func(list []any) []any {
		return slices.DeleteFunc(slices.Clone(list), func(e any) bool { return keyOf(objOf(e), "icon") != nil })
	}
	kept := named(names)
	if len(kept) < len(names) && keyOf(was, "data") == nil {
		if was == nil {
			return nil
		}
		return o.without("data")
	}
	for _, e := range anyList(keyOf(was, "data")) {
		if keyOf(objOf(e), "icon") != nil {
			kept = append(kept, e)
		}
	}
	return setKey(o, "data", kept)
}

// series is the file's series, v, their names this month's, without the
// one of no bars that gave the legend its red entry (legendOnly).
func (l *lastData) series(v any) any {
	list, ok := v.([]any)
	if !ok || !l.whole {
		return v
	}
	list = slices.Clone(list)
	for n, e := range list {
		if name, _ := keyOf(objOf(e), "name").(string); l.nameNow(name) != name {
			list[n] = setKey(objOf(e), "name", l.nameNow(name))
		}
	}
	if !l.aimed {
		return list
	}
	return slices.DeleteFunc(list, func(e any) bool {
		data := anyList(keyOf(objOf(e), "data"))
		return len(data) == 1 && keyOf(objOf(e), "type") == "scatter" && jsonText(keyOf(objOf(data[0]), "symbolSize")) == "0" &&
			keyOf(objOf(keyOf(objOf(e), "itemStyle")), "color") == missedColour
	})
}

// ofSeries is v, the file's key of a series, without its data, was csv's
// there. nil where nothing of it is left to lay.
func (l *lastData) ofSeries(key string, v, was any) any {
	o, ok := v.(obj)
	if !ok {
		return v
	}
	beside, drawn := was.(obj)
	switch key {
	case "errorBar":
	case "markPoint":
		// A mark's words where the line has a gap (withGapMarks).
		if !l.whole || !l.marked {
			return v
		}
	case "markLine", "markArea":
		return l.marks(key, o, beside)
	default:
		return v
	}
	o = l.drop(o, beside, "series."+key, "data")
	if !drawn {
		return nil
	}
	return o
}

// marks is the file's lines or bands across a series, o, after csv's own
// of them, was: less those of a target or marks the call gives now, which
// are its own (limit 4 was drawn and named over --limit 5), and with the
// rest, a band typed over an outage. nil where none is left.
func (l *lastData) marks(key string, o, was obj) any {
	all := anyList(keyOf(o, "data"))
	kept := all
	if l.whole {
		kept = slices.DeleteFunc(slices.Clone(all), l.givenNow)
	}
	own := anyList(keyOf(was, "data"))
	if len(kept) < len(all) {
		o = l.drop(o, was, "series."+key, "data")
		if len(kept) == 0 && was == nil {
			return nil
		}
		if label, ok := keyOf(o, "label").(obj); ok && l.aimed && writtenOut(label) {
			o = setKey(o, "label", label.without("formatter"))
		}
	}
	if len(own)+len(kept) == 0 {
		return o
	}
	return setKey(o, "data", slices.Concat(own, kept))
}

// givenNow is whether e, a line or a band's two ends in the file, is one
// the call gives its own of: a target's level or the red of a stretch
// past it, or a mark's place.
func (l *lastData) givenNow(e any) bool {
	if pair := anyList(e); len(pair) > 0 {
		e = pair[0]
	}
	if l.isLevel(e) || keyOf(objOf(keyOf(objOf(e), "itemStyle")), "color") == missedBand {
		return l.aimed
	}
	return l.marked && (keyOf(objOf(e), "xAxis") != nil || keyOf(objOf(e), "yAxis") != nil)
}

// isLevel is whether e, a line's place, is a number on the axis of them.
func (l *lastData) isLevel(e any) bool { return keyOf(objOf(e), l.level) != nil }
