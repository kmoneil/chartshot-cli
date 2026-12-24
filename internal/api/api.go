// Package api is the one place that talks to the chartshot server: the
// requests it makes, the answers it reads, and the errors a failure comes
// back as.
//
// The server is the authority. Nothing here copies its limits or second
// guesses its answers: a request is sent as asked, with only the parameters
// that were set, and a refusal is handed back in the server's own words as a
// *Problem. What never became an answer of the server's (no network, a
// timeout, a proxy's error page) is a *TransportError.
package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"mime"
	"net"
	"net/http"
	"net/url"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// DefaultBaseURL is where chartshot lives.
const DefaultBaseURL = "https://charts.littleguy.dev"

// EnvBaseURL names the environment variable that points the client at
// another server: a dev server (http://127.0.0.1:4000) or a test's.
const EnvBaseURL = "CHARTSHOT_URL"

// HeaderRelease is the header in which the server names the current
// release of chartshot, the command line, as "0.4.1" (t252).
const HeaderRelease = "Chartshot-Cli-Release"

const (
	// DefaultTimeout is how long one try at a request may take, start to
	// finish; a retry after a wait the server asked for gets its own. The
	// server gives a chart 5 s at most to draw and a request 3 s to wait for
	// a renderer, so an answer that has not come in 30 s is not coming. With
	// the default retries and the longest wait, one request can take
	// 30+10+30+10+30 s.
	DefaultTimeout = 30 * time.Second
	// DefaultRetries is how many times a request the server asked to wait
	// on is sent again.
	DefaultRetries = 2
	// MaxWait is the longest wait the client sits through by itself. A
	// longer one (the hour of a day's quota) is the caller's to decide.
	MaxWait = 10 * time.Second
	// RoomToDraw is what a call given a time in all (Within) keeps past
	// a wait the server asks for: the server draws a chart in 5 s at
	// most, and most in well under 2. A wait that leaves less is not
	// sat through, and the refusal is the answer (t307).
	RoomToDraw = 2 * time.Second

	// The most bytes read of an answer. The largest chart a plan draws is
	// 16 megapixels, which as a PNG in base64 stays well under this; an
	// error is a few hundred bytes, and a proxy's error page a few thousand.
	maxAnswer  = 256 << 20
	maxProblem = 1 << 20
)

// Client talks to one chartshot server.
type Client struct {
	// BaseURL is the server's address with no slash at its end.
	BaseURL string
	// UserAgent says who is calling. See UserAgent.
	UserAgent string
	// Timeout is how long one request may take, each try counted alone.
	Timeout time.Duration
	// Retries is how many times a request is sent again after a 429 or 503
	// that says to wait MaxWait or less. 0 sends each request once.
	Retries int
	// OnWait, when set, is told of each wait before it starts.
	OnWait func(Wait)
	// OnRateLimits, when set, is told what each answer's RateLimit header
	// says of the server's limits, a refusal's included and before the
	// wait it asks for. An answer with none tells it nothing.
	OnRateLimits func([]RateLimit)
	// OnRelease, when set, is told the release of chartshot the server
	// names as current (HeaderRelease), from each answer that names one,
	// a refusal's included. What it is told is the header as it came.
	OnRelease func(string)
	// Authorize, when set, is called with each request before it is sent
	// and may add the caller's key to it. It returns where the key came
	// from ("" for no key), which a refusal carries as KeyFrom. An error
	// stops the request.
	Authorize func(*http.Request) (from string, err error)
	// HTTP sends the requests. New gives it one that follows no redirects.
	HTTP *http.Client
	// Sleep is the wait before a request is sent again: d, or less with
	// the context's error when ctx ends. nil is the real clock's, the
	// package's Sleep; the CLI gives its own, so a test of a wait need
	// not sit through it.
	Sleep func(ctx context.Context, d time.Duration) error
	// Now is the clock a call's time in all (Within) is kept by, which
	// Sleep moves; nil is the real one.
	Now func() time.Time
}

// budget is the time a call is given in all, its tries and waits
// together, and when that is up by the client's clock.
type budget struct {
	within time.Duration
	end    time.Time
}

type budgetKey struct{}

