package cli

import (
	"cmp"
	"context"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/kmoneil/chartshot-cli/internal/api"
	"github.com/kmoneil/chartshot-cli/internal/exitcode"
	"github.com/kmoneil/chartshot-cli/internal/report"
)

var renderCommand = Command{
	Name:    "render",
	Summary: "draw a chart or a diagram: its option or its Mermaid in, a PNG or SVG file out",
	Args:    "FILE...",
	Help: "Sends the chart's option, the JSON in FILE, to the server and writes the\n" +
		"image it draws. FILE - reads the option from stdin.\n" +
		"\n" +
		"The image goes to -o's file, whose extension, .png or .svg, is its format,\n" +
		"or with -o - to stdout as bytes. With no -o, option.json is drawn to\n" +
		"option.png in the working directory, or option.svg with --svg; an option\n" +
		"from stdin needs -o. stdout is the path written, one line. -w and -h\n" +
		"are its size in pixels, --dpr 2 makes a PNG sharp on a high-density\n" +
		"screen, and --theme dark draws it dark. --gif plays the chart's entry,\n" +
		"bars growing and lines drawing in, and --frames 4 writes four of its\n" +
		"frames to NAME-frames.png, to see it where only a still shows. --grey\n" +
		"writes NAME-grey.png beside a PNG, its greys made here, to see before\n" +
		"print that no colour carries a meaning alone.\n" +
		"\n" +
		"Each warning the server finds is a line on stderr,\n" +
		"`severity path: message (code)`, those alike but for an index one line\n" +
		"(xAxis[0-11]..., 12 times; --json has each), and the image is still\n" +
		"written: exit 4.\n" +
		"With --strict a warning writes nothing: exit 5. --accept CODE, or\n" +
		"CODE@PATH, lets a known one be: printed as accepted, and not counted.\n" +
		"The file is written whole or not at all, so a failure never leaves half\n" +
		"an image or replaces a good one.\n" +
		"\n" +
		"-h is the height here, so this help is --help, or `chartshot help render`.",
	Parts: []string{"text", "played", "body", "style", "several", "dark", "print", "page", "diagram"},
	More: "As text (--txt, --ansi, --cols, --rows, --ascii):\n" +
		"--txt draws the chart as text, for a terminal or a code block, which can\n" +
		"be read back: bars and areas fill with a pattern a series, lines draw in\n" +
		"braille, points print as markers, each told apart in the legend. --ansi\n" +
		"draws it in 24-bit colour, for a terminal to print as it comes. Either\n" +
		"goes to stdout when there is no -o, or to -o's .txt or .ansi, and\n" +
		"its last line is the mark, charts.littleguy.dev, as an image carries it\n" +
		"in a corner. --cols is its width (40 to 200, 80 when not given), with\n" +
		"--comment's prefix and its space counted in it (--cols 100 --comment\n" +
		"// asks the server for 97 columns), and\n" +
		"--rows its height (when not given, as many as keep the aspect of -w by\n" +
		"-h); --ascii keeps --txt to plain ASCII. --comment // begins each line\n" +
		"with // and a space (# or ' *' as well), to paste it into a comment in\n" +
		"source code, no line ending in spaces. Text prints level text only: a\n" +
		"turned label is left out, with a warning, so a chart clean as a PNG can\n" +
		"exit 4 as text (`chartshot validate --txt` says so before it is drawn).\n" +
		"\n" +
		"A chart played (--gif, --apng, --plays):\n" +
		"--gif draws a chart's entry played, as the option's own animation runs\n" +
		"(animationDuration, animationEasing), to NAME.gif or -o's .gif: bars\n" +
		"grow, lines draw in and a pie sweeps, wherever an image shows (a README,\n" +
		"a chat, an email). --apng draws it as an animated PNG, NAME.apng or -o\n" +
		"NAME.png, in full colour with soft edges, which browsers play; a viewer\n" +
		"that does not shows its first frame, the chart's start. It plays at 25\n" +
		"frames a second and holds the end 2 s, forever, or --plays N times,\n" +
		"then stops on the finished chart (some chat apps loop a GIF whatever it\n" +
		"says). A frame is held to a quarter of a still's pixels, and a long or\n" +
		"large one plays fewer frames: the server warns of that, of a chart with\n" +
		"nothing to play (drawn as one frame), and of a GIF's soft edges cut hard\n" +
		"on a transparent ground. validate and url take --gif and --apng too; a\n" +
		"diagram does not play.\n" +
		"\n" +
		bodyHelp + "\n" + styleHelp + "\n" +
		"Several files (-d, --jobs, --fail-fast, --changed, --sheet):\n" +
		"Several FILEs are drawn one after another, each named as its input, into\n" +
		"-d's directory (made if it is not there) or the working directory. They are\n" +
		"paced to the plan's limit, and to what the server says is left of it, so the\n" +
		"server need not refuse one for coming too fast (one at most when another run\n" +
		"has just spent it). One that fails does not stop the rest, unless\n" +
		"--fail-fast; a failure every other would meet too (the day's charts spent,\n" +
		"the server out of reach) does, and the rest are listed as not asked for.\n" +
		"--changed skips an input whose image was drawn from just what would be sent\n" +
		"now (the option or source, size, theme, format) and done here to it\n" +
		"(--grey), by a record it keeps beside the images, .chartshot-drawn.json,\n" +
		"which a run without it keeps too where it is there: commit it with them,\n" +
		"and a fresh checkout or a CI build redraws only what changed. With no\n" +
		"record of an image, it skips one newer than its input, and records it.\n" +
		"With --strict, one drawn with warnings is asked for again. A skipped\n" +
		"image's --html tag has its size, read off the file, and its alt text, as\n" +
		"drawn.\n" +
		"--sheet also writes\n" +
		"index.html in -d's directory, its path stdout's last line: every image on\n" +
		"one page, with its input and its warnings, to look at them as a set (a\n" +
		"transparent one on a light and a dark ground, and --dark's light and dark\n" +
		"image side by side, each on its own); under --html, whose tags stdout is,\n" +
		"its path is on stderr.\n" +
		"\n" +
		"Two themes, a phone's width, and HTML (--dark, --narrow, --html, --table):\n" +
		"--dark draws each FILE a second time under the dark theme, into NAME-dark\n" +
		"beside NAME (--dark-bg is its background, to match the page's);\n" +
		"--dark-source FILE draws that one from a file of its own, as a diagram\n" +
		"with classDefs for a dark ground, for one input. --narrow 360 (or\n" +
		"360x640) draws each FILE again at that size into NAME-narrow, and\n" +
		"with --dark NAME-narrow-dark too; its warnings say the width, as an\n" +
		"option laid out at 720 may crowd at 360. --narrow-set PATH=VALUE edits\n" +
		"its option alone, as --set does each: a phone's shorter title. --html\n" +
		"prints each image's <img> with its width and height, a <picture> of the\n" +
		"two with --dark: what a README shown in two themes takes. An image\n" +
		"one of whose drawings failed has no tag, and stderr says so. With\n" +
		"--narrow, the <picture> gives a screen 480 pixels wide or less the\n" +
		"narrow one, at its own width and height. --classes\n" +
		"light-only,dark-only writes the two <img>s each with its class in its\n" +
		"place, for a page whose own class picks its theme, its CSS hiding one;\n" +
		"for one ground alone, draw without --dark, under --theme dark (and\n" +
		"--bg) for a dark one. A tag names its\n" +
		"image by the path it was written to, right for a page beside -d's directory:\n" +
		"--src DIR names it DIR and its file name (--src . for a page in that\n" +
		"directory, --src /img/charts for a site that serves it there). --html --table\n" +
		"prints them in a <table>, a row a name: csv -d's sparkline of a column\n" +
		"and its number tile (NAME.json, NAME-number.json) in one row, named as\n" +
		"the column, for a page of status tiles, under a row of headings (Trend,\n" +
		"Sum; --headings Service,Trend,Requests gives its own), the rows in the\n" +
		"order csv -d wrote to DIR/order.txt, which you may edit. Each warning\n" +
		"names its input; the exit is the worst\n" +
		"failure, else 4 if any had warnings, so 0 and 4 still mean every image\n" +
		"was written. With --json, inputs has a row for each.\n" +
		"\n" +
		"On paper (-w 89mm, --dpi):\n" +
		"-w and -h take a length on paper, 89mm, 8.9cm, 3.5in or 252pt, laid out\n" +
		"at 96 pixels to the inch, so type keeps its size in print: 12 px text\n" +
		"prints at 9 pt, and a journal's 7 pt is 9.3 px. --dpi 600 draws a PNG at\n" +
		"the pixel ratio 600/96 and writes 600 in it, which a document reads to\n" +
		"place it at -w's length; at a length with no --dpi it says 96 to a pixel\n" +
		"of the ratio. The server's ratio stops at 8, so 768 is the finest at\n" +
		"true size, and a plan's pixels stop a large figure first (-w 89mm at\n" +
		"600 is 2100 pixels wide). An SVG drawn at a length carries it as its\n" +
		"width and height, and prints sharp at any size. csv and panels take\n" +
		"them too, their files carrying the pixels. An SVG, a chart's or a\n" +
		"diagram's, puts each line of its text on its own baseline and draws\n" +
		"each arrowhead as a shape, so a slide or print importer, Preview and\n" +
		"sips draw it as a browser does; with --theme auto (one SVG that\n" +
		"follows a page's dark mode) a browser alone places its text.\n" +
		"\n" +
		"An SVG for a page:\n" +
		"An SVG's ids begin with its file's name (spending-c0 in spending.svg),\n" +
		"so several inlined in one page keep their own clip paths and markers;\n" +
		"on stdout, with chart- and a hash of it. Its root is role img, named\n" +
		"by the option's aria description, which the server writes, or else by\n" +
		"a title: the chart's title or a diagram's, with the server's words for\n" +
		"what it draws, as --html's alt is.\n" +
		"\n" +
		"A diagram in Mermaid (--mermaid, --max-width, --wrap, --shape, --page):\n" +
		"A FILE named .mmd or .mermaid is a diagram in Mermaid, and so is any FILE\n" +
		"with --mermaid (stdin, another name): the server draws it as a PNG or an\n" +
		"SVG at its layout's own size, or at -w's width; --dpr, --theme (default,\n" +
		"neutral, dark, forest, base, neo, neo-dark, redux, redux-dark,\n" +
		"redux-color, redux-dark-color) and --bg work as they do for a chart, and\n" +
		"-h is a chart's alone. stderr and --json say the size its smallest text\n" +
		"shows at, in CSS pixels, which -w scales, and text shown under 8 px is a\n" +
		"warning. --max-width 900 draws each at most 900 wide, one wider scaled\n" +
		"down and one narrower at its own size, where -w scales each to it: one\n" +
		"value for a README's diagrams (render *.mmd -d DIR --max-width 900).\n" +
		"--same-text with it draws them all at one scale, the one the widest\n" +
		"takes to fit, so their text is one size, and names the one that sets\n" +
		"it; each is asked for twice, once to measure it.\n" +
		"--wrap lays a long chain wider than -w (or --max-width) out again to\n" +
		"it, in rows, where it is scaled down whole: stderr says the rows and\n" +
		"the width reached. --shape wraps a long chain\n" +
		"into rows, or columns, toward a shape, its width to its height: 16:9\n" +
		"for a slide, 11:8.5 for a page on its side, or one number. It is for a\n" +
		"flowchart, a class, state, ER or requirement diagram, drawn as an\n" +
		"image: stderr says the shape it reached, and one left whole is a\n" +
		"warning that says why. --page\n" +
		"a4-landscape prints it on a page (letter, legal, tabloid, a3, a4 or\n" +
		"a5, each -landscape or -portrait; slide; or a box, as 6.5x9in) at its\n" +
		"own size or smaller to fit, a long chain wrapped to the page first:\n" +
		"stderr and --json say the size it prints at, which the file carries (a\n" +
		"PNG in its dots to the inch, --dpi's or finer), and text printed under\n" +
		"6 pt is a warning. --legend draws a row under a flowchart of each role\n" +
		"it names (external, topic, compute, store, broken: api[API]:::compute).\n" +
		"--txt draws it as text, in box-drawing characters,\n" +
		"as a chart is: --cols is the width to fit, and --ascii keeps to plain\n" +
		"ASCII; --ansi and --rows are a chart's alone. Only some types draw as\n" +
		"text (`chartshot capabilities` lists each type's formats). A diagram\n" +
		"with an error in it is not drawn: each error is a line on stderr,\n" +
		"`file:line:column: error: message (code)`, and the exit is 3.",
	Bind: bindRender,
}

