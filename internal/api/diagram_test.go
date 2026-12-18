package api

import (
	"errors"
	"strings"
	"testing"
)

const hello = "sequenceDiagram\n    Alice->>Bob: Hello\n    Bob-->>Alice: Hi\n"

// The source goes as it was written, so the server's lines and columns
// are the file's; its arrows are not escaped; and only what was asked
// for is sent.
func TestADiagramIsSentAsWrittenWithOnlyWhatWasAsked(t *testing.T) {
	f := serve(t, "diagram_png")
	a, err := f.client.RenderDiagram(ctx, DiagramRequest{Source: []byte(hello), Format: "png"})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := f.seen[0].body, `{"source":"sequenceDiagram\n    Alice->>Bob: Hello\n    Bob-->>Alice: Hi\n","format":"png"}`; got != want || f.seen[0].path != "/v1/diagram" {
		t.Errorf("sent %s to %s, want %s", got, f.seen[0].path, want)
	}
	if w, h := a.Size(); a.Format() != "png" || w < 100 || h < 100 || len(a.Image) == 0 || a.Text != "" {
		t.Errorf("format %q, %d by %d, %d bytes, text %q", a.Format(), w, h, len(a.Image), a.Text)
	}

	every := DiagramRequest{Source: []byte("pie\n"), Format: "txt", Width: intp(300), PixelRatio: floatp(1.5),
		Theme: "dark", Background: "transparent", Columns: intp(40), ASCII: true}
	if got, want := string(every.body()), `{"source":"pie\n","format":"txt","theme":"dark","background":"transparent","width":300,"pixelRatio":1.5,"columns":40,"ascii":true}`; got != want {
		t.Errorf("body %s, want %s", got, want)
	}
	if got, want := string(DiagramRequest{Source: []byte("pie\n"), MaxWidth: intp(900)}.body()), `{"source":"pie\n","maxWidth":900}`; got != want {
		t.Errorf("a most width's body %s, want %s", got, want)
	}
}

// A shape goes as it was asked, a string for the server to read, when
// drawn and when checked: what it reached comes back as a note (W0132),
// none of the warnings since chartshot/t154, and one the server does not
// read is its refusal.
func TestADiagramsShapeIsSentAsAsked(t *testing.T) {
	const chain = "flowchart LR\n    a --> b --> c\n"
	f := serve(t, "diagram_wrapped", "validate_diagram_wrapped", "diagram_bad_shape")
	a, err := f.client.RenderDiagram(ctx, DiagramRequest{Source: []byte(chain), Format: "png", Shape: "16:9"})
	if err != nil {
		t.Fatal(err)
	}
	if len(a.Warnings) != 0 || len(a.Notes) != 1 || a.Notes[0].Code != "W0132" || a.Notes[0].Severity != "note" ||
		a.Notes[0].Message != "wrapped into 4 rows: drawn 1.25 to 1, where 1.78 to 1 was asked" {
		t.Fatalf("drawn: warnings %+v, notes %+v", a.Warnings, a.Notes)
	}
	if got, want := f.seen[0].body, `{"source":"flowchart LR\n    a --> b --> c\n","format":"png","shape":"16:9"}`; got != want {
		t.Errorf("sent %s, want %s", got, want)
	}
	v, err := f.client.ValidateDiagram(ctx, DiagramRequest{Source: []byte(chain), Format: "svg", Shape: "1.78"})
	if err != nil || !v.OK || len(v.Warnings) != 0 || len(v.Notes) != 1 || v.Notes[0].Code != "W0132" {
		t.Fatalf("checked: %+v, %v", v, err)
	}
	if got, want := f.seen[1].body, `{"source":"flowchart LR\n    a --> b --> c\n","shape":"1.78"}`; got != want {
		t.Errorf("checked: sent %s, want %s", got, want)
	}
	_, err = f.client.ValidateDiagram(ctx, DiagramRequest{Source: []byte(chain), Shape: "wide"})
	var p *Problem
	if !errors.As(err, &p) || p.Code != "bad_parameter" || p.Detail != "shape is the shape to wrap a long chain toward, its width to its height: 16:9, or a number from 0.01 to 100 (1.78)" {
		t.Errorf("a shape it does not read: %v", err)
	}
}

