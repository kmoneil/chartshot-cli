package cli

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/kmoneil/chartshot-cli/internal/report"
)

// --over (t132): an option of one's own laid over the one csv makes, so
// that what was typed into it by hand (colours, a band over an outage,
// a font) is kept when csv draws next month's file, with no build script
// for it.

// overlay is --over's file: its option, read in the order it is
// written, and the file as a note names it.
type overlay struct {
	option obj
	shown  string
	// set is what the file carries beside its option where it is the
	// server's body (t136), which csv's file then carries too.
	set settings
}

// readOver reads --over's file, which is JSON and an object: an option,
// or the part of one that is one's own. nil for none.
func readOver(ctx context.Context, inv *Invocation, name, csvFile string) (*overlay, *report.Report) {
	if name == "" {
		return nil, nil
	}
	if name == "-" && csvFile == "-" {
		rep := inv.usagef("--over - and the CSV - would both be read from stdin: give one of them as a file")
		return nil, &rep
	}
	return readPart(ctx, inv, "--over", name)
}

// readPart reads the file flag names, --over's or --style's: an option,
// or a part of one, or the server's body, whose option it is and whose
// settings are kept.
func readPart(ctx context.Context, inv *Invocation, flag, name string) (*overlay, *report.Report) {
	data, bad := readOption(ctx, inv, name)
	if bad != nil {
		bad.Error.Hint = flag + " takes an option, or a part of one, as JSON"
		return nil, bad
	}
	f, bad := asBody(data, shownInput(name))
	if bad != nil {
		return nil, bad
	}
	if f.body != nil {
		// Last month's file as csv --locale wrote it: its option is laid
		// over, and its settings kept.
		o, isObj := orderedObject(f.option)
		if !isObj {
			rep := inv.usagef("%s %s is the server's body, and its option is not an object of an option's keys", flag, shownInput(name))
			return nil, &rep
		}
		return &overlay{option: o, shown: shownInput(name), set: f.set}, nil
	}
	o, isObj := orderedObject(data)
	if !isObj {
		rep := inv.usagef("%s %s is not an object of an option's keys: %s takes an option, or a part of one ({\"color\": [...]})", flag, shownInput(name), flag)
		return nil, &rep
	}
	return &overlay{option: o, shown: shownInput(name)}, nil
}

// orderedObject is data, JSON, as an object in the order it is written,
// and whether it is one.
func orderedObject(data []byte) (obj, bool) {
	dec := json.NewDecoder(bytes.NewReader(bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))))
	dec.UseNumber()
	v, err := ordered(dec)
	o, isObj := v.(obj)
	return o, err == nil && isObj
}

// titled is the title and the line under it of a chart drawn over o:
// --title's and --subtitle's where given, and else the file's, and
// whether the title is the file's. csv lays the chart out for them, as
// it did when the file was drawn: laid over afterwards, a file's title
// was none to csv, which named the year it says along x and refused
// --subtitle (t193).
func (o *overlay) titled(title, subtitle string) (string, string, bool) {
	if o == nil {
		return title, subtitle, false
	}
	t, _ := keyOf(o.option, "title").(obj)
	text, _ := keyOf(t, "text").(string)
	sub, _ := keyOf(t, "subtext").(string)
	return cmp.Or(title, text), cmp.Or(subtitle, sub), title == "" && text != ""
}

// ordered is the next JSON value dec reads, its objects as obj, in the
// order their keys are written (a key written twice is the last one, as
// encoding/json reads it), and its numbers as written.
func ordered(dec *json.Decoder) (any, error) {
	return jsonWalk{dec: dec}.value(1)
}

// orderedAsWritten is ordered, of the JSON in data, with each list csv
// wrote compact, no space after its commas, read as one: what format
// writes back is then spaced as csv wrote it, a year of days still a
// line.
func orderedAsWritten(data []byte) (any, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	return jsonWalk{dec, data}.value(1)
}

// jsonWalk reads the JSON dec does in order; where it is data's, with
// the lists it holds that are written compact as such.
type jsonWalk struct {
	dec  *json.Decoder
	data []byte
}

// deepestJSON is how many lists and objects deep a value is read, as
// encoding/json has it, whose Token has no limit: 18 MB of [ alone ran
// out of stack, which nothing recovers from (t573).
const deepestJSON = 10000

