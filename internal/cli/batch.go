package cli

import (
	"cmp"
	"context"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/kmoneil/chartshot-cli/internal/api"
	"github.com/kmoneil/chartshot-cli/internal/cred"
	"github.com/kmoneil/chartshot-cli/internal/exitcode"
	"github.com/kmoneil/chartshot-cli/internal/report"
)

// maxJobs is the most renders asked for at once: the server draws two
// at once a worker, and a third would wait in its queue.
const maxJobs = 2

// batch is render's options, how it draws one input or several.
type batch struct {
	// out is -o's file, "" for one named as its input, "-" for stdout.
	out string
	// svg, png, gif, apng, txt and ansi each ask for a format; none is a
	// PNG, or what -o's file is named.
	svg, png, gif, apng, txt, ansi bool
	// comment is --comment's prefix for each line of text.
	comment string
	// diagramOptions are a diagram's: --mermaid and --shape.
	diagramOptions
	// sameText is --same-text: every diagram at the one scale the widest
	// takes to fit --max-width (sameWidths).
	sameText bool
	// dir is where the images go, "" for the working directory.
	dir      string
	jobs     int
	failFast bool
	// changed skips an input whose image is newer than it.
	changed bool
	strict  bool
	// accept is --accept's, shared by the run's workers (t298).
	accept *accepts
	// dark draws each input a second time under the dark theme, into a
	// file named -dark beside the first, on darkBg when that is given;
	// html prints each image's tag, a <picture> of the two with dark.
	dark   bool
	darkBg string
	// darkSource is --dark-source's file, which --dark's image is drawn
	// from in place of the input, "" for the input itself.
	darkSource string
	html       bool
	alt        string
	// src is where a page finds the images, in place of the path each
	// was written to.
	src srcFlag
	// table lays --html's tags out in a table, a row a name; headings
	// are --headings', its own over its columns, in order.
	table    bool
	headings []string
	// classes is --classes': the class of --dark's image and of the dark
	// one, each tag written with its own in place of a <picture>.
	classes []string
	// narrow is --narrow's size, each input drawn again at it for a
	// phone: its width, and its height or 0 for the file's.
	narrow [2]int
	// sheet writes dir's index.html, a page of every image.
	sheet bool
	// crop is --crop's region of the one image drawn.
	crop cropFlag
	// grey is --grey: each PNG in greys too, beside it.
	grey bool
	// frames is --frames: so many of each GIF's frames in a PNG beside
	// it, 0 for none.
	frames int
	// sets is --set's settings, put into each chart's option;
	// narrowSets --narrow-set's, put into --narrow's drawing alone, after
	// them (t374), with narrowSetsGiven as they were given.
	sets, narrowSets []setting
	narrowSetsGiven  setFlag
	// style is --style's file as read, laid under each chart, or nil.
	style *overlay
}

// job is one input of a render of several, and where its image goes.
type job struct {
	input string
	dest  destination
	// dark is --dark's second drawing of the input; narrow --narrow's,
	// at its width, which with dark is the fourth. Each follows its
	// input's first drawing: the first, dark, narrow, narrow and dark.
	dark, narrow bool
	// made is the option csv or panels made, drawn in place of a file's
	// (csvDraw.pair), or nil.
	made []byte
}

// twin is the image file of --dark's or --narrow's drawing, which its
// row names beside the input on stderr; "" for the input's first.
func (j job) twin() string {
	if j.dark || j.narrow {
		return j.dest.path
	}
	return ""
}

