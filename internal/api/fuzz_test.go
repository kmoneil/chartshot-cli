package api

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

// Compact takes out what encoding/json's Compact does, and nothing else.
func FuzzCompact(f *testing.F) {
	for _, s := range []string{
		`{"a": 1}`, "{\n  \"title\": {\"text\": \"a b\\\" c\"},\n  \"data\": [1, 2,\t3]\n}",
		`"  spaced  "`, `[ ]`, `{"k":"\\"}`, `{"esc": "é \n"}`, "\r\n[1]\r\n",
	} {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		if !json.Valid(data) {
			return
		}
		var want bytes.Buffer
		if err := json.Compact(&want, data); err != nil {
			t.Fatalf("json.Compact: %v", err)
		}
		if got := Compact(data); !bytes.Equal(got, want.Bytes()) {
			t.Errorf("Compact(%q) = %q, encoding/json's %q", data, got, want.Bytes())
		}
	})
}

// QueryEscape leaves the unreserved bytes alone, writes every other as
// %XX, and decodes back to what it was given.
func FuzzQueryEscape(f *testing.F) {
	for _, s := range []string{"", "a b", "(x)", "100%", "é", "\xff\x00", "a+b&c=d#e"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		e := QueryEscape(s)
		for i := 0; i < len(e); i++ {
			c := e[i]
			switch {
			case 'A' <= c && c <= 'Z', 'a' <= c && c <= 'z', '0' <= c && c <= '9', c == '-', c == '_', c == '.', c == '~':
			case c == '%' && i+2 < len(e) && isUpperHex(e[i+1]) && isUpperHex(e[i+2]):
				i += 2
			default:
				t.Fatalf("QueryEscape(%q) = %q: byte %q at %d", s, e, c, i)
			}
		}
		if back, err := url.PathUnescape(e); err != nil || back != s {
			t.Errorf("QueryEscape(%q) = %q, which decodes to %q (%v)", s, e, back, err)
		}
	})
}

func isUpperHex(c byte) bool { return '0' <= c && c <= '9' || 'A' <= c && c <= 'F' }

// A link parses as a URL, may stand in Markdown's ![alt](link), and its c
// is the option compacted, whichever way it is written.
func FuzzLink(f *testing.F) {
	f.Add([]byte(`{"series": [{"type": "bar", "data": [1, 2]}]}`), "dark", "#fff", 600, 400, 2.0, false)
	f.Add([]byte(`{"title": {"text": "a (b) [c]"}}`), "", "auto", 1, 1, 1.0, true)
	f.Add([]byte(`[]`), "default", "transparent", -5, 0, math.Inf(1), false)
	f.Fuzz(func(t *testing.T, option []byte, theme, bg string, w, h int, dpr float64, asBase64 bool) {
		if !json.Valid(option) {
			return
		}
		link := Link(DefaultBaseURL, Request{Option: option, Width: &w, Height: &h, PixelRatio: &dpr, Theme: theme, Background: bg}, asBase64)
		if strings.ContainsAny(link, " ()<>\"'\\\n") {
			t.Fatalf("Link has a byte Markdown or HTML would break on: %q", link)
		}
		u, err := url.Parse(link)
		if err != nil {
			t.Fatalf("Link %q does not parse: %v", link, err)
		}
		q := u.Query()
		got := []byte(q.Get("c"))
		if asBase64 {
			if got, err = base64.RawURLEncoding.DecodeString(q.Get("c")); err != nil {
				t.Fatalf("c is not base64url: %v", err)
			}
		}
		if !bytes.Equal(got, Compact(option)) {
			t.Errorf("c is %q, want %q", got, Compact(option))
		}
		if theme != "" && theme != "default" && q.Get("theme") != theme {
			t.Errorf("theme is %q, want %q", q.Get("theme"), theme)
		}
		if bg != "" && bg != "auto" && q.Get("bg") != bg {
			t.Errorf("bg is %q, want %q", q.Get("bg"), bg)
		}
	})
}

