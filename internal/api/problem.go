package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"math"
	"mime"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// Problem is a refusal from the server: its problem document (RFC 9457),
// with how long it asked the caller to wait.
type Problem struct {
	// Type is the page that explains the code:
	// https://charts.littleguy.dev/docs/errors#bad_parameter.
	Type string `json:"type"`
	// Title is the kind of failure in a few words.
	Title string `json:"title"`
	// Status is the HTTP status the answer came with.
	Status int `json:"status"`
	// Detail is this failure in a sentence.
	Detail string `json:"detail"`
	// Code is stable and is what to branch on: bad_parameter, rate_limited.
	// It is "" in a problem document from the server's framework and not
	// from chartshot itself (a path that does not exist).
	Code string `json:"code"`
	// RequestID is the server's name for the request.
	RequestID string `json:"request_id"`
	// Warnings are a diagram's errors, each at its line and column, when
	// the code is invalid_diagram; none otherwise.
	Warnings []Warning `json:"warnings"`
	// RetryAfter is the seconds the Retry-After header asked for, or where
	// it asks for none, the body's retry_after (bodyWait); 0 for none.
	RetryAfter int `json:"-"`
	// KeyFrom is where the key sent with the request came from
	// (CHARTSHOT_KEY, or the credentials file), "" when none was sent:
	// what a refused key is reported with, never the key.
	KeyFrom string `json:"-"`
}

func (p *Problem) Error() string {
	s := p.Title
	if p.Detail != "" {
		s += ": " + p.Detail
	}
	if p.Code != "" {
		s += " (" + p.Code + ")"
	}
	return s
}

// shortWait reports whether the server asked for a wait short enough to
// sit through here: a 429 or a 503 with a Retry-After of MaxWait or less.
// The hour a spent day's quota asks for is not one, and neither is an
// answer that names no wait. It compares seconds with seconds: made a
// Duration, a RetryAfter past 9.2e9 overflowed, and 9223372037 s read as
// a wait of less than none.
func (p *Problem) shortWait() bool {
	if p.Status != http.StatusTooManyRequests && p.Status != http.StatusServiceUnavailable {
		return false
	}
	return p.RetryAfter > 0 && p.RetryAfter <= int(MaxWait/time.Second)
}

// TransportError is a request that did not come back as an answer of the
// server's: nothing came back at all (no network, a timeout, an
// interrupt), or what did was not chartshot's (a proxy's error page, a
// redirect, a 200 that is not the JSON expected).
type TransportError struct {
	// Status is the HTTP status of what came back, 0 when nothing did.
	Status int
	// Detail is what happened, in a sentence.
	Detail string
	// Err is the cause, when there is one.
	Err error
	// Late is whether the request had no answer within the time it was
	// given: sent, and the server perhaps busy, not out of reach (t355).
	Late bool
}

func (e *TransportError) Error() string { return e.Detail }
func (e *TransportError) Unwrap() error { return e.Err }

// refusal reads an answer that is not a success: the server's problem
// document, or whatever else stood where one should be.
func refusal(res *http.Response) error {
	data, _ := io.ReadAll(io.LimitReader(res.Body, maxProblem))

	if res.StatusCode/100 == 3 {
		return &TransportError{Status: res.StatusCode, Detail: fmt.Sprintf(
			"the server answered %s, a redirect to %q, and the API does not redirect; if %s is set, set it to where this points",
			res.Status, res.Header.Get("Location"), EnvBaseURL)}
	}
	media, _, _ := mime.ParseMediaType(res.Header.Get("Content-Type"))
	if media == "application/problem+json" || media == "application/json" {
		var p Problem
		if err := json.Unmarshal(data, &p); err == nil && (p.Code != "" || p.Title != "") {
			// The status line is what the server did; a body that
			// disagrees with it is the one that is wrong.
			p.Status = res.StatusCode
			p.RetryAfter = retryAfter(res.Header.Get("Retry-After"), time.Now())
			if p.RetryAfter == 0 {
				p.RetryAfter = bodyWait(data)
			}
			return &p
		}
	}
	return &TransportError{Status: res.StatusCode, Detail: "the server answered " + res.Status +
		", and not with an answer of chartshot's: " + excerpt(data)}
}

// retryAfter reads a Retry-After header, which is a number of seconds or
// a date, as seconds from now. It is 0 for none, for one that cannot be
// read and for a date already past. A wait past maxDeltaSeconds is read
// as that, as maxAge reads a max-age: as a Duration it would overflow,
// and a date centuries out came back a wait of minus 292 years.
func retryAfter(header string, now time.Time) int {
	header = strings.TrimSpace(header)
	if header == "" {
		return 0
	}
	// A number too large for an int comes back as the largest of its
	// sign, with ErrRange: a long wait, or none.
	if n, err := strconv.Atoi(header); err == nil || errors.Is(err, strconv.ErrRange) {
		return min(max(n, 0), maxDeltaSeconds)
	}
	if at, err := http.ParseTime(header); err == nil {
		switch d := at.Sub(now); {
		case d > maxDeltaSeconds*time.Second:
			return maxDeltaSeconds
		case d > 0:
			// Rounded up: a wait of 0.4 s is still a wait.
			return int((d + time.Second - 1) / time.Second)
		}
	}
	return 0
}

// bodyWait is the retry_after of a problem document, data, which the
// edge in front of the server sends: its Retry-After header was missing
// or 0 at the end of a block, and a wait of none gave up where a second
// more would have drawn (t422). Seconds, a number, rounded up as
// retryAfter reads a date: 0 for none, for one that is not a number and
// for one of none or less. Read on its own, so that a retry_after of
// another kind leaves the rest of the document as it was.
func bodyWait(data []byte) int {
	var doc struct {
		RetryAfter any `json:"retry_after"`
	}
	_ = json.Unmarshal(data, &doc)
	v, ok := doc.RetryAfter.(float64)
	if !ok || !(v > 0) {
		return 0
	}
	return int(min(math.Ceil(v), maxDeltaSeconds))
}

// excerpt is enough of a body that is not the server's to say what it is:
// an HTML page's title, or else its first line with anything in it, cut
// to a length that fits a line.
func excerpt(data []byte) string {
	text := string(data)
	if !utf8.ValidString(text) {
		return fmt.Sprintf("%d bytes that are not text", len(data))
	}
	lower := lowerASCII(text)
	if i := strings.Index(lower, "<title"); i >= 0 {
		if open := strings.Index(lower[i:], ">"); open >= 0 {
			rest := text[i+open+1:]
			if end := strings.Index(lowerASCII(rest), "</title"); end >= 0 {
				if title := strings.Join(strings.Fields(html.UnescapeString(rest[:end])), " "); title != "" {
					return cut(title)
				}
			}
		}
	}
	for _, line := range strings.Split(text, "\n") {
		if line = strings.Join(strings.Fields(line), " "); line != "" {
			return cut(line)
		}
	}
	return "an empty body"
}

// lowerASCII lowercases A to Z alone, so every byte stays where it was:
// strings.ToLower changes some letters' lengths (İ to i, Ⱥ to ⱥ), and an
// index found in what it returns would cut the body somewhere else, or
// past its end. A tag's name is ASCII.
func lowerASCII(s string) string {
	b := []byte(s)
	for i, c := range b {
		if 'A' <= c && c <= 'Z' {
			b[i] = c + 'a' - 'A'
		}
	}
	return string(b)
}

func cut(s string) string {
	const most = 120
	if utf8.RuneCountInString(s) <= most {
		return strconv.Quote(s)
	}
	return strconv.Quote(string([]rune(s)[:most])) + "..."
}
