package cli

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/kmoneil/chartshot-cli/internal/report"
)

// Dates written with slashes (t219). A broker's export writes 11/30/2026,
// newest row first; csv read it as labels, kept the file's order, and a
// stock that rose from $48 to $87 was drawn falling. 01/02/2026 is
// January or February by country, so a column of them is read by what
// its own cells settle: a first number past 12 is a day (30/11/2026), a
// second past 12 is one (11/30/2026). Where none is, --dates says, and
// until it does the column stays labels and stderr says how to read it.
// A column read so is rewritten as ISO 8601 as it is read, and is from
// then on a column of dates as any other: put in date order on a time
// axis, summed by --every, marked by --mark.

// The orders --dates takes, and their short names; and yearFirst, which
// has one reading (2026/11/30) and needs none.
const (
	monthFirst = "month-first"
	dayFirst   = "day-first"
	yearFirst  = "year-first"
)

// slashed is a date written with slashes, its year in four digits, and
// a time of day after it, 4:00 PM or 16:00:00, as an export writes one;
// and yearSlashed one with its year first. Not a year and a month alone,
// 2025/26, which is a season or a fiscal year as often.
var (
	slashed     = regexp.MustCompile(`^(\d{1,2})/(\d{1,2})/([12]\d{3})` + slashedTime)
	yearSlashed = regexp.MustCompile(`^([12]\d{3})/(\d{1,2})/(\d{1,2})` + slashedTime)
)

const slashedTime = `(?:[ T](\d{1,2}):([0-5]\d)(?::([0-5]\d))?(?:\s*([AaPp][Mm]))?)?$`

// slashedAs is how a date with slashes in order is matched.
func slashedAs(order string) *regexp.Regexp {
	if order == yearFirst {
		return yearSlashed
	}
	return slashed
}

// datesOrder is --dates's value as one of the orders, or a usage report.
func datesOrder(given string) (string, *report.Report) {
	switch strings.ToLower(strings.TrimSpace(given)) {
	case "":
		return "", nil
	case monthFirst, "mdy", "us":
		return monthFirst, nil
	case dayFirst, "dmy":
		return dayFirst, nil
	}
	return "", csvUsage("--dates takes month-first (11/30/2026) or day-first (30/11/2026), and was given `%s`", given)
}

// readSlashedDates rewrites each column of t whose cells are all dates
// with slashes (or blank) as ISO 8601, in the order its cells settle or
// order gives, and is a note of each column read so or left as labels.
// t.slashOrder is the order a column was read in, for --mark's dates.
func (t *csvTable) readSlashedDates(order string) ([]string, *report.Report) {
	var notes []string
	for i, name := range t.header {
		cells, ok := t.slashedCells(i, slashed)
		if !ok {
			if cells, ok = t.slashedCells(i, yearSlashed); ok {
				notes = append(notes, nonEmpty([]string{t.asISO(i, cells, yearFirst)})...)
			}
			continue
		}
		day, month := firstPast12(cells, 1), firstPast12(cells, 2)
		switch {
		case day >= 0 && month >= 0:
			notes = append(notes, doubt(fmt.Sprintf("%s holds dates with slashes both ways round, line %d's %s and line %d's %s: csv reads it as labels",
				name, t.lines[day], t.rows[day][i], t.lines[month], t.rows[month][i])))
			continue
		case day >= 0 && order == monthFirst:
			return nil, csvUsage("--dates month-first, and %s's line %d holds %s, which has no month %s: its dates are day first", name, t.lines[day], t.rows[day][i], cells[day][1])
		case month >= 0 && order == dayFirst:
			return nil, csvUsage("--dates day-first, and %s's line %d holds %s, which has no month %s: its dates are month first", name, t.lines[month], t.rows[month][i], cells[month][2])
		case day < 0 && month < 0 && order == "":
			notes = append(notes, doubt(fmt.Sprintf("%s holds dates with slashes, as line %d's %s, and no cell says whether the month or the day comes first: "+
				"csv reads them as labels; --dates month-first reads them as the US writes them, --dates day-first as most of Europe does",
				name, t.lines[first(cells)], t.rows[first(cells)][i])))
			continue
		}
		read := order
		why := " (--dates)"
		if day >= 0 {
			read, why = dayFirst, fmt.Sprintf(", as line %d's %s has no month %s", t.lines[day], t.rows[day][i], cells[day][1])
		} else if month >= 0 {
			read, why = monthFirst, fmt.Sprintf(", as line %d's %s has no month %s", t.lines[month], t.rows[month][i], cells[month][2])
		}
		if bad := t.asISO(i, cells, read); bad != "" {
			notes = append(notes, bad)
			continue
		}
		notes = append(notes, fmt.Sprintf("%s is read %s%s", name, strings.ReplaceAll(read, "-", " "), why))
	}
	return notes, nil
}

