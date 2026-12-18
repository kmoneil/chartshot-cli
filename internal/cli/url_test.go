package cli

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/kmoneil/chartshot-cli/internal/api"
	"github.com/kmoneil/chartshot-cli/internal/exitcode"
	"github.com/kmoneil/chartshot-cli/internal/report"
)

// The docs' running example, as written on the site's docs page, and the
// link that page (and the playground) gives for it at 600 by 400.
const (
	docsOption = "{\"xAxis\": {\"data\": [\"Mon\", \"Tue\", \"Wed\"]},\n \"yAxis\": {},\n \"series\": [{\"type\": \"bar\", \"data\": [120, 200, 150]}]}\n"
	docsQuery  = "?w=600&h=400&c=%7B%22xAxis%22%3A%7B%22data%22%3A%5B%22Mon%22%2C%22Tue%22%2C%22Wed%22%5D%7D%2C%22yAxis%22%3A%7B%7D%2C%22series%22%3A%5B%7B%22type%22%3A%22bar%22%2C%22data%22%3A%5B120%2C200%2C150%5D%7D%5D%7D"
	docsLink   = "https://charts.littleguy.dev/v1/chart.png" + docsQuery
)

func TestURLPrintsTheLinkTheSitePrints(t *testing.T) {
	inTempDir(t, map[string]string{"option.json": docsOption})
	// No server is set and --no-check asks nothing, so the link is the
	// public server's.
	if r := chartshot("url", "option.json", "--no-check"); r != (result{0, docsLink + "\n", ""}) {
		t.Errorf("got  %+v\nwant %s", r, docsLink)
	}
	r := chartshot("url", "option.json", "--no-check", "--dpr", "2", "--bg", "0d1117")
	want := "https://charts.littleguy.dev/v1/chart.png?w=600&h=400&dpr=2&bg=0d1117&c=" + docsQuery[len("?w=600&h=400&c="):] + "\n"
	if r != (result{0, want, ""}) {
		t.Errorf("--dpr 2 --bg 0d1117: got %+v\nwant %s", r, want)
	}
}

func TestURLChecksTheOptionFirst(t *testing.T) {
	inTempDir(t, map[string]string{"option.json": docsOption})
	srv := serveRecorded(t, "validate_clean")
	r := srv.chartshot("url", "option.json", "--svg", "-w", "800")
	want := srv.url + "/v1/chart.svg?w=800&h=400&c=" + docsQuery[len("?w=600&h=400&c="):] + "\n"
	if r != (result{0, want, ""}) {
		t.Errorf("got  %+v\nwant %s", r, want)
	}
	sent := srv.requests()
	if len(sent) != 1 || sent[0].path != "/v1/validate" || !strings.HasSuffix(sent[0].body, `,"width":800,"format":"svg"}`) {
		t.Errorf("sent %+v", sent)
	}
}

func TestURLWithWarningsPrintsTheLinkAndThem(t *testing.T) {
	inTempDir(t, map[string]string{"option.json": bars})
	srv := serveRecorded(t, "validate_warnings")
	r := srv.chartshot("url", "option.json")
	if r.code != exitcode.Warnings.Int() || !strings.HasPrefix(r.stdout, srv.url+"/v1/chart.png?w=600&h=400&c=%7B") || strings.Count(r.stdout, "\n") != 1 {
		t.Errorf("%+v", r)
	}
	if want := "warning series[0].itemStyle.color: '#zz' is not a recognised colour (W1003)\nwarning bogus: unknown key ignored (W1001)\n" + warningsHint; r.stderr != want {
		t.Errorf("stderr %q, want %q", r.stderr, want)
	}
	r = serveRecorded(t, "validate_warnings").chartshot("url", "option.json", "--strict")
	if r.code != exitcode.StrictRefusal.Int() || r.stdout != "" || !strings.Contains(r.stderr, "(strict_refusal)") {
		t.Errorf("--strict: %+v", r)
	}
}

