package cli

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"
)

// periods is what csv --every takes, shortest first.
var periods = []string{"hour", "day", "week", "month", "quarter", "year"}

// periodStart is the first instant of the period that holds t, on t's
// clock: UTC's, or --tz's, whose days the periods are (t323). A week
// starts on a Monday, as ISO 8601 has it.
func periodStart(period string, t time.Time) time.Time {
	y, m, d := t.Date()
	loc := t.Location()
	switch period {
	case "hour":
		// The hour of the clock t is in, by what it is past it: where a
		// clock is set back, the hour that comes twice is two (t504).
		return t.Add(-time.Duration(t.Minute())*time.Minute - time.Duration(t.Second())*time.Second - time.Duration(t.Nanosecond()))
	case "day":
		return dayStart(y, m, d, loc)
	case "week":
		return dayStart(y, m, d-(int(t.Weekday())+6)%7, loc)
	case "month":
		return dayStart(y, m, 1, loc)
	case "quarter":
		return dayStart(y, m-(m-1)%3, 1, loc)
	case "year":
		return dayStart(y, 1, 1, loc)
	}
	panic("csv: no period " + period)
}

// dayStart is the first instant of a day on loc's clock: its midnight, or
// where the clock is set forward over that, as Santiago's is on a Sunday
// in September, the time it is set to. time.Date gives 23:00 of the day
// before there, and that day was drawn twice (t543).
func dayStart(y int, m time.Month, d int, loc *time.Location) time.Time {
	return dayOf(time.Date(y, m, d, 0, 0, 0, 0, loc))
}

// dayOf is at, a day as time.Date or time.Parse gives it, at the first
// instant of that day (dayStart).
func dayOf(at time.Time) time.Time {
	if h, minutes, _ := at.Clock(); h >= 12 {
		at = at.Add(24*time.Hour - time.Duration(60*h+minutes)*time.Minute)
	}
	return at
}

// nextPeriod is the start of the period after the one that starts at start.
func nextPeriod(period string, start time.Time) time.Time {
	y, m, d := start.Date()
	loc := start.Location()
	switch period {
	case "hour":
		return start.Add(time.Hour)
	case "day":
		// Apia had no 30 December 2011, which time.Date gives as the
		// 29th: the day after the 29th is the next there is.
		next := dayStart(y, m, d+1, loc)
		for n := 2; !next.After(start); n++ {
			next = dayStart(y, m, d+n, loc)
		}
		return next
	case "week":
		return dayStart(y, m, d+7, loc)
	case "month":
		return dayStart(y, m+1, 1, loc)
	case "quarter":
		return dayStart(y, m+3, 1, loc)
	}
	return dayStart(y+1, 1, 1, loc)
}

// shortest is the least a period lasts: dates already this far apart
// have nothing to put together.
var shortest = map[string]time.Duration{
	"hour": time.Hour, "day": 24 * time.Hour, "week": 7 * 24 * time.Hour, "month": 28 * 24 * time.Hour,
	"quarter": 89 * 24 * time.Hour, "year": 365 * 24 * time.Hour,
}

// periodX is the x cell a period is written as in the table every makes.
// A day or a week is its first date, a month its year and month (2026-03)
// and a year its number (2026), each read as a date, which a line or bars
// put on a time axis: there a locale names the months, where as the
// labels Jan and Feb they were English in any (t140). A quarter is a
// label, as people write it, a date having no form for one; and so is a
// month where months says the chart draws its x as labels (namesMonths):
// its name in the locale's language, since no axis will name it there,
// with its year when years says the periods span two.
func periodX(period string, start time.Time, months monthsAs, years bool) string {
	switch period {
	case "month":
		if !months.named {
			return start.Format("2006-01")
		}
		return monthLabel(start, months.locale, years)
	case "quarter":
		return fmt.Sprintf("Q%d %d", (int(start.Month())-1)/3+1, start.Year())
	case "year":
		return start.Format("2006")
	case "hour":
		// With its zone off UTC, which tells an hour that comes twice
		// from its twin and is read back at its instant.
		if _, off := start.Zone(); off != 0 {
			return start.Format("2006-01-02T15:04:05Z07:00")
		}
		return start.Format("2006-01-02T15:04")
	}
	return start.Format("2006-01-02")
}

