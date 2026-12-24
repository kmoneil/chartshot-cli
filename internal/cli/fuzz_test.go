package cli

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"maps"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

// csv on any bytes, with any of its options: an option or an error, never
// a panic. Done, stdout is one JSON object with series in it; refused, it
// is empty and stderr says why; with --json, one line that says the exit.
// And what it draws is the file's: each x one column's, and the rows left
// out around the table said to be, whatever the flags.
func FuzzCSV(f *testing.F) {
	for _, s := range []string{
		signupsCSV,
		"date,visits,signups\n2026-01-01,2100,84\n2026-01-02,,96\n2026-01-03,2300,\n",
		"x;a;b\nP;\"12,500\";45%\nQ;NA;null\nR;-3.5;N/A\n",
		"height\tweight\n161\t51\n170\t63\n",
		"time,load\n2026-03-02 08:00,1\n2026-03-02 09:00,2\n2026-03-03T10:00:00+01:00,3\n",
		"\xef\xbb\xbfsource,share\nSearch,48\nDirect,22\n",
		"a,b\n\"x\"y,1\n", "", "a\n", "month,free\nJan,1\nFeb,2,3\n",
		"Monat;Umsatz;Kosten\n03.2026;1.234,50 €;(12)\n04.2026;12.500;#DIV/0!\n05.2026;-;1,5\n",
		// Found by FuzzCSV: a column left out exits 4, done with warnings,
		// since t69; the target allowed only 0, 1 and 3.
		",,0\n,0,",
		"Title\nStand: 1.12.;;\nMonat;Nord;Süd\n2026-01;1;2\n;;\nSumme;1;2\nQuelle: x\n",
		"Monat;Region;Umsatz\n2026-01;Nord;1,5\n2026-01;Süd;2\n2026-02;Nord;n.v.\n",
	} {
		f.Add([]byte(s), uint32(0), "", "", "")
		f.Add([]byte(s), uint32(0b1_0001_1001), "", "", "A title")
		f.Add([]byte(s), uint32(0b10_0000_0000_0000), "", "", "")
		f.Add([]byte(s), uint32(1<<14), "", "", "Region")
	}
	// --by over a name left empty, as bars of labels and as a line of
	// dates: a later name's value went in among the x labels (t90).
	f.Add([]byte("quarter,region,sales\nQ1,Nord,1\nQ1,Sud,2\nQ2,,3\nQ2,Ost,4\nQ3,Nord,5\nQ3,Sud,6\n"), uint32(1<<14|2), "", "", "region")
	f.Add([]byte("month,region,sales\n2026-01,Nord,1\n2026-01,Sud,2\n2026-02,,3\n2026-02,Ost,4\n2026-03,Nord,5\n2026-03,Sud,6\n"), uint32(1<<14), "", "", "region")
	// A title of a control character: text quotes it, --json keeps it, so
	// the note is compared asked the same way (found by FuzzCSV, t101).
	f.Add([]byte("\x1c\n0,,0\n,0,"), uint32(99), "0", "0", "0")
	// The quarter of a date in the year 0000 is Q1 0, and its week starts
	// on -0001-12-27 (found by FuzzCSV, t101).
	f.Add([]byte("0,,0\n0000-01,0,"), uint32(65), "0", "0", "0")
	f.Add([]byte("0,0,\n0000-01,0,"), uint32(34), "0", "0", "0")
	// And its month is Jan 0000, as a date writes the year (found by
	// FuzzCSV, t142).
	f.Add([]byte(",0,0\n2026,,\n2026,,\n0000-01,0,"), uint32(53), "0", "", "")
	// A file in Windows-1252, read as that (t143): a name, and a German
	// export's euro sign.
	f.Add([]byte("city,n\nRoma,1\nCitt\xe0,2\n"), uint32(0), "", "", "")
	f.Add([]byte("Monat;Region;Umsatz\n2026-01;S\xfcd;1.234,50 \x80\n2026-02;Nord;2.000,00 \x80\n"), uint32(1<<14), "", "", "Region")
	// UTF-16 under its mark, either way round.
	f.Add([]byte("\xff\xfec\x00,\x00n\x00\n\x00\xe0\x00,\x001\x00\n\x00b\x00,\x002\x00\n\x00"), uint32(0), "", "", "")
	f.Add([]byte("\xfe\xff\x00c\x00,\x00n\x00\n\x00\xe0\x00,\x001\x00\n\x00b\x00,\x002\x00\n"), uint32(0), "", "", "")
	// --mark (t144): lines and bands at dates and at names, in panels,
	// over periods, and beside a target's line.
	f.Add([]byte("week,a,b\n2026-01-05,1,2\n2026-01-12,3,4\n2026-01-19,5,6\n"), uint32(1<<22), "", "", "2026-01-12=v1.0,2026-01-05/2026-01-19=out")
	f.Add([]byte("week,a,b\n2026-01-05,1,2\n2026-01-12,3,4\n2026-01-19,5,6\n"), uint32(1<<22|1<<3), "", "", "2025-12-01/2026-01-12=cut,2026-01-19=last")
	f.Add([]byte("week,a,b\n2026-01-05,1,2\n2026-02-12,3,4\n2026-03-19,5,6\n"), uint32(1<<22|3<<4), "", "", "2026-02=feb")
	f.Add([]byte("m,n\nJan,1\nFeb,2\nMar,3\n"), uint32(1<<22), "", "", "Feb=x,Jan/Mar=y")
	f.Add([]byte("m,n\nJan,1\nFeb,2\nJan,3\n"), uint32(1<<22|2), "", "", "jan/Feb")
	// Found 2026-12-09: a band over a file of one date was cut to no
	// width, and drawn.
	f.Add([]byte(",0,0\n2026,0,0"), uint32(4194312), "", "", "1000/2027")
	// Found 2026-12-09: --split's note said a unit that is not UTF-8 as
	// it was given (t145).
	f.Add([]byte(",,0,0\n,,,0\n,0,0,"), uint32(984074), "\x90", "", "")
	// A file's own months under horizontal bars and on a pie, where they
	// are labels by name (t142).
	f.Add([]byte("month,n\n2026-01,1\n2026-02,2\n2026-03,3\n"), uint32(5), "", "", "")
	f.Add([]byte("month,n\n2025-12,1\n2026-01,2\n"), uint32(7), "", "", "")
	// --labels, --slide, --highlight and --unit (t139), on bars of one
	// series, on lines, and on a German export.
	f.Add([]byte(signupsCSV), uint32(1<<16|1<<17|1<<18|1<<10|2), "ms", "Feb", "")
	f.Add([]byte(signupsCSV), uint32(1<<16|1<<17|1<<18|1<<19|1<<10), "ms", "pro", "")
	f.Add([]byte("Monat;Ausgaben;Plan\n2026-01;48.200 €;55.000 €\n2026-02;57.300 €;55.000 €\n"), uint32(1<<16|1<<17|1<<11), "", "", "Spend")
	// --ranges and --share (t135): counted, by a second column, stacked.
	f.Add([]byte("years,role,score\n0,a,4\n2,b,5\n7,a,6\n12,b,9\n,a,3\n"), uint32(1<<15|1<<20|1<<21), "3,6,11", "", "")
	f.Add([]byte("years,role,score\n0,a,4\n2,b,5\n7,a,6\n12,b,9\n2.5,a,3\n"), uint32(1<<15|1<<20|1<<21|1<<14|3), "1,2.5", "", "role")
	f.Add([]byte("years,role,score\n0,a,4\n2,b,5\n7,a,6\n12,b,9\n"), uint32(1<<7|1<<21|1<<10|1<<16), "-1,3", "score", "")
	// A file of tabs whose first column has no name and nothing in it.
	f.Add([]byte("\t0\n\t0"), uint32(8192), "0", "0", "0")
	// A plan, drawn with no --type; and one with a blank end (t515).
	f.Add([]byte(plan), uint32(0), "", "", "")
	f.Add([]byte("start,end,task\n2026-01-05,,A\n2026-01-19,2026-02-09,B\n"), uint32(1<<16), "", "", "")
	f.Add([]byte("page,before,after\n/docs,$420,$120\n/home,$1380,$180\n"), uint32(1<<23|1<<16), "", "", "")
	// A mark on panels along numbers (t482).
	f.Add([]byte(",0,0\n0,,0\n0,0,"), uint32(4194425), "", "", "0")
	f.Fuzz(func(t *testing.T, data []byte, opts uint32, x, y, title string) {
		args := fuzzCSVArgs(opts, map[string]string{"x": x, "y": y, "title": title})
		asJSON := opts&(1<<8) != 0
		code, option, notes := fuzzCSVRun(t, data, args, asJSON)
		if code != exitOK && code != 4 {
			return
		}
		cols, dates, records := csvCells(data)
		if cols == nil {
			t.Fatalf("csv %q drew a file encoding/csv does not read", args)
		}
		// Every x label is one column's cell, as the file has it trimmed,
		// or the name of the month of one of its dates (t142), and every
		// x on a time axis one column's date; under --every, a
		// label may be a period's, and a time a period's start. --by
		// once wrote a value in among them (t90).
		labels, times := xValues(t, option)
		fuzzSpans(t, args, option, dates)
		if slices.ContainsFunc(notes, func(n string) bool { return strings.Contains(n, "cut short") }) {
			// A name cut short, a range's or a horizontal bar's, is no cell.
			labels = slices.DeleteFunc(labels, func(l string) bool { return strings.HasSuffix(l, "…") })
		}
		fuzzMarks(t, args, option, labels, times)
		if n := int(opts>>4) & 7; n > 0 && n <= len(periods) {
			labels = slices.DeleteFunc(labels, periodLabel.MatchString)
			times = nil
		}
		if opts&(1<<21) != 0 {
			labels = slices.DeleteFunc(labels, rangeLabel.MatchString)
		}
		if !oneColumnHolds(cols, labels) {
			t.Errorf("csv %q: x labels %q are not one column's cells", args, labels)
		}
		if !oneColumnHolds(dates, times) {
			t.Errorf("csv %q: the times on x %v are not one column's dates", args, times)
		}
		// A row filled before the first of two cells is above the header,
		// and said to be, whatever the flags (t92).
		around := aroundOf(notes)
		if aboveHeader(records) && !strings.HasPrefix(around, "left out above the header, ") {
			t.Errorf("csv %q: a row above the header, and the note %q", args, around)
		}
		// Asked as the run was, in text or --json: text quotes a control
		// character, which --json keeps.
		var plain []string
		if opts&(1<<9) != 0 {
			plain = []string{"-x", x}
		}
		if asJSON {
			plain = append(plain, "--json")
		}
		if c, _, n := fuzzCSVRun(t, data, plain, asJSON); (c == exitOK || c == 4) && aroundOf(n) != around {
			t.Errorf("csv %q says %q of the rows around the table, and csv %q says %q", args, around, plain, aroundOf(n))
		}
	})
}

