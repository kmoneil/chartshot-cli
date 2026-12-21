// Package examples holds the example charts and diagrams: the server's,
// as an Index, and a copy of them compiled into the binary, so that an
// agent can start from an option or a diagram that draws even with no
// network.
//
// The files in data are written by tools/genexamples from the server's
// examples (make examples) and are not edited by hand: a chart's option
// is <slug>.json and a diagram's source <slug>.mmd. Each draws with
// nothing to warn about, which is the site's rule for them.
package examples

import (
	"embed"
	"encoding/json"
	"slices"
	"strings"
)

//go:embed data/*.json data/*.mmd
var data embed.FS

// The kinds of example.
const (
	KindChart   = "chart"
	KindDiagram = "diagram"
)

// Example is one example chart or diagram.
type Example struct {
	// Slug is its name: "bar", "line-steps", "sequence-diagram".
	Slug string `json:"slug"`
	Name string `json:"name"`
	// Kind is KindChart or KindDiagram; a list written before there were
	// diagrams has none, and IsDiagram reads that as a chart.
	Kind string `json:"kind"`
	// Type is the type of the option's first series ("bar",
	// "effectScatter"), or of the diagram ("sequence", "flowchart").
	Type string `json:"type"`
	// Family is how the site's gallery groups a type ("axes", "flow"), or
	// "" for a variant or an example of no one type.
	Family string `json:"family"`
	// About is one sentence on what the type is for, "" for a variant.
	About string `json:"about"`
	// Of is the slug of the type this is a variant of, "" for none.
	Of string `json:"of"`
	// Variant is its short name among its type's variants: "Stacked".
	Variant string `json:"variant"`
	// Width and Height are the size the site draws it at; 0 for a
	// diagram, whose size is its layout's own.
	Width  int `json:"width"`
	Height int `json:"height"`
	// Shows is what it shows, the jobs the site's gallery picks by:
	// comparison, time, whole, relationship, flow, structure,
	// distribution. Empty for the small pictures and an example of no
	// one job, and in a list written before the server said it (its
	// t195, 2026-12-16).
	Shows []string `json:"shows"`
}

// SeriesTypes is the type of each series of a chart's option: its own,
// or a timeline's, which are under baseOption.
func SeriesTypes(option []byte) ([]string, error) {
	type series struct {
		Series []struct {
			Type string `json:"type"`
		} `json:"series"`
	}
	var o struct {
		series
		BaseOption series `json:"baseOption"`
	}
	if err := json.Unmarshal(option, &o); err != nil {
		return nil, err
	}
	list := o.Series
	if len(list) == 0 {
		list = o.BaseOption.Series
	}
	types := make([]string, len(list))
	for i, s := range list {
		types[i] = s.Type
	}
	return types, nil
}

// IsDiagram is whether the example is a diagram in Mermaid, and not a
// chart's option.
func (e Example) IsDiagram() bool { return e.Kind == KindDiagram }

// Index is a list of examples in the site's order: the one built into
// chartshot (Builtin), or the server's.
type Index []Example

// all is the index built into chartshot.
var all = func() Index {
	raw, err := data.ReadFile("data/index.json")
	if err != nil {
		panic("examples: the index is not in the binary: " + err.Error())
	}
	var list Index
	if err := json.Unmarshal(raw, &list); err != nil {
		panic("examples: the index is not JSON: " + err.Error())
	}
	return list
}()

// Builtin is the index built into chartshot. The slice is the caller's
// own.
func Builtin() Index { return slices.Clone(all) }

// All is every built-in example in the order to read them (Index.All).
func All() []Example { return all.All() }

// Find is the built-in example a name means (Index.Find).
func Find(name string) (Example, bool) { return all.Find(name) }

// Names is every built-in slug and chart type (Index.Names).
func Names() []string { return all.Names() }

// Jobs is every job an example of x shows (Example.Shows), each once,
// in the order of their names; none for a list that says no job.
func (x Index) Jobs() []string {
	var jobs []string
	for _, e := range x {
		for _, j := range e.Shows {
			if !slices.Contains(jobs, j) {
				jobs = append(jobs, j)
			}
		}
	}
	slices.Sort(jobs)
	return jobs
}