// Within is ctx for a call that may take d in all, however many requests
// and waits it makes: a try gives up at what is left of d where that is
// less than Timeout, and a wait the server asks for is sat through only
// where it and RoomToDraw fit in what is left. An MCP host cuts a tool
// call at its own limit, 10 s for some, and a call that would wait past
// it is better answered with the wait than not at all (t307).
func (c *Client) Within(ctx context.Context, d time.Duration) (context.Context, context.CancelFunc) {
	return c.WithinAfter(ctx, d, 0)
}

// WithinAfter is Within for a call that has waited already, before any
// request: given d in all from when it came, waited ago, it has d less
// that left, and its errors still say d (t355).
func (c *Client) WithinAfter(ctx context.Context, d, waited time.Duration) (context.Context, context.CancelFunc) {
	left := d - waited
	ctx = context.WithValue(ctx, budgetKey{}, budget{within: d, end: c.now().Add(left)})
	return context.WithTimeout(ctx, left)
}

// left is what is left of the time ctx's call is given, and false when
// it is given no time in all.
func (c *Client) left(ctx context.Context) (time.Duration, budget, bool) {
	b, ok := ctx.Value(budgetKey{}).(budget)
	if !ok {
		return 0, b, false
	}
	return b.end.Sub(c.now()), b, true
}

func (c *Client) now() time.Time {
	if c.Now != nil {
		return c.Now()
	}
	return time.Now()
}

// Wait is one pause before a request is sent again.
type Wait struct {
	// After is how long the server asked for.
	After time.Duration
	// Try is which resend this will be, from 1, and Of how many may be made.
	Try, Of int
	// Problem is the answer that asked for the wait.
	Problem *Problem
}

// New is a client for the server at baseURL (see ResolveBaseURL), calling
// itself userAgent, with the default timeout and retries.
func New(baseURL, userAgent string) *Client {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.DialContext = (&net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second}).DialContext
	transport.TLSHandshakeTimeout = 10 * time.Second
	transport.TLSClientConfig = tlsConfig()
	return &Client{
		BaseURL:   baseURL,
		UserAgent: userAgent,
		Timeout:   DefaultTimeout,
		Retries:   DefaultRetries,
		HTTP: &http.Client{
			Transport: transport,
			// The API never redirects. An answer that does comes from
			// something in between, or from a CHARTSHOT_URL that is nearly
			// right (http for https), and following it would turn a POST
			// into a GET and could carry a key to another host. It is
			// reported instead, with where it pointed.
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}
}

// UserAgent is how chartshot names itself to the server:
// "chartshot-cli/0.1.0 (darwin/arm64)".
func UserAgent(version string) string {
	return "chartshot-cli/" + version + " (" + runtime.GOOS + "/" + runtime.GOARCH + ")"
}

// ResolveBaseURL is the server's address: fromEnv, the value of
// CHARTSHOT_URL, when it is set, and the public server otherwise. The
// address is returned with no slash at its end. What is wrong with one is
// said without the name and password in it, and without its query: a log
// keeps what is said (t578).
func ResolveBaseURL(fromEnv string) (string, error) {
	if strings.TrimSpace(fromEnv) == "" {
		return DefaultBaseURL, nil
	}
	raw := strings.TrimSpace(fromEnv)
	u, err := url.Parse(raw)
	raw = withoutSecrets(raw)
	switch {
	case err != nil:
		// Not the error, which has the whole of it.
		return "", fmt.Errorf("%s is %q, which is not a URL", EnvBaseURL, raw)
	case u.Scheme != "http" && u.Scheme != "https":
		return "", fmt.Errorf("%s is %q; it must start with http:// or https://", EnvBaseURL, raw)
	case u.Hostname() == "":
		return "", fmt.Errorf("%s is %q, which names no host", EnvBaseURL, raw)
	case u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || u.User != nil:
		return "", fmt.Errorf("%s is %q; it is the server's address alone, with no query, fragment or user", EnvBaseURL, raw)
	}
	return strings.TrimRight(u.String(), "/"), nil
}

// withoutSecrets is address with the user part and the query left out, by
// its text and not its parts: a password with a / or a # in it is read
// as the host's, and a URL that is none has no parts.
func withoutSecrets(address string) string {
	if at := strings.LastIndex(address, "@"); at >= 0 {
		scheme, _, ok := strings.Cut(address[:at], "://")
		if ok {
			scheme += "://"
		} else {
			scheme = ""
		}
		address = scheme + "..." + address[at:]
	}
	if at := strings.IndexAny(address, "?#"); at >= 0 {
		address = address[:at+1] + "..."
	}
	return address
}

