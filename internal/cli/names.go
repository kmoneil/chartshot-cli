package cli

import (
	"fmt"
	"slices"
	"strings"

	"github.com/kmoneil/chartshot-cli/internal/report"
)

// renamed is t with the columns ys named as pairs says: COLUMN=NAME,
// and more after commas. A series is named for its column, and a
// column is named for a database (p50_ms): this is the legend's name
// for it. The column along x, x (-1 for none), is named so too, for
// the title and the axis that say it (t181). A pair that names no
// column drawn is a usage error. A column no pair names is drawn spaced,
// where that leaves no two of one name (spacedApart).
func (t *csvTable) renamed(x int, ys []int, pairs string) (*csvTable, *report.Report) {
	out, given, bad := t.namedAs(x, ys, pairs)
	if bad != nil {
		return nil, bad
	}
	header := slices.Clone(out.header)
	drawn, named := make([]string, len(ys)), map[int]bool{}
	for n, i := range ys {
		drawn[n], named[n] = header[i], given[i] != ""
	}
	for n, name := range spacedApart(drawn, named) {
		header[ys[n]] = name
	}
	if x >= 0 && !slices.Contains(ys, x) && given[x] == "" {
		header[x] = spaced(header[x])
	}
	if slices.Equal(header, out.header) {
		return out, nil
	}
	asRead := out.asRead
	if asRead == nil {
		asRead = slices.Clone(t.header)
	}
	out = out.headed(header)
	out.asRead = asRead
	return out, nil
}

// headed is t with header for its header, and what --every, --mean and
// --median kept of each column's rows (lowHigh, each) kept under the
// column's new name. Kept under the name it was read by, a column then
// spaced or given by --name lost them: no band, no whiskers, and
// --limit judged its means alone, saying none had a row past it (t412).
func (t *csvTable) headed(header []string) *csvTable {
	out := *t
	out.header = header
	out.lowHigh = rekeyed(t.lowHigh, t.header, header)
	out.each = rekeyed(t.each, t.header, header)
	return &out
}

// rekeyed is m with what it keeps under a column's name in from moved
// to the name to gives that column; nil for nil.
func rekeyed[M ~map[string]V, V any](m M, from, to []string) M {
	if m == nil {
		return nil
	}
	n := min(len(from), len(to))
	moved := map[string]bool{}
	for i := range n {
		if from[i] != to[i] {
			moved[from[i]] = true
		}
	}
	out := make(M, len(m))
	for name, v := range m {
		if !moved[name] {
			out[name] = v
		}
	}
	for i := range n {
		if v, ok := m[from[i]]; ok && from[i] != to[i] {
			out[to[i]] = v
		}
	}
	return out
}

// namedApart names each column of t after the first of its name by its
// number too, v.2 beside v, and is a note of them, "" for none. Two
// series of one name are one legend entry, -y named the first and could
// not name the second, and --low-high, which knows a column by its name,
// drew the second's band about both (t565).
func (t *csvTable) namedApart() string {
	taken := make(map[string]bool, len(t.header))
	for _, h := range t.header {
		taken[h] = true
	}
	met := make(map[string]int, len(t.header))
	var said []string
	for i, h := range t.header {
		if met[h]++; met[h] == 1 {
			continue
		}
		name := fmt.Sprintf("%s.%d", h, met[h])
		for taken[name] {
			met[h]++
			name = fmt.Sprintf("%s.%d", h, met[h])
		}
		t.header[i], taken[name] = name, true
		said = append(said, fmt.Sprintf("column %d is %s", i+1, name))
	}
	if said == nil {
		return ""
	}
	return "columns after the first of one name are numbered: " + shortList(said) + ", on the chart and to -y and the other options"
}

