package cli

import (
	"cmp"
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/kmoneil/chartshot-cli/internal/exitcode"
	"github.com/kmoneil/chartshot-cli/internal/report"
)

// sankeyAsk is what is wrong with the options given beside --type
// sankey, or with --to given without it; "" for nothing.
func (a csvAsk) sankeyMistake() string {
	switch {
	case a.kind == dependencyKind:
		// --to is what each row depends on (dependencyColumns).
	case a.kind != "sankey" && a.to != "":
		return "--to names where a sankey's flows end, or what a dependency matrix's rows depend on, and --type is neither sankey nor dependencies"
	case a.kind != "sankey":
	case a.name != "":
		return "--name names a series for the legend, and a sankey has none: its names are the file's own"
	case a.split:
		return "--split puts each series in its own panel, and a sankey is one drawing of flows"
	case a.every != "":
		return "--every puts dates into periods, and a sankey's rows are flows, from a name to a name"
	case a.by != "":
		return "--by names a long table's series, and a sankey's rows are flows: -x is where each starts, --to where it ends, -y its size"
	}
	return ""
}

// flow is one of a sankey's links: so much from a name to a name.
type flow struct {
	from, to string
	value    float64
}

// sankey is the option that draws t as flows: a row for each, from the
// name in column xi to the name in --to's column (the first other
// column that is not numbers when not given), as wide as its number in
// -y's column (the one column of numbers when not given).
func (t *csvTable) sankey(xi int, ask csvAsk, around string, readNotes []string) report.Report {
	ti, vi, leftOut, bad := t.sankeyColumns(xi, ask)
	if bad != nil {
		return *bad
	}
	readNotes = append(readNotes, t.numberNotes([]int{vi})...)
	flows, notes, bad := t.flows(xi, ti, vi)
	if bad != nil {
		return *bad
	}
	var names []string
	for _, f := range flows {
		for _, n := range []string{f.from, f.to} {
			if !slices.Contains(names, n) {
				names = append(names, n)
			}
		}
	}
	if loop := loopIn(flows); loop != nil {
		return *invalidCSV(fmt.Sprintf("%s's flows run in a circle, %s, and a sankey's run one way, from left to right",
			t.shown, strings.Join(loop, " to ")), "take out one of those rows, or name its end another name (Returns, not "+loop[0]+")")
	}

	// Each name is written with how much flows through it, in the unit
	// taken off the numbers: the bands alone say neither how much nor of
	// what. The server's {c} is empty on a sankey, so the amount is
	// worked out here and written whole.
	t, _, bad = t.withUnits([]int{vi}, ask, false)
	if bad != nil {
		return *bad
	}
	unit, unitNote := t.axisUnit(vi)
	if unit == "" {
		unit = "{value}"
	}
	places := t.places([]int{vi})[0]
	amount := func(v float64) string { return strings.Replace(unit, "{value}", grouped3(v, places, t.mark(vi)), 1) }
	labels := map[string]string{}
	for _, n := range names {
		labels[n] = n + "  " + amount(through(flows, n))
		// One that gives out more than reaches it is written with both,
		// in the flow's direction, its name between them: 420,000 →
		// checkout → 605,000. Written with the larger alone, it read as
		// what reached it, and runs edited the label by hand after each
		// csv (t178); written name first, checkout  420,000 → 605,000, the
		// two numbers side by side read as growth over time (t247). An
		// arrow, not words: the chart has the file's words and none of
		// csv's own.
		if in, out := inOut(flows, n); in > 0 && out > in && amount(in) != amount(out) {
			labels[n] = amount(in) + " → " + n + " → " + amount(out)
		}
	}
	notes = append(notes, uneven(flows, names, places, t.mark(vi))...)
	// Room on the right for the names of where the flows end, which are
	// written beside their bars.
	ends := 0
	for _, n := range names {
		if !slices.ContainsFunc(flows, func(f flow) bool { return f.from == n }) {
			ends = max(ends, len([]rune(labels[n])))
		}
	}
	top := 20
	o := obj{}
	if ask.title != "" {
		o = append(o, kv{"title", obj{{"text", ask.title}, {"left", 16}, {"top", 12}}})
		top = 52
	}
	room := sankeyRoom(flows, names, labels, ends, ask)
	notes = append(notes, nonEmpty([]string{room.note})...)
	colours, series, said, bad := room.series(names, flows, labels, ask.highlight)
	if bad != nil {
		return *bad
	}
	notes = append(notes, said...)
	if colours != nil {
		o = append(obj{{"color", colours}}, o...)
	}
	o = append(o, kv{"series", []any{slices.Concat(
		obj{{"type", "sankey"}, {"left", max(16, room.left)}, {"right", 24 + 7*ends}, {"top", top}, {"bottom", 20}}, series)}})
	o = withDescription(o, ledByTitle(ask.givenTitle(), sankeySaid(fmt.Sprintf("Sankey chart of %s by %s and %s, %d %s between %d names",
		spaced(t.header[vi]), spaced(t.header[xi]), spaced(t.header[ti]), len(flows), plural(len(flows), "flow", "flows"), len(names)), flows, names, amount)))

	o, laid, bad := dressed(o, ask)
	if bad != nil {
		return *bad
	}
	notes = slices.Concat(notes, laid, ask.slideNotes(0))
	text := format(o)
	summary := fmt.Sprintf("sankey of %s, each row a flow from its %s to its %s: %d %s between %d names, %d %s",
		t.header[vi], t.header[xi], t.header[ti], len(flows), plural(len(flows), "flow", "flows"), len(names),
		len(t.rows), plural(len(t.rows), "row", "rows"))
	notes = slices.Concat([]string{summary}, nonEmpty([]string{around}), readNotes, notes, nonEmpty([]string{unitNote}), ask.sizeNote(text, "labels", false, 1))
	notes, aside := csvAside(notes, 1)
	rep := report.Report{Option: json.RawMessage(text), Text: text, Aside: aside, Warnings: leftOut, Notes: notes}
	if len(leftOut) > 0 {
		rep.Exit = exitcode.Warnings
	}
	return ask.carry(rep, 0)
}

