package api

import (
	"encoding/base64"
	"strings"
	"testing"
	"time"
)

// The docs' running example as the site's docs page writes it, and the
// links that page printed for it on 2026-12-02 (the playground copies the
// same bytes for the same option and size).
const (
	docsOption = "{\"xAxis\": {\"data\": [\"Mon\", \"Tue\", \"Wed\"]},\n \"yAxis\": {},\n \"series\": [{\"type\": \"bar\", \"data\": [120, 200, 150]}]}"
	docsC      = "%7B%22xAxis%22%3A%7B%22data%22%3A%5B%22Mon%22%2C%22Tue%22%2C%22Wed%22%5D%7D%2C%22yAxis%22%3A%7B%7D%2C%22series%22%3A%5B%7B%22type%22%3A%22bar%22%2C%22data%22%3A%5B120%2C200%2C150%5D%7D%5D%7D"
	docsLink   = "https://charts.littleguy.dev/v1/chart.png?w=600&h=400&c=" + docsC
	docsDark   = "https://charts.littleguy.dev/v1/chart.png?w=600&h=400&dpr=2&bg=0d1117&c=" + docsC
	docsBase64 = "https://charts.littleguy.dev/v1/chart.png?w=600&h=400&c=eyJ4QXhpcyI6eyJkYXRhIjpbIk1vbiIsIlR1ZSIsIldlZCJdfSwieUF4aXMiOnt9LCJzZXJpZXMiOlt7InR5cGUiOiJiYXIiLCJkYXRhIjpbMTIwLDIwMCwxNTBdfV19"
)

func TestLinkIsTheSitesOwn(t *testing.T) {
	r := Request{Option: []byte(docsOption)}
	if got := Link(DefaultBaseURL, r, false); got != docsLink {
		t.Errorf("got  %s\nwant %s", got, docsLink)
	}
	r.PixelRatio, r.Background = floatp(2), "0d1117"
	if got := Link(DefaultBaseURL, r, false); got != docsDark {
		t.Errorf("got  %s\nwant %s", got, docsDark)
	}
	if got := Link(DefaultBaseURL, Request{Option: []byte(docsOption)}, true); got != docsBase64 {
		t.Errorf("base64: got  %s\nwant %s", got, docsBase64)
	}
}

func TestLinkLeavesOutWhatIsTheServersDefault(t *testing.T) {
	cases := []struct {
		r    Request
		want string
	}{
		{Request{Option: []byte(`{}`), Format: "svg"}, "/v1/chart.svg?w=600&h=400&c=%7B%7D"},
		{Request{Option: []byte(`{}`), Width: intp(800), Height: intp(300)}, "/v1/chart.png?w=800&h=300&c=%7B%7D"},
		{Request{Option: []byte(`{}`), PixelRatio: floatp(1), Theme: "default", Background: "auto"}, "/v1/chart.png?w=600&h=400&c=%7B%7D"},
		{Request{Option: []byte(`{}`), Locale: "EN"}, "/v1/chart.png?w=600&h=400&c=%7B%7D"},
		{Request{Option: []byte(`{}`), Locale: "pt-br"}, "/v1/chart.png?w=600&h=400&locale=pt-br&c=%7B%7D"},
		{Request{Option: []byte(`{}`), PixelRatio: floatp(1.5), Theme: "dark", Background: "#1e293b"}, "/v1/chart.png?w=600&h=400&dpr=1.5&theme=dark&bg=%231e293b&c=%7B%7D"},
		// An animation's path names it, and plays is in its link alone: a
		// still's is the same picture whatever it says (t337).
		{Request{Option: []byte(`{}`), Format: "gif", PixelRatio: floatp(2), Plays: intp(1)}, "/v1/chart.gif?w=600&h=400&dpr=2&plays=1&c=%7B%7D"},
		{Request{Option: []byte(`{}`), Format: "apng", Plays: intp(0)}, "/v1/chart.apng?w=600&h=400&plays=0&c=%7B%7D"},
		{Request{Option: []byte(`{}`), Format: "gif"}, "/v1/chart.gif?w=600&h=400&c=%7B%7D"},
		{Request{Option: []byte(`{}`), Format: "png", Plays: intp(3)}, "/v1/chart.png?w=600&h=400&c=%7B%7D"},
	}
	for _, c := range cases {
		if got := Link("http://127.0.0.1:4000", c.r, false); got != "http://127.0.0.1:4000"+c.want {
			t.Errorf("got  %s\nwant http://127.0.0.1:4000%s", got, c.want)
		}
	}
}

