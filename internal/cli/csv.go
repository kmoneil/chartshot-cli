package cli

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/kmoneil/chartshot-cli/internal/exitcode"
	"github.com/kmoneil/chartshot-cli/internal/report"
)

var csvCommand = Command{
	Name:    "csv",
	Summary: "an option from a CSV file's columns, to check and draw",
	Args:    "FILE",
	Help: "Prints an option on stdout with a CSV file's columns as its series,\n" +
		"ready for validate and render, so a table of numbers never has to be\n" +
		"typed out as JSON:\n" +
		"\n" +
		"    chartshot csv signups.csv -o signups.json\n" +
		"    chartshot csv signups.csv | chartshot render - -o signups.png\n" +
		"\n" +
		"The first row names the columns. -x is the column along the x axis, the\n" +
		"first when not given; -y the columns drawn, every one but x that holds\n" +
		"numbers when not given. --type is line when x holds dates, months or\n" +
		"years, and bar otherwise. Dates (2026-01-05, 2026-01-05 08:30, 2026-01)\n" +
		"go on a time axis, spaced by time; anything else is a label, in the\n" +
		"file's order. An empty cell, NA or null is a gap. The delimiter is a\n" +
		"comma, a semicolon or a tab, whichever the first line has most of.\n" +
		"stderr says what was read and drawn as what, and when one series is so\n" +
		"much smaller than another that it would read flat beside it. Nothing\n" +
		"is sent: it needs no network.",
	Bind: func(fs *flag.FlagSet) Run {
		x := fs.String("x", "", "the `COLUMN` along the x axis (the first when not given)")
		y := fs.String("y", "", "the `COLUMNS` to draw, comma-separated (every one but x that holds numbers when not given)")
		kind := fs.String("type", "", "the chart's `TYPE`: "+strings.Join(csvTypes, ", ")+" (line for dates, months or years; bar otherwise)")
		title := fs.String("title", "", "the chart's `TITLE` (one series' name when not given)")
		out := fs.String("o", "", "write the option to `FILE`, .json, in place of stdout")
		return func(_ context.Context, inv *Invocation) report.Report {
			switch len(inv.Args) {
			case 1:
			case 0:
				return inv.usagef("needs the CSV file, or - for stdin")
			default:
				return inv.usagef("reads one CSV a call, and was given %d: %s", len(inv.Args), strings.Join(inv.Args, " "))
			}
			if rep := csvOutput(inv, inv.Args[0], *out); rep != nil {
				return *rep
			}
			if *kind != "" && !slices.Contains(csvTypes, *kind) {
				rep := inv.usagef("no type `%s`%s", *kind, didYouMean(nearest(*kind, csvTypes)))
				rep.Error.Hint = "the types are " + strings.Join(csvTypes, ", ")
				return rep
			}
			table, bad := readCSV(inv, inv.Args[0])
			if bad != nil {
				return *bad
			}
			rep := fromCSV(inv, table, *x, *y, *kind, *title)
			if rep.Error != nil || *out == "" || *out == "-" {
				return rep
			}
			return writeOption(*out, rep)
		}
	},
}

// csvOutput refuses an -o that would overwrite the CSV, or that names an
// image: what csv writes is the option, and render draws it.
func csvOutput(inv *Invocation, in, out string) *report.Report {
	if out == "" || out == "-" {
		return nil
	}
	switch strings.ToLower(filepath.Ext(out)) {
	case ".png", ".svg":
		rep := inv.usagef("-o %s names an image, and csv writes the option, which is JSON", out)
		rep.Error.Hint = fmt.Sprintf("chartshot csv %s -o %s.json, then chartshot render %s.json -o %s",
			in, strings.TrimSuffix(out, filepath.Ext(out)), strings.TrimSuffix(out, filepath.Ext(out)), out)
		return &rep
	}
	if in != "-" {
		a, aerr := os.Stat(in)
		b, berr := os.Stat(out)
		if aerr == nil && berr == nil && os.SameFile(a, b) {
			rep := inv.usagef("-o %s is the CSV it reads, and would be overwritten", out)
			return &rep
		}
	}
	return nil
}