// sankeyColumns are the column of the names the flows end at and the
// column of their sizes.
func (t *csvTable) sankeyColumns(xi int, ask csvAsk) (ti, vi int, leftOut []report.Warning, bad *report.Report) {
	ti = -1
	if ask.to != "" {
		if ti, bad = t.column("--to", ask.to); bad != nil {
			return 0, 0, nil, bad
		}
		if ti == xi {
			return 0, 0, nil, csvUsage("--to names %s, which is where the flows start (-x): a flow goes from one column's name to another's", ask.to)
		}
	} else {
		for i := range t.header {
			if i != xi && !t.numeric(i) && t.leftOutNote(i) == "" {
				ti = i
				break
			}
		}
		if ti < 0 {
			return 0, 0, nil, invalidCSV(fmt.Sprintf("%s has no column of names besides %s for the flows to end at", t.shown, t.header[xi]),
				"a sankey reads a row for each flow: from, to, value; --to names the column the flows end at")
		}
	}
	var ys []int
	if ask.y != "" {
		if ys, bad = t.named(ask.y, xi); bad != nil {
			return 0, 0, nil, bad
		}
	} else {
		if ys, leftOut, bad = t.numberColumns(xi); bad != nil {
			return 0, 0, nil, bad
		}
		ys = slices.DeleteFunc(ys, func(i int) bool { return i == ti })
		leftOut = slices.DeleteFunc(leftOut, func(w report.Warning) bool { return w.Path == t.header[ti] })
	}
	switch {
	case len(ys) == 0:
		return 0, 0, nil, invalidCSV(fmt.Sprintf("%s has no column of numbers for the flows' sizes", t.shown),
			"a sankey reads a row for each flow: from, to, value; -y names the column of sizes")
	case len(ys) > 1:
		names := make([]string, len(ys))
		for c, i := range ys {
			names[c] = t.header[i]
		}
		return 0, 0, nil, csvUsage("a sankey draws one column of sizes, and %d could be it (%s): give -y one of them", len(ys), strings.Join(names, ", "))
	case ys[0] == ti:
		return 0, 0, nil, csvUsage("-y and --to both name %s: one is the flows' sizes, the other where they end", t.header[ti])
	}
	return ti, ys[0], leftOut, nil
}

