package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"math"
	"os"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/kmoneil/chartshot-cli/internal/api"
	"github.com/kmoneil/chartshot-cli/internal/exitcode"
	"github.com/kmoneil/chartshot-cli/internal/report"
)

// maxOption is the most of an option read. It is not a plan's limit,
// which is the server's to say: it is far past the largest any plan takes,
// and is here so that a wrong file or an endless stdin is not read into
// memory to the end.
const maxOption = 64 << 20

// chartOptions are the options of every command that sends the server a
// chart: its size, its pixel ratio, its theme and its background. Each is
// sent only when it was given, so what was not given is the server's
// default and not a copy of it kept here.
type chartOptions struct {
	width, height optInt
	dpr           optFloat
	// dpi is --dpi, render's and csv's drawing's: the dots to the inch
	// written in the PNG, its ratio in dpr; 0 for none.
	dpi       int
	theme, bg string
	// locale is the language a chart's axis numbers and month names are
	// written in.
	locale string
	// timeZone is the clock a time axis puts its ticks on and labels in,
	// and reads a date written with no zone on: --tz (t323).
	timeZone string
	// checkColors is render's and validate's (bindCheckColors), and csv's
	// and panels' where they draw (bindCSVDraw): a link has no reader of
	// its warnings.
	checkColors bool
	// cols, rows and ascii are a drawing's as text (bindText): its width
	// in columns, a chart's height in rows, and plain ASCII alone.
	cols, rows optInt
	ascii      bool
	// plays is --plays, how many times an animation plays (bindPlays).
	plays optInt
	// style is --style's file, an option laid under each chart's.
	style string
	// sets is --set's, each a key put into the option (parseSets).
	sets setFlag
}

// bindText declares the text form's options, a chart's and a diagram's:
// render's, validate's and url's.
func (o *chartOptions) bindText(fs *flag.FlagSet) {
	fs.Var(&o.cols, "cols", "as text: the width in `columns`; the server's default when not given (80)")
	fs.Var(&o.rows, "rows", "a chart as text: the height in `rows`; when not given, as many as keep the aspect of -w by -h")
	fs.BoolVar(&o.ascii, "ascii", false, "as text (--txt): plain ASCII in place of shading, braille and box-drawing characters")
}

// textMistake is what is wrong with the text form's options given for a
// drawing in format, of a diagram or a chart, or "".
func (o *chartOptions) textMistake(format string, diagram bool, input string) string {
	switch {
	case !api.IsText(format) && (o.cols.v != nil || o.rows.v != nil || o.ascii):
		return "--cols, --rows and --ascii are of a drawing as text: give --txt or --ansi, or name the file .txt"
	case diagram && o.rows.v != nil:
		return fmt.Sprintf("--rows is a chart's height as text, and %s is a diagram, whose height follows its columns", shownInput(input))
	case format == "ansi" && o.ascii:
		return "--ascii is plain text's, and --ansi draws in colour: give --txt with --ascii"
	}
	return ""
}

// maxPlays is the most times the server plays an animation before it
// stops on the finished chart (chartshot/t184); 0 plays it forever.
const maxPlays = 100

// bindPlays declares --plays, for the commands that draw or link to an
// animation: render's, url's, and csv's and panels' drawing.
func (o *chartOptions) bindPlays(fs *flag.FlagSet) {
	fs.Func("plays", "an animation (--gif, --apng): how many `times` it plays, 1 to 100, before it stops on the finished chart; 0, the default, plays it forever", func(s string) error {
		n, err := strconv.Atoi(strings.TrimSpace(s))
		if err != nil || n < 0 || n > maxPlays {
			return fmt.Errorf("want a whole number from 1 to %d, or 0 to play it forever", maxPlays)
		}
		o.plays.v = &n
		return nil
	})
}

// animationMistake is what is wrong with an animation's options given
// for a drawing in format, of a diagram or a chart, or "": --plays is a
// chart's animation's, and --dpi a PNG's on paper, where an animation
// plays on a screen. remedy is how the command asks for one: "give --gif
// or --apng".
func (o *chartOptions) animationMistake(format string, diagram bool, input, remedy string) string {
	switch {
	case o.plays.v != nil && diagram:
		return fmt.Sprintf("--plays is how many times a chart's entry plays, and %s is a diagram, which has none", shownInput(input))
	case o.plays.v != nil && !api.IsAnimated(format):
		return fmt.Sprintf("--plays is how many times an animation plays, and %s is drawn here: %s", aFormat(format), remedy)
	case o.dpi > 0 && api.IsAnimated(format):
		return fmt.Sprintf("--dpi is how fine a PNG prints, and %s plays on a screen: --dpr 2 makes it sharp on a high-density one", aFormat(format))
	}
	return ""
}

