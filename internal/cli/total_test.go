package cli

import (
	"strings"
	"testing"
)

// A total csv leaves out under the rows is checked against them (t200):
// a total over the cells' sum by one cell, n.v., read as a gap, was
// otherwise found only with a script of one's own.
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

// A total is found by its cell in x's column as well as by its first:
// cloc's last row is 3340,SUM,..., its files counted first, and was drawn
// as the longest bar, unsaid (t221). It is left out, named, and checked.
func TestCSVFindsATotalByXsColumn(t *testing.T) {
	cloc := "files,language,blank,comment,code\n120,Go,900,400,8000\n40,Zig,300,100,2500\n12,Shell,50,30,400\n172,SUM,1250,530,10900\n"
	r := csvIn(cloc, "-x", "language", "-y", "code", "--type", "bar-horizontal")
	o := optionOf(t, r)
	if r.code != 0 || jsonOf(path(t, o, "yAxis", "data")) != `["Go","Zig","Shell"]` ||
		!strings.Contains(r.stderr, "below the data, line 5 (SUM, a total)") || !strings.Contains(r.stderr, "3 rows") {
		t.Errorf("exit %d, %s\n%s", r.code, jsonOf(path(t, o, "yAxis", "data")), r.stderr)
	}
	// Checked against its column as a first column's is.
	r = csvIn(strings.Replace(cloc, "530,10900", "530,10901", 1), "-x", "language", "-y", "code")
	if !strings.Contains(r.stderr, "code: line 5's total, 10,901, is 1 more than its cells add up to, 10,900") {
		t.Errorf("checked: %s", r.stderr)
	}
	// Total in any case, in x, and not a name such as Summary.
	if r := csvIn("n,team,points\n3,red,10\n4,blue,12\n7,Total,22\n", "-x", "team"); strings.Contains(r.stdout, `"Total"`) {
		t.Errorf("Total: %s", r.stdout)
	}
	if r := csvIn("n,team,points\n3,red,10\n4,Summary,12\n", "-x", "team"); !strings.Contains(r.stdout, `"Summary"`) {
		t.Errorf("Summary: %s", r.stdout)
	}
}