// flows are t's rows as links, in the file's order, the rows from one
// name to the same other added up; with notes on rows left out for
// having no size or a name missing. A size below nothing is refused.
func (t *csvTable) flows(xi, ti, vi int) ([]flow, []string, *report.Report) {
	var flows []flow
	gaps, nameless, same, joined, all := 0, 0, 0, 0, 0.0
	var joinedAt []string
	for r, row := range t.rows {
		from, to := strings.TrimSpace(row[xi]), strings.TrimSpace(row[ti])
		v, _ := t.value(vi, row[vi]).(float64)
		switch {
		case t.value(vi, row[vi]) == nil || v == 0:
			gaps++
			continue
		case v < 0:
			return nil, nil, invalidCSV(fmt.Sprintf("%s, line %d: %s is %v, and a flow cannot be less than nothing", t.shown, t.lines[r], t.header[vi], v),
				"write it the other way round, from "+to+" to "+from+", with the amount above zero")
		case from == "" || to == "":
			nameless++
			continue
		case from == to:
			same++
			continue
		}
		// What flows through a name is written with it, and what leaves
		// the first in the description: neither is more than them all.
		if all += v; math.IsInf(all, 0) {
			return nil, nil, t.tooLarge(r, "the flows up to it add up")
		}
		if at := slices.IndexFunc(flows, func(f flow) bool { return f.from == from && f.to == to }); at >= 0 {
			flows[at].value += v
			joined++
			joinedAt = append(joinedAt, fmt.Sprintf("line %d, %s to %s", t.lines[r], from, to))
			continue
		}
		flows = append(flows, flow{from, to, v})
	}
	if len(flows) == 0 {
		return nil, nil, invalidCSV(fmt.Sprintf("%s has no row with a name in %s, another in %s and a size in %s", t.shown, t.header[xi], t.header[ti], t.header[vi]),
			"a sankey reads a row for each flow: from, to, value")
	}
	var notes []string
	say := func(n int, what string) {
		if n > 0 {
			notes = append(notes, doubt(fmt.Sprintf("%d %s %s", n, plural(n, "row", "rows"), what)))
		}
	}
	say(gaps, "left out for no size in "+t.header[vi])
	say(nameless, "left out for a name missing")
	say(same, "left out for going from a name to itself")
	if joined > 0 {
		more := ""
		if joined > 3 {
			more = fmt.Sprintf(" and %d more", joined-3)
		}
		say(joined, fmt.Sprintf("added to an earlier row between the same two names (%s%s)", strings.Join(joinedAt[:min(joined, 3)], "; "), more))
	}
	return flows, notes, nil
}

// loopIn is a way round a circle in flows, its first name repeated at
// the end, or nil when they run one way.
func loopIn(flows []flow) []string {
	next := map[string][]string{}
	for _, f := range flows {
		next[f.from] = append(next[f.from], f.to)
	}
	const walking, done = 1, 2
	state := map[string]int{}
	var trail []string
	var walk func(n string) []string
	walk = func(n string) []string {
		state[n] = walking
		trail = append(trail, n)
		for _, m := range next[n] {
			switch state[m] {
			case walking:
				return append(slices.Clone(trail[slices.Index(trail, m):]), m)
			case done:
				continue
			}
			if loop := walk(m); loop != nil {
				return loop
			}
		}
		trail = trail[:len(trail)-1]
		state[n] = done
		return nil
	}
	for _, f := range flows {
		if state[f.from] == 0 {
			if loop := walk(f.from); loop != nil {
				return loop
			}
		}
	}
	return nil
}