// fuzzSpans checks a range (t515): its starts along a time axis are one
// column's dates, and its ends one's.
func fuzzSpans(t *testing.T, args []string, option []byte, dates []map[float64]bool) {
	t.Helper()
	var o struct {
		XAxis  json.RawMessage
		Series []struct {
			Type string
			Data [][2]*float64
		}
	}
	if json.Unmarshal(option, &o) != nil || len(o.Series) != 1 || o.Series[0].Type != rangeKind {
		return
	}
	if xs := axesOf(t, o.XAxis); len(xs) != 1 || xs[0].Type != "time" {
		return
	}
	for end := range 2 {
		var at []float64
		for _, pair := range o.Series[0].Data {
			if pair[end] != nil {
				at = append(at, *pair[end])
			}
		}
		if !oneColumnHolds(dates, at) {
			t.Errorf("csv %q: a range's ends %v are not one column's dates", args, at)
		}
	}
}

// fuzzMarks checks --mark's marks in option (t144): each stands at a
// name its x axis has, or at a time among those of its series, and a
// band ends past its start. A line with no place along x is --target's,
// at a number.
func fuzzMarks(t *testing.T, args []string, option []byte, labels []string, times []float64) {
	t.Helper()
	type place struct {
		XAxis any `json:"xAxis"`
	}
	var o struct {
		XAxis  json.RawMessage
		Series []struct {
			Data     []json.RawMessage
			MarkLine struct{ Data []place }   `json:"markLine"`
			MarkArea struct{ Data [][]place } `json:"markArea"`
		} `json:"series"`
	}
	if err := json.Unmarshal(option, &o); err != nil {
		t.Fatalf("csv %q: its marks: %v\n%s", args, err, option)
	}
	// On an axis of numbers, the places are the numbers of its points, in
	// one plot and in panels (t482).
	if xs := axesOf(t, o.XAxis); len(xs) > 0 && (xs[0].Type == "value" || xs[0].Type == "log") {
		for _, s := range o.Series {
			for _, item := range s.Data {
				var point []any
				if json.Unmarshal(item, &point) == nil && len(point) == 2 {
					if x, ok := point[0].(float64); ok {
						times = append(slices.Clone(times), x)
					}
				}
			}
		}
	}
	first, last := 0.0, -1.0
	if len(times) > 0 {
		first, last = slices.Min(times), slices.Max(times)
	}
	// An axis of time ends at its last date (a panel's says so), or runs
	// on to a mark in its last period, a year at most (t548).
	if xs := axesOf(t, o.XAxis); len(times) > 0 && len(xs) > 0 && xs[0].Type == "time" {
		if end, ok := xs[0].Max.(float64); ok {
			if end < last || end-last >= 366*24*3600*1000 {
				t.Errorf("csv %q: the axis runs on to %v, and its last date is %v", args, end, last)
			}
			last = end
		}
	}
	order := func(x any) (float64, bool) {
		switch x := x.(type) {
		case string:
			at := slices.Index(labels, x)
			return float64(at), at >= 0
		case float64:
			if len(times) == 0 {
				// A name on many rows, by its place (standings).
				return x, x >= 0 && x < float64(len(labels)) && x == math.Trunc(x)
			}
			return x, x >= first && x <= last
		}
		return 0, false
	}
	for _, s := range o.Series {
		for _, line := range s.MarkLine.Data {
			if _, ok := order(line.XAxis); line.XAxis != nil && !ok {
				t.Errorf("csv %q: a line at %v, which is no place along x (%q, %v)", args, line.XAxis, labels, times)
			}
		}
		for _, band := range s.MarkArea.Data {
			if len(band) != 2 {
				t.Fatalf("csv %q: a band of %d ends", args, len(band))
			}
			from, ok := order(band[0].XAxis)
			to, also := order(band[1].XAxis)
			if !ok || !also || to <= from {
				t.Errorf("csv %q: a band from %v to %v, which are not two places along x in order (%q, %v)", args, band[0].XAxis, band[1].XAxis, labels, times)
			}
		}
	}
}

