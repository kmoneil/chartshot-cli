package cli

import (
	"cmp"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/kmoneil/chartshot-cli/internal/report"
)

// render --html --table (t160): the images laid out as a table, a row a
// name, for a page that shows a set of tiles. Two runs of the status
// tiles wrote that table by hand, after csv -d had made each column's
// sparkline and its number tile and render -d had drawn them.

// tableRow is one row of --table's: its name, and the tag of each kind
// of image in it, by kind ("" a column's own file, tileSuffix its tile).
type tableRow struct {
	name  string
	cells map[string]string
}

// imageTable is the tag of each input drawn, as tagsOf writes it, laid
// out in an HTML <table>: a row for each name, its name in the row's
// first cell. An input named as csv -d names a number tile, NAME-number,
// is in NAME's row, after its sparkline, NAME; any other is a row of its
// own. A row is named as its file, or as the one series of a sparkline
// it holds, which is the column's name as the CSV writes it (p95 (ms)
// where its file is p95-ms). A row with no image of a kind the others
// have, or whose image was not drawn, has an empty cell there, so the
// columns line up. Its first row heads the columns (headingOf); and the
// rows from a directory csv -d wrote are in its order (inOrderFiles),
// which said says where it moved them.
func imageTable(jobs []job, rows []report.Input, drawn []report.Report, asked batch) (table string, said []string) {
	order, byKey, heads := imageRows(jobs, tagsOf(jobs, rows, drawn, asked.alt, asked.src, asked.classes))
	order, said = inOrderFiles(order)
	headings := []string{"Name"}
	for _, kind := range []string{"", tileSuffix} {
		if heads[kind] != nil {
			headings = append(headings, columnHeading(kind, heads[kind]))
		}
	}
	if asked.headings != nil {
		headings = asked.headings
	}
	var b strings.Builder
	b.WriteString("<table>\n<thead><tr>")
	for _, h := range headings {
		b.WriteString(`<th scope="col">` + htmlText(strings.TrimSpace(h)) + "</th>")
	}
	b.WriteString("</tr></thead>\n")
	for _, key := range order {
		row := byKey[key]
		b.WriteString(`<tr><th scope="row">` + htmlText(row.name) + "</th>")
		for _, kind := range []string{"", tileSuffix} {
			if heads[kind] != nil {
				b.WriteString("<td>" + row.cells[kind] + "</td>")
			}
		}
		b.WriteString("</tr>\n")
	}
	b.WriteString("</table>\n")
	return b.String(), said
}

// headingsMistake is what is wrong with --headings for jobs' table, or
// "": a heading for each of its columns, the names' and one for each
// kind of image (tableKinds).
func headingsMistake(jobs []job, headings []string) string {
	kinds := tableKinds(jobs)
	if want := 1 + len(kinds); len(headings) != want {
		return fmt.Sprintf("--headings gives %d, and the table has %d columns, the names, then %s: give one for each, in that order",
			len(headings), want, listed(kinds))
	}
	return ""
}

// tableKinds is the columns of images jobs' table has after its names,
// as a heading list says them: sparklines or charts, then number tiles.
func tableKinds(jobs []job) []string {
	var own, tiles bool
	for _, j := range jobs {
		if j.dark || j.narrow {
			continue
		}
		_, tile := strings.CutSuffix(strings.TrimSuffix(j.input, filepath.Ext(j.input)), tileSuffix)
		own, tiles = own || !tile, tiles || tile
	}
	var kinds []string
	if own {
		kinds = append(kinds, "charts")
	}
	if tiles {
		kinds = append(kinds, "number tiles")
	}
	return kinds
}

// imageRows is imageTable's rows: each one's key, in the order of its
// first input; the row of each; and the heading each input of a kind
// would give its column (headingOf), by kind.
func imageRows(jobs []job, tags []string) ([]string, map[string]*tableRow, map[string][]string) {
	var order []string
	byKey := map[string]*tableRow{}
	heads := map[string][]string{}
	for i, j := range jobs {
		if j.dark || j.narrow {
			continue
		}
		stem := strings.TrimSuffix(j.input, filepath.Ext(j.input))
		key, tile := strings.CutSuffix(stem, tileSuffix)
		kind := ""
		if tile {
			kind = tileSuffix
		}
		name := filepath.Base(key)
		if row := byKey[key]; row != nil && row.has(kind) {
			// A second of the same name and kind: a row of its own.
			key += "\x00" + j.input
		}
		row := byKey[key]
		if row == nil {
			row = &tableRow{name: name, cells: map[string]string{}}
			byKey[key] = row
			order = append(order, key)
		}
		option := optionIn(j.input)
		if !tile {
			row.name = cmp.Or(soleSeries(option), row.name)
		}
		heads[kind] = append(heads[kind], headingOf(tile, option))
		row.cells[kind] = tags[i]
	}
	return order, byKey, heads
}

