package cli

import (
	"slices"
	"strings"
	"testing"
)

// styleOf is a style as --style reads it, for styled's tests.
func styleOf(t *testing.T, text string) *overlay {
	t.Helper()
	o, ok := orderedObject([]byte(text))
	if !ok {
		t.Fatalf("not an object: %s", text)
	}
	return &overlay{option: o, shown: "house.json"}
}

// laid is option with style laid under it, as it is sent, and the notes.
func laid(t *testing.T, option, style string) (string, []string) {
	t.Helper()
	f, notes := styled(chartFile{option: []byte(option)}, styleOf(t, style), "a.json")
	return strings.ReplaceAll(strings.ReplaceAll(string(f.option), `": `, `":`), `, `, `,`), notes
}

func TestAStyleFillsInWhatAChartLeavesOutAndTheChartsOwnWins(t *testing.T) {
	got, notes := laid(t,
		`{"title":{"text":"Revenue","left":"center"},"xAxis":{"type":"category","data":["a","b"]},"yAxis":[{"type":"value"},{"type":"value","splitLine":{"show":false}}],"series":[{"type":"bar","data":[1,2]}]}`,
		`{"color":["#111","#222"],"backgroundColor":"#fff","textStyle":{"fontSize":13},"title":{"left":24,"top":16},"grid":{"left":56},"yAxis":{"splitLine":{"show":true,"lineStyle":{"type":"dashed"}}}}`)
	want := `{"title":{"text":"Revenue","left":"center","top":16},"xAxis":{"type":"category","data":["a","b"]},` +
		`"yAxis":[{"type":"value","splitLine":{"show":true,"lineStyle":{"type":"dashed"}}},{"type":"value","splitLine":{"show":false,"lineStyle":{"type":"dashed"}}}],` +
		`"series":[{"type":"bar","data":[1,2]}],"color":["#111","#222"],"backgroundColor":"#fff","textStyle":{"fontSize":13},"grid":{"left":56}}`
	if got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
	// The chart's own are named where the style's differ, and only there.
	if !slices.Equal(notes, []string{"a.json keeps its own title.left and yAxis[1].splitLine.show, where house.json's differs"}) {
		t.Errorf("notes %q", notes)
	}
}

// A part the chart has none of is not given it: an axis under a pie
// would draw the pie an axis, and a legend's style a legend.
func TestAStyleGivesAChartNoPartItHasNot(t *testing.T) {
	pie := `{"series":[{"type":"pie","data":[{"name":"a","value":1}]}]}`
	got, notes := laid(t, pie, `{"xAxis":{"axisLine":{"show":true}},"legend":{"top":8},"title":{"left":24},"grid":{"left":56},"visualMap":{"show":false},"color":["#111"]}`)
	if want := `{"series":[{"type":"pie","data":[{"name":"a","value":1}]}],"color":["#111"]}`; got != want || notes != nil {
		t.Errorf("got  %s\nwant %s; notes %q", got, want, notes)
	}
	// No style, and the file is as it was read, byte for byte.
	if f, notes := styled(chartFile{option: []byte(pie + " ")}, nil, "a.json"); string(f.option) != pie+" " || notes != nil {
		t.Errorf("no style: %s %q", f.option, notes)
	}
	// An option that is no object is the server's to refuse.
	if f, _ := styled(chartFile{option: []byte(`[1]`)}, styleOf(t, `{"color":["#111"]}`), "a.json"); string(f.option) != `[1]` {
		t.Errorf("a list: %s", f.option)
	}
}

