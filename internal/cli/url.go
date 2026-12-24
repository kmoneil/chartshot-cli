package cli

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/kmoneil/chartshot-cli/internal/api"
	"github.com/kmoneil/chartshot-cli/internal/exitcode"
	"github.com/kmoneil/chartshot-cli/internal/report"
	"github.com/kmoneil/chartshot-cli/internal/shell"
)

var urlCommand = Command{
	Name:    "url",
	Summary: "print a chart's or a diagram's link, which draws it wherever it is opened",
	Args:    "FILE",
	Help: "Prints the link that draws the chart in FILE (or - for stdin), for a\n" +
		"README, an email, a chat or a page: the image is drawn each time the link\n" +
		"is opened, and no account is needed. --markdown and --html print it ready\n" +
		"to paste, with --alt as its text, or else the option's aria description\n" +
		"(csv writes one of each chart, its numbers said), or its title, or a\n" +
		"diagram's title or what kind it is (Sequence diagram). --gif links to\n" +
		"the chart's entry played, bars growing in, and --apng to it as an\n" +
		"animated PNG; --plays 1 stops it on the finished chart after one play.\n" +
		"--txt links to the chart as text (--cols, --rows, --ascii), and --ansi\n" +
		"in colour, for a terminal's curl and not for an image.\n" +
		"-o FILE writes what the link draws as well, opened as a reader's\n" +
		"browser opens it: with no key, so a link a key's plan draws and a\n" +
		"reader's would not (past 4 million pixels) shows the refusal they\n" +
		"would see, and exits 4. Opening it counts as a draw, and fills the\n" +
		"cache.\n" +
		"\n" +
		"The option is checked with the server first, as validate does, so a link\n" +
		"printed is one that draws: warnings are lines on stderr and exit 4, an\n" +
		"error exits 3 and prints no link. --no-check sends nothing.\n" +
		"\n" +
		"-h is the height here, so this help is --help, or `chartshot help url`.",
	Parts: []string{"body", "style", "long", "opened", "diagram", "dark"},
	More: bodyHelp + "\n" + styleHelp + "\n" +
		"A long link:\n" +
		"The link holds the whole option, so it is as long as the option is. One\n" +
		"past 8000 characters is sent as base64url, which is shorter; one past\n" +
		"8000 that way too would not reach the server whole: that exits 6, and\n" +
		"`chartshot render` draws it instead.\n" +
		"\n" +
		"When a link is drawn, and its cache:\n" +
		"A link is drawn the first time it is opened, a chart against the limits\n" +
		"of the address that opened it; then Cloudflare's cache serves it, for up\n" +
		"to 30 days, and it counts nothing. Opened past a limit, its image says\n" +
		"so, and no cache keeps that: it draws once the limit allows. url -o\n" +
		"opens it so, the first draw; the reader's then comes from the cache.\n" +
		"\n" +
		"A diagram in Mermaid (--mermaid, --wrap, --shape, --page, --legend, --txt):\n" +
		"A FILE named .mmd or .mermaid is a diagram in Mermaid, and so is any FILE\n" +
		"with --mermaid: its link holds its source, and draws it at its layout's\n" +
		"own size, or at -w's width, or at its own up to --max-width's, a long\n" +
		"chain wrapped to it (--wrap) or toward\n" +
		"--shape's (16:9 for a slide), printed on --page's page (a4, slide,\n" +
		"6.5x9in), with\n" +
		"--legend's row of a flowchart's roles. --txt links to the diagram as\n" +
		"text (--cols, --ascii), for a terminal's curl and not for an image. A\n" +
		"diagram with an error in it prints no link: each error is a line on\n" +
		"stderr, and exit 3.\n" +
		"\n" +
		"A page in two themes (--html --dark, --dark-bg):\n" +
		"--html --dark prints a <picture> of two links, the chart again in the dark\n" +
		"theme for a reader whose page is dark, as a README on GitHub is shown;\n" +
		"--dark-bg is that one's background, to match the page's (#0d1117 there).\n" +
		"Both are checked, and a warning only the dark one has says so.",
	Bind: bindURL,
}

