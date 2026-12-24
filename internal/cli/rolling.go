package cli

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/kmoneil/chartshot-cli/internal/report"
	"github.com/kmoneil/chartshot-cli/internal/shell"
)

// rawOpacity is how faint a series' own numbers are drawn behind its
// rolling mean: read on a white page and a dark one.
const rawOpacity = 0.4

// windows is --rolling's Ns, as given: 7, or 20,50 (or --rolling 20
// --rolling 50) for two means over candles.
type windows []int

// String is the Ns as --rolling takes them.
func (w *windows) String() string {
	if w == nil {
		return ""
	}
	parts := make([]string, len(*w))
	for k, n := range *w {
		parts[k] = strconv.Itoa(n)
	}
	return strings.Join(parts, ",")
}

// Set reads one --rolling, an N or Ns after commas.
func (w *windows) Set(s string) error {
	for part := range strings.SplitSeq(s, ",") {
		n, err := strconv.Atoi(strings.TrimSpace(part))
		if err != nil {
			return fmt.Errorf("%q is not a whole number of rows", strings.TrimSpace(part))
		}
		*w = append(*w, n)
	}
	return nil
}

// rollingFlag is --rolling as given: its Ns, and the columns it names,
// N:COLUMN, more after commas, where it smooths those alone (t446):
// --rolling 15:train_loss beside a validation loss logged as it was;
// and ema, ema:N, an exponential moving average, as a training
// dashboard draws one.
type rollingFlag struct {
	ns      windows
	columns []string
	ema     bool
}

// String is the flag as --rolling takes it.
func (f *rollingFlag) String() string {
	switch {
	case f == nil:
		return ""
	case len(f.columns) == 0:
		return map[bool]string{true: "ema:"}[f.ema] + f.ns.String()
	}
	return map[bool]string{true: "ema:"}[f.ema] + f.ns.String() + ":" + strings.Join(f.columns, ",")
}

// Set reads one --rolling: Ns after commas, or N:COLUMN and its columns
// after commas.
func (f *rollingFlag) Set(s string) error {
	for part := range strings.SplitSeq(s, ",") {
		part = strings.TrimSpace(part)
		if rest, ok := strings.CutPrefix(strings.ToLower(part), "ema:"); ok {
			f.ema, part = true, part[len(part)-len(rest):]
		}
		n, column, named := strings.Cut(part, ":")
		if !named && len(f.columns) > 0 {
			if _, err := strconv.Atoi(part); err != nil {
				f.columns = append(f.columns, part)
				continue
			}
		}
		if err := f.ns.Set(n); err != nil {
			return err
		}
		if named {
			f.columns = append(f.columns, strings.TrimSpace(column))
		}
	}
	return nil
}

// first is the first N, 0 for none.
func (w windows) first() int {
	if len(w) == 0 {
		return 0
	}
	return w[0]
}

// rollingMistake is what is wrong with --rolling as it was given, or "".
func (a csvAsk) rollingMistake() string {
	switch {
	case a.rolling == 0:
	case (len(a.rollOnly) > 0 || a.rollEMA) && a.kind == "candlestick":
		return "--rolling " + map[bool]string{true: "ema:N", false: "N:COLUMN"}[a.rollEMA] + " is a series' own, and over candles it draws the close's means: give --rolling N"
	case slices.Min(a.averages) < 2:
		return fmt.Sprintf("--rolling N draws each point as the mean of its row and the N-1 before it, so N is 2 or more, and was given %d", slices.Min(a.averages))
	case len(a.averages) > 2:
		return fmt.Sprintf("--rolling draws one mean, or over candles two, and was given %d: %s", len(a.averages), a.averages.String())
	case len(a.averages) > 1 && a.kind != "candlestick":
		return "--rolling " + a.averages.String() + " draws two means of the close over candles (--type candlestick), and each series here is drawn as one: give one N"
	case a.kind == "candlestick":
	case a.kind != "" && a.kind != "line":
		return "--rolling draws each series as a line of its means, and --type " + a.kind + " is not a line: give --type line, or leave --type out"
	case a.target != "" || a.limit != "":
		return "--rolling draws means, and --target and --limit mark the numbers that miss, which a mean is not: draw the target without --rolling"
	}
	return ""
}

