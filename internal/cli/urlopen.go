package cli

import (
	"cmp"
	"context"
	"fmt"
	"mime"
	"net/http"
	"path/filepath"
	"slices"
	"strings"

	"github.com/kmoneil/chartshot-cli/internal/api"
	"github.com/kmoneil/chartshot-cli/internal/exitcode"
	"github.com/kmoneil/chartshot-cli/internal/report"
)

// url -o FILE (t380): what the link draws, written beside the link
// printed, as its reader gets it. A link pasted into a wiki was seen
// first by its reader, and what they saw, from the link itself, was
// asked for.

// linkFiles is the names of a file of each format a link draws: -o's
// name says which, and a name of another is refused.
var linkFiles = map[string][]string{
	"png": {".png"}, "svg": {".svg"}, "gif": {".gif"}, "apng": {".apng", ".png"},
	"txt": {".txt"}, "ansi": {".ansi", ".txt"},
}

// outMistake is what is wrong with -o's file for url, before anything is
// read: "" for nothing.
func (a urlAsk) outMistake(input string) string {
	switch {
	case a.out == "":
		return ""
	case a.out == "-":
		return "-o writes what the link draws to a file, and stdout is the link: name a file"
	case a.dark:
		return "-o writes what one link draws, and --dark prints two: leave out --dark, or write the dark one's with --theme dark"
	case strings.EqualFold(filepath.Ext(a.out), ".json"):
		return fmt.Sprintf("-o %s names an option's file, and url writes what the link draws, an image or text: name it .png, .svg, .gif or .txt", a.out)
	case input != "-" && sameFile(input, a.out):
		return fmt.Sprintf("-o %s is the file the link is made from, and would be overwritten: name another file", a.out)
	}
	return ""
}

// outFormatMistake is what is wrong with -o's file for a link of format:
// a name of another format's, "" for its own or a name of none. A
// diagram's link draws no entry played and no colour as text.
func (a urlAsk) outFormatMistake(format string, diagram bool) string {
	ext := strings.ToLower(filepath.Ext(a.out))
	if a.out == "" || slices.Contains(linkFiles[format], ext) {
		return ""
	}
	for _, f := range []string{"png", "svg", "gif", "apng", "txt", "ansi"} {
		if !slices.Contains(linkFiles[f], ext) {
			continue
		}
		named := strings.TrimSuffix(a.out, filepath.Ext(a.out)) + linkFiles[format][0]
		switch {
		case diagram && (api.IsAnimated(f) || f == "ansi"):
			return fmt.Sprintf("-o %s names %s, and a diagram's link draws a PNG, an SVG or text: name the file %s", a.out, linkKinds[f], named)
		case f == "png":
			// A PNG is the link's with no format asked: no flag asks it.
			return fmt.Sprintf("-o %s names a PNG, and the link draws %s: name the file %s", a.out, linkKinds[format], named)
		}
		return fmt.Sprintf("-o %s names %s, and the link draws %s: give --%s, or name the file %s", a.out, linkKinds[f], linkKinds[format], f, named)
	}
	return ""
}

// linkKinds is what a link of each format draws, as a sentence names it.
var linkKinds = map[string]string{
	"png": "a PNG", "svg": "an SVG", "gif": "a GIF", "apng": "an animated PNG", "txt": "text", "ansi": "text in colour",
}

// opened is rep, url's report of its link, with what the link draws
// written to -o's file: opened as a reader's browser opens it, with no
// key, so an option past the size the server takes without one answers
// as it would for the reader. What came is written whatever it is, and
// an answer that is not the image (a refusal, an error's page) is said,
// and exits 4. ratio is the pixel ratio the link asks for.
func (a urlAsk) opened(ctx context.Context, c *api.Client, rep report.Report, format string, ratio float64) report.Report {
	if a.out == "" || rep.Error != nil || rep.URL == "" {
		return rep
	}
	got, err := c.Open(ctx, rep.URL)
	if err != nil {
		bad := failure(err, c.BaseURL)
		if bad.Error != nil {
			bad.Error.Title = "The link could not be opened"
		}
		return bad
	}
	file, err := create(a.out)
	if err != nil {
		return unwritable(a.out, err)
	}
	defer file.discard()
	if err := file.commit(got.Body); err != nil {
		return unwritable(a.out, err)
	}
	w, h := sizeOnDisk(a.out, ratio)
	rep.Outputs = append(rep.Outputs, report.Output{Path: a.out, Format: format, Bytes: int64(len(got.Body)), Width: w, Height: h, PixelRatio: ratio})
	kind, _, _ := mime.ParseMediaType(got.ContentType)
	drawn := got.Status/100 == 2 && (strings.HasPrefix(kind, "image/") || strings.HasPrefix(kind, "text/plain"))
	if !drawn {
		if rep.Exit == exitcode.OK {
			rep.Exit = exitcode.Warnings
		}
		said := fmt.Sprintf("%s holds what the link answered a reader, %d %s (%s), not what it draws: %s",
			a.out, got.Status, http.StatusText(got.Status), cmp.Or(kind, "no type"), excerptOf(got.Body))
		if strings.HasPrefix(kind, "image/") {
			// The server's refusal of a link is an image that says why,
			// past a keyless reader's pixels, which the key's plan drew.
			said = fmt.Sprintf("the link shows a reader an image of its refusal in the chart's place, %d %s, opened with no key as a reader's browser opens it: %s holds it, %d by %d, and it says why",
				got.Status, http.StatusText(got.Status), a.out, w, h)
		}
		return noted(rep, "url", []string{said})
	}
	size := ""
	if w > 0 && h > 0 {
		size = fmt.Sprintf(", %d by %d", w, h)
	}
	return noted(rep, "url", []string{fmt.Sprintf("wrote %s%s, %d bytes: what the link draws, opened as a reader opens it, with no key; that counted as a draw of this address's, and the cache now serves it",
		a.out, size, len(got.Body))})
}

// excerptOf is the start of an answer that is not an image, on one line.
func excerptOf(body []byte) string {
	s := []rune(strings.Join(strings.Fields(string(body)), " "))
	switch {
	case len(s) == 0:
		return "it was empty"
	case len(s) > 160:
		return string(s[:160]) + "..."
	}
	return string(s)
}