func bindRender(fs *flag.FlagSet) Run {
	var b batch
	fs.StringVar(&b.out, "o", "", "write the image to `file`, .png or .svg, played as .gif or .apng, or as text .txt (.ansi in colour), or - for stdout")
	fs.BoolVar(&b.svg, "svg", false, "draw an SVG, not a PNG")
	fs.BoolVar(&b.png, "png", false, "draw a PNG, which is what is drawn when no format is asked for")
	fs.BoolVar(&b.gif, "gif", false, "draw a chart's entry played, as a GIF: bars grow and lines draw in, and it plays wherever an image shows (a README, a chat, an email)")
	fs.BoolVar(&b.apng, "apng", false, "draw a chart's entry played, as an animated PNG: full colour and soft edges, played by browsers (-o NAME.png names it so too)")
	fs.BoolVar(&b.txt, "txt", false, "draw it as text, for a terminal or a code block: to stdout, or to -o's file")
	fs.BoolVar(&b.ansi, "ansi", false, "draw a chart as text in 24-bit colour, for a terminal: to stdout, or to -o's file")
	fs.StringVar(&b.comment, "comment", "", commentFlag)
	b.bindDiagram(fs)
	fs.BoolVar(&b.sameText, "same-text", false, "with --max-width and several diagrams, draw all at one scale, the one the widest takes to fit, so their text is one size on a page; stderr names the diagram that sets it")
	fs.BoolVar(&b.strict, "strict", false, "write nothing, and exit 5, when the server finds a warning")
	b.accept = &accepts{}
	bindAccept(fs, b.accept)
	fs.StringVar(&b.dir, "d", "", "draw each FILE into `dir`, named as its input")
	fs.IntVar(&b.jobs, "jobs", 1, "draw `n` at once, 1 or 2: the server draws two at once")
	fs.BoolVar(&b.failFast, "fail-fast", false, "of several FILEs, stop at the first that is not drawn")
	fs.BoolVar(&b.changed, "changed", false, "skip a FILE whose image was drawn from what would be sent now (recorded in .chartshot-drawn.json beside the images), or with no record, is newer than it")
	fs.BoolVar(&b.dark, "dark", false, "draw each FILE under the dark theme too, into NAME-dark beside NAME: a pair for a page with two themes")
	fs.StringVar(&b.darkBg, "dark-bg", "", "with --dark, the dark one's background `COLOUR`, to match the page's (GitHub's is #0d1117)")
	fs.StringVar(&b.darkSource, "dark-source", "", "draw --dark's image from `FILE`, under the dark theme, in place of the input: a diagram with classDefs of its own for a dark ground; it implies --dark, for one input")
	b.bindPage(fs)
	fs.Var(&b.crop, "crop", cropHelp)
	fs.BoolVar(&b.grey, "grey", false, greyHelp)
	fs.IntVar(&b.frames, "frames", 0, framesHelp)
	fs.BoolVar(&b.sheet, "sheet", false, "also write index.html in -d's directory: every image, its input and its warnings, on one page")
	chart := bindChart(fs)
	chart.bindDPI(fs)
	chart.bindPlays(fs)
	chart.bindCheckColors(fs)
	chart.bindText(fs)
	chart.bindStyle(fs)
	net := bindNet(fs)
	return func(ctx context.Context, inv *Invocation) report.Report {
		if len(inv.Args) == 0 {
			return inv.usagef("needs the option or the diagram to draw: a file, or - for stdin")
		}
		if b.jobs < 1 || b.jobs > maxJobs {
			return inv.usagef("--jobs is 1 or %d, and was given %d: the server draws two at once", maxJobs, b.jobs)
		}
		// --dark-source is --dark's image from a file of its own (t295).
		b.dark = b.dark || b.darkSource != ""
		if bad := cmp.Or(chart.dpiRatio(&chart.dpr), b.pairMistake(inv.Args, chart), b.sameTextMistake(inv.Args), b.cropMistake(inv.Args)); bad != "" {
			return inv.usagef("%s", bad)
		}
		if bad := b.readSets(chart); bad != "" {
			return inv.usagef("%s", bad)
		}
		var said []string
		var unread *report.Report
		if b.style, said, unread = readStyle(ctx, inv, chart.style, inv.Args); unread != nil {
			return *unread
		}
		said = append(said, nonEmpty([]string{darkGroundNote(b.dark, chart.bg, b.darkBg)})...)
		if len(inv.Args) > 1 || b.dir != "" || b.changed || b.sheet || b.dark || b.html || b.narrow[0] > 0 {
			return b.accept.noted(noted(renderSeveral(ctx, inv, net, chart, b), inv.Command.Name, said), inv.Command.Name)
		}
		input := inv.Args[0]
		if b.out == "" && (b.txt || b.ansi) {
			// The terminal's preview: a chart or a diagram as text with
			// nowhere named goes to stdout.
			b.out = "-"
		}
		dest, bad := destinationOf(input, b, chart, inv.JSON)
		if bad != "" {
			return inv.usagef("%s", bad)
		}
		j := job{input: input, dest: dest}
		c, rep := net.client(inv)
		if rep != nil {
			return *rep
		}
		data, set, kept, rep := j.read(ctx, inv, b.style, b.sets)
		if rep != nil {
			return *rep
		}
		of := chart.with(set)
		drawn := b.draw(ctx, inv, c, of, j, data)
		said = append(said, keptNote([]string{input}, kept, b.style)...)
		kind, body := b.sent(of, j, data)
		said = append(said, keepOne(dest.path, sentHash(kind, body, dest, b.accept), drawn)...)
		return b.accept.noted(noted(drawn, inv.Command.Name, said), inv.Command.Name)
	}
}

