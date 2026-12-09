package cli

import (
	"bytes"
	"fmt"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/kmoneil/chartshot-cli/internal/report"
)

// A CSV that is not UTF-8 is read as Windows-1252 (t143): what Excel's
// "CSV (Comma delimited)" writes on Windows, a euro sign one byte and
// Süd four. It was refused, with the command that converts it, and every
// export met so had to be copied first. Read so, a note says it and shows
// a cell, since a file in another code page (1250, 1251) reads wrong and
// nothing in its bytes says which it is. Bytes that cannot be this text
// are refused still, as is a file that is UTF-8 but for some of them.
//
// UTF-16 under its byte order mark is read too: Excel's "Unicode Text",
// and what a redirect writes in Windows PowerShell. The mark says what
// it is, so there is nothing to guess and nothing is said.

// windows1252 is what each byte from 0x80 to 0x9f is in Windows-1252, 0
// for the five it has nothing at. From 0xa0 a byte is its own code point.
var windows1252 = [32]rune{
	0x20ac, 0, 0x201a, 0x0192, 0x201e, 0x2026, 0x2020, 0x2021, 0x02c6, 0x2030, 0x0160, 0x2039, 0x0152, 0, 0x017d, 0,
	0, 0x2018, 0x2019, 0x201c, 0x201d, 0x2022, 0x2013, 0x2014, 0x02dc, 0x2122, 0x0161, 0x203a, 0x0153, 0, 0x017e, 0x0178,
}

// fromWindows1252 is data, read as Windows-1252, in UTF-8, and where in it
// the first character past ASCII is. ok is false when data is not that
// text: it has a byte Windows-1252 has nothing at, or a NUL, as a
// spreadsheet's own file and UTF-16 do.
func fromWindows1252(data []byte) (text []byte, first int, ok bool) {
	text, first = make([]byte, 0, len(data)+len(data)/8), -1
	for _, b := range data {
		r := rune(b)
		switch {
		case b == 0:
			return nil, 0, false
		case b < 0x80:
			text = append(text, b)
			continue
		case b < 0xa0:
			r = windows1252[b-0x80]
		}
		if r == 0 {
			return nil, 0, false
		}
		if first < 0 {
			first = len(text)
		}
		text = utf8.AppendRune(text, r)
	}
	return text, first, true
}

// hasUTF8Letters is whether data holds a character past ASCII written in
// UTF-8: of a file that is not all UTF-8, that it is one damaged, not one
// in a code page, where two such bytes side by side are rare.
func hasUTF8Letters(data []byte) bool {
	for i := 0; i < len(data); {
		_, size := utf8.DecodeRune(data[i:])
		if size > 1 {
			return true
		}
		i += size
	}
	return false
}

// fromUTF16 is data, UTF-16 under its byte order mark, in UTF-8. ok is
// false when it is not whole: an odd byte at its end, half of a pair, or
// a NUL, which UTF-32 under its own mark is full of.
func fromUTF16(data []byte) (text []byte, ok bool) {
	little := data[0] == 0xff
	data = data[2:]
	if len(data)%2 != 0 {
		return nil, false
	}
	unit := func(i int) rune {
		if little {
			return rune(data[i]) | rune(data[i+1])<<8
		}
		return rune(data[i])<<8 | rune(data[i+1])
	}
	text = make([]byte, 0, len(data))
	for i := 0; i < len(data); i += 2 {
		r := unit(i)
		switch {
		case r == 0:
			return nil, false
		case utf16.IsSurrogate(r):
			if i+2 == len(data) {
				return nil, false
			}
			if r = utf16.DecodeRune(r, unit(i+2)); r == utf8.RuneError {
				return nil, false
			}
			i += 2
		}
		text = utf8.AppendRune(text, r)
	}
	return text, true
}

// csvText is a CSV file's bytes as UTF-8 text: as they are when they are
// UTF-8, less a byte order mark; UTF-16 under its mark, read as that;
// and read as Windows-1252 when they are neither, with the note that
// says so. A report is returned in their place for bytes that are none
// of these, at the first that is not UTF-8.
func csvText(data []byte, shown string) (text []byte, note string, bad *report.Report) {
	data = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))
	if bytes.HasPrefix(data, []byte("\xff\xfe")) || bytes.HasPrefix(data, []byte("\xfe\xff")) {
		text, ok := fromUTF16(data)
		if !ok {
			return nil, "", invalidCSV(shown+" is UTF-16 text, and not all of it can be read: a character is cut short, or is none", "save it as UTF-8")
		}
		return text, "", nil
	}
	at := invalidUTF8(data)
	if at < 0 {
		return data, "", nil
	}
	refused := func(hint string) *report.Report {
		line := 1 + bytes.Count(data[:at], []byte("\n"))
		return invalidCSV(fmt.Sprintf("%s, line %d: %q is not UTF-8 text", shown, line, data[at:at+1]), hint)
	}
	if hasUTF8Letters(data) {
		return nil, "", refused("the rest of the file is UTF-8, so it is not read as Windows-1252: mend that line, or save the file as UTF-8 (Excel: \"CSV UTF-8\")")
	}
	text, first, ok := fromWindows1252(data)
	if !ok {
		return nil, "", refused("nor is the file Windows-1252, which Excel on Windows writes and csv reads: save it as UTF-8 (Excel: \"CSV UTF-8\")")
	}
	line := 1 + bytes.Count(text[:first], []byte("\n"))
	note = fmt.Sprintf("%s is not UTF-8 text, so it is read as Windows-1252, as Excel on Windows writes a CSV: line %d's %q; if that reads wrong, save the file as UTF-8",
		shown, line, cellAround(text, first))
	return text, note, nil
}

// cellAround is the cell of text that holds the byte at: what lies
// between the file's delimiters, quotes and line ends on either side of
// it, its first forty characters.
func cellAround(text []byte, at int) string {
	comma, _ := delimiter(text)
	ends := string(comma) + "\"\r\n"
	from := bytes.LastIndexAny(text[:at], ends) + 1
	to := len(text)
	if n := bytes.IndexAny(text[at:], ends); n >= 0 {
		to = at + n
	}
	cell := []rune(strings.TrimSpace(string(text[from:to])))
	if len(cell) > 40 {
		return strings.TrimSpace(string(cell[:39])) + "…"
	}
	return string(cell)
}
