package cli

import (
	"bytes"
	"errors"
	"fmt"
	"html/template"
	"image/png"
	"io"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/kmoneil/chartshot-cli/internal/report"
)

// sheetName is the page render --sheet writes in -d's directory.
const sheetName = "index.html"

// sheetMark is in the head of every sheet chartshot writes, so that a
// page of the same name it did not write is never written over.
const sheetMark = "<!-- chartshot render --sheet:"

// sheetFree is "" when the sheet can be written in dir: no index.html is
// there, or chartshot wrote the one that is. Otherwise, why not, and what
// to do: said before anything is drawn.
func sheetFree(dir string) string {
	path := filepath.Join(dir, sheetName)
	f, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return ""
	}
	if err != nil {
		return fmt.Sprintf("--sheet writes %s, which cannot be read: %s", path, pathReason(err))
	}
	defer f.Close()
	head := make([]byte, 256)
	n, _ := io.ReadFull(f, head)
	if bytes.Contains(head[:n], []byte(sheetMark)) {
		return ""
	}
	return fmt.Sprintf("--sheet writes %s, and one is there that chartshot did not write: move it, or draw into another directory", path)
}

// tile is one input's place on the sheet.
type tile struct {
	// Input is the option's file, as it was given.
	Input string
	// Image is the image's file name, and Href the same as a link from
	// the sheet beside it; both "" when none was written.
	Image, Href string
	// Width and Height are the size it was laid out at, 0 when not known
	// (an image --changed did not draw again).
	Width, Height int
	// Transparent shows it on a light and a dark ground, side by side.
	Transparent bool
	// Mark is "redrawn" or "unchanged" under --changed, else "".
	Mark     string
	Warnings []report.Warning
	Error    *report.Error
}

// sheet is the page's data.
type sheet struct {
	Dir, Summary string
	Tiles        []tile
}

// writeSheet writes dir's index.html: a tile for each row, in the order
// given, and returns its path.
func writeSheet(dir string, rows []report.Input, drawn []report.Report, changed bool) (string, error) {
	s := sheet{Dir: dir, Tiles: make([]tile, len(rows))}
	s.Summary = strings.TrimSpace(strings.TrimPrefix(report.Tally("render", rows), "chartshot render: "))
	if s.Summary == "" {
		s.Summary = fmt.Sprintf("drew %d of %d", len(rows), len(rows))
	}
	for i, row := range rows {
		t := tile{Input: row.Input, Warnings: row.Warnings, Error: row.Error}
		if row.Output != "" {
			t.Image = filepath.Base(row.Output)
			// ./ first, so a name with a colon is never read as a scheme.
			t.Href = "./" + url.PathEscape(t.Image)
			t.Transparent = transparent(row.Output)
		}
		if outs := drawn[i].Outputs; len(outs) > 0 {
			t.Width, t.Height = outs[0].Width, outs[0].Height
		}
		switch {
		case changed && row.Result == report.ResultDrawn:
			t.Mark = "redrawn"
		case row.Result == report.ResultUnchanged:
			t.Mark = "unchanged"
		}
		s.Tiles[i] = t
	}
	// The mark is written ahead of the template, which drops comments.
	var page bytes.Buffer
	page.WriteString("<!doctype html>\n" + sheetMark + " written again by each run with --sheet -->\n")
	if err := sheetPage.Execute(&page, s); err != nil {
		return "", err
	}
	path := filepath.Join(dir, sheetName)
	p, err := create(path)
	if err != nil {
		return path, err
	}
	return path, p.commit(page.Bytes())
}

// transparent is whether the image at path lets what is behind it show:
// a PNG whose corner is not opaque, or an SVG with no opaque rectangle of
// its own size (the server draws an SVG's background only when one is
// asked for, by --bg or a theme). When it cannot tell, yes: two grounds
// cost only room.
func transparent(path string) bool {
	data, err := os.ReadFile(path)
	if err != nil {
		return true
	}
	if bytes.HasPrefix(data, []byte("\x89PNG\r\n\x1a\n")) {
		img, err := png.Decode(bytes.NewReader(data))
		if err != nil {
			return true
		}
		b := img.Bounds()
		_, _, _, alpha := img.At(b.Min.X, b.Min.Y).RGBA()
		return alpha < 0xffff
	}
	open := data[:max(0, bytes.IndexByte(data, '>'))]
	width, height := attr(open, "width"), attr(open, "height")
	if width == "" || height == "" {
		return true
	}
	return !bytes.Contains(data, []byte(`<rect width="`+width+`" height="`+height+`" fill="#`))
}