// asISO writes column i's dates, cells, again as ISO 8601, read in order;
// or leaves them and says which is no date read so.
func (t *csvTable) asISO(i int, cells [][]string, order string) string {
	iso, bad := isoDates(cells, order)
	if bad >= 0 {
		return doubt(fmt.Sprintf("%s holds dates with slashes, and line %d's %s is no date read %s: csv reads them as labels",
			t.header[i], t.lines[bad], t.rows[bad][i], strings.ReplaceAll(order, "-", " ")))
	}
	for r, s := range iso {
		if s != "" {
			t.rows[r][i] = s
		}
	}
	t.slashOrder = order
	return ""
}

// slashedCells is each cell of column i as form matches it, nil for a
// blank one, and whether every other cell is a date with slashes, but for
// those of the rows that footer may leave out (tail): a Total or a source
// under the dates left them labels, newest first (t530).
func (t *csvTable) slashedCells(i int, form *regexp.Regexp) ([][]string, bool) {
	cells := make([][]string, len(t.rows))
	some, tail := false, t.tail()
	for r, row := range t.rows {
		s := strings.TrimSpace(row[i])
		if s == "" {
			continue
		}
		m := form.FindStringSubmatch(s)
		if m == nil && r < tail {
			return nil, false
		}
		cells[r], some = m, some || m != nil
	}
	return cells, some
}

// firstPast12 is the first row whose number at part (1 or 2) is past 12,
// so no month, or -1.
func firstPast12(cells [][]string, part int) int {
	for r, m := range cells {
		if m != nil {
			if n, _ := strconv.Atoi(m[part]); n > 12 {
				return r
			}
		}
	}
	return -1
}

// first is the first row that is not blank.
func first(cells [][]string) int {
	for r, m := range cells {
		if m != nil {
			return r
		}
	}
	return 0
}

// isoDates is cells written as ISO 8601, read in order, "" for a blank;
// and the first row that is no date so read, or -1.
func isoDates(cells [][]string, order string) ([]string, int) {
	out := make([]string, len(cells))
	for r, m := range cells {
		if m == nil {
			continue
		}
		s, ok := isoDate(m, order)
		if !ok {
			return nil, r
		}
		out[r] = s
	}
	return out, -1
}

// isoDate is one of slashed's matches written as ISO 8601: 2026-11-30, or
// 2026-11-30 16:00 with its time.
func isoDate(m []string, order string) (string, bool) {
	a, _ := strconv.Atoi(m[1])
	b, _ := strconv.Atoi(m[2])
	y, _ := strconv.Atoi(m[3])
	month, day := a, b
	switch order {
	case dayFirst:
		month, day = b, a
	case yearFirst:
		y, month, day = a, b, y
	}
	d := time.Date(y, time.Month(month), day, 0, 0, 0, 0, time.UTC)
	if month < 1 || month > 12 || d.Day() != day {
		return "", false
	}
	if m[4] == "" {
		return d.Format("2006-01-02"), true
	}
	hour, _ := strconv.Atoi(m[4])
	switch strings.ToLower(m[7]) {
	case "am", "pm":
		if hour < 1 || hour > 12 {
			return "", false
		}
		hour %= 12
		if strings.EqualFold(m[7], "pm") {
			hour += 12
		}
	default:
		if hour > 23 {
			return "", false
		}
	}
	s := fmt.Sprintf("%s %02d:%s", d.Format("2006-01-02"), hour, m[5])
	if m[6] != "" {
		s += ":" + m[6]
	}
	return s, true
}

// isoMark is a --mark's place written with slashes as a column of them
// was read, in order: a date, or a band of two (11/30/2026/12/02/2026);
// at as it was otherwise.
func isoMark(at, order string) string {
	if order == "" {
		return at
	}
	one := func(s string) (string, bool) {
		m := slashedAs(order).FindStringSubmatch(strings.TrimSpace(s))
		if m == nil {
			return "", false
		}
		return isoDate(m, order)
	}
	if s, ok := one(at); ok {
		return s
	}
	// A band of two such dates has five slashes, the third between them.
	if strings.Count(at, "/") == 5 {
		cut := 0
		for n := 0; n < 3; n++ {
			cut += strings.Index(at[cut:], "/") + 1
		}
		from, fromOK := one(at[:cut-1])
		to, toOK := one(at[cut:])
		if fromOK && toOK {
			return from + "/" + to
		}
	}
	return at
}
