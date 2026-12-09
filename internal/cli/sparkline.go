package cli

import (
	"encoding/json"
	"fmt"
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

// sparkFoot is the room under a sparkline's line: what keeps the mark
// drawn without an account at the bottom right of every one of a row,
// clear of the line, where with less it moved to whichever corner the
// line left free.
const sparkFoot = 20

// sparklineMistake is what is wrong with a call for sparklines, or with
// -d without one: a sparkline is the line alone, so what names, labels
// or measures a chart has nothing of its to act on. --target and --limit
// are refused before it, for any type but bars' (derivedMistake).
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
		{len(a.highlight) > 0, "--highlight"}, {a.slide, "--slide"}, {a.unit != "", "--unit"}, {a.sort != "", "--sort"},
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
// its last. Dates are spaced by time, and anything else evenly.
func (p csvPlot) sparkOption() obj {
	t, xi, i := p.t, p.xi, p.ys[0]
	x := obj{{"type", "category"}, {"show", false}, {"boundaryGap", false}}
	if p.timeAxis() {
		x = obj{{"type", "time"}, {"show", false}}
	}
	data := t.seriesData(xi, i, p.timeAxis())
	line := obj{{"name", t.header[i]}, {"type", "line"}, {"symbol", "none"}, {"lineStyle", obj{{"width", 2}, {"color", palette[0]}}}, {"data", data}}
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
		line = append(line, kv{"markPoint", obj{{"symbol", "circle"}, {"symbolSize", 6}, {"itemStyle", obj{{"color", palette[0]}}},
			{"label", obj{{"show", false}}}, {"data", []any{obj{{"coord", at}}}}}})
		break
	}
	return obj{
		{"grid", obj{{"left", 4}, {"right", 8}, {"top", 6}, {"bottom", sparkFoot}}},
		{"xAxis", x},
		{"yAxis", obj{{"type", "value"}, {"show", false}, {"scale", true}}},
		{"series", []any{line}},
	}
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
			len(names), strings.Join(names, ", "))
	}
	set := ask.carried(false)
	rest := set.fields()
	texts := make([]string, len(p.ys))
	var files []report.File
	for c, stem := range fileNames(names) {
		one := p
		one.ys = p.ys[c : c+1]
		texts[c] = format(one.sparkOption())
		files = append(files, report.File{Name: stem + ".json", Text: bodyText(texts[c], rest)})
	}
	notes := []string{fmt.Sprintf("sparkline of %s by %s (%s), %s", strings.Join(names, ", "), p.t.header[p.xi], p.along(), counted)}
	notes = append(notes, read...)
	if p.timeAxis() {
		notes = append(notes, p.t.sameDates(p.xi, false)...)
	}
	notes = append(notes, fmt.Sprintf("laid out for %d by %d, which the file carries, so render draws it so with no -w or -h; "+
		"the %d pixels at its foot are kept clear, for the mark drawn there without an account", *set.width.v, *set.height.v, sparkFoot))
	notes = append(notes, sizeNote(texts[0], p.xKind, ask.every)...)
	var aside strings.Builder
	for _, n := range notes {
		aside.WriteString("chartshot csv: " + n + "\n")
	}
	rep := report.Report{Option: json.RawMessage(texts[0]), Text: texts[0], Aside: aside.String(), Warnings: leftOut, Notes: notes}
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
		file, err := create(out)
		if err != nil {
			return fail(out, err)
		}
		err = file.commit([]byte(f.Text))
		file.discard()
		if err != nil {
			return fail(out, err)
		}
		rep.Outputs = append(rep.Outputs, report.Output{Path: out, Format: "json", Bytes: int64(len(f.Text))})
		paths.WriteString(out + "\n")
	}
	rep.Text = paths.String()
	return rep
}