// readSets reads --set's settings, each drawing's, and --narrow-set's,
// the narrow one's alone (t374), or says what is wrong with one.
func (b *batch) readSets(chart *chartOptions) string {
	var bad string
	if b.sets, bad = parseSets(chart.sets); bad != "" {
		return bad
	}
	if b.narrowSets, bad = parseSets(b.narrowSetsGiven); bad != "" {
		return strings.Replace(bad, "--set", "--narrow-set", 1)
	}
	return ""
}

// read reads the job's input: a chart's option, and the settings its
// file carries where it is the server's body (t136); or a diagram's
// source. The image's format is the one its file's name says, or a
// flag's, and not a body's: -o names it. A chart is read with --style's
// file laid under it, and kept is the keys it keeps (keptKeys).
func (j job) read(ctx context.Context, inv *Invocation, style *overlay, sets []setting) (data []byte, set settings, kept []string, bad *report.Report) {
	if j.dest.diagram {
		source, bad := readSource(ctx, inv, j.input)
		return source, settings{}, nil, bad
	}
	var f chartFile
	if j.made != nil {
		f, bad = asBody(j.made, inv.Command.Name+"'s option")
	} else {
		f, bad = readChart(ctx, inv, j.input)
	}
	if bad != nil {
		return nil, settings{}, nil, bad
	}
	f, kept = keptKeys(f, style)
	if len(sets) > 0 {
		if f, bad = f.edited(sets, inv.Command.Name, j.input); bad != nil {
			return nil, settings{}, nil, bad
		}
	}
	return f.option, f.set, kept, nil
}