func TestURLOfAnOptionWithAnErrorPrintsNoLink(t *testing.T) {
	inTempDir(t, map[string]string{"option.json": `{"series":[{"type":"bar","data":[1]}]}`})
	r := serveRecorded(t, "validate_error").chartshot("url", "option.json")
	if r.code != exitcode.MalformedInput.Int() || r.stdout != "" || !strings.Contains(r.stderr, "(invalid_option)") {
		t.Errorf("%+v", r)
	}
	o := parseObject(t, "url --json", serveRecorded(t, "validate_error").chartshot("url", "option.json", "--json"))
	if o.Exit != exitcode.MalformedInput.Int() || o.Error == nil || o.Error.Code != report.CodeInvalidOption || strings.Contains(o.raw, `"url":`) {
		t.Errorf("%+v", o)
	}
}

func TestURLRefusalsAreTheServers(t *testing.T) {
	inTempDir(t, map[string]string{"option.json": bars})
	r := serveRecorded(t, "canvas_too_large").chartshot("url", "option.json", "-w", "4000", "-h", "4000")
	if r.code != exitcode.Refused.Int() || r.stdout != "" || !strings.Contains(r.stderr, "(canvas_too_large)") {
		t.Errorf("%+v", r)
	}
	r = serveRecorded(t, "rate_limited").chartshot("url", "option.json", "--no-retry")
	if r.code != exitcode.Limit.Int() || r.stdout != "" || !strings.Contains(r.stderr, "try again in 2 s") {
		t.Errorf("%+v", r)
	}
}

func TestURLForms(t *testing.T) {
	inTempDir(t, map[string]string{
		"option.json":  docsOption,
		"titled.json":  `{"title": {"text": "Signups\nthis week"}, "series": []}`,
		"titles.json":  `{"title": [{"text": ""}, {"text": "Second [b]"}], "series": []}`,
		"untitle.json": `[1, 2]`,
	})
	cases := []struct {
		argv []string
		want string
	}{
		{[]string{"option.json", "--markdown"}, "![Chart](" + docsLink + ")"},
		{[]string{"titled.json", "--markdown"}, "![Signups this week](https://charts.littleguy.dev/v1/chart.png?w=600&h=400&c="},
		{[]string{"titles.json", "--markdown"}, `![Second \[b\]](`},
		{[]string{"untitle.json", "--markdown"}, "![Chart](https://charts.littleguy.dev/v1/chart.png?w=600&h=400&c=%5B1%2C2%5D)"},
		{[]string{"option.json", "--markdown", "--alt", "Signups: Tuesday highest"}, "![Signups: Tuesday highest](" + docsLink + ")"},
		{[]string{"option.json", "--html"}, `<img src="https://charts.littleguy.dev/v1/chart.png?w=600&amp;h=400&amp;c=%7B%22xAxis`},
		{[]string{"option.json", "--html", "--dpr", "2", "-w", "300", "-h", "200", "--alt", `"A" & <B>`}, `" width="300" height="200" alt="&quot;A&quot; &amp; &lt;B&gt;">`},
	}
	for _, c := range cases {
		argv := append([]string{"url", "--no-check"}, c.argv...)
		r := chartshot(argv...)
		if r.code != 0 || r.stderr != "" || !strings.Contains(r.stdout, c.want) || strings.Count(r.stdout, "\n") != 1 {
			t.Errorf("%s: %+v\nwant it to hold %s", strings.Join(argv, " "), r, c.want)
		}
	}
	o := parseObject(t, "url --markdown --json", chartshot("url", "--no-check", "option.json", "--markdown", "--json"))
	if !strings.Contains(o.raw, `"url":"`+docsLink+`"`) || !strings.Contains(o.raw, `"markdown":"![Chart](`+docsLink+`)"`) {
		t.Errorf("%s", o.raw)
	}
}

