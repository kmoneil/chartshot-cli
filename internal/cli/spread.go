package cli

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
)

// --spread and --points (t368): a mean of repeated rows, replicates of
// a dose or runs of a benchmark, with its spread and its rows, where
// each name's mean, standard deviation and points were worked out by a
// script first. --spread draws the mean's spread as --low-high draws a
// group's lowest and highest (lowhigh.go): whiskers on bars, a band
// about a line. --points lays each row over it as a dot.

// spreads are --spread's: a standard deviation either side of the mean,
// its standard error, or its 95% confidence interval by Student's t.
var spreads = []string{"sd", "se", "ci"}

// spreadMistake is what is wrong with --spread and --points as they were
// given with the rest, or "".
func (a csvAsk) spreadMistake() string {
	switch {
	case a.spread != "" && !slices.Contains(spreads, a.spread):
		return fmt.Sprintf("--spread takes sd (a standard deviation either side of the mean), se (its standard error) or ci (its 95%% confidence interval), and was given `%s`%s",
			a.spread, didYouMean(nearest(a.spread, spreads)))
	case a.spread != "" && a.median:
		return "--spread " + a.spread + " is about a mean: give --mean, or --median --low-high for each one's lowest and highest"
	case a.spread != "" && a.lowHigh:
		return "--spread and --low-high each draw whiskers about the mean, its spread or its rows' lowest and highest: give one"
	case a.spread != "" && !a.mean:
		return "--spread draws the spread of the rows put into one about their mean: give --mean, with --every PERIOD or for the rows of one name"
	case a.points && !a.mean:
		return "--points draws each row put into one as a dot over its mean or median: give --mean or --median, with --every PERIOD or for the rows of one name"
	}
	return ""
}

// pointsMistake is what is wrong with --points for a chart of kind with
// names, the series drawn, or "": over a line each series' rows are
// dots of its colour (t433), and beside grouped bars a dot would need
// its bar's place. A series a name from --by was refused in words of
// bars, though --type line was asked.
func pointsMistake(kind string, names []string, written []string) string {
	if len(names) < 2 || lineKind(kind) {
		return ""
	}
	return fmt.Sprintf("--points draws each row as a dot over its series' mean, and beside %d bars at a place a dot would need its bar's place (%s): --type line draws a dot over each line, or -y one column",
		len(names), strings.Join(written, ", "))
}

// aboutMeans is whether something is drawn about each mean or median
// from the rows put into it: --low-high's lowest and highest, or
// --spread's spread.
func (a csvAsk) aboutMeans() bool {
	return a.lowHigh || a.spread != ""
}

// spreadAbout is the low and high end of the spread of values about
// their mean: sd, se or ci; false for fewer than two, which have none.
func spreadAbout(values []float64, spread string) (float64, float64, bool) {
	n := len(values)
	if n < 2 {
		return 0, 0, false
	}
	mean := 0.0
	for _, v := range values {
		mean += v
	}
	mean /= float64(n)
	squares := 0.0
	for _, v := range values {
		squares += (v - mean) * (v - mean)
	}
	by := math.Sqrt(squares / float64(n-1))
	switch spread {
	case "se":
		by /= math.Sqrt(float64(n))
	case "ci":
		by = studentT975(n-1) * by / math.Sqrt(float64(n))
	}
	// To six figures, finer than a whisker's end is drawn: whole, each
	// was 0.4547586864315065 in the option.
	six := func(v float64) float64 {
		f, _ := strconv.ParseFloat(strconv.FormatFloat(v, 'g', 6, 64), 64)
		return f
	}
	return six(mean - by), six(mean + by), true
}

// tTable is Student's t at 0.975, a 95% interval's two sides, for 1 to
// 30 degrees of freedom.
var tTable = [...]float64{12.706204736, 4.302652730, 3.182446305, 2.776445105, 2.570581836,
	2.446911851, 2.364624252, 2.306004135, 2.262157163, 2.228138852,
	2.200985160, 2.178812830, 2.160368656, 2.144786688, 2.131449546,
	2.119905299, 2.109815578, 2.100922040, 2.093024054, 2.085963447,
	2.079613845, 2.073873068, 2.068657610, 2.063898562, 2.059538553,
	2.055529439, 2.051830516, 2.048407142, 2.045229642, 2.042272456}

// studentT975 is Student's t at 0.975 for df degrees of freedom: the
// table's to 30, past it the normal's 1.96 with Cornish and Fisher's
// first three terms, within 1e-5 of it there and nearer after.
func studentT975(df int) float64 {
	if df <= len(tTable) {
		return tTable[df-1]
	}
	z, d := 1.959963985, float64(df)
	z3, z5, z7 := z*z*z, math.Pow(z, 5), math.Pow(z, 7)
	return z + (z3+z)/(4*d) + (5*z5+16*z3+3*z)/(96*d*d) + (3*z7+19*z5+17*z3-15*z)/(384*d*d*d)
}

