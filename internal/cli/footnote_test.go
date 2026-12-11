package cli

import (
	"strings"
	"testing"
)

// --footnote writes a line under the chart, small, at its bottom left,
// wrapped short of the watermark, and the plot's bottom is raised over
// it (t225); --over's file carries it to the next month's chart, where
// --footnote replaces it, and its own graphics are kept beside it.
func TestCSVFootnote(t *testing.T) {
	const spend = "team,spend\nA,52\nB,50\nC,61\n"
	o := optionOf(t, csvIn(spend, "--footnote", "Source: city ledger"))
	if got := jsonOf(path(t, o, "graphic")); got != `[{"bottom":8,"id":"footnote","left":16,"silent":true,"style":{"fill":"#6b7280","fontSize":11,"text":"Source: city ledger"},"type":"text"}]` {
		t.Errorf("the footnote: %s", got)
	}
	if got := path(t, o, "grid", "bottom"); got != 44.0+21 {
		t.Errorf("the plot's bottom: %v", got)
	}
	long := strings.Repeat("A source of many words, ", 5)
	o = optionOf(t, csvIn(spend, "--footnote", long))
	if text := path(t, o, "graphic", 0, "style", "text").(string); strings.Count(text, "\n") != 1 {
		t.Errorf("not two lines: %q", text)
	}
	if got := path(t, o, "grid", "bottom"); got != 44.0+35 {
		t.Errorf("two lines' room: %v", got)
	}

	// Carried by --over's file, and replaced by --footnote.
	inTempDir(t, map[string]string{
		"last.json": csvIn(spend, "--footnote", "Source: city ledger").stdout,
		"own.json":  `{"graphic": [{"type": "text", "left": 200, "top": 60, "style": {"text": "peak"}}]}`,
	})
	o = optionOf(t, csvIn(spend, "--over", "last.json"))
	if got := jsonOf(path(t, o, "graphic", 0, "style", "text")); got != `"Source: city ledger"` || len(path(t, o, "graphic").([]any)) != 1 {
		t.Errorf("carried: %s", jsonOf(path(t, o, "graphic")))
	}
	o = optionOf(t, csvIn(spend, "--over", "last.json", "--footnote", "Source: the new ledger"))
	if got := jsonOf(path(t, o, "graphic", 0, "style", "text")); got != `"Source: the new ledger"` || len(path(t, o, "graphic").([]any)) != 1 {
		t.Errorf("replaced: %s", jsonOf(path(t, o, "graphic")))
	}
	o = optionOf(t, csvIn(spend, "--over", "own.json", "--footnote", "Source: x"))
	if got := jsonOf(path(t, o, "graphic", 1)); got != `{"left":200,"style":{"text":"peak"},"top":60,"type":"text"}` {
		t.Errorf("one's own graphic: %s", jsonOf(path(t, o, "graphic")))
	}
	if r := csvIn(spend, "--type", "number", "--footnote", "x"); r.code != exitUsage || !strings.Contains(r.stderr, "no room for one") {
		t.Errorf("a tile: %+v", r)
	}
}
