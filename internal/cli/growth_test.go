package cli

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/kmoneil/chartshot-cli/internal/exitcode"
)

// growsEvenly holds that run takes about four times as long of four times
// the size: twice that is let be, and work gone through again for each
// row is sixteen times. A limit in seconds is a guess at the machine, and
// under the race detector a slow one took six where five were given. A
// machine busy with other work is given two more tries.
func growsEvenly(t *testing.T, what string, size int, run func(size int)) {
	t.Helper()
	took := func(size int) time.Duration {
		began := time.Now()
		run(size)
		return time.Since(began)
	}
	var small, large time.Duration
	for range 3 {
		small, large = took(size), took(4*size)
		if large < 8*small+100*time.Millisecond {
			return
		}
	}
	t.Errorf("%s: %d took %v and %d took %v, %.0f times as long", what, size, small, 4*size, large, float64(large)/float64(small))
}

// The names, flows or rows of each of these were gone through again for
// each of them, and a deep path never ended (t572). Most are more than
// the server takes, which is a warning.
func TestCSVLongTablesAreNotGoneThroughForEachRow(t *testing.T) {
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for _, c := range []struct {
		name, header string
		row          func(n, i int) string
		args         func(n int) string
	}{
		{"a limit on names", "k,v", func(_, i int) string { return fmt.Sprintf("name%d,%d", i, i%97) },
			func(int) string { return "--type line --limit 50" }},
		{"a limit on ranges", "k,v", func(_, i int) string { return fmt.Sprintf("name%d,%d", i/2, i%97) },
			func(int) string { return "--low-high --limit 50" }},
		{"a mean of a quarter of the rows", "at,v", func(_, i int) string {
			return fmt.Sprintf("%s,%d", start.Add(time.Duration(i)*time.Minute).Format("2006-01-02T15:04"), i%97)
		}, func(n int) string { return fmt.Sprintf("--rolling %d", n/4) }},
		{"dependencies", "from,to", func(_, i int) string { return fmt.Sprintf("p%d,p%d", i, i+1+i%7) },
			func(int) string { return "--type dependencies" }},
		{"flows", "from,to,n", func(n, i int) string { return fmt.Sprintf("a%d,b%d,%d", i, i%(n/2), i%9+1) },
			func(int) string { return "--type sankey" }},
		{"a chain of flows", "from,to,n", func(n, i int) string { return fmt.Sprintf("a%d,a%d,1", n-i, n-i+1) },
			func(int) string { return "--type sankey" }},
		{"files in one directory", "path,KB", func(_, i int) string { return fmt.Sprintf("file%d,%d", i, i%97+1) },
			func(int) string { return "--type treemap" }},
		{"a deep path", "path,KB", func(n, i int) string { return strings.Repeat("a/", (1-min(i, 1))*10*n) + fmt.Sprintf("x%d,5", i) },
			func(int) string { return "--type treemap" }},
		{"numbers put into ranges", "k,v", func(_, i int) string { return fmt.Sprintf("%d.5,%d", i/2, i%97) },
			func(int) string { return "--mean" }},
	} {
		const n = 2500
		tables := map[int]string{}
		for _, size := range []int{n, 4 * n} {
			var b strings.Builder
			b.WriteString(c.header + "\n")
			for i := range size {
				b.WriteString(c.row(size, i) + "\n")
			}
			tables[size] = b.String()
		}
		growsEvenly(t, c.name, n, func(size int) {
			if r := csvIn(tables[size], strings.Fields(c.args(size))...); r.code != 0 && r.code != int(exitcode.Warnings) {
				t.Errorf("%s: exit %d, %.300s", c.name, r.code, r.stderr)
			}
		})
	}
}
