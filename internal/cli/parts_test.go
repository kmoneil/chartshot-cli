package cli

import (
	"strings"
	"testing"
)

// fourCommits is four commits written with their authors' offsets, the
// first on a Wednesday, the last at 01:00 on a Sunday, which in UTC is
// a Saturday.
const fourCommits = "sha,when\na,2026-12-02T09:15:00+02:00\nb,2026-12-02T23:30:00+02:00\nc,2026-12-07T08:00:00+02:00\nd,2026-12-06T01:00:00+02:00\n"

// A time's part as a column of its own (t445): -x when:hour --by
// when:weekday --count draws when people work, where a script made the
// hour and weekday columns first. On the clock the times are read on,
// UTC's unless --tz names one, or with --tz own each row's own; the
// weekdays from Monday, where they came in the order first met, and
// stderr says what each part is.
func TestCSVPartsOfATimeAsColumns(t *testing.T) {
	for tz, days := range map[string]string{"": `["Mon","Wed","Sat"]`, "own": `["Mon","Wed","Sun"]`} {
		args := []string{"-x", "when:hour", "--by", "when:weekday", "--count", "--type", "heatmap"}
		if tz != "" {
			args = append(args, "--tz", tz)
		}
		r := csvIn(fourCommits, args...)
		o := chartOf(optionOf(t, r))
		if got := jsonOf(path(t, o, "yAxis", "data")); got != days {
			t.Errorf("--tz %q: weekdays %s, want %s", tz, got, days)
		}
		if got := path(t, o, "xAxis", "data").([]any); len(got) != 24 || got[0] != "0" || got[23] != "23" {
			t.Errorf("--tz %q: hours %v", tz, got)
		}
		clock := map[string]string{"": "the clock of UTC", "own": "its own clock, as written"}[tz]
		if !strings.Contains(r.stderr, "hour is the hour of each row's when, on "+clock) || !strings.Contains(r.stderr, "weekday is the weekday of each row's when, on "+clock) {
			t.Errorf("--tz %q: %s", tz, r.stderr)
		}
	}
	// --order given is kept, and a year, a date, is drawn in date order.
	o := chartOf(optionOf(t, csvIn(fourCommits, "-x", "when:weekday", "--count", "--type", "bar", "--order", "Sat,Wed,Mon")))
	if got := jsonOf(path(t, o, "xAxis", "data")); got != `["Sat","Wed","Mon"]` {
		t.Errorf("--order: %s", got)
	}
	if r := csvIn(fourCommits, "-x", "when:Year", "--count"); r.code != 0 {
		t.Errorf("a year: %s", r.stderr)
	}
	// A column named with a colon is that column.
	if r := csvIn("when:hour,n\n9,3\n10,4\n", "-x", "when:hour"); r.code != 0 || strings.Contains(r.stderr, "is the hour of") {
		t.Errorf("a column of that name: %s", r.stderr)
	}
	for args, want := range map[string]string{
		"-x when:hours --count": "-x names when:hours, and a part of a time is hour, weekday, month or year; did you mean `hour`?",
		"-x sha:hour --count":   "-x names sha:hour, and sha holds no dates or times to take the hour of",
		"-x what:hour --count":  "-x names `what`, and",
	} {
		if r := csvIn(fourCommits, strings.Fields(args)...); r.code != exitUsage || !strings.Contains(r.stderr, want) {
			t.Errorf("%s: exit %d, %s", args, r.code, r.stderr)
		}
	}
}