func TestADiagramAsTextIsItsText(t *testing.T) {
	f := serve(t, "diagram_txt")
	a, err := f.client.RenderDiagram(ctx, DiagramRequest{Source: []byte(hello), Format: "txt"})
	if err != nil {
		t.Fatal(err)
	}
	if w, h := a.Size(); a.Format() != "txt" || !strings.Contains(a.Text, "│ Alice │") || string(a.Bytes()) != a.Text || w != 0 || h != 0 {
		t.Errorf("format %q, %d by %d, text %q", a.Format(), w, h, a.Text)
	}
}

// A diagram with an error in it is refused, and the refusal says where
// each error is.
func TestADiagramWithAnErrorIsRefusedWithWhereItIs(t *testing.T) {
	f := serve(t, "diagram_invalid")
	_, err := f.client.RenderDiagram(ctx, DiagramRequest{Source: []byte("sequenceDiagram\n    Alice->>: Hello\n")})
	var p *Problem
	if !errors.As(err, &p) || p.Code != "invalid_diagram" || p.Status != 400 {
		t.Fatalf("%v", err)
	}
	want := Warning{Severity: "error", Message: "expected a participant after the arrow", Line: 2, Column: 13, Code: "E0100"}
	if len(p.Warnings) != 1 || p.Warnings[0] != want {
		t.Errorf("warnings %+v, want %+v", p.Warnings, want)
	}
}

// Validate sends the source and what scales it, never a picture's
// format, which is a draw's; as text, the format and the text form's
// options, which the server lays the text out with to warn of a width
// it cannot fit (t212).
func TestValidateDiagram(t *testing.T) {
	f := serve(t, "validate_diagram_clean", "validate_diagram_error", "validate_diagram_clean")
	v, err := f.client.ValidateDiagram(ctx, DiagramRequest{Source: []byte(hello), Format: "svg", Columns: intp(40), ASCII: true, Theme: "forest"})
	if err != nil || !v.OK || len(v.Warnings) != 0 {
		t.Fatalf("clean: %+v, %v", v, err)
	}
	if got, want := f.seen[0].body, `{"source":"sequenceDiagram\n    Alice->>Bob: Hello\n    Bob-->>Alice: Hi\n","theme":"forest"}`; got != want || f.seen[0].path != "/v1/validate" {
		t.Errorf("sent %s to %s, want %s", got, f.seen[0].path, want)
	}
	v, err = f.client.ValidateDiagram(ctx, DiagramRequest{Source: []byte("sequenceDiagram\n    Alice->>: Hello\n")})
	if err != nil || v.OK || len(v.Warnings) != 1 || v.Warnings[0].Line != 2 || v.Warnings[0].Column != 13 || v.Warnings[0].Code != "E0100" {
		t.Errorf("with an error: %+v, %v", v, err)
	}
	if _, err = f.client.ValidateDiagram(ctx, DiagramRequest{Source: []byte(hello), Format: "txt", Columns: intp(40), ASCII: true}); err != nil {
		t.Fatal(err)
	}
	if got, want := f.seen[2].body, `{"source":"sequenceDiagram\n    Alice->>Bob: Hello\n    Bob-->>Alice: Hi\n","format":"txt","columns":40,"ascii":true}`; got != want {
		t.Errorf("as text: sent %s, want %s", got, want)
	}
}

