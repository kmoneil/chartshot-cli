package cli

import (
	"cmp"
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/kmoneil/chartshot-cli/internal/report"
)

// Prices (t426): two series compared from one start (--rebase), a
// period's last price where --every summed or averaged them (--last),
// and a price's fall from its peak (--drawdown). Each took a script
// first: factors of 100 over the first price worked out by hand and
// given --scale, month-end prices picked out, the running highest
// kept.

// pricesMistake is what is wrong with --rebase, --last and --drawdown as
// they were given with the rest, or "".
func (a csvAsk) pricesMistake() string {
	switch {
	case a.rebase != 0 && (math.IsNaN(a.rebase) || math.IsInf(a.rebase, 0) || a.rebase < 0):
		return fmt.Sprintf("--rebase takes the number each column starts at, 100 for an index, and was given %s", formatNumber(a.rebase))
	case a.rebase != 0 && a.scale != "":
		return "--rebase multiplies each column so it starts at its number, and --scale by a factor of its own: give one"
	case a.rebase != 0 && slices.Contains(noneAlongX, a.kind):
		return fmt.Sprintf("--rebase draws each column as an index from its first number along x, and --type %s has none", a.kind)
	case a.last && a.every != "" && (a.mean || a.count || a.sum):
		return "--last takes each period's last row, and --mean, --median, --sum and --count put its rows into one otherwise: give one"
	case a.drawdown && a.rolling > 0:
		return "--drawdown draws how far each column lies under its highest so far, and --rolling its means: give one"
	case a.drawdown && (a.kind == "pie" || a.kind == "number" || slices.Contains(noneAlongX, a.kind)):
		return fmt.Sprintf("--drawdown draws each column's fall from its highest so far along x, and --type %s has none", a.kind)
	}
	return a.changeMistake()
}

// changeMistake is what is wrong with --change as it was given with the
// rest, or "": it is a column's own steps along x, which the others
// below draw otherwise.
func (a csvAsk) changeMistake() string {
	other := ""
	flag, draws := "--change", "each row's change from the row before"
	if a.before {
		flag, draws = "--ratio /"+previousWord, "each row as a percent of the row before"
	}
	switch {
	case !a.change && !a.before:
		return ""
	case a.kind == "heatmap" && a.alongDates() != "" && !a.before:
		// Changes along the dates, laid out after (workedAlong).
		return ""
	case a.drawdown:
		other = "--drawdown its fall from its highest so far"
	case a.rebase != 0:
		other = "--rebase an index from its first, whose changes are its own"
	case a.rolling > 0:
		other = "--rolling its means"
	case slices.Contains([]string{"pie", "number", "heatmap", "calendar"}, a.kind) || slices.Contains(noneAlongX, a.kind):
		return fmt.Sprintf("%s draws %s along x, and --type %s has no such rows: --type bar, or line", flag, draws, a.kind)
	default:
		return ""
	}
	return flag + " draws " + draws + ", and " + other + ": give one"
}

// changed is t with each of the columns ys as each row's change from
// the row before along x, in percent (--change, t444), the first none,
// nor one whose row before has no number, or 0, whose change has no
// percent; and a note of the largest rise and fall: a month's return
// from month-end prices was worked out in a script. The rows are in x's
// order, as --rolling takes them. share is --ratio /previous's: each
// row as a percent of the row before, a funnel's steps (t501), under
// the column's own name, the note of the least and the most.
func (t *csvTable) changed(xi int, ys []int, share bool) (*csvTable, string) {
	out := *t
	out.header = slices.Clone(t.header)
	out.numbers = slices.Clone(t.numbers)
	out.rows = make([][]string, len(t.rows))
	for r, row := range t.rows {
		out.rows[r] = slices.Clone(row)
	}
	var rise, fall changeAt
	var fromZero []string
	for _, i := range ys {
		texts, up, down, zero := t.changes(i, share)
		for r, text := range texts {
			out.rows[r][i] = text
		}
		if up.found && (!rise.found || up.v > rise.v) {
			rise = up
		}
		if down.found && (!fall.found || down.v < fall.v) {
			fall = down
		}
		for _, r := range zero {
			fromZero = append(fromZero, strings.TrimSpace(t.rows[r][xi]))
		}
		if !share {
			out.header[i] = t.header[i] + " (change)"
		}
		// Made by csv, as a ratio is: its labels to every place
		// (everyPlace), where -0.7 beside -0.96 read as another precision.
		out.numbers[i] = columnNumbers{mark: '.', percent: true, fixed: true}
	}
	note := "each number is its row's change from the row before, in percent, the first row none (--change)"
	type extreme struct {
		changeAt
		what, sign string
	}
	extremes := []extreme{{rise, "largest rise", "+"}, {fall, "largest fall", ""}}
	if share {
		note = "each number is its row as a percent of the row before, the first row none (--ratio /" + previousWord + ")"
		extremes = []extreme{{fall, "least", ""}, {rise, "most", ""}}
		if rise == fall {
			extremes = extremes[:1]
		}
	}
	var said []string
	for _, s := range extremes {
		if s.found {
			said = append(said, fmt.Sprintf("the %s, %s's %s%s%%, at %s", s.what, t.header[s.i], s.sign, formatNumber(s.v), cmp.Or(strings.TrimSpace(t.rows[s.r][xi]), "its row")))
		}
	}
	if len(said) > 0 {
		note += ": " + strings.Join(said, "; ")
	}
	if len(fromZero) > 0 {
		// A bar not drawn is said: from 0, a change has no percent.
		note += fmt.Sprintf("; none at %s, whose row before is 0, %s", listed(firstFew(fromZero, 4)), map[bool]string{false: "from which a change has no percent", true: "of which there is no percent"}[share])
	}
	return &out, note
}

