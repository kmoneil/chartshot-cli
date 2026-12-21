package examples

import (
	"encoding/json"
	"io/fs"
	"slices"
	"strings"
	"testing"
)

func TestEveryExampleIsInTheIndexAndIsJSON(t *testing.T) {
	files, err := fs.Glob(data, "data/*.json")
	if err != nil {
		t.Fatal(err)
	}
	sources, err := fs.Glob(data, "data/*.mmd")
	if err != nil {
		t.Fatal(err)
	}
	diagrams := all.Diagrams()
	if len(all) == 0 || len(files)+len(sources) != len(all)+1 || len(sources) != len(diagrams) || len(diagrams) == 0 {
		t.Fatalf("%d options and %d sources for %d examples, %d of them diagrams, and the index", len(files), len(sources), len(all), len(diagrams))
	}
	first := map[string]bool{}
	for _, e := range diagrams {
		source := string(Option(e))
		// A diagram's source is text whose first word names its type, and
		// never JSON: that is how the two are told apart when read.
		if strings.TrimSpace(source) == "" || strings.HasPrefix(source, "{") || !strings.HasSuffix(source, "\n") || strings.HasSuffix(source, "\n\n") {
			t.Errorf("%s: the source is not text ending in one newline: %q", e.Slug, source)
		}
		// A type's first is the one its name alone finds (Find), and is
		// named for it; another of the type says what is its own
		// (flowchart-grid-diagram).
		named := e.Slug == e.Type+"-diagram"
		if first[e.Type] {
			named = strings.HasPrefix(e.Slug, e.Type+"-") && strings.HasSuffix(e.Slug, "-diagram")
		}
		first[e.Type] = true
		if e.Name == "" || e.Type == "" || e.About == "" || !named {
			t.Errorf("%s: %+v", e.Slug, e)
		}
	}
	for _, e := range all {
		if e.IsDiagram() {
			continue
		}
		if e.Kind != KindChart {
			t.Errorf("%s: kind %q", e.Slug, e.Kind)
		}
		option := Option(e)
		if !json.Valid(option) || !strings.HasSuffix(string(option), "}\n") {
			t.Errorf("%s: the option is not JSON ending in a newline", e.Slug)
		}
		if e.Name == "" || e.Width <= 0 || e.Height <= 0 {
			t.Errorf("%s: %+v", e.Slug, e)
		}
		// Its type is its first series', and it has none only where no
		// series is drawn (number-tile, a title alone).
		first := ""
		types, err := SeriesTypes(option)
		if len(types) > 0 {
			first = types[0]
		}
		if err != nil || e.Type != first {
			t.Errorf("%s: type %q, and its series are %q: %v", e.Slug, e.Type, types, err)
		}
		if e.Family != "" && e.About == "" {
			t.Errorf("%s: a type with nothing about it", e.Slug)
		}
	}
}

func TestAllListsEachOnceWithItsVariantsAfterIt(t *testing.T) {
	list := All()
	if len(list) != len(all)-len(all.Diagrams()) {
		t.Fatalf("All has %d, the index %d with %d diagrams", len(list), len(all), len(all.Diagrams()))
	}
	seen := map[string]int{}
	for i, e := range list {
		if _, ok := seen[e.Slug]; ok {
			t.Errorf("%s is listed twice", e.Slug)
		}
		seen[e.Slug] = i
	}
	for _, e := range list {
		if e.Of != "" && seen[e.Of] > seen[e.Slug] {
			t.Errorf("%s comes before %s, the type it is a variant of", e.Slug, e.Of)
		}
	}
	if list[0].Family == "" {
		t.Errorf("the list opens with %s, which is not a chart type", list[0].Slug)
	}
}

func TestFind(t *testing.T) {
	for name, want := range map[string]string{
		"bar":            "bar",
		"line-steps":     "line-steps",
		"effectScatter":  "effect-scatter",
		"effect-scatter": "effect-scatter",
		"Effect_Scatter": "effect-scatter",
		"themeRiver":     "theme-river",
		"PICTORIALBAR":   "pictorial-bar",
		// The calendar draws a heatmap; heatmap is a slug of its own.
		"heatmap": "heatmap",
		// A form built on a type, by its example's name or by a variant
		// only one example has.
		"waterfall":          "bar-waterfall",
		"Slope":              "line-slope",
		"punch card":         "scatter-punch-card",
		"Population pyramid": "bar-pyramid",
		"pyramid":            "bar-pyramid",
		"stat tile":          "stat-tile",
		// A diagram, by its slug, its type or its name; a type a chart
		// has too is the chart's.
		"sequence-diagram": "sequence-diagram",
		"Sequence Diagram": "sequence-diagram",
		"sequence":         "sequence-diagram",
		"flowchart":        "flowchart-diagram",
		"Flowchart":        "flowchart-diagram",
		"gitGraph":         "gitgraph-diagram",
		"pie":              "pie",
		"pie-diagram":      "pie-diagram",
		"sankey":           "sankey",
		"sankey diagram":   "sankey-diagram",
	} {
		e, ok := Find(name)
		if !ok || e.Slug != want {
			t.Errorf("Find(%q) = %q, %t; want %q", name, e.Slug, ok, want)
		}
	}
	// A variant several examples have names none of them.
	for _, name := range []string{"", "bars", "chart", "index", "sideways", "Stacked"} {
		if e, ok := Find(name); ok {
			t.Errorf("Find(%q) found %s", name, e.Slug)
		}
	}
	if names := Names(); !slices.Contains(names, "effectScatter") || !slices.Contains(names, "line-steps") ||
		!slices.Contains(names, "flowchart") || !slices.Contains(names, "sequence-diagram") {
		t.Errorf("Names lacks a type or a slug: %q", names)
	}
}