// writeOption puts the option csv made in the file out, as render puts an
// image: whole, or not at all.
func writeOption(out string, rep report.Report) report.Report {
	fail := func(err error) report.Report {
		bad := unwritable(out, err)
		bad.Error.Title = "The option could not be written"
		return bad
	}
	file, err := create(out)
	if err != nil {
		return fail(err)
	}
	defer file.discard()
	if err := file.commit([]byte(rep.Text)); err != nil {
		return fail(err)
	}
	rep.Outputs = []report.Output{{Path: out, Format: "json", Bytes: int64(len(rep.Text))}}
	rep.Text = fmt.Sprintln(out)
	return rep
}

// csvTypes is what --type takes: the forms a table of columns draws as,
// each the style of the example of its name.
var csvTypes = []string{"line", "bar", "stacked-bars", "line-stacked", "bar-horizontal", "scatter", "pie"}

// palette is the site's series colours, in order: the guide's (`chartshot
// skill choose`), checked to stay apart for colour-blind readers.
var palette = []string{"#2f6fe4", "#d07a12", "#0f9a7c", "#7c62e6", "#d8467b", "#1a8fc0", "#d8433a"}

// csvTable is a CSV file read whole: its header and its rows, each as
// long as the header.
type csvTable struct {
	// shown is the file as an error names it: its path, or stdin.
	shown  string
	header []string
	rows   [][]string
	// lines is the line each row starts on, for an error to point at.
	lines []int
}

// readCSV reads the CSV from the file name, or from stdin for "-". A report
// is returned in its place when it cannot be read (exit 2) or is not a
// table (exit 3).
func readCSV(inv *Invocation, name string) (*csvTable, *report.Report) {
	var (
		data []byte
		err  error
	)
	shown := name
	if name == "-" {
		shown = "stdin"
		data, err = io.ReadAll(io.LimitReader(inv.Stdin, maxOption+1))
	} else {
		data, err = readFile(name)
	}
	switch {
	case err != nil:
		return nil, csvUnreadable(fmt.Sprintf("%s could not be read: %s", shown, pathReason(err)))
	case len(data) > maxOption:
		return nil, csvUnreadable(fmt.Sprintf("%s is larger than %d MB, far more than a chart can draw", shown, maxOption>>20))
	}
	data = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))
	if bytes.HasPrefix(data, []byte("\xff\xfe")) || bytes.HasPrefix(data, []byte("\xfe\xff")) {
		return nil, invalidCSV(shown+" is UTF-16 text", "save it as UTF-8")
	}

	r := csv.NewReader(bytes.NewReader(data))
	r.Comma = delimiter(data)
	r.TrimLeadingSpace = true
	t := &csvTable{shown: shown}
	for {
		record, err := r.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		var pe *csv.ParseError
		if errors.As(err, &pe) && errors.Is(pe.Err, csv.ErrFieldCount) {
			return nil, invalidCSV(fmt.Sprintf("%s, line %d: %d fields, and the header has %d", shown, pe.StartLine, len(record), len(t.header)), "")
		}
		if errors.As(err, &pe) {
			return nil, invalidCSV(fmt.Sprintf("%s, line %d, column %d: %s", shown, pe.Line, pe.Column, pe.Err), "")
		}
		if err != nil {
			return nil, invalidCSV(shown+": "+err.Error(), "")
		}
		line, _ := r.FieldPos(0)
		if t.header == nil {
			for i, h := range record {
				h = strings.TrimSpace(h)
				if h == "" {
					h = fmt.Sprintf("column %d", i+1)
				}
				t.header = append(t.header, h)
			}
			continue
		}
		t.rows = append(t.rows, record)
		t.lines = append(t.lines, line)
	}
	switch {
	case t.header == nil:
		return nil, invalidCSV(shown+" is empty", "")
	case len(t.header) < 2:
		return nil, invalidCSV(shown+" has one column, "+t.header[0]+": a chart needs a column of labels or dates and one of numbers", "")
	case len(t.rows) == 0:
		return nil, invalidCSV(shown+" has no rows under its header", "")
	}
	return t, nil
}