// A style's series: one with neither a name nor a type under every
// series, a type's under each of it, a name's under that series, the
// more particular over the less, and the chart's own over all.
func TestAStylesSeriesGoByNameAndByType(t *testing.T) {
	got, notes := laid(t,
		`{"series":[{"name":"Berlin","type":"bar","data":[1]},{"name":"Lyon","type":"bar","barWidth":10,"data":[2]},{"name":"Lyon","type":"line","data":[3]}]}`,
		`{"series":[{"label":{"fontSize":11}},{"type":"bar","barWidth":20,"itemStyle":{"color":"#111"}},{"name":"Lyon","itemStyle":{"color":"#900"}},{"name":"Oslo","itemStyle":{"color":"#090"}}]}`)
	want := `{"series":[{"name":"Berlin","type":"bar","data":[1],"label":{"fontSize":11},"barWidth":20,"itemStyle":{"color":"#111"}},` +
		`{"name":"Lyon","type":"bar","barWidth":10,"data":[2],"label":{"fontSize":11},"itemStyle":{"color":"#900"}},` +
		`{"name":"Lyon","type":"line","data":[3],"label":{"fontSize":11},"itemStyle":{"color":"#900"}}]}`
	if got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
	if !slices.Equal(notes, []string{"a.json keeps its own series Lyon.barWidth, where house.json's differs"}) {
		t.Errorf("notes %q", notes)
	}
	// One entry, not in a list, and a chart with no series: none is added.
	if got, _ := laid(t, `{"title":{"text":"t"}}`, `{"series":{"type":"bar","barWidth":20}}`); got != `{"title":{"text":"t"}}` {
		t.Errorf("no series: %s", got)
	}
}

// A style's graphic element is laid under the chart's of its id (a
// source line's place, its words the chart's), and added where the
// chart has none of it.
func TestAStylesGraphicGoesByID(t *testing.T) {
	style := `{"graphic":[{"type":"text","id":"source","left":24,"bottom":10},{"type":"text","left":500,"style":{"text":"ACME"}}]}`
	got, _ := laid(t, `{"graphic":[{"type":"text","id":"source","style":{"text":"Source: finance"}}],"series":[]}`, style)
	want := `{"graphic":[{"type":"text","id":"source","style":{"text":"Source: finance"},"left":24,"bottom":10},{"type":"text","left":500,"style":{"text":"ACME"}}],"series":[]}`
	if got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
	if got, _ := laid(t, `{"series":[]}`, style); !strings.HasSuffix(got, `"graphic":[{"type":"text","id":"source","left":24,"bottom":10},{"type":"text","left":500,"style":{"text":"ACME"}}]}`) {
		t.Errorf("no graphic: %s", got)
	}
}

