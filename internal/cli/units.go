package cli

import (
	"fmt"
	"slices"
	"strings"

	"github.com/kmoneil/chartshot-cli/internal/report"
)

// unitPair is one of --unit's COLUMN=UNIT: the column, by its name as
// drawn, and its unit as --unit takes one.
type unitPair struct {
	column, unit string
}

// unitPairs is --unit's pairs, COLUMN=UNIT after commas or --unit
// again, or nil for one unit for every column drawn (t233): under
// --split, panels in other units, revenue in Mio. € and headcount, each
// took the one unit, and the headcount panel read 96 Mio. €. A unit
// with no = in it is one for all; given more than once, or beside a
// pair, it is refused, as which went where cannot be told.
func unitPairs(given []string) ([]unitPair, string) {
	joined := strings.Join(given, ",")
	if !strings.Contains(joined, "=") {
		if len(given) > 1 {
			return nil, "--unit is given twice: give one UNIT for every column, or COLUMN=UNIT for each"
		}
		return nil, ""
	}
	var pairs []unitPair
	for _, piece := range splitList(joined) {
		column, unit, ok := strings.Cut(piece, "=")
		column, unit = keepCommas(strings.TrimSpace(column)), strings.TrimSpace(unit)
		switch {
		case !ok || column == "" || unit == "":
			return nil, fmt.Sprintf("--unit takes one UNIT for every column, or COLUMN=UNIT for each, more after commas, and was given `%s`", strings.TrimSpace(keepCommas(piece)))
		case slices.ContainsFunc(pairs, func(p unitPair) bool { return p.column == column }):
			return nil, fmt.Sprintf("--unit names `%s` twice: give it one unit", column)
		}
		pairs = append(pairs, unitPair{column, unit})
	}
	return pairs, ""
}

// withUnits is t with --unit as the unit of the columns drawn, ys: one
// for all of them, or each pair's for its column, found by its name as
// drawn or as the file has it (t486). Under --split, one unit on more than one panel is said, with
// the panels it went on, as the run that put Mio. € on a headcount was
// told only that all were in it.
//
// A sum of a rate is written in what the rate counts: 2.6M req/min was a
// sum of 288 rows, and no rate (t462).
func (t *csvTable) withUnits(ys []int, ask csvAsk, split bool) (*csvTable, []string, *report.Report) {
	if ask.units == nil {
		unit, summed := ask.unitAsSummed(ask.unit)
		template := unitTemplate(unit)
		notes := nonEmpty([]string{summed})
		if unit := unitNamed(template); split && len(ys) > 1 && unit != "" && ask.kind != "pie" {
			names := make([]string, len(ys))
			for n, i := range ys {
				names[n] = t.header[i]
			}
			notes = append(notes, fmt.Sprintf("--unit %s is on every panel, %s: --unit COLUMN=UNIT gives one its own", unit, listed(names)))
		}
		return t.withAskedUnit(ys, template), notes, nil
	}
	drawn, asRead := make([]string, len(ys)), make([]string, len(ys))
	for n, i := range ys {
		drawn[n], asRead[n] = t.header[i], t.fileHeader(i)
	}
	given := map[int]bool{}
	var notes []string
	for _, p := range ask.units {
		at := matchingEither(drawn, asRead, p.column)
		if at == nil {
			rep := csvUsage("--unit names `%s`, and no column drawn is called that%s", p.column, didYouMean(nearest(p.column, drawn)))
			rep.Error.Hint = "the columns drawn are " + strings.Join(drawn, ", ")
			return nil, nil, rep
		}
		unit, summed := ask.unitAsSummed(p.unit)
		if summed != "" && !slices.Contains(notes, summed) {
			notes = append(notes, summed)
		}
		for _, n := range at {
			if given[n] {
				return nil, nil, csvUsage("--unit names `%s` twice: give it one unit", drawn[n])
			}
			given[n] = true
			t = t.withAskedUnit([]int{ys[n]}, unitTemplate(unit))
		}
	}
	return t, notes, nil
}
