package cli

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/kmoneil/chartshot-cli/internal/exitcode"
	"github.com/kmoneil/chartshot-cli/internal/report"
)

// Three charts as csv writes them: lines with a title and a legend, a
// pie under a centred title, and a heatmap whose grid is in percents and
// whose colour scale is centred under it.
const (
	panelLines = `{"title": {"text": "Lines", "left": 16, "top": 12}, "legend": {"top": 12, "right": 16},
		"grid": {"left": 16, "right": 24, "top": 52, "bottom": 44, "containLabel": true},
		"xAxis": {"type": "category", "data": ["a", "b"]}, "yAxis": {"type": "value"},
		"series": [{"name": "pro", "type": "line", "data": [1, 2]}, {"name": "free", "type": "line", "data": [3, 4]}]}`
	panelPie = `{"title": {"text": "Share", "left": "center", "top": 12},
		"series": [{"type": "pie", "radius": ["38%", "62%"], "center": ["50%", "55%"], "data": [{"name": "a", "value": 1}, {"name": "b", "value": 2}]}]}`
	panelHeat = `{"grid": {"left": "10%", "right": "5%", "top": 52, "bottom": 56},
		"xAxis": {"type": "category", "data": ["9", "10"]}, "yAxis": {"type": "category", "data": ["Mon"]},
		"visualMap": {"min": 0, "max": 7, "orient": "horizontal", "left": "center", "bottom": 8, "itemHeight": 160, "text": ["7", "0"]},
		"series": [{"type": "heatmap", "data": [[0, 0, 3], [1, 0, 5]]}]}`
)

// figureOf is the figure panels printed: its option, and the body's
// width and height.
func figureOf(t *testing.T, r result) (option map[string]any, width, height float64) {
	t.Helper()
	body := optionOf(t, r)
	option, _ = body["option"].(map[string]any)
	if option == nil {
		t.Fatalf("panels printed no body with an option:\n%s", r.stdout)
	}
	width, _ = body["width"].(float64)
	height, _ = body["height"].(float64)
	return option, width, height
}

// Each chart is moved into its cell of a grid, two across for three
// files and each cell 600 by 400: a place in pixels by the cell's
// corner, one against the right or the bottom by the figure's, a percent
// of the cell, and a part centred by a word by its own width, as the
// server draws it (t258). An axis counts its grid, a series its axes and
// a colour scale its series from the figure's.
func TestPanelsLayEachChartInACell(t *testing.T) {
	inTempDir(t, map[string]string{"lines.json": panelLines, "pie.json": panelPie, "heat.json": panelHeat})
	r := chartshot("panels", "lines.json", "pie.json", "heat.json")
	o, width, height := figureOf(t, r)
	if width != 1200 || height != 800 || !strings.HasPrefix(r.stderr, "chartshot panels: 3 panels, 2 across and 2 down, each 600 by 400, in a figure 1200 by 800\n") {
		t.Errorf("figure %v by %v; stderr %q", width, height, r.stderr)
	}
	for _, c := range []struct {
		name string
		at   []any
		want string
	}{
		{"the first chart's title, by its cell's corner", []any{"title", 0}, `{"left":16,"text":"Lines","top":12}`},
		{"its legend, against the figure's right, with its own names", []any{"legend", 0}, `{"data":["pro","free"],"right":616,"top":12}`},
		{"its grid", []any{"grid", 0}, `{"bottom":444,"containLabel":true,"left":16,"right":624,"top":52}`},
		{"a title centred in the second cell by its width", []any{"title", 1}, `{"left":869.99,"text":"Share","top":12}`},
		{"a pie's centre and radius, percents of its cell", []any{"series", 2, "center"}, `[900,220]`},
		{"its radius, of half the cell's shorter side", []any{"series", 2, "radius"}, `[76,124]`},
		{"a grid in percents, in the third cell, down a row, its labels kept inside that cell", []any{"grid", 1}, `{"bottom":56,"left":60,"outerBounds":{"bottom":0,"left":0,"right":600,"top":400},"right":630,"top":452}`},
		{"its x axis counts the figure's grids", []any{"xAxis", 1, "gridIndex"}, `1`},
		{"its series the figure's axes", []any{"series", 3, "xAxisIndex"}, `1`},
		{"and its y axis", []any{"series", 3, "yAxisIndex"}, `1`},
		{"a colour scale centred by its bar and its texts", []any{"visualMap", 0, "left"}, `188.33`},
		{"against the figure's bottom", []any{"visualMap", 0, "bottom"}, `8`},
		{"and of its own chart's series alone", []any{"visualMap", 0, "seriesIndex"}, `[3]`},
	} {
		if got := jsonOf(path(t, o, c.at...)); got != c.want {
			t.Errorf("%s: %s, want %s", c.name, got, c.want)
		}
	}
	// The first chart's axes and series are the figure's first: nothing
	// is written where nothing is before them.
	for _, at := range [][]any{{"xAxis", 0}, {"series", 0}} {
		if e := path(t, o, at...).(map[string]any); e["gridIndex"] != nil || e["xAxisIndex"] != nil {
			t.Errorf("%v counts from 0 in words: %s", at, jsonOf(e))
		}
	}
	if len(path(t, o, "series").([]any)) != 4 || o["color"] != nil {
		t.Errorf("series %s, color %v", jsonOf(o["series"]), o["color"])
	}
}