// namedAs is t with the columns ys named as pairs says, and the names
// given to each column, by its index.
func (t *csvTable) namedAs(x int, ys []int, pairs string) (*csvTable, map[int]string, *report.Report) {
	if strings.TrimSpace(pairs) == "" {
		return t, nil, nil
	}
	out := *t
	out.header = slices.Clone(t.header)
	if out.asRead == nil {
		out.asRead = slices.Clone(t.header)
	}
	var drawn []string
	for _, i := range ys {
		drawn = append(drawn, t.header[i])
	}
	if x >= 0 && !slices.Contains(ys, x) {
		ys = append(slices.Clone(ys), x)
	}
	given := map[int]string{}
	for _, pair := range namePairs(pairs, t.header) {
		column, name, ok := strings.Cut(pair, "=")
		column, name = strings.TrimSpace(column), strings.TrimSpace(name)
		if !ok || column == "" || name == "" {
			return nil, nil, csvUsage("--name takes COLUMN=NAME, and was given `%s`", strings.TrimSpace(pair))
		}
		// A ratio's series is named a / b, and typed as --ratio has it,
		// a/b: the spaces about the slash are not asked for.
		tight := func(s string) string { return strings.ReplaceAll(s, " / ", "/") }
		at := slices.IndexFunc(ys, func(i int) bool { return t.header[i] == column })
		if at < 0 {
			at = slices.IndexFunc(ys, func(i int) bool { return strings.EqualFold(tight(t.header[i]), tight(column)) })
		}
		if at < 0 {
			if x < 0 {
				return nil, nil, csvUsage("--name names `%s`, and no series drawn is of that column: they are %s%s",
					column, listed(drawn), didYouMean(nearest(column, drawn)))
			}
			return nil, nil, csvUsage("--name names `%s`, and neither a series drawn (%s) nor x (%s) is of that column%s",
				column, listed(drawn), t.header[x], didYouMean(nearest(column, append(slices.Clone(drawn), t.header[x]))))
		}
		// Named twice, the second put the first out unsaid; now that a
		// --name given again adds to the list, a column named again is
		// more likely a mistake than a change of mind.
		if was, twice := given[ys[at]]; twice {
			return nil, nil, csvUsage("--name names `%s` twice, %s and %s: give it one name", t.header[ys[at]], was, name)
		}
		given[ys[at]] = name
		out.header[ys[at]] = name
	}
	series := map[string]bool{}
	for _, i := range ys {
		if i != x && series[out.header[i]] {
			return nil, nil, csvUsage("--name gives two of the series one name, %s: give each its own", out.header[i])
		}
		series[out.header[i]] = i != x
	}
	named := t.headed(out.header)
	named.asRead = out.asRead
	return named, given, nil
}

// namePairs is --name's pairs. A piece with no = is more of the name
// before it, whose comma split it off, temp=Cold, room, and not a pair of
// its own (t475), but where it is one of columns, given no name.
func namePairs(pairs string, columns []string) []string {
	var out []string
	for _, piece := range splitList(pairs) {
		word := strings.TrimSpace(piece)
		if len(out) == 0 || word == "" || strings.Contains(piece, "=") || !strings.Contains(out[len(out)-1], "=") ||
			slices.ContainsFunc(columns, func(c string) bool { return strings.EqualFold(c, word) }) {
			out = append(out, piece)
			continue
		}
		out[len(out)-1] += "," + piece
	}
	return out
}

// spaced is a column's name as a chart draws it: its underscores as
// spaces, tenure_years as tenure years (t365). A database or a
// script names a column so, and a chart came out with p50_ms in the
// legend and a score_out_of_10 on an axis, or each was renamed with
// --name first. A name of underscores alone is kept.
func spaced(name string) string {
	if !strings.Contains(name, "_") {
		return name
	}
	if words := strings.Fields(strings.ReplaceAll(name, "_", " ")); len(words) > 0 {
		return strings.Join(words, " ")
	}
	return name
}

// asWritten is column i's name as the file writes it where csv only
// spaced it, and as --name gave it where it did: what stderr names a
// column by, and a file of it is named for, so that -y and a script
// find it (t365).
func (t *csvTable) asWritten(i int) string {
	if raw := t.fileHeader(i); spaced(raw) == t.header[i] {
		return raw
	}
	return t.header[i]
}

