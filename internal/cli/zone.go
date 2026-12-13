package cli

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	// The zones' rules, in the binary: a Windows machine or a bare
	// container has none of its own for --tz Europe/Berlin to read.
	_ "time/tzdata"

	"github.com/kmoneil/chartshot-cli/internal/report"
)

// A time written with a zone, 2026-10-25T00:00:00Z or +02:00, is read as
// its instant, and the server writes a time axis in UTC: a logger's file
// for a room in Berlin, across the night its clocks went back, drew
// midnight at 22:00, and nothing said the axis was UTC (t232). --tz puts
// the times on a clock of their own: each zoned cell is written again as
// the time that clock showed, and the rest of csv (the axis, --every's
// days, --mark) reads it as it reads a time with no zone, as written.

// offsetZone is --tz given as an offset from UTC: +02:00, -0530, +2.
var offsetZone = regexp.MustCompile(`^([+-])(\d{1,2})(?::?(\d{2}))?$`)

// zoneNamed is the clock --tz names: a zone's name as the IANA database
// has it (Europe/Berlin, America/New_York), UTC, or an offset; nil for
// none given.
func zoneNamed(given string) (*time.Location, *report.Report) {
	given = strings.TrimSpace(given)
	switch {
	case given == "":
		return nil, nil
	case strings.EqualFold(given, "UTC") || given == "Z":
		return time.UTC, nil
	}
	if m := offsetZone.FindStringSubmatch(given); m != nil {
		hours, _ := strconv.Atoi(m[2])
		minutes, _ := strconv.Atoi(m[3])
		if hours <= 14 && minutes < 60 {
			seconds := hours*3600 + minutes*60
			if m[1] == "-" {
				seconds = -seconds
			}
			return time.FixedZone(given, seconds), nil
		}
	}
	// Local is the machine's clock, which differs from one to the next:
	// a chart drawn on a laptop and in CI would differ.
	if loc, err := time.LoadLocation(given); err == nil && given != "Local" {
		return loc, nil
	}
	return nil, csvUsage("--tz takes a zone's name, as Europe/Berlin or America/New_York, or an offset from UTC, as +02:00, and was given `%s`", given)
}

// zonedTime is a cell written with its zone, Z or an offset, as its
// instant; false for any other.
func zonedTime(s string) (time.Time, bool) {
	t, err := time.Parse(time.RFC3339Nano, strings.TrimSpace(s))
	return t, err == nil
}

// zonedCells is whether every cell of column i that is not empty is a
// time written with its zone, and one is.
func (t *csvTable) zonedCells(i int) bool {
	found := false
	for _, row := range t.rows {
		s := strings.TrimSpace(row[i])
		if s == "" {
			continue
		}
		if _, ok := zonedTime(s); !ok {
			return false
		}
		found = true
	}
	return found
}

// onClock writes each column of times with their zones again as loc's
// clock showed them, and says what it did: with no --tz, that they are
// drawn in UTC; with it, each change of loc's clock among them, an hour
// that comes twice or not at all. A time with no zone is left as it is
// written, on the clock it was read off.
func (t *csvTable) onClock(loc *time.Location, given string) []string {
	var notes []string
	zoned := false
	for i, name := range t.header {
		if !t.zonedCells(i) {
			continue
		}
		zoned = true
		if loc == nil {
			notes = append(notes, fmt.Sprintf("%s's times are written with their zone, and drawn on a clock of UTC, as the server writes a time axis: --tz Europe/Berlin, or +02:00, draws them on that clock", name))
			continue
		}
		for _, note := range t.toClock(i, loc, given) {
			if !slices.Contains(notes, note) {
				notes = append(notes, note)
			}
		}
		notes = append(notes, fmt.Sprintf("%s's times are drawn on the clock of %s (--tz)", name, given))
	}
	if loc != nil && !zoned {
		notes = append(notes, "--tz puts times written with their zone (Z, +02:00) on its clock, and no column holds them: the times are drawn as written")
	}
	return notes
}

// toClock writes column i's times with their zones again as loc's clock
// showed them, and says each change of that clock among them. Where it
// went back among times in the order of their instants, the column is
// named in wentBack, its rows kept in that order.
func (t *csvTable) toClock(i int, loc *time.Location, given string) []string {
	var notes []string
	var last time.Time
	back, ordered := false, true
	for r, row := range t.rows {
		at, ok := zonedTime(row[i])
		if !ok {
			continue
		}
		local := at.In(loc)
		if !last.IsZero() {
			notes = append(notes, nonEmpty([]string{clockChange(last, local, t.lines[r], given)})...)
			_, was := last.Zone()
			_, is := local.Zone()
			back, ordered = back || is < was, ordered && !local.Before(last)
		}
		last = local
		row[i] = wallClock(local).Format(clockLayout)
	}
	if back && ordered {
		if t.wentBack == nil {
			t.wentBack = map[string]bool{}
		}
		t.wentBack[t.header[i]] = true
	}
	return notes
}

// clockLayout is how a time on --tz's clock is written again: with no
// zone, as a time is that csv draws as written, and its fraction of a
// second where it has one, which a time with no zone is read with.
const clockLayout = "2006-01-02T15:04:05.999999999"

// wallClock is the time a clock showed at t, written as UTC writes its
// own: read back as csv reads a time, the axis writes it as that clock
// did.
func wallClock(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), t.Minute(), t.Second(), t.Nanosecond(), time.UTC)
}

// clockChange says when the clock of zone changed between two times one
// after the other, the second at line: put back, an hour of its times
// comes twice on the axis; put forward, an hour has none. "" for none.
func clockChange(before, after time.Time, line int, zone string) string {
	_, was := before.Zone()
	_, is := after.Zone()
	if was == is {
		return ""
	}
	by := time.Duration(is-was) * time.Second
	// The instant the clock changed, between the two to the second: the
	// hour named is the clock's, not the rows'.
	lo, hi := before, after
	for hi.Sub(lo) > time.Second {
		mid := lo.Add(hi.Sub(lo) / 2)
		if _, at := mid.Zone(); at == is {
			hi = mid
		} else {
			lo = mid
		}
	}
	wall := wallClock(hi.Truncate(time.Minute).In(after.Location()))
	if by < 0 {
		return fmt.Sprintf("the clocks of %s went back %s on %s, at line %d: %s to %s comes twice on the axis, once either side of the change",
			zone, howLong(-by), wall.Format("2 Jan 2006"), line, wall.Format("15:04"), wall.Add(-by-time.Minute).Format("15:04"))
	}
	return fmt.Sprintf("the clocks of %s went forward %s on %s, at line %d: %s to %s has no times on the axis",
		zone, howLong(by), wall.Format("2 Jan 2006"), line, wall.Add(-by).Format("15:04"), wall.Add(-time.Minute).Format("15:04"))
}

// zonedMark is a --mark's place, or each end of a band's, on loc's
// clock where it is written with its zone, as the times of the file
// are; as written where not.
func zonedMark(at string, loc *time.Location) string {
	if loc == nil {
		return at
	}
	ends := strings.Split(at, "/")
	for n, end := range ends {
		if t, ok := zonedTime(end); ok {
			ends[n] = wallClock(t.In(loc)).Format(clockLayout)
		}
	}
	return strings.Join(ends, "/")
}
