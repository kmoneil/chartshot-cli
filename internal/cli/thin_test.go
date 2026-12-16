package cli

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/kmoneil/chartshot-cli/internal/api"
	"github.com/kmoneil/chartshot-cli/internal/exitcode"
	"github.com/kmoneil/chartshot-cli/internal/report"
)

// longLines is an option of lines on one category axis, rows long, each
// a wave with a spike up at row rows/3 and down at 2*rows/3, and the
// last line broken (null) for ten rows from rows/2.
func longLines(rows, lines int) string {
	days := make([]string, rows)
	for i := range days {
		days[i] = fmt.Sprintf("d%d", i)
	}
	series := make([]map[string]any, lines)
	for l := range series {
		data := make([]any, rows)
		for i := range data {
			v := math.Round(100+20*math.Sin(float64(i)/40+float64(l))) + float64(l*50)
			switch {
			case i == rows/3:
				v += 500
			case i == 2*rows/3:
				v -= 500
			}
			data[i] = v
			if l == lines-1 && i >= rows/2 && i < rows/2+10 {
				data[i] = nil
			}
		}
		series[l] = map[string]any{"name": fmt.Sprintf("s%d", l), "type": "line", "stack": "all", "data": data}
	}
	b, _ := json.MarshalIndent(map[string]any{
		"title": map[string]any{"text": "Long"}, "xAxis": map[string]any{"type": "category", "data": days},
		"yAxis": map[string]any{}, "series": series,
	}, "", "  ")
	return string(b)
}

// thinned is the option thin printed: each series' data, and the x axis's.
type thinned struct {
	XAxis struct {
		Data []string `json:"data"`
	} `json:"xAxis"`
	Series []struct {
		Data []*float64 `json:"data"`
	} `json:"series"`
}

func parseThinned(t *testing.T, text string) thinned {
	t.Helper()
	var o thinned
	if err := json.Unmarshal([]byte(text), &o); err != nil {
		t.Fatalf("%v:\n%s", err, text)
	}
	return o
}

// A long line keeps its first and last points, every peak and dip, and
// where it breaks; lines on one axis keep the same rows, each point
// beside its own label (t70).
func TestThinCutsLongLinesAndKeepsWhatTheyShow(t *testing.T) {
	const rows = 2000
	inTempDir(t, map[string]string{"long.json": longLines(rows, 2)})
	r := chartshot("thin", "long.json", "-n", "100")
	if r.code != 0 {
		t.Fatalf("%+v", r)
	}
	o := parseThinned(t, r.stdout)
	kept := o.XAxis.Data
	if len(kept) < 60 || len(kept) > 110 || kept[0] != "d0" || kept[len(kept)-1] != fmt.Sprintf("d%d", rows-1) {
		t.Errorf("%d rows kept, %v ... %v", len(kept), kept[:min(3, len(kept))], kept[max(0, len(kept)-3):])
	}
	for _, at := range []int{rows / 3, 2 * rows / 3, rows / 2} {
		if !slices.Contains(kept, fmt.Sprintf("d%d", at)) {
			t.Errorf("row %d (a spike, a dip or a break) was cut", at)
		}
	}
	for l, s := range o.Series {
		if len(s.Data) != len(kept) {
			t.Fatalf("series[%d] has %d points, its axis %d", l, len(s.Data), len(kept))
		}
		for k, v := range s.Data {
			row, _ := strconv.Atoi(strings.TrimPrefix(kept[k], "d"))
			broken := l == 1 && row >= rows/2 && row < rows/2+10
			if broken != (v == nil) {
				t.Errorf("series[%d] at %s: %v", l, kept[k], v)
			}
		}
	}
	if !slices.Contains(o.Series[1].Data, nil) {
		t.Error("series[1]'s break was cut, so its line would be drawn across it")
	}
	if !strings.Contains(r.stderr, "chartshot thin: series[0] (s0) and series[1] (s1), on xAxis[0]: 2000 rows to ") ||
		!strings.Contains(r.stderr, "chartshot thin: the option is ") {
		t.Errorf("stderr:\n%s", r.stderr)
	}
}

