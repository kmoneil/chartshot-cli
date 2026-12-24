package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"

	"github.com/kmoneil/chartshot-cli/internal/report"
)

// setFlag is --set's, each as it was given: a value may hold commas (a
// list, a colour as rgba), so one --set is one key, and more are --set
// again.
type setFlag []string

func (l *setFlag) String() string {
	if l == nil {
		return ""
	}
	return strings.Join(*l, " ")
}

func (l *setFlag) Set(v string) error {
	*l = append(*l, v)
	return nil
}

// setHelp is --set's line in the help of each command that takes it.
const setHelp = "set one key of the option before it is written or sent, `PATH=VALUE`: title.text=Sales, series.0.smooth=true, 'grid[].top=118' for each of a list, 'series[pro].lineStyle.width=3' for the entry of that name, quoted, as zsh reads [ ] as a pattern; VALUE is JSON where it reads as JSON (a number, true, a list, an object) and else the text as it stands; --set again for more"

// setting is one --set: the steps of its path into the option, and the
// value put there.
type setting struct {
	steps []pathStep
	value any
}

// pathStep is one step of a path: a key of an object, or of a list an
// index, every entry, or the entries of a name. An index in brackets has
// its text in key too, which may be an entry's name (asMeant).
type pathStep struct {
	kind stepKind
	key  string
	n    int
}

type stepKind int

const (
	stepKey stepKind = iota
	stepIndex
	stepEach
	stepNamed
)

// String is the step as a path writes it, after what came before it.
func (s pathStep) String() string {
	switch s.kind {
	case stepIndex:
		return "[" + strconv.Itoa(s.n) + "]"
	case stepEach:
		return "[]"
	case stepNamed:
		return "[" + s.key + "]"
	}
	return "." + s.key
}

// parseSets is each of --set's as a setting, or what is wrong with how
// one was given.
func parseSets(given setFlag) ([]setting, string) {
	var sets []setting
	for _, g := range given {
		path, value, ok := cutSetting(g)
		if !ok || path == "" {
			return nil, fmt.Sprintf("--set takes PATH=VALUE, as title.text=Sales or series.0.smooth=true, and was given `%s`", g)
		}
		steps, bad := parsePath(path)
		if bad != "" {
			return nil, fmt.Sprintf("--set %s: %s", g, bad)
		}
		sets = append(sets, setting{steps: steps, value: setValue(value)})
	}
	return sets, ""
}

// closing is where the ] is that closes the [ s begins with, a name's own
// brackets passed over (series[p95 [ms]]), or -1.
func closing(s string) int {
	depth := 0
	for i := range len(s) {
		switch s[i] {
		case '[':
			depth++
		case ']':
			if depth--; depth == 0 {
				return i
			}
		}
	}
	return -1
}

// cutSetting is a --set's path and its value, cut at its first = that is
// not in the path's brackets, where a name may have one: series[a=b].x=5
// was cut at the name's (t580).
func cutSetting(g string) (path, value string, ok bool) {
	at := 0
	for at < len(g) && g[at] != '=' {
		if g[at] == '[' {
			end := closing(g[at:])
			if end < 0 {
				return strings.Cut(g, "=")
			}
			at += end
		}
		at++
	}
	if at >= len(g) {
		return g, "", false
	}
	return g[:at], g[at+1:], true
}

// parsePath is a path's steps: keys divided by dots, a number after a
// dot or in brackets an index, empty brackets every entry of a list, and
// any other words in brackets the entries of that name.
func parsePath(path string) ([]pathStep, string) {
	var steps []pathStep
	rest := path
	for rest != "" {
		switch rest[0] {
		case '.':
			if len(steps) == 0 || len(rest) == 1 || rest[1] == '.' || rest[1] == '[' {
				return nil, "a dot in the path has no key by it"
			}
			rest = rest[1:]
		case '[':
			end := closing(rest)
			if end < 0 {
				return nil, "a [ in the path is not closed"
			}
			if len(steps) == 0 {
				return nil, "the path begins with a key of the option, as series[0]"
			}
			in := rest[1:end]
			rest = rest[end+1:]
			switch n, err := strconv.Atoi(in); {
			case in == "":
				steps = append(steps, pathStep{kind: stepEach})
			case err == nil && n >= 0:
				steps = append(steps, pathStep{kind: stepIndex, n: n, key: in})
			default:
				steps = append(steps, pathStep{kind: stepNamed, key: in})
			}
		default:
			end := strings.IndexAny(rest, ".[")
			if end < 0 {
				end = len(rest)
			}
			key := rest[:end]
			rest = rest[end:]
			if n, err := strconv.Atoi(key); err == nil && n >= 0 && len(steps) > 0 {
				steps = append(steps, pathStep{kind: stepIndex, n: n})
			} else {
				steps = append(steps, pathStep{kind: stepKey, key: key})
			}
		}
	}
	return steps, ""
}

