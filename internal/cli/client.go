package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/kmoneil/chartshot-cli/internal/api"
	"github.com/kmoneil/chartshot-cli/internal/buildinfo"
	"github.com/kmoneil/chartshot-cli/internal/cred"
	"github.com/kmoneil/chartshot-cli/internal/exitcode"
	"github.com/kmoneil/chartshot-cli/internal/report"
)

// netOptions are the options of every command that asks the server
// something.
type netOptions struct {
	timeout seconds
	noRetry bool
}

// bindNet declares them on a command's options.
func bindNet(fs *flag.FlagSet) *netOptions {
	o := &netOptions{timeout: seconds(api.DefaultTimeout)}
	fs.Var(&o.timeout, "timeout", "give up on a try at a request after this `time`, a retry getting its own: seconds, or 30s, 2m (30s when not given)")
	fs.BoolVar(&o.noRetry, "no-retry", false, "do not wait and ask again when the server says to wait a few seconds (twice at most when not given)")
	return o
}

// seconds is a length of time as an option takes it: a number of seconds
// (45, 2.5), which is what is typed first, or a number with its unit
// (45s, 2m), as Go writes one.
type seconds time.Duration

func (s *seconds) String() string { return time.Duration(*s).String() }

func (s *seconds) Set(v string) error {
	d, err := time.ParseDuration(v)
	if err != nil {
		n, nerr := strconv.ParseFloat(v, 64)
		if nerr != nil || math.IsNaN(n) || n*float64(time.Second) >= math.MaxInt64 {
			// inf was the longest time there is on one machine and the
			// shortest on another (t582).
			return errors.New("want seconds (45) or a time with its unit (45s, 2m)")
		}
		d = time.Duration(n * float64(time.Second))
	}
	if d <= 0 {
		return errors.New("want a time longer than nothing")
	}
	*s = seconds(d)
	return nil
}

// client is the client for this run: the server CHARTSHOT_URL names, or
// the public one, called as these options say. The report is set, and the
// client nil, when the environment names a server that is not one.
func (o *netOptions) client(inv *Invocation) (*api.Client, *report.Report) {
	base, err := api.ResolveBaseURL(inv.Getenv(api.EnvBaseURL))
	if err != nil {
		rep := report.Usage(err.Error(), "unset "+api.EnvBaseURL+" to use "+api.DefaultBaseURL)
		return nil, &rep
	}
	c := api.New(base, api.UserAgent(buildinfo.Version()))
	c.Timeout = time.Duration(o.timeout)
	c.Sleep, c.Now = inv.sleep, inv.now
	if o.noRetry {
		c.Retries = 0
	}
	// Asked on every request, so a key is read where and when it is
	// sent, and never kept in a report.
	creds := cred.Default(inv.Getenv)
	c.Authorize = func(req *http.Request) (string, error) {
		found, err := creds.For(base)
		if err != nil || found == nil {
			return "", err
		}
		if err := cred.CheckTransport(req.URL, found.From); err != nil {
			return "", err
		}
		req.Header.Set("Authorization", found.Key.Header())
		return found.From, nil
	}
	c.OnRelease = func(v string) { inv.heard.Store(&v) }
	if !inv.JSON {
		// The one thing said before the end: a wait would otherwise look
		// like a hang. Under --json the object is all there is, and the
		// time the run took is the only sign.
		c.OnWait = func(w api.Wait) {
			fmt.Fprintf(inv.Stderr, "chartshot %s: the server asked for a wait of %s; asking again after it (%d of %d)\n",
				inv.Command.Name, w.After, w.Try, w.Of)
		}
	}
	return c, nil
}

// failure is the report of a request that did not succeed: the server's
// refusal in its own words, or what stood in the way of an answer. base
// is the server that was asked.
func failure(err error, base string) report.Report {
	var ce *cred.Error
	if errors.As(err, &ce) {
		return report.Report{Exit: exitcode.Auth, Error: &report.Error{
			Code: ce.Code, Title: ce.Title, Detail: ce.Detail, Hint: ce.Hint,
		}}
	}
	var p *api.Problem
	if errors.As(err, &p) {
		e := &report.Error{
			Code:       p.Code,
			Title:      p.Title,
			Detail:     p.Detail,
			Status:     p.Status,
			RetryAfter: p.RetryAfter,
			RequestID:  p.RequestID,
		}
		if e.Code == "" {
			// A problem from the server's framework and not from chartshot
			// (a path that is not there) has no code; its status is the
			// one stable thing about it.
			e.Code = "http_" + strconv.Itoa(p.Status)
		}

		if strings.HasPrefix(p.Type, "https://") || strings.HasPrefix(p.Type, "http://") {
			e.Docs = p.Type
		}
		e.Hint = hints[p.Code]
		inOwnWords(e, base)
		if p.Status == http.StatusUnauthorized || p.Status == http.StatusForbidden {
			switch p.KeyFrom {
			case "":
				e.Hint = "no key was sent; give one in " + cred.EnvKey
			case cred.EnvKey:
				// Where the key came from says which one to fix; the key
				// itself is never in a report.
				e.Hint = "the key from " + p.KeyFrom + " was refused: correct it, or unset it"
			default:
				e.Hint = "the key from " + p.KeyFrom + " was refused: correct it, or take it out of that file"
			}
		}
		return report.Report{Exit: exitcode.ForProblem(p.Code, p.Status), Error: e}
	}
	var te *api.TransportError
	if errors.Is(err, context.Canceled) {
		// The request's own words when it was sent ("interrupted before
		// ... answered"); a wait's bare error when it was not.
		detail := "stopped before it was sent"
		if errors.As(err, &te) {
			detail = te.Detail
		}
		return interrupted(detail)
	}

	e := &report.Error{Code: report.CodeNetwork, Title: "The server could not be reached", Detail: err.Error()}
	switch {
	case errors.As(err, &te) && te.Status != 0:
		e.Code, e.Title, e.Status = report.CodeBadAnswer, "The answer was not the server's", te.Status
	case te != nil && te.Late:
		// Reached, and slow to answer: five calls at once, the server
		// drawing others, were told it "could not be reached" (t355).
		e.Title = "The server did not answer in time"
		e.Hint = "it may be busy drawing others: call again in a moment, or give it longer"
	}
	if base != api.DefaultBaseURL {
		e.Hint = api.EnvBaseURL + " is set, and points chartshot at " + base
	}
	if e.Code == report.CodeNetwork && e.Hint == "" {
		e.Hint = proxyHint(base)
	}
	return report.Report{Exit: exitcode.Unavailable, Error: e}
}