// sankeyNeutral is the grey of a name no one branch owns: the one name
// all flows leave, and a name several flow into.
const sankeyNeutral = "#8a93a3"

// parentsOf is, for each name flows reach, the names they reach it from.
func parentsOf(flows []flow) map[string][]string {
	parents := map[string][]string{}
	for _, f := range flows {
		if !slices.Contains(parents[f.to], f.from) {
			parents[f.to] = append(parents[f.to], f.from)
		}
	}
	return parents
}

// treeOrder is names in the order a tree is read, each name followed by
// those its flows reach, in the file's order, and whether the flows are
// a tree, or several: no name reached from two. The file's order drew
// Marketing's items between Infrastruktur's, their bands crossing, where
// a tree's never need to (t188). Flows that are no tree keep the file's
// order, and the server places them.
func treeOrder(names []string, flows []flow) ([]string, bool) {
	parents := parentsOf(flows)
	for _, from := range parents {
		if len(from) > 1 {
			return names, false
		}
	}
	var out []string
	var visit func(n string)
	visit = func(n string) {
		out = append(out, n)
		for _, f := range flows {
			if f.from == n {
				visit(f.to)
			}
		}
	}
	for _, n := range names {
		if parents[n] == nil {
			visit(n)
		}
	}
	return out, true
}

// branchColours is the colour of each name, by its branch (t188), and
// what stderr says of them. A colour a name, as they were, told names
// apart and nothing more, and three alike fell in different branches. A
// branch begins at a name that flows from nowhere, and takes the
// palette's next colour; a name reached from one name alone is of its
// branch and has its colour. Grey, sankeyNeutral, are the one name all
// flows leave, whose children are the branches, and a name reached from
// several, which is no one branch's. By its parent's colour alone, a
// budget's four parts were all the budget's, and each a different
// colour from its own items.
//
// After a name reached from several, the branches begin again, each
// name it alone flows to in a colour not yet used, where there is one
// for each of them: a colour used twice read as one branch, the traffic
// from ios as going to auth. Else they are grey, and what follows them.
//
// The colours are those of palette, csv's (paletteColours), without its
// red, its last: a name drawn red reads as the one in trouble.
func branchColours(names []string, flows []flow, palette []string) (map[string]string, []string) {
	parents := parentsOf(flows)
	roots, order := byColumn(names, flows, parents)
	b := branches{calm: palette[:len(palette)-1], colour: map[string]string{}}
	// begins are the grey names after which branches begin.
	begins := map[string]bool{}
	for _, n := range order {
		from := parents[n]
		switch {
		case b.colour[n] != "":
		case len(from) > 1, from == nil && len(roots) == 1:
			b.colour[n], begins[n] = sankeyNeutral, true
		case from == nil:
			b.begin(roots, "")
		case begins[from[0]]:
			after := from[0]
			if b.used == 0 {
				// The children of the one name all flows leave.
				after = ""
			}
			b.begin(onlyFrom(names, parents, from[0]), after)
		default:
			b.colour[n] = b.colour[from[0]]
		}
	}
	return b.colour, b.notes
}

// byColumn is the names nothing flows into, and every name after those
// that reach it: by its column, and the file's order within one.
func byColumn(names []string, flows []flow, parents map[string][]string) (roots, order []string) {
	depth := map[string]int{}
	for _, n := range names {
		if parents[n] == nil {
			roots = append(roots, n)
		}
		for _, f := range flows {
			depth[f.to] = max(depth[f.to], depth[f.from]+1)
		}
	}
	order = slices.Clone(names)
	slices.SortStableFunc(order, func(a, b string) int { return depth[a] - depth[b] })
	return roots, order
}

