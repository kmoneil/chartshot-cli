package cli

import (
	"cmp"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/kmoneil/chartshot-cli/internal/report"
)

// splitNames is --order's names: what lies between its commas, trimmed.
func splitNames(list string) []string {
	var names []string
	for _, n := range splitList(list) {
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

// byOrdered is a with --order's names that are names in --by's column
// taken out of order as byOrder, the order of the series, panels, rows or
// groups that column draws, the rest after in the order met (t438, Kevin
// 2026-12-17): a Likert chart's groups and a heatmap's rows came in the
// order first met, and only a file sorted by hand changed it. A name of
// x's stays x's; one that is both is x's.
func (a csvAsk) byOrdered(t *csvTable) csvAsk {
	if a.by == "" || len(a.order) == 0 {
		return a
	}
	bi, bad := t.column("--by", a.by)
	if bad != nil {
		return a
	}
	var along, by []string
	inBy := map[string]bool{}
	for _, row := range t.rows {
		inBy[strings.TrimSpace(row[bi])] = true
	}
	alongX := map[string]bool{}
	if xi, bad := t.column("-x", a.x); a.x != "" && bad == nil {
		for _, row := range t.rows {
			alongX[strings.TrimSpace(row[xi])] = true
		}
	}
	for _, name := range a.order {
		if inBy[name] && !alongX[name] {
			by = append(by, name)
		} else {
			along = append(along, name)
		}
	}
	a.order, a.byOrder = along, by
	return a
}

// inOrder is names with those of order first, in its order, and the rest
// after in theirs.
func inOrder(names, order []string) []string {
	have := make(map[string]bool, len(names))
	for _, n := range names {
		have[n] = true
	}
	var out []string
	for _, n := range order {
		if have[n] {
			out = append(out, n)
		}
	}
	return distinct(append(out, names...))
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
		// Asked first: a time a row is as many names as rows, and none of
		// a scale.
		if !ask.grouped() || xKind != "labels" {
			return t, nil, nil
		}
		scale := scaleOf(distinct(names))
		if scale == nil {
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
	lower := inLower(ask.order)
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
	met := make(map[string]bool)
	for _, n := range names {
		if !met[n] {
			met[n] = true
			out = append(out, n)
		}
	}
	return out
}

// inLower is each of names in lower case.
func inLower(names []string) []string {
	lower := make([]string, len(names))
	for i, n := range names {
		lower[i] = strings.ToLower(n)
	}
	return lower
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
	places := make(map[string]int, len(order))
	for i, name := range order {
		if _, twice := places[name]; !twice {
			places[name] = i
		}
	}
	place := func(r int) int {
		if i, ok := places[strings.ToLower(strings.TrimSpace(t.rows[r][xi]))]; ok {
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

// A long table's rows give an x for each name, and one name's may begin
// after another's: 2025's months 02 to 12, then 2026's 01 to 03, met in
// the order 02, 03, 12, 01, drew January 2026 right of December, on a
// heatmap whose rows are the years, with nothing said (t471).

// alongOrder is the names along x, column xi, of a long table by column
// bi in an order that keeps each name's own: by number, or as a week or
// a year runs, where every name's rows rise so; else each x after those
// that come before it in any name's rows, in the order met where that
// leaves a choice. nil where that is the order met, or where two names
// put them in orders that cannot both be kept. With records, rows not in
// any order (--mean), numbers alone are put in theirs.
func (t *csvTable) alongOrder(xi, bi int, records bool) []string {
	var met []string
	place := map[string]int{}
	last := map[string]string{}
	before := map[string][]string{}
	for _, row := range t.rows {
		x, name := strings.TrimSpace(row[xi]), strings.TrimSpace(row[bi])
		if name == "" {
			continue
		}
		if _, seen := place[x]; !seen {
			place[x] = len(met)
			met = append(met, x)
		}
		if was, some := last[name]; some && was != x {
			before[x] = append(before[x], was)
		}
		last[name] = x
	}
	order := met
	if rank := rankOf(met); rank != nil && (records && isNumber(met[0]) || risesIn(rank, before)) {
		order = slices.Clone(met)
		slices.SortStableFunc(order, func(a, b string) int { return cmp.Compare(rank[a], rank[b]) })
	} else if !records {
		order = afterThose(met, before)
	}
	if slices.Equal(order, met) {
		return nil
	}
	return order
}

// isNumber is whether s is a number.
func isNumber(s string) bool {
	_, ok := finiteNumber(s)
	return ok
}

// rankOf is each of names' place where they are all numbers, all days or
// months by name (calendarPlaces), or all times of one form (timePlace);
// nil where they are not.
func rankOf(names []string) map[string]float64 {
	rank := make(map[string]float64, len(names))
	if places := calendarPlaces(names); places != nil {
		for i, name := range names {
			rank[name] = float64(places[i])
		}
		return rank
	}
	var form string
	for n, name := range names {
		v, ok := finiteNumber(name)
		as := "number"
		if !ok {
			v, as = timePlace(name)
		}
		if as == "" || n > 0 && as != form {
			return nil
		}
		rank[name], form = v, as
	}
	return rank
}

// quarterOf is a quarter with its year, either first: Q4 2025, 2025-Q4.
var quarterOf = regexp.MustCompile(`(?i)^(?:q([1-4])[ -]?(\d{4})|(\d{4})[ -]?q([1-4]))$`)

// timePlace is where a label that is a time but no date comes among those
// of its form: a time of day (08:30), a month of a year (Dec 2025) or a
// quarter of one; form is "" for any other.
func timePlace(name string) (at float64, form string) {
	name = strings.TrimSpace(name)
	if q := quarterOf.FindStringSubmatch(name); q != nil {
		year, _ := strconv.Atoi(q[2] + q[3])
		quarter, _ := strconv.Atoi(q[1] + q[4])
		return float64(4*year + quarter), "quarter"
	}
	for _, layout := range []string{"15:04", "15:04:05"} {
		if t, err := time.Parse(layout, name); err == nil {
			return t.Sub(t.Truncate(24 * time.Hour)).Seconds(), "clock"
		}
	}
	month, year, _ := strings.Cut(name, " ")
	month = strings.TrimSuffix(month, ".")
	if strings.EqualFold(month, "sept") {
		month = "Sep"
	}
	for _, layout := range []string{"Jan 2006", "January 2006", "Jan 06", "January 06"} {
		if t, err := time.Parse(layout, month+" "+year); err == nil {
			return float64(12*t.Year() + int(t.Month())), "month"
		}
	}
	return 0, ""
}

// risesIn is whether each x comes after those before it by its rank.
func risesIn(rank map[string]float64, before map[string][]string) bool {
	for x, those := range before {
		for _, was := range those {
			if rank[was] >= rank[x] {
				return false
			}
		}
	}
	return true
}

// afterThose is met with each x after those before holds of it, and
// else in the order met; met itself where they go in a circle.
func afterThose(met []string, before map[string][]string) []string {
	const open, done = 1, 2
	state := make(map[string]int, len(met))
	// next is how many of those before a name are done, so that each is
	// looked at once.
	next := make(map[string]int, len(met))
	out := make([]string, 0, len(met))
	for _, x := range met {
		for stack := []string{x}; len(stack) > 0; {
			top := stack[len(stack)-1]
			if state[top] == done {
				stack = stack[:len(stack)-1]
				continue
			}
			state[top] = open
			for next[top] < len(before[top]) && state[before[top][next[top]]] == done {
				next[top]++
			}
			switch at := next[top]; {
			case at == len(before[top]):
				state[top] = done
				out = append(out, top)
			case state[before[top][at]] == open:
				return met
			default:
				stack = append(stack, before[top][at])
			}
		}
	}
	return out
}