// changeAt is a column's change at a row, where found: the largest rise or
// fall, kept as its row and column, not a value a row.
type changeAt struct {
	v     float64
	r, i  int
	found bool
}

// changes is column i's change at each row from the row before, as its
// cell writes it, "" for none; its largest rise and fall; and the rows
// whose row before is 0, from which a change has no percent. Against the
// size of the one before: -10 to -5 is a rise of 50%, where v over it
// less 1 said a fall. A change with no finite percent (1e-300 to 1e300)
// is none, not +Inf. With share, each row as a percent of the row
// before in place of its change from it, and rise and fall the most and
// the least of them.
func (t *csvTable) changes(i int, share bool) (texts []string, rise, fall changeAt, fromZero []int) {
	texts = make([]string, len(t.rows))
	before, has := 0.0, false
	for r, row := range t.rows {
		v, gap, ok := t.cell(i, row[i])
		number := ok && !gap
		change := t.rounded((v-before)/math.Abs(before)*100, 2) + 0
		if share {
			change = t.rounded(v/before*100, 2) + 0
		}
		switch {
		case !number || !has:
		case before == 0:
			fromZero = append(fromZero, r)
		case !math.IsInf(change, 0) && !math.IsNaN(change):
			texts[r] = formatNumber(change)
			if (share || change > 0) && (!rise.found || change > rise.v) {
				rise = changeAt{change, r, i, true}
			}
			if (share || change < 0) && (!fall.found || change < fall.v) {
				fall = changeAt{change, r, i, true}
			}
		}
		before, has = v, number
	}
	return texts, rise, fall, fromZero
}

// periodHow is how --every puts a period's rows into one: their sum, by
// default; their mean or median (averaging); or with --last, the
// newest's number.
func (a csvAsk) periodHow() string {
	if a.last {
		return "last"
	}
	return a.averaging()
}

// indexed is t as --rebase leaves its columns ys (rebased), t itself
// without it, or the report of --top beside it, which adds series up.
func (t *csvTable) indexed(xi int, ys []int, plan *target, ask csvAsk) (*csvTable, []string, *report.Report) {
	switch {
	case ask.rebase == 0:
		return t, nil, nil
	case ask.top > 0 && len(ys) > 1:
		return nil, nil, csvUsage("--rebase draws each series as an index from a start of its own, and --top adds the smallest into Other, whose indexes do not add up: leave one out")
	}
	return t.rebased(xi, ys, ask, t.indexedBy(ys, plan, ask))
}

// rebased is t with each of the columns ys, as drawn, multiplied so that
// its first number along x reads base (--rebase), and what is said of
// it: two prices compared from one start took a factor each, base over
// the first, worked out by hand and given --scale. The first is that of
// the first row drawn, past the rows --rolling's means take in before
// --since: worked out on the file's own columns, before --since, --by and
// --every, an index said to start at 100 started at 250 (t536). follows
// is the columns that take another's factor, -1 for none (indexedBy). The
// ends of a band and the dots about a column are multiplied with it. The
// unit its cells were written in is taken off, an index having none. A
// column whose first number is 0 or less is left as it is, and said: from
// -5, an index of 100 drew a rise as a fall (t537).
func (t *csvTable) rebased(xi int, ys []int, ask csvAsk, follows map[int]int) (*csvTable, []string, *report.Report) {
	out := *t
	out.numbers = slices.Clone(t.numbers)
	from := t.leading(xi, ask)
	var done, zero []string
	for _, i := range ys {
		by, other := follows[i]
		if !other {
			by = i
		}
		if by < 0 {
			continue
		}
		at := slices.IndexFunc(t.rows[from:], func(row []string) bool { _, gap, ok := t.cell(by, row[by]); return ok && !gap })
		if at < 0 {
			continue
		}
		first, _, _ := t.cell(by, t.rows[from+at][by])
		if first <= 0 {
			if !other {
				zero = append(zero, t.header[i])
			}
			continue
		}
		factor := ask.rebase / first
		n := &out.numbers[i]
		n.scale = cmp.Or(n.scale, 1) * factor
		n.currencies, n.percent, n.before = nil, false, false
		how := fmt.Sprintf("as an index from %s at %s", formatNumber(ask.rebase), strconv.FormatFloat(first, 'g', -1, 64))
		if bad := out.outgrown(i, how); bad != nil {
			return nil, nil, bad
		}
		if !out.bandsTimes(t.header[i], factor) {
			return nil, nil, t.tooLarge(-1, fmt.Sprintf("the numbers about %s, %s, are", t.header[i], how))
		}
		if !other {
			done = append(done, t.header[i])
		}
	}
	var notes []string
	if len(done) > 0 {
		notes = append(notes, fmt.Sprintf("%s %s drawn as an index from %s at %s first number (--rebase)",
			listed(firstFew(done, 6)), plural(len(done), "is", "are"), formatNumber(ask.rebase), plural(len(done), "its", "their")))
	}
	if len(zero) > 0 {
		notes = append(notes, doubt(fmt.Sprintf("%s %s 0 or less first, and no index starts from it: drawn as %s", listed(zero), plural(len(zero), "is", "are"), plural(len(zero), "it is", "they are"))))
	}
	return &out, notes, nil
}

