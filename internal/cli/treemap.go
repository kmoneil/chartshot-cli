package cli

import (
	"cmp"
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/kmoneil/chartshot-cli/internal/exitcode"
	"github.com/kmoneil/chartshot-cli/internal/report"
)

// treemapMistake is what is wrong with an option given beside --type
// treemap, or "": those of series along x, which a treemap has none of.
func (a csvAsk) treemapMistake() string {
	if a.kind != "treemap" {
		return ""
	}
	if a.count || a.sum || a.mean {
		return "--count, --sum and --mean put the rows of one name into one, and a treemap adds up the rows of one path itself"
	}
	for _, f := range []struct {
		given bool
		flag  string
	}{
		{a.by != "", "--by"}, {a.split, "--split"}, {a.every != "", "--every"}, {a.name != "", "--name"},
		{a.ranges != "" || a.share, "--ranges and --share"}, {a.labels, "--labels"}, {len(a.highlight) > 0, "--highlight"},
		{a.target != "" || a.limit != "", "--target and --limit"}, {a.ratio != "", "--ratio"}, {a.sort != "" || a.order != nil, "--sort and --order"},
		{a.rolling > 0, "--rolling"}, {a.low != "" || a.high != "" || a.lowHigh, "--low, --high and --range"}, {a.log != "", "--log"},
		{a.fromZero, "--from-zero"}, {a.top > 0, "--top"}, {a.gaps, "--gaps"}, {a.everyPoint, "--every-point"},
		{a.sameScale || a.across > 0, "--same-scale and --across"}, {a.totals, "--totals"}, {a.n, "-n"},
	} {
		if f.given {
			return f.flag + " " + map[bool]string{true: "are", false: "is"}[strings.Contains(f.flag, " and ")] +
				" not a treemap's: its boxes are the paths, each as big as its size, inside its parent's"
		}
	}
	return ""
}

// box is one of a treemap's: a part of a path, its row's size where one
// names it, and the boxes of the paths under it.
type box struct {
	name string
	size float64
	row  bool
	kids []*box
}

// kid is b's box of that name, made where there is none.
func (b *box) kid(name string) *box {
	for _, k := range b.kids {
		if k.name == name {
			return k
		}
	}
	k := &box{name: name}
	b.kids = append(b.kids, k)
	return k
}

// under is what the boxes under b add up to.
func (b *box) under(totals bool) float64 {
	sum := 0.0
	for _, k := range b.kids {
		sum += k.total(totals)
	}
	return sum
}

// total is b with what is under it. Under totals a row's size is that
// already, as du's is, and else it is its own and theirs is added.
func (b *box) total(totals bool) float64 {
	switch {
	case !b.row:
		return b.under(totals)
	case totals:
		return b.size
	}
	return b.size + b.under(totals)
}

// own is what of b's row is its own and not under it: a box of its name
// inside it, 0 for none.
func (b *box) own(totals bool) float64 {
	if !b.row {
		return 0
	}
	if !totals {
		return b.size
	}
	if rest := b.size - b.under(true); rest > 1e-9*b.size {
		return rest
	}
	return 0
}

// overfull is a box whose row is less than the rows under it add up to,
// and that sum: where there is one, a row cannot be their total.
func (b *box) overfull() (*box, float64) {
	if under := b.under(true); b.row && len(b.kids) > 0 && b.size < under*(1-1e-9) {
		return b, under
	}
	for _, k := range b.kids {
		if o, u := k.overfull(); o != nil {
			return o, u
		}
	}
	return nil, 0
}

// terms is how many rows' sizes are added into what is under b.
func (b *box) terms() int {
	n := 0
	for _, k := range b.kids {
		if k.row {
			n++
		} else {
			n += k.terms()
		}
	}
	return n
}