// bucket is one period's rows: each column's sum, how many of its cells
// were numbers rather than gaps, the lowest and highest of them, and the
// numbers themselves, for a median. A zero bucket is a period no row fell
// in, counted: 0 in every column (withZeros).
type bucket struct {
	start      time.Time
	line       int
	sums       []float64
	counts     []int
	lows, high []float64
	values     [][]float64
	zero       bool
	// last is each column's number of its newest row, at lastAt
	// (--every --last).
	last   []float64
	lastAt []time.Time
	// tallied is how many of its rows are of each of --count's --by's
	// names, in place of all of these (nameTally).
	tallied []int
}

// newBucket is a period, or a name's rows, from start, whose first row
// is on line, for the columns ys.
func (t *csvTable) newBucket(start time.Time, line int, ys []int) *bucket {
	if t.tallies != nil {
		return &bucket{start: start, line: line, tallied: make([]int, len(t.tallies.names))}
	}
	n := len(ys)
	return &bucket{start: start, line: line, sums: make([]float64, n), counts: make([]int, n), lows: make([]float64, n), high: make([]float64, n), values: make([][]float64, n),
		last: make([]float64, n), lastAt: make([]time.Time, n)}
}

// every sums each of the columns ys over each period of the dates in
// column xi, or averages them with mean, into a table of its own: the
// period first, then the columns, a row a period in time order; months
// says whether a month is written by its name (periodX). A sum leaves out
// a part period at either end, since part of a week summed reads as a
// dip, and notes say so.
// problem is set, and nothing else, when the dates are already a period
// or more apart and no period holds two rows. With counted, the columns
// are --count's ones, and a period no row fell in is 0 (withZeros), or
// problem says that there are too many of them (tooManyPeriods). With
// whole, each period is kept, part ones too: a calendar's days are each
// what fell in them, and its last left out was a day missing (t370).
func (t *csvTable) every(xi int, ys []int, period, how string, months monthsAs, counted, whole bool) (out *csvTable, notes []string, problem string) {
	stamps := t.stamps(xi)
	step := spacing(stamps)
	buckets := t.bucketize(stamps, ys, period)
	// A date on two rows is two to put into one, however far apart the
	// dates are: --every day sums a day's rows of daily dates (t53).
	if step >= shortest[period] && len(buckets) == len(t.rows) {
		return nil, nil, fmt.Sprintf("--every %s puts the dates into %ss, and they are %s apart already", period, period, howLong(step))
	}
	// A date written no finer than the period (2026-03 for a month) is a
	// whole one, never part of one.
	if !whole && step > 0 && t.dateStep(xi) < shortest[period] {
		switch how {
		case "":
			buckets, notes = partPeriods(buckets, stamps, step, period, counted)
		case "mean", "median":
			notes = partKept(buckets, stamps, step, period)
		}
	}
	if counted {
		if problem := t.tooManyPeriods(buckets, stamps, period); problem != "" {
			return nil, nil, problem
		}
		buckets = withZeros(buckets, period)
	}
	return t.periodTable(buckets, ys, period, how, months), notes, ""
}

// withZeros is buckets with each period between the first and the last
// that no row fell in put in as a zero bucket, in time order: a count of
// the rows in a period with none is 0, a fact and not a gap. Left out, a
// line along the periods ran straight from the one before to the one
// after, and --print's n, least and mean were of the periods that had
// rows (t342). A zero bucket takes the line of the row after it.
func withZeros(buckets []*bucket, period string) []*bucket {
	out := make([]*bucket, 0, len(buckets))
	for i, b := range buckets {
		if i > 0 {
			for at := nextPeriod(period, buckets[i-1].start); at.Before(b.start); at = nextPeriod(period, at) {
				out = append(out, &bucket{start: at, line: b.line, zero: true})
			}
		}
		out = append(out, b)
	}
	return out
}

// maxPeriods is the most periods --count draws, 22 years of hours or 547
// of days: several times the points of the longest chart the server takes.
const maxPeriods = 200_000