// A part that names no place is given the one the server gives it by
// itself, written out, since in a figure that place is the cell's and
// not the image's: measured on the server's drawings, a part's place
// left out and written out drawn the same (t258's notes).
func TestPanelsGiveAPartWithNoPlaceTheServers(t *testing.T) {
	inTempDir(t, map[string]string{
		"first.json": `{"series": [{"type": "line", "data": [1]}], "xAxis": {"type": "category", "data": ["a"]}, "yAxis": {}}`,
		"bare.json": `{"title": {"text": "Title"}, "legend": {}, "xAxis": {"type": "category", "data": ["a"]}, "yAxis": {},
			"series": [{"name": "pro", "type": "bar", "data": [1]}]}`,
		"round.json": `{"series": [{"type": "pie", "data": [{"name": "a", "value": 1}]}, {"type": "gauge", "data": [{"value": 5}]}, {"type": "sunburst", "data": []}],
			"radar": {"indicator": [{"name": "x"}]}, "polar": {}, "angleAxis": {}, "radiusAxis": {}}`,
		"boxes.json": `{"visualMap": {"min": 0, "max": 1}, "series": [{"type": "funnel", "data": []}, {"type": "sankey", "data": [], "links": []}, {"type": "treemap", "data": []}]}`,
	})
	o, width, height := figureOf(t, chartshot("panels", "first.json", "bare.json", "round.json", "boxes.json"))
	if width != 1200 || height != 800 {
		t.Fatalf("figure %v by %v", width, height)
	}
	for _, c := range []struct {
		name string
		at   []any
		want string
	}{
		{"a grid, its labels kept inside its cell as the server keeps them inside an image", []any{"grid", 1}, `{"bottom":480,"left":690,"outerBounds":{"bottom":400,"left":600,"right":0,"top":0},"right":60,"top":65}`},
		{"a title, centred at the top", []any{"title", 0}, `{"left":876.5,"text":"Title","top":15}`},
		{"a legend, centred at the bottom", []any{"legend", 0}, `{"bottom":415,"data":["pro"],"left":871.33}`},
		{"a pie, at half the cell's shorter side", []any{"series", 2}, `{"center":[300,600],"data":[{"name":"a","value":1}],"radius":[0,100],"type":"pie"}`},
		{"a gauge", []any{"series", 3, "radius"}, `150`},
		{"a sunburst", []any{"series", 4, "radius"}, `[0,150]`},
		{"a radar", []any{"radar", 0}, `{"center":[300,600],"indicator":[{"name":"x"}],"radius":100}`},
		{"a polar", []any{"polar", 0}, `{"center":[300,600],"radius":160}`},
		{"a colour scale, at the bottom left", []any{"visualMap", 0}, `{"bottom":0,"left":600,"max":1,"min":0,"seriesIndex":[5,6,7]}`},
		{"a funnel", []any{"series", 5}, `{"bottom":65,"data":[],"left":680,"right":80,"top":460,"type":"funnel"}`},
		{"a sankey, in percents of its cell", []any{"series", 6}, `{"bottom":20,"data":[],"left":630,"links":[],"right":120,"top":420,"type":"sankey"}`},
		{"a treemap", []any{"series", 7}, `{"bottom":50,"data":[],"left":620,"right":20,"top":450,"type":"treemap"}`},
	} {
		if got := jsonOf(path(t, o, c.at...)); got != c.want {
			t.Errorf("%s: %s, want %s", c.name, got, c.want)
		}
	}
}

// What counts another part by its place in a list counts from the
// figure's: an angle axis its polar, a radar series its radar, a series
// its dataset, a dataset the one it is made from, and a zoom its axes.
// A series counts only into a part its own chart has.
func TestPanelsCountEachPartFromTheFigures(t *testing.T) {
	const turned = `{"polar": {"radius": "60%"}, "angleAxis": {"type": "category"}, "radiusAxis": {},
		"radar": {"indicator": [{"name": "x"}], "radius": "40%"},
		"dataset": [{"source": [[1, 2]]}, {"fromDatasetIndex": 0, "transform": {"type": "sort"}}],
		"xAxis": {}, "yAxis": {}, "grid": {"left": 10, "right": 10, "top": 10, "bottom": 10},
		"dataZoom": [{"type": "inside", "start": 10}, {"type": "inside", "yAxisIndex": [0]}],
		"series": [{"type": "bar", "coordinateSystem": "polar"}, {"type": "radar", "data": [{"value": [1]}]}, {"type": "line", "datasetIndex": 1}, {"type": "pie", "data": []}]}`
	inTempDir(t, map[string]string{"a.json": turned, "b.json": turned})
	o, _, _ := figureOf(t, chartshot("panels", "a.json", "b.json"))
	for _, c := range []struct {
		name string
		at   []any
		want string
	}{
		{"the second chart's angle axis", []any{"angleAxis", 1, "polarIndex"}, `1`},
		{"its radius axis", []any{"radiusAxis", 1, "polarIndex"}, `1`},
		{"its bars on a polar, of its chart's first dataset for want of data", []any{"series", 4}, `{"coordinateSystem":"polar","datasetIndex":2,"polarIndex":1,"type":"bar"}`},
		{"its radar series", []any{"series", 5, "radarIndex"}, `1`},
		{"its line, by its axes and its dataset", []any{"series", 6}, `{"datasetIndex":3,"type":"line","xAxisIndex":1,"yAxisIndex":1}`},
		{"a pie counts into nothing", []any{"series", 7}, `{"center":[900,200],"data":[],"radius":[0,100],"type":"pie"}`},
		{"a dataset made from another", []any{"dataset", 3, "fromDatasetIndex"}, `2`},
		{"a zoom of no axis is of its chart's first x axis", []any{"dataZoom", 2}, `{"start":10,"type":"inside","xAxisIndex":1}`},
		{"a zoom of a list of axes", []any{"dataZoom", 3, "yAxisIndex"}, `[1]`},
		{"the first chart's zoom, said too", []any{"dataZoom", 0, "xAxisIndex"}, `0`},
	} {
		if got := jsonOf(path(t, o, c.at...)); got != c.want {
			t.Errorf("%s: %s, want %s", c.name, got, c.want)
		}
	}
}

// A dataset made from another that names none is made from the first of
// its own file: the second file's was made from the figure's first, and
// drew the other file's numbers (t559). The shipped histogram is so.
func TestPanelsMakeADatasetFromItsOwnFile(t *testing.T) {
	file := func(v int) string {
		return fmt.Sprintf(`{"xAxis": {}, "yAxis": {}, "dataset": [{"source": [[1, %d]]}, {"transform": {"type": "sort"}}, {"source": [[2, %d]]}, {"transform": {"type": "sort"}, "fromDatasetIndex": 2}],
			"series": [{"type": "line", "datasetIndex": 1}]}`, v, v)
	}
	inTempDir(t, map[string]string{"a.json": file(5), "b.json": file(7), "h.json": chartshot("examples", "bar-histogram").stdout})
	o, _, _ := figureOf(t, chartshot("panels", "a.json", "b.json", "h.json"))
	for n, want := range []string{
		"", "", "", "2",
		"", "4", "", "6",
		"", "8",
	} {
		d := path(t, o, "dataset", n).(map[string]any)
		got := ""
		if at := d["fromDatasetIndex"]; at != nil {
			got = jsonOf(at)
		}
		if got != want {
			t.Errorf("dataset %d is made from %q, want %q", n, got, want)
		}
	}
	for n, want := range []string{"1", "5", "9"} {
		if got := jsonOf(path(t, o, "series", n, "datasetIndex")); got != want {
			t.Errorf("series %d draws dataset %s, want %s", n, got, want)
		}
	}
}

