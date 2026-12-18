package api

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"mime"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// DefaultColumns is the width a diagram as text is fitted to when none
// is asked for: the server's, kept here for the one sentence that says
// it (the MCP tool's), as DefaultWidth is.
const DefaultColumns = 80

// DiagramRequest is one diagram to draw or check.
type DiagramRequest struct {
	// Source is the diagram in Mermaid, in the bytes the user wrote, so
	// the server's lines and columns are the file's. The caller has
	// checked that it is UTF-8.
	Source []byte
	// The rest are sent only when set, as a chart's are.
	Format     string // "png", "svg" or "txt"
	Width      *int
	PixelRatio *float64
	Theme      string
	Background string
	// MaxWidth is the most width, in place of Width: a diagram wider is
	// scaled down to it, one as wide or narrower drawn at its own width
	// (chartshot/t225), so one value serves a README's diagrams. An
	// image's alone, as Shape is.
	MaxWidth *int
	// Shape is the shape to wrap a long chain toward, its width to its
	// height, as it was asked: "16:9", or one number. It is sent as a
	// string for the server to read, so that what it does not read is
	// refused in its words. An image's alone: text reads none.
	Shape string
	// Page is the page to print it on, as it was asked: a name the server
	// knows (a4-landscape, slide) or the size of a box (6.5x9in), sent as
	// a string for the server to read, as Shape is. Legend draws a row
	// under a flowchart of each role it names (compute, store ...). An
	// image's alone, as Shape is.
	Page   string
	Legend bool
	// Wrap lays a long chain wider than Width out again to it, in rows,
	// in place of scaling the whole diagram down (chartshot/t169). The
	// server refuses it with no Width; a Shape wins over it. An image's
	// alone, as Shape is.
	Wrap bool
	// Columns and ASCII are the text form's: the width to fit, and plain
	// ASCII in place of box-drawing characters.
	Columns *int
	ASCII   bool
}

// Body is the request as it is sent, as Request's is.
func (r DiagramRequest) Body() []byte { return r.body() }

// body is the request as the server reads it: {"source": "...", ...}.
func (r DiagramRequest) body() []byte {
	var b bytes.Buffer
	b.WriteString(`{"source":`)
	b.Write(jsonString(string(r.Source)))
	for _, f := range []struct{ name, value string }{
		{"format", r.Format}, {"theme", r.Theme}, {"background", r.Background},
	} {
		if f.value != "" {
			b.WriteString(`,"` + f.name + `":`)
			b.Write(jsonString(f.value))
		}
	}
	if r.Width != nil {
		fmt.Fprintf(&b, `,"width":%d`, *r.Width)
	}
	if r.MaxWidth != nil {
		fmt.Fprintf(&b, `,"maxWidth":%d`, *r.MaxWidth)
	}
	if r.PixelRatio != nil {
		b.WriteString(`,"pixelRatio":` + strconv.FormatFloat(*r.PixelRatio, 'g', -1, 64))
	}
	if r.Shape != "" {
		b.WriteString(`,"shape":`)
		b.Write(jsonString(r.Shape))
	}
	if r.Page != "" {
		b.WriteString(`,"page":`)
		b.Write(jsonString(r.Page))
	}
	if r.Legend {
		b.WriteString(`,"legend":true`)
	}
	if r.Wrap {
		b.WriteString(`,"wrap":true`)
	}
	if r.Columns != nil {
		fmt.Fprintf(&b, `,"columns":%d`, *r.Columns)
	}
	if r.ASCII {
		b.WriteString(`,"ascii":true`)
	}
	b.WriteString("}")
	return b.Bytes()
}

// jsonString is s as a JSON string, with < > & left as they are: a
// diagram's arrows are made of them.
func jsonString(s string) []byte {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(s)
	return bytes.TrimSuffix(b.Bytes(), []byte("\n"))
}

