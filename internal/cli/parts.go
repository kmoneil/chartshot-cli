package cli

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/kmoneil/chartshot-cli/internal/report"
)

// A part of a column of times as a column of its own (t445): -x
// when:hour --by when:weekday --count draws when people work, where the
// hour and the weekday of each commit were columns a script made first.
// A part is written as such a script writes it (9, Mon, Jan, 2026), on
// the clock the times are read on: UTC's, --tz's, or with --tz own each
// row's own, as written.

// timeParts are the parts of a time a column can be made of, each with
// how a time writes it and the order its values come in.
var timeParts = map[string]struct {
	of    func(time.Time) string
	order []string
}{
	"hour":    {func(t time.Time) string { return strconv.Itoa(t.Hour()) }, nil},
	"weekday": {func(t time.Time) string { return t.Weekday().String()[:3] }, []string{"Mon", "Tue", "Wed", "Thu", "Fri", "Sat", "Sun"}},
	"month":   {func(t time.Time) string { return t.Month().String()[:3] }, []string{"Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"}},
	// A year is a date, which csv draws in date order and --order may not
	// name: no order of its own.
	"year": {func(t time.Time) string { return strconv.Itoa(t.Year()) }, nil},
}

// partNames is the parts as a refusal lists them.
const partNames = "hour, weekday, month or year"

// withParts is t with a column for each COLUMN:PART that -x or --by
// names, and ask naming it in its place; and where neither --order nor
// --sort was given, its values present in their own order, as --order
// (the hours and years by number, the weekdays from Monday), which
// byOrdered gives --by's: weekdays came in the order first met. A column
// whose name has a colon in it is that column. ask and t as they are
// where neither names a part.
func (t *csvTable) withParts(ask csvAsk) (*csvTable, csvAsk, *report.Report) {
	var order []string
	for _, named := range []struct {
		flag string
		name *string
	}{{"-x", &ask.x}, {"--by", &ask.by}} {
		column, part, ok := strings.Cut(*named.name, ":")
		if !ok || slices.Contains(t.header, *named.name) {
			continue
		}
		part = strings.ToLower(strings.TrimSpace(part))
		made, values, bad := t.partColumn(named.flag, strings.TrimSpace(column), part)
		if bad != nil {
			return nil, ask, bad
		}
		t, *named.name = made, made.header[len(made.header)-1]
		if part != "year" {
			order = append(order, values...)
		}
	}
	if len(order) > 0 && len(ask.order) == 0 && ask.sort == "" {
		ask.order = order
	}
	return t, ask, nil
}

// partColumn is t with column's part as a column of its own, its last,
// named for the part (hour), or column and part where t has one of that
// name already; and the part's values present, in their own order. A
// refusal where column is none of t's, part none of timeParts, or the
// column holds no time to take it from.
func (t *csvTable) partColumn(flag, column, part string) (*csvTable, []string, *report.Report) {
	ci, bad := t.column(flag, column)
	if bad != nil {
		return nil, nil, bad
	}
	how, known := timeParts[part]
	if !known {
		return nil, nil, csvUsage("%s names %s:%s, and a part of a time is %s%s", flag, column, part, partNames, didYouMean(nearest(part, slices.Sorted(maps.Keys(timeParts)))))
	}
	name := part
	if slices.Contains(t.header, part) {
		name = t.header[ci] + " " + part
	}
	out := *t
	out.header = append(slices.Clone(t.header), name)
	clock := "the clock of " + t.zone().String()
	if ownClock(t.reading.tz) {
		clock = "its own clock, as written"
	}
	out.readDates = append(slices.Clone(t.readDates), fmt.Sprintf("%s is the %s of each row's %s, on %s", name, part, t.header[ci], clock))
	out.numbers = append(slices.Clone(t.numbers), columnNumbers{})
	out.rows = make([][]string, len(t.rows))
	seen := map[string]bool{}
	for r, row := range t.rows {
		value := ""
		if ms, ok := t.when(row[ci]); ok {
			value = how.of(time.UnixMilli(ms).In(t.zone()))
			seen[value] = true
		}
		out.rows[r] = append(slices.Clone(row), value)
	}
	if len(seen) == 0 {
		return nil, nil, csvUsage("%s names %s:%s, and %s holds no dates or times to take the %s of", flag, column, part, t.header[ci], part)
	}
	values := slices.Collect(maps.Keys(seen))
	if how.order != nil {
		values = slices.DeleteFunc(slices.Clone(how.order), func(v string) bool { return !seen[v] })
	} else {
		slices.SortFunc(values, func(a, b string) int {
			x, _ := strconv.Atoi(a)
			y, _ := strconv.Atoi(b)
			return cmp.Compare(x, y)
		})
	}
	return &out, values, nil
}
