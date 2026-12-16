package cli

import (
	"context"
	"errors"
	"flag"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/kmoneil/chartshot-cli/internal/api"
	"github.com/kmoneil/chartshot-cli/internal/exitcode"
	"github.com/kmoneil/chartshot-cli/internal/report"
)

func TestFailureOfAProblemIsTheServersWords(t *testing.T) {
	rep := failure(&api.Problem{
		Type:   "https://charts.littleguy.dev/docs/errors#rate_limited",
		Title:  "Too many charts too fast",
		Status: 429, Detail: "this plan draws 30 charts a minute; try again in 2 s",
		Code: "rate_limited", RequestID: "abc", RetryAfter: 2,
	}, api.DefaultBaseURL)
	want := report.Error{
		Code: "rate_limited", Title: "Too many charts too fast",
		Detail: "this plan draws 30 charts a minute; try again in 2 s",
		Status: 429, RetryAfter: 2, Docs: "https://charts.littleguy.dev/docs/errors#rate_limited", RequestID: "abc",
	}
	if rep.Exit != exitcode.Limit || rep.Error == nil || *rep.Error != want {
		t.Errorf("exit %s, error %+v", rep.Exit.Name(), rep.Error)
	}
}

func TestFailureExitsAsTheTableSays(t *testing.T) {
	cases := []struct {
		err  error
		exit exitcode.Code
		code string
	}{
		{&api.Problem{Code: "bad_parameter", Status: 400, Title: "t"}, exitcode.Refused, "bad_parameter"},
		{&api.Problem{Code: "invalid_json", Status: 400, Title: "t"}, exitcode.MalformedInput, "invalid_json"},
		{&api.Problem{Code: "quota_exhausted", Status: 429, Title: "t"}, exitcode.Limit, "quota_exhausted"},
		{&api.Problem{Code: "render_failed", Status: 500, Title: "t"}, exitcode.Unavailable, "render_failed"},
		// A code this build has never heard of goes by its status.
		{&api.Problem{Code: "key_revoked", Status: 401, Title: "t"}, exitcode.Auth, "key_revoked"},
		// The framework's own problems have no code; the status names them.
		{&api.Problem{Type: "about:blank", Status: 404, Title: "Not Found"}, exitcode.Refused, "http_404"},
		{&api.TransportError{Detail: "example.com could not be reached"}, exitcode.Unavailable, report.CodeNetwork},
		{&api.TransportError{Status: 502, Detail: "the server answered 502 Bad Gateway"}, exitcode.Unavailable, report.CodeBadAnswer},
		// A proxy's 403 page is not a key refused.
		{&api.TransportError{Status: 403, Detail: "the server answered 403 Forbidden"}, exitcode.Unavailable, report.CodeBadAnswer},
		{errors.New("something else"), exitcode.Unavailable, report.CodeNetwork},
	}
	for _, c := range cases {
		rep := failure(c.err, api.DefaultBaseURL)
		if rep.Exit != c.exit || rep.Error == nil || rep.Error.Code != c.code {
			t.Errorf("%v: exit %s, error %+v; want %s, %s", c.err, rep.Exit.Name(), rep.Error, c.exit.Name(), c.code)
			continue
		}
		wantHint := ""
		switch {
		case c.exit == exitcode.Auth:
			wantHint = "no key was sent; give one in CHARTSHOT_KEY"
		case c.code == report.CodeNetwork:
			wantHint = proxyHint(api.DefaultBaseURL)
		}
		if rep.Error.Title == "" || rep.Error.Hint != wantHint {
			t.Errorf("%v: title %q, hint %q", c.err, rep.Error.Title, rep.Error.Hint)
		}
	}
	about := failure(&api.Problem{Type: "about:blank", Status: 404, Title: "Not Found"}, api.DefaultBaseURL)
	if about.Error.Docs != "" {
		t.Errorf("about:blank is not a page to send a reader to: %q", about.Error.Docs)
	}
}

func TestFailureSaysWhenAnotherServerWasAsked(t *testing.T) {
	rep := failure(&api.TransportError{Detail: "127.0.0.1:4000 could not be reached"}, "http://127.0.0.1:4000")
	if want := "CHARTSHOT_URL is set, and points chartshot at http://127.0.0.1:4000"; rep.Error.Hint != want {
		t.Errorf("hint %q, want %q", rep.Error.Hint, want)
	}
	// The server's own refusal needs no such line: it was reached.
	if rep := failure(&api.Problem{Code: "bad_parameter", Status: 400}, "http://127.0.0.1:4000"); rep.Error.Hint != "" {
		t.Errorf("a refusal was given the hint %q", rep.Error.Hint)
	}
}