// delimiter is the comma, semicolon or tab the first line has most of,
// a comma when it has none.
func delimiter(data []byte) rune {
	first, _, _ := bytes.Cut(data, []byte("\n"))
	best, most := ',', 0
	for _, d := range []rune{',', ';', '\t'} {
		if n := bytes.Count(first, []byte(string(d))); n > most {
			best, most = d, n
		}
	}
	return best
}

func csvUnreadable(detail string) *report.Report {
	return &report.Report{Exit: exitcode.File, Error: &report.Error{
		Code:   report.CodeUnreadableInput,
		Title:  "The CSV could not be read",
		Detail: detail,
	}}
}

func invalidCSV(detail, hint string) *report.Report {
	return &report.Report{Exit: exitcode.MalformedInput, Error: &report.Error{
		Code:   report.CodeInvalidCSV,
		Title:  "The CSV is not a table of columns",
		Detail: detail,
		Hint:   hint,
	}}
}

// cell is a CSV cell read as a number. gap is an empty cell, NA, N/A, null
// or NaN; ok is whether it is a number or a gap.
func cell(s string) (v float64, gap, ok bool) {
	s = strings.TrimSpace(s)
	switch strings.ToLower(s) {
	case "", "na", "n/a", "null", "nan":
		return 0, true, true
	}
	s = strings.TrimSuffix(s, "%")
	if thousands.MatchString(s) {
		s = strings.ReplaceAll(s, ",", "")
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsInf(f, 0) || math.IsNaN(f) {
		return 0, false, false
	}
	return f, false, true
}

// thousands is a number written with commas between its thousands, 12,500.
var thousands = regexp.MustCompile(`^[+-]?\d{1,3}(,\d{3})+(\.\d+)?$`)

// numeric is whether every cell of column i is a number or a gap, and at
// least one a number.
func (t *csvTable) numeric(i int) bool {
	found := false
	for _, row := range t.rows {
		_, gap, ok := cell(row[i])
		if !ok {
			return false
		}
		found = found || !gap
	}
	return found
}

// timeLayouts are the dates a time axis takes, the ISO 8601 forms a CSV
// writes them in. One without a zone is UTC.
var timeLayouts = []string{
	"2006-01-02", "2006-01", time.RFC3339Nano,
	"2006-01-02T15:04:05", "2006-01-02 15:04:05", "2006-01-02T15:04", "2006-01-02 15:04",
}

// when is a cell read as a date: milliseconds since 1970, UTC, which is
// what the server's time axis reads (it does not read the strings yet).
func when(s string) (int64, bool) {
	s = strings.TrimSpace(s)
	for _, layout := range timeLayouts {
		if t, err := time.ParseInLocation(layout, s, time.UTC); err == nil {
			return t.UnixMilli(), true
		}
	}
	return 0, false
}

// timeish matches labels that are points in time without being dates:
// a month's name, a year, a quarter. A line suits them, as it does dates.
var timeish = regexp.MustCompile(`(?i)^(` +
	`(jan|feb|mar|apr|may|jun|jul|aug|sep|sept|oct|nov|dec)[a-z]*\.?( \d{2,4})?` +
	`|[12]\d{3}` +
	`|q[1-4][ -]?[12]\d{3}|[12]\d{3}[ -]?q[1-4]` +
	`)$`)

// xKind is what the x column holds: "dates" (every cell a date), "time"
// (months, years or quarters, kept as labels), "numbers", or "labels".
func (t *csvTable) xKind(i int) string {
	dates, times, numbers := true, true, true
	for _, row := range t.rows {
		v := strings.TrimSpace(row[i])
		if _, ok := when(v); !ok {
			dates = false
		}
		if !timeish.MatchString(v) {
			times = false
		}
		if _, gap, ok := cell(v); !ok || gap {
			numbers = false
		}
	}
	switch {
	case dates:
		return "dates"
	case times:
		return "time"
	case numbers:
		return "numbers"
	}
	return "labels"
}

// column is the index of the column named name, or a usage report naming
// the near misses and every column.
func (t *csvTable) column(inv *Invocation, flagName, name string) (int, *report.Report) {
	for i, h := range t.header {
		if h == name {
			return i, nil
		}
	}
	rep := inv.usagef("%s names `%s`, and %s has no column called that%s", flagName, name, t.shown, didYouMean(nearest(name, t.header)))
	rep.Error.Hint = "its columns are " + strings.Join(t.header, ", ")
	return 0, &rep
}

func fromCSV(inv *Invocation, t *csvTable, xName, yNames, kind, title string) report.Report {
	var leftOut []string
	xi := 0
	if xName != "" {
		i, rep := t.column(inv, "-x", xName)
		if rep != nil {
			return *rep
		}
		xi = i
	}
	var ys []int
	if yNames != "" {
		for _, name := range strings.Split(yNames, ",") {
			i, rep := t.column(inv, "-y", strings.TrimSpace(name))
			if rep != nil {
				return *rep
			}
			if i == xi {
				return inv.usagef("-y names %s, which is the x column", t.header[i])
			}
			if !t.numeric(i) {
				return *notNumbers(t, i)
			}
			ys = append(ys, i)
		}
	} else {
		for i := range t.header {
			switch {
			case i == xi:
			case t.numeric(i):
				ys = append(ys, i)
			default:
				// A column of numbers with one typo in it is left out,
				// and stderr says so: a chart quietly short of a series
				// is worse than one that would not draw.
				if line, bad, ok := t.firstNonNumber(i); ok {
					leftOut = append(leftOut, fmt.Sprintf("%s left out: line %d is %q, not a number", t.header[i], line, bad))
				}
			}
		}
		if len(ys) == 0 {
			detail := fmt.Sprintf("%s has no column of numbers besides %s, so there is nothing to draw", t.shown, t.header[xi])
			if len(leftOut) > 0 {
				detail += " (" + strings.Join(leftOut, "; ") + ")"
			}
			return *invalidCSV(detail, "-y names the columns to draw, and -x the one along the x axis")
		}
	}

	xKind := t.xKind(xi)
	if kind == "" {
		kind = "bar"
		if xKind == "dates" || xKind == "time" {
			kind = "line"
		}
	}
	var names []string
	for _, i := range ys {
		names = append(names, t.header[i])
	}
	if title == "" && len(ys) == 1 {
		title = names[0]
		if kind == "scatter" {
			// Neither axis is named beside it, and this names both.
			title = names[0] + " by " + t.header[xi]
		}
	}

	var (
		option obj
		notes  []string
		axis   string
	)
	switch kind {
	case "pie":
		if len(ys) > 1 {
			return inv.usagef("a pie draws one column, and %d are to be drawn (%s): give -y one of them", len(ys), strings.Join(names, ", "))
		}
		var rep *report.Report
		option, notes, rep = pieOption(t, xi, ys[0], title)
		if rep != nil {
			return *rep
		}
		axis = "slices"
	case "scatter":
		if xKind != "numbers" {
			held := map[string]string{"dates": "dates", "time": "months, years or quarters", "labels": "labels"}[xKind]
			return *invalidCSV(fmt.Sprintf("a scatter needs numbers along x, and %s's %s holds %s", t.shown, t.header[xi], held),
				"-x names a column of numbers; for labels or dates, --type line or bar")
		}
		option, notes = scatterOption(t, xi, ys, title)
		axis = "numbers"
	default:
		timeAxis := xKind == "dates" && (kind == "line" || kind == "line-stacked")
		option = axisOption(t, xi, ys, kind, title, timeAxis)
		axis = "labels"
		if timeAxis {
			axis = "dates, on a time axis"
		}
	}
	notes = append(leftOut, notes...)
	if len(ys) > len(palette) {
		notes = append(notes, fmt.Sprintf("%d series is more than the %d colours, which repeat: fold the smallest into Other, or draw several charts", len(ys), len(palette)))
	}
	if kind == "line" || kind == "bar" || kind == "bar-horizontal" || kind == "scatter" {
		if note := t.flat(ys); note != "" {
			notes = append(notes, note)
		}
	}

	text := format(option)
	aside := fmt.Sprintf("chartshot csv: %s of %s by %s (%s), %d rows\n",
		kind, strings.Join(names, ", "), t.header[xi], axis, len(t.rows))
	for _, n := range notes {
		aside += "chartshot csv: " + n + "\n"
	}
	return report.Report{Option: json.RawMessage(text), Text: text, Aside: aside}
}

// flat says when one series drawn is so much smaller than another that,
// on the one axis they share, it reads as a flat line along the bottom.
// Stacked forms are left alone: there the parts make one whole.
func (t *csvTable) flat(ys []int) string {
	peak := func(i int) float64 {
		most := 0.0
		for _, row := range t.rows {
			if v, gap, _ := cell(row[i]); !gap {
				most = max(most, math.Abs(v))
			}
		}
		return most
	}
	big, small := ys[0], ys[0]
	for _, i := range ys {
		if peak(i) > peak(big) {
			big = i
		}
		if peak(i) < peak(small) {
			small = i
		}
	}
	if peak(small)*10 >= peak(big) {
		return ""
	}
	return fmt.Sprintf("%s is under a tenth of %s, and on one axis reads as flat: draw each on its own chart, with -y %s and -y %s; "+
		"or, when the columns are parts of one total, run this again with --type stacked-bars",
		t.header[small], t.header[big], t.header[big], t.header[small])
}

func notNumbers(t *csvTable, i int) *report.Report {
	if line, bad, ok := t.firstNonNumber(i); ok || bad != "" {
		return invalidCSV(fmt.Sprintf("%s, line %d: %s is %q, which is not a number", t.shown, line, t.header[i], bad),
			"a column drawn holds numbers; an empty cell, NA or null is a gap")
	}
	return invalidCSV(fmt.Sprintf("%s's %s holds no numbers, only gaps", t.shown, t.header[i]), "")
}

// firstNonNumber is the line and text of column i's first cell that is
// neither a number nor a gap, and whether the column holds a number at
// all; bad is "" when every cell is a number or a gap.
func (t *csvTable) firstNonNumber(i int) (line int, bad string, someNumber bool) {
	for r, row := range t.rows {
		_, gap, ok := cell(row[i])
		switch {
		case !ok && bad == "":
			line, bad = t.lines[r], strings.TrimSpace(row[i])
		case ok && !gap:
			someNumber = true
		}
	}
	return line, bad, someNumber && bad != ""
}

// value is a cell that numeric has passed: its number, or nil for a gap.
func value(s string) any {
	v, gap, _ := cell(s)
	if gap {
		return nil
	}
	return v
}

// frame is what every chart on axes shares: the colours, the title and
// legend at the top, and a grid that holds its labels, with the bottom
// left free for the mark drawn there without an account.
func frame(names []string, title string, right int) obj {
	o := obj{{"color", anys(palette[:min(len(names), len(palette))])}}
	top := 24
	if title != "" {
		o = append(o, kv{"title", obj{{"text", title}, {"left", 16}, {"top", 12}}})
		top = 52
	}
	if len(names) > 1 {
		// A legend beside a long title would run into it: under it, then.
		width := len(title) * 9
		for _, n := range names {
			width += len(n)*7 + 32
		}
		legend := obj{{"top", 12}, {"right", 16}}
		if title != "" && width+48 > 600 {
			legend = obj{{"top", 40}, {"left", 16}}
			top = 76
		}
		o = append(o, kv{"legend", legend})
		if top < 52 {
			top = 52
		}
	}
	o = append(o, kv{"grid", obj{{"left", 16}, {"right", right}, {"top", top}, {"bottom", 44}, {"containLabel", true}}})
	return o
}

func axisOption(t *csvTable, xi int, ys []int, kind, title string, timeAxis bool) obj {
	var names []string
	for _, i := range ys {
		names = append(names, t.header[i])
	}
	o := frame(names, title, 24)
	var labels []any
	for _, row := range t.rows {
		labels = append(labels, strings.TrimSpace(row[xi]))
	}
	category := obj{{"type", "category"}}
	if kind == "line" || kind == "line-stacked" {
		category = append(category, kv{"boundaryGap", false})
	}
	if kind == "bar-horizontal" {
		// The first row at the top, as the file reads.
		category = append(category, kv{"inverse", true})
	}
	category = append(category, kv{"data", labels})
	values := obj{{"type", "value"}}
	switch {
	case timeAxis:
		o = append(o, kv{"xAxis", obj{{"type", "time"}}}, kv{"yAxis", values})
	case kind == "bar-horizontal":
		o = append(o, kv{"xAxis", values}, kv{"yAxis", category})
	default:
		o = append(o, kv{"xAxis", category}, kv{"yAxis", values})
	}

	var series []any
	for n, i := range ys {
		var data []any
		for _, row := range t.rows {
			if timeAxis {
				ms, _ := when(row[xi])
				data = append(data, []any{ms, value(row[i])})
			} else {
				data = append(data, value(row[i]))
			}
		}
		s := obj{{"name", t.header[i]}}
		last := n == len(ys)-1
		switch kind {
		case "line":
			// A point between two gaps is drawn only as its symbol, and a
			// short series reads better with them; a long one is a line.
			// A long series is dense: a thinner line keeps its days apart.
			width := 3
			if len(t.rows) > 60 {
				width = 2
			}
			s = append(s, kv{"type", "line"}, kv{"showSymbol", len(t.rows) <= 24}, kv{"lineStyle", obj{{"width", width}}})
		case "line-stacked":
			s = append(s, kv{"type", "line"}, kv{"stack", "all"}, kv{"showSymbol", false},
				kv{"areaStyle", obj{{"opacity", 0.85}}}, kv{"lineStyle", obj{{"width", 0}}})
		case "bar":
			s = append(s, kv{"type", "bar"}, kv{"barMaxWidth", 40}, kv{"itemStyle", obj{{"borderRadius", []any{4, 4, 0, 0}}}})
		case "stacked-bars":
			s = append(s, kv{"type", "bar"}, kv{"stack", "all"}, kv{"barMaxWidth", 44})
			if last {
				s = append(s, kv{"itemStyle", obj{{"borderRadius", []any{4, 4, 0, 0}}}})
			}
		case "bar-horizontal":
			s = append(s, kv{"type", "bar"}, kv{"barMaxWidth", 28}, kv{"itemStyle", obj{{"borderRadius", []any{0, 4, 4, 0}}}})
			if len(ys) == 1 {
				s = append(s, kv{"label", obj{{"show", true}, {"position", "right"}}})
			}
		}
		series = append(series, append(s, kv{"data", data}))
	}
	return append(o, kv{"series", series})
}

func scatterOption(t *csvTable, xi int, ys []int, title string) (obj, []string) {
	var names []string
	for _, i := range ys {
		names = append(names, t.header[i])
	}
	// The axis is named at its end, as the server does not read
	// nameLocation, so the grid leaves room on the right for the name.
	o := frame(names, title, 24+len(t.header[xi])*8)
	o = append(o,
		kv{"xAxis", obj{{"type", "value"}, {"scale", true}, {"name", t.header[xi]}}},
		kv{"yAxis", obj{{"type", "value"}, {"scale", true}}})
	var series []any
	skipped := 0
	for _, i := range ys {
		var data []any
		for _, row := range t.rows {
			x, y := value(row[xi]), value(row[i])
			if x == nil || y == nil {
				skipped++
				continue
			}
			data = append(data, []any{x, y})
		}
		series = append(series, obj{{"name", t.header[i]}, {"type", "scatter"}, {"symbolSize", 10},
			{"itemStyle", obj{{"opacity", 0.8}}}, {"data", data}})
	}
	var notes []string
	if skipped > 0 {
		notes = append(notes, fmt.Sprintf("%d %s left out for a gap in x or y", skipped, plural(skipped, "point", "points")))
	}
	return append(o, kv{"series", series}), notes
}

func pieOption(t *csvTable, xi, yi int, title string) (obj, []string, *report.Report) {
	var data []any
	for r, row := range t.rows {
		v := value(row[yi])
		if v == nil {
			continue
		}
		if v.(float64) < 0 {
			return nil, nil, invalidCSV(fmt.Sprintf("%s, line %d: %s is %v, and a slice cannot be less than nothing", t.shown, t.lines[r], t.header[yi], v),
				"for amounts above and below zero, --type bar")
		}
		data = append(data, obj{{"name", strings.TrimSpace(row[xi])}, {"value", v}})
	}
	n := min(len(data), len(palette))
	o := obj{{"color", anys(palette[:n])}}
	center := []any{"50%", "50%"}
	if title != "" {
		o = append(o, kv{"title", obj{{"text", title}, {"left", 16}, {"top", 12}}})
		center = []any{"50%", "55%"}
	}
	o = append(o, kv{"series", []any{obj{
		{"name", t.header[yi]}, {"type", "pie"}, {"radius", []any{"38%", "62%"}}, {"center", center},
		{"itemStyle", obj{{"borderRadius", 4}}}, {"label", obj{{"formatter", "{b}  {d}%"}}},
		{"labelLine", obj{{"length", 10}, {"length2", 8}}}, {"data", data},
	}}})
	var notes []string
	if len(data) > 5 {
		notes = append(notes, fmt.Sprintf("%d slices: past five, a pie is hard to read; --type bar compares them, or fold the smallest into Other", len(data)))
	}
	return o, notes, nil
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

func anys(ss []string) []any {
	out := make([]any, len(ss))
	for i, s := range ss {
		out[i] = s
	}
	return out
}

// obj is a JSON object whose keys keep the order they were written in, so
// an option reads as the examples do: colours, title, legend, grid, axes,
// series.
type obj []kv

type kv struct {
	k string
	v any
}

// format writes an option as the examples are written: a key a line, each
// series on its own line, and nothing else broken.
func format(o obj) string {
	var b strings.Builder
	b.WriteString("{\n")
	for i, f := range o {
		b.WriteString("  ")
		writeJSON(&b, f.k)
		b.WriteString(": ")
		if series, ok := f.v.([]any); ok && f.k == "series" {
			b.WriteString("[\n")
			for j, s := range series {
				b.WriteString("    ")
				writeJSON(&b, s)
				if j < len(series)-1 {
					b.WriteString(",")
				}
				b.WriteString("\n")
			}
			b.WriteString("  ]")
		} else {
			writeJSON(&b, f.v)
		}
		if i < len(o)-1 {
			b.WriteString(",")
		}
		b.WriteString("\n")
	}
	b.WriteString("}\n")
	return b.String()
}

// writeJSON writes v on one line, with the spacing the examples use.
func writeJSON(b *strings.Builder, v any) {
	switch v := v.(type) {
	case obj:
		b.WriteString("{")
		for i, f := range v {
			if i > 0 {
				b.WriteString(", ")
			}
			writeJSON(b, f.k)
			b.WriteString(": ")
			writeJSON(b, f.v)
		}
		b.WriteString("}")
	case []any:
		b.WriteString("[")
		for i, x := range v {
			if i > 0 {
				b.WriteString(", ")
			}
			writeJSON(b, x)
		}
		b.WriteString("]")
	case string:
		var s bytes.Buffer
		enc := json.NewEncoder(&s)
		enc.SetEscapeHTML(false)
		_ = enc.Encode(v)
		b.WriteString(strings.TrimSuffix(s.String(), "\n"))
	case float64:
		b.WriteString(strconv.FormatFloat(v, 'f', -1, 64))
	case int:
		b.WriteString(strconv.Itoa(v))
	case int64:
		b.WriteString(strconv.FormatInt(v, 10))
	case bool:
		b.WriteString(strconv.FormatBool(v))
	case nil:
		b.WriteString("null")
	default:
		panic(fmt.Sprintf("csv: no JSON for %T", v))
	}
}