// planJobs is where each input's image goes, or what is wrong with how
// they were asked for. Nothing is read or sent before it says yes, so
// two inputs that would be drawn to one file cost nothing.
func planJobs(inputs []string, b batch, chart *chartOptions, asJSON bool) ([]job, string) {
	out, dir, changed := b.out, b.dir, b.changed
	switch {
	case out != "" && len(inputs) > 1:
		return nil, fmt.Sprintf("-o names the file of one input, and %d were given: draw several into a directory with -d DIR", len(inputs))
	case out != "" && dir != "":
		return nil, "-o and -d both say where the image goes: give one"
	case out == "-" && changed:
		return nil, "--changed compares an image file's time with its input's, and `-o -` writes no file"
	}
	jobs := make([]job, 0, len(inputs))
	seen := map[string]string{}
	for _, in := range inputs {
		switch {
		case in == "-" && len(inputs) > 1:
			return nil, "stdin (-) is an input alone: draw it on its own, with -o"
		case in == "-" && changed:
			return nil, "--changed compares a file's time with its image's, and stdin has none"
		}
		d, bad := destinationOf(in, b, chart, asJSON)
		if bad != "" {
			return nil, bad
		}
		if api.IsText(d.format) && b.sheet {
			return nil, fmt.Sprintf("--sheet is a page of images, and %s would be drawn as text: draw the text in a run of its own", in)
		}
		if dir != "" {
			d.path = filepath.Join(dir, filepath.Base(d.path))
			if sameFile(in, d.path) {
				noun := "option"
				if d.diagram {
					noun = "diagram"
				}
				return nil, fmt.Sprintf("the image would be written over the %s in %s: name another directory with -d", noun, in)
			}
		}
		// In lower case: on macOS and Windows, a.png and A.png are one file.
		key := strings.ToLower(filepath.Clean(d.path))
		if first, ok := seen[key]; ok {
			return nil, fmt.Sprintf("%s and %s would both be drawn to %s: draw them in two runs, or rename one", first, in, d.path)
		}
		seen[key] = in
		jobs = append(jobs, job{input: in, dest: d})
	}
	return jobs, ""
}

// withDarkTwins is jobs with --dark's second drawing after each: the
// same input, or --dark-source's file (source), into a file named -dark
// beside the first. A twin whose file another input is drawn to is
// refused before anything is sent.
func withDarkTwins(jobs []job, source string) ([]job, string) {
	taken := map[string]string{}
	for _, j := range jobs {
		taken[strings.ToLower(filepath.Clean(j.dest.path))] = j.input
	}
	out := make([]job, 0, 2*len(jobs))
	for _, j := range jobs {
		twin := j.dest
		ext := filepath.Ext(twin.path)
		twin.path = strings.TrimSuffix(twin.path, ext) + "-dark" + ext
		if first, ok := taken[strings.ToLower(filepath.Clean(twin.path))]; ok {
			return nil, fmt.Sprintf("%s under --dark and %s would both be drawn to %s: rename one", j.input, first, twin.path)
		}
		out = append(out, j, job{input: cmp.Or(source, j.input), dest: twin, dark: true, made: j.made})
	}
	return out, ""
}

// withNarrowTwins is jobs with --narrow's drawing of each input after
// its first (and its dark one): into NAME-narrow beside NAME, and with
// --dark, NAME-narrow-dark, from what its first and dark ones are drawn
// from; or what is wrong, a twin's file another's.
func withNarrowTwins(jobs []job) ([]job, string) {
	taken := map[string]string{}
	for _, j := range jobs {
		taken[strings.ToLower(filepath.Clean(j.dest.path))] = j.input
	}
	out := make([]job, 0, 2*len(jobs))
	for k := 0; k < len(jobs); k++ {
		first := jobs[k]
		twins := []job{first}
		if k+1 < len(jobs) && jobs[k+1].dark {
			k++
			twins = append(twins, jobs[k])
		}
		out = append(out, twins...)
		ext := filepath.Ext(first.dest.path)
		for _, t := range twins {
			t.narrow, t.dest.paper = true, [2]string{}
			t.dest.path = strings.TrimSuffix(first.dest.path, ext) + map[bool]string{false: "-narrow", true: "-narrow-dark"}[t.dark] + ext
			if was, ok := taken[strings.ToLower(filepath.Clean(t.dest.path))]; ok {
				return nil, fmt.Sprintf("%s under --narrow and %s would both be drawn to %s: rename one", first.input, was, t.dest.path)
			}
			out = append(out, t)
		}
	}
	return out, ""
}