// askTable holds a command that validates one fixed option, to test what
// every command that asks the server shares: the address, the options,
// the wait line.
func askTable() []Command {
	return []Command{{
		Name:    "ask",
		Summary: "a command for the tests",
		Help:    "Asks the server about one small chart.",
		Bind: func(fs *flag.FlagSet) Run {
			net := bindNet(fs)
			return func(ctx context.Context, inv *Invocation) report.Report {
				c, bad := net.client(inv)
				if bad != nil {
					return *bad
				}
				c.Timeout = min(c.Timeout, 5*time.Second)
				v, err := c.Validate(ctx, api.Request{Option: []byte(`{"series":[]}`)})
				if err != nil {
					return failure(err, c.BaseURL)
				}
				if !v.OK {
					return report.Report{Exit: exitcode.MalformedInput}
				}
				return report.Report{Text: "ok " + c.Timeout.String() + "\n"}
			}
		},
	}}
}

// askWith runs `ask` against a server that answers each request as the
// next of answers says (the last repeating), and returns how many
// requests it got.
func askWith(t *testing.T, answers []func(http.ResponseWriter), argv ...string) (result, int) {
	t.Helper()
	r, n, _ := askWaiting(t, answers, argv...)
	return r, n
}

// askWaiting is askWith on a clock of its own, which never really waits:
// it returns each wait the run asked of it too.
func askWaiting(t *testing.T, answers []func(http.ResponseWriter), argv ...string) (result, int, []time.Duration) {
	t.Helper()
	var waits []time.Duration
	n := 0
	var agent string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		agent = r.Header.Get("User-Agent")
		answers[min(n, len(answers)-1)](w)
		n++
	}))
	defer srv.Close()
	var out, errb strings.Builder
	code := run(context.Background(), append([]string{"ask"}, argv...), Env{
		Stdin:  strings.NewReader(""),
		Stdout: &out,
		Stderr: &errb,
		Getenv: func(k string) string {
			if k == api.EnvBaseURL {
				return srv.URL + "/"
			}
			return ""
		},
		Sleep: func(ctx context.Context, d time.Duration) error {
			waits = append(waits, d)
			return ctx.Err()
		},
	}, askTable())
	if n > 0 && !strings.HasPrefix(agent, "chartshot-cli/") {
		t.Errorf("the server was called by %q", agent)
	}
	return result{code, out.String(), errb.String()}, n, waits
}

func clean(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "application/json")
	_, _ = io.WriteString(w, `{"ok":true,"warnings":[]}`)
}

func busy(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "application/problem+json")
	w.Header().Set("Retry-After", "1")
	w.WriteHeader(http.StatusServiceUnavailable)
	_, _ = io.WriteString(w, `{"type":"https://charts.littleguy.dev/docs/errors#overloaded","title":"Busy, try again in a moment","status":503,"detail":"every renderer is busy; try again in a moment","code":"overloaded","request_id":"r1"}`)
}

func TestTheServerIsTheOneTheEnvironmentNames(t *testing.T) {
	r, n := askWith(t, []func(http.ResponseWriter){clean})
	if r.code != 0 || r.stdout != "ok 5s\n" || r.stderr != "" || n != 1 {
		t.Errorf("%+v after %d requests", r, n)
	}
}

func TestTimeoutIsSecondsOrATimeWithItsUnit(t *testing.T) {
	for argv, want := range map[string]string{
		"--timeout 2":     "ok 2s\n",
		"--timeout 1.5":   "ok 1.5s\n",
		"--timeout 800ms": "ok 800ms\n",
		"--timeout=3s":    "ok 3s\n",
	} {
		if r, _ := askWith(t, []func(http.ResponseWriter){clean}, strings.Fields(argv)...); r.stdout != want {
			t.Errorf("ask %s: %+v, want %q", argv, r, want)
		}
	}
	for _, bad := range []string{"soon", "0", "-3", "-2s"} {
		r, n := askWith(t, []func(http.ResponseWriter){clean}, "--timeout", bad)
		if r.code != exitUsage || n != 0 || !strings.Contains(r.stderr, "option `--timeout` does not take") {
			t.Errorf("ask --timeout %s: %+v after %d requests", bad, r, n)
		}
	}
}

// The wait is the run's clock's, as the pacer's is, so this takes no
// second of its own (t41).
func TestAWaitIsSaidOnStderrAndNotUnderJSON(t *testing.T) {
	r, n, waits := askWaiting(t, []func(http.ResponseWriter){busy, clean})
	if r.code != 0 || n != 2 || r.stdout != "ok 5s\n" || len(waits) != 1 || waits[0] != time.Second {
		t.Fatalf("%+v after %d requests, waits %v", r, n, waits)
	}
	if want := "chartshot ask: the server asked for a wait of 1s; asking again after it (1 of 2)\n"; r.stderr != want {
		t.Errorf("stderr %q, want %q", r.stderr, want)
	}

	r, n = askWith(t, []func(http.ResponseWriter){busy, clean}, "--json")
	if o := parseObject(t, "ask --json", r); o.Exit != 0 || n != 2 {
		t.Errorf("%+v after %d requests", o, n)
	}
}