func bindURL(fs *flag.FlagSet) Run {
	var ask urlAsk
	fs.BoolVar(&ask.markdown, "markdown", false, "print the link as Markdown's ![alt](link)")
	fs.BoolVar(&ask.html, "html", false, "print the link as an HTML <img> with its width and height")
	fs.StringVar(&ask.alt, "alt", "", "the image's alternative `text` for --markdown or --html; else the option's aria description (csv writes one of each chart), or its title, or a diagram's title (accTitle: in its source sets one) or its kind, each with the server's words for what it draws")
	fs.BoolVar(&ask.svg, "svg", false, "link to an SVG, not a PNG")
	fs.BoolVar(&ask.gif, "gif", false, "link to a chart's entry played, as a GIF, which plays wherever an image shows")
	fs.BoolVar(&ask.apng, "apng", false, "link to a chart's entry played, as an animated PNG, which browsers play")
	fs.BoolVar(&ask.txt, "txt", false, "link to the chart or the diagram as text")
	fs.BoolVar(&ask.ansi, "ansi", false, "link to the chart as text in 24-bit colour, for a terminal")
	fs.BoolVar(&ask.dark, "dark", false, "with --html, a <picture> of two links: the dark theme's for a reader whose page is dark, and this one otherwise")
	fs.StringVar(&ask.darkBg, "dark-bg", "", "with --dark, the dark one's background `COLOUR`, to match the page's (GitHub's is #0d1117)")
	ask.bindDiagram(fs)
	fs.BoolVar(&ask.strict, "strict", false, "print no link, and exit 5, when the server finds a warning")
	ask.accept = &accepts{}
	bindAccept(fs, ask.accept)
	fs.BoolVar(&ask.noCheck, "no-check", false, "print the link without asking the server about the option first")
	fs.StringVar(&ask.out, "o", "", "write what the link draws to `FILE` as well, opened as a reader's browser opens it, with no key: it counts as a draw, and fills the cache")
	chart := bindChart(fs)
	chart.bindPlays(fs)
	chart.bindText(fs)
	chart.bindStyle(fs)
	net := bindNet(fs)
	return func(ctx context.Context, inv *Invocation) report.Report {
		if bad := ask.mistake(inv.Args, chart); bad != "" {
			return inv.usagef("%s", bad)
		}
		return ask.accept.noted(runURL(ctx, inv, net, chart, ask), inv.Command.Name)
	}
}

// urlAsk is what a url call asks for, from its options.
type urlAsk struct {
	markdown, html  bool
	alt             string
	svg, gif, apng  bool
	txt, ansi       bool
	strict, noCheck bool
	// out is -o's file, what the link draws written to it (opened).
	out string
	// accept is --accept's, weighed with the server's warnings (t298).
	accept *accepts
	// dark pairs the link with the dark theme's, in a <picture>, and
	// darkBg is that one's background.
	dark   bool
	darkBg string
	// diagramOptions are a diagram's: --mermaid, --wrap, --shape, --page
	// and --legend.
	diagramOptions
}

// format is the format the options ask the link for, "" when none does.
func (a urlAsk) format() string {
	switch {
	case a.svg:
		return "svg"
	case a.gif:
		return "gif"
	case a.apng:
		return "apng"
	case a.txt:
		return "txt"
	case a.ansi:
		return "ansi"
	}
	return ""
}

// mistake is what is wrong with how url was called with args and the
// chart's options, "" for nothing.
func (a urlAsk) mistake(args []string, chart *chartOptions) string {
	formats := 0
	for _, set := range []bool{a.svg, a.gif, a.apng, a.txt, a.ansi} {
		if set {
			formats++
		}
	}
	text := a.txt || a.ansi
	switch {
	case len(args) == 0:
		return "needs the option or the diagram to link to: a file, or - for stdin"
	case len(args) > 1:
		return fmt.Sprintf("links one option a call, and was given %d: %s", len(args), strings.Join(args, " "))
	case a.markdown && a.html:
		return "--markdown and --html are two forms of the link: give one"
	case a.alt != "" && !a.markdown && !a.html:
		return "--alt is the text of --markdown's or --html's image: give one of them with it"
	case a.strict && a.noCheck:
		return "--strict exits 5 on a warning, and --no-check asks for none: give one"
	case len(a.accept.rules) > 0 && a.noCheck:
		return "--accept lets a warning the server finds be, and --no-check asks for none: give one"
	case formats > 1:
		return "--svg, --gif, --apng, --txt and --ansi each name the format, and one link has one: give one"
	case a.ansi && a.isDiagram(args[0]):
		return fmt.Sprintf("--ansi links to a chart as text in colour, and %s is a diagram, whose text has none: give --txt", shownInput(args[0]))
	case api.IsAnimated(a.format()) && a.isDiagram(args[0]):
		return fmt.Sprintf("--%s links to a chart's entry played, and %s is a diagram, which has none: link to it as a PNG or an SVG", a.format(), shownInput(args[0]))
	case text && (a.markdown || a.html):
		return "--markdown and --html are an image's, and --txt and --ansi link to text: give one"
	case a.dark && !a.html:
		return "--dark prints a <picture> of two links, which is HTML: give --html with it"
	case a.darkBg != "" && !a.dark:
		return "--dark-bg is the background of --dark's link: give --dark with it"
	case a.outMistake(args[0]) != "":
		return a.outMistake(args[0])
	}
	var bad string
	if a.isDiagram(args[0]) || a.format() != "" {
		// A chart's link with no format asked takes its file's: what is
		// of one format alone is checked once that is read (fileMistake).
		bad = cmp.Or(chart.textMistake(a.format(), a.isDiagram(args[0]), args[0]), chart.animationMistake(a.format(), a.isDiagram(args[0]), args[0], animationRemedy))
	}
	return cmp.Or(bad, a.imageMistake(args[0], a.format(), chart.width.v))
}

