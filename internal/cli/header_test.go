package cli

import (
	"strings"
	"testing"
)

// A header one cell longer or shorter than its rows was passed over as a
// title, and the first row named the columns: January was gone, and its
// numbers were the names (t529). An empty cell at the end is cut, and any
// other is refused with both widths.
func TestCSVReadsAHeaderACellOff(t *testing.T) {
	for _, c := range []struct{ name, csv string }{
		{"a comma at the header's end", "month,sales,cost,\nJan,5,3\nFeb,6,3\nMar,7,3\n"},
		{"a comma at each row's end", "month,sales,cost\nJan,5,3,\nFeb,6,3,\nMar,7,3,\n"},
		{"at most rows' ends", "month,sales,cost\nJan,5,3,\nFeb,6,3\nMar,7,3,\n"},
		{"a blank line under the header", "month,sales,cost,\n\nJan,5,3\nFeb,6,3\nMar,7,3\n"},
		{"under a title", "Sales report\nmonth,sales,cost,\nJan,5,3\nFeb,6,3\nMar,7,3\n"},
	} {
		r := csvIn(c.csv)
		o := optionOf(t, r)
		if x, sales, cost := jsonOf(path(t, o, "xAxis", "data")), jsonOf(path(t, o, "series", 0, "data")), jsonOf(path(t, o, "series", 1, "data")); x != `["Jan","Feb","Mar"]` || sales != "[5,6,7]" || cost != "[3,3,3]" ||
			path(t, o, "series", 0, "name") != "sales" || strings.Contains(r.stderr, "(month)") {
			t.Errorf("%s: %s, %s, %s\n%s", c.name, x, sales, cost, r.stderr)
		}
	}
	for _, c := range []struct{ name, csv, want string }{
		{"R's row names", "month,sales\n1,Jan,120\n2,Feb,95\n3,Mar,130\n", "stdin, line 1 names 2 columns (month, sales), and the rows under it have 3 cells"},
		{"dates under a short header", "who,day\n1,ann,2026-01-05\n2,bob,2026-01-06\n", "stdin, line 1 names 2 columns (who, day), and the rows under it have 3 cells"},
		{"a name too many", "month,sales,cost,tax\nJan,5,3\nFeb,6,3\nMar,7,3\n", "stdin, line 1 names 4 columns (month, sales, cost, tax), and the rows under it have 3 cells"},
	} {
		if r := csvIn(c.csv); r.code != 3 || r.stdout != "" || !strings.Contains(r.stderr, c.want) || !strings.Contains(r.stderr, "in line 1") {
			t.Errorf("%s: exit %d, %s%s", c.name, r.code, r.stdout, r.stderr)
		}
	}
	// A title a cell off from the header under it is still a title.
	for _, c := range []struct{ name, csv string }{
		{"two cells over three", "Report,Q3\nmonth,sales,cost\nJan,5,3\nFeb,6,3\n"},
		{"years for names", "Report,by year\nmonth,2024,2025\nJan,5,3\nFeb,6,3\n"},
		{"a day", "Written,2026-01-05\nmonth,sales,cost\nJan,5,3\nFeb,6,3\n"},
	} {
		r := csvIn(c.csv)
		if x := jsonOf(path(t, optionOf(t, r), "xAxis", "data")); x != `["Jan","Feb"]` || !strings.Contains(r.stderr, "left out above the header, line 1 (") {
			t.Errorf("%s: %s\n%s", c.name, x, r.stderr)
		}
	}
}