// DiagramAnswer is a diagram, drawn.
type DiagramAnswer struct {
	// Image is the PNG's or the SVG's bytes, and Text the diagram as
	// text: one of the two, by the format asked for.
	Image []byte `json:"image"`
	Text  string `json:"text"`
	// MimeType is "image/png", "image/svg+xml" or "text/plain", the last
	// with its charset.
	MimeType string `json:"mimeType"`
	// Width, Height and PixelRatio are the size drawn, when the server
	// says it. Size reads a PNG's own when it does not.
	Width      int     `json:"width"`
	Height     int     `json:"height"`
	PixelRatio float64 `json:"pixelRatio"`
	// SmallestText is the size the image's smallest text shows at, in
	// CSS pixels to a tenth, as drawn: a width scales it, a pixel ratio
	// does not. Nil for a diagram with no text, a text answer, and a
	// server before chartshot/t163.
	SmallestText *float64  `json:"smallestText"`
	Warnings     []Warning `json:"warnings"`
	// Description is the server's words for what was drawn (Flowchart: 2
	// nodes (Start and Ship), 1 edge.), its title in them, or the
	// accDescr written in it; "" from a server before chartshot/t168.
	Description string `json:"description"`
	// Notes are what the server says that is nothing to fix, at severity
	// "note": the shape a diagram was wrapped to as asked (W0132). They
	// came among the warnings before chartshot/t154.
	Notes []Warning `json:"notes"`
	// Printed is the size a diagram given a page prints at, or nil
	// without one.
	Printed  *Printed `json:"printed"`
	RenderMs int64    `json:"renderMs"`
}

// Printed is the size a diagram prints at on the page asked, in points:
// its own (a pixel to 0.75 pt), or smaller to fit, never larger; how
// much of its own that is, in percent; and the size its smallest text
// prints at, which the server warns of under 6 pt (W0134).
type Printed struct {
	Width        float64 `json:"width"`
	Height       float64 `json:"height"`
	Percent      float64 `json:"percent"`
	SmallestText float64 `json:"smallestText"`
}

// Format is "png", "svg" or "txt", from the answer's media type, or ""
// for one this build does not know.
func (a *DiagramAnswer) Format() string {
	media, _, _ := mime.ParseMediaType(a.MimeType)
	switch media {
	case "image/png":
		return "png"
	case "image/svg+xml":
		return "svg"
	case "text/plain":
		return "txt"
	default:
		return ""
	}
}

// Bytes is what the answer draws, as a file holds it: the image, or the
// text.
func (a *DiagramAnswer) Bytes() []byte {
	if a.Format() == "txt" {
		return []byte(a.Text)
	}
	return a.Image
}

// Size is the drawing's width and height in device pixels: the server's
// when it gave them (scaled by its pixel ratio), else a PNG's own, read
// from its header; 0 and 0 when neither says (an SVG, a text).
func (a *DiagramAnswer) Size() (width, height int) {
	if a.Width > 0 && a.Height > 0 {
		ratio := a.PixelRatio
		if ratio <= 0 {
			ratio = 1
		}
		return int(float64(a.Width)*ratio + 0.5), int(float64(a.Height)*ratio + 0.5)
	}
	// A PNG opens with its signature (8 bytes) and the IHDR chunk: a
	// length, "IHDR", then the width and the height, 4 bytes each.
	const header = 24
	if a.Format() != "png" || len(a.Image) < header || !bytes.HasPrefix(a.Image, []byte("\x89PNG\r\n\x1a\n")) || string(a.Image[12:16]) != "IHDR" {
		return 0, 0
	}
	w, h := binary.BigEndian.Uint32(a.Image[16:20]), binary.BigEndian.Uint32(a.Image[20:24])
	if w > 1<<30 || h > 1<<30 {
		return 0, 0
	}
	return int(w), int(h)
}

// RenderDiagram draws a diagram: POST /v1/diagram, asking for the image
// or the text and every warning in one JSON answer. A diagram with an
// error is not drawn: the *Problem is invalid_diagram, and its Warnings
// say where each is.
func (c *Client) RenderDiagram(ctx context.Context, r DiagramRequest) (*DiagramAnswer, error) {
	var a DiagramAnswer
	if _, err := c.call(ctx, http.MethodPost, "/v1/diagram", r.body(), &a); err != nil {
		return nil, err
	}
	if len(a.Bytes()) == 0 || a.Format() == "" {
		return nil, &TransportError{
			Status: http.StatusOK,
			Detail: fmt.Sprintf("the server's answer holds no diagram this build can write (%d bytes of %q)", len(a.Bytes()), a.MimeType),
		}
	}
	return &a, nil
}

// ValidateDiagram checks a diagram and draws nothing: POST /v1/validate
// with its source. Checked as text, format txt, with the text form's
// columns and ASCII, the server lays the text out and warns when it
// cannot fit the columns asked (W0123), as a script writing into a
// place so wide wants to learn before it draws (t212); any other format
// is a draw's, and is not sent.
func (c *Client) ValidateDiagram(ctx context.Context, r DiagramRequest) (*Validation, error) {
	if r.Format != "txt" {
		r.Format, r.Columns, r.ASCII = "", nil, false
	}
	var v Validation
	if _, err := c.call(ctx, http.MethodPost, "/v1/validate", r.body(), &v); err != nil {
		return nil, err
	}
	return &v, nil
}

