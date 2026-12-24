package api

import (
	"bytes"
	"context"
	"errors"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/kmoneil/chartshot-cli/internal/api/apitest"
)

// seen is one request as the fake server received it.
type seen struct {
	method, path string
	header       http.Header
	body         string
}

// fake is a server that answers with recordings, in order, one a request,
// repeating the last, and keeps what it was sent. The client it returns
// never really sleeps: its waits are kept instead.
type fake struct {
	t      *testing.T
	client *Client
	mu     sync.Mutex
	seen   []seen
	slept  []time.Duration
	waits  []Wait
}

func serve(t *testing.T, names ...string) *fake {
	t.Helper()
	f := &fake{t: t}
	answers := make([]apitest.Recording, len(names))
	for i, n := range names {
		answers[i] = apitest.Load(t, n)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		f.mu.Lock()
		f.seen = append(f.seen, seen{r.Method, r.URL.Path, r.Header.Clone(), string(body)})
		a := answers[min(len(f.seen), len(answers))-1]
		f.mu.Unlock()
		a.Write(w)
	}))
	t.Cleanup(srv.Close)
	f.client = New(srv.URL, UserAgent("test"))
	f.client.Sleep = func(_ context.Context, d time.Duration) error {
		f.slept = append(f.slept, d)
		return nil
	}
	f.client.OnWait = func(w Wait) { f.waits = append(f.waits, w) }
	return f
}

func intp(n int) *int           { return &n }
func floatp(f float64) *float64 { return &f }

const bars = `{"xAxis":{"type":"category","data":["a","b","c"]},"yAxis":{},"series":[{"type":"bar","data":[3,1,2]}]}`

var ctx = context.Background()

func TestRenderSendsWhatWasAskedAndReadsTheImage(t *testing.T) {
	f := serve(t, "render_clean")
	// Written oddly on purpose: the option goes compact, the space between
	// its parts taken out and a string's own kept, and nothing else touched
	// (t236: indenting by 4 had put 420 points past the server's 16 KB).
	option := "  {\"series\" : [ {\"type\":\"bar\", \"name\": \"a  b\",\n\t\"data\":[3,1,2.50]} ] }\n"
	a, err := f.client.Render(ctx, Request{Option: []byte(option), Width: intp(160), Height: intp(100)})
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(a.Image, []byte("\x89PNG\r\n\x1a\n")) {
		t.Errorf("the image does not open as a PNG: % x", a.Image[:min(8, len(a.Image))])
	}
	if a.Format() != "png" || a.Width != 160 || a.Height != 100 || a.PixelRatio != 1 || len(a.Warnings) != 0 {
		t.Errorf("answer: %s %dx%d@%g, %d warnings", a.Format(), a.Width, a.Height, a.PixelRatio, len(a.Warnings))
	}
	if len(f.seen) != 1 {
		t.Fatalf("%d requests, want 1", len(f.seen))
	}
	got := f.seen[0]
	if got.method != "POST" || got.path != "/v1/chart" {
		t.Errorf("sent %s %s", got.method, got.path)
	}
	want := `{"option":{"series":[{"type":"bar","name":"a  b","data":[3,1,2.50]}]},"width":160,"height":100}`
	if got.body != want {
		t.Errorf("body:\n%s\nwant:\n%s", got.body, want)
	}
	for k, v := range map[string]string{
		"Content-Type": "application/json",
		"Accept":       "application/json",
		"User-Agent":   UserAgent("test"),
	} {
		if got.header.Get(k) != v {
			t.Errorf("%s: %q, want %q", k, got.header.Get(k), v)
		}
	}
	if got.header.Get("Authorization") != "" {
		t.Error("a key was sent, and there are none yet")
	}
}

func TestRenderCarriesEveryWarning(t *testing.T) {
	a, err := serve(t, "render_warnings").client.Render(ctx, Request{Option: []byte(bars)})
	if err != nil {
		t.Fatal(err)
	}
	// A chart's warning has its kind's code since chartshot/t166.
	want := []Warning{
		{Severity: "warning", Path: "series[0].itemStyle.color", Message: "'#zz' is not a recognised colour", Code: "W1003"},
		{Severity: "warning", Path: "bogus", Message: "unknown key ignored", Code: "W1001"},
	}
	if a.Description != "Bar chart, 2 bars: highest b 2, lowest a 1." {
		t.Errorf("description %q", a.Description)
	}
	if len(a.Warnings) != len(want) {
		t.Fatalf("%d warnings, want %d: %+v", len(a.Warnings), len(want), a.Warnings)
	}
	for i := range want {
		if a.Warnings[i] != want[i] {
			t.Errorf("warning %d: %+v, want %+v", i, a.Warnings[i], want[i])
		}
	}
}

