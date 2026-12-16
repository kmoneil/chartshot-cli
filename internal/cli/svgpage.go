package cli

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"html"
	"path/filepath"
	"regexp"
	"strings"
)

// An SVG is written ready for a page (t378): several inlined in one
// page shared their ids, c0 and p0 in every chart's, so that a second
// chart's clip paths and markers were the first's; and a chart's had no
// accessible name, the option's aria description, which a PNG's alt
// carries, dropped. The server takes no prefix for its ids, so the file
// is given one as it is written, and its name in a title.

// svgID is an id the SVG gives an element, and svgRef a reference to
// one: url(#c0) in a clip path or a marker, or href="#c0".
var (
	svgID  = regexp.MustCompile(`\sid="([^"]+)"`)
	svgRef = regexp.MustCompile(`url\(#([^)\s]+)\)|((?:xlink:)?href)="#([^"]+)"`)
)

// svgForPage is svg with each of its ids begun with prefix, and each
// reference to one, and its name, label, in a title its root names as
// its label, role img; svg as it is where it has no root, or label is
// "". A name it has already, a title or the root's aria-label (the
// server writes the option's aria description there), is kept, and no
// title added: one with the label's words would be read twice, as the
// name and again as the description.
func svgForPage(svg []byte, prefix, label string) []byte {
	start := bytes.Index(svg, []byte("<svg"))
	if start < 0 || bytes.IndexByte(svg[start:], '>') < 0 {
		return svg
	}
	// The root's tag is found after the ids are begun with prefix, which
	// lengthens an id of its own.
	svg = prefixedIDs(svg, prefix)
	end := start + bytes.IndexByte(svg[start:], '>')
	if label == "" || bytes.Contains(svg[end:], []byte("<title")) {
		return svg
	}
	tag := string(svg[start:end])
	if strings.Contains(tag, " aria-label") {
		return svg
	}
	selfClosed := strings.HasSuffix(tag, "/")
	tag = strings.TrimSuffix(tag, "/")
	if !strings.Contains(tag, " role=") {
		tag += ` role="img"`
	}
	titleID := prefix + "title"
	tag += ` aria-labelledby="` + titleID + `"`
	title := `<title id="` + titleID + `">` + html.EscapeString(label) + `</title>`
	var out bytes.Buffer
	out.Write(svg[:start])
	out.WriteString(tag + ">" + title)
	if selfClosed {
		out.WriteString("</svg>")
	}
	out.Write(svg[end+1:])
	return out.Bytes()
}

// prefixedIDs is svg with each id it gives begun with prefix, and each
// reference to one of them; a reference to an id it does not give is
// left as it is.
func prefixedIDs(svg []byte, prefix string) []byte {
	given := map[string]bool{}
	for _, m := range svgID.FindAllSubmatch(svg, -1) {
		given[string(m[1])] = true
	}
	if len(given) == 0 || prefix == "" {
		return svg
	}
	svg = svgID.ReplaceAllFunc(svg, func(m []byte) []byte {
		at := bytes.IndexByte(m, '"')
		return []byte(string(m[:at+1]) + prefix + string(m[at+1:]))
	})
	return svgRef.ReplaceAllFunc(svg, func(m []byte) []byte {
		parts := svgRef.FindSubmatch(m)
		switch {
		case parts[1] != nil && given[string(parts[1])]:
			return []byte("url(#" + prefix + string(parts[1]) + ")")
		case parts[3] != nil && given[string(parts[3])]:
			return []byte(string(parts[2]) + `="#` + prefix + string(parts[3]) + `"`)
		}
		return m
	})
}

// svgIDPrefix is what an SVG written to path begins its ids with: the
// file's name, spending- for spending.svg, so that each file's in one
// page are its own, and a page's CSS can name them; on stdout, chart-
// and the first of a hash of svg. An id begins with a letter.
func svgIDPrefix(path string, svg []byte) string {
	name := ""
	if path != "-" && path != "" {
		name = strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	}
	name = strings.Trim(strings.Map(func(r rune) rune {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_':
			return r
		}
		return '-'
	}, name), "-")
	if name == "" {
		sum := sha256.Sum256(svg)
		return "chart-" + hex.EncodeToString(sum[:])[:8] + "-"
	}
	if c := name[0]; !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c == '_') {
		name = "svg-" + name
	}
	return name + "-"
}
