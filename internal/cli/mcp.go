package cli

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"math"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/kmoneil/chartshot-cli/internal/api"
	"github.com/kmoneil/chartshot-cli/internal/buildinfo"
	"github.com/kmoneil/chartshot-cli/internal/examples"
	"github.com/kmoneil/chartshot-cli/internal/exitcode"
	"github.com/kmoneil/chartshot-cli/internal/mcp"
	"github.com/kmoneil/chartshot-cli/internal/report"
)

var mcpCommand = Command{
	Name:    "mcp",
	Summary: "serve the chart and diagram tools to an AI agent over MCP, on stdin and stdout",
	Help: "Serves five tools over the Model Context Protocol, for a client that\n" +
		"starts chartshot itself: render_chart (an option in; the PNG, its\n" +
		"entry played as an animated PNG, or the chart as text, and its\n" +
		"warnings out), validate_chart (the warnings\n" +
		"only, nothing drawn), chart_reference (the types, and a working\n" +
		"option or diagram for each), render_diagram (a diagram in Mermaid in;\n" +
		"the PNG, or the diagram as text, out) and validate_diagram (what is\n" +
		"wrong, by line and column). A chart or diagram drawn with warnings\n" +
		"comes back with them; given \"strict\": true, the two draw tools return\n" +
		"an error that lists them, and no image. It speaks the protocol's\n" +
		"2026-07-28 revision and the 2025 ones with initialize.\n" +
		"stdout is the protocol's alone; stderr is the log.\n" +
		"\n" +
		"Calls run four at a time, the rest in the order they came, and each is\n" +
		"answered when it is drawn. A call the host cancels is not answered:\n" +
		"dropped if it has not started, its request cancelled if it has.\n" +
		"\n" +
		"Each call is answered within --within (9s) of when it came, its wait\n" +
		"for a turn counted, as a host that cuts a call at 10 seconds needs:\n" +
		"one that waited too long to be drawn in what is left is answered at\n" +
		"once, unsent, and a request gives up at what is left (or at\n" +
		"--timeout, 30s, where that is sooner), and a wait the server asks for\n" +
		"is waited out, twice at most, only where it and 2 seconds to draw\n" +
		"fit in what is left. Else the answer is the server's refusal, with how\n" +
		"long to wait before calling again. A host with a longer limit, that\n" +
		"would sooner wait than be told to, gets the waits of before with\n" +
		"\"args\": [\"mcp\", \"--within\", \"0\"]: each request gives up after\n" +
		"--timeout, and its waits are waited out unless --no-retry.\n" +
		"\n" +
		"To add it to Claude Code:\n" +
		"\n" +
		"  claude mcp add chartshot -- chartshot mcp\n" +
		"\n" +
		"To a client configured in JSON:\n" +
		"\n" +
		"  {\"mcpServers\": {\"chartshot\": {\"command\": \"chartshot\", \"args\": [\"mcp\"]}}}\n" +
		"\n" +
		"A key goes in the server's environment as CHARTSHOT_KEY:\n" +
		"`claude mcp add chartshot -e CHARTSHOT_KEY=... -- chartshot mcp`, or\n" +
		"\"env\": {\"CHARTSHOT_KEY\": \"...\"} beside \"args\". A host may pass the server\n" +
		"no more of its own environment than PATH and HOME: where the network is\n" +
		"reached through a proxy, HTTPS_PROXY goes in \"env\" too, or every call\n" +
		"fails as the server not reached.\n" +
		"\n" +
		"With nothing installed, the server serves the same tools itself, over\n" +
		"HTTP:\n" +
		"\n" +
		"  claude mcp add --transport http chartshot https://charts.littleguy.dev/mcp",
	Bind: func(fs *flag.FlagSet) Run {
		net := bindNet(fs)
		within := orNone(defaultWithin)
		fs.Var(&within, "within", "answer each call within this `time` of when it came, its wait for a turn, its requests and the waits the server asks for together: seconds, or 9s (9s when not given), or 0 for no such limit")
		return func(ctx context.Context, inv *Invocation) report.Report {
			if len(inv.Args) > 0 {
				return inv.usagef("takes no arguments, and was given: %s", strings.Join(inv.Args, " "))
			}
			if inv.JSON {
				return inv.usagef("speaks JSON-RPC on stdout, and --json would write there too: leave it out")
			}
			// Calls run side by side, and each may say a wait on stderr.
			inv.Stderr = &lockedStderr{w: inv.Stderr}
			c, rep := net.client(inv)
			if rep != nil {
				return *rep
			}
			srv := &mcp.Server{
				Name:         "chartshot",
				Version:      buildinfo.Version(),
				Instructions: mcpInstructions,
				Tools:        withinEach(chartTools(c, inv.now), c, time.Duration(within)),
				Log:          inv.Stderr,
			}
			if err := srv.Serve(ctx, inv.Stdin, inv.Stdout); err != nil {
				return report.Report{Exit: exitcode.File, Error: &report.Error{
					Code:   report.CodeUnreadableInput,
					Title:  "The MCP stream could not be read",
					Detail: "stdin: " + err.Error(),
				}}
			}
			// Nothing to print: stdout was the protocol's.
			return report.Report{}
		}
	},
}

// defaultWithin is the time a tool call is given in all when --within
// is not: under the 10 s some hosts cut a call at, so that a call that
// would wait past it is answered with the wait in time. With the default
// flags, 47 of 150 calls in a run's chat bot were answered after 10 s,
// the CLI sitting through the server's waits (t307).
const defaultWithin = 9 * time.Second

