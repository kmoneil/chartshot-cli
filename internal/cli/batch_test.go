package cli

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/kmoneil/chartshot-cli/internal/api"
	"github.com/kmoneil/chartshot-cli/internal/api/apitest"
	"github.com/kmoneil/chartshot-cli/internal/exitcode"
	"github.com/kmoneil/chartshot-cli/internal/report"
)

// fakeClock is a clock a test moves. Sleep moves it on at once, to the
// end of the longest sleep begun.
type fakeClock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *fakeClock) Sleep(ctx context.Context, d time.Duration) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if end := c.t.Add(d); end.After(c.t) {
		c.t = end
	}
	return ctx.Err()
}

// limited is a fake server that draws under the limit of the plan
// without an account, timed by clock as the live one is by its own: a
// burst of 10, then one each 2 s, and past it the recorded 429. A
// refused request counts nothing, as on the server. An option holding
// "warn" draws with the recorded warnings, one holding "refuse" is
// refused as a bad parameter, and an SVG asked for is the recorded one.
type limited struct {
	url   string
	clock *fakeClock

	mu sync.Mutex
	// tat is the limit's theoretical arrival time.
	tat time.Time
	// left is the day's charts left, -1 for no end.
	left                          int
	charts, refused, capabilities int
	// says is whether each answer to a POST carries RateLimit, as the
	// live server's do: what the minute's limit lets through at once now
	// and when one more, then the day's when it has an end.
	says bool
}

// with changes the server between requests: to spend part of its burst
// as another client would, or to have it say its limits.
func (s *limited) with(change func(*limited)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	change(s)
}

// sayLimits writes the RateLimit header of an answer at now.
func (s *limited) sayLimits(w http.ResponseWriter, now time.Time, every time.Duration, burst int) {
	if !s.says {
		return
	}
	first := s.tat.Add(-time.Duration(burst-1) * every)
	left := 0
	if !now.Before(first) {
		left = min(burst, int(now.Sub(first)/every)+1)
	}
	header := fmt.Sprintf(`"minute";a=%d;w=%d`, left, ceilSeconds(first.Add(time.Duration(left)*every).Sub(now)))
	if s.left >= 0 {
		header += fmt.Sprintf(`, "day";a=%d;w=86400`, s.left)
	}
	w.Header().Set("RateLimit", header)
}

// ceilSeconds is d in whole seconds, rounded up, as the server writes w=.
func ceilSeconds(d time.Duration) int {
	return int((d + time.Second - 1) / time.Second)
}

func serveLimited(t *testing.T) *limited {
	t.Helper()
	answers := map[string]apitest.Recording{}
	for _, n := range []string{"capabilities", "render_clean", "render_svg", "render_warnings", "bad_parameter", "rate_limited", "quota_exhausted.byhand"} {
		answers[n] = apitest.Load(t, n)
	}
	const every, burst = 2 * time.Second, 10
	s := &limited{clock: &fakeClock{t: time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)}, left: -1}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		s.mu.Lock()
		defer s.mu.Unlock()
		if r.URL.Path == "/v1/capabilities" {
			s.capabilities++
			answers["capabilities"].Write(w)
			return
		}
		now := s.clock.Now()
		if s.tat.Before(now) {
			s.tat = now
		}
		switch {
		case s.left == 0:
			s.sayLimits(w, now, every, burst)
			answers["quota_exhausted.byhand"].Write(w)
			return
		case now.Before(s.tat.Add(-(burst - 1) * every)):
			s.refused++
			s.sayLimits(w, now, every, burst)
			answers["rate_limited"].Write(w)
			return
		}
		s.tat = s.tat.Add(every)
		s.charts++
		if s.left > 0 {
			s.left--
		}
		s.sayLimits(w, now, every, burst)
		switch {
		case bytes.Contains(body, []byte("warn")):
			answers["render_warnings"].Write(w)
		case bytes.Contains(body, []byte("refuse")):
			answers["bad_parameter"].Write(w)
		case bytes.Contains(body, []byte(`"format":"svg"`)):
			answers["render_svg"].Write(w)
		default:
			answers["render_clean"].Write(w)
		}
	}))
	t.Cleanup(srv.Close)
	s.url = srv.URL
	return s
}

func (s *limited) counts() (charts, refused, capabilities int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.charts, s.refused, s.capabilities
}

func (s *limited) chartshot(argv ...string) result {
	var out, errb bytes.Buffer
	code := Main(context.Background(), argv, Env{
		Stdin:  strings.NewReader(""),
		Stdout: &out,
		Stderr: &errb,
		Getenv: func(k string) string {
			if k == api.EnvBaseURL {
				return s.url
			}
			return ""
		},
		Now:   s.clock.Now,
		Sleep: s.clock.Sleep,
	})
	return result{code, out.String(), errb.String()}
}