// A link checked with the server has the server's words for what it draws
// in its alt, after its title (t327); --json carries them as description.
// The option's own aria description still stands alone, and with
// --no-check (TestURLForms) the title does.
func TestURLAltSaysWhatTheServerDrew(t *testing.T) {
	inTempDir(t, map[string]string{
		"option.json": docsOption,
		"titled.json": `{"title": {"text": "Signups this week"}, "series": []}`,
		"aria.json":   `{"aria": {"label": {"description": "Signups, Tuesday highest"}}, "series": []}`,
	})
	srv := serveRecorded(t, "validate_clean")
	for file, want := range map[string]string{
		"option.json": "![" + cleanDescribed + "](",
		"titled.json": "![Signups this week. " + cleanDescribed + "](",
		"aria.json":   "![Signups, Tuesday highest](",
	} {
		if r := srv.chartshot("url", file, "--markdown"); r.code != 0 || !strings.HasPrefix(r.stdout, want) {
			t.Errorf("%s: %+v\nwant it to start %s", file, r, want)
		}
	}
	if o := parseObject(t, "url --json", srv.chartshot("url", "option.json", "--html", "--json")); !strings.Contains(o.raw, `"description":"`+cleanDescribed+`"`) ||
		!strings.Contains(o.raw, `alt=\"`+cleanDescribed+`\"`) {
		t.Errorf("%s", o.raw)
	}
}

func TestTitledSaysTheTitleAndWhatWasDrawn(t *testing.T) {
	const drawn = "Bar chart, 2 bars: highest b 2, lowest a 1."
	for _, c := range []struct{ title, described, want string }{
		{"Sales", drawn, "Sales. " + drawn},
		{"Sales by quarter?", drawn, "Sales by quarter? " + drawn},
		{"Q4:", drawn, "Q4: " + drawn},
		// A diagram's words name its title already.
		{"Release", "Flowchart of Release: 2 nodes (A and B), 1 edge.", "Flowchart of Release: 2 nodes (A and B), 1 edge."},
		{"", drawn, drawn},
		// The server said nothing: no series, or a server before
		// chartshot/t168.
		{"Sales", "", "Sales"},
		{"", "", ""},
		{"Sales", "Bar chart,\n  2 bars.", "Sales. Bar chart, 2 bars."},
	} {
		if got := titled(c.title, c.described); got != c.want {
			t.Errorf("titled(%q, %q) = %q, want %q", c.title, c.described, got, c.want)
		}
	}
	if got := altText("", []byte(`{"series":[]}`), ""); got != "Chart" {
		t.Errorf("no title, nothing said: %q", got)
	}
}

func TestURLOfALargeOptionIsBase64ThenRefused(t *testing.T) {
	// About 5,000 bytes of "1,": past the limit percent-encoded (each
	// comma is three characters), within it as base64url.
	mid := `{"series":[{"type":"line","data":[` + strings.Repeat("1,", 2500) + `1]}]}`
	big := `{"series":[{"type":"line","data":[` + strings.Repeat("1,", 3500) + `1]}]}`
	inTempDir(t, map[string]string{"mid.json": mid, "big.json": big})
	r := chartshot("url", "--no-check", "mid.json")
	if r.code != 0 || !strings.Contains(r.stdout, "&c=eyJzZXJpZXMi") || len(r.stdout) > 8001 {
		t.Errorf("mid: exit %d, %d characters: %.80s", r.code, len(r.stdout), r.stdout)
	}
	srv := serveRecorded(t, "validate_clean")
	r = srv.chartshot("url", "big.json")
	if r.code != exitcode.Refused.Int() || r.stdout != "" ||
		!strings.Contains(r.stderr, "chartshot url: The option is too large for a link: its link would be") ||
		!strings.Contains(r.stderr, "(link_too_long)\n") || !strings.HasSuffix(r.stderr, "draw it with `chartshot render`, which sends the option in the request's body\n") {
		t.Errorf("big: %+v", r)
	}
	if n := len(srv.requests()); n != 0 {
		t.Errorf("%d requests were sent for a link that cannot work", n)
	}
}

