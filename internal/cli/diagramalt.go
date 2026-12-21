package cli

import (
	"cmp"
	"strings"
)

// diagramKinds is what each type of diagram is called, by the word its
// Mermaid opens with, less a -beta or -v2 after it.
var diagramKinds = map[string]string{
	"graph":              "Flowchart",
	"flowchart":          "Flowchart",
	"flowchart-elk":      "Flowchart",
	"sequenceDiagram":    "Sequence diagram",
	"classDiagram":       "Class diagram",
	"stateDiagram":       "State diagram",
	"erDiagram":          "Entity relationship diagram",
	"requirementDiagram": "Requirement diagram",
	"gantt":              "Gantt chart",
	"pie":                "Pie chart",
	"xychart":            "XY chart",
	"quadrantChart":      "Quadrant chart",
	"radar":              "Radar chart",
	"timeline":           "Timeline",
	"journey":            "User journey",
	"kanban":             "Kanban board",
	"packet":             "Packet diagram",
	"gitGraph":           "Git graph",
	"mindmap":            "Mind map",
	"treemap":            "Treemap",
	"sankey":             "Sankey diagram",
	"block":              "Block diagram",
	"architecture":       "Architecture diagram",
	"ishikawa":           "Ishikawa diagram",
	"venn":               "Venn diagram",
	"eventmodeling":      "Event model",
	"C4Context":          "C4 diagram",
	"C4Container":        "C4 diagram",
	"C4Component":        "C4 diagram",
	"C4Dynamic":          "C4 diagram",
	"C4Deployment":       "C4 diagram",
}

// titledKinds are the types in which a line that opens with the word
// title is the diagram's title. In the others it is a node or a state of
// that name (title --> done), and a title is front matter's.
var titledKinds = map[string]bool{
	"sequenceDiagram": true, "gantt": true, "pie": true, "xychart": true, "quadrantChart": true,
	"radar": true, "timeline": true, "journey": true, "packet": true, "venn": true,
	"C4Context": true, "C4Container": true, "C4Component": true, "C4Dynamic": true, "C4Deployment": true,
}

// diagramAlt is a diagram's alternative text where none was given: the
// title its Mermaid gives it with described, the server's words for what
// was drawn (titled, t327); or else what kind of diagram it is (Sequence
// diagram), or Diagram for a kind not known here. The title is
// accTitle's, which Mermaid has for this; or front matter's; or a title
// line's, in the types that have one. Every diagram's was the word
// Diagram, which says nothing of the picture to someone who cannot see
// it, where a chart's has been its title.
func diagramAlt(source []byte, described string) string {
	lines := strings.Split(strings.ReplaceAll(string(source), "\r\n", "\n"), "\n")
	front, body := frontMatterTitle(lines)
	acc, stated, kind := bodyTitle(body)
	return cmp.Or(titled(cmp.Or(acc, front, stated), described), diagramKinds[kind], "Diagram")
}

// frontMatterTitle is the title in a diagram's front matter, the YAML
// between a first line of --- and the next, and the lines after it: ""
// and every line where there is none. The title is a key of the front
// matter's own, at the line's start, not one under config.
func frontMatterTitle(lines []string) (title string, body []string) {
	at := 0
	for at < len(lines) && strings.TrimSpace(lines[at]) == "" {
		at++
	}
	if at == len(lines) || strings.TrimSpace(lines[at]) != "---" {
		return "", lines
	}
	for at++; at < len(lines) && strings.TrimSpace(lines[at]) != "---"; at++ {
		if v, ok := strings.CutPrefix(lines[at], "title:"); ok && title == "" {
			title = titleText(v)
		}
	}
	return title, lines[min(at+1, len(lines)):]
}

// bodyTitle is what a diagram's lines after its front matter say of it:
// its accTitle, the title a line of it states, and its kind, the word it
// opens with less a -beta or -v2. Comments and directives (%%) are
// passed over.
func bodyTitle(lines []string) (acc, stated, kind string) {
	for _, line := range lines {
		line = strings.TrimSpace(line)
		switch {
		case line == "" || strings.HasPrefix(line, "%%"):
		case kind == "":
			word := strings.Fields(line)[0]
			kind = strings.TrimSuffix(strings.TrimSuffix(strings.TrimRight(word, ":;"), "-beta"), "-v2")
			// A pie's title may be on its first line: pie showData title Pets.
			if _, v, ok := strings.Cut(line[len(word):]+" ", " title "); ok && kind == "pie" {
				stated = titleText(v)
			}
		case strings.HasPrefix(line, "accTitle:") && acc == "":
			acc = titleText(strings.TrimPrefix(line, "accTitle:"))
		case stated == "" && titledKinds[kind]:
			stated = statedTitle(line)
		}
	}
	return acc, stated, kind
}

// statedTitle is the title a line states, title Sign in or a sequence
// diagram's title: Sign in, or "" of any other line: one that only
// starts with the word (titles->>B) is not one.
func statedTitle(line string) string {
	v, ok := strings.CutPrefix(line, "title")
	if !ok || !strings.ContainsAny(v[:min(len(v), 1)], " \t:") {
		return ""
	}
	return titleText(v)
}

// titleText is a title as its line writes it, on one line and without
// the quotes or the colon it may be written with.
func titleText(s string) string {
	s = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(s), ":"))
	for _, q := range []string{`"`, `'`} {
		if len(s) >= 2 && strings.HasPrefix(s, q) && strings.HasSuffix(s, q) {
			s = s[1 : len(s)-1]
		}
	}
	return strings.Join(strings.Fields(s), " ")
}