// draw asks the server to draw a job's input, as read, to its
// destination: a chart from its option, or a diagram from its source.
func (b batch) draw(ctx context.Context, inv *Invocation, c *api.Client, chart *chartOptions, j job, data []byte) report.Report {
	chart = b.commentCols(b.darkened(chart, j))
	if j.dest.diagram {
		return renderDiagram(ctx, inv, c, b.diagramOptions.request(chart, data, j.dest.format), j.input, j.dest, judging{b.strict, b.accept}, b.twinSaid(j))
	}
	return noted(render(ctx, inv, c, chart.request(data, j.dest.format), j.dest, judging{b.strict, b.accept}),
		inv.Command.Name, timelineNote(j.input, data, j.dest.format))
}

// commentCols is chart with --cols less the columns --comment's prefix
// and its space take, so that the file's lines are --cols wide (t434):
// --cols 100 --comment // asked the server for 100, and wrote 103. The
// server's own words of the width (W0123) then say the columns it was
// asked for, 97. chart as it is without either.
func (b batch) commentCols(chart *chartOptions) *chartOptions {
	if b.comment == "" || chart.cols.v == nil {
		return chart
	}
	twin := *chart
	n := *chart.cols.v - utf8.RuneCountInString(b.comment) - 1
	twin.cols = optInt{v: &n}
	return &twin
}

// darkened is chart as a job draws it: under --dark's second drawing,
// in the dark theme on --dark-bg; under --narrow's, at its size, which
// wins over the file's as a flag does.
func (b batch) darkened(chart *chartOptions, j job) *chartOptions {
	if !j.dark && !j.narrow {
		return chart
	}
	twin := *chart
	if j.dark {
		twin.theme, twin.bg = "dark", darkGround(chart.bg, b.darkBg)
	}
	if j.narrow {
		w := b.narrow[0]
		twin.width = optInt{v: &w}
		if b.narrow[1] > 0 {
			h := b.narrow[1]
			twin.height = optInt{v: &h}
		}
	}
	return &twin
}

// sent is what draw sends for a job, and where: a diagram's request
// body or a chart's (sentHash).
func (b batch) sent(chart *chartOptions, j job, data []byte) (string, []byte) {
	chart = b.commentCols(b.darkened(chart, j))
	if j.dest.diagram {
		return "diagram", b.diagramOptions.request(chart, data, j.dest.format).Body()
	}
	return "chart", chart.request(data, j.dest.format).Body()
}

