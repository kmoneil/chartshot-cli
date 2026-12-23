package skill

import (
	"slices"
	"strings"
	"testing"
)

func TestTheShortGuideAndEveryTopicInOrderAreTheGuide(t *testing.T) {
	joined := Frontmatter + Text[len(Frontmatter):len(Text)-len(body)] + Short()
	topics := 0
	for _, s := range Sections() {
		if s.start < len(Short()) {
			continue
		}
		// After the short guide, every section is a topic's.
		if s.Topic == "" {
			t.Fatalf("a section after the short guide is no topic's: %q", firstLine(s.Text))
		}
		if got, _ := Topic(s.Topic); got != s.Text {
			t.Errorf("Topic(%q) is not its section", s.Topic)
		}
		joined += s.Text
		topics++
	}
	if joined != Text {
		t.Error("the frontmatter, the short guide and the topics, in order, are not the guide")
	}
	if topics < 9 {
		t.Errorf("%d topics", topics)
	}
}

func TestATopicIsItsHeadingThroughTheLineBeforeTheNext(t *testing.T) {
	render, ok := Topic("render")
	if !ok || !strings.HasPrefix(render, "## Draw an image: chartshot render\n") {
		t.Fatalf("render: %q", firstLine(render))
	}
	if strings.Contains(render, "\n## ") {
		t.Error("render's section runs into the next")
	}
	for _, name := range []string{"", "nope", "chartshot", "Render"} {
		if _, ok := Topic(name); ok {
			t.Errorf("Topic(%q) found one", name)
		}
	}
	if names := Topics(); !slices.Equal(names[:4], []string{"render", "validate", "url", "examples"}) {
		t.Errorf("topics %q", names)
	}
}

func TestAHeadingNamesATopicWhenItEndsWithChartshotAndAWord(t *testing.T) {
	for heading, want := range map[string]string{
		"## Draw an image: chartshot render": "render",
		"## Which chart? chartshot choose":   "choose",
		"## Which: chartshot skill choose":   "choose",
		"## This guide: chartshot skill":     "skill",
		"## The loop":                        "",
		"## chartshot":                       "",
		"## Every command":                   "",
	} {
		if got := topicOf(heading); got != want {
			t.Errorf("topicOf(%q) = %q, want %q", heading, got, want)
		}
	}
}