// fuzzCSVFlags is how FuzzCSV's opts picks csv's options, in the order
// they are written: each a field of width bits at shift. A field of
// choices gives its nth for n; one of one bit, its flag, with the fuzzed
// string it takes after it when it takes one. 0 asks for none.
var fuzzCSVFlags = []struct {
	flag         string
	shift, width uint
	choices      []string
	takes        string
}{
	{"--type", 0, 3, csvTypes, ""},
	{"--split", 3, 1, nil, ""},
	{"--every", 4, 3, periods, ""},
	{"--mean", 7, 1, nil, ""},
	{"--json", 8, 1, nil, ""},
	{"-x", 9, 1, nil, "x"},
	{"-y", 10, 1, nil, "y"},
	{"--title", 11, 1, nil, "title"},
	// The title's string, so -x and --by may name two columns.
	{"--by", 14, 1, nil, "title"},
	{"--decimal", 12, 2, []string{"comma", "point", "dot"}, ""},
	{"--count", 15, 1, nil, ""},
	{"--labels", 16, 1, nil, ""},
	{"--slide", 17, 1, nil, ""},
	// The -y string, so --highlight may name a series drawn, and the
	// -x string for a unit.
	{"--highlight", 18, 1, nil, "y"},
	{"--unit", 19, 1, nil, "x"},
	// --ranges takes the -x string, which seeds give as numbers (t135).
	{"--share", 20, 1, nil, ""},
	{"--ranges", 21, 1, nil, "x"},
	// --mark takes the title's string, which seeds give as marks (t144).
	{"--mark", 22, 1, nil, "title"},
	// The last --type given wins, and the first's field has no room for
	// this one (t515).
	{"--type", 23, 1, []string{rangeKind}, ""},
}

// rangeLabel is a label --ranges writes: 0–2, 11+, under 3, 1 to 5, 5
// and over, 10,000–49,999, or 3 for a range of one whole number.
var rangeLabel = regexp.MustCompile(`^(under )?-?[\d.,]+(–-?[\d.,]+|\+| to -?[\d.,]+| and over)?$`)

// fuzzCSVArgs is csv's options as opts picks them, named the fuzzed
// strings by name.
func fuzzCSVArgs(opts uint32, named map[string]string) []string {
	var args []string
	for _, f := range fuzzCSVFlags {
		n := int(opts>>f.shift) & (1<<f.width - 1)
		switch {
		case n == 0:
		case f.choices != nil:
			if n <= len(f.choices) {
				args = append(args, f.flag, f.choices[n-1])
			}
		case f.takes != "":
			args = append(args, f.flag, named[f.takes])
		default:
			args = append(args, f.flag)
		}
	}
	return args
}

