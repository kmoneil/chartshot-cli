package cli

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/kmoneil/chartshot-cli/internal/exitcode"
)

// A chart's file may be the server's body (t136): its option, and the
// settings it is drawn with beside it, which render, validate and url
// send where no flag gives them; a flag wins over the file.
func TestAChartsFileMayCarryItsSettings(t *testing.T) {
	slide := `{"option": ` + bars + `, "locale": "de", "width": 960.0, "height": 540, "theme": "dark"}`
	inTempDir(t, map[string]string{"slide.json": slide, "plain.json": bars, "small.json": `{"option": ` + bars + `, "width": 300}`})

	srv := serveRecorded(t, "render_clean")
	if r := srv.chartshot("render", "slide.json", "-o", "chart.png"); r != (result{0, "chart.png\n", ""}) {
		t.Fatalf("%+v", r)
	}
	want := `{"option":` + bars + `,"width":960,"height":540,"format":"png","theme":"dark","locale":"de"}`
	if got := srv.requests(); len(got) != 1 || got[0].body != want {
		t.Errorf("sent %+v\nwant %s", got, want)
	}
	srv = serveRecorded(t, "render_clean")
	srv.chartshot("render", "slide.json", "-o", "chart.png", "-w", "400", "--locale", "fr")
	if got := srv.requests()[0].body; !strings.Contains(got, `"width":400,"height":540,`) || !strings.Contains(got, `"locale":"fr"`) {
		t.Errorf("a flag wins: %s", got)
	}
	// Several files, each drawn at its own size; an option as it stands
	// at the server's.
	srv = serveRecorded(t, "render_clean")
	if r := srv.chartshot("render", "small.json", "plain.json", "-d", "out"); r.code != 0 {
		t.Fatalf("%+v", r)
	}
	bodies := map[string]bool{}
	for _, s := range srv.requests() {
		bodies[s.body] = true
	}
	if !bodies[`{"option":`+bars+`,"width":300,"format":"png"}`] || !bodies[`{"option":`+bars+`,"format":"png"}`] {
		t.Errorf("each its own: %v", bodies)
	}

	srv = serveRecorded(t, "validate_clean")
	if r := srv.chartshot("validate", "slide.json"); r.code != 0 {
		t.Fatalf("%+v", r)
	}
	if got := srv.requests()[0].body; got != `{"option":`+bars+`,"width":960,"height":540,"theme":"dark","locale":"de"}` {
		t.Errorf("validate sent %s", got)
	}
	r := chartshot("url", "slide.json", "--no-check")
	if r.code != 0 || !strings.Contains(r.stdout, "w=960&h=540") || !strings.Contains(r.stdout, "theme=dark") || !strings.Contains(r.stdout, "locale=de") {
		t.Errorf("url: %+v", r)
	}
}

// A file's timeZone, csv --tz's, is the clock its time axis is labelled
// on (t323): render and validate send it, url puts it in the link as tz
// (UTC, as no zone draws, left out), and --tz wins over it.
func TestAChartsFileCarriesItsClock(t *testing.T) {
	inTempDir(t, map[string]string{"zoned.json": `{"option": ` + bars + `, "timeZone": "Europe/Berlin"}`})
	srv := serveRecorded(t, "render_clean", "render_clean", "validate_clean")
	if r := srv.chartshot("render", "zoned.json", "-o", "chart.png"); r.code != 0 {
		t.Fatalf("%+v", r)
	}
	srv.chartshot("render", "zoned.json", "-o", "chart.png", "--tz", "-05:00")
	srv.chartshot("validate", "zoned.json")
	sent := srv.requests()
	if len(sent) != 3 || sent[0].body != `{"option":`+bars+`,"format":"png","timeZone":"Europe/Berlin"}` ||
		!strings.HasSuffix(sent[1].body, `"timeZone":"-05:00"}`) || sent[2].body != `{"option":`+bars+`,"timeZone":"Europe/Berlin"}` {
		t.Errorf("sent %+v", sent)
	}
	if r := chartshot("url", "zoned.json", "--no-check"); r.code != 0 || !strings.Contains(r.stdout, "&tz=Europe%2FBerlin") {
		t.Errorf("url: %+v", r)
	}
	if r := chartshot("url", "zoned.json", "--no-check", "--tz", "utc"); r.code != 0 || strings.Contains(r.stdout, "tz=") {
		t.Errorf("url --tz utc: %+v", r)
	}
}

