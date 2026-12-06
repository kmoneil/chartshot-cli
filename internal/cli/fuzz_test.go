package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"math"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"
)

// csv on any bytes, with any of its options: an option or an error, never
// a panic. Done, stdout is one JSON object with series in it; refused, it
// is empty and stderr says why; with --json, one line that says the exit.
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
		f.Add([]byte(s), uint16(0), "", "", "")
		f.Add([]byte(s), uint16(0b1_0001_1001), "", "", "A title")
		f.Add([]byte(s), uint16(0b10_0000_0000_0000), "", "", "")
		f.Add([]byte(s), uint16(1<<14), "", "", "Region")
	}
	f.Fuzz(func(t *testing.T, data []byte, opts uint16, x, y, title string) {
		var args []string
		if kind := int(opts & 7); kind > 0 {
			args = append(args, "--type", csvTypes[kind-1])
		}
		if opts&8 != 0 {
			args = append(args, "--split")
		}
		if every := int(opts>>4) & 7; every > 0 && every <= len(periods) {
			args = append(args, "--every", periods[every-1])
		}
		if opts&(1<<7) != 0 {
			args = append(args, "--mean")
		}
		asJSON := opts&(1<<8) != 0
		if asJSON {
			args = append(args, "--json")
		}
		if opts&(1<<9) != 0 {
			args = append(args, "-x", x)
		}
		if opts&(1<<10) != 0 {
			args = append(args, "-y", y)
		}
		if opts&(1<<11) != 0 {
			args = append(args, "--title", title)
		}
		if opts&(1<<14) != 0 {
			// The title's string, so -x and --by may name two columns.
			args = append(args, "--by", title)
		}
		if mark := int(opts>>12) & 3; mark > 0 {
			args = append(args, "--decimal", []string{"comma", "point", "dot"}[mark-1])
		}
		var out, errb bytes.Buffer
		code := run(context.Background(), append([]string{"csv", "-"}, args...), Env{
			Stdin: bytes.NewReader(data), Stdout: &out, Stderr: &errb,
			Getenv: func(string) string { return "" },
		}, table)
		stdout, stderr := out.String(), errb.String()
		// 4 is done, with warnings: the option on stdout, as for 0.
		done := code == exitOK || code == 4
		if !done && code != exitUsage && code != 3 {
			t.Fatalf("csv %q: exit %d\n%s", args, code, stderr)
		}
		if asJSON {
			var o struct {
				Exit   int             `json:"exit"`
				Option json.RawMessage `json:"option"`
			}
			if err := json.Unmarshal([]byte(stdout), &o); err != nil || strings.Count(stdout, "\n") != 1 || stderr != "" {
				t.Fatalf("csv %q --json: %v\nstdout %q\nstderr %q", args, err, stdout, stderr)
			}
			if o.Exit != code || done != (len(o.Option) > 0) {
				t.Errorf("csv %q --json: exit %d in the object, %d out, option %d bytes", args, o.Exit, code, len(o.Option))
			}
			return
		}
		if !done {
			if stdout != "" || stderr == "" {
				t.Errorf("csv %q refused (exit %d), and stdout %q, stderr %q", args, code, stdout, stderr)
			}
			return
		}
		var option struct {
			Series []json.RawMessage `json:"series"`
		}
		if err := json.Unmarshal([]byte(stdout), &option); err != nil || len(option.Series) == 0 {
			t.Fatalf("csv %q printed no option with series: %v\n%s", args, err, stdout)
		}
		if !utf8.ValidString(stderr) || !strings.HasPrefix(stderr, map[bool]string{false: "chartshot csv: ", true: "warning "}[code == 4]) {
			t.Errorf("csv %q: stderr %q", args, stderr)
		}
	})
}

// A cell is a number, a gap, or neither, with either decimal mark; never
// a number that is not finite; and whatever strconv reads as a finite
// decimal number, cell with a point reads alike. (A hexadecimal float,
// which strconv reads, is not a number a spreadsheet writes.)
func FuzzCell(f *testing.F) {
	for _, s := range []string{"12", " -3.5 ", "12,500", "1,2", "45%", "NA", "null", "NaN", "inf", "1e400", "0x1p-2", "", "%",
		"1.234,5", "1 234,5", "1'234.5", "$1,234.50", "(12)", "12-", "−3,5", "1,23,456.78", "#DIV/0!", "1,5E+03", "€ -5", "."} {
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
		if strings.ContainsAny(s, "xX") {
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