// spreadWords is how a note names a spread.
func spreadWords(spread string) string {
	return map[string]string{
		"sd": "a standard deviation either side of its mean",
		"se": "the standard error of its mean either side of it",
		"ci": "the 95% confidence interval of its mean, by Student's t",
	}[spread]
}

// spreadNote says what --spread drew about each bar or line, and of how
// many rows each is: "" without it. Those of one row, which have no
// spread, are named.
func (p csvPlot) spreadNote() string {
	if p.spread == "" || len(p.ys) == 0 {
		return ""
	}
	least, most := math.MaxInt, 0
	var lone []string
	for c, i := range p.ys {
		for _, row := range p.t.rows {
			x := strings.TrimSpace(row[p.xi])
			n := len(p.t.each[p.t.header[i]][x])
			if n == 0 {
				continue
			}
			least, most = min(least, n), max(most, n)
			if n == 1 && c == 0 {
				lone = append(lone, x)
			}
		}
	}
	if most == 0 {
		return ""
	}
	of := fmt.Sprintf("%d rows each", most)
	if least != most {
		of = fmt.Sprintf("%d to %d rows each", least, most)
	}
	what := "the whisker on each bar runs"
	if lineKind(p.kind) {
		what = "the band about each line runs"
	}
	note := fmt.Sprintf("%s %s (--spread %s), of %s", what, spreadWords(p.spread), p.spread, of)
	if len(lone) > 0 {
		note += fmt.Sprintf("; %s %s one row, and no spread", listed(lone[:min(len(lone), 6)]), plural(len(lone), "has", "have"))
	}
	return note
}

// withPoints is o with each row put into one drawn as a dot over its
// mean or median, in its series' colour ringed in white (--points); o
// as it is without. Unringed, a dot on its bar was the bar's colour on
// itself, and unseen. The dots are a scatter for each series drawn, at
// x's places along the axis as the series has them: a bar's by its
// place, a line on a time axis by its time; on its panel where each has
// one. A series a name (--by) has its own (t433): means with their
// spread and every replicate, a group each, is a lab's figure.
func (p csvPlot) withPoints(o obj) obj {
	if !p.points || p.t.each == nil {
		return o
	}
	series := keyOf(o, "series").([]any)
	out := slices.Clone(series)
	for n, i := range p.ys[:min(len(p.ys), len(series))] {
		if dots := p.dotsOf(series[n].(obj), i, n); dots != nil {
			out = append(out, dots)
		}
	}
	return setKey(o, "series", out)
}

// dotsOf is the scatter of column i's rows, drawn as s, the n-th series:
// nil where none was put into one.
func (p csvPlot) dotsOf(s obj, i, n int) obj {
	drawn := dataList(keyOf(s, "data"))
	rows := p.t.each[p.t.header[i]]
	var dots []any
	for r, row := range p.t.rows {
		var at any = r
		if r < len(drawn) {
			if pair, ok := valueOf(drawn[r]).(compact); ok && len(pair) == 2 {
				at = pair[0]
			}
		}
		for _, v := range rows[strings.TrimSpace(row[p.xi])] {
			dots = append(dots, compact{at, v})
		}
	}
	if len(dots) == 0 {
		return nil
	}
	colour := p.colours[n%len(p.colours)]
	if c, ok := keyOf(objOf(keyOf(s, "itemStyle")), "color").(string); ok {
		colour = c
	}
	scatter := obj{{"type", "scatter"}, {"symbolSize", 7}, {"z", 3},
		{"itemStyle", obj{{"color", colour}, {"borderColor", "#ffffff"}, {"borderWidth", 1.5}}}, {"data", compact(dots)}}
	for _, k := range []string{"xAxisIndex", "yAxisIndex"} {
		if v, ok := keyOf(s, k).(int); ok {
			scatter = append(scatter, kv{k, v})
		}
	}
	return scatter
}

// pointsNote says what --points drew: "" without it.
func (p csvPlot) pointsNote() string {
	if !p.points || p.t.each == nil {
		return ""
	}
	n := 0
	for _, i := range p.ys {
		for _, values := range p.t.each[p.t.header[i]] {
			n += len(values)
		}
	}
	over := "its bar"
	if lineKind(p.kind) {
		over = "the line"
	}
	return fmt.Sprintf("each of the %d rows is a dot over %s (--points)", n, over)
}