// roundedUp is whether each row with paths under it is their total but for
// sizes rounded up to a whole unit, as du -m's are (t551): less than they
// add up to by under a unit for each. du's 251 MB of /usr/share was read
// as its own beside the 273 under it, and the chart said 954. The largest
// of them is most of what is under it, too: of a few small sizes, one's
// own is as near by chance.
func (b *box) roundedUp(unit float64) bool {
	var largest *box
	var within func(*box) bool
	within = func(b *box) bool {
		if b.row && len(b.kids) > 0 {
			if b.under(true)-b.size >= unit*float64(b.terms()) {
				return false
			}
			if largest == nil || b.size > largest.size {
				largest = b
			}
		}
		return !slices.ContainsFunc(b.kids, func(k *box) bool { return !within(k) })
	}
	return within(b) && largest != nil && largest.size >= 0.8*largest.under(true)
}

// parents is how many of b's rows, and those under it, have paths under
// them: where none has, no row's size is read as a total or its own.
func (b *box) parents() int {
	n := 0
	if b.row && len(b.kids) > 0 {
		n++
	}
	for _, k := range b.kids {
		n += k.parents()
	}
	return n
}

// data is b as the treemap's data: a box with its size, or one holding
// the boxes under it, its name over them, and what is its own a box of
// its name among them, or where rounding has them add up to more than it,
// its size beside them, which the engine draws it by. Its own label it is
// not asked to write, as the engine counts one it has no room for; a
// header is its name.
func (b *box) data(totals bool) obj {
	if len(b.kids) == 0 {
		return obj{{"name", b.name}, {"value", b.size}}
	}
	kids := make([]any, 0, len(b.kids)+1)
	for _, k := range b.kids {
		kids = append(kids, k.data(totals))
	}
	if own := b.own(totals); own > 0 {
		kids = append(kids, obj{{"name", b.name}, {"value", own}})
	}
	o := obj{{"name", b.name}, {"label", obj{{"show", false}}}, {"children", kids}}
	if totals && b.row && b.under(true) > b.size*(1+1e-9) {
		o = append(o, kv{"value", b.size})
	}
	return o
}

// A treemap's header band over the boxes in a box, in pixels, the
// border inside a box below the top, which the engine draws where none
// is asked for, and the gap between the boxes at the top and in each of
// them (its levels).
const treemapHeader, treemapBorder = 22, 1

var treemapGaps = []float64{4, 2}

// treemapLevels are a treemap's levels: the whole, whose header would be
// a band of nothing over it; and the boxes at the top, their border, its
// header band and the gaps between the boxes in it in a shade of the
// box's own colour (borderColorSaturation), those between it and the
// next white. A group reads as one, where a header was bare text on
// white, and a box drawn as one (pkg) 4 pixels under another's header
// read as one of its (t419). The border is the engine's own: asked for
// as 1, the boxes in it were laid out a pixel otherwise than csv lays
// them, and a label it found room for was cut short.
func treemapLevels() []any {
	return []any{
		obj{{"upperLabel", obj{{"show", false}}}, {"itemStyle", obj{{"borderWidth", 0}, {"gapWidth", treemapGaps[0]}}}},
		obj{{"itemStyle", obj{{"gapWidth", treemapGaps[1]}, {"borderColorSaturation", 0.5}}}},
	}
}

// area is a rectangle in pixels.
type area struct{ x, y, w, h float64 }

// laying is how a treemap's boxes are written: the size of their text
// and the height of a header band, a slide's larger; and what was, the
// boxes drawn, those with no room for a name, and the boxes of boxes
// drawn as one.
type laying struct {
	text, header            float64
	lines                   func(obj) []string
	drawn, unnamed, deepest int
	whole                   []string
	// nameless is the names of the boxes with no room for one, in the
	// order laid out; roomy the size that names them all, or "".
	nameless []string
	roomy    string
}

