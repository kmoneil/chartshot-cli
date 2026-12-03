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
	"strings"
	"time"

	"github.com/kmoneil/chartshot-cli/internal/api"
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
		"The server says how long the answer may be kept (an hour), and it is kept\n" +
		"that long in the user's cache directory, so asking again costs nothing.\n" +
		"--fresh asks the server even so.",
	Bind: func(fs *flag.FlagSet) Run {
		fresh := fs.Bool("fresh", false, "ask the server, even when a copy it said may be kept is still current")
		net := bindNet(fs)
		return func(ctx context.Context, inv *Invocation) report.Report {
			if len(inv.Args) > 0 {
				return inv.usagef("takes no arguments, and was given: %s", strings.Join(inv.Args, " "))
			}
			c, rep := net.client(inv)
			if rep != nil {
				return *rep
			}
			raw, _, err := capabilitiesOf(ctx, c, *fresh, inv.now)
			if err != nil {
				return failure(err, c.BaseURL)
			}
			text, err := capabilitiesText(raw)
			if err != nil {
				return failure(&api.TransportError{Status: 200, Detail: "the server's capabilities could not be read: " + err.Error()}, c.BaseURL)
			}
			return report.Report{Capabilities: raw, Text: text}
		}
	},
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
	data, err := json.Marshal(keptCopy{Server: base, Until: until.UTC(), Answer: string(body)})
	if err != nil || os.MkdirAll(filepath.Dir(path), 0o700) != nil {
		return
	}
	file, err := create(path)
	if err != nil {
		return
	}
	defer file.discard()
	_ = file.commit(append(data, '\n'))
}

// capabilitiesText is the server's answer as text: each field on a line
// of its own, the plans' limits as a table, and what does not draw as a
// list at the end. It reads the answer by its shapes and not a copy of
// its fields, so a field the server adds is printed too.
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
		case f.name == "unsupported":
			if err := json.Unmarshal(f.value, &sentence); err != nil {
				return "", fmt.Errorf("unsupported: %w", err)
			}
		case f.name == "plans":
			table, err := plansTable(f.value)
			if err != nil {
				return "", fmt.Errorf("plans: %w", err)
			}
			tail.WriteString("\n")
			writeColumns(&tail, table)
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

// plansTable is the plans' limits, a row for each limit and a column for
// each plan.
func plansTable(raw json.RawMessage) ([][]string, error) {
	plans, err := objectFields(raw)
	if err != nil {
		return nil, err
	}
	header := []string{"limits"}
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
