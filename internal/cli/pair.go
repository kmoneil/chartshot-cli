package cli

import (
	"cmp"
	"fmt"
	"net/url"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/kmoneil/chartshot-cli/internal/report"
)

// pairMistake is what is wrong with --dark, --dark-bg, --html, --src and --alt
// as they were given with the rest, or "".
func (b batch) pairMistake(inputs []string, chart *chartOptions) string {
	stdin := slices.Contains(inputs, "-")
	switch {
	case b.darkSource != "" && len(inputs) > 1:
		return fmt.Sprintf("--dark-source is the dark image's own file of one input, and %d were given: render each pair in a call of its own", len(inputs))
	case b.darkSource == "-":
		return "--dark-source is a file, and stdin is the input's alone: save it to a file first"
	case b.darkSource != "" && len(inputs) == 1 && b.isDiagram(b.darkSource) != b.isDiagram(inputs[0]):
		return fmt.Sprintf("--dark-source %s and %s are drawn as a pair, and one is a diagram, the other a chart: give two of a kind", b.darkSource, inputs[0])
	case b.darkBg != "" && !b.dark:
		return "--dark-bg is the background of --dark's image: give --dark with it"
	case b.alt != "" && !b.html:
		return "--alt is the text of --html's image: give --html with it"
	case b.src.given && !b.html:
		return "--src is where --html's tags find the images: give --html with it"
	case b.table && !b.html:
		return "--table lays --html's tags out in a table: give --html with it"
	case b.headings != nil && !b.table:
		return "--headings are --table's, over its columns: give --html --table with it"
	case b.classes != nil && (!b.dark || !b.html):
		return "--classes are the classes of --dark's two images in --html's tags: give --dark and --html with it"
	case b.classes != nil && (len(b.classes) != 2 || strings.TrimSpace(b.classes[0]) == "" || strings.TrimSpace(b.classes[1]) == ""):
		return "--classes is the light image's class, a comma, then the dark one's: --classes light-only,dark-only"
	case b.alt != "" && len(inputs) > 1:
		return "--alt is one image's text, and several are drawn: each has its own title"
	case len(b.narrowSetsGiven) > 0 && b.narrow[0] == 0:
		return "--narrow-set sets a key of --narrow's drawing alone: give --narrow with it, or --set for every drawing"
	case (b.dark || b.html || b.narrow[0] > 0) && b.out == "-":
		return "--dark, --narrow and --html are of image files, and `-o -` writes the image to stdout: name a file"
	case (b.dark || b.html || b.narrow[0] > 0) && (b.txt || b.ansi):
		return "--dark, --narrow and --html are of images, and --txt and --ansi draw text"
	case (b.dark || b.narrow[0] > 0) && stdin:
		return "--dark and --narrow draw their input again, and stdin is read once: save it to a file first"
	case b.dark && chart.theme != "":
		return "--dark draws the pair, this theme's image and the dark theme's: leave out --theme"
	}
	return ""
}

// darkGround is the ground of --dark's image: --dark-bg's, else --bg's
// where that is transparent, a ground no theme is wrong on. --dark --bg
// transparent drew the light tiles clear and the dark ones navy, boxes
// on a page as dark as theirs (t463). A colour --bg gives stays the
// light one's: white under the dark theme would hide its text.
func darkGround(bg, darkBg string) string {
	if darkBg == "" && clearGround(bg) {
		return "transparent"
	}
	return darkBg
}

// clearGround is whether bg asks for no ground.
func clearGround(bg string) bool {
	return strings.EqualFold(strings.TrimSpace(bg), "transparent")
}

// darkGroundNote says, where --dark draws on a --bg that stays the light
// image's and --dark-bg names none, that the dark one keeps its theme's
// ground; "" elsewhere.
func darkGroundNote(dark bool, bg, darkBg string) string {
	if !dark || darkBg != "" || strings.TrimSpace(bg) == "" || clearGround(bg) {
		return ""
	}
	return fmt.Sprintf("--bg %s is the light image's ground, and the dark one keeps the dark theme's: --dark-bg names its own", strings.TrimSpace(bg))
}