// written is items, a treemap's boxes laid out in r, each with what is
// written on it: as many of its lines as fit, its name and size, its
// name, or none. The engine cuts a label short or leaves it out, with a
// warning, where it does not fit, and a box too small for one is a
// treemap's every day: one it has no room for is not asked of it. The
// boxes are laid out as the engine does, squarified, depth levels down.
// A box of boxes with no room for its name over them is drawn as one,
// its name on it: its header would be cut short, and with the header
// left out (the box's own upperLabel) its boxes would say nothing of it.
func (l *laying) written(items []any, r area, depth int) {
	sizes := make([]float64, len(items))
	for i, it := range items {
		sizes[i] = boxSize(objOf(it))
	}
	gap := 0.0
	if depth < len(treemapGaps) {
		gap = treemapGaps[depth] / 2
	}
	at := squarified(sizes, r, gap)
	for i, it := range items {
		o := objOf(it)
		if kids := anyList(keyOf(o, "children")); len(kids) > 0 {
			name := fmt.Sprint(keyOf(o, "name"))
			if textWidth(name, l.text)+10 <= at[i].w && at[i].h >= l.header+6 {
				in := at[i]
				in.x, in.w = in.x+treemapBorder, max(in.w-2*treemapBorder, 0)
				in.y, in.h = in.y+l.header, max(in.h-l.header-treemapBorder, 0)
				l.written(kids, in, depth+1)
				items[i] = l.headed(o, at[i].w, sizes[i])
				continue
			}
			o = obj{{"name", name}, {"value", sizes[i]}}
			if l.label(&items[i], o, at[i], depth+1) {
				l.whole = append(l.whole, name)
			}
			continue
		}
		l.label(&items[i], o, at[i], depth+1)
	}
}

// headed is the box of boxes o, at most wide pixels wide and as big as
// size, with its size beside its name in its header where both fit
// (t419): a folder's total, which a reader of a disk's use wants first,
// was said nowhere on it.
func (l *laying) headed(o obj, wide, size float64) obj {
	lines := l.lines(obj{{"name", keyOf(o, "name")}, {"value", size}})
	text := strings.Join(lines, "  ")
	if len(lines) < 2 || textWidth(text, l.text)+10 > wide {
		return o
	}
	return setKey(o, "upperLabel", obj{{"formatter", text}})
}

// label sets item, depth levels down, to the box o with as many of its
// lines as fit in r, its name broken at its spaces where it does not fit
// on one (t360), the name alone where all do not, and none where it does
// not; and is whether any do. Emergency Communications had no name in a
// box 146 pixels wide, where it fits on two lines.
func (l *laying) label(item *any, o obj, r area, depth int) bool {
	l.drawn, l.deepest = l.drawn+1, max(l.deepest, depth)
	lines := l.lines(o)
	fits := func(lines []string) bool {
		wide := 0.0
		for _, line := range lines {
			wide = max(wide, textWidth(line, l.text))
		}
		return len(lines) > 0 && wide+10 <= r.w && float64(len(lines))*l.text*1.25+8 <= r.h
	}
	tries := [][]string{lines}
	broken := wrapWords(lines[0], r.w-10, l.text)
	if len(broken) > 1 {
		tries = append(tries, slices.Concat(broken, lines[1:]))
	}
	for n := len(lines) - 1; n > 0; n-- {
		tries = append(tries, lines[:n])
	}
	if len(broken) > 1 {
		tries = append(tries, broken)
	}
	for _, try := range tries {
		if fits(try) {
			*item = setKey(o, "label", obj{{"formatter", strings.Join(try, "\n")}})
			return true
		}
	}
	*item = setKey(o, "label", obj{{"show", false}})
	l.unnamed++
	l.nameless = append(l.nameless, lines[0])
	return false
}

