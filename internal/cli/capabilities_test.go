package cli

import (
	"encoding/json"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/kmoneil/chartshot-cli/internal/api"
	"github.com/kmoneil/chartshot-cli/internal/api/apitest"
	"github.com/kmoneil/chartshot-cli/internal/cred"
	"github.com/kmoneil/chartshot-cli/internal/exitcode"
	"github.com/kmoneil/chartshot-cli/internal/report"
	"github.com/kmoneil/chartshot-cli/internal/shell"
)

// aCacheOfItsOwn points the user's cache directory, on every system, at a
// directory of the test's own.
func aCacheOfItsOwn(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, ".cache"))
	t.Setenv("LocalAppData", filepath.Join(home, "AppData", "Local"))
	dir, err := os.UserCacheDir()
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestCapabilitiesPrintsTheServersAnswer(t *testing.T) {
	aCacheOfItsOwn(t)
	srv := serveRecorded(t, "capabilities")
	r := srv.chartshot("capabilities")
	if r.code != 0 || r.stderr != "" {
		t.Fatalf("%+v", r)
	}
	for _, part := range []string{
		"  themes      default, dark, paper, pastel, cool, soft, mint, crimson, vivid, bold\n",
		"  defaults    width 600, height 400, format png, pixelRatio 1, theme default, background auto, locale en, timeZone UTC, checkColors false, columns 80, rows none, ascii false, plays 0\n",
		"  limits              anonymous  free       paid\n",
		"  perMinute           30         60         300\n",
		"  perDay              100        250        none\n",
		"  animatedPixels      1000000    2000000    4000000\n",
		"\nwhat does not draw here:\n  - A map of an outline of your own:",
		// The maps' regions are too many for a table's cell: a block a map.
		"\n  maps\n    world\n      about    The world's countries at 1:110m,",
		"\n    USA\n      also     us, United States\n      about    The 50 states and DC by name",
	} {
		if !strings.Contains(r.stdout, part) {
			t.Errorf("stdout lacks %q:\n%s", part, r.stdout)
		}
	}
	if got := srv.requests(); len(got) != 1 || got[0].path != "/v1/capabilities" || got[0].body != "" {
		t.Errorf("sent %+v", got)
	}

	// --json is the server's answer as it came, field for field.
	o := parseObject(t, "capabilities --json", srv.chartshot("capabilities", "--json"))
	var got struct {
		Capabilities json.RawMessage `json:"capabilities"`
	}
	if err := json.Unmarshal([]byte(o.raw), &got); err != nil {
		t.Fatal(err)
	}
	recorded := apitest.Load(t, "capabilities").Body
	var a, b any
	if json.Unmarshal(got.Capabilities, &a) != nil || json.Unmarshal(recorded, &b) != nil {
		t.Fatal("not JSON")
	}
	if ja, _ := json.Marshal(a); string(ja) != string(must(json.Marshal(b))) {
		t.Errorf("--json reshaped the answer:\n%s", got.Capabilities)
	}
}