// indexedBy is the columns of ys that take another's factor in an index,
// by the column whose it is: a target's or a limit's its series', which
// it is read against, and a candle's open, high and low its close's, or
// each would start at the one number; and -1 for a candle's volume,
// which is no price.
func (t *csvTable) indexedBy(ys []int, plan *target, ask csvAsk) map[int]int {
	follows := map[int]int{}
	if plan != nil && plan.column && len(ys) == 2 {
		follows[ys[1]] = ys[0]
	}
	if ask.kind != "candlestick" {
		return follows
	}
	p := csvPlot{t: t, ys: ys, yGiven: ask.y != "", yOrder: splitNames(ask.y)}
	if p.ys = p.candleColumns(); !p.candlesFound() {
		return follows
	}
	for _, i := range p.ys[:3] {
		follows[i] = p.ys[3]
	}
	for _, i := range p.ys[4:] {
		follows[i] = -1
	}
	return follows
}

// bandsTimes multiplies by factor what t keeps beside the column headed
// name, each in maps of its own: the lowest and highest of its rows, the
// rows themselves, and --low's and --high's, which are of the one drawn.
// It is false where one is then past the largest number there is.
func (t *csvTable) bandsTimes(name string, factor float64) bool {
	held := true
	by := func(v float64) float64 {
		v = times(v, factor)
		held = held && !math.IsInf(v, 0) && !math.IsNaN(v)
		return v
	}
	ends := func(of map[string][2]float64) map[string][2]float64 {
		out := make(map[string][2]float64, len(of))
		for x, e := range of {
			out[x] = [2]float64{by(e[0]), by(e[1])}
		}
		return out
	}
	if of, ok := t.lowHigh[name]; ok {
		t.lowHigh = maps.Clone(t.lowHigh)
		t.lowHigh[name] = ends(of)
	}
	if of, ok := t.each[name]; ok {
		t.each = maps.Clone(t.each)
		t.each[name] = make(map[string][]float64, len(of))
		for x, values := range of {
			for _, v := range values {
				t.each[name][x] = append(t.each[name][x], by(v))
			}
		}
	}
	if t.interval != nil {
		t.interval = ends(t.interval)
	}
	return held
}

// drawnDown is t with each of the columns ys as how far it lies under
// its highest so far along x, in percent, 0 at each new high
// (--drawdown), and a note of the deepest: a price's fall from its peak
// was worked out in a script, the running highest kept. The rows are in
// x's order, as --rolling takes them. While the highest is 0 or less there
// is none, and it is said, as --change says one: a fall from -5 to -20
// was drawn as a rise of 300% (t537).
func (t *csvTable) drawnDown(xi int, ys []int) (*csvTable, string) {
	out := *t
	out.header = slices.Clone(t.header)
	out.numbers = slices.Clone(t.numbers)
	out.rows = make([][]string, len(t.rows))
	for r, row := range t.rows {
		out.rows[r] = slices.Clone(row)
	}
	deepest, at, of := 0.0, "", ""
	var none []string
	for _, i := range ys {
		peak, seen := 0.0, false
		for r, row := range t.rows {
			v, gap, ok := t.cell(i, row[i])
			if !ok || gap {
				continue
			}
			if !seen || v > peak {
				peak, seen = v, true
			}
			if peak <= 0 {
				out.rows[r][i] = ""
				none = append(none, cmp.Or(strings.TrimSpace(row[xi]), "its row"))
				continue
			}
			down := t.rounded((v/peak-1)*100, 2)
			out.rows[r][i] = formatNumber(down + 0)
			if down < deepest {
				deepest, at, of = down, strings.TrimSpace(row[xi]), t.header[i]
			}
		}
		out.header[i] = t.header[i] + " (drawdown)"
		out.numbers[i] = columnNumbers{mark: '.', percent: true}
	}
	note := "each line is how far its column lies under its highest so far, in percent, 0 at each new high (--drawdown)"
	if of != "" {
		note += fmt.Sprintf(": the deepest, %s's %s%%, at %s", of, formatNumber(deepest), cmp.Or(at, "its row"))
	}
	if len(none) > 0 {
		note += fmt.Sprintf("; none at %s, where the highest so far is 0 or less, of which there is no percent", listed(firstFew(none, 4)))
	}
	return &out, note
}