// squarified is the rectangle of each of sizes in r, in their order, as
// the reference lays out a treemap's boxes: the largest first, in rows
// along r's shorter side, a row grown while its boxes come nearer square
// by the golden ratio, each box gap in from its edges.
func squarified(sizes []float64, r area, gap float64) []area {
	out := make([]area, len(sizes))
	sum := 0.0
	for _, s := range sizes {
		sum += s
	}
	if sum <= 0 {
		return out
	}
	order := make([]int, len(sizes))
	for i := range order {
		order[i] = i
	}
	slices.SortStableFunc(order, func(a, b int) int { return cmp.Compare(sizes[b], sizes[a]) })
	px := make([]float64, len(sizes))
	for i, s := range sizes {
		px[i] = s / sum * r.w * r.h
	}
	ratio := (1 + math.Sqrt(5)) / 2
	worst := func(row []int, rowArea, fixed float64) float64 {
		most, least := 0.0, math.Inf(1)
		for _, i := range row {
			if px[i] > 0 {
				most, least = max(most, px[i]), min(least, px[i])
			}
		}
		square, f := rowArea*rowArea, fixed*fixed*ratio
		if square == 0 {
			return math.Inf(1)
		}
		return max(f*most/square, square/(f*least))
	}
	fixed, best := min(r.w, r.h), math.Inf(1)
	var row []int
	rowArea := 0.0
	for k := 0; k < len(order); {
		i := order[k]
		row, rowArea = append(row, i), rowArea+px[i]
		if score := worst(row, rowArea, fixed); score <= best {
			k, best = k+1, score
			continue
		}
		row, rowArea = row[:len(row)-1], rowArea-px[i]
		r = rowPlaced(row, rowArea, fixed, r, gap, false, px, out)
		fixed, best = min(r.w, r.h), math.Inf(1)
		row, rowArea = nil, 0
	}
	if len(row) > 0 {
		rowPlaced(row, rowArea, fixed, r, gap, true, px, out)
	}
	return out
}

// rowPlaced lays a row of boxes along r's side fixed long, from its start,
// into out, and is what of r is left; the last row, flush, takes all.
func rowPlaced(row []int, rowArea, fixed float64, r area, gap float64, flush bool, px []float64, out []area) area {
	across := fixed == r.w
	start, length, span := r.x, r.w, r.h
	if !across {
		start, length, span = r.y, r.h, r.w
	}
	other := 0.0
	if fixed > 0 {
		other = rowArea / fixed
	}
	if flush || other > span {
		other = span
	}
	last := start
	for n, i := range row {
		step := 0.0
		if other > 0 {
			step = px[i] / other
		}
		each := step
		if remain := start + length - last; n == len(row)-1 || remain < step {
			each = remain
		}
		thick, long := max(other-2*gap, 0), max(each-2*gap, 0)
		if across {
			out[i] = area{last + gap, r.y + gap, long, thick}
		} else {
			out[i] = area{r.x + gap, last + gap, thick, long}
		}
		last += each
	}
	if across {
		r.y, r.h = r.y+other, r.h-other
	} else {
		r.x, r.w = r.x+other, r.w-other
	}
	return r
}

// treemapArea is where a treemap's boxes are drawn: the canvas, the size
// the file carries or the server's 600 by 400 or a slide's, less the
// series' edges, top pixels down.
func (a csvAsk) treemapArea(top int) area {
	w, h := drawnWide, 400
	if a.slide {
		w, h = slideBox(0)
	}
	w, h = cmp.Or(a.givenWidth(), w), cmp.Or(a.givenHeight(), h)
	return area{8, float64(top), float64(max(w-16, 0)), float64(max(h-top-8, 0))}
}

// pathParts is a path split at /, each part trimmed and the empty left
// out: ./src/cli is ., src and cli; / alone is itself.
func pathParts(path string) []string {
	var parts []string
	for p := range strings.SplitSeq(path, "/") {
		if p = strings.TrimSpace(p); p != "" {
			parts = append(parts, p)
		}
	}
	if len(parts) == 0 && strings.TrimSpace(path) != "" {
		return []string{strings.TrimSpace(path)}
	}
	return parts
}

// sized is a row's path, in parts, and its size; and whether it is from
// the root, /usr and not usr.
type sized struct {
	parts  []string
	size   float64
	rooted bool
}