// --limits is the plans' limits alone, a chart's and a diagram's, from
// the copy kept as the whole answer is (t300). With no key set, the
// anonymous column is the caller's, and marked; with one, which plan it
// is on is not known here, and nothing is. --json is the two as they came,
// where they were in the whole answer.
func TestCapabilitiesLimitsAlone(t *testing.T) {
	aCacheOfItsOwn(t)
	aConfigOfItsOwn(t)
	srv := serveRecorded(t, "capabilities")
	r := srv.chartshot("capabilities", "--limits")
	if r.code != 0 || r.stderr != "" {
		t.Fatalf("%+v", r)
	}
	for _, want := range []string{
		"a chart's limits, each plan's:\n  limits              anonymous (yours)  free       paid\n  perMinute           30                 60         300\n",
		"\n\na diagram's limits, each plan's (a diagram counts as a chart in the rates above):\n  limits       anonymous (yours)  free     paid\n  sourceBytes  50000 ",
		"\n\nNo key is set, so the anonymous plan's limits are yours, counted for this address.\n",
	} {
		if !strings.Contains(r.stdout, want) {
			t.Errorf("no %q in:\n%s", want, r.stdout)
		}
	}
	for _, not := range []string{"themes", "series", "optionKeys", "sequenceDiagram", "what does not draw"} {
		if strings.Contains(r.stdout, not) {
			t.Errorf("%s in:\n%s", not, r.stdout)
		}
	}
	if !strings.HasPrefix(r.stdout, "a chart's limits") {
		t.Errorf("the first line is not the chart's:\n%s", r.stdout)
	}

	env := map[string]string{api.EnvBaseURL: srv.url, cred.EnvKey: testKey}
	keyed := runEnv(env, "capabilities", "--limits")
	if keyed.code != 0 || strings.Contains(keyed.stdout, "(yours)") || !strings.HasSuffix(keyed.stdout, "\nA key is set: which plan it is on, the server does not say yet.\n") || leaks(keyed.stdout) {
		t.Errorf("with a key: %+v", keyed)
	}

	o := parseObject(t, "capabilities --limits --json", srv.chartshot("capabilities", "--limits", "--json"))
	var got struct {
		Capabilities map[string]json.RawMessage `json:"capabilities"`
	}
	var whole struct {
		Plans    json.RawMessage
		Diagrams struct{ Plans json.RawMessage }
	}
	if err := json.Unmarshal([]byte(o.raw), &got); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(apitest.Load(t, "capabilities").Body, &whole); err != nil {
		t.Fatal(err)
	}
	if keys := slices.Sorted(maps.Keys(got.Capabilities)); !slices.Equal(keys, []string{"diagrams", "plans"}) {
		t.Errorf("--json holds %q", keys)
	}
	if !sameJSON(got.Capabilities["plans"], whole.Plans) || !sameJSON(got.Capabilities["diagrams"], json.RawMessage(`{"plans":`+string(whole.Diagrams.Plans)+`}`)) {
		t.Errorf("--json reshaped the limits: %s", o.raw)
	}
	if n := len(srv.requests()); n != 1 {
		t.Errorf("%d requests, where the copy kept serves all but the first", n)
	}
}

// An answer with no plans in it is a failure, and one with only a chart's
// gives that table and no other.
func TestCapabilitiesLimitsOfAnAnswer(t *testing.T) {
	if _, _, err := limitsOf(json.RawMessage(`{"themes":["default"]}`), true); err == nil {
		t.Error("no plans, no error")
	}
	cut, text, err := limitsOf(json.RawMessage(`{"plans":{"anonymous":{"perDay":100},"paid":{"perDay":null}},"diagrams":{"types":[]}}`), false)
	want := "a chart's limits, each plan's:\n  limits  anonymous  paid\n  perDay  100        none\n\nA key is set: which plan it is on, the server does not say yet.\n"
	if err != nil || text != want || string(cut) != `{"plans":{"anonymous":{"perDay":100},"paid":{"perDay":null}}}` {
		t.Errorf("got %s, %q, %v", cut, text, err)
	}
}

