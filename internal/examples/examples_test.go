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
	if len(all) == 0 || len(files) != len(all)+1 {
		t.Fatalf("%d files for %d examples and the index", len(files), len(all))
	}
	for _, e := range all {
		option := Option(e)
		if !json.Valid(option) || !strings.HasSuffix(string(option), "}\n") {
			t.Errorf("%s: the option is not JSON ending in a newline", e.Slug)
		}
		if e.Name == "" || e.Type == "" || e.Width <= 0 || e.Height <= 0 {
			t.Errorf("%s: %+v", e.Slug, e)
		}
		if e.Family != "" && e.About == "" {
			t.Errorf("%s: a type with nothing about it", e.Slug)
		}
	}
}

func TestAllListsEachOnceWithItsVariantsAfterIt(t *testing.T) {
	list := All()
	if len(list) != len(all) {
		t.Fatalf("All has %d, the index %d", len(list), len(all))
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
	if names := Names(); !slices.Contains(names, "effectScatter") || !slices.Contains(names, "line-steps") {
		t.Errorf("Names lacks a type or a slug: %q", names)
	}
}
