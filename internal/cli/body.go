package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/kmoneil/chartshot-cli/internal/exitcode"
	"github.com/kmoneil/chartshot-cli/internal/report"
)

// A chart's file may be the server's body (t136): {"option": {...},
// "locale": "de", "width": 960, "height": 540}, the chart with the
// settings it is drawn with, as POST /v1/chart reads it. A German chart
// was drawn with English numbers for a --locale forgotten once, and one
// laid out for 960 by 540 at the default size. The option stays the
// chart as the reference reads it, with no setting inside it: the
// settings sit beside it, as in a request. render, validate and url
// take each from the file where no flag gives it; thin and csv --over
// keep them; csv writes them when given one.

// bodyHelp is the part of render's, validate's and url's help on a body.
const bodyHelp = "The server's body as FILE:\n" +
	"A FILE whose top level has option is the server's body, {\"option\": {...},\n" +
	"\"width\": 960, \"height\": 540, \"locale\": \"de\"}: the chart and the settings it\n" +
	"is drawn with, each used where no flag gives one (csv --locale writes one).\n"

// settings are what a body carries beside its option, each unset where
// it carries none.
type settings struct {
	width, height             optInt
	dpr                       optFloat
	format, theme, bg, locale string
	// timeZone is the clock a time axis is labelled on (t323).
	timeZone    string
	checkColors bool
	// columns, rows and ascii are a chart's as text.
	columns, rows optInt
	ascii         bool
	// plays is how many times an animation plays (chartshot/t184).
	plays optInt
}

// sizeMistake is what is wrong with -w or -h in a file that carries them:
// one the server refuses was written, and refused only when drawn.
func (s settings) sizeMistake() string {
	for _, side := range []struct {
		name string
		v    *int
	}{{"-w", s.width.v}, {"-h", s.height.v}} {
		if side.v != nil && (*side.v < 16 || *side.v > maxFigureSide) {
			return fmt.Sprintf("%s is the image's size in pixels, 16 to %d, and was given %d", side.name, maxFigureSide, *side.v)
		}
	}
	return ""
}

// bodyFields are the server's body's fields, as its POST /v1/chart
// reads them.
var bodyFields = []string{"option", "width", "height", "pixelRatio", "format", "theme", "background", "locale", "timeZone", "checkColors", "columns", "rows", "ascii", "plays"}

// chartFile is a chart's file as read: its option as written, and where
// the file is a body, the body in the order it is written and the
// settings it carries.
type chartFile struct {
	option []byte
	body   obj
	set    settings
}

// readChart reads a chart's file as readOption does, and a body as one.
func readChart(ctx context.Context, inv *Invocation, name string) (chartFile, *report.Report) {
	data, bad := readOption(ctx, inv, name)
	if bad != nil {
		return chartFile{}, bad
	}
	return asBody(data, shownInput(name))
}