// One legend stands for the figure where every chart has one legend of
// the same names in the same colours, as the series of one table drawn
// from two files have: beside the figure's title where each stood beside
// its chart's. Else each chart keeps its own, with its own names.
func TestPanelsOneLegendWhereNamesAndColoursAgree(t *testing.T) {
	other := strings.NewReplacer("Lines", "Others", `"free"`, `"team"`).Replace(panelLines)
	red := strings.Replace(panelLines, `"name": "pro", "type": "line"`, `"name": "pro", "type": "line", "lineStyle": {"color": "#f00"}`, 1)
	inTempDir(t, map[string]string{"eu.json": panelLines, "us.json": strings.Replace(panelLines, "Lines", "US", 1), "other.json": other, "red.json": red, "pie.json": panelPie})

	r := chartshot("panels", "eu.json", "us.json", "--title", "Regions")
	o, _, height := figureOf(t, r)
	if got := jsonOf(o["legend"]); got != `[{"data":["pro","free"],"right":16,"top":14}]` || height != 446 {
		t.Errorf("one legend: %s, in a figure %v high", got, height)
	}
	if !strings.Contains(r.stderr, "chartshot panels: one legend stands for the figure, every chart having the same names in the same colours: pro, free\n") {
		t.Errorf("stderr %q", r.stderr)
	}
	if got := jsonOf(o["title"]); got != `[{"left":16,"text":"Regions","textStyle":{"fontSize":20},"top":12},{"left":16,"text":"Lines","top":58},{"left":616,"text":"US","top":58}]` {
		t.Errorf("titles under the figure's: %s", got)
	}
	// A title too long for the legend beside it has the legend under it,
	// the cells a row lower (t418): the two were drawn over each other,
	// exit 0, and the server warned.
	long := "Loss by training step, log scale (train: 15-point mean over raw; val: as logged)"
	o, _, height = figureOf(t, chartshot("panels", "eu.json", "us.json", "--title", long, "-w", "800"))
	if got := jsonOf(o["legend"]); got != `[{"data":["pro","free"],"left":16,"top":42}]` || height != 446+26 {
		t.Errorf("under a long title: %s, in a figure %v high", got, height)
	}
	if got := jsonOf(o["title"]); !strings.Contains(got, `{"left":16,"text":"Lines","top":84}`) {
		t.Errorf("the charts' titles under it: %s", got)
	}
	// With no title over the figure, the legend stays where the first
	// chart had it, now the figure's.
	o, _, _ = figureOf(t, chartshot("panels", "eu.json", "us.json"))
	if got := jsonOf(o["legend"]); got != `[{"data":["pro","free"],"right":16,"top":12}]` {
		t.Errorf("one legend, no title: %s", got)
	}

	for name, files := range map[string][]string{
		"other names":           {"eu.json", "other.json"},
		"a name in two colours": {"eu.json", "red.json"},
		"a chart with none":     {"eu.json", "pie.json"},
	} {
		r := chartshot(append([]string{"panels"}, files...)...)
		o, _, _ := figureOf(t, r)
		legends := o["legend"].([]any)
		if strings.Contains(r.stderr, "one legend") || jsonOf(path(t, o, "legend", 0, "right")) != `616` {
			t.Errorf("%s: %s; stderr %q", name, jsonOf(legends), r.stderr)
		}
		if name != "a chart with none" && (len(legends) != 2 || jsonOf(path(t, o, "legend", 1, "right")) != `16`) {
			t.Errorf("%s: each keeps its own: %s", name, jsonOf(legends))
		}
	}
}

