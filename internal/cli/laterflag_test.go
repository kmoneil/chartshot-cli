package cli

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

// A total under the rows is of the file's rows: --since, --until and
// --missing leave some out, and it was then said to be more than its
// cells add up to (t568).
func TestCSVHoldsATotalToTheFilesRows(t *testing.T) {
	const table = "day,low,n,high,g\n2026-01-01,1,10,20,p\n2026-01-02,1,20,30,p\n2026-01-03,1,30,40,p\nTotal,3,%s,90,\n"
	for _, args := range []string{
		"-y n --since 2026-01-02", "-y n --until 2026-01-02", "-y n --missing n=2026-01-02/2026-01-02", "-y n --rolling 2 --since 2026-01-02",
		"-y n --low low --high high --since 2026-01-02", "-y n --low low --high high", "-y n --by g --since 2026-01-02", "-y n --type number --since 2026-01-02",
	} {
		if r := csvIn(fmt.Sprintf(table, "60"), strings.Fields(args)...); r.code != 0 || strings.Contains(r.stderr, "total, 60") {
			t.Errorf("%s: exit %d, %s", args, r.code, r.stderr)
		}
		// One that is wrong is so by as much as it is of them all.
		if r := csvIn(fmt.Sprintf(table, "65"), strings.Fields(args)...); !strings.Contains(r.stderr, "line 5's total, 65, is 5 more than its cells add up to, 60") {
			t.Errorf("%s, with a total of 65: exit %d, %s", args, r.code, r.stderr)
		}
	}
}

// logOf is n rows of v, from from on and step apart; newest first where
// back.
func logOf(n int, from time.Time, step time.Duration, back bool, v func(int) float64) string {
	var b strings.Builder
	b.WriteString("at,v\n")
	for k := range n {
		if back {
			k = n - 1 - k
		}
		fmt.Fprintf(&b, "%s,%g\n", from.Add(time.Duration(k)*step).Format(time.RFC3339), v(k))
	}
	return b.String()
}

var firstOf2026 = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

func TestCSVSaysWhetherRowsAreEvenlyApart(t *testing.T) {
	wave := func(k int) float64 { return float64(k * 7 % 11) }
	for step, name := range map[time.Duration]string{
		time.Second: "v (3-second mean)", time.Minute: "v (3-minute mean)", time.Hour: "v (3-hour mean)", 24 * time.Hour: "v (3-day mean)",
		30 * time.Second: "v (3-point mean)", 5 * time.Minute: "v (3-point mean)", 48 * time.Hour: "v (3-point mean)",
	} {
		r := csvIn(logOf(12, firstOf2026, step, false, wave), "--rolling", "3")
		if !strings.Contains(r.stderr, "line of "+name) || strings.Contains(r.stderr, "not evenly apart") {
			t.Errorf("%s apart: %s", step, r.stderr)
		}
	}
	for _, uneven := range []string{"at,v\n2026-01-01,1\n2026-01-02,2\n2026-01-05,3\n2026-01-06,2\n", "at,v\n2026-01-01,1\n2026-01-01,2\n2026-01-01,3\n2026-01-02,2\n"} {
		if r := csvIn(uneven, "--rolling", "3"); !strings.Contains(r.stderr, "the dates are not evenly apart") {
			t.Errorf("%q: %s", uneven, r.stderr)
		}
	}
}

// The --missing a note gives is one csv takes, whichever way the log runs.
func TestCSVGivesAStuckRunEarlierEndFirst(t *testing.T) {
	stuck := func(k int) float64 {
		if k >= 141 && k < 380 {
			return 4.2
		}
		return float64(k*37%101) / 10
	}
	for _, back := range []bool{false, true} {
		in := logOf(600, firstOf2026, time.Minute, back, stuck)
		const window = "v=2026-01-01T02:21:00Z/2026-01-01T06:19:00Z"
		if r := csvIn(in); !strings.Contains(r.stderr, "--missing "+window+" reads them as gaps") {
			t.Errorf("newest first %v: %s", back, r.stderr)
		}
		if r := csvIn(in, "--missing", window); r.code != 0 || !strings.Contains(r.stderr, "--missing read 239 rows of v as gaps") {
			t.Errorf("newest first %v: exit %d, %s", back, r.code, r.stderr)
		}
	}
}

