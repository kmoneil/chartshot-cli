package cli

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/kmoneil/chartshot-cli/internal/exitcode"
	"github.com/kmoneil/chartshot-cli/internal/report"
)

// csv draws where -o names an image: the option it makes goes to the
// server as render sends one, and the image is what is written (t255).
func TestCSVDrawsWhereOutputNamesAnImage(t *testing.T) {
	inTempDir(t, map[string]string{"signups.csv": signupsCSV})
	srv := serveRecorded(t, "render_clean")
	r := srv.chartshot("csv", "signups.csv", "--title", "Signups", "-w", "640", "--dpr", "2", "--theme", "dark", "-o", "signups.png")
	if r.code != 0 || r.stdout != "signups.png\n" {
		t.Fatalf("%+v", r)
	}
	if !strings.HasPrefix(r.stderr, "chartshot csv: line of free, pro, team by month") {
		t.Errorf("stderr does not begin with what csv read: %q", r.stderr)
	}
	if readString(t, "signups.png") != string(recordedImage(t, "render_clean")) {
		t.Error("signups.png is not the image the server drew")
	}
	if got := filesIn(t); !slices.Equal(got, []string{"signups.csv", "signups.png"}) {
		t.Errorf("the directory holds %q: the option is not kept", got)
	}
	sent := srv.requests()
	if len(sent) != 1 || sent[0].path != "/v1/chart" {
		t.Fatalf("sent %+v", sent)
	}
	var body struct {
		Option     map[string]json.RawMessage `json:"option"`
		Width      int                        `json:"width"`
		PixelRatio float64                    `json:"pixelRatio"`
		Format     string                     `json:"format"`
		Theme      string                     `json:"theme"`
	}
	if err := json.Unmarshal([]byte(sent[0].body), &body); err != nil {
		t.Fatalf("%v: %s", err, sent[0].body)
	}
	if body.Width != 640 || body.PixelRatio != 2 || body.Format != "png" || body.Theme != "dark" || !strings.Contains(string(body.Option["title"]), "Signups") {
		t.Errorf("sent %s", sent[0].body)
	}
}

// The same option is drawn as csv would write it to a file: its settings
// are the body's, and the option the body's option.
func TestCSVDrawsTheOptionItWouldWrite(t *testing.T) {
	inTempDir(t, map[string]string{"signups.csv": signupsCSV})
	if r := chartshot("csv", "signups.csv", "-w", "640", "-o", "kept.json"); r.code != 0 {
		t.Fatalf("%+v", r)
	}
	var kept struct {
		Option json.RawMessage `json:"option"`
	}
	if err := json.Unmarshal([]byte(readString(t, "kept.json")), &kept); err != nil {
		t.Fatal(err)
	}
	srv := serveRecorded(t, "render_svg")
	if r := srv.chartshot("csv", "signups.csv", "-w", "640", "-o", "drawn.svg"); r.code != 0 || r.stdout != "drawn.svg\n" {
		t.Fatalf("%+v", r)
	}
	var sent struct {
		Option json.RawMessage `json:"option"`
		Format string          `json:"format"`
	}
	if err := json.Unmarshal([]byte(srv.requests()[0].body), &sent); err != nil {
		t.Fatal(err)
	}
	var a, b any
	_ = json.Unmarshal(kept.Option, &a)
	_ = json.Unmarshal(sent.Option, &b)
	ja, _ := json.Marshal(a)
	jb, _ := json.Marshal(b)
	if string(ja) != string(jb) || sent.Format != "svg" {
		t.Errorf("drawn %s (%s)\nkept  %s", jb, sent.Format, ja)
	}
}

