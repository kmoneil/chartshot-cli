package cli

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/kmoneil/chartshot-cli/internal/report"
)

// --type dependencies (t373): a list of edges, a row for each from a
// name to a name it depends on, drawn as a square matrix of the names,
// each after what it depends on, so that a graph in layers lies under
// the diagonal; the cells of a cycle, which no order can put there, red
// and named. A repository's packages and their imports were drawn by
// way of a heatmap of each side's own names, nothing marking a cycle,
// or a graph's JSON written by hand.

// dependencyKind is the name --type takes.
const dependencyKind = "dependencies"

// dependenciesMistake is what is wrong with the rest for --type
// dependencies, or "".
func (a csvAsk) dependenciesMistake() string {
	if a.kind != dependencyKind {
		return ""
	}
	if a.count || a.sum || a.mean {
		return "--count, --sum and --mean put rows into one, and a dependency matrix adds up the rows between two names itself"
	}
	for _, f := range []struct {
		given bool
		flag  string
	}{
		{a.by != "", "--by"}, {a.split, "--split"}, {a.every != "", "--every"}, {a.name != "", "--name"},
		{a.ranges != "" || a.share, "--ranges and --share"}, {len(a.highlight) > 0, "--highlight"},
		{a.target != "" || a.limit != "", "--target and --limit"}, {a.ratio != "", "--ratio"}, {a.sort != "" || a.order != nil, "--sort and --order"},
		{a.rolling > 0, "--rolling"}, {a.low != "" || a.high != "" || a.lowHigh || a.spread != "" || a.points, "--low, --high, --low-high, --spread and --points"},
		{a.log != "", "--log"}, {a.fromZero, "--from-zero"}, {a.top > 0, "--top"}, {a.everyPoint, "--labels all"},
		{a.sameScale || a.across > 0, "--same-scale and --across"}, {a.totals, "--totals"}, {a.n, "-n"}, {a.window.given(), "--since and --until"},
		{len(a.marks) > 0 || a.markFrom != "", "--mark and --mark-from"}, {a.sides != nil, "--colors"},
	} {
		if f.given {
			return f.flag + " " + map[bool]string{true: "are", false: "is"}[strings.Contains(f.flag, " and ")] +
				" not a dependency matrix's: its rows and its columns are the names, each after what it depends on"
		}
	}
	return ""
}

// dependencyColumns are the column of the names each row depends on,
// --to's or the first other of names, and -y's column of how much, -1
// where none is named and each row counts one.
func (t *csvTable) dependencyColumns(xi int, ask csvAsk) (ti, vi int, bad *report.Report) {
	ti = -1
	if ask.to != "" {
		if ti, bad = t.column("--to", ask.to); bad != nil {
			return 0, 0, bad
		}
		if ti == xi {
			return 0, 0, csvUsage("--to names %s, which is what depends (-x): a row goes from a name to one it depends on, in another column", ask.to)
		}
	} else {
		for i := range t.header {
			if i != xi && !t.numeric(i) && t.leftOutNote(i) == "" {
				ti = i
				break
			}
		}
		if ti < 0 {
			return 0, 0, invalidCSV(fmt.Sprintf("%s has no column of names besides %s for what each depends on", t.shown, t.header[xi]),
				"a dependency matrix reads a row for each edge: a name, and a name it depends on; --to names the second column")
		}
	}
	if ask.y == "" {
		return ti, -1, nil
	}
	ys, bad := t.named(ask.y, xi)
	switch {
	case bad != nil:
		return 0, 0, bad
	case len(ys) > 1:
		return 0, 0, csvUsage("a dependency matrix's cells are one column's numbers, and -y names %d: give one", len(ys))
	case ys[0] == ti:
		return 0, 0, csvUsage("-y and --to both name %s: one is what each depends on, the other how much", t.header[ti])
	}
	return ti, ys[0], nil
}

