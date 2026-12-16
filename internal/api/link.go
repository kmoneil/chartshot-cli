package api

import (
	"context"
	"encoding/base64"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
)

// The server's defaults for a chart's size. A link always carries its size,
// as every link the site prints does, so that the size is in the link and an
// image embedded in a page never changes shape under it.
const (
	DefaultWidth  = 600
	DefaultHeight = 400
)

// MaxLink is the longest link that is printed. The server reads a request's
// head up to 16 KB, and a browser or a mail client's image proxy adds its own
// headers to the link; the site's playground stops at the same length.
const MaxLink = 8000

// Link is the address that draws r with a GET, as the site writes one:
//
//	https://charts.littleguy.dev/v1/chart.png?w=600&h=400&c=%7B%22series%22...
//
// The path names the format (.png, .svg, .gif or .apng, or .txt for
// text, f=ansi in colour), for clients that judge an image by its
// address. w and h are always there; dpr, theme and bg only when they are
// not the server's defaults; an animation's plays when asked; and as text
// cols, rows and ascii when asked, and no dpr, which text does not read.
// c comes last: the option with the whitespace between
// its tokens taken out and nothing else touched, so one option always
// gives one link, percent-encoded, or as base64url when asBase64, which is
// shorter for most options and unreadable. r.Option must be JSON.
func Link(base string, r Request, asBase64 bool) string {
	format := r.Format
	if format == "" {
		format = "png"
	}
	width, height := DefaultWidth, DefaultHeight
	if r.Width != nil {
		width = *r.Width
	}
	if r.Height != nil {
		height = *r.Height
	}
	var b strings.Builder
	if format == "ansi" {
		b.WriteString(base + "/v1/chart.txt?f=ansi&")
	} else {
		b.WriteString(base + "/v1/chart." + format + "?")
	}
	b.WriteString("w=" + strconv.Itoa(width) + "&h=" + strconv.Itoa(height))
	if r.PixelRatio != nil && *r.PixelRatio != 1 && !IsText(format) {
		b.WriteString("&dpr=" + strconv.FormatFloat(*r.PixelRatio, 'g', -1, 64))
	}
	if r.Theme != "" && r.Theme != "default" {
		b.WriteString("&theme=" + QueryEscape(r.Theme))
	}
	if r.Background != "" && r.Background != "auto" {
		b.WriteString("&bg=" + QueryEscape(r.Background))
	}
	if r.Locale != "" && !strings.EqualFold(r.Locale, "en") {
		b.WriteString("&locale=" + QueryEscape(r.Locale))
	}
	// UTC by any name draws as no zone does, with the same ETag.
	if r.TimeZone != "" && !strings.EqualFold(r.TimeZone, "UTC") && r.TimeZone != "Z" {
		b.WriteString("&tz=" + QueryEscape(r.TimeZone))
	}
	if r.Plays != nil && IsAnimated(format) {
		b.WriteString("&plays=" + strconv.Itoa(*r.Plays))
	}
	if IsText(format) {
		textQuery(&b, r, format)
	}
	option := Compact(r.Option)
	if asBase64 {
		b.WriteString("&c=" + base64.RawURLEncoding.EncodeToString(option))
	} else {
		b.WriteString("&c=" + QueryEscape(string(option)))
	}
	return b.String()
}

// textQuery writes a link's settings of a chart as text, in format: its
// cols and rows when asked, and ascii for plain text alone.
func textQuery(b *strings.Builder, r Request, format string) {
	if r.Columns != nil {
		b.WriteString("&cols=" + strconv.Itoa(*r.Columns))
	}
	if r.Rows != nil {
		b.WriteString("&rows=" + strconv.Itoa(*r.Rows))
	}
	if r.ASCII && format == "txt" {
		b.WriteString("&ascii=1")
	}
}

// Compact is JSON with the whitespace between its tokens taken out. What is
// in a string, and every other byte, is left as it was written: the site's
// compact, byte for byte. json must be valid JSON.
func Compact(json []byte) []byte {
	out := make([]byte, 0, len(json))
	inString, escaped := false, false
	for _, c := range json {
		if inString {
			switch {
			case escaped:
				escaped = false
			case c == '\\':
				escaped = true
			case c == '"':
				inString = false
			}
		} else {
			switch c {
			case ' ', '\n', '\r', '\t':
				continue
			case '"':
				inString = true
			}
		}
		out = append(out, c)
	}
	return out
}

// QueryEscape writes text for a URL's query as the site does: every byte but
// the unreserved ones (A-Z, a-z, 0-9, - _ . ~) as %XX. Unlike
// url.QueryEscape a space is %20 and not +, and parentheses are escaped too,
// so a link can stand in Markdown's ![alt](link) whatever its option holds.
func QueryEscape(text string) string {
	const hex = "0123456789ABCDEF"
	var b strings.Builder
	for i := 0; i < len(text); i++ {
		c := text[i]
		switch {
		case 'A' <= c && c <= 'Z', 'a' <= c && c <= 'z', '0' <= c && c <= '9', c == '-', c == '_', c == '.', c == '~':
			b.WriteByte(c)
		default:
			b.WriteByte('%')
			b.WriteByte(hex[c>>4])
			b.WriteByte(hex[c&15])
		}
	}
	return b.String()
}

// Opened is what a link's GET answered: its status, what it says the
// body is, and the body, an image, text or the error a reader's browser
// is shown.
type Opened struct {
	Status      int
	ContentType string
	Body        []byte
}

// Open GETs link as a reader's browser opens it: with no key and no
// retry, whatever the client's Authorize and Retries, so an option past
// the keyless limit answers as the reader would see it. Any answer is
// what came, a refusal's too; an error is one where nothing came.
// Opening a link counts as a draw where no cache has it, and fills the
// cache.
func (c *Client) Open(ctx context.Context, link string) (*Opened, error) {
	ctx, cancel := context.WithTimeout(ctx, c.Timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, link, nil)
	if err != nil {
		return nil, &TransportError{Detail: fmt.Sprintf("the link could not be opened: %v", err), Err: err}
	}
	req.Header.Set("Accept", "image/*, text/plain, */*")
	req.Header.Set("User-Agent", c.UserAgent)
	res, err := c.HTTP.Do(req)
	if err != nil {
		return nil, unreached(ctx, req, err, c.Timeout.String())
	}
	defer res.Body.Close()
	if limits := RateLimits(res.Header); len(limits) > 0 && c.OnRateLimits != nil {
		c.OnRateLimits(limits)
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, maxAnswer+1))
	switch {
	case err != nil:
		return nil, unreached(ctx, req, err, c.Timeout.String())
	case len(data) > maxAnswer:
		return nil, &TransportError{Status: res.StatusCode, Detail: fmt.Sprintf("the link's answer is larger than %d MB, more than any chart is", maxAnswer>>20)}
	}
	return &Opened{Status: res.StatusCode, ContentType: res.Header.Get("Content-Type"), Body: data}, nil
}