// imageTags is an HTML tag for each input drawn, a line each (tagsOf).
func imageTags(jobs []job, rows []report.Input, drawn []report.Report, alt string, src srcFlag, classes []string) string {
	var b strings.Builder
	for _, tag := range tagsOf(jobs, rows, drawn, alt, src, classes) {
		if tag != "" {
			b.WriteString(tag + "\n")
		}
	}
	return b.String()
}

// tagsOf is the HTML tag of each job's image, by its index: an <img>
// with the size it is shown at, and where --dark or --narrow drew more of
// it, a <picture> of them (pictured). Those drawings, an image that was
// not drawn, and one with a drawing of them not written (untwinned) have
// "". An image is named as it was written, or as src names it.
func tagsOf(jobs []job, rows []report.Input, drawn []report.Report, alt string, src srcFlag, classes []string) []string {
	tags := make([]string, len(jobs))
	for i, j := range jobs {
		if j.dark || j.narrow || rows[i].Output == "" || untwinned(jobs, rows, i) != "" {
			continue
		}
		look := twinLook{alt: htmlText(cmp.Or(alt, drawn[i].Label.Alt)), size: sizeAttrs(drawn[i]), classes: classes}
		for k := i + 1; k < len(jobs) && (jobs[k].dark || jobs[k].narrow); k++ {
			at := src.of(rows[k].Output)
			switch {
			case jobs[k].narrow && jobs[k].dark:
				look.narrowDark = at
			case jobs[k].narrow:
				look.narrow, look.narrowSize = at, sizeAttrs(drawn[k])
			default:
				look.dark = at
			}
		}
		tags[i] = look.pictured(src.of(rows[i].Output))
	}
	return tags
}

// untwinned is the file of a drawing of job i's input after its first,
// --dark's or --narrow's, that was not written (failed, or not asked
// for), "" where each was. Such an image gets no tag: a pair is tagged
// whole or not at all, since the light one's <img> alone, with the dark
// one refused, put a light chart on a page read in the dark (t354).
func untwinned(jobs []job, rows []report.Input, i int) string {
	for k := i + 1; k < len(jobs) && (jobs[k].dark || jobs[k].narrow); k++ {
		if rows[k].Output == "" {
			return jobs[k].dest.path
		}
	}
	return ""
}

// untwinnedNotes says of each image drawn whose tag untwinned leaves
// out which of its drawings was not written: stdout has no line for it.
func untwinnedNotes(jobs []job, rows []report.Input) []string {
	var notes []string
	for i, j := range jobs {
		if j.dark || j.narrow || rows[i].Output == "" {
			continue
		}
		if twin := untwinned(jobs, rows, i); twin != "" {
			notes = append(notes, fmt.Sprintf("no tag for %s: %s was not drawn, and a pair is tagged whole or not at all", rows[i].Output, twin))
		}
	}
	return notes
}

// sizeAttrs is an image's width and height as a tag's attributes, each
// after a space; "" where its size is not known.
func sizeAttrs(drawn report.Report) string {
	if out := drawn.Outputs; len(out) > 0 && out[0].Width > 0 && out[0].Height > 0 {
		return ` width="` + strconv.Itoa(out[0].Width) + `" height="` + strconv.Itoa(out[0].Height) + `"`
	}
	return ""
}

// twinLook is what an image's tag says of its twins: its text and size,
// --dark's image, --narrow's and its size, the narrow dark one, and
// --classes'.
type twinLook struct {
	alt, size                string
	dark, narrow, narrowDark string
	narrowSize               string
	classes                  []string
}

// The media a <picture>'s sources are picked by: a dark theme, and a
// phone's screen, 480 pixels wide or less (--narrow, t285).
const (
	darkMedia  = "(prefers-color-scheme: dark)"
	phoneMedia = "(max-width: 480px)"
)