// What the server lays out against the image's edges is laid out
// against the cell's, each measured on the server's drawings: a title
// centred by a word has each line centred, so it becomes a title a
// line, each centred by its own width (a subtext stood 97 pixels left
// of its place alone, held by the title's left); a legend too long for
// a row starts another at its chart's edge, so it is given the room it
// had alone, and centred by its widest row; and a grid's labels are
// kept inside the image, so its outer bounds are its cell, or its own
// moved, unless it keeps them inside its own sides or fits nothing.
func TestPanelsLayOutAgainstTheCellWhatTheServerLaysOutAgainstTheImage(t *testing.T) {
	names := `"North America", "South America", "Western Europe", "Eastern Europe", "Middle East", "North Africa", "Southern Africa", "Central Asia"`
	inTempDir(t, map[string]string{
		"a.json": panelPie,
		"lines.json": `{"title": [{"text": "Two\nlines here", "subtext": "by region\nand year", "textStyle": {"fontSize": 24}},
				{"text": "Whole", "subtext": "held by its left", "left": 20, "top": 300}, {"text": "Boxed", "subtext": "in a box", "borderWidth": 1},
				{"text": "Low", "subtext": "by its bottom", "bottom": 5}, {"subtext": "one line"}],
			"legend": [{"top": 10, "data": [` + names + `]}, {"top": 80, "right": 16, "data": [` + names + `]},
				{"top": 150, "left": "10%", "width": "50%", "data": [` + names + `]}, {"orient": "vertical", "left": 0, "top": 0, "data": [` + names + `]}],
			"grid": [{"left": 50, "right": 50, "top": 50, "bottom": 50, "outerBounds": {"left": "5%", "top": 10}},
				{"left": 50, "right": 50, "top": 50, "bottom": 50, "outerBoundsMode": "none"}, {"left": 50, "right": 50, "top": 50, "bottom": 50, "outerBoundsMode": "same"}],
			"series": []}`,
		"wide.json":  `{"grid": {"outerBounds": {"width": 300}}, "series": []}`,
		"words.json": `{"grid": {"outerBounds": {"left": "auto"}}, "series": []}`,
	})
	o, _, _ := figureOf(t, chartshot("panels", "a.json", "lines.json"))
	for _, c := range []struct {
		name string
		at   []any
		want string
	}{
		{"a text's first line", []any{"title", 1}, `{"left":871,"text":"Two","textStyle":{"fontSize":24},"top":15}`},
		{"its second, the font's size under it", []any{"title", 2}, `{"left":838.97,"text":"lines here","textStyle":{"fontSize":24},"top":39}`},
		{"the subtext, a title of its own, the text's size under the top", []any{"title", 3}, `{"left":870.32,"subtext":"by region","textStyle":{"fontSize":24},"top":39}`},
		{"its second line", []any{"title", 4}, `{"left":871.65,"subtext":"and year","textStyle":{"fontSize":24},"top":51}`},
		{"a title held by its left stays whole", []any{"title", 5}, `{"left":620,"subtext":"held by its left","text":"Whole","top":300}`},
		{"one drawn in a box", []any{"title", 6, "subtext"}, `"in a box"`},
		{"one held by its bottom", []any{"title", 7, "subtext"}, `"by its bottom"`},
		{"one of a line", []any{"title", 8}, `{"left":873.99,"subtext":"one line","top":15}`},
		{"a legend's rows, started where its chart ends", []any{"legend", 0, "width"}, `590`},
		{"and centred by the widest", []any{"legend", 0, "left"}, `605`},
		{"held by its right", []any{"legend", 1, "width"}, `574`},
		{"its right", []any{"legend", 1, "right"}, `16`},
		{"a width of its own, in the cell's pixels", []any{"legend", 2, "width"}, `300`},
		{"one down its chart has no rows", []any{"legend", 3, "width"}, `null`},
		{"a grid's own bounds, moved", []any{"grid", 0, "outerBounds"}, `{"bottom":0,"left":630,"right":0,"top":10}`},
		{"a grid that fits nothing", []any{"grid", 1, "outerBounds"}, `null`},
		{"a grid that keeps its labels inside its sides", []any{"grid", 2, "outerBounds"}, `null`},
	} {
		at := c.at[:len(c.at)-1]
		var got any = path(t, o, at...)
		if last, isKey := c.at[len(c.at)-1].(string); isKey {
			got = got.(map[string]any)[last]
		} else {
			got = path(t, o, c.at...)
		}
		if got := jsonOf(got); got != c.want {
			t.Errorf("%s: %s, want %s", c.name, got, c.want)
		}
	}
	for file, want := range map[string]string{
		"wide.json":  "wide.json's grid gives its outerBounds a width or a height, which panels does not move: give them left, top, right and bottom",
		"words.json": `words.json's grid has the outerBounds left "auto", which is neither pixels nor a percent`,
	} {
		if r := chartshot("panels", "a.json", file); r.code != exitcode.MalformedInput.Int() || !strings.Contains(r.stderr, want) {
			t.Errorf("%s: %+v\nwant stderr holding %q", file, r, want)
		}
	}
}

// A legend that names nothing lists its own chart's names in a figure,
// where it would list every chart's: its series', a pie's slices, a
// radar's shapes, a graph's categories, a stream chart's streams. One
// centred, as a legend is where it names no place, is placed by its
// width, a line's mark a pixel wider than a bar's, as the server draws
// them. Names panels cannot read are said, the legend left as it is.
func TestPanelsGiveALegendItsOwnChartsNames(t *testing.T) {
	inTempDir(t, map[string]string{
		"lines.json": `{"legend": {"top": 10}, "xAxis": {}, "yAxis": {}, "series": [{"name": "pro", "type": "line"}, {"name": "free", "type": "line"}, {"name": "team", "type": "line"}]}`,
		"bars.json":  `{"legend": {"top": 10}, "xAxis": {}, "yAxis": {}, "series": [{"name": "2025", "type": "bar"}, {"name": "2026", "type": "bar"}]}`,
		"held.json": `{"legend": [{"left": 0, "top": 0}, {"left": 0, "top": 20, "data": ["b"]}], "radar": {"indicator": []}, "singleAxis": {"left": 10, "right": 10, "top": 10, "bottom": 10},
			"series": [{"type": "pie", "data": [{"name": "a", "value": 1}, {"name": "b", "value": 2}]}, {"type": "radar", "data": [{"name": "this", "value": []}]},
				{"type": "graph", "left": 0, "right": 0, "top": 0, "bottom": 0, "categories": [{"name": "kind"}], "data": [{"name": "node"}]},
				{"type": "themeRiver", "data": [["2026-01-01", 1, "bugs"], ["2026-01-02", 2, "bugs"], ["2026-01-01", 3, "docs"]]}]}`,
		"unread.json": `{"legend": {"left": 0, "top": 0}, "series": [{"type": "treemap", "data": [{"name": "x", "value": 1}]}]}`,
	})
	r := chartshot("panels", "lines.json", "bars.json", "held.json", "unread.json")
	o, _, _ := figureOf(t, r)
	if got := jsonOf(o["legend"]); got != `[{"data":["pro","free","team"],"left":208.15,"top":10},`+
		`{"data":["2025","2026"],"left":834.31,"top":10},`+
		`{"data":["a","b","this","kind","bugs","docs"],"left":0,"top":400},{"data":["b"],"left":0,"top":420},`+
		`{"left":600,"top":400}]` {
		t.Errorf("legends: %s", got)
	}
	if want := "chartshot panels: unread.json's legend lists names panels cannot read from its series, so it lists every chart's: give it data, the names it shows\n"; !strings.Contains(r.stderr, want) {
		t.Errorf("stderr %q\nwant it to hold %q", r.stderr, want)
	}
}