// A table's headings (t206): the run that wrote its own page wanted a
// row of them. A column of csv's sparklines is a trend; of its tiles,
// what they all are, the sum of a column's rows or its mean or newest,
// as each one's description says (tileSaid); and else a chart or a
// number.
var tileHow = regexp.MustCompile(`, the (sum|mean) of its [0-9]+ rows?$|, the (newest), at `)

// headingOf is the heading an input of a tile or not, whose option is
// option, would give its column.
func headingOf(tile bool, option []byte) string {
	if !tile {
		if isSparkline(option) {
			return "Trend"
		}
		return "Chart"
	}
	m := tileHow.FindStringSubmatch(describedAs(option))
	if m == nil {
		return "Number"
	}
	how := m[1] + m[2]
	return strings.ToUpper(how[:1]) + how[1:]
}

// columnHeading is the heading of a column of kind whose inputs give
// heads: theirs where they agree, and what any of its kind is where not.
func columnHeading(kind string, heads []string) string {
	for _, h := range heads {
		if h != heads[0] {
			return map[string]string{"": "Chart", tileSuffix: "Number"}[kind]
		}
	}
	return heads[0]
}

// isSparkline is whether option is csv's sparkline: one line, with its
// x axis hidden.
func isSparkline(option []byte) bool {
	var o struct {
		XAxis struct {
			Show *bool `json:"show"`
		} `json:"xAxis"`
		Series []struct {
			Type string `json:"type"`
		} `json:"series"`
	}
	return json.Unmarshal(option, &o) == nil && len(o.Series) == 1 && o.Series[0].Type == "line" &&
		o.XAxis.Show != nil && !*o.XAxis.Show
}

// inOrderFiles is the rows' keys with those of a directory that holds
// csv -d's orderFile put in its order, in the places they held, any it
// does not name after the rest; the others stay where they were. said
// names each order file that moved a row.
func inOrderFiles(keys []string) (order, said []string) {
	slots := map[string][]int{}
	var dirs []string
	for n, key := range keys {
		dir := filepath.Dir(keyPath(key))
		if slots[dir] == nil {
			dirs = append(dirs, dir)
		}
		slots[dir] = append(slots[dir], n)
	}
	order = slices.Clone(keys)
	for _, dir := range dirs {
		file := filepath.Join(dir, orderFile)
		rank := ranksIn(file)
		if rank == nil {
			continue
		}
		at := func(key string) int {
			if r, ok := rank[filepath.Base(keyPath(key))]; ok {
				return r
			}
			return len(rank)
		}
		mine := make([]string, len(slots[dir]))
		for k, s := range slots[dir] {
			mine[k] = keys[s]
		}
		slices.SortStableFunc(mine, func(a, b string) int { return cmp.Compare(at(a), at(b)) })
		for k, s := range slots[dir] {
			order[s] = mine[k]
		}
		if !slices.Equal(order, keys) && !slices.Contains(said, file) {
			said = append(said, "the rows are in the order "+filepath.ToSlash(file)+" gives, as csv -d wrote it, not as given: edit it for another")
		}
	}
	return order, said
}

// keyPath is a row's key less what tells two inputs of one name apart.
func keyPath(key string) string {
	path, _, _ := strings.Cut(key, "\x00")
	return path
}

// ranksIn is the place of each name file lists, a line each, from 0; nil
// where it cannot be read.
func ranksIn(file string) map[string]int {
	data, err := os.ReadFile(file)
	if err != nil {
		return nil
	}
	rank := map[string]int{}
	for _, line := range strings.Split(string(data), "\n") {
		if name := strings.TrimSpace(line); name != "" {
			if _, seen := rank[name]; !seen {
				rank[name] = len(rank)
			}
		}
	}
	return rank
}

// has is whether the row holds an input of kind, drawn or not.
func (r *tableRow) has(kind string) bool {
	_, ok := r.cells[kind]
	return ok
}

// optionIn is the option in the file input, a level down in a body;
// nil where it cannot be read.
func optionIn(input string) []byte {
	data, err := os.ReadFile(input)
	if err != nil {
		return nil
	}
	if file, bad := asBody(data, input); bad == nil {
		return file.option
	}
	return data
}

// soleSeries is the name of the one series option draws, a sparkline's
// its column's, on one line; "" where it draws another number of series
// or has none named.
func soleSeries(option []byte) string {
	var o struct {
		Series []struct {
			Name string `json:"name"`
		} `json:"series"`
	}
	if json.Unmarshal(option, &o) != nil || len(o.Series) != 1 {
		return ""
	}
	return strings.Join(strings.Fields(o.Series[0].Name), " ")
}
