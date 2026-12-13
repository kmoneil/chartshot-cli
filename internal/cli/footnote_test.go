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
	// Two lines are two texts, each held by its bottom a line apart: one
	// text of two lines was placed by the server as if one line tall, and
	// its second line was cut at the edge (t277).
	long := strings.Repeat("A source of many words, ", 5)
	o = optionOf(t, csvIn(spend, "--footnote", long))
	lines := path(t, o, "graphic").([]any)
	if len(lines) != 2 || path(t, o, "graphic", 0, "id") != "footnote" || path(t, o, "graphic", 1, "id") != "footnote-2" ||
		path(t, o, "graphic", 0, "bottom") != 22.0 || path(t, o, "graphic", 1, "bottom") != 8.0 || strings.Contains(jsonOf(lines), `\n`) {
		t.Errorf("not two lines: %s", jsonOf(lines))
	}
	if got := path(t, o, "grid", "bottom"); got != 44.0+35 {
		t.Errorf("two lines' room: %v", got)
	}
	// Carried whole by --over, and a file of one text of two lines, as
	// 0.4.2 wrote it, read as one footnote.
	inTempDir(t, map[string]string{
		"two.json": csvIn(spend, "--footnote", long).stdout,
		"old.json": `{"graphic": [{"id": "footnote", "type": "text", "left": 16, "bottom": 8, "style": {"text": "Source: the old\nledger"}}]}`,
	})
	if got := jsonOf(path(t, optionOf(t, csvIn(spend, "--over", "two.json")), "graphic")); got != jsonOf(lines) {
		t.Errorf("carried:\n got %s\nwant %s", got, jsonOf(lines))
	}
	if got := jsonOf(path(t, optionOf(t, csvIn(spend, "--over", "old.json")), "graphic")); got != `[{"bottom":8,"id":"footnote","left":16,"silent":true,"style":{"fill":"#6b7280","fontSize":11,"text":"Source: the old ledger"},"type":"text"}]` {
		t.Errorf("an old file: %s", got)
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