// rollingColumns is the columns of ys --rolling N:COLUMN names, by place,
// or ys where it names none: of a long table's (group), a measure's in
// every name's panel, train (a) and train (b) for train. A refusal of a
// name t has not, or one not drawn, which a mean of would draw nothing.
func (t *csvTable) rollingColumns(ys []int, names []string, group *grouping) ([]int, *report.Report) {
	if len(names) == 0 {
		return ys, nil
	}
	var out []int
	for _, name := range names {
		if each := t.measureColumns(ys, name, group); len(each) > 0 {
			out = append(out, each...)
			continue
		}
		i, bad := t.column("--rolling", name)
		if bad != nil {
			return nil, bad
		}
		if !slices.Contains(ys, i) {
			return nil, csvUsage("--rolling names %s, which is not drawn: -y names the columns drawn, %s among them", t.header[i], t.header[i])
		}
		if !slices.Contains(out, i) {
			out = append(out, i)
		}
	}
	return out, nil
}

// measureColumns is the columns of ys that hold group's measure name, a
// column of a long table's, in each name's panel; none without one.
func (t *csvTable) measureColumns(ys []int, name string, group *grouping) []int {
	if group == nil {
		return nil
	}
	at := group.measureNamed(name)
	if at < 0 {
		return nil
	}
	var out []int
	for _, i := range ys {
		if _, k := group.of(t.header[i]); k == at {
			out = append(out, i)
		}
	}
	return out
}

// rolled is t with each of the columns ys the mean of its last n rows
// (t223), named for it, visits (7-day mean), and the table it was made
// from kept as unrolled, whose numbers are drawn faint behind. A
// series' first n-1 rows have no mean, which a mean of fewer would pass
// off as one, nor do the rows past its last number; within a window a
// gap is left out of the mean, and a window of gaps is one. A noisy
// series was otherwise smoothed in a script first: daily actives with
// the week's rhythm, a loss by step, a stock's price. named is whether
// --rolling named ys, which the note names then, the rest drawn as
// they are (t446). With ema, each is an exponential moving average over
// a span of n rows (emaColumn).
func (t *csvTable) rolled(xi int, ys []int, xKind string, n int, named, ema bool) (*csvTable, []string, *report.Report) {
	if n > len(t.rows) {
		return nil, nil, csvUsage("--rolling %d is a mean of %d rows, and %s has %d", n, n, t.shown, len(t.rows))
	}
	out := *t
	out.unrolled = t
	out.header = slices.Clone(t.header)
	out.numbers = make([]columnNumbers, len(t.header))
	copy(out.numbers, t.numbers)
	out.rows = make([][]string, len(t.rows))
	for r, row := range t.rows {
		out.rows[r] = slices.Clone(row)
	}
	unit, even := t.rollingUnit(xi, xKind)
	places := t.places(ys)
	for c, i := range ys {
		if ema {
			t.emaColumn(out.rows, i, n, places[c])
			out.header[i] = fmt.Sprintf("%s (%d-%s EMA)", t.header[i], n, unit)
			read := out.numbers[i]
			read.mark, read.scale, read.fixed = '.', 0, false
			out.numbers[i] = read
			continue
		}
		first, last := t.numbered(i)
		means := t.windowMeans(i, n, places[c])
		for r := range t.rows {
			// Each series' own first n-1 rows have no mean, and none
			// past its last number: a run that stopped at step 2370 drew a
			// mean of its last few to 2600 (t311).
			if r >= first+n-1 && r <= last {
				out.rows[r][i] = means[r]
			} else {
				out.rows[r][i] = ""
			}
		}
		out.header[i] = fmt.Sprintf("%s (%d-%s mean)", t.header[i], n, unit)
		// Written with a point and scaled already.
		read := out.numbers[i]
		read.mark, read.scale, read.fixed = '.', 0, false
		out.numbers[i] = read
	}
	row := "row"
	if unit != "point" {
		row = unit
	}
	before := fmt.Sprintf("the %d before it", n-1)
	if n == 2 {
		before = "the one before it"
	}
	// The rows before --since, which are not drawn, give the first drawn
	// their means (t377).
	left := ", those before --since among them"
	if short := n - 1 - t.lead; short > 0 {
		left = fmt.Sprintf(", the first %d left out", short)
		if short == 1 {
			left = ", the first left out"
		}
	}
	of := ""
	if named {
		var names []string
		for _, i := range ys {
			names = append(names, t.asWritten(i))
		}
		of = " of " + listed(names)
	}
	note := fmt.Sprintf("--rolling %d: each point%s is the mean of its %s and %s%s, and the numbers themselves are drawn faint behind",
		n, of, row, before, left)
	if ema {
		// From the first row, each before it weighing (n-1)/(n+1) of the
		// one after: a span of n.
		return &out, []string{fmt.Sprintf("--rolling ema:%d: each point%s is the exponential moving average of its %s and those before it, each weighing %s of the one after it (a span of %d), from the first, and the numbers themselves are drawn faint behind",
			n, of, row, formatNumber(roundTo(float64(n-1)/float64(n+1), 3)), n)}, nil
	}
	if !even && xKind == "dates" {
		note += "; the dates are not evenly apart, so each mean's " + strconv.Itoa(n) + " rows are no one length of time"
	}
	return &out, append([]string{note}, t.sparseNotes(ys, n)...), nil
}