func TestNoRetryAsksOnce(t *testing.T) {
	r, n := askWith(t, []func(http.ResponseWriter){busy, clean}, "--no-retry")
	if r.code != exitcode.Unavailable.Int() || n != 1 || r.stdout != "" {
		t.Fatalf("%+v after %d requests", r, n)
	}
	want := "chartshot ask: Busy, try again in a moment: every renderer is busy; try again in a moment (overloaded)\n" +
		"try again in 1 s\n" +
		"see https://charts.littleguy.dev/docs/errors#overloaded\n" +
		"request r1\n"
	if r.stderr != want {
		t.Errorf("stderr:\n%s\nwant:\n%s", r.stderr, want)
	}
}

func TestAnAddressThatIsNotOneIsAUsageError(t *testing.T) {
	var out, errb strings.Builder
	code := run(context.Background(), []string{"ask"}, Env{
		Stdout: &out, Stderr: &errb,
		Getenv: func(string) string { return "charts.littleguy.dev" },
	}, askTable())
	if code != exitUsage || out.String() != "" {
		t.Errorf("exit %d, stdout %q", code, out.String())
	}
	for _, part := range []string{"CHARTSHOT_URL is \"charts.littleguy.dev\"", "http:// or https://", "unset CHARTSHOT_URL to use https://charts.littleguy.dev"} {
		if !strings.Contains(errb.String(), part) {
			t.Errorf("stderr lacks %q:\n%s", part, errb.String())
		}
	}
}

// A refusal whose detail says what was wrong and not what to change has a
// line under it that does (t10: canvas_too_large came with nothing to
// go on).
func TestARefusalSaysWhatToChange(t *testing.T) {
	for _, name := range []string{"canvas_too_large", "option_too_large", "option_too_complex", "render_too_large.byhand", "render_timeout.byhand"} {
		code := strings.TrimSuffix(name, ".byhand")
		inTempDir(t, map[string]string{"option.json": bars})
		r := serveRecorded(t, name).chartshot("render", "option.json", "-o", "chart.png")
		lines := strings.Split(r.stderr, "\n")
		if len(lines) < 2 || !strings.HasSuffix(lines[0], "("+code+")") || lines[1] != hints[code] {
			t.Errorf("%s: %q", code, r.stderr)
		}
	}
	// The memory a render takes is its pixels alone, not its points nor,
	// since the engine's t638, its grids: a figure of four panels at
	// 4110 by 1649 was refused where the hint said to draw fewer points
	// (t305, t328, t332).
	if h := hints["render_too_large"]; !strings.Contains(h, "--dpr") || strings.Contains(h, "grids") || strings.Contains(h, "points") {
		t.Errorf("render_too_large: %q", h)
	}
}

