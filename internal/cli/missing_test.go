package cli

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

// sensor is a logger's file: -999 where a reading failed, and 85.0 where
// the humidity sensor wrote its fault.
const sensor = "time,temp,humidity\n2026-03-01T00:00,21,40\n2026-03-01T01:00,-999,41\n2026-03-01T02:00,22,85.0\n2026-03-01T03:00,23,42\n2026-03-01T04:00,-999,-999\n2026-03-01T05:00,22,44\n"

// --missing VALUES reads a logger's fault values as gaps (t289): each
// cell of one of those numbers, in every column but x, compared as a
// number, so 85,0 in a German file is 85.0; a note for each column says
// how many and where, first among the notes, as what may keep the chart
// from the file's numbers; a value found nowhere is said too. The
// option is the one of the file with those cells empty.
func TestCSVReadsAFaultsValuesAsGaps(t *testing.T) {
	r := csvIn(sensor, "--missing", "-999", "--missing", "85.0")
	o := optionOf(t, r)
	if got := jsonOf(path(t, o, "series", 0, "data")); strings.Count(got, "null") != 2 || strings.Contains(got, "-999") {
		t.Errorf("temp: %s", got)
	}
	if got := jsonOf(path(t, o, "series", 1, "data")); strings.Count(got, "null") != 2 || strings.Contains(got, "85") {
		t.Errorf("humidity: %s", got)
	}
	want := "chartshot csv: line of temp, humidity by time (dates, on a time axis), 6 rows\n" +
		"chartshot csv: --missing read 2 cells of temp as gaps: -999 on lines 3 and 6\n" +
		"chartshot csv: --missing read 2 cells of humidity as gaps: -999 on line 6, 85.0 on line 4\n"
	if !strings.HasPrefix(r.stderr, want) {
		t.Errorf("stderr:\n%s\nwant it to begin\n%s", r.stderr, want)
	}
	// The option is the one of the file with those cells empty.
	blank := strings.NewReplacer(",-999", ",", ",85.0", ",").Replace(sensor)
	if same := csvIn(blank); same.stdout != r.stdout {
		t.Errorf("not as the file with the cells empty:\n%s\n%s", r.stdout, same.stdout)
	}

	german := "Zeit;Feuchte\n2026-03-01T00:00;40\n2026-03-01T01:00;85,0\n2026-03-01T02:00;41\n"
	r = csvIn(german, "--missing", "85.0,-9999")
	if got := jsonOf(path(t, optionOf(t, r), "series", 0, "data")); strings.Count(got, "null") != 1 {
		t.Errorf("85,0: %s", got)
	}
	for _, note := range []string{"--missing read 1 cell of Feuchte as a gap: 85.0 on line 3\n", "--missing's -9999 is in no cell but x's\n"} {
		if !strings.Contains(r.stderr, note) {
			t.Errorf("stderr %s\nwant %q", r.stderr, note)
		}
	}
	// x's cells are its places, not readings: a version 85.0 stays.
	if r := csvIn("version,users\n84.0,10\n85.0,12\n86.0,13\n", "--missing", "85.0"); !strings.Contains(r.stderr, "--missing's 85.0 is in no cell but x's") {
		t.Errorf("x: %+v", r)
	}
	if r := csvIn(sensor, "--missing", "n/a"); r.code != exitUsage || !strings.Contains(r.stderr, "--missing takes numbers after commas, the values a logger writes for a fault (--missing -999,85.0), or the rows within two dates, START/END, and was given `n/a`") {
		t.Errorf("n/a: %+v", r)
	}
}

// stuckFile is a reading a minute that changes at every row, but for
// stuck rows of 4.2 from row at.
func stuckFile(rows, at, stuck int) string {
	var b strings.Builder
	b.WriteString("time,temp,door\n")
	start := time.Date(2026, 10, 24, 0, 0, 0, 0, time.UTC)
	for r := range rows {
		temp := fmt.Sprintf("%.1f", 4+float64(r%7)/10)
		if r >= at && r < at+stuck {
			temp = "4.2"
		}
		fmt.Fprintf(&b, "%s,%s,%d\n", start.Add(time.Duration(r)*time.Minute).Format("2006-01-02T15:04:05Z"), temp, r/100%2)
	}
	return b.String()
}