// pathRows are t's rows as paths and sizes, a path's rows added up, in
// the file's order; with notes on rows left out for no path or no size.
// A size below nothing is refused.
func (t *csvTable) pathRows(xi, vi int) ([]sized, []string, *report.Report) {
	var rows []sized
	at := map[string]int{}
	gaps, zeros, pathless, joined := 0, 0, 0, 0
	var joinedAt []string
	for r, row := range t.rows {
		v, _ := t.value(vi, row[vi]).(float64)
		parts := pathParts(row[xi])
		switch {
		case t.value(vi, row[vi]) == nil:
			gaps++
			continue
		case v == 0:
			// An empty directory, du's 0: a box of nothing.
			zeros++
			continue
		case v < 0:
			return nil, nil, invalidCSV(fmt.Sprintf("%s, line %d: %s is %v, and a box cannot be less than nothing", t.shown, t.lines[r], t.header[vi], v),
				"a treemap's boxes are as big as their sizes: leave out the rows below zero")
		case len(parts) == 0:
			pathless++
			continue
		}
		key := strings.Join(parts, "/")
		if i, ok := at[key]; ok {
			rows[i].size += v
			joined++
			joinedAt = append(joinedAt, fmt.Sprintf("line %d, %s", t.lines[r], key))
			continue
		}
		at[key] = len(rows)
		rows = append(rows, sized{parts, v, strings.HasPrefix(strings.TrimSpace(row[xi]), "/")})
	}
	if len(rows) == 0 {
		return nil, nil, invalidCSV(fmt.Sprintf("%s has no row with a path in %s and a size in %s", t.shown, t.header[xi], t.header[vi]),
			"a treemap reads a row for each path: its parts split at /, and its size")
	}
	var notes []string
	say := func(n int, what string) {
		if n > 0 {
			notes = append(notes, doubt(fmt.Sprintf("%d %s %s", n, plural(n, "row", "rows"), what)))
		}
	}
	say(gaps, "left out for no size in "+t.header[vi])
	if zeros > 0 {
		notes = append(notes, fmt.Sprintf("%d %s of 0 left out, as %s of nothing", zeros, plural(zeros, "row", "rows"), plural(zeros, "a box", "boxes")))
	}
	say(pathless, "left out for no path in "+t.header[xi])
	if joined > 0 {
		more := ""
		if joined > 3 {
			more = fmt.Sprintf(" and %d more", joined-3)
		}
		say(joined, fmt.Sprintf("added to an earlier row of the same path (%s%s)", strings.Join(joinedAt[:min(joined, 3)], "; "), more))
	}
	return rows, notes, nil
}

// pathTree is rows as boxes, under a box for the whole: the parts all
// the paths start with are left off them, and said in a note, but where
// a row names those parts alone (du's . or its DIR) it is the whole. A
// row of / is the whole of paths from the root, and not a box beside
// /usr that doubles it (t551).
func pathTree(rows []sized) (*box, []string) {
	root := slices.IndexFunc(rows, func(r sized) bool { return r.rooted && r.parts[0] == "/" })
	if root >= 0 && len(rows) > 1 && !slices.ContainsFunc(rows, func(r sized) bool { return !r.rooted }) {
		whole := &box{name: "/", size: rows[root].size, row: true}
		whole.add(slices.Delete(slices.Clone(rows), root, root+1), 0)
		return whole, nil
	}
	common := rows[0].parts
	for _, r := range rows[1:] {
		n := 0
		for n < len(common) && n < len(r.parts) && common[n] == r.parts[n] {
			n++
		}
		common = common[:n]
	}
	whole := &box{name: strings.Join(common, "/")}
	var notes []string
	if at := slices.IndexFunc(rows, func(r sized) bool { return len(r.parts) == len(common) }); at >= 0 {
		whole.name, whole.size, whole.row = common[len(common)-1], rows[at].size, true
	} else if len(common) > 0 {
		notes = append(notes, fmt.Sprintf("each path is under %s, which the boxes leave off", strings.Join(common, "/")))
	}
	whole.add(rows, len(common))
	return whole, notes
}

// add puts a box for each of rows into b, the whole, by its path past the
// first parts.
func (b *box) add(rows []sized, parts int) {
	for _, r := range rows {
		at := b
		for _, p := range r.parts[parts:] {
			at = at.kid(p)
		}
		if at != b {
			at.size, at.row = r.size, true
		}
	}
}