// fuzzCSVRun runs `csv -` on data with args, and checks what any run
// says: exit 0, 1, 3 or 4; done (0, or 4 with warnings), one JSON object
// with series on stdout, and its notes on stderr or in --json's object;
// refused, nothing on stdout and why on stderr; with --json, one line
// that says the exit. It returns the exit, and when done the option and
// its notes.
func fuzzCSVRun(t *testing.T, data []byte, args []string, asJSON bool) (code int, option []byte, notes []string) {
	t.Helper()
	var out, errb bytes.Buffer
	code = run(context.Background(), append([]string{"csv", "-"}, args...), Env{
		Stdin: bytes.NewReader(data), Stdout: &out, Stderr: &errb,
		Getenv: func(string) string { return "" },
	}, table)
	stdout, stderr := out.String(), errb.String()
	done := code == exitOK || code == 4
	if !done && code != exitUsage && code != 3 {
		t.Fatalf("csv %q: exit %d\n%s", args, code, stderr)
	}
	if asJSON {
		var o struct {
			Exit   int             `json:"exit"`
			Option json.RawMessage `json:"option"`
			Notes  []string        `json:"notes"`
		}
		if err := json.Unmarshal([]byte(stdout), &o); err != nil || strings.Count(stdout, "\n") != 1 || stderr != "" {
			t.Fatalf("csv %q --json: %v\nstdout %q\nstderr %q", args, err, stdout, stderr)
		}
		if o.Exit != code || done != (len(o.Option) > 0) {
			t.Errorf("csv %q --json: exit %d in the object, %d out, option %d bytes", args, o.Exit, code, len(o.Option))
		}
		option, notes = o.Option, o.Notes
	} else {
		if !done {
			if stdout != "" || stderr == "" {
				t.Errorf("csv %q refused (exit %d), and stdout %q, stderr %q", args, code, stdout, stderr)
			}
			return code, nil, nil
		}
		if !utf8.ValidString(stderr) || !strings.HasPrefix(stderr, map[bool]string{false: "chartshot csv: ", true: "warning "}[code == 4]) {
			t.Errorf("csv %q: stderr %q", args, stderr)
		}
		for line := range strings.Lines(stderr) {
			if note, ok := strings.CutPrefix(line, "chartshot csv: "); ok {
				notes = append(notes, strings.TrimSuffix(note, "\n"))
			}
		}
		option = []byte(stdout)
		// --slide's file is the server's body, its size beside the option
		// (t136).
		var body struct {
			Option json.RawMessage `json:"option"`
		}
		if json.Unmarshal(option, &body) == nil && body.Option != nil {
			option = body.Option
		}
	}
	if !done {
		return code, nil, nil
	}
	var o struct {
		Series []json.RawMessage `json:"series"`
	}
	if err := json.Unmarshal(option, &o); err != nil || len(o.Series) == 0 {
		t.Fatalf("csv %q printed no option with series: %v\n%s", args, err, option)
	}
	return code, option, notes
}

// csvCells is data read as csv reads it, with encoding/csv: each record,
// and each column's cells, trimmed, as a set, and the dates among them
// in milliseconds. nil when it does not read.
func csvCells(data []byte) (cols []map[string]bool, dates []map[float64]bool, records [][]string) {
	// A file that is not UTF-8 is read as UTF-16 by its mark or as
	// Windows-1252 (t143), and what is drawn is that text's cells.
	if text, _, bad := csvText(data, "stdin"); bad == nil {
		data = text
	}
	r := csv.NewReader(bytes.NewReader(data))
	r.Comma, _ = delimiter(data)
	// A tab that divides cells is not white space before one, as csv reads
	// it: an empty first cell was trimmed away with its tab.
	r.TrimLeadingSpace = r.Comma != '\t'
	r.FieldsPerRecord = -1
	records, err := r.ReadAll()
	if err != nil {
		return nil, nil, nil
	}
	for _, record := range records {
		leadingTrimmed(record)
		for c, cell := range record {
			if c == len(cols) {
				cols, dates = append(cols, map[string]bool{}), append(dates, map[float64]bool{})
			}
			cols[c][strings.TrimSpace(cell)] = true
			if ms, ok := whenIn(cell, time.UTC); ok {
				dates[c][float64(ms)] = true
				// Its month by name, as a label is written where the
				// column's dates are months (csvPlot.xNames).
				at := time.UnixMilli(ms).UTC()
				cols[c][monthLabel(at, "", false)], cols[c][monthLabel(at, "", true)] = true, true
			}
		}
	}
	return cols, dates, records
}

// periodLabel is an x label --every writes (periodX): a month, with its
// year when the periods span two; a quarter, its year as %d writes it
// (Q1 0 for the year 0000 a date can be); a year; a first day; an hour, with
// its zone off UTC. A week of the year 0000 can start in the year before it, -0001.
var periodLabel = regexp.MustCompile(`^(?:(?:Jan|Feb|Mar|Apr|May|Jun|Jul|Aug|Sep|Oct|Nov|Dec)(?: -?\d{4})?|Q[1-4] -?\d+|-?\d{4}(?:-\d{2}-\d{2}(?:T\d{2}:\d{2}(?::\d{2}[-+]\d{2}:\d{2})?)?)?)$`)

// oneColumnHolds is whether one column holds every x.
func oneColumnHolds[X comparable](cols []map[X]bool, xs []X) bool {
	return len(xs) == 0 || slices.ContainsFunc(cols, func(col map[X]bool) bool {
		return !slices.ContainsFunc(xs, func(x X) bool { return !col[x] })
	})
}