// DiagramExamples is the server's list of example diagrams, GET
// /v1/examples?kind=diagram, as it came, with how long it may be kept: a
// JSON array as Examples' is, each entry's kind "diagram".
func (c *Client) DiagramExamples(ctx context.Context) (json.RawMessage, time.Duration, error) {
	var raw json.RawMessage
	header, err := c.call(ctx, http.MethodGet, "/v1/examples?kind=diagram", nil, &raw)
	if err != nil {
		return nil, 0, err
	}
	if len(raw) == 0 || raw[0] != '[' {
		return nil, 0, &TransportError{Status: http.StatusOK, Detail: "the server's diagram examples are not a JSON array: " + excerpt(raw)}
	}
	return raw, maxAge(header.Get("Cache-Control")), nil
}

// DiagramExample is the source of the server's example diagram called
// slug, GET /v1/examples/{slug}: Mermaid as text, ending in a newline,
// with how long it may be kept.
func (c *Client) DiagramExample(ctx context.Context, slug string) ([]byte, time.Duration, error) {
	var raw rawText
	header, err := c.call(ctx, http.MethodGet, "/v1/examples/"+url.PathEscape(slug), nil, &raw)
	if err != nil {
		return nil, 0, err
	}
	text := bytes.TrimRight(raw, " \t\r\n")
	// A chart's example is a JSON object, and a diagram's never opens
	// with a brace: its first word names its type.
	if len(text) == 0 || text[0] == '{' || !utf8.Valid(text) {
		return nil, 0, &TransportError{Status: http.StatusOK, Detail: "the server's example " + slug + " is not a diagram's source: " + excerpt(raw)}
	}
	return append(text, '\n'), maxAge(header.Get("Cache-Control")), nil
}

// rawText is an answer kept as its bytes, where call's other answers are
// JSON to decode.
type rawText []byte

// DiagramLink is the address that draws r with a GET:
//
//	https://charts.littleguy.dev/v1/diagram.png?d=sequenceDiagram%0A...
//
// The path names the format (.png, .svg or .txt). A diagram is drawn at
// its layout's own size, so w is there only when a width was asked for,
// as dpr, theme and bg are when they are not the server's defaults,
// shape for an image when one was asked (its colon left as it is, to be
// read: shape=16:9), as page, legend=1 and wrap=1 are, and cols and ascii for a
// text. d comes last: the
// source as written but for the blank space after its last line, so one
// source gives one link, percent-encoded, or as base64url when asBase64.
func DiagramLink(base string, r DiagramRequest, asBase64 bool) string {
	format := r.Format
	if format == "" {
		format = "png"
	}
	var params []string
	if r.Width != nil {
		params = append(params, "w="+strconv.Itoa(*r.Width))
	}
	if r.PixelRatio != nil && *r.PixelRatio != 1 {
		params = append(params, "dpr="+strconv.FormatFloat(*r.PixelRatio, 'g', -1, 64))
	}
	if r.Theme != "" && r.Theme != "default" {
		params = append(params, "theme="+QueryEscape(r.Theme))
	}
	if r.Background != "" && r.Background != "auto" {
		params = append(params, "bg="+QueryEscape(r.Background))
	}
	if format == "txt" {
		if r.Columns != nil {
			params = append(params, "cols="+strconv.Itoa(*r.Columns))
		}
		if r.ASCII {
			params = append(params, "ascii=1")
		}
	} else {
		if r.MaxWidth != nil {
			params = append(params, "mw="+strconv.Itoa(*r.MaxWidth))
		}
		if r.Shape != "" {
			params = append(params, "shape="+strings.ReplaceAll(QueryEscape(r.Shape), "%3A", ":"))
		}
		if r.Page != "" {
			params = append(params, "page="+strings.ReplaceAll(QueryEscape(r.Page), "%3A", ":"))
		}
		if r.Legend {
			params = append(params, "legend=1")
		}
		if r.Wrap {
			params = append(params, "wrap=1")
		}
	}
	source := LinkSource(r.Source)
	if asBase64 {
		params = append(params, "d="+base64.RawURLEncoding.EncodeToString(source))
	} else {
		params = append(params, "d="+QueryEscape(string(source)))
	}
	return base + "/v1/diagram." + format + "?" + strings.Join(params, "&")
}

// LinkSource is a diagram's source as a link carries it: without the
// blank space after its last line, which draws nothing and would make
// two links of one diagram.
func LinkSource(source []byte) []byte {
	return bytes.TrimRight(source, " \t\r\n")
}