// withinEach is tools, each call given d in all by c's clock (no limit
// for 0), from when it came: a call that waits its turn (mcp.MaxCalls)
// has that much less. Counted from when it started, five calls at once
// were answered at 9 s, then 9 s after that, then at 14.6 s, where help
// mcp says each is answered within 9 s (t355). A call left too little
// to draw (api.RoomToDraw) is answered at once, unsent.
func withinEach(tools []mcp.Tool, c *api.Client, d time.Duration) []mcp.Tool {
	if d <= 0 {
		return tools
	}
	for i := range tools {
		call := tools[i].Call
		tools[i].Call = func(ctx context.Context, args json.RawMessage) mcp.Result {
			var waited time.Duration
			if at, ok := mcp.Arrived(ctx); ok {
				waited = max(time.Since(at), 0)
			}
			// Under RoomToDraw only from a time that had it: --within 1s
			// is a host's own tight limit, and its calls are sent.
			if left := d - waited; left <= 0 || left < api.RoomToDraw && d >= api.RoomToDraw {
				return mcp.Failed(queuedOut(waited, d))
			}
			ctx, cancel := c.WithinAfter(ctx, d, waited)
			defer cancel()
			return call(ctx, args)
		}
	}
	return tools
}

// queuedOut is the answer to a call that waited its turn until too
// little of d was left to draw it, and so was not sent.
func queuedOut(waited, d time.Duration) string {
	return fmt.Sprintf("not sent: this call waited %.1f s for its turn, %d calls being drawn at once and a batch's one by one, and too little of the %s it is answered within was left to draw it; "+
		"call again, or make fewer calls at once\n", waited.Seconds(), mcp.MaxCalls, d)
}

// orNone is a time as --timeout takes it, or 0 for none.
type orNone seconds

func (s *orNone) String() string { return time.Duration(*s).String() }

func (s *orNone) Set(v string) error {
	if n, err := strconv.ParseFloat(v, 64); err == nil && n == 0 {
		*s = 0
		return nil
	}
	if d, err := time.ParseDuration(v); err == nil && d == 0 {
		*s = 0
		return nil
	}
	return (*seconds)(s).Set(v)
}

// mcpInstructions is what the client is told chartshot is for, and how to
// start.
const mcpInstructions = "chartshot draws charts with its own charting engine, written from scratch " +
	"in Zig: no browser, no JavaScript. A chart is described by its option: JSON with " +
	"its series, axes and title; keys that look familiar are read as this engine reads them, " +
	"and validate_chart says what it did not read. Start with chart_reference: with no type it lists the types " +
	"of chart; with one it gives a working option to change. validate_chart says what the " +
	"server would not draw as asked (a key left out, text over text), and where, without " +
	"drawing; render_chart returns the PNG, its entry played as an animated PNG, or the chart as text for a terminal or a code block, and " +
	"those warnings. Each warning has a path into the option: fix the option there and draw again. " +
	"It draws diagrams in Mermaid too (sequence, flowchart, class, state, gantt and more): " +
	"render_diagram returns the PNG, or the diagram as text for a terminal or a code block, and " +
	"validate_diagram says what is wrong and where, by line and column; chart_reference lists an " +
	"example of each type."

// lockedStderr writes one call's word at a time: two calls' waits, or a
// wait and the server's log, do not run into each other.
type lockedStderr struct {
	mu sync.Mutex
	w  io.Writer
}

func (l *lockedStderr) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.w.Write(p)
}

// chartArgFlags is each argument of render_chart and validate_chart that is
// one of render's chart options, by the option's flag: the two are one
// list, and a test holds them to it.
var chartArgFlags = map[string]string{
	"w":            "width",
	"h":            "height",
	"dpr":          "pixelRatio",
	"theme":        "theme",
	"bg":           "background",
	"locale":       "locale",
	"tz":           "timeZone",
	"check-colors": "checkColors",
	"cols":         "columns",
	"rows":         "rows",
	"ascii":        "ascii",
}

// chartSchema is validate_chart's arguments, and renderChartSchema
// render_chart's, the same and strict.
var (
	chartSchema       = chartSchemaWith("")
	renderChartSchema = chartSchemaWith(",\n\t\t" + strictArg("chart"))
)

// strictArg is the strict argument of the tool that draws a chart or a
// diagram (noun): render's --strict (t326).
func strictArg(noun string) string {
	return `"strict": {"type": "boolean", "description": "With true, a ` + noun + ` with any warning is not returned: the result is an error that lists the warnings. Leave it out to get the ` + noun + ` with its warnings."}`
}