// Where csv names a colour of the palette (a line within --limit, a
// sankey's branches, --highlight on one), it names it by its place,
// palette(N), which the server draws as the Nth of the theme it draws in,
// so the dark theme lifts it as it does a series csv leaves uncoloured
// (t271). Drawn in a theme whose palette is another, three of them red
// first, it writes the colour out, as it did.
func TestCSVNamesItsColoursByPlaceUnderTheDefaultAndDarkThemes(t *testing.T) {
	inTempDir(t, nil)
	room := minutes(40, func(i int) float64 {
		if i >= 10 && i < 15 {
			return 9
		}
		return 4
	})
	const budget = "from,to,n\nBudget,People,60\nBudget,Hosting,25\nPeople,Engineering,50\n"
	charts := []struct {
		csv  string
		args []string
	}{
		{room, []string{"--limit", "8"}},
		{budget, []string{"--type", "sankey"}},
		{budget, []string{"--type", "sankey", "--highlight", "People"}},
	}
	for _, c := range []struct{ theme, named, not string }{
		{"", `"palette(0)"`, "#075fc9"},
		{"default", `"palette(0)"`, "#075fc9"},
		{"dark", `"palette(0)"`, "#075fc9"},
		{"vivid", `"#075fc9"`, "palette("},
	} {
		for _, chart := range charts {
			argv := append([]string{"csv", "-", "-o", "chart.svg"}, chart.args...)
			if c.theme != "" {
				argv = append(argv, "--theme", c.theme)
			}
			srv := serveRecorded(t, "render_svg")
			if r := srv.chartshotAt(t.Context(), chart.csv, argv...); r.code != 0 {
				t.Fatalf("%q: %+v", argv, r)
			}
			if body := srv.requests()[0].body; !strings.Contains(body, c.named) || strings.Contains(body, c.not) {
				t.Errorf("%q: sent %s", argv, body)
			}
		}
	}
}

func TestCSVDrawsAsTextToStdout(t *testing.T) {
	srv := serveRecorded(t, "render_txt")
	r := srv.chartshotAt(t.Context(), signupsCSV, "csv", "-", "--txt", "--cols", "60")
	if r.code != 0 || r.stdout == "" || strings.HasSuffix(r.stdout, ".txt\n") {
		t.Fatalf("%+v", r)
	}
	if body := srv.requests()[0].body; !strings.Contains(body, `"format":"txt"`) || !strings.Contains(body, `"columns":60`) {
		t.Errorf("sent %s", body)
	}
	inTempDir(t, nil)
	if r := serveRecorded(t, "render_txt").chartshotAt(t.Context(), signupsCSV, "csv", "-", "-o", "chart.txt"); r.code != 0 || r.stdout != "chart.txt\n" {
		t.Fatalf("-o chart.txt: %+v", r)
	}
}

// The server's warnings follow csv's notes, the image is written, and the
// exit is render's; --strict writes nothing.
func TestCSVDrawingCarriesTheServersWarnings(t *testing.T) {
	inTempDir(t, map[string]string{"signups.csv": signupsCSV})
	r := serveRecorded(t, "render_warnings").chartshot("csv", "signups.csv", "-o", "chart.png")
	notes, warning := strings.Index(r.stderr, "chartshot csv: line of"), strings.Index(r.stderr, "warning bogus: unknown key ignored")
	if r.code != exitcode.Warnings.Int() || r.stdout != "chart.png\n" || notes != 0 || warning < notes {
		t.Fatalf("%+v", r)
	}
	r = serveRecorded(t, "render_warnings").chartshot("csv", "signups.csv", "-o", "strict.png", "--strict")
	if r.code != exitcode.StrictRefusal.Int() || r.stdout != "" || slices.Contains(filesIn(t), "strict.png") {
		t.Fatalf("--strict: %+v, files %q", r, filesIn(t))
	}
}

// A chart the server does not draw fails as render's does, after csv's
// notes, and nothing is written.
func TestCSVDrawingFailsAsRenderDoes(t *testing.T) {
	inTempDir(t, map[string]string{"signups.csv": signupsCSV})
	r := serveRecorded(t, "rate_limited").chartshot("csv", "signups.csv", "-o", "chart.png", "--no-retry")
	if r.code != exitcode.Limit.Int() || r.stdout != "" || !strings.HasPrefix(r.stderr, "chartshot csv: line of") || !strings.Contains(r.stderr, "chartshot csv: ") {
		t.Fatalf("%+v", r)
	}
	if got := filesIn(t); !slices.Equal(got, []string{"signups.csv"}) {
		t.Errorf("the directory holds %q", got)
	}
}

func TestCSVDrawingJSONReportsTheImageAndTheNotes(t *testing.T) {
	inTempDir(t, map[string]string{"signups.csv": signupsCSV})
	r := serveRecorded(t, "render_clean").chartshot("csv", "signups.csv", "-o", "chart.png", "--json")
	o := parseObject(t, "csv --json", r)
	if o.Command != "csv" || o.Exit != 0 || o.Error != nil || len(o.Outputs) != 1 {
		t.Fatalf("%s", r.stdout)
	}
	var out report.Output
	if err := json.Unmarshal(o.Outputs[0], &out); err != nil {
		t.Fatal(err)
	}
	if out.Path != "chart.png" || out.Format != "png" || !strings.Contains(r.stdout, `"notes":["line of free, pro, team by month`) || r.stderr != "" {
		t.Errorf("%s", r.stdout)
	}
}