// Request is one chart to draw or check.
type Request struct {
	// Option is the chart as JSON, in the bytes the user wrote. It is put
	// in the request compact (Compact: the whitespace between its tokens
	// taken out, as a link has it) and is not decoded and encoded again, so
	// the server sees, and its warnings point into, what was written, and
	// its size limit counts the chart and not its indenting. The caller has
	// checked that it is JSON.
	Option []byte
	// The rest are sent only when set, so that what is not asked for is
	// the server's default and not a copy of it kept here.
	Width      *int
	Height     *int
	PixelRatio *float64
	// Format is "png" or "svg"; a chart's entry played, "gif" or "apng"
	// (an animated PNG); or as text "txt" (no escapes) or "ansi" (in
	// 24-bit colour).
	Format     string
	Theme      string
	Background string
	// Locale is the language whose marks a value axis's numbers are
	// written in, and whose month names a time axis has: de, fr, and
	// the rest the server's capabilities list; "" for its own, en.
	Locale string
	// TimeZone is the clock a time axis puts its ticks on and labels in,
	// and reads a date written with no zone on: an IANA name, UTC, or an
	// offset, +02:00; "" for UTC (chartshot/t164).
	TimeZone string
	// CheckColors asks for warnings of text under WCAG AA contrast and of
	// series colours that look alike, plainly or to a colour-blind reader.
	CheckColors bool
	// Columns, Rows and ASCII are a chart's as text: its width in columns,
	// its height in rows (the server keeps the aspect of Width by Height
	// when not given), and plain ASCII in place of shading, braille and
	// box-drawing characters, for "txt" alone.
	Columns *int
	Rows    *int
	ASCII   bool
	// Plays is how many times an animation plays before it stops on the
	// finished chart, 1 to 100, or 0 for forever, the server's default
	// (chartshot/t184); "gif" and "apng" alone.
	Plays *int
}

// IsText is whether format draws a chart or a diagram as text: "txt", or
// for a chart "ansi".
func IsText(format string) bool {
	return format == "txt" || format == "ansi"
}

// IsAnimated is whether format plays a chart's entry: "gif", or "apng",
// an animated PNG. A diagram has none.
func IsAnimated(format string) bool {
	return format == "gif" || format == "apng"
}

// Body is the request as it is sent, for what is sent to be compared
// with what was (render --changed).
func (r Request) Body() []byte { return r.body() }

// body is the request as the server reads it:
// {"option": {...}, "width": 600, ...}.
func (r Request) body() []byte {
	var b bytes.Buffer
	b.WriteString(`{"option":`)
	if option := Compact(r.Option); len(option) > 0 {
		b.Write(option)
	} else {
		b.WriteString("null")
	}
	if r.Width != nil {
		fmt.Fprintf(&b, `,"width":%d`, *r.Width)
	}
	if r.Height != nil {
		fmt.Fprintf(&b, `,"height":%d`, *r.Height)
	}
	if r.PixelRatio != nil {
		b.WriteString(`,"pixelRatio":` + strconv.FormatFloat(*r.PixelRatio, 'g', -1, 64))
	}
	for _, f := range []struct{ name, value string }{
		{"format", r.Format}, {"theme", r.Theme}, {"background", r.Background}, {"locale", r.Locale}, {"timeZone", r.TimeZone},
	} {
		if f.value != "" {
			quoted, _ := json.Marshal(f.value)
			b.WriteString(`,"` + f.name + `":`)
			b.Write(quoted)
		}
	}
	if r.CheckColors {
		b.WriteString(`,"checkColors":true`)
	}
	if r.Columns != nil {
		fmt.Fprintf(&b, `,"columns":%d`, *r.Columns)
	}
	if r.Rows != nil {
		fmt.Fprintf(&b, `,"rows":%d`, *r.Rows)
	}
	if r.ASCII {
		b.WriteString(`,"ascii":true`)
	}
	if r.Plays != nil {
		fmt.Fprintf(&b, `,"plays":%d`, *r.Plays)
	}
	b.WriteString("}")
	return b.Bytes()
}

