package cli

import (
	"context"
	"flag"
	"path/filepath"
	"strings"

	"github.com/kmoneil/chartshot-cli/internal/api"
	"github.com/kmoneil/chartshot-cli/internal/exitcode"
	"github.com/kmoneil/chartshot-cli/internal/report"
)

// csvDraw is csv's drawing of the option it made, in the one call: where
// -o names an image or a file of text, or --txt or --ansi asks for text,
// the option goes to the server as render sends one, and what is written
// is the drawing (t255). Its options are render's of one chart; the size,
// the pixel ratio and the language are csv's own, carried in the body.
type csvDraw struct {
	txt, ansi, strict bool
	comment           string
	chart             *chartOptions
	net               *netOptions
	// accept is --accept's, weighed with the server's warnings (t298).
	accept *accepts
	// page is --dark, --dark-bg, --html and --src: the image as render
	// draws a page's, by render's own code (pair).
	page batch
}

// bindCSVDraw declares them on csv's options.
func bindCSVDraw(fs *flag.FlagSet) *csvDraw {
	d := &csvDraw{chart: &chartOptions{}, accept: &accepts{}}
	fs.BoolVar(&d.txt, "txt", false, "draw the chart as text, for a terminal or a code block: to stdout, or to -o's file")
	fs.BoolVar(&d.ansi, "ansi", false, "draw the chart as text in 24-bit colour, for a terminal: to stdout, or to -o's file")
	fs.BoolVar(&d.strict, "strict", false, "drawing, write nothing, and exit 5, when the server finds a warning")
	bindAccept(fs, d.accept)
	fs.BoolVar(&d.page.dark, "dark", false, "drawing, draw the chart under the dark theme too, into NAME-dark beside -o's NAME: a pair for a page with two themes")
	fs.StringVar(&d.page.darkBg, "dark-bg", "", "with --dark, the dark one's background `COLOUR`, to match the page's (GitHub's is #0d1117)")
	fs.BoolVar(&d.page.html, "html", false, "drawing, print the image as an HTML <img> with its width and height; with --dark, a <picture> of the two")
	fs.Var(&d.page.src, "src", "with --html, where the page finds the image: the tag's src is `DIR` and the image's file name, in place of the path it was written to")
	fs.StringVar(&d.comment, "comment", "", commentFlag)
	fs.StringVar(&d.chart.theme, "theme", "", "drawing, the `name` of a theme, such as dark; the server's default when not given")
	fs.StringVar(&d.chart.bg, "bg", "", "drawing, the background `colour`: a CSS colour, or transparent; it wins over a theme's ground")
	fs.BoolVar(&d.chart.checkColors, "check-colors", false, "drawing, "+checkColorsHelp)
	d.chart.bindText(fs)
	d.chart.bindDPI(fs)
	d.chart.bindPlays(fs)
	d.net = bindNet(fs)
	return d
}

// drawnExtensions are the names of -o that csv draws to: any other is
// the option's own file.
var drawnExtensions = []string{".png", ".svg", ".gif", ".apng", ".txt", ".ansi"}

// asked reports whether the call asks for a drawing and not the option:
// by the name of -o's file, or by --txt or --ansi.
func (d *csvDraw) asked(out string) bool {
	return d.txt || d.ansi || slicesContainsFold(drawnExtensions, filepath.Ext(out))
}

func slicesContainsFold(list []string, s string) bool {
	for _, l := range list {
		if strings.EqualFold(l, s) {
			return true
		}
	}
	return false
}

// optionOnly is what is wrong with a drawing's options given where the
// command, csv or panels, writes the option alone, or "".
func (d *csvDraw) optionOnly(fs *flag.FlagSet, command string) string {
	var given []string
	fs.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "strict", "accept", "theme", "bg", "check-colors", "cols", "rows", "ascii", "comment", "timeout", "no-retry", "dpi", "plays", "dark", "dark-bg", "html", "src":
			given = append(given, "--"+f.Name)
		}
	})
	if len(given) == 0 {
		return ""
	}
	verb := "is"
	if len(given) > 1 {
		verb = "are"
	}
	return strings.Join(given, ", ") + " " + verb + " of a drawing, and " + command + " writes the option here: name -o's file .png, .svg or .gif, or give --txt"
}