// A field the server adds in a shape of nested objects prints as a section
// of its own, its lists of objects and objects of objects as tables, and
// not as one run-on line. The recorded answer's diagrams is such a field,
// and is left out of the text while no command here draws one. The layout
// is checked on diagrams as the server sent them on 2026-12-04, not on the
// recording, whose list of types grows as the server draws more.
func TestCapabilitiesLaysOutANestedField(t *testing.T) {
	recorded := apitest.Load(t, "capabilities").Body
	var all map[string]json.RawMessage
	if err := json.Unmarshal(recorded, &all); err != nil || all["diagrams"] == nil {
		t.Fatalf("the recording has no diagrams to print (%v)", err)
	}
	text, err := capabilitiesText(recorded)
	if err != nil {
		t.Fatal(err)
	}
	// render and validate draw and check diagrams, so the text has them:
	// each type with the formats it draws as, which is where to read
	// whether one draws as text.
	// Where it draws otherwise than Mermaid, a sentence each, is a line
	// each and not one line joined with commas (t249).
	for _, want := range []string{"\n  diagrams\n", "sequence       sequenceDiagram     png, svg, txt\n", "themes    default, neutral, dark, forest, base, neo, neo-dark, redux, redux-dark, redux-color, redux-dark-color\n",
		"    mermaid   12.4.1\n", "\n    differences\n      - Text is measured, not rendered:", " fonts.\n      - Labels are plain text:"} {
		if !strings.Contains(text, want) {
			t.Errorf("no %q in:\n%s", want, text)
		}
	}

	diagrams := `{"renderer":"ceab14f",` +
		`"types":[{"name":"pie","keyword":"pie","formats":["svg"]},` +
		`{"name":"sequence","keyword":"sequenceDiagram","formats":["svg"]},` +
		`{"name":"flowchart","keyword":"flowchart","formats":["svg"]}],` +
		`"themes":["default","neutral","dark","forest","base"],` +
		`"defaults":{"width":null,"format":"svg","pixelRatio":1,"theme":"default","background":"auto"},` +
		`"differences":["One look: the classic.","No clock: no line for today."],` +
		`"plans":{"anonymous":{"sourceBytes":50000,"nodes":2000,"edges":500},` +
		`"free":{"sourceBytes":50000,"nodes":2000,"edges":500},` +
		`"paid":{"sourceBytes":50000,"nodes":2000,"edges":500}}}`
	answer := `{"renderer":"abc","drawings":` + diagrams + `,"empty":[],"none":{},"mixed":["A sentence.","word"]}`
	text, err = capabilitiesText(json.RawMessage(answer))
	if err != nil {
		t.Fatal(err)
	}
	want := "  renderer  abc\n" +
		"  empty     \n" +
		"  none      \n" +
		"  mixed     A sentence., word\n" +
		"\n" +
		"  drawings\n" +
		"    renderer  ceab14f\n" +
		"    themes    default, neutral, dark, forest, base\n" +
		"    defaults  width none, format svg, pixelRatio 1, theme default, background auto\n" +
		"\n" +
		"    types      keyword          formats\n" +
		"    pie        pie              svg\n" +
		"    sequence   sequenceDiagram  svg\n" +
		"    flowchart  flowchart        svg\n" +
		"\n" +
		"    differences\n" +
		"      - One look: the classic.\n" +
		"      - No clock: no line for today.\n" +
		"\n" +
		"    limits       anonymous  free   paid\n" +
		"    sourceBytes  50000      50000  50000\n" +
		"    nodes        2000       2000   2000\n" +
		"    edges        500        500    500\n"
	if text != want {
		t.Errorf("got:\n%s\nwant:\n%s", text, want)
	}
}

// A table with a line past wideTable is a block a row, its blank cells
// left out; one at wideTable is still columns.
func TestAWideTableIsABlockARow(t *testing.T) {
	// Ö is two bytes: the width is counted in characters.
	long := strings.Repeat("Ö", wideTable-len("  a     b  one, "))
	at := `[{"name":"a","x":"b","regions":["one","` + long + `"]}]`
	text, err := capabilitiesText(json.RawMessage(`{"maps":` + at + `}`))
	if want := "\n  maps  x  regions\n  a     b  one, " + long + "\n"; err != nil || text != want {
		t.Errorf("at the width: %v\n%s\nwant:\n%s", err, text, want)
	}
	past := `[{"name":"a","x":"b","regions":["one","` + long + `", "two"]},{"name":"c","regions":[]}]`
	text, err = capabilitiesText(json.RawMessage(`{"renderer":"r","maps":` + past + `}`))
	want := "  renderer  r\n" +
		"\n" +
		"  maps\n" +
		"    a\n" +
		"      x        b\n" +
		"      regions  one, " + long + ", two\n" +
		"    c\n"
	if err != nil || text != want {
		t.Errorf("past it: %v\n%s\nwant:\n%s", err, text, want)
	}
}