// Diagrams is every example diagram, in the site's order. The slice is
// the caller's own.
func (x Index) Diagrams() []Example {
	var list []Example
	for _, e := range x {
		if e.IsDiagram() {
			list = append(list, e)
		}
	}
	return list
}

// All is every example chart in the order to read them: each chart type
// the gallery shows, followed by its variants, then the examples of no
// one type. The diagrams are Diagrams'. The slice is the caller's own.
func (x Index) All() []Example {
	var list []Example
	placed := map[string]bool{}
	for _, t := range x {
		if t.Family == "" || t.IsDiagram() {
			continue
		}
		list = append(list, t)
		placed[t.Slug] = true
		for _, v := range x {
			if v.Of == t.Slug {
				list = append(list, v)
				placed[v.Slug] = true
			}
		}
	}
	for _, e := range x {
		if !placed[e.Slug] && !e.IsDiagram() {
			list = append(list, e)
		}
	}
	return list
}

// Find is the example a name means: a slug ("line-steps"); a chart type,
// which gives that type's own example ("effectScatter" is the slug
// "effect-scatter"); either written with other case or separators
// ("Effect_Scatter"); or a form built on a type, by the example's name
// ("waterfall" is "bar-waterfall", whose name is Waterfall) or by a
// variant only one example has ("pyramid"; not "sideways", which four
// have). A name that means no chart is tried as a diagram's: its slug
// ("sequence-diagram", "Sequence Diagram") or its type ("flowchart").
// A type both have ("pie", "sankey") is the chart's, and the diagram is
// found by its slug.
func (x Index) Find(name string) (Example, bool) {
	if e, ok := x.find(name); ok {
		return e, true
	}
	n := fold(name)
	for _, e := range x {
		if !e.IsDiagram() && fold(e.Name) == n {
			return e, true
		}
	}
	var only []Example
	for _, e := range x {
		if !e.IsDiagram() && e.Variant != "" && fold(e.Variant) == n {
			only = append(only, e)
		}
	}
	if len(only) == 1 {
		return only[0], true
	}
	for _, e := range x {
		if e.IsDiagram() && (fold(e.Type) == n || fold(e.Name) == n) {
			return e, true
		}
	}
	return Example{}, false
}

// find is the example a slug or a chart type means.
func (x Index) find(name string) (Example, bool) {
	for _, e := range x {
		if e.Slug == name {
			return e, true
		}
	}
	for _, e := range x {
		if e.Family != "" && !e.IsDiagram() && e.Type == name {
			return e, true
		}
	}
	n := fold(name)
	for _, e := range x {
		if fold(e.Slug) == n {
			return e, true
		}
	}
	for _, e := range x {
		if e.Family != "" && !e.IsDiagram() && fold(e.Type) == n {
			return e, true
		}
	}
	return Example{}, false
}

// Names is every slug and every chart and diagram type, for naming the
// near misses of a name that is none.
func (x Index) Names() []string {
	var names []string
	seen := map[string]bool{}
	for _, e := range x {
		for _, n := range []string{e.Slug, e.Type} {
			if !seen[n] {
				seen[n] = true
				names = append(names, n)
			}
		}
	}
	return names
}

// Option is the built-in example's option as the site writes it,
// indented, ending in a newline; a diagram's is its source.
func Option(e Example) []byte {
	raw, ok := OptionOf(e.Slug)
	if !ok {
		panic("examples: " + e.Slug + " is in the index and not in the binary")
	}
	return raw
}

// OptionOf is the option of the built-in example called slug, or the
// source of a diagram, and false when none is: the server may have an
// example this chartshot does not.
func OptionOf(slug string) ([]byte, bool) {
	i := slices.IndexFunc(all, func(e Example) bool { return e.Slug == slug })
	if i < 0 {
		return nil, false
	}
	ext := ".json"
	if all[i].IsDiagram() {
		ext = ".mmd"
	}
	raw, err := data.ReadFile("data/" + slug + ext)
	return raw, err == nil
}

// fold is a name with its case and its separators taken out.
func fold(s string) string {
	return strings.Map(func(r rune) rune {
		switch r {
		case '-', '_', ' ':
			return -1
		}
		return r
	}, strings.ToLower(s))
}
