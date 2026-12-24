package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/kmoneil/chartshot-cli/internal/api"
	"github.com/kmoneil/chartshot-cli/internal/cred"
	"github.com/kmoneil/chartshot-cli/internal/report"
)

var capabilitiesCommand = Command{
	Name:    "capabilities",
	Summary: "say what the server draws, what it does not, and each plan's limits",
	Help: "Prints what the server says it can do: the chart types and option keys it\n" +
		"reads, its themes, its defaults, each plan's limits, and what does not draw\n" +
		"here, a sentence each. It is the server's own answer, so it is current;\n" +
		"with --json it is that answer as it came.\n" +
		"\n" +
		"--limits prints each plan's limits alone, a chart's and a diagram's, and\n" +
		"marks the plan that holds for this caller when chartshot knows it: with\n" +
		"no key set, the anonymous one. With --json, it is those two as they came.\n" +
		"\n" +
		"--keys PATH prints the keys the object at PATH reads, and which of them\n" +
		"are objects with keys of their own, the paths to ask next: --keys\n" +
		"title.textStyle, --keys 'series[type=bar].label' (quoted, as a shell\n" +
		"reads brackets as a pattern), --keys xAxis.axisLabel; no PATH, the\n" +
		"option's top. A series is named by its type, and an index is left\n" +
		"out (xAxis[0] is xAxis). A key misspelt on the way is refused with\n" +
		"the one meant. A data item's keys are not listed. validate says it\n" +
		"after a key the server reads none of (W1001).\n" +
		"\n" +
		"The server says how long the answer may be kept (an hour), and it is kept\n" +
		"that long in the user's cache directory, so asking again costs nothing.\n" +
		"--fresh asks the server even so.",
	Bind: func(fs *flag.FlagSet) Run {
		fresh := fs.Bool("fresh", false, "ask the server, even when a copy it said may be kept is still current")
		limits := fs.Bool("limits", false, "print each plan's limits alone, for a chart and for a diagram, the caller's plan marked")
		keys := fs.Bool("keys", false, "print the keys an object of an option reads, at the PATH given after it (title.textStyle, series[type=bar].label; none for the top), and which are objects")
		net := bindNet(fs)
		return func(ctx context.Context, inv *Invocation) report.Report {
			switch {
			case *keys && *limits:
				return inv.usagef("--keys and --limits each print one part: give one")
			case *keys && len(inv.Args) > 1:
				return inv.usagef("--keys takes one PATH, and was given %d: %s", len(inv.Args), strings.Join(inv.Args, " "))
			case !*keys && len(inv.Args) > 0:
				return inv.usagef("takes no arguments, and was given: %s%s", strings.Join(inv.Args, " "), inv.looseSaid(inv.Args))
			}
			c, rep := net.client(inv)
			if rep != nil {
				return *rep
			}
			if *keys {
				return keysOf(ctx, c, strings.Join(inv.Args, ""))
			}
			raw, _, err := capabilitiesOf(ctx, c, *fresh, inv.now)
			if err != nil {
				return failure(err, c.BaseURL)
			}
			text := ""
			if *limits {
				raw, text, err = limitsOf(raw, keyless(inv, c.BaseURL))
			} else {
				text, err = capabilitiesText(raw)
			}
			if err != nil {
				return failure(&api.TransportError{Status: 200, Detail: "the server's capabilities could not be read: " + err.Error()}, c.BaseURL)
			}
			return report.Report{Capabilities: raw, Text: report.Lines(text)}
		}
	},
}

// keysOf is capabilities --keys PATH (t440): the keys the object at path
// reads, as the server lists them, its indices left out as the server
// names an object (xAxis[0].axisLabel is xAxis.axisLabel; a series is
// named by its type, which the server says). Without it, what a nested
// object reads, after an unknown key there (W1001), was found by trial.
func keysOf(ctx context.Context, c *api.Client, path string) report.Report {
	raw, err := c.Keys(ctx, keysPath(path))
	if err != nil {
		return failure(err, c.BaseURL)
	}
	text, err := keysText(raw)
	if err != nil {
		return failure(&api.TransportError{Status: 200, Detail: "the server's keys could not be read: " + err.Error()}, c.BaseURL)
	}
	return report.Report{Keys: raw, Text: report.Lines(text)}
}

