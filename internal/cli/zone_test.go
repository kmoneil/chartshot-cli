package cli

import (
	"strings"
	"testing"
)

// --tz own reads each time written with its zone on its own clock, as
// written (t429): a commit log's times carry their authors' offsets, and
// a day's or an hour's commits are each author's own, where on one clock
// a morning in Tokyo was the evening before. The file carries no zone,
// and the note without --tz names it.
func TestCSVReadsEachTimeOnItsOwnClock(t *testing.T) {
	const commits = "date,author\n2026-12-01T09:15:00+01:00,ana\n2026-12-01T09:40:00-05:00,bo\n2026-12-02T07:00:00+09:00,chen\n2026-12-02T08:00:00+01:00,ana\n"
	r := csvIn(commits, "--count", "-x", "date", "--every", "day", "--tz", "own", "--print")
	if !strings.HasPrefix(r.stdout, "date        count\n2026-12-01      2\n2026-12-02      2\n") {
		t.Errorf("own clocks:\n%s%s", r.stdout, r.stderr)
	}
	if !strings.Contains(r.stderr, "date's times are each read on its own clock, as written, its zone left off (--tz own)") {
		t.Errorf("stderr: %s", r.stderr)
	}
	r = csvIn(commits, "--count", "-x", "date", "--every", "day", "--tz", "own")
	if o := optionOf(t, r); strings.Contains(jsonOf(o), "timeZone") || strings.Contains(r.stdout, `"timeZone"`) {
		t.Errorf("a zone carried: %s", r.stdout)
	}
	if r := csvIn(commits, "--count", "-x", "date", "--every", "day"); !strings.Contains(r.stderr, "and --tz own each on its own, as written") {
		t.Errorf("the UTC note: %s", r.stderr)
	}
}