// Warning is one thing the renderer found: in a chart's option, at its
// path in the JSON; in a diagram, at its line and column in the source,
// with the code of its kind.
type Warning struct {
	Severity string `json:"severity"`
	Path     string `json:"path"`
	// Series is the name of the series Path is in, cut to 40 bytes by the
	// server: "" where the series has none, elsewhere in an option, and in
	// a diagram (chartshot/t233).
	Series  string `json:"series"`
	Message string `json:"message"`
	// Line and Column are a diagram's, from 1; 0 in a chart's warning.
	Line   int `json:"line"`
	Column int `json:"column"`
	// Code is the kind's: a diagram's (E0100), and since chartshot/t166 a
	// chart's (W1001).
	Code string `json:"code"`
}

// Answer is a chart, drawn.
type Answer struct {
	// Image is the PNG's, the SVG's or the GIF's bytes, and Text the
	// chart as text: one of the two, by the format asked for.
	Image []byte `json:"image"`
	Text  string `json:"text"`
	// MimeType is "image/png" (an animated PNG's too), "image/svg+xml",
	// "image/gif" or "text/plain", the last with its charset, for "txt"
	// and "ansi" alike.
	MimeType   string  `json:"mimeType"`
	Width      int     `json:"width"`
	Height     int     `json:"height"`
	PixelRatio float64 `json:"pixelRatio"`
	// Columns and Rows are the size of a chart as text.
	Columns  int       `json:"columns"`
	Rows     int       `json:"rows"`
	Warnings []Warning `json:"warnings"`
	// RenderMs is how long the server took to draw it.
	RenderMs int64 `json:"renderMs"`
	// Description is the server's words for what was drawn (Bar chart,
	// 2 bars: highest b 2, lowest a 1.), or the option's aria description
	// as written: "" for a chart with no series, and from a server before
	// chartshot/t168.
	Description string `json:"description"`
}

// Format is "png", "svg", "gif" or "txt", from the answer's media type,
// or "" for one this build does not know. Text in colour is "txt" too:
// its media type is plain text's, the escapes in it; and an animated
// PNG is "png", whose media type it shares.
func (a *Answer) Format() string {
	media, _, _ := mime.ParseMediaType(a.MimeType)
	switch media {
	case "image/png":
		return "png"
	case "image/svg+xml":
		return "svg"
	case "image/gif":
		return "gif"
	case "text/plain":
		return "txt"
	default:
		return ""
	}
}

// Bytes is what the answer draws, as a file holds it: the image, or the
// text.
func (a *Answer) Bytes() []byte {
	if a.Format() == "txt" {
		return []byte(a.Text)
	}
	return a.Image
}

// Validation is what the renderer found in an option, nothing drawn.
type Validation struct {
	// OK is false only when a warning's severity is "error".
	OK       bool      `json:"ok"`
	Warnings []Warning `json:"warnings"`
	// Notes are a diagram's, as DiagramAnswer's are; a chart's has none.
	Notes []Warning `json:"notes"`
	// Description is what it would draw, as Answer's and DiagramAnswer's
	// are: "" for a diagram with an error.
	Description string `json:"description"`
}

// Render draws a chart: POST /v1/chart, asking for the image or the
// text and every warning in one JSON answer.
func (c *Client) Render(ctx context.Context, r Request) (*Answer, error) {
	var a Answer
	if _, err := c.call(ctx, http.MethodPost, "/v1/chart", r.body(), &a); err != nil {
		return nil, err
	}
	if len(a.Bytes()) == 0 || a.Format() == "" {
		return nil, &TransportError{
			Status: http.StatusOK,
			Detail: fmt.Sprintf("the server's answer holds no chart this build can write (%d bytes of %q)", len(a.Bytes()), a.MimeType),
		}
	}
	return &a, nil
}

// Validate checks a chart and draws nothing: POST /v1/validate.
func (c *Client) Validate(ctx context.Context, r Request) (*Validation, error) {
	var v Validation
	if _, err := c.call(ctx, http.MethodPost, "/v1/validate", r.body(), &v); err != nil {
		return nil, err
	}
	return &v, nil
}