// tooManyPeriods is the refusal of a count over more periods than a chart
// holds, or by names whose counts would be more cells than csv makes
// (madeCells), and "" for one it draws. One null date, 0001-01-01, among
// a dozen of this year's was a row for each hour of 2,025 years, and
// gigabytes (t557): where the widest gap is most of the time there is,
// the dates on the side of it with fewer rows are named, and how they are
// left out.
func (t *csvTable) tooManyPeriods(buckets []*bucket, stamps []time.Time, period string) string {
	// In seconds: a time.Duration holds 292 years.
	apart := func(a, b *bucket) int64 { return b.start.Unix() - a.start.Unix() }
	first, last := buckets[0], buckets[len(buckets)-1]
	n := int(apart(first, last)/int64(shortest[period]/time.Second)) + 1
	names := 1
	if t.tallies != nil {
		names = len(t.tallies.names)
	}
	switch {
	case n > maxPeriods:
	case t.madeCells(n, names):
		return fmt.Sprintf("--count --every %s --by counts %s names in each of %s %ss, more than csv makes a table of: a longer period, or fewer names, is fewer counts",
			period, thousands(names), thousands(n), period)
	default:
		return ""
	}
	day := func(b *bucket) string { return b.start.Format("2006-01-02") }
	said := fmt.Sprintf("--count --every %s draws each %s from the first date to the last, 0 where it has no row, and from %s to %s is some %s of them, where a chart holds %s: ",
		period, period, day(first), day(last), thousands(n), thousands(maxPeriods))
	wide := 1
	for i := 2; i < len(buckets); i++ {
		if apart(buckets[i-1], buckets[i]) > apart(buckets[wide-1], buckets[wide]) {
			wide = i
		}
	}
	before, after := buckets[wide-1], buckets[wide]
	early := 0
	for _, s := range stamps {
		if s.Before(after.start) {
			early++
		}
	}
	switch {
	case 2*apart(before, after) < apart(first, last):
		return said + "a longer period is fewer"
	case 2*early <= len(stamps):
		return said + fmt.Sprintf("--since %s leaves out %s", day(after), t.oddDates(buckets[:wide], day))
	}
	return said + fmt.Sprintf("--until %s leaves out %s", day(before), t.oddDates(buckets[wide:], day))
}

// oddDates is the periods odd as a refusal names them: the one, with
// its first row's line, or how many and the first.
func (t *csvTable) oddDates(odd []*bucket, day func(*bucket) string) string {
	said := day(odd[0]) + t.lineSaid(" (line %d)", odd[0].line)
	if len(odd) > 1 {
		said += fmt.Sprintf(" and %s more", thousands(len(odd)-1))
	}
	return said
}

// stamps is the date of each row, from column xi, on t's clock: UTC's,
// or --tz's.
func (t *csvTable) stamps(xi int) []time.Time {
	stamps := make([]time.Time, len(t.rows))
	for r, row := range t.rows {
		ms, _ := t.when(row[xi])
		stamps[r] = time.UnixMilli(ms).In(t.zone())
	}
	return stamps
}

// span is the earliest of stamps and the latest, in whatever order they
// come: the first and the last date.
func span(stamps []time.Time) (first, last time.Time) {
	return slices.MinFunc(stamps, time.Time.Compare), slices.MaxFunc(stamps, time.Time.Compare)
}

// bucketize puts each row into the period that holds its date, with the
// sums and counts of its columns ys; the periods in time order.
func (t *csvTable) bucketize(stamps []time.Time, ys []int, period string) []*bucket {
	byStart := map[time.Time]*bucket{}
	for r := range t.rows {
		start := periodStart(period, stamps[r])
		b := byStart[start]
		if b == nil {
			b = t.newBucket(start, t.lines[r], ys)
			byStart[start] = b
		}
		b.add(t, r, ys, stamps[r])
	}
	buckets := slices.Collect(maps.Values(byStart))
	slices.SortFunc(buckets, func(a, b *bucket) int { return a.start.Compare(b.start) })
	return buckets
}

// add counts row r's cells in columns ys of t into the period: a number
// to its column's sum, and a gap not at all; and keeps each column's
// newest, the row's at at or after the one kept, the last of a period
// (--last). A row tallied is one more of its name.
func (b *bucket) add(t *csvTable, r int, ys []int, at time.Time) {
	if t.tallies != nil {
		b.tallied[t.tallies.of[r]]++
		return
	}
	row := t.rows[r]
	for c, i := range ys {
		if v, gap, _ := t.cell(i, row[i]); !gap {
			if b.counts[c] == 0 || v < b.lows[c] {
				b.lows[c] = v
			}
			if b.counts[c] == 0 || v > b.high[c] {
				b.high[c] = v
			}
			if b.counts[c] == 0 || !at.Before(b.lastAt[c]) {
				b.last[c], b.lastAt[c] = v, at
			}
			b.sums[c] += v
			b.counts[c]++
			b.values[c] = append(b.values[c], v)
		}
	}
}