// chartSchemaWith is render_chart's and validate_chart's arguments, and
// more after them. format is render's --apng and --txt, the formats a
// tool's answer holds beside a still PNG: an image block is a PNG, still
// or played (t387).
func chartSchemaWith(more string) json.RawMessage {
	return json.RawMessage(fmt.Sprintf(`{
	"type": "object",
	"properties": {
		"option": {"type": "object", "description": "The chart: its series, axes, title and the rest, as JSON. chart_reference gives a working one for each type, to start from."},
		"format": {"type": "string", "enum": ["png", "apng", "txt"], "description": "png, the default, for an image; apng for an animated PNG that plays the chart's entry, bars growing and lines drawing, and shows the finished chart where it does not play; or txt for the chart as text, which shows where no image does (a terminal, a code block) and can be read back: bars and areas as patterns, lines as braille, a series' points as markers, each told apart in the legend. Text leaves turned labels out, and says so."},
		"width": {"type": "integer", "description": "The width it is laid out at, in pixels: %d when not given."},
		"height": {"type": "integer", "description": "The height it is laid out at, in pixels: %d when not given."},
		"pixelRatio": {"type": "number", "description": "The pixel ratio, 1 to 8: 2 for a PNG that is sharp on a high-density screen, with twice the pixels each way."},
		"theme": {"type": "string", "enum": %s, "description": "The theme: %s; default when not given. A colour the option writes palette(N) is the theme's Nth, from 0, and follows the theme."},
		"background": {"type": "string", "description": "The background where the option sets no backgroundColor: a CSS colour, or transparent; it wins over a theme's ground. Theme dark with transparent is the dark theme's light text and no ground, for a dark page."},
		"locale": {"type": "string", "enum": %s, "description": "The language of month and weekday names, and how a value axis's numbers are written: %s; en when not given. de, es and pt-br write 1.234,5 and fr 1 234,5, where en, ja and zh write 1,234.5. A label's own value and {c} take the decimal mark and no grouping (1234,5 for de, beside an axis's 1.234,5), and a point's two values part with \"; \" where the mark is a comma (1500; 0,5). A category axis's labels are written as the option writes them: put dates on a time axis for month names."},
		"timeZone": {"type": "string", "description": "The clock a time axis puts its ticks on and labels in, and reads a date written with no zone on: an IANA name such as Europe/Berlin or America/New_York (in any case), UTC, or an offset from UTC such as +02:00, -0530 or +2, to 14 hours; UTC when not given. A zone labels each side of a daylight saving change in its own time. An option's useUTC labels in UTC whatever this is."},
		"checkColors": {"type": "boolean", "description": "true to warn also of text under WCAG AA contrast (4.5:1), of series colours that look alike, plainly or to a colour-blind reader, and of labels a grid line shows through: worth asking before a chart is shipped. false when not given, when only text under 3:1, close to unreadable, is warned of."},
		"columns": {"type": "integer", "description": "As text: its width in columns, 40 to 200: %d when not given."},
		"rows": {"type": "integer", "description": "As text: its height in rows, 8 to 100. When not given, as many as keep the aspect of width by height, a row being twice as tall as a column is wide."},
		"ascii": {"type": "boolean", "description": "As text: true for plain ASCII (# %% = + for fills, - | + for axes, ~ / \\ for lines) in place of shading, braille and box-drawing characters, its labels spelled in ASCII (é as e, € as EUR)."}%s
	},
	"required": ["option"],
	"additionalProperties": false
}`, api.DefaultWidth, api.DefaultHeight, enumOf(chartThemes), listedOr(chartThemes), enumOf(chartLocales), listedOr(chartLocales), api.DefaultColumns, more))
}

// chartThemes and chartLocales are the server's, as its capabilities and
// its own tools list them: named in the tools' schemas, as an enum and
// in words, so that a model need not guess them (t213: a bot's host
// found neither). A test holds them to the recorded capabilities.
var (
	chartThemes   = []string{"default", "dark", "paper", "pastel", "cool", "soft", "mint", "crimson", "vivid", "bold"}
	chartLocales  = []string{"en", "de", "es", "fr", "ja", "pt-br", "zh"}
	diagramThemes = []string{"default", "neutral", "dark", "forest", "base", "neo", "neo-dark", "redux", "redux-dark", "redux-color", "redux-dark-color"}
)

// enumOf is a JSON array of names, for a schema's enum.
func enumOf(names []string) string {
	b, _ := json.Marshal(names)
	return string(b)
}

var referenceSchema = json.RawMessage(`{
	"type": "object",
	"properties": {
		"type": {"type": "string", "description": "A type of chart or diagram, or an example's name, such as bar, line-stacked, pie or flowchart. Leave it out for the list."}
	},
	"additionalProperties": false
}`)

// The arguments of render_diagram and validate_diagram, a property a
// line: validate_diagram's are render_diagram's without those of the
// text form.
const (
	diagramSourceArg = `"source": {"type": "string", "description": "The diagram, in Mermaid: its first word names its type, as sequenceDiagram or flowchart."}`
	diagramFormatArg = `"format": {"type": "string", "enum": ["png", "txt"], "description": "png, the default, for an image; or txt for the diagram as text, which shows where no image does (a terminal, a code block) and can be read back. As text, only sequence, flowchart and state diagrams are drawn so far."}`
	diagramTextArgs  = `"columns": {"type": "integer", "description": "As text: the width to fit, in columns, 20 to 200: 80 when not given. Labels wrap to fit."},
	"ascii": {"type": "boolean", "description": "As text: true for plain ASCII (+-|<>) in place of box-drawing characters."}`
)

