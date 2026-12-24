package cli

import (
	"fmt"
	"math"
	"strings"
)

// A total row checked (t200): csv leaves out the total under an export's
// rows, and only a script of one's own showed a total over what the
// cells add up to: one cell, n.v., read as a gap, held it. A total the cells do not add up to points at
// a cell csv did not read as the file means it, or a row not there.
// The rows are the file's: under --since the total of all was held to
// be more than the days drawn add up to (t568).

// totalNotes say where a total left out under the table is not what the
// columns ys add up to, nor their mean (an average row named Total), to
// the places the total is written to. They are about the file, and quote
// its numbers before --scale's factor (fileCell): 4.743,01119 was said
// of a total the file writes 4.743.011,19 (t414).
func (t *csvTable) totalNotes(ys []int) []string {
	var notes []string
	for _, r := range t.below {
		// Only a total keeps its cells.
		for _, i := range ys {
			if i >= len(r.record) || i >= len(t.numbers) {
				continue
			}
			total, gap, ok := t.fileCell(i, r.record[i])
			if !ok || gap {
				continue
			}
			sum, n := 0.0, 0
			for _, row := range t.fileRows() {
				if v, gap, ok := t.fileCell(i, row[i]); ok && !gap {
					sum, n = sum+v, n+1
				}
			}
			places := placesIn(r.record[i], t.mark(i))
			close := func(v float64) bool {
				return math.Abs(total-v) <= 0.5*math.Pow(10, -float64(places))+1e-9*math.Abs(total)
			}
			if n == 0 || close(sum) || close(sum/float64(n)) {
				continue
			}
			notes = append(notes, doubt(t.totalNote(r, i, total, sum, places)))
		}
	}
	return notes
}

// fileRows is the rows the file holds, those not drawn among them.
func (t *csvTable) fileRows() [][]string {
	if t.whole != nil {
		return t.whole
	}
	return t.rows
}

// totalNote says that row r's total of column i is not its cells' sum,
// and by how much, and names a cell drawn as a gap that may hold the
// difference: line 9's n.v.
func (t *csvTable) totalNote(r leftRow, i int, total, sum float64, places int) string {
	for _, row := range t.fileRows() {
		if v, gap, ok := t.fileCell(i, row[i]); ok && !gap {
			places = max(places, placesOf(v))
		}
	}
	mark := t.mark(i)
	more := "more"
	if total < sum {
		more = "less"
	}
	note := fmt.Sprintf("%s: line %d's total, %s, is %s %s than its cells add up to, %s",
		t.header[i], r.line, labelText(total, places, mark, ""), labelText(math.Abs(total-sum), places, mark, ""), more, labelText(sum, places, mark, ""))
	c := t.numbers[i]
	var first evidence
	for _, e := range []evidence{c.firstWorded, c.firstError, c.firstGapped} {
		if e.line > 0 && (first.line == 0 || e.line < first.line) {
			first = e
		}
	}
	switch {
	case total > sum && first.line > 0:
		return note + fmt.Sprintf(": line %d's %s, drawn as a gap, may hold it", first.line, first.text)
	case total > sum:
		return note + ": a cell may be empty, or a row not in the file"
	}
	return note + ": a cell may be counted twice, or the total be older than the rows"
}

// placesIn is how many digits s writes after its decimal mark: 2 of
// 4.743.011,19 with a comma.
func placesIn(s string, mark rune) int {
	at := strings.LastIndexByte(s, byte(mark))
	if at < 0 {
		return 0
	}
	n := 0
	for _, r := range s[at+1:] {
		if r < '0' || r > '9' {
			break
		}
		n++
	}
	return n
}
