package cli

import (
	"slices"
	"strings"
)

// Which type takes which flag was kept in a list of each type's own, ten
// of them, and they had drifted: --change, --drawdown and --unit were
// taken and ignored by four types, and --order by a sankey (t555). It is
// one table here, a flag a row.

// noSeries is the types that draw no series along x, but rows, names or
// paths.
var noSeries = []string{rocKind, prKind, dependencyKind, parallelKind, "treemap", rangeKind}

// noneAlongX is those, and the others whose rows follow no order along x:
// --rebase, --change and --drawdown read each from one before it.
var noneAlongX = slices.Concat(noSeries, []string{"sankey", "likert"})

// untakenWords is what each type of untaken's table says of a flag it
// does not take, %s, in what it draws.
var untakenWords = map[string]string{
	rocKind:        "%s is not a curve's: it draws each score column's true positive rate against its false positive rate, a point a score",
	prKind:         "%s is not a curve's: it draws each score column's precision against its recall, a point a score",
	dependencyKind: "%s is not a dependency matrix's: its rows and its columns are the names, each after what it depends on",
	parallelKind:   "%s is not a parallel chart's: it draws each row as a line across an axis for each column, coloured by the last",
	rangeKind:      "%s is not a range's: it draws each row from one column to another, a start to an end or a before to an after",
	"treemap":      "%s is not a treemap's: its boxes are the paths, each as big as its size, inside its parent's",
	"sankey":       "%s is not a sankey's: it draws flows, each from a name to a name and as wide as its number",
	"sparkline":    "%s is not a sparkline's: it is the line alone, with no title, axis, legend or label",
	"number":       "%s is not a number tile's: it is one number of a whole column, its sum, or --mean's or --last's, and nothing else",
	"candlestick":  "a candlestick chart draws each row's open, high, low and close as a candle, in date order, the volume under them: leave out %s",
}

// untaken is what is wrong with the first flag given that --type has
// nothing for to act on, or "". A type that says more of one, what to
// give in its place, says it before (sankeyMistake); and a flag that is
// one or two types' own says whose (--positive, --totals).
func (a csvAsk) untaken() string {
	words, ok := untakenWords[a.kind]
	if !ok {
		return ""
	}
	and := func(more ...string) []string { return slices.Concat(noSeries, more) }
	named := []string{rocKind, prKind, dependencyKind, "treemap"}
	for _, f := range []struct {
		flag  string
		given bool
		not   []string
	}{
		{"--count", a.count, []string{rangeKind, "candlestick", "number"}},
		{"--sum", a.sum, []string{rangeKind, "candlestick"}},
		{"--mean", a.mean, []string{rangeKind, "candlestick"}},
		{"--by", a.by != "", append(named, rangeKind, "candlestick", "number")},
		{"--split", a.split, and("candlestick", "sparkline", "number")},
		{"--every", a.every != "", and("candlestick", "number")},
		{"--name", a.name != "", append(named, parallelKind)},
		{"--to", a.to != "", []string{rocKind, prKind, parallelKind}},
		{"--ranges", a.ranges != "", and("number")},
		{"--share", a.share, and("number")},
		{"--labels", a.labels && !a.everyPoint, []string{rocKind, prKind, parallelKind, "treemap", "candlestick", "sparkline", "number"}},
		{"--labels all", a.everyPoint, append(named, parallelKind, "candlestick", "sparkline", "number")},
		{"--highlight", len(a.highlight) > 0, append(named, rangeKind, "candlestick", "sparkline", "number")},
		{"--target", a.target != "", and("candlestick")},
		{"--limit", a.limit != "", and("candlestick")},
		{"--ratio", a.ratio != "" || a.before, and("candlestick", "number")},
		{"--sort", a.sort != "", and("candlestick", "sparkline", "number")},
		{"--order", a.order != nil, and("number", "sankey")},
		{"--rolling", a.rolling > 0, noSeries},
		{"--low", a.low != "", and("candlestick")},
		{"--high", a.high != "", and("candlestick")},
		{"--low-high", a.lowHigh, and("candlestick")},
		{"--spread", a.spread != "", noSeries},
		{"--points", a.points, noSeries},
		{"--log", a.log != "", append(named, rangeKind, "candlestick")},
		{"--from-zero", a.fromZero, append(named, parallelKind)},
		{"--top", a.top > 0, and("candlestick")},
		{"--max", a.bounds.top != nil, []string{parallelKind, rangeKind}},
		{"--min", a.bounds.bottom != nil, []string{parallelKind, rangeKind}},
		{"--same-scale", a.sameScale || a.ownScales, and("sankey")},
		{"--across", a.across > 0, and("sankey")},
		{"-n", a.n, noSeries},
		{"--mark", len(a.marks) > 0, []string{rocKind, prKind, dependencyKind, parallelKind, rangeKind}},
		{"--mark-from", a.markFrom != "", []string{rocKind, prKind, dependencyKind, parallelKind, rangeKind}},
		{"--colors", a.sides != nil, []string{rocKind, prKind, dependencyKind, parallelKind, rangeKind}},
		{"--unit", a.unit != "", []string{rocKind, prKind, dependencyKind, parallelKind}},
		{"--gaps", a.gaps, []string{"treemap"}},
		{"--title", a.title != "", []string{"sparkline", "number"}},
		{"--subtitle", a.subtitle != "", []string{"sparkline", "number"}},
		{"--slide", a.slide, []string{"sparkline", "number"}},
		{"--over", a.over != nil, []string{"sparkline", "number"}},
	} {
		if f.given && slices.Contains(f.not, a.kind) {
			return strings.Replace(words, "%s", f.flag, 1)
		}
	}
	return ""
}
