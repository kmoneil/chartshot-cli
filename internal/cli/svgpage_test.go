package cli

import (
	"os"
	"strings"
	"testing"
)

// An SVG is written ready for a page (t378): its ids begun with its
// file's name, so that two inlined in one page are each their own, where
// every chart's clip path was c0; and named, the server's words for what
// it draws in a title its root is labelled by, where a chart had no
// accessible name.
func TestSVGIsWrittenForAPage(t *testing.T) {
	inTempDir(t, map[string]string{"sales.json": bars})
	srv := serveRecorded(t, "render_svg")
	if r := srv.chartshot("render", "sales.json", "-o", "q3 sales.svg"); r.code != 0 {
		t.Fatalf("%+v", r)
	}
	written, _ := os.ReadFile("q3 sales.svg")
	got := string(written)
	for _, want := range []string{
		`<svg xmlns="http://www.w3.org/2000/svg" width="160" height="100" viewBox="0 0 160 100" role="img" aria-labelledby="q3-sales-title">` +
			`<title id="q3-sales-title">Bar chart, 3 bars: highest a 3, lowest b 1.</title><defs><clipPath id="q3-sales-c0">`,
		`clip-path="url(#q3-sales-c0)"`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("wants %s:\n%s", want, got[:min(len(got), 400)])
		}
	}
	if strings.Contains(got, `"c0"`) || strings.Contains(got, "#c0)") {
		t.Errorf("an id or a reference left as it was: %s", got)
	}
}

func TestSVGForPage(t *testing.T) {
	const drawn = `<svg width="2" height="2"><defs><clipPath id="c0"/><marker id="m0"/></defs>` +
		`<g clip-path="url(#c0)" marker-end="url(#m0)"><use href="#m0"/><use xlink:href="#c0"/><a href="#top"/><path fill="url(#other)"/></g></svg>`
	got := string(svgForPage([]byte(drawn), "p-", `Sales & "costs" <2026>`))
	want := `<svg width="2" height="2" role="img" aria-labelledby="p-title"><title id="p-title">Sales &amp; &#34;costs&#34; &lt;2026&gt;</title>` +
		`<defs><clipPath id="p-c0"/><marker id="p-m0"/></defs>` +
		`<g clip-path="url(#p-c0)" marker-end="url(#p-m0)"><use href="#p-m0"/><use xlink:href="#p-c0"/><a href="#top"/><path fill="url(#other)"/></g></svg>`
	if got != want {
		t.Errorf("ids, references to them and a title:\n%s\nwant\n%s", got, want)
	}
	// The server labels a chart's root with its option's aria
	// description: a title of the same words would be read twice.
	labelled := `<svg role="img" aria-label="Sales rose."><defs><clipPath id="c0"/></defs></svg>`
	if got := string(svgForPage([]byte(labelled), "p-", "Sales rose.")); got != `<svg role="img" aria-label="Sales rose."><defs><clipPath id="p-c0"/></defs></svg>` {
		t.Errorf("a label of its own: %s", got)
	}
	// A diagram's accTitle is its title already.
	titled := "<svg role=\"img\">\n<title>Release path</title>\n<marker id=\"m0\"/></svg>"
	if got := string(svgForPage([]byte(titled), "p-", "Flowchart")); got != "<svg role=\"img\">\n<title>Release path</title>\n<marker id=\"p-m0\"/></svg>" {
		t.Errorf("a title of its own: %s", got)
	}
	if got := string(svgForPage([]byte(`<svg/>`), "p-", "Empty")); got != `<svg role="img" aria-labelledby="p-title"><title id="p-title">Empty</title></svg>` {
		t.Errorf("a root closed on itself: %s", got)
	}
	if got := string(svgForPage([]byte(`not an svg`), "p-", "x")); got != "not an svg" {
		t.Errorf("no root: %s", got)
	}

	for path, want := range map[string]string{
		"img/spending.svg":        "spending-",
		"img/spending-narrow.svg": "spending-narrow-",
		"2027 budget.svg":         "svg-2027-budget-",
		"Ausgaben (Ü).svg":        "Ausgaben-",
	} {
		if got := svgIDPrefix(path, nil); got != want {
			t.Errorf("%s: %s, want %s", path, got, want)
		}
	}
	if a, b := svgIDPrefix("-", []byte("<svg>a</svg>")), svgIDPrefix("-", []byte("<svg>b</svg>")); !strings.HasPrefix(a, "chart-") || len(a) != 15 || a == b {
		t.Errorf("on stdout, a hash of each: %s %s", a, b)
	}
}
