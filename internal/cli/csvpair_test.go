package cli

import (
	"io"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/kmoneil/chartshot-cli/internal/api/apitest"
)

// csv draws a page's pair, --dark and --html, in the one call (t478), of
// stdin too, by render's own code: it took csv -o x.json and then render.
func TestCSVDrawsAPairForAPage(t *testing.T) {
	inTempDir(t, map[string]string{"dl.csv": "month,n\n2026-01,120\n2026-02,150\n"})
	aCacheOfItsOwn(t)
	var charts []string
	srv := serveExamples(t, func(w http.ResponseWriter, r *http.Request) bool {
		name, ok := map[string]string{"/v1/chart": "render_clean", "/v1/capabilities": "capabilities"}[r.URL.Path]
		if r.URL.Path == "/v1/chart" {
			body, _ := io.ReadAll(r.Body)
			charts = append(charts, string(body))
		}
		if ok {
			apitest.Load(t, name).Write(w)
		}
		return ok
	})
	r := srv.chartshot("csv", "dl.csv", "-o", "img.png", "--dark", "--dark-bg", "#0d1117", "--html", "--src", "docs")
	if r.code != 0 || !strings.HasPrefix(r.stdout, `<picture><source media="(prefers-color-scheme: dark)" srcset="docs/img-dark.png"><img src="docs/img.png" width="`) ||
		!strings.Contains(r.stderr, "chartshot csv: line of n by month") {
		t.Errorf("a pair: %+v", r)
	}
	if len(charts) != 2 || strings.Contains(charts[0], `"theme"`) || !strings.Contains(charts[1], `"theme":"dark"`) || !strings.Contains(charts[1], `"background":"#0d1117"`) {
		t.Errorf("sent %d: %q", len(charts), charts)
	}
	for _, name := range []string{"img.png", "img-dark.png"} {
		if _, err := os.Stat(name); err != nil {
			t.Error(err)
		}
	}
	if r := srv.chartshot("csv", "dl.csv", "-o", "one.png", "--html"); r.code != 0 || !strings.HasPrefix(r.stdout, `<img src="one.png" width="`) {
		t.Errorf("a tag alone: %+v", r)
	}
	for args, want := range map[string]string{
		"-o x.json --dark":             "--dark is of a drawing, and csv writes the option here",
		"-o x.png --dark --theme dark": "leave out --theme",
		"-o x.png --dark-bg red":       "give --dark with it",
		"-o x.png --src a":             "give --html with it",
		"-o x.txt --dark":              "--dark, --narrow and --html are of images, and text is drawn here",
		"--txt --html":                 "`-o -` writes the image to stdout: name a file",
	} {
		if r := srv.chartshot(append([]string{"csv", "dl.csv"}, strings.Fields(args)...)...); r.code != exitUsage || !strings.Contains(r.stderr, want) {
			t.Errorf("%s: %+v", args, r)
		}
	}
}