// value is the next value, a list or an object the depth'th in.
func (w jsonWalk) value(depth int) (any, error) {
	tok, err := w.dec.Token()
	if err != nil {
		return nil, err
	}
	delim, opens := tok.(json.Delim)
	switch {
	case !opens:
		return tok, nil
	case depth > deepestJSON:
		return nil, errors.New("exceeded max depth")
	case delim == '{':
		return w.object(depth)
	}
	return w.list(depth)
}

func (w jsonWalk) object(depth int) (any, error) {
	o := keyed{o: obj{}}
	for w.dec.More() {
		k, err := w.dec.Token()
		if err != nil {
			return nil, err
		}
		v, err := w.value(depth + 1)
		if err != nil {
			return nil, err
		}
		o.set(k.(string), v)
	}
	_, err := w.dec.Token()
	return o.o, err
}

func (w jsonWalk) list(depth int) (any, error) {
	list, tight := []any{}, false
	for w.dec.More() {
		v, err := w.value(depth + 1)
		if err != nil {
			return nil, err
		}
		if at := int(w.dec.InputOffset()); len(list) == 0 && at+1 < len(w.data) && w.data[at] == ',' {
			tight = !strings.ContainsRune(" \t\r\n", rune(w.data[at+1]))
		}
		list = append(list, v)
	}
	_, err := w.dec.Token()
	if tight {
		return compact(list), err
	}
	return list, err
}

// laidOver is o with over's keys laid over it, and the notes that say
// what was: objects merged key by key, series by name (or by place, for
// one with none), and anything else the file's in place of csv's. The
// numbers are csv's: of a series' data (and a sankey's links) and an
// axis's labels, the file's are left out, so last month's option,
// edited, can be laid over this month's; and with them what else csv drew
// from its numbers (lastData). The title and the line under it are the
// file's unless --title or --subtitle gives them.
func laidOver(o obj, over *overlay, ask csvAsk) (obj, []string) {
	if over == nil {
		return o, nil
	}
	out := keyedFrom(o)
	var laid, kept []string
	var sl seriesLaid
	last := newLastData(o, over.option, ask)
	for _, e := range over.option {
		v := last.of(e.k, e.v)
		if v == nil && e.v != nil {
			continue
		}
		switch e.k {
		case "series":
			v, sl = laySeries(out.get("series"), v, last, &kept)
			laid = append(laid, sl.laid...)
		case "title":
			v = lay(out.get("title"), withoutAsked(v, ask), e.k, &kept)
			laid = append(laid, e.k)
		case "graphic":
			all := layGraphics(out.get("graphic"), v, &kept)
			if len(all) == 0 {
				continue
			}
			v = all
			laid = append(laid, e.k)
		case "aria":
			// A description csv wrote says the file's own numbers, as
			// its data does: left out with them, and csv's of the CSV
			// kept (t304). One written by hand is laid as any key is.
			var ok bool
			if v, ok = csvDescribed(v); !ok {
				kept = append(kept, "description")
			}
			if v == nil {
				continue
			}
			v = lay(out.get(e.k), v, e.k, &kept)
			laid = append(laid, e.k)
		default:
			v = lay(out.get(e.k), v, e.k, &kept)
			laid = append(laid, e.k)
		}
		out.set(e.k, v)
	}
	kept = append(kept, last.left...)
	var notes []string
	if len(laid) > 0 {
		notes = append(notes, fmt.Sprintf("laid %s over the option: %s", over.shown, listed(laid)))
	}
	if sl.numbers > 0 {
		kept = append(kept, fmt.Sprintf("data of %d series", sl.numbers))
	}
	if sl.ends > 0 {
		kept = append(kept, fmt.Sprintf("end number of %d series", sl.ends))
	}
	if len(kept) > 0 {
		notes = append(notes, fmt.Sprintf("left out %s's %s: csv draws them from the CSV", over.shown, listed(kept)))
	}
	for _, name := range sl.added {
		notes = append(notes, fmt.Sprintf("%s's series %s is no series csv drew, and is added as it is: a line of one's own, or a column gone from the CSV", over.shown, name))
	}
	if len(sl.renamed) > 0 {
		notes = append(notes, fmt.Sprintf("%s's names are kept: %s", over.shown, listed(sl.renamed)))
	}
	return out.o, notes
}