// Capabilities is what the server draws and each plan's limits: GET
// /v1/capabilities, its answer as it came, and how long the server says it
// may be kept (its Cache-Control max-age; 0 for not at all).
func (c *Client) Capabilities(ctx context.Context) (json.RawMessage, time.Duration, error) {
	var raw json.RawMessage
	header, err := c.call(ctx, http.MethodGet, "/v1/capabilities", nil, &raw)
	if err != nil {
		return nil, 0, err
	}
	if len(raw) == 0 || raw[0] != '{' {
		return nil, 0, &TransportError{Status: http.StatusOK, Detail: "the server's capabilities are not a JSON object: " + excerpt(raw)}
	}
	return raw, maxAge(header.Get("Cache-Control")), nil
}

// Keys is the keys the object of an option at path reads, GET
// /v1/capabilities/keys, as it came: {path, keys, objects, sameAs}, the
// objects among the keys each a path to ask next, and sameAs the path
// whose keys these are where the object is one of them again
// (graphic.children, graphic's). "" is the option's top. A path to no
// object is refused (bad_parameter), with the near miss (t440).
func (c *Client) Keys(ctx context.Context, path string) (json.RawMessage, error) {
	where := "/v1/capabilities/keys"
	if path != "" {
		where += "?path=" + url.QueryEscape(path)
	}
	var raw json.RawMessage
	if _, err := c.call(ctx, http.MethodGet, where, nil, &raw); err != nil {
		return nil, err
	}
	if len(raw) == 0 || raw[0] != '{' {
		return nil, &TransportError{Status: http.StatusOK, Detail: "the server's keys are not a JSON object: " + excerpt(raw)}
	}
	return raw, nil
}

// Examples is the server's list of example charts, GET /v1/examples, as
// it came, with how long it may be kept. It is a JSON array of objects,
// each an example's slug, name, type and size; the caller reads them.
func (c *Client) Examples(ctx context.Context) (json.RawMessage, time.Duration, error) {
	var raw json.RawMessage
	header, err := c.call(ctx, http.MethodGet, "/v1/examples", nil, &raw)
	if err != nil {
		return nil, 0, err
	}
	if len(raw) == 0 || raw[0] != '[' {
		return nil, 0, &TransportError{Status: http.StatusOK, Detail: "the server's examples are not a JSON array: " + excerpt(raw)}
	}
	return raw, maxAge(header.Get("Cache-Control")), nil
}

// Example is the option of the server's example called slug, GET
// /v1/examples/{slug}, laid out as the server wrote it and ending in a
// newline, with how long it may be kept.
func (c *Client) Example(ctx context.Context, slug string) ([]byte, time.Duration, error) {
	var raw json.RawMessage
	header, err := c.call(ctx, http.MethodGet, "/v1/examples/"+url.PathEscape(slug), nil, &raw)
	if err != nil {
		return nil, 0, err
	}
	if len(raw) == 0 || raw[0] != '{' {
		return nil, 0, &TransportError{Status: http.StatusOK, Detail: "the server's example " + slug + " is not a JSON object: " + excerpt(raw)}
	}
	return append(bytes.TrimRight(raw, " \t\r\n"), '\n'), maxAge(header.Get("Cache-Control")), nil
}

// maxAge is how long a Cache-Control header lets an answer be kept: its
// max-age, or 0 when it has none or says no-store or no-cache. A max-age
// past maxDeltaSeconds is taken as that, as RFC 9111 has a cache do,
// rather than overflow a Duration into nonsense.
func maxAge(header string) time.Duration {
	age := time.Duration(0)
	for _, part := range strings.Split(header, ",") {
		name, value, _ := strings.Cut(strings.TrimSpace(part), "=")
		switch strings.ToLower(name) {
		case "no-store", "no-cache":
			return 0
		case "max-age":
			if n, err := strconv.ParseUint(strings.Trim(value, `"`), 10, 64); err == nil && n > 0 {
				age = time.Duration(min(n, maxDeltaSeconds)) * time.Second
			} else if errors.Is(err, strconv.ErrRange) {
				age = maxDeltaSeconds * time.Second
			}
		}
	}
	return age
}

// maxDeltaSeconds is the largest max-age, Retry-After or RateLimit
// window read: 2^31 - 1 seconds, about 68 years. RFC 9111 (5.2.1) has a
// cache take 2^31 "or the greatest positive integer it can conveniently
// represent"; 2^31 itself is past an int on 32-bit systems (386, arm),
// where chartshot did not build (t93).
const maxDeltaSeconds = math.MaxInt32