// attr is the value of the attribute name in an SVG's opening tag, "" if
// it has none.
func attr(tag []byte, name string) string {
	_, rest, ok := bytes.Cut(tag, []byte(" "+name+`="`))
	if !ok {
		return ""
	}
	value, _, _ := bytes.Cut(rest, []byte(`"`))
	return string(value)
}

// sheetPage is the sheet after its first two lines: one file, with
// nothing it fetches but the images beside it.
var sheetPage = template.Must(template.New("sheet").Parse(`<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>{{.Dir}}: {{len .Tiles}} charts</title>
<style>
body { margin: 24px; font: 14px/1.45 system-ui, sans-serif; color: #1f2328; background: #f6f8fa; }
h1 { font-size: 18px; margin: 0 0 2px; word-break: break-all; }
.summary { margin: 0 0 20px; color: #59636e; }
main { display: grid; grid-template-columns: repeat(auto-fill, minmax(320px, 1fr)); gap: 20px; align-items: start; }
figure { margin: 0; background: #fff; border: 1px solid #d1d9e0; border-radius: 6px; overflow: hidden; }
figure.pair { grid-column: span 2; }
@media (max-width: 720px) { figure.pair { grid-column: auto; } }
.grounds { display: grid; grid-auto-flow: column; grid-auto-columns: 1fr; }
.ground { display: flex; justify-content: center; align-items: center; }
.pair .ground { padding: 10px; }
.light { background: #fff; }
.dark { background: #0d1117; }
img { display: block; max-width: 100%; height: auto; }
figcaption { padding: 8px 12px 10px; border-top: 1px solid #d1d9e0; }
.name { font-weight: 600; word-break: break-all; }
.mark { margin-left: 6px; padding: 0 7px; border-radius: 9px; font-size: 12px; background: #ddf4ff; color: #0969da; }
.mark.unchanged { background: #eff2f5; color: #59636e; }
ul { margin: 6px 0 0; padding: 0; list-style: none; font-size: 13px; }
li { margin-top: 3px; }
li b { font-weight: 600; }
.warning b { color: #9a6700; }
.error b, .failed .error { color: #d1242f; }
.quiet { color: #59636e; }
code { font: 12px ui-monospace, SFMono-Regular, Menlo, monospace; }
figure.failed { border-color: #d1242f; }
figure.failed figcaption { border-top: 0; }
</style>
</head>
<body>
<h1>{{.Dir}}</h1>
<p class="summary">{{.Summary}}</p>
<main>
{{- range .Tiles}}
<figure{{if .Error}} class="failed"{{else if .Transparent}} class="pair"{{end}}>
{{- if .Href}}
<div class="grounds">
{{- if .Transparent}}<div class="ground light">{{template "img" .}}</div><div class="ground dark">{{template "img" .}}</div>
{{- else}}<div class="ground">{{template "img" .}}</div>{{end -}}
</div>
{{- end}}
<figcaption><span class="name">{{.Input}}</span>{{if .Mark}}<span class="mark {{.Mark}}">{{.Mark}}</span>{{end}}
{{- if .Href}} <a href="{{.Href}}">{{.Image}}</a>{{end}}
{{- if or .Warnings .Error (eq .Mark "unchanged")}}
<ul>
{{- range .Warnings}}
<li class="{{.Severity}}"><b>{{.Severity}}</b> <code>{{.Path}}</code>: {{.Message}}</li>
{{- end}}
{{- with .Error}}
<li class="error"><b>{{.Title}}</b>: {{.Detail}}</li>
{{- end}}
{{- if eq .Mark "unchanged"}}
<li class="quiet">not drawn this run (--changed), so its warnings are not known here</li>
{{- end}}
</ul>
{{- end}}
</figcaption>
</figure>
{{- end}}
</main>
</body>
</html>
{{define "img"}}<a href="{{.Href}}"><img src="{{.Href}}" alt="the chart drawn from {{.Input}}"{{if .Width}} width="{{.Width}}" height="{{.Height}}"{{end}}></a>{{end}}`))