// The size is the server's when it gives one, a PNG's own otherwise, and
// none for what has none or is cut short.
func TestADiagramsSize(t *testing.T) {
	png := []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR\x00\x00\x02\x58\x00\x00\x01\x72rest")
	for name, c := range map[string]struct {
		a    DiagramAnswer
		w, h int
	}{
		"a PNG's header":         {DiagramAnswer{Image: png, MimeType: "image/png"}, 600, 370},
		"the server's":           {DiagramAnswer{Image: png, MimeType: "image/png", Width: 300, Height: 185, PixelRatio: 2}, 600, 370},
		"the server's, no ratio": {DiagramAnswer{Image: png, MimeType: "image/png", Width: 300, Height: 185}, 300, 185},
		"an SVG":                 {DiagramAnswer{Image: []byte("<svg/>"), MimeType: "image/svg+xml"}, 0, 0},
		"a PNG cut short":        {DiagramAnswer{Image: png[:20], MimeType: "image/png"}, 0, 0},
		"not a PNG":              {DiagramAnswer{Image: []byte(strings.Repeat("x", 40)), MimeType: "image/png"}, 0, 0},
		"text":                   {DiagramAnswer{Text: "a", MimeType: "text/plain; charset=utf-8"}, 0, 0},
	} {
		if w, h := c.a.Size(); w != c.w || h != c.h {
			t.Errorf("%s: %d by %d, want %d by %d", name, w, h, c.w, c.h)
		}
	}
}

// A diagram's link names its format in its path, carries a width only
// when one was asked for, and ends with the source, without the blank
// space after its last line.
func TestDiagramLink(t *testing.T) {
	const base = "https://charts.littleguy.dev"
	const d = "sequenceDiagram%0A%20%20%20%20Alice-%3E%3EBob%3A%20Hello%0A%20%20%20%20Bob--%3E%3EAlice%3A%20Hi"
	for name, c := range map[string]struct {
		r    DiagramRequest
		b64  bool
		want string
	}{
		"plain":    {DiagramRequest{Source: []byte(hello)}, false, base + "/v1/diagram.png?d=" + d},
		"defaults": {DiagramRequest{Source: []byte(hello), Format: "svg", PixelRatio: floatp(1), Theme: "default", Background: "auto", Columns: intp(40), ASCII: true}, false, base + "/v1/diagram.svg?d=" + d},
		"all":      {DiagramRequest{Source: []byte(hello), Width: intp(300), PixelRatio: floatp(2), Theme: "dark", Background: "#fff"}, false, base + "/v1/diagram.png?w=300&dpr=2&theme=dark&bg=%23fff&d=" + d},
		// A shape, its colon as it was written, and whatever else it
		// holds escaped; none in a text's link, which reads none.
		"a shape":         {DiagramRequest{Source: []byte(hello), Background: "#fff", Shape: "16:9"}, false, base + "/v1/diagram.png?bg=%23fff&shape=16:9&d=" + d},
		"a shape, odd":    {DiagramRequest{Source: []byte(hello), Format: "svg", Shape: "a&b 1"}, false, base + "/v1/diagram.svg?shape=a%26b%201&d=" + d},
		"a shape as text": {DiagramRequest{Source: []byte(hello), Format: "txt", Shape: "16:9"}, false, base + "/v1/diagram.txt?d=" + d},
		// A most width (t443) is an image's, as a shape is.
		"a most width":         {DiagramRequest{Source: []byte(hello), MaxWidth: intp(900), Wrap: true}, false, base + "/v1/diagram.png?mw=900&wrap=1&d=" + d},
		"a most width as text": {DiagramRequest{Source: []byte(hello), Format: "txt", MaxWidth: intp(900)}, false, base + "/v1/diagram.txt?d=" + d},
		"text":                 {DiagramRequest{Source: []byte(hello), Format: "txt", Columns: intp(40), ASCII: true}, false, base + "/v1/diagram.txt?cols=40&ascii=1&d=" + d},
		"base64":               {DiagramRequest{Source: []byte("pie\n \"a\": 1\n\n")}, true, base + "/v1/diagram.png?d=cGllCiAiYSI6IDE"},
	} {
		if got := DiagramLink(base, c.r, c.b64); got != c.want {
			t.Errorf("%s: %s\nwant %s", name, got, c.want)
		}
	}
}