// With no -n, thin keeps about the most points that fit 62 KB, as the
// server measures it, 2 KB under its 64 KB for an edit after (t375),
// and says how many that is, so it can be asked for again.
func TestThinWithNoNFitsTheServersSize(t *testing.T) {
	inTempDir(t, map[string]string{"long.json": longLines(12000, 1)})
	r := chartshot("thin", "long.json")
	if r.code != 0 || sentSize(r.stdout) > freeOption-thinHeadroom || sentSize(r.stdout) < freeOption*9/10 {
		t.Fatalf("exit %d, %d bytes\n%s", r.code, len(r.stdout), r.stderr)
	}
	m := regexp.MustCompile(`chartshot thin: -n (\d+), about the most that fit 62 KB, 2 KB under the 64 KB left for an edit\n`).FindStringSubmatch(r.stderr)
	if m == nil {
		t.Fatalf("stderr:\n%s", r.stderr)
	}
	if again := chartshot("thin", "long.json", "-n", m[1]); again.stdout != r.stdout {
		t.Errorf("-n %s is not what thin chose", m[1])
	}
}

// What thin does not cut it leaves as it is, and says so: bars, and the
// lines on an axis with bars on it.
func TestThinLeavesBarsAndSaysSo(t *testing.T) {
	var data []string
	for i := range 12000 {
		data = append(data, strconv.Itoa(i%97))
	}
	mixed := `{"xAxis": {"type": "category"}, "yAxis": {}, "series": [{"type": "bar", "data": [` + strings.Join(data, ",") +
		`]}, {"type": "line", "data": [` + strings.Join(data, ",") + `]}]}`
	inTempDir(t, map[string]string{"mixed.json": mixed})
	r := chartshot("thin", "mixed.json")
	if r.code != exitcode.Warnings.Int() || r.stdout != mixed ||
		!strings.Contains(r.stderr, "chartshot thin: xAxis[0]'s 12000 rows are left as they are: series[0] on it is a bar, and thin cuts only lines\n") ||
		!strings.Contains(r.stderr, "no line here can be cut") {
		t.Errorf("%+v", r)
	}
}

// The size thin goes by is the option's compact, as render sends it: an
// option indented past 64 KB that fits written compact is cut nothing
// (t236), and is printed as it is.
func TestThinMeasuresTheOptionCompact(t *testing.T) {
	var data []string
	for i := range 4000 {
		data = append(data, "\n                "+strconv.Itoa(1000+i))
	}
	indented := "{\n    \"xAxis\": {\n        \"type\": \"category\"\n    },\n    \"yAxis\": {},\n    \"series\": [\n        {\n            \"type\": \"line\",\n            \"data\": [" +
		strings.Join(data, ",") + "\n            ]\n        }\n    ]\n}\n"
	if len(indented) <= freeOption {
		t.Fatalf("the option is %d bytes, which does not test it", len(indented))
	}
	inTempDir(t, map[string]string{"indented.json": indented})
	r := chartshot("thin", "indented.json")
	want := fmt.Sprintf("chartshot thin: the option is %d bytes, within the 64 KB the server takes without an account: nothing cut\n", len(api.Compact([]byte(indented))))
	if r != (result{0, indented, want}) {
		t.Errorf("exit %d, %d bytes out\n%s", r.code, len(r.stdout), r.stderr)
	}
}

// An option that fits is printed as it is, byte for byte.
func TestThinOfAnOptionThatFitsIsTheOption(t *testing.T) {
	inTempDir(t, map[string]string{"bars.json": bars})
	r := chartshot("thin", "bars.json")
	if r != (result{0, bars, "chartshot thin: the option is 102 bytes, within the 64 KB the server takes without an account: nothing cut\n"}) {
		t.Errorf("%+v", r)
	}
}

// --json carries the option thinned and the notes; -o writes the option
// to a file and prints its path.
func TestThinWritesJSONAndFiles(t *testing.T) {
	inTempDir(t, map[string]string{"long.json": longLines(500, 1)})
	o := parseObject(t, "--json", chartshot("thin", "long.json", "-n", "50", "--json"))
	var got struct {
		Option thinned  `json:"option"`
		Notes  []string `json:"notes"`
	}
	if err := json.Unmarshal([]byte(o.raw), &got); err != nil {
		t.Fatal(err)
	}
	if n := len(got.Option.Series[0].Data); n < 20 || n > 60 || len(got.Notes) != 2 || !strings.HasPrefix(got.Notes[0], "series[0] (s0), on xAxis[0]: 500 rows to ") {
		t.Errorf("%d points; notes %q", n, got.Notes)
	}
	if r := chartshot("thin", "long.json", "-n", "50", "-o", "short.json"); r.code != 0 || r.stdout != "short.json\n" {
		t.Errorf("%+v", r)
	}
	if text, err := os.ReadFile("short.json"); err != nil || len(parseThinned(t, string(text)).Series[0].Data) > 60 {
		t.Errorf("%v: %s", err, text)
	}
}

