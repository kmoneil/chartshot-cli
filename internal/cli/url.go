package cli

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"strconv"
	"strings"

	"github.com/kmoneil/chartshot-cli/internal/api"
	"github.com/kmoneil/chartshot-cli/internal/exitcode"
	"github.com/kmoneil/chartshot-cli/internal/report"
)

var urlCommand = Command{
	Name:    "url",
	Summary: "print a chart's link, which draws it wherever it is opened",
	Args:    "FILE",
	Help: "Prints the link that draws the chart in FILE (or - for stdin), for a\n" +
		"README, an email, a chat or a page: the image is drawn each time the link\n" +
		"is opened, and no account is needed. --markdown and --html print it ready\n" +
		"to paste, with --alt as its text, or else the option's title.\n" +
		"\n" +
		"The option is checked with the server first, as validate does, so a link\n" +
		"printed is one that draws: warnings are lines on stderr and exit 4, an\n" +
		"error exits 3 and prints no link. --no-check sends nothing.\n" +
		"\n" +
		"The link holds the whole option, so it is as long as the option is. One\n" +
		"past 8000 characters would not reach the server whole: that exits 6, and\n" +
		"`chartshot render` draws it instead.\n" +
		"\n" +
		"-h is the height here, so this help is --help, or `chartshot help url`.",
	Bind: bindURL,
}

func bindURL(fs *flag.FlagSet) Run {
	markdown := fs.Bool("markdown", false, "print the link as Markdown's ![alt](link)")
	html := fs.Bool("html", false, "print the link as an HTML <img> with its width and height")
	alt := fs.String("alt", "", "the image's alternative `text` for --markdown or --html; else the option's title")
	svg := fs.Bool("svg", false, "link to an SVG, not a PNG")
	strict := fs.Bool("strict", false, "print no link, and exit 5, when the server finds a warning")
	noCheck := fs.Bool("no-check", false, "print the link without asking the server about the option first")
	chart := bindChart(fs)
	net := bindNet(fs)
	return func(ctx context.Context, inv *Invocation) report.Report {
		switch {
		case len(inv.Args) == 0:
			return inv.usagef("needs the option to link to: a file, or - for stdin")
		case len(inv.Args) > 1:
			return inv.usagef("links one option a call, and was given %d: %s", len(inv.Args), strings.Join(inv.Args, " "))
		case *markdown && *html:
			return inv.usagef("--markdown and --html are two forms of the link: give one")
		case *alt != "" && !*markdown && !*html:
			return inv.usagef("--alt is the text of --markdown's or --html's image: give one of them with it")
		}
		c, rep := net.client(inv)
		if rep != nil {
			return *rep
		}
		option, rep := readOption(inv, inv.Args[0])
		if rep != nil {
			return *rep
		}
		format := "png"
		if *svg {
			format = "svg"
		}
		r := chart.request(option, format)
		link, rep := linkFor(c.BaseURL, r)
		if rep != nil {
			return *rep
		}

		out := report.Report{Exit: exitcode.OK, URL: link}
		if !*noCheck {
			// The same body a render sends, so a size the plan refuses is
			// found now and not when the link is first opened.
			out = validate(ctx, c, r, *strict)
			if out.Error != nil {
				// stdout is the link, and there is none: not validate's line.
				out.Text = ""
				return out
			}
			out.URL = link
		}

		text := link
		width, height := api.DefaultWidth, api.DefaultHeight
		if r.Width != nil {
			width = *r.Width
		}
		if r.Height != nil {
			height = *r.Height
		}
		words := *alt
		if words == "" {
			words = titleOf(option)
		}
		switch {
		case *markdown:
			out.Markdown = "![" + markdownText(words) + "](" + link + ")"
			text = out.Markdown
		case *html:
			// The width and height are the size it is shown at, whatever
			// --dpr drew it at.
			out.HTML = `<img src="` + htmlText(link) + `" width="` + strconv.Itoa(width) +
				`" height="` + strconv.Itoa(height) + `" alt="` + htmlText(words) + `">`
			text = out.HTML
		}
		out.Text = text + "\n"
		return out
	}
}

// linkFor is the link for r, percent-encoded as the site writes one, or as
// base64url when that is too long and this is not, or a refusal when
// neither is short enough for the server to read.
func linkFor(base string, r api.Request) (string, *report.Report) {
	link := api.Link(base, r, false)
	if len(link) <= api.MaxLink {
		return link, nil
	}
	if short := api.Link(base, r, true); len(short) <= api.MaxLink {
		return short, nil
	}
	return "", &report.Report{Exit: exitcode.Refused, Error: &report.Error{
		Code:  report.CodeLinkTooLong,
		Title: "The option is too large for a link",
		Detail: fmt.Sprintf("its link would be %d characters, and one past %d does not reach the server whole",
			len(api.Link(base, r, true)), api.MaxLink),
		Hint: "draw it with `chartshot render`, which sends the option in the request's body",
	}}
}

// titleOf is the option's title, for an image's alternative text: its
// title.text, or the first title's when title is a list, or "Chart".
func titleOf(option []byte) string {
	var o struct {
		Title json.RawMessage `json:"title"`
	}
	type title struct {
		Text string `json:"text"`
	}
	if json.Unmarshal(option, &o) == nil && len(o.Title) > 0 {
		var one title
		if json.Unmarshal(o.Title, &one) == nil {
			if text := strings.Join(strings.Fields(one.Text), " "); text != "" {
				return text
			}
		}
		var list []title
		if json.Unmarshal(o.Title, &list) == nil {
			for _, t := range list {
				if text := strings.Join(strings.Fields(t.Text), " "); text != "" {
					return text
				}
			}
		}
	}
	return "Chart"
}

// markdownText is text for the inside of ![...]: on one line, and with the
// brackets and backslashes that would end it or escape escaped.
func markdownText(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	return strings.NewReplacer(`\`, `\\`, `[`, `\[`, `]`, `\]`).Replace(s)
}

// htmlText is text for an HTML attribute in double quotes.
func htmlText(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	return strings.NewReplacer(`&`, "&amp;", `"`, "&quot;", `<`, "&lt;", `>`, "&gt;").Replace(s)
}
