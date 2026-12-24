package cli

import (
	"cmp"
	"container/heap"
	"slices"
)

// flowNet is what flows, each between two names no other is between, say
// of their names, worked out once: looked for among the flows again for
// each name, 8,000 of them took five seconds and a matrix of 4,000 names
// fifty (t572).
type flowNet struct {
	// names are in the order the flows meet them, and at is the place of
	// each among them.
	names []string
	at    map[string]int
	// in and out are what flows into each name and out of it, and next and
	// parents the names it flows to and from, in the flows' order.
	in, out       map[string]float64
	next, parents map[string][]string
}

func netOf(flows []flow) flowNet {
	net := flowNet{at: map[string]int{}, in: map[string]float64{}, out: map[string]float64{}, next: map[string][]string{}, parents: map[string][]string{}}
	for _, f := range flows {
		for _, n := range []string{f.from, f.to} {
			if _, met := net.at[n]; !met {
				net.at[n] = len(net.names)
				net.names = append(net.names, n)
			}
		}
		net.in[f.to] += f.value
		net.out[f.from] += f.value
		net.next[f.from] = append(net.next[f.from], f.to)
		net.parents[f.to] = append(net.parents[f.to], f.from)
	}
	return net
}

// through is how much flows through the name n: what comes in or what
// goes out, whichever is more, which is the height its bar is drawn.
func (net flowNet) through(n string) float64 { return max(net.in[n], net.out[n]) }

// roots are the names nothing flows into.
func (net flowNet) roots() []string {
	return slices.DeleteFunc(slices.Clone(net.names), func(n string) bool { return net.parents[n] != nil })
}

// columns is each name's column, 0 for a root's and one past the last of
// those that flow into it for any other: of flows that run one way
// (loopIn), each name once those are placed.
func (net flowNet) columns() map[string]int {
	depth, waits := map[string]int{}, map[string]int{}
	placed := net.roots()
	for k := 0; k < len(placed); k++ {
		for _, to := range net.next[placed[k]] {
			depth[to] = max(depth[to], depth[placed[k]]+1)
			if waits[to]++; waits[to] == len(net.parents[to]) {
				placed = append(placed, to)
			}
		}
	}
	return depth
}

// byColumn is every name after those that reach it: by its column, and
// the names' order within one.
func (net flowNet) byColumn() []string {
	depth := net.columns()
	order := slices.Clone(net.names)
	slices.SortStableFunc(order, func(a, b string) int { return cmp.Compare(depth[a], depth[b]) })
	return order
}

// onlyFrom is the names reached from the name of alone, in the names'
// order.
func (net flowNet) onlyFrom(of string) []string {
	var group []string
	for _, n := range net.next[of] {
		if len(net.parents[n]) == 1 {
			group = append(group, n)
		}
	}
	slices.SortFunc(group, func(a, b string) int { return cmp.Compare(net.at[a], net.at[b]) })
	return group
}

// treeOrder is the names in the order a tree is read, each followed by
// those its flows reach, in the file's order, and whether the flows are
// a tree, or several: no name reached from two. The file's order drew
// Marketing's items between Infrastruktur's, their bands crossing, where
// a tree's never need to (t188). Flows that are no tree keep the file's
// order, and the server places them.
func (net flowNet) treeOrder() ([]string, bool) {
	for _, from := range net.parents {
		if len(from) > 1 {
			return net.names, false
		}
	}
	var out []string
	left := net.roots()
	slices.Reverse(left)
	for len(left) > 0 {
		n := left[len(left)-1]
		left = left[:len(left)-1]
		out = append(out, n)
		for _, to := range slices.Backward(net.next[n]) {
			left = append(left, to)
		}
	}
	return out, true
}

// leastFirst is a heap of numbers, the least first.
type leastFirst []int

func (h leastFirst) Len() int           { return len(h) }
func (h leastFirst) Less(a, b int) bool { return h[a] < h[b] }
func (h leastFirst) Swap(a, b int)      { h[a], h[b] = h[b], h[a] }
func (h *leastFirst) Push(v any)        { *h = append(*h, v.(int)) }
func (h *leastFirst) Pop() any {
	last := (*h)[len(*h)-1]
	*h = (*h)[:len(*h)-1]
	return last
}

// dependencyOrder is the names with each after all it depends on, those
// of one cycle together, in the file's order where nothing else decides:
// of the sets whose dependencies are all placed, the one met first. of
// and sets are the names' components.
func (net flowNet) dependencyOrder(of map[string]int, sets [][]string) []string {
	// waits is how many of each set's flows end in sets not yet placed.
	waits := make([]int, len(sets))
	for n, to := range net.next {
		for _, m := range to {
			if of[n] != of[m] {
				waits[of[n]]++
			}
		}
	}
	// ready are the places of the first names of sets that wait for none.
	ready := &leastFirst{}
	free := func(i int) {
		if waits[i] == 0 {
			heap.Push(ready, net.at[sets[i][0]])
		}
	}
	for i := range sets {
		free(i)
	}
	var order []string
	for ready.Len() > 0 {
		i := of[net.names[heap.Pop(ready).(int)]]
		order = append(order, sets[i]...)
		for _, n := range sets[i] {
			for _, from := range net.parents[n] {
				if j := of[from]; j != i {
					waits[j]--
					free(j)
				}
			}
		}
	}
	return order
}