// call sends a request, again when the server asks for a short wait, and
// decodes its answer into out. body is nil for a GET.
func (c *Client) call(ctx context.Context, method, path string, body []byte, out any) (http.Header, error) {
	for try := 0; ; try++ {
		header, err := c.once(ctx, method, path, body, out)
		if limits := RateLimits(header); len(limits) > 0 && c.OnRateLimits != nil {
			c.OnRateLimits(limits)
		}
		if v := header.Get(HeaderRelease); v != "" && c.OnRelease != nil {
			c.OnRelease(v)
		}
		var p *Problem
		if !errors.As(err, &p) || try >= c.Retries || !p.shortWait() {
			return header, err
		}
		after := time.Duration(p.RetryAfter) * time.Second
		if left, _, ok := c.left(ctx); ok && after+RoomToDraw > left {
			// The refusal, its wait in it, is the answer in time.
			return header, err
		}
		if c.OnWait != nil {
			c.OnWait(Wait{After: after, Try: try + 1, Of: c.Retries, Problem: p})
		}
		wait := c.Sleep
		if wait == nil {
			wait = Sleep
		}
		if err := wait(ctx, after); err != nil {
			return nil, &TransportError{Detail: "interrupted while waiting to ask again", Err: err}
		}
	}
}

// once sends a request one time, and returns the answer's headers with
// what it decoded.
func (c *Client) once(ctx context.Context, method, path string, body []byte, out any) (http.Header, error) {
	// A try gives up after Timeout, or what is left of a call's time in
	// all where that is less, and then says which ran out.
	limit, gaveUp := c.Timeout, c.Timeout.String()
	if left, b, ok := c.left(ctx); ok && left < limit {
		limit, gaveUp = left, b.within.String()
	}
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	var reader io.Reader
	if body != nil {
		reader = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.BaseURL+path, reader)
	if err != nil {
		return nil, &TransportError{Detail: fmt.Sprintf("the request to %s could not be made: %v", c.BaseURL, err), Err: err}
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if _, ok := out.(*rawText); ok {
		req.Header.Set("Accept", "text/plain, application/json")
	} else {
		req.Header.Set("Accept", "application/json")
	}
	req.Header.Set("User-Agent", c.UserAgent)
	keyFrom := ""
	if c.Authorize != nil {
		from, err := c.Authorize(req)
		if err != nil {
			return nil, err
		}
		keyFrom = from
	}
	res, err := c.HTTP.Do(req)
	if err != nil {
		return nil, unreached(ctx, req, err, gaveUp)
	}
	defer res.Body.Close()

	if res.StatusCode/100 != 2 {
		err := refusal(res)
		var p *Problem
		if errors.As(err, &p) {
			p.KeyFrom = keyFrom
		}
		return res.Header, err
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, maxAnswer+1))
	switch {
	case err != nil:
		return nil, unreached(ctx, req, err, gaveUp)
	case len(data) > maxAnswer:
		return nil, &TransportError{Status: res.StatusCode, Detail: fmt.Sprintf("the server's answer is larger than %d MB, more than any chart is", maxAnswer>>20)}
	}
	if text, ok := out.(*rawText); ok {
		*text = data
		return res.Header, nil
	}
	if err := json.Unmarshal(data, out); err != nil {
		return nil, &TransportError{Status: res.StatusCode, Detail: "the server answered " + res.Status + ", but not with the JSON of a chartshot answer: " + excerpt(data)}
	}
	return res.Header, nil
}

// unreached is the error for a request that got no answer, or lost it
// part way, within the time it was given.
func unreached(ctx context.Context, req *http.Request, err error, within string) error {
	host := req.URL.Host
	var uerr *url.Error
	if errors.As(err, &uerr) {
		err = uerr.Err
	}
	switch {
	case errors.Is(err, context.Canceled):
		return &TransportError{Detail: "interrupted before " + host + " answered", Err: err}
	case errors.Is(err, context.DeadlineExceeded) || errors.Is(ctx.Err(), context.DeadlineExceeded):
		return &TransportError{Detail: fmt.Sprintf("no answer from %s within %s", host, within), Err: err, Late: true}
	default:
		return &TransportError{Detail: fmt.Sprintf("%s could not be reached: %v", host, err), Err: err}
	}
}

// Sleep waits d on the real clock, or until ctx ends, and then returns
// the context's error. A wait of nothing or less does not wait.
func Sleep(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return ctx.Err()
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
