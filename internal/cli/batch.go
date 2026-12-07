package cli

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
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

// batch is how render draws several inputs.
type batch struct {
	// dir is where the images go, "" for the working directory.
	dir      string
	jobs     int
	failFast bool
	// changed skips an input whose image is newer than it.
	changed bool
	strict  bool
	// sheet writes dir's index.html, a page of every image.
	sheet bool
}

// job is one input of a render of several, and where its image goes.
type job struct {
	input string
	dest  destination
}

// planJobs is where each input's image goes, or what is wrong with how
// they were asked for. Nothing is read or sent before it says yes, so
// two inputs that would be drawn to one file cost nothing.
func planJobs(inputs []string, out, dir string, svg, asJSON, changed bool) ([]job, string) {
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
		d, bad := destinationOf(in, out, svg, asJSON)
		if bad != "" {
			return nil, bad
		}
		if dir != "" {
			d.path = filepath.Join(dir, filepath.Base(d.path))
			if sameFile(in, d.path) {
				return nil, fmt.Sprintf("the image would be written over the option in %s: name another directory with -d", in)
			}
		}
		// In lower case: on macOS and Windows, a.png and A.png are one file.
		key := strings.ToLower(filepath.Clean(d.path))
		if first, ok := seen[key]; ok {
			return nil, fmt.Sprintf("%s and %s would both be drawn to %s: draw them in two runs, or rename one", first, in, d.path)
		}
		seen[key] = in
		jobs = append(jobs, job{in, d})
	}
	return jobs, ""
}

// renderSeveral is render with several inputs, or one under -d, --changed
// or --sheet: what is wrong with how they were asked for is said before
// anything is sent.
func renderSeveral(ctx context.Context, inv *Invocation, net *netOptions, chart *chartOptions, out string, svg bool, b batch) report.Report {
	if b.sheet && b.dir == "" {
		return inv.usagef("--sheet writes index.html beside the images: give -d DIR")
	}
	planned, bad := planJobs(inv.Args, out, b.dir, svg, inv.JSON, b.changed)
	if bad == "" && b.sheet {
		bad = sheetFree(b.dir)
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
	var todo []int
	for i, j := range jobs {
		rows[i] = report.Input{Input: j.input, Warnings: []report.Warning{}}
		if b.changed && newer(j.dest.path, j.input) {
			rows[i].Result, rows[i].Output = report.ResultUnchanged, j.dest.path
			continue
		}
		todo = append(todo, i)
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

	var (
		mu      sync.Mutex
		stopped *report.Input
		stopper string
	)
	work := make(chan int)
	var wg sync.WaitGroup
	for range min(b.jobs, len(todo)) {
		wg.Go(func() {
			for i := range work {
				mu.Lock()
				stop, at := stopped, stopper
				mu.Unlock()
				if stop != nil {
					rows[i] = notAsked(jobs[i].input, stop, at, b.failFast)
					continue
				}
				rows[i], drawn[i] = drawOne(ctx, inv, c, chart, jobs[i], b.strict, pace)
				if rows[i].Result == report.ResultFailed && (b.failFast || stopsTheRun(rows[i])) {
					mu.Lock()
					if stopped == nil {
						stopped, stopper = &rows[i], jobs[i].input
					}
					mu.Unlock()
				}
			}
		})
	}
	for _, i := range todo {
		work <- i
	}
	close(work)
	wg.Wait()
	rep := batchReport(rows, drawn)
	if b.sheet {
		sheet, err := writeSheet(b.dir, rows, drawn, b.changed)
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
	return rep
}

// drawOne reads one input and draws it, as render does one alone.
func drawOne(ctx context.Context, inv *Invocation, c *api.Client, chart *chartOptions, j job, strict bool, pace func() *pacer) (report.Input, report.Report) {
	rep := drawReport(ctx, inv, c, chart, j, strict, pace)
	row := report.Input{Input: j.input, Exit: rep.Exit, Warnings: []report.Warning{}}
	for _, w := range rep.Warnings {
		w.Input = j.input
		row.Warnings = append(row.Warnings, w)
	}
	if rep.Exit == exitcode.OK || rep.Exit == exitcode.Warnings {
		row.Result, row.Output = report.ResultDrawn, j.dest.path
	} else {
		row.Result, row.Error = report.ResultFailed, rep.Error
	}
	return row, rep
}

// drawReport is drawOne's report. It runs on a worker's goroutine, where
// dispatch's recover cannot reach, so a panic here is the report of one,
// and the input's row says so.
func drawReport(ctx context.Context, inv *Invocation, c *api.Client, chart *chartOptions, j job, strict bool, pace func() *pacer) (rep report.Report) {
	defer func() {
		if v := recover(); v != nil {
			rep = crashed(v)
		}
	}()
	option, bad := readOption(ctx, inv, j.input)
	if bad != nil {
		return *bad
	}
	if err := pace().wait(ctx); err != nil {
		return failure(err, c.BaseURL)
	}
	return render(ctx, inv, c, chart.request(option, j.dest.format), j.dest, strict)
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

// notAsked is the row of an input the run stopped before.
func notAsked(input string, stop *report.Input, at string, failFast bool) report.Input {
	why := "the run stopped at " + at
	if stop.Error != nil {
		why += ": " + stop.Error.Title
	}
	if failFast && !stopsTheRun(*stop) {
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
		if row.Result == report.ResultDrawn {
			for _, o := range drawn[i].Outputs {
				o.Input = row.Input
				rep.Outputs = append(rep.Outputs, o)
			}
			text.WriteString(row.Output + "\n")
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
			e.Detail = row.Input + ": " + e.Detail
			rep.Error = &e
			break
		}
	}
	if rep.Exit == exitcode.Warnings {
		rep.Aside = warningsHint
	}
	return rep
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

// newer is whether the image at path is there and no older than input.
func newer(path, input string) bool {
	img, err := os.Stat(path)
	if err != nil {
		return false
	}
	in, err := os.Stat(input)
	return err == nil && !img.ModTime().Before(in.ModTime())
}