// What a body says of its drawing is checked as the flag that says it is,
// and nothing is sent of what is refused; and a flag of text is taken
// where the body asks for text (t576).
func TestABodysSettingsAreCheckedAsFlagsAre(t *testing.T) {
	inTempDir(t, map[string]string{
		"dark.json":  `{"option": ` + bars + `, "theme": "dark"}`,
		"light.json": `{"option": ` + bars + `, "theme": "light"}`,
		"txt.json":   `{"option": ` + bars + `, "format": "txt"}`,
		"ansi.json":  `{"option": ` + bars + `, "format": "ansi"}`,
		"gif.json":   `{"option": ` + bars + `, "format": "gif"}`,
		"plain.json": bars,
	})
	const bothDark, anImages, ofText = "dark.json's own theme is dark, which makes both dark", "--markdown and --html are an image's, and ", "--cols, --rows and --ascii are of a drawing as text"
	for _, tc := range []struct{ line, want string }{
		{"url dark.json --html --dark", bothDark},
		{"url dark.json --html --dark --no-check", bothDark},
		{"render dark.json --dark", bothDark},
		{"render dark.json --dark --html -d out", bothDark},
		{"url txt.json --markdown", anImages + "txt.json asks for txt"},
		{"url ansi.json --html", anImages + "ansi.json asks for ansi"},
		{"url plain.json --cols 40", ofText},
		{"url gif.json --cols 40", ofText},
		{"url ansi.json --ascii", "--ascii is plain text's"},
		{"url txt.json --plays 2", "--plays is how many times an animation plays"},
		{"validate gif.json --cols 40", ofText},
		{"validate plain.json --ascii", ofText},
		{"validate ansi.json --ascii", "--ascii is plain text's"},
	} {
		srv := serveRecorded(t, "render_clean")
		if r := srv.chartshot(strings.Fields(tc.line)...); r.code != exitUsage || !strings.Contains(r.stderr, tc.want) || r.stdout != "" || len(srv.requests()) != 0 {
			t.Errorf("%s: want %q, and sent %d: %+v", tc.line, tc.want, len(srv.requests()), r)
		}
	}
	for _, line := range []string{
		"url light.json --html --dark --no-check", "url dark.json --html --dark --theme light --no-check", "url txt.json --cols 40 --no-check",
		"url txt.json --markdown --svg --no-check", "url gif.json --plays 2 --no-check", "url ansi.json --rows 9 --no-check",
	} {
		if r := chartshot(strings.Fields(line)...); r.code != 0 || r.stdout == "" {
			t.Errorf("%s: %+v", line, r)
		}
	}
	inTempDir(t, map[string]string{"t.csv": "k,v\na,1\nb,2\n", "last.json": `{"option": {"color": ["#111"]}, "theme": "dark"}`, "txt.json": `{"option": ` + bars + `, "format": "txt"}`,
		"dark.json": `{"option": ` + bars + `, "theme": "dark"}`, "light.json": `{"option": ` + bars + `, "theme": "light"}`})
	if r := serveLimited(t).chartshot("csv", "t.csv", "--over", "last.json", "--dark", "-o", "t.png"); r.code != exitUsage || !strings.Contains(r.stderr, "the option made of t.csv's own theme is dark") {
		t.Errorf("csv --over: %+v", r)
	}
	srv := serveRecorded(t, "validate_clean")
	if r := srv.chartshot("validate", "txt.json", "--cols", "40"); r.code != 0 || !strings.Contains(srv.requests()[0].body, `"columns":40`) {
		t.Errorf("validate of text: %+v", r)
	}
	// Of several, the rest are drawn.
	srv = serveRecorded(t, "render_clean")
	r := srv.chartshot("render", "dark.json", "light.json", "-d", "img", "--dark")
	if r.code != exitUsage || !strings.Contains(r.stderr, bothDark) || !strings.Contains(r.stdout, "light-dark.png") {
		t.Errorf("sent %d: %+v", len(srv.requests()), r)
	}
}