// A file's own colours are written on its series, each the colour it
// has alone, since a figure has one list for every chart: a line's on
// the line and its points, bars' on the bars, a pie's on each slice, a
// name twice the same colour, and none over a colour a series names
// itself. Kinds coloured otherwise take the figure's list, the first
// such file's, and stderr says whose a later one draws in.
func TestPanelsWriteAFilesOwnColoursOnItsSeries(t *testing.T) {
	inTempDir(t, map[string]string{
		"plain.json": `{"xAxis": {}, "yAxis": {}, "series": [{"name": "n", "type": "line", "data": [1]}]}`,
		"own.json": `{"color": ["#111", "#222"], "xAxis": {}, "yAxis": {}, "series": [
			{"name": "a", "type": "line", "data": [1]}, {"name": "b", "type": "bar", "data": [1]}, {"name": "a", "type": "scatter", "data": [1]},
			{"name": "c", "type": "bar", "itemStyle": {"color": "#999"}, "data": [1]},
			{"type": "pie", "data": [{"name": "x", "value": 1}, 2, {"name": "z", "value": 3, "itemStyle": {"color": "#888"}}]}]}`,
		"flows.json": `{"color": ["#333"], "series": [{"type": "sankey", "left": 10, "right": 10, "top": 10, "bottom": 10, "data": [], "links": []}]}`,
		"tiles.json": `{"color": ["#444"], "series": [{"type": "treemap", "data": []}]}`,
	})
	r := chartshot("panels", "plain.json", "own.json", "flows.json", "tiles.json")
	o, _, _ := figureOf(t, r)
	for _, c := range []struct {
		name string
		at   []any
		want string
	}{
		{"a file with none is left to the figure's", []any{"series", 0}, `{"data":[1],"name":"n","type":"line"}`},
		{"a line", []any{"series", 1}, `{"data":[1],"itemStyle":{"color":"#111"},"lineStyle":{"color":"#111"},"name":"a","type":"line","xAxisIndex":1,"yAxisIndex":1}`},
		{"bars, the list's second", []any{"series", 2, "itemStyle"}, `{"color":"#222"}`},
		{"a name again, its colour again", []any{"series", 3, "itemStyle"}, `{"color":"#111"}`},
		{"a colour of its own stays", []any{"series", 4, "itemStyle"}, `{"color":"#999"}`},
		{"a pie's slices, each by its place", []any{"series", 5, "data"}, `[{"itemStyle":{"color":"#111"},"name":"x","value":1},{"itemStyle":{"color":"#222"},"value":2},{"itemStyle":{"color":"#888"},"name":"z","value":3}]`},
		{"the figure's list is the sankey's file's", []any{"color"}, `["#333"]`},
	} {
		if got := jsonOf(path(t, o, c.at...)); got != c.want {
			t.Errorf("%s: %s, want %s", c.name, got, c.want)
		}
	}
	if want := "chartshot panels: tiles.json's treemap is drawn in flows.json's colours, a figure having one list of them and these kinds no colour of their own to write\n"; !strings.Contains(r.stderr, want) {
		t.Errorf("stderr %q\nwant it to hold %q", r.stderr, want)
	}
}

// The cells are as large as the largest size a file carries, 600 by 400
// where none does; -w and -h give the figure's size, which the cells
// share under a title's band and between --gap's room; --across sets
// how many stand in a row.
func TestPanelsSizeTheirCells(t *testing.T) {
	sized := func(w, h string) string {
		return `{"option": ` + panelPie + `, "width": ` + w + `, "height": ` + h + `, "locale": "de"}`
	}
	inTempDir(t, map[string]string{
		"a.json": panelPie, "b.json": panelPie, "c.json": panelPie, "d.json": panelPie, "e.json": panelPie,
		"wide.json": sized("500", "300"), "tall.json": sized("400", "350"),
	})
	for _, c := range []struct {
		name       string
		args       []string
		w, h       float64
		said       string
		lastCentre string
	}{
		{"two in a row", []string{"a.json", "b.json"}, 1200, 400, "2 panels, in a row, each 600 by 400, in a figure 1200 by 400", `[900,220]`},
		{"five, three across", []string{"a.json", "b.json", "c.json", "d.json", "e.json"}, 1800, 800, "5 panels, 3 across and 2 down, each 600 by 400", `[900,620]`},
		{"--across 1", []string{"a.json", "b.json", "--across", "1"}, 600, 800, "2 panels, one over the next", `[300,620]`},
		{"--across past the files", []string{"a.json", "b.json", "--across", "5"}, 1200, 400, "in a row", `[900,220]`},
		{"the sizes the files carry, the largest of each", []string{"wide.json", "tall.json"}, 1000, 350, "each 500 by 350, in a figure 1000 by 350", `[750,192.5]`},
		{"-w and -h shared out, under a title and with a gap", []string{"a.json", "b.json", "c.json", "d.json", "-w", "1010", "-h", "756", "--gap", "10", "--title", "T"}, 1010, 756, "each 500 by 350, in a figure 1010 by 756", `[760,598.5]`},
		{"-w alone", []string{"a.json", "b.json", "-w", "800"}, 800, 400, "each 400 by 400, in a figure 800 by 400", `[600,220]`},
	} {
		r := chartshot(append([]string{"panels"}, c.args...)...)
		o, w, h := figureOf(t, r)
		series := o["series"].([]any)
		if w != c.w || h != c.h || !strings.Contains(r.stderr, c.said) {
			t.Errorf("%s: %v by %v, want %v by %v; stderr %q", c.name, w, h, c.w, c.h, r.stderr)
		}
		if got := jsonOf(path(t, series[len(series)-1], "center")); got != c.lastCentre {
			t.Errorf("%s: the last pie's centre %s, want %s", c.name, got, c.lastCentre)
		}
	}
	// What the files carry beside their size is the figure's too, the
	// first's of each, and --dpr the call's.
	body := optionOf(t, chartshot("panels", "wide.json", "tall.json", "--dpr", "2"))
	if body["locale"] != "de" || body["pixelRatio"] != 2.0 {
		t.Errorf("carried: locale %v, pixelRatio %v", body["locale"], body["pixelRatio"])
	}
}

