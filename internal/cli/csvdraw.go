package cli

import (
	"context"
	"flag"
	"path/filepath"
	"strings"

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
}

// bindCSVDraw declares them on csv's options.
func bindCSVDraw(fs *flag.FlagSet) *csvDraw {
	d := &csvDraw{chart: &chartOptions{}, accept: &accepts{}}
	fs.BoolVar(&d.txt, "txt", false, "draw the chart as text, for a terminal or a code block: to stdout, or to -o's file")
	fs.BoolVar(&d.ansi, "ansi", false, "draw the chart as text in 24-bit colour, for a terminal: to stdout, or to -o's file")
	fs.BoolVar(&d.strict, "strict", false, "drawing, write nothing, and exit 5, when the server finds a warning")
	bindAccept(fs, d.accept)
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
		case "strict", "accept", "theme", "bg", "check-colors", "cols", "rows", "ascii", "comment", "timeout", "no-retry", "dpi", "plays":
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
	b := batch{out: out, txt: d.txt, ansi: d.ansi, comment: d.comment}
	if b.out == "" {
		// Text with nowhere named goes to stdout, as render's does.
		b.out = "-"
	}
	return destinationOf(input, b, d.chart, asJSON)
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
	rep := render(ctx, inv, c, d.chart.with(f.set).request(f.option, dest.format), dest, judging{d.strict, d.accept})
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