// Whatever stands where the server's answer should (a proxy's page, a
// problem document, bytes that are not text), refusal makes an error of
// it that reads as text, with no wait less than none.
func FuzzRefusal(f *testing.F) {
	f.Add(503, "text/html; charset=utf-8", "", []byte("<html><head><title>502 Bad Gateway</title></head><body>nginx</body></html>"))
	f.Add(429, "application/problem+json", "30", []byte(`{"type":"about:blank","code":"rate_limited","title":"Too many","detail":"wait","status":429}`))
	f.Add(400, "application/json", "Wed, 21 Oct 2015 07:28:00 GMT", []byte(`{"code":"bad_parameter","title":"w"}`))
	f.Add(302, "", "", []byte{})
	f.Add(500, "text/plain", "-1", []byte("\xff\xfe not text"))
	f.Add(403, "text/html", "", []byte("<TITLE>Forbidden &amp; gone</TITLE>"))
	// Found by the fuzz campaign (t35): a date centuries out wrapped the
	// wait to minus 292 years.
	f.Add(400, "AppliCAtion/json", "Wed, 01 OCt 2700 0:00:00 GMT", []byte(`{"title":"0"}`))
	f.Fuzz(func(t *testing.T, status int, contentType, retry string, body []byte) {
		status = 300 + int(uint(status)%300)
		res := &http.Response{
			StatusCode: status,
			Status:     fmt.Sprintf("%d %s", status, http.StatusText(status)),
			Header:     http.Header{"Content-Type": {contentType}, "Retry-After": {retry}, "Location": {"/elsewhere"}},
			Body:       io.NopCloser(bytes.NewReader(body)),
		}
		err := refusal(res)
		if err == nil {
			t.Fatal("refusal returned no error")
		}
		if !utf8.ValidString(err.Error()) || err.Error() == "" {
			t.Errorf("the error does not read as text: %q", err.Error())
		}
		var p *Problem
		if errors.As(err, &p) && (p.RetryAfter < 0 || p.RetryAfter > maxDeltaSeconds || p.Status != status) {
			t.Errorf("problem: retryAfter %d, status %d (answered %d)", p.RetryAfter, p.Status, status)
		}
	})
}

// What excerpt quotes from a body of text is text: a title or a line,
// never cut inside a character, whatever the body holds before it.
func FuzzExcerpt(f *testing.F) {
	for _, s := range []string{
		"<html><head><title>502 Bad Gateway</title></head></html>", "upstream connect error\nmore",
		strings.Repeat("İ", 4) + "<title>x</title>", "Ⱥ<TITLE>y</TITLE>", "<title>&amp;é</title>", strings.Repeat("é", 130),
	} {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, body []byte) {
		got := excerpt(body)
		if !utf8.Valid(body) || got == "an empty body" {
			return
		}
		text, err := strconv.Unquote(strings.TrimSuffix(got, "..."))
		if err != nil || text == "" || !utf8.ValidString(text) {
			t.Errorf("excerpt(%q) = %s: not a quoted piece of text (%v)", body, got, err)
		}
	})
}

