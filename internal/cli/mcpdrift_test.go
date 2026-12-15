package cli

import (
	"encoding/json"
	"fmt"
	"slices"
	"sort"
	"testing"

	"github.com/kmoneil/chartshot-cli/internal/api/apitest"
)

// The server's own MCP tools are chartshot mcp's, by name, schema and
// words, and nothing caught them drifting apart: three descriptions had
// (t213). Each tool's title and description, and each property's type
// and description, are held to the server's tools/list as recorded
// (scripts/record.sh, mcp_tools). Where the command line leads, waiting
// on the server to follow, the difference is named in ahead, with the
// card that asks for it; where the server leads, waiting on the command
// line, in behind, with the card here that follows it. One that matches
// again is to be taken out.
func TestTheMCPToolsMatchTheServers(t *testing.T) {
	// Where the CLI's words lead the server's, and why: none since the
	// server's /mcp took the draw tools' strict (chartshot/t167, t333).
	ahead := map[string]string{}
	// Where the server's words lead the CLI's, and the card here that
	// follows them.
	behind := map[string]string{
		"render_chart.description":    "t334",
		"validate_chart.description":  "t334",
		"render_chart.pixelRatio":     "t335",
		"validate_chart.pixelRatio":   "t335",
		"render_diagram.pixelRatio":   "t335",
		"validate_diagram.pixelRatio": "t335",
		"render_diagram.width":        "t331",
		"validate_diagram.width":      "t331",
		"render_diagram.wrap":         "t331",
		"validate_diagram.wrap":       "t331",
	}
	type property struct{ Type, Description string }
	type tool struct {
		Name, Title, Description string
		InputSchema              struct {
			Properties map[string]property
			Required   []string
		}
	}
	var server struct{ Result struct{ Tools []tool } }
	if err := json.Unmarshal(apitest.Load(t, "mcp_tools").Body, &server); err != nil {
		t.Fatal(err)
	}
	c := startMCP(t, serveRecorded(t).url)
	var ours []tool
	raw, _ := json.Marshal(at(c.ask("tools/list", ""), "result", "tools"))
	if err := json.Unmarshal(raw, &ours); err != nil {
		t.Fatal(err)
	}
	names := func(ts []tool) []string {
		var n []string
		for _, x := range ts {
			n = append(n, x.Name)
		}
		return n
	}
	if !slices.Equal(names(ours), names(server.Result.Tools)) {
		t.Fatalf("tools: ours %q, the server's %q", names(ours), names(server.Result.Tools))
	}
	differ := map[string][2]string{}
	for n, theirs := range server.Result.Tools {
		mine := ours[n]
		differ[mine.Name+".title"] = [2]string{mine.Title, theirs.Title}
		differ[mine.Name+".description"] = [2]string{mine.Description, theirs.Description}
		differ[mine.Name+".required"] = [2]string{fmt.Sprint(mine.InputSchema.Required), fmt.Sprint(theirs.InputSchema.Required)}
		keys := map[string]bool{}
		for k := range mine.InputSchema.Properties {
			keys[k] = true
		}
		for k := range theirs.InputSchema.Properties {
			keys[k] = true
		}
		for k := range keys {
			a, b := mine.InputSchema.Properties[k], theirs.InputSchema.Properties[k]
			differ[mine.Name+"."+k] = [2]string{a.Type + ": " + a.Description, b.Type + ": " + b.Description}
		}
	}
	var keys []string
	for k := range differ {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	// Five tools: three keys each, and their 50 properties.
	if len(keys) != 65 {
		t.Errorf("compared %d, want 65: %q", len(keys), keys)
	}
	for _, k := range keys {
		pair, why := differ[k], ahead[k]
		if why == "" {
			why = behind[k]
		}
		switch {
		case pair[0] != pair[1] && why == "":
			t.Errorf("%s:\n ours     %s\n server's %s", k, pair[0], pair[1])
		case pair[0] == pair[1] && why != "":
			t.Errorf("%s matches the server's again: take it out of ahead or behind (%s)", k, why)
		}
	}
	for k := range ahead {
		if _, ok := differ[k]; !ok {
			t.Errorf("ahead names %s, which neither has", k)
		}
	}
	for k := range behind {
		if _, ok := differ[k]; !ok {
			t.Errorf("behind names %s, which neither has", k)
		}
	}
}

// The themes and languages the tools name are the server's, as its
// capabilities list them.
func TestTheMCPToolsNameTheServersThemes(t *testing.T) {
	var caps struct {
		Themes   []string
		Diagrams struct{ Themes []string }
	}
	if err := json.Unmarshal(apitest.Load(t, "capabilities").Body, &caps); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(chartThemes, caps.Themes) || !slices.Equal(diagramThemes, caps.Diagrams.Themes) {
		t.Errorf("themes: ours %q and %q, the server's %q and %q", chartThemes, diagramThemes, caps.Themes, caps.Diagrams.Themes)
	}
}