// A figure has one theme, background, locale and time zone: a file it is
// not drawn as is named, whether it carries another or none, whichever
// file comes first (t560). One with no axis of time is as it was in any
// zone.
func TestPanelsSayWhoseSettingsAFigureHas(t *testing.T) {
	const times = `{"xAxis": {"type": "time"}, "yAxis": {}, "series": [{"type": "line", "data": [["2026-01-05T00:00:00Z", 1]]}]}`
	const names = `{"xAxis": {"type": "category", "data": ["a"]}, "yAxis": {}, "series": [{"type": "line", "data": [1]}]}`
	body := func(option, set string) string { return `{"option": ` + option + set + `}` }
	inTempDir(t, map[string]string{
		"utc.json": times, "said.json": body(times, `, "timeZone": "utc"`), "ny.json": body(times, `, "timeZone": "America/New_York"`),
		"tokyo.json": body(times, `, "timeZone": "Asia/Tokyo"`), "names.json": names, "namesny.json": body(names, `, "timeZone": "America/New_York"`),
		"dark.json": body(names, `, "theme": "dark"`), "white.json": body(names, `, "background": "#ffffff"`), "de.json": body(names, `, "locale": "de"`),
	})
	for _, c := range []struct{ files, key, value, note string }{
		{"utc.json ny.json", "timeZone", "America/New_York", "the figure is drawn in ny.json's timeZone, America/New_York: utc.json names none, and alone is drawn in UTC"},
		{"ny.json utc.json", "timeZone", "America/New_York", "the figure is drawn in ny.json's timeZone, America/New_York: utc.json names none, and alone is drawn in UTC"},
		{"ny.json tokyo.json", "timeZone", "America/New_York", "the figure is drawn in ny.json's timeZone, America/New_York: tokyo.json's is Asia/Tokyo"},
		{"ny.json said.json", "timeZone", "America/New_York", "said.json's is utc"},
		{"said.json utc.json", "timeZone", "utc", ""},
		{"ny.json names.json", "timeZone", "America/New_York", ""},
		{"namesny.json utc.json", "timeZone", "", ""},
		{"namesny.json names.json", "timeZone", "America/New_York", ""},
		{"names.json dark.json namesny.json", "theme", "dark", "the figure is drawn in dark.json's theme, dark: names.json and namesny.json name none, and alone are drawn in default"},
		{"dark.json names.json", "theme", "dark", "names.json names none, and alone is drawn in default"},
		{"names.json white.json", "background", "#ffffff", "names.json names none, and alone is drawn in auto"},
		{"de.json names.json", "locale", "de", "names.json names none, and alone is drawn in en"},
	} {
		r := chartshot(append([]string{"panels"}, strings.Fields(c.files)...)...)
		got, _ := optionOf(t, r)[c.key].(string)
		said := strings.Contains(r.stderr, "the figure is drawn in ")
		if got != c.value || said != (c.note != "") || !strings.Contains(r.stderr, c.note) {
			t.Errorf("panels %s: %s %q, want %q, and says\n%swant %q", c.files, c.key, got, c.value, r.stderr, c.note)
		}
	}
	// The call's --theme is every panel's, whatever a file carries.
	r := serveRecorded(t, "render_clean").chartshot("panels", "dark.json", "names.json", "--theme", "paper", "-o", "figure.png")
	if r.code != 0 || strings.Contains(r.stderr, "the figure is drawn in") {
		t.Errorf("--theme: %+v", r)
	}
}

// A graphic element moves by its sides where it names them and else by
// its x and y, and an id two charts share (csv's footnote) is each
// one's own; every chart's description is in the figure's; what a
// figure has one of is the first file's, said where another's differs;
// and a key panels knows no place for is left out and said.
func TestPanelsKeepWhatAFigureHasOneOf(t *testing.T) {
	inTempDir(t, map[string]string{
		"a.json": `{"backgroundColor": "#fff", "tooltip": {}, "animation": false, "series": [{"type": "pie", "data": []}],
			"graphic": [{"type": "text", "id": "footnote", "left": 16, "bottom": 8, "style": {"text": "Source: a"}}],
			"aria": {"enabled": true, "label": {"description": "Pie of a"}}}`,
		"b.json": `{"backgroundColor": "#000", "series": [{"type": "pie", "data": []}], "grid3D": {},
			"graphic": {"elements": [{"type": "text", "id": "footnote", "left": "center", "top": "middle", "style": {"text": "ab", "fontSize": 10}},
				{"type": "rect", "shape": {"x": 5, "y": 6, "width": 10, "height": 10}}, {"type": "circle", "x": 20, "position": [1, 2]}]},
			"aria": {"label": {"description": "Pie of b."}}}`,
	})
	r := chartshot("panels", "a.json", "b.json")
	o, _, _ := figureOf(t, r)
	if got := jsonOf(o["graphic"]); got != `[{"bottom":8,"id":"footnote","left":16,"style":{"text":"Source: a"},"type":"text"},`+
		`{"id":"footnote-2","left":894.44,"style":{"fontSize":10,"text":"ab"},"top":195,"type":"text"},`+
		`{"shape":{"height":10,"width":10,"x":5,"y":6},"type":"rect","x":600,"y":0},`+
		`{"position":[601,2],"type":"circle","x":20}]` {
		t.Errorf("graphic: %s", got)
	}
	if got := jsonOf(o["aria"]); got != `{"enabled":true,"label":{"description":"Pie of a. Pie of b."}}` {
		t.Errorf("aria: %s", got)
	}
	if o["backgroundColor"] != "#fff" || o["tooltip"] != nil || o["animation"] != nil || o["grid3D"] != nil {
		t.Errorf("kept: %s", jsonOf(o))
	}
	for _, want := range []string{
		"chartshot panels: the figure's backgroundColor is a.json's, a figure having one: b.json's is left out\n",
		"chartshot panels: b.json's `grid3D` is left out: no part of an option panels knows\n",
	} {
		if !strings.Contains(r.stderr, want) {
			t.Errorf("stderr %q\nwant it to hold %q", r.stderr, want)
		}
	}
	if strings.Contains(r.stderr, "tooltip") || strings.Contains(r.stderr, "animation") {
		t.Errorf("what an image has no use for is left out unsaid: %q", r.stderr)
	}
	// A note stays a line whatever the key it names holds.
	inTempDir(t, map[string]string{"a.json": `{"series": []}`, "b.json": `{"series": [], "new\nline": 1}`})
	if r := chartshot("panels", "a.json", "b.json"); !strings.HasSuffix(r.stderr, "chartshot panels: b.json's `new\\nline` is left out: no part of an option panels knows\n") {
		t.Errorf("a key with a newline: %q", r.stderr)
	}
}