// treemap is the option that draws t as boxes: a row for each path in
// column xi, split at /, each box as big as its size in -y's column (the
// one column of numbers when not given) and inside its parent's. A row
// whose path others are under is their total, as du's is, where each is
// at least what is under it, and else its own size.
func (t *csvTable) treemap(xi int, ask csvAsk, around string, readNotes []string) report.Report {
	vi, leftOut, bad := t.sizeColumn(xi, ask)
	if bad != nil {
		return *bad
	}
	readNotes = append(readNotes, t.numberNotes([]int{vi})...)
	rows, notes, bad := t.pathRows(xi, vi)
	if bad != nil {
		return *bad
	}
	whole, under := pathTree(rows)
	notes = append(notes, under...)
	over, overSum := whole.overfull()
	rounded := over != nil && whole.roundedUp(math.Pow(10, -float64(t.places([]int{vi})[0])))
	totals := over == nil || rounded
	if t, _, bad = t.withUnits([]int{vi}, ask, false); bad != nil {
		return *bad
	}
	unit, unitNote := t.axisUnit(vi)
	unit = cmp.Or(unit, "{value}")
	// Its sizes, totals and the whole written as a label rounds a column
	// (figuresOf): 122.94921875 MB was written of sizes --scale had made,
	// where bars of them wrote 122.95 MB (t414).
	var sizes []float64
	for _, r := range rows {
		sizes = append(sizes, r.size)
	}
	places, _ := figuresOf(sizes, t.places([]int{vi})[0])
	amount := func(v float64) string { return strings.Replace(unit, "{value}", grouped3(v, places, t.mark(vi)), 1) }
	all := whole.total(totals)
	if math.IsInf(all, 0) {
		return *invalidCSV(fmt.Sprintf("%s's sizes add up past the largest number there is", t.shown), "write the sizes in a larger unit")
	}
	parents := whole.parents()
	switch {
	case parents > 0 && rounded:
		notes = append(notes, fmt.Sprintf("a row with paths under it is read as their total, as du's is: %s's (%s) is less than they add up to (%s) by no more than rounding each size up to a whole one adds, and each is as big as its row says",
			over.name, amount(over.size), amount(overSum)))
	case parents > 0 && totals:
		notes = append(notes, "a row with paths under it is read as their total, as du's is, since each is at least what is under it: "+
			"what of it is its own, the rest, is a box of its name inside it")
	case parents > 0:
		notes = append(notes, fmt.Sprintf("a row with paths under it is read as its own size, and they are added to it, since %s's (%s) is less than they add up to (%s)",
			over.name, amount(over.size), amount(overSum)))
	}

	top := 8
	o := obj{}
	if ask.title != "" {
		o = append(o, kv{"title", obj{{"text", ask.title}, {"left", 16}, {"top", 12}}})
		top = 52
	}
	data := whole.data(totals)
	tops := anyList(keyOf(data, "children"))
	if len(whole.kids) == 0 {
		tops = []any{data}
	}
	// Laid out as a slide draws it: its text larger, under a title lower
	// by as much as it grows.
	l := laying{text: 12, header: treemapHeader, lines: func(b obj) []string {
		v, _ := keyOf(b, "value").(float64)
		return []string{fmt.Sprint(keyOf(b, "name")), amount(v)}
	}}
	laidTop := top
	if ask.slide {
		l.text, l.header = slideLabel, treemapHeader+slideLabel-12
		if ask.title != "" {
			laidTop += 8
		}
	}
	laidArea, asGiven := ask.treemapArea(laidTop), cloneBoxes(tops)
	l.written(tops, laidArea, 0)
	l.roomy = l.roomFor(asGiven, int(laidArea.w)+16, int(laidArea.h)+laidTop+8, laidTop, ask.slide)
	notes = append(notes, l.notes()...)
	o = append(o, kv{"series", []any{obj{
		{"type", "treemap"}, {"name", t.header[vi]}, {"top", top}, {"bottom", 8}, {"left", 8}, {"right", 8},
		{"breadcrumb", obj{{"show", false}}}, {"roam", false}, {"nodeClick", false},
		{"label", obj{{"show", true}, {"fontSize", 12}}}, {"upperLabel", obj{{"show", true}, {"height", 22}}},
		{"levels", treemapLevels()},
		{"data", tops},
	}}})
	o = withDescription(o, ledByTitle(ask.givenTitle(), altFittedAs(fmt.Sprintf("Treemap of %s by %s, %d %s in %d %s, %s in all.", spaced(t.header[vi]), spaced(t.header[xi]),
		l.drawn, plural(l.drawn, "box", "boxes"), l.deepest, plural(l.deepest, "level", "levels"), amount(all)), largestBoxes(tops, all, amount), "box", "boxes")))

	o, laid, bad := dressed(o, ask)
	if bad != nil {
		return *bad
	}
	notes = slices.Concat(notes, laid, ask.slideNotes(0))
	text := format(o)
	summary := fmt.Sprintf("treemap of %s by %s, split at /: %d %s in %d %s, %s in all, %d %s",
		t.header[vi], t.header[xi], l.drawn, plural(l.drawn, "box", "boxes"), l.deepest, plural(l.deepest, "level", "levels"), amount(all),
		len(t.rows), plural(len(t.rows), "row", "rows"))
	notes = slices.Concat([]string{summary}, nonEmpty([]string{around}), readNotes, notes, nonEmpty([]string{unitNote}), ask.sizeNote(text, "boxes", false, 1))
	notes, aside := csvAside(notes, 1)
	rep := report.Report{Option: json.RawMessage(text), Text: text, Aside: aside, Warnings: leftOut, Notes: notes}
	if len(leftOut) > 0 {
		rep.Exit = exitcode.Warnings
	}
	return ask.carry(rep, 0)
}