// The edge's 429, past 150 requests in 10 s from one address, is a
// rate_limited problem with Retry-After: 10 since chartshot/t162 (t336):
// its words are kept, its wait is waited out as the server's own is,
// and it points at the docs' rate_limited, which its about:blank does
// not.
func TestTheEdgesRateLimitIsAWaitLikeTheServers(t *testing.T) {
	edge := func(w http.ResponseWriter) {
		// As the edge sent it, 2026-12-14.
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Retry-After", "10")
		w.WriteHeader(http.StatusTooManyRequests)
		_, _ = io.WriteString(w, `{"type":"about:blank","title":"Too Many Requests","status":429,"code":"rate_limited","detail":"too many requests came from this address in 10 s, so the edge in front of the server refuses them for 10 s, before any plan's limit counts them; wait 10 s and send fewer at once","retry_after":10}`)
	}
	r, _ := askWith(t, []func(http.ResponseWriter){edge}, "--no-retry")
	want := "Too Many Requests: too many requests came from this address in 10 s, so the edge in front of the server refuses them for 10 s, before any plan's limit counts them; wait 10 s and send fewer at once (rate_limited)\ntry again in 10 s\nsee http://"
	if r.code != exitcode.Limit.Int() || !strings.Contains(r.stderr, want) || !strings.HasSuffix(r.stderr, "/docs/errors#rate_limited\n") {
		t.Errorf("--no-retry: %+v", r)
	}
	ok := func(w http.ResponseWriter) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"ok":true,"warnings":[]}`)
	}
	r, n, waits := askWaiting(t, []func(http.ResponseWriter){edge, ok})
	if r.code != 0 || n != 2 || !slices.Equal(waits, []time.Duration{10 * time.Second}) {
		t.Errorf("waited out: exit %d after %d asks, waits %v: %+v", r.code, n, waits, r)
	}
}

// A 429 with no code of chartshot's, as the edge's was before t336 (its
// own JSON, "Error 1015: ... the website owner's configuration"), is
// said as a rate limit in chartshot's words, where it was passed through
// as http_429 (t306).
func TestAnEdgeRateLimitIsSaidAsOne(t *testing.T) {
	edge := func(wait string) func(http.ResponseWriter) {
		return func(w http.ResponseWriter) {
			w.Header().Set("Content-Type", "application/json")
			if wait != "" {
				w.Header().Set("Retry-After", wait)
			}
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = io.WriteString(w, `{"type":"https://developers.cloudflare.com/support/troubleshooting/http-status-codes/cloudflare-1xxx-errors/error-1015/","title":"Error 1015: You are being rate limited","status":429,"detail":"You are being rate-limited by the website owner's configuration.","error_code":1015}`)
		}
	}
	r, _ := askWith(t, []func(http.ResponseWriter){edge("")})
	if r.code != exitcode.Limit.Int() || !strings.Contains(r.stderr, "Too many requests at once: the edge in front of the server refused a burst of requests") ||
		!strings.Contains(r.stderr, "(rate_limited)\nsend fewer at once, and wait a few seconds before the next\n") || strings.Contains(r.stderr, "Error 1015") || strings.Contains(r.stderr, "owner's configuration") {
		t.Errorf("no wait: %+v", r)
	}
	r, _ = askWith(t, []func(http.ResponseWriter){edge("10")}, "--no-retry")
	if r.code != exitcode.Limit.Int() || !strings.Contains(r.stderr, "(rate_limited)\ntry again in 10 s\nsend fewer at once\nsee http://") || !strings.HasSuffix(r.stderr, "/docs/errors#rate_limited\n") {
		t.Errorf("a wait: %+v", r)
	}
}

// A request that reached no server says whether it went through a
// proxy, by its host alone, or that none was set: a host that passed
// chartshot mcp its PATH and HOME alone left its HTTPS_PROXY out, and
// each call said only "no such host" (t357).
func TestANetworkFailureSaysItsProxy(t *testing.T) {
	was := proxyOf
	t.Cleanup(func() { proxyOf = was })
	through := func(raw string) func(*http.Request) (*url.URL, error) {
		return func(*http.Request) (*url.URL, error) {
			if raw == "" {
				return nil, nil
			}
			return url.Parse(raw)
		}
	}
	for _, c := range []struct{ env, proxy, want string }{
		{"", "", "no proxy was used, as HTTPS_PROXY is not set: where the network is reached through one, set it (in the env an MCP host gives chartshot mcp, too)"},
		{"http://user:secret@proxy.internal:3128", "http://user:secret@proxy.internal:3128", "it was sent through the proxy at proxy.internal:3128, from HTTPS_PROXY: see that it is up and lets charts.littleguy.dev through"},
		{"http://proxy.internal:3128", "", "HTTPS_PROXY is set, and NO_PROXY leaves charts.littleguy.dev out of it"},
	} {
		// The lower case first: Windows's names are one whatever their
		// case, and https_proxy set after cleared HTTPS_PROXY.
		t.Setenv("https_proxy", "")
		t.Setenv("HTTPS_PROXY", c.env)
		proxyOf = through(c.proxy)
		rep := failure(&api.TransportError{Detail: "lookup charts.littleguy.dev: no such host"}, api.DefaultBaseURL)
		if rep.Error == nil || rep.Error.Hint != c.want || strings.Contains(rep.Error.Hint, "secret") {
			t.Errorf("HTTPS_PROXY %q: %+v", c.env, rep.Error)
		}
	}
	// One that cannot be read is not repeated: it may hold a password.
	t.Setenv("HTTPS_PROXY", "http://user:secret@bad host")
	proxyOf = func(*http.Request) (*url.URL, error) {
		return nil, errors.New("invalid proxy address \"http://user:secret@bad host\"")
	}
	if rep := failure(errors.New("dial tcp: no route"), api.DefaultBaseURL); rep.Error.Hint != "HTTPS_PROXY is set, and is not a proxy's URL" {
		t.Errorf("unreadable: %+v", rep.Error)
	}
	// A server chartshot is pointed at says that, as before.
	if rep := failure(errors.New("refused"), "http://127.0.0.1:9"); !strings.HasPrefix(rep.Error.Hint, "CHARTSHOT_URL is set") {
		t.Errorf("CHARTSHOT_URL: %+v", rep.Error)
	}
}
