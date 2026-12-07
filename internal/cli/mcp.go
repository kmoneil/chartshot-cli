package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/kmoneil/chartshot-cli/internal/api"
	"github.com/kmoneil/chartshot-cli/internal/buildinfo"
	"github.com/kmoneil/chartshot-cli/internal/exitcode"
	"github.com/kmoneil/chartshot-cli/internal/mcp"
	"github.com/kmoneil/chartshot-cli/internal/report"
)

var mcpCommand = Command{
	Name:    "mcp",
	Summary: "serve the chart tools to an AI agent over MCP, on stdin and stdout",
	Help: "Serves three tools over the Model Context Protocol, for a client that\n" +
		"starts chartshot itself: render_chart (an option in; the PNG and its\n" +
		"warnings out), validate_chart (the warnings only, nothing drawn) and\n" +
		"chart_reference (the types, and a working option for each). It speaks\n" +
		"the protocol's 2026-07-28 revision and the 2025 ones with initialize.\n" +
		"stdout is the protocol's alone; stderr is the log.\n" +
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
		"\"env\": {\"CHARTSHOT_KEY\": \"...\"} beside \"args\".\n" +
		"\n" +
		"With nothing installed, the server serves the same tools itself, over\n" +
		"HTTP:\n" +
		"\n" +
		"  claude mcp add --transport http chartshot https://charts.littleguy.dev/mcp",
	Bind: func(fs *flag.FlagSet) Run {
		net := bindNet(fs)
		return func(ctx context.Context, inv *Invocation) report.Report {
			if len(inv.Args) > 0 {
				return inv.usagef("takes no arguments, and was given: %s", strings.Join(inv.Args, " "))
			}
			if inv.JSON {
				return inv.usagef("speaks JSON-RPC on stdout, and --json would write there too: leave it out")
			}
			c, rep := net.client(inv)
			if rep != nil {
				return *rep
			}
			srv := &mcp.Server{
				Name:         "chartshot",
				Version:      buildinfo.Version(),
				Instructions: mcpInstructions,
				Tools:        chartTools(c, inv.now),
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

// mcpInstructions is what the client is told chartshot is for, and how to
// start.
const mcpInstructions = "chartshot draws charts with its own charting engine, written from scratch " +
	"in Zig: no browser, no JavaScript. A chart is described by its option: JSON with " +
	"its series, axes and title; keys that look familiar are read as this engine reads them, " +
	"and validate_chart says what it did not read. Start with chart_reference: with no type it lists the types " +
	"of chart; with one it gives a working option to change. validate_chart says what the " +
	"server would not draw as asked (a key left out, text over text), and where, without " +
	"drawing; render_chart returns the PNG and " +
	"those warnings. Each warning has a path into the option: fix the option there and draw again."

// chartArgFlags is each argument of render_chart and validate_chart that is
// one of render's chart options, by the option's flag: the two are one
// list, and a test holds them to it.
var chartArgFlags = map[string]string{
	"w":            "width",
	"h":            "height",
	"dpr":          "pixelRatio",
	"theme":        "theme",
	"bg":           "background",
	"check-colors": "checkColors",
}

// chartSchema is render_chart's and validate_chart's arguments.
var chartSchema = json.RawMessage(fmt.Sprintf(`{
	"type": "object",
	"properties": {
		"option": {"type": "object", "description": "The chart: its series, axes, title and the rest, as JSON. chart_reference gives a working one for each type, to start from."},
		"width": {"type": "integer", "description": "The width it is laid out at, in pixels: %d when not given."},
		"height": {"type": "integer", "description": "The height it is laid out at, in pixels: %d when not given."},
		"pixelRatio": {"type": "number", "description": "The pixel ratio, 1 to 3: 2 for a PNG that is sharp on a high-density screen, with twice the pixels each way."},
		"theme": {"type": "string", "description": "The name of one of the server's themes, such as dark; its default when not given."},
		"background": {"type": "string", "description": "The background: a CSS colour, or transparent."},
		"checkColors": {"type": "boolean", "description": "true to warn also of text under WCAG AA contrast (4.5:1) and of series colours that look alike, plainly or to a colour-blind reader: worth asking before a chart is shipped. false when not given."}
	},
	"required": ["option"],
	"additionalProperties": false
}`, api.DefaultWidth, api.DefaultHeight))

var referenceSchema = json.RawMessage(`{
	"type": "object",
	"properties": {
		"type": {"type": "string", "description": "A type of chart, an example's name or a form's, such as bar, line-stacked or waterfall. Leave it out for the list."}
	},
	"additionalProperties": false
}`)

// chartTools is the three tools, asking the server through c, with now
// the run's clock for the answers kept. The server's own MCP endpoint
// copies them, their names, schemas and words: a change here is one to
// make there too.
func chartTools(c *api.Client, now func() time.Time) []mcp.Tool {
	return []mcp.Tool{
		{
			Name:  "render_chart",
			Title: "Draw a chart",
			Description: "Draws a chart from its option and returns the PNG, with each warning the server " +
				"found: something in the option it did not draw as asked, at its path in the option.",
			InputSchema: chartSchema,
			Annotations: map[string]bool{"readOnlyHint": true, "openWorldHint": true},
			Call: func(ctx context.Context, args json.RawMessage) mcp.Result {
				r, bad := chartRequest(args)
				if bad != "" {
					return mcp.Failed(bad)
				}
				r.Format = "png"
				a, err := c.Render(ctx, r)
				if err != nil {
					return toolFailure("render_chart", failure(err, c.BaseURL))
				}
				if a.Format() != "png" {
					return toolFailure("render_chart", failure(&api.TransportError{Status: 200, Detail: "asked for PNG, and the server's answer is " + strings.ToUpper(a.Format())}, c.BaseURL))
				}
				warnings := warningsOf(a.Warnings)
				text := fmt.Sprintf("drawn at %d by %d, pixel ratio %g", a.Width, a.Height, a.PixelRatio)
				if len(warnings) == 0 {
					text += ", with nothing to warn about\n"
				} else {
					errs, others := tally(warnings)
					text += ", with " + findings(errs, others) + ": " + warningsHint + warningLines(warnings)
				}
				return mcp.Result{Content: []mcp.Content{mcp.Image(a.Image, a.MimeType), mcp.Text(text)}}
			},
		},
		{
			Name:  "validate_chart",
			Title: "Check a chart's option",
			Description: "Says what in a chart the server would not draw as asked, and where in its " +
				"option, without drawing it: ok, ok with warnings, or not ok with an error. " +
				"Text over other text depends on the size: check at the width and height to draw.",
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
				text := verdict(v.OK, errs, others) + "\n"
				if len(warnings) > 0 {
					text += warningsHint + warningLines(warnings)
				}
				return mcp.Result{Content: []mcp.Content{mcp.Text(text)}}
			},
		},
		{
			Name:        "chart_reference",
			Title:       "Start from a working chart",
			Description: "With no type, lists the types of chart and their examples. With a type, gives a working option for it, to change rather than write from nothing.",
			InputSchema: referenceSchema,
			Annotations: map[string]bool{"readOnlyHint": true, "openWorldHint": true},
			Call: func(ctx context.Context, args json.RawMessage) mcp.Result {
				return chartReference(ctx, &exampleSource{c: c, now: now}, args)
			},
		},
	}
}

// chartRequest is the request the arguments of render_chart or
// validate_chart ask for, or what is wrong with them.
func chartRequest(args json.RawMessage) (api.Request, string) {
	var a struct {
		Option      json.RawMessage `json:"option"`
		Width       *int            `json:"width"`
		Height      *int            `json:"height"`
		PixelRatio  *float64        `json:"pixelRatio"`
		Theme       string          `json:"theme"`
		Background  string          `json:"background"`
		CheckColors bool            `json:"checkColors"`
	}
	dec := json.NewDecoder(bytes.NewReader(args))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&a); err != nil {
		var te *json.UnmarshalTypeError
		if errors.As(err, &te) && te.Field != "" {
			return api.Request{}, fmt.Sprintf("%s is a %s, and was given a %s", te.Field, kindOf(te.Type.String()), te.Value)
		}
		return api.Request{}, "the arguments are not the inputSchema's: " + strings.TrimPrefix(err.Error(), "json: ")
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
	return api.Request{
		Option:      option,
		Width:       a.Width,
		Height:      a.Height,
		PixelRatio:  a.PixelRatio,
		Theme:       a.Theme,
		Background:  a.Background,
		CheckColors: a.CheckColors,
	}, ""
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

// warningLines is each warning, a line each, as stderr has them.
func warningLines(ws []report.Warning) string {
	var b strings.Builder
	for _, w := range ws {
		b.WriteString(report.WarningLine(w) + "\n")
	}
	return b.String()
}

// toolFailure is a failed report as a tool's refusal: its error in the
// lines stderr would have, the wait and what to do next among them.
func toolFailure(tool string, rep report.Report) mcp.Result {
	rep.Command = tool
	var b strings.Builder
	report.Write(io.Discard, &b, false, rep)
	return mcp.Failed(b.String())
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
		return mcp.Failed("the arguments are not the inputSchema's: " + strings.TrimPrefix(err.Error(), "json: "))
	}
	x, err := src.index(ctx)
	if err != nil {
		return toolFailure("chart_reference", failure(err, src.c.BaseURL))
	}
	var text string
	if a.Type == "" {
		var rows [][]string
		for _, e := range x.All() {
			what := e.About
			if what == "" {
				what = e.Name
			}
			rows = append(rows, []string{e.Slug, e.Type, what})
		}
		var b strings.Builder
		b.WriteString("Each example is a working option; call chart_reference with its name (the first column) or a type (the second) for it.\n\n")
		writeColumns(&b, rows)
		text = b.String()
	} else {
		e, ok := x.Find(a.Type)
		if !ok {
			return mcp.Failed(fmt.Sprintf("no example or chart type is called %q%s\nchart_reference with no type lists them",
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
		text = fmt.Sprintf("%s: %s It is drawn at %d by %d (width and height). Change its data and labels, and keep its shape:\n\n%s",
			e.Slug, what, e.Width, e.Height, option)
	}
	content := []mcp.Content{mcp.Text(text)}
	if note := src.note(); note != "" {
		content = append(content, mcp.Text(strings.ToUpper(note[:1])+note[1:]+".\n"))
	}
	return mcp.Result{Content: content}
}