// indexed is a list's index in a path, [0] of xAxis[0].
var indexed = regexp.MustCompile(`\[\d+\]`)

// keysPath is path as the server names an object: its indices left out
// but a series', which names no type, the server's to refuse with how.
func keysPath(path string) string {
	path = strings.TrimSpace(path)
	if strings.HasPrefix(path, "series[") && !strings.HasPrefix(path, "series[type=") {
		return path
	}
	return indexed.ReplaceAllString(path, "")
}

// keysText is the server's keys of an object as a reader takes them: the
// object and how many keys it reads, the keys wrapped, and which of them
// are objects, each a path to ask next.
func keysText(raw json.RawMessage) (string, error) {
	var k struct {
		Path    string   `json:"path"`
		Keys    []string `json:"keys"`
		Objects []string `json:"objects"`
		SameAs  string   `json:"sameAs"`
		ByName  bool     `json:"byName"`
	}
	if err := json.Unmarshal(raw, &k); err != nil {
		return "", err
	}
	var b strings.Builder
	// Whose the keys are: the object's own; or those of each object it
	// holds under a name the option makes up (rich: {"big": {...}}), or
	// of each item of a list. Said alike, rich read as an object with a
	// fontSize of its own (t507).
	what := k.Path + " reads"
	switch {
	case k.Path == "":
		what = "an option's top reads"
	case k.ByName:
		what = k.Path + " holds objects under names of your own, and each reads"
	case strings.HasSuffix(k.Path, ".data"):
		what = "an item of " + k.Path + ", where it is an object, reads"
	}
	fmt.Fprintf(&b, "%s %d %s", what, len(k.Keys), plural(len(k.Keys), "key", "keys"))
	if k.SameAs != "" {
		fmt.Fprintf(&b, ", %s's", k.SameAs)
	}
	b.WriteString(":\n")
	writeWrapped(&b, strings.Join(k.Keys, ", "))
	if len(k.Objects) > 0 {
		fmt.Fprintf(&b, "%s with keys of %s own, each a PATH for --keys:\n", plural(len(k.Objects), "an object", "objects"), plural(len(k.Objects), "its", "their"))
		writeWrapped(&b, strings.Join(k.Objects, " "))
	}
	return b.String(), nil
}

// writeWrapped writes s indented two spaces, in lines of 76 at most,
// broken at its spaces.
func writeWrapped(b *strings.Builder, s string) {
	line := ""
	for _, word := range strings.Fields(s) {
		if line != "" && len(line)+1+len(word) > 74 {
			b.WriteString("  " + line + "\n")
			line = ""
		}
		line = strings.TrimSpace(line + " " + word)
	}
	if line != "" {
		b.WriteString("  " + line + "\n")
	}
}

// limitsOf is the plans' limits out of the server's capabilities, for
// --limits (t300): as JSON, the answer cut to its plans and its diagrams'
// plans, each as it came and where it was, so that a path into the whole
// answer reads the same in this one; and as text, a table of each under a
// line saying which it is. With no key set (keyless), the anonymous
// plan's column is marked, and a line under them says why. Which plan a
// key is on is the server's to say, and it does not yet: with a key, no
// column is marked.
func limitsOf(raw json.RawMessage, keyless bool) (json.RawMessage, string, error) {
	charts, diagrams, err := plansIn(raw)
	if err != nil {
		return nil, "", err
	}
	var (
		cut  []string
		text strings.Builder
	)
	if charts != nil {
		cut = append(cut, `"plans":`+string(charts))
		if err := writeLimits(&text, "a chart's limits, each plan's:", charts, keyless); err != nil {
			return nil, "", fmt.Errorf("plans: %w", err)
		}
	}
	if diagrams != nil {
		if text.Len() > 0 {
			text.WriteString("\n")
		}
		cut = append(cut, `"diagrams":{"plans":`+string(diagrams)+"}")
		if err := writeLimits(&text, "a diagram's limits, each plan's (a diagram counts as a chart in the rates above):", diagrams, keyless); err != nil {
			return nil, "", fmt.Errorf("diagrams: %w", err)
		}
	}
	if keyless {
		text.WriteString("\nNo key is set, so the anonymous plan's limits are yours, counted for this address.\n")
	} else {
		text.WriteString("\nA key is set: which plan it is on, the server does not say yet.\n")
	}
	return json.RawMessage("{" + strings.Join(cut, ",") + "}"), text.String(), nil
}

