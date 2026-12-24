package cli

import (
	"bytes"
	"errors"
	"fmt"
	"html/template"
	"image"
	"image/gif"
	"image/png"
	"io"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"slices"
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

// tile is one input's place on the sheet: its image, or under --dark
// its light one and its dark one, as one entry.
type tile struct {
	// Input is the option's file, as it was given.
	Input string
	// Shots are the images shown, left to right, each on its ground, and
	// Links each image written, linked by its name.
	Shots, Links []shot
	// Mark is "redrawn" or "unchanged" under --changed, else "".
	Mark     string
	Warnings []sheetWarning
	Errors   []sheetError
}

// shot is an image on the sheet.
type shot struct {
	// Input is the option's file, which its alt names.
	Input string
	// Image is the image's file name, and Href the same as a link from
	// the sheet beside it.
	Image, Href string
	// Width and Height are the size it was laid out at, 0 when not known
	// (an image --changed did not draw again).
	Width, Height int
	// Ground is "light" or "dark", the page behind it, or "" for none of
	// the sheet's: an image with a background of its own.
	Ground string
}

// sheetWarning and sheetError are a drawing's, with the theme of the
// --dark pair's image they are of ("light" or "dark"), "" for one alone,
// or for a warning both images have.
type sheetWarning struct {
	report.Warning
	Theme string
}

type sheetError struct {
	*report.Error
	Theme string
}

// Pair is whether the tile is two grounds wide.
func (t tile) Pair() bool { return len(t.Shots) > 1 }

// sheet is the page's data.
type sheet struct {
	Dir, Summary string
	Tiles        []tile
}

// writeSheet writes dir's index.html: a tile for each input, in the order
// given, and returns its path. Under --dark an input's two drawings
// are one tile, the light image on the light ground and the dark one on
// the dark: each on both, the light one's text was all but gone on the
// dark ground, and a good pair looked broken (t173).
func writeSheet(dir string, jobs []job, rows []report.Input, drawn []report.Report, changed bool) (string, error) {
	s := sheet{Dir: dir}
	s.Summary = strings.TrimSpace(strings.TrimPrefix(report.Tally("render", rows), "chartshot render: "))
	if s.Summary == "" {
		s.Summary = fmt.Sprintf("drew %d of %d", len(rows), len(rows))
	}
	for i := 0; i < len(rows); i++ {
		if i+1 < len(rows) && jobs[i+1].dark {
			s.Tiles = append(s.Tiles, pairTile(rows[i], rows[i+1], drawn[i], drawn[i+1], changed))
			i++
			continue
		}
		t := tile{Input: rows[i].Input, Mark: sheetMarkOf(changed, rows[i])}
		if sh, ok := shotOf(rows[i], drawn[i], ""); ok {
			t.Links = []shot{sh}
			if transparent(rows[i].Output) {
				light, dark := sh, sh
				light.Ground, dark.Ground = "light", "dark"
				t.Shots = []shot{light, dark}
			} else {
				t.Shots = []shot{sh}
			}
		}
		for _, w := range rows[i].Warnings {
			t.Warnings = append(t.Warnings, sheetWarning{Warning: w})
		}
		if rows[i].Error != nil {
			t.Errors = []sheetError{{Error: rows[i].Error}}
		}
		s.Tiles = append(s.Tiles, t)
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

// pairTile is --dark's two drawings of one input as one tile: light's
// image on the light ground, dark's on the dark, and the warnings of
// each, those both have once.
func pairTile(light, dark report.Input, lightDrawn, darkDrawn report.Report, changed bool) tile {
	t := tile{Input: light.Input}
	for _, side := range []struct {
		row    report.Input
		drawn  report.Report
		ground string
	}{{light, lightDrawn, "light"}, {dark, darkDrawn, "dark"}} {
		if sh, ok := shotOf(side.row, side.drawn, side.ground); ok {
			t.Shots = append(t.Shots, sh)
			t.Links = append(t.Links, sh)
		}
		if side.row.Error != nil {
			t.Errors = append(t.Errors, sheetError{Error: side.row.Error, Theme: side.ground})
		}
	}
	// A dark drawing's warnings say darkSaid, after --narrow's width where
	// they have one, which the tile's "(dark)" says here.
	darks := make([]report.Warning, len(dark.Warnings))
	for i, w := range dark.Warnings {
		w.Message = strings.Replace(w.Message, darkSaid, "", 1)
		darks[i] = w
	}
	same := func(a, b report.Warning) bool { return a.Path == b.Path && a.Message == b.Message }
	for _, w := range light.Warnings {
		theme := "light"
		if slices.ContainsFunc(darks, func(d report.Warning) bool { return same(w, d) }) {
			theme = ""
		}
		t.Warnings = append(t.Warnings, sheetWarning{Warning: w, Theme: theme})
	}
	for _, w := range darks {
		if !slices.ContainsFunc(light.Warnings, func(l report.Warning) bool { return same(w, l) }) {
			t.Warnings = append(t.Warnings, sheetWarning{Warning: w, Theme: "dark"})
		}
	}
	// Drawn again if either was; unchanged where neither was.
	if t.Mark = sheetMarkOf(changed, light); t.Mark != "redrawn" {
		if m := sheetMarkOf(changed, dark); m != "" {
			t.Mark = m
		}
	}
	return t
}

// shotOf is the image row wrote, on ground; false when it wrote none.
func shotOf(row report.Input, drawn report.Report, ground string) (shot, bool) {
	if row.Output == "" {
		return shot{}, false
	}
	sh := shot{Input: row.Input, Image: filepath.Base(row.Output), Ground: ground}
	// ./ first, so a name with a colon is never read as a scheme.
	sh.Href = "./" + url.PathEscape(sh.Image)
	if outs := drawn.Outputs; len(outs) > 0 {
		sh.Width, sh.Height = outs[0].Width, outs[0].Height
	}
	return sh, true
}

// sheetMarkOf is a row's mark: "redrawn" or "unchanged" under --changed,
// else "".
func sheetMarkOf(changed bool, row report.Input) string {
	switch {
	case changed && row.Result == report.ResultDrawn:
		return "redrawn"
	case row.Result == report.ResultUnchanged:
		return "unchanged"
	}
	return ""
}

// transparent is whether the image at path lets what is behind it show:
// a PNG or a GIF whose corner is not opaque (an animation's first frame,
// whose ground is every frame's), or an SVG with no opaque rectangle of
// its own size (the server draws an SVG's background only when one is
// asked for, by --bg or a theme). When it cannot tell, yes: two grounds
// cost only room.
func transparent(path string) bool {
	data, err := os.ReadFile(path)
	if err != nil {
		return true
	}
	var decode func(io.Reader) (image.Image, error)
	switch {
	case bytes.HasPrefix(data, []byte("\x89PNG\r\n\x1a\n")):
		decode = png.Decode
	case bytes.HasPrefix(data, []byte("GIF8")):
		decode = gif.Decode
	}
	if decode != nil {
		img, err := decode(bytes.NewReader(data))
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
<figure{{if .Errors}} class="failed"{{else if .Pair}} class="pair"{{end}}>
{{- if .Shots}}
<div class="grounds">
{{- range .Shots}}<div class="ground{{with .Ground}} {{.}}{{end}}">{{template "img" .}}</div>{{end -}}
</div>
{{- end}}
<figcaption><span class="name">{{.Input}}</span>{{if .Mark}}<span class="mark {{.Mark}}">{{.Mark}}</span>{{end}}
{{- range .Links}} <a href="{{.Href}}">{{.Image}}</a>{{end}}
{{- if or .Warnings .Errors (eq .Mark "unchanged")}}
<ul>
{{- range .Warnings}}
<li class="{{.Severity}}"><b>{{.Severity}}</b>{{with .Theme}} ({{.}}){{end}} <code>{{.Path}}</code>{{with .Series}} ({{.}}){{end}}: {{.Message}}</li>
{{- end}}
{{- range .Errors}}
<li class="error"><b>{{.Title}}</b>{{with .Theme}} ({{.}}){{end}}: {{.Detail}}</li>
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