func TestCompactTakesOutWhitespaceBetweenTokensOnly(t *testing.T) {
	for in, want := range map[string]string{
		docsOption:                          `{"xAxis":{"data":["Mon","Tue","Wed"]},"yAxis":{},"series":[{"type":"bar","data":[120,200,150]}]}`,
		"\n\t{ \"a\" : [ 1.0 , 2e3 ] }\r\n": `{"a":[1.0,2e3]}`,
		`{"text": "a \"quoted\" word, then  two spaces\\"}`: `{"text":"a \"quoted\" word, then  two spaces\\"}`,
		`{"text": "tab	inside"}`:                            `{"text":"tab	inside"}`,
	} {
		if got := string(Compact([]byte(in))); got != want {
			t.Errorf("Compact(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestQueryEscapeEscapesAllButTheUnreserved(t *testing.T) {
	for in, want := range map[string]string{
		"AZaz09-_.~":    "AZaz09-_.~",
		"Sales (USD)!*": "Sales%20%28USD%29%21%2A",
		"a+b&c=d#e'f":   "a%2Bb%26c%3Dd%23e%27f",
		"é":             "%C3%A9",
	} {
		if got := QueryEscape(in); got != want {
			t.Errorf("QueryEscape(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestBase64LinkDecodesToTheCompactOption(t *testing.T) {
	link := Link(DefaultBaseURL, Request{Option: []byte(docsOption)}, true)
	c := link[strings.Index(link, "&c=")+3:]
	got, err := base64.RawURLEncoding.DecodeString(c)
	if err != nil || string(got) != string(Compact([]byte(docsOption))) {
		t.Errorf("decoded %q, %v", got, err)
	}
}

func TestMaxAgeIsHowLongCacheControlLetsAnAnswerBeKept(t *testing.T) {
	for header, want := range map[string]time.Duration{
		"public, max-age=3600":       time.Hour,
		"max-age=\"60\"":             time.Minute,
		"Max-Age=5, must-revalidate": 5 * time.Second,
		"no-store, max-age=3600":     0,
		"max-age=3600, no-cache":     0,
		"max-age=-1":                 0,
		// Past 2^31 - 1 seconds is 2^31 - 1 (RFC 9111), not an overflow.
		"max-age=99999999999":          maxDeltaSeconds * time.Second,
		"max-age=99999999999999999999": maxDeltaSeconds * time.Second,
		"max-age=2147483647":           2147483647 * time.Second,
		"max-age=2147483646":           2147483646 * time.Second,
		"public":                       0,
		"":                             0,
	} {
		if got := maxAge(header); got != want {
			t.Errorf("maxAge(%q) = %s, want %s", header, got, want)
		}
	}
}

// A chart as text is linked at /v1/chart.txt, in colour with f=ansi, with
// its columns, rows and ASCII where asked, ASCII for plain text alone, and
// no pixel ratio, which text does not read (t187).
func TestLinkToAChartAsText(t *testing.T) {
	cols, rows := 60, 20
	for _, c := range []struct {
		r    Request
		want string
	}{
		{Request{Option: []byte(`{}`), Format: "txt"}, "/v1/chart.txt?w=600&h=400&c=%7B%7D"},
		{Request{Option: []byte(`{}`), Format: "txt", Columns: &cols, Rows: &rows, ASCII: true, PixelRatio: floatp(2)},
			"/v1/chart.txt?w=600&h=400&cols=60&rows=20&ascii=1&c=%7B%7D"},
		{Request{Option: []byte(`{}`), Format: "ansi", Columns: &cols, ASCII: true, Theme: "dark"},
			"/v1/chart.txt?f=ansi&w=600&h=400&theme=dark&cols=60&c=%7B%7D"},
		// The text form's options go with text alone.
		{Request{Option: []byte(`{}`), Columns: &cols}, "/v1/chart.png?w=600&h=400&c=%7B%7D"},
	} {
		if got := Link("", c.r, false); got != c.want {
			t.Errorf("got  %s\nwant %s", got, c.want)
		}
	}
}