func TestRenderValidateAndURLLayAStyleUnderTheChart(t *testing.T) {
	inTempDir(t, map[string]string{
		"option.json": bars,
		"house.json":  `{"color": ["#111"], "xAxis": {"data": ["x"], "axisTick": {"show": false}}, "series": [{"type": "bar", "data": [9], "barWidth": 20}]}`,
		"body.json":   `{"option": {"color": ["#111"]}, "width": 800, "theme": "paper"}`,
		"flow.mmd":    "flowchart LR\n    A --> B\n",
	})
	sent := `{"option":{"xAxis":{"type":"category","data":["a","b","c"],"axisTick":{"show":false}},"yAxis":{},"series":[{"type":"bar","data":[3,1,2],"barWidth":20}],"color":["#111"]}}`
	said := "left out house.json's xAxis.data and series[0].data: a style has no data, which is each chart's own\n"

	srv := serveRecorded(t, "validate_clean")
	if r := srv.chartshot("validate", "option.json", "--style", "house.json"); r != (result{0, "ok\n", "chartshot validate: " + said}) {
		t.Errorf("validate: %+v", r)
	}
	if got := srv.requests(); len(got) != 1 || got[0].body != sent {
		t.Errorf("validate sent %+v\nwant %s", got, sent)
	}
	// Under --json the note is the report's, and stderr has nothing.
	if r := srv.chartshot("validate", "option.json", "--style", "house.json", "--json"); r.stderr != "" ||
		!strings.Contains(r.stdout, `"notes":["left out house.json's xAxis.data and series[0].data: a style has no data, which is each chart's own"]`) {
		t.Errorf("validate --json: %+v", r)
	}
	// A style that is the server's body gives its settings, where no
	// flag does.
	srv = serveRecorded(t, "validate_clean")
	if r := srv.chartshot("validate", "option.json", "--style", "body.json", "-w", "640"); r != (result{0, "ok\n", ""}) {
		t.Errorf("validate, a body: %+v", r)
	}
	if got := srv.requests(); len(got) != 1 || !strings.HasSuffix(got[0].body, `"color":["#111"]},"width":640,"theme":"paper"}`) {
		t.Errorf("validate, a body, sent %+v", got)
	}

	srv = serveRecorded(t, "render_clean")
	if r := srv.chartshot("render", "option.json", "-o", "c.png", "--style", "house.json"); r != (result{0, "c.png\n", "chartshot render: " + said}) {
		t.Errorf("render: %+v", r)
	}
	if got := srv.requests(); len(got) != 1 || got[0].body != strings.TrimSuffix(sent, "}")+`,"format":"png"}` {
		t.Errorf("render sent %+v", got)
	}
	// Several: the run's note once, before the count.
	srv = serveRecorded(t, "render_clean")
	if r := srv.chartshot("render", "option.json", "-d", "img", "--style", "house.json"); r.code != 0 || strings.Count(r.stderr, said) != 1 {
		t.Errorf("render -d: %+v", r)
	}
	if got := srv.requests(); len(got) != 1 || !strings.Contains(got[0].body, `"barWidth":20}],"color":["#111"]}`) {
		t.Errorf("render -d sent %+v", got)
	}

	srv = serveRecorded(t, "validate_clean")
	if r := srv.chartshot("url", "option.json", "--style", "house.json"); r.code != 0 || !strings.Contains(r.stdout, "%22barWidth%22%3A20") || r.stderr != "chartshot url: "+said {
		t.Errorf("url: %+v", r)
	}

	for argv, want := range map[string]string{
		"validate flow.mmd --style house.json":      "--style is laid under a chart's option, and flow.mmd is a diagram, whose look is its --theme",
		"render flow.mmd --style house.json":        "--style is laid under a chart's option, and flow.mmd is a diagram, whose look is its --theme",
		"url flow.mmd --style house.json":           "--style is laid under a chart's option, and flow.mmd is a diagram, whose look is its --theme",
		"validate - --style -":                      "--style - and the chart - would both be read from stdin: give one of them as a file",
		"validate option.json --style flow.mmd":     "--style takes an option, or a part of one, as JSON",
		"validate option.json --style missing.json": "missing.json",
	} {
		r := srv.chartshot(strings.Fields(argv)...)
		if r.code == 0 || !strings.Contains(r.stderr, want) {
			t.Errorf("%s: %+v\nwant %s", argv, r, want)
		}
	}
}

// A run of several files that keep the same keys where the style's
// differ says so once, naming them: a file csv wrote keeps its title's
// left and top, and twelve said so in twelve lines alike (t301).
func TestRenderSaysOnceWhatSeveralFilesKeep(t *testing.T) {
	own := `{"title":{"text":"A","left":16,"top":12},"xAxis":{"type":"category","data":["a"]},"yAxis":{},"series":[{"type":"bar","data":[1]}]}`
	inTempDir(t, map[string]string{"a.json": own, "b.json": own, "c.json": own, "d.json": bars,
		"house.json": `{"title":{"left":"center","top":8}}`})
	srv := serveRecorded(t, "render_clean")
	r := srv.chartshot("render", "a.json", "b.json", "c.json", "d.json", "-d", "img", "--style", "house.json")
	said := "chartshot render: a.json, b.json and c.json keep their own title.left and title.top, where house.json's differs\n"
	if r.code != 0 || strings.Count(r.stderr, said) != 1 || strings.Contains(r.stderr, "keeps its own") {
		t.Errorf("%+v", r)
	}
}
