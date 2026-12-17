package cli

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/kmoneil/chartshot-cli/internal/exitcode"
	"github.com/kmoneil/chartshot-cli/internal/report"
)

// sparkWidth and sparkHeight are the size a sparkline is laid out for,
// the sparkline example's, which its file carries where -w and -h give
// no other: a row of them is drawn with one render and no size typed.
const sparkWidth, sparkHeight = 240, 60

// markFoot is the room under a tile's line, width by height, that keeps
// the mark drawn without an account at the bottom right of every one of
// a row, clear of a line that ends there with its dot, where with less
// it moves to whichever corner the line leaves free: the mark's text
// (markText), its inset from the foot, a sixth of the text and a little
// less as the server sets it, and 5 for the dot, 3 below the line's
// end, and the line. Measured on the server, a line ending at the bottom
// right at one pixel a unit: 17 under 270 wide, 19 at 270, 20 from 300,
// 22 from 330, and 24 at 1200 by 600, each as this gives; 30 at 1920 by
// 1080, where this gives 36. A flat 20 moved the mark at 330 wide and
// up, and was a third of a 60 px tile (t393). make markfoot measures
// them again.
func markFoot(width, height int) int {
	size := markText(width, height)
	return size + int(math.Round(6*float64(size)/11)) + 5
}

// markText is the size in pixels of the mark's text on a chart width by
// height, as the server sizes it at one pixel a unit, the largest of the
// ratios (a PNG at two or more draws it as small as 6 under 330 wide, but
// the file may be drawn as an SVG, which keeps 8): a thirtieth of the
// width under 330, never under 8; else 11, or on a large chart a 72nd of
// the mean of its sides, up to 24.
func markText(width, height int) int {
	if steps := width / 30; steps < 11 {
		return max(8, steps)
	}
	large := int(math.Round(math.Sqrt(float64(width)*float64(height)) / 72))
	return min(max(11, large), 24)
}

// sparklineMistake is what is wrong with a call for sparklines, or with
// -d without one: a sparkline is the line alone, so what names, labels
// or measures a chart has nothing of its to act on. --target and --limit
// are refused before it, for any type but bars' (derivedMistake). --unit
// is taken: it writes nothing on the line, and its description says the
// numbers in it, which said none where the file's cells name none (t350).
func (a csvAsk) sparklineMistake() string {
	if a.kind != "sparkline" {
		if a.dir != "" && a.kind != "number" {
			return "-d writes a sparkline or a number tile for each column into a directory, and --type is neither sparkline nor number"
		}
		return ""
	}
	for _, f := range []struct {
		given bool
		flag  string
	}{
		{a.title != "", "--title"}, {a.subtitle != "", "--subtitle"}, {a.split, "--split"}, {a.labels, "--labels"},
		{len(a.highlight) > 0, "--highlight"}, {a.slide, "--slide"}, {a.sort != "", "--sort"},
		{a.over != nil, "--over"},
	} {
		if f.given {
			return f.flag + " is not a sparkline's: it is the line alone, with no title, axis, legend or label"
		}
	}
	return ""
}

// sparkOption is p's one column as a sparkline, as the sparkline example
// draws one: the line alone, on a scale about its numbers, with a dot on
// its last, and foot pixels under it (markFoot). Dates are spaced by
// time, and anything else evenly.
func (p csvPlot) sparkOption(foot int) obj {
	t, xi, i := p.t, p.xi, p.ys[0]
	x := obj{{"type", "category"}, {"show", false}, {"boundaryGap", false}}
	if p.timeAxis() {
		x = obj{{"type", "time"}, {"show", false}}
	}
	data := t.seriesData(xi, i, p.timeAxis())
	line := obj{{"name", t.header[i]}, {"type", "line"}, {"symbol", "none"}, {"lineStyle", obj{{"width", 2}}}, {"data", data}}
	// The dot is on the last number there is, a gap after it or not.
	for r := len(t.rows) - 1; r >= 0; r-- {
		v := t.value(i, t.rows[r][i])
		if v == nil {
			continue
		}
		var at any = compact{r, v}
		if p.timeAxis() {
			at = data[r]
		}
		line = append(line, kv{"markPoint", obj{{"symbol", "circle"}, {"symbolSize", 6},
			{"label", obj{{"show", false}}}, {"data", []any{obj{{"coord", at}}}}}})
		break
	}
	option := obj{
		{"grid", obj{{"left", 4}, {"right", 8}, {"top", 6}, {"bottom", foot}}},
		{"xAxis", x},
		{"yAxis", obj{{"type", "value"}, {"show", false}, {"scale", true}}},
		{"series", []any{line}},
	}
	if said := p.sparkSaid(); said != "" {
		option = append(option, described(said))
	}
	return option
}

