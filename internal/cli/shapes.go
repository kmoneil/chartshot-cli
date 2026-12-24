package cli

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strings"

	"github.com/kmoneil/chartshot-cli/internal/report"
)

// records is a file's rows, the header among them, each with the line of
// the file it starts on; comma is what divides their cells, and width how
// many most of them have, 0 for none.
type records struct {
	rows  [][]string
	lines []int
	comma rune
	width int
}

// tableRecords is data's rows where it is a table written another way
// than a CSV: JSON (a list of objects, a row each; a list of lists, the
// first its header; an object whose one list is either), a JSON object a
// line (NDJSON), a Markdown table, edges written a -> b, or columns lined
// up with spaces, as a terminal prints one. Each is what a tool or an API
// gives where a spreadsheet gives a CSV, and a script was written to turn
// it into one (t259). The note says what it was read as; no rows are of a
// CSV, or anything else, which csv's own reading then judges.
func tableRecords(data []byte) (found records, note, bad string) {
	found, kind, bad := jsonRecords(data)
	if bad != "" {
		return records{}, "", bad
	}
	for _, read := range []func([]byte) (records, string){markdownRecords, arrowRecords, spacedRecords} {
		if found.rows == nil {
			found, kind = read(data)
		}
	}
	if len(found.rows) < 2 {
		return records{}, "", ""
	}
	for _, r := range found.rows {
		leadingTrimmed(r)
	}
	found.comma, found.width = ',', len(found.rows[0])
	return found, fmt.Sprintf("read as %s, %s of %s", kind, count(len(found.rows)-1, "row"), count(found.width, "column")), ""
}

// dividedRecords is data's rows as a CSV's, its cells divided by what
// most lines agree on (delimiter).
func dividedRecords(data []byte, shown string) (records, *report.Report) {
	var found records
	found.comma, found.width = delimiter(data)
	r := csv.NewReader(bytes.NewReader(data))
	r.Comma = found.comma
	// A space after a comma is skipped, so that a, "b, c" is a quoted cell.
	// The reader skips a tab as such a space too, so in a file of tabs two
	// were read as one and an empty cell was lost (t341): there each
	// cell's leading space is cut once it is read (leadingTrimmed).
	r.TrimLeadingSpace = r.Comma != '\t'
	// Rows may be of any length until the header is found: a title above
	// it is often one cell. Under it, footer judges a row of another
	// length.
	r.FieldsPerRecord = -1
	for {
		record, err := r.Read()
		if errors.Is(err, io.EOF) {
			return found, nil
		}
		var pe *csv.ParseError
		if errors.As(err, &pe) {
			return records{}, invalidCSV(fmt.Sprintf("%s, line %d, column %d: %s", shown, pe.Line, pe.Column, pe.Err), "")
		}
		if err != nil {
			return records{}, invalidCSV(shown+": "+err.Error(), "")
		}
		line, _ := r.FieldPos(0)
		if !r.TrimLeadingSpace {
			leadingTrimmed(record)
		}
		found.rows, found.lines = append(found.rows, record), append(found.lines, line)
	}
}

// lineEnds is data with a line feed at the end of each line, where it has
// none and ends them with a carriage return alone, as Excel's "CSV
// (Macintosh)" does: a file of one line, it was a header with no rows.
func lineEnds(data []byte) []byte {
	if bytes.IndexByte(data, '\n') >= 0 {
		return data
	}
	return bytes.ReplaceAll(data, []byte("\r"), []byte("\n"))
}

// noTable is what is wrong with JSON that holds no table.
const noTable = "is JSON with no table in it: csv reads a list of objects, a row each ([{\"month\": \"Jan\", \"users\": 120}, ...]), a list of lists under a header, or an object a line"

// jsonRecords is data's rows where it is JSON, the header first, and
// what kind it is; or what is wrong with JSON that csv makes no table of.
// All are empty of data that is not JSON.
func jsonRecords(data []byte) (found records, kind, bad string) {
	trimmed := bytes.TrimSpace(bytes.TrimPrefix(data, []byte("\xef\xbb\xbf")))
	if len(trimmed) == 0 || trimmed[0] != '[' && trimmed[0] != '{' {
		return records{}, "", ""
	}
	first := 1 + bytes.Count(data[:bytes.IndexByte(data, trimmed[0])], []byte("\n"))
	if v, ok := wholeJSON(trimmed); ok {
		rows, bad := tableIn(v)
		key, kind := "", "JSON"
		if bad == noTable {
			rows, key, bad = tableUnder(objOf(v))
			kind = "JSON, the rows under " + key
		}
		if bad != "" {
			return records{}, "", bad
		}
		return records{rows: rows, lines: itemLines(trimmed, key, first, len(rows))}, kind, ""
	}
	// An object a line.
	var objects []any
	var lines []int
	n := first - 1
	for line := range bytes.Lines(trimmed) {
		n++
		if line = bytes.TrimSpace(line); len(line) == 0 {
			continue
		}
		v, ok := wholeJSON(line)
		if _, isObj := v.(obj); !ok || !isObj {
			return records{}, "", ""
		}
		objects, lines = append(objects, v), append(lines, n)
	}
	rows, bad := tableIn(objects)
	return records{rows: rows, lines: underHeader(lines, len(rows))}, "JSON, an object a line", bad
}

// tableUnder is the table under one of o's keys ({"data": [...]}), and
// the key: the first of two columns or more, or else the first there is.
// Beside its rows an answer may list what it was asked, [{"id": 1}], and
// that was the file's one column (t566).
func tableUnder(o obj) (rows [][]string, key, bad string) {
	bad = noTable
	for _, e := range o {
		found, wrong := tableIn(e.v)
		if wrong == noTable || rows != nil && len(found) > 0 && len(found[0]) < 2 {
			continue
		}
		if rows, key, bad = found, e.k, wrong; bad != "" || len(rows[0]) > 1 {
			break
		}
	}
	return rows, key, bad
}