// sparseNotes say of each of the columns ys that holds a number on fewer
// than half its rows, from its first to its last, that each n-row mean
// of it is of only a few, and lags in steps (t431): a loss logged every
// tenth step, smoothed beside one logged at each, drew a '15-point mean'
// of one or two numbers, a staircase behind the curve, and nothing said
// so.
func (t *csvTable) sparseNotes(ys []int, n int) []string {
	var notes []string
	for _, i := range ys {
		first, last := t.numbered(i)
		rows := last - first + 1
		has := 0
		for r := first; r <= last && r >= 0; r++ {
			if _, gap, ok := t.cell(i, t.rows[r][i]); ok && !gap {
				has++
			}
		}
		if n < 2 || rows < n || has*2 >= rows {
			continue
		}
		least, most := n, 0
		for r := max(first+n-1, n-1); r <= last; r++ {
			count := 0
			for k := r - n + 1; k <= r; k++ {
				if _, gap, ok := t.cell(i, t.rows[k][i]); ok && !gap {
					count++
				}
			}
			least, most = min(least, count), max(most, count)
		}
		of := fmt.Sprintf("%d to %d of them", least, most)
		switch {
		case least == most:
			of = fmt.Sprintf("%d of them", least)
		case most == least+1:
			of = fmt.Sprintf("%d or %d of them", least, most)
		}
		notes = append(notes, doubt(fmt.Sprintf("%s holds a number on %d of its %d rows, so each %d-row mean of it is of %s, and lags in steps: drawn alone without --rolling (-y %s) it is as logged",
			t.header[i], has, rows, n, of, shell.Word(t.asWritten(i)))))
	}
	return notes
}

// numbered is the first and last rows of column i that hold a number,
// and -1, -2 where none does.
func (t *csvTable) numbered(i int) (int, int) {
	first, last := -1, -2
	for r, row := range t.rows {
		if _, gap, ok := t.cell(i, row[i]); ok && !gap {
			if first < 0 {
				first = r
			}
			last = r
		}
	}
	return first, last
}

// windowMeans is column i's means as its cells: at each row, over its
// last n rows, as every writes a mean: four figures, or places, whichever
// keeps more; "" for each of the first n-1, and over a window of gaps.
// Each cell is read once, and added twice: read again for each window it
// is in, 40,000 rows of a day's minutes took four seconds (t572). A
// window is the end of one run of n rows and the start of the next, and
// their sums are added, as taking the row it leaves from one running sum
// would keep what is lost in rounding a large one.
func (t *csvTable) windowMeans(i, n, places int) []string {
	// ends is the sum from each row to the last of its run, and held how
	// many of the rows before each have a number.
	values, ends, held := make([]float64, len(t.rows)), make([]float64, len(t.rows)), make([]int, len(t.rows)+1)
	for r, row := range t.rows {
		held[r+1] = held[r]
		if v, gap, ok := t.cell(i, row[i]); ok && !gap {
			values[r], held[r+1] = v, held[r]+1
		}
	}
	for r, v := range slices.Backward(values) {
		ends[r] = v
		if (r+1)%n != 0 && r+1 < len(values) {
			ends[r] += ends[r+1]
		}
	}
	means := make([]string, len(t.rows))
	sum := 0.0
	for r, v := range values {
		if r%n == 0 {
			sum = 0
		}
		sum += v
		first := r - n + 1
		if first < 0 || held[r+1] == held[first] {
			continue
		}
		all := sum
		if first%n != 0 {
			all += ends[first]
		}
		means[r] = t.meanText(i, all/float64(held[r+1]-held[first]), places)
	}
	return means
}