func TestThinCalledWronglyWritesNothing(t *testing.T) {
	inTempDir(t, map[string]string{"long.json": longLines(500, 1), "list.json": "[1, 2]"})
	for _, c := range []struct {
		argv []string
		code exitcode.Code
		says string
	}{
		{[]string{"thin"}, exitcode.Usage, "needs the option to thin: a file, or - for stdin"},
		// As validate, url and csv say it, the extra ones echoed (t98).
		{[]string{"thin", "long.json", "list.json"}, exitcode.Usage, "thins one option a call, and was given 2: long.json list.json"},
		{[]string{"thin", "long.json", "-n", "3"}, exitcode.Usage, "-n is 4 or more"},
		{[]string{"thin", "long.json", "-o", "long.png"}, exitcode.Usage, "names an image"},
		{[]string{"thin", "long.json", "-o", "long.json"}, exitcode.Usage, "would be overwritten"},
		{[]string{"thin", "list.json"}, exitcode.MalformedInput, "The option cannot be thinned: the option is not a JSON object (" + report.CodeInvalidOption + ")"},
	} {
		r := chartshot(c.argv...)
		if r.code != c.code.Int() || r.stdout != "" || !strings.Contains(r.stderr, c.says) {
			t.Errorf("%q: %+v", c.argv, r)
		}
	}
	if text, _ := os.ReadFile("long.json"); string(text) != longLines(500, 1) {
		t.Error("long.json was written over")
	}
}

// A series whose xAxisIndex is below 0 names no axis: thin leaves it as
// it is, saying so when it is long, and does not fall over (t88).
func TestThinLeavesASeriesWithANegativeAxis(t *testing.T) {
	short := `{"series":[{"type":"line","xAxisIndex":-1,"data":[1,2]}]}`
	var points []string
	for i := range 300 {
		points = append(points, strconv.Itoa(i%13))
	}
	long := `{"xAxis":{"type":"category"},"yAxis":{},"series":[{"type":"line","xAxisIndex":-2,"data":[` + strings.Join(points, ",") + `]}]}`
	inTempDir(t, map[string]string{"short.json": short, "long.json": long})
	if r := chartshot("thin", "short.json"); r.code != 0 || r.stdout != short {
		t.Errorf("%+v", r)
	}
	r := chartshot("thin", "long.json", "-n", "50")
	if r.code != 0 || r.stdout != long ||
		!strings.Contains(r.stderr, "chartshot thin: series[0], a line of 300 points, is left as it is: its xAxisIndex -2 names no axis\n") {
		t.Errorf("%+v", r)
	}
}

// A line that breaks still breaks: where it has no value, a gap is kept,
// or the line would be drawn across it.
func TestThinKeepsWhereALineBreaks(t *testing.T) {
	inTempDir(t, map[string]string{"long.json": longLines(2000, 1)})
	r := chartshot("thin", "long.json", "-n", "100")
	if o := parseThinned(t, r.stdout); r.code != 0 || !slices.Contains(o.Series[0].Data, nil) {
		t.Errorf("no gap kept: %+v", r)
	}
}

// An option thin cannot bring under 64 KB, of bars it leaves as they
// are, exits 4: it said the option was still too large, and exited 0
// (t237). With -n, the size asked may be an account's.
func TestThinExitsFourWhenItCannotFit(t *testing.T) {
	var b strings.Builder
	b.WriteString(`{"xAxis":{"type":"category"},"yAxis":{},"series":[{"type":"bar","data":[`)
	for i := range 16000 {
		if i > 0 {
			b.WriteString(",")
		}
		fmt.Fprintf(&b, "%d", 1000+i)
	}
	b.WriteString("]}]}")
	inTempDir(t, map[string]string{"bars.json": b.String()})
	if r := chartshot("thin", "bars.json"); r.code != exitcode.Warnings.Int() || !strings.Contains(r.stderr, "past the 64 KB") {
		t.Errorf("no -n: exit %d, %s", r.code, r.stderr)
	}
	if r := chartshot("thin", "bars.json", "-n", "100"); r.code != 0 {
		t.Errorf("-n: exit %d, %s", r.code, r.stderr)
	}
	// A device is written as it is, not by a file beside it (t237).
	if runtime.GOOS != "windows" {
		if r := chartshot("thin", "bars.json", "-n", "100", "-o", "/dev/null"); r.code != 0 || r.stdout != "/dev/null\n" {
			t.Errorf("-o /dev/null: %+v", r)
		}
	}
}