// greyMistake is what is wrong with jobs, their twins among them, where
// the file --grey writes beside one's image is another's image, or "":
// a.json's in greys was written over a-grey.json's image, and the run said
// both were drawn (t575).
func greyMistake(jobs []job) string {
	taken := map[string]string{}
	for _, j := range jobs {
		taken[strings.ToLower(filepath.Clean(j.dest.path))] = j.input
	}
	for _, j := range jobs {
		grey := greyPath(j.dest.path)
		if other, ok := taken[strings.ToLower(filepath.Clean(grey))]; ok && j.dest.grey {
			return fmt.Sprintf("%s in greys and %s would both be drawn to %s: rename one", j.input, other, grey)
		}
	}
	return ""
}

// renderSeveral is render with several inputs, or one under -d, --changed
// or --sheet: what is wrong with how they were asked for is said before
// anything is sent.
func renderSeveral(ctx context.Context, inv *Invocation, net *netOptions, chart *chartOptions, b batch) report.Report {
	if b.sheet && b.dir == "" {
		return inv.usagef("--sheet writes index.html beside the images: give -d DIR")
	}
	planned, bad := planJobs(inv.Args, b, chart, inv.JSON)
	if bad == "" && b.dark {
		planned, bad = withDarkTwins(planned, b.darkSource)
	}
	if bad == "" && b.narrow[0] > 0 {
		planned, bad = withNarrowTwins(planned)
	}
	if bad == "" {
		bad = greyMistake(planned)
	}
	if bad == "" && b.sheet {
		bad = sheetFree(b.dir)
	}
	if bad == "" && b.headings != nil {
		bad = headingsMistake(planned, b.headings)
	}
	if bad != "" {
		return inv.usagef("%s", bad)
	}
	c, rep := net.client(inv)
	if rep != nil {
		return *rep
	}
	return renderAll(ctx, inv, c, chart, planned, b)
}

// renderAll draws each job, in the order given, and reports each.
func renderAll(ctx context.Context, inv *Invocation, c *api.Client, chart *chartOptions, jobs []job, b batch) report.Report {
	if b.dir != "" {
		if err := os.MkdirAll(b.dir, 0o755); err != nil {
			return unwritable(b.dir, err)
		}
	}
	rows := make([]report.Input, len(jobs))
	drawn := make([]report.Report, len(jobs))
	todo := make([]int, len(jobs))
	for i, j := range jobs {
		rows[i] = report.Input{Input: j.input, Warnings: []report.Warning{}}
		todo[i] = i
	}
	// The pace is found when the first input has been read and is about
	// to be sent, so a run in which none can be read asks nothing. Until
	// then paced holds none, and what the server says is not kept: the
	// capabilities' own answer comes back from inside pace.
	var paced atomic.Pointer[pacer]
	pace := sync.OnceValue(func() *pacer {
		p := batchPace(ctx, inv, c, len(todo))
		paced.Store(p)
		return p
	})
	heedTheServer(c, &paced)

	run := &batchRun{ctx: ctx, inv: inv, c: c, chart: chart, b: b, jobs: jobs, pace: pace, rows: rows, drawn: drawn, record: &drawnRecord{changed: b.changed}}
	same := ""
	if b.sameText {
		run.widths, same = run.sameWidths(ctx)
	}
	work := make(chan int)
	var wg sync.WaitGroup
	for range min(b.jobs, len(todo)) {
		wg.Go(func() {
			for i := range work {
				run.draw(i)
			}
		})
	}
	for _, i := range todo {
		work <- i
	}
	close(work)
	wg.Wait()
	rep := noted(batchReport(rows, drawn), inv.Command.Name, append(nonEmpty([]string{same}), keptNotes(jobs, run.kept, b.style)...))
	for _, note := range run.record.save() {
		rep.Notes = append(rep.Notes, note)
		rep.Aside += fmt.Sprintf("chartshot %s: %s\n", inv.Command.Name, note)
	}
	if b.sheet {
		sheet, err := writeSheet(b.dir, jobs, rows, drawn, b.changed)
		if err != nil {
			rep.Exit = exitcode.Worst(rep.Exit, exitcode.File)
			e := &report.Error{
				Code:   report.CodeUnwritableOutput,
				Title:  "The sheet could not be written",
				Detail: fmt.Sprintf("%s could not be written: %s", sheet, pathReason(err)),
			}
			if rep.Error == nil {
				rep.Error = e
			} else {
				// The top error is an input's, so without --json this
				// line is the one place the sheet's failure is said;
				// with it, the object has no "sheet" (t95).
				rep.Aside += fmt.Sprintf("chartshot %s: %s: %s (%s)\n", inv.Command.Name, e.Title, e.Detail, e.Code)
			}
		} else {
			rep.Sheet = sheet
			rep.Text += sheet + "\n"
		}
	}
	if b.html {
		rep = b.asTags(rep, jobs, rows, drawn, inv.Command.Name)
	}
	return rep
}

