package cli

import (
	"cmp"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// A cell is read as a number the way a spreadsheet in any country writes
// one: 1,234.5 or 1.234,5, 1 234,5 or 1'234.5, India's 12,34,567.8,
// $1,234.50 or 1.234,50 €, (12) or 12- for a negative, 45% or 45 %, and
// 1,5E+03. Which of a point and a comma is the decimal mark is the file's
// to say, and readNumbers decides it. Before, 17 of 21 such spellings were
// refused, and two read a thousand times off with nothing said (t55).

// noValues are the cells that hold no value, each a gap: empty, NA, a
// dash, Eurostat's colon, a spreadsheet's #N/A, German's n.v. and k.A.
// Lower case.
var noValues = map[string]bool{
	"": true, "na": true, "n/a": true, "n.a.": true, "null": true, "nan": true,
	"n.v.": true, "k.a.": true, "k. a.": true, "n.d.": true,
	"-": true, "\u2013": true, "\u2014": true, "\u2212": true, ":": true, "..": true, "#n/a": true,
}

// formulaError is a formula that failed, as Excel, Google Sheets and
// LibreOffice write one in its cell. It is a gap too, and stderr counts
// them: a failed formula is not the same as no data.
var formulaError = regexp.MustCompile(`(?i)^(#(div/0!|value!|ref!|name\?|num!|null!|spill!|calc!|error!|field!|blocked!|connect!|busy!|unknown!|getting_data)|err:\d{3})$`)

// noValue is whether s, trimmed, holds no value.
func noValue(s string) bool {
	return noValues[strings.ToLower(s)] || formulaError.MatchString(s)
}

// cell is s read as a number whose decimal mark is mark, '.' or ','. gap
// is a cell that holds no value; ok is whether it is a number or a gap.
func cell(s string, mark rune) (v float64, gap, ok bool) {
	s = strings.TrimSpace(s)
	if noValue(s) {
		return 0, true, true
	}
	n, ok := splitNumber(s)
	if !ok {
		return 0, false, false
	}
	v, ok = n.as(mark)
	return v, false, ok
}

// markOf is the decimal mark s says its number has: '.' when only a point
// reads it (3.14, 1,234.5, 1,234,567), ',' when only a comma does (1,5,
// 1.234,5, 1 234,5). It is 0 when s is not a number, or either reads it
// as the same one (12, 1 234), and then ambiguous is whether either reads
// it as a different one (12,500, 1.234).
func markOf(s string) (mark rune, ambiguous bool) {
	s = strings.TrimSpace(s)
	if noValue(s) {
		return 0, false
	}
	n, ok := splitNumber(s)
	if !ok {
		return 0, false
	}
	p, byPoint := n.as('.')
	c, byComma := n.as(',')
	switch {
	case byPoint && byComma:
		return 0, p != c
	case byPoint:
		return '.', false
	case byComma:
		return ',', false
	}
	return 0, false
}

// numberText is a cell taken apart: its digits and the marks among them,
// and what was written around them.
type numberText struct {
	// digits are the digits and the marks among them: 1.234,5.
	digits string
	// exponent is the power of ten written after an e, with its sign.
	exponent string
	negative bool
	signed   bool
	// currency is the symbol or code written beside the number.
	currency string
	// before is whether the currency stood before the number.
	before bool
	// percent is whether it was written with a percent sign.
	percent bool
}

// exponentPart is a power of ten at a number's end: e3, E+03, e-5.
var exponentPart = regexp.MustCompile(`[eE]([+-]?\d+)$`)

// splitNumber takes s apart into its digits, its sign, its currency and
// its percent, which is left off as it always was (45% is 45). false when
// what is left is not digits and the marks that go among them.
func splitNumber(s string) (numberText, bool) {
	var n numberText
	s = strings.TrimSpace(s)
	if inner, ok := strings.CutPrefix(s, "("); ok {
		// An accountant's negative: (1,234.50).
		if inner, ok = strings.CutSuffix(inner, ")"); !ok {
			return n, false
		}
		s, n.negative, n.signed = strings.TrimSpace(inner), true, true
	}
	s = n.cutSign(s)
	s = n.cutCurrency(s)
	s = n.cutSign(s)
	if rest, ok := strings.CutSuffix(s, "%"); ok {
		s, n.percent = strings.TrimSpace(rest), true
	}
	if rest, ok := strings.CutSuffix(s, "-"); ok && !n.signed {
		// SAP writes a negative with its sign after it: 1234-.
		s, n.negative, n.signed = strings.TrimSpace(rest), true, true
	}
	if strings.ContainsAny(s, "eE") {
		if m := exponentPart.FindStringSubmatchIndex(s); m != nil && m[0] > 0 {
			n.exponent, s = s[m[2]:m[3]], s[:m[0]]
		}
	}
	n.digits = s
	return n, digitsAndMarks(s)
}

// cutSign takes a sign off the front of s, once: a hyphen, a minus sign,
// an en dash (as a minus) or a plus.
func (n *numberText) cutSign(s string) string {
	if n.signed || s == "" {
		return s
	}
	r, size := utf8.DecodeRuneInString(s)
	switch r {
	case '-', '−', '–':
		n.negative = true
	case '+':
	default:
		return s
	}
	n.signed = true
	return strings.TrimSpace(s[size:])
}

// currencyWords are the currencies written with letters beside a number:
// symbols with a letter in them, and ISO 4217 codes. A longer one comes
// before a shorter one it starts with.
var currencyWords = []string{
	"US$", "NZ$", "HK$", "R$", "A$", "C$", "S$", "kr.", "kr", "zł", "Kč", "Ft", "Fr.", "lei", "Rs.", "Rs", "RM", "Rp",
	"USD", "EUR", "GBP", "CHF", "JPY", "CNY", "INR", "CAD", "AUD", "NZD", "SEK", "NOK", "DKK", "ISK", "PLN", "CZK", "HUF",
	"RON", "BGN", "BRL", "MXN", "ARS", "CLP", "COP", "PEN", "ZAR", "TRY", "RUB", "UAH", "KRW", "SGD", "HKD", "TWD", "THB",
	"IDR", "MYR", "PHP", "VND", "ILS", "AED", "SAR", "EGP", "NGN", "KES",
}

// cutCurrency takes a currency off the front or the end of s, once: one
// of currencyWords, or a currency sign ($, €, £, ¥, ₹: any of Unicode's).
func (n *numberText) cutCurrency(s string) string {
	if n.currency != "" || s == "" || digit(s[0]) && digit(s[len(s)-1]) {
		// A digit at each end is most cells, and leaves no room for one.
		return s
	}
	if c := currencyPrefix(s); c != "" {
		n.currency, n.before = c, true
		return strings.TrimSpace(s[len(c):])
	}
	if c := currencySuffix(s); c != "" {
		n.currency = c
		return strings.TrimSpace(s[:len(s)-len(c)])
	}
	return s
}

func currencyPrefix(s string) string {
	for _, w := range currencyWords {
		if strings.HasPrefix(s, w) {
			return w
		}
	}
	end := 0
	for end < len(s) {
		r, size := utf8.DecodeRuneInString(s[end:])
		if !unicode.Is(unicode.Sc, r) {
			break
		}
		end += size
	}
	return s[:end]
}

func currencySuffix(s string) string {
	for _, w := range currencyWords {
		if strings.HasSuffix(s, w) {
			return w
		}
	}
	start := len(s)
	for start > 0 {
		r, size := utf8.DecodeLastRuneInString(s[:start])
		if !unicode.Is(unicode.Sc, r) {
			break
		}
		start -= size
	}
	return s[start:]
}

// groupSpaces are what may stand between groups of thousands besides a
// point or a comma: spaces (a French spreadsheet writes a no-break one, or
// a narrow one), and a Swiss apostrophe, straight or curled.
const groupSpaces = "     '’"

// digitsAndMarks is whether s is a number's digits and the marks among
// them: a digit at least, and nothing but digits, points, commas and
// groupSpaces, with no groupSpace at either end.
func digitsAndMarks(s string) bool {
	digit := false
	for _, r := range s {
		switch {
		case r >= '0' && r <= '9':
			digit = true
		case r == '.' || r == ',' || strings.ContainsRune(groupSpaces, r):
		default:
			return false
		}
	}
	first, _ := utf8.DecodeRuneInString(s)
	last, _ := utf8.DecodeLastRuneInString(s)
	return digit && !strings.ContainsRune(groupSpaces, first) && !strings.ContainsRune(groupSpaces, last)
}

// as is n's number with mark as its decimal mark: false when n is not a
// number written so.
func (n numberText) as(mark rune) (float64, bool) {
	whole, frac, _ := strings.Cut(n.digits, string(mark))
	digits, ok := ungroup(whole, mark)
	if !ok || !asciiDigits(frac) || digits+frac == "" {
		return 0, false
	}
	text := "0" + digits + "." + frac
	if n.exponent != "" {
		text += "e" + n.exponent
	}
	v, err := strconv.ParseFloat(text, 64)
	if err != nil || math.IsInf(v, 0) || math.IsNaN(v) {
		return 0, false
	}
	if n.negative {
		v = -v
	}
	return v, true
}

// ungroup is whole, a number's digits before its decimal mark, without
// the marks between its groups of thousands: the other of a point and a
// comma, a space, or an apostrophe, one kind of them, with groups of three
// after the first (1,234,567) or, between commas, India's groups of two
// before the last three (12,34,567). false when whole is not written so.
func ungroup(whole string, mark rune) (string, bool) {
	var sep rune
	var digits strings.Builder
	normal := whole
	for _, r := range whole {
		kind := r
		switch {
		case r >= '0' && r <= '9':
			digits.WriteRune(r)
			continue
		case r == mark:
			return "", false
		case r == '’':
			kind = '\''
		case r != '.' && r != ',' && r != '\'':
			kind = ' '
		}
		if sep != 0 && kind != sep {
			return "", false
		}
		sep = kind
		normal = strings.ReplaceAll(normal, string(r), string(kind))
	}
	if sep == 0 {
		return whole, true
	}
	return digits.String(), validGroups(strings.Split(normal, string(sep)), sep)
}

// validGroups is whether groups, a number's digits split where its marks
// between thousands were, are groups of thousands: the first of one to
// three digits, not 0 first, then threes; or, between commas, India's:
// one or two, then twos, then three.
func validGroups(groups []string, sep rune) bool {
	first, rest := groups[0], groups[1:]
	if first == "" || len(first) > 3 || first[0] == '0' {
		return false
	}
	threes := func(g string) bool { return len(g) == 3 }
	if all(rest, threes) {
		return true
	}
	twos := func(g string) bool { return len(g) == 2 }
	return sep == ',' && len(first) <= 2 && len(rest) >= 2 &&
		all(rest[:len(rest)-1], twos) && threes(rest[len(rest)-1])
}

func all(ss []string, ok func(string) bool) bool {
	for _, s := range ss {
		if !ok(s) {
			return false
		}
	}
	return true
}

func asciiDigits(s string) bool {
	for i := range len(s) {
		if !digit(s[i]) {
			return false
		}
	}
	return true
}

func digit(c byte) bool { return c >= '0' && c <= '9' }

// evidence is a cell that showed something of its column's numbers.
type evidence struct {
	line int
	text string
}

// columnNumbers is what a column's cells showed of how its numbers are
// written, and the decimal mark they are read with.
type columnNumbers struct {
	mark rune
	// point and comma are the first cell only that mark reads, ambiguous
	// the first either reads as a different number.
	point, comma, ambiguous evidence
	// currencies are those its numbers are written with, as first seen,
	// and percent whether any is written as a percent.
	currencies []string
	percent    bool
	// fixed is whether csv made its numbers, each to the same decimals
	// (--ratio's): a label writes every one, 0.450 beside 0.104 (t180).
	fixed bool
	// before is whether the first currency stood before its number.
	before bool
	// errors counts its formulas that failed, from the first.
	errors     int
	firstError evidence
	// gapped counts the cells --gaps read as gaps for not being numbers,
	// from the first.
	gapped      int
	firstGapped evidence
	// worded counts the cells that say in a word that they hold no value
	// (NA, n.v., null), from the first: gaps, and said, where an empty
	// cell or a dash is one at sight.
	worded      int
	firstWorded evidence
	// asked is the axis template --unit gave the column ({value} ms),
	// which wins over what its cells were written with.
	asked string
	// scale is what --scale multiplies its numbers by as each is read
	// (cell), 0 for none.
	scale float64
}

// see counts the cell s, on line, into what its column's cells show.
func (c *columnNumbers) see(line int, s string) {
	s = strings.TrimSpace(s)
	first := func(e *evidence) {
		if e.line == 0 {
			*e = evidence{line, s}
		}
	}
	if formulaError.MatchString(s) {
		c.errors++
		first(&c.firstError)
		return
	}
	if noValues[strings.ToLower(s)] && strings.ContainsFunc(s, unicode.IsLetter) {
		c.worded++
		first(&c.firstWorded)
		return
	}
	switch mark, ambiguous := markOf(s); {
	case mark == '.':
		first(&c.point)
	case mark == ',':
		first(&c.comma)
	case ambiguous:
		first(&c.ambiguous)
	}
	if n, ok := splitNumber(s); ok {
		if n.currency != "" && !slices.Contains(c.currencies, n.currency) {
			if len(c.currencies) == 0 {
				c.before = n.before
			}
			c.currencies = append(c.currencies, n.currency)
		}
		c.percent = c.percent || n.percent
	}
}

// unitsOf is the numbers of a table t's columns ys are put into one in,
// x first (every's periods, byNames' names): each column's unit as its
// cells or --unit wrote it, $45 averaged is $47.5 (t209), and nothing
// else of how they were read. The table writes its numbers with a
// decimal point, and scaled already. A sum of percents keeps its %, as a
// tile's and a column named for percents do: summedNotes says it is none.
func (t *csvTable) unitsOf(ys []int) []columnNumbers {
	out := make([]columnNumbers, 1+len(ys))
	for c, i := range ys {
		if i < len(t.numbers) {
			n := t.numbers[i]
			out[1+c] = columnNumbers{mark: '.', currencies: n.currencies, before: n.before, percent: n.percent, asked: n.asked}
		}
	}
	return out
}

// mark is the decimal mark column i's numbers are read with: a point
// until readNumbers says otherwise, as in every's table of periods.
func (t *csvTable) mark(i int) rune {
	if i < len(t.numbers) && t.numbers[i].mark != 0 {
		return t.numbers[i].mark
	}
	return '.'
}

// cell is s, a cell of column i, read as a number with its decimal mark:
// in a column --gaps keeps, one that is not a number is a gap.
func (t *csvTable) cell(i int, s string) (v float64, gap, ok bool) {
	v, gap, ok = t.fileCell(i, s)
	if s := t.scaleOf(i); s != 0 && ok && !gap {
		v = times(v, s)
	}
	return v, gap, ok
}

// times is v times by, to the places the two are written to: 0.1 times 3
// is 0.3, where a float's is 0.30000000000000004.
func times(v, by float64) float64 { return roundTo(v*by, min(placesOf(v)+placesOf(by), 12)) }

// fileCell is cell's number as the file writes it, before --scale's
// factor: what a note about the file quotes (totalNotes).
func (t *csvTable) fileCell(i int, s string) (v float64, gap, ok bool) {
	v, gap, ok = cell(s, t.mark(i))
	if !ok && t.gapped[i] {
		return 0, true, true
	}
	return v, gap, ok
}

// scaleOf is what --scale multiplies column i by, 0 for nothing.
func (t *csvTable) scaleOf(i int) float64 {
	if i < len(t.numbers) {
		return t.numbers[i].scale
	}
	return 0
}

// value is a cell of column i that numeric has passed: its number, or nil
// for a gap. A cell no number is read from is a gap too, and not 0: an
// --every sum past the largest number is written +Inf (t98).
func (t *csvTable) value(i int, s string) any {
	v, gap, ok := t.cell(i, s)
	if gap || !ok {
		return nil
	}
	return v
}

// markNames are the decimal marks as --decimal takes them.
var markNames = map[rune]string{'.': "point", ',': "comma"}

// readNumbers sees each of t's cells, and decides the decimal mark its
// numbers are read with: forced's, when --decimal names one; else the one
// the file's numbers show; when none shows one (12,500, 1.234), the one a
// file of its delimiter has, a comma for semicolons, as Excel writes them
// where the comma is the decimal mark; and when they show both, each
// column's own. The x column, xi, is often labels or dates that read as
// numbers (03.2026, a month; 1.2, a version), so its cells decide no other
// column's mark: x has its own when they show one, and the file's
// otherwise. It returns what stderr says of it.
func (t *csvTable) readNumbers(forced rune, xi int) []string {
	t.numbers = make([]columnNumbers, len(t.header))
	for r, row := range t.rows {
		for i, s := range row {
			t.numbers[i].see(t.lines[r], s)
		}
	}
	if forced != 0 {
		t.setMarks(func(columnNumbers) rune { return forced })
		return t.joinSaid()
	}
	notes := t.fileMark(xi)
	x := &t.numbers[xi]
	x.mark = x.own(x.mark)
	// A joined file's columns are read with its own mark, as it was
	// read alone (joinedTo), and said nothing of the first file's.
	t.joinedMarks()
	return slices.Concat(t.joinSaid(), notes)
}

// fileMark sets each column's mark from what the cells of every column
// but xi show, and returns what stderr says of it.
func (t *csvTable) fileMark(xi int) []string {
	byDelimiter := '.'
	if t.comma == ';' {
		byDelimiter = ','
	}
	point, comma, ambiguous := t.firstEvidence(xi)
	switch {
	case point.line == 0 && comma.line == 0:
		t.setMarks(func(columnNumbers) rune { return byDelimiter })
		return t.undecided(ambiguous, byDelimiter)
	case comma.line == 0:
		t.setMarks(func(columnNumbers) rune { return '.' })
		return nil
	case point.line == 0:
		t.setMarks(func(columnNumbers) rune { return ',' })
		note := fmt.Sprintf("line %d's %q has a decimal comma, so the file's numbers are read with one", comma.line, comma.text)
		if ambiguous.line > 0 {
			v, _, _ := cell(ambiguous.text, ',')
			note += fmt.Sprintf(": line %d's %q is %s", ambiguous.line, ambiguous.text, formatNumber(v))
		}
		return []string{note}
	}
	t.setMarks(func(c columnNumbers) rune { return c.own(byDelimiter) })
	return []string{fmt.Sprintf("the file's numbers have both decimal marks, line %d's %q a comma and line %d's %q a point, "+
		"so each column's are read with its own: --decimal comma or point reads them all with one", comma.line, comma.text, point.line, point.text)}
}

// undecided says how a number either mark reads, ambiguous, was read when
// the file's delimiter decided it, in a file of semicolons or tabs; in a
// file of commas, which writes a decimal point, it goes unsaid.
func (t *csvTable) undecided(ambiguous evidence, mark rune) []string {
	if ambiguous.line == 0 || t.comma == ',' {
		return nil
	}
	other := ','
	why := "no number in the file has a decimal comma"
	if mark == ',' {
		other, why = '.', "a file divided by semicolons has a decimal comma"
	}
	v, _, _ := cell(ambiguous.text, mark)
	w, _, _ := cell(ambiguous.text, other)
	return []string{doubt(fmt.Sprintf("line %d's %q is read as %s, not %s, as %s: --decimal %s reads it as %s",
		ambiguous.line, ambiguous.text, formatNumber(v), formatNumber(w), why, markNames[other], formatNumber(w)))}
}

// own is the decimal mark c's cells show, or otherwise when they show
// none, or both.
func (c columnNumbers) own(otherwise rune) rune {
	switch {
	case c.point.line > 0 && c.comma.line == 0:
		return '.'
	case c.comma.line > 0 && c.point.line == 0:
		return ','
	}
	return otherwise
}

// firstEvidence is the first cell of the file, by line, outside column
// xi, only a point reads, only a comma reads, and either reads as a
// different number.
func (t *csvTable) firstEvidence(xi int) (point, comma, ambiguous evidence) {
	earlier := func(e *evidence, of evidence) {
		if of.line > 0 && (e.line == 0 || of.line < e.line) {
			*e = of
		}
	}
	for i, c := range t.numbers {
		if i == xi || t.joinedColumn(i) {
			continue
		}
		earlier(&point, c.point)
		earlier(&comma, c.comma)
		earlier(&ambiguous, c.ambiguous)
	}
	return point, comma, ambiguous
}

func (t *csvTable) setMarks(mark func(columnNumbers) rune) {
	for i := range t.numbers {
		t.numbers[i].mark = mark(t.numbers[i])
	}
}

// numberNotes say, of the columns ys that are drawn, what was taken off
// their numbers and which formulas failed in them.
func (t *csvTable) numberNotes(ys []int) []string {
	var notes []string
	// Columns in one currency are said together, a line for each
	// currency: a share price's Open, High, Low and Close were four lines
	// that said the same (t237).
	var currencies []string
	inCurrency := map[string][]string{}
	for _, i := range ys {
		if i < len(t.numbers) && len(t.numbers[i].currencies) == 1 {
			c := t.numbers[i].currencies[0]
			if inCurrency[c] == nil {
				currencies = append(currencies, c)
			}
			inCurrency[c] = append(inCurrency[c], t.header[i])
		}
	}
	for _, c := range currencies {
		names := inCurrency[c]
		notes = append(notes, fmt.Sprintf("%s %s in %s, taken off %s numbers", listed(names), plural(len(names), "is", "are"), c, plural(len(names), "its", "their")))
	}
	for _, i := range ys {
		if i >= len(t.numbers) {
			continue
		}
		c := t.numbers[i]
		switch len(c.currencies) {
		case 0, 1:
		default:
			notes = append(notes, doubt(fmt.Sprintf("%s is in %s, taken off its numbers and drawn on one axis as if one",
				t.header[i], strings.Join(c.currencies, " and "))))
		}
		switch {
		case c.errors == 1:
			notes = append(notes, doubt(fmt.Sprintf("%s: line %d's %s is a formula that failed, drawn as a gap", t.header[i], c.firstError.line, c.firstError.text)))
		case c.errors > 1:
			notes = append(notes, doubt(fmt.Sprintf("%s: %d cells are formulas that failed (the first on line %d, %s), drawn as gaps",
				t.header[i], c.errors, c.firstError.line, c.firstError.text)))
		}
		switch {
		case c.worded == 1:
			notes = append(notes, doubt(fmt.Sprintf("%s: line %d's %s is no value, drawn as a gap", t.header[i], c.firstWorded.line, c.firstWorded.text)))
		case c.worded > 1:
			notes = append(notes, doubt(fmt.Sprintf("%s: %d cells say they hold no value (the first on line %d, %s), drawn as gaps",
				t.header[i], c.worded, c.firstWorded.line, c.firstWorded.text)))
		}
		switch {
		case c.gapped == 1:
			notes = append(notes, doubt(fmt.Sprintf("%s: line %d's %q is not a number, drawn as a gap (--gaps)", t.header[i], c.firstGapped.line, c.firstGapped.text)))
		case c.gapped > 1:
			notes = append(notes, doubt(fmt.Sprintf("%s: %d cells are not numbers (the first on line %d, %q), drawn as gaps (--gaps)",
				t.header[i], c.gapped, c.firstGapped.line, c.firstGapped.text)))
		}
		if note := t.digitsNote(i); note != "" {
			notes = append(notes, note)
		}
	}
	return append(notes, t.totalNotes(ys)...)
}

// gapPlace is where along column xi the first gap lies that the notes
// say is one, among the columns ys: the cell of xi on the line of the
// first formula that failed, word for no value, or cell --gaps read as
// a gap; "" when there is none. It is what --mark takes, to write over
// the gap why it is there.
func (t *csvTable) gapPlace(xi int, ys []int) string {
	line := 0
	for _, i := range ys {
		if i >= len(t.numbers) {
			continue
		}
		c := t.numbers[i]
		for _, first := range []struct {
			cells int
			at    evidence
		}{{c.errors, c.firstError}, {c.worded, c.firstWorded}, {c.gapped, c.firstGapped}} {
			if first.cells > 0 && (line == 0 || first.at.line < line) {
				line = first.at.line
			}
		}
	}
	if r := slices.Index(t.lines, line); line != 0 && r >= 0 {
		return strings.TrimSpace(t.rows[r][xi])
	}
	return ""
}

// unit is what column i's numbers are written in: a currency, %, both
// (each said), or "" for plain numbers.
func (t *csvTable) unit(i int) string {
	if i >= len(t.numbers) {
		return ""
	}
	if asked := t.numbers[i].asked; asked != "" {
		return asked
	}
	units := slices.Clone(t.numbers[i].currencies)
	if t.numbers[i].percent {
		units = append(units, "%")
	}
	return strings.Join(units, " and ")
}

// unitNote says when the columns ys, drawn on one axis, are written in
// different units: margin in % beside revenue in $ reads as a sliver at
// the bottom, and the axis's numbers are neither. "" when they share one,
// or have their own axes (--split), or are a pie's one column.
func (t *csvTable) unitNote(ys []int, kind string, split bool) string {
	if split || kind == "pie" || kind == "sparkline" || kind == "number" || kind == "candlestick" {
		// A candlestick's volume is in a panel of its own.
		return ""
	}
	var units []string
	columns := map[string][]string{}
	for _, i := range ys {
		u := t.unit(i)
		if _, seen := columns[u]; !seen {
			units = append(units, u)
		}
		columns[u] = append(columns[u], t.header[i])
	}
	if len(units) < 2 {
		return ""
	}
	parts := make([]string, len(units))
	for n, u := range units {
		in := u
		if u == "" {
			in = "plain numbers"
		}
		parts[n] = listed(columns[u]) + " in " + in
	}
	parts[0] = strings.Replace(parts[0], " in ", " "+plural(len(columns[units[0]]), "is", "are")+" in ", 1)
	note := listed(parts) + ", on one axis: "
	if splits(kind, len(ys)) {
		return note + "--split draws each with its own"
	}
	return note + "draw each on its own chart, with " + dashY(ys, t.header)
}

// markHint says, of s, a cell of column i not read as a number, that the
// other decimal mark would read it, and why it was not read so; "" when
// that would not read it either.
func (t *csvTable) markHint(i int, s string) string {
	mark := t.mark(i)
	other := ','
	if mark == ',' {
		other = '.'
	}
	v, gap, ok := cell(s, other)
	if !ok || gap {
		return ""
	}
	var shown evidence
	if i < len(t.numbers) {
		shown = map[rune]evidence{'.': t.numbers[i].point, ',': t.numbers[i].comma}[mark]
	}
	if shown.line > 0 {
		return fmt.Sprintf("with a decimal %s it is %s, but line %d's %q has a decimal %s",
			markNames[other], formatNumber(v), shown.line, shown.text, markNames[mark])
	}
	return fmt.Sprintf("with a decimal %s it is %s: --decimal %s reads the file so", markNames[other], formatNumber(v), markNames[other])
}

// formatNumber is v as JSON has it, in the fewest digits that are v: with
// an exponent from 1e21, as encoding/json, and under a million millionth,
// where 1e308 was 309 digits (t582).
func formatNumber(v float64) string {
	if size := math.Abs(v); size >= 1e21 || size < 1e-12 && size > 0 {
		return strconv.FormatFloat(v, 'g', -1, 64)
	}
	return strconv.FormatFloat(v, 'f', -1, 64)
}

// digitsNote says of column i the first whole number in it with more
// digits than a float64 holds, past 2^53, and what it is drawn as: an id's
// ...993 was written ...992 and nothing said (t582). "" for none.
func (t *csvTable) digitsNote(i int) string {
	for r, row := range t.rows {
		s := strings.TrimSpace(row[i])
		if len(s) < 16 || strings.ContainsAny(s, "eE") || strings.ContainsRune(s, t.mark(i)) {
			continue
		}
		v, gap, ok := cell(s, t.mark(i))
		if !ok || gap || math.Abs(v) < 1<<53 {
			continue
		}
		if drawn := strconv.FormatFloat(v, 'f', -1, 64); digitsOf(s) != digitsOf(drawn) {
			return fmt.Sprintf("%s: line %d's %s has more digits than a chart's numbers keep, about 16, and is drawn as %s", t.header[i], t.lines[r], s, formatNumber(v))
		}
	}
	return ""
}

// digitsOf is the digits of s alone, its sign and separators left out.
func digitsOf(s string) string {
	return strings.Map(func(r rune) rune {
		if r < '0' || r > '9' {
			return -1
		}
		return r
	}, s)
}

// fontCodes are the currencies a PNG's font cannot draw, each with the
// ISO 4217 code a chart says in its place: the sign would be drawn as a
// box. The font draws the euro sign and the rest of the currency signs.
var fontCodes = map[string]string{"฿": "THB"}

// drawn is whether a PNG's font draws r in a unit: Latin and its
// extensions (zł, Kč), and the currency signs up to the ruble's and the
// lira's.
func drawn(r rune) bool {
	return r <= 0x24f || (r >= 0x20a0 && r <= 0x20be)
}

// axisUnit is the template for the labels of a value axis the columns ys
// are drawn on, which says the unit taken off their numbers, and a note
// when it is not said as the file wrote it; "" and "" when they are
// plain numbers, are in more units than one, or in one no font here
// draws. A currency stands where the file put it, $1,200 or 1,200 kr.
func (t *csvTable) axisUnit(ys ...int) (template, note string) {
	if asked := t.askedUnit(ys); asked != "" {
		return asked, ""
	}
	if len(ys) == 0 || ys[0] >= len(t.numbers) {
		return "", ""
	}
	first := t.numbers[ys[0]]
	unit := t.unit(ys[0])
	for _, i := range ys[1:] {
		if t.unit(i) != unit {
			return "", ""
		}
	}
	switch {
	case unit == "":
		return "", ""
	case unit == "%":
		return "{value}%", ""
	case len(first.currencies) != 1 || first.percent:
		return "", ""
	}
	before := first.before
	if code, ok := fontCodes[unit]; ok {
		note = fmt.Sprintf("the chart says %s for %s, which a PNG's font cannot draw", code, unit)
		unit, before = code, false
	}
	if strings.ContainsFunc(unit, func(r rune) bool { return !drawn(r) }) {
		return "", ""
	}
	if !before {
		return "{value} " + unit, note
	}
	if last, _ := utf8.DecodeLastRuneInString(unit); unicode.IsLetter(last) || last == '.' {
		return unit + " {value}", note
	}
	return unit + "{value}", note
}

// currencySign is whether unit is a currency's sign, every character of
// it one ($, €, £, ¥, ₹): what a language places before or after its
// numbers. A code (kr, CHF, R$) is left where the file put it, and so is
// a unit that is not money (°, ms).
func currencySign(unit string) bool {
	return unit != "" && !strings.ContainsFunc(unit, func(r rune) bool { return !unicode.Is(unicode.Sc, r) })
}

// signBefore is whether the language lang writes a currency's sign
// before its numbers, and whether csv knows how it does: English (""),
// Japanese, Chinese and Brazilian Portuguese before (€150,000, R$
// 150.000's way); German, French and Spanish after (150.000 €).
func signBefore(lang string) (before, known bool) {
	switch strings.ToLower(lang) {
	case "", "en", "ja", "zh", "pt-br":
		return true, true
	case "de", "fr", "es":
		return false, true
	}
	return false, false
}

// signTemplate is the template of a currency's sign before or after the
// number: after with a space (150.000 €), before with none (€150,000),
// or with one in Brazilian Portuguese (€ 150.000).
func signTemplate(sign string, before bool, lang string) string {
	switch {
	case !before:
		return "{value} " + sign
	case strings.EqualFold(lang, "pt-br"):
		return sign + " {value}"
	}
	return sign + "{value}"
}

// languageName is the language lang as a note names it.
func languageName(lang string) string {
	return cmp.Or(map[string]string{"": "English", "en": "English", "de": "German", "fr": "French", "es": "Spanish",
		"pt-br": "Brazilian Portuguese", "ja": "Japanese", "zh": "Chinese"}[strings.ToLower(lang)], lang)
}

// withUnit is a value axis with its labels in template, when there is
// one, a currency's sign placed as the chart's language writes it
// (axisTemplate).
func (t *csvTable) withUnit(axis obj, template string) obj {
	if template == "" {
		return axis
	}
	return append(axis, kv{"axisLabel", obj{{"formatter", t.axisTemplate(template)}}})
}

// axisTemplate is template, a unit's, as an axis writes it: a currency's
// sign before or after the number as the chart's language places it
// (t183). The server writes an axis's numbers in that language, and a
// German export's 1.234,50 € drew 150,000 € on an English axis, where
// English writes €150,000. A label csv writes keeps the file's way, its
// marks and its sign's place both (1.234,5 €), and so does a sign in a
// language csv does not know.
func (t *csvTable) axisTemplate(template string) string {
	sign := strings.TrimSpace(strings.Replace(template, "{value}", "", 1))
	if t.typedUnit || !currencySign(sign) || !slices.Contains([]string{sign + "{value}", sign + " {value}", "{value} " + sign}, template) {
		return template
	}
	before, known := signBefore(t.lang)
	if !known {
		return template
	}
	return signTemplate(sign, before, t.lang)
}

// signNote says where an axis writes a currency's sign, where it is not
// where the file put it: before its numbers in English, after in German.
// What it says of the numbers written on the chart is said once they
// are (labelledSign).
func (t *csvTable) signNote(template string) string {
	axis := t.axisTemplate(template)
	if axis == template {
		return ""
	}
	sign := strings.TrimSpace(strings.Replace(template, "{value}", "", 1))
	side := map[bool]string{true: "before", false: "after"}
	ours := strings.HasPrefix(axis, sign)
	return fmt.Sprintf("the axis writes %s %s its numbers, as %s does, where the file put it %s",
		sign, side[ours], languageName(t.lang), side[!ours])
}

// signSaid begins signNote's note.
const signSaid = "the axis writes "

// labelledSign is notes with signNote's saying that the numbers written
// at bars and points keep the file's way, where o has any (t195): 'its
// labels keep the file's way' was said of a chart with none, where it
// read as the axis's labels, against the note's first half.
func labelledSign(o obj, notes []string) []string {
	shown, example := numbersWritten(keyOf(o, "series"))
	if !shown {
		return notes
	}
	tail := ": the numbers written at its bars and points keep the file's way"
	if example != "" {
		tail += ", " + example
	}
	out := slices.Clone(notes)
	for n, note := range out {
		if strings.HasPrefix(note, signSaid) {
			out[n] = note + tail
		}
	}
	return out
}

// numbersWritten is whether series write their numbers at bars or
// points (a label or an end label shown, or a point's own), and the
// first as it is written where one is (156.733,16 €; a template, €{c},
// is the file's way as well). A mark's label is not one of the data's.
func numbersWritten(series any) (shown bool, example string) {
	list, _ := series.([]any)
	for _, s := range list {
		s, _ := s.(obj)
		for _, key := range []string{"label", "endLabel"} {
			label, _ := keyOf(s, key).(obj)
			shown = shown || keyOf(label, "show") == true
		}
		data, _ := keyOf(s, "data").(compact)
		for _, item := range data {
			label, _ := keyOf(objOf(item), "label").(obj)
			text, _ := keyOf(label, "formatter").(string)
			if text != "" && !strings.Contains(text, "{") && keyOf(label, "show") != false {
				shown = true
				example = cmp.Or(example, text)
			}
		}
	}
	return shown, example
}

// unitNotes are axisUnit's notes for the axes ys are drawn on: one axis
// for them all, or one each under --split, each note once.
func (t *csvTable) unitNotes(ys []int, split bool) []string {
	var notes []string
	add := func(ys ...int) {
		template, note := t.axisUnit(ys...)
		for _, note := range []string{note, t.signNote(template)} {
			if note != "" && !slices.Contains(notes, note) {
				notes = append(notes, note)
			}
		}
	}
	if !split {
		add(ys...)
		return notes
	}
	for _, i := range ys {
		add(i)
	}
	return notes
}

// unitChars is the most characters a unit adds to a label of the axes
// of ys, a panel each.
func (t *csvTable) unitChars(ys []int) int {
	most := 0
	for _, i := range ys {
		template, _ := t.axisUnit(i)
		if template != "" {
			most = max(most, utf8.RuneCountInString(template)-len("{value}"))
		}
	}
	return most
}

// localeNote says, of a file whose numbers have a decimal comma, that
// the axis writes them the English way unless the chart is drawn with
// a locale: 80,000 reads as eighty to the file's readers. Only when an
// axis's numbers would show it, a thousand or more or with decimals,
// and not for a pie, which has no axis.
func (t *csvTable) localeNote(ys []int, kind string, carried bool) []string {
	if kind == "pie" || kind == "sparkline" || kind == "number" || carried {
		return nil
	}
	for _, i := range ys {
		if i >= len(t.numbers) || t.numbers[i].mark != ',' {
			continue
		}
		if t.peak(i) >= 1000 || t.places([]int{i})[0] > 0 {
			return []string{"the file writes its numbers 1.234,5, and an axis writes them the English way (80,000) unless told: csv `--locale de` (or es, fr, pt-br) writes it into the file, for 80.000"}
		}
	}
	return nil
}

// unlocalised is the note that --locale changes nothing drawn on a
// sankey or a treemap (t349): neither has an axis or month names, and
// their labels are csv's own, written as the file writes its numbers
// (t183). A bar chart had a note of how its axis and labels part, and
// these nothing, though the language is written into the file.
func unlocalised(ask csvAsk) []string {
	if ask.set.locale == "" {
		return nil
	}
	return []string{fmt.Sprintf("--locale %s changes nothing drawn on a %s: it has no axis, and its labels are csv's, written as the file writes its numbers", ask.set.locale, ask.kind)}
}