// pictured is the tag of the image at light with its twins: a <picture>
// whose sources give a reader in the dark theme the dark one, and on a
// phone's screen the narrow one at its own size, the narrow dark one
// where both; the first that fits is shown. With --classes, the light
// and the dark <img> each with its class, each in a <picture> of its
// narrow one where there is one. A plain <img> where there are none.
func (l twinLook) pictured(light string) string {
	img := func(at, class string) string {
		tag := `<img src="` + htmlText(at) + `"` + l.size + ` alt="` + l.alt + `">`
		if class != "" {
			tag = classed(tag, class)
		}
		return tag
	}
	source := func(media, at, size string) string {
		return `<source media="` + media + `" srcset="` + htmlText(at) + `"` + size + `>`
	}
	inPicture := func(sources, tag string) string {
		if sources == "" {
			return tag
		}
		return "<picture>" + sources + tag + "</picture>"
	}
	narrowOf := func(at string) string {
		if at == "" {
			return ""
		}
		return source(phoneMedia, at, l.narrowSize)
	}
	if l.classes != nil && l.dark != "" {
		return inPicture(narrowOf(l.narrow), img(light, l.classes[0])) + inPicture(narrowOf(l.narrowDark), img(l.dark, l.classes[1]))
	}
	var sources string
	if l.narrowDark != "" {
		sources += source(darkMedia+" and "+phoneMedia, l.narrowDark, l.narrowSize)
	}
	sources += narrowOf(l.narrow)
	if l.dark != "" {
		sources += source(darkMedia, l.dark, "")
	}
	return inPicture(sources, img(light, ""))
}

// classed is the <img> tag img with the class attribute class: --dark's
// two images, both in the page, for one whose own class picks its theme,
// where a <picture> follows the reader's system (t287).
func classed(img, class string) string {
	return `<img class="` + htmlText(strings.TrimSpace(class)) + `"` + strings.TrimPrefix(img, "<img")
}

// labelOf is what a page says of the image drawn of j from data, the
// option or the Mermaid sent for it: read from the input's file again, an
// alt had the title --set had changed, and a CSV's none (t574). Its text
// is a chart's from its option (altText), and a diagram's title or else
// its kind (diagramAlt), each with the server's words for what it drew.
func labelOf(j job, data []byte, drawn report.Report) report.Label {
	var described string
	if len(drawn.Outputs) > 0 {
		described = drawn.Outputs[0].Description
	}
	if j.dest.diagram {
		return report.Label{Alt: diagramAlt(data, described), Heading: headingOf(j.tile(), nil)}
	}
	said := report.Label{Alt: altText("", data, described), Heading: headingOf(j.tile(), data)}
	if !j.tile() {
		said.Row = soleSeries(data)
	}
	return said
}

// tile is whether j's input is named as csv -d names a number tile.
func (j job) tile() bool {
	return strings.HasSuffix(strings.TrimSuffix(j.input, filepath.Ext(j.input)), tileSuffix)
}

// srcFlag is --src: where a page finds the images --html's tags name.
// A tag's src is else the path its image was written to, -d's directory
// and all: right for a page beside that directory, and wrong for one in
// it, or for a site that serves the images from another path (t246).
type srcFlag struct {
	given bool
	dir   string
}

func (s *srcFlag) String() string { return s.dir }

func (s *srcFlag) Set(v string) error {
	s.given, s.dir = true, v
	return nil
}

// of is the src of the image written to file: as it was written, or its
// name under --src's directory, which "" and "." leave bare. A page's
// paths have forward slashes, whatever this system's, and are URLs: a
// name's space ended a srcset's, whose dark image was then never shown,
// and its # or ? any image's (t574). --src's is one already, but for a
// space.
func (s srcFlag) of(file string) string {
	names := strings.Split(filepath.ToSlash(file), "/")
	if s.given {
		names = names[len(names)-1:]
	}
	// ./ first, so a name with a colon is never read as a scheme.
	scheme := strings.Contains(names[0], ":") && !filepath.IsAbs(file)
	for n, name := range names {
		names[n] = url.PathEscape(name)
	}
	at := strings.Join(names, "/")
	switch {
	case s.given && s.dir != "" && s.dir != ".":
		return strings.ReplaceAll(strings.TrimSuffix(s.dir, "/"), " ", "%20") + "/" + at
	case scheme:
		return "./" + at
	}
	return at
}