func TestATableTakesWhatItsRowsHave(t *testing.T) {
	// Rows of differing names: a column for each, in the order first seen,
	// and a blank where a row has none.
	got, err := tableOf("kinds", json.RawMessage(`[{"name":"a","x":1},{"name":"b","y":[1,2]},{}]`))
	if err != nil {
		t.Fatal(err)
	}
	want := [][]string{{"kinds", "x", "y"}, {"a", "1", ""}, {"b", "", "1, 2"}, {"", "", ""}}
	if !slices.EqualFunc(got, want, slices.Equal) {
		t.Errorf("got %q, want %q", got, want)
	}
	if got, err := tableOf("kinds", json.RawMessage(`[{}]`)); err != nil || len(got) != 1 || !slices.Equal(got[0], []string{"kinds"}) {
		t.Errorf("objects with no names: %q, %v", got, err)
	}
	for _, v := range []string{`[]`, `{}`, `[1]`, `[{}, 2]`, `{"a":{},"b":3}`, `"x"`, `null`} {
		if isTable(json.RawMessage(v)) {
			t.Errorf("%s is taken for a table", v)
		}
	}
}

func must(b []byte, err error) []byte {
	if err != nil {
		panic(err)
	}
	return b
}

func TestCapabilitiesAreKeptAsLongAsTheServerSays(t *testing.T) {
	dir := aCacheOfItsOwn(t)
	srv := serveRecorded(t, "capabilities")
	first := srv.chartshot("capabilities")
	second := srv.chartshot("capabilities")
	if first.code != 0 || second != first || len(srv.requests()) != 1 {
		t.Fatalf("asked %d times; runs differ: %v", len(srv.requests()), second != first)
	}
	if r := srv.chartshot("capabilities", "--fresh"); r != first || len(srv.requests()) != 2 {
		t.Errorf("--fresh did not ask: %d requests", len(srv.requests()))
	}

	path := copyOf(srv.url, answerCapabilities)
	if !strings.HasPrefix(path, filepath.Join(dir, "chartshot", "capabilities")+string(filepath.Separator)) {
		t.Fatalf("kept at %s, outside %s", path, dir)
	}
	// A copy past its time is not used.
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var k keptCopy
	if err := json.Unmarshal(data, &k); err != nil {
		t.Fatal(err)
	}
	if d := time.Until(k.Until); d < 59*time.Minute || d > time.Hour {
		t.Errorf("kept until %s, %s from now; the server said an hour", k.Until, d)
	}
	k.Until = time.Now().Add(-time.Second)
	if err := os.WriteFile(path, must(json.Marshal(k)), 0o600); err != nil {
		t.Fatal(err)
	}
	srv.chartshot("capabilities")
	if n := len(srv.requests()); n != 3 {
		t.Errorf("a copy past its time was used: %d requests", n)
	}
	// Nor one kept for another server.
	if got := kept("http://127.0.0.1:1", answerCapabilities, time.Now()); got != nil {
		t.Errorf("another server's copy: %s", got)
	}
}

func TestCapabilitiesTheServerSaysNotToKeepAreNotKept(t *testing.T) {
	aCacheOfItsOwn(t)
	rec := apitest.Load(t, "capabilities")
	var n atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n.Add(1)
		rec.Header.Set("Cache-Control", "no-store")
		rec.Write(w)
	}))
	defer srv.Close()
	s := &recorded{url: srv.URL}
	for range 2 {
		if r := s.chartshot("capabilities"); r.code != 0 {
			t.Fatalf("%+v", r)
		}
	}
	if n.Load() != 2 {
		t.Errorf("asked %d times, want 2", n.Load())
	}
	if _, err := os.Stat(copyOf(srv.URL, answerCapabilities)); err == nil {
		t.Error("an answer the server said not to keep was kept")
	}
}