// format is the format the options ask for, "" when none does, with
// the option that asked; or what is wrong with how they were given.
func (b batch) format() (format, flag, bad string) {
	var asked []string
	for _, f := range []struct {
		set  bool
		name string
	}{{b.png, "png"}, {b.svg, "svg"}, {b.gif, "gif"}, {b.apng, "apng"}, {b.txt, "txt"}, {b.ansi, "ansi"}} {
		if f.set {
			asked = append(asked, f.name)
		}
	}
	switch len(asked) {
	case 0:
		return "", "", ""
	case 1:
		return asked[0], "--" + asked[0], ""
	}
	return "", "", fmt.Sprintf("--%s each name the format, and one image has one: give one", strings.Join(asked, " and --"))
}

// aFormat is a format with its article, as a message names it.
func aFormat(format string) string {
	switch format {
	case "svg":
		return "an SVG"
	case "gif":
		return "a GIF"
	case "apng":
		return "an animated PNG"
	case "txt":
		return "text"
	case "ansi":
		return "text in colour"
	}
	return "a PNG"
}

// destination is where an image goes, and in which format.
type destination struct {
	// path is the file, or "-" for stdout.
	path string
	// format is "png" or "svg", or as text "txt"; or for a chart "ansi",
	// or its entry played, "gif" or "apng".
	format string
	// diagram is whether the input is a diagram in Mermaid, and not a
	// chart's option.
	diagram bool
	// crop is --crop's region, the part of a PNG that is written, nil
	// for the whole.
	crop *cropBox
	// comment is --comment's prefix, which begins each line of text,
	// "" for none.
	comment string
	// grey is --grey: a PNG in greys beside the one drawn.
	grey bool
	// frames is --frames: so many of a GIF's frames in a PNG beside it.
	frames int
	// dpi is --dpi, written in a PNG, and paper -w's and -h's lengths on
	// paper as asked, an SVG's width and height (pngDPI, svgOnPaper).
	dpi   int
	paper [2]string
	// shrunk is the share of its own size --page prints a diagram at, 0
	// without one (onPage).
	shrunk float64
}

// destinationOf is where the image of the option or the diagram in input
// goes, given -o, the format's options and --json, or what is wrong with
// how they, or a chart's options for a diagram, were given.
func destinationOf(input string, b batch, chart *chartOptions, asJSON bool) (destination, string) {
	diagram := b.isDiagram(input)
	asked, flag, bad := b.format()
	switch {
	case bad != "":
		return destination{}, bad
	case diagram && asked == "ansi":
		return destination{}, fmt.Sprintf("--ansi draws a chart as text in colour, and %s is a diagram, whose text has none: give --txt", shownInput(input))
	case diagram && api.IsAnimated(asked):
		return destination{}, fmt.Sprintf("%s plays a chart's entry, and %s is a diagram, which has none: draw it as a PNG or an SVG", flag, shownInput(input))
	case diagram && len(b.narrowSets) > 0:
		return destination{}, fmt.Sprintf("--narrow-set puts a key into a chart's option, and %s is a diagram, whose source is its own", shownInput(input))
	case diagram:
		if bad := chartOnlyOptions(input, chart); bad != "" {
			return destination{}, bad
		}
	}
	out, format, noun := b.out, asked, "option"
	if format == "" {
		format = "png"
	}
	if diagram {
		noun = "diagram"
	}
	switch {
	case out == "-" && asJSON && !api.IsText(format):
		return destination{}, "--json and `-o -` both want stdout: write the image to a file, or leave out --json"
	case out == "-":
		return b.checked(destination{path: "-", format: format, diagram: diagram, crop: b.crop.box}, chart, input)
	case out == "" && input == "-":
		return destination{}, aNoun(noun) + " read from stdin needs `-o FILE`, or `-o -` for the image on stdout"
	case out == "":
		base := filepath.Base(input)
		stem := strings.TrimSuffix(base, filepath.Ext(base))
		if stem == "" {
			stem = base
		}
		out = stem + "." + format
	}
	named := strings.TrimPrefix(strings.ToLower(filepath.Ext(out)), ".")
	switch {
	case named == "ansi" && diagram:
		return destination{}, fmt.Sprintf("`-o %s`: .ansi is a chart's text in colour, and a diagram's text has none: name the file .txt", out)
	case api.IsAnimated(named) && diagram:
		return destination{}, fmt.Sprintf("`-o %s`: .%s plays a chart's entry, and a diagram has none: name the file .png or .svg", out, named)
	case !slices.Contains(drawnFormats, named):
		also := ", a chart's entry played as .gif or .apng, and as text .txt and .ansi in colour"
		if diagram {
			also = ", and as text .txt"
		}
		return destination{}, fmt.Sprintf("`-o %s`: the file's extension is the format, and chartshot draws .png and .svg%s", out, also)
	case asked == "apng" && named == "png":
		// An animated PNG is a PNG, named so: a viewer that plays none
		// shows its first frame.
		named = asked
	case asked != "" && asked != named:
		return destination{}, fmt.Sprintf("%s asks for %s, and `-o %s` names %s: leave out %s, or name the file .%s",
			flag, aFormat(asked), out, aFormat(named), flag, asked)
	}
	if input != "-" && sameFile(input, out) {
		return destination{}, fmt.Sprintf("the image would be written over the %s in %s: name another file with -o", noun, input)
	}
	return b.checked(destination{path: out, format: named, diagram: diagram, crop: b.crop.box}, chart, input)
}

// aNoun is "an option" or "a diagram".
func aNoun(noun string) string {
	if noun == "option" {
		return "an option"
	}
	return "a " + noun
}

