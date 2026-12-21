package cli

// A chart whose every bar has its number written on it needs no grid
// lines to read the numbers by, and one ran behind the number (t506): a
// strike through 8,264, which the server warns of when asked to check
// (W1217). A label's own ground would cover the line, but it is one
// colour, and one option is drawn on a light page and a dark one.

// ruledOff is o, p's chart, with no grid lines on each axis of numbers
// whose every series, of bars or of a line, has each number written. A
// stack keeps its lines, a part's number not being where its end stands;
// so do bars against a target, only those that miss it numbered, and
// numbers so close that the server leaves some out (hideOverlap).
func (p csvPlot) ruledOff(o obj) obj {
	if p.kind != "bar" && p.kind != "bar-horizontal" && p.kind != "line" {
		return o
	}
	axis, index := "yAxis", "yAxisIndex"
	if p.kind == "bar-horizontal" {
		axis, index = "xAxis", "xAxisIndex"
	}
	told := map[int]bool{}
	series, _ := keyOf(o, "series").([]any)
	for _, s := range series {
		at, _ := keyOf(s.(obj), index).(int)
		was, met := told[at]
		told[at] = (was || !met) && eachNumbered(s.(obj))
	}
	switch axes := keyOf(o, axis).(type) {
	case obj:
		if told[0] {
			return setKey(o, axis, unruled(axes))
		}
	case []any:
		out := make([]any, len(axes))
		for n, a := range axes {
			if out[n] = a; told[n] {
				out[n] = unruled(a.(obj))
			}
		}
		return setKey(o, axis, out)
	}
	return o
}

// unruled is the axis with no grid lines.
func unruled(axis obj) obj { return setKey(axis, "splitLine", obj{{"show", false}}) }

// eachNumbered is whether series s, in no stack, has the number of each
// of its points written.
func eachNumbered(s obj) bool {
	label, _ := keyOf(s, "label").(obj)
	layout, _ := keyOf(s, "labelLayout").(obj)
	if keyOf(label, "show") != true || keyOf(s, "stack") != nil || keyOf(layout, "hideOverlap") == true {
		return false
	}
	data, _ := keyOf(s, "data").(compact)
	for _, item := range data {
		it, _ := item.(obj)
		own, _ := keyOf(it, "label").(obj)
		if keyOf(own, "show") == false {
			return false
		}
	}
	return true
}