// proxyOf is the proxy a request to the server goes through, as the
// client's transport finds it; a test gives its own, as Go reads the
// environment for it once a run.
var proxyOf = http.ProxyFromEnvironment

// proxyHint is what a request that reached no server says of a proxy
// (t357): the one it went through, by host alone, a password never; or
// that none was set. A host that passed chartshot mcp its PATH and HOME
// alone left out the HTTPS_PROXY its network was reached through, and
// every call said only "no such host".
func proxyHint(base string) string {
	u, err := url.Parse(base)
	if err != nil || u.Host == "" {
		return ""
	}
	names := map[string][]string{"https": {"HTTPS_PROXY", "https_proxy"}, "http": {"HTTP_PROXY", "http_proxy"}}[u.Scheme]
	if len(names) == 0 {
		return ""
	}
	set := ""
	for _, n := range names {
		if os.Getenv(n) != "" {
			set = n
			break
		}
	}
	proxy, err := proxyOf(&http.Request{URL: u})
	switch {
	case err != nil:
		// Its error has the value in it, and a value may hold a password.
		return set + " is set, and is not a proxy's URL"
	case proxy != nil:
		return "it was sent through the proxy at " + proxy.Host + ", from " + set + ": see that it is up and lets " + u.Host + " through"
	case set != "":
		return set + " is set, and NO_PROXY leaves " + u.Host + " out of it"
	}
	return "no proxy was used, as " + names[0] + " is not set: where the network is reached through one, set it (in the env an MCP host gives chartshot mcp, too)"
}

// inOwnWords is e in chartshot's words where the status is all that said
// what it was: a body past what the server reads, and a 429 with no code;
// and the edge's rate_limited pointed at the docs, as the server's is.
func inOwnWords(e *report.Error, base string) {
	if e.Code == "http_413" {
		// A body past what the server reads of any, a bare "Payload
		// Too Large" with no word of what to do (t238).
		e.Title, e.Detail, e.Hint = "The request is too large", "the server reads no request this large, before any plan's limit", hints["option_too_large"]
	}
	if e.Code == "rate_limited" && e.Docs == "" {
		// The edge's limit on a burst, past 150 requests in 10 s: its
		// type is about:blank, where the server's names the docs, whose
		// rate_limited says it too (chartshot/t162, t336).
		e.Docs = base + "/docs/errors#rate_limited"
	}
	if e.Code == "http_429" {
		// A limit with no code of chartshot's, as the edge's was before
		// chartshot/t162: passed through, it read "Error 1015: ... the
		// website owner's configuration" (t306). A limit all the same,
		// and its code is the one scripts wait on.
		e.Code, e.Title, e.Docs = "rate_limited", "Too many requests at once", base+"/docs/errors#rate_limited"
		e.Detail = "the edge in front of the server refused a burst of requests, before the server and any plan's limit saw it"
		e.Hint = "send fewer at once, and wait a few seconds before the next"
		if e.RetryAfter > 0 {
			e.Hint = "send fewer at once"
		}
	}
}

// interrupted is the report of a run an interrupt (Ctrl-C) or SIGTERM
// stopped: neither the network's fault nor the server's, so with no hint
// about either. Its exit is 9, a call that may work when made again.
func interrupted(detail string) report.Report {
	return report.Report{Exit: exitcode.Unavailable, Error: &report.Error{
		Code: report.CodeInterrupted, Title: "Interrupted", Detail: detail,
	}}
}

// hints is what to do next for the refusals whose detail says what was
// wrong and not what to change. The server's words are kept as they are;
// a hint is a line under them.
var hints = map[string]string{
	"canvas_too_large":   "draw it smaller (-w, and a chart -h) or at a lower --dpr or --dpi; for print, an SVG drawn small scales to any size",
	"option_too_large":   "send fewer points: chartshot thin cuts an option's long lines to fit, its peaks kept; csv --every sums a CSV's rows",
	"option_too_complex": "send fewer values, or nest them less deeply",
	// A render's memory is its pixels, about 8 bytes a device pixel
	// however many grids, since the engine's t638 (chartshot/t161):
	// before, each grid took a plane the image's size, and a figure of
	// four panels at 4110 by 1649 was refused however few its points
	// (t305, t328, t332).
	"render_too_large": "draw it smaller (-w, and a chart -h) or at a lower --dpr or --dpi: a render's memory grows with the image's size alone; for print, an SVG drawn small scales to any size",
	"render_timeout":   "draw fewer points, or a simpler type of chart",
}
