package cli

import (
	"strings"
	"testing"
	"unicode/utf16"
)

// A file that is not UTF-8 is read as Windows-1252, what Excel on
// Windows writes a CSV in, and a note says so with a cell to check
// (t143): it was refused, and every such export copied first.
func TestCSVReadsAFileThatIsNotUTF8AsWindows1252(t *testing.T) {
	const note = "chartshot csv: stdin is not UTF-8 text, so it is read as Windows-1252, as Excel on Windows writes a CSV: line %s; if that reads wrong, save the file as UTF-8\n"
	said := func(cell string) string { return strings.Replace(note, "%s", cell, 1) }

	r := csvIn("city,n\nRoma,1\nCitt\xe0,2\n")
	if got := jsonOf(path(t, optionOf(t, r), "xAxis", "data")); got != `["Roma","Città"]` || !strings.Contains(r.stderr, said(`3's "Città"`)) {
		t.Errorf("a name: %s\n%s", got, r.stderr)
	}
	// A German export: the euro sign is one byte, and the cell shown is
	// whole, its decimal comma no delimiter in a file of semicolons.
	r = csvIn("Monat;Region;Umsatz\n2026-01;S\xfcd;1.234,50 \x80\n2026-02;S\xfcd;2.000,00 \x80\n", "--by", "Region")
	o := optionOf(t, r)
	if path(t, o, "series", 0, "name") != "Süd" || path(t, o, "yAxis", "axisLabel", "formatter") != "{value} €" ||
		!strings.Contains(r.stderr, said(`2's "Süd"`)) || !strings.Contains(r.stderr, "chartshot csv: Umsatz is in €, taken off its numbers\n") {
		t.Errorf("a German export: %s\n%s", jsonOf(o), r.stderr)
	}
	if r = csvIn("Monat;Umsatz\n2026-01;1.234,50 \x80\n2026-02;2.000,00 \x80\n"); !strings.Contains(r.stderr, said(`2's "1.234,50 €"`)) {
		t.Errorf("the cell shown: %q", r.stderr)
	}
	// The note is said of every chart, and is in --json's notes.
	for name, c := range map[string]struct {
		csv  string
		args []string
		cell string
	}{
		"a sankey":    {"from,to,n\nK\xf6ln,Z\xfcrich,2\n", []string{"--type", "sankey"}, `2's "Köln"`},
		"a survey":    {"q,a\nx,Strongly agree\ny\xe9,Agree\n", []string{"--type", "likert"}, `3's "yé"`},
		"a sparkline": {"day,caf\xe9\n2026-01-01,1\n2026-01-02,2\n", []string{"--type", "sparkline"}, `1's "café"`},
	} {
		if r := csvIn(c.csv, c.args...); r.code != exitOK || !strings.Contains(r.stderr, said(c.cell)) {
			t.Errorf("%s: %+v", name, r)
		}
	}
	if r = csvIn("city,n\nRoma,1\nCitt\xe0,2\n", "--json"); !strings.Contains(r.stdout, `it is read as Windows-1252, as Excel on Windows writes a CSV: line 3's \"Città\"`) {
		t.Errorf("--json: %s", r.stdout)
	}
	// A file that is UTF-8 is read as it is, and nothing is said; its
	// byte order mark, which Excel's "CSV UTF-8" writes, is no part of
	// its first name.
	for _, mark := range []string{"", "\xef\xbb\xbf"} {
		if r = csvIn(mark + "city,n\nRoma,1\nCittà,2\n"); r.stderr != "chartshot csv: bar of n by city (labels), 2 rows\n" {
			t.Errorf("UTF-8 after %q: %+v", mark, r)
		}
	}
}

// UTF-16 says what it is by its byte order mark, so it is read, either
// way round, and nothing is said: Excel's "Unicode Text" (tabs), and a
// redirect in Windows PowerShell.
func TestCSVReadsUTF16ByItsMark(t *testing.T) {
	encoded := func(s string, little bool) string {
		out := []byte{0xfe, 0xff}
		if little {
			out = []byte{0xff, 0xfe}
		}
		for _, u := range utf16Units(s) {
			if little {
				out = append(out, byte(u), byte(u>>8))
			} else {
				out = append(out, byte(u>>8), byte(u))
			}
		}
		return string(out)
	}
	// A name past the first plane is a pair of units.
	const text = "Stadt\tn\nCittà\t1\nKöln 🏙\t2\n"
	for _, little := range []bool{true, false} {
		r := csvIn(encoded(text, little))
		if got := jsonOf(path(t, optionOf(t, r), "xAxis", "data")); got != `["Città","Köln 🏙"]` || strings.Contains(r.stderr, "UTF") {
			t.Errorf("little %v: %s\n%s", little, got, r.stderr)
		}
	}
}

// Every byte Windows-1252 has a character at is that character, and the
// five it has nothing at are no text.
func TestFromWindows1252(t *testing.T) {
	var in []byte
	want := "€‚ƒ„…†‡ˆ‰Š‹ŒŽ‘’“”•–—˜™š›œžŸ"
	for b := 0x80; b <= 0xff; b++ {
		switch b {
		case 0x81, 0x8d, 0x8f, 0x90, 0x9d:
			if _, _, ok := fromWindows1252([]byte{'a', byte(b)}); ok {
				t.Errorf("%#x is no character, and was read as one", b)
			}
			continue
		}
		in = append(in, byte(b))
		if b >= 0xa0 {
			want += string(rune(b))
		}
	}
	text, first, ok := fromWindows1252(append([]byte("ab"), in...))
	if !ok || string(text) != "ab"+want || first != 2 {
		t.Errorf("%q, first %d, ok %v; want %q", text, first, ok, "ab"+want)
	}
	if _, _, ok := fromWindows1252([]byte("a\x00\xe9")); ok {
		t.Error("a NUL is no text, and was read as some")
	}
	// The cell shown is cut at forty characters.
	if got := cellAround([]byte("a,"+strings.Repeat("é", 50)+",b\n"), 2); got != strings.Repeat("é", 39)+"…" {
		t.Errorf("a long cell: %q", got)
	}
}

// utf16Units is s in UTF-16's units.
func utf16Units(s string) []uint16 { return utf16.Encode([]rune(s)) }
