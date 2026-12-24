package cli

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/kmoneil/chartshot-cli/internal/exitcode"
)

// someFlows are up to n flows among a few names, each pair once; one way,
// from a lower name to a higher, where forward.
func someFlows(r *rand.Rand, n int, forward bool) []flow {
	var flows []flow
	met := map[[2]int]bool{}
	names := 2 + r.IntN(9)
	for range n {
		a, b := r.IntN(names), r.IntN(names)
		if forward && a > b {
			a, b = b, a
		}
		if met[[2]int{a, b}] || forward && a == b {
			continue
		}
		met[[2]int{a, b}] = true
		flows = append(flows, flow{fmt.Sprint("n", (a*7)%11), fmt.Sprint("n", (b*7)%11), float64(1 + r.IntN(9))})
	}
	return flows
}

// The order of a matrix's names and the columns of a sankey's are those
// the plain way of working them out gives: the first set met of those
// whose dependencies are placed, looked for again for each, and a pass
// over every flow for every name (t572).
func TestAFlowsNamesAreOrderedAsThePlainWayOrdersThem(t *testing.T) {
	r := rand.New(rand.NewPCG(5, 72))
	for range 3000 {
		net := netOf(someFlows(r, 1+r.IntN(20), false))
		of, sets := net.components()
		var plain []string
		placed := map[int]bool{}
		for len(placed) < len(sets) {
			// The first name met of a set that waits for none.
			for _, n := range net.names {
				i := of[n]
				waits := slices.ContainsFunc(sets[i], func(m string) bool {
					return slices.ContainsFunc(net.next[m], func(to string) bool { return of[to] != i && !placed[of[to]] })
				})
				if !placed[i] && !waits {
					placed[i] = true
					plain = append(plain, sets[i]...)
					break
				}
			}
		}
		if got := net.dependencyOrder(of, sets); !slices.Equal(got, plain) {
			t.Fatalf("%v: %v, want %v", net.next, got, plain)
		}

		flows := someFlows(r, 1+r.IntN(20), true)
		net = netOf(flows)
		depth, columns := map[string]int{}, net.columns()
		for range net.names {
			for _, f := range flows {
				depth[f.to] = max(depth[f.to], depth[f.from]+1)
			}
		}
		for _, n := range net.names {
			if columns[n] != depth[n] {
				t.Fatalf("%v: %s in column %d, want %d", flows, n, columns[n], depth[n])
			}
		}
	}
}

// A mean over a window is that of its rows, wherever its runs begin, gaps
// passed over.
func TestAWindowsMeanIsItsRows(t *testing.T) {
	r := rand.New(rand.NewPCG(5, 73))
	for range 300 {
		rows := make([][]string, 1+r.IntN(40))
		for k := range rows {
			rows[k] = []string{fmt.Sprint(r.IntN(2000))}
			if r.IntN(4) == 0 {
				rows[k][0] = ""
			}
		}
		table, n := &csvTable{header: []string{"v"}, rows: rows, numbers: make([]columnNumbers, 1)}, 1+r.IntN(12)
		for at, got := range table.windowMeans(0, n, 0) {
			sum, count := 0.0, 0
			for k := max(0, at-n+1); k <= at; k++ {
				if v, gap, ok := table.cell(0, rows[k][0]); ok && !gap {
					sum, count = sum+v, count+1
				}
			}
			want := ""
			if at >= n-1 && count > 0 {
				want = table.meanText(0, sum/float64(count), 0)
			}
			if got != want {
				t.Fatalf("over %d rows, row %d of %v: %q, want %q", n, at, rows, got, want)
			}
		}
	}
}

// Each of these took from ten seconds to minutes at these sizes, its
// names, flows or rows gone through again for each of them (t572). Most
// are more than the server takes, which is a warning.
func TestCSVLongTablesAreNotGoneThroughForEachRow(t *testing.T) {
	const n = 20000
	table := func(header string, row func(i int) string) string {
		var b strings.Builder
		b.WriteString(header + "\n")
		for i := range n {
			b.WriteString(row(i) + "\n")
		}
		return b.String()
	}
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for _, c := range []struct {
		name, table string
		args        []string
	}{
		{"a limit on names", table("k,v", func(i int) string { return fmt.Sprintf("name%d,%d", i, i%97) }),
			[]string{"--type", "line", "--limit", "50"}},
		{"a limit on ranges", table("k,v", func(i int) string { return fmt.Sprintf("name%d,%d", i/2, i%97) }),
			[]string{"--low-high", "--limit", "50"}},
		{"a day's mean of minutes", table("at,v", func(i int) string {
			return fmt.Sprintf("%s,%d", start.Add(time.Duration(i)*time.Minute).Format("2006-01-02T15:04"), i%97)
		}), []string{"--rolling", "1440", "--since", "2026-01-10"}},
		{"dependencies", table("from,to", func(i int) string { return fmt.Sprintf("p%d,p%d", i, i+1+i%7) }),
			[]string{"--type", "dependencies"}},
		{"flows", table("from,to,n", func(i int) string { return fmt.Sprintf("a%d,b%d,%d", i, i%(n/2), i%9+1) }),
			[]string{"--type", "sankey"}},
		{"a chain of flows", table("from,to,n", func(i int) string { return fmt.Sprintf("a%d,a%d,1", n-i, n-i+1) }),
			[]string{"--type", "sankey"}},
		{"files in one directory", table("path,KB", func(i int) string { return fmt.Sprintf("file%d,%d", i, i%97+1) }),
			[]string{"--type", "treemap"}},
		{"a deep path", "path,KB\n" + strings.Repeat("a/", 10*n) + "x,5\nb,3\n",
			[]string{"--type", "treemap"}},
		{"numbers put into ranges", table("k,v", func(i int) string { return fmt.Sprintf("%d.5,%d", i/2, i%97) }),
			[]string{"--mean"}},
	} {
		began := time.Now()
		if r := csvIn(c.table, c.args...); r.code != 0 && r.code != int(exitcode.Warnings) {
			t.Errorf("%s: exit %d, %.300s", c.name, r.code, r.stderr)
		}
		if took := time.Since(began); took > 5*time.Second {
			t.Errorf("%s: %d rows took %v", c.name, n, took)
		}
	}
}