// xValues is every x in an option csv wrote: as labels, the data of each
// category axis, x or y, one or a list (--split), and a pie's names; as
// times, the first of each [x, y] point when x is a time axis.
func xValues(t *testing.T, option []byte) (labels []string, times []float64) {
	t.Helper()
	var o struct {
		XAxis, YAxis json.RawMessage
		Series       []struct {
			Type string            `json:"type"`
			Data []json.RawMessage `json:"data"`
		} `json:"series"`
	}
	if err := json.Unmarshal(option, &o); err != nil {
		t.Fatalf("%v\n%s", err, option)
	}
	// dateAt is where a point on a time axis has its date: first, or
	// second where the time axis is up the side (t158).
	timeAxis, dateAt := false, 0
	xs := axesOf(t, o.XAxis)
	for n, a := range slices.Concat(xs, axesOf(t, o.YAxis)) {
		switch a.Type {
		case "category":
			labels = append(labels, a.Data...)
		case "time":
			timeAxis = true
			if n >= len(xs) {
				dateAt = 1
			}
		}
	}
	for _, s := range o.Series {
		if s.Type == rangeKind {
			// Its points are its two ends, of two columns (fuzzSpans).
			continue
		}
		for _, item := range s.Data {
			var x struct{ Name string }
			var point []any
			switch {
			case s.Type == "pie" && json.Unmarshal(item, &x) == nil:
				labels = append(labels, x.Name)
			case s.Type == "pie":
				t.Fatalf("a pie's slice: %s", item)
			case timeAxis && json.Unmarshal(item, &point) == nil && len(point) == 2:
				ms, ok := point[dateAt].(float64)
				if !ok {
					t.Fatalf("a point on a time axis: %s", item)
				}
				times = append(times, ms)
			}
		}
	}
	return labels, times
}

// axis is an axis of an option csv wrote.
type axis struct {
	Type string   `json:"type"`
	Data []string `json:"data"`
	Max  any      `json:"max"`
}

// axesOf is an option's xAxis or yAxis: none, one, or a list of them.
func axesOf(t *testing.T, raw json.RawMessage) []axis {
	t.Helper()
	if len(raw) == 0 {
		return nil
	}
	if !bytes.HasPrefix(raw, []byte("[")) {
		raw = slices.Concat([]byte("["), raw, []byte("]"))
	}
	var axes []axis
	if err := json.Unmarshal(raw, &axes); err != nil {
		t.Fatalf("axes: %v\n%s", err, raw)
	}
	return axes
}

// aboveHeader is whether a record with a cell filled comes before the
// first of two: the header is that one or one after it, so csv left the
// earlier one out.
func aboveHeader(records [][]string) bool {
	h := slices.IndexFunc(records, func(r []string) bool { return filled(r) >= 2 })
	return h > 0 && slices.ContainsFunc(records[:h], func(r []string) bool { return filled(r) > 0 })
}

// aroundOf is the note on the rows csv left out around the table, or "".
func aroundOf(notes []string) string {
	for _, n := range notes {
		if strings.HasPrefix(n, "left out above the header, ") || strings.HasPrefix(n, "left out below the data, ") {
			return n
		}
	}
	return ""
}

// thin on any bytes, with any -n: the option or an error, never a panic
// (a series whose xAxisIndex is below 0 was one, t88). Exit 0, 1 for an
// -n under 4, or 3; done, stdout is one JSON object with the keys and the
// number of series the option has, each note on stderr is thin's, and
// with no note the option is the same JSON; refused, stdout is empty and
// stderr says why.
func FuzzThin(f *testing.F) {
	for _, s := range []string{
		`{"series":[{"type":"line","xAxisIndex":-1,"data":[1,2]}]}`,
		`{"xAxis":{"type":"category"},"yAxis":{},"series":[{"type":"line","xAxisIndex":-2,"data":[` + strings.Repeat("3,1,4,1,5,9,2,6,", 40) + `7]}]}`,
		longLines(300, 2), `{"series":{"type":"line","data":[[1,2],[2,null],[3,4],[4,1],[5,5],[6,0]]}}`,
		`{"dataset":{"source":[["a",1],["b",2]]},"series":[{"type":"line"}]}`,
		`{"xAxis":[{"data":["a","b","c","d","e","f"]}],"series":[{"type":"bar","data":[1,2,3,4,5,6]},{"type":"line","data":[6,5,4,3,2,1]}]}`,
		"[1, 2]", "{}", "", "\xef\xbb\xbf{\"series\":[]}", `{"a":1,"a":2}`,
	} {
		for _, n := range []uint8{0, 3, 4, 50} {
			f.Add([]byte(s), n)
		}
	}
	f.Fuzz(func(t *testing.T, option []byte, n uint8) {
		args := []string{"thin", "-"}
		if n > 0 {
			args = append(args, "-n", strconv.Itoa(int(n)))
		}
		var out, errb bytes.Buffer
		code := run(context.Background(), args, Env{
			Stdin: bytes.NewReader(option), Stdout: &out, Stderr: &errb,
			Getenv: func(string) string { return "" },
		}, table)
		stdout, stderr := out.String(), errb.String()
		switch {
		case n > 0 && n < minThin && code != exitUsage:
			t.Fatalf("thin -n %d: exit %d, not a usage error\n%s", n, code, stderr)
		case code != exitOK:
			if (code != exitUsage && code != 3) || stdout != "" || stderr == "" {
				t.Fatalf("thin %q: exit %d, stdout %q, stderr %q", args, code, stdout, stderr)
			}
			return
		}
		option = bytes.TrimPrefix(option, []byte("\xef\xbb\xbf"))
		var in, got map[string]json.RawMessage
		if err := json.Unmarshal(option, &in); err != nil {
			t.Fatalf("thin took %q, which is no JSON object: %v", option, err)
		}
		if err := json.Unmarshal([]byte(stdout), &got); err != nil {
			t.Fatalf("thin %q printed no JSON object: %v\n%s", args, err, stdout)
		}
		if k, l := slices.Sorted(maps.Keys(in)), slices.Sorted(maps.Keys(got)); !slices.Equal(k, l) {
			t.Errorf("thin %q: the option's keys %q, and %q out", args, k, l)
		}
		if a, b := seriesCount(in["series"]), seriesCount(got["series"]); a != b {
			t.Errorf("thin %q: %d series in, %d out", args, a, b)
		}
		for line := range strings.Lines(stderr) {
			if !strings.HasPrefix(line, "chartshot thin: ") {
				t.Errorf("thin %q: stderr %q", args, stderr)
			}
		}
		if stderr == "" && !sameJSON(option, []byte(stdout)) {
			t.Errorf("thin %q said nothing, and changed the option:\n%s\n%s", args, option, stdout)
		}
	})
}

