package report

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// WarningLines are warnings' lines as stderr says them (WarningLine), a
// mistake made alike in many places said once (t364). One unknown key on
// each of twelve axes printed a line for each, 48 for four keys, and the
// few warnings that differed were lost among them; a label's position
// given as a list printed one for each of 34 points. --json keeps every
// warning, each with its own path.
//
// A chart's warnings alike but for the indexes in their paths are one
// line, at the first's place, its indexes listed and how many it stands
// for: warning xAxis[0-11].axisLabel.showMinLabel: unknown key ignored,
// 12 times (W1001). A diagram's, each at its own line of the source and
// in its own words, are said as they come up to diagramMost of one code
// in one file, and the rest of that code counted in one line.
func WarningLines(ws []Warning) []string {
	keys := groupKeys(ws)
	groups := map[string][]Warning{}
	for i, w := range ws {
		groups[keys[i]] = append(groups[keys[i]], w)
	}
	var lines []string
	seen := map[string]int{}
	for i, w := range ws {
		k := keys[i]
		seen[k]++
		group := groups[k]
		switch {
		case len(group) == 1:
			lines = append(lines, WarningLine(w))
		case !diagramWarning(w):
			if seen[k] == 1 {
				lines = append(lines, foldedLine(group))
			}
		case len(group) <= diagramMost+1 || seen[k] <= diagramMost:
			lines = append(lines, WarningLine(w))
		case seen[k] == diagramMost+1:
			more := w
			more.Line, more.Column = 0, 0
			more.Message = fmt.Sprintf("and %d more like these; --json says each", len(group)-diagramMost)
			lines = append(lines, WarningLine(more))
		}
	}
	return lines
}

// groupKeys is the group of each of ws, those said in one line: a
// diagram's of one code in one file; a chart's alike but for one index
// in their paths, or for several where they take every one's indexes
// with every other's, so that a line says only the places warned of.
// Else they are split by the last index that differs: mistakes at
// series[0].data[0-2] and at series[1].data[3] are two lines, where one
// would say series[1].data[0] too. A warning with no code is alone.
func groupKeys(ws []Warning) []string {
	keys := make([]string, len(ws))
	shapes := map[string][]int{}
	for i, w := range ws {
		switch {
		case w.Code == "":
			keys[i] = "alone\x00" + strconv.Itoa(i)
		case diagramWarning(w):
			keys[i] = strings.Join([]string{"diagram", w.File, w.Input, severityOf(w), w.Code}, "\x00")
		default:
			shape := strings.Join([]string{"chart", w.Input, severityOf(w), w.Code, w.Message, pathIndex.ReplaceAllString(w.Path, "[]")}, "\x00")
			shapes[shape] = append(shapes[shape], i)
		}
	}
	for shape, members := range shapes {
		shapeKeys(keys, ws, shape, members)
	}
	return keys
}

// shapeKeys sets the keys of members, warnings of ws alike in shape, so
// that one key holds only those that one line can say exactly.
func shapeKeys(keys []string, ws []Warning, shape string, members []int) {
	at := make([][]string, len(members))
	for m, i := range members {
		for _, found := range pathIndex.FindAllStringSubmatch(ws[i].Path, -1) {
			at[m] = append(at[m], found[1])
		}
	}
	if whole(at) {
		for _, i := range members {
			keys[i] = shape
		}
		return
	}
	last := -1
	for s := range at[0] {
		for m := range at {
			if at[m][s] != at[0][s] {
				last = s
			}
		}
	}
	for m, i := range members {
		slots := slices.Clone(at[m])
		if last >= 0 {
			slots[last] = ""
		}
		keys[i] = shape + "\x00" + strings.Join(slots, ",")
	}
}

// whole is whether the indexes at, each warning's in its path's order,
// are every one of the slots' indexes with every other: series[0-3] by
// data[0,1] when each of the eight is there, so one line says no place
// that was not warned of.
func whole(at [][]string) bool {
	tuples := map[string]bool{}
	slots := make([]map[string]bool, len(at[0]))
	for s := range slots {
		slots[s] = map[string]bool{}
	}
	for _, idx := range at {
		tuples[strings.Join(idx, ",")] = true
		for s, n := range idx {
			slots[s][n] = true
		}
	}
	all := 1
	for _, slot := range slots {
		all *= len(slot)
		if all > len(tuples) {
			return false
		}
	}
	return all == len(tuples)
}

// diagramMost is the most warnings of one code in one diagram's file
// said each in its own line; the rest are counted.
const diagramMost = 3

// pathIndex is an index in a warning's path: series[3].
var pathIndex = regexp.MustCompile(`\[(\d+)\]`)

// diagramWarning is whether w is a finding in a diagram's source, which
// WarningLine writes as a compiler does.
func diagramWarning(w Warning) bool {
	return w.Line > 0 || w.File != ""
}

// foldedLine is the one line of a chart's warnings alike but for the
// indexes in their paths: each index that differs said as the ones it
// takes, xAxis[0-11], and how many warnings the line stands for. A
// series' name is said where they are all in it; of several series the
// indexes say which, and --json names each.
func foldedLine(ws []Warning) string {
	parts := pathIndex.Split(ws[0].Path, -1)
	slots := make([][]int, len(parts)-1)
	for _, w := range ws {
		for s, m := range pathIndex.FindAllStringSubmatch(w.Path, -1) {
			if n, err := strconv.Atoi(m[1]); err == nil && s < len(slots) {
				slots[s] = append(slots[s], n)
			}
		}
	}
	var path strings.Builder
	for s, part := range parts {
		path.WriteString(part)
		if s < len(slots) {
			path.WriteString("[" + runs(slots[s]) + "]")
		}
	}
	w := ws[0]
	w.Path = path.String()
	if slices.ContainsFunc(ws, func(o Warning) bool { return o.Series != w.Series }) {
		w.Series = ""
	}
	w.Message += fmt.Sprintf(", %d times", len(ws))
	return WarningLine(w)
}

// runs is the indexes ns, sorted and each once, with three or more in a
// row written as the first and last: 0-11, or 0,2,5-9. Past eight runs,
// the rest are left out after an ellipsis.
func runs(ns []int) string {
	ns = slices.Compact(slices.Sorted(slices.Values(ns)))
	var out []string
	for i := 0; i < len(ns); {
		j := i
		for j+1 < len(ns) && ns[j+1] == ns[j]+1 {
			j++
		}
		switch {
		case j-i >= 2:
			out = append(out, fmt.Sprintf("%d-%d", ns[i], ns[j]))
		default:
			for k := i; k <= j; k++ {
				out = append(out, strconv.Itoa(ns[k]))
			}
		}
		i = j + 1
	}
	if len(out) > 8 {
		out = append(out[:8], "…")
	}
	return strings.Join(out, ",")
}