// bindChart declares them on a command's options.
func bindChart(fs *flag.FlagSet) *chartOptions {
	o := &chartOptions{}
	sizeFlags(fs, &o.width, &o.height, "; the server's default when not given", "")
	fs.Var(&o.dpr, "dpr", "the pixel `ratio`, 1 to 8: 2 for a PNG that is sharp on a high-density screen")
	fs.StringVar(&o.theme, "theme", "", "the `name` of a theme, such as dark; the server's default when not given")
	fs.Var(localeFlag{&o.locale}, "locale", "the `language` a chart's axis numbers and month names are written in: de for 80.000, fr, es, pt-br, ja, zh; en when not given")
	fs.StringVar(&o.timeZone, "tz", "", "the clock a time axis is labelled on, `ZONE`: Europe/Berlin, America/New_York, UTC or +02:00; a time with its zone (Z, +02:00) is drawn at its instant, one without read on this clock; UTC when not given")
	fs.StringVar(&o.bg, "bg", "", "the background `colour` where the option sets none: a CSS colour, or transparent; it wins over a theme's ground, and under --dark is the light image's, transparent the dark one's too")
	bindSecondNames(fs)
	return o
}

// bindStyle declares --style, for the commands that read a chart's
// file: render, validate and url. A tool has no file to name.
func (o *chartOptions) bindStyle(fs *flag.FlagSet) {
	fs.StringVar(&o.style, "style", "", "lay the option in `FILE`, or a part of one, under each chart's: a set's colours, text sizes, grid and title placement in one file; a key the chart sets is the chart's, and stderr names each that differs")
	fs.Var(&o.sets, "set", setHelp)
}

// checkColorsHelp is --check-colors' line in the help, and the MCP tools'
// checkColors says the same.
const checkColorsHelp = "warn also of text under WCAG AA contrast (4.5:1) and of series colours that look alike, plainly or to a colour-blind reader, and of a grid line through a label; without it only text under 3:1 is warned of"

// bindCheckColors declares --check-colors, for the commands whose
// warnings someone reads: render and validate. csv and panels declare
// it with their drawing's options, and refuse it where they write the
// option alone.
func (o *chartOptions) bindCheckColors(fs *flag.FlagSet) {
	fs.BoolVar(&o.checkColors, "check-colors", false, checkColorsHelp)
}

// secondNames are options' long names beside their short ones: --width
// is -w, as the API and the MCP tools name it, and an agent's first guess
// (t71). Each is the same option, listed once in the help.
var secondNames = map[string]string{"width": "w", "height": "h", "pixel-ratio": "dpr"}

// bindSecondNames declares, for each option of fs that has a second
// name, that name too, setting the same value.
func bindSecondNames(fs *flag.FlagSet) {
	for long, short := range secondNames {
		if f := fs.Lookup(short); f != nil {
			fs.Var(f.Value, long, f.Usage)
		}
	}
}

// request is the chart to send: option, the JSON as read, and format,
// "png", "svg", "gif", "apng", "txt", "ansi" or "" for none. The text
// form's options go with text alone, and ASCII with "txt" alone: a
// body's ascii is not a reason to refuse --ansi. plays goes with an
// animation alone, as the server hashes it into no other's ETag.
func (o *chartOptions) request(option []byte, format string) api.Request {
	r := api.Request{
		Option:      option,
		Width:       o.width.v,
		Height:      o.height.v,
		PixelRatio:  o.dpr.v,
		Format:      format,
		Theme:       o.theme,
		Background:  o.bg,
		Locale:      o.locale,
		TimeZone:    o.timeZone,
		CheckColors: o.checkColors,
	}
	if api.IsText(format) {
		r.Columns, r.Rows, r.ASCII = o.cols.v, o.rows.v, o.ascii && format == "txt"
	}
	if api.IsAnimated(format) {
		r.Plays = o.plays.v
	}
	return r
}

// optInt is a whole number that may be left unset; -w's and -h's keep
// the length on paper they were given as (89mm), "" for pixels.
type optInt struct {
	v      *int
	length string
}

func (o *optInt) String() string {
	if o == nil || o.v == nil {
		return ""
	}
	return strconv.Itoa(*o.v)
}

