package cli

import (
	"strings"
	"testing"
)

// A total csv leaves out under the rows is checked against them (t200):
// a run found only with a script of its own that a total was over the
// cells' sum by one cell, n.v., read as a gap.
func TestCSVChecksATotalItLeavesOutAgainstTheRows(t *testing.T) {
	r := csvIn("Region;Monat;Umsatz\nNord;Jan;1.200,50\nNord;Feb;n.v.\nSued;Jan;900,25\nSued;Feb;1.000,00\nSumme;;4.100,75\n", "--by", "Region", "-x", "Monat")
	if want := "chartshot csv: Umsatz: line 6's total, 4.100,75, is 1.000 more than its cells add up to, 3.100,75: line 3's n.v., drawn as a gap, may hold it\n"; !strings.Contains(r.stderr, want) {
		t.Errorf("a long table's total:\n%s", r.stderr)
	}
	r = csvIn("month,revenue,costs\nJan,1200.50,800\nFeb,1300.25,850\nTotal,2500.75,1700\n")
	if want := "chartshot csv: costs: line 4's total, 1,700, is 50 more than its cells add up to, 1,650: a cell may be empty, or a row not in the file\n"; !strings.Contains(r.stderr, want) || strings.Contains(r.stderr, "revenue: line 4") {
		t.Errorf("a wide table's:\n%s", r.stderr)
	}
	if r := csvIn("month,revenue\nJan,1200\nFeb,1300\nTotal,2400\n"); !strings.Contains(r.stderr, "is 100 less than its cells add up to, 2,500: a cell may be counted twice, or the total be older than the rows\n") {
		t.Errorf("a total under the sum:\n%s", r.stderr)
	}
	// Said nothing of: a total the cells add up to, to the places it is
	// written to; a mean in a row named Total; a total with no number in
	// a column; and a row under the data that is not a total.
	for _, csv := range []string{
		"month,revenue\nJan,1200.504\nFeb,1300.25\nTotal,2500.75\n",
		"month,margin\nJan,33.4\nFeb,34.6\nMar,36.4\nTotal,34.8\n",
		"month,revenue,note\nJan,1200,a\nFeb,1300,b\nTotal,,\n",
		"month,revenue\nJan,1200\nFeb,1300\nSource: our books,\n",
		// Written whole, 2.000 is 2,000.1 to its places.
		"Monat;Umsatz\nJan;1.000,2\nFeb;999,9\nSumme;2.000\n",
	} {
		if r := csvIn(csv); r.code != 0 || strings.Contains(r.stderr, "add up to") {
			t.Errorf("%q: %s", csv, r.stderr)
		}
	}
}
