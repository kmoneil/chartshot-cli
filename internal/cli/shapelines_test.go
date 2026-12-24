package cli

import (
	"bytes"
	"os"
	"slices"
	"strings"
	"testing"
)

// A cell of a table written another way than a CSV is named by the line
// of the file its row is on: the rows were written out as a CSV and the
// lines of that one said, 3 for line 8 of indented JSON (t566).
func TestCSVNamesTheFilesOwnLines(t *testing.T) {
	for name, c := range map[string]struct {
		in   string
		line string
	}{
		"indented JSON":         {"[\n {\n  \"a\": \"x\",\n  \"b\": 1\n },\n {\n  \"a\": \"y\",\n  \"b\": \"oops\"\n }\n]\n", "6"},
		"JSON on one line":      {`[{"a":"x","b":1},{"a":"y","b":"oops"}]`, "1"},
		"lists of JSON":         {"\n\n[[\"a\",\"b\"],\n[\"x\",1],\n[\"y\",\"oops\"]]", "5"},
		"JSON under a key":      {"{\"page\": 1,\n\"note\": \"[\\n,\",\n\"data\": [\n{\"a\":\"x\",\"b\":1}\n,\n{\"a\":\"y\",\"b\":\"oops\"}\n]}", "6"},
		"a key of no name":      {"{\"\": [\n{\"a\":\"x\",\"b\":1},\n{\"a\":\"y\",\"b\":\"oops\"}]}", "3"},
		"a key written twice":   {"{\"data\": [{\"a\":\"x\"}],\n\"data\": [\n{\"a\":\"x\",\"b\":1},\n{\"a\":\"y\",\"b\":\"oops\"}]}", "4"},
		"an object a line":      {"{\"a\":\"x\",\"b\":1}\n\n{\"a\":\"y\",\"b\":\"oops\"}\n", "3"},
		"a Markdown table":      {"\n| a | b |\n|---|---|\n| x | 1 |\n| y | oops |\n", "5"},
		"columns lined up":      {"a   b\n\nx   1\ny   oops\n", "4"},
		"a CSV":                 {"a,b\n\nx,1\ny,oops\n", "4"},
		"a CSV of CR line ends": {"a,b\rx,1\ry,oops\r", "3"},
	} {
		r := csvIn(c.in, "-y", "b")
		if r.code != 3 || !strings.Contains(r.stderr, "line "+c.line) || !strings.Contains(r.stderr, `"oops"`) {
			t.Errorf("%s: exit %d, want line %s: %s", name, r.code, c.line, r.stderr)
		}
	}
}

// What a table is written as is taken for what it is (t566).
func TestCSVReadsEachFormOfATable(t *testing.T) {
	for name, c := range map[string]struct{ in, drawn, note string }{
		"a rule of one dash":        {"| a | b |\n| - | - |\n| x | 1 |\n| y | 2 |\n", `["x","y"] "b"[1,2]`, "read as a Markdown table, 2 rows of 2 columns"},
		"a row of gaps":             {"| a | b |\n| :-: | -: |\n| x | 1 |\n| - | - |\n| y | 2 |\n", `["x","-","y"] "b"[1,null,2]`, "read as a Markdown table, 3 rows of 2 columns"},
		"a pipe in a cell":          {"| a | b |\n|---|---|\n| x\\|z | 1 |\n| y\\\\ | 2 |\n", `["x|z","y\\\\"] "b"[1,2]`, "read as a Markdown table, 2 rows of 2 columns"},
		"no pipe at the end":        {"| a | b\n|---|---\n| x | 1\n| y | 2\n", `["x","y"] "b"[1,2]`, "read as a Markdown table, 2 rows of 2 columns"},
		"CR line ends":              {"a,b\rx,1\ry,2\r", `["x","y"] "b"[1,2]`, ""},
		"a list of one key before":  {`{"meta":[{"id":1}],"data":[{"a":"x","b":1},{"a":"y","b":2}]}`, `["x","y"] "b"[1,2]`, "read as JSON, the rows under data, 2 rows of 2 columns"},
		"a list of one key after":   {`{"data":[{"a":"x","b":1},{"a":"y","b":2}],"meta":[{"id":1}]}`, `["x","y"] "b"[1,2]`, "read as JSON, the rows under data, 2 rows of 2 columns"},
		"two tables, and the first": {`{"data":[{"a":"x","b":1}],"more":[{"c":"y","d":2}]}`, `["x"] "b"[1]`, "read as JSON, the rows under data, 1 row of 2 columns"},
		"spaces before a JSON cell": {`[{"a":"  x","b":1},{"a":"y","b":2}]`, `["x","y"] "b"[1,2]`, "read as JSON, 2 rows of 2 columns"},
	} {
		r := csvIn(c.in, "--type", "bar")
		o := chartOf(optionOf(t, r))
		if got := jsonOf(path(t, o, "xAxis", "data")) + " " + namesAndData(t, r); got != c.drawn || c.note != "" && !strings.Contains(r.stderr, "chartshot csv: "+c.note+"\n") {
			t.Errorf("%s: %s, want %s\n%s", name, got, c.drawn, r.stderr)
		}
	}
}

// A column whose name is the whole of a file is named by its start: 20 MB
// on one line were 20 MB on stderr (t566).
func TestCSVSaysNoMoreThanItCan(t *testing.T) {
	long := strings.Repeat("x", 300_000)
	for in, args := range map[string][]string{
		long + "\n1\n":          nil,
		"m," + long + "\na,1\n": {"-y", "b"},
		"n," + long + "\nb,2\n": nil,
	} {
		inTempDir(t, map[string]string{"long.csv": in})
		for _, asked := range [][]string{args, append(slices.Clone(args), "--json")} {
			r := chartshot(append([]string{"csv", "long.csv", "-o", "o.json"}, asked...)...)
			// --json holds the option too, where one is written.
			if len(r.stderr) > 10*longestSaid || len(r.stdout) > 10*longestSaid && r.code != 4 || !strings.Contains(r.stderr+r.stdout, "xxx") {
				t.Errorf("%.6s %s: exit %d, %d bytes of stderr, %d of stdout", in, asked, r.code, len(r.stderr), len(r.stdout))
			}
		}
		_ = os.Remove("o.json")
	}
}

// FuzzTableRecords holds that each row of a table written another way has
// a line, one of the file's, and none is before the row above's.
func FuzzTableRecords(f *testing.F) {
	for _, in := range []string{
		`[{"a":1},{"b":2}]`, "[[1,2],\n[3,4],[]]", "{\"d\":[{\"a\":1}],\"d\":[[1],\n[2]]}", "\xef\xbb\xbf\n{\"a\":1}\n\n{\"a\":2}",
		"| a |\n| - |\n| \\| |\n", "a -> b\n\nb -> c", "a  b\n1  2\n", "{\"a\":[],\"b\":[{}]}", "{\"\":[{}]}", "[{\"a\":\"\\n\"},\r{\"a\":1}]", "a,b\r1,2\r",
	} {
		f.Add([]byte(in))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		data = lineEnds(data)
		found, _, bad := tableRecords(data)
		if bad != "" || found.rows == nil {
			return
		}
		if len(found.lines) != len(found.rows) {
			t.Fatalf("%q: %d lines of %d rows", data, len(found.lines), len(found.rows))
		}
		if !slices.IsSorted(found.lines) || found.lines[0] < 1 || found.lines[len(found.lines)-1] > 1+bytes.Count(data, []byte("\n")) {
			t.Errorf("%q: lines %v", data, found.lines)
		}
	})
}