// A RateLimit header, whatever it holds, gives limits with a name, none
// left below zero and a wait of none to 2^31 seconds.
func FuzzRateLimits(f *testing.F) {
	for _, s := range []string{`"minute";a=9;w=2, "day";a=99;w=25910`, `minute;a=0;w=2`, `"a,b;c";a=1;w=1`, `"d\"e";a=2;w=2`, `"x\`, `limit=10, remaining=1, reset=7`, `"m";a=99999999999999999999;w=-1`} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, line string) {
		for _, l := range RateLimits(http.Header{"Ratelimit": {line}}) {
			if l.Policy == "" || l.Left < 0 || l.Reset < 0 || l.Reset > maxDeltaSeconds*time.Second || l.Reset%time.Second != 0 {
				t.Errorf("RateLimits(%q) gave %+v", line, l)
			}
		}
	})
}

// A Cache-Control header lets an answer be kept for no time, or some: never
// less than none nor more than 2^31 seconds, and a max-age written as a
// number of seconds in that range is that long exactly.
func FuzzMaxAge(f *testing.F) {
	for _, s := range []string{"max-age=300", "public, max-age=60", "no-store", `max-age="5"`, "max-age=-1", "MAX-AGE=10, no-cache", "max-age=99999999999", "Wed, 01 Oct 2700 00:00:00 GMT"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, header string) {
		d := maxAge(header)
		if d < 0 || d > maxDeltaSeconds*time.Second {
			t.Errorf("maxAge(%q) = %v", header, d)
		}
		if name, value, ok := strings.Cut(header, "="); ok && strings.EqualFold(name, "max-age") {
			if n, err := strconv.ParseUint(value, 10, 64); err == nil && n > 0 && n <= maxDeltaSeconds && d != time.Duration(n)*time.Second {
				t.Errorf("maxAge(%q) = %v, want %d s", header, d, n)
			}
		}
		if n := retryAfter(header, time.Unix(0, 0)); n < 0 || n > maxDeltaSeconds {
			t.Errorf("retryAfter(%q) = %d", header, n)
		}
	})
}

// A diagram's link parses as a URL, may stand in Markdown's ![alt](link),
// and its d is the source without the blank space at its end, whichever
// way it is written.
func FuzzDiagramLink(f *testing.F) {
	f.Add([]byte("sequenceDiagram\n  Alice->>Bob: Hello (again) [x]\n"), "dark", "#fff", "png", 300, 2.0, 40, true, false)
	f.Add([]byte("flowchart LR\n  A[\"é <b>\"] --> B\n\n"), "", "auto", "txt", -1, 1.0, 0, false, true)
	f.Add([]byte(" \n"), "default", "transparent", "", 0, math.Inf(1), -3, true, true)
	f.Fuzz(func(t *testing.T, source []byte, theme, bg, format string, w int, dpr float64, cols int, ascii, asBase64 bool) {
		switch format {
		case "", "png", "svg", "txt":
		default:
			return
		}
		link := DiagramLink(DefaultBaseURL, DiagramRequest{Source: source, Format: format, Width: &w, PixelRatio: &dpr,
			Theme: theme, Background: bg, Columns: &cols, ASCII: ascii}, asBase64)
		if strings.ContainsAny(link, " ()<>\"'\\\n") {
			t.Fatalf("DiagramLink has a byte Markdown or HTML would break on: %q", link)
		}
		u, err := url.Parse(link)
		if err != nil {
			t.Fatalf("DiagramLink %q does not parse: %v", link, err)
		}
		if want := "/v1/diagram." + map[string]string{"": "png"}[format] + format; u.Path != want {
			t.Errorf("path %q, want %q", u.Path, want)
		}
		q := u.Query()
		got := []byte(q.Get("d"))
		if asBase64 {
			if got, err = base64.RawURLEncoding.DecodeString(q.Get("d")); err != nil {
				t.Fatalf("d is not base64url: %v", err)
			}
		}
		if want := LinkSource(source); !bytes.Equal(got, want) {
			t.Errorf("d is %q, want %q", got, want)
		}
		if at := strings.LastIndex(u.RawQuery, "&"); !strings.HasPrefix(u.RawQuery[at+1:], "d=") {
			t.Errorf("d is not last in %q", u.RawQuery)
		}
		if (q.Get("cols") != "" || q.Get("ascii") != "") && format != "txt" {
			t.Errorf("a text's options in a link to %q: %q", format, u.RawQuery)
		}
		if theme != "" && theme != "default" && q.Get("theme") != theme {
			t.Errorf("theme is %q, want %q", q.Get("theme"), theme)
		}
	})
}
