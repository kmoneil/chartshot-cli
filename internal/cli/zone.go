package cli

import (
	"cmp"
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

// A time written with a zone, 2026-10-25T00:00:00Z or +02:00, is its
// instant, and the server labels a time axis in UTC unless told a zone:
// a logger's file for a room in Berlin, across the night its clocks went
// back, drew midnight at 22:00, and nothing said the axis was UTC (t232).
// --tz names the clock. csv reads each time written with no zone on it,
// draws every time at its instant, and the file carries the zone as
// timeZone, which the server labels the axis on (chartshot/t164). The
// hour the clocks go back is drawn twice, an hour apart, as it happened,
// where csv wrote each time again as the wall clock showed it and the
// two hours fell on one another (t314, t323).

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

// ownClock is whether --tz is own: each time written with its zone read
// on its own clock, as written, its zone left off (t429). A commit log's
// times carry their authors' offsets, three zones of them, and when
// people work is each row's own hour and day; on one clock, it took a
// script to strip the offsets.
func ownClock(tz string) bool {
	return strings.EqualFold(strings.TrimSpace(tz), "own")
}

// onOwnClocks writes each time of t written with its zone again as its
// own clock showed it, its zone left off, and is a note of each column so
// read.
func (t *csvTable) onOwnClocks() []string {
	var notes []string
	for i, name := range t.header {
		if !t.zonedCells(i) {
			continue
		}
		for _, row := range t.rows {
			if at, ok := zonedTime(row[i]); ok {
				row[i] = at.Format("2006-01-02T15:04:05.999999999")
			}
		}
		notes = append(notes, fmt.Sprintf("%s's times are each read on its own clock, as written, its zone left off (--tz own): an hour and a day are its row's own", name))
	}
	if len(notes) == 0 {
		notes = append(notes, "no column has times written with their zone (Z, +02:00): --tz own reads each as written, as it is read without it")
	}
	return notes
}

// zonedForm is a time with its zone as databases and languages write one
// where ISO 8601 has 2026-10-25T00:00:00Z: a space for the T or before
// the zone, UTC for Z, and an offset of hours alone or with no colon
// (2026-10-25 00:00:00 UTC, 2026-10-25 02:00:00+02, 2026-10-25T00:00:00.000+0000).
var zonedForm = regexp.MustCompile(`^([12]\d{3}-\d{2}-\d{2})[T ](\d{2}:\d{2})(:\d{2}(?:\.\d{1,9})?)? ?(?:Z|UTC|GMT|([+-]\d{2}):?(\d{2})?(?: UTC)?)$`)

// zonedTime is a cell written with its zone, Z or an offset, as its
// instant; false for any other.
func zonedTime(s string) (time.Time, bool) {
	s = strings.TrimSpace(s)
	if t, err := time.Parse(time.RFC3339Nano, s); err == nil {
		return t, true
	}
	m := zonedForm.FindStringSubmatch(s)
	if m == nil {
		return time.Time{}, false
	}
	zone := "Z"
	if m[4] != "" {
		zone = m[4] + ":" + cmp.Or(m[5], "00")
	}
	t, err := time.Parse(time.RFC3339Nano, m[1]+"T"+m[2]+cmp.Or(m[3], ":00")+zone)
	return t, err == nil
}

// zonedCells is whether every cell of column i that is not empty is a
// time written with its zone, and one is; the rows footer may leave out
// need not be (tail).
func (t *csvTable) zonedCells(i int) bool {
	found, tail := false, t.tail()
	for r, row := range t.rows {
		s := strings.TrimSpace(row[i])
		if s == "" {
			continue
		}
		_, ok := zonedTime(s)
		if !ok && r < tail {
			return false
		}
		found = found || ok
	}
	return found
}

// onClock says how the times of each column written with their zones
// are drawn: with no --tz, on a clock of UTC; with it, at their instants
// and labelled on loc's clock, whose changes among those drawn are
// clockNotes'. A time with no zone is read on loc's clock, or UTC's.
func (t *csvTable) onClock(loc *time.Location, given string) []string {
	var notes []string
	zoned := false
	for i, name := range t.header {
		if !t.zonedCells(i) {
			continue
		}
		zoned = true
		if loc == nil {
			notes = append(notes, fmt.Sprintf("%s's times are written with their zone, and drawn on a clock of UTC, as the server writes a time axis: --tz Europe/Berlin, or +02:00, draws them on that clock, and --tz own each on its own, as written", name))
			continue
		}
		notes = append(notes, fmt.Sprintf("%s's times are drawn at their instants, labelled on the clock of %s (--tz)", name, given))
	}
	if loc != nil && !zoned {
		notes = append(notes, fmt.Sprintf("no column has times written with their zone (Z, +02:00): its times are read on the clock of %s (--tz), and drawn as written", given))
	}
	return notes
}

// clockNotes says each change of --tz's clock among the times of t's
// rows, once where two columns' times are across it. It is asked once
// --since and --until have left their rows (windowed): of the file's, a
// change days before the one day drawn was told (t492).
func (t *csvTable) clockNotes() []string {
	if t.clock == nil {
		return nil
	}
	var notes []string
	for i := range t.header {
		if !t.zonedCells(i) {
			continue
		}
		for _, note := range t.clockChanges(i, t.clock, t.tz) {
			if !slices.Contains(notes, note) {
				notes = append(notes, note)
			}
		}
	}
	if more := len(notes) - 2; more > 1 {
		// Five years of hours were a line for each of ten (t568).
		notes = append(notes[:2:2], fmt.Sprintf("the clocks of %s changed %d times more among the rows drawn, and their times are drawn so too", t.tz, more))
	}
	return notes
}

// clockChanges says each change of loc's clock among column i's times
// written with their zones, in the order of their instants.
func (t *csvTable) clockChanges(i int, loc *time.Location, given string) []string {
	type stamp struct {
		at   time.Time
		line int
	}
	var stamps []stamp
	for r, row := range t.rows {
		if at, ok := zonedTime(row[i]); ok {
			stamps = append(stamps, stamp{at.In(loc), t.lines[r]})
		}
	}
	slices.SortStableFunc(stamps, func(a, b stamp) int { return a.at.Compare(b.at) })
	var notes []string
	for n := 1; n < len(stamps); n++ {
		notes = append(notes, nonEmpty([]string{clockChange(stamps[n-1].at, stamps[n].at, stamps[n].line, given)})...)
	}
	return notes
}

// clockChange says when the clock of zone changed between two times one
// after the other, the second at line: put back, an hour came twice, and
// each is drawn at its own place; put forward, an hour never came, and
// the axis runs from before it to after it with nothing between. "" for
// none.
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
		return fmt.Sprintf("the clocks of %s went back %s on %s, at line %d: %s to %s came twice, and each is drawn at its own time, %s apart",
			zone, howLong(-by), wall.Format("2 Jan 2006"), line, wall.Format("15:04"), wall.Add(-time.Minute).Add(-by).Format("15:04"), howLong(-by))
	}
	return fmt.Sprintf("the clocks of %s went forward %s on %s, at line %d: %s to %s never came, and the axis runs from %s to %s with nothing between",
		zone, howLong(by), wall.Format("2 Jan 2006"), line, wall.Add(-by).Format("15:04"), wall.Add(-time.Minute).Format("15:04"),
		wall.Add(-time.Minute).Add(-by).Format("15:04"), wall.Format("15:04"))
}

// wallClock is the time a clock showed at t, as UTC writes its own: an
// hour added to it is an hour on that clock, across a change of it too.
func wallClock(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), t.Minute(), t.Second(), t.Nanosecond(), time.UTC)
}