// setValue is a value as --set gives it: JSON where the whole of it
// reads as one JSON value, its objects in the order written, and else
// the text itself.
func setValue(text string) any {
	dec := json.NewDecoder(strings.NewReader(text))
	dec.UseNumber()
	v, err := ordered(dec)
	if err != nil {
		return text
	}
	if _, err := dec.Token(); err != io.EOF {
		return text
	}
	return v
}

// setIn is the option o with each setting put into it, or what is wrong
// with one's path in this option.
func setIn(o obj, sets []setting) (obj, string) {
	was := o
	for _, s := range sets {
		v, bad := putAt(o, s.steps, s.value, "")
		if bad != "" {
			return nil, "--set " + pathOf(s.steps) + ": " + bad
		}
		o = v.(obj)
	}
	return retitled(o, was), ""
}

// pathOf is steps as a path writes them.
func pathOf(steps []pathStep) string {
	var b strings.Builder
	for _, s := range steps {
		b.WriteString(s.String())
	}
	return strings.TrimPrefix(b.String(), ".")
}

// putAt is v, the option's value at the path at, with value put where
// steps lead from it. A key an object has none of is added, and the
// objects on the way to it; a list is never made longer, and an entry it
// has none of is a mistake, said with what it has.
func putAt(v any, steps []pathStep, value any, at string) (any, string) {
	if len(steps) == 0 {
		return value, ""
	}
	s, rest := steps[0], steps[1:]
	here := strings.TrimPrefix(at+s.String(), ".")
	list, isList := v.([]any)
	tight, isTight := v.(compact)
	if isTight {
		list, isList = []any(tight), true
	}
	if s.kind == stepKey {
		return putKey(v, s.key, rest, value, at, here)
	}
	if o, isObj := v.(obj); isObj && (s.kind == stepEach || s.kind == stepIndex && s.n == 0) {
		// One object where a list may stand, a chart's one grid or
		// axis: its first, and each of it, is the object itself.
		return putAt(o, rest, value, here)
	}
	if !isList {
		return nil, fmt.Sprintf("%s is %s, and %s takes an entry of a list", shownAt(at), aKind(v), s.String())
	}
	s, bad := s.asMeant(list, at)
	if bad != "" {
		return nil, bad
	}
	out := make([]any, len(list))
	copy(out, list)
	var hit int
	for i, e := range list {
		switch {
		case s.kind == stepIndex && i != s.n:
			continue
		case s.kind == stepNamed && nameOf(e) != s.key:
			continue
		}
		put, bad := putAt(e, rest, value, here)
		if bad != "" {
			return nil, bad
		}
		out[i] = put
		hit++
	}
	switch {
	case hit > 0 && isTight:
		return compact(out), ""
	case hit > 0:
		return out, ""
	case s.kind == stepIndex:
		or := ""
		if s.key != "" && slices.ContainsFunc(list, func(e any) bool { return nameOf(e) != "" }) {
			or = " or named that" + namesIn(list)
		}
		return nil, fmt.Sprintf("%s has %d, numbered from 0, and none numbered %d%s", shownAt(at), len(list), s.n, or)
	case s.kind == stepNamed:
		return nil, fmt.Sprintf("%s has no entry named `%s`%s", shownAt(at), s.key, namesIn(list))
	}
	return nil, shownAt(at) + " is an empty list"
}

// asMeant is s as a step into list, at at: a number in brackets is the
// index it says, or the name of an entry where the list is too short for
// it, series[2024]; and where it is one entry's place and another's name
// it is refused with both, since the wrong one of series named 1, 2 and 3
// was set and nothing said (t580). After a dot a number is an index alone.
func (s pathStep) asMeant(list []any, at string) (pathStep, string) {
	if s.kind != stepIndex || s.key == "" {
		return s, ""
	}
	named := slices.IndexFunc(list, func(e any) bool { return nameOf(e) == s.key })
	switch {
	case named < 0 || named == s.n:
		return s, ""
	case s.n >= len(list):
		return pathStep{kind: stepNamed, key: s.key}, ""
	}
	return s, fmt.Sprintf("%s%s is the entry numbered %d from 0, `%s`, and the one named `%s`, numbered %d: %s.%d or %s.%d says which",
		at, s, s.n, nameOf(list[s.n]), s.key, named, at, s.n, at, named)
}