// dependencyEdges are t's rows as edges, in the file's order, the rows
// between the same two names added up (each one, without vi); with notes
// on rows left out for a name or a number missing. A number under 0 is
// refused.
func (t *csvTable) dependencyEdges(xi, ti, vi int) ([]flow, []string, *report.Report) {
	var edges []flow
	nameless, gaps, joined := 0, 0, 0
	for r, row := range t.rows {
		from, to := strings.TrimSpace(row[xi]), strings.TrimSpace(row[ti])
		v := 1.0
		if vi >= 0 {
			n, ok := t.value(vi, row[vi]).(float64)
			switch {
			case !ok:
				gaps++
				continue
			case n < 0:
				return nil, nil, invalidCSV(fmt.Sprintf("%s, line %d: %s is %v, and how much one name depends on another is not less than nothing", t.shown, t.lines[r], t.header[vi], n),
					"write it 0 or more")
			}
			v = n
		}
		if from == "" || to == "" {
			nameless++
			continue
		}
		if at := slices.IndexFunc(edges, func(e flow) bool { return e.from == from && e.to == to }); at >= 0 {
			edges[at].value += v
			joined++
			continue
		}
		edges = append(edges, flow{from, to, v})
	}
	if len(edges) == 0 {
		return nil, nil, invalidCSV(fmt.Sprintf("%s has no row with a name in %s and another in %s", t.shown, t.header[xi], t.header[ti]),
			"a dependency matrix reads a row for each edge: a name, and a name it depends on")
	}
	var notes []string
	if nameless > 0 {
		notes = append(notes, doubt(fmt.Sprintf("%d %s left out for a name missing", nameless, plural(nameless, "row", "rows"))))
	}
	if gaps > 0 {
		notes = append(notes, doubt(fmt.Sprintf("%d %s left out for no number in %s", gaps, plural(gaps, "row", "rows"), t.header[vi])))
	}
	if joined > 0 {
		how := "each cell's number is how many rows"
		if vi >= 0 {
			how = "each cell's number their sum"
		}
		notes = append(notes, fmt.Sprintf("%d %s between two names already met added into their cell: %s", joined, plural(joined, "row", "rows"), how))
	}
	return edges, notes, nil
}

// components is the names in each cycle of edges and the names in none,
// each a set of its own, by Tarjan's way: each name's set by its place in
// sets, and each set's names in names' order.
func components(names []string, edges []flow) (of map[string]int, sets [][]string) {
	next := map[string][]string{}
	for _, e := range edges {
		next[e.from] = append(next[e.from], e.to)
	}
	index, low, on := map[string]int{}, map[string]int{}, map[string]bool{}
	var stack []string
	of = map[string]int{}
	var visit func(n string)
	visit = func(n string) {
		index[n], low[n] = len(index), len(index)
		stack, on[n] = append(stack, n), true
		for _, m := range next[n] {
			if _, seen := index[m]; !seen {
				visit(m)
				low[n] = min(low[n], low[m])
			} else if on[m] {
				low[n] = min(low[n], index[m])
			}
		}
		if low[n] != index[n] {
			return
		}
		var set []string
		for {
			m := stack[len(stack)-1]
			stack, on[m] = stack[:len(stack)-1], false
			of[m] = len(sets)
			set = append(set, m)
			if m == n {
				break
			}
		}
		slices.SortFunc(set, func(a, b string) int { return slices.Index(names, a) - slices.Index(names, b) })
		sets = append(sets, set)
	}
	for _, n := range names {
		if _, seen := index[n]; !seen {
			visit(n)
		}
	}
	return of, sets
}

// dependencyOrder is names with each after all it depends on, those of
// one cycle together, in the file's order where nothing else decides:
// of the sets whose dependencies are all placed, the one met first.
func dependencyOrder(names []string, edges []flow, of map[string]int, sets [][]string) []string {
	needs := make([]map[int]bool, len(sets))
	for i := range needs {
		needs[i] = map[int]bool{}
	}
	for _, e := range edges {
		if a, b := of[e.from], of[e.to]; a != b {
			needs[a][b] = true
		}
	}
	first := func(i int) int { return slices.Index(names, sets[i][0]) }
	placed := make([]bool, len(sets))
	var order []string
	for range sets {
		pick := -1
		for i := range sets {
			if placed[i] {
				continue
			}
			ready := true
			for b := range needs[i] {
				ready = ready && placed[b]
			}
			if ready && (pick < 0 || first(i) < first(pick)) {
				pick = i
			}
		}
		placed[pick] = true
		order = append(order, sets[pick]...)
	}
	return order
}

// cycleIn is whether e is in a cycle: from a name to itself, or between
// two of one set.
func cycleIn(e flow, of map[string]int) bool {
	return e.from == e.to || of[e.from] == of[e.to]
}

