package cli

import (
	"fmt"
	"strconv"
	"strings"
	"testing"
)

// A cell is read as a spreadsheet in any country writes a number, with
// the decimal mark its file has (t55). Each spelling here was refused, or
// read a thousand times off, before.
func TestCellReadsNumbersAsSpreadsheetsWriteThem(t *testing.T) {
	const gap, no = "gap", "no"
	for _, c := range []struct {
		s    string
		mark rune
		want string // the number, gap, or no for not a number
	}{
		{"12", '.', "12"}, {" -3.5 ", '.', "-3.5"}, {"45%", '.', "45"}, {"1.5E+03", '.', "1500"}, {".5", '.', "0.5"},
		// Groups of thousands, each country's way.
		{"12,500", '.', "12500"}, {"1,234,567.89", '.', "1234567.89"}, {"12,500", ',', "12.5"},
		{"1.234,56", ',', "1234.56"}, {"1.234", ',', "1234"}, {"1.234.567", ',', "1234567"},
		{"1 234,56", ',', "1234.56"}, {"1 234,56", ',', "1234.56"}, {"1 234,56", ',', "1234.56"},
		{"1'234.56", '.', "1234.56"}, {"1’234.56", '.', "1234.56"}, {"1,23,456.78", '.', "123456.78"},
		{"12,5 %", ',', "12.5"}, {"1,5E+03", ',', "1500"},
		// Currency, and negatives as accountants and SAP write them.
		{"$1,234.50", '.', "1234.5"}, {"-$5", '.', "-5"}, {"$-5", '.', "-5"}, {"1.234,50 €", ',', "1234.5"},
		{"€ -5", '.', "-5"}, {"CHF 1'234.50", '.', "1234.5"}, {"R$ 1.234,56", ',', "1234.56"}, {"12 kr", ',', "12"},
		{"(1,234.50)", '.', "-1234.5"}, {"1234-", '.', "-1234"}, {"−3.5", '.', "-3.5"}, {"–3.5", '.', "-3.5"},
		// No value: each a gap.
		{"", '.', gap}, {"NA", '.', gap}, {"n.a.", '.', gap}, {"-", '.', gap}, {"\u2014", '.', gap}, {":", '.', gap},
		{"#N/A", '.', gap}, {"n.v.", ',', gap}, {"k.A.", ',', gap}, {"#DIV/0!", '.', gap}, {"#value!", '.', gap}, {"Err:502", '.', gap},
		// Not numbers, or not with this mark.
		{"1,5", '.', no}, {"3.14", ',', no}, {"1,2,3", '.', no}, {"0,500", '.', no}, {"1 23", '.', no},
		{"1'234,5.6", '.', no}, {"--5", '.', no}, {"(5", '.', no}, {"12 kg", '.', no}, {"Q1", '.', no},
		{"10:30", '.', no}, {"2026-03-01", '.', no}, {"'12", '.', no}, {"$", '.', no}, {"0x1p-2", '.', no},
	} {
		v, isGap, ok := cell(c.s, c.mark)
		got := strconv.FormatFloat(v, 'f', -1, 64)
		switch {
		case !ok:
			got = no
		case isGap:
			got = gap
		}
		if got != c.want {
			t.Errorf("cell(%q, %q) = %s, want %s", c.s, c.mark, got, c.want)
		}
	}
}

// Which decimal mark a cell needs: one only a point reads, one only a
// comma reads, or one either reads, the same or differently.
func TestMarkOfSaysWhichMarkACellNeeds(t *testing.T) {
	for _, c := range []struct {
		s         string
		mark      rune
		ambiguous bool
	}{
		{"3.14", '.', false}, {"1,234.5", '.', false}, {"1,234,567", '.', false}, {"1'234.56", '.', false},
		{"0.500", '.', false}, {"1,23,456", '.', false},
		{"1,5", ',', false}, {"1.234,5", ',', false}, {"1.234.567", ',', false}, {"1 234,5", ',', false}, {"0,500", ',', false},
		{"12,500", 0, true}, {"1.234", 0, true}, {"$12,500", 0, true},
		{"12", 0, false}, {"1 234", 0, false}, {"-", 0, false}, {"Payments", 0, false},
	} {
		if mark, ambiguous := markOf(c.s); mark != c.mark || ambiguous != c.ambiguous {
			t.Errorf("markOf(%q) = %q, %v; want %q, %v", c.s, mark, ambiguous, c.mark, c.ambiguous)
		}
	}
}