// diagramSizeArgs is the arguments both take for how it is drawn.
var diagramSizeArgs = `"width": {"type": "integer", "description": "The width to scale it to, in pixels: its layout's own when not given. The answer says the size its smallest text shows at, in CSS pixels, and a warning says text shown under 8 px (W0135); wrap lays a long chain out to the width in place of scaling it."},
	"maxWidth": {"type": "integer", "description": "The most width, in pixels, in place of width: a diagram wider than it is scaled down to it, one as wide or narrower drawn at its own width, so one value serves diagrams of any width. The answer says the width drawn; wrap lays a long chain out to it as to a width."},
	"pixelRatio": {"type": "number", "description": "The pixel ratio, 1 to 8: 2 for a PNG that is sharp on a high-density screen, with twice the pixels each way."},
	"theme": {"type": "string", "enum": ` + enumOf(diagramThemes) + `, "description": "The theme: ` + listedOr(diagramThemes) + `; default when not given."},
	"background": {"type": "string", "description": "The background: a CSS colour, or transparent; it wins over the theme's ground."},
	"shape": {"type": "string", "description": "A shape to wrap a long chain toward, its width to its height: \"16:9\" for a slide, \"11:8.5\" for a letter page on its side, or one number, 0.01 to 100. A flowchart, class, state, ER or requirement diagram whose ranks run long is cut into rows (or columns) to come near it; a note after the answer says the shape reached (W0132), with nothing to fix, and a warning why it was left whole (W0133). Laid out whole when not given; not read as text."},
	"legend": {"type": "boolean", "description": "true for a row under a flowchart of each role it names, a swatch and what it is. The roles are classes that need no classDef: external (outside the system), topic (a message topic or queue), compute (a service, function or job), store (a database, bucket or cache) and broken (failing or unwatched), as in ` + "`api[API]:::compute` or `class db store`" + `. Not read as text."},
	"page": {"type": "string", "description": "A page to print it on: letter, legal, tabloid, a3, a4 or a5, each -landscape or -portrait, slide or slide-4:3 (within 1 inch margins; a slide's half an inch), or a size, 6.5x9in or 160x100mm. It prints at its own size (a pixel to 0.75 pt) or smaller to fit, never larger, and one too long for the page is wrapped to its shape first (a note, W0132); the answer says the size it prints at and its smallest text's, and a warning says text printed under 6 pt (W0134). Not read as text."},
	"wrap": {"type": "boolean", "description": "true to lay a long chain wider than width out again to it, in rows, in place of scaling the whole diagram down: a flowchart, class, state, ER or requirement diagram whose ranks run across, so its text stays readable. A note after the answer says the width reached (W0132). Needs width; a shape asked wins over it. Not read as text."}`

var (
	renderDiagramSchema = json.RawMessage(`{
"type": "object",
"properties": {
	` + diagramSourceArg + `,
	` + diagramFormatArg + `,
	` + diagramSizeArgs + `,
	` + diagramTextArgs + `,
	` + strictArg("diagram") + `
},
"required": ["source"],
"additionalProperties": false
}`)
	validateDiagramSchema = json.RawMessage(`{
"type": "object",
"properties": {
	` + diagramSourceArg + `,
	` + diagramSizeArgs + `
},
"required": ["source"],
"additionalProperties": false
}`)
)

// optionDialect is what render_chart and validate_chart say the option
// is, by its keys and three bars that draw, as the server's tools say it
// (chartshot/t165): a host may pass a model the descriptions alone, and
// an option whose format it had to guess was a bare object (t334).
const optionDialect = "The option is JSON in the option format chartshot reads: title, legend, xAxis, yAxis and series, each series a type and its data. " +
	"Three bars: " + exampleOption + ". "

// sentToServer and diagramSent say what a tool sends and to whom, as the
// guide's "What leaves the machine" does, where the tools spoke of "the
// server" alone and a host could not tell its data went anywhere (t400).
// Its own /mcp at charts.littleguy.dev reads the same.
const (
	sentToServer = "The option, numbers and all, is sent to charts.littleguy.dev, which stores no chart."
	diagramSent  = "The diagram is sent to charts.littleguy.dev, which stores no diagram."
)

// exampleOption is the three bars optionDialect gives, which the server
// draws with nothing to warn about.
const exampleOption = `{"xAxis": {"type": "category", "data": ["A", "B", "C"]}, "yAxis": {}, "series": [{"type": "bar", "data": [3, 5, 2]}]}`

// chartTools is the five tools, asking the server through c, with now
// the run's clock for the answers kept. The server's own MCP endpoint
// copies them, their names, schemas and words: a change here is one to
// make there too.
func chartTools(c *api.Client, now func() time.Time) []mcp.Tool {
	return []mcp.Tool{
		{
			Name:  "render_chart",
			Title: "Draw a chart",
			Description: "Draws a chart from its option and returns the PNG, with format apng its entry played, or with format txt the chart as text, " +
				"with each warning the server found: something in the option it did not draw as asked, at its path in the option. " +
				"An option with an error in it, or one that draws nothing, is not drawn: the answer says where. " +
				// What the server's instructions say, which a host may
				// drop (t213).
				optionDialect +
				"For another type, start from chart_reference's working option for it. " +
				"It holds no functions: a formatter is a template string, such as \"{b}: {c}\", or with a format, \"{c:$,.0f}\". " +
				"A PNG's fonts draw no emoji, Arabic or Hebrew, and an option past 64 KB is refused without an account. " +
				sentToServer,
			InputSchema: renderChartSchema,
			Annotations: map[string]bool{"readOnlyHint": true, "openWorldHint": true},
			Call: func(ctx context.Context, args json.RawMessage) mcp.Result {
				return renderChartTool(ctx, c, args)
			},
		},
		{
			Name:  "validate_chart",
			Title: "Check a chart's option",
			Description: "Says what in a chart the server would not draw as asked, and where in its " +
				"option, without drawing it: ok, ok with warnings, or not ok with an error. " +
				optionDialect +
				"Text over other text or a series' line, and text the image's edge cuts, depend on the size: check at the width and height to draw, " +
				"and with format txt at the columns and rows, for what text leaves out. " +
				sentToServer,
			InputSchema: chartSchema,
			Annotations: map[string]bool{"readOnlyHint": true, "openWorldHint": true},
			Call: func(ctx context.Context, args json.RawMessage) mcp.Result {
				r, bad := chartRequest(args)
				if bad != "" {
					return mcp.Failed(bad)
				}
				v, err := c.Validate(ctx, r)
				if err != nil {
					return toolFailure("validate_chart", failure(err, c.BaseURL))
				}
				warnings := warningsOf(v.Warnings)
				errs, others := tally(warnings)
				text := verdict(v.OK, errs, others, 0) + "\n"
				if len(warnings) > 0 {
					text += chartHint(warnings, r.Option) + warningLines(warnings)
				}
				return mcp.Result{Content: []mcp.Content{mcp.Text(text)}}
			},
		},
		{
			Name:        "chart_reference",
			Title:       "Start from a working chart",
			Description: "With no type, lists the types of chart and their examples, then a diagram in Mermaid of each type. With a type, gives a working option for it, or a diagram's source, to change rather than write from nothing.",
			InputSchema: referenceSchema,
			Annotations: map[string]bool{"readOnlyHint": true, "openWorldHint": true},
			Call: func(ctx context.Context, args json.RawMessage) mcp.Result {
				return chartReference(ctx, &exampleSource{c: c, now: now}, args)
			},
		},
		{
			Name:  "render_diagram",
			Title: "Draw a diagram",
			Description: "Draws a diagram in Mermaid and returns the PNG, or with format txt the diagram as text, " +
				"with each warning the server found, by line and column. A diagram with an error is not drawn: " +
				"the answer says where it is. " + diagramSent,
			InputSchema: renderDiagramSchema,
			Annotations: map[string]bool{"readOnlyHint": true, "openWorldHint": true},
			Call: func(ctx context.Context, args json.RawMessage) mcp.Result {
				return renderDiagramTool(ctx, c, args)
			},
		},
		{
			Name:  "validate_diagram",
			Title: "Check a diagram",
			Description: "Says what is wrong in a diagram in Mermaid, and where, by line and column, without " +
				"drawing it: ok, ok with warnings, or not ok with an error, which a diagram is not drawn with. " + diagramSent,
			InputSchema: validateDiagramSchema,
			Annotations: map[string]bool{"readOnlyHint": true, "openWorldHint": true},
			Call: func(ctx context.Context, args json.RawMessage) mcp.Result {
				r, bad := diagramRequest(args, false)
				if bad != "" {
					return mcp.Failed(bad)
				}
				v, err := c.ValidateDiagram(ctx, r)
				if err != nil {
					return diagramToolFailure("validate_diagram", err, c.BaseURL)
				}
				warnings := diagnosticsOf(v.Warnings, "")
				errs, others := tally(warnings)
				text := verdict(v.OK, errs, others, 0) + "\n"
				switch {
				case !v.OK:
					text += "the diagram is not drawn while it has an error; fix each where it points\n"
				case len(warnings) > 0:
					text += diagramHintFor(warnings)
				}
				return mcp.Result{Content: []mcp.Content{mcp.Text(text + diagnosticLines(warnings) + noteLines(v.Notes))}}
			},
		},
	}
}

