package cli

import (
	"fmt"
	"strings"

	"github.com/kmoneil/chartshot-cli/internal/shell"
)

// A stuck sensor (t497): 180 minutes of exactly 4.2 in a column that
// changes at nearly every row were drawn as a reading, a flat line no
// one asked about. csv cannot know a logger failed, but a column that
// holds one value far longer than it holds any other anywhere says so.

// The fewest rows a run is said from, the fewest runs a column has for
// one to stand out of, and how many times the next longest it is.
const (
	stuckRows  = 20
	stuckRuns  = 10
	stuckTimes = 8
)

// sameRun is rows of one number one after another in a column: its first
// row, how many, and the number as the file writes it.
type sameRun struct {
	first, rows int
	text        string
}

// longestRun is the longest run of one number in column i, the length
// of the next longest, and how many runs there are; a gap ends a run
// and is none.
func (t *csvTable) longestRun(i int) (longest sameRun, next, runs int) {
	var now sameRun
	var was float64
	end := func() {
		switch {
		case now.rows > longest.rows:
			longest, next = now, longest.rows
		case now.rows > next:
			next = now.rows
		}
		now = sameRun{}
	}
	for r, row := range t.rows {
		v, gap, ok := t.cell(i, row[i])
		switch {
		case gap || !ok:
			end()
		case now.rows > 0 && v == was:
			now.rows++
		default:
			end()
			now, was = sameRun{first: r, rows: 1, text: strings.TrimSpace(row[i])}, v
			runs++
		}
	}
	end()
	return longest, next, runs
}

// stuckNotes say, of each of the columns ys along dates, a run of one
// number far longer than any other in it, with where it is and how its
// rows are read as gaps.
func (t *csvTable) stuckNotes(xi int, ys []int) []string {
	if len(t.rows) < stuckRows*2 || t.xKind(xi) != "dates" {
		return nil
	}
	var notes []string
	for _, i := range ys {
		if i >= len(t.header) || i == xi {
			continue
		}
		longest, next, runs := t.longestRun(i)
		if longest.rows < stuckRows || runs < stuckRuns || longest.rows < stuckTimes*max(next, 1) {
			continue
		}
		last := longest.first + longest.rows - 1
		from, to := strings.TrimSpace(t.rows[longest.first][xi]), strings.TrimSpace(t.rows[last][xi])
		// A log newest first: --missing takes the earlier end first.
		a, _ := t.when(from)
		if b, _ := t.when(to); b < a {
			from, to = to, from
		}
		notes = append(notes, doubt(fmt.Sprintf("%s is %s on %d rows running, %s to %s%s, where no other number holds for more than %d: if its sensor was stuck, --missing %s reads them as gaps",
			t.header[i], longest.text, longest.rows, from, to, t.lineSaid(" (lines %d to %d)", t.lines[longest.first], t.lines[last]), next, shell.Word(t.header[i]+"="+from+"/"+to))))
	}
	return notes
}
