package cli

import (
	"slices"
	"testing"
)

// Each name of a list is told as the engine tells it (renderers past
// bccc8cf): its cases, one for one, so the two read a list of
// names alike.
func TestANameIsToldWhereItCountsOnFromItsNeighbours(t *testing.T) {
	cases := []struct {
		names []string
		want  []bool
	}{
		{[]string{"FY2024 Q1", "FY2024 Q2", "FY2024 Q3", "FY2024 Q4", "FY2025 Q1"}, []bool{true, true, true, true, true}},
		// Trading days: a weekend skipped, at the end too; a date counts
		// on by any days.
		{[]string{"2026-01-08", "2026-01-09", "2026-01-12", "2026-01-13"}, []bool{true, true, true, true}},
		{[]string{"2026-01-07", "2026-01-08", "2026-01-09", "2026-01-12"}, []bool{true, true, true, true}},
		{[]string{"Oct 14", "Oct 15", "Oct 16", "Oct 19"}, []bool{true, true, true, true}},
		{[]string{"Oct 30", "Oct 31", "Nov 1", "Nov 2"}, []bool{true, true, true, true}},
		{[]string{"31/10", "01/11", "02/11", "03/11"}, []bool{true, true, true, true}},
		{[]string{"Nov", "Dec", "Jan", "February"}, []bool{true, true, true, true}},
		{[]string{"Dec 2025", "Jan 2026", "Feb 2026", "Mar 2026"}, []bool{true, true, true, true}},
		{[]string{"Sat", "Sunday", "Mon"}, []bool{true, true, true}},
		// Counted in twos, and an empty name, which names nothing.
		{[]string{"19", "21", "23", "", "27"}, []bool{true, true, true, true, false}},
		{[]string{"1.5", "2.0", "2.5", "3.0", "3.5"}, []bool{true, true, true, true, true}},
		// A run broken: beside the break a name is in doubt too.
		{[]string{"FY2025 Q2", "FY2025 Q3", "FY2025 Q4", "FY2026 Q1", "FY2026 Q3"}, []bool{true, true, true, false, false}},
		{[]string{"FY2025 Q1", "FY2025 Q2", "FY2025 Q4", "FY2026 Q1", "FY2026 Q2"}, []bool{true, false, false, true, true}},
		// A carry resets what it carries from to its least, Q1.
		{[]string{"FY2025 Q1", "FY2025 Q2", "FY2025 Q3", "FY2025 Q4", "FY2026 Q2", "FY2026 Q3"}, []bool{true, true, true, false, false, true}},
		// A step seen once is no pattern; numbers in no order; words.
		{[]string{"Dock 3", "Dock 40"}, []bool{false, false}},
		{[]string{"Dock 12", "Dock 3", "Dock 40"}, []bool{false, false, false}},
		{[]string{"C12", "B7", "A3"}, []bool{false, false, false}},
		{[]string{"North", "South", "East"}, []bool{false, false, false}},
		{[]string{"FY2024 Q4", "FY2026 Q1"}, []bool{false, false}},
		{[]string{"Jan", "Mar", "Feb"}, []bool{false, false, false}},
		// Commit hashes, a digit in each and no run (t405).
		{[]string{"a1b2c3d", "9f8e7d6", "4c5d6e7", "0a9b8c7"}, []bool{false, false, false, false}},
		// The last step learnt too: 21 rests on two of them.
		{[]string{"19", "21", "23"}, []bool{true, true, true}},
		{[]string{"19", "21", "23", "26"}, []bool{true, true, false, false}},
	}
	for _, c := range cases {
		s := sequenceOf(c.names)
		got := make([]bool, len(c.names))
		for i := range c.names {
			got[i] = s.toldAt(c.names, i)
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("%q: %v, want %v", c.names, got, c.want)
		}
		if allTold(c.names) != !slices.Contains(c.want, false) {
			t.Errorf("%q: allTold %v", c.names, allTold(c.names))
		}
	}
}

// Past twelve runs, or a number too long to count, a name is in no run.
func TestANameIsCutIntoRunsThatCountAndTextThatMatches(t *testing.T) {
	r := runsOf("FY2024 Q3")
	if !slices.Equal(r.kinds, []runKind{runText, runNumber, runText, runText, runNumber}) || r.values[1] != 2024 || !r.whole {
		t.Errorf("FY2024 Q3: %+v", r)
	}
	if runsOf("1.2.3.4.5.6.7").whole || runsOf("123456789012345678901234567890").whole || runsOf("North").counts() {
		t.Error("past twelve runs, a long number, a word")
	}
	if !runsOf("1.2.3.4.5.6").whole {
		t.Error("eleven runs")
	}
}