// A chart laid out in pixels for a larger chart than its cell is moved
// as written, and stderr says so, and how large the cell is.
func TestPanelsSayWhenAChartWasLaidOutForALargerOne(t *testing.T) {
	inTempDir(t, map[string]string{
		"a.json":     panelPie,
		"split.json": `{"grid": [{"left": 40, "top": 72, "width": 152, "height": 96}, {"left": 424, "top": 72, "width": 152, "height": 96}], "xAxis": [{"gridIndex": 0}, {"gridIndex": 1}], "yAxis": [{"gridIndex": 0}, {"gridIndex": 1}], "series": []}`,
	})
	r := chartshot("panels", "a.json", "split.json", "-w", "800")
	want := "chartshot panels: split.json's grid 2 lies from 424 to 576 along a panel 400 wide: it was laid out for a larger chart: give panels -w and -h for larger panels, or lay the chart out for 400 by 400\n"
	if r.code != 0 || !strings.Contains(r.stderr, want) {
		t.Errorf("%+v\nwant stderr holding %q", r, want)
	}
	if r := chartshot("panels", "a.json", "split.json"); strings.Contains(r.stderr, "laid out for") {
		t.Errorf("at its own size it fits: %q", r.stderr)
	}
}

func TestPanelsRefuseWhatTheyCannotLayOut(t *testing.T) {
	inTempDir(t, map[string]string{
		"a.json": panelPie, "b.json": panelPie,
		"list.json":     `[1, 2]`,
		"timeline.json": `{"timeline": {}, "options": []}`,
		"slider.json":   `{"xAxis": {}, "yAxis": {}, "dataZoom": {"start": 10}, "series": []}`,
		"chord.json":    `{"series": [{"type": "chord", "data": []}]}`,
		"cloud.json":    `{"series": [{"type": "wordCloud", "data": []}]}`,
		"calendar.json": `{"calendar": {"left": 10, "top": 10, "cellSize": 12}, "series": []}`,
		"auto.json":     `{"legend": {"left": "auto"}, "series": []}`,
		"pieces.json":   `{"visualMap": {"type": "piecewise", "left": "center"}, "series": []}`,
		"entry.json":    `{"series": [null, {"type": "pie"}], "visualMap": {"seriesIndex": 1}}`,
		"text.json":     `{"title": "Sales", "series": []}`,
		"nan.json":      `{"grid": {"left": "NaN%", "right": 0, "top": 0, "bottom": 0}, "series": []}`,
		"far.json":      `{"series": [{"type": "pie", "center": [1e300, 5], "radius": 10}]}`,
	})
	for _, c := range []struct {
		args []string
		code exitcode.Code
		want string
	}{
		{[]string{}, exitcode.Usage, "needs the options to lay out: two files or more"},
		{[]string{"a.json"}, exitcode.Usage, "lays two charts or more side by side, and was given one, a.json: render draws one chart"},
		{[]string{"-", "-"}, exitcode.Usage, "- is stdin, which is read once"},
		{[]string{"a.json", "b.json", "--across", "-1"}, exitcode.Usage, "--across and --gap are counts"},
		{[]string{"a.json", "b.json", "-w", "8"}, exitcode.Usage, "-w is the figure's size in pixels, 16 to 8192, and was given 8"},
		{[]string{"a.json", "b.json", "-o", "a.json"}, exitcode.Usage, "-o a.json is an option it reads, and would be overwritten"},
		{[]string{"a.json", "b.json", "-w", "300"}, exitcode.Usage, "each panel would be 150 by 400, and a chart needs 160 by 120: give fewer --across, or a larger -w and -h"},
		{[]string{"a.json", "b.json", "--across", "1", "-h", "200"}, exitcode.Usage, "each panel would be 600 by 100"},
		{[]string{"a.json", "b.json", "--gap", "8000"}, exitcode.Usage, "the figure would be 9200 by 400, and the server draws up to 8192 a side"},
		{[]string{"a.json", "b.json", "--theme", "dark"}, exitcode.Usage, "--theme is of a drawing, and panels writes the option here"},
		{[]string{"a.json", "b.json", "--check-colors"}, exitcode.Usage, "--check-colors is of a drawing, and panels writes the option here"},
		{[]string{"a.json", "b.json", "--set", "nope"}, exitcode.Usage, "--set"},
		{[]string{"a.json", "b.json", "--set", "title.text=x"}, exitcode.Usage, "title"},
		{[]string{"a.json", "missing.json"}, exitcode.File, "missing.json"},
		{[]string{"a.json", "list.json"}, exitcode.MalformedInput, "The option cannot be laid in a panel: list.json is not an option: a JSON object of a chart's keys (" + report.CodeInvalidOption + ")"},
		{[]string{"a.json", "timeline.json"}, exitcode.MalformedInput, "timeline.json has a timeline, which draws one of several charts, and a figure's panels are each one chart"},
		{[]string{"a.json", "slider.json"}, exitcode.MalformedInput, "slider.json's dataZoom draws a slider, which a figure has no place for: leave it out, and set the window on the axis (min and max)"},
		{[]string{"a.json", "chord.json"}, exitcode.MalformedInput, "chord.json's series (chord) names no radius, and how large the server draws one by itself is not known here: give it radius"},
		{[]string{"a.json", "cloud.json"}, exitcode.MalformedInput, "cloud.json's series (wordCloud) names no left, and where the server puts one by itself is not known here: give it left and right"},
		{[]string{"a.json", "calendar.json"}, exitcode.MalformedInput, "calendar.json's calendar names no right, and where the server puts one by itself is not known here: give it left and right"},
		{[]string{"a.json", "auto.json"}, exitcode.MalformedInput, `auto.json's legend has the left "auto", which is no place panels can move: give it in pixels or as a percent`},
		{[]string{"a.json", "pieces.json"}, exitcode.MalformedInput, `pieces.json's visualMap is placed left: "center", and its width is not known here to find the middle of its panel: give its left in pixels`},
		{[]string{"a.json", "entry.json"}, exitcode.MalformedInput, "entry.json's series[0] is not an object, as each of an option's series is"},
		{[]string{"a.json", "text.json"}, exitcode.MalformedInput, "text.json's title is not an object, nor a list of them"},
		{[]string{"a.json", "nan.json"}, exitcode.MalformedInput, `nan.json's grid has the left "NaN%", which is no place panels can move`},
		{[]string{"a.json", "far.json"}, exitcode.MalformedInput, "far.json's series (pie) has the center [1e300, 5], which is neither pixels nor percents"},
	} {
		r := chartshot(append([]string{"panels"}, c.args...)...)
		if r.code != c.code.Int() || r.stdout != "" || !strings.Contains(r.stderr, c.want) {
			t.Errorf("panels %q: %+v\nwant exit %d and stderr holding %q", c.args, r, c.code.Int(), c.want)
		}
	}
}