// A body the server does not read is refused in words, and nothing is
// sent.
func TestABodyTheServerDoesNotReadIsRefused(t *testing.T) {
	inTempDir(t, map[string]string{
		"size.json":  `{"option": ` + bars + `, "size": [960, 540], "lang": "de"}`,
		"width.json": `{"option": ` + bars + `, "width": "960"}`,
	})
	srv := serveRecorded(t, "render_clean")
	for file, want := range map[string]string{
		"size.json":  "size.json has an option, so it is read as the server's body, which has no `lang` and `size`",
		"width.json": `width.json's width is a whole number of pixels, and was "960"`,
	} {
		r := srv.chartshot("render", file, "-o", "chart.png")
		if r.code != exitcode.MalformedInput.Int() || !strings.Contains(r.stderr, want) || !strings.Contains(r.stderr, "nothing was sent to the server") {
			t.Errorf("%s: %+v", file, r)
		}
	}
	if n := len(srv.requests()); n != 0 {
		t.Errorf("sent %d", n)
	}
}

// thin thins a body's option and keeps its settings; csv writes them
// when given one, and keeps --over's file's.
func TestThinAndCSVKeepABodysSettings(t *testing.T) {
	inTempDir(t, map[string]string{"slide.json": "{\"option\": " + bars + ",\n \"locale\": \"de\"}"})
	r := chartshot("thin", "slide.json", "--json")
	var thinned struct {
		Option, Settings json.RawMessage
	}
	if err := json.Unmarshal([]byte(r.stdout), &thinned); err != nil || string(thinned.Option) != bars || string(thinned.Settings) != `{"locale":"de"}` {
		t.Errorf("thin --json: %v %+v", err, r)
	}
	r = chartshot("thin", "slide.json")
	if want := "{\n  \"option\": " + bars + ",\n  \"locale\": \"de\"\n}\n"; r.stdout != want {
		t.Errorf("thin: %q, want %q", r.stdout, want)
	}

	german := "Monat;Umsatz\n2026-01;80.000,00\n2026-02;66.000,50\n"
	r = csvIn(german, "--locale", "de")
	body := optionOf(t, r)
	if body["locale"] != "de" || len(body) != 2 || chartOf(body)["series"] == nil ||
		!strings.HasPrefix(r.stdout, "{\n  \"option\": {\n    \"title\": ") || strings.Contains(r.stderr, "--locale") {
		t.Errorf("csv --locale: %s\n%s", r.stdout, r.stderr)
	}
	if !strings.Contains(csvIn(german).stderr, "csv `--locale de` (or es, fr, pt-br) writes it into the file, for 80.000") {
		t.Errorf("the note")
	}
	r = csvIn(german, "--locale", "de", "-w", "960", "--json")
	var asked struct {
		Option, Settings json.RawMessage
	}
	if err := json.Unmarshal([]byte(r.stdout), &asked); err != nil || !strings.HasPrefix(string(asked.Option), `{"title"`) ||
		string(asked.Settings) != `{"width":960,"locale":"de"}` {
		t.Errorf("csv --json: %v %s", err, r.stdout)
	}

	// Last month's file, carried by csv: drawn again over it, its
	// settings stay, but for those csv is given.
	if err := os.WriteFile("march.json", []byte(csvIn(german, "--locale", "de", "-h", "500").stdout), 0o600); err != nil {
		t.Fatal(err)
	}
	body = optionOf(t, csvIn(german, "--over", "march.json", "--locale", "fr"))
	if body["locale"] != "fr" || body["height"] != 500.0 || chartOf(body)["option"] != nil {
		t.Errorf("--over a body: %s", jsonOf(body))
	}
}

// csv says where its JSON is the server's body (t500): -w alone moved
// the chart under option, and a script that edited .series found none,
// with nothing said. --json's object keeps option at its top, and says
// nothing of it.
func TestCSVSaysItsJSONIsABody(t *testing.T) {
	const file, said = "a,b\nx,1\ny,2\n", "the JSON is the server's body, the chart under option with "
	for _, c := range []struct {
		args []string
		want string
	}{
		{nil, ""},
		{[]string{"-w", "800"}, "width beside it: a script finds the series at .option.series\n"},
		{[]string{"-w", "800", "-h", "300", "--locale", "de"}, "width, height and locale beside it: a script finds the series at .option.series\n"},
		{[]string{"-w", "800", "--json"}, ""},
	} {
		r := csvIn(file, c.args...)
		if c.want == "" && strings.Contains(r.stderr+r.stdout, said) || c.want != "" && !strings.HasSuffix(r.stderr, "chartshot csv: "+said+c.want) {
			t.Errorf("%q: %s", c.args, r.stderr)
		}
	}
}