// onlyFrom is the names reached from the name of alone.
func onlyFrom(names []string, parents map[string][]string, of string) []string {
	var group []string
	for _, n := range names {
		if len(parents[n]) == 1 && parents[n][0] == of {
			group = append(group, n)
		}
	}
	return group
}

// branches are a sankey's colours as they are given out: the palette
// they come from, each name's, how many are used, and what stderr says.
type branches struct {
	calm   []string
	colour map[string]string
	used   int
	notes  []string
}

// begin gives each of group, names where branches begin, a colour: the
// first names whatever their number, the colours repeating past the
// palette's, and those after a grey name, after, where a colour is left
// unused for each; else they are grey.
func (b *branches) begin(group []string, after string) {
	switch {
	case after != "" && b.used+len(group) > len(b.calm):
		for _, n := range group {
			b.colour[n] = sankeyNeutral
		}
		b.notes = append(b.notes, fmt.Sprintf("the names after %s, %s, are grey with what flows on from them: a colour is one branch's, and %d of the %d are the branches' before it",
			after, listed(firstFew(group, 3)), min(b.used, len(b.calm)), len(b.calm)))
		return
	case len(group) > len(b.calm):
		b.notes = append(b.notes, fmt.Sprintf("%d branches, %s, and %d colours, which repeat", len(group), listed(firstFew(group, 3)), len(b.calm)))
	}
	for _, n := range group {
		b.colour[n] = b.calm[b.used%len(b.calm)]
		b.used++
	}
}

// branchColoured is a sankey's nodes and links in their branches'
// colours, and branchColours' notes: each name its own, and each flow
// the colour of the end that has one, which is where it goes, or where
// it comes from when it runs into a grey name.
func branchColoured(names []string, flows []flow, data, links []any, palette []string) (nodes, bands []any, notes []string) {
	colour, notes := branchColours(names, flows, palette)
	nodes, bands = slices.Clone(data), slices.Clone(links)
	for n, name := range names {
		nodes[n] = append(nodes[n].(obj), kv{"itemStyle", obj{{"color", colour[name]}}})
	}
	for n, f := range flows {
		c := colour[f.to]
		if c == sankeyNeutral {
			c = colour[f.from]
		}
		bands[n] = append(bands[n].(obj), kv{"lineStyle", obj{{"color", c}}})
	}
	return nodes, bands, notes
}

// sankeyNodeWidth is the width of a name's bar, and sankeyNodeGap the
// pixels between it and its name.
const sankeyNodeWidth, sankeyNodeGap = 14, 5

// sankeySpace is where a sankey's first names are written: firsts, the
// names nothing flows into; left, the pixels left of the plot for them
// when they are written left of their bars, or 0; and note, why they
// are not, or "". colours is the palette its names are coloured from
// (paletteColours).
type sankeySpace struct {
	firsts  []string
	left    int
	note    string
	colours []string
}

// sankeyRoom is where a sankey's first names go (t151). Right of their
// bars, as the reference writes them, they lie over the bands that
// leave them: left of them they are clear. That takes their width from
// the plot, and each column after the first keeps its names right of its
// bars, so it is done where those names still end before the next
// column, at the width the file carries or else is drawn at; and else
// the note says the width at which they would.
func sankeyRoom(flows []flow, names []string, labels map[string]string, ends int, ask csvAsk) sankeySpace {
	depth := map[string]int{}
	for range names {
		for _, f := range flows {
			depth[f.to] = max(depth[f.to], depth[f.from]+1)
		}
	}
	space := sankeySpace{colours: ask.colours()}
	starts, inner, columns := 0, 0, 0
	for _, n := range names {
		columns = max(columns, depth[n]+1)
		chars := len([]rune(labels[n]))
		leaves := slices.ContainsFunc(flows, func(f flow) bool { return f.from == n })
		switch {
		case depth[n] == 0:
			space.firsts = append(space.firsts, n)
			starts = max(starts, chars)
		case leaves:
			inner = max(inner, chars)
		}
	}
	left := 24 + 7*starts
	if columns <= 2 {
		space.left = left
		return space
	}
	// Each column's bar and the gap to the next: the widest name between
	// and the space between it and its bar.
	at := left + 24 + 7*ends + (columns-1)*(7*inner+sankeyNodeGap+sankeyNodeWidth) + sankeyNodeWidth
	_, wide := ask.likertWide(0)
	if at <= wide {
		space.left = left
		return space
	}
	if ask.slide {
		at = at * 4 / 3
	}
	// csv's -w: where the names go is written in the file, and render -w
	// 800 drew it wider with them still on the bands (t318).
	space.note = fmt.Sprintf("the first names, %s, are written over the bands that leave them, for want of room left of them at %d wide: csv -w %d or wider writes them clear, which render -w does not",
		listed(firstFew(space.firsts, 3)), wide, (at+99)/100*100)
	return space
}