// plansIn is the answer's plans, a chart's limits, and its diagrams'
// plans, each nil when it has none, and an error when it has neither.
func plansIn(raw json.RawMessage) (charts, diagrams json.RawMessage, err error) {
	if charts, err = fieldOf(raw, "plans"); err != nil {
		return nil, nil, err
	}
	if d, err := fieldOf(raw, "diagrams"); err == nil && d != nil {
		if diagrams, err = fieldOf(d, "plans"); err != nil {
			return nil, nil, fmt.Errorf("diagrams: %w", err)
		}
	}
	if charts == nil && diagrams == nil {
		return nil, nil, errors.New("it names no plan's limits")
	}
	return charts, diagrams, nil
}

// writeLimits writes plans as a table under title, a column a plan, the
// anonymous one marked as the caller's when keyless.
func writeLimits(w *strings.Builder, title string, plans json.RawMessage, keyless bool) error {
	table, err := columnsTable("limits", plans)
	if err != nil {
		return err
	}
	for i, plan := range table[0] {
		if keyless && i > 0 && plan == anonymousPlan {
			table[0][i] += " (yours)"
		}
	}
	w.WriteString(title + "\n")
	writeColumns(w, table)
	return nil
}

// anonymousPlan is the plan that holds where no key is sent.
const anonymousPlan = "anonymous"

// keyless is whether no key is set for the server at base: in neither
// CHARTSHOT_KEY nor the credentials file. A key that cannot be read is
// not none: it is the request's to refuse.
func keyless(inv *Invocation, base string) bool {
	found, err := cred.Default(inv.Getenv).For(base)
	return err == nil && found == nil
}

// fieldOf is the value of the field called name in an object, nil when
// it has none.
func fieldOf(raw json.RawMessage, name string) (json.RawMessage, error) {
	fields, err := objectFields(raw)
	if err != nil {
		return nil, err
	}
	for _, f := range fields {
		if f.name == name {
			return f.value, nil
		}
	}
	return nil, nil
}

// capabilitiesOf is the server's capabilities: the copy kept while the
// server said it may be, or unless fresh, and otherwise its answer, then
// kept. asked is whether the server was asked. now is the run's clock.
func capabilitiesOf(ctx context.Context, c *api.Client, fresh bool, now func() time.Time) (raw json.RawMessage, asked bool, err error) {
	if !fresh {
		if raw = kept(c.BaseURL, answerCapabilities, now()); raw != nil {
			return raw, false, nil
		}
	}
	raw, age, err := c.Capabilities(ctx)
	if err != nil {
		return nil, true, err
	}
	at := now()
	keep(c.BaseURL, answerCapabilities, raw, at.Add(age), at)
	return raw, true, nil
}

// answer names one of the server's answers that is kept: its directory
// under the cache, and the file's name after the server's ("" for none).
type answer struct{ dir, name string }

// answerCapabilities is GET /v1/capabilities, kept as it always was.
var answerCapabilities = answer{dir: "capabilities"}