// meanText is a mean v of column i as its cell is written: four figures,
// or places, whichever keeps more, and its percent sign where it has one.
func (t *csvTable) meanText(i int, v float64, places int) string {
	text := strconv.FormatFloat(t.rounded(v, max(places, 3-magnitude(v))), 'f', -1, 64)
	if i < len(t.numbers) && t.numbers[i].percent {
		text += "%"
	}
	return text
}

// emaColumn writes into rows column i's cell of each row as the
// exponential moving average of its number and those before it over a
// span of n, 2/(n+1) its weight: each number before weighs (n-1)/(n+1) of the one
// after, and the average is of the weights given so far, so that its
// first points lean on no one row (t446). A gap is "", and passed over.
func (t *csvTable) emaColumn(rows [][]string, i, n, places int) {
	keep := float64(n-1) / float64(n+1)
	sum, weight := 0.0, 0.0
	for r, row := range t.rows {
		v, gap, ok := t.cell(i, row[i])
		if !ok || gap {
			rows[r][i] = ""
			continue
		}
		sum, weight = v+keep*sum, 1+keep*weight
		rows[r][i] = t.meanText(i, sum/weight, places)
	}
}

// rollingUnit is what one row along x is, as a mean of n of them is
// named: day where each date is a day after the last, and so second,
// minute, hour, week, month, quarter and year; point where x holds no
// dates, or dates another step apart. even is whether the steps are of
// one length, whatever it is: n rows five minutes apart are one length of
// time, and were said to be none (t568).
func (t *csvTable) rollingUnit(xi int, xKind string) (unit string, even bool) {
	if xKind != "dates" {
		return "point", false
	}
	const day = 24 * time.Hour
	stamps := t.stamps(xi)
	for _, u := range []struct {
		name     string
		low, top time.Duration
	}{{"second", time.Second, time.Second}, {"minute", time.Minute, time.Minute}, {"hour", time.Hour, time.Hour}, {"day", day, day}, {"week", 7 * day, 7 * day}, {"month", 28 * day, 31 * day}, {"quarter", 89 * day, 92 * day}, {"year", 365 * day, 366 * day}} {
		even = len(stamps) > 1
		for k := 1; k < len(stamps) && even; k++ {
			step := stamps[k].Sub(stamps[k-1])
			even = step >= u.low && step <= u.top
		}
		if even {
			return u.name, true
		}
	}
	even = len(stamps) > 1 && stamps[1].After(stamps[0])
	for k := 2; k < len(stamps) && even; k++ {
		even = stamps[k].Sub(stamps[k-1]) == stamps[1].Sub(stamps[0])
	}
	return "point", even
}

// spanned is the table whose numbers the value axis spans: under
// --rolling the numbers themselves, drawn faint, which reach past their
// means either way; else p's own.
func (p csvPlot) spanned() *csvTable {
	if p.t.unrolled != nil {
		return p.t.unrolled
	}
	return p.t
}

// rawSeries is the series of p's numbers as the file has them, before
// --rolling made them means: a thin line each, faint, under its mean and
// named as it is, so that the server colours it as its mean and the
// legend has the one name for both; in panels on its panel's axes, as
// its mean, a smoothed run's panel each (t446). nil without --rolling.
func (p csvPlot) rawSeries() []any {
	raw := p.t.unrolled
	if raw == nil {
		return nil
	}
	q := p
	q.t = raw
	holes, _ := q.holes()
	var series []any
	for c, i := range p.ys {
		if p.t.header[i] == raw.header[i] {
			// Not smoothed (--rolling N:COLUMN): drawn as it is, once.
			continue
		}
		name, panel := p.t.header[i], obj(nil)
		if p.split {
			name, panel = p.seriesName(c), obj{{"xAxisIndex", p.panelOf(c)}, {"yAxisIndex", p.panelOf(c)}}
		}
		s := obj{{"name", name}, {"type", "line"}, {"showSymbol", false},
			{"lineStyle", obj{{"width", 1}, {"opacity", rawOpacity}}}, {"z", 1}}
		series = append(series, slices.Concat(s, panel, obj{{"data", broken(q.dataOf(i), holes)}}))
	}
	return series
}