func (o *optInt) Set(s string) error {
	n, err := strconv.Atoi(s)
	if err != nil {
		return errors.New("want a whole number")
	}
	o.v = &n
	return nil
}

// optFloat is a number that may be left unset.
type optFloat struct{ v *float64 }

func (o *optFloat) String() string {
	if o == nil || o.v == nil {
		return ""
	}
	return strconv.FormatFloat(*o.v, 'g', -1, 64)
}

func (o *optFloat) Set(s string) error {
	f, err := strconv.ParseFloat(s, 64)
	// NaN and the infinities parse, and have no place in JSON.
	if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
		return errors.New("want a number, such as 2 or 1.5")
	}
	o.v = &f
	return nil
}

// readOption reads a chart's option from the file name, or from stdin when
// name is "-", and checks that it is JSON, which is all that is checked
// here: the rest is the server's to find. A report is returned in place of
// the option when it cannot be read (exit 2) or is not JSON (exit 3), and
// then nothing has been sent.
func readOption(ctx context.Context, inv *Invocation, name string) ([]byte, *report.Report) {
	data, rep := readInput(ctx, inv, name, "option")
	if rep != nil {
		return nil, rep
	}
	shown := shownInput(name)
	var err error
	// A byte-order mark is not part of the JSON (RFC 8259 lets a reader
	// skip it), and some editors on Windows write one.
	data = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))

	var raw json.RawMessage
	err = json.Unmarshal(data, &raw)
	if err == nil {
		return data, nil
	}
	e := &report.Error{
		Code:  report.CodeInvalidJSON,
		Title: "The option is not JSON",
		Hint:  "nothing was sent to the server",
	}
	var syn *json.SyntaxError
	switch {
	case len(bytes.TrimSpace(data)) == 0:
		e.Detail = shown + " is empty"
	case bytes.HasPrefix(data, []byte("\xff\xfe")) || bytes.HasPrefix(data, []byte("\xfe\xff")):
		e.Detail = shown + " is UTF-16 text"
		e.Hint = "save it as UTF-8; nothing was sent to the server"
	case errors.As(err, &syn):
		line, col := place(data, syn)
		e.Detail = fmt.Sprintf("%s, line %d, column %d: %s", shown, line, col, syn.Error())
	default:
		e.Detail = shown + ": " + err.Error()
	}
	// A diagram given where an option is read: say how one is given,
	// to the commands that draw and check them.
	if cmd := inv.Command; cmd != nil && (cmd.Name == "render" || cmd.Name == "validate") && looksLikeMermaid(data) {
		e.Hint = mermaidHint
	}
	return nil, &report.Report{Exit: exitcode.MalformedInput, Error: e}
}

// readInput reads what a command was given whole, an option or a
// diagram (noun), from the file name, or from stdin when name is "-". A
// report is returned in its place when it cannot be read, or is past
// maxOption.
func readInput(ctx context.Context, inv *Invocation, name, noun string) ([]byte, *report.Report) {
	var (
		data []byte
		err  error
	)
	shown := shownInput(name)
	if name == "-" {
		data, err = readStdin(ctx, inv.Stdin)
	} else {
		data, err = readFile(name)
	}
	switch {
	case errors.Is(err, context.Canceled):
		rep := interrupted("stopped while " + shown + " was read")
		return nil, &rep
	case err != nil:
		return nil, unreadable(noun, fmt.Sprintf("%s could not be read: %s", shown, pathReason(err)))
	case len(data) > maxOption:
		most := "chart's option"
		if noun != "option" {
			most = noun
		}
		return nil, unreadable(noun, fmt.Sprintf("%s is larger than %d MB, far more than any %s", shown, maxOption>>20, most))
	}
	return data, nil
}

// errIsDirectory is reading a directory, said as Unix says it: Windows
// opens one and then calls the read an "Incorrect function".
var errIsDirectory = errors.New("is a directory")