// diagramRequest is the request the arguments of render_diagram or
// validate_diagram ask for, or what is wrong with them. render is
// whether the format and the text form's arguments are among them.
func diagramRequest(args json.RawMessage, render bool) (api.DiagramRequest, string) {
	var a struct {
		Source     *string  `json:"source"`
		Format     string   `json:"format"`
		Width      *whole   `json:"width"`
		MaxWidth   *whole   `json:"maxWidth"`
		PixelRatio *float64 `json:"pixelRatio"`
		Theme      string   `json:"theme"`
		Background string   `json:"background"`
		Shape      string   `json:"shape"`
		Page       string   `json:"page"`
		Legend     bool     `json:"legend"`
		Wrap       bool     `json:"wrap"`
		Columns    *whole   `json:"columns"`
		ASCII      bool     `json:"ascii"`
	}
	dec := json.NewDecoder(bytes.NewReader(args))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&a); err != nil {
		return api.DiagramRequest{}, badArgument(args, err)
	}
	switch {
	case a.Source == nil:
		return api.DiagramRequest{}, "source is the diagram in Mermaid, as a string; chart_reference gives a working one of each type to start from"
	case !render && (a.Format != "" || a.Columns != nil || a.ASCII):
		return api.DiagramRequest{}, "the arguments are not the inputSchema's: format, columns and ascii are render_diagram's"
	case a.Format != "" && a.Format != "png" && a.Format != "txt":
		return api.DiagramRequest{}, "A parameter is wrong: format is png or txt: an image here is a PNG"
	}
	if a.Format == "" {
		a.Format = "png"
	}
	return api.DiagramRequest{
		Source:     []byte(*a.Source),
		Format:     a.Format,
		Width:      (*int)(a.Width),
		MaxWidth:   (*int)(a.MaxWidth),
		PixelRatio: a.PixelRatio,
		Theme:      a.Theme,
		Background: a.Background,
		Shape:      a.Shape,
		Page:       a.Page,
		Legend:     a.Legend,
		Wrap:       a.Wrap,
		Columns:    (*int)(a.Columns),
		ASCII:      a.ASCII,
	}, ""
}

