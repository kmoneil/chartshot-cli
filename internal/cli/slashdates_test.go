package cli

import (
	"strings"
	"testing"
)

// Dates written with slashes are read as dates in the order the column's
// own cells settle, and the rows put in date order on a time axis
// (t219): a broker's 11/30/2026, newest first, was drawn as labels in
// the file's order, a rise drawn as a fall.
func TestCSVReadsDatesWrittenWithSlashes(t *testing.T) {
	broker := "Date,Close/Last\n12/02/2026,$87.10\n12/01/2026,$80.00\n11/30/2026,$48.00\n"
	r := csvIn(broker)
	o := optionOf(t, r)
	if path(t, o, "xAxis", "type") != "time" || jsonOf(path(t, o, "series", 0, "data")) != `[[1795996800000,48],[1796083200000,80],[1796169600000,87.1]]` ||
		!strings.Contains(r.stderr, "chartshot csv: Date is read month first, as line 4's 11/30/2026 has no month 30\n") ||
		!strings.Contains(r.stderr, "the rows are drawn in date order") {
		t.Errorf("month first: %s\n%s", jsonOf(path(t, o, "series", 0, "data")), r.stderr)
	}
	r = csvIn("Datum,Umsatz\n30/11/2026,1\n01/12/2026,2\n")
	if o := optionOf(t, r); jsonOf(path(t, o, "series", 0, "data")) != `[[1795996800000,1],[1796083200000,2]]` ||
		!strings.Contains(r.stderr, "Datum is read day first, as line 2's 30/11/2026 has no month 30\n") {
		t.Errorf("day first: %s", r.stderr)
	}
	// No cell says: labels, and how to read them; --dates reads them.
	unsettled := "day,n\n03/04/2026,1\n03/05/2026,2\n"
	r = csvIn(unsettled)
	if o := optionOf(t, r); path(t, o, "xAxis", "type") != "category" ||
		!strings.Contains(r.stderr, "day holds dates with slashes, as line 2's 03/04/2026, and no cell says whether the month or the day comes first: "+
			"csv reads them as labels; --dates month-first reads them as the US writes them, --dates day-first as most of Europe does\n") {
		t.Errorf("unsettled: %s", r.stderr)
	}
	for order, want := range map[string]string{"month-first": `[[1772582400000,1],[1772668800000,2]]`, "day-first": `[[1775174400000,1],[1777766400000,2]]`} {
		r = csvIn(unsettled, "--dates", order)
		if o := optionOf(t, r); jsonOf(path(t, o, "series", 0, "data")) != want || !strings.Contains(r.stderr, "day is read "+strings.ReplaceAll(order, "-", " ")+" (--dates)\n") {
			t.Errorf("--dates %s: %s\n%s", order, jsonOf(path(t, o, "series", 0, "data")), r.stderr)
		}
	}
	// --dates against what a cell says is refused; a column both ways
	// round, or with a cell no date, stays labels, and is said.
	if r := csvIn(broker, "--dates", "day-first"); r.code != 1 || !strings.Contains(r.stderr, "--dates day-first, and Date's line 4 holds 11/30/2026, which has no month 30: its dates are month first") {
		t.Errorf("against the cells: exit %d, %s", r.code, r.stderr)
	}
	if r := csvIn("d,n\n30/11/2026,1\n11/30/2026,2\n"); !strings.Contains(r.stderr, "d holds dates with slashes both ways round, line 2's 30/11/2026 and line 3's 11/30/2026: csv reads it as labels") {
		t.Errorf("both ways: %s", r.stderr)
	}
	if r := csvIn("d,n\n11/30/2026,1\n02/30/2026,2\n"); !strings.Contains(r.stderr, "d holds dates with slashes, and line 3's 02/30/2026 is no date read month first: csv reads them as labels") {
		t.Errorf("no date: %s", r.stderr)
	}
	if r := csvIn(broker, "--dates", "ymd"); r.code != 1 || !strings.Contains(r.stderr, "--dates takes month-first (11/30/2026) or day-first (30/11/2026), and was given `ymd`") {
		t.Errorf("--dates ymd: exit %d, %s", r.code, r.stderr)
	}
	// A time of day after the date, by the clock of twelve hours too.
	r = csvIn("at,n\n11/30/2026 4:05 PM,1\n11/30/2026 9:00 AM,2\n12/01/2026 12:30 AM,3\n")
	if o := optionOf(t, r); jsonOf(path(t, o, "series", 0, "data")) != `[[1796029200000,2],[1796054700000,1],[1796085000000,3]]` {
		t.Errorf("times: %s\n%s", jsonOf(path(t, o, "series", 0, "data")), r.stderr)
	}
	// --mark finds a date written as the column is, and a band of two.
	for _, mark := range []string{"12/01/2026=Earnings", "11/30/2026/12/01/2026=Quiet"} {
		r = csvIn(broker, "--mark", mark)
		if r.code != 0 || !strings.Contains(r.stdout, `"xAxis": 1796083200000`) {
			t.Errorf("--mark %s: exit %d\n%s\n%s", mark, r.code, r.stdout, r.stderr)
		}
	}
	// --columns reads the column as a chart does.
	r = csvIn(broker, "--columns")
	if !strings.Contains(r.stdout, "Date        dates: 2026-11-30 to 2026-12-02, 3 dates") || !strings.Contains(r.stderr, "Date is read month first") {
		t.Errorf("--columns:\n%s%s", r.stdout, r.stderr)
	}
}