// seriesCount is how many series an option's series holds: a list's
// length, or one for an object.
func seriesCount(raw json.RawMessage) int {
	var list []json.RawMessage
	switch {
	case json.Unmarshal(raw, &list) == nil:
		return len(list)
	case bytes.HasPrefix(bytes.TrimSpace(raw), []byte("{")):
		return 1
	}
	return 0
}

// sameJSON is whether a and b are the same JSON value.
func sameJSON(a, b []byte) bool {
	var x, y any
	return json.Unmarshal(a, &x) == nil && json.Unmarshal(b, &y) == nil && reflect.DeepEqual(x, y)
}

// A cell is a number, a gap, or neither, with either decimal mark; never
// a number that is not finite; and whatever strconv reads as a finite
// decimal number, cell with a point reads alike. (A hexadecimal float,
// which strconv reads, is not a number a spreadsheet writes, and nor is
// one with Go's underscores between its digits, 0_0 or 1_000: text.)
func FuzzCell(f *testing.F) {
	for _, s := range []string{"12", " -3.5 ", "12,500", "1,2", "45%", "NA", "null", "NaN", "inf", "1e400", "0x1p-2", "", "%",
		"1.234,5", "1 234,5", "1'234.5", "$1,234.50", "(12)", "12-", "−3,5", "1,23,456.78", "#DIV/0!", "1,5E+03", "€ -5", ".", "0_0", "1_000", "0_1e2"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		for _, mark := range []rune{'.', ','} {
			v, gap, ok := cell(s, mark)
			switch {
			case gap && (!ok || v != 0):
				t.Errorf("cell(%q, %q): a gap, with ok %v and value %v", s, mark, ok, v)
			case ok && (math.IsNaN(v) || math.IsInf(v, 0)):
				t.Errorf("cell(%q, %q) = %v", s, mark, v)
			}
		}
		if strings.ContainsAny(s, "xX_") {
			return
		}
		v, gap, ok := cell(s, '.')
		if want, err := strconv.ParseFloat(strings.TrimSpace(s), 64); err == nil && !math.IsNaN(want) && !math.IsInf(want, 0) {
			if !ok || gap || v != want {
				t.Errorf("cell(%q, '.') = %v, gap %v, ok %v; strconv reads %v", s, v, gap, ok, want)
			}
		}
	})
}

// A syntax error's place is in the option: a line it has, and a column
// from 1 to one past that line's end.
func FuzzPlace(f *testing.F) {
	// 뻿, ﺿ and U+81CF3: what the first campaign found under Go 1.27; the
	// escape cut inside a character, what fuzzing here found after it.
	for _, s := range []string{`{"a": }`, "{\n  \"a\": 1,\n}", `[1, 2`, "\xef\xbb\xbf{}", "{\"é\": x}", "\n\n\n{", "뻿", "ﺿ", "\U00081cf3", `{"a": é}`, "\"\\u0\U00093bd1", `"\u0x"`} {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		var v any
		var se *json.SyntaxError
		if err := json.Unmarshal(data, &v); !errors.As(err, &se) {
			return
		}
		line, col := place(data, se)
		lines := bytes.Split(data, []byte("\n"))
		if line < 1 || line > len(lines) || col < 1 || col > utf8.RuneCount(lines[line-1])+1 {
			t.Errorf("place(%q) at offset %d: line %d, column %d", data, se.Offset, line, col)
		}
	})
}

// The distance between names is an edit distance: none to itself, the
// same either way, at most the longer's length; nearest never panics.
func FuzzNearest(f *testing.F) {
	f.Add("lines", "line", "bar")
	f.Add("", "stacked-bars", "\xff")
	f.Add("ünïcode", "unicode", "ü")
	f.Fuzz(func(t *testing.T, given, a, b string) {
		if d := distance(a, a); d != 0 {
			t.Errorf("distance(%q, itself) = %d", a, d)
		}
		if d, e := distance(a, b), distance(b, a); d != e || d > max(len(a), len(b)) {
			t.Errorf("distance(%q, %q) = %d, the other way %d", a, b, d, e)
		}
		_ = didYouMean(nearest(given, []string{a, b}))
	})
}

// Nothing that is JSON opens as a diagram does, so the hint to name a
// file .mmd is never given for an option; and any bytes are answered.
func FuzzLooksLikeMermaid(f *testing.F) {
	for _, s := range []string{"sequenceDiagram\n", "true", "null ", `{"a":1}`, "---\n", "%%", "-1", "x", "\xff\xfe", "NaN", "flowchart\tLR"} {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		if looksLikeMermaid(data) && json.Valid(data) {
			t.Errorf("%q is JSON, and looks like a diagram", data)
		}
	})
}