// partEnds is whether the dates begin inside the first of buckets and end
// inside the last: whether the row before the first date, or the one
// after the last, would be in it too. A step of days is of the calendar's
// days, 23 to 25 hours long, and passes over the weekend where every row
// is on a weekday: a May of weekdays to Friday the 29th is a whole one,
// and was left out as a part (t543).
func partEnds(buckets []*bucket, stamps []time.Time, step time.Duration, period string) (atStart, atEnd bool) {
	const day = 24 * time.Hour
	first, last := span(stamps)
	days := int(step.Round(day) / day)
	if days == 0 || (step-time.Duration(days)*day).Abs() > time.Hour {
		days = 0
	}
	ms := make([]int64, len(stamps))
	for r, s := range stamps {
		ms[r] = s.UnixMilli()
	}
	weekdays := weekdaysOnly(ms, step.Milliseconds(), first.Location())
	beside := func(at time.Time, way int) time.Time {
		if days == 0 {
			return at.Add(time.Duration(way) * step)
		}
		at = at.AddDate(0, 0, way*days)
		for weekdays && (at.Weekday() == time.Saturday || at.Weekday() == time.Sunday) {
			at = at.AddDate(0, 0, way)
		}
		return at
	}
	return !beside(first, -1).Before(buckets[0].start),
		beside(last, 1).Before(nextPeriod(period, buckets[len(buckets)-1].start))
}

// partPeriods leaves out a part period at either end of a sum, since part
// of a week summed reads as a dip, with a note that says so; when fewer
// than two whole periods would be left, it keeps them all, and the note
// says the sum reads low. A count of rows (counted) has no mean to give
// in its place, and none is named.
func partPeriods(buckets []*bucket, stamps []time.Time, step time.Duration, period string, counted bool) ([]*bucket, []string) {
	first, last := span(stamps)
	partFirst, partLast := partEnds(buckets, stamps, step, period)
	what, low, left := "sum", fmt.Sprintf(": --mean averages each %s instead", period), fmt.Sprintf(": --mean averages each %s instead, and keeps them", period)
	if counted {
		what, low, left = "count", "", ""
	}
	var parts []string
	if partFirst {
		parts = append(parts, fmt.Sprintf("at the start (from %s)", first.Format("2006-01-02")))
	}
	if partLast {
		parts = append(parts, fmt.Sprintf("at the end (to %s)", last.Format("2006-01-02")))
	}
	switch {
	case len(parts) == 0:
		return buckets, nil
	case len(buckets)-len(parts) < 2:
		return buckets, []string{doubt(fmt.Sprintf("the %s %s holds only part of one, and its %s reads low%s",
			period, strings.Join(parts, " and "), what, low))}
	}
	if partLast {
		buckets = buckets[:len(buckets)-1]
	}
	if partFirst {
		buckets = buckets[1:]
	}
	return buckets, []string{doubt(fmt.Sprintf("left out the part %s %s, as a %s of part of one reads as a dip%s",
		plural(len(parts), period, period+"s"), strings.Join(parts, " and "), what, left))}
}

