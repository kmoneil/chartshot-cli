package cli

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/kmoneil/chartshot-cli/internal/report"
)

// squared makes records, and a header of their names that is one cell
// longer or shorter, of one width, which it returns. The header is the
// first record as wide as most lines, so one a cell off was passed over
// as a title, and the first row of data named the columns, with nothing
// said (t529). Where the cell is an empty one at the end, of the header
// (a,b,) or of every row, it is cut; else which column has no name, or
// which name no column, is not for csv to guess, and it is refused.
func squared(shown string, records [][]string, lines []int, width int) (int, *report.Report) {
	first := slices.IndexFunc(records, func(r []string) bool { return filled(r) >= 2 && len(r) == width })
	at := first - 1
	for at >= 0 && filled(records[at]) == 0 {
		at--
	}
	if at < 0 || !namesOver(records[at], records[first:]) {
		return width, nil
	}
	names := records[at]
	rows := records[first:]
	switch {
	case len(names) == width+1 && strings.TrimSpace(names[width]) == "":
		records[at] = names[:width]
		return width, nil
	case len(names) == width-1 && !slices.ContainsFunc(rows, func(r []string) bool { return len(r) == width && strings.TrimSpace(r[width-1]) != "" }):
		for i, r := range rows {
			if len(r) == width {
				rows[i] = r[:width-1]
			}
		}
		return width - 1, nil
	}
	hint := "give each column a name in line " + fmt.Sprint(lines[at]) + ", and no more names than columns"
	if len(names) < width {
		hint = fmt.Sprintf("give the column with no name one in line %d: R's write.table leaves out that of its row names, the first, and writes it with col.names=NA", lines[at])
	}
	return width, invalidCSV(fmt.Sprintf("%s, line %d names %d columns (%s), and the rows under it have %d cells",
		shown, lines[at], len(names), shortList(names), width), hint)
}

// namesOver is whether names is the header of rows, though a cell longer
// or shorter than they are: two names or more and no number or date, over
// a first row that holds one with others under it. A title over a header
// (Report, Q3 over month, sales, cost) has names under it.
func namesOver(names []string, rows [][]string) bool {
	if off := len(names) - len(rows[0]); off != 1 && off != -1 || filled(names) < 2 || slices.ContainsFunc(names, valued) {
		return false
	}
	under := rows[1:min(len(rows), 10)]
	for i, c := range rows[0] {
		if valued(c) && slices.ContainsFunc(under, func(r []string) bool { return i < len(r) && valued(r[i]) }) &&
			!slices.ContainsFunc(under, func(r []string) bool {
				return i < len(r) && !valued(r[i]) && !noValue(strings.TrimSpace(r[i]))
			}) {
			return true
		}
	}
	return false
}

// valued is whether s is a number or a date, and not a year alone,
// which names a column as often as it is in one.
func valued(s string) bool {
	s = strings.TrimSpace(s)
	if year.MatchString(s) {
		return false
	}
	if _, number := splitNumber(s); number {
		return true
	}
	_, date := whenIn(s, time.UTC)
	return date
}