func TestCapabilitiesFailures(t *testing.T) {
	aCacheOfItsOwn(t)
	r := serveRecorded(t, "html_502.byhand").chartshot("capabilities")
	if r.code != exitcode.Unavailable.Int() || r.stdout != "" || !strings.Contains(r.stderr, "(bad_answer)") {
		t.Errorf("%+v", r)
	}
	if r := chartshot("capabilities", "now"); r.code != exitUsage || !strings.Contains(r.stderr, "takes no arguments, and was given: now") {
		t.Errorf("%+v", r)
	}
}

func TestMaxAgeIsKeptByTheClient(t *testing.T) {
	// The client reads how long it may keep an answer; here through the
	// recording's own header.
	srv := serveRecorded(t, "capabilities")
	_, age, err := api.New(srv.url, "test").Capabilities(t.Context())
	if err != nil || age != time.Hour {
		t.Errorf("age %s, %v", age, err)
	}
}

// Whose the keys are is said: an object's own, those of each object under
// a name the option makes up, or those of a list's items (t507).
func TestKeysTextSaysWhoseTheKeysAre(t *testing.T) {
	for _, c := range []struct{ raw, want string }{
		{`{"path":"title","keys":["text"],"objects":[],"sameAs":null,"byName":false}`, "title reads 1 key:\n  text\n"},
		{`{"path":"","keys":["title","xAxis"],"objects":[],"sameAs":null}`, "an option's top reads 2 keys:\n  title, xAxis\n"},
		{`{"path":"series[type=bar].label.rich","keys":["color","fontSize"],"objects":[],"sameAs":null,"byName":true}`,
			"series[type=bar].label.rich holds objects under names of your own, and each reads 2 keys:\n  color, fontSize\n"},
		{`{"path":"series[type=pie].data","keys":["name","value"],"objects":[],"sameAs":null,"byName":false}`,
			"an item of series[type=pie].data, where it is an object, reads 2 keys:\n  name, value\n"},
	} {
		if got, err := keysText(json.RawMessage(c.raw)); err != nil || got != c.want {
			t.Errorf("%s:\n%q, %v\nwant\n%q", c.raw, got, err, c.want)
		}
	}
}

// capabilities --keys PATH lists the keys the object at PATH reads, and
// those of them that are objects, the paths to ask next (t440): a nested
// object's keys were found by trial. Its indices are left out, as the
// server names an object; a key misspelt is the server's refusal.
func TestCapabilitiesKeysListsAnObjectsKeys(t *testing.T) {
	var queries []string
	answers := []apitest.Recording{apitest.Load(t, "capabilities_keys"), apitest.Load(t, "capabilities_keys_bad"), apitest.Load(t, "capabilities_keys")}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		queries = append(queries, r.URL.Path+"?"+r.URL.RawQuery)
		answers[min(len(queries), len(answers))-1].Write(w)
	}))
	t.Cleanup(srv.Close)
	s := &recorded{url: srv.URL}
	r := s.chartshot("capabilities", "--keys", "series[type=line].markLine")
	want := "series[type=line].markLine reads 8 keys:\n  symbol, symbolSize, precision, silent, z, label, lineStyle, data\n" +
		"objects with keys of their own, each a PATH for --keys:\n  series[type=line].markLine.label series[type=line].markLine.lineStyle\n  series[type=line].markLine.data\n"
	if r.code != 0 || r.stdout != want {
		t.Errorf("exit %d:\n%s%s\nwant\n%s", r.code, r.stdout, r.stderr, want)
	}
	if len(queries) != 1 || queries[0] != "/v1/capabilities/keys?path=series%5Btype%3Dline%5D.markLine" {
		t.Errorf("asked %q", queries)
	}
	r = s.chartshot("capabilities", "--keys", "xAxis[0].axisLable")
	if r.code != int(exitcode.Refused) || !strings.Contains(r.stderr, "xAxis reads no key axisLable; did you mean axisLabel?") || queries[1] != "/v1/capabilities/keys?path=xAxis.axisLable" {
		t.Errorf("misspelt: exit %d, %s, asked %q", r.code, r.stderr, queries)
	}
	if r := s.chartshot("capabilities", "--keys", "--json", "series[type=line].markLine"); !strings.Contains(r.stdout, `"keys":{"path":"series[type=line].markLine"`) {
		t.Errorf("--json: %s", r.stdout)
	}
	for args, want := range map[string]string{
		"--keys a b":      "--keys takes one PATH, and was given 2: a b",
		"--keys --limits": "--keys and --limits each print one part: give one",
		"title":           "takes no arguments, and was given: title",
	} {
		if r := s.chartshot(append([]string{"capabilities"}, strings.Fields(args)...)...); r.code != int(exitcode.Usage) || !strings.Contains(r.stderr, want) {
			t.Errorf("%s: exit %d, %s", args, r.code, r.stderr)
		}
	}
}