// Notes that said another chart, or said one thing once for each name.
func TestCSVNotesSayTheChartDrawn(t *testing.T) {
	names := func(n int) string {
		var b strings.Builder
		b.WriteString("day,team,v\n")
		for i := range n {
			for d := 1; d <= 9; d++ {
				if d != 2+i%7 {
					fmt.Fprintf(&b, "2026-01-%02d,t%d,%d\n", d, i, i+d)
				}
			}
		}
		return b.String()
	}
	ranges := func(n int) string {
		var b strings.Builder
		b.WriteString("job,start,end\n")
		for i := range n {
			fmt.Fprintf(&b, "job %d,%d,%d\n", i, i%9, i%9+5)
		}
		return b.String()
	}
	const near = "svc,a\ncheckout,99.95\nnotify,99.8\npay,99.99\n"
	for _, c := range []struct {
		name, in, args, says, not string
	}{
		{"a change drawn as a line", "m,a\n2026-01,1\n2026-02,2\n2026-03,3\n", "--change --type line", "each number is its row's change from the row before", "each bar"},
		{"three names with a row missing", names(3), "--by team", "t2 has no row for 2026-01-04, where another team has one: drawn as a gap", "names in team"},
		{"a name with many rows missing", "day,team,v\n2026-01-01,a,1\n2026-01-02,b,1\n2026-01-03,b,1\n2026-01-04,b,1\n2026-01-05,b,1\n2026-01-06,b,1\n2026-01-07,b,2\n2026-01-08,a,1\n", "--by team",
			"a has no row for 2026-01-02, 2026-01-03, 2026-01-04 and 3 more, where another team has one: drawn as gaps", "more and"},
		{"twelve names with a row missing", names(12), "--by team", "12 of the 12 names in team have no row where another has one, drawn as gaps: t0 for 2026-01-02, t1 for 2026-01-03, t2 for 2026-01-04, t3 for 2026-01-05, t4 for 2026-01-06, t5 for 2026-01-07 and 6 more", "has no row for"},
		{"a row with no number", "m,a\nx,1\ny,\nz,30\nw,40\n", "--limit 20", "2 of 3 are over the limit of 20, drawn in red: z, w", "of 4"},
		{"a line's rows with no number", strings.Replace(logOf(60, firstOf2026, 24*time.Hour, false, func(k int) float64 { return float64(k) }), ",7\n", ",\n", 1),
			"--limit 49", "over the limit of 49, 10 of 59 rows, marked in red", "of 60"},
		{"a line's rows with none over", strings.Replace(logOf(60, firstOf2026, 24*time.Hour, false, func(k int) float64 { return float64(k) }), ",7\n", ",\n", 1),
			"--limit 99", "none of the 59 is over the limit of 99", "of the 60"},
		{"a row with no target", "m,a,goal\nx,1,5\ny,7,\nz,30,20\n", "-y a --target goal", "1 of 2 is under goal", "of 3"},
		{"300 ranges in too little height", ranges(300), "--type range -h 400", "-h 400 is short of the 7296 they need, and their labels crowd: -h 7296 or taller", "6000"},
		{"300 ranges in height enough", ranges(300), "--type range -h 7300", "range of 300 rows", "short of"},
		{"more ranges than any height holds", ranges(400), "--type range -h 400", "400 rows: they need 9696 high for room for each, and the server draws 8192 at most: draw fewer", "or taller"},
		{"points against a target", near, "--target 99.9 --min 99", "so they are drawn as points on a scale about them", "would read short"},
		{"bars against a target", "svc,a\nx,3\ny,90\n", "--target 50 --min 1", "so the bars would read short", "drawn as points"},
	} {
		if r := csvIn(c.in, strings.Fields(c.args)...); !strings.Contains(r.stderr, c.says) || strings.Contains(r.stderr, c.not) {
			t.Errorf("%s: exit %d, want %q and no %q\n%s", c.name, r.code, c.says, c.not, r.stderr)
		}
	}
	if o := chartOf(optionOf(t, csvIn(near, "--target", "99.9", "--min", "99"))); path(t, o, "yAxis", "min") != 99.0 {
		t.Errorf("--min 99 is not the axis's: %s", jsonOf(o))
	}
}

func TestCSVSaysManyClockChangesOnce(t *testing.T) {
	daily := func(k int) float64 { return float64(k % 5) }
	for days, want := range map[int]int{200: 1, 400: 2, 5 * 365: 3} {
		r := csvIn(logOf(days, firstOf2026, 24*time.Hour, false, daily), "--tz", "Europe/Berlin")
		if n := strings.Count(r.stderr, "the clocks of Europe/Berlin "); n != want {
			t.Errorf("%d days: %d notes, want %d\n%s", days, n, want, r.stderr)
		}
		if said := "the clocks of Europe/Berlin changed 8 times more among the rows drawn"; days == 5*365 != strings.Contains(r.stderr, said) {
			t.Errorf("%d days: %s", days, r.stderr)
		}
	}
}

// A band is its line's colour beside one --highlight faded: the server
// gives the palette's first to the first series with no colour (t568).
func TestCSVDrawsALitLinesBandInItsColour(t *testing.T) {
	const rows = "m,a,b,c\n2026-01,1,2,3\n2026-01,2,4,6\n2026-02,1,3,5\n2026-02,4,5,9\n"
	for args, want := range map[string]string{
		"":                `["palette(0)","palette(1)","palette(2)"]`,
		"--highlight b":   `["rgba(96,104,118,0.72)","palette(0)","rgba(96,104,118,0.72)"]`,
		"--highlight b,c": `["rgba(96,104,118,0.72)","palette(0)","palette(1)"]`,
	} {
		o := chartOf(optionOf(t, csvIn(rows, append([]string{"--mean", "--low-high"}, strings.Fields(args)...)...)))
		var got []any
		for _, s := range path(t, o, "series").([]any) {
			if area, ok := s.(map[string]any)["areaStyle"].(map[string]any); ok {
				got = append(got, area["color"])
			}
		}
		if jsonOf(got) != want {
			t.Errorf("%q: %s, want %s", args, jsonOf(got), want)
		}
	}
}
