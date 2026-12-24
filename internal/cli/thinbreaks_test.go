package cli

import (
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
)

// gapped is lines of rows points each on one category axis, or for
// paired as [x, y] points on a time axis, one in every 20 of them a gap,
// each line's its own.
func gapped(lines, rows int, paired bool) ([][]any, string) {
	r := rand.New(rand.NewPCG(1, 2))
	names, ys, series := make([]string, rows), make([][]any, lines), make([]any, lines)
	for i := range names {
		names[i] = fmt.Sprintf("r%d", i)
	}
	for l := range ys {
		ys[l] = make([]any, rows)
		data := make([]any, rows)
		for i := range rows {
			if r.IntN(20) > 0 {
				ys[l][i] = float64(r.IntN(1000))
			}
			data[i] = ys[l][i]
			if paired {
				data[i] = []any{i, ys[l][i]}
			}
		}
		series[l] = map[string]any{"type": "line", "name": fmt.Sprintf("s%d", l), "data": data}
	}
	x := map[string]any{"type": "category", "data": names}
	if paired {
		x = map[string]any{"type": "time"}
	}
	b, _ := json.Marshal(map[string]any{"xAxis": x, "yAxis": map[string]any{}, "series": series})
	return ys, string(b)
}

// flawsOf is how many breaks of the line ys, kept at rows alone, are
// joined across, and how many of its points stand alone between two gaps
// where the line has a point beside them.
func flawsOf(ys []any, rows []int) (joined, alone int) {
	gapIn := func(from, to int) bool { return slices.Contains(ys[from:to], nil) }
	for i, r := range rows {
		if ys[r] == nil {
			continue
		}
		if i+1 < len(rows) && ys[rows[i+1]] != nil && gapIn(r, rows[i+1]) {
			joined++
		}
		before, after := i == 0 || ys[rows[i-1]] == nil, i+1 == len(rows) || ys[rows[i+1]] == nil
		beside := r > 0 && ys[r-1] != nil || r+1 < len(ys) && ys[r+1] != nil
		if before && after && beside {
			alone++
		}
	}
	return joined, alone
}

// A line cut to fewer points breaks wherever a point it keeps and the
// next had a gap between them: only the first gap of a run was kept, and
// a null further on was drawn across (t562). Nor is a point kept left
// alone between two gaps, where nothing of it is drawn.
func TestThinDrawsAcrossNoBreak(t *testing.T) {
	const rows = 6000
	for _, c := range []struct {
		lines, n int
		paired   bool
	}{{1, 100, false}, {1, 1000, false}, {1, 5000, false}, {1, 1000, true}, {3, 1000, false}} {
		ys, option := gapped(c.lines, rows, c.paired)
		inTempDir(t, map[string]string{"long.json": option})
		r := chartshot("thin", "long.json", "-n", fmt.Sprint(c.n))
		if r.code != 0 || strings.Contains(r.stderr, "joined across") {
			t.Fatalf("%+v: exit %d, %s", c, r.code, r.stderr)
		}
		kept := keptOf(t, r.stdout)
		if len(kept) > 3*c.n || len(kept) == rows {
			t.Errorf("%+v: %d rows kept", c, len(kept))
		}
		for l := range ys {
			if joined, alone := flawsOf(ys[l], kept); joined > 0 || alone > 0 {
				t.Errorf("%+v, line %d: %d breaks joined across, %d points alone", c, l, joined, alone)
			}
		}
	}
	// Five lines that each break at rows of their own, cut to few: at most
	// twice -n rows, and the breaks left out are counted.
	ys, option := gapped(5, rows, false)
	inTempDir(t, map[string]string{"long.json": option})
	r := chartshot("thin", "long.json", "-n", "300")
	kept, all := keptOf(t, r.stdout), 0
	for l := range ys {
		joined, _ := flawsOf(ys[l], kept)
		all += joined
	}
	// csv -o FILE.png, which cuts them to fit, says so too.
	_, longer := gapped(5, 20000, false)
	if _, notes := thinnedToDraw(longer); len(notes) != 2 || !strings.HasSuffix(notes[1], " breaks are joined across, as the lines share rows and break at different ones: --split cuts each line by itself") {
		t.Errorf("to draw: %q", notes)
	}
	if len(kept) > 600 || all == 0 || !strings.Contains(r.stderr, fmt.Sprintf(": %d breaks are joined across, where lines that share rows break at different ones: a larger -n, or fewer lines together, keeps them\n", all)) {
		t.Errorf("%d rows, %d breaks joined across: %s", len(kept), all, r.stderr)
	}
}

