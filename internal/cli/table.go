package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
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
// columns line up.
func imageTable(jobs []job, rows []report.Input, drawn []report.Report, alt string) string {
	tags := tagsOf(jobs, rows, drawn, alt)
	var order []string
	byKey := map[string]*tableRow{}
	kinds := map[string]bool{}
	for i, j := range jobs {
		if j.dark {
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
		if !tile {
			row.name = oneSeriesName(j.input, row.name)
		}
		kinds[kind] = true
		row.cells[kind] = tags[i]
	}
	var b strings.Builder
	b.WriteString("<table>\n")
	for _, key := range order {
		row := byKey[key]
		b.WriteString(`<tr><th scope="row">` + htmlText(row.name) + "</th>")
		for _, kind := range []string{"", tileSuffix} {
			if kinds[kind] {
				b.WriteString("<td>" + row.cells[kind] + "</td>")
			}
		}
		b.WriteString("</tr>\n")
	}
	b.WriteString("</table>\n")
	return b.String()
}

// has is whether the row holds an input of kind, drawn or not.
func (r *tableRow) has(kind string) bool {
	_, ok := r.cells[kind]
	return ok
}

// oneSeriesName is the name of the one series the chart in the file input
// draws, a sparkline's its column's; or name, where it draws another
// number of series or has none named.
func oneSeriesName(input, name string) string {
	data, err := os.ReadFile(input)
	if err != nil {
		return name
	}
	if file, bad := asBody(data, input); bad == nil {
		data = file.option
	}
	if one := soleSeries(data); one != "" {
		return one
	}
	return name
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