// notes are what stderr says of how the boxes were written: those of
// boxes drawn as one, how many had no room for a name where most, and
// else which had none, with the size that names them (t360).
func (l *laying) notes() []string {
	var notes []string
	if n := len(l.whole); n > 0 {
		notes = append(notes, fmt.Sprintf("%s, with no room for %s name over the boxes in %s, %s drawn as one box: a larger chart draws %s",
			listed(firstFew(l.whole, 3)), plural(n, "its", "their"), plural(n, "it", "them"), plural(n, "is", "are each"), plural(n, "them", "theirs")))
	}
	switch {
	case l.unnamed*2 > l.drawn && l.drawn > 20:
		notes = append(notes, fmt.Sprintf("%d of the %d boxes have no room for a name: fewer levels (a smaller du -d) or a larger chart name more", l.unnamed, l.drawn))
	case l.unnamed > 0:
		// Each said, where a few were left unnamed in silence (t360).
		notes = append(notes, fmt.Sprintf("%d of the %d boxes %s no room for a name, and %s drawn with none: %s; %s",
			l.unnamed, l.drawn, plural(l.unnamed, "has", "have"), plural(l.unnamed, "is", "are"), listed(firstFew(l.nameless, 3)), cmp.Or(l.roomy, "a larger chart names more")))
	}
	return notes
}

// roomFor is the -w and -h, the canvas w by h grown a tenth at a time to
// twice it, at which every box of tops (as they were before l laid them
// out) has room for its name, top pixels down; "" at none, or on a
// slide, whose size is its own.
func (l *laying) roomFor(tops []any, w, h, top int, slide bool) string {
	if l.unnamed == 0 || slide {
		return ""
	}
	for tenths := 11; tenths <= 20; tenths++ {
		wide, high := (w*tenths+50)/100*10, (h*tenths+50)/100*10
		try := laying{text: l.text, header: l.header, lines: l.lines}
		try.written(cloneBoxes(tops), area{8, float64(top), float64(wide - 16), float64(high - top - 8)}, 0)
		if try.unnamed == 0 {
			return fmt.Sprintf("-w %d -h %d names each", wide, high)
		}
	}
	return ""
}

