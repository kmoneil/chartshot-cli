package cli

import (
	"fmt"
	"runtime"
	"strings"
	"testing"
)

// apartIn is n lines of a file, each what line writes of its number.
func apartIn(header string, n int, line func(n int) string) string {
	var b strings.Builder
	b.WriteString(header + "\n")
	for i := range n {
		b.WriteString(line(i) + "\n")
	}
	return b.String()
}

// A file of a few KB took gigabytes: ids of 19 digits either side of 0
// had every number between them drawn in a heatmap, a null date every
// hour of 2,025 years counted, and 8,000 rows of as many names, or JSON
// objects of as many keys, a cell for each row and name (t557). Each is
// drawn, or refused with what to do, in a bound.
func TestCSVOfASmallFileTakesLittleMemory(t *testing.T) {
	users := apartIn("at,user", 8000, func(n int) string {
		return fmt.Sprintf("2026-01-%02dT%02d:%02d:00,u%d", n/288+1, n%288/12, n%12*5, n)
	})
	keys := func(n int) string {
		return apartIn("", n, func(n int) string { return fmt.Sprintf(`{"k%d": %d}`, n, n) })
	}
	for name, c := range map[string]struct {
		file string
		args string
		code int
		said string
	}{
		"ids far apart":         {"id,v\n-6000000000000000000,1\n6000000000000000000,2\n", "--type heatmap", 0, "heatmap of v by id"},
		"a null date":           {"at,v\n0001-01-01 00:00:00,1\n2026-01-01 10:00:00,1\n2026-01-01 10:20:00,1\n", "--count --every hour", 1, "--since 2026-01-01 leaves out 0001-01-01"},
		"a date never":          {"at,v\n2026-01-01 10:00:00,1\n2026-01-01 10:20:00,1\n9999-12-31 00:00:00,1\n", "--count --every day", 1, "--until 2026-01-01 leaves out 9999-12-31"},
		"names by period":       {users, "--count --every day --by user --top 3", 0, "27 days counted from 8000 rows"},
		"names at each row":     {users, "--count --by user", 1, "--every puts dates into periods"},
		"names of a series":     {apartIn("n,user,v", 8000, func(n int) string { return fmt.Sprintf("%d,u%d,%d", n, n, n) }), "--by user", 3, "no table of so many empty cells"},
		"names in each day":     {apartIn("at,user", 60, func(n int) string { return fmt.Sprintf("%d-01-01,u%d\n%d-01-01,u%d", 1500+n*8, n, 1500+n*8, n+60) }), "--count --every day --by user", 1, "120 names in each of 172,"},
		"keys never shared":     {keys(8000), "", 3, "share few of their 8,000 keys"},
		"a key each and a name": {apartIn("", 50, func(n int) string { return fmt.Sprintf(`{"name": "r%d", "k%d": %d}`, n, n, n) }), "--type bar", 0, "50 rows"},
		"dates far and wide":    {apartIn("at,v", 60, func(n int) string { return fmt.Sprintf("%d-01-01 00:00:00,1\n%d-01-01 00:20:00,1", 1500+n*8, 1500+n*8) }), "--count --every hour", 1, "a longer period is fewer"},
	} {
		t.Run(name, func(t *testing.T) {
			var before, after runtime.MemStats
			runtime.ReadMemStats(&before)
			r := csvIn(c.file, strings.Fields(c.args)...)
			runtime.ReadMemStats(&after)
			if r.code != c.code || !strings.Contains(r.stderr, c.said) {
				t.Errorf("csv %s exits %d and says %.600q, want %d and %q", c.args, r.code, r.stderr, c.code, c.said)
			}
			// A race build's regexp drops its scratch at random, some 100 KB a
			// row of these; without one, none takes 100 MB.
			if mb := (after.TotalAlloc - before.TotalAlloc) >> 20; mb > 1200 {
				t.Errorf("csv %s allocates %d MB of a file of %d KB, want at most 1200", c.args, mb, len(c.file)>>10)
			}
		})
	}
}

// The way out a refusal of too many periods names is taken: the call with
// it draws the dates that are left.
func TestCSVLeavesOutADateFarFromTheRest(t *testing.T) {
	rows := "2026-01-01 10:00:00,1\n2026-01-01 10:20:00,1\n2026-01-01 13:00:00,1\n"
	for _, c := range [][2]string{
		{"at,v\n0001-01-01 00:00:00,1\n" + rows, "--since 2026-01-01"},
		{"at,v\n" + rows + "9999-12-31 00:00:00,1\n", "--until 2026-01-01"},
	} {
		refused := csvIn(c[0], "--count", "--every", "hour")
		if refused.code != 1 || !strings.Contains(refused.stderr, c[1]) {
			t.Errorf("exits %d, %q, want 1 and %q", refused.code, refused.stderr, c[1])
		}
		r := csvIn(c[0], append(strings.Fields(c[1]), "--count", "--every", "hour", "--print")...)
		if r.code != 0 || !strings.Contains(r.stdout+r.stderr, "4 hours counted from 3 rows") {
			t.Errorf("%s exits %d: %s%s", c[1], r.code, r.stderr, r.stdout)
		}
	}
}

// --count --by counts each name's rows, 0 where a period or a name along
// x has none, the names in the order they are met or --order's.
func TestCSVTalliesEachName(t *testing.T) {
	const file = "day,kind\n2026-01-01,b\n2026-01-03,a\n2026-01-01,b\n2026-01-03,\n2026-01-03,a\n2026-01-04,b\n"
	for args, want := range map[string]string{
		"--count --by kind":                        "day b a (none) 2026-01-01 2 0 0 2026-01-03 0 2 1 2026-01-04 1 0 0",
		"--count --by kind --order a,b":            "day a b (none) 2026-01-01 0 2 0 2026-01-03 2 0 1 2026-01-04 0 1 0",
		"--count --by kind --every day --type bar": "day b a (none) 2026-01-01 2 0 0 2026-01-02 0 0 0 2026-01-03 0 2 1 2026-01-04 1 0 0",
	} {
		r := csvIn(file, append(strings.Fields(args), "--print")...)
		if got := strings.Join(strings.Fields(r.stdout), " "); r.code != 0 || !strings.Contains(got, want) {
			t.Errorf("%s exits %d and prints %q, want %q in it: %s", args, r.code, got, want, r.stderr)
		}
	}
}