func TestRenderSVG(t *testing.T) {
	f := serve(t, "render_svg")
	a, err := f.client.Render(ctx, Request{
		Option: []byte(bars), Width: intp(160), Height: intp(100),
		PixelRatio: floatp(2), Format: "svg", Theme: "dark", Background: "transparent", CheckColors: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(a.Image, []byte("<svg")) || a.Format() != "svg" || a.PixelRatio != 2 {
		t.Errorf("answer: format %q, ratio %g, opens %q", a.Format(), a.PixelRatio, a.Image[:min(20, len(a.Image))])
	}
	want := `{"option":` + bars + `,"width":160,"height":100,"pixelRatio":2,"format":"svg","theme":"dark","background":"transparent","checkColors":true}`
	if f.seen[0].body != want {
		t.Errorf("body:\n%s\nwant:\n%s", f.seen[0].body, want)
	}
}

// A chart's entry played: a GIF is "gif", and an animated PNG is "png",
// whose media type it shares, its frames in its acTL (t337).
func TestRenderPlayed(t *testing.T) {
	f := serve(t, "render_gif")
	a, err := f.client.Render(ctx, Request{Option: []byte(bars), Width: intp(160), Height: intp(100), Format: "gif", Plays: intp(1)})
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(a.Image, []byte("GIF89a")) || a.Format() != "gif" || a.MimeType != "image/gif" {
		t.Errorf("answer: format %q (%s), opens %q", a.Format(), a.MimeType, a.Image[:min(8, len(a.Image))])
	}
	// One play is no loop block, which is what plays forever.
	if bytes.Contains(a.Image, []byte("NETSCAPE2.0")) {
		t.Error("the GIF asked to play once loops")
	}
	if want := `{"option":` + bars + `,"width":160,"height":100,"format":"gif","plays":1}`; f.seen[0].body != want {
		t.Errorf("body:\n%s\nwant:\n%s", f.seen[0].body, want)
	}
	a, err = serve(t, "render_apng").client.Render(ctx, Request{Option: []byte(bars), Format: "apng"})
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(a.Image, []byte("\x89PNG\r\n\x1a\n")) || a.Format() != "png" || !bytes.Contains(a.Image, []byte("acTL")) {
		t.Errorf("animated PNG: format %q, %d bytes, acTL %v", a.Format(), len(a.Image), bytes.Contains(a.Image, []byte("acTL")))
	}
}

func TestValidate(t *testing.T) {
	f := serve(t, "validate_clean")
	v, err := f.client.Validate(ctx, Request{Option: []byte(bars)})
	if err != nil || !v.OK || len(v.Warnings) != 0 {
		t.Errorf("clean: %+v, %v", v, err)
	}
	if f.seen[0].path != "/v1/validate" || f.seen[0].body != `{"option":`+bars+`}` {
		t.Errorf("sent %s %s", f.seen[0].path, f.seen[0].body)
	}
	v, err = serve(t, "validate_warnings").client.Validate(ctx, Request{Option: []byte(bars)})
	if err != nil || !v.OK || len(v.Warnings) != 2 || v.Warnings[1].Path != "bogus" {
		t.Errorf("with warnings: %+v, %v", v, err)
	}
}

// Each answer carries the server's words for what it drew or would draw
// (chartshot/t168), which an image's alt text is made from (t327): none
// for an option or a diagram with an error in it.
func TestAnswersSayWhatWasDrawn(t *testing.T) {
	const clean = "Bar chart, 3 bars: highest a 3, lowest b 1."
	const sequence = "Sequence diagram: 2 participants (Alice and Bob), 2 messages."
	a, err := serve(t, "render_clean").client.Render(ctx, Request{Option: []byte(bars)})
	if err != nil || a.Description != clean {
		t.Errorf("render: %q, %v", a.Description, err)
	}
	v, err := serve(t, "validate_clean").client.Validate(ctx, Request{Option: []byte(bars)})
	if err != nil || v.Description != clean {
		t.Errorf("validate: %q, %v", v.Description, err)
	}
	d, err := serve(t, "diagram_png").client.RenderDiagram(ctx, DiagramRequest{Source: []byte(hello), Format: "png"})
	if err != nil || d.Description != sequence {
		t.Errorf("a diagram: %q, %v", d.Description, err)
	}
	if v, err = serve(t, "validate_diagram_clean").client.ValidateDiagram(ctx, DiagramRequest{Source: []byte(hello)}); err != nil || v.Description != sequence {
		t.Errorf("a diagram checked: %q, %v", v.Description, err)
	}
	if v, err = serve(t, "validate_diagram_error").client.ValidateDiagram(ctx, DiagramRequest{Source: []byte(hello)}); err != nil || v.Description != "" {
		t.Errorf("a diagram with an error: %q, %v", v.Description, err)
	}
}

func TestBody(t *testing.T) {
	cases := []struct {
		name string
		r    Request
		want string
	}{
		{"only the option", Request{Option: []byte(`{"a":1}`)}, `{"option":{"a":1}}`},
		{"what is not set is not sent", Request{Option: []byte(`{}`), Height: intp(300)}, `{"option":{},"height":300}`},
		{"a zero that was asked for is sent, for the server to refuse", Request{Option: []byte(`{}`), Width: intp(0), PixelRatio: floatp(0)}, `{"option":{},"width":0,"pixelRatio":0}`},
		{"a ratio with a fraction", Request{Option: []byte(`{}`), PixelRatio: floatp(1.5)}, `{"option":{},"pixelRatio":1.5}`},
		{"a name is quoted as JSON", Request{Option: []byte(`{}`), Theme: `da"rk`, Background: "#1e293b"}, `{"option":{},"theme":"da\"rk","background":"#1e293b"}`},
		{"no option at all is still JSON", Request{Option: []byte(" \n")}, `{"option":null}`},
		{"indenting is not sent", Request{Option: []byte("{\n    \"a\": [\n        1,\n        2\n    ]\n}\n")}, `{"option":{"a":[1,2]}}`},
	}
	for _, c := range cases {
		if got := string(c.r.body()); got != c.want {
			t.Errorf("%s:\n got %s\nwant %s", c.name, got, c.want)
		}
	}
}

// TestProblems reads every refusal the server has: the recorded ones, and
// the ones written by hand because nothing safe provokes them.
func TestProblems(t *testing.T) {
	cases := []struct {
		file       string
		status     int
		code       string
		detail     string // a part of it
		retryAfter int
	}{
		{"bad_parameter", 400, "bad_parameter", "width is a whole number of pixels, from 16 to 8192", 0},
		{"invalid_json", 400, "invalid_json", "line 1, column 22", 0},
		{"option_too_large", 413, "option_too_large", "room for an option of up to 65536 bytes", 0},
		{"option_too_complex", 413, "option_too_complex", "nested deeper than 32", 0},
		{"canvas_too_large", 422, "canvas_too_large", "4000 by 4000 pixels", 0},
		{"too_many_nodes", 422, "too_many_nodes", "200 nodes on this plan", 0},
		{"render_too_large.byhand", 422, "render_too_large", "256 MB", 0},
		{"render_timeout.byhand", 422, "render_timeout", "2000 ms", 0},
		{"render_failed.byhand", 500, "render_failed", "cannot draw part of this chart", 0},
		{"quota_exhausted.byhand", 429, "quota_exhausted", "100 charts a day", 3600},
	}
	for _, c := range cases {
		f := serve(t, c.file)
		f.client.Retries = 0
		_, err := f.client.Render(ctx, Request{Option: []byte(bars)})
		var p *Problem
		if !errors.As(err, &p) {
			t.Errorf("%s: got %T (%v), want a *Problem", c.file, err, err)
			continue
		}
		if p.Status != c.status || p.Code != c.code || p.RetryAfter != c.retryAfter {
			t.Errorf("%s: status %d, code %q, retry after %d; want %d, %q, %d", c.file, p.Status, p.Code, p.RetryAfter, c.status, c.code, c.retryAfter)
		}
		if !strings.Contains(p.Detail, c.detail) || p.Title == "" {
			t.Errorf("%s: title %q, detail %q; want the detail to hold %q", c.file, p.Title, p.Detail, c.detail)
		}
		if p.Type != "https://charts.littleguy.dev/docs/errors#"+c.code || p.RequestID != "recorded0request" {
			t.Errorf("%s: type %q, request id %q", c.file, p.Type, p.RequestID)
		}
		if !strings.Contains(p.Error(), c.code) || !strings.Contains(p.Error(), p.Title) {
			t.Errorf("%s: Error() is %q", c.file, p.Error())
		}
	}
}

func TestAProblemFromTheFrameworkHasNoCode(t *testing.T) {
	_, err := serve(t, "not_found").client.Render(ctx, Request{Option: []byte(bars)})
	var p *Problem
	if !errors.As(err, &p) || p.Status != 404 || p.Code != "" || p.Title != "Not Found" {
		t.Errorf("got %T %+v", err, err)
	}
}

func TestAShortWaitIsSatThroughAndTheRequestSentAgain(t *testing.T) {
	f := serve(t, "rate_limited", "render_clean")
	a, err := f.client.Render(ctx, Request{Option: []byte(bars)})
	if err != nil || a == nil {
		t.Fatalf("after one wait: %v", err)
	}
	if len(f.seen) != 2 || f.seen[0].body != f.seen[1].body {
		t.Errorf("%d requests, want the same one twice", len(f.seen))
	}
	if len(f.slept) != 1 || f.slept[0] != 2*time.Second {
		t.Errorf("slept %v, want the 2 s the server asked for", f.slept)
	}
	if len(f.waits) != 1 || f.waits[0].Try != 1 || f.waits[0].Of != DefaultRetries || f.waits[0].After != 2*time.Second || f.waits[0].Problem.Code != "rate_limited" {
		t.Errorf("OnWait was told %+v", f.waits)
	}

	// A busy server is waited on the same way.
	f = serve(t, "overloaded.byhand", "validate_clean")
	if _, err := f.client.Validate(ctx, Request{Option: []byte(bars)}); err != nil || len(f.seen) != 2 {
		t.Errorf("overloaded then clean: %v after %d requests", err, len(f.seen))
	}
}

// The edge in front of the server says its wait in its body's
// retry_after where its Retry-After header is missing (t422): the CLI
// read the header alone, took it for no wait and gave up, where a
// second more would have drawn.
func TestTheEdgesWaitInItsBodyIsSatThrough(t *testing.T) {
	f := serve(t, "edge_rate_limited.byhand", "render_clean")
	if _, err := f.client.Render(ctx, Request{Option: []byte(bars)}); err != nil {
		t.Fatalf("after the edge's wait: %v", err)
	}
	if len(f.slept) != 1 || f.slept[0] != 10*time.Second {
		t.Errorf("slept %v, want the 10 s the body asked for", f.slept)
	}
	for body, want := range map[string]int{`{"retry_after":2.5}`: 3, `{"retry_after":0}`: 0, `{"retry_after":"soon"}`: 0, `{"retry_after":-4}`: 0, `{}`: 0} {
		if got := bodyWait([]byte(body)); got != want {
			t.Errorf("%s: %d, want %d", body, got, want)
		}
	}
}

func TestWaitingHasAnEnd(t *testing.T) {
	f := serve(t, "rate_limited")
	_, err := f.client.Render(ctx, Request{Option: []byte(bars)})
	var p *Problem
	if !errors.As(err, &p) || p.Code != "rate_limited" || p.RetryAfter != 2 {
		t.Fatalf("got %v, want the server's rate_limited with its wait", err)
	}
	if len(f.seen) != 1+DefaultRetries || len(f.slept) != DefaultRetries {
		t.Errorf("%d requests and %d waits; want %d and %d", len(f.seen), len(f.slept), 1+DefaultRetries, DefaultRetries)
	}

	f = serve(t, "rate_limited")
	f.client.Retries = 0
	if _, err := f.client.Render(ctx, Request{Option: []byte(bars)}); err == nil || len(f.seen) != 1 || len(f.slept) != 0 {
		t.Errorf("with no retries: %v after %d requests and %d waits", err, len(f.seen), len(f.slept))
	}
}

func TestOnlyAShortWaitTheServerNamedIsSatThrough(t *testing.T) {
	for _, name := range []string{
		"quota_exhausted.byhand", // an hour is the caller's to decide
		"render_failed.byhand",   // a failure that names no wait
		"bad_parameter",          // asking again changes nothing
		"html_502.byhand",        // not the server's answer at all
	} {
		f := serve(t, name)
		if _, err := f.client.Render(ctx, Request{Option: []byte(bars)}); err == nil {
			t.Errorf("%s: no error", name)
		}
		if len(f.seen) != 1 || len(f.slept) != 0 {
			t.Errorf("%s: %d requests and %d waits; want one request and no wait", name, len(f.seen), len(f.slept))
		}
	}
}

func TestAnInterruptedWaitStops(t *testing.T) {
	f := serve(t, "rate_limited")
	f.client.Sleep = func(context.Context, time.Duration) error { return context.Canceled }
	_, err := f.client.Render(ctx, Request{Option: []byte(bars)})
	var te *TransportError
	if !errors.As(err, &te) || !errors.Is(err, context.Canceled) || len(f.seen) != 1 {
		t.Errorf("got %T %v after %d requests", err, err, len(f.seen))
	}
}

// A call given a time in all sits through a wait only where the wait
// and room to draw after it fit in what is left, by the client's clock;
// else the refusal, its wait in it, is the answer at once (t307).
func TestACallGivenATimeWaitsOnlyWhereTheWaitFits(t *testing.T) {
	clocked := func(names ...string) *fake {
		f := serve(t, names...)
		at := time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC)
		f.client.Now = func() time.Time { return at }
		f.client.Sleep = func(_ context.Context, d time.Duration) error {
			f.slept = append(f.slept, d)
			at = at.Add(d)
			return nil
		}
		return f
	}
	render := func(f *fake, within time.Duration) error {
		ctx, cancel := f.client.WithinAfter(context.Background(), within, 0)
		defer cancel()
		_, err := f.client.Render(ctx, Request{Option: []byte(bars)})
		return err
	}
	// rate_limited asks for 2 s: with 2 s to draw, a call of 4 s has room.
	f := clocked("rate_limited", "render_clean")
	if err := render(f, 4*time.Second); err != nil || len(f.seen) != 2 || len(f.slept) != 1 {
		t.Errorf("4 s: %v after %d requests and %d waits", err, len(f.seen), len(f.slept))
	}
	f = clocked("rate_limited", "render_clean")
	err := render(f, 3*time.Second)
	var p *Problem
	if !errors.As(err, &p) || p.Code != "rate_limited" || p.RetryAfter != 2 || len(f.seen) != 1 || len(f.slept) != 0 || len(f.waits) != 0 {
		t.Errorf("3 s: %v after %d requests and %d waits; want the refusal at once", err, len(f.seen), len(f.slept))
	}
	// The first wait spends 2 s of 5, and the second no longer fits.
	f = clocked("rate_limited", "rate_limited", "render_clean")
	if err := render(f, 5*time.Second); !errors.As(err, &p) || len(f.seen) != 2 || len(f.slept) != 1 {
		t.Errorf("5 s: %v after %d requests and %d waits; want the second refusal", err, len(f.seen), len(f.slept))
	}
	f = clocked("rate_limited", "rate_limited", "render_clean")
	if err := render(f, 8*time.Second); err != nil || len(f.seen) != 3 || len(f.slept) != 2 {
		t.Errorf("8 s: %v after %d requests and %d waits", err, len(f.seen), len(f.slept))
	}
}

// A try gives up at what is left of a call's time where that is sooner
// than Timeout, and says which ran out.
func TestATryGivesUpAtTheTimeLeft(t *testing.T) {
	// A server that never answers, until the test is over: Close waits
	// for each handler to return.
	over := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.ReadAll(r.Body)
		select {
		case <-r.Context().Done():
		case <-over:
		}
	}))
	t.Cleanup(srv.Close)
	t.Cleanup(func() { close(over) })
	c := New(srv.URL, UserAgent("test"))
	for _, tc := range []struct {
		timeout, within time.Duration
		want            string
	}{
		{30 * time.Second, 150 * time.Millisecond, "within 150ms"},
		{100 * time.Millisecond, 9 * time.Second, "within 100ms"},
	} {
		c.Timeout = tc.timeout
		ctx, cancel := c.WithinAfter(context.Background(), tc.within, 0)
		began := time.Now()
		_, err := c.Validate(ctx, Request{Option: []byte(bars)})
		cancel()
		var te *TransportError
		if !errors.As(err, &te) || !strings.HasSuffix(te.Detail, tc.want) || time.Since(began) > 5*time.Second {
			t.Errorf("--timeout %s, within %s: %v after %s; want %q", tc.timeout, tc.within, err, time.Since(began), tc.want)
		}
	}
}

