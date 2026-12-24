package cli

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// asCSV is data as csv reads it, where it is a table written another
// way: JSON (a list of objects, a row each; a list of lists, the first
// its header; an object whose one list is either), a JSON object a line
// (NDJSON), a Markdown table, edges written a -> b, or columns lined up
// with spaces, as a terminal prints one. Each is what a tool or an API gives where a
// spreadsheet gives a CSV, and a script was written to turn it into one
// (t259). The note says what it was read as; "" and data as it is for a
// CSV, or anything else, which csv's own reading then judges.
func asCSV(data []byte) (out []byte, note, bad string) {
	records, kind, bad := jsonRecords(data)
	if bad != "" {
		return nil, "", bad
	}
	if records == nil {
		records, kind = markdownRecords(data)
	}
	if records == nil {
		records, kind = arrowRecords(data)
	}
	if records == nil {
		records, kind = spacedRecords(data)
	}
	if len(records) < 2 {
		return data, "", ""
	}
	var b bytes.Buffer
	w := csv.NewWriter(&b)
	for _, r := range records {
		_ = w.Write(r)
	}
	w.Flush()
	return b.Bytes(), fmt.Sprintf("read as %s, %s of %s", kind, count(len(records)-1, "row"), count(len(records[0]), "column")), ""
}

// noTable is what is wrong with JSON that holds no table.
const noTable = "is JSON with no table in it: csv reads a list of objects, a row each ([{\"month\": \"Jan\", \"users\": 120}, ...]), a list of lists under a header, or an object a line"

// jsonRecords is data's rows where it is JSON, the header first, and
// what kind it is; or what is wrong with JSON that csv makes no table of.
// All are empty of data that is not JSON.
func jsonRecords(data []byte) (rows [][]string, kind, bad string) {
	trimmed := bytes.TrimSpace(bytes.TrimPrefix(data, []byte("\xef\xbb\xbf")))
	if len(trimmed) == 0 || trimmed[0] != '[' && trimmed[0] != '{' {
		return nil, "", ""
	}
	if v, ok := wholeJSON(trimmed); ok {
		if rows, bad := tableIn(v); bad != noTable {
			return rows, "JSON", bad
		}
		// One object: a table under one of its keys ({"data": [...]}),
		// the first that holds one.
		for _, e := range objOf(v) {
			if rows, bad := tableIn(e.v); bad != noTable {
				return rows, "JSON, the rows under " + e.k, bad
			}
		}
		return nil, "", noTable
	}
	// An object a line.
	var objects []any
	for line := range bytes.Lines(trimmed) {
		if len(bytes.TrimSpace(line)) == 0 {
			continue
		}
		v, ok := wholeJSON(bytes.TrimSpace(line))
		if _, isObj := v.(obj); !ok || !isObj {
			return nil, "", ""
		}
		objects = append(objects, v)
	}
	rows, bad = tableIn(objects)
	return rows, "JSON, an object a line", bad
}

// wholeJSON is data as one JSON value, its objects in the order written,
// and whether the whole of it is one.
func wholeJSON(data []byte) (any, bool) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	v, err := ordered(dec)
	if err != nil {
		return nil, false
	}
	_, err = dec.Token()
	return v, err != nil
}

// tableIn is the rows of a JSON value that is a table: a list of
// objects, whose keys are the columns in the order first met, or a list
// of lists, the first the header; or what is wrong with it, noTable for
// any other. Objects of a few KB that shared no key were a table of a row
// and a column for each, and gigabytes of nothing (t557).
func tableIn(v any) (rows [][]string, bad string) {
	list, ok := v.([]any)
	if !ok || len(list) == 0 {
		return nil, noTable
	}
	if _, lists := list[0].([]any); lists {
		rows := make([][]string, 0, len(list))
		for _, r := range list {
			cells, ok := r.([]any)
			if !ok {
				return nil, noTable
			}
			row := make([]string, len(cells))
			for i, c := range cells {
				row[i] = jsonCell(c)
			}
			rows = append(rows, row)
		}
		return rows, tooFew(rows)
	}
	var keys []string
	for _, r := range list {
		o, ok := r.(obj)
		if !ok {
			return nil, noTable
		}
		for _, e := range o {
			keys = append(keys, e.k)
		}
	}
	header := distinct(keys)
	if int64(len(list))*int64(len(header))-int64(len(keys)) > maxMade {
		return nil, fmt.Sprintf("is JSON whose %s objects share few of their %s keys, and each key is a column: csv makes no table of so many empty cells, so pick the keys to draw first",
			thousands(len(list)), thousands(len(header)))
	}
	at := namesAt(header)
	rows = append(rows, header)
	for _, r := range list {
		row := make([]string, len(header))
		// The first of a key written twice, from the last back.
		for _, e := range slices.Backward(r.(obj)) {
			row[at[e.k]] = jsonCell(e.v)
		}
		rows = append(rows, row)
	}
	return rows, tooFew(rows)
}

