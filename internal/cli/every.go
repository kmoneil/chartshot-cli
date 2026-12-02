package cli

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"
)

// periods is what csv --every takes, shortest first.
var periods = []string{"day", "week", "month", "quarter", "year"}

// periodStart is the first instant of the period that holds t, in UTC. A
// week starts on a Monday, as ISO 8601 has it.
func periodStart(period string, t time.Time) time.Time {
	y, m, d := t.UTC().Date()
	switch period {
	case "day":
		return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
	case "week":
		return time.Date(y, m, d-(int(t.UTC().Weekday())+6)%7, 0, 0, 0, 0, time.UTC)
	case "month":
		return time.Date(y, m, 1, 0, 0, 0, 0, time.UTC)
	case "quarter":
		return time.Date(y, m-(m-1)%3, 1, 0, 0, 0, 0, time.UTC)
	case "year":
		return time.Date(y, 1, 1, 0, 0, 0, 0, time.UTC)
	}
	panic("csv: no period " + period)
}

// nextPeriod is the start of the period after the one that starts at start.
func nextPeriod(period string, start time.Time) time.Time {
	switch period {
	case "day":
		return start.AddDate(0, 0, 1)
	case "week":
		return start.AddDate(0, 0, 7)
	case "month":
		return start.AddDate(0, 1, 0)
	case "quarter":
		return start.AddDate(0, 3, 0)
	}
	return start.AddDate(1, 0, 0)
}

// shortest is the least a period lasts: dates already this far apart
// have nothing to put together.
var shortest = map[string]time.Duration{
	"day": 24 * time.Hour, "week": 7 * 24 * time.Hour, "month": 28 * 24 * time.Hour,
	"quarter": 89 * 24 * time.Hour, "year": 365 * 24 * time.Hour,
}

// periodX is the x cell a period is written as in the table every makes.
// A day or a week is its first date, which a line puts on a time axis; a
// month, a quarter or a year is a label, as people write them.
func periodX(period string, start time.Time, years bool) string {
	switch period {
	case "month":
		if years {
			return start.Format("Jan 2006")
		}
		return start.Format("Jan")
	case "quarter":
		return fmt.Sprintf("Q%d %d", (int(start.Month())-1)/3+1, start.Year())
	case "year":
		return start.Format("2006")
	}
	return start.Format("2006-01-02")
}

// bucket is one period's rows: each column's sum, and how many of its
// cells were numbers rather than gaps.
type bucket struct {
	start  time.Time
	line   int
	sums   []float64
	counts []int
}

// every sums each of the columns ys over each period of the dates in
// column xi, or averages them with mean, into a table of its own: the
// period first, then the columns, a row a period in time order. A sum
// leaves out a part period at either end, since part of a week summed
// reads as a dip, and notes say so.
// problem is set, and nothing else, when the dates are already a period
// or more apart.
func (t *csvTable) every(xi int, ys []int, period string, mean bool) (out *csvTable, notes []string, problem string) {
	stamps := make([]time.Time, len(t.rows))
	for r, row := range t.rows {
		ms, _ := when(row[xi])
		stamps[r] = time.UnixMilli(ms).UTC()
	}
	step := spacing(stamps)
	if step >= shortest[period] {
		return nil, nil, fmt.Sprintf("--every %s puts the dates into %ss, and they are %s apart already", period, period, howLong(step))
	}

	byStart := map[time.Time]*bucket{}
	for r, row := range t.rows {
		start := periodStart(period, stamps[r])
		b := byStart[start]
		if b == nil {
			b = &bucket{start: start, line: t.lines[r], sums: make([]float64, len(ys)), counts: make([]int, len(ys))}
			byStart[start] = b
		}
		for c, i := range ys {
			if v, gap, _ := cell(row[i]); !gap {
				b.sums[c] += v
				b.counts[c]++
			}
		}
	}
	var buckets []*bucket
	for _, b := range byStart {
		buckets = append(buckets, b)
	}
	slices.SortFunc(buckets, func(a, b *bucket) int { return a.start.Compare(b.start) })

	first, last := slices.MinFunc(stamps, time.Time.Compare), slices.MaxFunc(stamps, time.Time.Compare)
	if !mean && step > 0 {
		// A period is whole when the dates reach from its start to within a
		// step of the next one's.
		partFirst := first.Sub(buckets[0].start) >= step
		partLast := nextPeriod(period, buckets[len(buckets)-1].start).Sub(last) > step
		var parts []string
		if partFirst {
			parts = append(parts, fmt.Sprintf("at the start (from %s)", first.Format("2006-01-02")))
		}
		if partLast {
			parts = append(parts, fmt.Sprintf("at the end (to %s)", last.Format("2006-01-02")))
		}
		kept := len(buckets)
		if partFirst {
			kept--
		}
		if partLast {
			kept--
		}
		switch {
		case len(parts) == 0:
		case kept < 2:
			notes = append(notes, fmt.Sprintf("the %s %s holds only part of one, and its sum reads low: --mean averages each %s instead",
				period, strings.Join(parts, " and "), period))
		default:
			if partLast {
				buckets = buckets[:len(buckets)-1]
			}
			if partFirst {
				buckets = buckets[1:]
			}
			notes = append(notes, fmt.Sprintf("left out the part %s %s, as a sum of part of one reads as a dip: --mean averages each %s instead, and keeps them",
				plural(len(parts), period, period+"s"), strings.Join(parts, " and "), period))
		}
	}

	years := buckets[0].start.Year() != buckets[len(buckets)-1].start.Year()
	out = &csvTable{shown: t.shown, header: []string{period}}
	decimals := make([]int, len(ys))
	for c, i := range ys {
		out.header = append(out.header, t.header[i])
		for _, row := range t.rows {
			if v, gap, _ := cell(row[i]); !gap {
				decimals[c] = max(decimals[c], placesOf(v))
			}
		}
	}
	for _, b := range buckets {
		row := []string{periodX(period, b.start, years)}
		for c := range ys {
			switch {
			case b.counts[c] == 0:
				row = append(row, "")
			case mean:
				v := b.sums[c] / float64(b.counts[c])
				row = append(row, strconv.FormatFloat(roundTo(v, max(decimals[c], 3-magnitude(v))), 'f', -1, 64))
			default:
				row = append(row, strconv.FormatFloat(roundTo(b.sums[c], decimals[c]), 'f', -1, 64))
			}
		}
		out.rows = append(out.rows, row)
		out.lines = append(out.lines, b.line)
	}
	return out, notes, ""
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