// drawnFormats are the formats an image's file may be named for: its
// extension, as -o gives it.
var drawnFormats = []string{"png", "svg", "gif", "apng", "txt", "ansi"}

// checked is d, or what is wrong with the text form's options given for
// its drawing (textMistake), with --shape for it (imageMistake), or with
// an animation's (animationMistake).
func (b batch) checked(d destination, chart *chartOptions, input string) (destination, string) {
	if bad := cmp.Or(chart.textMistake(d.format, d.diagram, input), b.imageMistake(input, d.format, chart.width.v), chart.animationMistake(d.format, d.diagram, input, "draw a .gif or an .apng")); bad != "" {
		return destination{}, bad
	}
	switch {
	case (b.dark || b.html || b.narrow[0] > 0) && api.IsText(d.format):
		return destination{}, "--dark, --narrow and --html are of images, and " + aFormat(d.format) + " is drawn here"
	case b.comment != "" && d.format != "txt":
		return destination{}, fmt.Sprintf("--comment begins each line of text with PREFIX, for a comment in source code, and %s is drawn here: give --txt", aFormat(d.format))
	case b.grey && d.format != "png":
		return destination{}, fmt.Sprintf("--grey writes a PNG's greys beside it, and %s is drawn here: draw a .png", aFormat(d.format))
	case b.grey && d.path == "-":
		return destination{}, "--grey writes NAME-grey.png beside the image, and `-o -` writes the image to stdout: name a file"
	case framesMistake(b.frames, d.format, d.path) != "":
		return destination{}, framesMistake(b.frames, d.format, d.path)
	case chart.dpi > 0 && d.format != "png":
		return destination{}, fmt.Sprintf("--dpi is how fine a PNG is, and %s is drawn here: an SVG prints sharp at any size, -w 89mm its size on paper", aFormat(d.format))
	}
	d.comment, d.grey, d.frames = b.comment, b.grey, b.frames
	d.dpi, d.paper = chart.dpi, [2]string{chart.width.length, chart.height.length}
	return d, ""
}

// bindPage declares the options of a page's markup: --html's tags,
// --src, --table and its --headings, --narrow's phone-sized twins and
// --classes, and --alt.
func (b *batch) bindPage(fs *flag.FlagSet) {
	fs.BoolVar(&b.html, "html", false, "print each image as an HTML <img> with its width and height; with --dark, a <picture> of the two")
	fs.Var(&b.src, "src", "with --html, where the page finds the images: each tag's src is `DIR` and the image's file name, in place of the path it was written to (--src . for a page in -d's directory, --src /img/charts for a site)")
	fs.BoolVar(&b.table, "table", false, "with --html, the tags in an HTML <table>, a row a name: csv -d's NAME.json and NAME-number.json in one, a sparkline and its number tile")
	fs.Func("headings", "with --table, its headings, one a column after commas, in order: `Service,Last 24h,Requests` for its names, sparklines and tiles", func(s string) error {
		b.headings = splitList(s)
		return nil
	})
	fs.Func("narrow", "draw each FILE again at a phone's `WIDTH`, or WIDTHxHEIGHT, into NAME-narrow (NAME-narrow-dark with --dark); with --html, its <picture> shows it on a screen 480 pixels wide or less", func(s string) error {
		w, h, ok := narrowSize(s)
		if !ok {
			return fmt.Errorf("%q is a width in pixels, 360, or a width and height, 360x640", s)
		}
		b.narrow = [2]int{w, h}
		return nil
	})
	fs.Var(&b.narrowSetsGiven, "narrow-set", "with --narrow, set one key of its drawing's option alone, `PATH=VALUE` as --set takes: a phone's shorter title, title.text=Sales, or fewer labels; --narrow-set again for more")
	fs.Func("classes", "with --dark and --html, the class of each of the two images, `LIGHT,DARK`, both written in place of a <picture>: for a page whose own class picks its theme (light-only,dark-only, its CSS hiding one)", func(s string) error {
		b.classes = splitList(s)
		return nil
	})
	fs.StringVar(&b.alt, "alt", "", "with --html, the image's alternative `text`; else the option's aria description (csv writes one of each chart, its numbers said), or its title, or a diagram's title (accTitle: in its source sets one) or its kind, each with the server's words for what it draws")
}

// narrowSize is --narrow's WIDTH or WIDTHxHEIGHT, each a whole number
// of pixels over 0, and whether it is one; the height 0 where not given.
func narrowSize(s string) (width, height int, ok bool) {
	ws, hs, both := strings.Cut(strings.ToLower(strings.TrimSpace(s)), "x")
	w, err := strconv.Atoi(ws)
	if err != nil || w <= 0 {
		return 0, 0, false
	}
	if !both {
		return w, 0, true
	}
	h, err := strconv.Atoi(hs)
	return w, h, err == nil && h > 0
}

// commentFlag is --comment's help, render's and csv's.
const commentFlag = "with --txt, begin each line with `PREFIX` and a space, for a comment in source code: //, # or ' *'; an empty line is PREFIX alone, and no line ends in spaces"

// commented is text with each line begun with prefix and a space, an
// empty one prefix alone, and none ending in spaces: a chart or a
// diagram as text, to paste into a comment in source code (t296).
func commented(text, prefix string) string {
	var b strings.Builder
	for line := range strings.Lines(text) {
		line = strings.TrimRight(strings.TrimSuffix(line, "\n"), " ")
		if line == "" {
			b.WriteString(strings.TrimRight(prefix, " ") + "\n")
			continue
		}
		b.WriteString(prefix + " " + line + "\n")
	}
	return b.String()
}

