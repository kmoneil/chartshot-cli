package cli

import (
	"cmp"
	"fmt"
	"math"
	"slices"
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
	case a.last && a.every != "" && (a.mean || a.count || a.sum):
		return "--last takes each period's last row, and --mean, --median, --sum and --count put its rows into one otherwise: give one"
	case a.drawdown && a.rolling > 0:
		return "--drawdown draws how far each column lies under its highest so far, and --rolling its means: give one"
	case a.drawdown && (a.kind == "pie" || a.kind == "number" || a.kind == "sankey" || a.kind == "treemap" || a.kind == "likert"):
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
	case a.kind == "pie" || a.kind == "number" || a.kind == "sankey" || a.kind == "treemap" || a.kind == "likert" || a.kind == "heatmap" || a.kind == "calendar":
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
	note := "each bar is its row's change from the row before, in percent, the first row none (--change)"
	type extreme struct {
		changeAt
		what, sign string
	}
	extremes := []extreme{{rise, "largest rise", "+"}, {fall, "largest fall", ""}}
	if share {
		note = "each bar is its row as a percent of the row before, the first row none (--ratio /" + previousWord + ")"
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
		change := roundTo((v-before)/math.Abs(before)*100, 2) + 0
		if share {
			change = roundTo(v/before*100, 2) + 0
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

// rebased is t with each column of numbers but x multiplied so that its
// first number, the oldest where x holds dates, reads base (--rebase),
// and a note of it: two prices compared from one start took a factor
// each, base over the first, worked out by hand and given --scale. The
// unit its cells were written in is taken off, an index having none. A
// column whose first number is 0 is left as it is, and said.
func (t *csvTable) rebased(xi int, base float64) ([]string, *report.Report) {
	order := make([]int, len(t.rows))
	for r := range order {
		order[r] = r
	}
	if t.xKind(xi) == "dates" {
		stamps := t.stamps(xi)
		slices.SortStableFunc(order, func(a, b int) int { return stamps[a].Compare(stamps[b]) })
	}
	var done, zero []string
	for i := range t.numbers {
		if i == xi || !t.numeric(i) {
			continue
		}
		at := slices.IndexFunc(order, func(r int) bool { _, gap, ok := t.cell(i, t.rows[r][i]); return ok && !gap })
		if at < 0 {
			continue
		}
		first, _, _ := t.cell(i, t.rows[order[at]][i])
		if first == 0 {
			zero = append(zero, t.header[i])
			continue
		}
		t.numbers[i].scale = base / first
		t.numbers[i].currencies, t.numbers[i].percent, t.numbers[i].before = nil, false, false
		done = append(done, t.header[i])
	}
	var notes []string
	if len(done) > 0 {
		notes = append(notes, fmt.Sprintf("%s %s drawn as an index from %s at %s first number (--rebase)",
			listed(firstFew(done, 6)), plural(len(done), "is", "are"), formatNumber(base), plural(len(done), "its", "their")))
	}
	if len(zero) > 0 {
		notes = append(notes, doubt(fmt.Sprintf("%s %s 0 first, and no index starts from it: drawn as %s", listed(zero), plural(len(zero), "is", "are"), plural(len(zero), "it is", "they are"))))
	}
	return notes, nil
}

// drawnDown is t with each of the columns ys as how far it lies under
// its highest so far along x, in percent, 0 at each new high
// (--drawdown), and a note of the deepest: a price's fall from its peak
// was worked out in a script, the running highest kept. The rows are in
// x's order, as --rolling takes them.
func (t *csvTable) drawnDown(xi int, ys []int) (*csvTable, string) {
	out := *t
	out.header = slices.Clone(t.header)
	out.numbers = slices.Clone(t.numbers)
	out.rows = make([][]string, len(t.rows))
	for r, row := range t.rows {
		out.rows[r] = slices.Clone(row)
	}
	deepest, at, of := 0.0, "", ""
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
			down := 0.0
			if peak != 0 {
				down = roundTo((v/peak-1)*100, 2)
			}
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
	return &out, note
}