// cyclesSaid is the note naming each cycle, a way round it: of a set of
// more than two names, its names too, each reached from each.
func cyclesSaid(edges []flow, of map[string]int, sets [][]string) (string, int) {
	var said []string
	for i, set := range sets {
		var within []flow
		for _, e := range edges {
			if of[e.from] == i && of[e.to] == i {
				within = append(within, e)
			}
		}
		if len(within) == 0 {
			continue
		}
		way := loopIn(within)
		if way == nil {
			// A name on itself alone.
			way = []string{set[0], set[0]}
		}
		s := strings.Join(way, " → ")
		if len(set) > len(way)-1 {
			s += fmt.Sprintf(" (%s, each reached from each)", listed(set))
		}
		said = append(said, s)
	}
	if len(said) == 0 {
		return "", 0
	}
	more := ""
	if len(said) > 6 {
		more = fmt.Sprintf(" and %d more", len(said)-6)
	}
	return fmt.Sprintf("%d %s, %s cells red: %s%s", len(said), plural(len(said), "cycle", "cycles"), plural(len(said), "its", "their"), strings.Join(said[:min(len(said), 6)], "; "), more), len(said)
}

// dependencyColours are the cells': an edge's, one in a cycle's, and the
// diagonal's, each name on itself, faint on a light page or a dark one,
// which the triangle is read by.
const (
	dependencyCycle    = "#d8312e"
	dependencyDiagonal = "rgba(128,128,128,0.18)"
)

// dependencyCell is the most and the least a cell may be wide, in
// pixels: wider, a few names fill the page; narrower, a cell is a speck.
// dependencyReadable is the least whose names do not run into each
// other, a matrix laid out wider for it where csv's -w gives no width,
// up to dependencyWidest.
const (
	dependencyCellMost, dependencyCellLeast = 32, 4
	dependencyReadable, dependencyWidest    = 14, 1600
)

// dependencies is the option that draws t as a dependency matrix: the
// names along both sides in dependencyOrder, a row for each, its cells
// the names it depends on, from column xi's name to --to's.
func (t *csvTable) dependencies(xi int, ask csvAsk, around string, readNotes []string) report.Report {
	ti, vi, bad := t.dependencyColumns(xi, ask)
	if bad != nil {
		return *bad
	}
	edges, notes, bad := t.dependencyEdges(xi, ti, vi)
	if bad != nil {
		return *bad
	}
	var met []string
	for _, e := range edges {
		for _, n := range []string{e.from, e.to} {
			if !slices.Contains(met, n) {
				met = append(met, n)
			}
		}
	}
	of, sets := components(met, edges)
	names := dependencyOrder(met, edges, of, sets)
	at := map[string]int{}
	widest := 0
	for i, n := range names {
		at[n], widest = i, max(widest, utf8.RuneCountInString(n))
	}
	cycles, count := cyclesSaid(edges, of, sets)

	o := obj{}
	if ask.title != "" {
		o = append(o, kv{"title", obj{{"text", ask.title}, {"left", 16}, {"top", 12}}})
	}
	n := len(names)
	room := dependencyLayout(widest, n, ask)
	if room.laid > 0 {
		ask.set.width = optInt{v: &room.laid}
	}
	labels := ask.labels || vi >= 0 && room.cell >= 18
	series, legend, looped := t.dependencyCells(edges, at, of, dependsOn, vi, labels, ask.colours()[0])
	axis := func(name string) obj {
		return obj{{"type", "category"}, {"data", compact(anys(names))}, {"name", name}, {"nameLocation", "middle"},
			{"axisTick", obj{{"show", false}}}, {"axisLine", obj{{"show", false}}}, {"axisLabel", obj{{"interval", 0}}}}
	}
	x := append(axis(t.header[ti]), kv{"position", "top"}, kv{"nameGap", room.names + 6})
	x = setKey(x, "axisLabel", obj{{"interval", room.step - 1}, {"rotate", 90}, {"fontSize", room.font}})
	y := append(axis(t.header[xi]), kv{"inverse", true}, kv{"nameGap", room.names + 6})
	y = setKey(y, "axisLabel", obj{{"interval", room.step - 1}, {"fontSize", room.font}})
	if !room.overHigh {
		o = append(o, kv{"legend", obj{{"bottom", 12}, {"left", "center"}, {"data", legend}}})
	}
	o = append(o,
		kv{"grid", obj{{"left", room.left}, {"top", room.top}, {"width", room.cell * n}, {"height", room.cell * n}}},
		kv{"xAxis", x}, kv{"yAxis", y}, kv{"series", series})
	o = withDescription(o, ledByTitle(ask.givenTitle(), fmt.Sprintf("%s of %d names, %s on its rows and %s along the top, %d %s, each name after what it depends on; %s", dependencyLead,
		n, spaced(t.header[xi]), spaced(t.header[ti]), len(edges), plural(len(edges), "edge", "edges"),
		map[bool]string{true: fmt.Sprintf("%d %s in cycles", looped, plural(looped, "edge", "edges")), false: "no cycles"}[count > 0])))
	o, laid, bad := dressed(o, ask)
	if bad != nil {
		return *bad
	}
	if ask.slide {
		// forSlide's labels are 16 and its grid lower and wider, where
		// the layout is already the slide's: as they were laid out.
		o = setKey(o, "grid", obj{{"left", room.left}, {"top", room.top}, {"width", room.cell * n}, {"height", room.cell * n}})
		o = setKey(o, "xAxis", setKey(setKey(objOf(keyOf(o, "xAxis")), "axisLabel", keyOf(x, "axisLabel")), "nameGap", room.names+6))
		o = setKey(o, "yAxis", setKey(setKey(objOf(keyOf(o, "yAxis")), "axisLabel", keyOf(y, "axisLabel")), "nameGap", room.names+6))
	}
	ask.stack = room.tall
	notes = slices.Concat(notes, laid, ask.slideNotes(room.tall))
	switch {
	case count > 0:
		notes = append(notes, cycles)
	default:
		notes = append(notes, "no cycles: each name is after all it depends on, and each cell lies under the diagonal")
	}
	notes = append(notes, nonEmpty([]string{room.note(n)})...)
	text := format(o)
	summary := fmt.Sprintf("dependencies of %s on %s, each row an edge from its %s to the %s it depends on: %d names, %d %s, %d %s; each name after what it depends on, its row's cells left of the diagonal",
		t.header[xi], t.header[ti], t.header[xi], t.header[ti], n, len(edges), plural(len(edges), "edge", "edges"), len(t.rows), plural(len(t.rows), "row", "rows"))
	notes = slices.Concat([]string{summary}, nonEmpty([]string{around}), readNotes, notes, ask.sizeNote(text, "labels", false, 1))
	notes, aside := csvAside(notes, 1)
	return ask.carry(report.Report{Option: json.RawMessage(text), Text: text, Aside: aside, Notes: notes}, room.tall)
}