// options writes n options, c01.json on, and returns their names.
func options(t *testing.T, n int) []string {
	t.Helper()
	names := make([]string, n)
	for i := range names {
		names[i] = fmt.Sprintf("c%02d.json", i+1)
		if err := os.WriteFile(names[i], []byte(bars), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return names
}

// lines is each name in dir, a line each, as stdout lists them.
func lines(dir string, names []string, ext string) string {
	var b strings.Builder
	for _, n := range names {
		b.WriteString(filepath.Join(dir, strings.TrimSuffix(n, ".json")+ext) + "\n")
	}
	return b.String()
}

// The done line: twenty options render through a server under the limit
// with no 429 shown, or earned, and the report lists each.
func TestTwentyOptionsArePacedUnderTheLimit(t *testing.T) {
	inTempDir(t, nil)
	aCacheOfItsOwn(t)
	srv := serveLimited(t)
	names := options(t, 20)
	start := srv.clock.Now()

	r := srv.chartshot(append([]string{"render", "-d", "out"}, names...)...)
	if r != (result{0, lines("out", names, ".png"), ""}) {
		t.Fatalf("%+v", r)
	}
	charts, refused, caps := srv.counts()
	if charts != 20 || refused != 0 || caps != 1 {
		t.Errorf("%d drawn, %d refused, capabilities asked %d times", charts, refused, caps)
	}
	// Paced, and no slower than the pace: the capabilities and the
	// burst of 10 at once, then the other 11 at about 2 s each.
	if took := srv.clock.Now().Sub(start); took < 20*time.Second || took > 25*time.Second {
		t.Errorf("took %s", took)
	}
	if got := filesIn(t); len(got) != 21 {
		t.Errorf("the directory holds %q", got)
	}
	entries, err := os.ReadDir("out")
	if err != nil || len(entries) != 20 {
		t.Errorf("out holds %d: %v", len(entries), err)
	}

	// Again a minute on, as JSON: the capabilities are kept, and the
	// report has a row for each.
	_ = srv.clock.Sleep(context.Background(), time.Minute)
	o := parseObject(t, "--json", srv.chartshot(append([]string{"render", "-d", "out2", "--json"}, names...)...))
	charts, refused, caps = srv.counts()
	if o.Exit != 0 || o.Error != nil || len(o.Inputs) != 20 || len(o.Outputs) != 20 || charts != 40 || refused != 0 || caps != 1 {
		t.Fatalf("exit %d, %d inputs, %d outputs; %d drawn, %d refused, %d capabilities: %s", o.Exit, len(o.Inputs), len(o.Outputs), charts, refused, caps, o.raw)
	}
	for i, in := range o.Inputs {
		want := report.Input{Input: names[i], Result: report.ResultDrawn, Exit: 0,
			Output: filepath.Join("out2", strings.TrimSuffix(names[i], ".json")+".png"), Warnings: []report.Warning{}}
		if in.Error != nil || in.Input != want.Input || in.Result != want.Result || in.Exit != want.Exit || in.Output != want.Output || in.Warnings == nil {
			t.Errorf("row %d: %+v", i, in)
		}
	}
	if !strings.Contains(o.raw, `"outputs":[{"input":"c01.json","path":`+jsonString(filepath.Join("out2", "c01.png"))+`,"format":"png",`) {
		t.Errorf("an output does not name its input: %s", o.raw)
	}
}

// A run begun with the server's burst spent by another (a run just
// before, a validate loop) is refused once at most, not once for nearly
// every input as it was: a 429's wait spends the pace's burst too (t47).
// Whether or not the server says its limits, as an older one did not.
func TestARunAfterAnotherIsRefusedOnceAtMost(t *testing.T) {
	for _, says := range []bool{false, true} {
		t.Run(fmt.Sprintf("says %v", says), func(t *testing.T) {
			inTempDir(t, nil)
			aCacheOfItsOwn(t)
			srv := serveLimited(t)
			srv.with(func(s *limited) {
				s.says = says
				s.tat = s.clock.Now().Add(10 * 2 * time.Second)
			})
			names := options(t, 20)
			start := srv.clock.Now()
			r := srv.chartshot(append([]string{"render", "-d", "out"}, names...)...)
			charts, refused, _ := srv.counts()
			if r.code != 0 || charts != 20 || refused > 1 {
				t.Errorf("exit %d, %d drawn, %d refused:\n%s", r.code, charts, refused, r.stderr)
			}
			// No slower than the pace: the first 2 s off, then 20 at about 2 s each.
			if took := srv.clock.Now().Sub(start); took > 45*time.Second {
				t.Errorf("took %s", took)
			}
		})
	}
}

// A run begun with half the server's burst spent is refused nothing when
// the server says what is left: the first answer's RateLimit slows the
// pace, before a request is refused for it.
func TestARunHeedsWhatTheServerSaysIsLeft(t *testing.T) {
	inTempDir(t, nil)
	aCacheOfItsOwn(t)
	srv := serveLimited(t)
	srv.with(func(s *limited) {
		s.says = true
		s.tat = s.clock.Now().Add(5 * 2 * time.Second)
	})
	names := options(t, 20)
	r := srv.chartshot(append([]string{"render", "-d", "out"}, names...)...)
	if charts, refused, _ := srv.counts(); r.code != 0 || charts != 20 || refused != 0 {
		t.Errorf("exit %d, %d drawn, %d refused:\n%s", r.code, charts, refused, r.stderr)
	}
	if strings.Contains(r.stderr, "asked for a wait") {
		t.Errorf("stderr: %s", r.stderr)
	}
}

// A spent day says a wait of hours. The pace does not sit through it:
// the next request is refused with the server's own words, and the run
// stops on them, as it did before the server said its limits.
func TestASpentDayStopsTheRunAndDoesNotWaitForIt(t *testing.T) {
	inTempDir(t, nil)
	aCacheOfItsOwn(t)
	srv := serveLimited(t)
	srv.with(func(s *limited) { s.says, s.left = true, 2 })
	names := options(t, 5)
	start := srv.clock.Now()
	r := srv.chartshot(append([]string{"render", "-d", "out"}, names...)...)
	if charts, _, _ := srv.counts(); r.code != exitcode.Limit.Int() || charts != 2 || !strings.Contains(r.stderr, "quota_exhausted") {
		t.Errorf("exit %d, %d drawn:\n%s", r.code, charts, r.stderr)
	}
	if took := srv.clock.Now().Sub(start); took > time.Minute {
		t.Errorf("took %s", took)
	}
}

func TestTwoJobsDrawEachInputAndKeepTheOrder(t *testing.T) {
	inTempDir(t, nil)
	aCacheOfItsOwn(t)
	srv := serveLimited(t)
	names := options(t, 14)
	r := srv.chartshot(append([]string{"render", "-d", "out", "--jobs", "2", "--svg"}, names...)...)
	if r != (result{0, lines("out", names, ".svg"), ""}) {
		t.Fatalf("%+v", r)
	}
	if charts, refused, _ := srv.counts(); charts != 14 || refused != 0 {
		t.Errorf("%d drawn, %d refused", charts, refused)
	}
}

func TestAFailedInputDoesNotStopTheRest(t *testing.T) {
	inTempDir(t, map[string]string{
		"a.json":      bars,
		"bad.json":    `{"series":[`,
		"warn.json":   `{"warn":1}`,
		"refuse.json": `{"refuse":1}`,
		"z.json":      bars,
	})
	aCacheOfItsOwn(t)
	srv := serveLimited(t)
	r := srv.chartshot("render", "a.json", "bad.json", "warn.json", "refuse.json", "z.json", "-d", "out")
	if r.code != exitcode.Refused.Int() || r.stdout != native("out/a.png\nout/warn.png\nout/z.png\n") {
		t.Fatalf("%+v", r)
	}
	for _, want := range []string{
		"warning warn.json series[0].itemStyle.color: '#zz' is not a recognised colour (W1003)\n",
		"warning warn.json bogus: unknown key ignored (W1001)\n",
		"chartshot render bad.json: The option is not JSON: bad.json, line 1, column 12",
		"chartshot render refuse.json: ",
		"(bad_parameter)\n",
		"chartshot render: drew 3 of 5, 1 with warnings; 2 failed: bad.json, refuse.json\n",
	} {
		if !strings.Contains(r.stderr, want) {
			t.Errorf("stderr lacks %q:\n%s", want, r.stderr)
		}
	}
	if charts, _, _ := srv.counts(); charts != 4 {
		t.Errorf("%d asked for; bad.json is not JSON and was not sent", charts)
	}

	o := parseObject(t, "--json", srv.chartshot("render", "a.json", "bad.json", "warn.json", "refuse.json", "z.json", "-d", "out", "--json"))
	results := make([]string, len(o.Inputs))
	exits := make([]int, len(o.Inputs))
	for i, in := range o.Inputs {
		results[i], exits[i] = in.Result, in.Exit.Int()
	}
	if !slices.Equal(results, []string{"drawn", "failed", "drawn", "failed", "drawn"}) || !slices.Equal(exits, []int{0, 3, 4, 6, 0}) {
		t.Errorf("results %q, exits %v", results, exits)
	}
	if o.Exit != 6 || o.Error == nil || o.Error.Code != "bad_parameter" || !strings.HasPrefix(o.Error.Detail, "refuse.json: ") {
		t.Errorf("exit %d, error %+v", o.Exit, o.Error)
	}
	if len(o.Warnings) != 2 || !strings.Contains(o.raw, `"warnings":[{"input":"warn.json","severity":"warning","path":"series[0].itemStyle.color"`) {
		t.Errorf("warnings: %s", o.raw)
	}

	// With warnings and no failure, 4, and the hint as for one.
	r = srv.chartshot("render", "a.json", "warn.json", "-d", "out")
	if r.code != exitcode.Warnings.Int() || !strings.HasSuffix(r.stderr, "chartshot render: drew 2 of 2, 1 with warnings\n"+warningsHint) {
		t.Errorf("%+v", r)
	}
}

func TestFailFastStopsAtTheFirstThatIsNotDrawn(t *testing.T) {
	inTempDir(t, map[string]string{"a.json": bars, "bad.json": `{`, "c.json": bars})
	aCacheOfItsOwn(t)
	srv := serveLimited(t)
	o := parseObject(t, "--json", srv.chartshot("render", "a.json", "bad.json", "c.json", "-d", "out", "--fail-fast", "--json"))
	if o.Exit != exitcode.MalformedInput.Int() || len(o.Inputs) != 3 || len(o.Outputs) != 1 {
		t.Fatalf("%s", o.raw)
	}
	c := o.Inputs[2]
	if c.Result != report.ResultNotAsked || c.Exit != exitcode.MalformedInput || c.Error == nil ||
		c.Error.Code != report.CodeNotAsked || c.Error.Detail != "--fail-fast stopped the run at bad.json" {
		t.Errorf("c.json: %+v %+v", c, c.Error)
	}
	if charts, _, _ := srv.counts(); charts != 1 {
		t.Errorf("%d asked for", charts)
	}
	// Without it, c.json is drawn.
	if r := srv.chartshot("render", "a.json", "bad.json", "c.json", "-d", "out"); r.code != 3 || r.stdout != native("out/a.png\nout/c.png\n") {
		t.Errorf("%+v", r)
	}
}

// The day's charts running out part way says which were drawn and which
// were not, and asks for no more.
func TestTheDaysChartsRunningOutStopsTheRun(t *testing.T) {
	inTempDir(t, nil)
	aCacheOfItsOwn(t)
	srv := serveLimited(t)
	srv.left = 2
	names := options(t, 5)
	r := srv.chartshot(append([]string{"render", "-d", "out"}, names...)...)
	if r.code != exitcode.Limit.Int() || r.stdout != native("out/c01.png\nout/c02.png\n") {
		t.Fatalf("%+v", r)
	}
	for _, want := range []string{
		"chartshot render c03.json: Out of charts for today: without an account, an address draws 100 charts a day (quota_exhausted)\n",
		"chartshot render c04.json: Not asked for: the run stopped at c03.json: Out of charts for today (not_asked)\n",
		"run it again once that is fixed: --changed skips each image already drawn\n",
		"chartshot render: drew 2 of 5; 1 failed: c03.json; 2 not asked: c04.json, c05.json\n",
	} {
		if !strings.Contains(r.stderr, want) {
			t.Errorf("stderr lacks %q:\n%s", want, r.stderr)
		}
	}
	if strings.Contains(r.stderr, "asked for a wait") {
		t.Errorf("waited for the day to end:\n%s", r.stderr)
	}
	if charts, _, _ := srv.counts(); charts != 2 {
		t.Errorf("%d drawn", charts)
	}
}

// --changed skips an image drawn from what would be sent now, by a hash
// of it kept beside the images (t242): a fresh checkout gives every file
// one time, and by file time alone it redrew all or nothing. With no
// record of an image, it goes by file time, and keeps one.
func TestChangedSkipsWhatIsDrawnAsBefore(t *testing.T) {
	inTempDir(t, map[string]string{"a.json": bars, "b.json": bars})
	aCacheOfItsOwn(t)
	srv := serveLimited(t)
	run := func(more ...string) result {
		return srv.chartshot(append([]string{"render", "a.json", "b.json", "-d", "out", "--changed"}, more...)...)
	}
	if r := run(); r.code != 0 || r.stdout != native("out/a.png\nout/b.png\n") {
		t.Fatalf("first: %+v", r)
	}
	record, err := os.ReadFile(filepath.Join("out", ".chartshot-drawn.json"))
	if err != nil || !strings.Contains(string(record), `"a.png": "sha256:`) || !strings.Contains(string(record), `"about": "what chartshot render --changed drew each image here from`) {
		t.Fatalf("the record: %s %v", record, err)
	}
	// Every input newer than its image, as in a fresh checkout: none
	// is drawn, as what would be sent is what drew each.
	later := time.Now().Add(time.Hour)
	for _, in := range []string{"a.json", "b.json"} {
		if err := os.Chtimes(in, later, later); err != nil {
			t.Fatal(err)
		}
	}
	if r := run(); r != (result{0, "", "chartshot render: drew 0 of 2; 2 unchanged, sent as when drawn\n"}) {
		t.Errorf("a checkout: %+v", r)
	}
	// An input edited, and a setting that changes the image: drawn.
	if err := os.WriteFile("a.json", []byte(strings.Replace(bars, "[", "[ ", 1)+" "), 0o644); err != nil {
		t.Fatal(err)
	}
	if r := run(); r != (result{0, "", "chartshot render: drew 0 of 2; 2 unchanged, sent as when drawn\n"}) {
		t.Errorf("space alone is no change to what is sent: %+v", r)
	}
	if err := os.WriteFile("a.json", []byte(strings.Replace(bars, `"bar"`, `"line"`, 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	if r := run(); r != (result{0, native("out/a.png\n"), "chartshot render: drew 1 of 2; 1 unchanged, sent as when drawn\n"}) {
		t.Errorf("edited: %+v", r)
	}
	if r := run("-w", "800"); r.stdout != native("out/a.png\nout/b.png\n") {
		t.Errorf("wider: %+v", r)
	}
	// An image gone is drawn.
	if err := os.Remove(filepath.Join("out", "b.png")); err != nil {
		t.Fatal(err)
	}
	o := parseObject(t, "--json", run("-w", "800", "--json"))
	if o.Exit != 0 || len(o.Outputs) != 1 || o.Inputs[0].Result != report.ResultUnchanged || o.Inputs[0].Why != report.UnchangedSent || o.Inputs[1].Output != native("out/b.png") {
		t.Errorf("gone: %s", o.raw)
	}
	// With no record, by file time, and the record is made.
	if err := os.Remove(filepath.Join("out", ".chartshot-drawn.json")); err != nil {
		t.Fatal(err)
	}
	earlier := time.Now().Add(-time.Hour)
	for _, in := range []string{"a.json", "b.json"} {
		if err := os.Chtimes(in, earlier, earlier); err != nil {
			t.Fatal(err)
		}
	}
	if r := run("-w", "800"); r != (result{0, "", "chartshot render: drew 0 of 2; 2 unchanged by file time, with no record yet of what drew them\n"}) {
		t.Errorf("no record: %+v", r)
	}
	if r := run("-w", "800"); r != (result{0, "", "chartshot render: drew 0 of 2; 2 unchanged, sent as when drawn\n"}) {
		t.Errorf("recorded: %+v", r)
	}
	// One input, with -o, as a Makefile's rule would ask.
	srv.chartshot("render", "b.json", "-o", "b.png", "--changed")
	if r := srv.chartshot("render", "b.json", "-o", "b.png", "--changed"); r.code != 0 || r.stdout != "" {
		t.Errorf("one: %+v", r)
	}
	if charts, _, _ := srv.counts(); charts != 7 {
		t.Errorf("%d drawn", charts)
	}
}

// A run in which no input can be read asks the server nothing, not even
// its capabilities for the pace.
func TestARunWithNothingToSendSendsNothing(t *testing.T) {
	inTempDir(t, map[string]string{"bad.json": "{"})
	aCacheOfItsOwn(t)
	srv := serveLimited(t)
	r := srv.chartshot("render", "missing.json", "bad.json", "-d", "out")
	if r.code != exitcode.MalformedInput.Int() || r.stdout != "" ||
		!strings.HasSuffix(r.stderr, "chartshot render: drew 0 of 2; 2 failed: missing.json, bad.json\n") {
		t.Errorf("%+v", r)
	}
	if charts, refused, caps := srv.counts(); charts+refused+caps != 0 {
		t.Errorf("%d, %d, %d requests", charts, refused, caps)
	}
}

// native is text holding paths written with /, with this system's
// separator, as chartshot prints them.
func native(s string) string { return filepath.FromSlash(s) }

// jsonString is s as JSON writes it.
func jsonString(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}

// planJobs refuses `-o -` for what --changed needs, and only under
// --changed: the case says so itself, not the order of those above it.
func TestPlanJobsRefusesStdoutOnlyUnderChanged(t *testing.T) {
	jobs, bad := planJobs([]string{"a.json"}, batch{out: "-"}, &chartOptions{}, false)
	if bad != "" || len(jobs) != 1 || jobs[0].dest.path != "-" {
		t.Errorf("-o -: %+v, %q", jobs, bad)
	}
	if _, bad := planJobs([]string{"a.json"}, batch{out: "-", changed: true}, &chartOptions{}, false); !strings.Contains(bad, "`-o -` writes no file") {
		t.Errorf("--changed -o -: %q", bad)
	}
}

// A worker that waited its turn sends nothing when, in the wait, another
// stopped the run at an input before its own: checked only before the
// wait, it sent after the day's charts were known to be spent (t96). One
// that stopped at an input after it stops nothing before it, so the run
// reads as it would with one job.
func TestAStopInThePacesWaitIsHeeded(t *testing.T) {
	inTempDir(t, map[string]string{"a.json": bars, "b.json": bars})
	aCacheOfItsOwn(t)
	spent := report.Input{Input: "a.json", Result: report.ResultFailed, Exit: exitcode.Limit,
		Error: &report.Error{Code: "quota_exhausted", Title: "Out of charts for today"}}
	for _, c := range []struct {
		name          string
		draw, stopper int
		sent          int
		result, why   string
	}{
		{"after the stop", 1, 0, 0, report.ResultNotAsked, "the run stopped at a.json: Out of charts for today"},
		{"before the stop", 0, 1, 1, report.ResultFailed, ""},
	} {
		srv := serveRecorded(t, "quota_exhausted.byhand")
		inv := &Invocation{Command: &renderCommand, Env: Env{Getenv: func(k string) string {
			if k == api.EnvBaseURL {
				return srv.url
			}
			return ""
		}}}
		client, bad := (&netOptions{timeout: seconds(30 * time.Second), noRetry: true}).client(inv)
		if bad != nil {
			t.Fatal(bad.Error)
		}
		jobs := []job{{input: "a.json", dest: destination{path: "a.png", format: "png"}}, {input: "b.json", dest: destination{path: "b.png", format: "png"}}}
		run := &batchRun{ctx: context.Background(), inv: inv, c: client, chart: &chartOptions{}, b: batch{jobs: 2}, jobs: jobs,
			rows: make([]report.Input, 2), drawn: make([]report.Report, 2)}
		run.rows[c.stopper] = spent
		// A pace of one at once, spent: the next waits, and in the wait
		// the other worker stops the run.
		p := newPacer(Env{Sleep: func(context.Context, time.Duration) error {
			run.stop.set(c.stopper, &run.rows[c.stopper], jobs[c.stopper].input)
			return nil
		}}, 6, 1)
		_ = p.wait(context.Background())
		run.pace = func() *pacer { return p }
		run.draw(c.draw)
		row := run.rows[c.draw]
		if sent := len(srv.requests()); sent != c.sent || row.Result != c.result || c.why != "" && (row.Error == nil || row.Error.Detail != c.why) {
			t.Errorf("%s: %d sent, row %+v %+v", c.name, sent, row, row.Error)
		}
	}
}

// --dark draws each input a second time under the dark theme, into a
// file named -dark beside the first, and --html prints the tag for
// them (t130): what url --dark gives for links, for files.
func TestRenderDrawsADarkTwinAndPrintsTheMarkup(t *testing.T) {
	titled := `{"title":{"text":"Sales by quarter"},` + bars[1:]
	inTempDir(t, map[string]string{"sales.json": bars, "hello.mmd": helloDiagram, "untitled.json": `{"option": ` + bars + `, "width": 300}`,
		"titled.json": titled, "slide.json": `{"option": ` + titled + `, "locale": "de", "width": 960, "height": 540}`})
	srv := serveRecorded(t, "render_clean")
	r := srv.chartshot("render", "sales.json", "--dark", "--dark-bg", "#0d1117", "-w", "300", "-h", "200")
	if r != (result{0, "sales.png\nsales-dark.png\n", ""}) {
		t.Fatalf("%+v", r)
	}
	// The run asks for the server's pace first, then draws the two.
	sent := slices.DeleteFunc(srv.requests(), func(r sentRequest) bool { return r.path != "/v1/chart" })
	if len(sent) != 2 || strings.Contains(sent[0].body, `"theme"`) || !strings.HasSuffix(sent[1].body, `"theme":"dark","background":"#0d1117"}`) {
		t.Errorf("sent %+v", sent)
	}
	for _, name := range []string{"sales.png", "sales-dark.png"} {
		if _, err := os.Stat(name); err != nil {
			t.Error(err)
		}
	}
	// --bg transparent is the dark one's ground too, where --dark-bg names
	// none; a colour stays the light one's, and is said to (t463).
	clear := serveRecorded(t, "render_clean")
	if r := clear.chartshot("render", "sales.json", "--dark", "--bg", "transparent"); r.code != 0 || r.stderr != "" {
		t.Errorf("--bg transparent: %+v", r)
	}
	sent = slices.DeleteFunc(clear.requests(), func(r sentRequest) bool { return r.path != "/v1/chart" })
	if len(sent) != 2 || !strings.Contains(sent[0].body, `"background":"transparent"`) || !strings.HasSuffix(sent[1].body, `"theme":"dark","background":"transparent"}`) {
		t.Errorf("--bg transparent sent %+v", sent)
	}
	white := serveRecorded(t, "render_clean")
	r = white.chartshot("render", "sales.json", "--dark", "--bg", "#fff")
	if r.code != 0 || r.stderr != "chartshot render: --bg #fff is the light image's ground, and the dark one keeps the dark theme's: --dark-bg names its own\n" {
		t.Errorf("--bg #fff: %+v", r)
	}
	sent = slices.DeleteFunc(white.requests(), func(r sentRequest) bool { return r.path != "/v1/chart" })
	if len(sent) != 2 || !strings.HasSuffix(sent[1].body, `"theme":"dark"}`) {
		t.Errorf("--bg #fff sent %+v", sent)
	}

	r = srv.chartshot("render", "sales.json", "-d", "img", "--dark", "--html", "--alt", "Sales & costs")
	if !strings.HasPrefix(r.stdout, `<picture><source media="(prefers-color-scheme: dark)" srcset="img/sales-dark.png"><img src="img/sales.png" width="`) ||
		!strings.HasSuffix(r.stdout, `" alt="Sales &amp; costs"></picture>`+"\n") || r.code != 0 {
		t.Errorf("--html --dark: %+v", r)
	}
	if r = srv.chartshot("render", "sales.json", "--html"); !strings.HasPrefix(r.stdout, `<img src="sales.png" width="`) || strings.Contains(r.stdout, "picture") {
		t.Errorf("--html alone: %+v", r)
	}
	// --src names the images as a page finds them: one in -d's
	// directory, a site that serves them from a path of its own (t246).
	if r = srv.chartshot("render", "sales.json", "-d", "img", "--dark", "--html", "--src", "."); !strings.HasPrefix(r.stdout,
		`<picture><source media="(prefers-color-scheme: dark)" srcset="sales-dark.png"><img src="sales.png" width="`) {
		t.Errorf("--html --src .: %+v", r)
	}
	if r = srv.chartshot("render", "sales.json", "-d", "img", "--html", "--src", "/img/charts/"); !strings.HasPrefix(r.stdout, `<img src="/img/charts/sales.png" width="`) {
		t.Errorf("--html --src /img/charts/: %+v", r)
	}
	// With no --alt the text is the option's title, then the server's
	// words for what was drawn (t327); and a file that carries its
	// settings has its option a level down (t142): every one csv wrote
	// with a size or a locale was Chart.
	if r = srv.chartshot("render", "titled.json", "slide.json", "untitled.json", "-d", "img", "--html"); r.code != 0 ||
		!strings.Contains(r.stdout, `<img src="img/titled.png" `) || strings.Count(r.stdout, ` alt="Sales by quarter. `+cleanDescribed+`">`) != 2 ||
		!strings.Contains(r.stdout, ` alt="`+cleanDescribed+`">`+"\n") {
		t.Errorf("--html, each its title: %+v", r)
	}

	for argv, want := range map[string]string{
		"render sales.json --dark-bg #000":           "--dark-bg is the background of --dark's image: give --dark with it",
		"render sales.json --src img":                "--src is where --html's tags find the images: give --html with it",
		"render sales.json --alt x":                  "--alt is the text of --html's image: give --html with it",
		"render sales.json --dark -o -":              "--dark, --narrow and --html are of image files",
		"render hello.mmd --txt --dark":              "--txt and --ansi draw text",
		"render - --dark -o a.png":                   "--dark and --narrow draw their input again, and stdin is read once",
		"render sales.json --dark --theme dark":      "leave out --theme",
		"render sales.json hello.mmd --html --alt x": "--alt is one image's text, and several are drawn",
	} {
		if r := srv.chartshot(strings.Fields(argv)...); r.code != exitUsage || r.stdout != "" || !strings.Contains(r.stderr, want) {
			t.Errorf("%s: %+v\nwant stderr holding %q", argv, r, want)
		}
	}
}

// --dark-source FILE draws --dark's image from a file of its own, under
// the dark theme (t295): a diagram with classDefs of its own for a dark
// ground, where the one source drawn twice had the light one's. It is
// named for the input, as --dark's is, implies --dark, and is one
// input's: several are refused, as a pair of a chart and a diagram is.
func TestRenderDrawsTheDarkImageFromASourceOfItsOwn(t *testing.T) {
	dark := "sequenceDiagram\n    %%{init: {'themeVariables': {'actorBkg': '#222'}}}%%\n    Alice->>Bob: Hello\n"
	inTempDir(t, map[string]string{"hello.mmd": helloDiagram, "hello-night.mmd": dark, "sales.json": bars, "sales-night.json": `{"title":{"text":"night"},` + bars[1:]})
	srv := serveDiagram(t, "validate_diagram_clean")
	r := srv.chartshot("render", "hello.mmd", "--dark-source", "hello-night.mmd", "--html")
	if r.code != 0 || !strings.HasPrefix(r.stdout, `<picture><source media="(prefers-color-scheme: dark)" srcset="hello-dark.png"><img src="hello.png" `) {
		t.Fatalf("%+v", r)
	}
	var drawn []sentRequest
	for _, s := range srv.requests() {
		if s.path == "/v1/diagram" {
			drawn = append(drawn, s)
		}
	}
	if len(drawn) != 2 || strings.Contains(drawn[0].body, "#222") || strings.Contains(drawn[0].body, `"theme"`) ||
		!strings.Contains(drawn[1].body, "#222") || !strings.Contains(drawn[1].body, `"theme":"dark"`) {
		t.Errorf("drawn %+v", drawn)
	}

	charts := serveRecorded(t, "render_clean")
	if r := charts.chartshot("render", "sales.json", "--dark-source", "sales-night.json"); r != (result{0, "sales.png\nsales-dark.png\n", ""}) {
		t.Errorf("a chart: %+v", r)
	}
	if sent := charts.requests(); len(sent) < 2 || !strings.Contains(sent[len(sent)-1].body, `"night"`) || strings.Contains(sent[len(sent)-2].body, `"night"`) {
		t.Errorf("sent %+v", sent)
	}

	for argv, want := range map[string]string{
		"render hello.mmd sales.json --dark-source hello-night.mmd": "--dark-source is the dark image's own file of one input, and 2 were given: render each pair in a call of its own",
		"render hello.mmd --dark-source sales-night.json":           "--dark-source sales-night.json and hello.mmd are drawn as a pair, and one is a diagram, the other a chart: give two of a kind",
		"render hello.mmd --dark-source -":                          "--dark-source is a file, and stdin is the input's alone",
		"render hello.mmd --dark-source hello-night.mmd --txt":      "--txt and --ansi draw text",
	} {
		if r := srv.chartshot(strings.Fields(argv)...); r.code != exitUsage || r.stdout != "" || !strings.Contains(r.stderr, want) {
			t.Errorf("%s: %+v\nwant stderr holding %q", argv, r, want)
		}
	}
}

// --table lays --html's tags out in a table (t160): a row a name, csv
// -d's sparkline and number tile of a column in one, named as the
// column; the columns line up where a row lacks one.
func TestRenderLaysTheTilesOutAsATable(t *testing.T) {
	spark := `{"series":[{"name":"p95 (ms)","type":"line","data":[1,2]}]}`
	tile := `{"option":{"title":{"text":"2.6M"}},"width":200,"height":60}`
	inTempDir(t, map[string]string{"t/p95-ms.json": spark, "t/p95-ms-number.json": tile, "t/auth-number.json": tile, "t/sales.json": bars})
	srv := serveRecorded(t, "render_clean")
	r := srv.chartshot("render", "t/auth-number.json", "t/p95-ms-number.json", "t/p95-ms.json", "t/sales.json", "-d", "t", "--html", "--table")
	lines := strings.Split(strings.TrimSuffix(r.stdout, "\n"), "\n")
	if r.code != 0 || len(lines) != 6 || lines[0] != "<table>" || lines[5] != "</table>" {
		t.Fatalf("%+v", r)
	}
	// A row of headings (t206): a chart's and a number's, where they are
	// not all csv's sparklines and tiles.
	if lines[1] != `<thead><tr><th scope="col">Name</th><th scope="col">Chart</th><th scope="col">Number</th></tr></thead>` {
		t.Errorf("headings: %s", lines[1])
	}
	for n, want := range []string{
		`<tr><th scope="row">auth</th><td></td><td><img src="t/auth-number.png" width="`,
		`<tr><th scope="row">p95 (ms)</th><td><img src="t/p95-ms.png" width="`,
		`<tr><th scope="row">sales</th><td><img src="t/sales.png" width="`,
	} {
		if !strings.HasPrefix(lines[n+2], want) || !strings.HasSuffix(lines[n+2], "</td></tr>") || strings.Count(lines[n+2], "<td>") != 2 {
			t.Errorf("row %d: %s\nwant it to start %s", n, lines[n+2], want)
		}
	}
	// The sparkline's text is its column's, with no title to give it,
	// then what the server says was drawn.
	if !strings.Contains(lines[3], `alt="p95 (ms). `+cleanDescribed+`"></td><td><img src="t/p95-ms-number.png" width="160" height="100" alt="2.6M. `+cleanDescribed+`"></td></tr>`) {
		t.Errorf("p95's row: %s", lines[3])
	}
	r = srv.chartshot("render", "t/p95-ms.json", "t/p95-ms-number.json", "-d", "t", "--dark", "--html", "--table")
	if r.code != 0 || strings.Count(r.stdout, "<picture>") != 2 || !strings.Contains(r.stdout, `<td><picture><source media="(prefers-color-scheme: dark)" srcset="t/p95-ms-number-dark.png">`) {
		t.Errorf("--dark: %+v", r)
	}
	if r := srv.chartshot("render", "t/sales.json", "--table"); r.code != exitUsage || !strings.Contains(r.stderr, "--table lays --html's tags out in a table: give --html with it") {
		t.Errorf("no --html: %+v", r)
	}
}

// --headings names --table's columns, and --classes writes --dark's two
// images, each with its class, in place of a <picture> (t287): a page
// with its own theme switch, or a light part and a dark one, picks the
// image by its class, where a <picture> follows the reader's system.
// Without it, each such page is written by hand.
func TestRenderTableTakesItsHeadingsAndTheImagesTheirClasses(t *testing.T) {
	spark := `{"series":[{"name":"p95 (ms)","type":"line","data":[1,2]}]}`
	tile := `{"option":{"title":{"text":"2.6M"}},"width":200,"height":60}`
	inTempDir(t, map[string]string{"t/p95-ms.json": spark, "t/p95-ms-number.json": tile})
	srv := serveRecorded(t, "render_clean")
	r := srv.chartshot("render", "t/p95-ms.json", "t/p95-ms-number.json", "-d", "t", "--html", "--table", "--headings", "Service, Last 24h ,Requests")
	if !strings.Contains(r.stdout, `<thead><tr><th scope="col">Service</th><th scope="col">Last 24h</th><th scope="col">Requests</th></tr></thead>`) {
		t.Errorf("--headings: %+v", r)
	}
	r = srv.chartshot("render", "t/p95-ms.json", "-d", "t", "--dark", "--html", "--classes", "light-only,dark-only")
	if r.code != 0 || strings.Contains(r.stdout, "<picture>") || !strings.HasPrefix(r.stdout, `<img class="light-only" src="t/p95-ms.png" width="`) ||
		!strings.Contains(r.stdout, `><img class="dark-only" src="t/p95-ms-dark.png" width="`) {
		t.Errorf("--classes: %+v", r)
	}
	r = srv.chartshot("render", "t/p95-ms.json", "t/p95-ms-number.json", "-d", "t", "--dark", "--html", "--table", "--classes", "light-only,dark-only")
	if strings.Count(r.stdout, `class="dark-only"`) != 2 || strings.Contains(r.stdout, "<picture>") {
		t.Errorf("--classes in a table: %+v", r)
	}
	for argv, want := range map[string]string{
		"t/p95-ms.json t/p95-ms-number.json --html --table --headings Service,Trend": "--headings gives 2, and the table has 3 columns, the names, then charts and number tiles: give one for each, in that order",
		"t/p95-ms.json --html --headings Service,Trend":                              "--headings are --table's, over its columns: give --html --table with it",
		"t/p95-ms.json --html --classes a,b":                                         "--classes are the classes of --dark's two images in --html's tags: give --dark and --html with it",
		"t/p95-ms.json --dark --html --classes light-only":                           "--classes is the light image's class, a comma, then the dark one's",
	} {
		if r := srv.chartshot(append([]string{"render", "-d", "t"}, strings.Fields(argv)...)...); r.code != exitUsage || !strings.Contains(r.stderr, want) {
			t.Errorf("%s: %+v\nwant %q", argv, r, want)
		}
	}
}

// csv -d's sparklines and tiles say their numbers, and the order of
// their columns, which render --table keeps (t206): a run's table was
// in the alphabet's order, as DIR/*.json is, its tiles' text the
// rounded 13.2M and its sparklines' a name, with no row of headings.
func TestCSVsTilesSayTheirNumbersAndTheirOrder(t *testing.T) {
	const status = "time,zeta,gateway,auth\n2026-12-01 00:00,100,1500000,30\n2026-12-01 00:05,120,1600000,32\n2026-12-01 00:10,90,1400000,\n"
	inTempDir(t, map[string]string{"status.csv": status})
	srv := serveRecorded(t, "render_clean")
	if r := srv.chartshot("csv", "status.csv", "--type", "sparkline", "-d", "t"); r.code != 0 || strings.Contains(r.stdout, "order.txt") ||
		!strings.Contains(r.stderr, "chartshot csv: "+filepath.Join("t", "order.txt")+" keeps the columns' order, which render --table's rows keep") {
		t.Fatalf("sparklines: %+v", r)
	}
	if r := srv.chartshot("csv", "status.csv", "--type", "number", "-d", "t"); r.code != 0 {
		t.Fatalf("tiles: %+v", r)
	}
	if order, _ := os.ReadFile(filepath.Join("t", "order.txt")); string(order) != "zeta\ngateway\nauth\n" {
		t.Errorf("order.txt: %q", order)
	}
	r := srv.chartshot("render", "t/auth.json", "t/auth-number.json", "t/gateway.json", "t/gateway-number.json", "t/zeta.json", "t/zeta-number.json", "-d", "t", "--html", "--table")
	lines := strings.Split(r.stdout, "\n")
	// The order csv -d wrote is said in --json's notes, and not on
	// stderr, where every run of the documented command said it (t364).
	if r.code != 0 || len(lines) < 5 || strings.Contains(r.stderr, "the rows are in the order") {
		t.Fatalf("%+v", r)
	}
	if j := srv.chartshot("render", "t/auth.json", "t/auth-number.json", "t/gateway.json", "t/gateway-number.json", "t/zeta.json", "t/zeta-number.json", "-d", "t", "--html", "--table", "--json"); !strings.Contains(j.stdout, `"the rows are in the order t/order.txt gives, as csv -d wrote it, not as given: edit it for another"`) {
		t.Errorf("--json's notes: %s", j.stdout)
	}
	if lines[1] != `<thead><tr><th scope="col">Name</th><th scope="col">Trend</th><th scope="col">Sum</th></tr></thead>` {
		t.Errorf("headings: %s", lines[1])
	}
	for n, name := range []string{"zeta", "gateway", "auth"} {
		if !strings.HasPrefix(lines[n+2], `<tr><th scope="row">`+name+"</th>") {
			t.Errorf("row %d: %s, want %s's", n, lines[n+2], name)
		}
	}
	for _, alt := range []string{
		`alt="gateway by time, 2026-12-01 00:00 to 2026-12-01 00:10: between 1,400,000 and 1,600,000, the last 1,400,000"`,
		`alt="gateway: 4,500,000, the sum of its 3 rows"`,
		`alt="auth: 62, the sum of its 2 rows"`,
	} {
		if !strings.Contains(r.stdout, alt) {
			t.Errorf("no %s in %s", alt, r.stdout)
		}
	}
	// A name order.txt leaves out comes after those it names; and where
	// the files come in its order, nothing is said.
	if err := os.WriteFile(filepath.Join("t", "order.txt"), []byte("auth\nzeta\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	r = srv.chartshot("render", "t/gateway.json", "t/zeta.json", "t/auth.json", "-d", "t", "--html", "--table")
	if rows := strings.Split(r.stdout, "\n"); len(rows) < 5 || !strings.Contains(rows[2], ">auth<") || !strings.Contains(rows[3], ">zeta<") || !strings.Contains(rows[4], ">gateway<") {
		t.Errorf("a name left out: %s", r.stdout)
	}
	r = srv.chartshot("render", "t/auth.json", "t/zeta.json", "-d", "t", "--html", "--table")
	if strings.Contains(r.stderr, "order.txt") {
		t.Errorf("in its order already: %s", r.stderr)
	}
	// A sparkline beside another chart: the column is of charts.
	if err := os.WriteFile(filepath.Join("t", "other.json"), []byte(bars), 0o644); err != nil {
		t.Fatal(err)
	}
	r = srv.chartshot("render", "t/zeta.json", "t/other.json", "-d", "t", "--html", "--table")
	if !strings.Contains(r.stdout, `<th scope="col">Name</th><th scope="col">Chart</th></tr>`) {
		t.Errorf("a sparkline and a chart: %s", r.stdout)
	}
	// --mean's and --last's tiles are headed so; a given --alt is each one's.
	if r := srv.chartshot("csv", "status.csv", "--type", "number", "--last", "-d", "t"); r.code != 0 {
		t.Fatalf("--last: %+v", r)
	}
	r = srv.chartshot("render", "t/zeta-number.json", "t/auth-number.json", "-d", "t", "--html", "--table")
	if !strings.Contains(r.stdout, `<th scope="col">Newest</th>`) || !strings.Contains(r.stdout, `alt="auth: 32, the newest, at 2026-12-01 00:05"`) {
		t.Errorf("--last: %s", r.stdout)
	}
	if r := srv.chartshot("render", "t/zeta-number.json", "-d", "t", "--html", "--table", "--alt", "Requests"); !strings.Contains(r.stdout, `alt="Requests"`) {
		t.Errorf("--alt: %s", r.stdout)
	}
}

// --narrow draws each input again at a phone's size, into NAME-narrow,
// and --html's <picture> gives a screen 480 pixels wide or less that
// one, at its own size; with --dark, four images, the narrow dark one's
// source first (t285), where otherwise one option is drawn at a desk's
// width and a phone's and the markup that picks by width is written by
// hand. A narrow
// drawing's warnings say its width: one option may crowd at 360 where
// it did not at 720.
func TestRenderDrawsANarrowTwinForAPhone(t *testing.T) {
	inTempDir(t, map[string]string{"sales.json": `{"option": ` + bars + `, "width": 720}`})
	srv := serveRecorded(t, "render_clean")
	r := srv.chartshot("render", "sales.json", "--narrow", "360x480")
	if r != (result{0, "sales.png\nsales-narrow.png\n", ""}) {
		t.Fatalf("%+v", r)
	}
	sent := slices.DeleteFunc(srv.requests(), func(r sentRequest) bool { return r.path != "/v1/chart" })
	if len(sent) != 2 || !strings.Contains(sent[0].body, `"width":720,`) || !strings.Contains(sent[1].body, `"width":360,"height":480,`) {
		t.Errorf("sent %+v", sent)
	}
	// --narrow-set edits the narrow drawing's option alone, after --set's:
	// a phone's shorter title from the same file (t374).
	srv = serveRecorded(t, "render_clean")
	r = srv.chartshot("render", "sales.json", "--narrow", "360", "--set", "title.text=Sales by region, 2026", "--narrow-set", "title.text=Sales, 2026", "--narrow-set", "legend.show=false")
	sent = slices.DeleteFunc(srv.requests(), func(r sentRequest) bool { return r.path != "/v1/chart" })
	if r.code != 0 || len(sent) != 2 || !strings.Contains(sent[0].body, `"text":"Sales by region, 2026"`) || strings.Contains(sent[0].body, `"show":false`) ||
		!strings.Contains(sent[1].body, `"text":"Sales, 2026"`) || !strings.Contains(sent[1].body, `"legend":{"show":false}`) {
		t.Errorf("--narrow-set: %+v\nsent %+v", r, sent)
	}
	if err := os.WriteFile("hello.mmd", []byte(helloDiagram), 0o644); err != nil {
		t.Fatal(err)
	}
	if r := srv.chartshot("render", "hello.mmd", "--narrow", "360", "--narrow-set", "a=1"); r.code != exitUsage || !strings.Contains(r.stderr, "--narrow-set puts a key into a chart's option, and hello.mmd is a diagram") {
		t.Errorf("a diagram: %+v", r)
	}

	r = srv.chartshot("render", "sales.json", "-d", "img", "--dark", "--narrow", "360", "--html")
	for _, want := range []string{
		`<picture><source media="(prefers-color-scheme: dark) and (max-width: 480px)" srcset="img/sales-narrow-dark.png" width="`,
		`"><source media="(max-width: 480px)" srcset="img/sales-narrow.png" width="`,
		`"><source media="(prefers-color-scheme: dark)" srcset="img/sales-dark.png"><img src="img/sales.png" width="`,
	} {
		if !strings.Contains(r.stdout, want) || r.code != 0 {
			t.Errorf("--dark --narrow --html: %+v\nwant %s", r, want)
		}
	}
	for _, name := range []string{"img/sales.png", "img/sales-dark.png", "img/sales-narrow.png", "img/sales-narrow-dark.png"} {
		if _, err := os.Stat(name); err != nil {
			t.Error(err)
		}
	}
	r = srv.chartshot("render", "sales.json", "-d", "img", "--dark", "--narrow", "360", "--html", "--classes", "light-only,dark-only")
	if !strings.HasPrefix(r.stdout, `<picture><source media="(max-width: 480px)" srcset="img/sales-narrow.png" width="`) ||
		!strings.Contains(r.stdout, `<img class="light-only" src="img/sales.png"`) ||
		!strings.Contains(r.stdout, `</picture><picture><source media="(max-width: 480px)" srcset="img/sales-narrow-dark.png" width="`) ||
		!strings.Contains(r.stdout, `<img class="dark-only" src="img/sales-dark.png"`) {
		t.Errorf("--classes --narrow: %+v", r)
	}

	// In a table, a row a name still: the narrow images are its tags'.
	r = srv.chartshot("render", "sales.json", "-d", "img", "--narrow", "360", "--html", "--table")
	if strings.Count(r.stdout, "<tr>") != 2 || !strings.Contains(r.stdout, `srcset="img/sales-narrow.png"`) {
		t.Errorf("--table --narrow: %+v", r)
	}

	srv = serveRecorded(t, "render_warnings")
	if r := srv.chartshot("render", "sales.json", "--narrow", "360"); r.code != exitcode.Warnings.Int() || !strings.Contains(r.stderr, "at 360 wide: ") {
		t.Errorf("a narrow drawing's warnings: %+v", r)
	}
	for argv, want := range map[string]string{
		"render sales.json --narrow 0":                      "option `--narrow` does not take \"0\"",
		"render sales.json --narrow 360x":                   "a width in pixels, 360, or a width and height, 360x640",
		"render - --narrow 360 -o a.png":                    "--dark and --narrow draw their input again, and stdin is read once",
		"render sales.json --narrow 360 --txt":              "--txt and --ansi draw text",
		"render sales.json --narrow-set a=1":                "--narrow-set sets a key of --narrow's drawing alone: give --narrow with it",
		"render sales.json --narrow 360 --narrow-set title": "--narrow-set takes PATH=VALUE",
	} {
		if r := srv.chartshot(strings.Fields(argv)...); r.code != exitUsage || !strings.Contains(r.stderr, want) {
			t.Errorf("%s: %+v\nwant stderr holding %q", argv, r, want)
		}
	}
}

// A pair is tagged whole or not at all (t354). With its dark image
// refused, --html printed the light one's <img> alone, so a page made of
// stdout showed a light chart to a reader in the dark; and the error
// named the input alone, never the dark image that failed.
func TestRenderHTMLLeavesOutAPairWhoseTwinFailed(t *testing.T) {
	inTempDir(t, map[string]string{"sales.json": bars, "costs.json": `{"title":{"text":"Costs"},` + bars[1:]})
	clean, refused := apitest.Load(t, "render_clean"), apitest.Load(t, "bad_parameter")
	srv := &recorded{}
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if strings.Contains(string(body), `"theme":"dark"`) && !strings.Contains(string(body), "Costs") {
			refused.Write(w)
			return
		}
		clean.Write(w)
	}))
	t.Cleanup(fake.Close)
	srv.url = fake.URL

	r := srv.chartshot("render", "sales.json", "costs.json", "-d", "img", "--dark", "--html")
	if r.code != exitcode.Refused.Int() || strings.Contains(r.stdout, "img/sales") ||
		!strings.HasPrefix(r.stdout, `<picture><source media="(prefers-color-scheme: dark)" srcset="img/costs-dark.png"><img src="img/costs.png"`) {
		t.Errorf("the pair with its twin refused is left out, the other kept: %+v", r)
	}
	// stderr names a file by the system's path, img\sales.png on Windows;
	// the page's tags by the web's.
	for _, want := range []string{
		"chartshot render sales.json (img/sales-dark.png): A parameter is wrong: ",
		"chartshot render: drew 3 of 4; 1 failed: sales.json (img/sales-dark.png)\n",
		"chartshot render: no tag for img/sales.png: img/sales-dark.png was not drawn, and a pair is tagged whole or not at all\n",
	} {
		if want = filepath.FromSlash(want); !strings.Contains(r.stderr, want) {
			t.Errorf("stderr names the dark image that failed, and the tag left out: %q\nwant %q", r.stderr, want)
		}
	}
	// --json's top error names it too; its inputs are as they were.
	r = srv.chartshot("render", "sales.json", "costs.json", "-d", "img", "--dark", "--html", "--json")
	var o struct {
		Error  report.Error
		Inputs []map[string]any
	}
	if err := json.Unmarshal([]byte(r.stdout), &o); err != nil || !strings.HasPrefix(o.Error.Detail, filepath.FromSlash("sales.json (img/sales-dark.png): ")) ||
		len(o.Inputs) != 4 || o.Inputs[1]["input"] != "sales.json" || o.Inputs[1]["twin"] != nil {
		t.Errorf("--json: %v: %s", err, r.stdout)
	}
}

// A warning of --dark's second drawing says that it is the dark one's:
// the same words twice read as one warning said twice.
func TestADarkTwinsWarningsSayTheyAreTheDarkOnes(t *testing.T) {
	inTempDir(t, map[string]string{"sales.json": bars})
	srv := serveRecorded(t, "render_warnings")
	r := srv.chartshot("render", "sales.json", "--dark")
	if r.code != exitcode.Warnings.Int() || strings.Count(r.stderr, darkSaid) == 0 || strings.Count(r.stderr, "sales.json") < 2 {
		t.Errorf("%+v", r)
	}
	light, _, _ := strings.Cut(r.stderr, darkSaid)
	if !strings.Contains(light, "warning sales.json") {
		t.Errorf("the light one's warnings come first, as they are: %q", r.stderr)
	}
}

// An image --changed does not draw again keeps its width and height in
// its tag, and its alt text, as when it was drawn (t353): the record kept
// a hash alone, and a second run's tags had no size, so a page showed a
// --dpr 2 PNG at twice its size, and each alt was the title, or Chart.
// Its tags are the first run's, <picture> and all.
func TestChangedTagsKeepTheSizeOfWhatIsNotDrawn(t *testing.T) {
	inTempDir(t, map[string]string{"a.json": bars, "b.json": bars})
	aCacheOfItsOwn(t)
	srv := serveLimited(t)
	for _, more := range [][]string{{"--html"}, {"--html", "--dark"}, {"--html", "--table"}} {
		args := append([]string{"render", "a.json", "b.json", "-d", "out", "--changed"}, more...)
		first := srv.chartshot(args...)
		again := srv.chartshot(args...)
		if first.code != 0 || !strings.Contains(first.stdout, ` width="`) || again.stdout != first.stdout || !strings.Contains(again.stderr, "unchanged") {
			t.Errorf("%s:\nfirst %+v\nagain %+v", strings.Join(more, " "), first, again)
		}
		if err := os.RemoveAll("out"); err != nil {
			t.Fatal(err)
		}
	}
}

// An image's size is read off its file as a tag gives it: a PNG's or a
// GIF's pixels over the ratio they were drawn at, an SVG's own.
func TestSizeOnDiskIsTheSizeAnImageShowsAt(t *testing.T) {
	dir := t.TempDir()
	png := []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\x0dIHDR")
	png = binary.BigEndian.AppendUint32(png, 400)
	png = binary.BigEndian.AppendUint32(png, 120)
	gif := binary.LittleEndian.AppendUint16([]byte("GIF89a"), 600)
	gif = binary.LittleEndian.AppendUint16(gif, 400)
	for name, c := range map[string]struct {
		data   string
		ratio  float64
		w, h   int
		reason string
	}{
		"a.png":    {string(png), 2, 200, 120 / 2, "--dpr 2"},
		"b.png":    {string(png), 1, 400, 120, "the server's 1"},
		"c.gif":    {string(gif), 1, 600, 400, "a GIF"},
		"d.svg":    {`<svg xmlns="http://www.w3.org/2000/svg" stroke-width="3" width="600" height="400" viewBox="0 0 600 400"><rect width="9" height="9"/></svg>`, 2, 600, 400, "an SVG, whatever the ratio"},
		"e.svg":    {`<?xml version="1.0"?><svg height="300px" width="500px">`, 1, 500, 300, "px"},
		"f.txt":    {"a chart as text", 1, 0, 0, "no image"},
		"none.png": {"", 1, 0, 0, "no file"},
	} {
		path := filepath.Join(dir, name)
		if name != "none.png" {
			if err := os.WriteFile(path, []byte(c.data), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		if w, h := sizeOnDisk(path, c.ratio); w != c.w || h != c.h {
			t.Errorf("%s (%s): %d by %d, want %d by %d", name, c.reason, w, h, c.w, c.h)
		}
	}
	for body, want := range map[string]float64{
		`{"option":{},"pixelRatio":2}`: 2,
		`{"source":"graph LR"}`:        1,
		`{"option":{},"pixelRatio":0}`: 1,
	} {
		if got := ratioSent([]byte(body)); got != want {
			t.Errorf("%s: %v, want %v", body, got, want)
		}
	}
}

// A chart whose every warning is of its colours is drawn as asked, and
// the line after them says so, where "not as asked" was read as wrong on
// every render that checked its colours (t364); one warning of another
// kind brings the old line back. A render of several says the same of
// its own warnings.
func TestWarningsOfColoursAloneSayTheChartDrawsAsAsked(t *testing.T) {
	inTempDir(t, map[string]string{"a.json": bars, "b.json": bars})
	colours := `"warnings":[{"severity":"warning","path":"title[0].text","message":"'Hi' in #dddddd on #ffffff contrasts 1.36:1, under 4.5:1","code":"W1212"},` +
		`{"severity":"warning","path":"series[1]","message":"#2ca02c looks like series[0]'s #d62728 under deuteranopia (green-blind)","code":"W1211"},` +
		`{"severity":"warning","path":"series[0].label","message":"xAxis[0]'s split line shows through '38'; set label.backgroundColor to cover it, or xAxis[0].splitLine.show to false","code":"W1217"}]`
	warned := apitest.Load(t, "render_warnings")
	coloured := warned
	coloured.Body = bytes.Replace(warned.Body, []byte(`"warnings":[{"severity":"warning","path":"series[0].itemStyle.color","message":"'#zz' is not a recognised colour","code":"W1003"},{"severity":"warning","path":"bogus","message":"unknown key ignored","code":"W1001"}]`), []byte(colours), 1)
	if bytes.Equal(coloured.Body, warned.Body) {
		t.Fatal("the recording's warnings were not replaced")
	}
	if r := serveAnswers(t, coloured).chartshot("render", "a.json", "--check-colors"); r.code != 4 || !strings.HasSuffix(r.stderr, colourHint) {
		t.Errorf("colours: %+v", r)
	}
	if r := serveAnswers(t, coloured, warned).chartshot("render", "a.json", "b.json"); r.code != 4 || !strings.Contains(r.stderr, warningsHint) {
		t.Errorf("colours and another: %+v", r)
	}
	if r := serveAnswers(t, coloured).chartshot("render", "a.json", "b.json", "--check-colors"); r.code != 4 || !strings.Contains(r.stderr, colourHint) {
		t.Errorf("several, colours: %+v", r)
	}
}

// A render of several diagrams says their smallest text in one line, the
// least and where, in place of one for each image and each theme; one
// diagram's drawings say each their own (t329), and --json's notes keep
// each (t364).
func TestSeveralDiagramsSayTheirSmallestTextInOneLine(t *testing.T) {
	inTempDir(t, map[string]string{"a.mmd": helloDiagram, "b.mmd": helloDiagram})
	big := apitest.Load(t, "diagram_png")
	small := big
	small.Body = bytes.Replace(big.Body, []byte(`"smallestText":16`), []byte(`"smallestText":9.5`), 1)
	// The run asks the server's capabilities first, then draws each input
	// and its dark twin.
	r := serveAnswers(t, big, big, big, big, small).chartshot("render", "a.mmd", "b.mmd", "--dark")
	if r.code != 0 || r.stderr != "chartshot render: the smallest text of the 4 images shows at 9.5 to 16 CSS pixels, the least in b.mmd under the dark theme; --json says each\n" {
		t.Errorf("--dark: %+v", r)
	}
	if r := serveAnswers(t, big).chartshot("render", "a.mmd", "b.mmd"); r.stderr != "chartshot render: the smallest text of each of the 2 images shows at 16 CSS pixels\n" {
		t.Errorf("alike: %+v", r)
	}
	j := serveAnswers(t, big).chartshot("render", "a.mmd", "b.mmd", "--json")
	if strings.Count(j.stdout, "its smallest text shows at 16 CSS pixels") != 2 {
		t.Errorf("--json: %s", j.stdout)
	}
}
