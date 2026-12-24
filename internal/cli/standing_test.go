package cli

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

// A band or a comment on a row whose name along x is on rows before it
// too stands at its own row (t546): the server takes a name for the first
// of its rows, so a peak in the sixth week of Mon to Sun was marked in
// the first, and two comments on two Tuesdays were one on the first.
func TestCSVMarksARowOfARepeatedNameAtItsPlace(t *testing.T) {
	var week, noted strings.Builder
	week.WriteString("day,v\n")
	noted.WriteString("day,v,note\n")
	for r := range 56 {
		day := []string{"Mon", "Tue", "Wed", "Thu", "Fri", "Sat", "Sun"}[r%7]
		v, note := 5, map[int]string{8: "patch", 15: "outage", 3: "move"}[r]
		if r >= 36 && r <= 39 {
			v = 9
		}
		fmt.Fprintf(&week, "%s,%d\n", day, v)
		fmt.Fprintf(&noted, "%s,%d,%s\n", day, v, note)
	}
	r := csvIn(week.String(), "--type", "line", "--limit", "8")
	if got := jsonOf(path(t, optionOf(t, r), "series", 0, "markArea", "data", 0)); got != `[{"itemStyle":{"color":"rgba(216,49,46,0.18)"},"xAxis":36},{"xAxis":40}]` {
		t.Errorf("the peak's band: %s\n%s", got, r.stderr)
	}
	r = csvIn(noted.String(), "--type", "line", "--mark-from", "note", "-w", "1200")
	if got := jsonOf(path(t, chartOf(optionOf(t, r)), "series", 0, "markLine", "data")); got != `[{"name":"move","xAxis":"Thu"},{"name":"patch","xAxis":8},{"name":"outage","xAxis":15}]` {
		t.Errorf("the comments: %s\n%s", got, r.stderr)
	}
	// A name on one row, and a mark by hand, are as they were.
	r = csvIn("m,v\nJan,1\nFeb,9\nMar,9\nApr,2\n", "--type", "line", "--limit", "8", "--mark", "Feb=x", "--labels", "all")
	if strings.Contains(r.stdout, `"xAxis": 1`) || !strings.Contains(r.stdout, `"xAxis": "Feb"`) {
		t.Errorf("names once each: %s", r.stdout)
	}
}

// A band on an axis of numbers is at its number and not its text, and a
// mark there under numbers written at each point is as wide as the
// point's place (t571): "1,900" is no number to the server, and a band
// from 16 to 16 is nothing.
func TestCSVMarksAnAxisOfNumbersByItsNumbers(t *testing.T) {
	var b strings.Builder
	b.WriteString("step,v\n")
	for n := range 40 {
		v := 5
		if n >= 10 && n < 15 {
			v = 9
		}
		fmt.Fprintf(&b, "\"%d,%03d\",%d\n", 1+n/10, n%10*100, v)
	}
	r := csvIn(b.String(), "--type", "line", "--limit", "8")
	if got := jsonOf(path(t, optionOf(t, r), "series", 0, "markArea", "data", 0)); !strings.Contains(got, `"xAxis":2000}`) || !strings.Contains(got, `{"xAxis":2500}]`) {
		t.Errorf("the band: %s\n%s", got, r.stderr)
	}
	const few = "x,v\n4,1\n8,2\n16,3\n20,2\n"
	for mark, want := range map[string]string{
		"16=foo": `[[{"name":"foo","xAxis":12},{"xAxis":18}]]`,
		"4=foo":  `[[{"name":"foo"},{"xAxis":6}]]`,
		"20=foo": `[[{"name":"foo","xAxis":18},{}]]`,
	} {
		r := csvIn(few, "--type", "line", "--labels", "all", "--mark", mark)
		if got := jsonOf(path(t, optionOf(t, r), "series", 0, "markArea", "data")); got != want {
			t.Errorf("%s: %s, want %s\n%s", mark, got, want, r.stderr)
		}
	}
}

// thin moves a mark that stands at a row by its number to where the row
// is among those kept, and leaves one at a name as it is.
func TestThinMovesAMarkWithItsRow(t *testing.T) {
	names, values := make([]string, 400), make([]float64, 400)
	for r := range names {
		names[r], values[r] = []string{"Mon", "Tue", "Wed"}[r%3], 1
	}
	values[300] = 9
	option, _ := json.Marshal(map[string]any{
		"xAxis": map[string]any{"type": "category", "data": names},
		"yAxis": map[string]any{},
		"series": []any{map[string]any{"type": "line", "data": values,
			"markLine": map[string]any{"data": []any{map[string]any{"name": "a < b", "xAxis": 300}, map[string]any{"xAxis": "Mon"}}},
			"markArea": map[string]any{"data": []any{[]any{map[string]any{"xAxis": 300}, map[string]any{"xAxis": 399}}}}}},
	})
	o, err := parseThin(option)
	if err != nil {
		t.Fatal(err)
	}
	text, _ := o.thin(option, 20)
	var thinned map[string]any
	if err := json.Unmarshal([]byte(text), &thinned); err != nil {
		t.Fatalf("%v\n%s", err, text)
	}
	data := path(t, thinned, "series", 0, "data").([]any)
	at := int(path(t, thinned, "series", 0, "markLine", "data", 0, "xAxis").(float64))
	if len(data) >= 400 || data[at] != 9.0 || path(t, thinned, "series", 0, "markLine", "data", 0, "name") != "a < b" {
		t.Errorf("the mark is at %d of %d, where the line is %v", at, len(data), data[at])
	}
	if got := path(t, thinned, "series", 0, "markLine", "data", 1, "xAxis"); got != "Mon" {
		t.Errorf("a mark at a name moved to %v", got)
	}
	if from, to := path(t, thinned, "series", 0, "markArea", "data", 0, 0, "xAxis"), path(t, thinned, "series", 0, "markArea", "data", 0, 1, "xAxis"); from != float64(at) || to != float64(len(data)-1) {
		t.Errorf("the band is from %v to %v of %d", from, to, len(data))
	}
}