// readFile reads a file whole, or as much as is past maxOption.
// readStdin reads stdin to its end, or to a byte past maxOption, or until
// ctx ends, with ctx's error: a pipe that is never closed held chartshot
// through every interrupt (t94). The read left waiting ends with the
// process.
func readStdin(ctx context.Context, r io.Reader) ([]byte, error) {
	type read struct {
		data []byte
		err  error
	}
	done := make(chan read, 1)
	go func() {
		data, err := io.ReadAll(io.LimitReader(r, maxOption+1))
		done <- read{data, err}
	}()
	select {
	case got := <-done:
		return got.data, got.err
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func readFile(name string) ([]byte, error) {
	f, err := os.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	if st, err := f.Stat(); err == nil && st.IsDir() {
		return nil, errIsDirectory
	}
	return io.ReadAll(io.LimitReader(f, maxOption+1))
}

// unreadable is the report of an input, an option or a diagram (noun),
// that could not be read.
func unreadable(noun, detail string) *report.Report {
	return &report.Report{Exit: exitcode.File, Error: &report.Error{
		Code:   report.CodeUnreadableInput,
		Title:  "The " + noun + " could not be read",
		Detail: detail,
	}}
}

// pathReason is why a file could not be opened, read or written, without
// the path and the operation the error repeats. A missing file and a
// refusal are said in Unix's words on every system, "no such file or
// directory" and "permission denied", so a script or an agent that reads
// them reads one text; the rest are the system's own.
func pathReason(err error) string {
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return "no such file or directory"
	case errors.Is(err, fs.ErrPermission):
		return "permission denied"
	}
	var pe *os.PathError
	var le *os.LinkError
	switch {
	case errors.As(err, &pe):
		return pe.Err.Error()
	case errors.As(err, &le):
		return le.Err.Error()
	}
	return err.Error()
}

// place is where in data a syntax error is, as an editor counts: the line
// from 1, and the character in the line from 1.
//
// The decoder's offset is how many bytes it had read when it stopped. For
// a character it did not expect, that one is the last read, whole or in
// part: Go 1.26 stops after the first byte of one that is not ASCII, and
// 1.27 after its last, so the place is the start of the character that
// ends there. Go 1.27 stops after a bad escape's whole \uXXXX, which it
// quotes, so the place is its backslash. For input that ends too soon,
// the place is the end. Whatever the offset, the place is never inside a
// character.
func place(data []byte, err *json.SyntaxError) (line, col int) {
	return placeAt(data, int(err.Offset), err.Error())
}

// placeAt is place for an offset and the decoder's message, so the tests
// can give it either Go's.
func placeAt(data []byte, at int, msg string) (line, col int) {
	switch {
	case at > len(data) || msg == "unexpected end of JSON input":
		at = len(data)
	case at <= 0:
		at = 0
	default:
		if seq := escapeIn(msg); seq != nil && bytes.HasSuffix(data[:at], seq) {
			at -= len(seq)
		} else {
			_, size := utf8.DecodeLastRune(data[:at])
			at -= size
		}
		at = runeStart(data, at)
	}
	before := data[:at]
	line = 1 + bytes.Count(before, []byte("\n"))
	start := bytes.LastIndexByte(before, '\n') + 1
	return line, 1 + utf8.RuneCount(before[start:])
}

// escapeIn is the escape sequence a Go 1.27 decoder's message quotes,
// "invalid escape sequence `\uZZZZ` in string", or nil.
func escapeIn(msg string) []byte {
	q, ok := strings.CutPrefix(msg, "invalid escape sequence ")
	if !ok {
		return nil
	}
	if q, ok = strings.CutSuffix(q, " in string"); !ok {
		return nil
	}
	if s, err := strconv.Unquote(q); err == nil && s != "" {
		return []byte(s)
	}
	return nil
}

// runeStart is at, or the start of the character at falls inside: a
// decoder's window can end partway through one.
func runeStart(data []byte, at int) int {
	for s := at - 1; s >= 0 && s >= at-3; s-- {
		if utf8.RuneStart(data[s]) {
			if _, size := utf8.DecodeRune(data[s:]); s+size > at {
				return s
			}
			break
		}
	}
	return at
}

// localeFlag is --locale: a language the server writes in (chartLocales),
// as one may write it (DE, pt_BR), or what is wrong with it. Unchecked,
// csv --locale xx wrote a file the server then refused, and a link url
// made with it drew nothing (t349).
type localeFlag struct{ to *string }

func (l localeFlag) String() string {
	if l.to == nil {
		return ""
	}
	return *l.to
}

func (l localeFlag) Set(s string) error {
	v := strings.ReplaceAll(strings.ToLower(strings.TrimSpace(s)), "_", "-")
	if slices.Contains(chartLocales, v) {
		*l.to = v
		return nil
	}
	if lang, _, cut := strings.Cut(v, "-"); cut && slices.Contains(chartLocales, lang) {
		return fmt.Errorf("want the language alone, %s: the server writes %s", lang, listedOr(chartLocales))
	}
	return fmt.Errorf("want a language the server writes: %s", listedOr(chartLocales))
}