func TestAnAnswerThatIsNotTheServersIsNotAProblem(t *testing.T) {
	cases := []struct {
		file   string
		status int
		holds  string
	}{
		{"html_502.byhand", 502, `"charts.littleguy.dev | 502: Bad gateway"`},
		// A proxy's 403 page is not the server turning a key down.
		{"html_403.byhand", 403, `"Just a moment..."`},
	}
	for _, c := range cases {
		_, err := serve(t, c.file).client.Render(ctx, Request{Option: []byte(bars)})
		var te *TransportError
		if !errors.As(err, &te) {
			t.Errorf("%s: got %T (%v), want a *TransportError", c.file, err, err)
			continue
		}
		if te.Status != c.status || !strings.Contains(te.Detail, c.holds) || !strings.Contains(te.Detail, "not with an answer of chartshot's") {
			t.Errorf("%s: status %d, detail %q", c.file, te.Status, te.Detail)
		}
		if strings.ContainsAny(te.Detail, "\n<") {
			t.Errorf("%s: the page itself is in the detail: %q", c.file, te.Detail)
		}
	}
}

// handler is a client against a server that answers as fn says.
func handler(t *testing.T, fn http.HandlerFunc) (*Client, *int) {
	t.Helper()
	n := new(int)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*n++
		fn(w, r)
	}))
	t.Cleanup(srv.Close)
	return New(srv.URL, UserAgent("test")), n
}