// tooFew is noTable of rows that are a header alone.
func tooFew(rows [][]string) string {
	if len(rows) < 2 {
		return noTable
	}
	return ""
}

// jsonCell is a JSON value as a cell: a text as it is, a number as it
// is written, nothing for null, and a list or an object as its JSON.
func jsonCell(v any) string {
	switch v := v.(type) {
	case nil:
		return ""
	case string:
		return v
	case json.Number:
		return string(v)
	}
	var b strings.Builder
	writeJSON(&b, v)
	return b.String()
}

// markdownRule is the line under a Markdown table's header: | --- | :-: |.
var markdownRule = regexp.MustCompile(`^\|?\s*:?-{2,}:?\s*(\|\s*:?-{2,}:?\s*)*\|?$`)

// markdownRecords is data's rows where it is a Markdown table: lines of
// cells between pipes, the rule under the header left out.
func markdownRecords(data []byte) ([][]string, string) {
	var rows [][]string
	ruled := false
	for line := range strings.Lines(string(data)) {
		line = strings.TrimSpace(line)
		switch {
		case line == "":
			continue
		case !strings.HasPrefix(line, "|"):
			return nil, ""
		case markdownRule.MatchString(line):
			ruled = true
			continue
		}
		cells := strings.Split(strings.TrimSuffix(strings.TrimPrefix(line, "|"), "|"), "|")
		for i := range cells {
			cells[i] = strings.TrimSpace(strings.ReplaceAll(cells[i], `\|`, "|"))
		}
		rows = append(rows, cells)
	}
	if !ruled {
		return nil, ""
	}
	return rows, "a Markdown table"
}

// arrow is what stands between the two names of an edge written as one.
var arrow = regexp.MustCompile(`\s*(?:-{1,2}>|=>|→)\s*`)

// arrowRecords is data's rows where every line is an edge, a -> b, as a
// list of what depends on what is often written: a row each, under from
// and to, as such a list has no header. Divided by its spaces it lost its
// first edge to one, and the arrow was the name each depended on (t485).
// A file of commas, semicolons or tabs is a table, whatever its cells.
func arrowRecords(data []byte) ([][]string, string) {
	if _, width := delimiter(data); width > 0 {
		return nil, ""
	}
	rows := [][]string{{"from", "to"}}
	for line := range strings.Lines(strings.TrimPrefix(string(data), "\ufeff")) {
		if line = strings.TrimSpace(line); line == "" {
			continue
		}
		ends := arrow.Split(line, -1)
		if len(ends) != 2 {
			return nil, ""
		}
		from, to := strings.TrimSpace(ends[0]), strings.TrimSpace(ends[1])
		if from == "" || to == "" {
			return nil, ""
		}
		rows = append(rows, []string{from, to})
	}
	return rows, "edges, a name -> a name each"
}

// wideGap is two spaces or more, or a tab: what lies between the columns
// of a table lined up for a terminal, where a cell may hold one space.
var wideGap = regexp.MustCompile(`\s{2,}|\t`)

// spacedRecords is data's rows where its columns are divided by spaces
// and no line holds a comma, a semicolon or a tab between cells: by
// gaps of two spaces or more where every line then has as many cells,
// two at least, and else by any space where every line does.
func spacedRecords(data []byte) ([][]string, string) {
	if _, width := delimiter(data); width > 0 {
		return nil, ""
	}
	var lines []string
	for line := range strings.Lines(string(data)) {
		if strings.TrimSpace(line) != "" {
			lines = append(lines, strings.TrimSpace(line))
		}
	}
	for _, split := range []func(string) []string{
		func(l string) []string { return wideGap.Split(l, -1) },
		strings.Fields,
	} {
		rows := make([][]string, len(lines))
		for i, l := range lines {
			rows[i] = split(l)
		}
		if len(rows) >= 2 && len(rows[0]) >= 2 && !slices.ContainsFunc(rows, func(r []string) bool { return len(r) != len(rows[0]) }) {
			return rows, "columns divided by spaces"
		}
	}
	return nil, ""
}