// An option too large for a link whose lines can be cut to one that is
// not is told how: thin, and to how many points, since thin alone aims
// at 64 KB and cuts nothing of an option under it. What it names gives a
// link. Bars are not cut, and are told to render as before.
func TestURLOfALongLineSaysHowManyPointsFitALink(t *testing.T) {
	var points, bars []string
	for i := range 900 {
		points = append(points, fmt.Sprintf("[%d,%d]", 1767225600000+int64(i)*3600000, 100+(i*37)%91))
	}
	for i := range 3000 {
		bars = append(bars, strconv.Itoa(100+(i*37)%91))
	}
	line := `{"xAxis":{"type":"time"},"yAxis":{},"series":[{"type":"line","data":[` + strings.Join(points, ",") + `]}]}`
	// A line that never moves is cut to a few points at any -n under its
	// own count, since a run all at one height keeps one.
	flat := `{"series":[{"type":"line","data":[` + strings.Repeat("1,", 3500) + `1]}]}`
	inTempDir(t, map[string]string{"line.json": line, "body.json": `{"option": ` + line + `, "width": 640}`, "flat.json": flat,
		"bars.json": `{"xAxis":{"type":"category"},"yAxis":{},"series":[{"type":"bar","data":[` + strings.Join(bars, ",") + `]}]}`})
	// The options given count: a theme and a background are in the link
	// too, and the points named leave them room.
	dark := []string{"--theme", "dark", "--bg", "rgba(100,100,100,0.5)"}
	for _, c := range []struct {
		name string
		has  int
		args []string
	}{{"line.json", 900, nil}, {"line.json", 900, dark}, {"body.json", 900, nil}, {"flat.json", 3501, nil}} {
		name, has := c.name, c.has
		url := func(file string) result {
			return chartshot(append([]string{"url", "--no-check", file}, c.args...)...)
		}
		r := url(name)
		said := regexp.MustCompile("\nfor a link, cut its lines to fewer points, each peak and dip kept: `chartshot thin " + name +
			" -n ([0-9]+) \\| chartshot url -` with the same options; or draw it with `chartshot render`, which sends the option in the request's body\n$").FindStringSubmatch(r.stderr)
		if r.code != exitcode.Refused.Int() || r.stdout != "" || said == nil {
			t.Fatalf("%s: %+v", name, r)
		}
		n, _ := strconv.Atoi(said[1])
		if n < minThin || n >= has {
			t.Errorf("%s: told to keep %d points of %d", name, n, has)
		}
		if thinned := chartshot("thin", name, "-n", said[1], "-o", "cut.json"); thinned.code != 0 {
			t.Fatalf("thin -n %s: %+v", said[1], thinned)
		}
		link := url("cut.json")
		if link.code != 0 || len(link.stdout) > api.MaxLink+1 || !strings.HasPrefix(link.stdout, "https://") {
			t.Errorf("%s: the link of thin -n %s: exit %d, %d characters, %s", name, said[1], link.code, len(link.stdout), link.stderr)
		}
		// One point more is too many, or the search stopped short of the most.
		if more := chartshot("thin", name, "-n", strconv.Itoa(n+1), "-o", "more.json"); more.code != 0 {
			t.Fatalf("thin -n %d: %+v", n+1, more)
		} else if over := url("more.json"); over.code != exitcode.Refused.Int() {
			t.Errorf("%s: -n %d fits a link too, and %d was named: exit %d", name, n+1, n, over.code)
		}
	}
	if r := chartshot("url", "--no-check", "bars.json"); r.code != exitcode.Refused.Int() ||
		!strings.Contains(r.stderr, "(link_too_long)\ndraw it with `chartshot render`") {
		t.Errorf("bars: %+v", r)
	}
	// --json's hint is the same words.
	o := parseObject(t, "url --json", chartshot("url", "--no-check", "line.json", "--json"))
	if o.Error == nil || !strings.HasPrefix(o.Error.Hint, "for a link, cut its lines to fewer points") {
		t.Errorf("--json: %s", o.raw)
	}
}

