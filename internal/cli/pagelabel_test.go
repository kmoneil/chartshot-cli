package cli

import (
	"strings"
	"testing"

	"github.com/kmoneil/chartshot-cli/internal/api"
)

const downloads2 = "month,free\nJan,1210\nFeb,1342\n"

// The text --html gives an image is of the option that was sent, and not
// of the file it was read from: --set's title, and a CSV's own words for
// what it drew, from a file or from stdin (t574).
func TestATagsTextIsOfWhatWasSent(t *testing.T) {
	made := csvIn(downloads2, "--title", "Old title").stdout
	inTempDir(t, map[string]string{
		"plain.json":     `{"title":{"text":"Old title"},` + bars[1:],
		"made.json":      made,
		"byhand.json":    `{"title":{"text":"Old title"},"aria":{"label":{"description":"Old title, by hand."}},` + bars[1:],
		"style.json":     `{"aria":{"label":{"description":"Of the style."}}}`,
		"described.json": `{"aria":{"enabled":true},` + bars[1:],
		"dl.csv":         downloads2,
	})
	srv := serveLimited(t)
	const words = "Line chart of free by month"
	for _, tc := range []struct {
		args        []string
		want, never string
	}{
		{[]string{"render", "plain.json", "--set", "title.text=New title"}, `alt="New title. `, "Old title"},
		{[]string{"render", "made.json", "--set", "title.text=New title"}, `alt="New title. ` + words, "Old title"},
		{[]string{"render", "made.json"}, `alt="Old title. ` + words, "New title"},
		{[]string{"render", "made.json", "--set", "aria.label.description=Mine."}, `alt="Mine."`, "Old title"},
		{[]string{"render", "byhand.json", "--set", "title.text=New title"}, `alt="Old title, by hand."`, "New title"},
		{[]string{"render", "described.json", "--style", "style.json"}, `alt="Of the style."`, "Chart"},
		{[]string{"csv", "dl.csv", "--title", "Downloads", "-o", "img.png"}, `alt="Downloads. ` + words, "Chart\""},
		{[]string{"csv", "dl.csv", "--title", "Old", "--set", "title.text=Downloads", "-o", "img.png"}, `alt="Downloads. ` + words, "Old"},
	} {
		r := srv.chartshot(append(tc.args, "--html")...)
		if r.code != 0 || !strings.Contains(r.stdout, tc.want) || strings.Contains(r.stdout, tc.never) {
			t.Errorf("%q: want %s in\n%s%s", tc.args, tc.want, r.stdout, r.stderr)
		}
	}
	if r := runEnvIn(map[string]string{api.EnvBaseURL: srv.url}, downloads2, "csv", "-", "--title", "Downloads", "-o", "img.png", "--html"); r.code != 0 || !strings.Contains(r.stdout, `alt="Downloads. `+words) {
		t.Errorf("stdin: %+v", r)
	}
}

// A table's row is named for the series that was drawn, as --set has it.
func TestATablesRowIsNamedForWhatWasSent(t *testing.T) {
	inTempDir(t, map[string]string{"p95-ms.json": `{"xAxis":{"data":["a","b"]},"yAxis":{},"series":[{"type":"line","name":"p95 (ms)","data":[1,2]}]}`})
	for _, tc := range []struct{ set, want string }{
		{"color=[\"#111\"]", "p95 (ms)"},
		{"series[0].name=p95 of a week", "p95 of a week"},
	} {
		r := serveLimited(t).chartshot("render", "p95-ms.json", "-d", "img", "--html", "--table", "--set", tc.set)
		if r.code != 0 || !strings.Contains(r.stdout, `<th scope="row">`+tc.want+`</th>`) {
			t.Errorf("--set %s: want a row named %s in\n%s%s", tc.set, tc.want, r.stdout, r.stderr)
		}
	}
}

// A tag names its images by URLs: a space ended a srcset's, and the dark
// image was never shown; a # or a ? cut any's; and a name of itself never
// reads as a scheme (t574).
func TestATagsPathsAreURLs(t *testing.T) {
	for name, want := range map[string]string{
		"q 1":    "q%201",
		"a,b":    "a%2Cb",
		"c#1":    "c%231",
		"50%":    "50%25",
		"a&b":    "a&amp;b",
		"plain":  "plain",
		"it's x": "it%27s%20x",
	} {
		inTempDir(t, map[string]string{name + ".json": bars})
		r := serveLimited(t).chartshot("render", name+".json", "-d", "my img", "--html", "--dark")
		for _, tag := range []string{`srcset="my%20img/` + want + `-dark.png"`, `src="my%20img/` + want + `.png"`} {
			if r.code != 0 || !strings.Contains(r.stdout, tag) {
				t.Errorf("%s: want %s in\n%s%s", name, tag, r.stdout, r.stderr)
			}
		}
	}
	for _, tc := range []struct {
		src  srcFlag
		file string
		want string
	}{
		{srcFlag{}, "a:b.png", "./a:b.png"},
		// Here, as Windows takes no file of the name.
		{srcFlag{}, "what?.png", "what%3F.png"},
		{srcFlag{}, "img/a:b.png", "img/a:b.png"},
		{srcFlag{given: true}, "img/a:b.png", "./a:b.png"},
		{srcFlag{given: true, dir: "https://x.example/my img/"}, "img/q 1.png", "https://x.example/my%20img/q%201.png"},
		{srcFlag{given: true, dir: "/50%25"}, "50%.png", "/50%25/50%25.png"},
	} {
		if got := tc.src.of(tc.file); got != tc.want {
			t.Errorf("%+v of %s: %s, want %s", tc.src, tc.file, got, tc.want)
		}
	}
}
