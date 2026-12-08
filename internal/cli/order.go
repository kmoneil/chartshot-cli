package cli

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/kmoneil/chartshot-cli/internal/report"
)

// splitNames is --order's names: what lies between its commas, trimmed.
func splitNames(list string) []string {
	var names []string
	for _, n := range strings.Split(list, ",") {
		if n = strings.TrimSpace(n); n != "" {
			names = append(names, n)
		}
	}
	return names
}

// scales are the answers a survey asks for, each from its least to its
// most: names along x that are all of one scale are put in its order
// when their rows are counted, since the order they are met in (Agree,
// Strongly disagree, Neutral) reads as no scale at all.
var scales = [][]string{
	{"strongly disagree", "disagree", "somewhat disagree", "neutral", "neither agree nor disagree", "neither", "undecided", "somewhat agree", "agree", "strongly agree"},
	{"very dissatisfied", "dissatisfied", "somewhat dissatisfied", "neutral", "neither satisfied nor dissatisfied", "neither", "somewhat satisfied", "satisfied", "very satisfied"},
	{"never", "rarely", "seldom", "sometimes", "occasionally", "often", "usually", "very often", "always"},
	{"very poor", "poor", "fair", "average", "good", "very good", "excellent"},
	{"very unlikely", "unlikely", "neutral", "neither", "likely", "very likely"},
	{"very low", "low", "medium", "moderate", "high", "very high"},
	{"not at all", "slightly", "somewhat", "moderately", "very", "extremely"},
}

// scaleOf is the scale that holds every one of names, which are two or
// more, or nil.
func scaleOf(names []string) []string {
	if len(names) < 2 {
		return nil
	}
	for _, scale := range scales {
		if !slices.ContainsFunc(names, func(n string) bool { return !slices.Contains(scale, strings.ToLower(n)) }) {
			return scale
		}
	}
	return nil
}

// nameOrder is t with the names along x in the order asked for: --order's,
// or a scale's when the rows were counted and the names are all of one
// (scales). Names --order leaves out follow those it names, in the
// order they had, and a note says so.
func (t *csvTable) nameOrder(xi int, xKind string, ask csvAsk) (*csvTable, []string, *report.Report) {
	names := t.xNames(xi)
	switch {
	case len(ask.order) == 0:
		scale := scaleOf(distinct(names))
		if !ask.grouped() || xKind != "labels" || scale == nil {
			return t, nil, nil
		}
		ordered := t.inOrder(xi, scale)
		if slices.Equal(ordered.xNames(xi), names) {
			return t, nil, nil
		}
		first, last := ordered.rows[0][xi], ordered.rows[len(ordered.rows)-1][xi]
		return ordered, []string{fmt.Sprintf("%s's names are put in their scale's order, %s to %s: --order names another",
			t.header[xi], strings.TrimSpace(first), strings.TrimSpace(last))}, nil
	case xKind == "dates":
		return nil, nil, csvUsage("--order puts the names along x in order, and %s holds dates, which are drawn in date order", t.header[xi])
	}
	have := distinct(names)
	for _, n := range ask.order {
		if !slices.ContainsFunc(have, func(h string) bool { return strings.EqualFold(h, n) }) {
			return nil, nil, csvUsage("--order names `%s`, and %s holds no such name%s; it holds %s",
				n, t.header[xi], didYouMean(nearest(n, have)), listed(have))
		}
	}
	lower := make([]string, len(ask.order))
	for i, n := range ask.order {
		lower[i] = strings.ToLower(n)
	}
	var notes []string
	left := 0
	for _, h := range have {
		if !slices.Contains(lower, strings.ToLower(h)) {
			left++
		}
	}
	if left > 0 {
		notes = []string{fmt.Sprintf("--order names %d of %s's %d names: the other %s after them, in the file's order",
			len(have)-left, t.header[xi], len(have), plural(left, "one follows", fmt.Sprintf("%d follow", left)))}
	}
	return t.inOrder(xi, lower), notes, nil
}

// distinct is each of names once, in the order they are met.
func distinct(names []string) []string {
	var out []string
	for _, n := range names {
		if !slices.Contains(out, n) {
			out = append(out, n)
		}
	}
	return out
}

// xNames is the name along x of each row of t: column xi's cells, trimmed.
func (t *csvTable) xNames(xi int) []string {
	names := make([]string, len(t.rows))
	for r, row := range t.rows {
		names[r] = strings.TrimSpace(row[xi])
	}
	return names
}

// inOrder is t with its rows in the order of order, which is in lower
// case, by the name in column xi; rows whose name it does not hold come
// after, as they were.
func (t *csvTable) inOrder(xi int, order []string) *csvTable {
	place := func(r int) int {
		if i := slices.Index(order, strings.ToLower(strings.TrimSpace(t.rows[r][xi]))); i >= 0 {
			return i
		}
		return len(order)
	}
	at := make([]int, len(t.rows))
	for r := range at {
		at[r] = r
	}
	slices.SortStableFunc(at, func(a, b int) int { return cmp.Compare(place(a), place(b)) })
	out := *t
	out.rows, out.lines = make([][]string, len(at)), make([]int, len(at))
	for n, r := range at {
		out.rows[n], out.lines[n] = t.rows[r], t.lines[r]
	}
	return &out
}