func TestURLUsageMistakes(t *testing.T) {
	inTempDir(t, map[string]string{"option.json": bars})
	srv := serveRecorded(t, "validate_clean")
	for argv, want := range map[string]string{
		"url":                                 "chartshot url: needs the option or the diagram to link to",
		"url a.json b.json":                   "links one option a call, and was given 2",
		"url option.json --markdown --html":   "--markdown and --html are two forms of the link: give one",
		"url option.json --alt Sales":         "--alt is the text of --markdown's or --html's image",
		"url option.json --strict --no-check": "--strict exits 5 on a warning, and --no-check asks for none: give one",
		"url option.json --markdwon":          "did you mean `--markdown`?",
	} {
		r := srv.chartshot(strings.Fields(argv)...)
		if r.code != exitUsage || r.stdout != "" || !strings.Contains(r.stderr, want) {
			t.Errorf("%s: %+v\nwant stderr holding %q", argv, r, want)
		}
	}
	if n := len(srv.requests()); n != 0 {
		t.Errorf("%d requests were sent", n)
	}
}

func TestURLReadsStdin(t *testing.T) {
	srv := serveRecorded(t, "validate_clean")
	r := srv.chartshotAt(context.Background(), docsOption, "url", "-")
	if r != (result{0, srv.url + "/v1/chart.png" + docsQuery + "\n", ""}) {
		t.Errorf("%+v", r)
	}
}

