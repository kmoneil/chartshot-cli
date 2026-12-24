package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/kmoneil/chartshot-cli/internal/exitcode"
	"github.com/kmoneil/chartshot-cli/internal/report"
	"github.com/kmoneil/chartshot-cli/internal/skill"
)

const signupsCSV = "month,free,pro,team\n" +
	"Jan,1210,184,22\n" +
	"Feb,1342,201,25\n" +
	"Mar,1503,233,31\n"

// csvIn runs csv on csv given as stdin.
func csvIn(csv string, args ...string) result {
	var out, errb bytes.Buffer
	code := run(context.Background(), append([]string{"csv", "-"}, args...), Env{
		Stdin:  strings.NewReader(csv),
		Stdout: &out,
		Stderr: &errb,
		Getenv: func(string) string { return "" },
	}, table)
	return unmarked(result{code, out.String(), errb.String()})
}

// optionOf is the option a run printed, decoded, or a failed test.
func optionOf(t *testing.T, r result) map[string]any {
	t.Helper()
	if r.code != exitOK {
		t.Fatalf("exit %d: %s", r.code, r.stderr)
	}
	var o map[string]any
	if err := json.Unmarshal([]byte(r.stdout), &o); err != nil {
		t.Fatalf("not JSON: %v\n%s", err, r.stdout)
	}
	return o
}

// chartOf is the option of a file csv wrote: its option where it is the
// server's body (t136), else the file.
func chartOf(o map[string]any) map[string]any {
	if inner, ok := o["option"].(map[string]any); ok {
		return inner
	}
	return o
}

// axisTicks is a chart's x axis as its ticks and labels are written,
// less the year it may be named for, which TestCSVNamesTheYearOfItsDates
// holds, and the server's labels hiding where they overlap, which
// TestCSVLabelsTheFirstMonthOfATimeAxis does.
func axisTicks(t *testing.T, o map[string]any) string {
	t.Helper()
	x := map[string]any{}
	for k, v := range path(t, o, "xAxis").(map[string]any) {
		if k != "name" && k != "nameGap" && k != "nameLocation" {
			x[k] = v
		}
	}
	if label, ok := x["axisLabel"].(map[string]any); ok {
		delete(label, "hideOverlap")
		if len(label) == 0 {
			delete(x, "axisLabel")
		}
	}
	return jsonOf(x)
}

// The year every date is in names the x axis, under its labels, where
// they do not say it and the title and subtitle do not (t148).
func TestCSVNamesTheYearOfItsDates(t *testing.T) {
	year := func(r result) any { return chartOf(optionOf(t, r))["xAxis"].(map[string]any)["name"] }
	const months = "m,n\n2026-01,1\n2026-02,2\n2026-03,3\n"
	if x := path(t, optionOf(t, csvIn(months)), "xAxis"); jsonOf(x) != `{"axisLabel":{"formatter":"{MMM}"},"minInterval":2419200000,"name":"2026","nameGap":30,"nameLocation":"middle","type":"time"}` {
		t.Errorf("months: %s", jsonOf(x))
	}
	for name, c := range map[string]struct {
		csv  string
		args []string
		want any
	}{
		// Its first label is a day's, 5: named for its dates, January
		// with them (t230).
		"weeks from the 5th":       {"w,n\n2026-01-05,1\n2026-01-12,2\n2026-02-02,3\n", nil, "5 Jan – 2 Feb 2026"},
		"from 10 September":        {days("2026-09-10", 90), []string{"-y", "visits"}, "10 Sep – 8 Dec 2026"},
		"from 10 September, de":    {days("2026-09-10", 90), []string{"-y", "visits", "--locale", "de"}, "10 Sep – 8 Dez 2026"},
		"months as names, a limit": {"m,n\n2026-01,1\n2026-02,9\n", []string{"--limit", "5"}, "2026"},
		// A week, labelled by weekday, is named for its dates (t205).
		"a week of hours": {"t,n\n2026-03-28 00:00,1\n2026-04-04 00:00,2\n", nil, "28 Mar – 4 Apr 2026"},
		// Written out as labels, a week's dates need no name.
		"a week as labels":         {"d,n\n2026-01-05,1\n2026-01-06,9\n", []string{"--target", "5"}, nil},
		"days from 1 January":      {"d,n\n2026-01-01,1\n2026-01-02,2\n", nil, "1–2 Jan 2026"},
		"months from 1 January":    {months, []string{"--type", "bar"}, "2026"},
		"two years":                {"m,n\n2025-12,1\n2026-01,2\n", nil, nil},
		"the title says it":        {months, []string{"--title", "Signups in 2026"}, nil},
		"the subtitle says it":     {months, []string{"--subtitle", "2026, by month"}, nil},
		"the file's own dates":     {"d,n\n2026-01-05,1\n2026-01-12,9\n", []string{"--target", "5"}, nil},
		"labels, not dates":        {"m,n\nJan,1\nFeb,2\n", nil, nil},
		"horizontal bars":          {months, []string{"--type", "bar-horizontal"}, "?"},
		"a slide's, a gap a third": {months, []string{"--slide"}, "2026"},
	} {
		r := csvIn(c.csv, c.args...)
		if c.want == "?" {
			// Its x is the value axis, which has no year.
			if got := year(r); got != nil {
				t.Errorf("%s: named %v", name, got)
			}
			continue
		}
		if got := year(r); got != c.want {
			t.Errorf("%s: named %v, want %v", name, got, c.want)
		}
	}
	if gap := chartOf(optionOf(t, csvIn(months, "--slide")))["xAxis"].(map[string]any)["nameGap"]; gap != 40.0 {
		t.Errorf("a slide's gap %v", gap)
	}
	if r := csvIn("a,b,c\n2026-01-05,1,2\n2026-01-12,3,4\n", "--split"); strings.Contains(r.stdout, `"name": "2026"`) {
		t.Errorf("panels: %s", r.stdout)
	}
}

// A time axis on the server's labels starts at its first date's month
// where the date falls a little past it, so that month is labelled:
// weeks from 5 January read Feb to Jun, January unnamed (t159). The
// year's first day is written as its month, Jan, beside the axis's name.
func TestCSVLabelsTheFirstMonthOfATimeAxis(t *testing.T) {
	weeks := func(from string, n int) string {
		start, _ := time.Parse("2006-01-02", from)
		var b strings.Builder
		b.WriteString("week,n\n")
		for i := range n {
			fmt.Fprintf(&b, "%s,%d\n", start.AddDate(0, 0, 7*i).Format("2006-01-02"), i+1)
		}
		return b.String()
	}
	jan := `"axisLabel":{"formatter":{"year":"{MMM}"}},`
	for _, c := range []struct {
		name, csv string
		args      []string
		want      string
	}{
		{"26 weeks from 5 January", weeks("2026-01-05", 26), nil, `{` + jan + `"min":1767225600000,"minInterval":86400000,"type":"time"}`},
		{"as bars", weeks("2026-01-05", 26), []string{"--type", "bar"}, `{` + jan + `"min":1767225600000,"minInterval":86400000,"type":"time"}`},
		{"from 4 March", weeks("2026-03-04", 20), nil, `{"min":1772323200000,"minInterval":86400000,"type":"time"}`},
		{"over two years", weeks("2025-11-03", 20), nil, `{"min":1761955200000,"minInterval":86400000,"type":"time"}`},
		// The month's start a fifth of the axis before: the server's own.
		{"from 20 January", days("2026-01-20", 70), []string{"-y", "visits"}, `{"minInterval":86400000,"type":"time"}`},
		// Nine days before: an empty strip before the data, and the
		// server's first label a lone 2 (t230).
		{"from 10 September", days("2026-09-10", 90), []string{"-y", "visits"}, `{"minInterval":86400000,"type":"time"}`},
		{"from 1 March", days("2026-03-01", 70), []string{"-y", "visits"}, `{"minInterval":86400000,"type":"time"}`},
		// Months keep {MMM} from their first, and a slide too.
		{"months", "m,n\n2026-01,1\n2026-02,2\n", nil, `{"axisLabel":{"formatter":"{MMM}"},"minInterval":2419200000,"type":"time"}`},
	} {
		o := optionOf(t, csvIn(c.csv, c.args...))
		if got := axisTicks(t, o); got != c.want {
			t.Errorf("%s: %s, want %s", c.name, got, c.want)
		}
	}
	// Up the side too, and the year names the axis. The server's labels
	// hide where they overlap, a day's under a month's (29 Feb 5 ran 29
	// into Feb there); csv's own months do not crowd.
	o := optionOf(t, csvIn(weeks("2026-01-05", 26), "--type", "bar-horizontal"))
	if path(t, o, "yAxis", "min") != 1767225600000.0 || path(t, o, "yAxis", "name") != "2026" || path(t, o, "yAxis", "axisLabel", "hideOverlap") != true {
		t.Errorf("horizontal: %s", jsonOf(path(t, o, "yAxis")))
	}
	o = optionOf(t, csvIn("m,n\n2026-01,1\n2026-02,2\n"))
	if got := jsonOf(path(t, o, "xAxis", "axisLabel")); got != `{"formatter":"{MMM}"}` {
		t.Errorf("months: %s", got)
	}
}

// path walks a decoded option: a string is a key, an int an index.
func path(t *testing.T, v any, steps ...any) any {
	t.Helper()
	for _, s := range steps {
		switch s := s.(type) {
		case string:
			m, ok := v.(map[string]any)
			if !ok {
				t.Fatalf("no key %q in %v", s, v)
			}
			v = m[s]
		case int:
			a, ok := v.([]any)
			if !ok || s >= len(a) {
				t.Fatalf("no index %d in %v", s, v)
			}
			v = a[s]
		}
	}
	return v
}

func jsonOf(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

func TestCSVDrawsEveryColumnOfNumbersAlongTheFirst(t *testing.T) {
	r := csvIn(signupsCSV)
	o := optionOf(t, r)
	if got := jsonOf(path(t, o, "xAxis")); got != `{"boundaryGap":false,"data":["Jan","Feb","Mar"],"type":"category"}` {
		t.Errorf("xAxis: %s", got)
	}
	for i, want := range []string{
		`{"data":[1210,1342,1503],"lineStyle":{"width":3},"name":"free","showAllSymbol":true,"showSymbol":true,"type":"line"}`,
		`{"data":[184,201,233],"lineStyle":{"width":3},"name":"pro","showAllSymbol":true,"showSymbol":true,"type":"line"}`,
		`{"data":[22,25,31],"lineStyle":{"width":3},"name":"team","showAllSymbol":true,"showSymbol":true,"type":"line"}`,
	} {
		if got := jsonOf(path(t, o, "series", i)); got != want {
			t.Errorf("series %d: %s", i, got)
		}
	}
	// Months are points in time: a line. Three series: a legend, no
	// colours, so each theme draws its own palette (t164), and no title
	// made up for them.
	if o["color"] != nil {
		t.Errorf("color: %s", jsonOf(o["color"]))
	}
	if o["legend"] == nil || o["title"] != nil {
		t.Errorf("legend %v, title %v", o["legend"], o["title"])
	}
	if !strings.HasPrefix(r.stderr, "chartshot csv: line of free, pro, team by month (labels), 3 rows\n") {
		t.Errorf("stderr: %q", r.stderr)
	}
}

// A long line's number with none beside it, a gap or the end either side,
// has a symbol of its own, since it is drawn only as its symbol: a column
// with a number every fifth row of 30 was in the legend and nowhere on
// the plot (t361). A number beside another is on the line, and has none;
// so is each of a short line's, which shows them all.
func TestCSVLongLineDrawsANumberBetweenGapsAsAPoint(t *testing.T) {
	var b strings.Builder
	b.WriteString("step,train,val\n")
	for s := range 30 {
		val := ""
		if s%5 == 0 || s == 28 || s == 29 {
			val = fmt.Sprint(9 - float64(s)/10)
		}
		fmt.Fprintf(&b, "%d,%d,%s\n", s, 10+s%3, val)
	}
	for _, args := range [][]string{{"--type", "line"}, {"--type", "line", "-x", "step", "--split"}} {
		o := chartOf(optionOf(t, csvIn(b.String(), args...)))
		val := path(t, o, "series", 1, "data").([]any)
		lone := 0
		for k, item := range val {
			p, ok := item.(map[string]any)
			if ok && (p["symbol"] != "circle" || p["symbolSize"] != 6.0) {
				t.Errorf("%q: point %d: %s", args, k, jsonOf(p))
			}
			if ok != (k%5 == 0 && k < 28) {
				t.Errorf("%q: point %d drawn alone is %v: %s", args, k, ok, jsonOf(item))
			}
			if ok {
				lone++
			}
		}
		if s := path(t, o, "series", 1).(map[string]any); lone != 6 || s["symbol"] != "none" {
			t.Errorf("%q: %d points alone; the series' symbol %v", args, lone, s["symbol"])
		}
		if train := jsonOf(path(t, o, "series", 0, "data")); strings.Contains(train, "symbol") {
			t.Errorf("%q: a line with no gaps: %s", args, train)
		}
	}
}

// A line drawn without its points' symbols has symbol "none", which the
// legend draws as a plain line: showSymbol false left a ring on each
// swatch (t176). A line labelled at every point keeps them, since its
// labels hang on them: a stack's numbers were written and none drawn.
// Shown, each is drawn (showAllSymbol): the server's 'auto' left 20 of 24
// out at 200 wide, labels and all, and warned (W1215, t405).
func TestCSVLineWithoutSymbolsHasNoneInTheLegend(t *testing.T) {
	var long strings.Builder
	long.WriteString("day,a,b\n")
	for d := range 30 {
		fmt.Fprintf(&long, "2026-01-%02d,%d,%d\n", d+1, 10+d%7, 5+d%5)
	}
	short := "m,a,b\nJan,10,5\nFeb,11,6\nMar,12,7\nApr,13,5\n"
	for _, c := range []struct {
		what, csv string
		args      []string
		want      string
	}{
		{"a long line", long.String(), nil, `"none" <nil> <nil>`},
		{"a short one", short, nil, `<nil> true true`},
		{"a stack", short, []string{"--type", "line-stacked"}, `"none" <nil> <nil>`},
		{"a stack labelled at each point", short, []string{"--type", "line-stacked", "--labels", "all"}, `<nil> true true`},
	} {
		o := optionOf(t, csvIn(c.csv, c.args...))
		for i := range 2 {
			s := path(t, o, "series", i).(map[string]any)
			if got := fmt.Sprintf("%s %v %v", jsonOrNil(s["symbol"]), s["showSymbol"], s["showAllSymbol"]); got != c.want {
				t.Errorf("%s, series %d: symbol, showSymbol and showAllSymbol %s, want %s", c.what, i, got, c.want)
			}
		}
	}
}

// jsonOrNil is v as JSON, or <nil> when it is not there.
func jsonOrNil(v any) string {
	if v == nil {
		return "<nil>"
	}
	return jsonOf(v)
}

// The option reads as the examples do: a key a line, in their order, each
// series on its own line.
func TestCSVWritesTheOptionAsTheExamplesAre(t *testing.T) {
	r := csvIn("team,closed\nPayments,42\nSearch,35\n", "--type", "bar")
	want := `{
  "title": {"text": "closed", "left": 16, "top": 12},
  "grid": {"left": 16, "right": 24, "top": 52, "bottom": 44, "containLabel": true},
  "xAxis": {"type": "category", "data": ["Payments","Search"]},
  "yAxis": {"type": "value"},
  "series": [
    {"name": "closed", "type": "bar", "barMaxWidth": 40, "itemStyle": {"borderRadius": [4, 4, 0, 0]}, "data": [42,35]}
  ],
  "aria": {"enabled": true, "label": {"description": "Bar chart of closed by team, 2 bars: highest Payments 42, lowest Search 35."}}
}
`
	if r.code != exitOK || r.stdout != want {
		t.Errorf("exit %d, printed:\n%s\nwant:\n%s", r.code, r.stdout, want)
	}
}

func TestCSVPutsDatesOnATimeAxis(t *testing.T) {
	ms := func(s string) float64 {
		for _, layout := range []string{"2006-01-02", "2006-01-02 15:04", time.RFC3339} {
			if t, err := time.Parse(layout, s); err == nil {
				return float64(t.UnixMilli())
			}
		}
		panic(s)
	}
	r := csvIn("week,signups\n2026-01-05,84\n2026-01-12 08:30,\n2026-01-19T00:00:00+01:00,101\n")
	o := optionOf(t, r)
	if got := axisTicks(t, o); got != `{"type":"time"}` {
		t.Errorf("xAxis: %s", got)
	}
	want := jsonOf([]any{
		[]any{ms("2026-01-05"), 84},
		[]any{ms("2026-01-12 08:30"), nil},
		[]any{ms("2026-01-19T00:00:00+01:00"), 101},
	})
	if got := jsonOf(path(t, o, "series", 0, "data")); got != want {
		t.Errorf("data %s, want %s", got, want)
	}
	if !strings.Contains(r.stderr, "line of signups by week (dates, on a time axis), 3 rows") {
		t.Errorf("stderr: %q", r.stderr)
	}
	// A month alone is a date too, and bars are on a time axis as a line
	// is (t137), so that a locale names their months: as labels, the
	// server wrote 2026-01 in any.
	r = csvIn("month,n\n2026-01,1\n2026-02,2\n", "--type", "bar")
	o = optionOf(t, r)
	if path(t, o, "xAxis", "type") != "time" || path(t, o, "xAxis", "axisLabel", "formatter") != "{MMM}" ||
		jsonOf(datesOf(path(t, o, "series", 0, "data"))) != `["2026-01-01","2026-02-01"]` || jsonOf(numbersOf(path(t, o, "series", 0, "data"))) != `[1,2]` ||
		!strings.Contains(r.stderr, "bar of n by month (dates, on a time axis labelled by month), 2 rows") {
		t.Errorf("bars on dates: %s\n%s", jsonOf(o), r.stderr)
	}
	// {c} prints all of a point on a time axis, its date too: --labels
	// writes each bar's number on it, and --highlight greys the point it
	// does not name.
	o = optionOf(t, csvIn("month,n\n2026-01,1200\n2026-02,2400\n", "--type", "bar", "--labels", "--highlight", "2026-02"))
	if got := jsonOf(path(t, o, "series", 0, "data")); got != `[{"itemStyle":{"color":"rgba(96,104,118,0.72)"},"label":{"formatter":"1,200"},"value":[1767225600000,1200]},`+
		`{"label":{"formatter":"2,400"},"value":[1769904000000,2400]}]` {
		t.Errorf("labels and highlight: %s", got)
	}
	// Horizontal bars have theirs up the side, the first at the top, and
	// each point [number, date] (t158).
	o = optionOf(t, csvIn("month,n\n2026-01,1\n2026-02,2\n", "--type", "bar-horizontal"))
	if got := jsonOf(path(t, o, "yAxis")) + jsonOf(path(t, o, "series", 0, "data")); got != `{"axisLabel":{"formatter":"{MMM}"},"inverse":true,"minInterval":2419200000,"name":"2026","nameGap":37,"nameLocation":"middle","type":"time"}`+
		`[{"label":{"formatter":"1"},"value":[1,1767225600000]},{"label":{"formatter":"2"},"value":[2,1769904000000]}]` {
		t.Errorf("horizontal: %s", got)
	}
	if path(t, o, "grid", "left") != 27.0 || path(t, o, "xAxis", "type") != "value" {
		t.Errorf("horizontal: %s", jsonOf(o))
	}
}

// numbersOf is a series' data as its numbers: on a time axis, each
// point's second, so that a test of what was summed reads alike on
// either axis; an item's value where it is an object, as a bar under 0
// is for its corners (t456).
func numbersOf(data any) []any {
	list, _ := data.([]any)
	out := make([]any, len(list))
	for n, p := range list {
		if item, ok := p.(map[string]any); ok {
			p = item["value"]
		}
		out[n] = p
		if pair, ok := p.([]any); ok && len(pair) == 2 {
			out[n] = pair[1]
		}
	}
	return out
}

// datesOf is the dates of a series' data on a time axis, each point's
// first, as 2026-01-05 in UTC.
func datesOf(data any) []string {
	list, _ := data.([]any)
	var out []string
	for _, p := range list {
		if pair, ok := p.([]any); ok && len(pair) == 2 {
			ms, _ := pair[0].(float64)
			out = append(out, time.UnixMilli(int64(ms)).UTC().Format("2006-01-02"))
		}
	}
	return out
}

// Dates out of order are drawn in date order, and stderr names the first
// row out of place: in the file's order, a line on a time axis went back
// over itself, and bars stood out of order, with nothing said (t49).
func TestCSVDrawsDatesInDateOrder(t *testing.T) {
	ms := func(s string) float64 {
		d, _ := time.Parse("2006-01-02", s)
		return float64(d.UnixMilli())
	}
	const shuffled = "day,n\n2026-03-07,1\n2026-03-01,5\n2026-03-08,2\n"
	const note = "chartshot csv: the rows are drawn in date order: in the file, line 3's 2026-03-01 comes after line 2's 2026-03-07\n"
	r := csvIn(shuffled)
	want := jsonOf([]any{[]any{ms("2026-03-01"), 5}, []any{ms("2026-03-07"), 1}, []any{ms("2026-03-08"), 2}})
	if got := jsonOf(path(t, optionOf(t, r), "series", 0, "data")); got != want {
		t.Errorf("line: %s, want %s", got, want)
	}
	if !strings.Contains(r.stderr, note) {
		t.Errorf("line stderr: %q", r.stderr)
	}
	r = csvIn(shuffled, "--type", "bar")
	o := optionOf(t, r)
	if got := jsonOf(datesOf(path(t, o, "series", 0, "data"))); got != `["2026-03-01","2026-03-07","2026-03-08"]` {
		t.Errorf("bar dates: %s", got)
	}
	if got := jsonOf(numbersOf(path(t, o, "series", 0, "data"))); got != `[5,1,2]` || !strings.Contains(r.stderr, note) {
		t.Errorf("bar data %s, stderr %q", got, r.stderr)
	}

	// Rows of one date keep the file's order, and bars of one date are
	// drawn one over the other, which stderr says; in order already,
	// nothing is said; and --every's periods come out in order with no
	// note.
	r = csvIn("day,n\n2026-03-02,1\n2026-03-01,2\n2026-03-01,3\n", "--type", "bar")
	if got := jsonOf(numbersOf(path(t, optionOf(t, r), "series", 0, "data"))); got != `[2,3,1]` ||
		!strings.Contains(r.stderr, "chartshot csv: 2026-03-01 is on lines 3 and 4, and their bars are drawn one over the other: --every day sums each day's rows into one, and with --mean averages them\n") {
		t.Errorf("one date twice: %s\n%s", got, r.stderr)
	}
	for _, args := range [][]string{nil, {"--every", "week"}} {
		in := "day,n\n2026-03-02,1\n2026-03-03,2\n2026-03-09,3\n2026-03-10,4\n2026-03-16,5\n2026-03-17,6\n"
		if args != nil {
			in = "day,n\n2026-03-10,4\n2026-03-02,1\n2026-03-16,5\n2026-03-03,2\n2026-03-17,6\n2026-03-09,3\n"
		}
		if r := csvIn(in, args...); r.code != exitOK || strings.Contains(r.stderr, "date order") {
			t.Errorf("%q: exit %d, stderr %q", args, r.code, r.stderr)
		}
	}

	// An error after the sort still points at the row's line in the file.
	r = csvIn("day,n\n2026-03-02,1\n2026-03-01,-1\n", "--type", "pie")
	if !strings.Contains(r.stderr, "stdin, line 3: n is -1") {
		t.Errorf("pie: %q", r.stderr)
	}
}

// Years are dates: a line spaces them by time, so a gap of four years is
// as wide as four, where as labels it stood as wide as one (t52). A time
// axis is labelled no finer than its dates are written, as it labelled
// the months between two years, the days between two months, and the
// hours between two days.
func TestCSVSpacesYearsByTime(t *testing.T) {
	year := func(y int) float64 { return float64(time.Date(y, 1, 1, 0, 0, 0, 0, time.UTC).UnixMilli()) }
	const gaps = "y,n\n2020,4\n2021,5\n2025,6\n"
	r := csvIn(gaps)
	o := optionOf(t, r)
	if got := axisTicks(t, o); got != `{"minInterval":31536000000,"type":"time"}` {
		t.Errorf("xAxis: %s", got)
	}
	if got, want := jsonOf(path(t, o, "series", 0, "data")), jsonOf([]any{
		[]any{year(2020), 4}, []any{year(2021), 5}, []any{year(2025), 6},
	}); got != want {
		t.Errorf("data %s, want %s", got, want)
	}
	if !strings.Contains(r.stderr, "line of n by y (dates, on a time axis), 3 rows") {
		t.Errorf("stderr: %q", r.stderr)
	}
	// Bars of years are on a time axis too (t137); out of order, they are
	// put in order.
	o = optionOf(t, csvIn("y,n\n2021,5\n2020,4\n", "--type", "bar"))
	if got := jsonOf(datesOf(path(t, o, "series", 0, "data"))); got != `["2020-01-01","2021-01-01"]` {
		t.Errorf("bars: %s", got)
	}
	// --every year writes its periods as years: a line of them is on a
	// time axis too, where a year with no rows is left as a gap of time.
	o = optionOf(t, csvIn(days("2024-01-01", 1096), "--every", "year", "-y", "visits"))
	if got := axisTicks(t, o); got != `{"minInterval":31536000000,"type":"time"}` {
		t.Errorf("--every year: %s", got)
	}

	for _, c := range []struct{ csv, want string }{
		{"m,n\n2025,1\n2026-02,2\n", `{"minInterval":2419200000,"type":"time"}`},
		{"d,n\n2026-01-05,1\n2026-01-06,2\n", `{"axisLabel":{"formatter":"{ee} {d}"},"minInterval":86400000,"type":"time"}`},
		{"d,n\n2026-01-05,1\n2026-01-05 08:30,2\n", timesTicks},
	} {
		if got := axisTicks(t, optionOf(t, csvIn(c.csv))); got != c.want {
			t.Errorf("%q: %s, want %s", c.csv, got, c.want)
		}
	}
}

// timesTicks is the axis of times over less than three days: a midnight
// on it is its day and its month, 30 Nov, where the server writes 30, or
// Dec on the first of a month, among the hours (t490).
const timesTicks = `{"axisLabel":{"formatter":{"day":"{d} {MMM}","month":"{d} {MMM}","year":"{d} {MMM}"}},"type":"time"}`

// A time axis's labels are written so that none is taken for a mistake,
// as the server's were (t81): a year of months
// labels January Jan, not 2026, and a week of hours or days each day by
// its weekday, Mon 30 and Tue 1, not 30 then Dec (t205), the axis named
// for the dates. Where a template could overlap, or a year must show,
// the server's own labels are kept.
func TestCSVLabelsTimeAsItReads(t *testing.T) {
	const months, day = `{"axisLabel":{"formatter":"{MMM}"},"minInterval":2419200000,"type":"time"}`, `{"axisLabel":{"formatter":"{ee} {d}"},"minInterval":86400000,"type":"time"}`
	days := func(from string, n, apart int) string {
		start, _ := time.Parse("2006-01-02", from)
		var b strings.Builder
		b.WriteString("d,n\n")
		for k := range n {
			fmt.Fprintf(&b, "%s,%d\n", start.AddDate(0, 0, k*apart).Format("2006-01-02"), k%9)
		}
		return b.String()
	}
	hours := func(from string, n int) string {
		start, _ := time.Parse("2006-01-02 15:04", from)
		var b strings.Builder
		b.WriteString("t,n\n")
		for h := range n {
			fmt.Fprintf(&b, "%s,%d\n", start.Add(time.Duration(h)*time.Hour).Format("2006-01-02 15:04"), h%9)
		}
		return b.String()
	}
	for _, c := range []struct{ name, csv, want string }{
		{"months", "m,n\n2026-01,1\n2026-02,2\n2026-11,3\n", months},
		{"months as first days", "d,n\n2026-01-01,1\n2026-02-01,2\n2026-03-01,3\n", months},
		{"months over two years", "m,n\n2025-11,1\n2026-02,2\n", `{"minInterval":2419200000,"type":"time"}`},
		{"first days over two years", "d,n\n2025-12-01,1\n2026-01-01,2\n", `{"minInterval":2419200000,"type":"time"}`},
		{"a first day and a fifth", "d,n\n2026-01-01,1\n2026-01-05,2\n", `{"axisLabel":{"formatter":{"year":"{MMM}"}},"minInterval":86400000,"type":"time"}`},
		{"a week of hours", hours("2026-11-30 00:00", 168), day},
		{"three days of hours", hours("2026-11-30 00:00", 73), day},
		{"a day of hours, a year's first", hours("2026-01-01 00:00", 24), timesTicks},
		{"two days of hours", hours("2026-11-30 00:00", 48), timesTicks},
		{"eight days of hours", hours("2026-11-30 00:00", 8*24+1), `{"type":"time"}`},
		{"a week of hours at midnight", "t,n\n2026-03-28 00:00,1\n2026-04-04 00:00,2\n", day},
		{"a week of days", days("2026-11-30", 7, 1), day},
		{"eight days of days", days("2026-11-30", 8, 1), day},
		{"nine days of days", days("2026-11-30", 9, 1), `{"minInterval":86400000,"type":"time"}`},
		// A week's sums, 7 days apart, are no day's.
		{"weeks", days("2026-11-30", 2, 7), `{"minInterval":86400000,"type":"time"}`},
	} {
		r := csvIn(c.csv)
		if got := axisTicks(t, optionOf(t, r)); got != c.want {
			t.Errorf("%s: %s, want %s", c.name, got, c.want)
		}
		if labelled := strings.Contains(c.want, `"formatter":"`); labelled != strings.Contains(r.stderr, "(dates, on a time axis labelled by ") {
			t.Errorf("%s: stderr %q", c.name, r.stderr)
		}
	}

	// A panel's time axis keeps its labels hidden, the template's key
	// replaced, not written twice: JSON with a key twice is read one way
	// here and another there.
	r := csvIn("m,a,b\n2026-01,1,10\n2026-02,2,20\n", "--split")
	if got := strings.Count(r.stdout, `"axisLabel"`); got != 2 {
		t.Errorf("axisLabel %d times:\n%s", got, r.stdout)
	}
	if got := jsonOf(path(t, chartOf(optionOf(t, r)), "xAxis", 0, "axisLabel")); got != `{"show":false}` {
		t.Errorf("upper panel: %s", got)
	}
	if got := jsonOf(path(t, chartOf(optionOf(t, r)), "xAxis", 1, "axisLabel")); got != `{"formatter":"{MMM}"}` {
		t.Errorf("lower panel: %s", got)
	}
}

// Dates with dots, as German, Russian and much of Europe's exports write
// them, day first, are dates: a line on a time axis, in date order (t87).
// What only looks like one (a decimal, a thirteenth month) is not.
func TestCSVReadsDatesWithDots(t *testing.T) {
	ms := func(y int, m time.Month, d, h int) float64 {
		return float64(time.Date(y, m, d, h, 0, 0, 0, time.UTC).UnixMilli())
	}
	for _, c := range []struct{ name, csv, axis, data string }{
		{"months", "Monat;n\n02.2026;2\n01.2026;1\n",
			`{"axisLabel":{"formatter":"{MMM}"},"minInterval":2419200000,"type":"time"}`,
			jsonOf([]any{[]any{ms(2026, 1, 1, 0), 1}, []any{ms(2026, 2, 1, 0), 2}})},
		{"days, padded or not", "Tag;n\n31.01.2026;1\n1.2.2026;2\n",
			`{"axisLabel":{"formatter":"{ee} {d}"},"minInterval":86400000,"type":"time"}`,
			jsonOf([]any{[]any{ms(2026, 1, 31, 0), 1}, []any{ms(2026, 2, 1, 0), 2}})},
		{"times", "Zeit;n\n31.01.2026 08:00;1\n31.01.2026 09:00;2\n",
			timesTicks,
			jsonOf([]any{[]any{ms(2026, 1, 31, 8), 1}, []any{ms(2026, 1, 31, 9), 2}})},
	} {
		r := csvIn(c.csv)
		o := optionOf(t, r)
		if got := axisTicks(t, o); got != c.axis {
			t.Errorf("%s: xAxis %s, want %s", c.name, got, c.axis)
		}
		if got := jsonOf(path(t, o, "series", 0, "data")); got != c.data {
			t.Errorf("%s: data %s, want %s", c.name, got, c.data)
		}
	}
	for _, c := range []struct{ name, csv string }{
		{"decimals", "x,n\n1.5,1\n2.5,2\n"},
		{"a thirteenth month", "x;n\n12.2026;1\n13.2026;2\n"},
		{"a year first", "x;n\n2026.01;1\n2026.02;2\n"},
		// Exchange rates and versions: a month with no day has two
		// digits, and a dotted year is from 1000 to 2999 (t91).
		{"exchange rates", "x,n\n1.0850,1\n1.0912,2\n"},
		{"versions", "x,n\n1.2000,1\n2.3000,2\n"},
		{"a rate of two digits", "x,n\n10.0850,1\n11.0912,2\n"},
		{"a month of one digit", "x,n\n1.2026,1\n2.2026,2\n"},
		{"a day before the year 1000", "x;n\n1.2.0850;1\n2.2.0850;2\n"},
	} {
		if r := csvIn(c.csv); r.code != 0 || strings.Contains(r.stderr, "(dates") {
			t.Errorf("%s: read as dates: %q", c.name, r.stderr)
		}
	}
	if r := csvIn("x,n\n1.0850,1\n1.0912,2\n", "--type", "scatter"); r.code != 0 {
		t.Errorf("a scatter of rates: %+v", r)
	}
}

// A date on two rows is joined straight up or down by a line on a time
// axis, a jump that is not in the data: stderr names it, and the --every
// that puts its rows into one (t53). Bars draw each row as it is.
func TestCSVSaysWhenADateIsOnTwoRows(t *testing.T) {
	for _, c := range []struct{ csv, want string }{
		{"day,n\n2026-03-02,2\n2026-03-01,1\n2026-03-01,5\n",
			"chartshot csv: 2026-03-01 is on lines 3 and 4, and the line joins them straight up or down: " +
				"--every day sums each day's rows into one, and with --mean averages them\n"},
		{"day,n\n2026-03-01,1\n2026-03-01,5\n2026-03-01,2\n2026-03-02,4\n2026-03-02,1\n2026-03-03,1\n2026-03-03,3\n",
			"chartshot csv: 2026-03-01 is on lines 2, 3 and 4 (2 other dates are on more than one line too), and the line"},
		{"m,n\n2026-01,1\n2026-01,5\n2026-02,2\n", "--every month sums each month's rows into one"},
		{"y,n\n2025,1\n2026,5\n2026,2\n", "2026 is on lines 3 and 4, and the line joins them straight up or down: --every year sums"},
		{"t,n\n2026-03-01 08:00,1\n2026-03-01 08:00,5\n", "the line joins them straight up or down: sum or average them into one row first\n"},
	} {
		if r := csvIn(c.csv); r.code != exitOK || !strings.Contains(r.stderr, c.want) {
			t.Errorf("%q: exit %d, stderr %q", c.csv, r.code, r.stderr)
		}
	}
	for _, args := range [][]string{{"--type", "bar"}, {"--every", "day"}} {
		if r := csvIn("day,n\n2026-03-01,1\n2026-03-01,5\n2026-03-02,2\n", args...); r.code != exitOK || strings.Contains(r.stderr, "straight up") {
			t.Errorf("%q: exit %d, stderr %q", args, r.code, r.stderr)
		}
	}
}

func TestCSVGuessesTheTypeFromX(t *testing.T) {
	for _, c := range []struct{ x, kind string }{
		{"Jan", "line"}, {"January 2026", "line"}, {"2026", "line"}, {"Q1 2026", "line"},
		{"2026-Q1", "line"}, {"2026-01-05", "line"}, {"Payments", "bar"}, {"7", "bar"},
		// Past the years timeish takes, a number of four digits is not one.
		{"5000", "bar"}, {"0042", "bar"},
	} {
		r := csvIn("x,n\n" + c.x + ",1\n")
		if got := path(t, optionOf(t, r), "series", 0, "type"); got != c.kind {
			t.Errorf("x %q: %v, want %s", c.x, got, c.kind)
		}
	}
}

func TestCSVEachType(t *testing.T) {
	stacked := optionOf(t, csvIn(signupsCSV, "--type", "stacked-bars"))
	for i := range 3 {
		s := path(t, stacked, "series", i).(map[string]any)
		if s["stack"] != "all" || s["type"] != "bar" || (s["itemStyle"] != nil) != (i == 2) {
			t.Errorf("stacked-bars series %d: %v (only the top one rounded)", i, s)
		}
	}
	areas := optionOf(t, csvIn(signupsCSV, "--type", "line-stacked"))
	if s := path(t, areas, "series", 1).(map[string]any); s["stack"] != "all" || s["areaStyle"] == nil {
		t.Errorf("line-stacked: %v", s)
	}
	horizontal := optionOf(t, csvIn("team,closed\nPayments,42\nSearch,35\n", "--type", "bar-horizontal"))
	if got := jsonOf(path(t, horizontal, "yAxis")); got != `{"data":["Payments","Search"],"inverse":true,"type":"category"}` {
		t.Errorf("bar-horizontal yAxis: %s", got)
	}
	if path(t, horizontal, "series", 0, "label") == nil {
		t.Errorf("one horizontal series is labelled with its values")
	}

	r := csvIn("height,weight\n161,51\n167,\n170,63\n", "--type", "scatter")
	scatter := optionOf(t, r)
	if got := jsonOf(path(t, scatter, "series", 0, "data")); got != `[[161,51],[170,63]]` {
		t.Errorf("scatter data: %s", got)
	}
	if path(t, scatter, "title", "text") != "weight by height" || path(t, scatter, "xAxis", "name") != "height" {
		t.Errorf("scatter names: %v, %v", path(t, scatter, "title"), path(t, scatter, "xAxis"))
	}
	if !strings.Contains(r.stderr, "1 point left out for a gap in x or y") {
		t.Errorf("scatter stderr: %q", r.stderr)
	}

	pie := optionOf(t, csvIn("source,share\nSearch,48\nDirect,\nEmail,14\n", "--type", "pie"))
	if got := jsonOf(path(t, pie, "series", 0, "data")); got != `[{"name":"Search","value":48},{"name":"Email","value":14}]` {
		t.Errorf("pie data: %s", got)
	}
}

func TestCSVReadsNumbersAsTheyAreWritten(t *testing.T) {
	r := csvIn("x;a;b\nP;\"12,500\";45%\nQ;NA;null\nR;-3.5;N/A\n")
	o := optionOf(t, r)
	if got := jsonOf(numbersOf(path(t, o, "series", 0, "data"))); got != `[12500,null,-3.5]` {
		t.Errorf("a: %s", got)
	}
	if got := jsonOf(path(t, o, "series", 1, "data")); got != `[45,null,null]` {
		t.Errorf("b: %s", got)
	}
	tabs := optionOf(t, csvIn("x\ty\nP\t1\n"))
	if got := jsonOf(path(t, tabs, "series", 0, "data")); got != `[1]` {
		t.Errorf("tab-separated: %s", got)
	}
}

// In a file of tabs, two tabs are an empty cell (t341): the reader took
// a tab after another as the space it skips after a comma, so a row with
// an empty cell was a field short, and a Jira export with an unassigned
// issue was refused as invalid_csv. A cell's leading spaces are still
// cut, as in a file of commas.
func TestCSVReadsATabFilesEmptyCells(t *testing.T) {
	const jira = "key\tassignee\tcreated\nA-1\t\t2026-01-05T10:00:00Z\nA-2\tbob\t2026-02-05T10:00:00Z\nA-3\t\t2026-02-06T10:00:00Z\n"
	if r := csvIn(jira, "--columns"); r.code != 0 || !strings.Contains(r.stdout, "3 columns, 3 rows") || !strings.Contains(r.stdout, "assignee  labels: 1 name, each on one row; 2 blank\n") {
		t.Errorf("the card's file: exit %d\n%s%s", r.code, r.stdout, r.stderr)
	}
	// Empty first, in the middle and last; and spaces before a cell.
	r := csvIn("key\tassignee\tn\n\tbob\t3\nA-2\t\t4\nA-3\tann\t\n A-4\t carl\t 5\n", "-x", "assignee", "-y", "n", "--print")
	if want := "assignee  n\nbob       3\n          4\nann\ncarl      5\n\n"; r.code != 0 || !strings.HasPrefix(r.stdout, want) {
		t.Errorf("empty cells: exit %d\n%s%s\nwant\n%s", r.code, r.stdout, r.stderr, want)
	}
	// The same table with commas reads the same.
	if a, b := csvIn(jira, "--columns").stdout, csvIn(strings.ReplaceAll(jira, "\t", ","), "--columns").stdout; a != b {
		t.Errorf("tabs and commas differ:\n%s\n%s", a, b)
	}
}

// Each country's spreadsheet export reads as its numbers are, and stderr
// says what was decided and what was taken off (t55). Each of these was
// refused, left out, or read a thousand times off before.
func TestCSVReadsEachCountrysExport(t *testing.T) {
	const nb, narrow = " ", " "
	for _, c := range []struct{ name, csv, want, note string }{
		{"German", "Monat;Umsatz\nJan;1.234,56\nFeb;987,5\n", `[1234.56,987.5]`,
			`line 2's "1.234,56" has a decimal comma, so the file's numbers are read with one`},
		{"German, whole numbers", "Monat;Umsatz\nJan;1.234\nFeb;12.500\n", `[1234,12500]`,
			`line 2's "1.234" is read as 1234, not 1.234, as a file divided by semicolons has a decimal comma: --decimal point reads it as 1.234`},
		{"French", "mois;ventes;part\njanv;1" + narrow + "234,5;12,5 %\nfévr;2" + nb + "000;7 %\n", `[1234.5,2000]`, "has a decimal comma"},
		{"Swiss", "Monat;Umsatz\nJan;CHF 1'234.50\nFeb;CHF 980.00\n", `[1234.5,980]`, "Umsatz is in CHF, taken off its numbers"},
		{"US accounts", "month,net\nJan,\"$1,234.50\"\nFeb,($200.00)\n", `[1234.5,-200]`, "net is in $, taken off its numbers"},
		{"SAP", "Monat;Betrag\nJan;1234,50-\nFeb;99,00\n", `[-1234.5,99]`, "has a decimal comma"},
		{"Indian", "month,sales\nJan,\"₹1,23,456.78\"\nFeb,\"₹2,000.00\"\n", `[123456.78,2000]`, "sales is in ₹"},
		{"Unicode minus", "x,n\nP,−3.5\nQ,2.25\n", `[-3.5,2.25]`, ""},
		{"no value and a failed formula", "x,n\nP,-\nQ,#N/A\nR,:\nS,#DIV/0!\nT,4.5\n", `[null,null,null,null,4.5]`,
			"n: line 5's #DIV/0! is a formula that failed, drawn as a gap"},
	} {
		r := csvIn(c.csv)
		if got := jsonOf(numbersOf(path(t, optionOf(t, r), "series", 0, "data"))); got != c.want {
			t.Errorf("%s: %s, want %s; stderr %q", c.name, got, c.want, r.stderr)
		}
		if !strings.Contains(r.stderr, c.note) {
			t.Errorf("%s: stderr %q, want %q", c.name, r.stderr, c.note)
		}
	}
	r := csvIn("x,n\nP,#VALUE!\nQ,#REF!\nR,1\n")
	if !strings.Contains(r.stderr, "n: 2 cells are formulas that failed (the first on line 2, #VALUE!), drawn as gaps\n") {
		t.Errorf("two errors: %q", r.stderr)
	}
	r = csvIn("x,n\nP,$1\nQ,€2\n")
	if !strings.Contains(r.stderr, "n is in $ and €, taken off its numbers and drawn on one axis as if one\n") {
		t.Errorf("two currencies: %q", r.stderr)
	}
}

// The decimal mark is the one the file's numbers show; when none shows
// one, the delimiter's, said in a file of semicolons or tabs; when they
// show both, each column's own; and --decimal's over all of these (t55).
func TestCSVDecidesTheDecimalMark(t *testing.T) {
	for _, c := range []struct {
		name, csv string
		args      []string
		want      string // each series' data
		note      string // on stderr, or "" for none about the mark
	}{
		{"a tab file, undecided", "x\tn\nP\t12,500\n", nil, `[12500]`,
			`line 2's "12,500" is read as 12500, not 12.5, as no number in the file has a decimal comma: --decimal comma reads it as 12.5`},
		{"a comma file, undecided, unsaid", "x,n\nP,\"12,500\"\nQ,1.234\n", nil, `[12500,1.234]`, ""},
		{"a comma file with a decimal comma", "a,b,c\nx,\"12,500\",\"1,5\"\n", nil, `[12.5] [1.5]`,
			`line 2's "1,5" has a decimal comma, so the file's numbers are read with one: line 2's "12,500" is 12.5`},
		{"a point beside it", "x;a;b\nP;1,5;3.25\nQ;2,5;4.75\n", nil, `[1.5,2.5] [3.25,4.75]`,
			`the file's numbers have both decimal marks, line 2's "1,5" a comma and line 2's "3.25" a point, so each column's are read with its own: --decimal comma or point reads them all with one`},
		// Along x, a month (03.2026) or a version (1.2) reads as a number
		// with a point: it decides no other column's mark, and x has its
		// own when its cells show one.
		// Months with dots are dates (t87), and decide no column's mark.
		{"months along x", "Monat;Umsatz\n03.2026;1.234\n04.2026;12.500\n", nil, `[[1772323200000,1234],[1775001600000,12500]]`,
			`line 2's "1.234" is read as 1234, not 1.234, as a file divided by semicolons has a decimal comma`},
		{"a scatter's x", "x;y\n3.25;1,5\n4.5;2,5\n", []string{"--type", "scatter"}, `[[3.25,1.5],[4.5,2.5]]`, `line 2's "1,5" has a decimal comma`},
		{"--decimal point", "Monat;Umsatz\nJan;1.234\nFeb;12.500\n", []string{"--decimal", "point"}, `[1.234,12.5]`, ""},
		{"--decimal ,", "x,n\nP,\"12,500\"\n", []string{"--decimal", ","}, `[12.5]`, ""},
	} {
		r := csvIn(c.csv, c.args...)
		var got []string
		for i := range len(path(t, optionOf(t, r), "series").([]any)) {
			got = append(got, jsonOf(path(t, optionOf(t, r), "series", i, "data")))
		}
		if strings.Join(got, " ") != c.want {
			t.Errorf("%s: %s, want %s; stderr %q", c.name, strings.Join(got, " "), c.want, r.stderr)
		}
		hasNote := strings.Contains(r.stderr, "decimal")
		if (c.note == "" && hasNote) || !strings.Contains(r.stderr, c.note) {
			t.Errorf("%s: stderr %q, want %q", c.name, r.stderr, c.note)
		}
	}
	if r := csvIn("x,n\nP,1\n", "--decimal", "dot"); r.code != exitUsage || !strings.Contains(r.stderr, "--decimal takes comma or point, and was given `dot`") {
		t.Errorf("--decimal dot: %+v", r)
	}
}

func TestCSVPicksColumnsByName(t *testing.T) {
	o := optionOf(t, csvIn(signupsCSV, "-x", "month", "-y", "team, pro", "--title", "Paid plans grew"))
	if path(t, o, "series", 0, "name") != "team" || path(t, o, "series", 1, "name") != "pro" || len(o["series"].([]any)) != 2 {
		t.Errorf("series: %v", o["series"])
	}
	if path(t, o, "title", "text") != "Paid plans grew" {
		t.Errorf("title: %v", o["title"])
	}
}

// A column of numbers with a typo in it is left out of the default with a
// warning, and exits 4 (t69); named with -y, it is an error at its line.
func TestCSVNamesWhatItLeftOut(t *testing.T) {
	typo := strings.Replace(signupsCSV, "Feb,1342,201", "Feb,1342,2O1", 1)
	r := csvIn(typo)
	var o map[string]any
	if err := json.Unmarshal([]byte(r.stdout), &o); err != nil {
		t.Fatalf("not JSON: %v\n%s", err, r.stdout)
	}
	if len(o["series"].([]any)) != 2 || r.code != exitcode.Warnings.Int() ||
		!strings.Contains(r.stderr, "warning pro: left out: line 3 is \"2O1\", not a number (--gaps draws it, with a gap there)\n") {
		t.Errorf("series %v, exit %d, stderr %q", o["series"], r.code, r.stderr)
	}
	r = csvIn(typo, "-y", "pro")
	if r.code != exitcode.MalformedInput.Int() || r.stdout != "" ||
		!strings.Contains(r.stderr, `stdin, line 3: pro is "2O1", which is not a number (invalid_csv)`+"\n--gaps draws it, with a gap there") {
		t.Errorf("-y pro: %+v", r)
	}
	// A label column is no typo: it is not mentioned, and the exit is 0.
	r = csvIn("x,label,code,n\nP,first,Q1,1\nQ,second,A7,2\n")
	if strings.Contains(r.stderr, "left out") || r.code != 0 {
		t.Errorf("exit %d, stderr: %q", r.code, r.stderr)
	}
}

// What leaves a column out says so wherever the answer goes: in --json's
// warnings, and with -o, as the file is still written (t69).
func TestCSVLeavingAColumnOutIsAWarning(t *testing.T) {
	typo := "month,a,b\nJan,10,5\nFeb,12,6\nMar,1O,7\nApr,14,8\n"
	r := csvIn(typo, "--json")
	var got report.Report
	if err := json.Unmarshal([]byte(r.stdout), &got); err != nil {
		t.Fatalf("%v: %q", err, r.stdout)
	}
	want := []report.Warning{{Severity: "warning", Path: "a", Message: `left out: line 4 is "1O", not a number (--gaps draws it, with a gap there)`}}
	if r.code != exitcode.Warnings.Int() || got.Exit != exitcode.Warnings || !slices.Equal(got.Warnings, want) || r.stderr != "" {
		t.Errorf("--json: exit %d, %+v, stderr %q", r.code, got, r.stderr)
	}
	out := filepath.Join(t.TempDir(), "typo.json")
	r = csvIn(typo, "-o", out)
	if _, err := os.Stat(out); err != nil || r.code != exitcode.Warnings.Int() || !strings.Contains(r.stderr, "warning a: left out") {
		t.Errorf("-o: %v, %+v", err, r)
	}
}

// --json carries what stderr says without it: the notes, each line as
// stderr has it without the prefix, and a left-out column as a warning
// (t78).
func TestCSVJSONHasTheNotesStderrHas(t *testing.T) {
	const file = "date,revenue,margin,typo\n2026-01-05,$1234,45%,1\n2026-01-12,$1410,47%,2\n2026-01-19,$1388,44%,x3\n"
	text, asJSON := csvIn(file), csvIn(file, "--json")
	var got report.Report
	if err := json.Unmarshal([]byte(asJSON.stdout), &got); err != nil {
		t.Fatalf("%v: %q", err, asJSON.stdout)
	}
	var want []string
	for _, line := range strings.Split(strings.TrimSuffix(text.stderr, "\n"), "\n") {
		if note, ok := strings.CutPrefix(line, "chartshot csv: "); ok {
			want = append(want, note)
		}
	}
	if len(want) < 3 || !slices.Equal(got.Notes, want) || asJSON.stderr != "" {
		t.Errorf("notes:\n got %q\nwant %q\nstderr %q", got.Notes, want, asJSON.stderr)
	}
	if len(got.Warnings) != 1 || got.Warnings[0].Path != "typo" || slices.ContainsFunc(got.Notes, func(n string) bool { return strings.Contains(n, "left out") }) {
		t.Errorf("warnings %+v, notes %q", got.Warnings, got.Notes)
	}
}

// --gaps keeps a column of numbers with cells that are not, each a gap
// and each named; a column mostly of something else stays out (t69).
func TestCSVGapsKeepsAColumnWithATypo(t *testing.T) {
	r := csvIn("month,a,b\nJan,10,5\nFeb,12,6\nMar,1O,7\nApr,14,8\n", "--gaps")
	o := optionOf(t, r)
	if got := jsonOf(path(t, o, "series", 0, "data")); got != `[10,12,null,14]` || r.code != 0 ||
		!strings.Contains(r.stderr, "chartshot csv: a: line 4's \"1O\" is not a number, drawn as a gap (--gaps)\n") {
		t.Errorf("data %s, exit %d, stderr %q", got, r.code, r.stderr)
	}
	r = csvIn("month,a\nJan,10\nFeb,x\nMar,1O\nApr,14\nMay,15\nJun,16\n", "--gaps", "-y", "a")
	if got := jsonOf(path(t, optionOf(t, r), "series", 0, "data")); got != `[10,null,null,14,15,16]` ||
		!strings.Contains(r.stderr, `a: 2 cells are not numbers (the first on line 3, "x"), drawn as gaps (--gaps)`) {
		t.Errorf("-y a: data %s, stderr %q", got, r.stderr)
	}
	// Notes with a number in one are not a column of numbers.
	r = csvIn("month,a,b\nJan,10,5\nFeb,x,6\nMar,1O,7\nApr,14,8\nMay,y,9\n", "--gaps")
	if r.code != exitcode.Warnings.Int() || !strings.Contains(r.stderr, "warning a: left out: line 3's \"x\", line 4's \"1O\" and line 6's \"y\" are not numbers\n") {
		t.Errorf("mostly not numbers: %+v", r)
	}
	// The gaps stay with their rows when the rows are put in date order.
	r = csvIn("day,n\n2026-01-03,3\n2026-01-01,1\n2026-01-02,oops\n2026-01-04,4\n", "--gaps")
	if got := jsonOf(path(t, optionOf(t, r), "series", 0, "data")); got != `[[1767225600000,1],[1767312000000,null],[1767398400000,3],[1767484800000,4]]` {
		t.Errorf("in date order: %s", got)
	}
}

// A column with no number in it is named too, unless it is labels: one
// written as numbers but read as none, or one of only gaps, was left out
// unsaid (t50). So is one whose numbers have both decimal marks, with
// why, and one --decimal reads none of (t55).
func TestCSVNamesAColumnWithNoNumbersLeftOut(t *testing.T) {
	r := csvIn("a,b,c\nx,,2\ny,NA,3\n")
	if !strings.Contains(r.stderr, "warning b: left out: it holds no numbers, only gaps\n") {
		t.Errorf("gaps: %q", r.stderr)
	}
	// The first cell written as a number is named, not a word before it.
	r = csvIn("a,b,c\nx,none,2\ny,1:30,3\n")
	if !strings.Contains(r.stderr, "warning b: left out: line 3 is \"1:30\", not a number\n") {
		t.Errorf("after a word: %q", r.stderr)
	}
	r = csvIn("a,b,c\nx,10:30,2\n")
	if !strings.Contains(r.stderr, "warning b: left out: line 2 is \"10:30\", not a number\n") {
		t.Errorf("a time: %q", r.stderr)
	}
	const both = "a;b;c\nx;1,5;7\ny;3.25;8\n"
	r = csvIn(both)
	if !strings.Contains(r.stderr, "warning b: left out: line 3 is \"3.25\", not a number (with a decimal point it is 3.25, but line 2's \"1,5\" has a decimal comma)\n") {
		t.Errorf("both marks: %q", r.stderr)
	}
	r = csvIn(both, "-y", "b")
	if r.code != exitcode.MalformedInput.Int() || !strings.Contains(r.stderr, `stdin, line 3: b is "3.25", which is not a number (invalid_csv)`+"\n"+
		`with a decimal point it is 3.25, but line 2's "1,5" has a decimal comma`) {
		t.Errorf("-y b: %+v", r)
	}
	r = csvIn("a,b,c\nx,\"1,5\",7\n", "--decimal", "point")
	if !strings.Contains(r.stderr, "warning b: left out: line 2 is \"1,5\", not a number (with a decimal comma it is 1.5: --decimal comma reads the file so)\n") {
		t.Errorf("--decimal point: %q", r.stderr)
	}
}

// An export from a spreadsheet has rows around its table: a title and the
// day it was written above the header, blank rows, and under the data a
// total and the source. csv leaves them out, and says which by line, so
// that a row taken for one can be found (t82). A row of one cell under
// the data stays when it is a date among dates, a month with nothing yet.
func TestCSVLeavesOutRowsAroundTheTable(t *testing.T) {
	const export = "Umsatz nach Region\n" +
		"Stand: 01.12.2026;;\n" +
		";;\n" +
		"Monat;Nord;Süd\n" +
		"2026-01;1,5;2\n" +
		";;\n" +
		"2026-02;n.v.;3\n" +
		"2026-03;;\n" +
		";;\n" +
		"Summe;1,5;5\n" +
		"Quelle: ERP-Export, vorläufige Zahlen, nicht geprüft\n"
	r := csvIn(export)
	if r.code != 0 {
		t.Fatalf("%+v", r)
	}
	o := optionOf(t, r)
	if got := jsonOf(path(t, o, "series", 0, "data")); got != `[[1767225600000,1.5],[1769904000000,null],[1772323200000,null]]` {
		t.Errorf("Nord: %s", got)
	}
	for _, want := range []string{
		"chartshot csv: line of Nord, Süd by Monat (dates, on a time axis labelled by month), 3 rows\n",
		"chartshot csv: left out above the header, lines 1 (Umsatz nach Region) and 2 (Stand: 01.12.2026); " +
			"and below the data, lines 10 (Summe, a total) and 11 (Quelle: ERP-Export, vorläufige Zahlen,…)\n",
	} {
		if !strings.Contains(r.stderr, want) {
			t.Errorf("stderr %q, want %q", r.stderr, want)
		}
	}

	for _, c := range []struct{ name, csv, rows, note string }{
		{"a delimiter under a title", "Sales report\nmonth;n\nJan;1,5\nFeb;2\n", `["Jan","Feb"]`, "above the header, line 1 (Sales report)"},
		{"a note under labels", "city,n\nRoma,1\nMilano,2\nSource: ISTAT\n", `["Roma","Milano"]`, "below the data, line 4 (Source: ISTAT)"},
		{"a total under labels", "region,n\nNord,1\nSüd,2\nGrand total,3\n", `["Nord","Süd"]`, "line 4 (Grand total, a total)"},
		{"a word that starts as one", "region,n\nNord,1\nTotally,2\n", `["Nord","Totally"]`, ""},
		{"a month to come", "month,n\nJan,1\nFeb,\n", `["Jan","Feb"]`, ""},
	} {
		r := csvIn(c.csv, "--type", "bar")
		if got := jsonOf(path(t, optionOf(t, r), "xAxis", "data")); got != c.rows {
			t.Errorf("%s: rows %s, want %s", c.name, got, c.rows)
		}
		if c.note == "" && strings.Contains(r.stderr, "left out") || !strings.Contains(r.stderr, c.note) {
			t.Errorf("%s: stderr %q", c.name, r.stderr)
		}
	}
	// A date with nothing yet stays on a time axis.
	if got := jsonOf(path(t, optionOf(t, csvIn("d,n\n2026-01,1\n2026-02,\nSource: x\n")), "series", 0, "data")); got != `[[1767225600000,1],[1769904000000,null]]` {
		t.Errorf("a date to come: %s", got)
	}
}

// The note on the rows left out is kept however the rows are then put:
// in date order, into --every's periods, a series for each name, and in
// --json's notes. It was read off the last table made of the file's, and
// those lost it (t92).
func TestCSVNamesRowsAroundTheTableHoweverItIsDrawn(t *testing.T) {
	const report = "Sales report\ndate,sales\n2026-01-02,1\n2026-01-01,2\n2026-01-03,3\nTotal,6\n"
	const note = "left out above the header, line 1 (Sales report); and below the data, line 6 (Total, a total)"
	for _, args := range [][]string{nil, {"--every", "week"}} {
		if r := csvIn(report, args...); r.code != 0 || !strings.Contains(r.stderr, "chartshot csv: "+note+"\n") {
			t.Errorf("%q: %+v", args, r)
		}
	}
	o := parseObject(t, "--json", csvIn(report, "--json"))
	var got struct {
		Notes []string `json:"notes"`
	}
	if err := json.Unmarshal([]byte(o.raw), &got); err != nil || !slices.Contains(got.Notes, note) {
		t.Errorf("--json notes %q", got.Notes)
	}
	const long = "Sales report\nmonth,region,sales\n2026-02,Nord,1\n2026-01,Nord,2\n2026-01,Sud,3\n2026-02,Sud,4\n"
	if r := csvIn(long, "--by", "region"); r.code != 0 || !strings.Contains(r.stderr, "chartshot csv: left out above the header, line 1 (Sales report)\n") {
		t.Errorf("--by: %+v", r)
	}
}

// Rows left out by the thousand are named by the first six and a count,
// not each on one line of stderr (t92).
func TestCSVNamesManyRowsLeftOutInShort(t *testing.T) {
	var b strings.Builder
	b.WriteString("month,n\n2026-01,1\n2026-02,2\n")
	for i := range 40000 {
		fmt.Fprintf(&b, "Note %d\n", i)
	}
	r := csvIn(b.String())
	if r.code != 0 || !strings.Contains(r.stderr, "chartshot csv: left out below the data, lines 4 (Note 0), 5 (Note 1), 6 (Note 2), 7 (Note 3), 8 (Note 4), 9 (Note 5) and 39994 more\n") ||
		len(r.stderr) > 2000 {
		t.Errorf("exit %d, %d bytes of stderr: %.300q", r.code, len(r.stderr), r.stderr)
	}
}

// A title with a comma in it above a table of semicolons, or a title of
// two cells, does not decide the delimiter or stand for the header: most
// of the first lines agree on the table's (t92).
func TestCSVReadsTheDelimiterOfTheTableUnderATitle(t *testing.T) {
	for _, c := range []struct{ name, csv string }{
		{"a comma in a title", "Umsatz nach Region, vorläufig\nMonat;Nord;Süd\n2026-01;1,5;2\n2026-02;3;4,25\n"},
		{"a semicolon in a title", "Umsatz; vorläufig\nMonat;Nord;Süd\n2026-01;1,5;2\n2026-02;3;4,25\n"},
		{"a semicolon above commas", "Sales; Q1\nmonth,Nord,Süd\n2026-01,1.5,2\n2026-02,3,4.25\n"},
	} {
		r := csvIn(c.csv)
		o := optionOf(t, r)
		if got := jsonOf(path(t, o, "series", 1, "data")); r.code != 0 || got != `[[1767225600000,2],[1769904000000,4.25]]` ||
			!strings.Contains(r.stderr, "left out above the header, line 1 (") {
			t.Errorf("%s: %s\n%s", c.name, got, r.stderr)
		}
	}
}

// A comma in the header's words and a decimal comma in each row are as
// many commas a line as semicolons or tabs: the file is divided at those,
// and was at the commas, with nothing said (t528). A delimiter inside a
// quoted cell divides nothing.
func TestCSVReadsTheDelimiterUnderAHeaderWithAComma(t *testing.T) {
	for _, c := range []struct{ name, csv, series, x, data string }{
		{"semicolons", "Monat;Umsatz, Mio. EUR\nJan;1,50\nFeb;2,75\nMrz;3,20\nApr;4,10\n", "Umsatz, Mio. EUR", `["Jan","Feb","Mrz","Apr"]`, `[1.5,2.75,3.2,4.1]`},
		{"in brackets", "Ort;Temperatur (innen, °C)\nBad;21,5\nFlur;18,2\n", "Temperatur (innen, °C)", `["Bad","Flur"]`, `[21.5,18.2]`},
		{"tabs", "city\tpop, m\nOslo\t0,7\nRom\t2,8\n", "pop, m", `["Oslo","Rom"]`, `[0.7,2.8]`},
		{"more commas than semicolons", "Ort, Raum;Wert, Mittel, kW\na,b;1,5\nc,d;2,5\n", "Wert, Mittel, kW", `["a,b","c,d"]`, `[1.5,2.5]`},
		{"semicolons in quoted cells", "\"name;id\",v\n\"a;1\",5\n\"b \"\";\"\" 2\",6\n", "v", `["a;1","b \";\" 2"]`, `[5,6]`},
		{"an inch mark is no quote", "size;v, net\n5\";1,5\n6\";2,5\n", "v, net", ``, `[1.5,2.5]`},
	} {
		r := csvIn(c.csv, "--type", "bar")
		if c.x == "" {
			// encoding/csv refuses a bare quote: only the delimiter is asked.
			if d, width := delimiter([]byte(c.csv)); d != ';' || width != 2 {
				t.Errorf("%s: delimiter %q, width %d", c.name, d, width)
			}
			continue
		}
		o := optionOf(t, r)
		if x, data, series := jsonOf(path(t, o, "xAxis", "data")), jsonOf(path(t, o, "series", 0, "data")), path(t, o, "series", 0, "name"); x != c.x || data != c.data || series != c.series {
			t.Errorf("%s: %v of %s over %s\n%s", c.name, series, data, x, r.stderr)
		}
	}
	// Every line one quoted cell, as a program that quotes a line writes
	// it: refused as one column, and not divided at its spaces.
	if r := csvIn("\"month of;v\"\n\"Jan 2026;5\"\n\"Feb 2026;6\"\n"); r.code != 3 || !strings.Contains(r.stderr, "has one column") {
		t.Errorf("quoted lines: exit %d, %s", r.code, r.stderr)
	}
}

// A long table, a row for each x and name, draws a series for each name,
// as a wide one draws one for each column: drawn as it is, every name's
// row stood along x under one label repeated (t82). csv finds the column
// of names when only one fits, and --by names it when more do.
func TestCSVDrawsALongTableASeriesForEachName(t *testing.T) {
	// Kommentar is a note at most once beside each Monat: a column of
	// names has no empty cell.
	const long = "Monat;Region;Umsatz;Kosten;Kommentar\n" +
		"2026-01;Nord;1,5 €;1;\n2026-01;Süd;2 €;1;Messe\n" +
		"2026-02;Nord;3;2;Nachbuchung\n2026-02;Süd;n.v.;2;\n2026-03;Nord;4;3;\n"
	r := csvIn(long)
	o := optionOf(t, r)
	if r.code != 0 || jsonOf(path(t, o, "title", "text")) != `"Umsatz"` {
		t.Fatalf("%+v", r)
	}
	for s, want := range [][2]string{
		{`"Nord"`, `[[1767225600000,1.5],[1769904000000,3],[1772323200000,4]]`},
		{`"Süd"`, `[[1767225600000,2],[1769904000000,null],[1772323200000,null]]`},
	} {
		if name, data := jsonOf(path(t, o, "series", s, "name")), jsonOf(path(t, o, "series", s, "data")); name != want[0] || data != want[1] {
			t.Errorf("series %d: %s %s", s, name, data)
		}
	}
	if !strings.Contains(r.stderr, "chartshot csv: a row for each Monat and Region, so a series for each Region (Nord, Süd), of Umsatz (-y Kosten draws another)\n") ||
		strings.Count(r.stderr, "decimal comma") != 1 || strings.Count(r.stderr, "in €") != 1 {
		t.Errorf("stderr: %q", r.stderr)
	}
	r = csvIn(long, "-y", "Kosten", "--split")
	if got := jsonOf(path(t, chartOf(optionOf(t, r)), "yAxis")); r.code != 0 || got != `[{"gridIndex":0,"name":"Nord","nameTextStyle":{"align":"left"},"scale":true,"type":"value"},{"gridIndex":1,"name":"Süd","nameTextStyle":{"align":"left"},"scale":true,"type":"value"}]` {
		t.Errorf("--split: %s\n%s", got, r.stderr)
	}

	// A wide table with a column of labels beside x is not long: x does
	// not repeat.
	if o := optionOf(t, csvIn("city,country,n\nRoma,IT,1\nParis,FR,2\nMilano,IT,3\n")); jsonOf(path(t, o, "series", 0, "name")) != `"n"` {
		t.Errorf("a wide table: %v", o["series"])
	}

	// Two columns of names fit: csv draws the table as it is, and says
	// which --by would split it.
	const two = "day,region,channel,n\n2026-01-01,Nord,web,1\n2026-01-01,Süd,shop,2\n2026-01-02,Nord,shop,3\n2026-01-02,Süd,web,4\n"
	r = csvIn(two)
	if len(path(t, optionOf(t, r), "series").([]any)) != 1 ||
		!strings.Contains(r.stderr, "day repeats, as in a long table, a row for each day and name: --by region or --by channel draws a series for each name in it") {
		t.Errorf("two columns of names: %q", r.stderr)
	}
	if o := optionOf(t, csvIn(two, "--by", "channel")); jsonOf(path(t, o, "series", 0, "name")) != `"web"` {
		t.Errorf("--by channel: %v", o["series"])
	}

	exitMalformed := exitcode.MalformedInput.Int()
	for _, c := range []struct {
		csv  string
		args []string
		code int
		want string
	}{
		{two, []string{"--by", "day"}, exitUsage, "--by names day, which is the x column"},
		{two, []string{"--by", "region", "--type", "pie"}, exitUsage, "a pie draws one column, and --by makes one for each name in region"},
		// -y of two columns draws a panel for each name (t179), as lines
		// or bars, and up to four of each.
		{long, []string{"-y", "Umsatz,Kosten", "--type", "stacked-bars"}, exitUsage,
			"-y names 2 columns of a long table, drawn in a panel for each name in Region, as lines or bars, and --type is stacked-bars: give -y one of them, for a series each"},
		{"m,r,a,b,c,d,e\n1,x,1,1,1,1,1\n1,y,1,1,1,1,1\n2,x,1,1,1,1,1\n2,y,1,1,1,1,1\n", []string{"--by", "r", "-y", "a,b,c,d,e"}, exitUsage,
			"a long table draws a panel for each name in r, with a series in each of each column -y names, up to 4, and -y names 5: give -y fewer"},
		{"m,r,a,b\n" + thirteenNames, []string{"--by", "r", "-y", "a,b"}, exitUsage,
			"-y names 2 columns of a long table, drawn in a panel for each name in r, up to 12, and it holds 13 (n01, n02, n03, n04, n05, n06 and 7 more): give -y one of them, for a series each"},
		{long, []string{"--by", "Regio"}, exitUsage, "did you mean `Region`?"},
		{"d,who,n\n2026-01-01,A,1\n2026-01-01,A,2\n", []string{"--by", "who"}, exitMalformed,
			"stdin, line 3: A is beside 2026-01-01 on line 2 too, and --by draws one value for each d and name"},
	} {
		r := csvIn(c.csv, c.args...)
		if r.code != c.code || r.stdout != "" || !strings.Contains(r.stderr, c.want) {
			t.Errorf("%q: exit %d, stderr %q; want %d and %q", c.args, r.code, r.stderr, c.code, c.want)
		}
	}
}

// A long table's -y of two columns, revenue and costs by region, draws
// a panel for each name with both in it (t179): it was refused, and a
// script called csv twice and laid out the panels by hand. Each column
// is a series of one name and colour in every panel, under one legend.
// A long table whose names start rows and end them is flows', which
// --type sankey draws, and csv says so where no --type was given (t186);
// the bars it drew of a series for each name had eight in a legend that
// ran onto a second row, over the y axis's top number, and the grid is
// now lower by a row for each it runs onto.
func TestCSVSaysATableOfFlowsAndMakesRoomForTheLegend(t *testing.T) {
	const flows = "source,target,amount\nsite,api,900\napp,api,400\napi,db,700\napi,cache,500\napi,queue,100\n"
	const hint = "chartshot csv: api is in both source and target: where each row is a flow, --type sankey draws them\n"
	if r := csvIn(flows); !strings.Contains(r.stderr, hint) {
		t.Errorf("no hint: %s", r.stderr)
	}
	for _, args := range [][]string{{"--type", "bar"}, {"--type", "sankey"}} {
		if r := csvIn(flows, args...); strings.Contains(r.stderr, "where each row is a flow") {
			t.Errorf("%v: %s", args, r.stderr)
		}
	}
	if r := csvIn("month,region,sales\n2026-01,Nord,10\n2026-01,Sud,12\n2026-02,Nord,11\n2026-02,Sud,13\n"); strings.Contains(r.stderr, "flow") {
		t.Errorf("no names shared: %s", r.stderr)
	}

	var eight strings.Builder
	eight.WriteString("month,alpha_api,beta_api,gamma_api,delta_api,omega_api,sigma_api,kappa_api,theta_api\n")
	for m := 1; m <= 6; m++ {
		fmt.Fprintf(&eight, "2026-%02d,1,2,3,4,5,6,7,8\n", m)
	}
	for _, c := range []struct {
		args []string
		top  float64
	}{
		{nil, 76},
		{[]string{"--title", "Requests by service"}, 100},
		{[]string{"--title", "Requests by service", "-w", "1000", "-h", "500"}, 52},
		{[]string{"-y", "alpha_api,beta_api"}, 52},
	} {
		o := chartOf(optionOf(t, csvIn(eight.String(), append([]string{"--type", "bar"}, c.args...)...)))
		if got := path(t, o, "grid", "top"); got != c.top {
			t.Errorf("%v: grid top %v, want %v; legend %s", c.args, got, c.top, jsonOf(path(t, o, "legend")))
		}
	}
}

// --name renames a long table's measure in every panel and the legend,
// and a name of --by's column the panel it heads (t191). A panel's own
// series, Umsatz (Nord), which a refusal once offered, renamed alone
// put every series renamed in the first panel and left the legend
// naming Umsatz: it is refused, saying the two that work.
func TestCSVNamesALongTablesMeasuresAndPanels(t *testing.T) {
	const long = "Monat;Region;Umsatz;Kosten\n" +
		"2026-01;Nord;150;90\n2026-01;Süd;130;80\n2026-01;West;150;95\n" +
		"2026-02;Nord;90;60\n2026-02;Süd;120;75\n2026-02;West;155;90\n"
	drawn := func(o map[string]any) string {
		var out []string
		for _, s := range path(t, o, "series").([]any) {
			out = append(out, fmt.Sprintf("%s@%v", s.(map[string]any)["name"], s.(map[string]any)["yAxisIndex"]))
		}
		for _, y := range path(t, o, "yAxis").([]any) {
			out = append(out, y.(map[string]any)["name"].(string))
		}
		return strings.Join(out, " ") + " " + jsonOf(path(t, o, "legend", "data"))
	}
	for _, c := range []struct{ names, want string }{
		{"Umsatz=Revenue,Kosten=Costs", `Revenue@0 Costs@0 Revenue@1 Costs@1 Revenue@2 Costs@2 Nord Süd West ["Revenue","Costs"]`},
		{"Nord=North,Süd=South", `Umsatz@0 Kosten@0 Umsatz@1 Kosten@1 Umsatz@2 Kosten@2 North South West ["Umsatz","Kosten"]`},
		{"Kosten=Costs,West=Westen,Monat=Month", `Umsatz@0 Costs@0 Umsatz@1 Costs@1 Umsatz@2 Costs@2 Nord Süd Westen ["Umsatz","Costs"]`},
	} {
		r := csvIn(long, "--by", "Region", "-y", "Umsatz,Kosten", "--name", c.names)
		if got := drawn(chartOf(optionOf(t, r))); got != c.want {
			t.Errorf("--name %s:\n got %s\nwant %s\n%s", c.names, got, c.want, r.stderr)
		}
	}
	if r := csvIn(long, "--by", "Region", "-y", "Umsatz,Kosten", "--name", "Monat=Month,Umsatz=Revenue"); !strings.Contains(r.stderr, "chartshot csv: line of Revenue, Kosten by Month (") {
		t.Errorf("x and a measure: %s", r.stderr)
	}
	for _, c := range []struct{ names, said string }{
		{"Umsatz (Nord)=Revenue", "--name names `Umsatz (Nord)`, Umsatz in Nord's panel, and the legend names Umsatz once for every panel: --name Umsatz=NAME renames it in each, and --name Nord=NAME the panel"},
		{"Umsatz=Money,Kosten=Money", "--name gives two of them one name, Money: give each its own"},
		{"Nord=X,Süd=X", "--name gives two of them one name, X: give each its own"},
		{"Umsatz=A,Umsatz=B", "--name names `Umsatz` twice, A and B: give it one name"},
		{"Umsats=A", "--name names `Umsats`, and it is none of the columns drawn (Umsatz and Kosten), the names in Region (Nord, Süd, West) or x (Monat); did you mean `Umsatz`?"},
	} {
		r := csvIn(long, "--by", "Region", "-y", "Umsatz,Kosten", "--name", c.names)
		if r.code == 0 || !strings.Contains(r.stderr, "chartshot csv: "+c.said+"\n") {
			t.Errorf("--name %s: exit %d\n%s", c.names, r.code, r.stderr)
		}
	}
}

// Panels under a title and a subtitle each have the room for both, so
// side by side they share one top, and one above the next one height,
// where the subtitle's room came off the first alone (t192): 102, 84
// and 84 on a slide. A legend beside the title stays in line with it,
// where it went down between the title's row and the subtitle's, under
// the right panel's name; a slide's labels, hanging under its panels,
// leave the mark its corner; and a title is measured as the server's
// font draws it, larger on a slide, against the legend beside it.
func TestCSVLaysPanelsOutUnderATitleAndSubtitle(t *testing.T) {
	const long = "Monat,Region,Umsatz,Kosten\n" +
		"2026-01,Nord,150,90\n2026-01,Süd,130,80\n2026-01,West,150,95\n" +
		"2026-02,Nord,90,60\n2026-02,Süd,120,75\n2026-02,West,155,90\n"
	edges := func(o map[string]any, key string) string {
		var out []string
		for _, g := range path(t, o, "grid").([]any) {
			out = append(out, fmt.Sprint(g.(map[string]any)[key]))
		}
		return strings.Join(out, " ")
	}
	o := chartOf(optionOf(t, csvIn(long, "--by", "Region", "-y", "Umsatz,Kosten", "--slide", "--title", "Sales", "--subtitle", "By month")))
	if tops, bottoms := edges(o, "top"), edges(o, "bottom"); tops != "102 102 102" || bottoms != "48 48 48" || path(t, o, "legend", "top") != 12.0 {
		t.Errorf("side by side: tops %s, bottoms %s, legend %s", tops, bottoms, jsonOf(path(t, o, "legend")))
	}
	// One above the next, at the height csv lays them out for and the
	// file carries (t265): 750 with the subtitle, and each panel as tall
	// as the others to a pixel.
	r := csvIn(long, "--by", "Region", "-y", "Umsatz,Kosten", "--title", "Sales", "--subtitle", "By month")
	body := optionOf(t, r)
	o = chartOf(body)
	at := func(v any, from float64) float64 {
		if s, ok := v.(string); ok {
			f, _ := strconv.ParseFloat(strings.TrimSuffix(s, "%"), 64)
			return f * 750 / 100
		}
		return from + v.(float64)
	}
	var heights []float64
	for _, g := range path(t, o, "grid").([]any) {
		g := g.(map[string]any)
		heights = append(heights, 750-at(g["bottom"], 0)-at(g["top"], 0))
	}
	if !strings.Contains(r.stderr, "3 panels: laid out 750 high, for room in each") || body["height"] != 750.0 || slices.Max(heights)-slices.Min(heights) > 2 || path(t, o, "grid", 0, "top") != 90.0 {
		t.Errorf("stacked: %v\n%s", heights, r.stderr)
	}
	// A chart of one plot: the legend by the title, the plot under both.
	const wide = "week,linux,macos,windows\n2026-01-05,1,2,3\n2026-01-12,2,3,4\n"
	o = chartOf(optionOf(t, csvIn(wide, "--title", "Downloads", "--subtitle", "January")))
	if path(t, o, "legend", "top") != 12.0 || path(t, o, "grid", "top") != 70.0 {
		t.Errorf("beside: legend %s, grid %v", jsonOf(path(t, o, "legend")), path(t, o, "grid", "top"))
	}
	// Under a title too long for it, the legend goes under the subtitle.
	o = chartOf(optionOf(t, csvIn(wide, "--title", "Weekly downloads by platform and by release", "--subtitle", "January")))
	if path(t, o, "legend", "top") != 58.0 || path(t, o, "legend", "left") != 16.0 {
		t.Errorf("under: legend %s", jsonOf(path(t, o, "legend")))
	}
	// A slide's title of 46 letters with three names beside it ran into
	// them from 48; at 1000 wide one of 60 has room.
	for _, c := range []struct {
		title string
		args  []string
		under bool
	}{
		{"Weekly downloads by platform and by release ch", []string{"--slide"}, true},
		{"Weekly downloads by platform and by release", []string{"--slide"}, false},
		{"Weekly downloads by platform and by release channel in 2026", []string{"-w", "1000", "-h", "500"}, false},
		{"Weekly downloads by platform", nil, false},
	} {
		o = chartOf(optionOf(t, csvIn(wide, append([]string{"--title", c.title}, c.args...)...)))
		if _, left := path(t, o, "legend").(map[string]any)["left"]; left != c.under {
			t.Errorf("%d letters %v: legend %s", len(c.title), c.args, jsonOf(path(t, o, "legend")))
		}
	}
}

func TestCSVDrawsALongTablesMeasuresInAPanelForEachName(t *testing.T) {
	const long = "Monat;Region;Umsatz;Kosten\n" +
		"2026-01;Nord;150 €;90 €\n2026-01;Süd;130 €;80 €\n2026-01;West;150 €;95 €\n" +
		"2026-02;Nord;90 €;60 €\n2026-02;Süd;;75 €\n2026-02;West;155 €;90 €\n" +
		"2026-03;Nord;150 €;95 €\n2026-03;Süd;133 €;80 €\n2026-03;West;100 €;60 €\n"
	r := csvIn(long, "--by", "Region", "-y", "Umsatz,Kosten", "--mark", "2026-02=Messe", "--mark", "2026-03=Preise")
	o := chartOf(optionOf(t, r))
	var names, axes []string
	var panels []float64
	for _, s := range path(t, o, "series").([]any) {
		names = append(names, s.(map[string]any)["name"].(string))
		panels = append(panels, s.(map[string]any)["yAxisIndex"].(float64))
	}
	for _, y := range path(t, o, "yAxis").([]any) {
		axes = append(axes, y.(map[string]any)["name"].(string))
	}
	if strings.Join(names, ",") != "Umsatz,Kosten,Umsatz,Kosten,Umsatz,Kosten" || fmt.Sprint(panels) != "[0 0 1 1 2 2]" ||
		strings.Join(axes, ",") != "Nord,Süd,West" || jsonOf(path(t, o, "legend", "data")) != `["Umsatz","Kosten"]` ||
		len(path(t, o, "grid").([]any)) != 3 || path(t, o, "title") != nil {
		t.Errorf("panels: %v in %v, axes %v; %s", names, panels, axes, jsonOf(o))
	}
	// Süd's Umsatz has a gap at Messe, and its Kosten none: Messe's line
	// is in Süd's panel alone, and Preise's once in each panel, on the
	// first series in it.
	var marked []string
	for n, s := range path(t, o, "series").([]any) {
		if line, ok := s.(map[string]any)["markLine"]; ok {
			marked = append(marked, fmt.Sprintf("%d:%d", n, len(line.(map[string]any)["data"].([]any))))
		}
	}
	if strings.Join(marked, " ") != "0:1 2:2 4:1" {
		t.Errorf("marks on %v: %s", marked, jsonOf(path(t, o, "series")))
	}
	for _, want := range []string{
		"chartshot csv: line of Umsatz, Kosten by Monat (dates, on a time axis labelled by month; a panel for each Region), 3 rows\n",
		"chartshot csv: a row for each Monat and Region, so a panel for each Region (Nord, Süd, West), each with Umsatz and Kosten\n",
		"chartshot csv: 3 panels: laid out 700 high, for room in each; or side by side: csv -w 800 -h 450, or --slide\n",
		"chartshot csv: --mark 2026-02 is a gap in Umsatz (Süd) alone: drawn there, its line in that panel, and not across Nord and West\n",
	} {
		if !strings.Contains(r.stderr, want) {
			t.Errorf("stderr wants %q:\n%s", want, r.stderr)
		}
	}
	// One measure by region: the panels share one scale from 0, so their
	// sizes compare, where each ran about its own numbers (t367).
	for n, y := range path(t, o, "yAxis").([]any) {
		if got := jsonOf(path(t, y, "max")); got != "200" {
			t.Errorf("panel %d's max: %s", n, got)
		}
	}
	if strings.Contains(r.stderr, "run about their numbers") || strings.Contains(r.stderr, "own y scale") {
		t.Errorf("stderr: %s", r.stderr)
	}
	// A gap in both of Süd's columns: its line once in Süd's panel.
	r = csvIn(strings.Replace(long, "2026-02;Süd;;75 €", "2026-02;Süd;;", 1), "--by", "Region", "-y", "Umsatz,Kosten", "--mark", "2026-02=Messe")
	marked = nil
	for n, s := range path(t, chartOf(optionOf(t, r)), "series").([]any) {
		if line, ok := s.(map[string]any)["markLine"]; ok {
			marked = append(marked, fmt.Sprintf("%d:%d", n, len(line.(map[string]any)["data"].([]any))))
		}
	}
	if strings.Join(marked, " ") != "2:1" || !strings.Contains(r.stderr, "--mark 2026-02 is a gap in Umsatz (Süd) and Kosten (Süd) alone: drawn there, its line in that panel, and not across Nord and West\n") {
		t.Errorf("a gap in both: marks on %v; %s", marked, r.stderr)
	}
	// Units unlike share a panel's axis, and it says so.
	r = csvIn(strings.ReplaceAll(long, " €;", ";"), "--by", "Region", "-y", "Umsatz,Kosten")
	if !strings.Contains(r.stderr, "chartshot csv: Umsatz in plain numbers and Kosten in €, on one axis in each panel: give -y the columns of one unit\n") {
		t.Errorf("units unlike: %s", r.stderr)
	}
	// All of one name: one chart of both, as a wide table's two columns.
	o = chartOf(optionOf(t, csvIn("m,r,a,b\n1,x,1,2\n2,x,3,4\n", "--by", "r", "-y", "a,b")))
	if jsonOf(path(t, o, "series", 1, "name")) != `"b"` || o["grid"] == nil || fmt.Sprintf("%T", o["grid"]) != "map[string]interface {}" {
		t.Errorf("one name: %s", jsonOf(o))
	}
}

// Bars' numbers that would run into each other at the size csv lays the
// chart out for (t163): those it writes unasked, on one series of
// horizontal bars, are left off, and --labels' are written where they
// fit, the server leaving out one of each two that would meet; each
// said, with the size that has room. 26 rows rising steadily ran theirs
// together at 400 high, and render warned of 25 pairs.
func TestCSVThinsNumbersThatRunTogether(t *testing.T) {
	rising := func(rows int) string {
		var b strings.Builder
		b.WriteString("name,v\n")
		for i := range rows {
			fmt.Fprintf(&b, "item%02d,%d\n", i, 600+25*i)
		}
		return b.String()
	}
	shown := func(o map[string]any) string {
		s := path(t, o, "series", 0).(map[string]any)
		return jsonOf(s["label"]) + " " + jsonOf(s["labelLayout"])
	}
	const on, thinned, off = `{"formatter":"{c:,.0f}","position":"right","show":true} null`, `{"formatter":"{c:,.0f}","position":"right","show":true} {"hideOverlap":true}`, `{"formatter":"{c:,.0f}","position":"right","show":false} null`
	for _, c := range []struct {
		rows int
		args []string
		want string
		note string
	}{
		{26, nil, off, "chartshot csv: the bars' numbers are left off: 26 rows at 400 high run them into each other: -h 450 gives each room, or --labels writes those that fit\n"},
		{25, nil, on, ""},
		{26, []string{"-h", "410"}, on, ""},
		{24, []string{"-h", "380"}, off, "-h 400 gives each room"},
		{26, []string{"--labels"}, thinned, "chartshot csv: --labels' numbers run into each other at 400 high, and the server writes one of each two that would (labelLayout.hideOverlap): -h 450 gives each room\n"},
		{26, []string{"--labels", "-h", "450"}, on, ""},
	} {
		r := csvIn(rising(c.rows), append([]string{"--type", "bar-horizontal"}, c.args...)...)
		if got := shown(chartOf(optionOf(t, r))); got != c.want || c.note == "" && strings.Contains(r.stderr, "into each other") || !strings.Contains(r.stderr, c.note) {
			t.Errorf("%d rows %v: %s\n%s", c.rows, c.args, got, r.stderr)
		}
	}
	// Weeks up the side are placed by their dates, 20 rows of 14 px at
	// 400 high, not by their numbers, in two bunches.
	var weeks strings.Builder
	weeks.WriteString("week,v\n")
	for i := range 20 {
		fmt.Fprintf(&weeks, "%s,%d\n", time.Date(2026, 1, 5+7*i, 0, 0, 0, 0, time.UTC).Format("2006-01-02"), 1000+i+1000*(i/10))
	}
	// Along dates each bar's number is its own text, and the series has no format.
	if r := csvIn(weeks.String(), "--type", "bar-horizontal"); shown(chartOf(optionOf(t, r))) != `{"position":"right","show":true} null` {
		t.Errorf("weeks: %s\n%s", shown(chartOf(optionOf(t, r))), r.stderr)
	}
	// Bars that stand, along x: a number is wider than a bar's place.
	r := csvIn(rising(26), "--type", "bar", "--labels")
	if got := jsonOf(path(t, chartOf(optionOf(t, r)), "series", 0, "labelLayout")); got != `{"hideOverlap":true}` ||
		!strings.Contains(r.stderr, "chartshot csv: --labels' numbers run into each other at 600 wide, and the server writes one of each two that would (labelLayout.hideOverlap): -w ") {
		t.Errorf("standing: %s\n%s", got, r.stderr)
	}
	// Apart where they have room, or are at heights apart: three series
	// of six months, and the parts of a stack, which are t190's.
	for _, args := range [][]string{
		{"--type", "bar", "--labels", "-w", "1000", "-h", "500"},
		{"--type", "bar", "--labels", "-w", "400", "-h", "300"},
		{"--type", "stacked-bars", "--labels", "-w", "400", "-h", "300"},
	} {
		file := rising(26)
		if args[1] == "bar" && args[4] == "400" || args[1] == "stacked-bars" {
			file = "month,a,b,c\nJan,7572,5058,2546\nFeb,8264,5466,2752\nMar,11230,7380,3750\nApr,9686,6384,3178\nMay,10378,6792,3384\nJun,13805,9090,4515\n"
		}
		r := csvIn(file, args...)
		if got := path(t, chartOf(optionOf(t, r)), "series", 0).(map[string]any)["labelLayout"]; got != nil || strings.Contains(r.stderr, "into each other") {
			t.Errorf("%v: %s\n%s", args, jsonOf(got), r.stderr)
		}
	}
	// A bar under 0 has its number past its end (t189), where three bars
	// of a month beside each other put -40 by -300 at 550 by 300, and
	// not at 600.
	for width, want := range map[string]string{"550": `{"hideOverlap":true}`, "600": "null"} {
		r := csvIn(negatives, "--type", "bar", "--labels", "-w", width, "-h", "300")
		if got := jsonOf(path(t, chartOf(optionOf(t, r)), "series", 1, "labelLayout")); got != want || want != "null" && !strings.Contains(r.stderr, "-w 600 gives each room\n") {
			t.Errorf("under 0 at %s: %s\n%s", width, got, r.stderr)
		}
	}
	// Two bars of a group beside each other at one height; numbers a bar
	// wide, at heights 60 apart on an axis to 1,200 (14 px at 400 high),
	// beside each other; and the parts of a stack too short for theirs,
	// which are left off (t190) and not thinned.
	var alternate strings.Builder
	alternate.WriteString("name,v\n")
	for i := range 26 {
		fmt.Fprintf(&alternate, "item%02d,%d\n", i, 1000+60*(i%2))
	}
	for _, c := range []struct {
		file string
		args []string
	}{
		{"name,a,b\nx,100,100\ny,200,200\nz,300,300\n", []string{"--type", "bar", "--labels", "-w", "1000"}},
		{alternate.String(), []string{"--type", "bar", "--labels"}},
		{"name,a,b\nx,6000,5000\ny,95,12\nz,5000,4000\n", []string{"--type", "stacked-bars", "--labels"}},
	} {
		r := csvIn(c.file, c.args...)
		if got := path(t, chartOf(optionOf(t, r)), "series", 0).(map[string]any)["labelLayout"]; got != nil || strings.Contains(r.stderr, "into each other") {
			t.Errorf("%v: %s\n%s", c.args, jsonOf(got), r.stderr)
		}
	}
}

// Two lines of 24 trees that cross twice, a stack of three whose top
// band is thinner than a line of text, and a year of one line.
const (
	treesCSV = "tree,north,south\nAsh,100,115\nBirch,114,113\nCedar,125,109\nDogwood,129,103\nElm,127,95\nFir,117,88\n" +
		"Ginkgo,104,80\nHazel,90,73\nIlex,78,68\nJuniper,71,66\nKatsura,72,66\nLarch,79,69\nMaple,92,74\nNutmeg,106,81\n" +
		"Oak,119,89\nPine,128,97\nQuince,129,104\nRowan,123,110\nSpruce,112,114\nTeak,98,114\nUlmus,84,113\nViburnum,74,108\nWillow,71,102\nYew,74,94\n"
	plansCSV  = "month,free,pro,team\nJan,120,40,10\nFeb,135,42,12\nMar,160,45,15\nApr,158,50,15\nMay,190,52,18\nJun,210,55,20\n"
	signupCSV = "month,signups\nJan,120\nFeb,135\nMar,160\nApr,158\nMay,190\nJun,210\nJul,205\nAug,230\nSep,260\nOct,255\nNov,280\nDec,300\n"
)

// --labels all writes a number at every point of a line, and where they
// run into each other the server writes one of each two that would, as
// --labels' on bars (t406): two lines of 24 trees warned of 3 pairs at
// 600 wide (W1201), exit 4. The sizes are the server's of 2026-12-17,
// with each number placed clear of the other lines (t408): the trees'
// numbers met at 700 wide and not at 750, and at 1200 by 400 and not by
// 450, their two at a crossing left off at any size; the stack's met at
// 600 by 300 and not by 350, and not at all by 400.
func TestCSVLabelsAllOnALineWritesThoseThatFit(t *testing.T) {
	const offTwo = "2 more are left off, with no room over their points or under them clear of the other lines and the axis's names\n"
	for _, c := range []struct {
		file    string
		args    []string
		thinned bool
		note    string
	}{
		{treesCSV, nil, true, "chartshot csv: --labels all's numbers run into each other at 600 by 400, and the server writes one of each two that would (labelLayout.hideOverlap): -w 750 gives them room; " + offTwo},
		{treesCSV, []string{"-w", "1200"}, true, "run into each other at 1200 by 400, and the server writes one of each two that would (labelLayout.hideOverlap): -h 450 gives them room; 1 more is left off, with no room over its point or under it clear of the other lines and the axis's names\n"},
		{treesCSV, []string{"-w", "750"}, false, "chartshot csv: --labels all leaves off 2 numbers at 750 by 400, with no room over their points or under them clear of the other lines and the axis's names\n"},
		{plansCSV, []string{"--type", "line-stacked"}, false, ""},
		{plansCSV, []string{"--type", "line-stacked", "-h", "300"}, true, "chartshot csv: --labels all's numbers run into each other at 600 by 300, and the server writes one of each two that would (labelLayout.hideOverlap): -h 350 gives each room\n"},
		{plansCSV, nil, false, ""},
		{signupCSV, nil, false, ""},
		{signupCSV, []string{"-w", "300"}, false, ""},
	} {
		r := csvIn(c.file, append([]string{"--type", "line", "--labels", "all"}, c.args...)...)
		o := chartOf(optionOf(t, r))
		for n := range path(t, o, "series").([]any) {
			got, want := jsonOf(path(t, o, "series", n).(map[string]any)["labelLayout"]), `{"hideOverlap":true}`
			if !c.thinned {
				want = "null"
			}
			if got != want {
				t.Errorf("%v: series %d's labelLayout %s, want %s", c.args, n, got, want)
			}
		}
		if c.note == "" && strings.Contains(r.stderr, "--labels all") || !strings.Contains(r.stderr, c.note) {
			t.Errorf("%v: stderr %s", c.args, r.stderr)
		}
	}
	// --labels alone writes a line's last number, which meets none.
	if r := csvIn(treesCSV, "--type", "line", "--labels"); strings.Contains(r.stderr, "into each other") || path(t, chartOf(optionOf(t, r)), "series", 0).(map[string]any)["labelLayout"] != nil {
		t.Errorf("--labels: %s", r.stderr)
	}
}

// --labels all writes each number of a line where no other line runs
// across it (t408): over each point, it was drawn across the other line
// where two ran close (W1202, exit 4), the trees' south 66 under the
// north line, and every number of a stack's middle band under the thin
// band over it. A line's goes under its point where over it is crossed,
// and is left off where under it is too, as at a crossing; a stack's
// goes in its own band, under its edge, else over it. Each was checked
// on the server of 2026-12-17: a number moved or left off warns where it
// was, and the chart csv writes draws with none.
func TestCSVLabelsAllPutsALinesNumbersClearOfTheOtherLines(t *testing.T) {
	// where is each number of series n: "-" off, "v" under its point, "^" over it.
	where := func(o map[string]any, n int) string {
		label := path(t, o, "series", n, "label").(map[string]any)
		var out strings.Builder
		for _, item := range path(t, o, "series", n, "data").([]any) {
			position, show := label["position"], true
			if it, ok := item.(map[string]any); ok {
				own, _ := it["label"].(map[string]any)
				if p, ok := own["position"]; ok {
					position = p
				}
				show = own["show"] != false
			}
			switch {
			case !show:
				out.WriteString("-")
			case position == "bottom":
				out.WriteString("v")
			default:
				out.WriteString("^")
			}
		}
		return out.String()
	}
	for _, c := range []struct {
		file  string
		args  []string
		lines []string
	}{
		// South's 66s at Juniper and Katsura under their points, north's
		// line close over them; its 113 at Birch and 114 at Spruce,
		// where north's line crosses theirs, left off.
		{treesCSV, nil, []string{strings.Repeat("^", 24), "^-^^^^^^^vv^^^^^^^-^^^^^"}},
		// Free's and pro's numbers in their bands, team's over the stack.
		{plansCSV, []string{"--type", "line-stacked"}, []string{"vvvvvv", "vvvvvv", "^^^^^^"}},
		// A line along the axis with another 4 over it out of 100: under
		// it is the axis's names (W1201), over it the line (W1202).
		{"day,base,near,big\nMon,0,4,100\nTue,0,4,90\nWed,0,4,95\nThu,0,4,80\n", nil, []string{"----", "^^^^", "^^^^"}},
		{"day,base,near,big\nMon,0,4,100\nTue,0,4,90\nWed,0,4,95\nThu,0,4,80\n", []string{"-h", "700"}, []string{"^^^^", "^^^^", "^^^^"}},
	} {
		r := csvIn(c.file, append([]string{"--type", "line", "--labels", "all"}, c.args...)...)
		o := chartOf(optionOf(t, r))
		for n, want := range c.lines {
			if got := where(o, n); got != want {
				t.Errorf("%v: series %d's numbers %s, want %s", c.args, n, got, want)
			}
		}
	}
}

// The number of a part of a stack too short for a line of text at the
// height csv lays the chart out for is left off (t190): it spilled over
// the part over it, into its number, or under the bar over the name
// along x, reports' 95 and 12 against an axis to 6,000. stderr says how
// many, and the height that has room for each where one does.
func TestCSVLeavesOffTheNumbersOfShortParts(t *testing.T) {
	shown := func(o map[string]any, n int) string {
		var out []string
		for _, item := range path(t, o, "series", n, "data").([]any) {
			word := "on"
			if it, ok := item.(map[string]any); ok {
				if label, ok := it["label"].(map[string]any); ok && label["show"] == false {
					word = "off"
				}
			}
			out = append(out, word)
		}
		return strings.Join(out, " ")
	}
	r := csvIn("name,a,b\nx,6000,5000\ny,95,12\nz,5000,4000\n", "--type", "stacked-bars", "--labels")
	o := chartOf(optionOf(t, r))
	if a, b := shown(o, 0), shown(o, 1); a != "on off on" || b != "on off on" ||
		!strings.Contains(r.stderr, "chartshot csv: --labels leaves off the numbers of 2 parts of the stacks too short for a line of text at 400 high\n") {
		t.Errorf("a %s, b %s\n%s", a, b, r.stderr)
	}
	// 60 of 2,000 is 8.5 px at 400 high, and 11.8 at 500.
	r = csvIn("name,a,b\nx,1000,1000\ny,1000,60\n", "--type", "stacked-bars", "--labels")
	if b := shown(chartOf(optionOf(t, r)), 1); b != "on off" || !strings.Contains(r.stderr, "of 1 part of the stacks too short for a line of text at 400 high: -h 500 gives each room\n") {
		t.Errorf("one: %s\n%s", b, r.stderr)
	}
	r = csvIn("name,a,b\nx,1000,1000\ny,1000,60\n", "--type", "stacked-bars", "--labels", "-h", "500")
	if b := shown(chartOf(optionOf(t, r)), 1); b != "on on" || strings.Contains(r.stderr, "leaves off") {
		t.Errorf("at 500: %s\n%s", b, r.stderr)
	}
	// Bars beside each other, and stacks with no --labels, are as they were.
	for _, args := range [][]string{{"--type", "bar", "--labels"}, {"--type", "stacked-bars"}} {
		r = csvIn("name,a,b\nx,6000,5000\ny,95,12\nz,5000,4000\n", args...)
		if strings.Contains(r.stderr, "leaves off") || strings.Contains(jsonOf(path(t, chartOf(optionOf(t, r)), "series", 0, "data")), `"show":false`) {
			t.Errorf("%v: %s", args, r.stderr)
		}
	}
}

// negatives is a file of months, each column with numbers under 0, and
// returns all under it.
const negatives = "month,profit,cash,returns\n2026-01,1200,-300,-40\n2026-02,-850,420,-12\n2026-03,640,-90,-75\n2026-04,-1530,810,-5\n2026-05,2210,-1200,-60\n2026-06,90,300,-22\n"

// A bar that stands under 0 has its number past its end, as one over 0
// has (t189): the server put each at the axis's line, away from its bar,
// and a panel of returns all under 0 had all six over its name. Where
// the end has no room for it over the axis's lowest number, -75 over
// -80 in a plot 38 px high (the last of three equal panels in 300,
// t389), it is inside the end, as -60 is. Bars that lie have theirs left
// of the end (t456), where they stood right of the axis's line among the
// bars over 0; inside it where there is no room before the names, -75
// over -80 at 400 wide. The parts of a stack keep theirs. A bar under 0
// is rounded at its end, not at the line.
func TestCSVWritesANumberUnderZeroPastItsBar(t *testing.T) {
	positions := func(o map[string]any, n int) []string {
		var out []string
		for _, item := range path(t, o, "series", n, "data").([]any) {
			at := "-"
			if it, ok := item.(map[string]any); ok {
				if label, ok := it["label"].(map[string]any); ok && label["position"] != nil {
					at = label["position"].(string)
				}
			}
			out = append(out, at)
		}
		return out
	}
	o := chartOf(optionOf(t, csvIn(negatives, "--type", "bar", "--labels")))
	if got := strings.Join(positions(o, 1), " "); got != "bottom - bottom - bottom -" {
		t.Errorf("cash: %s", got)
	}
	o = chartOf(optionOf(t, csvIn(negatives, "--type", "bar", "--labels", "--split", "-w", "1000", "-h", "500")))
	if got := strings.Join(positions(o, 2), " "); got != "bottom bottom bottom bottom bottom bottom" {
		t.Errorf("returns side by side: %s", got)
	}
	o = chartOf(optionOf(t, csvIn(negatives, "--type", "bar", "--labels", "--split", "-w", "400", "-h", "300")))
	if got := strings.Join(positions(o, 2), " "); got != "bottom bottom insideBottom bottom insideBottom bottom" {
		t.Errorf("returns stacked, 300 high: %s", got)
	}
	o = chartOf(optionOf(t, csvIn(negatives, "--type", "stacked-bars", "--labels")))
	if got := strings.Join(positions(o, 1), " "); got != "- - - - - -" {
		t.Errorf("stacked-bars: %s", got)
	}
	o = chartOf(optionOf(t, csvIn(negatives, "--type", "bar-horizontal", "--labels")))
	if got := strings.Join(positions(o, 1), " "); got != "left - left - left -" {
		t.Errorf("bar-horizontal: %s", got)
	}
	const churn = "metric,change\nChurn,-75\nNew,20\nExpansion,15\n"
	for width, want := range map[string]string{"600": "left - -", "400": "insideLeft - -"} {
		o = chartOf(optionOf(t, csvIn(churn, "--type", "bar-horizontal", "-w", width)))
		if got := strings.Join(positions(o, 0), " "); got != want {
			t.Errorf("churn at %s wide: %s, want %s", width, got, want)
		}
	}
	if got := jsonOf(path(t, o, "series", 0, "data", 0, "itemStyle")); got != `{"borderRadius":[4,0,0,4]}` {
		t.Errorf("lying, its corners: %s", got)
	}
	o = chartOf(optionOf(t, csvIn(negatives, "--type", "bar", "-y", "cash")))
	if got := jsonOf(path(t, o, "series", 0, "data", 0, "itemStyle")); got != `{"borderRadius":[0,0,4,4]}` || jsonOf(path(t, o, "series", 0, "data", 1)) != `[1769904000000,420]` {
		t.Errorf("standing, its corners: %s", got)
	}
}

// On a time axis the server makes each bar's band the least gap between
// two dates wide, February's 28 days among months, half a band in from
// each end, and places each at its date: March's number is nearer
// February's than an even twelfth of the axis. On names, an even share.
func TestBandsAreTheLeastGapWide(t *testing.T) {
	day := float64(24 * time.Hour / time.Millisecond)
	var months []float64
	for m := time.January; m <= time.December; m++ {
		months = append(months, float64(time.Date(2026, m, 1, 0, 0, 0, 0, time.UTC).UnixMilli()))
	}
	band, place := bands(months, 1000)
	if want := 1000 * 28 / (334 + 28.0); math.Abs(band-want) > 1e-9 {
		t.Errorf("band %v, want %v", band, want)
	}
	if got, want := place(2)-place(1), 28*day/(334*day)*(1000-band); math.Abs(got-want) > 1e-9 || math.Abs(place(0)-band/2) > 1e-9 || math.Abs(place(11)-(1000-band/2)) > 1e-9 {
		t.Errorf("February to March %v, want %v; ends %v, %v", got, want, place(0), place(11))
	}
	band, place = bands([]float64{0, 1, 2, 3, 4}, 500)
	if band != 100 || place(0) != 50 || place(4) != 450 {
		t.Errorf("names: %v, %v, %v", band, place(0), place(4))
	}
	if band, place = bands([]float64{0}, 300); band != 300 || place(0) != 150 {
		t.Errorf("one: %v, %v", band, place(0))
	}
}

// Names along x under bars that do not fit flat at the width csv lays
// the chart out for are turned, each drawn (t167): the server left out
// every other one of eight services at 400 wide, and warned. It shows
// each where 1.3 times the widest (payments, 52 px) is under its share
// of the plot as drawn, the y labels' room taken off (t338).
func TestCSVTurnsNamesUnderBarsThatDoNotFit(t *testing.T) {
	const services = "service,requests,errors\nbilling,182400,1210\ncatalog,964000,5830\ninventory,341200,2210\nledger,98700,640\n" +
		"mailer,57300,210\npayments,412900,3120\nprofile,688100,4410\nreports,23400,95\n"
	label := func(o map[string]any, keys ...any) string {
		return jsonOf(path(t, o, append(keys, "axisLabel")...))
	}
	r := csvIn(services, "-y", "errors", "--type", "bar", "-w", "400", "-h", "300")
	if o := chartOf(optionOf(t, r)); label(o, "xAxis") != `{"interval":0,"rotate":30}` ||
		!strings.Contains(r.stderr, "chartshot csv: the names along x are turned 30° for each to be drawn at 400 wide: --type bar-horizontal lays them flat\n") {
		t.Errorf("400 wide: %s\n%s", label(o, "xAxis"), r.stderr)
	}
	// At 500 payments' 52 px is under its share, and 1.3 times it is not.
	if o := chartOf(optionOf(t, csvIn(services, "-y", "errors", "--type", "bar", "-w", "500", "-h", "300"))); label(o, "xAxis") != `{"interval":0,"rotate":30}` {
		t.Errorf("500 wide: %s", label(o, "xAxis"))
	}
	// A slide's text is a third larger: at 700 its names do not fit flat.
	if o := chartOf(optionOf(t, csvIn(services, "-y", "errors", "--type", "bar", "--slide", "-w", "700", "-h", "450"))); !strings.Contains(label(o, "xAxis"), `"rotate":30`) {
		t.Errorf("a slide at 700: %s", label(o, "xAxis"))
	}
	// At the server's 600, and on a slide's 800 in its larger text, the
	// y labels' room leaves each name too little: the server left out
	// four flat there once it sized them in the plot as drawn (the engine's
	// t608), so they are turned.
	for _, size := range [][]string{nil, {"--slide"}} {
		r := csvIn(services, append([]string{"-y", "errors", "--type", "bar"}, size...)...)
		if o := chartOf(optionOf(t, r)); !strings.Contains(label(o, "xAxis"), `"rotate":30`) {
			t.Errorf("%v: %s\n%s", size, label(o, "xAxis"), r.stderr)
		}
	}
	// At 640, and on a slide at 840, they fit flat, and nothing is said.
	for _, size := range [][]string{{"-w", "640"}, {"--slide", "-w", "840"}} {
		r := csvIn(services, append([]string{"-y", "errors", "--type", "bar"}, size...)...)
		if o := chartOf(optionOf(t, r)); strings.Contains(label(o, "xAxis"), "rotate") || strings.Contains(r.stderr, "turned") {
			t.Errorf("%v: %s\n%s", size, label(o, "xAxis"), r.stderr)
		}
	}
	// Narrower, further: 45° and upright, and past that, what makes room.
	for _, c := range []struct {
		width string
		want  string
	}{{"260", `{"interval":0,"rotate":45}`}, {"200", `{"interval":0,"rotate":90}`}, {"150", "null"}} {
		r := csvIn(services, "-y", "errors", "--type", "bar", "-w", c.width, "-h", "300")
		if got := label(chartOf(optionOf(t, r)), "xAxis"); got != c.want {
			t.Errorf("%s wide: %s, want %s\n%s", c.width, got, c.want, r.stderr)
		}
	}
	if r := csvIn(services, "-y", "errors", "--type", "bar", "-w", "150", "-h", "300"); !strings.Contains(r.stderr,
		"chartshot csv: the 8 names along x have no room each at 150 wide, even upright, and the server leaves some out: --type bar-horizontal draws each, or -w 200\n") {
		t.Errorf("150 wide: %s", r.stderr)
	}
	// Names their neighbours give away (Q1 2026, a digit in each) the
	// server leaves out without a word, and so are kept flat.
	nodes := "node,n\nnode-01,1\nnode-02,2\nnode-03,3\nnode-04,4\nnode-05,5\nnode-06,6\nnode-07,7\nnode-08,8\n"
	if o := chartOf(optionOf(t, csvIn(nodes, "--type", "bar", "-w", "300", "-h", "300"))); label(o, "xAxis") != "null" {
		t.Errorf("names with a digit: %s", label(o, "xAxis"))
	}
	// A digit in each is not enough: commit hashes count on from nothing,
	// and the server warns of each it leaves out (renderers past bccc8cf), so
	// they are turned (t405).
	commits := "commit,ns\na1b2c3d1,90\n9f8e7d61,89\n4c5d6e71,87\n0a9b8c71,88\ne3f4a5b1,87\n7d6c5b41,87\nb2c3d4e1,86\nf6e5d4c1,85\n"
	if o := chartOf(optionOf(t, csvIn(commits, "--type", "bar", "-w", "300", "-h", "300"))); !strings.Contains(label(o, "xAxis"), "rotate") {
		t.Errorf("commit hashes: %s", label(o, "xAxis"))
	}
	// A line's names too (t243): the server leaves them out and warns as
	// under bars since 2026-12-11. Flat, the first and last are at the
	// plot's edges, so they share its width among one fewer and fit a
	// little sooner; turned, each stands in the middle of its share as a
	// bar's does, the axis's gap at its ends back, and the note names
	// the width that has room for them flat: a line has no other form.
	r = csvIn(services, "-y", "errors", "--type", "line", "-w", "300", "-h", "300")
	if o := chartOf(optionOf(t, r)); label(o, "xAxis") != `{"interval":0,"rotate":30}` || path(t, o, "xAxis", "boundaryGap") != nil ||
		!strings.Contains(r.stderr, "chartshot csv: the names along x are turned 30° for each to be drawn at 300 wide: -w 600 has room for them flat\n") {
		t.Errorf("a line at 300: %s\n%s", jsonOf(path(t, o, "xAxis")), r.stderr)
	}
	r = csvIn(services, "-y", "errors", "--type", "line", "-w", "600", "-h", "300")
	if o := chartOf(optionOf(t, r)); label(o, "xAxis") != "null" || path(t, o, "xAxis", "boundaryGap") != false || strings.Contains(r.stderr, "turned") {
		t.Errorf("a line at 600: %s\n%s", jsonOf(path(t, o, "xAxis")), r.stderr)
	}
	// Where even upright they have no room, the width that has.
	if r := csvIn(services, "-y", "errors", "--type", "line", "-w", "150", "-h", "300"); !strings.Contains(r.stderr,
		"chartshot csv: the 8 names along x have no room each at 150 wide, even upright, and the server leaves some out: -w 200\n") {
		t.Errorf("a line at 150: %s", r.stderr)
	}
	// A long first name turned a little reaches left of the plot, and a
	// grid that holds its labels gives up width for it: upright at 250,
	// where 45° ran its names together.
	const long = "service,p95,p50\ncheckout-service,5,2\nbilling-gateway,3,1\nsearch-indexer,8,4\nimage-resizer,2,1\nauth-provider,7,3\nnotification-hub,4,2\ncatalog-reader,6,3\npartner-bridge,1,1\n"
	if o := chartOf(optionOf(t, csvIn(long, "-y", "p95", "--type", "line", "-w", "250"))); label(o, "xAxis") != `{"interval":0,"rotate":90}` {
		t.Errorf("long names on a line at 250: %s", label(o, "xAxis"))
	}
	// In panels the left edge is one for all, set in pixels: a first name
	// that would reach past it is turned further, where the server moved
	// the bottom panel's edge and warned.
	for _, kind := range []string{"line", "bar"} {
		if o := chartOf(optionOf(t, csvIn(long, "--type", kind, "--split", "-w", "400", "-h", "600"))); label(o, "xAxis", 1) != `{"interval":0,"rotate":90}` {
			t.Errorf("long names in %s panels: %s", kind, label(o, "xAxis", 1))
		}
	}
	// Under panels one above the next, the bottom one's, with room under
	// it for how far they reach.
	o := chartOf(optionOf(t, csvIn(services, "--type", "bar", "--split", "-w", "400", "-h", "600")))
	if label(o, "xAxis", 1) != `{"interval":0,"rotate":30}` || label(o, "xAxis", 0) != `{"show":false}` || path(t, o, "grid", 1, "bottom").(float64) <= 44 {
		t.Errorf("panels: %s %s; %s", label(o, "xAxis", 0), label(o, "xAxis", 1), jsonOf(path(t, o, "grid")))
	}
	// The x axis's name (--title over rows put into one) goes under them.
	var twice strings.Builder
	twice.WriteString("service,errors\n")
	for _, line := range strings.Split(strings.TrimSpace(services), "\n")[1:] {
		name, _, _ := strings.Cut(line, ",")
		twice.WriteString(name + ",1\n" + name + ",3\n")
	}
	o = chartOf(optionOf(t, csvIn(twice.String(), "--mean", "--title", "Errors", "--type", "bar", "-w", "400", "-h", "300")))
	if gap, _ := path(t, o, "xAxis", "nameGap").(float64); label(o, "xAxis") != `{"interval":0,"rotate":30}` || gap <= 30 {
		t.Errorf("named: gap %v; %s", gap, jsonOf(path(t, o, "xAxis")))
	}
}

// Panels side by side where the canvas csv lays them out for is short of
// their stack and wide (t179): three panels in a slide's 800 by 450
// asked -h 700. Each plot's edges, in pixels at the canvas's width:
// there is room between one and the next for the labels of both, and
// four are two by two.
func TestCSVLaysPanelsSideBySide(t *testing.T) {
	// plots is each grid's left and right edge in pixels, at width.
	plots := func(o map[string]any, width float64) [][2]float64 {
		px := func(v any) float64 {
			if s, ok := v.(string); ok {
				share, _ := strconv.ParseFloat(strings.TrimSuffix(s, "%"), 64)
				return share * width / 100
			}
			return v.(float64)
		}
		var edges [][2]float64
		for _, g := range path(t, o, "grid").([]any) {
			g := g.(map[string]any)
			edges = append(edges, [2]float64{px(g["left"]), width - px(g["right"])})
		}
		return edges
	}
	const four = "m;r;a;b\n" +
		"2026-01;Nord;150 €;90 €\n2026-01;Süd;130 €;80 €\n2026-01;West;150 €;95 €\n2026-01;Ost;140 €;85 €\n" +
		"2026-02;Nord;90 €;60 €\n2026-02;Süd;120 €;75 €\n2026-02;West;155 €;90 €\n2026-02;Ost;130 €;70 €\n"
	// Stacked, the last panel's bottom is the margin's 44, whatever the
	// panels' heights leave over: three under a title, in 700, two pixels.
	if o := chartOf(optionOf(t, csvIn("m,a,b,c\n1,1,2,3\n2,2,3,4\n", "--split", "--title", "T"))); path(t, o, "grid", 2, "bottom") != 44.0 || path(t, o, "grid", 0, "top") != 72.0 {
		t.Errorf("stacked: %s", jsonOf(path(t, o, "grid")))
	}
	r := csvIn(four, "--by", "r", "-y", "a,b", "-w", "1280", "-h", "720")
	o := chartOf(optionOf(t, r))
	edges := plots(o, 1280)
	if len(edges) != 4 || edges[0] != edges[2] || edges[1] != edges[3] || edges[1][0] < edges[0][1]+24 ||
		path(t, o, "grid", 2, "top") == path(t, o, "grid", 0, "top") || path(t, o, "grid", 1, "top") != path(t, o, "grid", 0, "top") ||
		path(t, o, "xAxis", 0, "axisLabel", "show") != false || path(t, o, "xAxis", 2, "axisLabel", "show") == false ||
		path(t, o, "xAxis", 2, "axisLabel", "hideOverlap") != true ||
		!strings.Contains(r.stderr, "a panel for each r, side by side)") || strings.Contains(r.stderr, "4 panels") {
		t.Errorf("two by two: %v; %s\n%s", edges, jsonOf(path(t, o, "grid")), r.stderr)
	}
	// A line's last number written at its end (--labels) has room past
	// it before the next panel's labels, as at the canvas's edge.
	plain := plots(chartOf(optionOf(t, csvIn(four, "--by", "r", "-y", "a,b", "-w", "1600", "-h", "450"))), 1600)
	labelled := plots(chartOf(optionOf(t, csvIn(four, "--by", "r", "-y", "a,b", "-w", "1600", "-h", "450", "--labels"))), 1600)
	// The room past the last panel, the labels', is past each one too.
	if gap, was, past := labelled[1][0]-labelled[0][1], plain[1][0]-plain[0][1], 1600-labelled[1][1]; past <= 24 || gap < was+past-24-1 {
		t.Errorf("--labels: a gap of %v, %v without, and %v past the last; %v", gap, was, past, labelled)
	}
	// Names along x each in their own share of a panel's width: where
	// they have no room side by side, a stack, and the width that has.
	const teams = "team,r,won,lost\n" +
		"Alpha,N,1,2\nAlpha,S,1,2\nAlpha,E,1,2\nAlpha,W,1,2\nBeta,N,1,2\nBeta,S,1,2\nBeta,E,1,2\nBeta,W,1,2\n" +
		"Gamma,N,1,2\nGamma,S,1,2\nGamma,E,1,2\nGamma,W,1,2\nDelta,N,1,2\nDelta,S,1,2\nDelta,E,1,2\nDelta,W,1,2\n" +
		"Epsilon,N,1,2\nEpsilon,S,1,2\nEpsilon,E,1,2\nEpsilon,W,1,2\n"
	r = csvIn(teams, "--by", "r", "-y", "won,lost", "--slide")
	if body := optionOf(t, r); body["height"] != 900.0 || strings.Contains(r.stderr, "side by side)") ||
		!strings.Contains(r.stderr, "chartshot csv: 4 panels: laid out 900 high, for room in each; or side by side: -w 900 -h 450\n") {
		t.Errorf("teams on a slide: %s\n%s", jsonOf(body), r.stderr)
	}
	// At the width it names, side by side.
	if r := csvIn(teams, "--by", "r", "-y", "won,lost", "--slide", "-w", "900", "-h", "450"); !strings.Contains(r.stderr, "side by side)") {
		t.Errorf("teams at 900 by 450: %s", r.stderr)
	}
}

// --by over a column with an empty cell: each name is a series, wherever
// it first comes, and the rows with none are left out and named. Before,
// the names stopped at the first empty cell, and a later name's value was
// written into x (t90).
func TestCSVByLeavesOutRowsWithNoName(t *testing.T) {
	const by = "month,region,sales\n2026-01,Nord,1\n2026-01,Sud,2\n2026-02,,3\n2026-02,Ost,4\n2026-03,Nord,5\n2026-03,Sud,6\n"
	r := csvIn(by, "--by", "region")
	o := optionOf(t, r)
	if r.code != 0 || jsonOf(path(t, o, "xAxis", "type")) != `"time"` {
		t.Fatalf("%+v", r)
	}
	for s, want := range [][2]string{
		{`"Nord"`, `[[1767225600000,1],[1769904000000,null],[1772323200000,5]]`},
		{`"Sud"`, `[[1767225600000,2],[1769904000000,null],[1772323200000,6]]`},
		{`"Ost"`, `[[1767225600000,null],[1769904000000,4],[1772323200000,null]]`},
	} {
		if name, data := jsonOf(path(t, o, "series", s, "name")), jsonOf(path(t, o, "series", s, "data")); name != want[0] || data != want[1] {
			t.Errorf("series %d: %s %s", s, name, data)
		}
	}
	if !strings.Contains(r.stderr, "chartshot csv: a row for each month and region, so a series for each region (Nord, Sud, Ost), of sales\n") ||
		!strings.Contains(r.stderr, "chartshot csv: line 4 has no region, so it is left out\n") {
		t.Errorf("stderr: %q", r.stderr)
	}
	// The first name empty, and two rows with none.
	r = csvIn("month,region,sales\n2026-01,,1\n2026-01,Sud,2\n2026-02,Nord,3\n2026-02,,4\n", "--by", "region")
	if r.code != 0 || len(path(t, optionOf(t, r), "series").([]any)) != 2 ||
		!strings.Contains(r.stderr, "chartshot csv: lines 2 and 5 have no region, so they are left out\n") {
		t.Errorf("%+v", r)
	}
	if r := csvIn("month,region,sales\n2026-01,,1\n2026-02,,2\n", "--by", "region"); r.code != exitcode.MalformedInput.Int() ||
		!strings.Contains(r.stderr, "stdin's region has no names to draw a series for") {
		t.Errorf("no names at all: %+v", r)
	}
	if got := lineList([]int{2, 3, 5, 8, 13, 21, 34, 55}); got != "2, 3, 5, 8, 13, 21 and 2 more" {
		t.Errorf("lineList: %q", got)
	}
}

func TestCSVMistakes(t *testing.T) {
	malformed := exitcode.MalformedInput.Int()
	for _, c := range []struct {
		csv  string
		args []string
		code int
		want string
	}{
		{"", nil, malformed, "stdin is empty (invalid_csv)"},
		{"month,free\n", nil, malformed, "stdin has no rows under its header"},
		{"month\nJan\n", nil, malformed, "stdin has one column, month"},
		{"month,free\nJan,1\nFeb,2,3\n", nil, malformed, "stdin, line 3: 3 fields, and the header has 2"},
		// A short row in the data, not under it, is not a note to leave out.
		{"month,free\nJan,1\nNote\nFeb,2\n", nil, malformed, "stdin, line 3: 1 field, and the header has 2"},
		{"month,free\nJan,1\nFeb,oops\n", nil, malformed, `stdin: free is left out, as line 3 is "oops", not a number, and no other column besides month holds numbers to draw`},
		{"month,free\nJan,x\n", nil, malformed, "stdin has no column of numbers besides month"},
		{signupsCSV, []string{"-y", "pr"}, exitUsage, "-y names `pr`, and stdin has no column called that; did you mean `pro`?"},
		{signupsCSV, []string{"-x", "Month"}, exitUsage, "its columns are month, free, pro, team"},
		{signupsCSV, []string{"-y", "month"}, exitUsage, "-y names month, which is the x column"},
		{signupsCSV, []string{"-y", "pro,free, pro"}, exitUsage, "-y names pro twice"},
		{signupsCSV, []string{"--type", "lines"}, exitUsage, "no type `lines`; did you mean `line`"},
		{signupsCSV, []string{"--type", "pie"}, exitUsage, "a pie draws one column, and 3 are to be drawn (free, pro, team): give -y one of them"},
		{"x,n\nP,-1\n", []string{"--type", "pie"}, malformed, "stdin, line 2: n is -1, and a slice cannot be less than nothing"},
		{signupsCSV, []string{"--type", "scatter"}, malformed, "a scatter needs numbers along x, and stdin's month holds months, years, quarters or times of day"},
		// UTF-16 that is not whole: an odd byte, half a pair, and UTF-32.
		{"\xff\xfem\x00,", nil, malformed, "stdin is UTF-16 text, and not all of it can be read: a character is cut short, or is none (invalid_csv)\nsave it as UTF-8"},
		{"\xff\xfem\x00,\x00n\x00\n\x00\x3d\xd8", nil, malformed, "stdin is UTF-16 text, and not all of it can be read"},
		{"\xfe\xff\x00m\x00,\xdc\x00\x00n", nil, malformed, "stdin is UTF-16 text, and not all of it can be read"},
		{"\xff\xfe\x00\x00m\x00\x00\x00", nil, malformed, "stdin is UTF-16 text, and not all of it can be read"},
		// Found by FuzzCSV: a header not in UTF-8 went to stderr as it was.
		// Bytes that are no text csv reads are refused at their line: one
		// Windows-1252 has nothing at, a NUL, and a stray byte in UTF-8.
		{"\x81,\n,0", nil, malformed, `stdin, line 1: "\x81" is not UTF-8 text (invalid_csv)` + "\nnor is the file Windows-1252"},
		{"a,b\n\xe9\x00,1\n", nil, malformed, `stdin, line 2: "\xe9" is not UTF-8 text (invalid_csv)` + "\nnor is the file Windows-1252"},
		{"city,n\nCittà,1\nBogot\xe1,2\n", nil, malformed, `stdin, line 3: "\xe1" is not UTF-8 text (invalid_csv)` + "\nthe rest of the file is UTF-8, so it is not read as Windows-1252: mend that line"},
	} {
		r := csvIn(c.csv, c.args...)
		if r.code != c.code || r.stdout != "" || !strings.Contains(r.stderr, c.want) {
			t.Errorf("%q %q: exit %d, stderr %q; want exit %d and %q", c.csv, c.args, r.code, r.stderr, c.code, c.want)
		}
	}
	if r := chartshot("csv"); r.code != exitUsage || !strings.Contains(r.stderr, "needs the CSV file, or - for stdin") {
		t.Errorf("no file: %+v", r)
	}
	inTempDir(t, nil)
	if r := chartshot("csv", "missing.csv"); r.code != exitcode.File.Int() ||
		!strings.Contains(r.stderr, "missing.csv could not be read: no such file or directory (unreadable_input)") {
		t.Errorf("missing: %+v", r)
	}
}

func TestCSVReadsAFileAndReportsInJSON(t *testing.T) {
	inTempDir(t, map[string]string{"signups.csv": "\xef\xbb\xbf" + signupsCSV})
	r := chartshot("csv", "signups.csv", "--json")
	if r.code != exitOK || r.stderr != "" {
		t.Fatalf("%+v", r)
	}
	o := parseObject(t, "csv --json", r)
	var got struct {
		Option map[string]any `json:"option"`
	}
	if err := json.Unmarshal([]byte(o.raw), &got); err != nil || path(t, got.Option, "series", 0, "name") != "free" {
		t.Errorf("option: %v, %s", err, o.raw)
	}
}

// The colours are the guide's, in its order.
func TestCSVColoursAreTheGuides(t *testing.T) {
	choose, _ := skill.Topic("choose")
	var guide []string
	for _, m := range regexp.MustCompile("`(#[0-9a-f]{6})`").FindAllStringSubmatch(choose, -1) {
		guide = append(guide, m[1])
	}
	if !slices.Equal(guide, palette) {
		t.Errorf("the guide's colours %v, csv's %v", guide, palette)
	}
}

// csv names none of the palette's colours but in a sankey (which leaves
// the red out), so one option drawn under --theme dark takes the server's
// palette lifted for a dark ground, where a colour list would win over
// the theme and keep the light one (t164).
func TestCSVLeavesTheColoursToTheTheme(t *testing.T) {
	for name, args := range map[string][]string{
		"line":                 {"--type", "line"},
		"bar":                  {"--type", "bar"},
		"stacked-bars":         {"--type", "stacked-bars"},
		"line-stacked":         {"--type", "line-stacked"},
		"bar-horizontal":       {"--type", "bar-horizontal"},
		"pie":                  {"--type", "pie", "-y", "free"},
		"sparkline":            {"--type", "sparkline", "-y", "pro"},
		"number":               {"--type", "number", "-y", "free"},
		"split":                {"--split"},
		"a series highlighted": {"--highlight", "pro"},
		"a bar highlighted":    {"--type", "bar", "-y", "free", "--highlight", "Feb"},
		"a slice highlighted":  {"--type", "pie", "-y", "free", "--highlight", "Feb"},
	} {
		r := csvIn(signupsCSV, args...)
		if r.code != exitOK {
			t.Errorf("%s: %+v", name, r)
			continue
		}
		for _, c := range palette {
			if strings.Contains(r.stdout, c) {
				t.Errorf("%s names %s:\n%s", name, c, r.stdout)
			}
		}
		if strings.Contains(r.stdout, `"color": [`) {
			t.Errorf("%s writes a colour list:\n%s", name, r.stdout)
		}
	}
	if r := csvIn("x,y,z\n1,2,3\n3,4,5\n", "--type", "scatter"); r.code != exitOK || strings.Contains(r.stdout, "#") {
		t.Errorf("scatter: %+v", r)
	}
}

func TestCSVWritesTheOptionToAFile(t *testing.T) {
	inTempDir(t, map[string]string{"signups.csv": signupsCSV, "old.json": "old"})
	want := chartshot("csv", "signups.csv").stdout
	r := chartshot("csv", "signups.csv", "-o", "old.json")
	if r.code != exitOK || r.stdout != "old.json\n" || !strings.Contains(r.stderr, "line of free, pro, team by month") {
		t.Fatalf("%+v", r)
	}
	if got := readString(t, "old.json"); got != want {
		t.Errorf("old.json holds %q, want what stdout had:\n%s", got, want)
	}
	o := parseObject(t, "csv -o --json", chartshot("csv", "signups.csv", "-o", "new.json", "--json"))
	if len(o.Outputs) != 1 || !strings.Contains(string(o.Outputs[0]), `"path":"new.json","format":"json","bytes":`+strconv.Itoa(len(want))) {
		t.Errorf("outputs: %s", o.raw)
	}
	if r := chartshot("csv", "signups.csv", "-o", "-"); r.stdout != want {
		t.Errorf("-o - is stdout: %+v", r)
	}
}

func TestCSVOutputMistakes(t *testing.T) {
	inTempDir(t, map[string]string{"signups.csv": signupsCSV})
	for _, c := range []struct {
		args []string
		code int
		want string
	}{
		// A drawing's options, where the option is what is written (t255).
		{[]string{"--theme", "dark"}, exitUsage, "--theme is of a drawing, and csv writes the option here: name -o's file .png, .svg or .gif, or give --txt"},
		{[]string{"-o", "chart.json", "--strict", "--cols", "40"}, exitUsage, "--cols, --strict are of a drawing"},
		{[]string{"--check-colors"}, exitUsage, "--check-colors is of a drawing, and csv writes the option here"},
		{[]string{"-o", "chart.png", "--txt"}, exitUsage, "--txt asks for text, and `-o chart.png` names a PNG"},
		{[]string{"-o", "chart.png", "--cols", "40"}, exitUsage, "--cols, --rows and --ascii are of a drawing as text"},
		{[]string{"--type", "sparkline", "-d", "tiles", "-o", "chart.png"}, exitUsage, "-d writes an option for each column, and one call draws one chart"},
		{[]string{"-o", "./signups.csv"}, exitUsage, "-o ./signups.csv is the CSV it reads, and would be overwritten"},
		// Under a file, where no directory can be made (one that is not
		// there yet is, t237).
		{[]string{"-o", "signups.csv/x.json"}, exitcode.File.Int(), "The option could not be written: signups.csv/x.json could not be written"},
	} {
		r := chartshot(append([]string{"csv", "signups.csv"}, c.args...)...)
		if r.code != c.code || r.stdout != "" || !strings.Contains(r.stderr, c.want) {
			t.Errorf("%q: exit %d, stderr %q; want exit %d and %q", c.args, r.code, r.stderr, c.code, c.want)
		}
	}
	if readString(t, "signups.csv") != signupsCSV {
		t.Errorf("the CSV was changed")
	}
}

// One series a tenth of another reads flat beside it; stacked, the parts
// make one whole and nothing is said.
func TestCSVSaysWhenASeriesWouldReadFlat(t *testing.T) {
	traffic := "date,visits,signups\n2026-01-01,2100,84\n2026-01-02,2300,96\n"
	want := "chartshot csv: signups is under a tenth of visits, and on one axis reads as flat: run this again with --split, " +
		"for each in its own panel with its own axis\n"
	if r := csvIn(traffic); !strings.HasSuffix(r.stderr, want) {
		t.Errorf("stderr: %q", r.stderr)
	}
	// Advice that can be followed (t319): on a log axis a tenth is a step
	// down and nothing is said; --rolling refuses --split, so two charts
	// are offered, by the file's names, which -y takes.
	loss := "d,loss,lr\n2026-01-01,2.3,0.01\n2026-01-02,1.1,0.01\n2026-01-03,0.5,0.008\n2026-01-04,0.3,0.006\n"
	if r := csvIn(loss, "--log", "y"); strings.Contains(r.stderr, "flat") {
		t.Errorf("--log y: %q", r.stderr)
	}
	if r := csvIn(loss, "--rolling", "2"); !strings.Contains(r.stderr, "reads as flat: draw each on its own chart, with -y loss and -y lr\n") {
		t.Errorf("--rolling: %q", r.stderr)
	}
	// p50 latency under a p99 that spikes is low, but its rise and fall
	// run over 4% of the axis, and read: nothing is said (t154).
	latency := "hour,p50_ms,p95_ms,p99_ms\n2026-11-30T00:00,31,83,163\n2026-11-30T01:00,26,66,118\n" +
		"2026-11-30T02:00,59,316,711\n2026-11-30T03:00,33,90,180\n"
	if r := csvIn(latency); strings.Contains(r.stderr, "flat") {
		t.Errorf("latency: %q", r.stderr)
	}
	// The same p50, steady to within a millisecond, reads as a line along
	// the bottom.
	if r := csvIn(strings.ReplaceAll(strings.ReplaceAll(latency, ",26,", ",31,"), ",59,", ",32,")); !strings.Contains(r.stderr, "p50_ms is under a tenth of p99_ms") {
		t.Errorf("a steady p50: %q", r.stderr)
	}
	// A scatter cannot be split: the note says to draw two charts.
	if r := csvIn("x,a,b\n1,100,2\n2,200,3\n", "--type", "scatter"); !strings.Contains(r.stderr, "draw each on its own chart, with -y a and -y b\n") {
		t.Errorf("scatter: %q", r.stderr)
	}
	for _, args := range [][]string{{"--type", "line-stacked"}, {"-y", "visits"}, {"-y", "signups"}, {"--split"}} {
		if r := csvIn(traffic, args...); strings.Contains(r.stderr, "flat") {
			t.Errorf("%q: %q", args, r.stderr)
		}
	}
	if r := csvIn(signupsCSV); !strings.Contains(r.stderr, "team is under a tenth of free") {
		t.Errorf("signups: %q", r.stderr)
	}
}

// Every series under a tenth of the largest is named, not only the
// smallest (t68).
func TestCSVNamesEverySeriesThatWouldReadFlat(t *testing.T) {
	const three = "date,revenue,refunds,margin\n2026-01-05,1234,12,45\n2026-01-12,1410,30,47\n"
	if r := csvIn(three); !strings.Contains(r.stderr, "chartshot csv: refunds and margin are under a tenth of revenue, and on one axis read as flat: run this again with --split") {
		t.Errorf("stderr: %q", r.stderr)
	}
	if r := csvIn("x,a,b,c\n1,100,2,3\n2,200,3,4\n", "--type", "scatter"); !strings.Contains(r.stderr, "b and c are under a tenth of a, and on one axis read as flat: draw each on its own chart, with -y a, -y b and -y c\n") {
		t.Errorf("scatter: %q", r.stderr)
	}
}

// Columns written in different units on one axis are said, with what
// gives each its own (t68).
func TestCSVSaysWhenUnitsShareAnAxis(t *testing.T) {
	const mixed = "date,revenue,cost,margin\n2026-01-05,$1234,$700,45%\n2026-01-12,$1410,$800,47 %\n"
	want := "chartshot csv: revenue and cost are in $ and margin in %, on one axis: --split draws each with its own\n"
	if r := csvIn(mixed); !strings.Contains(r.stderr, want) {
		t.Errorf("stderr: %q", r.stderr)
	}
	// --every's periods are summed from the same cells: still said.
	daily := "date,revenue,margin\n"
	for d := 5; d <= 18; d++ { // two weeks, Monday to Sunday
		daily += fmt.Sprintf("2026-01-%02d,$%d,4%d%%\n", d, 1000+d, d%10)
	}
	if r := csvIn(daily, "--every", "week", "--mean"); !strings.Contains(r.stderr, "revenue is in $ and margin in %, on one axis") || r.code != 0 {
		t.Errorf("--every: %+v", r)
	}
	if r := csvIn("x,a,b\n1,5%,100\n2,6%,200\n", "--type", "scatter"); !strings.Contains(r.stderr, "a is in % and b in plain numbers, on one axis: draw each on its own chart, with -y a and -y b\n") {
		t.Errorf("scatter: %q", r.stderr)
	}
	for _, args := range [][]string{{"--split"}, {"-y", "revenue,cost"}, {"-y", "margin"}} {
		if r := csvIn(mixed, args...); strings.Contains(r.stderr, "on one axis:") {
			t.Errorf("%q: %q", args, r.stderr)
		}
	}
}

func TestCSVKeepsItsNotesWhateverTheType(t *testing.T) {
	r := csvIn("height,weight,note\n161,51,x\n170,63,1\n", "--type", "scatter")
	if !strings.Contains(r.stderr, `warning note: left out: line 2 is "x", not a number`) {
		t.Errorf("stderr: %q", r.stderr)
	}
}

const trafficCSV = "date,visits,signups\n2026-01-01,2100,84\n2026-01-02,,96\n2026-01-03,2300,\n"

// --split stacks a panel for each series, each with its own axis, on one
// x axis that only the bottom panel labels, laid out for the height
// stderr names.
func TestCSVSplitsEachSeriesIntoItsOwnPanel(t *testing.T) {
	r := csvIn(trafficCSV, "--split", "--title", "Visits and signups")
	o := chartOf(optionOf(t, r))
	if got := jsonOf(path(t, o, "grid")); got != `[{"bottom":"52%","left":61,"right":24,"top":72},{"bottom":44,"left":61,"right":24,"top":"57.6%"}]` {
		t.Errorf("grid: %s", got)
	}
	first, last := float64(time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC).UnixMilli()), float64(time.Date(2026, 1, 3, 0, 0, 0, 0, time.UTC).UnixMilli())
	if got, want := jsonOf(path(t, o, "xAxis")), jsonOf([]any{
		map[string]any{"type": "time", "gridIndex": 0, "min": first, "max": last, "minInterval": 86400000, "axisLabel": map[string]any{"show": false}},
		// Three days, in panels, whose axis has no name to say the
		// month in: by day and month (t205).
		map[string]any{"type": "time", "gridIndex": 1, "min": first, "max": last, "minInterval": 86400000, "axisLabel": map[string]any{"formatter": "{d} {MMM}"}},
	}); got != want {
		t.Errorf("xAxis %s, want %s", got, want)
	}
	// Each panel's numbers lie far from 0: its axis is about them (t162).
	if got := jsonOf(path(t, o, "yAxis")); got != `[{"gridIndex":0,"name":"visits","nameTextStyle":{"align":"left"},"scale":true,"type":"value"},{"gridIndex":1,"name":"signups","nameTextStyle":{"align":"left"},"scale":true,"type":"value"}]` {
		t.Errorf("yAxis: %s", got)
	}
	for p, name := range []string{"visits", "signups"} {
		s := path(t, o, "series", p).(map[string]any)
		if s["name"] != name || s["xAxisIndex"] != float64(p) || s["yAxisIndex"] != float64(p) || s["type"] != "line" {
			t.Errorf("series %d: %v", p, s)
		}
	}
	// Each panel's axis names its series: no legend.
	if o["legend"] != nil {
		t.Errorf("legend: %v", o["legend"])
	}
	want := "chartshot csv: line of visits, signups by date (dates, on a time axis labelled by day and month; a panel each), 3 rows\n" +
		"chartshot csv: the y axes of visits and signups run about their numbers, not from 0: --from-zero draws them from 0\n" +
		"chartshot csv: 2 panels: laid out 500 high, for room in each; or side by side: csv -w 800 -h 450, or --slide\n" +
		"chartshot csv: the JSON is the server's body, the chart under option with height beside it: a script finds the series at .option.series\n"
	if r.stderr != want {
		t.Errorf("stderr %q, want %q", r.stderr, want)
	}
	// A grid, an axis and a series a line.
	if !strings.Contains(r.stdout, "\"grid\": [\n      {\"left\": 61,") || !strings.Contains(r.stdout, "\"yAxis\": [\n      {\"type\": \"value\", \"gridIndex\": 0,") {
		t.Errorf("stdout:\n%s", r.stdout)
	}
}

// Each panel's y axis name starts at its line (t166): centred, one
// longer than about twice the left csv gives pulled that panel's plot
// right of the others, so a name's bars did not line up down the page.
// --slide's larger text keeps it.
func TestCSVStartsEachPanelsNameAtItsLine(t *testing.T) {
	const long = "host,Disk reads per second (thousands),Cache hit ratio\nweb1,1.2,0.91\nweb2,0.8,0.88\nweb3,2.4,0.95\n"
	for _, args := range [][]string{{"--split", "--type", "bar"}, {"--split", "--type", "bar", "--slide"}} {
		o := chartOf(optionOf(t, csvIn(long, args...)))
		for n := range 2 {
			if got := path(t, o, "yAxis", n, "nameTextStyle", "align"); got != "left" {
				t.Errorf("%v: yAxis %d align %v", args, n, got)
			}
		}
		if slices.Contains(args, "--slide") && path(t, o, "yAxis", 0, "nameTextStyle", "fontSize") == nil {
			t.Errorf("--slide: no font size: %s", jsonOf(path(t, o, "yAxis", 0)))
		}
	}
}

// panelHeights is the height of each of a file's grids, in pixels of the
// height it carries: an edge is pixels, or a share of it ("37.7%").
func panelHeights(t *testing.T, body map[string]any) []float64 {
	t.Helper()
	height, _ := body["height"].(float64)
	at := func(v any) float64 {
		if s, ok := v.(string); ok {
			share, err := strconv.ParseFloat(strings.TrimSuffix(s, "%"), 64)
			if err != nil {
				t.Fatalf("an edge %q", s)
			}
			return share * height / 100
		}
		return v.(float64)
	}
	var out []float64
	for _, g := range path(t, body, "option", "grid").([]any) {
		g := g.(map[string]any)
		out = append(out, math.Round(height-at(g["top"])-at(g["bottom"])))
	}
	return out
}

// A stack is laid out in -h's height, the height its file carries
// (t389): its margins keep their pixels, its gaps scale with it, and the
// panels share the rest, as equal as whole pixels make them. Laid out in the stack's
// own 750 and drawn at 300, a title and subtitle with the legend under
// them put the first panel's bottom over its top, and it drew nothing
// (W1214). Where the margins take all of -h, the note says none draws.
func TestCSVStackIsLaidOutInTheHeightAsked(t *testing.T) {
	var b strings.Builder
	b.WriteString("month,region,sales,costs\n")
	for m := 1; m <= 6; m++ {
		for r, region := range []string{"north", "south", "west"} {
			fmt.Fprintf(&b, "2026-%02d,%s,%d,%d\n", m, region, 100000+m*1000+r*7000, 70000+m*900)
		}
	}
	regions := b.String()
	titled := []string{"--by", "region", "-y", "sales,costs", "--title", "Sales_and_costs_by_region", "--subtitle", "Monthly,_2026", "-w", "400"}
	for _, h := range []string{"300", "500", "900"} {
		body := optionOf(t, csvIn(regions, append(titled, "-h", h)...))
		heights := panelHeights(t, body)
		if len(heights) != 3 || slices.Min(heights) <= 0 || slices.Max(heights)-slices.Min(heights) > 2 {
			t.Errorf("-h %s: panels %v high", h, heights)
		}
	}
	r := csvIn(regions, append(titled, "-h", "150")...)
	if !strings.Contains(r.stderr, "chartshot csv: 3 panels: -h 150 leaves them no room, and none draws: -h 750 or taller gives room in each") {
		t.Errorf("-h 150: %s", r.stderr)
	}
	// With no -h the file carries the stack's own height, laid out in it.
	if body := optionOf(t, csvIn(regions, titled...)); body["height"] != 750.0 || slices.Min(panelHeights(t, body)) < 150 {
		t.Errorf("no -h: %v at %v", panelHeights(t, body), body["height"])
	}
}

// A stack of panels with no -h draws at, and its file carries, the
// height csv lays it out for (t265): at the default 400 each name sat
// under the line of the panel above, and the one call exited 4.
func TestCSVStackCarriesTheHeightItIsLaidOutFor(t *testing.T) {
	r := csvIn(signupsCSV, "--split")
	if body := optionOf(t, r); body["height"] != 700.0 || body["width"] != nil ||
		!strings.Contains(r.stderr, "chartshot csv: 3 panels: laid out 700 high, for room in each; or side by side: csv -w 800 -h 450, or --slide\n") {
		t.Errorf("no -h: %s\n%s", jsonOf(body), r.stderr)
	}
	// -w given: its width, and the stack's height.
	if body := optionOf(t, csvIn(signupsCSV, "--split", "-w", "900")); body["height"] != 700.0 || body["width"] != 900.0 {
		t.Errorf("-w 900: %s", jsonOf(body))
	}
	// -h given stays the caller's, short of 700 or not (t246).
	r = csvIn(signupsCSV, "--split", "-h", "500")
	if body := optionOf(t, r); body["height"] != 500.0 ||
		!strings.Contains(r.stderr, "chartshot csv: 3 panels: -h 500 is short of the 700 they need, and their labels crowd: -h 700 or taller gives room in each") {
		t.Errorf("-h 500: %s\n%s", jsonOf(body), r.stderr)
	}
	// --over's file's height gives way to the stack's, as it does to
	// --slide's size: the note says what the file carries, and -h keeps
	// another.
	inTempDir(t, map[string]string{"march.json": csvIn(signupsCSV, "--split", "-h", "500").stdout})
	if body := optionOf(t, csvIn(signupsCSV, "--split", "--over", "march.json")); body["height"] != 700.0 {
		t.Errorf("--over: %s", jsonOf(body))
	}
	// One plot carries no height: the server's default has room for it.
	if body := optionOf(t, csvIn(signupsCSV)); body["height"] != nil || body["option"] != nil {
		t.Errorf("one plot: %s", jsonOf(body))
	}
}

func TestCSVSplitsBarsAndLabels(t *testing.T) {
	r := csvIn(signupsCSV, "--split", "--type", "bar", "-y", "free,pro,team")
	o := chartOf(optionOf(t, r))
	if got := jsonOf(path(t, o, "xAxis", 0)); got != `{"axisLabel":{"show":false},"data":["Jan","Feb","Mar"],"gridIndex":0,"type":"category"}` {
		t.Errorf("xAxis 0: %s", got)
	}
	if got := jsonOf(path(t, o, "xAxis", 2)); got != `{"data":["Jan","Feb","Mar"],"gridIndex":2,"type":"category"}` {
		t.Errorf("xAxis 2: %s", got)
	}
	// No title, so the first panel starts higher; three panels need more
	// height than two.
	if path(t, o, "grid", 0, "top") != float64(44) || o["title"] != nil {
		t.Errorf("grid 0: %v, title %v", path(t, o, "grid", 0), o["title"])
	}
	if !strings.Contains(r.stderr, "3 panels: laid out 700 high, for room in each") {
		t.Errorf("stderr: %q", r.stderr)
	}
	// One left edge for all, as wide as the widest panel's labels need.
	if path(t, o, "grid", 0, "left") != path(t, o, "grid", 2, "left") {
		t.Errorf("left edges differ: %v", o["grid"])
	}
}

func TestCSVLeavesRoomForTheWidestLabel(t *testing.T) {
	for _, c := range []struct {
		column string
		chars  int
	}{
		{"0.03\n0.05", 4}, {"2.5\n7.5", 3}, {"8\n9", 2}, {"95\n98", 3}, {"9400\n100", 6}, {"-120\n40", 4}, {"1250000\n1", 9},
	} {
		in := "x,n\nP," + strings.ReplaceAll(c.column, "\n", "\nQ,") + "\n"
		r := csvIn(in)
		tbl, rep := readCSV(context.Background(), &Invocation{Env: Env{Stdin: strings.NewReader(in)}}, "-", csvReading{})
		if rep != nil {
			t.Fatalf("%q: %+v", in, rep)
		}
		if got := tbl.labelChars([]int{1}); got != c.chars {
			t.Errorf("%q: %d characters, want %d (%s)", c.column, got, c.chars, r.stderr)
		}
	}
}

// thirteenNames is a long table's rows of a name each, n01 to n13: one
// past the panels --split draws.
var thirteenNames = func() string {
	var b strings.Builder
	for n := 1; n <= 13; n++ {
		fmt.Fprintf(&b, "1,n%02d,1,1\n", n)
	}
	return b.String()
}()

func TestCSVSplitMistakes(t *testing.T) {
	thirteen := "x,a,b,c,d,e,f,g,h,i,j,k,l,m\nP,1,2,3,4,5,6,7,8,9,10,11,12,13\n"
	for _, c := range []struct {
		csv  string
		args []string
		want string
	}{
		{signupsCSV, []string{"--split", "--type", "line-stacked"}, "--split takes --type line, bar or bar-horizontal, and was given line-stacked: a stack is one whole"},
		{signupsCSV, []string{"--split", "--type", "pie", "-y", "free"}, "--split takes --type line, bar or bar-horizontal, and was given pie"},
		{signupsCSV, []string{"--split", "-y", "pro"}, "--split puts each series in its own panel, and there is one to draw, pro"},
		{thirteen, []string{"--split"}, "--split draws up to 12 panels, and 13 series are to be drawn (a, b, c, d, e, f, g, h, i, j, k, l, m): give -y up to 12 of them"},
	} {
		r := csvIn(c.csv, c.args...)
		if r.code != exitUsage || r.stdout != "" || !strings.Contains(r.stderr, c.want) {
			t.Errorf("%q: exit %d, stderr %q; want %q", c.args, r.code, r.stderr, c.want)
		}
	}
}

// Four years of days in two series fit the 64 KB the server takes without an
// account; three do not, and stderr says so before the server refuses it.
func TestCSVSaysWhenTheOptionIsTooLargeToDraw(t *testing.T) {
	var two, three strings.Builder
	two.WriteString("date,visits,signups\n")
	three.WriteString("date,visits,signups,trials\n")
	day := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for i := range 1460 {
		d := day.AddDate(0, 0, i).Format("2006-01-02")
		fmt.Fprintf(&two, "%s,%d,%d\n", d, 3000+i, 130+i%50)
		fmt.Fprintf(&three, "%s,%d,%d,%d\n", d, 3000+i, 130+i%50, 40+i%20)
	}
	if r := csvIn(two.String(), "--split"); len(r.stdout) > freeOption || strings.Contains(r.stderr, "64 KB") {
		t.Errorf("two series: %d bytes, stderr %q", len(r.stdout), r.stderr)
	}
	r := csvIn(three.String())
	if !strings.Contains(r.stderr, fmt.Sprintf("chartshot csv: the option is %d bytes, past the 64 KB the server takes without an account, "+
		"and would be refused: draw it with csv -o FILE.png, which cuts its lines to fit, their peaks kept, or cut them with `chartshot thin`; draw fewer columns with -y; "+
		"or sum the rows with --every week or month (--mean for readings)\n", sentSize(r.stdout))) || r.code != exitcode.Warnings.Int() {
		t.Errorf("three series: %d bytes, exit %d, stderr %q", len(r.stdout), r.code, r.stderr)
	}
	// Bars: not thin, which leaves bars as they are.
	r = csvIn(three.String(), "--type", "bar")
	if !strings.Contains(r.stderr, "would be refused: draw fewer columns with -y; or sum the rows with --every week or month (--mean for readings)\n") {
		t.Errorf("bars: %q", r.stderr)
	}
}

// The size notes stop where the server does: at the option's own 65,536
// bytes as render sends them, the newline after it not counted (t80).
func TestTheSizeNotesStopAtTheServersLimit(t *testing.T) {
	at, past := strings.Repeat("x", freeOption)+"\n", strings.Repeat("x", freeOption+1)
	if (csvAsk{}).sizeNote(at, "", true, 1) != nil || (csvAsk{}).sizeNote(past, "", true, 1) == nil {
		t.Errorf("csv: %q at, %q past", (csvAsk{}).sizeNote(at, "", true, 1), (csvAsk{}).sizeNote(past, "", true, 1))
	}
	if !strings.Contains(sizeOf(sentSize(at)), "within") || !strings.Contains(sizeOf(sentSize(past)), "past") {
		t.Errorf("thin: %q at, %q past", sizeOf(sentSize(at)), sizeOf(sentSize(past)))
	}
}

// A CSV's header is text from outside: an escape sequence in a column's
// name is written out on stderr, in the line that says what was drawn and
// in the hint that lists the columns, as it is in a warning (t37).
func TestCSVWritesOutTheControlCharactersOfItsColumns(t *testing.T) {
	const escaped = "day,\x1b[31mRED\x1b[0m\n2026-01-01,1\n2026-01-02,2\n"
	for _, args := range [][]string{nil, {"-y", "nope"}} {
		r := csvIn(escaped, args...)
		if strings.ContainsRune(r.stderr, 0x1b) || !strings.Contains(r.stderr, `\x1b[31mRED\x1b[0m`) {
			t.Errorf("csv %v: stderr %q", args, r.stderr)
		}
	}
}

// Go writes 1_000 for a thousand, and no spreadsheet does: a cell with
// an underscore in it is text, as the fuzz campaign of 2026-12-08 asked.
func TestACellWithAnUnderscoreIsText(t *testing.T) {
	for _, s := range []string{"0_0", "1_000", "0_1e2", "-0_7"} {
		if v, gap, ok := cell(s, '.'); ok || gap {
			t.Errorf("cell(%q) = %v, gap %v, ok %v: want text", s, v, gap, ok)
		}
	}
}

// The unit taken off a column's numbers is said on its axis, where the
// file put it, so a chart of euros says so (t112). An axis shared by
// two units says neither, and a unit a PNG's font cannot draw is said
// by its code, with a note.
func TestCSVSaysTheUnitOnItsAxis(t *testing.T) {
	formatter := func(o any, keys ...any) string {
		t.Helper()
		axis, ok := path(t, o, keys...).(map[string]any)
		if !ok {
			return "no axis"
		}
		label, _ := axis["axisLabel"].(map[string]any)
		s, _ := label["formatter"].(string)
		return s
	}
	for _, c := range []struct {
		name, csv string
		args      []string
		axis      []any
		want      string
	}{
		{"dollars before", "m,net\nJan,\"$1,234.50\"\nFeb,($200.00)\n", nil, []any{"yAxis"}, "${value}"},
		{"a code before", "m;u\nJan;CHF 1'234.50\nFeb;CHF 980.00\n", nil, []any{"yAxis"}, "CHF {value}"},
		{"a word after", "m;u\nJan;12 kr\nFeb;9 kr\n", nil, []any{"yAxis"}, "{value} kr"},
		// A currency's sign goes where the axis's language puts it (t183):
		// English before, German after, whichever the file did.
		{"pounds after, before in English", "m,u\nJan,12 £\nFeb,9 £\n", nil, []any{"yAxis"}, "£{value}"},
		{"percent", "m,share\nJan,45%\nFeb,50 %\n", nil, []any{"yAxis"}, "{value}%"},
		{"euros after, before in English", "m;u\nJan;156.733,16 €\nFeb;98.000,00 €\n", nil, []any{"yAxis"}, "€{value}"},
		{"euros after in German", "m;u\nJan;156.733,16 €\nFeb;98.000,00 €\n", []string{"--locale", "de"}, []any{"yAxis"}, "{value} €"},
		// A long table is put wide, a table of its own, which keeps the language.
		{"a long table in German", "Monat;Region;Umsatz\n2026-01;Nord;1.234,50 €\n2026-01;West;2.000,00 €\n2026-02;Nord;1.500,00 €\n2026-02;West;1.800,00 €\n",
			[]string{"--locale", "de"}, []any{"yAxis"}, "{value} €"},
		{"dollars before, after in French", "m,net\nJan,$1\nFeb,$2\n", []string{"--locale", "fr"}, []any{"yAxis"}, "{value} $"},
		{"before, with a space in Brazil", "m;u\nJan;156,16 €\nFeb;98,00 €\n", []string{"--locale", "pt-br"}, []any{"yAxis"}, "€ {value}"},
		{"zloty", "m;u\nJan;156,16 zł\nFeb;98,00 zł\n", nil, []any{"yAxis"}, "{value} zł"},
		{"baht, by code", "m,u\nJan,฿15\nFeb,฿98\n", nil, []any{"yAxis"}, "{value} THB"},
		{"two columns alike", "m,a,b\nJan,$1,$2\nFeb,$3,$4\n", nil, []any{"yAxis"}, "${value}"},
		{"two units, one axis", "m,a,b\nJan,$1,2%\nFeb,$3,4%\n", nil, []any{"yAxis"}, ""},
		{"one of two plain", "m,a,b\nJan,$1,2\nFeb,$3,4\n", nil, []any{"yAxis"}, ""},
		{"two currencies in one", "m,a\nJan,$1\nFeb,£3\n", nil, []any{"yAxis"}, ""},
		{"plain", "m,a\nJan,1\nFeb,3\n", nil, []any{"yAxis"}, ""},
		{"a unit no font draws", "m,a\nJan,₿1\nFeb,₿3\n", nil, []any{"yAxis"}, ""},
		{"sideways, on x", "m,a\nJan,$1\nFeb,$3\n", []string{"--type", "bar-horizontal"}, []any{"xAxis"}, "${value}"},
		{"a panel each, the first", "m,a,b\nJan,$1,2%\nFeb,$3,4%\n", []string{"--split"}, []any{"yAxis", 0}, "${value}"},
		{"a panel each, the second", "m,a,b\nJan,$1,2%\nFeb,$3,4%\n", []string{"--split"}, []any{"yAxis", 1}, "{value}%"},
		{"a scatter's y", "x,y\n1,$2\n3,$4\n", []string{"--type", "scatter"}, []any{"yAxis"}, "${value}"},
		{"a scatter's x", "x,y\n1%,$2\n3%,$4\n", []string{"--type", "scatter"}, []any{"xAxis"}, "{value}%"},
	} {
		r := csvIn(c.csv, c.args...)
		if got := formatter(chartOf(optionOf(t, r)), c.axis...); got != c.want {
			t.Errorf("%s: %q, want %q; stderr %q", c.name, got, c.want, r.stderr)
		}
	}
	// Where the axis moves the sign it says so, and the labels csv writes
	// keep the file's way, its marks and its sign's place both.
	r := csvIn("m;u\nJan;156.733,16 €\nFeb;98.000,00 €\n", "--labels", "--type", "bar")
	if !strings.Contains(r.stderr, "chartshot csv: the axis writes € before its numbers, as English does, where the file put it after: the numbers written at its bars and points keep the file's way, 156.733,16 €\n") ||
		!strings.Contains(jsonOf(path(t, optionOf(t, r), "series", 0, "data")), `"formatter":"156.733,16 €"`) {
		t.Errorf("the note and the labels: %s\n%s", r.stdout, r.stderr)
	}
	// With no number written on the chart, the note says the axis's way
	// alone (t195): of 'its labels', it read as the axis's.
	for _, args := range [][]string{{"--type", "bar"}, {"--type", "line"}, {"--type", "bar", "--target", "100000"}} {
		r := csvIn("m;u\nJan;156.733,16 €\nFeb;98.000,00 €\n", args...)
		if !strings.Contains(r.stderr, "chartshot csv: the axis writes € before its numbers, as English does, where the file put it after\n") {
			t.Errorf("%v, no labels: %s", args, r.stderr)
		}
	}
	// Numbers the file wrote as the raw number is written are labelled by
	// a template, €{c}, and keep the file's way too.
	if r := csvIn("m,u\nJan,€150\nFeb,€98\n", "--locale", "de", "--labels", "--type", "bar"); !strings.Contains(r.stderr, "chartshot csv: the axis writes € after its numbers, as German does, where the file put it before: the numbers written at its bars and points keep the file's way\n") {
		t.Errorf("a template: %s", r.stderr)
	}
	if r := csvIn("m;u\nJan;156.733,16 €\nFeb;98.000,00 €\n", "--locale", "de"); strings.Contains(r.stderr, "the axis writes") {
		t.Errorf("German, as the file: %q", r.stderr)
	}
	const note = "chartshot csv: the chart says THB for ฿, which a PNG's font cannot draw\n"
	if r := csvIn("m;u;v\nJan;1 ฿;2 ฿\nFeb;3 ฿;4 ฿\n", "--split"); strings.Count(r.stderr, note) != 1 {
		t.Errorf("the note, once: %q", r.stderr)
	}
	if r := csvIn("m;u\nJan;1 €\nFeb;3 €\n"); strings.Contains(r.stderr, "the chart says") {
		t.Errorf("no note for a unit said as written: %q", r.stderr)
	}
}

// --type sankey reads a row for each flow, from, to, value (t113): the
// names in the order they are met, rows between the same two added up,
// and what cannot be a flow left out and counted.
// A sankey's first names are written left of their bars, clear of the
// bands that leave them, where the plot that leaves still has room for
// the names between before the next column (t151); else where they were,
// and stderr says the width that has it.
func TestCSVWritesASankeysFirstNamesLeftWhereThereIsRoom(t *testing.T) {
	const budget = "from;to;n\nBudget 2026;Personal;412.000 €\nBudget 2026;Infrastruktur;138.500 €\n" +
		"Personal;Entwicklung;268.000 €\nPersonal;Support;144.000 €\nInfrastruktur;Hosting;138.500 €\n"
	first := func(o map[string]any) string { return jsonOf(path(t, o, "series", 0, "data", 0, "label")) }
	r := csvIn(budget, "--type", "sankey")
	if o := optionOf(t, r); first(o) != `{"formatter":"Budget 2026  550.500 €"}` || path(t, o, "series", 0, "left") != 16.0 {
		t.Errorf("at 600: %s", jsonOf(path(t, o, "series", 0)))
	}
	if !strings.Contains(r.stderr, "chartshot csv: the first names, Budget 2026, are written over the bands that leave them, for want of room left of them at 600 wide: csv -w 800 or wider writes them clear, which render -w does not\n") {
		t.Errorf("at 600: %q", r.stderr)
	}
	r = csvIn(budget, "--type", "sankey", "-w", "800")
	if o := chartOf(optionOf(t, r)); first(o) != `{"formatter":"Budget 2026  550.500 €","position":"left"}` ||
		path(t, o, "series", 0, "left") != 24.0+7*22 || strings.Contains(r.stderr, "first names") {
		t.Errorf("at 800: %s\n%s", jsonOf(path(t, o, "series", 0)), r.stderr)
	}
	// A slide's text is a third larger, and so is its room.
	if o := chartOf(optionOf(t, csvIn(budget, "--type", "sankey", "--slide", "-w", "1000"))); path(t, o, "series", 0, "left") != 24.0+7*22*4/3 {
		t.Errorf("a slide: %s", jsonOf(path(t, o, "series", 0)))
	}
	// Two columns have nothing between: the first names go left.
	if o := optionOf(t, csvIn("a,b,n\nweb,gateway,5\nios,gateway,3\n", "--type", "sankey")); first(o) != `{"formatter":"web  5","position":"left"}` {
		t.Errorf("two columns: %s", jsonOf(path(t, o, "series", 0)))
	}
}

func TestCSVDrawsATableOfFlowsAsASankey(t *testing.T) {
	r := csvIn("from,to,amount\nBudget,People,$60\nBudget,Hosting,25\nPeople,Engineering,44\nPeople,Engineering,6\nHosting,Servers,\n,Servers,3\nTools,Tools,1\n",
		"--type", "sankey", "--title", "Budget")
	o := optionOf(t, r)
	if got, want := jsonOf(path(t, o, "series", 0, "data")), `[{"itemStyle":{"color":"#8a93a3"},"label":{"formatter":"Budget  $85","position":"left"},"name":"Budget"},{"itemStyle":{"color":"palette(0)"},"label":{"formatter":"People  $60"},"name":"People"},`+
		`{"itemStyle":{"color":"palette(0)"},"label":{"formatter":"Engineering  $50"},"name":"Engineering"},{"itemStyle":{"color":"palette(1)"},"label":{"formatter":"Hosting  $25"},"name":"Hosting"}]`; got != want {
		t.Errorf("names %s, want %s", got, want)
	}
	if got, want := jsonOf(path(t, o, "series", 0, "links")), `[{"lineStyle":{"color":"palette(0)"},"source":"Budget","target":"People","value":60},{"lineStyle":{"color":"palette(0)"},"source":"People","target":"Engineering","value":50},`+
		`{"lineStyle":{"color":"palette(1)"},"source":"Budget","target":"Hosting","value":25}]`; got != want {
		t.Errorf("links %s, want %s", got, want)
	}
	if got := jsonOf(path(t, o, "series", 0, "type")) + jsonOf(path(t, o, "title", "text")) + jsonOf(path(t, o, "series", 0, "top")); got != `"sankey""Budget"52` {
		t.Errorf("type, title, top: %s", got)
	}
	// The rows left out cast doubt on the flows drawn, and come first
	// (t325).
	want := "chartshot csv: sankey of amount, each row a flow from its from to its to: 3 flows between 4 names, 7 rows\n" +
		"chartshot csv: 1 row left out for no size in amount\n" +
		"chartshot csv: 1 row left out for a name missing\n" +
		"chartshot csv: 1 row left out for going from a name to itself\n" +
		"chartshot csv: 1 row added to an earlier row between the same two names (line 5, People to Engineering)\n" +
		"chartshot csv: amount is in $, taken off its numbers\n"
	if r.code != 0 || r.stderr != want {
		t.Errorf("exit %d, stderr %q, want %q", r.code, r.stderr, want)
	}

	// The columns by name, in any order, and names that are numbers.
	o = optionOf(t, csvIn("n,dst,src,other\n5,2,1,9\n7,3,2,9\n", "--type", "sankey", "-x", "src", "--to", "dst", "-y", "n"))
	if got, want := jsonOf(path(t, o, "series", 0, "links")), `[{"lineStyle":{"color":"palette(0)"},"source":"1","target":"2","value":5},{"lineStyle":{"color":"palette(0)"},"source":"2","target":"3","value":7}]`; got != want {
		t.Errorf("named columns: %s, want %s", got, want)
	}

	for _, c := range []struct {
		name, csv string
		args      []string
		code      int
		want      string
	}{
		{"a circle", "a,b,n\nA,B,1\nB,C,2\nC,A,3\n", nil, 3, "stdin's flows run in a circle, A to B to C to A, and a sankey's run one way"},
		{"below nothing", "a,b,n\nA,B,-1\n", nil, 3, "stdin, line 2: n is -1, and a flow cannot be less than nothing"},
		{"a sum past any number", "a,b,n\nA,B,1e308\nA,B,1e308\n", nil, 3, "stdin, line 3: the flows up to it add up past the largest number there is"},
		{"no names to end at", "a,n,m\nA,1,2\n", nil, 3, "stdin has no column of names besides a for the flows to end at"},
		{"no sizes", "a,b\nA,B\n", nil, 3, "stdin has no column of numbers besides a"},
		{"no flow", "a,b,n\nA,A,1\nB,,2\n", nil, 3, "stdin has no row with a name in a, another in b and a size in n"},
		{"two sizes", "a,b,n,m\nA,B,1,2\n", nil, 1, "a sankey draws one column of sizes, and 2 could be it (n, m): give -y one of them"},
		{"--to is x", "a,b,n\nA,B,1\n", []string{"--to", "a"}, 1, "--to names a, which is where the flows start (-x)"},
		{"--to is -y", "a,b,n\nA,B,1\n", []string{"--to", "n", "-y", "n"}, 1, "-y and --to both name n"},
		{"--to names nothing", "a,b,n\nA,B,1\n", []string{"--to", "c"}, 1, "--to names `c`, and stdin has no column called that"},
		{"--split", "a,b,n\nA,B,1\n", []string{"--split"}, 1, "--split puts each series in its own panel, and a sankey is one drawing of flows"},
		{"--every", "a,b,n\nA,B,1\n", []string{"--every", "week"}, 1, "--every puts dates into periods, and a sankey's rows are flows"},
		{"--by", "a,b,n\nA,B,1\n", []string{"--by", "b"}, 1, "--by names a long table's series, and a sankey's rows are flows"},
	} {
		r := csvIn(c.csv, append([]string{"--type", "sankey"}, c.args...)...)
		if r.code != c.code || r.stdout != "" || !strings.Contains(r.stderr, c.want) {
			t.Errorf("%s: %+v\nwant exit %d and stderr holding %q", c.name, r, c.code, c.want)
		}
	}
	if r := csvIn("a,b,n\nA,B,1\n", "--to", "b"); r.code != exitUsage || !strings.Contains(r.stderr, "--to names where a sankey's flows end, or what a dependency matrix's rows depend on, and --type is neither sankey nor dependencies") {
		t.Errorf("--to alone: %+v", r)
	}
}

// Found on 0.3.0 (t116): a cell that says in a word that
// it holds no value is a gap that stderr counts, where n.v. went
// unsaid; and a column of labels with one label on several rows says
// that each row is drawn as its own.
func TestCSVSaysWordsReadAsGapsAndLabelsThatRepeat(t *testing.T) {
	r := csvIn("m;a;b\n01.2026;1,5;NA\n02.2026;n.v.;k.A.\n03.2026;2,5;-\n04.2026;;3\n")
	for _, want := range []string{
		"chartshot csv: a: line 3's n.v. is no value, drawn as a gap\n",
		"chartshot csv: b: 2 cells say they hold no value (the first on line 2, NA), drawn as gaps\n",
	} {
		if !strings.Contains(r.stderr, want) {
			t.Errorf("stderr %q lacks %q", r.stderr, want)
		}
	}
	if r := csvIn("m,a\nJan,1\nFeb,\nMar,-\n"); strings.Contains(r.stderr, "no value") {
		t.Errorf("an empty cell or a dash is a gap at sight: %q", r.stderr)
	}

	const note = "chartshot csv: role holds 2 names on 4 rows, and each row is drawn as its own: --count draws how many rows each name has, and --sum or --mean puts their numbers into one\n"
	if r := csvIn("role,score\ndev,7\nops,5\ndev,9\nops,6\n"); r.code != 0 || !strings.Contains(r.stderr, note) {
		t.Errorf("repeated labels: %+v", r)
	}
	for name, c := range map[string][]string{
		"each once":    {"role,score\ndev,7\nops,5\n"},
		"dates":        {"day,n\n2026-01-05,1\n2026-01-05,2\n", "--type", "bar"},
		"a scatter":    {"x,y\n1,2\n1,3\n", "--type", "scatter"},
		"a long table": {"month,plan,n\nJan,a,1\nJan,b,2\nFeb,a,3\nFeb,b,4\n"},
	} {
		if r := csvIn(c[0], c[1:]...); strings.Contains(r.stderr, "each row is drawn as its own") {
			t.Errorf("%s: %q", name, r.stderr)
		}
	}
}

// A table of a row a thing is put into a row a name (t118): --count is
// how many rows each name has, with --by a series for each name of a
// second column, and with --every how many each period has; --sum adds
// up a name's rows, and --mean averages them. The names keep the order
// they are met in.
func TestCSVCountsAndAddsUpTheRowsOfAName(t *testing.T) {
	const answers = "who,role,score,when,team\na,dev,7,2026-01-05,red\nb,ops,5,2026-01-06,blue\nc,dev,9,2026-01-13,blue\nd,ops,,2026-01-14,red\ne,dev,8,2026-01-20,red\n"
	for _, c := range []struct {
		name            string
		args            []string
		x, data, wantIn string
	}{
		{"--count", []string{"-x", "role", "--count"}, `["dev","ops"]`, `[3,2]`, "bar of count by role (labels), 2 names counted from 5 rows"},
		{"--sum", []string{"-x", "role", "-y", "score", "--sum"}, `["dev","ops"]`, `[24,5]`, "2 names summed from 5 rows"},
		{"--mean, a gap left out", []string{"-x", "role", "-y", "score", "--mean"}, `["dev","ops"]`, `[8,5]`, "2 names averaged from 5 rows"},
		{"a pie of counts", []string{"-x", "team", "--count", "--type", "pie"}, "", `[{"name":"red","value":3},{"name":"blue","value":2}]`, "pie of count by team"},
	} {
		r := csvIn(answers, c.args...)
		o := optionOf(t, r)
		if c.x != "" {
			if got := jsonOf(path(t, o, "xAxis", "data")); got != c.x {
				t.Errorf("%s: x %s, want %s", c.name, got, c.x)
			}
		}
		if got := jsonOf(path(t, o, "series", 0, "data")); got != c.data || !strings.Contains(r.stderr, c.wantIn) || strings.Contains(r.stderr, "each row is drawn as its own") {
			t.Errorf("%s: %s, want %s; stderr %q", c.name, got, c.data, r.stderr)
		}
	}

	// By a second column: a series for each of its names.
	o := optionOf(t, csvIn(answers, "-x", "role", "--count", "--by", "team", "--type", "stacked-bars"))
	if got := jsonOf(path(t, o, "series", 0, "name")) + jsonOf(path(t, o, "series", 0, "data")) + jsonOf(path(t, o, "series", 1, "name")) + jsonOf(path(t, o, "series", 1, "data")); got != `"red"[2,1]"blue"[1,1]` {
		t.Errorf("--count --by: %s", got)
	}
	// By period: how many rows each week has.
	r := csvIn(answers, "-x", "when", "--count", "--every", "week", "--type", "bar")
	if got := jsonOf(numbersOf(path(t, optionOf(t, r), "series", 0, "data"))); got != `[2,2,1]` || !strings.Contains(r.stderr, "3 weeks counted from 5 rows") {
		t.Errorf("--count --every: %s; %q", got, r.stderr)
	}
	// By date, with no period: the rows of one date into one, in date order.
	o = optionOf(t, csvIn("day,n\n2026-01-06,1\n2026-01-05,2\n2026-01-06,4\n", "--sum", "--type", "bar"))
	if got := jsonOf(datesOf(path(t, o, "series", 0, "data"))) + jsonOf(numbersOf(path(t, o, "series", 0, "data"))); got != `["2026-01-05","2026-01-06"][2,5]` {
		t.Errorf("--sum by date: %s", got)
	}

	for name, c := range map[string]struct {
		args []string
		want string
	}{
		"--count --sum":      {[]string{"--count", "--sum"}, "--count counts the rows of each name, and --sum and --mean are of a column's numbers: give one"},
		"--sum --mean":       {[]string{"--sum", "--mean"}, "--sum adds up the rows of each name and --mean averages them: give one"},
		"--sum --every":      {[]string{"-x", "when", "--sum", "--every", "week"}, "--every sums each period already"},
		"--count -y":         {[]string{"--count", "-y", "score"}, "--count counts rows, and -y names columns of numbers"},
		"--count --by x":     {[]string{"-x", "role", "--count", "--by", "role"}, "--by names role, which is along x"},
		"--count --by none":  {[]string{"--count", "--by", "nope"}, "--by names `nope`"},
		"--count for sankey": {[]string{"--count", "--type", "sankey"}, "a sankey adds up the rows between two names itself"},
	} {
		if r := csvIn(answers, c.args...); r.code != exitUsage || r.stdout != "" || !strings.Contains(r.stderr, c.want) {
			t.Errorf("%s: %+v\nwant stderr holding %q", name, r, c.want)
		}
	}
}

// --sum and --mean of a file that could be read as a long table, a row
// for each service and day, put each name's rows into one (t262): csv
// found the days as --by by itself, which left each service one row, and
// refused for want of a name on two rows, of a file whose names repeat.
// With --by given the refusal stands, and says what --by did; --every's
// periods still find the series by themselves.
func TestSumAndMeanTakeANameOnSeveralRowsAsRowsToPutIntoOne(t *testing.T) {
	const calls = "day,svc,ms,ok\n2026-01-01,a,5,9\n2026-01-01,b,7,8\n2026-01-02,a,6,9\n2026-01-02,b,9,7\n"
	for _, c := range []struct {
		name            string
		args            []string
		x, data, wantIn string
	}{
		{"--mean", []string{"-x", "svc", "--mean", "-y", "ms"}, `["a","b"]`, `[5.5,8]`, "bar of ms by svc (labels), 2 names averaged from 4 rows"},
		{"--sum", []string{"-x", "svc", "--sum", "-y", "ok"}, `["a","b"]`, `[18,15]`, "2 names summed from 4 rows"},
		{"--sum of bars lying down", []string{"-x", "svc", "--sum", "-y", "ok", "--type", "bar-horizontal"}, "", `[18,15]`, "2 names summed from 4 rows"},
		{"--mean by date", []string{"--mean", "-y", "ms", "--type", "bar"}, "", `[6,7.5]`, "2 names averaged from 4 rows"},
	} {
		r := csvIn(calls, c.args...)
		o := optionOf(t, r)
		if c.x != "" {
			if got := jsonOf(path(t, o, "xAxis", "data")); got != c.x {
				t.Errorf("%s: x %s, want %s", c.name, got, c.x)
			}
		}
		if got := jsonOf(numbersOf(path(t, o, "series", 0, "data"))); got != c.data || !strings.Contains(r.stderr, c.wantIn) {
			t.Errorf("%s: %s, want %s; stderr %q", c.name, got, c.data, r.stderr)
		}
		if len(path(t, o, "series").([]any)) != 1 || strings.Contains(r.stderr, "a series for each") || strings.Contains(r.stderr, "as in a long table") {
			t.Errorf("%s: read as a long table: %q", c.name, r.stderr)
		}
	}

	// --by given: each name is one row once the days are series, which the
	// refusal says, where it said no name of the file was on two rows.
	r := csvIn(calls, "-x", "svc", "--by", "day", "--mean", "-y", "ms")
	if want := "--mean averages the rows of one name along x, and --by day leaves one row for each name in svc, a series for each of its own: leave out --by, and each name's rows are averaged"; r.code != exitUsage || r.stdout != "" || !strings.Contains(r.stderr, want) {
		t.Errorf("--by --mean: %+v\nwant stderr holding %q", r, want)
	}
	// Periods are not names: a series for each service, each month's mean.
	r = csvIn(calls, "--every", "month", "--mean", "-y", "ms")
	if o := optionOf(t, r); len(path(t, o, "series").([]any)) != 2 || !strings.Contains(r.stderr, "a series for each svc (a, b), of ms") {
		t.Errorf("--every --mean of a long table: %q", r.stderr)
	}
	// And with neither, the long table is found as it was.
	if o := optionOf(t, csvIn(calls, "-y", "ms")); len(path(t, o, "series").([]any)) != 2 {
		t.Errorf("a long table with no --sum: %s", jsonOf(path(t, o, "series")))
	}
}

// A sankey's colours are its branches' (t188): a tree's one first name
// grey and each of its children a colour its own children share, in the
// order of the branches, so that no band crosses another; and where a
// name is reached from several, it is grey, and the branches begin again
// after it while there is a colour unused for each.
func TestASankeysColoursAreItsBranches(t *testing.T) {
	colours := func(o map[string]any) string {
		var b strings.Builder
		for _, n := range path(t, o, "series", 0, "data").([]any) {
			fmt.Fprintf(&b, "%v %v, ", n.(map[string]any)["name"], path(t, n, "itemStyle", "color"))
		}
		return b.String()
	}
	bands := func(o map[string]any) string {
		var b strings.Builder
		for _, l := range path(t, o, "series", 0, "links").([]any) {
			fmt.Fprintf(&b, "%v>%v %v, ", l.(map[string]any)["source"], l.(map[string]any)["target"], path(t, l, "lineStyle", "color"))
		}
		return b.String()
	}
	// The file names Ads between Infra's items: drawn in the tree's order.
	r := csvIn("from,to,n\nBudget,People,40\nBudget,Infra,30\nBudget,Ads,10\nInfra,Hosting,20\nAds,Search,10\nInfra,Licences,10\nPeople,Devs,40\n", "--type", "sankey")
	o := optionOf(t, r)
	if got, want := colours(o), "Budget #8a93a3, People palette(0), Devs palette(0), Infra palette(1), Hosting palette(1), Licences palette(1), Ads palette(2), Search palette(2), "; got != want {
		t.Errorf("a tree's names %s\nwant %s", got, want)
	}
	if got, want := bands(o), "Budget>People palette(0), People>Devs palette(0), Budget>Infra palette(1), Infra>Hosting palette(1), Infra>Licences palette(1), Budget>Ads palette(2), Ads>Search palette(2), "; got != want {
		t.Errorf("a tree's flows %s\nwant %s", got, want)
	}
	if path(t, o, "series", 0, "layoutIterations") != 0.0 || o["color"] != nil || strings.Contains(r.stderr, "grey") {
		t.Errorf("a tree: %s; %q", jsonOf(path(t, o, "series", 0)), r.stderr)
	}
	// Two sources into one name, grey, and the branches begin again
	// after it, in colours the sources do not have. The flows into it
	// are their sources', and the server places the names.
	r = csvIn("from,to,n\nweb,hub,50\napp,hub,30\nhub,search,40\nhub,shop,40\nshop,cart,15\n", "--type", "sankey")
	o = optionOf(t, r)
	if got, want := colours(o), "web palette(0), hub #8a93a3, app palette(1), search palette(2), shop palette(3), cart palette(3), "; got != want {
		t.Errorf("a hub's names %s\nwant %s", got, want)
	}
	if got, want := bands(o), "web>hub palette(0), app>hub palette(1), hub>search palette(2), hub>shop palette(3), shop>cart palette(3), "; got != want {
		t.Errorf("a hub's flows %s\nwant %s", got, want)
	}
	if path(t, o, "series", 0, "layoutIterations") != nil {
		t.Errorf("a hub is no tree: %s", jsonOf(path(t, o, "series", 0)))
	}
	// Four sources and five after the hub: nine branches of six colours.
	// A colour twice read as one branch, so those after are grey, with
	// what flows on from them, and stderr says so.
	r = csvIn("from,to,n\nweb,hub,5\nios,hub,5\nandroid,hub,5\npartners,hub,5\nhub,a,4\nhub,b,4\nhub,c,4\nhub,d,4\nhub,e,4\nc,f,2\n", "--type", "sankey")
	o = optionOf(t, r)
	if got, want := colours(o), "web palette(0), hub #8a93a3, ios palette(1), android palette(2), partners palette(3), a #8a93a3, b #8a93a3, c #8a93a3, d #8a93a3, e #8a93a3, f #8a93a3, "; got != want {
		t.Errorf("nine branches' names %s\nwant %s", got, want)
	}
	if !strings.Contains(r.stderr, "chartshot csv: the names after hub, a, b, c and 2 more, are grey with what flows on from them: a colour is one branch's, and 4 of the 6 are the branches' before it\n") {
		t.Errorf("nine branches: %q", r.stderr)
	}
	// More first names than colours: they repeat, and stderr says so.
	r = csvIn("from,to,n\na,z,1\nb,z,1\nc,z,1\nd,z,1\ne,z,1\nf,z,1\ng,z,1\n", "--type", "sankey")
	if got := colours(optionOf(t, r)); !strings.HasPrefix(got, "a palette(0), z #8a93a3, b palette(1), ") || !strings.HasSuffix(got, "g palette(0), ") ||
		!strings.Contains(r.stderr, "chartshot csv: 7 branches, a, b, c and 4 more, and 6 colours, which repeat\n") {
		t.Errorf("seven sources: %s; %q", got, r.stderr)
	}
}

// A sankey's names say how much flows through each, in the unit taken
// off the numbers (t117): what comes in or goes out, whichever is more,
// with a comma each three digits and the file's decimals.
func TestASankeysNamesSayTheirAmounts(t *testing.T) {
	r := csvIn("Von;Nach;Betrag\nBudget;Personal;412.000,50 €\nBudget;Hosting;88.000,00 €\nPersonal;Support;94.000,00 €\n", "--type", "sankey")
	o := optionOf(t, r)
	for n, want := range []string{"Budget  500.000,5 €", "Personal  412.000,5 €", "Support  94.000 €", "Hosting  88.000 €"} {
		if got := path(t, o, "series", 0, "data", n, "label", "formatter"); got != want {
			t.Errorf("name %d: %v, want %s", n, got, want)
		}
	}
	if strings.Contains(r.stderr, "the chart says") {
		t.Errorf("stderr %q", r.stderr)
	}
	o = optionOf(t, csvIn("a,b,n\nA,B,1234567\nB,C,0.25\n", "--type", "sankey"))
	if got := jsonOf(path(t, o, "series", 0, "data", 0, "label", "formatter")) + jsonOf(path(t, o, "series", 0, "data", 2, "label", "formatter")); got != `"A  1,234,567""C  0.25"` {
		t.Errorf("plain numbers: %s", got)
	}
	for v, want := range map[float64]string{0: "0", 999: "999", 1000: "1,000", 1234567.5: "1,234,567.5", 12.3: "12.3"} {
		if got := grouped3(v, 2, '.'); got != want {
			t.Errorf("grouped3(%v) = %s, want %s", v, got, want)
		}
	}
}

// What was found in --count and the sankey's
// amounts: names that are numbers go in number order, rows with no name
// are left out and counted, a middle name that takes in one amount and
// gives out another is said, and a line's last label has room.
func TestCSVGroupsInNumberOrderAndSaysWhatItLeftOut(t *testing.T) {
	r := csvIn("who,score,role\na,6,dev\nb,5,\nc,10,ops\nd,5,dev\ne,6,\n", "-x", "score", "--count")
	o := optionOf(t, r)
	if got := jsonOf(path(t, o, "xAxis", "data")) + jsonOf(path(t, o, "series", 0, "data")); got != `["5","6","10"][2,2,1]` {
		t.Errorf("scores: %s", got)
	}
	r = csvIn("who,score,role\na,6,dev\nb,5,\nc,10,ops\nd,5,dev\ne,6,\n", "-x", "role", "--count")
	if got := jsonOf(path(t, optionOf(t, r), "xAxis", "data")); got != `["dev","ops"]` || !strings.Contains(r.stderr, "chartshot csv: left out 2 rows with nothing in role\n") || !strings.Contains(r.stderr, "2 names counted from 3 rows") {
		t.Errorf("blank names: %s; %q", got, r.stderr)
	}
	if r := csvIn("who,role,n\na,,1\nb,,2\n", "-x", "role", "--count"); r.code != exitUsage || !strings.Contains(r.stderr, "role has nothing in any row") {
		t.Errorf("all blank: %+v", r)
	}

	r = csvIn("from,to,n\nweb,checkout,420\ncheckout,db,605\nweb,search,100\nsearch,db,100\n", "--type", "sankey")
	if want := "chartshot csv: checkout gives out 605 and takes in only 420: its label says what reaches it, then its name, then what leaves it, and its bar is as tall as the larger\n"; !strings.Contains(r.stderr, want) || strings.Contains(r.stderr, "search gives") {
		t.Errorf("stderr %q", r.stderr)
	}
	// Its label says both, in the flow's direction, where it said the
	// larger alone, which read as what reached it (t178); its name
	// between them, where the two side by side read as growth (t247).
	// One that gives out what reaches it says the one.
	labels := map[string]string{}
	for _, d := range path(t, optionOf(t, r), "series", 0, "data").([]any) {
		labels[d.(map[string]any)["name"].(string)] = jsonOf(d.(map[string]any)["label"].(map[string]any)["formatter"])
	}
	if labels["checkout"] != `"420 → checkout → 605"` || labels["search"] != `"search  100"` || labels["web"] != `"web  520"` {
		t.Errorf("labels: %v", labels)
	}
	// Its bands at half opacity, where at 0.35 they were all but lost
	// on a dark ground (t247).
	if got := path(t, optionOf(t, r), "series", 0, "lineStyle", "opacity"); got != 0.5 {
		t.Errorf("band opacity: %v", got)
	}
	if got := grouped3(1234567.5, 2, ','); got != "1.234.567,5" {
		t.Errorf("a decimal comma's file: %s", got)
	}

	for csv, want := range map[string]float64{
		"m,n\nOct 2026,1\nNov 2026,2\n": 36,
		"m,n\nOct,1\nNov,2\n":           24,
	} {
		if got := path(t, optionOf(t, csvIn(csv, "--type", "line")), "grid", "right"); got != want {
			t.Errorf("%q: right %v, want %v", csv, got, want)
		}
	}
	if got := path(t, optionOf(t, csvIn("m,n\nOct 2026,1\nNov 2026,2\n", "--type", "bar")), "grid", "right"); got != 24.0 {
		t.Errorf("bars: right %v", got)
	}
}

// Horizontal bars have their numbers along the bottom, and half of the
// last is past the plot: the right margin grows with the numbers.
func TestHorizontalBarsKeepRoomForTheirLastNumber(t *testing.T) {
	if got := path(t, optionOf(t, csvIn("svc,n\na,3200000\nb,15\n", "--type", "bar-horizontal")), "grid", "right"); got != 40.0 {
		t.Errorf("millions: right %v", got)
	}
	if got := path(t, optionOf(t, csvIn("svc,n\na,3\nb,15\n", "--type", "bar-horizontal")), "grid", "right"); got != 24.0 {
		t.Errorf("small numbers: right %v", got)
	}
}

// --split's panels each have their own y scale, which reads series of
// one measure as alike in size (t123): --same-scale gives them one,
// from 0 or under the least number to a round number past the largest,
// and without it a note says so when the panels share a unit.
func TestSplitPanelsShareAScaleWhenAsked(t *testing.T) {
	const regions = "m,North,South\nJan,120000 €,240000 €\nFeb,150000 €,251000 €\n"
	const note = "chartshot csv: each panel has its own y scale, though all are in €: --same-scale gives them one, so their sizes compare\n"
	r := csvIn(regions, "--split")
	if _, has := path(t, chartOf(optionOf(t, r)), "yAxis", 0).(map[string]any)["max"]; has || !strings.Contains(r.stderr, note) {
		t.Errorf("--split alone: %q", r.stderr)
	}
	r = csvIn(regions, "--split", "--same-scale")
	o := chartOf(optionOf(t, r))
	for n := range 2 {
		y := path(t, o, "yAxis", n).(map[string]any)
		if _, has := y["min"]; has || y["max"] != 300000.0 {
			t.Errorf("panel %d: %v", n, y)
		}
	}
	if strings.Contains(r.stderr, "its own y scale") {
		t.Errorf("stderr %q", r.stderr)
	}
	o = chartOf(optionOf(t, csvIn("m,a,b\nJan,-40,7\nFeb,12,0.5\n", "--split", "--same-scale")))
	if y := path(t, o, "yAxis", 1).(map[string]any); y["min"] != -40.0 || y["max"] != 12.0 {
		t.Errorf("under 0: %v", y)
	}
	if r := csvIn("m,a,b\nJan,1,2\nFeb,3,4\n", "--split"); strings.Contains(r.stderr, "its own y scale") {
		t.Errorf("no unit, no note: %q", r.stderr)
	}
	// --unit's is named as the file's is, not as the axis's template
	// (t145: all are in {value} ms), and a template of the number alone
	// is no unit.
	for unit, want := range map[string]string{"ms": "though all are in ms:", "$": "though all are in $:", "{value} per day": "though all are in per day:", "%": "though all are in %:"} {
		if r := csvIn("m,a,b\nJan,1,2\nFeb,3,4\n", "--split", "--unit", unit); !strings.Contains(r.stderr, want) {
			t.Errorf("--unit %s: %q", unit, r.stderr)
		}
	}
	if r := csvIn("m,a,b\nJan,1,2\nFeb,3,4\n", "--split", "--unit", "{value}"); strings.Contains(r.stderr, "its own y scale") {
		t.Errorf("--unit {value}: %q", r.stderr)
	}
	// Found by FuzzCSV: a unit that is not UTF-8 was said as it was.
	if r := csvIn("m,a,b\nJan,1,2\nFeb,3,4\n", "--split", "--unit", "\x90"); !strings.Contains(r.stderr, "though all are in "+string(utf8.RuneError)+":") || !utf8.ValidString(r.stderr) {
		t.Errorf("a unit that is not text: %q", r.stderr)
	}
	if r := csvIn("m,a,b\nJan,1,2\nFeb,3,4\n", "-y", "a\x90b"); r.code != exitUsage || !strings.Contains(r.stderr, "-y names `a"+string(utf8.RuneError)+"b`, and stdin has no column called that") || !utf8.ValidString(r.stderr) {
		t.Errorf("a name that is not text: %+v", r)
	}
	if r := csvIn(regions, "--same-scale"); r.code != exitUsage || !strings.Contains(r.stderr, "--same-scale gives --split's panels one y scale, and --split was not given") {
		t.Errorf("%+v", r)
	}
	for v, want := range map[float64]float64{251000: 300000, 0.11: 0.12, 1: 1, 9.5: 10, 12: 12, 77: 80, 0: 0} {
		if got := roundUp(v); got != want {
			t.Errorf("roundUp(%v) = %v, want %v", v, got, want)
		}
	}
}

// Names along x come in the file's order, which for a survey's answers
// is no order (t124): --order names one, and counted answers of a scale
// csv knows go in the scale's by themselves, with a note.
func TestCSVPutsNamesInTheOrderAskedForOrTheirScales(t *testing.T) {
	const answers = "who,a,team\n1,Agree,x\n2,Strongly disagree,y\n3,Neutral,x\n4,agree,y\n5,Strongly agree,x\n"
	x := func(r result) string { return jsonOf(path(t, optionOf(t, r), "xAxis", "data")) }
	r := csvIn(answers, "-x", "a", "--count", "--order", "Agree,agree,Neutral,Strongly agree,Strongly disagree")
	if got := x(r); got != `["Agree","agree","Neutral","Strongly agree","Strongly disagree"]` || strings.Contains(r.stderr, "--order") {
		t.Errorf("--order: %s; %q", got, r.stderr)
	}
	r = csvIn(answers, "-x", "team", "--count", "--order", "y")
	if got := x(r); got != `["y","x"]` || !strings.Contains(r.stderr, "chartshot csv: --order names 1 of team's 2 names: the other one follows after them, in the file's order\n") {
		t.Errorf("part of the names: %s; %q", got, r.stderr)
	}
	// With no --count: the rows as they are, in the order named.
	if got := x(csvIn("size,n\nHigh,3\nLow,1\nMedium,2\n", "--order", "low,medium,high")); got != `["Low","Medium","High"]` {
		t.Errorf("rows as they are: %s", got)
	}

	const scale = "who,a\n1,Agree\n2,Strongly disagree\n3,Neutral\n4,Agree\n5,Strongly agree\n"
	r = csvIn(scale, "-x", "a", "--count")
	if got := x(r); got != `["Strongly disagree","Neutral","Agree","Strongly agree"]` ||
		!strings.Contains(r.stderr, "chartshot csv: a's names are put in their scale's order, Strongly disagree to Strongly agree: --order names another\n") {
		t.Errorf("a scale: %s; %q", got, r.stderr)
	}
	// Names of no one scale, and rows not counted, keep the file's order.
	if got := x(csvIn("who,a\n1,Agree\n2,Never\n3,Agree\n", "-x", "a", "--count")); got != `["Agree","Never"]` {
		t.Errorf("no scale: %s", got)
	}
	if r := csvIn("a,n\nHigh,3\nLow,1\n"); x(r) != `["High","Low"]` || strings.Contains(r.stderr, "scale") {
		t.Errorf("not counted: %q", r.stderr)
	}

	for name, c := range map[string]struct {
		csv  string
		args []string
		want string
	}{
		"a name the column lacks": {scale, []string{"-x", "a", "--count", "--order", "Agre"}, "--order names `Agre`, and a holds no such name; did you mean `Agree`?; it holds Agree, Strongly disagree, Neutral and Strongly agree"},
		"dates":                   {"d,n\n2026-01-01,1\n2026-01-02,2\n", []string{"--order", "2026-01-02"}, "--order puts the names along x in order, and d holds dates, which are drawn in date order"},
	} {
		if r := csvIn(c.csv, c.args...); r.code != exitUsage || r.stdout != "" || !strings.Contains(r.stderr, c.want) {
			t.Errorf("%s: %+v\nwant stderr holding %q", name, r, c.want)
		}
	}
}

// A series is named for its column, and a column for a database
// (t126): --name gives the legend's name, and --subtitle a line under
// the title, with what is under it moved down.
func TestCSVNamesSeriesAndPutsALineUnderTheTitle(t *testing.T) {
	const latency = "day,p50_ms,p95_ms\nMon,12,40\nTue,14,55\n"
	r := csvIn(latency, "--name", "p50_ms=p50, P95_MS = p95", "--title", "Latency", "--subtitle", "milliseconds")
	o := optionOf(t, r)
	if got := jsonOf(path(t, o, "series", 0, "name")) + jsonOf(path(t, o, "series", 1, "name")); got != `"p50""p95"` || !strings.Contains(r.stderr, "bar of p50, p95 by day") {
		t.Errorf("names: %s; %q", got, r.stderr)
	}
	if path(t, o, "title", "subtext") != "milliseconds" || path(t, o, "grid", "top") != 70.0 {
		t.Errorf("subtitle: %s", jsonOf(o))
	}
	plain := optionOf(t, csvIn(latency, "--title", "Latency"))
	if path(t, plain, "grid", "top") != 52.0 {
		t.Errorf("no subtitle: top %v", path(t, plain, "grid", "top"))
	}
	// A pie's centre, a sankey's top and the first panel's move down too.
	if got := jsonOf(path(t, optionOf(t, csvIn(latency, "-y", "p50_ms", "--type", "pie", "--subtitle", "s")), "series", 0, "center")); got != `["50%","58%"]` {
		t.Errorf("pie: %s", got)
	}
	if got := path(t, optionOf(t, csvIn("a,b,n\nx,y,1\n", "--type", "sankey", "--title", "T", "--subtitle", "s")), "series", 0, "top"); got != 70.0 {
		t.Errorf("sankey: top %v", got)
	}
	if got := path(t, chartOf(optionOf(t, csvIn(latency, "--split", "--title", "T", "--subtitle", "s"))), "grid", 0, "top"); got != 90.0 {
		t.Errorf("panels: top %v", got)
	}

	for name, c := range map[string]struct {
		args []string
		want string
	}{
		"a column not drawn": {[]string{"--name", "p5=x"}, "--name names `p5`, and neither a series drawn (p50_ms and p95_ms) nor x (day) is of that column; did you mean `p50_ms`?"},
		"no =":               {[]string{"--name", "p50_ms"}, "--name takes COLUMN=NAME, and was given `p50_ms`"},
		"no title":           {[]string{"--subtitle", "s"}, "--subtitle is a line under the title, and this chart has none: give --title"},
		"a sankey":           {[]string{"--type", "sankey", "--name", "a=b"}, "--name names a series for the legend, and a sankey has none"},
	} {
		if r := csvIn(latency, c.args...); r.code != exitUsage || r.stdout != "" || !strings.Contains(r.stderr, c.want) {
			t.Errorf("%s: %+v\nwant stderr holding %q", name, r, c.want)
		}
	}
}

// A list option given again adds to its list, as --mark does (t172): a
// second --name put the first out unsaid, so five names given could
// lose four with exit 0. One column named twice is refused.
func TestCSVListOptionsGivenAgainAddUp(t *testing.T) {
	const latency = "day,p50_ms,p95_ms,p99_ms\nMon,12,40,90\nTue,14,55,99\nWed,13,50,95\n"
	names := func(o map[string]any) string {
		var got []string
		for i := range path(t, o, "series").([]any) {
			got = append(got, path(t, o, "series", i, "name").(string))
		}
		return strings.Join(got, ",")
	}
	if got := names(optionOf(t, csvIn(latency, "--name", "p50_ms=p50", "--name", "p95_ms=p95,p99_ms=p99"))); got != "p50,p95,p99" {
		t.Errorf("--name again: %s", got)
	}
	// Drawn spaced (t365), and -y takes either.
	if got := names(optionOf(t, csvIn(latency, "-y", "p50_ms", "-y", "p99 ms"))); got != "p50 ms,p99 ms" {
		t.Errorf("-y again: %s", got)
	}
	o := optionOf(t, csvIn(latency, "--highlight", "p50_ms", "--highlight", "p99_ms"))
	if path(t, o, "series", 0, "itemStyle", "color") != nil || path(t, o, "series", 1, "itemStyle", "color") != fadedColour ||
		path(t, o, "series", 2, "itemStyle", "color") != nil {
		t.Errorf("--highlight again: %s", jsonOf(o))
	}
	if got := jsonOf(path(t, optionOf(t, csvIn("size,n\nHigh,3\nLow,1\nMedium,2\n", "--order", "Low", "--order", "Medium,High")), "xAxis", "data")); got != `["Low","Medium","High"]` {
		t.Errorf("--order again: %s", got)
	}
	if got := names(optionOf(t, csvIn("m,a,b,c\nJan,1,4,2\nFeb,3,4,2\n", "--ratio", "a/b", "--ratio", "c/b"))); got != "a / b,c / b" {
		t.Errorf("--ratio again: %s", got)
	}
	years := "who,years\na,0\nb,4\nc,7\nd,12\n"
	if got := jsonOf(path(t, optionOf(t, csvIn(years, "-x", "years", "--count", "--ranges", "3,6", "--ranges", "11")), "xAxis", "data")); got != `["0–2","3–5","6–10","11+"]` {
		t.Errorf("--ranges again: %s", got)
	}
	for name, args := range map[string][]string{
		"given again": {"--name", "p50_ms=p50", "--name", "p50_ms=median"},
		"in one list": {"--name", "p50_ms=p50,p50_ms=median"},
	} {
		r := csvIn(latency, args...)
		if want := "--name names `p50_ms` twice, p50 and median: give it one name"; r.code != exitUsage || r.stdout != "" || !strings.Contains(r.stderr, want) {
			t.Errorf("named twice, %s: %+v\nwant stderr holding %q", name, r, want)
		}
	}
}

// Errors by service mean something only as a rate (t129): --ratio
// draws a column as a percent of another, of the sums when rows are
// put into one, and --sort orders the rows by the first series.
func TestCSVDrawsAColumnAsAPercentOfAnotherAndSortsRows(t *testing.T) {
	const errs = "service,requests,errors\ncheckout,2000,8\nbilling,3000,3\nidle,0,0\ncheckout,2000,12\nsearch,1000,\n"
	r := csvIn(errs, "--ratio", "errors/requests", "--sum", "--sort", "desc")
	o := optionOf(t, r)
	if got := jsonOf(path(t, o, "xAxis", "data")) + jsonOf(path(t, o, "series", 0, "data")); got != `["checkout","billing","idle","search"][0.5,0.1,null,null]` {
		t.Errorf("of the sums, sorted: %s", got)
	}
	if path(t, o, "series", 0, "name") != "errors / requests" || path(t, o, "yAxis", "axisLabel", "formatter") != "{value}%" {
		t.Errorf("name and axis: %s", jsonOf(o))
	}
	for _, want := range []string{
		"chartshot csv: bar of errors / requests by service (labels), 4 names summed from 5 rows\n",
		"chartshot csv: errors / requests is errors as a percent of requests\n",
		"chartshot csv: errors / requests: 1 row has 0 in requests, and nothing to be a percent of: drawn as a gap\n",
	} {
		if !strings.Contains(r.stderr, want) {
			t.Errorf("stderr %q\nwant %q", r.stderr, want)
		}
	}
	// Several ratios are said in one line, where each had its own (t301).
	r = csvIn("m,s,a,b\nJan,10,1,4\nFeb,10,3,4\n", "--ratio", "a/s", "--ratio", "b/s")
	if !strings.Contains(r.stderr, "chartshot csv: each of the 2 ratios, A / B, is A as a percent of B\n") || strings.Contains(r.stderr, "a / s is") {
		t.Errorf("two ratios: %q", r.stderr)
	}
	// Row by row, and named for the legend.
	o = optionOf(t, csvIn("m,a,b\nJan,1,4\nFeb,3,4\n", "--ratio", "a/b", "--name", "a/b=share"))
	if got := jsonOf(path(t, o, "series", 0, "name")) + jsonOf(path(t, o, "series", 0, "data")); got != `"share"[25,75]` {
		t.Errorf("row by row: %s", got)
	}
	// --sort alone, smallest first, a gap last.
	o = optionOf(t, csvIn("m,n\na,3\nb,\nc,1\nd,2\n", "--sort", "asc"))
	if got := jsonOf(path(t, o, "xAxis", "data")); got != `["c","d","a","b"]` {
		t.Errorf("--sort asc: %s", got)
	}

	for name, c := range map[string]struct {
		args []string
		want string
	}{
		"no slash":        {[]string{"--ratio", "errors"}, "--ratio takes A/B, column A as a percent of column B, and was given `errors`"},
		"of itself":       {[]string{"--ratio", "errors/errors"}, "--ratio names errors as a percent of itself"},
		"no such column":  {[]string{"--ratio", "errors/reqests"}, "--ratio names `reqests`"},
		"with -y":         {[]string{"--ratio", "errors/requests", "-y", "errors"}, "leave out -y"},
		"with --count":    {[]string{"--ratio", "errors/requests", "--count"}, "--count counts rows"},
		"--sort up":       {[]string{"--sort", "up"}, "--sort takes desc, largest first, or asc (with --type likert, for or against too), and was given `up`"},
		"--sort, --order": {[]string{"--sort", "desc", "--order", "idle"}, "give one"},
	} {
		if r := csvIn(errs, c.args...); r.code != exitUsage || r.stdout != "" || !strings.Contains(r.stderr, c.want) {
			t.Errorf("%s: %+v\nwant stderr holding %q", name, r, c.want)
		}
	}
	if r := csvIn("d,n\n2026-01-01,1\n2026-01-02,2\n", "--sort", "desc"); r.code != exitUsage || !strings.Contains(r.stderr, "--sort puts the rows in the order of their numbers, and d holds dates") {
		t.Errorf("dates: %+v", r)
	}
}

// A ratio's percents are all to the decimals that give the largest
// three figures: 0.45 beside 0.0169 read as numbers of two kinds.
func TestARatiosPercentsShareTheirDecimals(t *testing.T) {
	o := optionOf(t, csvIn("s,req,err\na,10000,45\nb,100000,104\nc,100000,16.9\n", "--ratio", "err/req"))
	if got := jsonOf(path(t, o, "series", 0, "data")); got != `[0.45,0.104,0.017]` {
		t.Errorf("%s", got)
	}
	// Its labels are written to every one of them, 0.450% beside 0.104%,
	// where {c} dropped the 0 and drew one chart in two precisions (t180).
	o = optionOf(t, csvIn("s,req,err\na,10000,45\nb,100000,104\nc,100000,16.9\n", "--ratio", "err/req", "--labels"))
	// One format for the series says so (t516).
	if got := jsonOf(path(t, o, "series", 0, "data")); got != `[0.45,0.104,0.017]` || path(t, o, "series", 0, "label", "formatter") != "{c:,.3f}%" ||
		templateText("{c:,.3f}%", 0.45) != "0.450%" {
		t.Errorf("labels: %s, %v", got, path(t, o, "series", 0, "label"))
	}
}

// A file with a decimal comma is told of --locale, which writes the
// axis its way (t122): only where an axis's numbers would show it.
func TestCSVTellsADecimalCommasFileOfLocale(t *testing.T) {
	const note = "chartshot csv: the file writes its numbers 1.234,5, and an axis writes them the English way (80,000) unless told: csv `--locale de` (or es, fr, pt-br) writes it into the file, for 80.000\n"
	if r := csvIn("m;u\nJan;80.000,00 €\nFeb;66.000,50 €\n"); strings.Count(r.stderr, note) != 1 {
		t.Errorf("euros: %q", r.stderr)
	}
	for name, c := range map[string][]string{
		"a point's file":    {"m,u\nJan,80000.5\nFeb,66000\n"},
		"small whole ones":  {"m;u;v\nJan;12;1,5\nFeb;15;2,5\n", "-y", "u"},
		"a pie has no axis": {"m;u\nJan;80.000,00\nFeb;66.000,50\n", "--type", "pie"},
	} {
		if r := csvIn(c[0], c[1:]...); strings.Contains(r.stderr, "--locale") {
			t.Errorf("%s: %q", name, r.stderr)
		}
	}
}

// Times of day draw as a line, a
// column of comments is said, horizontal bars' labels carry the unit,
// and the rows counted are those that had a name.
func TestCSVReadsTimesOfDayAndSaysWhatAChartLeavesOut(t *testing.T) {
	r := csvIn("time,ms\n00:00,12\n00:05,14\n23:55,11\n")
	if got := path(t, optionOf(t, r), "series", 0, "type"); got != "line" || !strings.Contains(r.stderr, "line of ms by time") {
		t.Errorf("times of day: %v; %q", got, r.stderr)
	}
	if got := path(t, optionOf(t, csvIn("v,n\n1:2,3\n24:00,4\n")), "series", 0, "type"); got != "bar" {
		t.Errorf("not times: %v", got)
	}

	const note = "chartshot csv: Kommentar has words on 2 rows (lines 3 and 6), which a chart of the numbers does not show\n"
	r = csvIn("Monat,Umsatz,Kommentar\nJan,1,\nFeb,2,Messe\nMar,3,\nApr,4,\nMay,5,Nachbuchung\n")
	if !strings.Contains(r.stderr, note) || r.code != 0 {
		t.Errorf("a column of comments: %+v", r)
	}
	// A column of names, on every row, is not said.
	if r := csvIn("Monat,Umsatz,Region\nJan,1,N\nFeb,2,S\nMar,3,N\n", "-y", "Umsatz"); strings.Contains(r.stderr, "has words") {
		t.Errorf("names: %q", r.stderr)
	}
	// A long table's comments are said too: the table it is turned into,
	// a column a region, has none (t184).
	long := "Monat,Region,Umsatz,Kommentar\nJan,N,1,\nJan,S,2,\nFeb,N,3,Messe\nFeb,S,4,\nMar,N,5,\nMar,S,6,Nachbuchung\n"
	if r := csvIn(long); r.code != 0 || !strings.Contains(r.stderr, "a series for each Region") ||
		!strings.Contains(r.stderr, "chartshot csv: Kommentar has words on 2 rows (lines 4 and 7), which a chart of the numbers does not show\n") {
		t.Errorf("a long table's comments: %+v", r)
	}

	o := optionOf(t, csvIn("s,req,err\na,1000,5\nb,1000,1\n", "--ratio", "err/req", "--type", "bar-horizontal"))
	if got := path(t, o, "series", 0, "label", "formatter"); got != "{c}%" {
		t.Errorf("a ratio's labels: %v", got)
	}
	o = optionOf(t, csvIn("s,n\na,5\nb,1\n", "--type", "bar-horizontal"))
	if _, has := path(t, o, "series", 0, "label").(map[string]any)["formatter"]; has {
		t.Errorf("plain numbers have no formatter: %s", jsonOf(o))
	}
}

// One column against what it should reach or stay under (t128): bars
// with the target a dashed line and the misses in red, or points on a
// scale about them when the numbers lie close together far from 0.
func TestCSVDrawsAColumnAgainstItsTarget(t *testing.T) {
	const uptime = "service,uptime\ngateway,99.99\ncheckout,99.21\nbilling,99.95\nnotify,99.88\n"
	r := csvIn(uptime, "--target", "99.9")
	o := optionOf(t, r)
	if path(t, o, "series", 0, "type") != "scatter" || path(t, o, "yAxis", "scale") != true ||
		jsonOf(path(t, o, "series", 0, "markLine", "data", 1)) != `{"yAxis":99.9}` || path(t, o, "series", 0, "markLine", "label", "formatter") != "target 99.9" {
		t.Errorf("close together: %s", jsonOf(o))
	}
	if got := jsonOf(path(t, o, "series", 0, "data")); got != `[99.99,{"itemStyle":{"color":"#d8312e"},"value":99.21},99.95,{"itemStyle":{"color":"#d8312e"},"value":99.88}]` {
		t.Errorf("data: %s", got)
	}
	for _, want := range []string{
		"chartshot csv: 2 of 4 are under the target of 99.9, drawn in red: checkout, notify\n",
		"chartshot csv: the numbers lie close together, 99.21 to 99.99, so they are drawn as points on a scale about them: bars from 0 would all look alike\n",
	} {
		if !strings.Contains(r.stderr, want) {
			t.Errorf("stderr %q\nwant %q", r.stderr, want)
		}
	}

	const spend = "month,spend,plan,note\n2026-01,52,55,\n2026-02,58,55,\n2026-03,49,60,\n"
	r = csvIn(spend, "--limit", "plan")
	o = optionOf(t, r)
	// The plan is drawn twice: white under, to show on the bars, and
	// dashed; the white no wider than the dashes, or it is a white bar
	// across a dark page (t142). Each month's is across its whole band,
	// on a hidden axis of numbers (t185), where it ran from the middle of
	// the first bar to the middle of the last; and the legend says what
	// the red is, in the file's words; its swatch at opacity 1, as red as
	// the bars, where a scatter's 0.8 drew it paler (t276).
	plan := `[[-0.5,55],[0.5,55],[0.5,55],[1.5,55],[1.5,60],[2.5,60]]`
	if path(t, o, "series", 0, "type") != "bar" || path(t, o, "series", 2, "type") != "line" || path(t, o, "series", 2, "xAxisIndex") != 1.0 ||
		jsonOf(path(t, o, "series", 2, "data")) != plan || path(t, o, "series", 2, "name") != "plan" ||
		jsonOf(path(t, o, "series", 1, "data")) != plan ||
		jsonOf(path(t, o, "series", 1, "lineStyle")) != `{"color":"rgba(0,0,0,0.25)","type":"solid","width":2}` ||
		jsonOf(path(t, o, "series", 2, "lineStyle")) != `{"color":"#6b7280","type":"dashed","width":2}` ||
		jsonOf(path(t, o, "xAxis", 1)) != `{"max":2.5,"min":-0.5,"show":false,"type":"value"}` ||
		jsonOf(path(t, o, "series", 3)) != `{"data":[{"symbolSize":0,"value":52}],"itemStyle":{"color":"#d8312e","opacity":1},"name":"spend \u003e plan","type":"scatter"}` ||
		jsonOf(path(t, o, "legend", "data")) != `["spend","plan",{"icon":"rect","name":"spend \u003e plan"}]` {
		t.Errorf("a column of limits: %s", jsonOf(o))
	}
	// A number's legend names it, and none is there when none misses.
	o = optionOf(t, csvIn(spend, "-y", "spend", "--target", "50"))
	if got := jsonOf(path(t, o, "legend", "data")); got != `["spend",{"icon":"rect","name":"spend \u003c 50"}]` {
		t.Errorf("a number's legend: %s", got)
	}
	if o := optionOf(t, csvIn(spend, "-y", "spend", "--target", "40")); strings.Contains(jsonOf(o), "spend \\u003c 40") {
		t.Errorf("none misses, and the legend names the red: %s", jsonOf(o))
	}
	o = optionOf(t, r)
	// Its months are labels here, and the miss is named as it is drawn.
	if got := jsonOf(path(t, o, "series", 0, "data")); got != `[52,{"itemStyle":{"color":"#d8312e"},"value":58},49]` || !strings.Contains(r.stderr, "chartshot csv: 1 of 3 is over plan, drawn in red: Feb\n") {
		t.Errorf("data: %s; %q", got, r.stderr)
	}
	if r := csvIn(spend, "--target", "40", "-y", "spend"); !strings.Contains(r.stderr, "none of the 3 is under the target of 40") {
		t.Errorf("none missed: %q", r.stderr)
	}
	// Sideways, the line is along x.
	o = optionOf(t, csvIn(spend, "--limit", "56", "-y", "spend", "--type", "bar-horizontal"))
	if got := jsonOf(path(t, o, "series", 0, "markLine", "data")); got != `[{"label":{"show":false},"lineStyle":{"color":"rgba(0,0,0,0.25)","type":"solid","width":2},"xAxis":56},{"xAxis":56}]` {
		t.Errorf("sideways: %s", got)
	}

	for name, c := range map[string]struct {
		csv  string
		args []string
		want string
	}{
		"both":                {spend, []string{"--target", "plan", "--limit", "plan"}, "give one"},
		"no such column":      {spend, []string{"--target", "plam"}, "--target names `plam`"},
		"two columns to draw": {"m,a,b,plan\nJan,1,2,3\n", []string{"--target", "plan"}, "--target holds one column of numbers against plan, and stdin has 2 besides it: name the one with -y"},
		"a number, two drawn": {"m,a,b\nJan,1,2\n", []string{"--target", "3"}, "--target holds one column of numbers against its target, and 2 are drawn: name the one with -y"},
		"a line, two drawn":   {"d,a,b\n2026-01-01,1,2\n2026-01-02,3,4\n", []string{"--limit", "2", "-y", "a,b", "--type", "line"}, "--limit holds one column of numbers against its target, and 2 are drawn: name the one with -y"},
		"a line and a column": {"d,a,b,plan\n2026-01-01,1,2,3\n2026-01-02,3,4,3\n", []string{"--limit", "plan", "-y", "a,b", "--type", "line"}, "and 2 are drawn: name the one with -y"},
		"a pie":               {spend, []string{"--target", "plan", "--type", "pie"}, "--type bar, bar-horizontal or line, or none"},
		"a target's range":    {spend, []string{"--target", "2,8", "-y", "spend"}, "--target 2,8 is a range, which the numbers are to stay within: --limit 2,8"},
		"a range upside down": {spend, []string{"--limit", "8,2", "-y", "spend"}, "--limit 8,2 is LOW,HIGH, the range the numbers are to stay within, and 8 is not under 2"},
		"with --split":        {spend, []string{"--target", "plan", "--split"}, "--target plan with --split: a column of targets holds one column against it, and --split draws a panel each; a NUMBER is drawn in every panel: --target 8, or draw plan without --split"},
		"with --count":        {spend, []string{"--target", "80", "--count"}, "leave out --count"},
	} {
		if r := csvIn(c.csv, c.args...); r.code != exitUsage || r.stdout != "" || !strings.Contains(r.stderr, c.want) {
			t.Errorf("%s: %+v\nwant stderr holding %q", name, r, c.want)
		}
	}
}

// A survey, a row a person and a column a question, as a Likert chart
// (t131): the shares of each question's answers about the middle one.
func TestCSVDrawsASurveyAsALikertChart(t *testing.T) {
	const survey = "id,team,Docs,Setup\n" +
		"1,A,Strongly agree,agree\n2,B,Agree,Neutral\n3,A,Neutral,Disagree\n4,B,Disagree,\n5,A,Agree,Agree\n" +
		"6,A,Agree,Agree\n7,A,Agree,Agree\n8,A,Agree,Agree\n9,A,Agree,Agree\n10,A,Agree,Agree\n"
	r := csvIn(survey, "--type", "likert", "--title", "T", "--name", "Docs=Docs are clear")
	o := optionOf(t, r)
	if got := jsonOf(path(t, o, "yAxis", "data")) + jsonOf(path(t, o, "legend", "data")); got != `["Docs are clear","Setup"]["Disagree","Neutral","Agree","Strongly agree"]` {
		t.Errorf("questions and answers: %s", got)
	}
	var names []string
	for _, s := range path(t, o, "series").([]any) {
		names = append(names, s.(map[string]any)["name"].(string))
	}
	// The middle halved to either side, then each side from 0 outward.
	if got := strings.Join(names, ","); got != "Neutral,Disagree,Neutral,Agree,Strongly agree" {
		t.Errorf("series: %s", got)
	}
	// Its number, the whole share, is written once, on the right half,
	// centred at 0 (t175): each half had none.
	if got := jsonOf(path(t, o, "series", 0, "data")) + jsonOf(path(t, o, "series", 2, "data")); got != `[-5,-5.5][{"label":{"formatter":"10%"},"value":5},{"label":{"formatter":"11%"},"value":5.5}]` {
		t.Errorf("the middle: %s", got)
	}
	if got := jsonOf(path(t, o, "series", 0, "label")) + jsonOf(path(t, o, "series", 2, "label")); got != `null{"align":"center","color":"#0d1220","distance":0,"fontSize":11,"position":"insideLeft","show":true}` {
		t.Errorf("the middle's label: %s", got)
	}
	// A line at 0, the category axis's own, under the bars.
	if got := jsonOf(path(t, o, "yAxis", "axisLine")); got != `{"lineStyle":{"color":"#8c959f","width":1},"onZero":true,"show":true}` {
		t.Errorf("the line at 0: %s", got)
	}
	// A middle share with no room has no number, as any answer's.
	few := "id,q\n" + strings.Repeat("1,Agree\n", 49) + "2,Neutral\n"
	if got := jsonOf(path(t, optionOf(t, csvIn(few, "--type", "likert")), "series", 1, "data")); got != `[{"label":{"show":false},"value":1}]` {
		t.Errorf("a small middle: %s", got)
	}
	// Docs: 1 of 10 against; Setup: 1 of its 9 answers, 11%.
	if got := jsonOf(path(t, o, "series", 1, "data")); got != `[{"label":{"formatter":"10%"},"value":-10},{"label":{"formatter":"11%"},"value":-11}]` {
		t.Errorf("against: %s", got)
	}
	// Nobody strongly agreed on Setup: a 0 with no number on it.
	if got := jsonOf(path(t, o, "series", 4, "data")); got != `[10,{"label":{"show":false},"value":0}]` {
		t.Errorf("strongly for: %s", got)
	}
	if path(t, o, "series", 1, "itemStyle", "color") != "#c97127" || path(t, o, "series", 4, "itemStyle", "color") != "#1f5fae" || path(t, o, "series", 3, "itemStyle", "color") != "#8fb8f0" {
		t.Errorf("colours: %s", jsonOf(path(t, o, "series")))
	}
	for _, want := range []string{
		"chartshot csv: likert of 2 questions (Docs are clear and Setup), each a bar of the shares of its answers, Disagree to Strongly agree, 10 rows\n",
		"chartshot csv: Setup has no answer on 1 row: its shares are of the 9 that have one\n",
	} {
		if !strings.Contains(r.stderr, want) {
			t.Errorf("stderr %q\nwant %q", r.stderr, want)
		}
	}

	// --sort ranks the questions by the share for less the share against:
	// Setup, 78 for and 11 against, is behind Docs, 80 and 10.
	o = optionOf(t, csvIn(survey, "--type", "likert", "--sort", "asc"))
	if got := jsonOf(path(t, o, "yAxis", "data")) + jsonOf(path(t, o, "series", 3, "data")); got != `["Setup","Docs"][78,70]` {
		t.Errorf("--sort: %s", got)
	}
	// A long question leaves the bars less room, and a small share none
	// for its number.
	if short, long := smallShare(100, 130, 600), smallShare(304, 110, 600); short != 7 || long != 10 {
		t.Errorf("room: under %v and %v", short, long)
	}

	// A scale of one's own: --order's, kept whole and said as typed; an
	// even number of answers has no middle.
	o = optionOf(t, csvIn("id,q\n1,no\n2,YES\n3,yes\n", "--type", "likert", "--order", "No,Maybe,Yes,Always"))
	if got := jsonOf(path(t, o, "legend", "data")) + jsonOf(path(t, o, "series", 0, "name")) + jsonOf(path(t, o, "xAxis", "min")); got != `["No","Maybe","Yes","Always"]"Maybe"-35` {
		t.Errorf("--order: %s", got)
	}

	malformed := exitcode.MalformedInput.Int()
	for name, c := range map[string]struct {
		csv  string
		args []string
		code int
		want string
	}{
		"no scale":         {"a,b\n1,x\n2,y\n", nil, malformed, "has no column whose cells are all answers on one scale"},
		"-y off the scale": {survey, []string{"-y", "team,Docs"}, malformed, `team's line 2 is "A", which is not an answer on the scale strongly disagree to strongly agree`},
		"-y unknown":       {survey, []string{"-y", "Dcos"}, exitUsage, "-y names `Dcos`"},
		"-x":               {survey, []string{"-x", "id"}, exitUsage, "a Likert chart has none"},
		"--count":          {survey, []string{"--count"}, exitUsage, "--type likert counts each question's answers itself"},
		"what it takes":    {survey, []string{"--labels"}, exitUsage, "--slide and --over, besides the file's settings (-w, -h, --dpr, --locale)"},
		"--sort of what":   {survey, []string{"--sort", "up"}, exitUsage, "--sort takes desc"},
		"--name of none":   {survey, []string{"--name", "team=Team"}, exitUsage, "--name names `team`"},
	} {
		if r := csvIn(c.csv, append([]string{"--type", "likert"}, c.args...)...); r.code != c.code || r.stdout != "" || !strings.Contains(r.stderr, c.want) {
			t.Errorf("%s: %+v\nwant %d and stderr holding %q", name, r, c.code, c.want)
		}
	}
}

// A line whose numbers lie far from 0 is drawn on an axis about them
// (t162): from 0, a third of the plot or more lay empty under it. Bars,
// stacked areas, a line that reaches toward 0, and --from-zero keep 0.
func TestCSVDrawsALineFarFromZeroAboutItsNumbers(t *testing.T) {
	const spend = "m,spend,plan\n2026-01,$48200,$55000\n2026-02,$71400,$55000\n2026-03,$50200,$56000\n"
	scaled := func(r result) bool {
		return path(t, chartOf(optionOf(t, r)), "yAxis").(map[string]any)["scale"] == true
	}
	r := csvIn(spend)
	if !scaled(r) || !strings.Contains(r.stderr, "chartshot csv: the y axis runs about the numbers, $48,200 to $71,400, not from 0, where a third of the plot or more lay empty under the line: --from-zero draws it from 0\n") {
		t.Errorf("a line: %s\n%s", jsonOf(path(t, optionOf(t, r), "yAxis")), r.stderr)
	}
	for name, c := range map[string]struct {
		csv  string
		args []string
	}{
		"--from-zero":         {spend, []string{"--from-zero"}},
		"bars":                {spend, []string{"--type", "bar"}},
		"stacked areas":       {spend, []string{"--type", "line-stacked"}},
		"under a third":       {"m,n\n2026-01,10\n2026-02,31\n", nil},
		"either side of 0":    {"m,n\n2026-01,-50\n2026-02,60\n", nil},
		"flat":                {"m,n\n2026-01,50\n2026-02,50\n", nil},
		"--same-scale panels": {spend, []string{"--split", "--same-scale"}},
	} {
		r := csvIn(c.csv, c.args...)
		y := path(t, chartOf(optionOf(t, r)), "yAxis")
		if strings.Contains(jsonOf(y), `"scale"`) || strings.Contains(r.stderr, "not from 0") {
			t.Errorf("%s: %s\n%s", name, jsonOf(y), r.stderr)
		}
	}
	// Under 0 all, as far from it: about them too.
	if r := csvIn("m,n\n2026-01,-50\n2026-02,-60\n"); !scaled(r) {
		t.Errorf("under 0: %s", r.stdout)
	}
	// --split's panels each by its own numbers.
	r = csvIn("m,a,b\n2026-01,50,1\n2026-02,60,9\n", "--split")
	if got := jsonOf(path(t, chartOf(optionOf(t, r)), "yAxis")); got != `[{"gridIndex":0,"name":"a","nameTextStyle":{"align":"left"},"scale":true,"type":"value"},{"gridIndex":1,"name":"b","nameTextStyle":{"align":"left"},"type":"value"}]` ||
		!strings.Contains(r.stderr, "chartshot csv: the y axis of a runs about its numbers, not from 0: --from-zero draws it from 0\n") {
		t.Errorf("--split: %s\n%s", got, r.stderr)
	}
	if r := csvIn(spend, "--type", "bar", "--from-zero"); r.code != exitUsage || !strings.Contains(r.stderr, "--from-zero keeps a line's y axis at 0, and is not --type bar's") {
		t.Errorf("bars --from-zero: %+v", r)
	}
	if r := csvIn(spend, "-y", "spend", "--limit", "plan", "--from-zero"); r.code != exitUsage || !strings.Contains(r.stderr, "--target and --limit draw bars, which start there") {
		t.Errorf("--limit --from-zero: %+v", r)
	}
}

// --by draws one question's answers by group (t156): a bar a group, in
// the order they are met, each the shares of its own answers and named
// with how many; the question is the title.
func TestCSVDrawsAQuestionByGroupAsALikertChart(t *testing.T) {
	const survey = "id,team,years,Docs,Setup\n" +
		"1,A,1,Agree,Agree\n2,B,7,Disagree,Agree\n3,A,2,Agree,\n4,B,9,Agree,Agree\n5,,4,Agree,Agree\n" +
		"6,C,12,Strongly agree,Agree\n7,A,0,,Agree\n8,B,8,Disagree,Agree\n"
	r := csvIn(survey, "--type", "likert", "-y", "Docs", "--by", "team")
	o := optionOf(t, r)
	if got := jsonOf(path(t, o, "yAxis", "data")) + jsonOf(path(t, o, "title", "text")); got != `["A (n=2)","B (n=3)","C (n=1)"]"Docs"` {
		t.Errorf("groups and title: %s", got)
	}
	// B: 2 of its 3 against, 67%; A: none, its 0 unlabelled.
	if got := jsonOf(path(t, o, "series", 0, "data")); got != `[{"label":{"show":false},"value":0},{"label":{"formatter":"67%"},"value":-67},{"label":{"show":false},"value":0}]` {
		t.Errorf("against: %s", got)
	}
	for _, want := range []string{
		"chartshot csv: likert of Docs by team, 3 groups (A (n=2), B (n=3) and C (n=1)), each a bar of the shares of its own answers, Disagree to Strongly agree, 8 rows\n",
		"chartshot csv: left out 1 row with nothing in team\n",
		"chartshot csv: Docs has no answer on 1 row: each group's shares are of its rows that have one\n",
		"chartshot csv: A's bar is of 2 answers, so each is 50% of it\n",
		"chartshot csv: C's bar is of 1 answer, so each is 100% of it\n",
	} {
		if !strings.Contains(r.stderr, want) {
			t.Errorf("stderr %q\nwant %q", r.stderr, want)
		}
	}
	// --title wins; --ranges puts a column of numbers into ranges, which
	// come in their order.
	o = optionOf(t, csvIn(survey, "--type", "likert", "-y", "Docs", "--by", "years", "--ranges", "3,6", "--title", "Docs, by years"))
	if got := jsonOf(path(t, o, "yAxis", "data")) + jsonOf(path(t, o, "title", "text")); got != `["0–2 (n=2)","3–5 (n=1)","6+ (n=4)"]"Docs, by years"` {
		t.Errorf("ranges: %s", got)
	}
	for name, c := range map[string]struct {
		args []string
		want string
	}{
		"two questions":     {[]string{"--by", "team"}, "--by draws one question's answers by group, and 2 are to be drawn (Docs and Setup): -y names one"},
		"by the question":   {[]string{"-y", "Docs", "--by", "Docs"}, "--by names Docs, which is the question"},
		"by no column":      {[]string{"-y", "Docs", "--by", "tema"}, "--by names `tema`"},
		"--ranges, no --by": {[]string{"-y", "Docs", "--ranges", "3"}, "--ranges puts the numbers of --by's column into ranges, for a Likert chart's groups: give --by too"},
		"--ranges of names": {[]string{"-y", "Docs", "--by", "team", "--ranges", "3"}, "--ranges puts numbers into ranges"},
	} {
		if r := csvIn(survey, append([]string{"--type", "likert"}, c.args...)...); r.code == exitOK || r.stdout != "" || !strings.Contains(r.stderr, c.want) {
			t.Errorf("%s: %+v\nwant stderr holding %q", name, r, c.want)
		}
	}
}

// --highlight (t139): the series, or the bars and slices of one series,
// it names in colour, and the rest in a grey seen half through, which
// falls back on a white page and a dark one. Those named are given no
// colour, so they take the theme's palette, lifted on a dark one (t164).
func TestCSVHighlightGreysTheRest(t *testing.T) {
	o := optionOf(t, csvIn(signupsCSV, "--highlight", "pro"))
	if o["color"] != nil || path(t, o, "series", 0, "itemStyle", "color") != fadedColour ||
		jsonOf(path(t, o, "series", 1, "itemStyle")) != "null" || path(t, o, "series", 2, "itemStyle", "color") != fadedColour {
		t.Errorf("a series: %s", jsonOf(o))
	}
	// Bars of one series: by their names along x, in any case; the
	// series' colour written, the theme's first as it would be unwritten,
	// so that it stays one colour in panels' figure (t286).
	o = optionOf(t, csvIn(signupsCSV, "-y", "free", "--type", "bar", "--highlight", "feb,MAR"))
	if jsonOf(path(t, o, "series", 0, "itemStyle")) != `{"borderRadius":[4,4,0,0],"color":"palette(0)"}` ||
		jsonOf(path(t, o, "series", 0, "data")) != `[{"itemStyle":{"color":"rgba(96,104,118,0.72)"},"value":1210},1342,1503]` {
		t.Errorf("bars: %s", jsonOf(path(t, o, "series", 0)))
	}
	// A pie's slices named take the series' colour, as one bar does.
	o = optionOf(t, csvIn("plan,users\nFree,482\nPro,121\nTeam,39\n", "--type", "pie", "--highlight", "Pro"))
	if o["color"] != nil || path(t, o, "series", 0, "colorBy") != "series" ||
		jsonOf(path(t, o, "series", 0, "data")) != `[{"itemStyle":{"color":"rgba(96,104,118,0.72)"},"name":"Free","value":482},{"name":"Pro","value":121},`+
			`{"itemStyle":{"color":"rgba(96,104,118,0.72)"},"name":"Team","value":39}]` {
		t.Errorf("a pie: %s", jsonOf(o))
	}
	// A sankey: the name, and the flows into and out of it.
	o = optionOf(t, csvIn("from,to,n\nweb,gateway,10\ngateway,checkout,4\ngateway,search,6\ncheckout,billing,3\n", "--type", "sankey", "--highlight", "checkout"))
	if jsonOf(path(t, o, "color")) != `["rgba(96,104,118,0.72)"]` || jsonOf(path(t, o, "series", 0, "data", 2, "itemStyle")) != `{"color":"palette(0)"}` ||
		path(t, o, "series", 0, "links", 0, "lineStyle") != nil || jsonOf(path(t, o, "series", 0, "links", 1, "lineStyle")) != `{"color":"palette(0)"}` ||
		jsonOf(path(t, o, "series", 0, "links", 2, "lineStyle")) != `{"color":"palette(0)"}` || path(t, o, "series", 0, "links", 3, "lineStyle") != nil {
		t.Errorf("a sankey: %s", jsonOf(o))
	}

	for name, c := range map[string]struct {
		csv  string
		args []string
		want string
	}{
		"no such name":   {signupsCSV, []string{"--highlight", "prp"}, "--highlight names `prp`, and no series drawn or name along x is called that; did you mean `pro`?"},
		"several series": {signupsCSV, []string{"--type", "bar", "--highlight", "Feb"}, "--highlight names Feb along x, which picks out a bar where one series is drawn, and 3 are: it names a series, free, pro and team"},
		"a line's point": {signupsCSV, []string{"-y", "free", "--type", "line", "--highlight", "Feb"}, "a line's points are not picked out one by one"},
		"every series":   {signupsCSV, []string{"-y", "free", "--type", "bar", "--highlight", "free"}, "--highlight names every series drawn (free), and greys the rest, of which there are none: it names a bar by its name along x"},
		"--target":       {signupsCSV, []string{"-y", "free", "--target", "1300", "--highlight", "Feb"}, "both colour the bars: give one"},
		"a survey":       {"id,q\n1,Agree\n", []string{"--type", "likert", "--highlight", "q"}, "in its scale's colours"},
		"a flow":         {"a,b,n\nx,y,1\n", []string{"--type", "sankey", "--highlight", "z"}, "--highlight names `z`, and no name in the flows is called that"},
	} {
		if r := csvIn(c.csv, c.args...); r.code != exitUsage || r.stdout != "" || !strings.Contains(r.stderr, c.want) {
			t.Errorf("%s: %+v\nwant stderr holding %q", name, r, c.want)
		}
	}
}

// --highlight in panels (t286): with --split, a series named is its
// panel in colour and the others grey, and a name along x is its bar in
// every panel, in one colour; in a long table's panels, a measure is in
// colour in every panel, and a name of --by's is its panel. Charts that
// each pick out a name, put in one figure by panels, keep it in one
// colour: the figure gave one service three.
func TestCSVHighlightInPanels(t *testing.T) {
	series := func(o map[string]any) []string {
		var colours []string
		for _, s := range path(t, o, "option", "series").([]any) {
			colours = append(colours, jsonOf(s.(map[string]any)["itemStyle"]))
		}
		return colours
	}
	grey := `{"color":"` + fadedColour + `"}`
	if got := series(optionOf(t, csvIn(signupsCSV, "--split", "--highlight", "pro"))); !slices.Equal(got, []string{grey, "null", grey}) {
		t.Errorf("a series: %q", got)
	}
	o := optionOf(t, csvIn(signupsCSV, "--split", "--type", "bar", "--highlight", "Feb"))
	lit := `{"borderRadius":[4,4,0,0],"color":"palette(0)"}`
	if got := series(o); !slices.Equal(got, []string{lit, lit, lit}) {
		t.Errorf("a name along x: %q", got)
	}
	for n := range 3 {
		if data := jsonOf(path(t, o, "option", "series", n, "data")); !strings.Contains(data, `{"itemStyle":{"color":"`+fadedColour+`"},"value":`) || strings.Count(data, fadedColour) != 2 {
			t.Errorf("panel %d: %s", n, data)
		}
	}
	const long = "day,service,requests,errors\n2026-01-01,checkout,100,3\n2026-01-01,search,300,1\n2026-01-02,checkout,120,5\n2026-01-02,search,280,2\n"
	for highlight, want := range map[string][]string{
		"errors":   {grey, "null", grey, "null"},
		"checkout": {"null", "null", grey, grey},
	} {
		if got := series(optionOf(t, csvIn(long, "--by", "service", "-y", "requests,errors", "--highlight", highlight))); !slices.Equal(got, want) {
			t.Errorf("--by, --highlight %s: %q", highlight, got)
		}
	}
	if r := csvIn(long, "--by", "service", "-y", "requests,errors", "--highlight", "nope"); r.code != exitUsage ||
		!strings.Contains(r.stderr, "\nthe series are requests and errors, in a panel for each of checkout and search; the names along x") {
		t.Errorf("--by, no such name: %+v", r)
	}

	dir := t.TempDir()
	var files []string
	for _, y := range []string{"free", "pro", "team"} {
		files = append(files, filepath.Join(dir, y+".json"))
		if err := os.WriteFile(files[len(files)-1], []byte(csvIn(signupsCSV, "-y", y, "--type", "bar", "--highlight", "Feb").stdout), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	r := chartshot(append([]string{"panels", "--across", "3"}, files...)...)
	if r.code != exitOK {
		t.Fatalf("panels: %+v", r)
	}
	for n := range 3 {
		if got := jsonOf(path(t, optionOf(t, r), "option", "series", n, "itemStyle", "color")); got != `"palette(0)"` {
			t.Errorf("panels' series %d: %s", n, got)
		}
	}
}

// --labels (t139): a bar's number on it and a line's last at its end,
// grouped by threes as the file writes them, where the server's {c}
// prints 48200; and on a chart against a target, how far each miss is.
// A chart's labels are of one precision, four figures of its largest
// number, where its cells have more: 1,234.5678, 987.12345 and 456.7
// were each written to every digit (t297). Never under two places where
// the cells have them, and a place more while two read alike.
func TestCSVLabelsAreOfOnePrecision(t *testing.T) {
	labels := func(csv string) string {
		t.Helper()
		var out []string
		s := path(t, optionOf(t, csvIn(csv, "--labels")), "series", 0).(map[string]any)
		// The series' format where it has one (t516), a bar's own text
		// where it has, and else the number as {c} prints it.
		format, _ := s["label"].(map[string]any)["formatter"].(string)
		for _, d := range s["data"].([]any) {
			switch o, ok := d.(map[string]any); {
			case ok:
				out = append(out, o["label"].(map[string]any)["formatter"].(string))
			case format != "":
				out = append(out, templateText(format, d.(float64)))
			default:
				out = append(out, jsonOf(d))
			}
		}
		return strings.Join(out, " ")
	}
	for csv, want := range map[string]string{
		"k,v\nA,1234.5678\nB,987.12345\nC,456.7\n": "1,234.57 987.12 456.70",
		"k,v\nA,0.012345\nB,0.0456\n":              "0.01235 0.04560",
		"k,v\nA,12.3456\nB,9.87654\nC,4.5\n":       "12.35 9.88 4.50",
		// As the file has them: apart only to every place, and few.
		"k,up\nA,99.999\nB,99.995\nC,99.9\n": "99.999 99.995 99.9",
		"k,v\nA,1.5\nB,2\nC,3.25\n":          "1.5 2 3.25",
		"k,v\nA,156733.16\nB,98000\n":        "156,733.16 98,000",
	} {
		if got := labels(csv); got != want {
			t.Errorf("%q: %s, want %s", csv, got, want)
		}
	}
}

func TestCSVLabelsWriteTheNumbersAsTheFileDoes(t *testing.T) {
	o := optionOf(t, csvIn(signupsCSV, "-y", "free", "--type", "bar", "--labels"))
	// Once for the series, as a format that groups them (t516).
	if jsonOf(path(t, o, "series", 0, "label")) != `{"formatter":"{c:,.0f}","position":"top","show":true}` ||
		jsonOf(path(t, o, "series", 0, "data", 0)) != `1210` || templateText("{c:,.0f}", 1210) != "1,210" {
		t.Errorf("grouped: %s", jsonOf(path(t, o, "series", 0)))
	}
	// Written as {c} prints them, once for the series, in the unit.
	o = optionOf(t, csvIn("m,ms\nJan,31\nFeb,48.5\n", "--type", "bar", "--labels", "--unit", "ms"))
	if jsonOf(path(t, o, "series", 0, "label")) != `{"formatter":"{c} ms","position":"top","show":true}` || jsonOf(path(t, o, "series", 0, "data")) != `[31,48.5]` {
		t.Errorf("as {c}: %s", jsonOf(path(t, o, "series", 0)))
	}
	o = optionOf(t, csvIn("Monat;Umsatz\nJan;1.234,5 €\nFeb;980 €\n", "--type", "bar", "--labels"))
	if got := jsonOf(path(t, o, "series", 0, "data")); got != `[{"label":{"formatter":"1.234,5 €"},"value":1234.5},{"label":{"formatter":"980 €"},"value":980}]` {
		t.Errorf("a decimal comma: %s", got)
	}
	if got := path(t, optionOf(t, csvIn(signupsCSV, "--type", "stacked-bars", "--labels")), "series", 1, "label", "position"); got != "inside" {
		t.Errorf("stacked: %v", got)
	}
	// A line's last number, with room for it right of the plot.
	o = optionOf(t, csvIn(signupsCSV, "--labels"))
	if jsonOf(path(t, o, "series", 0, "endLabel")) != `{"formatter":"1,503","show":true}` || path(t, o, "grid", "right") != 7.0*5+12 {
		t.Errorf("a line: %s", jsonOf(o))
	}
	o = optionOf(t, csvIn("plan,users\nFree,48200\nPro,12100\n", "--type", "pie", "--labels"))
	if got := path(t, o, "series", 0, "data", 0, "label", "formatter"); got != "Free  48,200  {d}%" {
		t.Errorf("a pie: %v", got)
	}

	// Against a limit, each miss says its number and how far over it is,
	// in its unit and as the file writes its numbers; the rest say
	// nothing. A miss said how far alone, and not where it was (t384).
	const spend = "Monat;Ausgaben;Plan\n2026-01;48.200 €;55.000 €\n2026-02;57.300 €;55.000 €\n"
	o = optionOf(t, csvIn(spend, "--limit", "Plan", "--labels"))
	if got := jsonOf(path(t, o, "series", 0, "data")); got != `[48200,{"itemStyle":{"color":"#d8312e"},"label":{"formatter":"57.300 € (+2.300 €)","position":"top","show":true},"value":57300}]` {
		t.Errorf("over a limit: %s", got)
	}
	o = optionOf(t, csvIn("service,uptime\ngateway,99.99\ncheckout,99.21\n", "--target", "99.9", "--labels", "--type", "bar-horizontal"))
	if got := jsonOf(path(t, o, "series", 0, "data", 1, "label")); got != `{"formatter":"99.21 (-0.69)","position":"right","show":true}` {
		t.Errorf("under a target: %s", got)
	}

	for name, c := range map[string]struct {
		csv  string
		args []string
		want string
	}{
		"a sankey":  {"a,b,n\nx,y,1\n", []string{"--type", "sankey", "--labels"}, "a sankey's names carry their amounts already: leave out --labels"},
		"a scatter": {"a,b\n1,2\n", []string{"--type", "scatter", "--labels"}, "a scatter's points have no room for theirs"},
		"a survey":  {"id,q\n1,Agree\n", []string{"--type", "likert", "--labels"}, "--type likert counts each question's answers itself"},
	} {
		if r := csvIn(c.csv, c.args...); r.code != exitUsage || r.stdout != "" || !strings.Contains(r.stderr, c.want) {
			t.Errorf("%s: %+v\nwant stderr holding %q", name, r, c.want)
		}
	}
}

// --labels all (t150): every point's number, a line's too, the first
// written rightward from its point and the last leftward to it, so
// neither runs off the plot; against a target, those that hold too, and
// a miss its number and how far. Past 24 points along a line, refused.
func TestCSVLabelsAllWritesEveryPoint(t *testing.T) {
	o := optionOf(t, csvIn(signupsCSV, "-y", "free", "--labels", "all"))
	s := path(t, o, "series", 0).(map[string]any)
	if s["endLabel"] != nil || jsonOf(s["label"]) != `{"formatter":"{c:,.0f}","position":"top","show":true}` || path(t, o, "grid", "right") == 7.0*5+12 {
		t.Errorf("a line: %s", jsonOf(o))
	}
	if got := jsonOf(s["data"]); got != `[{"label":{"align":"left"},"value":1210},1342,{"label":{"align":"right"},"value":1503}]` {
		t.Errorf("a line's points: %s", got)
	}
	// Written as {c} prints them, the ends alone are objects.
	if got := jsonOf(path(t, optionOf(t, csvIn("m,n\nA,1\nB,2\nC,3\n", "--type", "line", "--labels=all")), "series", 0, "data")); got != `[{"label":{"align":"left"},"value":1},2,{"label":{"align":"right"},"value":3}]` {
		t.Errorf("as {c}: %s", got)
	}
	// Bars wrote every number already.
	if a, b := csvIn(signupsCSV, "--type", "bar", "--labels"), csvIn(signupsCSV, "--type", "bar", "--labels", "all"); a.stdout != b.stdout {
		t.Errorf("bars:\n%s\n%s", a.stdout, b.stdout)
	}
	o = optionOf(t, csvIn("service,uptime\ngateway,99.99\ncheckout,99.21\n", "--target", "99.9", "--labels", "all"))
	if got := jsonOf(path(t, o, "series", 0, "data")); got != `[{"label":{"formatter":"99.99","position":"top","show":true},"value":99.99},`+
		`{"itemStyle":{"color":"#d8312e"},"label":{"formatter":"99.21 (-0.69)","position":"top","show":true},"value":99.21}]` {
		t.Errorf("a target: %s", got)
	}

	var long strings.Builder
	long.WriteString("hour,ms\n")
	for h := range 25 {
		fmt.Fprintf(&long, "2026-11-30T%02d:00,%d\n", h%24, h)
	}
	if r := csvIn(strings.Replace(long.String(), "2026-11-30T00:00,24", "2026-12-01T00:00,24", 1), "--labels", "all"); r.code != exitUsage ||
		!strings.Contains(r.stderr, "--labels all writes a number at every point, and there are 25 along x, past the 24 that have room: --labels alone writes each line's last") {
		t.Errorf("25 points: %+v", r)
	}
	if r := csvIn(signupsCSV, "--labels", "some"); r.code != exitUsage || !strings.Contains(r.stderr, "reads one CSV a call, and was given 2: - some") {
		t.Errorf("--labels some: %+v", r)
	}
	if r := csvIn(signupsCSV, "--labels=some"); r.code != exitUsage || !strings.Contains(r.stderr, "option `--labels` does not take \"some\": want all, or nothing after it") {
		t.Errorf("--labels=some: %+v", r)
	}
}

func TestGroupedByThreesKeepsItsSignApart(t *testing.T) {
	for _, c := range []struct {
		v      float64
		places int
		mark   rune
		want   string
	}{
		{-500, 0, '.', "-500"},
		{-1234.5, 1, ',', "-1.234,5"},
		{1234567, 0, '.', "1,234,567"},
		{-0.25, 2, '.', "-0.25"},
	} {
		if got := grouped3(c.v, c.places, c.mark); got != c.want {
			t.Errorf("grouped3(%v, %d, %q) = %q, want %q", c.v, c.places, c.mark, got, c.want)
		}
	}
}

// --unit (t139): the numbers' unit, where the file's cells carry none
// (p95_ms), on the axis, each panel's, the labels and a sankey's names.
func TestCSVUnitSaysWhatTheNumbersAreIn(t *testing.T) {
	// --unit € is before the number on an English axis as € in the file
	// is (t183); a template, {value}k, is kept as typed.
	for unit, want := range map[string]string{"ms": "{value} ms", "%": "{value}%", "$": "${value}", "US$": "US${value}", "{value}k": "{value}k", "€": "€{value}", "{value} €": "{value} €"} {
		o := optionOf(t, csvIn("hour,p95_ms\n01:00,83\n02:00,80\n", "--unit", unit))
		if got := path(t, o, "yAxis", "axisLabel", "formatter"); got != want {
			t.Errorf("--unit %s: %v, want %s", unit, got, want)
		}
	}
	// It wins over the file's own, and says nothing of units unlike.
	r := csvIn("m,a,b\nJan,$1,2%\n", "--unit", "pt")
	if got := path(t, optionOf(t, r), "yAxis", "axisLabel", "formatter"); got != "{value} pt" || strings.Contains(r.stderr, "on one axis") {
		t.Errorf("over the file's: %v; %q", got, r.stderr)
	}
	o := chartOf(optionOf(t, csvIn(signupsCSV, "--split", "--unit", "users")))
	if path(t, o, "yAxis", 2, "axisLabel", "formatter") != "{value} users" {
		t.Errorf("each panel: %s", jsonOf(path(t, o, "yAxis")))
	}
	o = optionOf(t, csvIn("from,to,n\nweb,api,2840000\n", "--type", "sankey", "--unit", "req"))
	if got := path(t, o, "series", 0, "data", 0, "label", "formatter"); got != "web  2,840,000 req" {
		t.Errorf("a sankey: %v", got)
	}
	if r := csvIn("m,a,b\nJan,1,2\n", "--ratio", "a/b", "--unit", "ms"); r.code != exitUsage || !strings.Contains(r.stderr, "--ratio draws percents") {
		t.Errorf("with --ratio: %+v", r)
	}
}

// --slide (t139): the text a third larger, for a chart drawn 800 pixels
// wide, and what is under the title moved down as far as it grows. The
// file carries that size beside the option (t136).
func TestCSVSlideMakesTheTextLarger(t *testing.T) {
	r := csvIn(signupsCSV, "--title", "Signups", "--subtitle", "a month", "--slide")
	body := optionOf(t, r)
	if body["width"] != 800.0 || body["height"] != 450.0 || len(body) != 3 {
		t.Errorf("body: %s", jsonOf(body))
	}
	o := chartOf(body)
	if jsonOf(path(t, o, "title")) != `{"left":16,"subtext":"a month","subtextStyle":{"fontSize":15},"text":"Signups","textStyle":{"fontSize":24},"top":12}` ||
		jsonOf(path(t, o, "legend", "textStyle")) != `{"fontSize":15}` || path(t, o, "xAxis", "axisLabel", "fontSize") != 16.0 ||
		path(t, o, "yAxis", "axisLabel", "fontSize") != 16.0 || path(t, o, "series", 0, "lineStyle", "width") != 4.0 {
		t.Errorf("larger: %s", jsonOf(o))
	}
	// 52 under a title, and 18 for the line under it; 12 more for both.
	if got := path(t, o, "grid", "top"); got != 52.0+18+12 {
		t.Errorf("grid top %v", got)
	}
	if !strings.Contains(r.stderr, "chartshot csv: its text is for a slide, and the file carries the size it is laid out for, 800 by 450: --dpr 2, here or on render, for a PNG 1600 pixels wide\n") {
		t.Errorf("stderr: %q", r.stderr)
	}
	// -w or -h given, the file carries those.
	if body := optionOf(t, csvIn(signupsCSV, "--slide", "-w", "960")); body["width"] != 960.0 || body["height"] != nil {
		t.Errorf("-w: %s", jsonOf(body))
	}
	// Panels on a slide are side by side, in its 800 by 450 (t179): a
	// stack of three asked 700 high (t174), which is no slide's shape.
	// The first one's left edge holds labels a third wider, and those
	// between are placed for them; each top is the title's room.
	plain := chartOf(optionOf(t, csvIn(signupsCSV, "--split")))
	r = csvIn(signupsCSV, "--split", "--slide")
	body = optionOf(t, r)
	o = chartOf(body)
	left, was := path(t, o, "grid", 0, "left").(float64), path(t, plain, "grid", 0, "left").(float64)
	middle, _ := path(t, o, "grid", 1, "left").(string)
	if left != 16+float64(int(was-16)*4/3) || !strings.HasSuffix(middle, "%") ||
		path(t, o, "grid", 1, "top") != path(t, o, "grid", 0, "top") || path(t, o, "grid", 2, "top") != path(t, o, "grid", 0, "top") ||
		body["width"] != 800.0 || body["height"] != 450.0 || strings.Contains(r.stderr, "3 panels") ||
		!strings.Contains(r.stderr, "a panel each, side by side), ") ||
		!strings.Contains(r.stderr, "chartshot csv: its text is for a slide, and the file carries the size it is laid out for, 800 by 450: --dpr") {
		t.Errorf("panels: left %v from %v, then %q; %s; %q", left, was, middle, jsonOf(body), r.stderr)
	}
	// The second begins past the first's end by as much room as the
	// first's labels have, a third wider: 24 pixels, and its labels.
	share := func(v any) float64 {
		s, _ := strconv.ParseFloat(strings.TrimSuffix(v.(string), "%"), 64)
		return s * 8
	}
	if gap := share(path(t, o, "grid", 1, "left")) - (800 - share(path(t, o, "grid", 0, "right"))); gap < 24+(left-16)-1 {
		t.Errorf("panels: %v between the first and the second, past %v for labels", gap, left-16)
	}
	// -h given, the file carries it, and the notes say what is still to
	// give: -h short of the panels' 700 is said to crowd them (t174).
	r = csvIn(signupsCSV, "--split", "--slide", "-h", "900")
	if body := optionOf(t, r); body["height"] != 900.0 || body["width"] != nil || strings.Contains(r.stderr, "3 panels") ||
		!strings.Contains(r.stderr, "chartshot csv: its text is for a slide: render it -w 800: --dpr") {
		t.Errorf("panels, -h 900: %s; %q", jsonOf(body), r.stderr)
	}
	// 800 by 450 given: side by side, where they crowded in a stack.
	r = csvIn(signupsCSV, "--split", "--slide", "-w", "800", "-h", "450")
	if body := optionOf(t, r); body["height"] != 450.0 || body["width"] != 800.0 || strings.Contains(r.stderr, "3 panels") ||
		!strings.Contains(r.stderr, "side by side") || !strings.Contains(r.stderr, "chartshot csv: its text is for a slide, laid out for 800 by 450\n") {
		t.Errorf("panels, 800 by 450: %s; %q", jsonOf(body), r.stderr)
	}
	// Laid out for -w and -h, and said so: it said 800 by 450 of a file
	// that carries 640 by 540 (t317).
	if r := csvIn(signupsCSV, "--slide", "-w", "640", "-h", "540"); !strings.Contains(r.stderr, "chartshot csv: its text is for a slide, laid out for 640 by 540\n") {
		t.Errorf("640 by 540: %q", r.stderr)
	}
	if r := csvIn(signupsCSV, "--split", "-h", "700"); strings.Contains(r.stderr, "3 panels") || strings.Contains(r.stderr, "side by side") {
		t.Errorf("panels, -h 700: %q", r.stderr)
	}
	// Narrower than a slide's shape: a stack, and the width that lays
	// them side by side. -h alone is the server's 600 wide.
	if r := csvIn(signupsCSV, "--split", "-w", "400", "-h", "450"); !strings.Contains(r.stderr,
		"chartshot csv: 3 panels: -h 450 is short of the 700 they need, and their labels crowd: -h 700 or taller gives room in each; or side by side: -w 800 -h 450\n") {
		t.Errorf("panels, 400 by 450: %q", r.stderr)
	}
	if r := csvIn(signupsCSV, "--split", "-h", "450"); !strings.Contains(r.stderr, "side by side") || strings.Contains(r.stderr, "3 panels") {
		t.Errorf("panels, -h 450: %q", r.stderr)
	}
	// Two titled panels need 502 and are laid out for 550, the next
	// fifty: -h 540 has room and was called short of the 550 (t246).
	two := "month,Berlin,Lyon\nJan,10,2000\nFeb,12,2100\nMar,9,1900\n"
	if r := csvIn(two, "--split", "--title", "Two offices", "--subtitle", "by month", "-h", "540"); strings.Contains(r.stderr, "2 panels") {
		t.Errorf("two panels, -h 540: %q", r.stderr)
	}
	if r := csvIn(two, "--split", "--title", "Two offices", "--subtitle", "by month", "-h", "500"); !strings.Contains(r.stderr,
		"chartshot csv: 2 panels: -h 500 is short of the 550 they need, and their labels crowd: -h 550 or taller gives room in each") {
		t.Errorf("two panels, -h 500: %q", r.stderr)
	}
	// Questions more than a slide's 450 has room for: their height too.
	many := "id,q1,q2,q3,q4,q5,q6,q7\n1,Agree,Agree,Agree,Agree,Agree,Agree,Agree\n2,Disagree,Disagree,Disagree,Disagree,Disagree,Disagree,Disagree\n"
	r = csvIn(many, "--type", "likert", "--slide")
	if body := optionOf(t, r); body["width"] != 800.0 || body["height"] != 514.0 ||
		!strings.Contains(r.stderr, "chartshot csv: 7 questions: laid out 514 high, for room for each bar\n") ||
		!strings.Contains(r.stderr, "800 by 514") {
		t.Errorf("seven questions: %s; %q", jsonOf(body), r.stderr)
	}
	o = chartOf(optionOf(t, csvIn("id,q\n1,Agree\n2,Disagree\n", "--type", "likert", "--slide")))
	if path(t, o, "series", 0, "barWidth") != 40.0 || path(t, o, "yAxis", "axisLabel", "fontSize") != 16.0 || path(t, o, "legend", "textStyle", "fontSize") != 15.0 {
		t.Errorf("a survey: %s", jsonOf(o))
	}
	o = chartOf(optionOf(t, csvIn("from,to,n\nweb,api,2\n", "--type", "sankey", "--slide")))
	if path(t, o, "series", 0, "label", "fontSize") != 15.0 {
		t.Errorf("a sankey: %s", jsonOf(o))
	}
	o = chartOf(optionOf(t, csvIn(signupsCSV, "-y", "free", "--type", "bar", "--labels", "--slide")))
	if path(t, o, "series", 0, "label", "fontSize") != 15.0 || path(t, o, "series", 0, "barMaxWidth") != 53.0 {
		t.Errorf("labels: %s", jsonOf(path(t, o, "series", 0)))
	}
}

// --dpr (t155): the pixel ratio the file carries beside the option, as
// -w and -h are, so render and url need none of them; --slide's note
// names it where the file carries none, and says the one it carries.
func TestCSVCarriesThePixelRatio(t *testing.T) {
	if body := optionOf(t, csvIn(signupsCSV, "--dpr", "2")); body["pixelRatio"] != 2.0 || len(body) != 2 {
		t.Errorf("--dpr 2: %s", jsonOf(body))
	}
	if body := optionOf(t, csvIn(signupsCSV, "--pixel-ratio", "1.5", "-w", "640")); body["pixelRatio"] != 1.5 || body["width"] != 640.0 {
		t.Errorf("--pixel-ratio 1.5: %s", jsonOf(body))
	}
	r := csvIn(signupsCSV, "--slide", "--dpr", "2")
	if body := optionOf(t, r); body["width"] != 800.0 || body["height"] != 450.0 || body["pixelRatio"] != 2.0 || len(body) != 4 {
		t.Errorf("--slide --dpr 2: %s", jsonOf(body))
	}
	if !strings.Contains(r.stderr, "chartshot csv: its text is for a slide, and the file carries the size it is laid out for, 800 by 450, at a pixel ratio of 2\n") {
		t.Errorf("--slide --dpr 2: %q", r.stderr)
	}
	if r := csvIn(signupsCSV, "--split", "--slide", "--dpr", "2"); strings.Contains(r.stderr, "--dpr 2") ||
		!strings.Contains(r.stderr, "chartshot csv: its text is for a slide, and the file carries the size it is laid out for, 800 by 450, at a pixel ratio of 2\n") {
		t.Errorf("panels: %q", r.stderr)
	}
	if r := csvIn(signupsCSV, "--split", "--slide", "-h", "700"); !strings.Contains(r.stderr, "chartshot csv: its text is for a slide: render it -w 800: --dpr 2, here or on render, for a PNG 1600 pixels wide\n") {
		t.Errorf("panels, -h, no ratio: %q", r.stderr)
	}
	if r := csvIn(signupsCSV, "--dpr", "two"); r.code != exitUsage || r.stdout != "" {
		t.Errorf("--dpr two: %+v", r)
	}
	// Last month's file keeps its ratio, but for the one csv is given.
	t.Chdir(t.TempDir())
	if err := os.WriteFile("march.json", []byte(csvIn(signupsCSV, "--dpr", "3").stdout), 0o600); err != nil {
		t.Fatal(err)
	}
	if body := optionOf(t, csvIn(signupsCSV, "--over", "march.json")); body["pixelRatio"] != 3.0 {
		t.Errorf("--over a body: %s", jsonOf(body))
	}
	if body := optionOf(t, csvIn(signupsCSV, "--over", "march.json", "--dpr", "2")); body["pixelRatio"] != 2.0 {
		t.Errorf("--over a body, --dpr 2: %s", jsonOf(body))
	}
}

// --over (t132): an option of one's own laid over csv's, so what was
// typed into it by hand is kept when csv draws next month's file: its
// keys merged, its series by name, and the numbers csv's.
// --over on the data a file was drawn from draws the file again (t193):
// its title and the line under it are csv's to lay the chart out for,
// so the year along x is not named where they say it, --subtitle has a
// title to go under, and the names kept are said as the file has them.
func TestCSVOverOnTheSameDataDrawsTheSavedChart(t *testing.T) {
	const weeks = "week,linux,macos\n2026-01-05,10,7\n2026-01-12,12,8\n2026-01-19,15,9\n2026-02-02,14,11\n"
	saved := filepath.Join(t.TempDir(), "saved.json")
	keep := func(r result) {
		t.Helper()
		if err := os.WriteFile(saved, []byte(r.stdout), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	first := csvIn(weeks, "--title", "Downloads", "--subtitle", "January to February 2026", "--name", "linux=Linux,macos=macOS")
	keep(first)
	again := csvIn(weeks, "--over", saved)
	if a, b := jsonOf(optionOf(t, first)), jsonOf(optionOf(t, again)); a != b {
		t.Errorf("drawn again:\n%s\nwas\n%s", b, a)
	}
	if path(t, optionOf(t, again), "xAxis").(map[string]any)["name"] != nil {
		t.Errorf("a year named: %s", jsonOf(path(t, optionOf(t, again), "xAxis")))
	}
	for _, want := range []string{
		"over the option: title, legend, grid, xAxis, yAxis, series Linux and series macOS\n",
		"saved.json's names are kept: Linux for linux and macOS for macos\n",
	} {
		if !strings.Contains(again.stderr, want) {
			t.Errorf("stderr %q\nwant %q", again.stderr, want)
		}
	}
	r := csvIn(weeks, "--over", saved, "--subtitle", "January to March 2026")
	if r.code != 0 || path(t, optionOf(t, r), "title", "text") != "Downloads" || path(t, optionOf(t, r), "title", "subtext") != "January to March 2026" {
		t.Errorf("--subtitle under the file's title: exit %d %s", r.code, r.stderr)
	}
	// A file with no title has its dates named along x, as csv drew it.
	keep(csvIn(weeks))
	if got := path(t, optionOf(t, csvIn(weeks, "--over", saved)), "xAxis", "name"); got != "5 Jan – 2 Feb 2026" {
		t.Errorf("no title: x named %v", got)
	}
	// Where the file's title names the axes, the note says whose it is.
	const scores = "years,score\n1,6\n1,7\n4,8\n4,9\n"
	keep(csvIn(scores, "--mean", "--title", "Scores"))
	if r := csvIn(scores, "--mean", "--over", saved); !strings.Contains(r.stderr, "chartshot csv: "+saved+"'s title takes the place of csv's own, mean score by years, so the axes are named") {
		t.Errorf("the axes' note: %s", r.stderr)
	}
}

// A line's end number is of the data: last month's file, laid over next
// month's, drew its 820 beside the new point's 900 (t273).
func TestCSVOverWritesALinesEndNumberAgain(t *testing.T) {
	const months = "month,users\n2026-09,610\n2026-10,700\n2026-11,820\n"
	saved := filepath.Join(t.TempDir(), "saved.json")
	keep := func(s string) {
		t.Helper()
		if err := os.WriteFile(saved, []byte(s), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	first := csvIn(months, "--labels")
	if got := path(t, optionOf(t, first), "series", 0, "endLabel", "formatter"); got != "820" {
		t.Fatalf("first: end %v", got)
	}
	keep(first.stdout)
	next := months + "2026-12,900\n"
	for _, args := range [][]string{{"--over", saved}, {"--labels", "--over", saved}} {
		r := csvIn(next, args...)
		if got := path(t, optionOf(t, r), "series", 0, "endLabel", "formatter"); r.code != 0 || got != "900" {
			t.Errorf("%v: exit %d, end %v\n%s", args, r.code, got, r.stderr)
		}
		if !strings.Contains(r.stderr, "left out "+saved+"'s description, data of 1 series and end number of 1 series: csv draws them from the CSV\n") {
			t.Errorf("%v: the note: %s", args, r.stderr)
		}
	}
	// The label's own keys are the file's; a template of one's own is no
	// number of the data's, and stays.
	o := optionOf(t, first)
	label := path(t, o, "series", 0, "endLabel").(map[string]any)
	label["color"], label["offset"] = "#d8312e", []any{0, -30}
	keep(jsonOf(o))
	end := path(t, optionOf(t, csvIn(next, "--over", saved)), "series", 0, "endLabel").(map[string]any)
	if end["formatter"] != "900" || end["color"] != "#d8312e" || end["offset"] != nil {
		t.Errorf("the file's colour: %s", jsonOf(end))
	}
	label["formatter"] = "{a}"
	keep(jsonOf(o))
	if got := path(t, optionOf(t, csvIn(next, "--over", saved)), "series", 0, "endLabel", "formatter"); got != "{a}" {
		t.Errorf("a template: %v", got)
	}
}

func TestCSVLaysAnOptionOfOnesOwnOverItsOwn(t *testing.T) {
	dir := t.TempDir()
	mine := filepath.Join(dir, "mine.json")
	write := func(s string) {
		t.Helper()
		if err := os.WriteFile(mine, []byte(s), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(`{"color": ["#111111", "#222222", "#333333"], "title": {"text": "March", "textStyle": {"fontSize": 2e1}},
		"yAxis": {"min": 0}, "xAxis": {"data": ["X"]}, "tooltip": {"trigger": "axis"},
		"series": [{"name": "PRO", "data": [9, 9, 9], "lineStyle": {"width": 5}, "markArea": {"data": [[{"xAxis": "Feb"}, {"xAxis": "Mar"}]]}},
			{"name": "gone", "type": "line", "data": [1]}]}`)
	r := csvIn(signupsCSV, "--over", mine)
	o := optionOf(t, r)
	if jsonOf(path(t, o, "color")) != `["#111111","#222222","#333333"]` || path(t, o, "title", "text") != "March" ||
		path(t, o, "title", "textStyle", "fontSize") != 20.0 || path(t, o, "yAxis", "min") != 0.0 ||
		path(t, o, "yAxis", "type") != "value" || jsonOf(path(t, o, "xAxis", "data")) != `["Jan","Feb","Mar"]` ||
		jsonOf(path(t, o, "tooltip")) != `{"trigger":"axis"}` {
		t.Errorf("laid over: %s", jsonOf(o))
	}
	// The series by name, in any case, with csv's numbers; one named for
	// none csv drew is added as it is.
	if jsonOf(path(t, o, "series", 1, "data")) != `[184,201,233]` || path(t, o, "series", 1, "lineStyle", "width") != 5.0 ||
		path(t, o, "series", 1, "markArea") == nil || path(t, o, "series", 3, "name") != "gone" || len(path(t, o, "series").([]any)) != 4 {
		t.Errorf("series: %s", jsonOf(path(t, o, "series")))
	}
	if !strings.Contains(r.stdout, `"fontSize": 2e1`) {
		t.Errorf("a number not as written: %s", r.stdout)
	}
	for _, want := range []string{
		"chartshot csv: laid " + mine + " over the option: color, title, yAxis, xAxis, tooltip and series PRO\n",
		// Named as the file names it, and said where that is not csv's
		// name (t193).
		"chartshot csv: " + mine + "'s names are kept: PRO for pro\n",
		"chartshot csv: left out " + mine + "'s xAxis.data and data of 1 series: csv draws them from the CSV\n",
		"chartshot csv: " + mine + "'s series gone is no series csv drew, and is added as it is: a line of one's own, or a column gone from the CSV\n",
	} {
		if !strings.Contains(r.stderr, want) {
			t.Errorf("stderr %q\nwant %q", r.stderr, want)
		}
	}
	// --title and --subtitle win over the file's.
	if got := path(t, optionOf(t, csvIn(signupsCSV, "--over", mine, "--title", "April")), "title", "text"); got != "April" {
		t.Errorf("--title: %v", got)
	}

	// An axis of one's own over panels' axes is laid over each.
	write(`{"yAxis": {"axisLabel": {"fontSize": 14}}}`)
	o = chartOf(optionOf(t, csvIn(signupsCSV, "--split", "--over", mine)))
	if path(t, o, "yAxis", 2, "axisLabel", "fontSize") != 14.0 || path(t, o, "yAxis", 2, "name") != "team" {
		t.Errorf("panels: %s", jsonOf(path(t, o, "yAxis")))
	}
	// A sankey's flows are csv's.
	write(`{"series": [{"links": [], "data": [], "nodeGap": 20}]}`)
	o = optionOf(t, csvIn("from,to,n\nweb,api,2\n", "--type", "sankey", "--over", mine))
	if path(t, o, "series", 0, "nodeGap") != 20.0 || len(path(t, o, "series", 0, "links").([]any)) != 1 {
		t.Errorf("a sankey: %s", jsonOf(o))
	}

	write(`[1, 2]`)
	if r := csvIn(signupsCSV, "--over", mine); r.code != exitUsage || !strings.Contains(r.stderr, "--over "+mine+" is not an object of an option's keys") {
		t.Errorf("not an object: %+v", r)
	}
	write(`{"color": [}`)
	if r := csvIn(signupsCSV, "--over", mine); r.code != exitcode.MalformedInput.Int() || !strings.Contains(r.stderr, mine+", line 1, column 12") ||
		!strings.Contains(r.stderr, "--over takes an option, or a part of one, as JSON") {
		t.Errorf("not JSON: %+v", r)
	}
	if r := csvIn(signupsCSV, "--over", "-"); r.code != exitUsage || !strings.Contains(r.stderr, "would both be read from stdin") {
		t.Errorf("both stdin: %+v", r)
	}
}

// --ranges (t135): a column of numbers along x put into ranges before
// its rows are counted, summed or averaged: a range as a person writes
// one, each the user asked for drawn, an empty one as 0 or a gap.
func TestCSVRangesPutNumbersIntoRanges(t *testing.T) {
	years := "who,years,score\na,0,4\nb,1,6\nc,2,5\nd,12,9\ne,3,7\nf,13,8\ng,,3\nh,4,6\n"
	r := csvIn(years, "-x", "years", "--count", "--ranges", "3,6,11")
	o := optionOf(t, r)
	if jsonOf(path(t, o, "xAxis", "data")) != `["0–2","3–5","6–10","11+"]` || jsonOf(path(t, o, "series", 0, "data")) != `[3,2,0,2]` ||
		path(t, o, "title", "text") != "count by years" {
		t.Errorf("ranges: %s", jsonOf(o))
	}
	for _, want := range []string{
		"chartshot csv: bar of count by years (labels), 4 ranges counted from 7 rows\n",
		"chartshot csv: years is put into 4 ranges: 0–2, 3–5, 6–10 and 11+; no row falls in 6–10\n",
		"chartshot csv: left out 1 row with nothing in years\n",
	} {
		if !strings.Contains(r.stderr, want) {
			t.Errorf("stderr %q\nwant %q", r.stderr, want)
		}
	}
	// An empty range has no mean, and the one under the first number is
	// drawn only with rows in it.
	o = optionOf(t, csvIn(years, "-x", "years", "-y", "score", "--mean", "--ranges", "0,6,11"))
	if jsonOf(path(t, o, "xAxis", "data")) != `["0–5","6–10","11+"]` || jsonOf(path(t, o, "series", 0, "data")) != `[5.6,null,8.5]` ||
		path(t, o, "title", "text") != "mean score by years" {
		t.Errorf("a mean: %s", jsonOf(o))
	}
	// Numbers not whole say where a range ends; years are not 1,990.
	r = csvIn("x,n\n0.5,1\n2.5,1\n7,1\n", "--count", "--ranges", "1,5")
	if jsonOf(path(t, optionOf(t, r), "xAxis", "data")) != `["under 1","1 to 5","5 and over"]` ||
		!strings.Contains(r.stderr, "; each holds its first number and not the next's\n") {
		t.Errorf("not whole: %s\n%s", r.stdout, r.stderr)
	}
	if got := jsonOf(path(t, optionOf(t, csvIn("born,n\n1985,1\n1994,1\n2001,1\n", "--count", "--ranges", "1990,2000")), "xAxis", "data")); got != `["1985–1989","1990–1999","2000+"]` {
		t.Errorf("years: %s", got)
	}
	if got := jsonOf(path(t, optionOf(t, csvIn("pay,n\n5000,1\n42000,1\n", "--count", "--ranges", "10000,50000")), "xAxis", "data")); got != `["5000–9999","10,000–49,999","50,000+"]` {
		t.Errorf("pay: %s", got)
	}

	// Many numbers each a bar: stderr says which ranges would do.
	var many strings.Builder
	many.WriteString("years,n\n")
	for n := range 20 {
		fmt.Fprintf(&many, "%d,1\n", n)
	}
	if r := csvIn(many.String(), "--count"); !strings.Contains(r.stderr, "chartshot csv: years holds 20 numbers, and each is a bar: --ranges 5,10,15 puts them into ranges\n") {
		t.Errorf("no note: %s", r.stderr)
	}
	if r := csvIn(years, "-x", "who", "--count", "--ranges", "3"); r.code != exitcode.MalformedInput.Int() ||
		!strings.Contains(r.stderr, `--ranges puts numbers into ranges, and stdin, line 2: who is "a"`) {
		t.Errorf("labels: %+v", r)
	}
	for args, want := range map[string]string{
		"--ranges 3,x --count":            "--ranges takes the numbers the ranges start at, comma-separated (3,6,11), and was given `x`",
		"--ranges 6,3 --count":            "--ranges takes its numbers from the least to the largest, and 3 is not past 6",
		"--ranges 3":                      "--ranges puts the numbers along x into ranges for their rows to be put into one",
		"--ranges 3 --count --order 0–2":  "--ranges draws its ranges in their order: leave out --order",
		"--ranges 3 --count --every week": "--every puts dates into periods, and --ranges numbers into ranges: give one",
		"--share":                         "--share draws --count's counts as percents of the rows: give --count too",
		"--share --count --type pie":      "a pie draws each count as its share of the whole already: leave out --share",
		"--share --count --unit ms":       "--share's numbers are percents: leave out --unit",
		"--share --count --type sankey":   "a sankey's bands are the sums of its flows between names",
		"--share --type likert -y score":  "--type likert counts each question's answers itself",
	} {
		if r := csvIn(years, append([]string{"-x", "years"}, strings.Fields(args)...)...); r.code != exitUsage || !strings.Contains(r.stderr, want) {
			if strings.Contains(args, "likert") && r.code == exitUsage && strings.Contains(r.stderr, "-x names the column along x, and a Likert chart has none") {
				continue
			}
			t.Errorf("%s: %+v", args, r)
		}
	}
}

// Where --title takes the place of the title csv makes of rows put into
// one (mean score by years), the axes say what it said: what is along x,
// and what the bars are (t181). --name names either.
func TestCSVNamesTheAxesWhereTheTitleNoLongerSaysThem(t *testing.T) {
	years := "who,years,score\na,0,4\nb,1,6\nc,2,5\nd,12,9\ne,3,7\nf,13,8\nh,4,6\n"
	mean := []string{"-x", "years", "-y", "score", "--mean", "--ranges", "3,6,11"}
	names := func(o map[string]any) string {
		x, y := chartOf(o)["xAxis"].(map[string]any), chartOf(o)["yAxis"].(map[string]any)
		return fmt.Sprintf("%v/%v %v/%v", x["name"], x["nameLocation"], y["name"], y["nameLocation"])
	}
	// csv's own title says them: no names.
	if got := names(optionOf(t, csvIn(years, mean...))); got != "<nil>/<nil> <nil>/<nil>" {
		t.Errorf("its own title: %s", got)
	}
	r := csvIn(years, append(mean, "--title", "Scores")...)
	o := optionOf(t, r)
	if got := names(o); got != "years/middle mean score/middle" {
		t.Errorf("--title: %s", got)
	}
	// The name up the side is past the numbers, and the plot moved right
	// as far, so it keeps off the image's edge.
	if gap, left := path(t, o, "yAxis", "nameGap").(float64), path(t, o, "grid", "left").(float64); gap != 32 || left != gap+4 {
		t.Errorf("gap %v, left %v", gap, left)
	}
	if !strings.Contains(r.stderr, "chartshot csv: --title takes the place of csv's own, mean score by years, so the axes are named: --name COLUMN=NAME renames either\n") {
		t.Errorf("stderr %q", r.stderr)
	}
	// --name names x as it names a series; given, it is not offered again
	// (t301).
	r = csvIn(years, append(mean, "--title", "Scores", "--name", "years=Years of experience,score=score (1-10)")...)
	if got := names(optionOf(t, r)); got != "Years of experience/middle mean score (1-10)/middle" {
		t.Errorf("--name: %s", got)
	}
	if !strings.Contains(r.stderr, "so the axes are named\n") || strings.Contains(r.stderr, "--name") {
		t.Errorf("--name given: %q", r.stderr)
	}
	// A name that says it is a mean already is written as it is (t194):
	// 'mean Mean satisfaction' read twice over. The title says it so too.
	for _, c := range []struct{ name, axis string }{
		{"score=Mean score (1-10)", "Mean score (1-10)"},
		{"score=Average score", "Average score"},
		{"score=avg_score", "avg_score"},
		{"score=Meaning", "mean Meaning"},
	} {
		r := csvIn(years, append(mean, "--title", "Scores", "--name", c.name)...)
		if got := path(t, optionOf(t, r), "yAxis", "name"); got != c.axis || !strings.Contains(r.stderr, "csv's own, "+c.axis+" by years,") {
			t.Errorf("--name %s: %v\n%s", c.name, got, r.stderr)
		}
	}
	// A count or a share --name names is said as it names it, where the
	// title and the y axis said count of a series named People (t279).
	for _, c := range []struct {
		args          []string
		title, y, why string
	}{
		{[]string{"--name", "count=People"}, "People by years", "", "count"},
		{[]string{"--name", "count=People", "--title", "Who"}, "Who", "People", "count, titled"},
		{[]string{"--share", "--name", "share=Anteil"}, "Anteil by years", "", "share"},
		{[]string{"--share"}, "share of rows by years", "", "share unnamed"},
	} {
		o := optionOf(t, csvIn(years, append([]string{"-x", "years", "--count"}, c.args...)...))
		if got := path(t, o, "title", "text"); got != c.title {
			t.Errorf("%s: title %v", c.why, got)
		}
		if c.y != "" && path(t, o, "yAxis", "name") != c.y {
			t.Errorf("%s: y %v", c.why, path(t, o, "yAxis", "name"))
		}
	}
	if got := path(t, optionOf(t, csvIn(strings.Replace(years, "score", "mean_score", 1), "-x", "years", "-y", "mean_score", "--mean", "--ranges", "3,6,11")), "title", "text"); got != "mean score by years" {
		t.Errorf("a column that says it: %v", got)
	}
	// A count is a count; bars on their side have the numbers along the
	// bottom, named there.
	if got := names(optionOf(t, csvIn(years, "-x", "years", "--count", "--ranges", "3,6,11", "--title", "Who"))); got != "years/middle count/middle" {
		t.Errorf("a count: %s", got)
	}
	if got := names(optionOf(t, csvIn(years, append(mean, "--title", "Scores", "--type", "bar-horizontal")...))); got != "mean score/middle <nil>/<nil>" {
		t.Errorf("on their side: %s", got)
	}
	// Two series drawn as the file has them: the legend names them.
	if got := names(optionOf(t, csvIn(years, "-x", "who", "--title", "T"))); got != "<nil>/<nil> <nil>/<nil>" {
		t.Errorf("not put into one: %s", got)
	}
	// --slide widens the room past the numbers as it widens the gap.
	if left := path(t, chartOf(optionOf(t, csvIn(years, append(mean, "--title", "Scores", "--slide")...))), "grid", "left"); left != 16.0+(36-16)*4/3 {
		t.Errorf("--slide: left %v", left)
	}
}

// --share (t135): --count's counts as percents, of all the rows, of
// each series' with --by, or of each bar's when stacked; those of a
// whole add up to 100 as written.
func TestCSVShareDrawsCountsAsPercents(t *testing.T) {
	people := "role,site\napi,eu\napi,eu\napi,us\nweb,us\nweb,us\nweb,us\nops,eu\n"
	r := csvIn(people, "-x", "role", "--count", "--share")
	o := optionOf(t, r)
	if jsonOf(path(t, o, "series", 0, "data")) != `[42.9,42.8,14.3]` || path(t, o, "series", 0, "name") != "share" ||
		path(t, o, "title", "text") != "share of rows by role" || path(t, o, "yAxis", "axisLabel", "formatter") != "{value}%" ||
		!strings.Contains(r.stderr, "chartshot csv: each count is drawn as a percent of all the rows counted\n") {
		t.Errorf("of all: %s\n%s", jsonOf(o), r.stderr)
	}
	o = optionOf(t, csvIn(people, "-x", "role", "--count", "--by", "site", "--share"))
	if jsonOf(path(t, o, "series", 0, "data")) != `[66.7,0,33.3]` || jsonOf(path(t, o, "series", 1, "data")) != `[25,75,0]` {
		t.Errorf("of each series: %s", jsonOf(path(t, o, "series")))
	}
	o = optionOf(t, csvIn(people, "-x", "role", "--count", "--by", "site", "--share", "--type", "stacked-bars"))
	if jsonOf(path(t, o, "series", 0, "data")) != `[66.7,0,100]` || jsonOf(path(t, o, "series", 1, "data")) != `[33.3,100,0]` {
		t.Errorf("of each bar: %s", jsonOf(path(t, o, "series")))
	}
	// Each stack is a whole, so the axis ends at 100: shares that add up
	// to 100.00000000000001 as floats (7.7 + 76.9 + 15.4) took the
	// server's to 120% (t234). --max says otherwise, and nothing is said
	// past it of a stack's last digit; a series that is its own whole
	// sets no end.
	thirteen := "who,kind\n" + strings.Repeat("a,x\n", 1) + strings.Repeat("a,y\n", 10) + strings.Repeat("a,z\n", 2)
	r = csvIn(thirteen, "-x", "who", "--count", "--by", "kind", "--share", "--type", "stacked-bars")
	o = optionOf(t, r)
	if path(t, o, "yAxis", "max") != 100.0 || strings.Contains(r.stderr, "--max") {
		t.Errorf("stacked: yAxis %s\n%s", jsonOf(path(t, o, "yAxis")), r.stderr)
	}
	if o := optionOf(t, csvIn(thirteen, "-x", "who", "--count", "--by", "kind", "--share", "--type", "stacked-bars", "--max", "80")); path(t, o, "yAxis", "max") != 80.0 {
		t.Errorf("--max 80: yAxis %s", jsonOf(path(t, o, "yAxis")))
	}
	if o := optionOf(t, csvIn(people, "-x", "role", "--count", "--by", "site", "--share")); path(t, o, "yAxis", "max") != nil {
		t.Errorf("not stacked: yAxis %s", jsonOf(path(t, o, "yAxis")))
	}
	// A share under a tenth is not written 0.
	var rare strings.Builder
	rare.WriteString("role,n\nops,1\n")
	for range 2000 {
		rare.WriteString("api,1\n")
	}
	if got := jsonOf(path(t, optionOf(t, csvIn(rare.String(), "--count", "--share")), "series", 0, "data")); got != `[0.05,99.95]` {
		t.Errorf("rare: %s", got)
	}
	if r := csvIn(people, "-x", "role", "--count", "--share", "--labels"); !strings.Contains(r.stdout, `"formatter": "{c}%"`) {
		t.Errorf("labels: %s", r.stdout)
	}
	for _, c := range []struct {
		parts  []float64
		places int
		want   string
	}{
		{[]float64{100.0 / 3, 100.0 / 3, 100.0 / 3}, 1, "[33.4,33.3,33.3]"},
		{[]float64{12.5, 37.5, 50}, 0, "[13,37,50]"},
		{[]float64{0, 0}, 1, "[0,0]"},
		{[]float64{99.99, 0.01}, 2, "[99.99,0.01]"},
	} {
		if got := jsonOf(toHundred(c.parts, c.places)); got != c.want {
			t.Errorf("toHundred(%v, %d) = %s, want %s", c.parts, c.places, got, c.want)
		}
	}
}

// A chart of one series of rows put into one says how they were in its
// title (survey r5 F9, F10): count by, mean of by, and by the period.
func TestCSVTitleSaysHowRowsWerePutIntoOne(t *testing.T) {
	for args, want := range map[string]string{
		"-x role --count":                      "count by role",
		"-x role -y score --mean":              "mean score by role",
		"-x role -y score --sum":               "score",
		"-x role --count --type pie":           "count by role",
		"-x role --count --title Who":          "Who",
		"-x day -y score --mean --every month": "mean score by month",
	} {
		o := optionOf(t, csvIn("role,day,score\na,2026-01-05,1\na,2026-01-19,2\nb,2026-02-02,4\nb,2026-02-16,5\n", strings.Fields(args)...))
		if got := path(t, o, "title", "text"); got != want {
			t.Errorf("%s: title %v, want %q", args, got, want)
		}
	}
}

// A label of an average keeps one decimal place more than the cells it
// is of had, to every one of them (6.0 beside 6.1), where the datum
// keeps four figures: 5.113 over a bar of scores from 1 to 10 was more
// than a reader wanted, and more than the scores say. How far one misses
// a limit keeps the datum's places: a miss of 0.029 is not +0.
func TestCSVLabelsAnAverageToAPlaceMoreThanItsCells(t *testing.T) {
	const scores = "role,years,score\nweb,1,5\nweb,2,6\nweb,2,6\nweb,3,7\nweb,4,6\nweb,5,6\nweb,6,6\n" +
		"ops,7,5\nops,8,5\nops,9,7\nops,1,5\nops,2,6\nops,3,6\nops,4,6\nops,5,6\nops,6,6\n" +
		"data,7,7\ndata,8,6\ndata,9,6\n"
	r := csvIn(scores, "-x", "role", "-y", "score", "--mean", "--labels")
	if got := jsonOf(path(t, optionOf(t, r), "series", 0, "data")); r.code != 0 ||
		got != `[6,5.778,6.333]` || path(t, optionOf(t, r), "series", 0, "label", "formatter") != "{c:,.1f}" || templateText("{c:,.1f}", 5.778) != "5.8" {
		t.Errorf("bars by name: exit %d, %s", r.code, got)
	}
	// A range's, a pie's, a line's last and each of two columns' own.
	o := optionOf(t, csvIn(scores, "-x", "years", "-y", "score", "--ranges", "4,7", "--mean", "--labels"))
	if got := path(t, o, "series", 0, "label", "formatter"); got != "{c:,.1f}" || templateText("{c:,.1f}", path(t, o, "series", 0, "data", 0).(float64)) != "5.9" {
		t.Errorf("ranges: %s", jsonOf(path(t, o, "series", 0, "data")))
	}
	o = optionOf(t, csvIn(scores, "-x", "role", "-y", "score", "--mean", "--type", "pie", "--labels"))
	if got := jsonOf(path(t, o, "series", 0, "data", 1, "label")); got != `{"formatter":"ops  5.8  {d}%"}` {
		t.Errorf("pie: %s", got)
	}
	const days = "day,ms,rate\n2026-01-05,31,0.021\n2026-01-06,36,0.034\n2026-02-02,30,0.011\n2026-02-03,35,0.022\n2026-02-04,35,0.01\n"
	o = chartOf(optionOf(t, csvIn(days, "--every", "month", "--mean", "--labels", "--split")))
	if ms, rate := jsonOf(path(t, o, "series", 0, "endLabel")), jsonOf(path(t, o, "series", 1, "endLabel")); ms != `{"formatter":"33.3","show":true}` || rate != `{"formatter":"0.0143","show":true}` {
		t.Errorf("a line's last, each column by its own cells: %s and %s", ms, rate)
	}
	// Two figures of the least, where a place more than the cells is none of it.
	o = optionOf(t, csvIn("team,won\na,0\na,0\na,0\na,0\na,0\na,0\na,0\na,0\na,0\na,0\na,0\na,0\na,0\na,0\na,0\na,0\na,0\na,0\na,0\na,0\na,0\na,0\na,0\na,0\na,0\na,0\na,0\na,0\na,1\nb,1\nb,0\n", "--mean", "--labels"))
	if got := jsonOf(path(t, o, "series", 0, "data")); got != `[0.03448,0.5]` || path(t, o, "series", 0, "label", "formatter") != "{c:,.3f}" ||
		templateText("{c:,.3f}", 0.03448) != "0.034" || templateText("{c:,.3f}", 0.5) != "0.500" {
		t.Errorf("two figures: %s", got)
	}
	// A sum is the file's numbers, and is written as they are.
	o = optionOf(t, csvIn(scores, "-x", "role", "-y", "score", "--sum", "--labels"))
	if got := jsonOf(path(t, o, "series", 0, "data")); got != `[42,52,19]` {
		t.Errorf("a sum: %s", got)
	}
	o = optionOf(t, csvIn("m,ms\na,1.5\na,2.5\nb,1.25\n", "--sum", "--labels"))
	if got := jsonOf(path(t, o, "series", 0, "data")); got != `[4,1.25]` {
		t.Errorf("a sum of decimals: %s", got)
	}
	o = optionOf(t, csvIn(scores, "-x", "role", "-y", "score", "--mean", "--limit", "5.75", "--labels"))
	if got := jsonOf(path(t, o, "series", 0, "data", 1, "label", "formatter")); got != `"5.778 (+0.028)"` {
		t.Errorf("a miss: %s", jsonOf(path(t, o, "series", 0, "data")))
	}
}

// A Likert chart's questions have at most the left three fifths of the
// image, so that its bars keep the rest (t389): at 160 wide the left was
// 150 for an 18-character question, past the image less its right
// margin, and no bar drew (W1214). Where a question is longer than the
// room, the note says so, and how one is given a shorter name.
func TestCSVLikertLeavesItsBarsRoomInANarrowImage(t *testing.T) {
	const survey = "id,The docs are clear,Builds are fast,Reviews are timely\n" +
		"1,Agree,Disagree,Strongly agree\n2,Neutral,Agree,Disagree\n3,Strongly agree,Agree,Agree\n"
	const long = "the longest question is 18 characters, and the left of the image has room for 10: --name COLUMN=NAME gives one a shorter name"
	for _, c := range []struct {
		args []string
		left float64
		said bool
	}{
		{nil, 150, false},
		{[]string{"-w", "400"}, 150, false},
		{[]string{"-w", "160", "-h", "160"}, 94, true},
	} {
		r := csvIn(survey, append([]string{"--type", "likert"}, c.args...)...)
		grid := path(t, chartOf(optionOf(t, r)), "grid").(map[string]any)
		width := 600.0
		if len(c.args) > 0 {
			width, _ = strconv.ParseFloat(c.args[1], 64)
		}
		if grid["left"] != c.left || width-c.left-grid["right"].(float64) < 40 || strings.Contains(r.stderr, long) != c.said {
			t.Errorf("%v: grid %v\n%s", c.args, grid, r.stderr)
		}
	}
}

// The halves of a Likert chart's middle answer meet at 0, which csv puts
// on a whole pixel of the image it lays the chart out for: on a part of
// one the page shows between them, a pale line down the middle answer.
// And a part of a bar has its number where the image has room for it,
// as wide as -w says: a wider one has room for more.
func TestCSVLikertMeetsOnAPixelAndLabelsByItsWidth(t *testing.T) {
	scale := [...]string{"Strongly disagree", "Disagree", "Neutral", "Agree", "Strongly agree"}
	column := func(counts [5]int) (col []string) {
		for a, n := range counts {
			for range n {
				col = append(col, scale[a])
			}
		}
		return col
	}
	// Shares of 5, 10, 25, 40, 20 and of 15, 30, 20, 30, 5: the bars
	// reach 55 to the left and 72.5 to the right, an axis of -60 to 75.
	build, setup := column([5]int{1, 2, 5, 8, 4}), column([5]int{3, 6, 4, 6, 1})
	var b strings.Builder
	b.WriteString("id,The build is quick to run,Setup\n")
	for i := range build {
		fmt.Fprintf(&b, "%d,%s,%s\n", i+1, build[i], setup[i])
	}
	survey := b.String()
	likert := func(args ...string) result {
		return csvIn(survey, append([]string{"--type", "likert"}, args...)...)
	}

	for _, c := range []struct {
		args []string
		wide float64 // the width drawn where the file carries none
	}{
		{nil, 600},
		{[]string{"--title", "T"}, 600},
		{[]string{"--name", "Setup=Setting up a machine takes under a day"}, 600},
		{[]string{"-w", "1000"}, 0},
		{[]string{"--slide"}, 0},
		{[]string{"--slide", "-h", "500"}, 800},
		{[]string{"--slide", "-w", "1200"}, 0},
	} {
		body := optionOf(t, likert(c.args...))
		o, wide := chartOf(body), c.wide
		if w, ok := body["width"].(float64); ok == (c.wide != 0) {
			t.Errorf("%v: the file's width is %v", c.args, body["width"])
		} else if ok {
			wide = w
		}
		left, right := path(t, o, "grid", "left").(float64), path(t, o, "grid", "right").(float64)
		lo, hi := path(t, o, "xAxis", "min").(float64), path(t, o, "xAxis", "max").(float64)
		at := left + (wide-left-right)*-lo/(hi-lo)
		if math.Abs(at-math.Round(at)) > 0.002 {
			t.Errorf("%v: 0 is at pixel %v of %v, axis %v to %v", c.args, at, wide, lo, hi)
		}
		// The bars still fit, and are narrower by under a pixel.
		if lo != -60 || hi < 75 || hi > 77 {
			t.Errorf("%v: the axis is %v to %v", c.args, lo, hi)
		}
	}

	// An axis of one's own is left as it is.
	mine := filepath.Join(t.TempDir(), "mine.json")
	if err := os.WriteFile(mine, []byte(`{"xAxis": {"max": 90}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := path(t, optionOf(t, likert("--over", mine)), "xAxis", "max"); got != 90.0 {
		t.Errorf("--over's end: %v", got)
	}

	// 600 wide, a share of 5% has no room for its number; 1200 wide it
	// has, and nothing is said; a slide's 800 with its larger text is as
	// the 600.
	const said = "chartshot csv: a share under 9% is drawn without its number, for want of room: a wider image (-w) has room for more\n"
	for _, args := range [][]string{nil, {"--slide"}} {
		r := likert(args...)
		if got := jsonOf(path(t, chartOf(optionOf(t, r)), "series", 2, "data", 0, "label", "show")); got != "false" || !strings.Contains(r.stderr, said) {
			t.Errorf("%v: its label shown is %s, stderr %q", args, got, r.stderr)
		}
	}
	r := likert("-w", "1200")
	if got := jsonOf(path(t, chartOf(optionOf(t, r)), "series", 2, "data", 0)); got != `{"label":{"formatter":"5%"},"value":-5}` || strings.Contains(r.stderr, "without its number") {
		t.Errorf("-w 1200: %s, stderr %q", got, r.stderr)
	}
	// No wider image has room for a share under 5%, and none is said to;
	// an image with no room for the bars has none for a number.
	if floor, none := smallShare(304, 110, 1200), smallShare(304, 110, 300); floor != 5 || none != 100 || strings.Contains(smallNote(5), "-w") {
		t.Errorf("room: under %v and %v; %q", floor, none, smallNote(5))
	}
}

// Every row of another length and every cell that is not a number is
// named in one run (t231): a nightly build had fixed one a build, and a
// bad cell was told inside brackets under another complaint.
func TestCSVNamesEveryBadRowAndCellAtOnce(t *testing.T) {
	r := csvIn("date,seconds,notes\n2026-01-01,200,a\n2026-01-02,210\n2026-01-03,220,b\n2026-01-04,230\n2026-01-05,240,c\n")
	if r.code != 3 || !strings.Contains(r.stderr, "stdin, line 3: 2 fields, line 5: 2 fields, and the header has 3") {
		t.Errorf("short rows: exit %d, %s", r.code, r.stderr)
	}
	// A row of one cell above a longer row of another length is named too.
	if r := csvIn("date,seconds,notes\n2026-01-01,200,a\n2026-01-02\n2026-01-03,220\n2026-01-04,230,b\n"); !strings.Contains(r.stderr, "stdin, line 3: 1 field, line 4: 2 fields, and the header has 3") {
		t.Errorf("one cell: %s", r.stderr)
	}
	bad := "date,seconds\n2026-01-01,200\n2026-01-02,3m41s\n2026-01-03,abc\n2026-01-04,230\n2026-01-05,240\n"
	if r := csvIn(bad, "-y", "seconds"); !strings.Contains(r.stderr, `stdin: seconds holds 2 cells that are not numbers, line 3's "3m41s" and line 4's "abc"`) ||
		!strings.Contains(r.stderr, "--gaps draws it, with a gap at each") {
		t.Errorf("-y: %s", r.stderr)
	}
	if r := csvIn(bad); !strings.HasPrefix(r.stderr, `chartshot csv: The CSV is not a table of columns: stdin: seconds is left out, as line 3's "3m41s" and line 4's "abc" are not numbers, and no other column besides date holds numbers to draw`) ||
		!strings.Contains(r.stderr, "\n--gaps draws them, with a gap at each\n") {
		t.Errorf("no -y: %s", r.stderr)
	}
}

// csv's notes come in two groups after the summary (t325): those that
// say the chart may not show the file's numbers (a total that does not
// match, a gap, a row left out), then those on how the file was read
// and drawn. A run's dozen notes said a total that did not match as
// plainly as where the € goes. --json's notes are in the same order.
func TestCSVSaysWhatDoubtsTheNumbersFirst(t *testing.T) {
	const export = "Monat;Umsatz\n2026-01;1.234,50 €\n2026-02;n.v.\n2026-03;1.300,00 €\n2026-04;1.350,00 €\nSumme;5.000,00 €\n"
	r := csvIn(export)
	var said []string
	for line := range strings.Lines(r.stderr) {
		said = append(said, strings.TrimSuffix(strings.TrimPrefix(line, "chartshot csv: "), "\n"))
	}
	doubts := []string{"left out below the data, line 6 (Summe, a total)", "Umsatz: line 3's n.v. is no value, drawn as a gap", "Umsatz: line 6's total, 5.000, is 1.115,5 more than"}
	if len(said) < 1+len(doubts)+3 || !strings.HasPrefix(said[0], "line of Umsatz by Monat") {
		t.Fatalf("stderr:\n%s", r.stderr)
	}
	for n, want := range doubts {
		if !strings.HasPrefix(said[1+n], want) {
			t.Errorf("note %d is %q, want %q:\n%s", 1+n, said[1+n], want, r.stderr)
		}
	}
	if !slices.ContainsFunc(said[1+len(doubts):], func(n string) bool { return strings.HasPrefix(n, "the axis writes € before its numbers") }) {
		t.Errorf("the sign's note is not among the rest:\n%s", r.stderr)
	}
	var o struct{ Notes []string }
	if err := json.Unmarshal([]byte(csvIn(export, "--json").stdout), &o); err != nil || !slices.Equal(o.Notes, said) {
		t.Errorf("--json's notes %q, stderr's %q: %v", o.Notes, said, err)
	}
	// --columns has no summary, and its doubts come first all the same.
	if r := csvIn(export, "--columns"); !strings.HasPrefix(r.stderr, "chartshot csv: left out below the data") {
		t.Errorf("--columns:\n%s", r.stderr)
	}
}

// A file refused for a row of another length names in the same refusal
// the cells of its other rows that are not numbers (t325): a short line
// 5 hid a bad cell on line 4, said only on the next run. A column of
// labels is not called faulty, and with --gaps a bad cell is a gap.
func TestCSVRefusedForARowNamesItsBadCellsToo(t *testing.T) {
	const ragged = "date,revenue,cost,notes\n2026-01-01,10,5,a\n2026-01-02,12,6,b\n2026-01-03,3m41s,7,c\n2026-01-04,14\n2026-01-05,15,8,d\n"
	r := csvIn(ragged)
	if r.code != 3 || !strings.Contains(r.stderr, `stdin, line 5: 2 fields, and the header has 4; revenue, line 4: "3m41s" is not a number (invalid_csv)`) {
		t.Errorf("exit %d, %s", r.code, r.stderr)
	}
	r = csvIn(ragged + "2026-01-06,abc,9,e\n2026-01-07,16,9,f\n2026-01-08,17,9,g\n")
	if !strings.Contains(r.stderr, `and the header has 4; revenue: line 4's "3m41s" and line 7's "abc" are not numbers (invalid_csv)`) {
		t.Errorf("two cells: %s", r.stderr)
	}
	if r := csvIn(ragged, "--gaps"); r.code != 3 || !strings.Contains(r.stderr, "and the header has 4 (invalid_csv)") {
		t.Errorf("--gaps: exit %d, %s", r.code, r.stderr)
	}
	// A row of one cell is judged once x is known, and says the same.
	const one = "date,revenue\n2026-01-01,10\n2026-01-02,3m41s\n2026-01-03\n2026-01-04,12\n2026-01-05,13\n"
	if r := csvIn(one); r.code != 3 || !strings.Contains(r.stderr, `stdin, line 4: 1 field, and the header has 2; revenue, line 3: "3m41s" is not a number (invalid_csv)`) {
		t.Errorf("one cell: exit %d, %s", r.code, r.stderr)
	}
	// Read with --decimal's mark: 1,5 is a number with --decimal comma.
	const comma = "date;revenue\n2026-01-01;1,5\n2026-01-02;2,5\n2026-01-03;x\n2026-01-04;3,5;9\n"
	if r := csvIn(comma, "--decimal", "comma"); !strings.Contains(r.stderr, `stdin, line 5: 3 fields, and the header has 2; revenue, line 4: "x" is not a number (invalid_csv)`) {
		t.Errorf("--decimal comma: %s", r.stderr)
	}
}

// --unit COLUMN=UNIT gives a column its own unit (t233): under --split,
// revenue in Mio. € and headcount each took --unit's one, and the
// headcount panel read 96 Mio. €. A plain --unit there names the panels
// it went on.
func TestCSVUnitForEachColumn(t *testing.T) {
	const offices = "q,Umsatz,Beschäftigte\nQ1 2026,82,96\nQ2 2026,88,99\n"
	o := chartOf(optionOf(t, csvIn(offices, "--split", "--labels", "all", "--unit", "Umsatz=Mio. €", "--unit", "beschäftigte=people")))
	if a, b := path(t, o, "yAxis", 0, "axisLabel", "formatter"), path(t, o, "yAxis", 1, "axisLabel", "formatter"); a != "{value} Mio. €" || b != "{value} people" {
		t.Errorf("axes: %v, %v", a, b)
	}
	o = chartOf(optionOf(t, csvIn(offices, "--split", "--unit", "Umsatz=Mio. €")))
	if b := path(t, o, "yAxis", 1).(map[string]any)["axisLabel"]; b != nil {
		t.Errorf("the panel not named: %v", b)
	}
	if r := csvIn(offices, "--split", "--unit", "Mio. €"); !strings.Contains(r.stderr, "--unit Mio. € is on every panel, Umsatz and Beschäftigte: --unit COLUMN=UNIT gives one its own\n") {
		t.Errorf("one for all: %s", r.stderr)
	}
	if r := csvIn(offices, "--unit", "Mio. €"); strings.Contains(r.stderr, "every panel") {
		t.Errorf("no panels: %s", r.stderr)
	}
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"--unit", "Umsat=€"}, "--unit names `Umsat`, and no column drawn is called that; did you mean `Umsatz`?"},
		{[]string{"--unit", "Umsatz=€", "--unit", "ms"}, "and was given `ms`"},
		{[]string{"--unit", "€", "--unit", "ms"}, "--unit is given twice"},
		{[]string{"--unit", "Umsatz=€,umsatz=$"}, "names `Umsatz` twice"},
	} {
		if r := csvIn(offices, c.args...); r.code != exitUsage || !strings.Contains(r.stderr, c.want) {
			t.Errorf("%v: exit %d, %s", c.args, r.code, r.stderr)
		}
	}
	// A sankey's amounts, by its column of numbers.
	o = optionOf(t, csvIn("a,b,n\nx,y,5\n", "--type", "sankey", "--unit", "n=kWh"))
	if got := jsonOf(path(t, o, "series", 0, "data", 0, "label", "formatter")); !strings.Contains(got, "5 kWh") {
		t.Errorf("sankey: %s", jsonOf(path(t, o, "series", 0, "data")))
	}
}

// Times written with their zone are drawn in UTC, as the server writes a
// time axis, and stderr says so (t232): a logger's UTC file for a room in
// Berlin drew midnight at 22:00, and nothing said why. --tz names a clock,
// a zone's name or an offset, which the file carries as timeZone for the
// server to label the axis on: each time is drawn at its instant, one
// with no zone (and --mark's) read on that clock, and each change of it
// among them is said. The hour the clocks go back is drawn twice, an
// hour apart, where csv wrote each time as the wall clock showed it and
// the two hours fell on one another (t314, t323).
func TestCSVTimeZones(t *testing.T) {
	const logger = "at,temp\n2026-10-24T22:00:00Z,4.1\n2026-10-25T00:30:00Z,4.2\n2026-10-25T01:30:00Z,4.4\n2026-10-25T02:30:00Z,4.0\n"
	r := csvIn(logger)
	if !strings.Contains(r.stderr, "at's times are written with their zone, and drawn on a clock of UTC, as the server writes a time axis: --tz Europe/Berlin, or +02:00, draws them on that clock, and --tz own each on its own, as written\n") {
		t.Errorf("UTC unsaid: %s", r.stderr)
	}
	if strings.Contains(r.stdout, "timeZone") {
		t.Errorf("no --tz, and a zone carried: %s", r.stdout)
	}
	instant := func(s string) float64 {
		at, err := time.Parse(time.RFC3339, s)
		if err != nil {
			t.Fatal(err)
		}
		return float64(at.UnixMilli())
	}
	r = csvIn(logger, "--tz", "Europe/Berlin", "--mark", "2026-10-25T00:30:00Z=door")
	body := optionOf(t, r)
	o := chartOf(body)
	if body["timeZone"] != "Europe/Berlin" {
		t.Errorf("the file carries %v", body["timeZone"])
	}
	// Each at its instant: 00:30Z and 01:30Z are both 02:30 in Berlin,
	// an hour apart, the first summer time and the second winter time.
	data := path(t, o, "series", 0, "data").([]any)
	for n, want := range []string{"2026-10-24T22:00:00Z", "2026-10-25T00:30:00Z", "2026-10-25T01:30:00Z", "2026-10-25T02:30:00Z"} {
		if got := data[n].([]any)[0]; got != instant(want) {
			t.Errorf("row %d at %v, want %s", n, got, want)
		}
	}
	if got := path(t, o, "series", 0, "markLine", "data", 0, "xAxis"); got != instant("2026-10-25T00:30:00Z") {
		t.Errorf("--mark at %v", got)
	}
	for _, want := range []string{
		"the clocks of Europe/Berlin went back 1 hour on 25 Oct 2026, at line 4: 02:00 to 02:59 came twice, and each is drawn at its own time, 1 hour apart\n",
		"at's times are drawn at their instants, labelled on the clock of Europe/Berlin (--tz)\n",
	} {
		if !strings.Contains(r.stderr, want) {
			t.Errorf("stderr wants %q:\n%s", want, r.stderr)
		}
	}
	if strings.Contains(r.stderr, "is on lines") || strings.Contains(r.stderr, "sum or average") {
		t.Errorf("two instants are not one date: %s", r.stderr)
	}
	// Across the clock going back, the rows are in the order of their
	// instants: sorted by the clock, the two hours alternated (t314).
	night := "at,temp\n2026-10-25T00:10:00Z,1\n2026-10-25T00:40:00Z,2\n2026-10-25T01:10:00Z,3\n2026-10-25T01:40:00Z,4\n"
	r = csvIn(night, "--tz", "Europe/Berlin")
	at := func(s string) int64 { return int64(instant(s)) }
	if got := jsonOf(path(t, chartOf(optionOf(t, r)), "series", 0, "data")); got != fmt.Sprintf("[[%d,1],[%d,2],[%d,3],[%d,4]]",
		at("2026-10-25T00:10:00Z"), at("2026-10-25T00:40:00Z"), at("2026-10-25T01:10:00Z"), at("2026-10-25T01:40:00Z")) || strings.Contains(r.stderr, "drawn in date order") {
		t.Errorf("the night: %s\n%s", got, r.stderr)
	}
	// A change of the clock on no row drawn is not said (t492); one inside
	// the window is.
	october := "at,n\n2026-10-24T10:00:00Z,1\n2026-10-26T10:00:00Z,2\n2026-10-28T10:00:00Z,3\n2026-10-28T11:00:00Z,4\n"
	if r := csvIn(october, "--tz", "Europe/Berlin", "--since", "2026-10-28", "--until", "2026-10-28"); r.code != 0 || strings.Contains(r.stderr, "the clocks of") || !strings.Contains(r.stderr, "labelled on the clock of Europe/Berlin") {
		t.Errorf("28 October alone: %s", r.stderr)
	}
	if r := csvIn(october, "--tz", "Europe/Berlin", "--until", "2026-10-26"); strings.Count(r.stderr, "the clocks of Europe/Berlin went back 1 hour on 25 Oct 2026, at line 3") != 1 {
		t.Errorf("to 26 October: %s", r.stderr)
	}
	spring := "at,n\n2026-03-29T00:30:00+00:00,1\n2026-03-29T01:30:00+00:00,2\n"
	if r := csvIn(spring, "--tz", "Europe/Berlin"); !strings.Contains(r.stderr, "the clocks of Europe/Berlin went forward 1 hour on 29 Mar 2026, at line 3: 02:00 to 02:59 never came, and the axis runs from 01:59 to 03:00 with nothing between\n") {
		t.Errorf("spring: %s", r.stderr)
	}
	// An offset is carried as given; the instants are the same on any
	// clock.
	body = optionOf(t, csvIn(logger, "--tz", "-05:00"))
	if got := path(t, chartOf(body), "series", 0, "data", 0).([]any)[0]; got != instant("2026-10-24T22:00:00Z") || body["timeZone"] != "-05:00" {
		t.Errorf("an offset: %v, %v", got, body["timeZone"])
	}
	// A time with no zone, and a mark's, are read on --tz's clock: 00:30
	// in Berlin is 22:30 the day before in UTC.
	r = csvIn("at,n\n2026-10-25T00:30:00,1\n2026-10-25T01:30:00,2\n", "--tz", "Europe/Berlin", "--mark", "2026-10-25T01:30=fan")
	o = chartOf(optionOf(t, r))
	if got := path(t, o, "series", 0, "data", 0).([]any)[0]; got != instant("2026-10-24T22:30:00Z") {
		t.Errorf("no zone: at %v", got)
	}
	if got := path(t, o, "series", 0, "markLine", "data", 0, "xAxis"); got != instant("2026-10-24T23:30:00Z") {
		t.Errorf("no zone: --mark at %v", got)
	}
	if !strings.Contains(r.stderr, "no column has times written with their zone (Z, +02:00): its times are read on the clock of Europe/Berlin (--tz), and drawn as written\n") {
		t.Errorf("no zone: %s", r.stderr)
	}
	// --every's days are the clock's: 22:30Z on the 24th is 00:30 on
	// the 25th in Berlin, the same day as 10:00Z.
	days := "at,n\n2026-10-24T22:30:00Z,1\n2026-10-25T10:00:00Z,2\n2026-10-26T10:00:00Z,4\n"
	if got := jsonOf(path(t, chartOf(optionOf(t, csvIn(days, "--tz", "Europe/Berlin", "--every", "day"))), "series", 0, "data")); got != fmt.Sprintf("[[%d,3],[%d,4]]",
		at("2026-10-24T22:00:00Z"), at("2026-10-25T23:00:00Z")) {
		t.Errorf("--every day on Berlin's clock: %s", got)
	}
	// --print writes the times on the clock the axis labels them on.
	if r := csvIn(logger, "--tz", "Europe/Berlin", "--print"); !strings.Contains(r.stdout, "2026-10-25 ") || !strings.Contains(r.stdout, "2026-10-25 02:30") || strings.Contains(r.stdout, "2026-10-24") {
		t.Errorf("--print: %s", r.stdout)
	}
	for _, bad := range []string{"Europe/Berlinn", "Local", "+25:00"} {
		if r := csvIn(logger, "--tz", bad); r.code != exitUsage || !strings.Contains(r.stderr, "--tz takes a zone's name") {
			t.Errorf("--tz %s: %+v", bad, r)
		}
	}
}

// Columns in one currency are said in one line, and a flat series on an
// axis of units unlike is not told the remedy the units note gave a line
// before (t237): a share price's file said "is in $" four times, and
// "draw each on its own chart" twice.
func TestCSVSaysEachThingOnce(t *testing.T) {
	const prices = "Date,Close,Volume,Open\n2026-11-27,$86.99,1575057,$86.21\n2026-11-30,$86.75,1475373,$87.09\n"
	r := csvIn(prices)
	if !strings.Contains(r.stderr, "chartshot csv: Close and Open are in $, taken off their numbers\n") || strings.Contains(r.stderr, "Close is in $") {
		t.Errorf("currencies: %s", r.stderr)
	}
	if strings.Count(r.stderr, "--split") != 1 ||
		!strings.Contains(r.stderr, "Close and Open are under a tenth of Volume, and on one axis read as flat, a second reason to draw them apart\n") {
		t.Errorf("advice: %s", r.stderr)
	}
}

// --by's panels share one y scale unless --same-scale=false, and stderr
// says which read flat on it (t367): three regions' revenue each on its
// own scale and baseline made a small one look as large as the rest.
func TestCSVByPanelsShareAScale(t *testing.T) {
	const regions = "month,region,revenue,cost\n" +
		"2026-01,North,1000,800\n2026-01,South,900,700\n2026-01,East,40,30\n" +
		"2026-02,North,1100,820\n2026-02,South,950,720\n2026-02,East,45,32\n"
	maxes := func(r result) string {
		var got []string
		for _, y := range path(t, chartOf(optionOf(t, r)), "yAxis").([]any) {
			got = append(got, jsonOf(path(t, y, "max")))
		}
		return strings.Join(got, ",")
	}
	r := csvIn(regions, "-y", "revenue,cost", "--by", "region")
	if got := maxes(r); got != "1200,1200,1200" {
		t.Errorf("shared: %s", got)
	}
	if !strings.Contains(r.stderr, "chartshot csv: on the one y scale --by's panels share, East is under a tenth of North and read as flat: --same-scale=false gives each panel its own\n") {
		t.Errorf("stderr: %s", r.stderr)
	}
	r = csvIn(regions, "-y", "revenue,cost", "--by", "region", "--same-scale=false")
	if got := maxes(r); got != "null,null,null" || strings.Contains(r.stderr, "read as flat") {
		t.Errorf("own: %s\n%s", got, r.stderr)
	}
	// Asked for, it says nothing of a flat panel: that was the point.
	if r := csvIn(regions, "-y", "revenue,cost", "--by", "region", "--same-scale"); maxes(r) != "1200,1200,1200" || strings.Contains(r.stderr, "read as flat") {
		t.Errorf("asked: %s", r.stderr)
	}
}

// A long table's measures and names written with underscores are drawn
// spaced in their panels, each name's series in its own (t412). Spaced
// after the panels were laid out, train_loss (big_lr) matched no
// measure of any name: every series went to the first panel, the second
// drew nothing, and stderr said the runs read flat on one scale. stderr
// names a panel as the file writes it, and as --name gives it.
func TestCSVByPanelsOfUnderscoredNames(t *testing.T) {
	const runs = "run,step,train_loss,val_loss\nbig_lr,0,3,3.1\nbig_lr,10,2,2.2\nno_wd,0,40,41\nno_wd,10,30,31\n"
	drawn := func(r result) string {
		o := chartOf(optionOf(t, r))
		var got []string
		for _, s := range path(t, o, "series").([]any) {
			got = append(got, fmt.Sprintf("%v %v", path(t, s, "name"), path(t, s, "xAxisIndex")))
		}
		for _, y := range path(t, o, "yAxis").([]any) {
			got = append(got, fmt.Sprint(path(t, y, "name")))
		}
		return strings.Join(got, ", ") + "; " + jsonOf(path(t, o, "legend", "data"))
	}
	r := csvIn(runs, "-x", "step", "-y", "train_loss,val_loss", "--by", "run", "--type", "line")
	if got, want := drawn(r), `train loss 0, val loss 0, train loss 1, val loss 1, big lr, no wd; ["train loss","val loss"]`; got != want {
		t.Errorf("drawn: %s\nwant %s", got, want)
	}
	if !strings.Contains(r.stderr, "on the one y scale --by's panels share, big_lr is under a tenth of no_wd and read as flat") {
		t.Errorf("stderr: %s", r.stderr)
	}
	r = csvIn(runs, "-x", "step", "-y", "train_loss,val_loss", "--by", "run", "--type", "line", "--name", "big_lr=Big LR,val_loss=val_loss")
	if got, want := drawn(r), `train loss 0, val_loss 0, train loss 1, val_loss 1, Big LR, no wd; ["train loss","val_loss"]`; got != want {
		t.Errorf("--name: %s\nwant %s", got, want)
	}
	if !strings.Contains(r.stderr, "Big LR is under a tenth of no_wd") {
		t.Errorf("--name's stderr: %s", r.stderr)
	}
	// Two names that spacing would make one are drawn as written.
	const alike = "run,step,loss,acc\nbig_lr,0,3,1\nbig_lr,10,2,2\nbig lr,0,4,3\nbig lr,10,3,4\n"
	if got := drawn(csvIn(alike, "-x", "step", "-y", "loss,acc", "--by", "run", "--type", "line")); !strings.HasPrefix(got, "loss 0, acc 0, loss 1, acc 1, big_lr, big lr;") {
		t.Errorf("alike: %s", got)
	}
}

// A word after --mean, --median or --sum, which take no value, is said
// to be meant as -y's (t423): --mean q1 was refused for two CSV files,
// and nothing named -y. Any other option that takes none says the word
// was read as a file; a word after an option given its value is not
// said.
func TestCSVSaysAWordAfterAnOptionOfNoValue(t *testing.T) {
	inTempDir(t, map[string]string{"s.csv": "id,age\n1,31\n2,44\n"})
	for args, want := range map[string]string{
		"s.csv --mean age":        "reads one CSV a call, and was given 2: s.csv age: --mean takes no value, and -y age names the column it averages",
		"--sum age s.csv":         "reads one CSV a call, and was given 2: age s.csv: --sum takes no value, and -y age names the column it adds up",
		"s.csv --labels more":     "reads one CSV a call, and was given 2: s.csv more: --labels takes no value, so more was read as an argument of its own",
		"s.csv --median=true age": "reads one CSV a call, and was given 2: s.csv age; --join age puts a second file's columns of numbers beside the first's, their rows matched on x\n",
	} {
		r := chartshot(append([]string{"csv"}, strings.Fields(args)...)...)
		if r.code != exitUsage || !strings.Contains(r.stderr, want) {
			t.Errorf("%s: exit %d, %s\nwant %q", args, r.code, r.stderr, want)
		}
	}
}

// Panels side by side too narrow for their names flat turn them, each
// drawn, the bottom row's room under them grown (t425): at 672 wide two
// across, five channels lost two to the server's own interval, the one
// the chart was about among them. A time axis's panels label its ends:
// sixteen years were labelled 2010 and 2018.
func TestCSVPanelsSideBySideDrawEachName(t *testing.T) {
	const funnel = "channel,a,b,c,d\norganic,12.1,30.2,18.4,40.1\npaid search,9.8,25.5,15.2,35.6\nreferral,14.3,33.1,20.7,44.2\nemail,11.0,28.4,17.1,38.9\nall channels,11.6,29.0,17.6,39.5\n"
	o := chartOf(optionOf(t, csvIn(funnel, "--type", "bar", "--split", "--across", "2", "-w", "672", "-h", "580")))
	if got := jsonOf(path(t, o, "xAxis", 2, "axisLabel")); got != `{"interval":0,"rotate":30}` {
		t.Errorf("the bottom row's names: %s", got)
	}
	wide := chartOf(optionOf(t, csvIn(funnel, "--type", "bar", "--split", "--across", "2", "-w", "1400", "-h", "580")))
	if got := jsonOf(path(t, wide, "xAxis", 2)); strings.Contains(got, "rotate") {
		t.Errorf("room for them flat: %s", got)
	}
	if path(t, o, "grid", 2, "bottom").(float64) <= path(t, wide, "grid", 2, "bottom").(float64) {
		t.Errorf("no room under turned names: %v and %v", path(t, o, "grid", 2, "bottom"), path(t, wide, "grid", 2, "bottom"))
	}
	var b strings.Builder
	b.WriteString("year,a,b,c,d,e,f,g,h\n")
	for y := 2010; y <= 2025; y++ {
		fmt.Fprintf(&b, "%d,1,2,3,4,5,6,7,8\n", y)
	}
	o = chartOf(optionOf(t, csvIn(b.String(), "--split", "--across", "4", "-w", "620")))
	if got := jsonOf(path(t, o, "xAxis", 4, "axisLabel")); got != `{"hideOverlap":true,"showMaxLabel":true,"showMinLabel":true}` {
		t.Errorf("a time axis's ends: %s", got)
	}
}

// Small multiples share one scale (t292), and stderr names a panel that
// reads flat on it, as --by's note does (t457): visits of 12,000 beside
// signups of 300 at 800 wide drew signups a sliver and said nothing.
// --same-scale=false keeps each panel's own scale and its numbers, where
// it changed nothing; --same-scale asks for the one, and is not told.
func TestCSVSmallMultiplesSayWhatReadsFlat(t *testing.T) {
	small := []string{"--split", "--type", "bar", "--across", "3", "-w", "800"}
	r := csvIn(funnelCSV, small...)
	if !strings.Contains(r.stderr, "chartshot csv: on the one y scale small multiples share, signups and trials are under a tenth of visits and read as flat: --same-scale=false gives each panel its own, and so does -w 1000, where they are no small multiples\n") {
		t.Errorf("stderr: %s", r.stderr)
	}
	// At the width it names, they are not.
	if wide := csvIn(funnelCSV, append(small, "-w", "1000")...); strings.Contains(wide.stderr, "small multiples") {
		t.Errorf("-w 1000: %s", wide.stderr)
	}
	if r := csvIn(funnelCSV, append(small, "--same-scale")...); strings.Contains(r.stderr, "read as flat") {
		t.Errorf("--same-scale: %s", r.stderr)
	}
	r = csvIn(funnelCSV, append(small, "--same-scale=false")...)
	o := chartOf(optionOf(t, r))
	for n := range 3 {
		y := path(t, o, "yAxis", n).(map[string]any)
		if y["max"] != nil || y["axisLabel"] != nil {
			t.Errorf("--same-scale=false: yAxis %d: %s", n, jsonOf(y))
		}
	}
	if strings.Contains(r.stderr, "small multiples") || strings.Contains(r.stderr, "read as flat") {
		t.Errorf("--same-scale=false: %s", r.stderr)
	}
	// Bars lying along x share an x scale.
	if r := csvIn(funnelCSV, "--split", "--type", "bar-horizontal", "--across", "3", "-w", "800"); !strings.Contains(r.stderr, "on the one x scale small multiples share, signups and trials are under a tenth of visits") {
		t.Errorf("lying: %s", r.stderr)
	}
}