// renderDiagramTool is render_diagram: the PNG and a line on it, or the
// diagram as text and how to show it.
func renderDiagramTool(ctx context.Context, c *api.Client, args json.RawMessage) mcp.Result {
	args, strict, bad := strictOf(args)
	if bad != "" {
		return mcp.Failed(bad)
	}
	r, bad := diagramRequest(args, true)
	if bad != "" {
		return mcp.Failed(bad)
	}
	a, err := c.RenderDiagram(ctx, r)
	if err != nil {
		return diagramToolFailure("render_diagram", err, c.BaseURL)
	}
	if a.Format() != r.Format {
		return toolFailure("render_diagram", failure(&api.TransportError{Status: 200, Detail: fmt.Sprintf(
			"asked for %s, and the server's answer is %s", formatName(r.Format), formatName(a.Format()))}, c.BaseURL))
	}
	// The server's notes, a wrap done as shape asked, are said after the
	// rest, in its words, and are nothing to warn about (noteMessages).
	warnings := diagnosticsOf(a.Warnings, "")
	if strict && len(warnings) > 0 {
		errs, others := tally(warnings)
		return mcp.Failed(strictRefusal("render_diagram", errs, others) + diagnosticLines(warnings))
	}
	found := ", with nothing to warn about\n"
	if len(warnings) > 0 {
		errs, others := tally(warnings)
		found = ", with " + findings(errs, others) + ": " + diagramHintFor(warnings) + moveHint(warnings, "validate_diagram") + diagnosticLines(warnings)
	}
	found += noteLines(a.Notes)
	if r.Format == "txt" {
		columns := api.DefaultColumns
		if r.Columns != nil {
			columns = *r.Columns
		}
		return mcp.Result{Content: []mcp.Content{
			mcp.Text(a.Text),
			mcp.Text(fmt.Sprintf("drawn as %stext to fit %d columns", asciiSaid(r.ASCII), columns) + found + textHint),
		}}
	}
	text := "drawn"
	if w, h := a.Size(); w > 0 {
		ratio := 1.0
		if a.PixelRatio > 0 {
			ratio = a.PixelRatio
		} else if r.PixelRatio != nil {
			ratio = *r.PixelRatio
		}
		// In the chart's terms, the size before the ratio: this said the
		// image's pixels, and render_chart the size (t308).
		text = drawnAt(int(float64(w)/ratio+0.5), int(float64(h)/ratio+0.5), ratio)
	}
	if a.SmallestText != nil {
		// How small its words show, as the server's tool says it, before
		// what they print at (t329).
		text += ", its smallest text " + smallestSaid(*a.SmallestText)
	}
	if a.Printed != nil {
		text += ", " + printedSaid(*a.Printed)
	}
	return mcp.Result{Content: []mcp.Content{mcp.Image(a.Image, a.MimeType), mcp.Text(text + found)}}
}

// textHint closes a tool's note on a drawing as text.
const textHint = "show the drawing as it is, in a code block: its lines meet only in a monospace font\n"

// asciiSaid is "ASCII " for a drawing in plain ASCII, as a tool's note
// says it before "text".
func asciiSaid(ascii bool) string {
	if ascii {
		return "ASCII "
	}
	return ""
}

// renderChartTool is render_chart: the PNG and a line on it, or the
// chart as text, its size in columns and rows, and how to show it.
func renderChartTool(ctx context.Context, c *api.Client, args json.RawMessage) mcp.Result {
	args, strict, bad := strictOf(args)
	if bad != "" {
		return mcp.Failed(bad)
	}
	r, bad := chartRequest(args)
	if bad != "" {
		return mcp.Failed(bad)
	}
	r.Format = cmp.Or(r.Format, "png")
	a, err := c.Render(ctx, r)
	if err != nil {
		return toolFailure("render_chart", failure(err, c.BaseURL))
	}
	want := r.Format
	if want == "apng" {
		// An animated PNG is a PNG's media type, its frames in it, as
		// render --apng reads it.
		want = "png"
	}
	if a.Format() != want {
		return toolFailure("render_chart", failure(&api.TransportError{Status: 200, Detail: fmt.Sprintf(
			"asked for %s, and the server's answer is %s", formatName(r.Format), formatName(a.Format()))}, c.BaseURL))
	}
	warnings := warningsOf(a.Warnings)
	errs, others := tally(warnings)
	if notDrawn(warnings, r.Option) {
		// The server draws it, blank or without what the error names; a
		// host would show the picture, and hand back to the model only a
		// result that is an error (t218).
		return mcp.Failed(fmt.Sprintf("not drawn: the server found %s in the option; fix each where it points, then call render_chart again\n",
			findings(errs, others)) + warningLines(warnings))
	}
	if strict && len(warnings) > 0 {
		return mcp.Failed(strictRefusal("render_chart", errs, others) + warningLines(warnings))
	}
	found := ", with nothing to warn about\n"
	if len(warnings) > 0 {
		found = ", with " + findings(errs, others) + ": " + warningsHint + warningLines(warnings)
	}
	if r.Format == "txt" {
		return mcp.Result{Content: []mcp.Content{
			mcp.Text(a.Text),
			mcp.Text(fmt.Sprintf("drawn as %stext, %d columns by %d rows", asciiSaid(r.ASCII), a.Columns, a.Rows) + found + textHint),
		}}
	}
	drawn := drawnAt(a.Width, a.Height, a.PixelRatio)
	if r.Format == "apng" {
		// The still a host shows, and a model sees, is the finished chart:
		// the server writes it before the frames.
		drawn += ", as an animated PNG of the chart's entry, which shows the finished chart where it does not play"
	}
	return mcp.Result{Content: []mcp.Content{mcp.Image(a.Image, a.MimeType), mcp.Text(drawn + found)}}
}

// strictOf takes strict out of a draw tool's arguments, which are the
// rest; bad says what is wrong with it. Arguments that are not an
// object are the rest as they are, for the tool to say so.
func strictOf(args json.RawMessage) (rest json.RawMessage, strict bool, bad string) {
	var all map[string]json.RawMessage
	if json.Unmarshal(args, &all) != nil || all["strict"] == nil {
		return args, false, ""
	}
	if err := json.Unmarshal(all["strict"], &strict); err != nil {
		var te *json.UnmarshalTypeError
		if errors.As(err, &te) {
			te.Field = "strict"
		}
		return nil, false, badArgument(args, err)
	}
	delete(all, "strict")
	rest, _ = json.Marshal(all)
	return rest, strict, ""
}

// strictRefusal is the first line of a draw tool's answer under strict,
// where the server found warnings and the drawing is held back, as
// render's --strict writes nothing (exit 5).
func strictRefusal(tool string, errs, others int) string {
	return fmt.Sprintf("not drawn: strict, and the server found %s; fix each where it points, or call %s again without strict\n", findings(errs, others), tool)
}