// After a key the server does not read, unknown (W1001) or known and not
// drawn (W1006), validate names the
// command that lists what its object reads, a series by its type and
// quoted for a shell; none for a data item's, which it does not list
// (t440).
func TestKeysHintFollowsAnUnknownKey(t *testing.T) {
	option := []byte(`{"series":[{"type":"line","markLine":{}},{"type":"bar"}]}`)
	for path, want := range map[string]string{
		"xAxis[0].axisLabel.rotat": "chartshot capabilities --keys xAxis.axisLabel lists the keys xAxis.axisLabel reads\n",
		"series[1].label.positon":  "chartshot capabilities --keys " + shell.Word("series[type=bar].label") + " lists the keys series[type=bar].label reads\n",
		// A key is the file's, and may be written to be a command.
		"xAxis.x;touch y;z.a": "chartshot capabilities --keys " + shell.Word("xAxis.x;touch y;z") + " lists the keys xAxis.x;touch y;z reads\n",
		"bogus":               "",
		"series[0].markLine.data[1].label.offset": "",
		"series[4].label.x":                       "",
	} {
		for _, code := range []string{"W1001", "W1006"} {
			ws := []report.Warning{{Path: "title.text", Code: "W1002"}, {Path: path, Code: code}}
			if got := keysHint(ws, option); got != want {
				t.Errorf("%s %s: %q, want %q", path, code, got, want)
			}
		}
	}
	if got := keysHint([]report.Warning{{Path: "bogus", Code: "W1001", Accepted: true}}, option); got != "" {
		t.Errorf("accepted: %q", got)
	}
}

// A key in a timeline's baseOption, or in one of its options, is a
// chart's: the server lists no baseOption, and the command named was
// refused (t466). A type an option leaves out is baseOption's.
func TestKeysHintInATimelineNamesTheChartsPath(t *testing.T) {
	option := []byte(`{"timeline":{},"baseOption":{"series":[{"type":"bar"}]},"options":[{"series":[{"data":[1]}]}]}`)
	for path, want := range map[string]string{
		"baseOption.series[0].label.zork": "chartshot capabilities --keys " + shell.Word("series[type=bar].label") + " lists the keys series[type=bar].label reads\n",
		"options[0].series[0].zork":       "chartshot capabilities --keys " + shell.Word("series[type=bar]") + " lists the keys series[type=bar] reads\n",
		"baseOption.xAxis.axisLabel.zork": "chartshot capabilities --keys xAxis.axisLabel lists the keys xAxis.axisLabel reads\n",
		"baseOption.zork":                 "",
		"options[0].series[3].zork":       "",
	} {
		if got := keysHint([]report.Warning{{Path: path, Code: "W1001"}}, option); got != want {
			t.Errorf("%s: %q, want %q", path, got, want)
		}
	}
}

// Where the server names the key meant, its words are the fix, and no
// command follows them.
func TestKeysHintLeavesANearMissToTheServer(t *testing.T) {
	for _, w := range []report.Warning{
		{Path: "xAxis.axisLabel.rotat", Code: "W1001", Message: "unknown key ignored; did you mean rotate?"},
		{Path: "xAxis.axisLabel.color2", Code: "W1006", Message: "known key, not drawn: chartshot does not read it here; write color"},
	} {
		if got := keysHint([]report.Warning{w}, nil); got != "" {
			t.Errorf("%s: %q", w.Code, got)
		}
	}
}