// asTags is rep with stdout the images' tags, --html's, laid out in a
// table with --table, and what is said of them as command.
func (b batch) asTags(rep report.Report, jobs []job, rows []report.Input, drawn []report.Report, command string) report.Report {
	rep.HTML = imageTags(jobs, rows, drawn, b.alt, b.src, b.classes)
	if b.table {
		var said []string
		rep.HTML, said = imageTable(jobs, rows, drawn, b)
		// Kept in --json, and not said on stderr: the rows are in the
		// order csv -d wrote, as help render says they are, and a line of
		// it on every run of the command the help gives was read as
		// something to fix (t364).
		rep.Notes = append(rep.Notes, said...)
	}
	for _, n := range untwinnedNotes(jobs, rows) {
		rep.Notes = append(rep.Notes, n)
		rep.Aside += fmt.Sprintf("chartshot %s: %s\n", command, n)
	}
	rep.Text = rep.HTML
	// stdout is the tags, so the sheet's path, its last line elsewhere,
	// is said with the notes: under --html it was said nowhere (t173).
	if rep.Sheet != "" {
		rep.Aside += fmt.Sprintf("chartshot %s: the sheet is %s\n", command, rep.Sheet)
	}
	return rep
}

// batchRun is a render of several as its workers share it: what each
// draws with, the rows they fill, and where the run stopped.
type batchRun struct {
	ctx   context.Context
	inv   *Invocation
	c     *api.Client
	chart *chartOptions
	b     batch
	jobs  []job
	pace  func() *pacer
	// rows and drawn are each input's, each written by the one worker
	// that holds that input.
	rows  []report.Input
	drawn []report.Report
	// kept is the keys each image's input keeps where --style's differ,
	// by the image's path, said once for the run (keptNotes).
	kept   map[string][]string
	keptMu sync.Mutex
	stop   runStop
	// record is of what drew each image, which --changed goes by
	// (drawnFile).
	record *drawnRecord
	// widths is the width --same-text draws an input at, by its name.
	widths map[string]int
}

// draw is one worker's turn at input i: drawn, or not asked when the run
// has stopped at an input before it. That is checked before the input is
// read, and again after the pace's wait, an interval or more in which
// another worker may have stopped the run: checked once, a request went
// out after the day's charts were known to be spent (t96).
func (r *batchRun) draw(i int) {
	if r.skipped(i) {
		return
	}
	row, rep, asked := r.drawOne(r.jobs[i], func() bool { return !r.skipped(i) })
	if !asked {
		return
	}
	row.Twin = r.jobs[i].twin()
	r.rows[i], r.drawn[i] = row, rep
	if row.Result == report.ResultFailed && (r.b.failFast || stopsTheRun(row)) {
		r.stop.set(i, &r.rows[i], r.rows[i].Named())
	}
}

// skipped writes input i's row as not asked, and says so, when the run
// has stopped at an input before it.
func (r *batchRun) skipped(i int) bool {
	stop, at := r.stop.after(i)
	if stop == nil {
		return false
	}
	r.rows[i] = r.b.notAsked(r.jobs[i].input, stop, at)
	r.rows[i].Twin = r.jobs[i].twin()
	return true
}

// runStop is where a run of several stopped: at the input whose failure
// every one after it would meet too, or at --fail-fast's first. Only the
// inputs after it in the order given are not asked, so that an input
// before it reads as it would with one job, whichever worker came to
// its own first.
type runStop struct {
	mu    sync.Mutex
	row   *report.Input
	at    int
	input string
}

// after is the stopping input's row and name when input i comes after
// it, and nil when i may be drawn.
func (s *runStop) after(i int) (*report.Input, string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.row == nil || i <= s.at {
		return nil, ""
	}
	return s.row, s.input
}