// drawnAt is the line on an image a tool drew: its size, as width and
// height give it, and its pixel ratio, with the image's pixels where the
// ratio makes them more. A chart's and a diagram's say it alike.
func drawnAt(w, h int, ratio float64) string {
	if ratio <= 0 {
		ratio = 1
	}
	text := fmt.Sprintf("drawn at %d by %d, pixel ratio %g", w, h, ratio)
	if ratio != 1 {
		text += fmt.Sprintf(", an image of %d by %d pixels", int(float64(w)*ratio+0.5), int(float64(h)*ratio+0.5))
	}
	return text
}

// diagramToolFailure is toolFailure for a diagram's tool: a diagram with
// an error in it is refused with where each is, a line each after the
// refusal's own.
func diagramToolFailure(tool string, err error, baseURL string) mcp.Result {
	rep := diagramFailureIn(err, baseURL, "", "pixelRatio", "width")
	if len(rep.Warnings) > 0 {
		// One text, as validate_diagram's: the error was said twice, in
		// the refusal and again in a second text, and of two errors the
		// first named one (t238).
		errs, others := tally(rep.Warnings)
		return mcp.Failed(fmt.Sprintf("not drawn: the server found %s in the diagram; fix each where it points, then call %s again\n", findings(errs, others), tool) +
			diagnosticLines(rep.Warnings))
	}
	return toolFailure(tool, rep)
}

// diagnosticLines is each finding in a diagram, a line each, in the
// words the server's own tools use: `error line 2, column 11: message
// (E0100)`, and `warning: message (W0133)` for one of the whole diagram,
// at no line of it. A tool is given no file to name.
func diagnosticLines(ws []report.Warning) string {
	var b strings.Builder
	for _, w := range ws {
		if w.Line > 0 {
			fmt.Fprintf(&b, "%s line %d, column %d: %s", w.Severity, w.Line, w.Column, w.Message)
		} else {
			fmt.Fprintf(&b, "%s: %s", w.Severity, w.Message)
		}
		if w.Code != "" {
			b.WriteString(" (" + w.Code + ")")
		}
		b.WriteString("\n")
	}
	return b.String()
}

// chartRequest is the request the arguments of render_chart or
// validate_chart ask for, or what is wrong with them.
func chartRequest(args json.RawMessage) (api.Request, string) {
	var a struct {
		Option      json.RawMessage `json:"option"`
		Format      string          `json:"format"`
		Width       *whole          `json:"width"`
		Height      *whole          `json:"height"`
		PixelRatio  *float64        `json:"pixelRatio"`
		Theme       string          `json:"theme"`
		Background  string          `json:"background"`
		Locale      string          `json:"locale"`
		TimeZone    string          `json:"timeZone"`
		CheckColors bool            `json:"checkColors"`
		Columns     *whole          `json:"columns"`
		Rows        *whole          `json:"rows"`
		ASCII       bool            `json:"ascii"`
	}
	dec := json.NewDecoder(bytes.NewReader(args))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&a); err != nil {
		return api.Request{}, badArgument(args, err)
	}
	option := bytes.TrimSpace(a.Option)
	// An option sent as a string of JSON is read as the JSON it holds:
	// an agent sends one so now and then.
	var s string
	if json.Unmarshal(option, &s) == nil {
		option = bytes.TrimSpace([]byte(s))
	}
	if len(option) == 0 || option[0] != '{' || !json.Valid(option) {
		return api.Request{}, "option is the chart as a JSON object; chart_reference gives a working one to start from"
	}
	// An image block is a PNG, still or played, and text for a model has
	// no escapes.
	if a.Format != "" && !slices.Contains([]string{"png", "apng", "txt"}, a.Format) {
		return api.Request{}, "A parameter is wrong: format is png, apng or txt: an image here is a PNG, still or played, and text has no colour"
	}
	return api.Request{
		Option:      option,
		Format:      a.Format,
		Width:       (*int)(a.Width),
		Height:      (*int)(a.Height),
		PixelRatio:  a.PixelRatio,
		Theme:       a.Theme,
		Background:  a.Background,
		Locale:      a.Locale,
		TimeZone:    a.TimeZone,
		CheckColors: a.CheckColors,
		Columns:     (*int)(a.Columns),
		Rows:        (*int)(a.Rows),
		ASCII:       a.ASCII,
	}, ""
}

// badArgument is what is wrong with args, a tool's arguments, from the
// error of reading them.
func badArgument(args json.RawMessage, err error) string {
	var te *json.UnmarshalTypeError
	if errors.As(err, &te) && te.Field == "" {
		te = notWhole(args)
	}
	if te == nil || te.Field == "" {
		return "the arguments are not the inputSchema's: " + strings.TrimPrefix(err.Error(), "json: ")
	}
	a := "a "
	if te.Value == "object" || te.Value == "array" {
		a = "an "
	}
	return fmt.Sprintf("%s is a %s, and was given %s%s", te.Field, kindOf(te.Type.String()), a, te.Value)
}

// whole is a whole number as JSON has one, and JSON Schema's integer:
// 960.0 and 1e3 are, which encoding/json refuses of an int (t581).
type whole int

func (n *whole) UnmarshalJSON(raw []byte) error {
	err := json.Unmarshal(raw, (*int)(n))
	var v float64
	if err != nil && json.Unmarshal(raw, &v) == nil && v == math.Trunc(v) && math.Abs(v) <= math.MaxInt32 {
		*n, err = whole(v), nil
	}
	return err
}