// sameFile reports whether two paths are one file that exists.
func sameFile(a, b string) bool {
	ai, err := os.Stat(a)
	if err != nil {
		return false
	}
	bi, err := os.Stat(b)
	return err == nil && os.SameFile(ai, bi)
}

// openDestination opens the file an image is to be written to, nil for
// stdout. It is opened before the server is asked, so an output that
// cannot be written costs no chart of the day's; the caller discards it.
func openDestination(dest destination) (*pending, *report.Report) {
	if dest.path == "-" {
		return nil, nil
	}
	file, err := create(dest.path)
	if err != nil {
		rep := unwritable(dest.path, err)
		return nil, &rep
	}
	return file, nil
}

// render asks the server to draw r and writes the image to dest.
func render(ctx context.Context, inv *Invocation, c *api.Client, r api.Request, dest destination, j judging) report.Report {
	file, bad := openDestination(dest)
	if bad != nil {
		return *bad
	}
	if file != nil {
		defer file.discard()
	}
	a, err := c.Render(ctx, r)
	if err != nil {
		return animatedFailure(failure(err, c.BaseURL), r.Format)
	}
	want := dest.format
	switch {
	case api.IsText(want):
		// Text in colour is plain text's media type, the escapes in it.
		want = "txt"
	case want == "apng":
		// An animated PNG is a PNG's media type, its frames in it.
		want = "png"
	}
	if a.Format() != want {
		return failure(&api.TransportError{Status: 200, Detail: fmt.Sprintf(
			"asked for %s, and the server's answer is %s", formatName(dest.format), formatName(a.Format()))}, c.BaseURL)
	}
	d := drawing{
		bytes:       a.Bytes(),
		width:       a.Width,
		height:      a.Height,
		pixelRatio:  a.PixelRatio,
		columns:     a.Columns,
		rows:        a.Rows,
		warnings:    warningsOf(a.Warnings),
		renderMs:    a.RenderMs,
		noun:        "option",
		hint:        chartHint(warningsOf(a.Warnings), r.Option) + keysHint(warningsOf(a.Warnings), r.Option),
		checked:     coloursChecked(r.CheckColors, warningsOf(a.Warnings)),
		description: a.Description,
		label:       altText("", r.Option, a.Description),
	}
	if api.IsText(dest.format) {
		d.text = a.Text
	}
	return d.write(inv, dest, file, j)
}

// animatedFailure is rep, a request's failure, with an animation's own
// hint where it was too large: a frame is held to a quarter of a
// still's pixels, which the server's detail names, so a still at the
// size asked may draw, and --dpi and an SVG for print, a still's hint,
// are no help to it.
func animatedFailure(rep report.Report, format string) report.Report {
	if rep.Error != nil && rep.Error.Code == "canvas_too_large" && api.IsAnimated(format) {
		rep.Error.Hint = "draw it smaller (-w and -h) or at a lower --dpr, or as a still PNG or SVG"
	}
	return rep
}

// drawing is what the server drew, a chart or a diagram, with what it
// found on the way.
type drawing struct {
	bytes         []byte
	width, height int
	pixelRatio    float64
	// columns and rows are a chart's size as text.
	columns, rows int
	warnings      []report.Warning
	renderMs      int64
	// text is a chart or a diagram drawn as text, which --json carries in
	// its object when it would have gone to stdout.
	text string
	// noun is what the warnings point into, "option" or "diagram", and
	// hint the line that follows them.
	noun, hint string
	// checked says the colours were checked and none found wanting
	// (coloursChecked), "" where it does not apply.
	checked string
	// smallestText is the size a diagram's smallest text shows at, in
	// CSS pixels, or nil.
	smallestText *float64
	// printed is the size a diagram given a page prints at, or nil.
	printed *report.Printed
	// description is the server's words for what was drawn, or "".
	description string
	// label is an SVG's name for a page, its title (svgForPage): the
	// option's aria description, or its title, or a diagram's, each with
	// the server's words, as --html's alt is.
	label string
}

