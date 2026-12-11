package cli

import (
	"strings"
)

// Names with commas in them (t220). A spreadsheet writes a header such
// as "Boise, ID" quoted, and -y, --highlight, --order, --name, --mark,
// --scale and --ratio split their values at commas, so --highlight
// "Boise, ID" looked for Boise and for ID, and the refusal suggested what
// had been typed. A value is now read against the file's own names, its
// columns' and its cells': where pieces between commas make one of them
// together, the commas inside it are kept (nameComma), and splitList
// gives them back. Nothing need be quoted, and a list of such names after
// commas is read as well as one alone.

// nameComma stands for a comma inside a name in a list flag's value,
// once the value is read against the file (withNameCommas). It is a
// noncharacter, which no CSV holds.
const nameComma = "﷐"

// splitList is list's items between its commas, each with the commas of
// its name given back.
func splitList(list string) []string {
	items := strings.Split(list, ",")
	for i, item := range items {
		items[i] = strings.ReplaceAll(item, nameComma, ",")
	}
	return items
}

// keepCommas is name, its commas kept from splitList's split: a name put
// back into a list.
func keepCommas(name string) string { return strings.ReplaceAll(name, ",", nameComma) }

// commaNames is each name in t with a comma in it, lowercase: a column's
// and a cell's, trimmed. The others need no keeping.
func (t *csvTable) commaNames() map[string]bool {
	names := map[string]bool{}
	add := func(s string) {
		if s = strings.TrimSpace(s); strings.Contains(s, ",") {
			names[strings.ToLower(s)] = true
		}
	}
	for _, h := range t.header {
		add(h)
	}
	for _, row := range t.rows {
		for _, cell := range row {
			add(cell)
		}
	}
	return names
}

// withNameCommas is values, a list flag's, given once or more, as one
// list after commas with the commas inside each of names kept. With
// pairs, each item is KEY=VALUE (or KEY alone) and its key is the name,
// or two names with a slash between them (a band, a ratio); a key is
// never made of a piece with an = in it, so a=1,b=2 stays two.
func withNameCommas(values []string, names map[string]bool, pairs bool) string {
	out := make([]string, len(values))
	for v, value := range values {
		out[v] = value
		if len(names) == 0 || !strings.Contains(value, ",") {
			continue
		}
		pieces := strings.Split(value, ",")
		var items []string
		for i := 0; i < len(pieces); {
			last := i
			for k := len(pieces) - 1; k > i; k-- {
				if joinsName(pieces[i:k+1], names, pairs) {
					last = k
					break
				}
			}
			items = append(items, strings.Join(pieces[i:last+1], nameComma))
			i = last + 1
		}
		out[v] = strings.Join(items, ",")
	}
	return strings.Join(out, ",")
}

// joinsName is whether pieces, joined by their commas, are one name of
// names, or with pairs one item whose key is: the = in the last piece
// alone, or in none.
func joinsName(pieces []string, names map[string]bool, pairs bool) bool {
	item := strings.Join(pieces, ",")
	if !pairs {
		return names[strings.ToLower(strings.TrimSpace(item))]
	}
	if strings.Contains(strings.Join(pieces[:len(pieces)-1], ","), "=") {
		return false
	}
	key, _, _ := strings.Cut(item, "=")
	if names[strings.ToLower(strings.TrimSpace(key))] {
		return true
	}
	from, to, slashed := strings.Cut(key, "/")
	if !slashed || !strings.Contains(key, ",") {
		return false
	}
	side := func(s string) bool {
		s = strings.ToLower(strings.TrimSpace(s))
		return names[s] || !strings.Contains(s, ",")
	}
	return side(from) && side(to)
}