// --html --dark is a <picture> of two links, the dark theme's for a
// dark page (t114): both checked, the dark one's background its own,
// and a warning only the dark one has said to be its.
func TestURLPairsTheLinkWithItsDarkOne(t *testing.T) {
	inTempDir(t, map[string]string{"option.json": bars, "hello.mmd": helloDiagram})
	srv := serveRecorded(t, "validate_clean", "validate_clean")
	r := srv.chartshot("url", "option.json", "--html", "--dark", "--dark-bg", "#0d1117", "--bg", "#fff", "-w", "300", "-h", "200", "--alt", "Sales")
	light := srv.url + "/v1/chart.png?w=300&amp;h=200&amp;bg=%23fff&amp;c="
	dark := srv.url + "/v1/chart.png?w=300&amp;h=200&amp;theme=dark&amp;bg=%230d1117&amp;c="
	if r.code != 0 || r.stderr != "" ||
		!strings.HasPrefix(r.stdout, `<picture><source media="(prefers-color-scheme: dark)" srcset="`+dark) ||
		!strings.Contains(r.stdout, `"><img src="`+light) ||
		!strings.HasSuffix(r.stdout, `" width="300" height="200" alt="Sales"></picture>`+"\n") {
		t.Errorf("%+v", r)
	}
	sent := srv.requests()
	if len(sent) != 2 || strings.Contains(sent[0].body, `"theme"`) || !strings.Contains(sent[0].body, `"background":"#fff"`) ||
		!strings.Contains(sent[1].body, `"theme":"dark","background":"#0d1117"`) {
		t.Errorf("sent %+v", sent)
	}

	// With no --dark-bg the dark one has the theme's ground, not --bg's.
	o := parseObject(t, "url --dark --json", chartshot("url", "--no-check", "option.json", "--html", "--dark", "--bg", "#fff", "--json"))
	if !strings.Contains(o.raw, `"darkUrl":"https://charts.littleguy.dev/v1/chart.png?w=600&h=400&theme=dark&c=`) ||
		!strings.Contains(o.raw, `"url":"https://charts.littleguy.dev/v1/chart.png?w=600&h=400&bg=%23fff&c=`) {
		t.Errorf("%s", o.raw)
	}
	// And says so (t463). --bg transparent, a ground no theme is wrong on,
	// is the dark one's too, a chart's and a diagram's: it drew the dark
	// tiles navy on a page as dark as theirs.
	note := "chartshot url: --bg #fff is the light image's ground, and the dark one keeps the dark theme's: --dark-bg names its own\n"
	if r := chartshot("url", "--no-check", "option.json", "--html", "--dark", "--bg", "#fff"); r.code != 0 || r.stderr != note {
		t.Errorf("--bg #fff: %+v", r)
	}
	for _, input := range []string{"option.json", "hello.mmd"} {
		r := chartshot("url", "--no-check", input, "--html", "--dark", "--bg", "transparent")
		if r.code != 0 || r.stderr != "" || strings.Count(r.stdout, "bg=transparent") != 2 || !strings.Contains(r.stdout, "theme=dark") {
			t.Errorf("%s --bg transparent: %+v", input, r)
		}
		r = chartshot("url", "--no-check", input, "--html", "--dark", "--bg", "transparent", "--dark-bg", "#0d1117")
		if r.code != 0 || strings.Count(r.stdout, "bg=transparent") != 1 || !strings.Contains(r.stdout, "bg=%230d1117") {
			t.Errorf("%s --dark-bg wins: %+v", input, r)
		}
	}

	// A warning both have is said once; the dark one's own, as its.
	both := serveRecorded(t, "validate_warnings", "validate_warnings")
	r = both.chartshot("url", "option.json", "--html", "--dark")
	if r.code != exitcode.Warnings.Int() || !strings.HasPrefix(r.stdout, "<picture>") || strings.Contains(r.stderr, darkSaid) ||
		strings.Count(r.stderr, "warning ") != strings.Count(both.chartshot("validate", "option.json").stderr, "warning ") {
		t.Errorf("a warning both have: %+v", r)
	}
	own := serveRecorded(t, "validate_clean", "validate_warnings")
	r = own.chartshot("url", "option.json", "--html", "--dark")
	if r.code != exitcode.Warnings.Int() || !strings.HasPrefix(r.stdout, "<picture>") || !strings.Contains(r.stderr, ": "+darkSaid) ||
		!strings.HasSuffix(r.stderr, warningsHint) {
		t.Errorf("a warning of the dark one's: %+v", r)
	}
	// Under --strict that is no link, and an error in the dark one too.
	strict := serveRecorded(t, "validate_clean", "validate_warnings")
	if r = strict.chartshot("url", "option.json", "--html", "--dark", "--strict"); r.code != exitcode.StrictRefusal.Int() || r.stdout != "" ||
		!strings.Contains(r.stderr, ", under the dark theme (strict_refusal)") {
		t.Errorf("--strict: %+v", r)
	}
	bad := serveRecorded(t, "validate_clean", "validate_error")
	if r = bad.chartshot("url", "option.json", "--html", "--dark"); r.code != exitcode.MalformedInput.Int() || r.stdout != "" {
		t.Errorf("an error in the dark one: %+v", r)
	}

	// A diagram's pair, with a width only when one was asked for.
	dia := serveDiagram(t, "validate_diagram_clean")
	r = dia.chartshot("url", "hello.mmd", "--html", "--dark")
	if r.code != 0 || !strings.HasPrefix(r.stdout, `<picture><source media="(prefers-color-scheme: dark)" srcset="`+dia.url+`/v1/diagram.png?theme=dark&amp;d=sequenceDiagram`) ||
		!strings.Contains(r.stdout, `"><img src="`+dia.url+`/v1/diagram.png?d=sequenceDiagram`) || !strings.HasSuffix(r.stdout, `" width="450" height="277" alt="`+helloDescribed+`"></picture>`+"\n") {
		t.Errorf("a diagram: %+v", r)
	}

	for argv, want := range map[string]string{
		"url option.json --dark":                     "--dark prints a <picture> of two links, which is HTML: give --html with it",
		"url option.json --markdown --dark":          "--dark prints a <picture> of two links, which is HTML: give --html with it",
		"url option.json --html --dark-bg #000":      "--dark-bg is the background of --dark's link: give --dark with it",
		"url option.json --html --dark --theme dark": "--dark pairs the link with the dark theme's, and --theme dark makes both dark",
	} {
		r := chartshot(strings.Fields(argv)...)
		if r.code != exitUsage || r.stdout != "" || !strings.Contains(r.stderr, want) {
			t.Errorf("%s: %+v\nwant stderr holding %q", argv, r, want)
		}
	}
}