// animationRemedy is how url asks for an animation (animationMistake).
const animationRemedy = "give --gif or --apng"

// fileMistake is what is wrong with how url was called for the chart in
// input, whose file carries the settings set and is linked to in format,
// "" for nothing: what mistake says of a flag, of what the file says in
// one's place. A body's dark theme gave --dark two dark links, and its
// txt an <img> of a text (t576).
func (a urlAsk) fileMistake(input string, set settings, chart *chartOptions, format string) string {
	switch {
	case api.IsText(format) && (a.markdown || a.html):
		return fmt.Sprintf("--markdown and --html are an image's, and %s asks for %s, which is text: give --svg, or take its format out", shownInput(input), format)
	case a.dark && chart.with(set).theme == "dark":
		return darkFileMistake(shownInput(input))
	}
	return cmp.Or(chart.textMistake(format, false, input), chart.animationMistake(format, false, input, animationRemedy), a.outFormatMistake(format, false))
}

// darkFileMistake is why --dark cannot pair the chart in the file shown,
// which carries the dark theme.
func darkFileMistake(shown string) string {
	return fmt.Sprintf("--dark pairs a chart with the dark theme's, and %s's own theme is dark, which makes both dark: take the theme out of it, or leave out --dark", shown)
}

// runURL is url's work: the option in inv.Args[0], checked with the
// server unless ask says not, and its link in the form ask names.
func runURL(ctx context.Context, inv *Invocation, net *netOptions, chart *chartOptions, ask urlAsk) report.Report {
	input := inv.Args[0]
	if ask.isDiagram(input) {
		if bad := chartOnlyOptions(input, chart); bad != "" {
			return inv.usagef("%s", bad)
		}
	}
	if ask.dark && chart.theme == "dark" {
		return inv.usagef("--dark pairs the link with the dark theme's, and --theme dark makes both dark: give --theme the light one's, or leave it out")
	}
	c, rep := net.client(inv)
	if rep != nil {
		return *rep
	}
	format := cmp.Or(ask.format(), "png")
	if ask.isDiagram(input) {
		if bad := ask.outFormatMistake(format, true); bad != "" {
			return inv.usagef("%s", bad)
		}
		return noted(diagramURL(ctx, inv, c, chart, ask, format), inv.Command.Name, nonEmpty([]string{darkGroundNote(ask.dark, chart.bg, ask.darkBg)}))
	}
	style, said, rep := readStyle(ctx, inv, chart.style, inv.Args)
	if rep != nil {
		return *rep
	}
	f, rep := readChart(ctx, inv, input)
	if rep != nil {
		return *rep
	}
	// The link carries the option as --style leaves it: it draws alike
	// wherever it is opened, with no file beside it.
	f, kept := styled(f, style, input)
	if f, rep = chart.withSets(f, inv.Command.Name, input); rep != nil {
		return *rep
	}
	if ask.format() == "" && f.set.format != "" {
		format = f.set.format
	}
	if bad := ask.fileMistake(input, f.set, chart, format); bad != "" {
		return inv.usagef("%s", bad)
	}
	// A link has no reader of its warnings: a body's checkColors is
	// render's and validate's.
	chart = chart.with(f.set)
	chart.checkColors = false
	r := chart.request(f.option, format)
	linked := ask.opened(ctx, c, chartURL(ctx, c, r, ask, input), format, ratioOf(r.PixelRatio))
	return noted(linked, inv.Command.Name, slices.Concat(said, kept, timelineNote(input, f.option, format), nonEmpty([]string{darkGroundNote(ask.dark, r.Background, ask.darkBg)})))
}