// copyOf is the file an answer from a server is kept in, under the user's
// cache directory, named for the server's host and port, so that a dev
// server's answer is never taken for the public one's:
// capabilities/https_charts.littleguy.dev.json, or
// examples/https_charts.littleguy.dev/bar.json. "" when there is no cache
// directory, or the name is not one a file may safely have.
func copyOf(base string, a answer) string {
	dir, err := os.UserCacheDir()
	if err != nil {
		return ""
	}
	u, err := url.Parse(base)
	if err != nil || u.Host == "" {
		return ""
	}
	server := strings.NewReplacer(":", "_", "/", "_", `\`, "_").Replace(u.Scheme + "_" + u.Host)
	if a.name == "" {
		return filepath.Join(dir, "chartshot", a.dir, server+".json")
	}
	if !safeName(a.name) {
		return ""
	}
	return filepath.Join(dir, "chartshot", a.dir, server, a.name+".json")
}

// safeName is whether a name from the server, an example's slug, may name
// a file: lower-case letters, digits and dashes, not first, and not long.
func safeName(s string) bool {
	if s == "" || len(s) > 100 || s[0] == '-' {
		return false
	}
	for _, c := range []byte(s) {
		if (c < 'a' || c > 'z') && (c < '0' || c > '9') && c != '-' {
			return false
		}
	}
	return true
}

// keptCopy is how an answer is kept.
type keptCopy struct {
	// Server is the address it came from.
	Server string `json:"server"`
	// Until is when the server said it stops being current.
	Until time.Time `json:"until"`
	// Answer is its body, byte for byte: as a string, since JSON kept as
	// JSON is written back compacted, and an example's option is printed
	// laid out as the server wrote it.
	Answer string `json:"answer"`
}

// kept is the server's answer as it was kept, or nil when there is none
// still current. A copy that cannot be read is no copy, and so is one
// kept in the shape before the answer was a string.
func kept(base string, a answer, now time.Time) []byte {
	path := copyOf(base, a)
	if path == "" {
		return nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var k keptCopy
	if json.Unmarshal(data, &k) != nil || k.Server != base || !now.Before(k.Until) || k.Answer == "" {
		return nil
	}
	return []byte(k.Answer)
}

// keep keeps an answer until the time the server gave, if that is after
// now. Keeping is a convenience, so a failure to keep one is not
// reported: the next run asks the server again.
func keep(base string, a answer, body []byte, until, now time.Time) {
	path := copyOf(base, a)
	if path == "" || !until.After(now) {
		return
	}
	writeKept(path, keptCopy{Server: base, Until: until.UTC(), Answer: string(body)})
}

// writeKept writes v to path as JSON, whole or not at all, and makes the
// directory it goes in. It says only whether it was written: what is kept
// is a convenience, and a failure is not reported.
func writeKept(path string, v any) bool {
	data, err := json.Marshal(v)
	if err != nil || os.MkdirAll(filepath.Dir(path), 0o700) != nil {
		return false
	}
	file, err := create(path)
	if err != nil {
		return false
	}
	defer file.discard()
	return file.commit(append(data, '\n')) == nil
}

// notDrawnHere names the fields of the server's answer that are about
// drawings no command here makes yet: the text leaves them out, so as not
// to offer what chartshot cannot do, and --json keeps them. None now:
// diagrams are render's and validate's.
var notDrawnHere = map[string]bool{}

// capabilitiesText is the server's answer as text: each field on a line
// of its own, the plans' limits as a table, and what does not draw as a
// list at the end. It reads the answer by its shapes and not a copy of
// its fields, so a field the server adds is printed too: a list of
// objects as a table, a list of sentences a line each, and an object
// holding either as a section of its own, laid out the same way.
func capabilitiesText(raw json.RawMessage) (string, error) {
	fields, err := objectFields(raw)
	if err != nil {
		return "", err
	}
	var (
		rows     [][]string
		tail     strings.Builder
		sentence []string
	)
	for _, f := range fields {
		switch {
		case notDrawnHere[f.name]:
		case f.name == "unsupported":
			if err := json.Unmarshal(f.value, &sentence); err != nil {
				return "", fmt.Errorf("unsupported: %w", err)
			}
		case sentencesOf(f.value) != nil:
			tail.WriteString("\n  " + f.name + "\n")
			for _, s := range sentencesOf(f.value) {
				tail.WriteString("    - " + s + "\n")
			}
		case isTable(f.value):
			table, err := tableOf(f.name, f.value)
			if err != nil {
				return "", fmt.Errorf("%s: %w", f.name, err)
			}
			tail.WriteString("\n")
			writeTable(&tail, table)
		case holdsTables(f.value):
			text, err := sectionText(f.name, f.value)
			if err != nil {
				return "", err
			}
			tail.WriteString(text)
		default:
			text, err := inline(f.value)
			if err != nil {
				return "", fmt.Errorf("%s: %w", f.name, err)
			}
			rows = append(rows, []string{f.name, text})
		}
	}
	var b strings.Builder
	writeColumns(&b, rows)
	b.WriteString(tail.String())
	if len(sentence) > 0 {
		b.WriteString("\nwhat does not draw here:\n")
		for _, s := range sentence {
			b.WriteString("  - " + s + "\n")
		}
	}
	return b.String(), nil
}

// sectionText is the field called name, an object that holdsTables, as a
// section of its own: its name, then its fields laid out as the answer's
// are, further in.
func sectionText(name string, raw json.RawMessage) (string, error) {
	text, err := capabilitiesText(raw)
	if err != nil {
		return "", fmt.Errorf("%s: %w", name, err)
	}
	var b strings.Builder
	b.WriteString("\n  " + name + "\n")
	for line := range strings.Lines(text) {
		if line != "\n" {
			line = "  " + line
		}
		b.WriteString(line)
	}
	return b.String(), nil
}

// sentencesOf is a value that is a list of sentences, each a string with
// a space in it that ends with a full stop, and nil for any other: the
// diagrams' differences (t249), which joined with commas, as a list of
// names is, ran together into one line.
func sentencesOf(raw json.RawMessage) []string {
	var list []string
	if json.Unmarshal(raw, &list) != nil || len(list) == 0 {
		return nil
	}
	for _, s := range list {
		if !strings.Contains(s, " ") || !strings.HasSuffix(s, ".") {
			return nil
		}
	}
	return list
}

// isTable is whether a value prints as a table: an object whose values
// are all objects (the plans), or a list of objects, neither empty.
func isTable(raw json.RawMessage) bool {
	raw = bytes.TrimSpace(raw)
	var values []json.RawMessage
	switch {
	case len(raw) > 0 && raw[0] == '[':
		if json.Unmarshal(raw, &values) != nil {
			return false
		}
	default:
		fields, err := objectFields(raw)
		if err != nil {
			return false
		}
		for _, f := range fields {
			values = append(values, f.value)
		}
	}
	for _, v := range values {
		if v = bytes.TrimSpace(v); len(v) == 0 || v[0] != '{' {
			return false
		}
	}
	return len(values) > 0
}

// holdsTables is whether a value is an object with a table in it, at any
// depth.
func holdsTables(raw json.RawMessage) bool {
	fields, err := objectFields(raw)
	if err != nil {
		return false
	}
	for _, f := range fields {
		if isTable(f.value) || holdsTables(f.value) {
			return true
		}
	}
	return false
}

// tableOf is the field called name, which isTable, as a table: a list's
// objects a row each, and an object's a column each (a row for each of
// their names), so that the plans are columns and their limits rows. The
// top left cell names the rows.
func tableOf(name string, raw json.RawMessage) ([][]string, error) {
	if raw = bytes.TrimSpace(raw); raw[0] == '[' {
		return listTable(name, raw)
	}
	if name == "plans" {
		name = "limits"
	}
	return columnsTable(name, raw)
}

// wideTable is the widest line a table is laid out in columns for. The
// maps' regions, every country of the world in one cell, ran thousands
// of characters on a line, each map's sentence padded to the longest.
const wideTable = 120

// writeTable prints a table in columns, or a block a row where columns
// would run past wideTable.
func writeTable(b *strings.Builder, table [][]string) {
	if tooWide(table) {
		writeBlocks(b, table)
		return
	}
	writeColumns(b, table)
}

// tooWide is whether a table laid out in columns has a line past
// wideTable.
func tooWide(table [][]string) bool {
	var b strings.Builder
	writeColumns(&b, table)
	for line := range strings.Lines(b.String()) {
		if utf8.RuneCountInString(strings.TrimSuffix(line, "\n")) > wideTable {
			return true
		}
	}
	return false
}

// writeBlocks prints a table a row at a time, for one too wide for
// columns: the top left cell, then each row's name, and under it each of
// its cells after its column's name, further in. A blank cell is left out.
func writeBlocks(b *strings.Builder, table [][]string) {
	head := table[0]
	width := 0
	for _, name := range head[1:] {
		width = max(width, len(name))
	}
	b.WriteString("  " + head[0] + "\n")
	for _, row := range table[1:] {
		b.WriteString("    " + row[0] + "\n")
		for j, cell := range row[1:] {
			if cell != "" {
				fmt.Fprintf(b, "      %-*s  %s\n", width, head[j+1], cell)
			}
		}
	}
}

// listTable is a list of objects, a row for each and a column for each
// name in them, in the order they first appear. The first is the row's
// own name, under corner.
func listTable(corner string, raw json.RawMessage) ([][]string, error) {
	var items []json.RawMessage
	if err := json.Unmarshal(raw, &items); err != nil {
		return nil, err
	}
	var names []string
	cells := make([]map[string]string, len(items))
	for i, item := range items {
		fields, err := objectFields(item)
		if err != nil {
			return nil, err
		}
		cells[i] = map[string]string{}
		for _, f := range fields {
			if !slices.Contains(names, f.name) {
				names = append(names, f.name)
			}
			if cells[i][f.name], err = inline(f.value); err != nil {
				return nil, err
			}
		}
	}
	if len(names) == 0 {
		return [][]string{{corner}}, nil
	}
	table := [][]string{append([]string{corner}, names[1:]...)}
	for _, c := range cells {
		row := make([]string, len(names))
		for j, n := range names {
			row[j] = c[n]
		}
		table = append(table, row)
	}
	return table, nil
}

// columnsTable is an object of objects, a column for each and a row for
// each name in them, under corner.
func columnsTable(corner string, raw json.RawMessage) ([][]string, error) {
	plans, err := objectFields(raw)
	if err != nil {
		return nil, err
	}
	header := []string{corner}
	var names []string
	values := map[string][]string{}
	for _, p := range plans {
		header = append(header, p.name)
		limits, err := objectFields(p.value)
		if err != nil {
			return nil, err
		}
		for _, l := range limits {
			if _, ok := values[l.name]; !ok {
				names = append(names, l.name)
			}
			text, err := inline(l.value)
			if err != nil {
				return nil, err
			}
			for len(values[l.name]) < len(header)-2 {
				values[l.name] = append(values[l.name], "")
			}
			values[l.name] = append(values[l.name], text)
		}
	}
	table := [][]string{header}
	for _, n := range names {
		table = append(table, append([]string{n}, values[n]...))
	}
	return table, nil
}

// inline is a value on one line: a list joined with commas, an object
// as its names and values, null as "none".
func inline(raw json.RawMessage) (string, error) {
	raw = bytes.TrimSpace(raw)
	switch {
	case len(raw) == 0:
		return "", errors.New("no value")
	case string(raw) == "null":
		return "none", nil
	case raw[0] == '"':
		var s string
		err := json.Unmarshal(raw, &s)
		return s, err
	case raw[0] == '[':
		var list []json.RawMessage
		if err := json.Unmarshal(raw, &list); err != nil {
			return "", err
		}
		parts := make([]string, len(list))
		for i, v := range list {
			text, err := inline(v)
			if err != nil {
				return "", err
			}
			parts[i] = text
		}
		return strings.Join(parts, ", "), nil
	case raw[0] == '{':
		fields, err := objectFields(raw)
		if err != nil {
			return "", err
		}
		parts := make([]string, len(fields))
		for i, f := range fields {
			text, err := inline(f.value)
			if err != nil {
				return "", err
			}
			parts[i] = f.name + " " + text
		}
		return strings.Join(parts, ", "), nil
	default:
		// A number or a boolean, as the server wrote it.
		return string(raw), nil
	}
}

// field is one name and value of a JSON object.
type field struct {
	name  string
	value json.RawMessage
}

// objectFields is a JSON object's fields in the order they were written,
// which a Go map would lose.
func objectFields(raw json.RawMessage) ([]field, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	if t, err := dec.Token(); err != nil || t != json.Delim('{') {
		return nil, errors.New("not a JSON object")
	}
	var fields []field
	for dec.More() {
		t, err := dec.Token()
		if err != nil {
			return nil, err
		}
		name, _ := t.(string)
		var value json.RawMessage
		if err := dec.Decode(&value); err != nil {
			return nil, err
		}
		fields = append(fields, field{name, value})
	}
	return fields, nil
}
