package cli

import (
	"fmt"
	"testing"
	"time"
)

// The names along x are told apart in time that grows with the rows: each
// was looked up in a list of those before it, so a file of a time a row
// took four times as long at twice the rows (t556). The bound is wide, for
// a busy machine and the race detector: a list goes far past it.
func TestCSVTellsManyNamesApartInTimeThatGrowsWithThem(t *testing.T) {
	const n = 100000
	names := make([]string, n)
	table := &csvTable{header: []string{"host", "v"}, numbers: make([]columnNumbers, 2)}
	for i := range names {
		names[i] = fmt.Sprintf("host-%06d", i)
		table.rows = append(table.rows, []string{names[i], "1"})
	}
	start := time.Now()
	if got := distinct(append(names[:n:n], names...)); len(got) != n || got[0] != names[0] || got[n-1] != names[n-1] {
		t.Errorf("distinct: %d names of %d", len(got), n)
	}
	last := names[n-1]
	if got := inOrder(names, []string{last, "none", last}); len(got) != n || got[0] != last || got[1] != names[0] {
		t.Errorf("inOrder: %d names of %d, first %q", len(got), n, got[:2])
	}
	for _, kind := range []string{"dates", "labels"} {
		if got, notes, bad := table.nameOrder(0, kind, csvAsk{count: true}); got != table || notes != nil || bad != nil {
			t.Errorf("nameOrder of %s: moved %v, notes %q, %+v", kind, got != table, notes, bad)
		}
	}
	if took := time.Since(start); took > 5*time.Second {
		t.Errorf("%d names took %s", n, took)
	}
}