// A run of one number far longer than any other in its column is said,
// with where it is and how to read it as gaps (t497): a sensor stuck at
// 4.2 for 60 minutes was drawn as a reading. A column of long runs
// everywhere, a door's 0 and 1, is not; nor a short file's.
func TestCSVSaysAStuckReading(t *testing.T) {
	r := csvIn(stuckFile(400, 120, 60))
	want := "chartshot csv: temp is 4.2 on 60 rows running, 2026-10-24T02:00:00Z to 2026-10-24T02:59:00Z (lines 122 to 181), where no other number holds for more than 1: " +
		"if its sensor was stuck, --missing temp=2026-10-24T02:00:00Z/2026-10-24T02:59:00Z reads them as gaps\n"
	if !strings.Contains(r.stderr, want) || strings.Contains(r.stderr, "door is") {
		t.Errorf("stuck: %s", r.stderr)
	}
	for name, file := range map[string]string{"none stuck": stuckFile(400, 0, 0), "a short run": stuckFile(400, 120, 6), "a short file": stuckFile(30, 5, 20)} {
		if r := csvIn(file); strings.Contains(r.stderr, "rows running") {
			t.Errorf("%s: %s", name, r.stderr)
		}
	}
}

// --missing START/END reads the rows within two dates as gaps, in every
// column but x or in the one COLUMN= names (t497): a value blanks every
// true 4.2 with the stuck ones. The note it follows from is then not
// said.
func TestMissingReadsAWindowOfDatesAsGaps(t *testing.T) {
	file := stuckFile(400, 120, 60)
	r := csvIn(file, "--missing", "temp=2026-10-24T02:00:00Z/2026-10-24T02:59:00Z")
	if !strings.Contains(r.stderr, "chartshot csv: --missing read 60 rows of temp as gaps, 2026-10-24T02:00:00Z to 2026-10-24T02:59:00Z (lines 122 to 181)\n") || strings.Contains(r.stderr, "rows running") {
		t.Fatalf("one column: %s", r.stderr)
	}
	series := path(t, chartOf(optionOf(t, r)), "series").([]any)
	gaps := func(n int) int {
		count := 0
		for _, item := range series[n].(map[string]any)["data"].([]any) {
			if pair, ok := item.([]any); ok && pair[1] == nil {
				count++
			}
		}
		return count
	}
	if gaps(0) != 60 || gaps(1) != 0 {
		t.Errorf("gaps: temp %d, door %d", gaps(0), gaps(1))
	}
	// Every column, a day whole, and beside a value.
	r = csvIn(file, "--missing", "2026-10-24T02:00/2026-10-24T02:59,-999")
	if !strings.Contains(r.stderr, "--missing read 60 rows of every column as gaps, 2026-10-24T02:00 to 2026-10-24T02:59 (lines 122 to 181)\n") || !strings.Contains(r.stderr, "--missing's -999 is in no cell but x's\n") {
		t.Errorf("every column: %s", r.stderr)
	}
	if r := csvIn(file, "--missing", "2027-01-01/2027-01-02"); !strings.Contains(r.stderr, "--missing's 2027-01-01/2027-01-02 holds no row with a number to read as a gap\n") {
		t.Errorf("no row: %s", r.stderr)
	}
	for arg, want := range map[string]string{
		"2026-10-25/2026-10-24":      "--missing takes a window as START/END, two dates as the file writes them, the first before the second",
		"soon/later":                 "--missing takes numbers after commas",
		"1/later":                    "--missing takes a window as START/END",
		"nope=2026-10-24/2026-10-25": "--missing names `nope`",
	} {
		if r := csvIn(file, "--missing", arg); r.code != 1 || !strings.Contains(r.stderr, want) {
			t.Errorf("%s: %+v", arg, r.stderr)
		}
	}
	if r := csvIn("name,n\na,1\nb,2\n", "--missing", "2026-10-24/2026-10-25"); r.code != 1 || !strings.Contains(r.stderr, "reads the rows within two dates as gaps, and stdin's name holds no dates") {
		t.Errorf("no dates: %s", r.stderr)
	}
}