// itemLines is the line each of rows' rows starts on, from the list data
// is, or that under key, the last of the name as ordered reads it. first
// is the line data starts on.
func itemLines(data []byte, key string, first, rows int) []int {
	list, line := data, first
	if data[0] == '{' {
		dec := json.NewDecoder(bytes.NewReader(data))
		_, _ = dec.Token() // {
		for dec.More() {
			var value json.RawMessage
			k, _ := dec.Token()
			if dec.Decode(&value) != nil {
				break
			}
			if k == key {
				list, line = value, first+bytes.Count(data[:int(dec.InputOffset())-len(value)], []byte("\n"))
			}
		}
	}
	lines := make([]int, 0, rows)
	dec := json.NewDecoder(bytes.NewReader(list))
	_, _ = dec.Token() // [
	for counted := 0; dec.More(); {
		var item json.RawMessage
		if dec.Decode(&item) != nil {
			break
		}
		at := int(dec.InputOffset()) - len(item)
		line, counted = line+bytes.Count(list[counted:at], []byte("\n")), at
		lines = append(lines, line)
	}
	return underHeader(lines, rows)
}

// underHeader is lines, those of a table's items, for its rows: one more
// where the header is the keys of them, and is on the first's.
func underHeader(lines []int, rows int) []int {
	if len(lines) > 0 && len(lines) < rows {
		return slices.Insert(lines, 0, lines[0])
	}
	return lines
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

// markdownRule is the line under a Markdown table's header: | --- | :-: |,
// of one dash or more a column.
var markdownRule = regexp.MustCompile(`^\|?\s*:?-+:?\s*(\|\s*:?-+:?\s*)*\|?$`)

// markdownRecords is data's rows where it is a Markdown table: lines of
// cells between pipes, the rule under the header left out. Under another
// row, dashes alone are a row of gaps where each is one.
func markdownRecords(data []byte) (records, string) {
	var found records
	ruled, n := false, 0
	for line := range strings.Lines(string(data)) {
		n++
		line = strings.TrimSpace(line)
		switch {
		case line == "":
			continue
		case !strings.HasPrefix(line, "|"):
			return records{}, ""
		case markdownRule.MatchString(line) && (len(found.rows) == 1 && !ruled || strings.Contains(line, "--")):
			ruled = true
			continue
		}
		found.rows, found.lines = append(found.rows, pipeCells(line)), append(found.lines, n)
	}
	if !ruled {
		return records{}, ""
	}
	return found, "a Markdown table"
}

// pipeCells is the cells of a line of a Markdown table, which starts with
// a pipe and may end with one: \| is a pipe in a cell, and parts none.
func pipeCells(line string) []string {
	var cells []string
	var cell strings.Builder
	open := false
	for i := 1; i < len(line); i++ {
		switch {
		case line[i] == '|':
			cells = append(cells, strings.TrimSpace(cell.String()))
			cell.Reset()
			open = false
			continue
		case line[i] == '\\' && i+1 < len(line) && line[i+1] == '|':
			i++
		}
		cell.WriteByte(line[i])
		open = true
	}
	if open {
		cells = append(cells, strings.TrimSpace(cell.String()))
	}
	return cells
}

// arrow is what stands between the two names of an edge written as one.
var arrow = regexp.MustCompile(`\s*(?:-{1,2}>|=>|→)\s*`)

// arrowRecords is data's rows where every line is an edge, a -> b, as a
// list of what depends on what is often written: a row each, under from
// and to, as such a list has no header. Divided by its spaces it lost its
// first edge to one, and the arrow was the name each depended on (t485).
// A file of commas, semicolons or tabs is a table, whatever its cells.
func arrowRecords(data []byte) (records, string) {
	if _, width := delimiter(data); width > 0 {
		return records{}, ""
	}
	found, n := records{rows: [][]string{{"from", "to"}}, lines: []int{1}}, 0
	for line := range strings.Lines(strings.TrimPrefix(string(data), "\ufeff")) {
		n++
		if line = strings.TrimSpace(line); line == "" {
			continue
		}
		ends := arrow.Split(line, -1)
		if len(ends) != 2 {
			return records{}, ""
		}
		from, to := strings.TrimSpace(ends[0]), strings.TrimSpace(ends[1])
		if from == "" || to == "" {
			return records{}, ""
		}
		found.rows, found.lines = append(found.rows, []string{from, to}), append(found.lines, n)
	}
	return found, "edges, a name -> a name each"
}

// wideGap is two spaces or more, or a tab: what lies between the columns
// of a table lined up for a terminal, where a cell may hold one space.
var wideGap = regexp.MustCompile(`\s{2,}|\t`)

// spacedRecords is data's rows where its columns are divided by spaces
// and no line holds a comma, a semicolon or a tab between cells: by
// gaps of two spaces or more where every line then has as many cells,
// two at least, and else by any space where every line does.
func spacedRecords(data []byte) (records, string) {
	if _, width := delimiter(data); width > 0 {
		return records{}, ""
	}
	var lines []string
	var numbers []int
	n := 0
	for line := range strings.Lines(string(data)) {
		if n++; strings.TrimSpace(line) != "" {
			lines, numbers = append(lines, strings.TrimSpace(line)), append(numbers, n)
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
			return records{rows: rows, lines: numbers}, "columns divided by spaces"
		}
	}
	return records{}, ""
}