// partKept says which period at either end a mean, a median or --low-high
// draws of far fewer rows than the others, the dates beginning or ending
// inside it, and the --since and --until that leave it out (t474): an
// hour after midnight was drawn as a file's last day, its coldest and
// warmest beside those of whole days, and nothing said so. Far fewer is
// under four fifths of what the others mostly have, so that a February,
// or a day of office hours, is not one.
func partKept(buckets []*bucket, stamps []time.Time, step time.Duration, period string) []string {
	if len(buckets) < 3 {
		return nil
	}
	rows := make([]int, len(buckets))
	for i, b := range buckets {
		rows[i] = slices.Max(b.counts)
	}
	sorted := slices.Sorted(slices.Values(rows))
	usual := sorted[len(sorted)/2]
	first, last := span(stamps)
	layout := map[bool]string{true: "2006-01-02 15:04", false: "2006-01-02"}[period == "day"]
	end := len(buckets) - 1
	few := func(i int) bool { return rows[i]*5 < usual*4 }
	partFirst, partLast := partEnds(buckets, stamps, step, period)
	var parts, flags []string
	if few(0) && partFirst {
		parts = append(parts, fmt.Sprintf("the first %s, from %s, is of %s", period, first.Format(layout), count(rows[0], "row")))
		flags = append(flags, "--since "+buckets[1].start.Format(time.DateOnly))
	}
	if few(end) && partLast {
		parts = append(parts, fmt.Sprintf("the last %s, to %s, is of %s", period, last.Format(layout), count(rows[end], "row")))
		flags = append(flags, "--until "+buckets[end].start.AddDate(0, 0, -1).Format(time.DateOnly))
	}
	if len(parts) == 0 {
		return nil
	}
	return []string{doubt(fmt.Sprintf("%s, where most have %d: %s %s", strings.Join(parts, ", and "), usual, strings.Join(flags, " "), plural(len(parts), "leaves it out", "leave them out")))}
}

// periodTable is the table every makes of its periods: each period as
// periodX writes it, then each column's sum or mean, in its unit.
func (t *csvTable) periodTable(buckets []*bucket, ys []int, period, how string, months monthsAs) *csvTable {
	years := buckets[0].start.Year() != buckets[len(buckets)-1].start.Year()
	out := t.putInto(period, ys, how)
	places := t.places(ys)
	for _, b := range buckets {
		out.rows = append(out.rows, b.cells(t, out, periodX(period, b.start, months, years), ys, places, how))
		out.lines = append(out.lines, b.line)
		out.starts = append(out.starts, b.start)
	}
	out.until = nextPeriod(period, buckets[len(buckets)-1].start)
	return out
}

// putInto is the table the rows of t are put into, with none in it yet:
// a column of the periods or names, headed so, and the columns ys, each
// in its unit, or one for each name tallied; and with how, the lowest and
// the highest of each to keep.
func (t *csvTable) putInto(headed string, ys []int, how string) *csvTable {
	out := &csvTable{shown: t.shown, header: []string{headed}, numbers: t.unitsOf(ys), clock: t.clock, slashOrder: t.slashOrder, aims: t.aims}
	if how != "" {
		out.lowHigh, out.each = lowHighs{}, rowsOf{}
	}
	if t.tallies != nil {
		out.header = append(out.header, t.tallies.names...)
		out.numbers = make([]columnNumbers, len(out.header))
		return out
	}
	for _, i := range ys {
		out.header = append(out.header, t.header[i])
	}
	return out
}

// cells is the period's or the name's row of out, which putInto made of
// t: x, then each of the columns ys put into one as how says (text), the
// rows each is of kept in out; or how many rows there are of each name
// tallied.
func (b *bucket) cells(t, out *csvTable, x string, ys, places []int, how string) []string {
	row := make([]string, 1, len(out.header))
	row[0] = x
	if t.tallies != nil {
		for c := range t.tallies.names {
			n := 0
			if !b.zero {
				n = b.tallied[c]
			}
			row = append(row, strconv.Itoa(n))
		}
		return row
	}
	for c := range ys {
		row = append(row, b.text(t, c, places[c], how))
		if how != "" && b.counts[c] > 0 {
			out.lowHigh.put(t.header[ys[c]], x, b.values[c], how)
			out.each.put(t.header[ys[c]], x, b.values[c])
		}
	}
	return row
}

// places is how many decimal places each of the columns ys is written
// with: the most of any of its numbers.
func (t *csvTable) places(ys []int) []int {
	places := make([]int, len(ys))
	for c, i := range ys {
		for _, row := range t.rows {
			if v, gap, _ := t.cell(i, row[i]); !gap {
				places[c] = max(places[c], placesOf(v))
			}
		}
	}
	return places
}

// text is the period's cell of column c: 0 in a zero bucket, empty when
// the column had no number in it, else its sum rounded to places, or with
// how its mean or median (averaged).
func (b *bucket) text(t *csvTable, c, places int, how string) string {
	switch {
	case b.zero:
		return "0"
	case b.counts[c] == 0:
		return ""
	case how == "last":
		return strconv.FormatFloat(roundTo(b.last[c], places), 'f', -1, 64)
	case how != "":
		return t.averaged(b.values[c], places, how)
	}
	return strconv.FormatFloat(roundTo(b.sums[c], places), 'f', -1, 64)
}

