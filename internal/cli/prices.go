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
	return ""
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