func TestTheShortGuideFitsAndHoldsWhatEveryCommandNeeds(t *testing.T) {
	short := Short()
	if !strings.HasPrefix(short, "# chartshot: ") {
		t.Errorf("the short guide opens %q", firstLine(short))
	}
	// An agent's harness keeps the start of a long output; the short
	// guide is read whole.
	if len(short) > 12_000 {
		t.Errorf("the short guide is %d bytes", len(short))
	}
	// 30,000 is what Claude Code shows of one command's output; past it,
	// the rest is saved to a file. Only skill --all prints the guide
	// whole (the default is the short guide, and a topic is its part), so
	// it may grow past that, slowly, when a change needs the bytes.
	// 42,200 since errorBar and print sizes (t226), 42,300 since --src
	// (t246), 43,800 since a dashboard in one option, an option brought
	// over from JavaScript and Mermaid's own config (t226), 44,400 since
	// --style (t224), 44,650 since a newer chartshot said (t252), 45,050
	// since what the server draws otherwise than Mermaid (t249), 45,250
	// since csv draws in the one call (t255), 45,500 since --set (t260),
	// 45,750 since csv --print (t256), 46,400 since the loop opens with a
	// CSV drawn in one call and what stands in place of a script (t261),
	// 46,550 since render --crop (t257), 46,700 since csv reads JSON
	// rows (t259), 47,150 since panels (t258), 47,550 since a diagram's
	// --shape (t264), 48,050 since the warnings of labels cut short, of
	// text on a line and of a mark's label past its pin, a band over
	// whole labels and a scatter's opacity (t250), 48,100 since a stack
	// of panels carries its height (t265), 48,500 since a diagram's --page
	// and --legend (t269), 48,650 since a colour named by its place,
	// palette(N) (t271), 48,800 since the topics are named under the
	// lead (t299), 48,900 since csv's stderr says first what may keep a
	// chart from the file's numbers (t325), 49,000 since the alt text is
	// csv's description where --alt is not given (t304), 49,100 since
	// --highlight works in panels (t286), 49,200 since csv draws a
	// waterfall (t281), 49,450 since csv draws an interval and a forest
	// plot (t293), 49,600 since csv draws candles (t282), 49,700 since
	// --split draws twelve panels in rows (t292), 49,750 since render
	// --narrow draws a phone's twin (t285), 49,900 since csv draws a
	// treemap from paths (t291), 50,000 since -w takes mm and --dpi
	// is written in the PNG (t283), 50,050 since render_too_large says
	// fewer grids where it said fewer points (t328), 50,150 since a
	// diagram says its smallest text's size (t329), 50,450 since --wrap
	// lays a diagram's long chain out to -w (t331), 50,900 since --gif and
	// --apng play a chart's entry (t337), 51,150 since an image's alt
	// and --json say what the server drew (t327), 51,500 since each
	// warning's line ends with its code and --accept takes one (t298),
	// 51,600 since csv draws a column's name spaced (t365), 52,200 since
	// it says --grey, --comment, a series' common keys and the shape -w
	// gives csv's file, and quotes --set's brackets (t366), 52,300 since
	// --by's panels share a scale (t367), 52,400 since csv draws a
	// calendar (t370), 52,650 since a chart's SVG draws alike outside a
	// browser (t386), 52,750 since a diagram's two newer themes (t390),
	// 52,850 since csv's --since and --until (t377), 52,950 since csv
	// thins the lines it draws and --limit's line goes in each panel
	// (t375), 53,000 since a mean's --spread and --points (t368),
	// 53,100 since url -o (t380), 53,300 since csv --type dependencies
	// and its row in the choose table (t373), 53,550 since --type roc and
	// pr and theirs (t372), 53,800 since --type parallel and its (t371),
	// 53,900 since validate takes several files (t398), 54,000 since the
	// server draws maps (t407), 54,100 since --columns and --print look
	// past a row of another length (t397), 54,300 since examples --shows
	// (t402), 55,050 since choose says how a chart makes its point, as
	// the site's llms.txt does (t401), 55,450 since the unit on the top
	// number alone, as the server reads showMaxLabel (t392), 55,650 since
	// the edge's limit, 150 requests in 10 seconds an address (t422),
	// 55,700 since capabilities --keys (t440), 55,900 since two-line
	// text's lineHeight (t453), 55,950 since --split's bar-horizontal
	// (t442), 56,000 since small multiples' own scales (t457), 56,050
	// since --low-high's floating bars (t430), 56,200 since a time's
	// parts as columns (t445), 56,300 since --rolling's chosen columns,
	// panels and moving average (t446), 56,350 since an axis's placeholder
	// drawn as written (t451), 56,400 since --check-colors' palette come
	// round again (t437), 56,500 since a map region's own colour and
	// label (t450), 56,600 since a time axis's first label's month
	// (t411), 56,750 since a diagram's --max-width (t443), 56,800 since
	// --dark's --bg transparent (t463), 56,950 since a warning's series
	// by name, and W1006 beside W1001 (t464), 57,100 since validate names
	// a flowchart's line to move (t460), 57,250 since diagrams at one
	// scale, --same-text (t476), 57,850 since a chart that plays through
	// steps, a timeline (t477), 57,900 since csv --dark --html (t478),
	// 58,050 since a year by month grid of changes (t480), 58,350 since
	// labels at chosen values and a legend's entries as drawn (t484),
	// 58,500 since a flowchart on a grid and four diagram themes (t510),
	// 58,650 since a run of numbers is a line (t482), 59,900 since a
	// label's formats, spans (range) and a chart a group (facet) (t511),
	// 60,200 since csv --type range (t515), 60,300 since a GIF's frames
	// as stills (t495), 60,400 since a window of dates as gaps (t497),
	// 60,500 since a parallel chart's rows picked out (t503), 60,550
	// since a limit for one panel (t523), 60,700 since a ratio of each
	// column and of the row before (t501), 61,000 since a second file
	// joined on x (t498).
	if len(Text) > 61_000 {
		t.Errorf("the guide is %d bytes, past its 61,000", len(Text))
	}
	for _, part := range []string{"## The loop", "## Warnings", "## Exit status", "## Limits", "## Every command"} {
		if !strings.Contains(short, "\n"+part+"\n") {
			t.Errorf("the short guide lacks %q", part)
		}
	}
	// The topics are named under the lead as well as at the end, which
	// is what a host that cuts a long output loses (t299).
	lead := short[:strings.Index(short, "\n## ")]
	at := strings.Index(lead, "\nTopics, each `chartshot skill TOPIC`: ")
	line, _, _ := strings.Cut(lead[max(at, 0):], "\n\n")
	if at < 0 || strings.Join(strings.Fields(line), " ") != "Topics, each `chartshot skill TOPIC`: "+strings.Join(Topics(), ", ")+" (each told of at the end)." {
		t.Errorf("the short guide's lead does not name every topic, in order:\n%s", lead)
	}
	// One line for each topic, saying how to read it.
	for _, name := range Topics() {
		if !strings.Contains(short, "`chartshot skill "+name+"`") {
			t.Errorf("the short guide does not point at topic %s", name)
		}
	}
}

func TestTheStubIsNoCopy(t *testing.T) {
	stub := Stub()
	if !strings.HasPrefix(stub, Frontmatter) || !strings.Contains(stub, "Run `chartshot skill` and follow what it prints") {
		t.Errorf("stub:\n%s", stub)
	}
	if strings.Contains(stub, "## ") || len(stub) > len(Frontmatter)+200 {
		t.Error("the stub holds the guide, which would go stale")
	}
	if !strings.Contains(Frontmatter, "\nname: chartshot\n") || !strings.Contains(Frontmatter, "\ndescription: ") {
		t.Errorf("frontmatter:\n%s", Frontmatter)
	}
}

func TestTheGuideHasNoEmDash(t *testing.T) {
	if i := strings.IndexRune(Text, '—'); i >= 0 {
		t.Errorf("an em dash at byte %d: %q", i, Text[max(0, i-30):min(len(Text), i+30)])
	}
}

func firstLine(s string) string {
	line, _, _ := strings.Cut(s, "\n")
	return line
}