// cloneBoxes is a treemap's boxes, and theirs, copied, for a layout that
// sets their labels to leave the drawn ones as they are.
func cloneBoxes(items []any) []any {
	out := make([]any, len(items))
	for i, it := range items {
		o := slices.Clone(objOf(it))
		if kids := anyList(keyOf(o, "children")); kids != nil {
			o = setKey(o, "children", cloneBoxes(kids))
		}
		out[i] = o
	}
	return out
}

// largestBoxes are the description's words for the largest boxes at the
// top, each with its share of the whole: what a treemap is read for.
func largestBoxes(tops []any, all float64, amount func(float64) string) []altPart {
	type top struct {
		name string
		size float64
	}
	var sizes []top
	for _, b := range tops {
		b := objOf(b)
		sizes = append(sizes, top{fmt.Sprint(keyOf(b, "name")), boxSize(b)})
	}
	slices.SortStableFunc(sizes, func(a, b top) int { return cmp.Compare(b.size, a.size) })
	parts := make([]altPart, len(sizes))
	for n, s := range sizes {
		said := fmt.Sprintf(" %s: %s, %s.", s.name, amount(s.size), percentOf(s.size, all))
		parts[n] = altPart{said, said}
	}
	return parts
}

// boxSize is a box of the treemap's data with what it holds.
func boxSize(b obj) float64 {
	if v, ok := keyOf(b, "value").(float64); ok {
		return v
	}
	sum := 0.0
	for _, k := range anyList(keyOf(b, "children")) {
		sum += boxSize(objOf(k))
	}
	return sum
}

// percentOf is part's share of all, whole where it is 10% or more.
func percentOf(part, all float64) string {
	if all <= 0 {
		return "0%"
	}
	p := 100 * part / all
	if p >= 10 || p == math.Trunc(p) {
		return fmt.Sprintf("%.0f%%", p)
	}
	return fmt.Sprintf("%.1f%%", p)
}

// sizeColumn is the column of a treemap's sizes: -y's, or the one
// column of numbers besides the paths.
func (t *csvTable) sizeColumn(xi int, ask csvAsk) (int, []report.Warning, *report.Report) {
	var ys []int
	var leftOut []report.Warning
	var bad *report.Report
	if ask.y != "" {
		ys, bad = t.named(ask.y, xi)
	} else {
		ys, leftOut, bad = t.numberColumns(xi)
	}
	if bad != nil {
		return 0, nil, bad
	}
	switch {
	case len(ys) == 0:
		return 0, nil, invalidCSV(fmt.Sprintf("%s has no column of numbers for the boxes' sizes", t.shown),
			"a treemap reads a row for each path: its parts split at /, and its size; -y names the column of sizes")
	case len(ys) > 1:
		names := make([]string, len(ys))
		for c, i := range ys {
			names[c] = t.header[i]
		}
		return 0, nil, csvUsage("a treemap draws one column of sizes, and %d could be it (%s): give -y one of them", len(ys), strings.Join(names, ", "))
	}
	return ys[0], leftOut, nil
}

// xAsked is -x, or where it is not given and the chart is a treemap, the
// column of paths: as du writes them, after the sizes.
func (t *csvTable) xAsked(ask csvAsk) string {
	switch {
	case ask.kind == rangeKind && ask.x == "":
		return t.planNames()
	case ask.kind == "treemap" && ask.x == "":
		return t.pathColumn()
	case curveKind(ask.kind) && ask.x == "":
		// The column of labels: 0 and 1, true and false, or with
		// --positive the one holding it (t372). Of two or more, which
		// is refused (curves), the first.
		return slices.Concat(t.labelColumns(ask.positive), []string{""})[0]
	}
	return ask.x
}

// pathColumn is the name of t's first column with a path in it, a / in a
// cell: a treemap's x where -x is not given, as du's output has its
// sizes first. "" where none has.
func (t *csvTable) pathColumn() string {
	for i := range t.header {
		for _, row := range t.rows {
			if i < len(row) && strings.Contains(row[i], "/") {
				return t.header[i]
			}
		}
	}
	return ""
}