// putKey is putAt of a key's step: into an object, or one made for it
// where nothing stands.
func putKey(v any, key string, rest []pathStep, value any, at, here string) (any, string) {
	o, isObj := v.(obj)
	switch {
	case v == nil && at != "":
		o = obj{}
	case !isObj:
		if tight, isTight := v.(compact); isTight {
			v = []any(tight)
		}
		if list, isList := v.([]any); isList {
			return nil, fmt.Sprintf("%s is a list of %d, and %s is a key: %s[].%s sets it in each, %s[0].%s in the first",
				shownAt(at), len(list), key, at, key, at, key)
		}
		return nil, fmt.Sprintf("%s is %s, not an object, and has no key %s: set %s itself", shownAt(at), aKind(v), key, at)
	}
	if len(rest) > 0 && rest[0].kind != stepKey && keyOf(o, key) == nil {
		return nil, fmt.Sprintf("%s has no %s, and %s takes an entry of a list it has%s", shownAt(at), key, rest[0].String(), keysIn(o))
	}
	put, bad := putAt(keyOf(o, key), rest, value, here)
	if bad != "" {
		return nil, bad
	}
	return setKey(o, key, put), ""
}

// shownAt is a path as a message names it, the option for none.
func shownAt(at string) string {
	if at == "" {
		return "the option"
	}
	return at
}

// aKind is what kind of value v is, as a message says it.
func aKind(v any) string {
	switch v.(type) {
	case nil:
		return "not there"
	case obj:
		return "an object"
	case []any, compact:
		return "a list"
	case string:
		return "a text"
	case bool:
		return "true or false"
	}
	return "a number"
}

// nameOf is an entry's name where it is an object with one, "" else.
func nameOf(e any) string {
	name, _ := keyOf(objOf(e), "name").(string)
	return name
}

// namesIn is what follows "has no entry named": the names a list's
// entries do have.
func namesIn(list []any) string {
	var names []string
	for _, e := range list {
		if n := nameOf(e); n != "" {
			names = append(names, n)
		}
	}
	if len(names) == 0 {
		return ": its entries have no names, so number them from 0"
	}
	return ": its names are " + some(names, 8)
}

// keysIn is what follows "has no KEY": the keys the object does have.
func keysIn(o obj) string {
	keys := make([]string, len(o))
	for i, e := range o {
		keys[i] = e.k
	}
	if len(keys) == 0 {
		return ""
	}
	return ": it has " + some(keys, 10)
}

// edited is a chart's file with --set's settings put into its option,
// after --style is laid under it; or the report of a path the option
// does not take.
func (f chartFile) edited(sets []setting, command, input string) (chartFile, *report.Report) {
	if len(sets) == 0 {
		return f, nil
	}
	fail := func(detail string) (chartFile, *report.Report) {
		rep := usage(command, detail)
		return chartFile{}, &rep
	}
	o, isObj := orderedObject(f.option)
	if !isObj {
		return fail(fmt.Sprintf("--set puts a key into an option, and what %s holds is not a JSON object", shownInput(input)))
	}
	o, bad := setIn(o, sets)
	if bad != "" {
		return fail(bad + ", in " + shownInput(input))
	}
	var b strings.Builder
	writeJSON(&b, o)
	f.option = []byte(b.String())
	return f, nil
}

// withSets is a chart's file with the command's --set put into its
// option, or the report of one wrongly given or not taken (edited).
func (o *chartOptions) withSets(f chartFile, command, input string) (chartFile, *report.Report) {
	sets, bad := parseSets(o.sets)
	if bad != "" {
		rep := usage(command, bad)
		return chartFile{}, &rep
	}
	return f.edited(sets, command, input)
}

// setInText is the text csv writes, an option or the server's body with
// one, with the settings put into the option, written as csv writes it.
func setInText(text string, sets []setting) (out, option, bad string) {
	f, rep := asBody([]byte(text), "csv's option")
	if rep != nil {
		return "", "", rep.Error.Detail
	}
	v, err := orderedAsWritten(f.option)
	o, isObj := v.(obj)
	if err != nil || !isObj {
		return text, string(f.option), ""
	}
	if o, bad = setIn(o, sets); bad != "" {
		return "", "", bad
	}
	option = format(o)
	if f.body == nil {
		return option, option, ""
	}
	return bodyText(option, f.rest()), option, ""
}

// setInReport is csv's rep with the settings put into each option it
// writes: the one, or -d's one a column.
func setInReport(rep report.Report, sets []setting) (report.Report, string) {
	if len(sets) == 0 || rep.Error != nil {
		return rep, ""
	}
	if rep.Text != "" {
		text, option, bad := setInText(rep.Text, sets)
		if bad != "" {
			return rep, bad
		}
		rep.Text, rep.Option = text, json.RawMessage(option)
	}
	files := make([]report.File, len(rep.Files))
	for i, f := range rep.Files {
		text, _, bad := setInText(f.Text, sets)
		if bad != "" {
			return rep, bad + ", in " + f.Name
		}
		files[i] = report.File{Name: f.Name, Text: text}
	}
	if len(files) > 0 {
		rep.Files = files
	}
	return rep, ""
}