// write puts the drawing in its destination, file or stdout, and is the
// report of it; under strict, a warning writes nothing.
func (d drawing) write(inv *Invocation, dest destination, file *pending, j judging) report.Report {
	// What --accept takes is reported and not counted (t298).
	counted := j.accept.weigh(d.warnings)
	if j.strict && counted > 0 {
		return report.Report{
			Exit:     exitcode.StrictRefusal,
			Warnings: d.warnings,
			RenderMs: &d.renderMs,
			Error: &report.Error{
				Code:   report.CodeStrictRefusal,
				Title:  "Warnings under --strict",
				Detail: fmt.Sprintf("the server found %s, so nothing was written", count(counted, "warning")),
				Hint:   "fix the " + d.noun + " where each warning points, or leave out --strict to write the image with them",
			},
		}
	}

	if dest.comment != "" {
		d.text = commented(d.text, dest.comment)
		d.bytes = []byte(d.text)
	}
	if dest.crop != nil && dest.format == "png" {
		var bad string
		if d.bytes, d.width, d.height, bad = cropped(d.bytes, *dest.crop, d.pixelRatio); bad != "" {
			return usage(inv.Command.Name, bad)
		}
	}
	switch dpi := dest.pngDPI(d.pixelRatio); {
	case dest.format == "png" && dpi > 0:
		d.bytes = withDPI(d.bytes, dpi)
	case dest.format == "svg":
		d.bytes = svgOnPaper(d.bytes, dest.paper, d.width, d.height)
		d.bytes = svgForPage(d.bytes, svgIDPrefix(dest.path, d.bytes), d.label)
	}
	rep := report.Report{
		Exit:     exitcode.OK,
		Warnings: d.warnings,
		RenderMs: &d.renderMs,
	}
	if counted > 0 {
		// The server draws an option with a warning of severity "error"
		// too, and the image is written, so it is 4 as any warning is: 0
		// and 4 always mean an image was written.
		rep.Exit = exitcode.Warnings
		rep.Aside = d.hint
	}
	rep.Aside += d.checked
	output := report.Output{
		Path:         dest.path,
		Format:       dest.format,
		Bytes:        int64(len(d.bytes)),
		Width:        d.width,
		Height:       d.height,
		PixelRatio:   d.pixelRatio,
		Columns:      d.columns,
		Rows:         d.rows,
		SmallestText: d.smallestText,
		Printed:      d.printed,
		Description:  d.description,
	}
	switch {
	case file == nil && inv.JSON && d.noun == "diagram":
		// Only text comes here (destinationOf): stdout is the object's,
		// which carries the text and names no file.
		rep.Diagram = d.text
	case file == nil && inv.JSON:
		rep.Chart = d.text
	case file == nil:
		if _, err := inv.Stdout.Write(d.bytes); err != nil {
			return unwritable("stdout", err)
		}
		rep.Outputs = []report.Output{output}
	default:
		if err := file.commit(d.bytes); err != nil {
			return unwritable(dest.path, err)
		}
		rep.Outputs = []report.Output{output}
		rep.Text = dest.path + "\n"
		if dest.grey {
			return writeGrey(rep, dest, d.bytes, output)
		}
		if dest.frames > 0 {
			return writeFrames(rep, dest, d.bytes, output)
		}
	}
	return rep
}

// warningsOf is the server's warnings as the report carries them.
func warningsOf(ws []api.Warning) []report.Warning {
	out := make([]report.Warning, len(ws))
	for i, w := range ws {
		out[i] = report.Warning{Severity: w.Severity, Path: w.Path, Series: w.Series, Message: w.Message, Code: w.Code}
	}
	return out
}

// count is "1 warning" or "2 warnings".
func count(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	return strconv.Itoa(n) + " " + noun + "s"
}

// besideFailed is rep, of an image written, with why the file that goes
// beside it (--grey's, --frames') was not: the image is there, and what
// the server said of it holds, where --json had no output and no warning
// (t582).
func besideFailed(rep report.Report, e *report.Error) report.Report {
	rep.Exit, rep.Error = exitcode.File, e
	return rep
}

func unwritable(path string, err error) report.Report {
	return report.Report{Exit: exitcode.File, Error: &report.Error{
		Code:   report.CodeUnwritableOutput,
		Title:  "The image could not be written",
		Detail: fmt.Sprintf("%s could not be written: %s", path, pathReason(err)),
	}}
}

// pending is an image file being written: a temporary file beside its
// target, renamed onto the target once it is whole. A failure part way, an
// interrupt or a refusal leaves the target as it was. A target that is
// not a file (/dev/null, /dev/stdout, a pipe) is written as it is:
// direct.
type pending struct {
	f      *os.File
	target string
	done   bool
	direct bool
}

// create opens the temporary file for target, in its directory, so the
// rename at the end never crosses a file system. It is made as any new
// file is, so the image ends with the permissions the umask gives.
//
// A device or a pipe has no directory to put one in that it can be
// renamed from: -o /dev/stdout and -o /dev/null were "permission
// denied", from the temporary file in /dev (t237). It is opened and
// written in place.
//
// A directory is refused here, before a render is spent on it, and a
// link's target is what is written: the rename put a file in the link's
// place, and left what it led to as it was (t582).
func create(target string) (*pending, error) {
	if real, err := filepath.EvalSymlinks(target); err == nil {
		target = real
	}
	info, err := os.Stat(target)
	switch {
	case err != nil:
	case info.IsDir():
		return nil, errors.New("it is a directory")
	case !info.Mode().IsRegular():
		f, err := os.OpenFile(target, os.O_WRONLY, 0)
		if err != nil {
			return nil, err
		}
		return &pending{f: f, target: target, direct: true}, nil
	}
	dir, base := filepath.Split(target)
	for range 10 {
		name := filepath.Join(dir, "."+base+"."+strconv.FormatUint(rand.Uint64(), 36)+".tmp")
		f, err := os.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o666)
		if errors.Is(err, fs.ErrNotExist) && dir != "" {
			// -o charts/today/a.png, where charts/today is not yet: made,
			// as -d makes its directory (t237).
			if os.MkdirAll(dir, 0o777) == nil {
				f, err = os.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o666)
			}
		}
		if errors.Is(err, fs.ErrExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		return &pending{f: f, target: target}, nil
	}
	return nil, errors.New("no free name for a temporary file beside it")
}

// commit writes the image and puts it in place of the target.
func (p *pending) commit(image []byte) error {
	_, err := p.f.Write(image)
	if p.direct {
		if cerr := p.f.Close(); err == nil {
			err = cerr
		}
		p.done = err == nil
		return err
	}
	if err == nil {
		// On disk before the rename, so a crash after it cannot leave an
		// empty file where the old image was.
		err = p.f.Sync()
	}
	if cerr := p.f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(p.f.Name(), p.target)
	}
	if err != nil {
		_ = os.Remove(p.f.Name())
		return err
	}
	p.done = true
	return nil
}

// discard removes the temporary file, unless it was put in place.
func (p *pending) discard() {
	if p.done {
		return
	}
	_ = p.f.Close()
	if !p.direct {
		_ = os.Remove(p.f.Name())
	}
}