// ratioOf is a request's pixel ratio, the server's 1 where it asks none.
func ratioOf(ratio *float64) float64 {
	if ratio == nil || *ratio <= 0 {
		return 1
	}
	return *ratio
}

// chartURL is url's work for a chart as it is sent, r: checked with the
// server unless ask says not, and its link in the form ask names.
func chartURL(ctx context.Context, c *api.Client, r api.Request, ask urlAsk, input string) report.Report {
	option := r.Option
	link, rep := linkFor(c.BaseURL, r, input)
	if rep != nil {
		return *rep
	}

	out := report.Report{Exit: exitcode.OK}
	if !ask.noCheck {
		// The same body a render sends, so a size the plan refuses is
		// found now and not when the link is first opened.
		if out = validate(ctx, c, r, judging{ask.strict, ask.accept}); out.Error != nil {
			// stdout is the link, and there is none: not validate's line.
			out.Text = ""
			return out
		}
	}
	var dark string
	if ask.dark {
		d := r
		d.Theme, d.Background = "dark", darkGround(r.Background, ask.darkBg)
		if dark, rep = linkFor(c.BaseURL, d, input); rep != nil {
			return *rep
		}
		if !ask.noCheck {
			var drawn bool
			if out, drawn = withDark(out, validate(ctx, c, d, judging{ask.strict, ask.accept})); !drawn {
				return out
			}
		}
	}
	out.URL, out.Text = link, link+"\n"
	switch {
	case ask.markdown:
		out.Markdown = markdownImage(link, altText(ask.alt, option, out.Description))
		out.Text = out.Markdown + "\n"
	case ask.html:
		out.HTML = picture(dark, htmlImage(link, altText(ask.alt, option, out.Description), r))
		out.DarkURL = dark
		out.Text = out.HTML + "\n"
	}
	return out
}

// picture is an <img> as a page shows it, or with dark, the dark
// theme's link, in a <picture> that gives a reader whose page is dark
// that one: what a README on GitHub shows in each of its themes.
func picture(dark, img string) string {
	if dark == "" {
		return img
	}
	return `<picture><source media="(prefers-color-scheme: dark)" srcset="` + htmlText(dark) + `">` + img + `</picture>`
}

// darkSaid opens a warning the dark one alone has.
const darkSaid = "under the dark theme: "

// withDark is url's report after the dark one was checked too: light's,
// with the warnings only dark's has, each said to be the dark one's;
// or, with false, dark's refusal, when it has an error or --strict
// found a warning, and then no link is printed.
func withDark(light, dark report.Report) (report.Report, bool) {
	var own []report.Warning
	for _, w := range dark.Warnings {
		if !slices.ContainsFunc(light.Warnings, func(l report.Warning) bool { return l.Path == w.Path && l.Message == w.Message }) {
			w.Message = darkSaid + w.Message
			own = append(own, w)
		}
	}
	if dark.Error != nil {
		dark.Text = ""
		dark.Warnings = append(light.Warnings, own...)
		dark.Error.Detail += ", " + strings.TrimSuffix(darkSaid, ": ")
		return dark, false
	}
	light.Warnings = append(light.Warnings, own...)
	if dark.Exit != exitcode.OK && light.Exit == exitcode.OK {
		light.Exit, light.Aside = dark.Exit, dark.Aside
	}
	return light, true
}