// dependsOn and onItself are what a dependency matrix's legend calls an
// edge's cell and the diagonal's, in words of what the chart shows: it
// named an edge by the file's headers, 'module → depends_on, in a
// cycle', and the grey diagonal not at all (t428).
const dependsOn, onItself = "depends on", "itself"

// dependencyCells are a dependency matrix's series and its legend: the
// diagonal's, faint, each edge's cell in colour, at at's places, those
// of a cycle red, column vi's number written on each where labels;
// with how many are a cycle's.
func (t *csvTable) dependencyCells(edges []flow, at map[string]int, of map[string]int, name string, vi int, labels bool, colour string) (series, legend []any, cycled int) {
	var plain, looped, diagonal []any
	for i := range len(at) {
		diagonal = append(diagonal, []any{i, i, 0})
	}
	places := 0
	if vi >= 0 {
		places = t.places([]int{vi})[0]
	}
	for _, e := range edges {
		item := obj{{"value", []any{at[e.to], at[e.from], e.value}}}
		if labels {
			item = append(item, kv{"label", obj{{"show", true}, {"formatter", labelText(e.value, places, t.markOf(vi), "")}}})
		}
		if cycleIn(e, of) {
			looped = append(looped, item)
		} else {
			plain = append(plain, item)
		}
	}
	cells := func(name, colour string, data []any) obj {
		return obj{{"name", name}, {"type", "heatmap"}, {"itemStyle", obj{{"color", colour}, {"borderColor", "#fff"}, {"borderWidth", 1}}}, {"data", data}}
	}
	series = []any{cells(onItself, dependencyDiagonal, diagonal), cells(name, colour, plain)}
	legend = []any{name}
	if len(looped) > 0 {
		series = append(series, cells(name+", in a cycle", dependencyCycle, looped))
		legend = append(legend, name+", in a cycle")
	}
	legend = append(legend, onItself)
	return series, legend, len(looped)
}

// dependencyRoom is where a dependency matrix goes on its page: its
// grid's left and top, each cell's width, the names' font size and the
// room left of and over the grid for them, and step, 1 where each name
// is written, 2 for every other where rows are narrower than a name's
// line; the page's width and the height -h gives it (0 for none), the
// width csv lays it out at where it chose one, the height the file
// carries (0 where -h gives one); whether the matrix runs past the
// page's side or its foot, where the legend is left out for it; and the
// size at which the names have their full size, and at which the matrix
// is all on the page.
type dependencyRoom struct {
	left, top, cell, font, names, step int
	wide, high, laid, tall             int
	overWide, overHigh                 bool
	full, whole                        [2]int
}