// nodes is a sankey's data: each name, written with its amount, and the
// first names left of their bars where space has the room for them.
func (space sankeySpace) nodes(names []string, labels map[string]string) []any {
	var data []any
	for _, n := range names {
		label := obj{{"formatter", labels[n]}}
		if space.left > 0 && slices.Contains(space.firsts, n) {
			label = append(label, kv{"position", "left"})
		}
		data = append(data, obj{{"name", n}, {"label", label}})
	}
	return data
}

// bandOpacity is how opaque a sankey's bands are drawn. At 0.35 they
// were all but lost under --dark (t247): blue 1.36:1 on #100c2a, and
// with no colours named, the theme's own bands as dim, so it is the
// opacity more than the colours. At 0.5 blue is 1.63:1 there and 2.28:1
// on white, where the light chart is a little heavier and still reads.
const bandOpacity = 0.5

// series is a sankey's series less its place, with the notes of its
// colours: its names and flows in their branches' colours, or with
// --highlight's picked out of the rest, whose grey colours is then.
func (space sankeySpace) series(names []string, flows []flow, labels map[string]string, picked []string) (colours []any, series obj, notes []string, bad *report.Report) {
	// A tree's names in the order of its branches, each one's children
	// under it, and the flows in theirs: no band then crosses another.
	drawn, tree := treeOrder(names, flows)
	if tree {
		slices.SortStableFunc(flows, func(a, b flow) int { return slices.Index(drawn, a.to) - slices.Index(drawn, b.to) })
	}
	data := space.nodes(drawn, labels)
	var links []any
	for _, f := range flows {
		links = append(links, obj{{"source", f.from}, {"target", f.to}, {"value", f.value}})
	}
	colours, data, links, bad = litSankey(drawn, picked, data, links, flows, space.colours[0])
	if bad != nil {
		return nil, nil, nil, bad
	}
	if colours == nil {
		data, links, notes = branchColoured(drawn, flows, data, links, space.colours)
	}
	series = obj{{"nodeWidth", sankeyNodeWidth}, {"nodeGap", 14}, {"nodeAlign", "left"}}
	if tree {
		// The server would else move the names about to shorten the
		// bands, which a tree in its own order does not need.
		series = append(series, kv{"layoutIterations", 0})
	}
	return colours, append(series, kv{"lineStyle", obj{{"color", "gradient"}, {"opacity", bandOpacity}}}, kv{"data", data}, kv{"links", links}), notes, nil
}

// firstFew is names, the first n and how many more.
func firstFew(names []string, n int) []string {
	if len(names) <= n {
		return names
	}
	return append(slices.Clone(names[:n]), fmt.Sprintf("%d more", len(names)-n))
}

// through is how much flows through the name n: what comes in or what
// goes out, whichever is more, which is the height its bar is drawn.
func through(flows []flow, n string) float64 {
	in, out := inOut(flows, n)
	return max(in, out)
}