// asBody is data, JSON, as a chart's file: the server's body where its
// top level is an object with an option, and else an option as it
// stands. An option has no key option at its top: the reference has
// none.
func asBody(data []byte, shown string) (chartFile, *report.Report) {
	var top map[string]json.RawMessage
	if json.Unmarshal(data, &top) != nil || top["option"] == nil {
		return chartFile{option: data}, nil
	}
	var unknown []string
	for k := range top {
		if !slices.Contains(bodyFields, k) {
			unknown = append(unknown, "`"+k+"`")
		}
	}
	if len(unknown) > 0 {
		slices.Sort(unknown)
		return chartFile{}, badBody(fmt.Sprintf("%s has an option, so it is read as the server's body, which has no %s", shown, listed(unknown)))
	}
	f := chartFile{option: bytes.TrimSpace(top["option"])}
	if bad := f.set.read(top, shown); bad != nil {
		return chartFile{}, bad
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	v, _ := ordered(dec)
	f.body, _ = v.(obj)
	return f, nil
}

// read is s as the body top holds it, each field of the kind the server
// takes, or the report of one that is not.
func (s *settings) read(top map[string]json.RawMessage, shown string) *report.Report {
	field := func(name string, into any, kind string) *report.Report {
		raw, ok := top[name]
		if !ok || json.Unmarshal(raw, into) == nil {
			return nil
		}
		return badBody(fmt.Sprintf("%s's %s is %s, and was %s", shown, name, kind, bytes.TrimSpace(raw)))
	}
	var width, height, columns, rows, plays *int
	var dpr *float64
	var check, ascii *bool
	for _, bad := range []*report.Report{
		field("width", &width, "a whole number of pixels"),
		field("height", &height, "a whole number of pixels"),
		field("pixelRatio", &dpr, "a number, such as 2"),
		field("format", &s.format, "png, svg, gif, apng, txt or ansi"),
		field("theme", &s.theme, "a theme's name"),
		field("background", &s.bg, "a colour, or transparent"),
		field("locale", &s.locale, "a language, such as de"),
		field("timeZone", &s.timeZone, "a time zone, such as Europe/Berlin"),
		field("checkColors", &check, "true or false"),
		field("columns", &columns, "a whole number of columns"),
		field("rows", &rows, "a whole number of rows"),
		field("ascii", &ascii, "true or false"),
		field("plays", &plays, "a whole number of times, 0 to 100"),
	} {
		if bad != nil {
			return bad
		}
	}
	s.width, s.height, s.dpr = optInt{v: width}, optInt{v: height}, optFloat{dpr}
	s.checkColors = check != nil && *check
	s.columns, s.rows = optInt{v: columns}, optInt{v: rows}
	s.ascii = ascii != nil && *ascii
	s.plays = optInt{v: plays}
	return nil
}

// badBody is the report of a body that is not one the server reads.
func badBody(detail string) *report.Report {
	return &report.Report{Exit: exitcode.MalformedInput, Error: &report.Error{
		Code:   report.CodeInvalidJSON,
		Title:  "The file is not a body the server reads",
		Detail: detail,
		Hint: "a file whose top level has option is the server's body: option, and beside it width, height, pixelRatio, format, " +
			"theme, background, locale, timeZone, checkColors, columns, rows, ascii and plays; nothing was sent to the server",
	}}
}

// or is s, and where s leaves one unset, file's: a flag wins over what
// the file carries.
func (s settings) or(file settings) settings {
	if s.width.v == nil {
		s.width = file.width
	}
	if s.height.v == nil {
		s.height = file.height
	}
	if s.dpr.v == nil {
		s.dpr = file.dpr
	}
	if s.columns.v == nil {
		s.columns = file.columns
	}
	if s.rows.v == nil {
		s.rows = file.rows
	}
	if s.plays.v == nil {
		s.plays = file.plays
	}
	s.ascii = s.ascii || file.ascii
	for _, f := range []struct{ mine, theirs *string }{
		{&s.format, &file.format}, {&s.theme, &file.theme}, {&s.bg, &file.bg}, {&s.locale, &file.locale}, {&s.timeZone, &file.timeZone},
	} {
		if *f.mine == "" {
			*f.mine = *f.theirs
		}
	}
	s.checkColors = s.checkColors || file.checkColors
	return s
}

// with is o with the settings a chart's file carries where no flag gave
// one.
func (o *chartOptions) with(file settings) *chartOptions {
	mine := settings{
		width: o.width, height: o.height, dpr: o.dpr, theme: o.theme, bg: o.bg, locale: o.locale, timeZone: o.timeZone, checkColors: o.checkColors,
		columns: o.cols, rows: o.rows, ascii: o.ascii, plays: o.plays,
	}.or(file)
	out := *o
	out.width, out.height, out.dpr = mine.width, mine.height, mine.dpr
	out.theme, out.bg, out.locale, out.timeZone, out.checkColors = mine.theme, mine.bg, mine.locale, mine.timeZone, mine.checkColors
	out.cols, out.rows, out.ascii, out.plays = mine.columns, mine.rows, mine.ascii, mine.plays
	return &out
}

// fields is s as a body's fields beside its option, in the server's
// order: those it carries.
func (s settings) fields() obj {
	var o obj
	if s.width.v != nil {
		o = append(o, kv{"width", *s.width.v})
	}
	if s.height.v != nil {
		o = append(o, kv{"height", *s.height.v})
	}
	if s.dpr.v != nil {
		o = append(o, kv{"pixelRatio", *s.dpr.v})
	}
	for _, f := range []kv{{"format", s.format}, {"theme", s.theme}, {"background", s.bg}, {"locale", s.locale}, {"timeZone", s.timeZone}} {
		if f.v != "" {
			o = append(o, f)
		}
	}
	if s.checkColors {
		o = append(o, kv{"checkColors", true})
	}
	if s.columns.v != nil {
		o = append(o, kv{"columns", *s.columns.v})
	}
	if s.rows.v != nil {
		o = append(o, kv{"rows", *s.rows.v})
	}
	if s.ascii {
		o = append(o, kv{"ascii", true})
	}
	if s.plays.v != nil {
		o = append(o, kv{"plays", *s.plays.v})
	}
	return o
}

// bodyText is a body's text: option's, as it was written, under
// "option", and then each of rest's fields a line.
func bodyText(option string, rest obj) string {
	var b strings.Builder
	b.WriteString("{\n  \"option\": ")
	// No line ends inside a JSON string, so each after the first is the
	// option's own, and moves in with it.
	b.WriteString(strings.ReplaceAll(strings.TrimRight(option, "\n"), "\n", "\n  "))
	for _, f := range rest {
		b.WriteString(",\n  ")
		writeJSON(&b, f.k)
		b.WriteString(": ")
		writeJSON(&b, f.v)
	}
	b.WriteString("\n}\n")
	return b.String()
}

// rest is a body's fields but its option, as written.
func (f chartFile) rest() obj {
	return f.body.without("option")
}

// inBody is rep with what it writes as the server's body, rest beside
// its option, where rest has a field: --json's option stays the option,
// and its settings are rest.
func inBody(rep report.Report, rest obj) report.Report {
	if rep.Error != nil || len(rest) == 0 {
		return rep
	}
	rep.Text = bodyText(rep.Text, rest)
	var b strings.Builder
	writeJSON(&b, rest)
	rep.Settings = json.RawMessage(b.String())
	return rep
}

// slideSized is whether --slide writes the size it lays a chart out for
// into the file: when -w and -h are not given.
func (a csvAsk) slideSized() bool {
	return a.slide && a.set.width.v == nil && a.set.height.v == nil
}

// givenWidth is -w's width, or 0 where it is not given.
func (a csvAsk) givenWidth() int {
	if a.set.width.v == nil {
		return 0
	}
	return *a.set.width.v
}

// givenHeight is -h's height, or 0 where it is not given.
func (a csvAsk) givenHeight() int {
	if a.set.height.v == nil {
		return 0
	}
	return *a.set.height.v
}

// tallNote is what stderr says of a chart of what (3 panels, 7
// questions) that needs height pixels for room for each part: the height
// it is laid out for where the file carries it, else the -h to draw it
// at, and where -h gives less, that it does and the labels crowd (a run
// drew three panels at 450 and found them piled up, t174). Nothing where
// -h gives need, the least with room: height is need rounded up, and
// -h 540 was called short of a 550 where 502 had room (t246).
func tallNote(what, each string, height, need int, carried bool, given int) string {
	switch {
	case carried:
		return fmt.Sprintf("%s: laid out %d high, for room %s", what, height, each)
	case given >= need:
		return ""
	case given > 0:
		return fmt.Sprintf("%s: -h %d is short of the %d they need, and their labels crowd: -h %d or taller gives room %s", what, given, height, height, each)
	}
	return fmt.Sprintf("%s: render it -h %d or taller, for room %s", what, height, each)
}

// slideBox is the size --slide lays a chart out for: 800 by 450, or by
// tall, the height a chart of panels or many bars asks for (0 for one
// that is not tall). Such a chart's file carried no size, and help said
// --slide's does: drawn as it was, it came out 600 by 400, its slide-sized
// text piled up (t174).
func slideBox(tall int) (width, height int) {
	if tall > 0 {
		return 800, tall
	}
	return 800, 450
}

// carried is the settings csv's file carries: --locale, -w and -h as
// given, --slide's size, a stack of panels' height where -h gives none,
// and where none of these gives one, --over's file's. tall is the height
// a chart of panels or many bars asks for, or 0.
//
// A stack drawn at the default 400 high had its names under the lines
// of the panel above and exited 4, with csv saying on the same call that
// it needed 700: no -h was given, so no height of the caller's is kept
// by drawing it short (t265). The width stays the default or -w's.
func (a csvAsk) carried(tall int) settings {
	s := a.set
	if a.slideSized() {
		w, h := slideBox(tall)
		s.width, s.height = optInt{v: &w}, optInt{v: &h}
	}
	if a.stack > 0 && s.height.v == nil {
		h := a.stack
		s.height = optInt{v: &h}
	}
	if a.kind == "sparkline" || a.kind == "number" {
		// A sparkline's size, or a number tile's, where -w or -h gives
		// no other.
		w, h := sparkWidth, sparkHeight
		if a.kind == "number" {
			w, h = tileWidth, tileHeight
		}
		if s.width.v == nil {
			s.width = optInt{v: &w}
		}
		if s.height.v == nil {
			s.height = optInt{v: &h}
		}
	}
	if a.over != nil {
		s = s.or(a.over.set)
	}
	return s
}

// carry is csv's rep as it writes it: the server's body where its file
// carries settings, and the option as it stands where it carries none.
//
// An option past what the server takes without an account exits 4, as
// csv's warnings do: sizeNote said it would be refused, and the exit
// said all was well (t237). Drawn, the server's answer is the exit
// (t396).
func (a csvAsk) carry(rep report.Report, tall int) report.Report {
	if rep.Exit == exitcode.OK && !a.drawn && sentSize(rep.Text) > freeOption {
		rep.Exit = exitcode.Warnings
	}
	rest := a.carried(tall).fields()
	if rep.Error == nil && len(rest) > 0 && !a.drawn {
		// Said, as -w alone moves the chart under option, and a script
		// that edited .series found none (t500).
		keys := make([]string, len(rest))
		for i, f := range rest {
			keys[i] = f.k
		}
		note := fmt.Sprintf("the JSON is the server's body, the chart under option with %s beside it: a script finds the series at .option.series", listed(keys))
		// On stderr alone: --json's object has option at its top whatever
		// is beside it.
		rep.Aside += "chartshot csv: " + note + "\n"
	}
	return inBody(rep, rest)
}