// textCells is how many columns wide csv's drawing is as text, 0 for one
// that is no text.
func (d csvDraw) textCells(out string) int {
	if !d.txt && !d.ansi && !slicesContainsFold([]string{".txt", ".ansi"}, filepath.Ext(out)) {
		return 0
	}
	if d.chart.cols.v != nil {
		return *d.chart.cols.v
	}
	return textColumns
}

// destination is where csv's drawing of the CSV in input goes, given -o,
// or what is wrong with how it was asked for. set is what the file
// carries: --dpi's ratio goes in it, and the image says -w's and -h's
// lengths on paper, which it carries in pixels.
func (d *csvDraw) destination(input, out, dir string, asJSON bool, set *settings) (destination, string) {
	if dir != "" {
		return destination{}, "-d writes an option for each column, and one call draws one chart: chartshot render DIR/*.json -d DIR draws them"
	}
	if bad := d.chart.dpiRatio(&set.dpr); bad != "" {
		return destination{}, bad
	}
	d.chart.width.length, d.chart.height.length = set.width.length, set.height.length
	b := d.page
	b.out, b.txt, b.ansi, b.comment = out, d.txt, d.ansi, d.comment
	if b.out == "" {
		// Text with nowhere named goes to stdout, as render's does.
		b.out = "-"
	}
	// The option is csv's, made once and drawn twice: stdin too may be.
	if bad := b.pairMistake(nil, d.chart); bad != "" {
		return destination{}, bad
	}
	return destinationOf(input, b, d.chart, asJSON)
}

// pair draws made, the option csv made of input, as render --dark and
// --html do a file's: under both themes, stdout the tag of the two.
// A README's pair took csv -o x.json and then render (t478).
func (d *csvDraw) pair(ctx context.Context, inv *Invocation, c *api.Client, made []byte, input string, dest destination) report.Report {
	b := d.page
	b.strict, b.accept, b.jobs, b.out = d.strict, d.accept, 1, ""
	jobs, bad := []job{{input: input, dest: dest, made: made}}, ""
	if b.dark {
		if jobs, bad = withDarkTwins(jobs, ""); bad != "" {
			return inv.usagef("%s", bad)
		}
	}
	return noted(renderAll(ctx, inv, c, d.chart, jobs, b), inv.Command.Name, nonEmpty([]string{darkGroundNote(b.dark, d.chart.bg, b.darkBg)}))
}

// csvTooLarge is the hint where the server refuses the option csv drew as
// too large for the plan: csv's own ways to a smaller one, where
// render's hint names thin, which csv has done to its lines already
// (t375). Nothing is said ahead of the call, since a key's plan may take
// it (t396).
const csvTooLarge = "draw fewer columns with -y, or fewer rows: --since and --until keep a stretch of the dates, " +
	"--every week or month sums them (--mean for readings)"

// draw sends the option csv made to the server and writes its drawing to
// dest. What csv said of the file comes before what the server says of
// the chart, and a warning of either's is the exit's.
func (d *csvDraw) draw(ctx context.Context, inv *Invocation, made report.Report, dest destination) report.Report {
	f, bad := asBody([]byte(made.Text), "csv's option")
	if bad != nil {
		return *bad
	}
	c, bad := d.net.client(inv)
	if bad != nil {
		return *bad
	}
	var rep report.Report
	if d.page.dark || d.page.html {
		rep = d.pair(ctx, inv, c, []byte(made.Text), inv.Args[0], dest)
	} else {
		asked := d.chart.with(f.set).request(f.option, dest.format)
		rep = render(ctx, inv, c, asked, dest, judging{d.strict, d.accept})
		rep = noted(rep, inv.Command.Name, keepOne(dest.path, sentHash("chart", asked.Body(), dest, d.accept), rep))
	}
	if rep.Error != nil && rep.Error.Code == "option_too_large" {
		rep.Error.Hint = csvTooLarge
	}
	rep.Notes = append(made.Notes, rep.Notes...)
	// csv says its notes aside; ahead here, since an aside stands in
	// place of an error, and the server may yet refuse the chart.
	rep.Ahead = made.Ahead + made.Aside + rep.Ahead
	rep.Warnings = append(made.Warnings, rep.Warnings...)
	if rep.Exit == exitcode.OK {
		rep.Exit = made.Exit
	}
	return d.accept.noted(rep, inv.Command.Name)
}