// asWrittenNames is names, csv's names of p's series, with each column csv
// only spaced as the file writes it (asWritten): what stderr says, and
// -d names a column's file for.
func (p csvPlot) asWrittenNames(names []string) []string {
	out := slices.Clone(names)
	for c, i := range p.ys {
		if c < len(out) && out[c] == p.t.header[i] {
			out[c] = p.t.asWritten(i)
		}
	}
	return out
}

// fileHeader is column i's header as the file has it, before --name:
// what a column is found by, a candle's close by "close" (t352).
func (t *csvTable) fileHeader(i int) string {
	if i < len(t.asRead) {
		return t.asRead[i]
	}
	return t.header[i]
}

// subtitleRoom is the pixels a line under the title takes.
const subtitleRoom = 18

// subtitled is the option o with text as a line under its title, and
// what is under the title moved down to make room: the plot, a legend
// under the title, a sankey, parallel axes, a pie's centre. A legend beside the title
// stays in line with it: moved, it stood between the title's row and
// the subtitle's (t192). --split's panels have the room in their
// layout (panelTop), each the same height. A chart with no title has
// nothing to put it under, which is a usage error.
func subtitled(o obj, text string) (obj, *report.Report) {
	if text == "" {
		return o, nil
	}
	at := slices.IndexFunc(o, func(e kv) bool { return e.k == "title" })
	if at < 0 {
		return nil, csvUsage("--subtitle is a line under the title, and this chart has none: give --title")
	}
	o = slices.Clone(o)
	o[at].v = append(slices.Clone(o[at].v.(obj)), kv{"subtext", text})
	for i, e := range o {
		_, panels := e.v.([]any)
		legend, _ := e.v.(obj)
		top, _ := keyOf(legend, "top").(int)
		switch {
		case e.k == "grid" && !panels, e.k == "parallel", e.k == "legend" && top > 12:
			o[i].v = lowered(e.v)
		case e.k == "series":
			series := slices.Clone(e.v.([]any))
			for n, s := range series {
				series[n] = lowered(s)
			}
			o[i].v = series
		}
	}
	return o, nil
}

// lowered is v moved down by a subtitle's room: an object whose top is
// in pixels, the first of a list of them (the top panel; those under
// it are placed by shares of the height), or a pie, by its centre.
func lowered(v any) any {
	return loweredBy(v, subtitleRoom)
}

// loweredBy is lowered, by by pixels.
func loweredBy(v any, by int) any {
	switch v := v.(type) {
	case []any:
		if len(v) == 0 {
			return v
		}
		return append([]any{loweredBy(v[0], by)}, v[1:]...)
	case obj:
		v = slices.Clone(v)
		for i, e := range v {
			top, pixels := e.v.(int)
			switch {
			case e.k == "top" && pixels:
				v[i].v = top + by
			case e.k == "center":
				v[i].v = []any{"50%", "58%"}
			}
		}
		return v
	}
	return v
}

// measuresNamed is --name's pairs less those that name what a long
// table's series hold, of, and of so named: Umsatz=Revenue where the
// series are the regions and Umsatz is in the title and on the axis
// (t494). It named no series drawn and was refused, so nothing renamed
// the measure. A pair that names a series drawn, one of drawn, is left
// for it.
func measuresNamed(pairs string, of, drawn []string) (rest string, named []string, bad *report.Report) {
	if strings.TrimSpace(pairs) == "" || len(of) == 0 {
		return pairs, of, nil
	}
	named = slices.Clone(of)
	given := map[int]string{}
	var left []string
	for _, pair := range namePairs(pairs, slices.Concat(of, drawn)) {
		column, name, _ := strings.Cut(pair, "=")
		column, name = strings.TrimSpace(column), strings.TrimSpace(name)
		k := slices.Index(of, column)
		if k < 0 {
			k = slices.IndexFunc(of, func(m string) bool { return strings.EqualFold(spaced(m), spaced(column)) })
		}
		if name == "" || k < 0 || slices.Contains(drawn, column) {
			left = append(left, keepCommas(pair))
			continue
		}
		if was, twice := given[k]; twice {
			return "", nil, csvUsage("--name names `%s` twice, %s and %s: give it one name", of[k], was, name)
		}
		given[k], named[k] = name, name
	}
	return strings.Join(left, ","), named, nil
}