// set stops the run at input i, whose row is row, unless it stopped at
// an input before i already.
func (s *runStop) set(i int, row *report.Input, input string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.row == nil || i < s.at {
		s.row, s.at, s.input = row, i, input
	}
}

// drawOne reads one input and draws it, as render does one alone; false
// when send said no once its turn came, and nothing was sent.
func (r *batchRun) drawOne(j job, send func() bool) (report.Input, report.Report, bool) {
	rep, asked, hash, why := r.drawReport(j, send)
	if !asked {
		return report.Input{}, report.Report{}, false
	}
	if why != "" {
		// Its report is its size alone, for its tag.
		return report.Input{Input: j.input, Result: report.ResultUnchanged, Output: j.dest.path, Why: why, Warnings: []report.Warning{}}, rep, true
	}
	row := report.Input{Input: j.input, Exit: rep.Exit, Warnings: []report.Warning{}}
	for _, w := range rep.Warnings {
		w.Input = j.input
		w.Message = r.b.twinSaid(j) + w.Message
		row.Warnings = append(row.Warnings, w)
	}
	if rep.Exit == exitcode.OK || rep.Exit == exitcode.Warnings {
		row.Result, row.Output = report.ResultDrawn, j.dest.path
		r.record.keep(j.dest.path, hash, rep)
	} else {
		row.Result, row.Error = report.ResultFailed, rep.Error
	}
	return row, rep, true
}

// twinSaid opens what --dark's and --narrow's drawings of an input say
// of themselves, its warnings and a diagram's notes, which would read as
// the first's said twice: "under the dark theme: ", "at 360 wide: ", or
// both; "" for the input's first drawing. One option at 360 may crowd
// where at 720 it did not, and a diagram's text shows smaller.
func (b batch) twinSaid(j job) string {
	said := ""
	if j.narrow {
		said = fmt.Sprintf("at %d wide: ", b.narrow[0])
	}
	if j.dark {
		said += darkSaid
	}
	return said
}

// drawReport is drawOne's report, and false when send said no after the
// pace's wait; the hash of what draws it; and with --changed, why it was
// not drawn, where it need not be again (unchanged), before the pace is
// asked. It runs on a worker's goroutine, where dispatch's
// recover cannot reach, so a panic here is the report of one, and the
// input's row says so.
func (r *batchRun) drawReport(j job, send func() bool) (rep report.Report, asked bool, hash, why string) {
	defer func() {
		if v := recover(); v != nil {
			rep, asked = crashed(v), true
		}
	}()
	sets := r.b.sets
	if j.narrow && len(r.b.narrowSets) > 0 {
		// A phone's shorter title or fewer labels, from the same file.
		sets = append(slices.Clone(sets), r.b.narrowSets...)
	}
	data, set, kept, bad := j.read(r.ctx, r.inv, r.b.style, sets)
	if bad != nil {
		return *bad, true, "", ""
	}
	if r.b.dark && !j.dest.diagram && set.theme == "dark" {
		shown := shownInput(j.input)
		if j.made != nil {
			shown = "the option made of " + shown
		}
		return r.inv.usagef("%s", darkFileMistake(shown)), true, "", ""
	}
	if r.b.html && !j.dark && !j.narrow {
		defer func() { rep.Label = labelOf(j, data, rep) }()
	}
	chart := r.sized(r.chart.with(set), j)
	kind, body := r.b.sent(chart, j, data)
	hash = sentHash(kind, body, j.dest, r.b.accept)
	if r.b.changed {
		var described string
		if why, described = r.record.unchanged(j.dest, j.input, hash, r.b.strict); why != "" {
			return skippedLook(j.dest.path, body, described), true, hash, why
		}
	}
	if err := r.pace().wait(r.ctx); err != nil {
		return failure(err, r.c.BaseURL), true, hash, ""
	}
	if !send() {
		return report.Report{}, false, hash, ""
	}
	r.keptMu.Lock()
	if r.kept == nil {
		r.kept = map[string][]string{}
	}
	r.kept[j.dest.path] = kept
	r.keptMu.Unlock()
	return r.b.draw(r.ctx, r.inv, r.c, chart, j, data), true, hash, ""
}

