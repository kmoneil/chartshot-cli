package cli

import (
	"fmt"
	"math"
	"slices"
	"strings"
)

// A line's y axis about its numbers (t162): from 0, a line of numbers
// that lie far from it is drawn in the top of the plot, its rise and fall
// small, over an empty band (89.910 € to 234.271 € left 40% of the plot
// empty, and the run edited it with jq). A line's height is no length,
// as a bar's is, so its axis need not start at 0; bars keep it, and so
// do stacked areas, which are parts of a whole from 0.

// offZero is whether the y axis of a line of the columns ys is drawn
// about their numbers in place of from 0: their numbers all on one side
// of 0, and the least of them, from 0, a third of the largest or more,
// so that from 0 a third of the plot or more lay empty under the lowest
// point; and some rise and fall in them, for an axis to be about: one
// number, or a line flat at one, stays from 0. Not with --from-zero or
// --min, which says where it starts, and only for --type line.
func (p csvPlot) offZero(ys []int) bool {
	if p.kind != "line" || p.fromZero || p.bounds.bottom != nil || p.logs("y") {
		return false
	}
	least, most, sign := math.Inf(1), 0.0, 0.0
	t := p.spanned()
	for _, i := range ys {
		for _, row := range t.rows {
			v, gap, ok := t.cell(i, row[i])
			switch {
			case !ok || gap:
				continue
			case v == 0, sign != 0 && math.Signbit(v) != math.Signbit(sign):
				return false
			}
			sign = v
			least, most = min(least, math.Abs(v)), max(most, math.Abs(v))
		}
	}
	return most > least && least*3 >= most
}

// offZeroed is the value axis y about its numbers where offZero says so
// of the columns ys, and whether it is.
func (p csvPlot) offZeroed(y obj, ys []int) (obj, bool) {
	if !p.offZero(ys) {
		return y, false
	}
	return append(y, kv{"scale", true}), true
}

// offZeroNote says the one y axis is drawn about its numbers, the
// columns ys, their range, and how to have 0.
func (p csvPlot) offZeroNote(ys []int) string {
	least, most := math.Inf(1), math.Inf(-1)
	t := p.spanned()
	var values []float64
	for _, i := range ys {
		for _, row := range t.rows {
			if v, gap, ok := t.cell(i, row[i]); ok && !gap {
				least, most = min(least, v), max(most, v)
				values = append(values, v)
			}
		}
	}
	unit, _ := t.axisUnit(ys...)
	// Rounded as a label rounds them (figuresOf): 137,59062 was said of
	// numbers --scale had made, labelled 137,59 (t414).
	places, _ := figuresOf(values, maxOf(t.places(ys)))
	mark := t.mark(ys[0])
	return fmt.Sprintf("the y axis runs about the numbers, %s to %s, not from 0, where a third of the plot or more lay empty under the line: --from-zero draws it from 0",
		labelText(least, places, mark, unit), labelText(most, places, mark, unit))
}

// maxOf is the largest of vs, 0 for none.
func maxOf(vs []int) int {
	most := 0
	for _, v := range vs {
		most = max(most, v)
	}
	return most
}

// fromZeroMistake is what is wrong with --from-zero as it was given, or
// "": it keeps a line's y axis at 0, and other types have theirs there
// already, or none.
func (a csvAsk) fromZeroMistake() string {
	switch {
	case !a.fromZero:
	case (a.target != "" || a.limit != "") && a.kind != "line":
		return "--from-zero keeps a line's y axis at 0, and --target and --limit draw bars, which start there; a line along dates, with --type line"
	case a.kind != "" && a.kind != "line" && a.kind != rangeKind:
		return "--from-zero keeps a line's y axis at 0, and is not --type " + a.kind + "'s"
	}
	return ""
}

// offZeroNotes is the note of the y axes drawn about their numbers: the
// one axis's, or those of --split's panels, each by its own numbers, but
// for --same-scale's one scale, which keeps 0.
func (p csvPlot) offZeroNotes() []string {
	// Small multiples have one y axis, as one plot has (compactScale).
	if !p.split || p.layout(p.splitLeft()).compact {
		if p.offZero(p.ys) {
			return []string{p.offZeroNote(p.ys)}
		}
		return nil
	}
	if p.sameScale {
		return nil
	}
	// Each panel's axis, named as it is over its panel: a long table's
	// by its name, Nord, which holds Umsatz (Nord) and Kosten (Nord).
	var names []string
	for n := range p.panelCount() {
		if p.offZero(p.inPanel(n)) {
			names = append(names, p.panelName(n))
		}
	}
	if len(names) == 0 {
		return nil
	}
	return []string{fmt.Sprintf("the y %s of %s %s about %s numbers, not from 0: --from-zero draws %s from 0",
		plural(len(names), "axis", "axes"), listed(names), plural(len(names), "runs", "run"), plural(len(names), "its", "their"), plural(len(names), "it", "them"))}
}

// fromZeroAfterAll is notes less the one that says the y axis is drawn
// about its numbers, where option's axis starts at 0 or under after all:
// --limit 2,8 takes it half a step under 2, to 0, and the note still
// named --from-zero (t316).
func fromZeroAfterAll(option obj, notes []string) []string {
	if least, ok := keyOf(objOf(keyOf(option, "yAxis")), "min").(float64); !ok || least > 0 {
		return notes
	}
	return slices.DeleteFunc(notes, func(n string) bool { return strings.HasPrefix(n, "the y axis runs about the numbers") })
}