// diagramURL is url's work for a diagram: its source in inv.Args[0],
// checked with the server unless ask says not, and its link in the form
// ask names. A diagram with an error is not drawn, so it has no link.
func diagramURL(ctx context.Context, inv *Invocation, c *api.Client, chart *chartOptions, ask urlAsk, format string) report.Report {
	input := inv.Args[0]
	source, rep := readSource(ctx, inv, input)
	if rep != nil {
		return *rep
	}
	r := ask.diagramOptions.request(chart, source, format)
	link := api.DiagramLink(c.BaseURL, r, false)
	if len(link) > api.MaxLink {
		link = api.DiagramLink(c.BaseURL, r, true)
	}
	d, dark := r, ""
	if ask.dark {
		d.Theme, d.Background = "dark", darkGround(r.Background, ask.darkBg)
		dark = api.DiagramLink(c.BaseURL, d, len(api.DiagramLink(c.BaseURL, d, false)) > api.MaxLink)
	}
	// Each of the two is a link a page opens (t582).
	if longest := max(len(link), len(dark)); longest > api.MaxLink {
		return report.Report{Exit: exitcode.Refused, Error: &report.Error{
			Code:  report.CodeLinkTooLong,
			Title: "The diagram is too large for a link",
			Detail: fmt.Sprintf("its link would be %d characters, and one past %d does not reach the server whole",
				longest, api.MaxLink),
			Hint: "draw it with `chartshot render`, which sends the diagram in the request's body",
		}}
	}
	out := report.Report{Exit: exitcode.OK}
	// size is the image's, in the pixels a page shows it at, once drawn.
	var size [2]int
	if !ask.noCheck {
		if out = validateDiagram(ctx, c, r, inv.Command.Name, input, judging{ask.strict, ask.accept}); out.Error != nil {
			out.Text = ""
			return out
		}
		// A diagram's size is its layout's, and one that validates may
		// still be too large to draw at this --dpr: an image is drawn
		// once, so that a link printed is one that draws, and its size
		// is known.
		if format != "txt" {
			a, err := asOpened(ctx, c, r, !keyless(inv, c.BaseURL))
			if err != nil {
				return diagramFailure(err, c.BaseURL, input)
			}
			size = [2]int{a.Width, a.Height}
			out.Description = cmp.Or(out.Description, a.Description)
		}
	}
	if ask.dark && !ask.noCheck {
		var drawn bool
		if out, drawn = withDark(out, validateDiagram(ctx, c, d, inv.Command.Name, input, judging{ask.strict, ask.accept})); !drawn {
			return out
		}
	}
	alt := ask.alt
	if alt == "" {
		alt = diagramAlt(source, out.Description)
	}
	out.URL, out.Text = link, link+"\n"
	switch {
	case ask.markdown:
		out.Markdown = markdownImage(link, alt)
		out.Text = out.Markdown + "\n"
	case ask.html:
		// Its size is its layout's, which drawing it told; with
		// --no-check the width alone is said, when one was asked for.
		width := ""
		switch {
		case size[0] > 0 && size[1] > 0:
			width = `" width="` + strconv.Itoa(size[0]) + `" height="` + strconv.Itoa(size[1])
		case r.Width != nil:
			width = `" width="` + strconv.Itoa(*r.Width)
		}
		out.HTML = picture(dark, `<img src="`+htmlText(link)+width+`" alt="`+htmlText(alt)+`">`)
		out.DarkURL = dark
		out.Text = out.HTML + "\n"
	}
	return ask.opened(ctx, c, out, format, ratioOf(r.PixelRatio))
}

// asOpened is the diagram drawn as its link draws when opened: with no
// key, as a reader's browser asks for it, and so with the mark a key's
// plan may leave off, a strip under it. Measured with the key, url
// --html said 450 by 259 of a link drawn 450 by 277 (t280). Where this
// machine's own keyless quota is spent, the key's drawing is measured,
// where hasKey: a reader's quota is their own. The anonymous plan's limits
// are not told to OnRateLimits, which keeps the key's.
func asOpened(ctx context.Context, c *api.Client, r api.DiagramRequest, hasKey bool) (*api.DiagramAnswer, error) {
	reader := *c
	reader.Authorize, reader.OnRateLimits = nil, nil
	a, err := reader.RenderDiagram(ctx, r)
	var p *api.Problem
	if errors.As(err, &p) && p.Status == http.StatusTooManyRequests && hasKey {
		return c.RenderDiagram(ctx, r)
	}
	return a, err
}

// altText is an image's alternative text: alt when it was given, else
// the option's aria description, which says what it shows (csv writes
// one of a sparkline and of a tile, t206), else its title with described,
// the server's words for what was drawn (titled), else Chart.
func altText(alt string, option []byte, described string) string {
	return cmp.Or(alt, describedAs(option), titled(titleOf(option), described), "Chart")
}