// keptNotes is a note for each set of keys the inputs keep where
// --style's differ, naming the inputs that keep them: a file csv wrote
// keeps its title's left and top, and twelve said so twelve times, each
// line alike (t301).
func keptNotes(jobs []job, kept map[string][]string, style *overlay) []string {
	var sets []string
	inputs := map[string][]string{}
	for i, j := range jobs {
		// --dark's second drawing keeps what the first does.
		k := kept[j.dest.path]
		if len(k) == 0 || j.dark || j.narrow {
			continue
		}
		key := strings.Join(k, "\x00")
		if _, ok := inputs[key]; !ok {
			sets = append(sets, key)
		}
		inputs[key] = append(inputs[key], jobs[i].input)
	}
	var notes []string
	for _, key := range sets {
		notes = append(notes, keptNote(inputs[key], strings.Split(key, "\x00"), style)...)
	}
	return notes
}

// stopsTheRun is whether a failure is one every input after it would
// meet too, so that asking for them would only spend the time: the
// limit reached, a key refused, the server out of reach or failing.
// What is wrong with one option (malformed, refused, failed to draw)
// is that one's, and the rest are still asked for.
func stopsTheRun(row report.Input) bool {
	switch row.Exit {
	case exitcode.Limit, exitcode.Auth:
		return true
	case exitcode.Unavailable:
		return row.Error == nil || row.Error.Code != "render_failed"
	}
	return false
}

// notAsked is the row of an input the run stopped before, at the input
// at, whose row is stop.
func (b batch) notAsked(input string, stop *report.Input, at string) report.Input {
	why := "the run stopped at " + at
	if stop.Error != nil {
		why += ": " + stop.Error.Title
	}
	if b.failFast && !stopsTheRun(*stop) {
		why = "--fail-fast stopped the run at " + at
	}
	return report.Input{
		Input:    input,
		Result:   report.ResultNotAsked,
		Exit:     stop.Exit,
		Warnings: []report.Warning{},
		Error: &report.Error{
			Code:   report.CodeNotAsked,
			Title:  "Not asked for",
			Detail: why,
			Hint:   "run it again once that is fixed: --changed skips each image already drawn",
		},
	}
}

// batchReport is the report of a render of several: a row for each
// input; the files written; every warning, each naming its input; and
// the exit and error of the worst.
func batchReport(rows []report.Input, drawn []report.Report) report.Report {
	rep := report.Report{Inputs: rows}
	codes := make([]exitcode.Code, len(rows))
	var text strings.Builder
	for i, row := range rows {
		codes[i] = row.Exit
		rep.Warnings = append(rep.Warnings, row.Warnings...)
		rep.Stack += drawn[i].Stack
		rep.Notes = append(rep.Notes, drawn[i].Notes...)
		rep.Ahead += drawn[i].Ahead
		if row.Result == report.ResultDrawn {
			text.WriteString(row.Output + "\n")
			for n, o := range drawn[i].Outputs {
				o.Input = row.Input
				rep.Outputs = append(rep.Outputs, o)
				if n > 0 {
					// --grey's, beside the image.
					text.WriteString(o.Path + "\n")
				}
			}
			if ms := drawn[i].RenderMs; ms != nil {
				if rep.RenderMs == nil {
					rep.RenderMs = new(int64)
				}
				*rep.RenderMs += *ms
			}
		}
	}
	rep.Exit = exitcode.Worst(codes...)
	rep.Text = text.String()
	for _, row := range rows {
		if row.Error != nil && row.Exit == rep.Exit {
			e := *row.Error
			e.Detail = row.Named() + ": " + e.Detail
			rep.Error = &e
			break
		}
	}
	if rep.Exit == exitcode.Warnings {
		rep.Aside = batchHint(rep.Warnings)
	}
	rep.Aside += batchColours(drawn)
	rep.Ahead = smallestFolded(rep.Ahead)
	return rep
}