// Whatever the bytes, a sankey from them is refused or is one: every
// link between two of its names, not one to itself, of a size above
// nothing, each pair once, and none in a circle.
func FuzzSankey(f *testing.F) {
	f.Add([]byte("from,to,n\nA,B,1\nB,C,2\n"), false)
	f.Add([]byte("a;b;n\nA;B;1,5\nB;A;2\n"), false)
	f.Add([]byte("a,b,n\nA,B,1e308\nA,B,1e308\n"), true)
	f.Add([]byte("a,b,n\n\"A\n\",B,$3\nA,B,(4)\n"), false)
	f.Fuzz(func(t *testing.T, data []byte, title bool) {
		args := []string{"--type", "sankey"}
		if title {
			args = append(args, "--title", "T")
		}
		r := csvIn(string(data), args...)
		switch r.code {
		case 0, 4:
		case 1, 3:
			if r.stdout != "" || r.stderr == "" {
				t.Fatalf("refused, with %q on stdout and %q on stderr", r.stdout, r.stderr)
			}
			return
		default:
			t.Fatalf("exit %d: %q", r.code, r.stderr)
		}
		var o struct {
			Series []struct {
				Data  []struct{ Name string }
				Links []struct {
					Source, Target string
					Value          float64
				}
			}
		}
		if err := json.Unmarshal([]byte(r.stdout), &o); err != nil || len(o.Series) != 1 || len(o.Series[0].Links) == 0 {
			t.Fatalf("not a sankey: %v: %q", err, r.stdout)
		}
		names := map[string]bool{}
		for _, d := range o.Series[0].Data {
			if names[d.Name] || d.Name == "" {
				t.Errorf("the name %q twice, or empty", d.Name)
			}
			names[d.Name] = true
		}
		seen := map[[2]string]bool{}
		var flows []flow
		for _, l := range o.Series[0].Links {
			pair := [2]string{l.Source, l.Target}
			if !names[l.Source] || !names[l.Target] || l.Source == l.Target || !(l.Value > 0) || math.IsInf(l.Value, 0) || seen[pair] {
				t.Errorf("link %+v", l)
			}
			seen[pair] = true
			flows = append(flows, flow{l.Source, l.Target, l.Value})
		}
		if loop := loopIn(flows); loop != nil {
			t.Errorf("a circle: %v", loop)
		}
	})
}

// --over (t132): any object laid over an option csv made, a panel's or
// a sankey's, never panics, and what it writes is one JSON object whose
// series keep csv's numbers.
func FuzzOver(f *testing.F) {
	f.Add([]byte(`{"color":["#111"],"series":[{"name":"PRO","data":[1],"markArea":{"data":[[{"xAxis":"Feb"},{}]]}}]}`), false)
	f.Add([]byte(`{"xAxis":{"data":[1],"axisLabel":{"fontSize":1e400}},"yAxis":[{},{"name":3}],"series":{"links":[]}}`), true)
	f.Add([]byte(`{"series":[null,7,{"name":"x"}],"grid":[1,{"top":"9%"}],"title":"t"}`), true)
	f.Add([]byte(`{"series":[{"data":[{"symbolSize":0}],"type":"scatter","itemStyle":{"color":"#d8312e"},"errorBar":[],"markArea":{"data":[[],[3],{"yAxis":1}]},"markLine":{"data":{"yAxis":4}},"markPoint":{"data":7}}],"visualMap":[{"pieces":[]},4],"calendar":[{"range":1}],"legend":{"data":[{"icon":"rect"},8]},"yAxis":[{"type":"time","min":5,"name":"2026","axisLabel":{"formatter":{"year":"{MMM}"}}}],"graphic":[{"style":[]},9]}`), true)
	f.Add([]byte(`{"series":[{"dAtA":[]}]}`), false)
	// A list where csv's option has no such key (found by FuzzOver).
	f.Add([]byte(`{"":[]}`), false)
	bases := map[bool]obj{}
	for split, args := range map[bool][]string{false: {"--title", "T"}, true: {"--split"}} {
		dec := json.NewDecoder(strings.NewReader(csvIn(signupsCSV, args...).stdout))
		dec.UseNumber()
		v, err := ordered(dec)
		if err != nil {
			f.Fatal(err)
		}
		// A stack of panels comes in a body carrying its height (t265):
		// the option is what is laid over.
		base := v.(obj)
		for _, f := range base {
			if inner, ok := f.v.(obj); ok && f.k == "option" {
				base = inner
			}
		}
		bases[split] = base
	}
	f.Fuzz(func(t *testing.T, data []byte, split bool) {
		if !json.Valid(data) {
			return
		}
		dec := json.NewDecoder(bytes.NewReader(data))
		dec.UseNumber()
		v, err := ordered(dec)
		over, ok := v.(obj)
		if err != nil || !ok {
			return
		}
		// With what the call gives now too, which the file's is left out for.
		one := 1.0
		_, _ = laidOver(bases[split], &overlay{option: over, shown: "f"}, csvAsk{limit: "4", markFrom: "c", bounds: bounds{top: &one}})
		o, _ := laidOver(bases[split], &overlay{option: over, shown: "f"}, csvAsk{})
		text := format(o)
		// As maps: a struct's fields are read in any case, and a file's
		// own "dAtA" was taken for csv's data (found by FuzzOver).
		var got map[string]json.RawMessage
		var series []map[string]any
		if json.Unmarshal([]byte(text), &got) != nil || json.Unmarshal(got["series"], &series) != nil {
			t.Fatalf("not one JSON object of series: %s", text)
		}
		if len(series) < 3 || jsonOf(series[0]["data"]) != `[1210,1342,1503]` {
			t.Errorf("csv's numbers lost: %s", text)
		}
	})
}