// sparkSaid is what p's sparkline shows, for its alternative text
// (described): its column by x from the first row to the last, its least
// and greatest number, and its last, the dot (t206); "" where it holds
// none.
func (p csvPlot) sparkSaid() string {
	t, xi, i := p.t, p.xi, p.ys[0]
	var lo, hi, last float64
	n := 0
	for _, row := range t.rows {
		v, gap, ok := t.cell(i, row[i])
		switch {
		case gap || !ok:
			continue
		case n == 0:
			lo, hi = v, v
		}
		lo, hi, last, n = min(lo, v), max(hi, v), v, n+1
	}
	if n == 0 {
		return ""
	}
	say := func(v float64) string {
		text, _ := p.tileText(i, v, csvAsk{full: true}, shortFrom)
		return text
	}
	span := "between " + say(lo) + " and " + say(hi)
	if lo == hi {
		span = "each " + say(lo)
	}
	return fmt.Sprintf("%s by %s, %s to %s: %s, the last %s", t.header[i], t.header[xi],
		strings.TrimSpace(t.rows[0][xi]), strings.TrimSpace(t.rows[len(t.rows)-1][xi]), span, say(last))
}

// orderFile is the file csv -d writes beside its sparklines and tiles:
// their columns' file names in the CSV's order, a line each, which
// render --table's rows keep (inOrderFiles), as DIR/*.json is in the
// alphabet's (t206).
const orderFile = "order.txt"

// columnsOrder is orderFile's text for files: each one's name less
// .json, and a tile's less tileSuffix too, once.
func columnsOrder(files []report.File) string {
	var b strings.Builder
	seen := map[string]bool{}
	for _, f := range files {
		stem := strings.TrimSuffix(strings.TrimSuffix(f.Name, ".json"), tileSuffix)
		if !seen[stem] {
			seen[stem] = true
			b.WriteString(stem + "\n")
		}
	}
	return b.String()
}

// writeText writes text to path, whole or not at all.
func writeText(path string, text []byte) error {
	file, err := create(path)
	if err != nil {
		return err
	}
	defer file.discard()
	return file.commit(text)
}