// notWhole is the error of the first argument that is to be a whole number
// and is none, named; nil for none. The error of a type that reads itself,
// as whole does, names its field in Go 1.26 and not in 1.27.
func notWhole(args json.RawMessage) *json.UnmarshalTypeError {
	var all map[string]json.RawMessage
	_ = json.Unmarshal(args, &all)
	for _, name := range []string{"width", "maxWidth", "height", "columns", "rows"} {
		var n whole
		var te *json.UnmarshalTypeError
		if raw, ok := all[name]; ok && errors.As(json.Unmarshal(raw, &n), &te) {
			te.Field = name
			return te
		}
	}
	return nil
}

// kindOf is a Go type as JSON calls it.
func kindOf(goType string) string {
	switch goType {
	case "int":
		return "whole number"
	case "float64":
		return "number"
	case "string":
		return "string"
	}
	return goType
}

// warningLines is the warnings as stderr has them: a line each, those
// alike but for an index in their paths one line (t364).
func warningLines(ws []report.Warning) string {
	var b strings.Builder
	for _, line := range report.WarningLines(ws) {
		b.WriteString(line + "\n")
	}
	return b.String()
}

// toolFailure is a failed report as a tool's refusal: its error, the wait
// and what to do next, in the tool's words (t238). The command line's
// were read to a person as things to do: draw it smaller with -w, run
// chartshot thin; and each began "chartshot render_chart:" and ended in a
// link and a request id.
func toolFailure(tool string, rep report.Report) mcp.Result {
	var b strings.Builder
	b.WriteString(warningLines(rep.Warnings))
	if e := rep.Error; e != nil {
		switch {
		case e.Code == report.CodeUsage:
			b.WriteString(e.Detail)
		case e.Title != "" && e.Detail != "":
			b.WriteString(e.Title + ": " + e.Detail)
		default:
			b.WriteString(e.Title + e.Detail)
		}
		if e.Code != report.CodeUsage && e.Code != "" {
			b.WriteString(" (" + e.Code + ")")
		}
		b.WriteString("\n")
		if e.RetryAfter > 0 {
			fmt.Fprintf(&b, "try again in %d s\n", e.RetryAfter)
		}
		if hint := toolHint(tool, e); hint != "" {
			b.WriteString(hint + "\n")
		}
	}
	b.WriteString(rep.Aside)
	return mcp.Failed(b.String())
}

// toolHint is what to do next after a refusal, with what a tool takes:
// its width, height and pixelRatio, and no command to run.
func toolHint(tool string, e *report.Error) string {
	diagram := strings.HasSuffix(tool, "_diagram")
	switch e.Code {
	case "canvas_too_large":
		if diagram {
			return "draw it smaller: a lower width or pixelRatio"
		}
		return "draw it smaller: a lower width and height, or pixelRatio"
	case "option_too_large", "http_413":
		if diagram {
			return diagramTooLarge
		}
		return "send fewer points: sum or average the data into fewer, or keep fewer of each long line's points, its highs and lows among them"
	case "render_too_large":
		if diagram {
			return "draw it smaller: a lower width or pixelRatio, or a smaller diagram"
		}
		return "draw it smaller (a lower width and height, or pixelRatio): a render's memory grows with the image's size alone"
	}
	return e.Hint
}

// chartReference is chart_reference: the list, or one type's option, from
// src. When the built-in examples stood in for the server's, a second
// text says so, which leaves the first an option to copy whole.
func chartReference(ctx context.Context, src *exampleSource, args json.RawMessage) mcp.Result {
	var a struct {
		Type string `json:"type"`
	}
	dec := json.NewDecoder(bytes.NewReader(args))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&a); err != nil {
		return mcp.Failed(badArgument(args, err))
	}
	x, err := src.index(ctx)
	if err != nil {
		return toolFailure("chart_reference", failure(err, src.c.BaseURL))
	}
	var text string
	if a.Type == "" {
		rowsOf := func(list []examples.Example) [][]string {
			var rows [][]string
			for _, e := range list {
				what := e.About
				if what == "" {
					what = e.Name
				}
				rows = append(rows, []string{e.Slug, typeColumn(e), what})
			}
			return rows
		}
		var b strings.Builder
		b.WriteString("Each example is a working option; call chart_reference with its name (the first column) or a type (the second) for it.\n\n")
		writeColumns(&b, rowsOf(x.All()))
		if diagrams := x.Diagrams(); len(diagrams) > 0 {
			b.WriteString("\nA diagram in Mermaid of each type, which render_diagram draws; call chart_reference with its name or type for its source.\n\n")
			writeColumns(&b, rowsOf(diagrams))
		}
		text = b.String()
	} else {
		e, ok := x.Find(a.Type)
		if !ok {
			return mcp.Failed(fmt.Sprintf("no example, chart type or diagram type is called %q%s\nchart_reference with no type lists them",
				a.Type, didYouMean(nearest(a.Type, x.Names()))))
		}
		option, err := src.option(ctx, e)
		if err != nil {
			return toolFailure("chart_reference", failure(err, src.c.BaseURL))
		}
		what := e.About
		if what == "" {
			what = e.Name + "."
		}
		if e.IsDiagram() {
			text = fmt.Sprintf("%s: %s render_diagram draws it at its layout's own size. Change its labels, and keep its shape:\n\n%s",
				e.Slug, what, option)
		} else {
			text = fmt.Sprintf("%s: %s It is drawn at %d by %d (width and height). Change its data and labels, and keep its shape:\n\n%s",
				e.Slug, what, e.Width, e.Height, option)
		}
	}
	content := []mcp.Content{mcp.Text(text)}
	if note := src.note(); note != "" {
		content = append(content, mcp.Text(strings.ToUpper(note[:1])+note[1:]+".\n"))
	}
	return mcp.Result{Content: content}
}