// keptOf is the rows of a gapped option that text, it thinned, keeps.
func keptOf(t *testing.T, text string) []int {
	t.Helper()
	var o struct {
		XAxis  struct{ Data []string }
		Series []struct{ Data []json.RawMessage }
	}
	if err := json.Unmarshal([]byte(text), &o); err != nil {
		t.Fatal(err)
	}
	rows := make([]int, max(len(o.XAxis.Data), len(o.Series[0].Data)))
	for i := range rows {
		if o.XAxis.Data != nil {
			fmt.Sscanf(o.XAxis.Data[i], "r%d", &rows[i])
			continue
		}
		var point []*float64
		if err := json.Unmarshal(o.Series[0].Data[i], &point); err != nil {
			t.Fatal(err)
		}
		rows[i] = int(*point[0])
	}
	return rows
}

// A row a mark names is kept: a line or a band at a name cut from the
// axis was not drawn, and one at a row by its number stood at another
// (t562).
func TestThinKeepsTheRowsMarksStandAt(t *testing.T) {
	_, option := gapped(1, 6000, false)
	marked := strings.Replace(option, `"type":"line"`, `"type":"line",
		"markLine":{"data":[{"name":"here","xAxis":"r4321"},{"xAxis":1234},[{"coord":["r77",3]},{"coord":[78,4]}],{"yAxis":5},{"type":"max"}]},
		"markArea":{"data":[[{"xAxis":"r1000"},{"xAxis":"r1503"}]]},
		"markPoint":{"data":[{"coord":[4987,2]}]}`, 1)
	inTempDir(t, map[string]string{"long.json": marked})
	r := chartshot("thin", "long.json", "-n", "50")
	kept := keptOf(t, r.stdout)
	at := func(row int) int { return slices.Index(kept, row) }
	for _, row := range []int{4321, 1234, 77, 78, 1000, 1503, 4987} {
		if at(row) < 0 {
			t.Errorf("row %d is cut", row)
		}
	}
	o := optionOf(t, r)
	for want, got := range map[string]string{
		fmt.Sprintf(`[{"name":"here","xAxis":"r4321"},{"xAxis":%d},[{"coord":["r77",3]},{"coord":[%d,4]}],{"yAxis":5},{"type":"max"}]`, at(1234), at(78)): jsonOf(path(t, o, "series", 0, "markLine", "data")),
		`[[{"xAxis":"r1000"},{"xAxis":"r1503"}]]`:   jsonOf(path(t, o, "series", 0, "markArea", "data")),
		fmt.Sprintf(`[{"coord":[%d,2]}]`, at(4987)): jsonOf(path(t, o, "series", 0, "markPoint", "data")),
	} {
		if got != want {
			t.Errorf("marks:\n got %s\nwant %s", got, want)
		}
	}
	// A dot on a line of [x, y] points is at one of them.
	_, option = gapped(1, 6000, true)
	inTempDir(t, map[string]string{"long.json": strings.Replace(option, `"type":"line"`, `"type":"line","markPoint":{"data":[{"coord":[4987,2]}]}`, 1)})
	r = chartshot("thin", "long.json", "-n", "50")
	if kept := keptOf(t, r.stdout); !slices.Contains(kept, 4987) || !strings.Contains(r.stdout, `{"coord":[4987,2]}`) {
		t.Errorf("a dot's own point is cut, of %d", len(kept))
	}
	// Marks that stand at no row are as they are.
	for _, marks := range []string{`{"data":[{"xAxis":[1]},{"xAxis":{"a":1}},{"xAxis":null},{"xAxis":-1},{"xAxis":99999},{"xAxis":1.5},{"xAxis":"none"},{"coord":[]},{"coord":[[1],2]}]}`, `[1,2]`, `"x"`, `null`} {
		_, option := gapped(1, 500, false)
		inTempDir(t, map[string]string{"long.json": strings.Replace(option, `"type":"line"`, `"type":"line","markLine":`+marks, 1)})
		if r := chartshot("thin", "long.json", "-n", "20"); r.code != 0 || !strings.Contains(r.stdout, `"markLine":`+marks) {
			t.Errorf("%s: exit %d, %s", marks, r.code, r.stderr)
		}
	}
}