// sparklines is the report of p's columns each drawn as a sparkline: the
// one column's option, as any chart's, or with -d a file a column, each
// named as its column, for the command to write. read is the notes on
// how the file was read, counted its rows as the summary says them, and
// leftOut the columns left out.
func (p csvPlot) sparklines(ask csvAsk, counted string, read []string, leftOut []report.Warning) report.Report {
	names := p.names()
	if len(names) > 1 && ask.dir == "" {
		return *csvUsage("a sparkline draws one column, and %d are to be drawn (%s): -d DIR writes one for each into DIR, or give -y one of them",
			len(names), strings.Join(p.asWrittenNames(names), ", "))
	}
	set := ask.carried(0)
	rest := set.fields()
	foot := markFoot(*set.width.v, *set.height.v)
	texts := make([]string, len(p.ys))
	var files []report.File
	for c, stem := range fileNames(p.asWrittenNames(names)) {
		one := p
		one.ys = p.ys[c : c+1]
		texts[c] = format(one.sparkOption(foot))
		files = append(files, report.File{Name: stem + ".json", Text: bodyText(texts[c], rest)})
	}
	notes := []string{fmt.Sprintf("sparkline of %s by %s (%s), %s", strings.Join(p.asWrittenNames(names), ", "), p.t.asWritten(p.xi), p.along(), counted)}
	notes = append(notes, read...)
	if p.timeAxis() {
		notes = append(notes, p.t.sameDates(p.xi, false)...)
	}
	notes = append(notes, fmt.Sprintf("laid out for %d by %d, which the file carries, so render draws it so with no -w or -h; "+
		"the %d pixels at its foot are kept clear, for the mark drawn there without an account", *set.width.v, *set.height.v, foot))
	var thinned []string
	texts[0], thinned = ask.thinnedToDraw(texts[0], true)
	notes = append(notes, thinned...)
	notes = append(notes, ask.sizeNote(texts[0], p.xKind, true, 1)...)
	notes, aside := csvAside(notes, 1)
	rep := report.Report{Option: json.RawMessage(texts[0]), Text: texts[0], Aside: aside, Warnings: leftOut, Notes: notes}
	if len(leftOut) > 0 {
		rep.Exit = exitcode.Warnings
	}
	rep = inBody(rep, rest)
	if ask.dir != "" {
		// Each is in its file: stdout is their paths, and --json's
		// outputs.
		rep.Option, rep.Text, rep.Files = nil, "", files
	}
	return rep
}

// notNameLetters is a run of what a file's name is written without: all
// but letters, digits, a dot and an underscore.
var notNameLetters = regexp.MustCompile(`[^\p{L}\p{N}._]+`)

// deviceName is a name Windows keeps for a device, whatever follows a
// dot after it: a file called nul.json is not one.
var deviceName = regexp.MustCompile(`(?i)^(con|prn|aux|nul|com[0-9]|lpt[0-9])(\.|$)`)

// fileNames is a file's name for each column's, without its extension:
// the name itself, but that each run of what a path, a shell or a link
// would read as more than a name's letter (a slash, a space, a colon) is
// one dash, and none stands at either end, nor a dot. A name with
// nothing left, or a device's, is column or starts with it; and one a
// column before it has, whatever the case of its letters, gets -2, as a
// file system that reads A and a as one would have it.
func fileNames(names []string) []string {
	out := make([]string, len(names))
	taken := map[string]bool{}
	for n, name := range names {
		stem := strings.Trim(notNameLetters.ReplaceAllString(name, "-"), "-.")
		switch {
		case stem == "":
			stem = "column"
		case deviceName.MatchString(stem):
			stem = "column-" + stem
		}
		out[n] = stem
		for k := 2; taken[strings.ToLower(out[n])]; k++ {
			out[n] = stem + "-" + strconv.Itoa(k)
		}
		taken[strings.ToLower(out[n])] = true
	}
	return out
}

// writeEach puts each of rep's files into dir, made if it is not there,
// as writeOption puts the one: each whole, or not at all. stdout is
// their paths, a line each, in the columns' order.
func writeEach(dir string, rep report.Report) report.Report {
	fail := func(path string, err error) report.Report {
		bad := unwritable(path, err)
		bad.Error.Title = "The option could not be written"
		return bad
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fail(dir, err)
	}
	var paths strings.Builder
	for _, f := range rep.Files {
		out := filepath.Join(dir, f.Name)
		if err := writeText(out, []byte(f.Text)); err != nil {
			return fail(out, err)
		}
		rep.Outputs = append(rep.Outputs, report.Output{Path: out, Format: "json", Bytes: int64(len(f.Text))})
		paths.WriteString(out + "\n")
	}
	rep.Text = paths.String()
	// Said, not on stdout: that is the charts' paths, for render.
	order := filepath.Join(dir, orderFile)
	if err := writeText(order, []byte(columnsOrder(rep.Files))); err != nil {
		return fail(order, err)
	}
	note := order + " keeps the columns' order, which render --table's rows keep, as DIR/*.json is in the alphabet's"
	rep.Notes = append(rep.Notes, note)
	rep.Aside += "chartshot csv: " + note + "\n"
	return rep
}
