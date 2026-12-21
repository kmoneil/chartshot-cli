package cli

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/kmoneil/chartshot-cli/internal/api/apitest"
)

// A diagram's alternative text is the title its Mermaid gives it, or
// else what kind of diagram it is: every one's was the word Diagram.
func TestADiagramsAltIsItsTitleOrItsKind(t *testing.T) {
	for _, c := range []struct{ source, want string }{
		{helloDiagram, "Sequence diagram"},
		{"flowchart TD\n    A --> B\n", "Flowchart"},
		{"graph LR;\n    A --> B\n", "Flowchart"},
		{"stateDiagram-v2\n    [*] --> Still\n", "State diagram"},
		{"xychart-beta\n    x-axis [jan, feb]\n    bar [1, 2]\n", "XY chart"},
		{"gitGraph:\n    commit\n", "Git graph"},
		{"C4Context\n    Person(a, \"A\")\n", "C4 diagram"},
		// A comment, a directive and blank lines come before the type.
		{"\n%% how sign in goes\n%%{init: {\"theme\": \"forest\"}}%%\n\nerDiagram\n    A ||--o{ B : has\n", "Entity relationship diagram"},
		// Its title: front matter's, a title line's, a pie's on its first line.
		{"---\ntitle: Sign in\nconfig:\n  title: not this\n---\nsequenceDiagram\n    A->>B: hi\n", "Sign in"},
		{"---\ntitle: \"How a change ships\"\n---\nflowchart TD\n    A --> B\n", "How a change ships"},
		{"gantt\n    title  A release,   week by week\n    section One\n", "A release, week by week"},
		{"sequenceDiagram\n    title: Sign in\n    A->>B: hi\n", "Sign in"},
		{"xychart-beta\n    title \"Sales\"\n    bar [1, 2]\n", "Sales"},
		{"pie showData title Pets\n    \"Dogs\" : 3\n", "Pets"},
		{"pie\n    title Pets\n    \"Dogs\" : 3\n", "Pets"},
		{"venn-beta\n    title Who drew a chart\n    set A:3\n", "Who drew a chart"},
		// An Ishikawa diagram's first line under it is its problem, not a title.
		{"ishikawa\n    Charts load slowly\n    The data\n", "Ishikawa diagram"},
		{"eventmodeling\n    tf 01 ui Checkout\n", "Event model"},
		// accTitle is written to be this, and wins over a title.
		{"---\ntitle: Sign in\n---\nsequenceDiagram\n    accTitle: A browser signs in through the API\n    A->>B: hi\n", "A browser signs in through the API"},
		{"sequenceDiagram\r\n    accTitle: Sign in\r\n", "Sign in"},
		// A node named title is not one, where the type has no title line;
		// nor is a word that only starts with it.
		{"flowchart TD\n    title --> done\n", "Flowchart"},
		{"sequenceDiagram\n    titles->>B: hi\n", "Sequence diagram"},
		{"gantt\n    title\n", "Gantt chart"},
		// A type not known here, and nothing at all.
		{"zenuml\n    A.b()\n", "Diagram"},
		{"---\ntitle: never closed\n", "never closed"},
		{"", "Diagram"},
		{"%% only a comment\n", "Diagram"},
	} {
		if got := diagramAlt([]byte(c.source), ""); got != c.want {
			t.Errorf("%q: alt %q, want %q", c.source, got, c.want)
		}
	}
}

// Every type the kinds are named for has a name that reads as one, and
// a type with a title line is one of them.
func TestEveryDiagramKindHasAName(t *testing.T) {
	for word, name := range diagramKinds {
		if name == "" || name == "Diagram" || strings.ToUpper(name[:1]) != name[:1] || strings.HasSuffix(word, "-beta") || strings.HasSuffix(word, "-v2") {
			t.Errorf("%s is named %q", word, name)
		}
	}
	for word := range titledKinds {
		if diagramKinds[word] == "" {
			t.Errorf("%s has a title line and no name", word)
		}
	}
}

// Every type the server says it draws has a name here, by the word its
// Mermaid opens with: Ishikawa and Venn diagrams came to the server and
// were called Diagram. make record brings a new one to this test.
func TestEveryDiagramTypeTheServerDrawsHasAName(t *testing.T) {
	var c struct {
		Diagrams struct {
			Types []struct{ Name, Keyword string } `json:"types"`
		} `json:"diagrams"`
	}
	if err := json.Unmarshal(apitest.Load(t, "capabilities").Body, &c); err != nil || len(c.Diagrams.Types) == 0 {
		t.Fatalf("the recorded capabilities list no diagram types: %v", err)
	}
	for _, d := range c.Diagrams.Types {
		kind := strings.TrimSuffix(strings.TrimSuffix(d.Keyword, "-beta"), "-v2")
		if diagramKinds[kind] == "" {
			t.Errorf("%s (%s) has no name", d.Name, d.Keyword)
		}
	}
}

// render --html writes a diagram's alt as url does, from its file.
func TestRenderHTMLNamesADiagramInItsAlt(t *testing.T) {
	inTempDir(t, map[string]string{"hello.mmd": helloDiagram, "ship.mmd": "---\ntitle: How a change ships\n---\n" + helloDiagram})
	srv := serveRecorded(t, "diagram_png")
	r := srv.chartshot("render", "hello.mmd", "ship.mmd", "--html")
	if r.code != 0 || !strings.Contains(r.stdout, `<img src="hello.png" `) || !strings.Contains(r.stdout, ` alt="`+helloDescribed+`">`+"\n") ||
		!strings.Contains(r.stdout, ` alt="How a change ships. `+helloDescribed+`">`+"\n") {
		t.Errorf("%+v", r)
	}
	if r = srv.chartshot("render", "hello.mmd", "--html", "--alt", "Alice greets Bob"); r.code != 0 || !strings.HasSuffix(r.stdout, ` alt="Alice greets Bob">`+"\n") {
		t.Errorf("--alt: %+v", r)
	}
}
