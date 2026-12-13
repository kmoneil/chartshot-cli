package cli

import (
	"strings"
	"testing"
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
	if r := csvIn(sensor, "--missing", "n/a"); r.code != exitUsage || !strings.Contains(r.stderr, "--missing takes numbers after commas, the values a logger writes for a fault (--missing -999,85.0), and was given `n/a`") {
		t.Errorf("n/a: %+v", r)
	}
}