// titled is an image's alternative text from its title and described,
// the server's words for what was drawn (t327): the title, then
// described, so that it says what the image is and what it shows (Sales.
// Bar chart, 2 bars: highest b 2, lowest a 1.); described alone where it
// names the title already, as a diagram's does (Flowchart of Release: 2
// nodes ...), or there is no title; the title alone where the server said
// nothing (no series, or a server before chartshot/t168).
func titled(title, described string) string {
	described = strings.Join(strings.Fields(described), " ")
	switch {
	case title == "" || strings.Contains(strings.ToLower(described), strings.ToLower(title)):
		return described
	case described == "":
		return title
	}
	if last, _ := utf8.DecodeLastRuneInString(title); strings.ContainsRune(".!?:", last) {
		return title + " " + described
	}
	return title + ". " + described
}

// describedAs is the option's aria description on one line, "" for none.
func describedAs(option []byte) string {
	var o struct {
		Aria struct {
			Label struct {
				Description string `json:"description"`
			} `json:"label"`
		} `json:"aria"`
	}
	if json.Unmarshal(option, &o) != nil {
		return ""
	}
	return strings.Join(strings.Fields(o.Aria.Label.Description), " ")
}

// markdownImage is the link as Markdown's ![alt](link).
func markdownImage(link, alt string) string {
	return "![" + markdownText(alt) + "](" + link + ")"
}

// htmlImage is the link as an HTML <img>. Its width and height are the size
// it is shown at, whatever --dpr drew it at.
func htmlImage(link, alt string, r api.Request) string {
	width, height := api.DefaultWidth, api.DefaultHeight
	if r.Width != nil {
		width = *r.Width
	}
	if r.Height != nil {
		height = *r.Height
	}
	return `<img src="` + htmlText(link) + `" width="` + strconv.Itoa(width) +
		`" height="` + strconv.Itoa(height) + `" alt="` + htmlText(alt) + `">`
}

// linkFor is the link for r, percent-encoded as the site writes one, or as
// base64url when that is too long and this is not, or a refusal when
// neither is short enough for the server to read.
func linkFor(base string, r api.Request, input string) (string, *report.Report) {
	if link, ok := shortLink(base, r); ok {
		return link, nil
	}
	// The option's description rides in the link, and is its alt text
	// all the same: one it would take past the limit leaves it out, so
	// that what made a link before csv wrote one still does (t304).
	if bare := withoutDescription(r.Option); bare != nil {
		b := r
		b.Option = bare
		if link, ok := shortLink(base, b); ok {
			return link, nil
		}
	}
	return "", &report.Report{Exit: exitcode.Refused, Error: &report.Error{
		Code:  report.CodeLinkTooLong,
		Title: "The option is too large for a link",
		Detail: fmt.Sprintf("its link would be %d characters, and one past %d does not reach the server whole",
			len(api.Link(base, r, true)), api.MaxLink),
		Hint: thinForLink(base, r, input) + "draw it with `chartshot render`, which sends the option in the request's body",
	}}
}

// shortLink is the link for r percent-encoded, or as base64url where
// that is too long; false where neither is short enough.
func shortLink(base string, r api.Request) (string, bool) {
	if link := api.Link(base, r, false); len(link) <= api.MaxLink {
		return link, true
	}
	link := api.Link(base, r, true)
	return link, len(link) <= api.MaxLink
}

// thinForLink is the first half of what to do with an option too large
// for a link, when its lines can be cut to one that is not: thin, and to
// how many points, which nothing else says (thin with no -n aims at
// 64 KB, and cuts nothing of an option under it). "" when no cut gets
// there: bars and scatters are not cut.
func thinForLink(base string, r api.Request, input string) string {
	n, ok := linkPoints(r.Option, func(option []byte) bool {
		cut := r
		cut.Option = option
		return min(len(api.Link(base, cut, false)), len(api.Link(base, cut, true))) <= api.MaxLink
	})
	if !ok {
		return ""
	}
	if input == "-" {
		input = "FILE"
	}
	return fmt.Sprintf("for a link, cut its lines to fewer points, each peak and dip kept: `chartshot thin %s -n %d | chartshot url -` with the same options; or ", shell.Word(input), n)
}

// titleOf is the option's title, for an image's alternative text: its
// title.text, or the first title's when title is a list; with none, the
// name of the one series it draws (a sparkline's column, t160), or "".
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
	return soleSeries(option)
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