// layGraphics is the file's graphics, over, beside csv's, was. The file's
// footnote is csv's now (footnoted), and the rest are added to csv's, not
// laid over them by place; but one of the same words, Volume over a
// candlestick's bars, is csv's own, and was drawn twice (t553).
func layGraphics(was, over any, kept *[]string) []any {
	words := func(g any) any { return keyOf(objOf(keyOf(objOf(g), "style")), "text") }
	var all []any
	for _, g := range listOf(was) {
		all = append(all, g)
	}
	for _, g := range withoutFootnote(listOf(over)) {
		at := slices.IndexFunc(all, func(own any) bool { return words(g) != nil && words(own) == words(g) })
		if at < 0 {
			all = append(all, g)
			continue
		}
		all[at] = lay(all[at], g, "graphic", kept)
	}
	return all
}

// named is names, the series csv drew, each as the file names a series
// it lays over one (laySeries): Linux for linux.
func (o *overlay) named(names []string) []string {
	if o == nil {
		return names
	}
	out := slices.Clone(names)
	for _, s := range listOf(keyOf(o.option, "series")) {
		if name, _ := keyOf(objOf(s), "name").(string); name != "" {
			for _, at := range matching(names, name) {
				out[at] = name
			}
		}
	}
	return out
}

// seriesLaid is what laySeries did: the series laid over, as a note
// names them, the file's names; how many had numbers of the file's left
// out, and how many an end label's number; those added, named for no
// series csv drew; and the file's names that are not csv's, Linux for
// linux (t193).
type seriesLaid struct {
	laid, added, renamed []string
	numbers, ends        int
}

// endsAsked is the names of the file's series whose lines end in a
// number written out (an end label --labels wrote, 820): csv writes
// each its number again from the CSV, as --labels does, so that next
// month's file, laid over, does not draw last month's number by this
// month's point (t273). A label of one's own in a template ({a}) is
// no number of the data's, and is kept as it is.
func (o *overlay) endsAsked() map[string]bool {
	if o == nil {
		return nil
	}
	asked := map[string]bool{}
	for _, s := range listOf(keyOf(o.option, "series")) {
		name, _ := keyOf(s, "name").(string)
		if label, ok := keyOf(s, "endLabel").(obj); ok && name != "" && keyOf(label, "show") != false && writtenOut(label) {
			asked[name] = true
		}
	}
	return asked
}

// writtenOut is whether a label's text is written out, a number as
// csv writes one, and not a template the server fills in.
func writtenOut(label obj) bool {
	text, ok := keyOf(label, "formatter").(string)
	return ok && !strings.Contains(text, "{")
}

// endOwn is the file's end label of a series, over, as it is laid over
// csv's, was: its number and where csv moved it to keep it clear of
// another (t244) are of the data, and csv's, and the rest (its colour, a
// font) the file's. Where csv wrote none, a number the file writes out
// is last month's, and the label is left out. Whether a number of the
// file's was left out is said too.
func endOwn(was, over any) (any, bool) {
	label, ok := over.(obj)
	if !ok || !writtenOut(label) {
		return over, false
	}
	if _, wrote := was.(obj); !wrote {
		return nil, true
	}
	return label.without("formatter").without("offset"), true
}

// withoutAsked is the file's title less what --title and --subtitle give.
func withoutAsked(v any, ask csvAsk) any {
	t, ok := v.(obj)
	if !ok {
		return v
	}
	if ask.title != "" {
		t = t.without("text")
	}
	if ask.subtitle != "" {
		t = t.without("subtext")
	}
	return t
}

// lay is over laid over was, a value of the option at path: two objects
// merged, each key laid over its own; an object over a list of them
// (panels' axes and grids) laid over each; a list of objects over a list
// (or over one object, a list of one) by place; and anything else
// over's. An axis's data, its labels, are csv's, and the file's are
// named in kept.
func lay(was, over any, path string, kept *[]string) any {
	switch o := over.(type) {
	case obj:
		return layObj(was, o, path, kept)
	case []any:
		return layList(was, o, path, kept)
	}
	return over
}

// layObj is lay of an object: over each of a list of them, or merged
// into one.
func layObj(was any, over obj, path string, kept *[]string) any {
	if list, ok := was.([]any); ok && slices.ContainsFunc(list, isObj) {
		out := slices.Clone(list)
		for n, e := range list {
			// Not over a hidden axis of csv's (bandedTargets): a file's
			// one x axis, a category one, is the bars' own.
			if e, ok := e.(obj); ok && axisKey(path) && keyOf(e, "show") == false {
				continue
			}
			out[n] = lay(e, over, fmt.Sprintf("%s[%d]", path, n), kept)
		}
		return out
	}
	w, ok := was.(obj)
	if !ok {
		return over
	}
	out := keyedFrom(w)
	for _, e := range over {
		if e.k == "data" && axisKey(path) && out.get("data") != nil {
			*kept = append(*kept, path+".data")
			continue
		}
		out.set(e.k, lay(out.get(e.k), e.v, path+"."+e.k, kept))
	}
	return out.o
}