func TestARedirectIsReportedAndNotFollowed(t *testing.T) {
	c, n := handler(t, func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "https://elsewhere.example/v1/chart", http.StatusMovedPermanently)
	})
	_, err := c.Render(ctx, Request{Option: []byte(bars)})
	var te *TransportError
	if !errors.As(err, &te) || te.Status != 301 || *n != 1 {
		t.Fatalf("got %T %v after %d requests", err, err, *n)
	}
	for _, part := range []string{"https://elsewhere.example/v1/chart", EnvBaseURL, "does not redirect"} {
		if !strings.Contains(te.Detail, part) {
			t.Errorf("detail lacks %q: %s", part, te.Detail)
		}
	}
}

func TestA200ThatIsNotAChartIsNotOne(t *testing.T) {
	c, _ := handler(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "<html><title>Welcome</title></html>")
	})
	_, err := c.Render(ctx, Request{Option: []byte(bars)})
	var te *TransportError
	if !errors.As(err, &te) || te.Status != 200 || !strings.Contains(te.Detail, `"Welcome"`) {
		t.Errorf("a page: got %T %v", err, err)
	}

	c, _ = handler(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"mimeType":"image/webp","image":"AAAA","warnings":[]}`)
	})
	_, err = c.Render(ctx, Request{Option: []byte(bars)})
	if !errors.As(err, &te) || !strings.Contains(te.Detail, "image/webp") {
		t.Errorf("a format this build cannot write: got %T %v", err, err)
	}
}

func TestNoAnswerInTime(t *testing.T) {
	release := make(chan struct{})
	c, _ := handler(t, func(http.ResponseWriter, *http.Request) { <-release })
	defer close(release)
	c.Timeout = 50 * time.Millisecond
	_, err := c.Render(ctx, Request{Option: []byte(bars)})
	var te *TransportError
	if !errors.As(err, &te) || te.Status != 0 || !strings.Contains(te.Detail, "no answer from 127.0.0.1") || !strings.Contains(te.Detail, "within 50ms") {
		t.Errorf("got %T %v", err, err)
	}
}

func TestNoServerThere(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	url := srv.URL
	srv.Close()
	_, err := New(url, UserAgent("test")).Validate(ctx, Request{Option: []byte(bars)})
	var te *TransportError
	if !errors.As(err, &te) || te.Status != 0 || !strings.Contains(te.Detail, "could not be reached") || te.Err == nil {
		t.Errorf("got %T %v", err, err)
	}
	if strings.Contains(te.Detail, "Post \"") {
		t.Errorf("the detail repeats the request line: %s", te.Detail)
	}
}

func TestAnInterruptStopsTheRequest(t *testing.T) {
	release := make(chan struct{})
	c, _ := handler(t, func(http.ResponseWriter, *http.Request) { <-release })
	defer close(release)
	cancelled, cancel := context.WithCancel(ctx)
	time.AfterFunc(30*time.Millisecond, cancel)
	_, err := c.Render(cancelled, Request{Option: []byte(bars)})
	var te *TransportError
	if !errors.As(err, &te) || !errors.Is(err, context.Canceled) || !strings.Contains(te.Detail, "interrupted") {
		t.Errorf("got %T %v", err, err)
	}
}

func TestAuthorizeSeesEveryRequestAndCanStopOne(t *testing.T) {
	f := serve(t, "rate_limited", "validate_clean")
	f.client.Authorize = func(r *http.Request) (string, error) {
		r.Header.Set("Authorization", "Bearer k")
		return "the test", nil
	}
	if _, err := f.client.Validate(ctx, Request{Option: []byte(bars)}); err != nil {
		t.Fatal(err)
	}
	for i, s := range f.seen {
		if s.header.Get("Authorization") != "Bearer k" {
			t.Errorf("request %d went without what Authorize added", i)
		}
	}

	f = serve(t, "validate_clean")
	refused := errors.New("no key over plain http")
	f.client.Authorize = func(*http.Request) (string, error) { return "", refused }
	if _, err := f.client.Validate(ctx, Request{Option: []byte(bars)}); !errors.Is(err, refused) || len(f.seen) != 0 {
		t.Errorf("got %v after %d requests; want Authorize's error and nothing sent", err, len(f.seen))
	}
}

func TestResolveBaseURL(t *testing.T) {
	good := map[string]string{
		"":                               DefaultBaseURL,
		"  ":                             DefaultBaseURL,
		"http://127.0.0.1:4000":          "http://127.0.0.1:4000",
		"http://127.0.0.1:4000/":         "http://127.0.0.1:4000",
		" https://charts.example ":       "https://charts.example",
		"https://example.com/chartshot/": "https://example.com/chartshot",
	}
	for in, want := range good {
		if got, err := ResolveBaseURL(in); err != nil || got != want {
			t.Errorf("ResolveBaseURL(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, in := range []string{
		"127.0.0.1:4000", "charts.littleguy.dev", "ftp://example.com", "https://", "http://[::1",
		"https://example.com?x=1", "https://example.com#top", "https://user:pass@example.com",
		"https://example.com?", "https://:4000",
		// Each with a password that is not to be said, whatever is wrong.
		"https://kevin:hunter2@charts.example", "kevin:hunter2@charts.example", "ftp://kevin:hunter2@charts.example", "https://hunter2@charts.example",
		"https://kevin:hunter2/a@charts.example", "https://kevin:hunter2#a@charts.example", "https://kevin:%zzhunter2@charts.example", "https://kevin:hunter2@", "https://a@hunter2@charts.example",
		"https://charts.example?key=hunter2", "https://charts.example/#hunter2", "https://charts.example:x?key=hunter2",
	} {
		got, err := ResolveBaseURL(in)
		if err == nil || got != "" || !strings.Contains(err.Error(), EnvBaseURL) {
			t.Errorf("ResolveBaseURL(%q) = %q, %v; want an error that names %s", in, got, err, EnvBaseURL)
		}
		if err != nil && strings.Contains(err.Error(), "hunter2") {
			t.Errorf("ResolveBaseURL(%q) says the password: %v", in, err)
		}
	}
}

func TestRetryAfter(t *testing.T) {
	now := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)
	cases := map[string]int{
		"":                              0,
		"2":                             2,
		" 3600 ":                        3600,
		"0":                             0,
		"-5":                            0,
		"soon":                          0,
		"Wed, 02 Dec 2026 12:00:20 GMT": 20,
		"Wed, 02 Dec 2026 11:59:00 GMT": 0,
		// Past 2^31 - 1 s, a wait is 2^31 - 1 s: a date in 2700 came back
		// as minus 292 years (t35), and 9223372037 s overflows as a
		// Duration.
		"Wed, 01 Oct 2700 00:00:00 GMT": maxDeltaSeconds,
		"2147483646":                    maxDeltaSeconds - 1,
		"2147483647":                    maxDeltaSeconds,
		"2147483648":                    maxDeltaSeconds,
		"9223372037":                    maxDeltaSeconds,
		"18446744074":                   maxDeltaSeconds,
		"99999999999999999999":          maxDeltaSeconds,
		"-99999999999999999999":         0,
	}
	for header, want := range cases {
		if got := retryAfter(header, now); got != want {
			t.Errorf("retryAfter(%q) = %d, want %d", header, got, want)
		}
	}
	if got := retryAfter("Wed, 02 Dec 2026 12:00:01 GMT", now.Add(600*time.Millisecond)); got != 1 {
		t.Errorf("a wait of 0.4 s reads as %d s, want 1", got)
	}
}

func TestExcerpt(t *testing.T) {
	cases := map[string]string{
		"<html><head><TITLE> 502 &amp; Bad\n gateway </TITLE></head></html>": `"502 & Bad gateway"`,
		"\n\n  upstream connect error  \nmore":                               `"upstream connect error"`,
		"":                                                                   "an empty body",
		" \n\t\n":                                                            "an empty body",
		"\xff\xfe\x00":                                                       "3 bytes that are not text",
		"<title></title>plain":                                               `"<title></title>plain"`,
		strings.Repeat("x", 200):                                             `"` + strings.Repeat("x", 120) + `"...`,
		"line with \x1b[31mcolour\x1b[0m end":                                `"line with \x1b[31mcolour\x1b[0m end"`,
		// Letters whose lowercase is shorter or longer move nothing: the
		// title is found where it is.
		strings.Repeat("İ", 10) + "<title>Gateway</title>": `"Gateway"`,
		strings.Repeat("Ⱥ", 10) + "<TITLE>Gateway</TITLE>": `"Gateway"`,
		"<title>İstanbul Ⱥ</title>":                        `"İstanbul Ⱥ"`,
	}
	for in, want := range cases {
		if got := excerpt([]byte(in)); got != want {
			t.Errorf("excerpt(%q) = %s, want %s", in, got, want)
		}
	}
}

func TestUserAgent(t *testing.T) {
	ua := UserAgent("0.1.0")
	if !strings.HasPrefix(ua, "chartshot-cli/0.1.0 (") || !strings.HasSuffix(ua, ")") || !strings.Contains(ua, "/") {
		t.Errorf("UserAgent = %q", ua)
	}
}

func TestARefusalSaysWhereTheKeySentCameFrom(t *testing.T) {
	f := serve(t, "unauthorized")
	f.client.Authorize = func(r *http.Request) (string, error) {
		r.Header.Set("Authorization", "Bearer k")
		return "CHARTSHOT_KEY", nil
	}
	_, err := f.client.Validate(ctx, Request{Option: []byte(bars)})
	var p *Problem
	if !errors.As(err, &p) || p.Status != http.StatusUnauthorized || p.KeyFrom != "CHARTSHOT_KEY" {
		t.Errorf("got %#v", err)
	}
	// With no key sent, it says none was.
	f = serve(t, "unauthorized")
	_, err = f.client.Validate(ctx, Request{Option: []byte(bars)})
	if !errors.As(err, &p) || p.KeyFrom != "" {
		t.Errorf("got %#v", err)
	}
}

// A short wait is one a 429 or a 503 names, of MaxWait or less, counted
// in seconds: 9223372037 s and 18446744074 s overflowed as a Duration into
// a wait of less than none and of 290 ms, and were sat through and asked
// again (t35).
func TestShortWait(t *testing.T) {
	for _, c := range []struct {
		status, after int
		want          bool
	}{
		{429, 1, true},
		{503, 10, true},
		{429, 11, false},
		{429, 0, false},
		{400, 5, false},
		{429, maxDeltaSeconds, false},
		// Past an int on 32-bit systems, where the largest int stands
		// in: min of constants is a constant, so this builds on both.
		{429, min(9223372037, math.MaxInt), false},
		{503, min(18446744074, math.MaxInt), false},
	} {
		p := &Problem{Status: c.status, RetryAfter: c.after}
		if got := p.shortWait(); got != c.want {
			t.Errorf("%d with Retry-After %d: shortWait %v, want %v", c.status, c.after, got, c.want)
		}
	}
}