// panels on any bytes beside a chart (t258): the figure or a refusal,
// never a panic. Exit 0, 1 for sizes no figure has, or 3; done, stdout
// is one JSON object, the server's body with a size the server draws,
// the chart beside keeps its series and their numbers at its end of the
// figure's, and each line of stderr is panels'; refused, stdout is empty
// and stderr says why.
func FuzzPanels(f *testing.F) {
	beside := filepath.Join(f.TempDir(), "beside.json")
	if err := os.WriteFile(beside, []byte(panelLines), 0o600); err != nil {
		f.Fatal(err)
	}
	for _, s := range []string{
		panelLines, panelPie, panelHeat,
		`{"option": ` + panelPie + `, "width": 9000, "height": 5, "theme": "dark"}`,
		`{"grid": {"left": "NaN%", "right": "Inf%", "top": 1e400, "bottom": -1e308}, "xAxis": {"gridIndex": -5}, "yAxis": [{}, {"gridIndex": 99}], "series": [{"type": "line", "xAxisIndex": -2, "yAxisIndex": 7}]}`,
		`{"series": [{"type": "pie", "radius": ["1e308%", "x"], "center": ["50%"]}, {"type": "gauge", "radius": "-5%"}, {"type": "sunburst"}, {"type": "chord"}]}`,
		`{"title": [{"text": "a\nb\u0000", "left": "center", "top": "middle", "subtext": "s", "textStyle": {"fontSize": -3}}, {"left": "right", "top": "bottom"}], "legend": {"left": "center", "orient": "vertical", "data": [1, {"name": "x"}, null]}}`,
		`{"visualMap": [{"seriesIndex": [-1, 99, "x"], "orient": "horizontal", "left": "center", "text": [3, null]}, {"type": "piecewise", "top": "middle"}], "series": {"type": "heatmap"}}`,
		`{"graphic": {"elements": [{"type": "group", "left": "center", "children": [{"type": "text", "left": "center", "style": {"text": 5}}]}, {"type": "rect", "position": ["a"], "x": "9"}, {"id": 4}, {"id": "footnote"}]}}`,
		`{"dataZoom": [{"type": "inside", "xAxisIndex": [0, "all"]}, {"type": "inside", "yAxisIndex": "none"}], "dataset": [{"fromDatasetIndex": -1}, {"source": 1}], "xAxis": {}, "yAxis": {}, "series": [{"datasetIndex": 1e99}]}`,
		`{"polar": [{"radius": ["10%", 1e9]}, {"center": [1, 2, 3]}], "angleAxis": {"polarIndex": 1}, "radar": {"radius": [1, 2, 3]}, "series": [{"type": "radar", "radarIndex": 1.5}, {"type": "funnel", "left": "center", "width": "50%"}]}`,
		`{"color": ["#111", 5, null], "legend": {}, "series": [{"type": "pie", "data": [1, null, {"name": 7}, {"itemStyle": 3}]}, {"type": "line", "name": "pro", "lineStyle": "x", "itemStyle": []}, {"type": "themeRiver", "data": [[1, 2, "a"], [1], "x"]}, {"type": "graph", "categories": {}}]}`,
		`{"aria": {"label": {"description": 5}}, "backgroundColor": {}, "timeline": null, "series": [null, 7]}`,
		`{"title": "t", "series": []}`, `{"option": [1]}`, `{"option": {"option": {}}}`,
		"[1, 2]", "{}", "", "\xef\xbb\xbf{\"series\":[]}", `{"series":1,"series":[{"type":"pie"}]}`,
	} {
		for _, first := range []bool{true, false} {
			f.Add([]byte(s), first, uint8(0))
		}
	}
	f.Add([]byte(panelHeat), true, uint8(7))
	// What is laid out against the cell: a centred title's lines, a long
	// legend's rows, a grid's outer bounds.
	f.Add([]byte(`{"title": {"text": "a\nb", "subtext": "c\n\nd", "top": "5%", "textStyle": {"fontSize": 1e9}}, "legend": [{"data": ["a", "b", "c"], "width": -4, "left": "200%"}, {"data": ["`+strings.Repeat("long name ", 30)+`", "b"], "itemGap": -50}], "grid": [{"outerBounds": {"left": "NaN%", "top": []}}, {"outerBounds": 7, "outerBoundsMode": 3}, {"containLabel": "yes"}], "xAxis": {}, "yAxis": {}}`), false, uint8(5))
	// A key with a newline in it, named in a note (found by FuzzPanels).
	f.Add([]byte("{\"option\":{\"\\n\":{}}}"), true, uint8(0))
	f.Fuzz(func(t *testing.T, option []byte, first bool, shape uint8) {
		args := []string{"panels", beside, "-"}
		if first {
			args = []string{"panels", "-", beside}
		}
		if shape > 0 {
			args = append(args, "--across", strconv.Itoa(int(shape%3)), "--gap", strconv.Itoa(int(shape/3)), "--title", "T")
		}
		var out, errb bytes.Buffer
		code := run(context.Background(), args, Env{
			Stdin: bytes.NewReader(option), Stdout: &out, Stderr: &errb,
			Getenv: func(string) string { return "" },
		}, table)
		stdout, stderr := out.String(), errb.String()
		if code != exitOK {
			if (code != exitUsage && code != 3) || stdout != "" || stderr == "" {
				t.Fatalf("panels %q of %q: exit %d, stdout %q, stderr %q", args, option, code, stdout, stderr)
			}
			return
		}
		// A series is read as a map: a struct's field takes a key of any
		// case, and "nAme" is no name.
		var got struct {
			Option struct {
				Series []map[string]any `json:"series"`
			} `json:"option"`
			Width  float64 `json:"width"`
			Height float64 `json:"height"`
		}
		if err := json.Unmarshal([]byte(stdout), &got); err != nil {
			t.Fatalf("panels %q of %q printed no body of an option: %v\n%s", args, option, err, stdout)
		}
		if got.Width < 2*minCellWidth || got.Width > maxFigureSide || got.Height < minCellHeight || got.Height > maxFigureSide {
			t.Errorf("panels %q of %q: a figure %v by %v", args, option, got.Width, got.Height)
		}
		series := got.Option.Series
		if first && len(series) >= 2 {
			series = series[len(series)-2:]
		}
		if len(series) < 2 || series[0]["name"] != "pro" || jsonOf(series[0]["data"]) != `[1,2]` || series[1]["name"] != "free" || jsonOf(series[1]["data"]) != `[3,4]` {
			t.Errorf("panels %q of %q: the chart beside lost its series:\n%s", args, option, stdout)
		}
		for line := range strings.Lines(stderr) {
			if !strings.HasPrefix(line, "chartshot panels: ") {
				t.Errorf("panels %q of %q: stderr %q", args, option, stderr)
			}
		}
	})
}