// layList is lay of a list: of objects, by place over a list or a lone
// object; else in place of was.
func layList(was any, over []any, path string, kept *[]string) any {
	// was may be nothing: a key csv's option does not have.
	w, _ := was.([]any)
	lone := false
	if one, ok := was.(obj); ok {
		w, lone = []any{one}, true
	}
	if w == nil || !slices.ContainsFunc(over, isObj) {
		return over
	}
	out := slices.Clone(w)
	for n, e := range over {
		if n < len(out) {
			out[n] = lay(out[n], e, fmt.Sprintf("%s[%d]", path, n), kept)
		} else {
			out = append(out, e)
		}
	}
	if lone && len(out) == 1 {
		return out[0]
	}
	return out
}

// axisKey is whether path is an axis, whose data is its labels: xAxis,
// or yAxis[1], and not a key under one.
func axisKey(path string) bool {
	return !strings.Contains(path, ".") && (strings.HasPrefix(path, "xAxis") || strings.HasPrefix(path, "yAxis"))
}

func isObj(v any) bool {
	_, ok := v.(obj)
	return ok
}

// laySeries is the file's series laid over csv's: each by its name, or,
// with none, by its place among the file's. One named for no series csv
// drew is added after them, as it is (a line of one's own, or a column
// gone from the CSV). A series csv drew keeps its data and links.
func laySeries(was, over any, last *lastData, kept *[]string) (any, seriesLaid) {
	list, ok := over.([]any)
	if one, isOne := over.(obj); isOne {
		list, ok = []any{one}, true
	}
	drawn, _ := was.([]any)
	switch {
	case !ok:
		// Not a series, nor a list of them: csv's are kept whole.
		*kept = append(*kept, "series")
		return was, seriesLaid{}
	case drawn == nil:
		return over, seriesLaid{laid: []string{"series"}}
	}
	out := slices.Clone(drawn)
	var names []string
	for _, s := range drawn {
		name, _ := keyOf(objOf(s), "name").(string)
		names = append(names, name)
	}
	var sl seriesLaid
	// The second series of a name is laid over the second of it:
	// --rolling's mean and its faint numbers are named alike.
	used := map[string]int{}
	for n, e := range list {
		s, isS := e.(obj)
		if !isS {
			// null, or a number: no series at all.
			continue
		}
		name, _ := keyOf(s, "name").(string)
		at := n
		if name != "" {
			at = -1
			if m := matching(names, name); len(m) > used[name] {
				at = m[used[name]]
				used[name]++
			}
		}
		if at < 0 || at >= len(out) {
			out = append(out, e)
			sl.added = append(sl.added, seriesName(name, n))
			continue
		}
		merged, numbers, endLeft := layOneSeries(objOf(out[at]), s, last, kept)
		out[at] = merged
		sl.ends += btoi(endLeft)
		sl.laid = append(sl.laid, "series "+seriesName(cmp.Or(name, names[at]), at))
		if name != "" && name != names[at] {
			sl.renamed = append(sl.renamed, name+" for "+names[at])
		}
		sl.numbers += btoi(numbers)
	}
	return out, sl
}

// layOneSeries is the file's series s laid over csv's, drawn: each key
// of s over its own, but its numbers (data, a sankey's links) and its
// end number, which are csv's from the CSV. Whether s had numbers, and
// an end number, left out is said too.
func layOneSeries(drawn, s obj, last *lastData, kept *[]string) (obj, bool, bool) {
	numbers, endLeft := false, false
	out := keyedFrom(drawn)
	for _, k := range s {
		if k.k == "data" || k.k == "links" {
			numbers = true
			continue
		}
		v := last.ofSeries(k.k, k.v, out.get(k.k))
		if v == nil && k.v != nil {
			continue
		}
		if k.k == "endLabel" {
			v, endLeft = endOwn(out.get("endLabel"), v)
			if v == nil {
				continue
			}
		}
		out.set(k.k, lay(out.get(k.k), v, "series."+k.k, kept))
	}
	return out.o, numbers, endLeft
}

// seriesName is a series as a note names it: by its name, or its place.
func seriesName(name string, n int) string {
	if name != "" {
		return name
	}
	return fmt.Sprintf("[%d]", n)
}