// dependencyLayout is the room for n names, the widest of widest
// characters, on csv's page. Where cells come out narrower than
// dependencyReadable and -w gives no width, it is laid out wider: 42
// packages' names at 600 wide were 8 pixels apart, each over the next,
// and the server warned of 41 pairs. Narrower still, the names are
// smaller, and their room with them.
func dependencyLayout(widest, n int, ask csvAsk) dependencyRoom {
	const right, bottom = 24, 44
	given := ask.carried(0)
	r := dependencyRoom{}
	r.wide, _ = ask.likertWide(0)
	if h := given.height.v; h != nil {
		r.high = *h
	}
	// The names' type: 12, or a slide's 16, and smaller where cells are.
	base := 12
	if ask.slide {
		base = slideText
	}
	fit := func(font int) {
		r.font, r.names, r.top = font, (7*widest*font+11)/12+12, 20
		switch {
		case ask.title != "" && ask.slide:
			r.top = 60
		case ask.title != "":
			r.top = 52
		}
		r.left, r.top = 16+r.names+22, r.top+r.names+22
		r.cell = min(dependencyCellMost, max(dependencyCellLeast, (r.wide-r.left-right)/n))
		if r.high > 0 {
			r.cell = max(dependencyCellLeast, min(r.cell, (r.high-r.top-bottom)/n))
		}
	}
	fit(base)
	r.full = [2]int{r.left + right + n*dependencyReadable, r.top + n*dependencyReadable + bottom}
	if (r.wide-r.left-right)/n < dependencyReadable && given.width.v == nil && !ask.slide {
		r.laid = min(dependencyWidest, (r.full[0]+49)/50*50)
		r.wide = r.laid
		fit(base)
	}
	if font := min(base, max(7, r.cell-2)); font < base {
		fit(font)
	}
	// A name's line is its font and two pixels between: rows narrower
	// than that put each name over the next.
	r.step = (r.font + 2 + r.cell - 1) / r.cell
	r.whole = [2]int{r.left + right + n*dependencyCellLeast, r.top + n*dependencyCellLeast + bottom}
	r.overWide = n*r.cell > r.wide-r.left-right
	r.overHigh = r.high > 0 && n*r.cell > r.high-r.top-bottom
	if r.high == 0 {
		r.tall = r.top + r.cell*n + bottom
	}
	// In the middle of the page, its names with it, where it is narrower.
	if spare := r.wide - r.left - right - r.cell*n; spare > 0 {
		r.left += spare / 2
	}
	return r
}

// note is what stderr says of the room for n names: that they run past
// the page, are written small or but one in step, or were laid out
// wider; else "".
func (r dependencyRoom) note(n int) string {
	at := fmt.Sprintf("%d wide", r.wide)
	if r.high > 0 {
		at = fmt.Sprintf("%d by %d", r.wide, r.high)
	}
	// The size to give, -h too where one is given: each rounded up to 50.
	sized := func(size [2]int) string {
		w := max(r.wide, (size[0]+49)/50*50)
		if r.high == 0 {
			return fmt.Sprintf("csv -w %d", w)
		}
		return fmt.Sprintf("csv -w %d -h %d", w, max(r.high, (size[1]+49)/50*50))
	}
	small := "their names written small"
	if r.step > 1 {
		small = fmt.Sprintf("one name in %d written, in small type", r.step)
	}
	switch {
	case r.overHigh:
		return doubt(fmt.Sprintf("%d names leave each cell %d pixels at %s, and the matrix runs past the page, its legend left out: %s draws it whole", n, r.cell, at, sized(r.whole)))
	case r.overWide:
		return doubt(fmt.Sprintf("%d names leave each cell %d pixels at %s, and the matrix runs past the page: %s draws it whole", n, r.cell, at, sized(r.whole)))
	case r.cell < dependencyReadable:
		return fmt.Sprintf("%d names leave each cell %d pixels at %s, %s: %s gives each room", n, r.cell, at, small, sized(r.full))
	case r.laid > 0:
		return fmt.Sprintf("%d names: laid out %d wide, which the file carries, for room for each name; csv -w gives another width", n, r.laid)
	}
	return ""
}

// markOf is column i's decimal mark, a point where there is no column.
func (t *csvTable) markOf(i int) rune {
	if i < 0 {
		return '.'
	}
	return t.mark(i)
}
