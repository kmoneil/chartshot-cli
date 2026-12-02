// Package examples holds the site's example charts, compiled into the
// binary, so that an agent can start from an option that draws, with no
// network.
//
// The files in data are written by tools/genexamples from the site's own
// examples (make examples SITE=...) and are not edited by hand. Each
// draws with nothing to warn about, which is the site's rule for them.
package examples

import (
	"embed"
	"encoding/json"
	"strings"
)

//go:embed data/*.json
var data embed.FS

// Example is one example chart.
type Example struct {
	// Slug is its name: "bar", "line-steps".
	Slug string `json:"slug"`
	Name string `json:"name"`
	// Type is the type of the option's first series: "bar", "effectScatter".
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
	// Width and Height are the size the site draws it at.
	Width  int `json:"width"`
	Height int `json:"height"`
}

// all is the index, in the site's order.
var all = func() []Example {
	raw, err := data.ReadFile("data/index.json")
	if err != nil {
		panic("examples: the index is not in the binary: " + err.Error())
	}
	var list []Example
	if err := json.Unmarshal(raw, &list); err != nil {
		panic("examples: the index is not JSON: " + err.Error())
	}
	return list
}()

// All is every example in the order to read them: each chart type the
// gallery shows, followed by its variants, then the examples of no one
// type. The slice is the caller's own.
func All() []Example {
	var list []Example
	placed := map[string]bool{}
	for _, t := range all {
		if t.Family == "" {
			continue
		}
		list = append(list, t)
		placed[t.Slug] = true
		for _, v := range all {
			if v.Of == t.Slug {
				list = append(list, v)
				placed[v.Slug] = true
			}
		}
	}
	for _, e := range all {
		if !placed[e.Slug] {
			list = append(list, e)
		}
	}
	return list
}

// Find is the example a name means: a slug ("line-steps"); a chart type,
// which gives that type's own example ("effectScatter" is the slug
// "effect-scatter"); or either written with other case or separators
// ("Effect_Scatter").
func Find(name string) (Example, bool) {
	for _, e := range all {
		if e.Slug == name {
			return e, true
		}
	}
	for _, e := range all {
		if e.Family != "" && e.Type == name {
			return e, true
		}
	}
	n := fold(name)
	for _, e := range all {
		if fold(e.Slug) == n {
			return e, true
		}
	}
	for _, e := range all {
		if e.Family != "" && fold(e.Type) == n {
			return e, true
		}
	}
	return Example{}, false
}

// Names is every slug and every chart type, for naming the near misses of
// a name that is neither.
func Names() []string {
	var names []string
	seen := map[string]bool{}
	for _, e := range all {
		for _, n := range []string{e.Slug, e.Type} {
			if !seen[n] {
				seen[n] = true
				names = append(names, n)
			}
		}
	}
	return names
}

// Option is the example's option as the site writes it, indented, ending
// in a newline.
func Option(e Example) []byte {
	raw, err := data.ReadFile("data/" + e.Slug + ".json")
	if err != nil {
		panic("examples: " + e.Slug + " is in the index and not in the binary")
	}
	return raw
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
