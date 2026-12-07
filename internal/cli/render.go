package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/kmoneil/chartshot-cli/internal/api"
	"github.com/kmoneil/chartshot-cli/internal/exitcode"
	"github.com/kmoneil/chartshot-cli/internal/report"
)

var renderCommand = Command{
	Name:    "render",
	Summary: "draw a chart: its option in, a PNG or SVG file out",
	Args:    "FILE...",
	Help: "Sends the chart's option, the JSON in FILE, to the server and writes the\n" +
		"image it draws. FILE - reads the option from stdin.\n" +
		"\n" +
		"The image goes to -o's file, whose extension, .png or .svg, is its format,\n" +
		"or with -o - to stdout as bytes. With no -o, option.json is drawn to\n" +
		"option.png in the working directory, or option.svg with --svg; an option\n" +
		"from stdin needs -o. stdout is the path written, one line.\n" +
		"\n" +
		"Each warning the server finds is a line on stderr,\n" +
		"`severity path: message`, and the image is still written: exit 4. With\n" +
		"--strict a warning writes nothing: exit 5. The file is written whole or\n" +
		"not at all, so a failure never leaves half an image or replaces a good one.\n" +
		"\n" +
		"Several FILEs are drawn one after another, each named as its input, into\n" +
		"-d's directory (made if it is not there) or the working directory. They are\n" +
		"paced to the plan's limit, and to what the server says is left of it, so the\n" +
		"server need not refuse one for coming too fast (one at most when another run\n" +
		"has just spent it). One that fails does not stop the rest, unless\n" +
		"--fail-fast; a failure every other would meet too (the day's charts spent,\n" +
		"the server out of reach) does, and the rest are listed as not asked for.\n" +
		"--changed skips an input whose image is newer than it. --sheet also writes\n" +
		"index.html in -d's directory, its path stdout's last line: every image on\n" +
		"one page, with its input and its warnings, to look at them as a set (a\n" +
		"transparent one on a light and a dark ground). Each warning names\n" +
		"its input; the exit is the worst failure, else 4 if any had warnings, so 0\n" +
		"and 4 still mean every image was written. With --json, inputs has a row for\n" +
		"each.\n" +
		"\n" +
		"-h is the height here, so this help is --help, or `chartshot help render`.",
	Bind: bindRender,
}

func bindRender(fs *flag.FlagSet) Run {
	out := fs.String("o", "", "write the image to `file`, .png or .svg, or - for stdout")
	svg := fs.Bool("svg", false, "draw an SVG, not a PNG")
	strict := fs.Bool("strict", false, "write nothing, and exit 5, when the server finds a warning")
	var b batch
	fs.StringVar(&b.dir, "d", "", "draw each FILE into `dir`, named as its input")
	fs.IntVar(&b.jobs, "jobs", 1, "draw `n` at once, 1 or 2: the server draws two at once")
	fs.BoolVar(&b.failFast, "fail-fast", false, "of several FILEs, stop at the first that is not drawn")
	fs.BoolVar(&b.changed, "changed", false, "skip a FILE whose image is newer than it")
	fs.BoolVar(&b.sheet, "sheet", false, "also write index.html in -d's directory: every image, its input and its warnings, on one page")
	chart := bindChart(fs)
	chart.bindCheckColors(fs)
	net := bindNet(fs)
	return func(ctx context.Context, inv *Invocation) report.Report {
		if len(inv.Args) == 0 {
			return inv.usagef("needs the option to draw: a file, or - for stdin")
		}
		if b.jobs < 1 || b.jobs > maxJobs {
			return inv.usagef("--jobs is 1 or %d, and was given %d: the server draws two at once", maxJobs, b.jobs)
		}
		if len(inv.Args) > 1 || b.dir != "" || b.changed || b.sheet {
			b.strict = *strict
			return renderSeveral(ctx, inv, net, chart, *out, *svg, b)
		}
		input := inv.Args[0]
		dest, bad := destinationOf(input, *out, *svg, inv.JSON)
		if bad != "" {
			return inv.usagef("%s", bad)
		}
		c, rep := net.client(inv)
		if rep != nil {
			return *rep
		}
		option, rep := readOption(ctx, inv, input)
		if rep != nil {
			return *rep
		}
		return render(ctx, inv, c, chart.request(option, dest.format), dest, *strict)
	}
}

// destination is where an image goes, and in which format.
type destination struct {
	// path is the file, or "-" for stdout.
	path string
	// format is "png" or "svg".
	format string
}