// numberStyle is how a country's spreadsheet writes a number.
type numberStyle struct {
	name         string
	group        string // between groups of thousands
	decimal      rune
	indian       bool
	before, sign string // a currency before it, and how it is negative: "-", "()", or "-after"
	after        string // a currency or percent after it
}

var numberStyles = []numberStyle{
	{name: "US", group: ",", decimal: '.'},
	{name: "US money", group: ",", decimal: '.', before: "$", sign: "()"},
	{name: "German", group: ".", decimal: ','},
	{name: "German money", group: ".", decimal: ',', after: " €"},
	{name: "French", group: " ", decimal: ','},
	{name: "French, no-break space", group: " ", decimal: ',', after: " %"},
	{name: "Swiss", group: "'", decimal: '.', before: "CHF "},
	{name: "Indian", group: ",", decimal: '.', indian: true, before: "₹"},
	{name: "SAP", group: "", decimal: ',', sign: "-after"},
	{name: "plain", group: "", decimal: '.'},
}

// write is whole and hundredths as style writes them.
func (style numberStyle) write(whole uint64, hundredths uint8, negative bool) string {
	s := strconv.FormatUint(whole, 10)
	if style.group != "" && len(s) > 3 {
		// The last three, and before them threes, or India's twos.
		head, groups := s[:len(s)-3], []string{s[len(s)-3:]}
		size := 3
		if style.indian {
			size = 2
		}
		for len(head) > size {
			groups = append([]string{head[len(head)-size:]}, groups...)
			head = head[:len(head)-size]
		}
		s = strings.Join(append([]string{head}, groups...), style.group)
	}
	if hundredths > 0 {
		s += fmt.Sprintf("%c%02d", style.decimal, hundredths%100)
	}
	s = style.before + s + style.after
	switch {
	case !negative:
	case style.sign == "()":
		s = "(" + s + ")"
	case style.sign == "-after":
		s += "-"
	default:
		s = "-" + s
	}
	return s
}

// A number written as any country's spreadsheet writes it reads back as
// itself with that country's decimal mark, and is never taken as needing
// the other one: a file of one country's numbers cannot be read as
// another's.
func FuzzNumberStyles(f *testing.F) {
	for _, s := range []struct {
		whole      uint64
		hundredths uint8
	}{{0, 5}, {12, 0}, {12500, 0}, {1234, 56}, {1234567, 89}, {100, 0}, {999, 99}, {1000, 0}, {123456789012, 34}} {
		for i := range numberStyles {
			f.Add(s.whole, s.hundredths, uint8(i), false)
			f.Add(s.whole, s.hundredths, uint8(i), true)
		}
	}
	f.Fuzz(func(t *testing.T, whole uint64, hundredths uint8, which uint8, negative bool) {
		whole %= 1e15
		hundredths %= 100
		style := numberStyles[int(which)%len(numberStyles)]
		text := style.write(whole, hundredths, negative)
		want, _ := strconv.ParseFloat(fmt.Sprintf("%d.%02d", whole, hundredths), 64)
		if negative {
			want = -want
		}
		if v, gap, ok := cell(text, style.decimal); !ok || gap || v != want {
			t.Errorf("%s: cell(%q, %q) = %v, gap %v, ok %v; want %v", style.name, text, style.decimal, v, gap, ok, want)
		}
		other := map[rune]rune{'.': ',', ',': '.'}[style.decimal]
		if mark, _ := markOf(text); mark == other {
			t.Errorf("%s: %q is taken as needing a decimal %c", style.name, text, other)
		}
	})
}