// averaged is the mean of values, or with how "median" their median,
// rounded to four figures or to places, whichever keeps more, and apart
// from t's aims.
func (t *csvTable) averaged(values []float64, places int, how string) string {
	v := 0.0
	if how == "median" {
		sorted := slices.Sorted(slices.Values(values))
		n := len(sorted)
		v = sorted[n/2]
		if n%2 == 0 {
			v = (sorted[n/2-1] + sorted[n/2]) / 2
		}
	} else {
		for _, x := range values {
			v += x
		}
		v /= float64(len(values))
	}
	return strconv.FormatFloat(t.rounded(v, max(places, 3-magnitude(v))), 'f', -1, 64)
}

// lowHighs is the lowest and the highest of the rows put into one, by
// the column's name and the place along x as x writes it (--low-high);
// or with --spread, the ends of their mean's spread.
type lowHighs map[string]map[string][2]float64

// put keeps the lowest and highest of values, the rows put into one, of
// the column named at x; with how's spread after its mean ("mean sd",
// averaging), the ends of the mean's spread, and none for one row,
// which has no spread (spreadAbout).
func (lh lowHighs) put(column, x string, values []float64, how string) {
	low, high := slices.Min(values), slices.Max(values)
	if _, spread, ok := strings.Cut(how, " "); ok {
		var has bool
		if low, high, has = spreadAbout(values, spread); !has {
			return
		}
	}
	if lh[column] == nil {
		lh[column] = map[string][2]float64{}
	}
	lh[column][x] = [2]float64{low, high}
}

// rowsOf is the numbers of the rows put into one, by the column's name
// and the place along x as x writes it: --points' dots, and how many a
// spread is of.
type rowsOf map[string]map[string][]float64

// put keeps values of the column named at x.
func (r rowsOf) put(column, x string, values []float64) {
	if r[column] == nil {
		r[column] = map[string][]float64{}
	}
	r[column][x] = values
}

// spacing is how far apart the dates usually are: the median of the steps
// between them, once sorted and each counted once. Zero for one date.
func spacing(stamps []time.Time) time.Duration {
	sorted := slices.SortedFunc(slices.Values(stamps), time.Time.Compare)
	sorted = slices.CompactFunc(sorted, time.Time.Equal)
	var steps []time.Duration
	for i := 1; i < len(sorted); i++ {
		steps = append(steps, sorted[i].Sub(sorted[i-1]))
	}
	if len(steps) == 0 {
		return 0
	}
	slices.Sort(steps)
	return steps[len(steps)/2]
}

// howLong is a step as a person says it: "31 days", "6 hours".
func howLong(d time.Duration) string {
	switch {
	case d >= 24*time.Hour:
		n := int(d.Round(24*time.Hour) / (24 * time.Hour))
		return fmt.Sprintf("%d %s", n, plural(n, "day", "days"))
	case d >= time.Hour:
		n := int(d.Round(time.Hour) / time.Hour)
		return fmt.Sprintf("%d %s", n, plural(n, "hour", "hours"))
	}
	n := max(1, int(d.Round(time.Minute)/time.Minute))
	return fmt.Sprintf("%d %s", n, plural(n, "minute", "minutes"))
}

// placesOf is how many decimal places v is written with.
func placesOf(v float64) int {
	_, frac, ok := strings.Cut(strconv.FormatFloat(v, 'f', -1, 64), ".")
	if !ok {
		return 0
	}
	return len(frac)
}

// magnitude is the power of ten of v's first digit: 3 for 2,734.
func magnitude(v float64) int {
	if v == 0 {
		return 0
	}
	return int(math.Floor(math.Log10(math.Abs(v))))
}

// roundTo rounds v to places decimal places: an average keeps four
// figures, or as many places as its cells had, and a sum its cells'
// places, which takes off what adding floats leaves past them. There is
// no cap on the places: one of six made a week of 1e-7 a 0 (t38). Where
// rounding would overflow (a v near the largest float, or places past
// 308), v is as close as it comes, and is left as it is.
func roundTo(v float64, places int) float64 {
	p := math.Pow10(max(places, 0))
	if r := math.Round(v*p) / p; !math.IsInf(r, 0) && !math.IsNaN(r) {
		return r
	}
	return v
}