// destinationOf is where the image of the option in input goes, given -o,
// --svg and --json, or what is wrong with how they were given.
func destinationOf(input, out string, svg, asJSON bool) (destination, string) {
	format := "png"
	if svg {
		format = "svg"
	}
	switch {
	case out == "-" && asJSON:
		return destination{}, "--json and `-o -` both want stdout: write the image to a file, or leave out --json"
	case out == "-":
		return destination{"-", format}, ""
	case out == "" && input == "-":
		return destination{}, "an option read from stdin needs `-o FILE`, or `-o -` for the image on stdout"
	case out == "":
		base := filepath.Base(input)
		stem := strings.TrimSuffix(base, filepath.Ext(base))
		if stem == "" {
			stem = base
		}
		out = stem + "." + format
	}
	switch strings.ToLower(filepath.Ext(out)) {
	case ".png":
		if svg {
			return destination{}, fmt.Sprintf("--svg asks for an SVG, and `-o %s` names a PNG: leave out --svg, or name the file .svg", out)
		}
		format = "png"
	case ".svg":
		format = "svg"
	default:
		return destination{}, fmt.Sprintf("`-o %s`: the file's extension is the format, and chartshot draws .png and .svg", out)
	}
	if input != "-" && sameFile(input, out) {
		return destination{}, fmt.Sprintf("the image would be written over the option in %s: name another file with -o", input)
	}
	return destination{out, format}, ""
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

// render asks the server to draw r and writes the image to dest.
func render(ctx context.Context, inv *Invocation, c *api.Client, r api.Request, dest destination, strict bool) report.Report {
	// The file is opened before the server is asked, so an output that
	// cannot be written costs no chart of the day's.
	var file *pending
	if dest.path != "-" {
		var err error
		if file, err = create(dest.path); err != nil {
			return unwritable(dest.path, err)
		}
		defer file.discard()
	}

	a, err := c.Render(ctx, r)
	if err != nil {
		return failure(err, c.BaseURL)
	}
	if a.Format() != dest.format {
		return failure(&api.TransportError{Status: 200, Detail: fmt.Sprintf(
			"asked for %s, and the server's answer is %s", strings.ToUpper(dest.format), strings.ToUpper(a.Format()))}, c.BaseURL)
	}
	warnings := warningsOf(a.Warnings)
	if strict && len(warnings) > 0 {
		return report.Report{
			Exit:     exitcode.StrictRefusal,
			Warnings: warnings,
			RenderMs: &a.RenderMs,
			Error: &report.Error{
				Code:   report.CodeStrictRefusal,
				Title:  "Warnings under --strict",
				Detail: fmt.Sprintf("the server found %s, so nothing was written", count(len(warnings), "warning")),
				Hint:   "fix the option where each warning points, or leave out --strict to write the image with them",
			},
		}
	}

	rep := report.Report{
		Exit: exitcode.OK,
		Outputs: []report.Output{{
			Path:       dest.path,
			Format:     dest.format,
			Bytes:      int64(len(a.Image)),
			Width:      a.Width,
			Height:     a.Height,
			PixelRatio: a.PixelRatio,
		}},
		Warnings: warnings,
		RenderMs: &a.RenderMs,
	}
	if len(warnings) > 0 {
		// The server draws an option with a warning of severity "error"
		// too, and the image is written, so it is 4 as any warning is: 0
		// and 4 always mean an image was written.
		rep.Exit = exitcode.Warnings
		rep.Aside = warningsHint
	}
	if file == nil {
		if _, err := inv.Stdout.Write(a.Image); err != nil {
			return unwritable("stdout", err)
		}
		return rep
	}
	if err := file.commit(a.Image); err != nil {
		return unwritable(dest.path, err)
	}
	rep.Text = dest.path + "\n"
	return rep
}

// warningsOf is the server's warnings as the report carries them.
func warningsOf(ws []api.Warning) []report.Warning {
	out := make([]report.Warning, len(ws))
	for i, w := range ws {
		out[i] = report.Warning{Severity: w.Severity, Path: w.Path, Message: w.Message}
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

func unwritable(path string, err error) report.Report {
	return report.Report{Exit: exitcode.File, Error: &report.Error{
		Code:   report.CodeUnwritableOutput,
		Title:  "The image could not be written",
		Detail: fmt.Sprintf("%s could not be written: %s", path, pathReason(err)),
	}}
}

// pending is an image file being written: a temporary file beside its
// target, renamed onto the target once it is whole. A failure part way, an
// interrupt or a refusal leaves the target as it was.
type pending struct {
	f      *os.File
	target string
	done   bool
}

// create opens the temporary file for target, in its directory, so the
// rename at the end never crosses a file system. It is made as any new
// file is, so the image ends with the permissions the umask gives.
func create(target string) (*pending, error) {
	dir, base := filepath.Split(target)
	for range 10 {
		name := filepath.Join(dir, "."+base+"."+strconv.FormatUint(rand.Uint64(), 36)+".tmp")
		f, err := os.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o666)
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
	_ = os.Remove(p.f.Name())
}