// batchColours is coloursChecked's line for a render of several, said
// once for the charts --check-colors found nothing in, with how many
// where they are not all.
func batchColours(drawn []report.Report) string {
	clean := 0
	for _, d := range drawn {
		if strings.HasSuffix(d.Aside, coloursClean) {
			clean++
		}
	}
	switch {
	case clean == 0:
		return ""
	case clean == len(drawn):
		return coloursClean
	}
	return fmt.Sprintf("colours checked: %d of %d have%s", clean, len(drawn), strings.TrimPrefix(coloursClean, "colours checked:"))
}

// smallestLine is a line of stderr that says how small a diagram's text
// shows: its command, its input, a twin's words and the size.
var smallestLine = regexp.MustCompile(`^chartshot (\S+): (.+?): (.*?)its smallest text shows at ([0-9.]+) CSS pixels\n$`)

// smallestFolded is ahead, what a render of several says before its
// warnings, with its diagrams' smallest text said in one line where more
// than one image says it, the least and where (t364): a line for each
// image and each theme, sixteen for eight diagrams with --dark, left a
// warning among them easy to miss. --json's notes keep each. One
// input's drawings say theirs each, as --narrow's is what it is drawn
// for (t329).
func smallestFolded(ahead string) string {
	lines := strings.SplitAfter(ahead, "\n")
	inputs := map[string]bool{}
	var sizes []float64
	at, least := -1, ""
	var kept []string
	for _, line := range lines {
		m := smallestLine.FindStringSubmatch(line)
		if m == nil {
			kept = append(kept, line)
			continue
		}
		px, err := strconv.ParseFloat(m[4], 64)
		if err != nil {
			kept = append(kept, line)
			continue
		}
		if at < 0 {
			at = len(kept)
			kept = append(kept, "")
		}
		if len(sizes) == 0 || px < slices.Min(sizes) {
			least = m[2] + map[bool]string{true: "", false: " " + strings.TrimSuffix(m[3], ": ")}[m[3] == ""]
		}
		sizes = append(sizes, px)
		inputs[m[2]] = true
		kept[at] = "chartshot " + m[1] + ": "
	}
	if len(inputs) < 2 {
		return ahead
	}
	low, high := slices.Min(sizes), slices.Max(sizes)
	if low == high {
		kept[at] += fmt.Sprintf("the smallest text of each of the %d images shows at %s\n", len(sizes), smallestSaid(low))
	} else {
		kept[at] += fmt.Sprintf("the smallest text of the %d images shows at %s to %s, the least in %s; --json says each\n",
			len(sizes), strconv.FormatFloat(low, 'f', -1, 64), smallestSaid(high), least)
	}
	return strings.Join(kept, "")
}

// heedTheServer has the run's pace hear what each answer says of the
// server's limits, and slow after a request refused for coming too fast.
// The client's word of a wait is said one at a time, as two jobs may
// wait at once.
func heedTheServer(c *api.Client, paced *atomic.Pointer[pacer]) {
	var mu sync.Mutex
	say := c.OnWait
	c.OnWait = func(w api.Wait) {
		if w.Problem != nil && w.Problem.Status == http.StatusTooManyRequests {
			paced.Load().refused(w.After)
		}
		if say != nil {
			mu.Lock()
			defer mu.Unlock()
			say(w)
		}
	}
	c.OnRateLimits = func(limits []api.RateLimit) {
		p := paced.Load()
		for _, l := range limits {
			p.heard(l.Left, l.Reset)
		}
	}
}

// batchPace is the pace for n renders: the plan's without an account, as
// the server's capabilities give it, when no key is set. With a key the
// plan is not known here until GET /v1/me (t18), and the pace is the
// server's: its Retry-After, which the client waits for. nil for none.
func batchPace(ctx context.Context, inv *Invocation, c *api.Client, n int) *pacer {
	if n < 2 {
		return nil
	}
	if found, err := cred.Default(inv.Getenv).For(c.BaseURL); found != nil || err != nil {
		return nil
	}
	raw, asked, err := capabilitiesOf(ctx, c, false, inv.now)
	if err != nil {
		return nil
	}
	perMinute, burst := planPace(raw)
	p := newPacer(inv.Env, perMinute, burst)
	if asked {
		// Counted as the server may count it.
		_ = p.wait(ctx)
	}
	return p
}