// The figure is written as csv writes a chart: to stdout, to -o's file,
// under --json with its option, its settings and its notes, with --set's
// keys in it, and drawn in the one call where -o names an image.
func TestPanelsWriteTheFigureOrDrawIt(t *testing.T) {
	inTempDir(t, map[string]string{"a.json": panelPie, "b.json": panelLines})
	if r := chartshot("panels", "a.json", "b.json", "-o", "figure.json"); r.code != 0 || r.stdout != "figure.json\n" {
		t.Fatalf("%+v", r)
	}
	var kept struct {
		Option map[string]json.RawMessage `json:"option"`
		Width  int                        `json:"width"`
		Height int                        `json:"height"`
	}
	if err := json.Unmarshal([]byte(readString(t, "figure.json")), &kept); err != nil || kept.Width != 1200 || kept.Height != 400 || kept.Option["series"] == nil {
		t.Fatalf("figure.json: %v, %+v", err, kept)
	}
	// A figure is an option as any other: panels lays out figures too.
	if r := chartshot("panels", "figure.json", "a.json", "--across", "1"); r.code != 0 || !strings.Contains(r.stderr, "each 1200 by 400, in a figure 1200 by 800") {
		t.Errorf("a figure as a panel: %+v", r)
	}

	r := chartshot("panels", "a.json", "b.json", "--title", "Both", "--set", "title[0].text=Set", "--set", "series[pro].smooth=true", "--json")
	var o map[string]any
	if err := json.Unmarshal([]byte(parseObject(t, "--json", r).raw), &o); err != nil {
		t.Fatal(err)
	}
	if got := jsonOf(path(t, o["option"], "title", 0, "text")) + jsonOf(path(t, o["option"], "series", 1, "smooth")); got != `"Set"true` {
		t.Errorf("--set: %s", got)
	}
	if got := jsonOf(o["settings"]); got != `{"height":446,"width":1200}` {
		t.Errorf("--json's settings: %s", got)
	}
	if notes, _ := o["notes"].([]any); len(notes) != 1 || !strings.HasPrefix(notes[0].(string), "2 panels, in a row") {
		t.Errorf("--json's notes: %v", o["notes"])
	}

	srv := serveRecorded(t, "render_clean")
	r = srv.chartshot("panels", "a.json", "b.json", "--theme", "dark", "--check-colors", "-o", "figure.png")
	if r.code != 0 || r.stdout != "figure.png\n" || !strings.HasPrefix(r.stderr, "chartshot panels: 2 panels, in a row") {
		t.Fatalf("%+v", r)
	}
	if readString(t, "figure.png") != string(recordedImage(t, "render_clean")) {
		t.Error("figure.png is not the image the server drew")
	}
	var sent struct {
		Option map[string]json.RawMessage `json:"option"`
		Width  int                        `json:"width"`
		Height int                        `json:"height"`
		Theme  string                     `json:"theme"`
		Check  bool                       `json:"checkColors"`
	}
	if err := json.Unmarshal([]byte(srv.requests()[0].body), &sent); err != nil || sent.Width != 1200 || sent.Height != 400 || sent.Theme != "dark" || !sent.Check || sent.Option["series"] == nil {
		t.Errorf("sent %s (%v)", srv.requests()[0].body, err)
	}
}

// A file with no grid is given the server's, 65 over the plot and 80
// under it, where that leaves half the cell to the plot; in a cell too
// small for it, one laid out for the cell, with room for its title and
// its legend and the axes' labels inside it (t313). The server's left a
// panel 125 high no plot, and the note blamed the file's grid.
func TestPanelsFitAFileWithNoGridToASmallCell(t *testing.T) {
	inTempDir(t, map[string]string{
		"m.json":      `{"title":{"text":"A"},"xAxis":{"type":"category","data":["a","b","c"]},"yAxis":{},"series":[{"type":"line","data":[1,3,2]}]}`,
		"legend.json": `{"legend":{"data":["n"]},"xAxis":{"type":"category","data":["a"]},"yAxis":{},"series":[{"name":"n","type":"bar","data":[1]}]}`,
	})
	r := chartshot("panels", "m.json", "m.json", "-w", "420", "-h", "125")
	o, _, _ := figureOf(t, r)
	if got := jsonOf(path(t, o, "grid", 0)); got != `{"bottom":10,"containLabel":true,"left":10,"right":220,"top":46}` {
		t.Errorf("the grid: %s", got)
	}
	note := "chartshot panels: m.json has no grid, and the server's, 65 over the plot and 80 under it, leaves too little of a panel 125 high: its grid is laid out for the panel, the axes' labels inside it\n"
	if strings.Count(r.stderr, note) != 1 || strings.Contains(r.stderr, "laid out for a larger chart") {
		t.Errorf("stderr %q", r.stderr)
	}
	// A legend at the server's place, under the plot, has its room there.
	o, _, _ = figureOf(t, chartshot("panels", "legend.json", "m.json", "-w", "420", "-h", "125"))
	if got := jsonOf(path(t, o, "grid", 0)); got != `{"bottom":42,"containLabel":true,"left":10,"right":220,"top":10}` {
		t.Errorf("a legend's room: %s", got)
	}
	// Large enough, the server's, as before.
	o, _, _ = figureOf(t, chartshot("panels", "m.json", "m.json", "-w", "800", "-h", "400"))
	if got := jsonOf(path(t, o, "grid", 0, "top")); got != "65" {
		t.Errorf("the server's: %s", got)
	}
}