// sankeySaid is a sankey's description, after its lead (the type, what
// by what and the count): how much leaves the names nothing flows into,
// then its largest flows, as many as fit, each in amount, as the chart's
// labels write it. It said no amount at all, so a reader of the alt text
// heard 12 flows between 13 names and not a euro of them (t350).
func sankeySaid(lead string, flows []flow, names []string, amount func(float64) string) string {
	var starts []string
	total := 0.0
	for _, n := range names {
		if in, out := inOut(flows, n); in == 0 && out > 0 {
			starts, total = append(starts, n), total+out
		}
	}
	from := listed(starts)
	if len(starts) > altSeries {
		from = fmt.Sprintf("%d names", len(starts))
	}
	lead += fmt.Sprintf(": %s from %s.", amount(total), from)
	largest := slices.Clone(flows)
	slices.SortStableFunc(largest, func(a, b flow) int { return cmp.Compare(b.value, a.value) })
	for k := min(len(largest), altSeries); k > 0 && len(flows) > 1; k-- {
		said := make([]string, k)
		for c, f := range largest[:k] {
			said[c] = f.from + " to " + f.to + " " + amount(f.value)
		}
		if s := lead + " Largest: " + strings.Join(said, "; ") + "."; utf8.RuneCountInString(s) <= altMost {
			return s
		}
	}
	return altFitted(lead, nil)
}

// inOut is what flows into the name n, and what flows out of it.
func inOut(flows []flow, n string) (in, out float64) {
	for _, f := range flows {
		if f.to == n {
			in += f.value
		}
		if f.from == n {
			out += f.value
		}
	}
	return in, out
}

// uneven is a note of the names in the middle that give out more than
// they take in: each is drawn as tall as what it gives out, and its
// label says both, what reaches it and then what leaves. One that gives
// out less is drawn as tall as what reached it, and is not said.
func uneven(flows []flow, names []string, places int, mark rune) []string {
	var first string
	count := 0
	for _, n := range names {
		in, out := inOut(flows, n)
		if in == 0 || out <= in || grouped3(in, places, mark) == grouped3(out, places, mark) {
			continue
		}
		if count++; count == 1 {
			first = fmt.Sprintf("%s gives out %s and takes in only %s", n, grouped3(out, places, mark), grouped3(in, places, mark))
		}
	}
	switch count {
	case 0:
		return nil
	case 1:
		return []string{doubt(first + ": its label says what reaches it, then its name, then what leaves it, and its bar is as tall as the larger")}
	}
	return []string{doubt(fmt.Sprintf("%s: its label says what reaches it, then its name, then what leaves it, as do those of %d more names that give out more than they take in", first, count-1))}
}

// grouped3 is v to places decimals with a mark between each three
// digits of its whole part: a comma, or as a file with a decimal comma
// writes them, a point between the threes and a comma before the
// decimals (412.000,5). The zeros its decimals end in are left off.
func grouped3(v float64, places int, mark rune) string {
	return grouped(v, places, mark, false)
}

// grouped is grouped3, and with whole, v to every one of its places:
// 6.0, as an average is written beside 6.1.
func grouped(v float64, places int, mark rune, whole bool) string {
	sep, point := byte(','), "."
	if mark == ',' {
		sep, point = '.', ","
	}
	text := strconv.FormatFloat(v, 'f', places, 64)
	digits, frac, _ := strings.Cut(text, ".")
	var b strings.Builder
	// A label's number may be under 0: its sign is not one of the
	// digits grouped (-,500 for -500).
	if rest, ok := strings.CutPrefix(digits, "-"); ok {
		b.WriteByte('-')
		digits = rest
	}
	for i, d := range digits {
		if i > 0 && (len(digits)-i)%3 == 0 {
			b.WriteByte(sep)
		}
		b.WriteRune(d)
	}
	if !whole {
		frac = strings.TrimRight(frac, "0")
	}
	if frac != "" {
		b.WriteString(point + frac)
	}
	return b.String()
}
