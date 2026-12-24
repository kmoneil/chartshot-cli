package cli

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/kmoneil/chartshot-cli/internal/api/apitest"
)

// serveScaled is a server that draws a diagram of one step, named for
// its own width (a1200), at the width asked, and puts into drawn what
// each image but an SVG was asked for at. Its caller has one job, or
// reads no drawn.
func serveScaled(t *testing.T, drawn map[string]string) *recorded {
	t.Helper()
	var mu sync.Mutex
	return serveExamples(t, func(w http.ResponseWriter, r *http.Request) bool {
		if r.URL.Path == "/v1/capabilities" {
			apitest.Load(t, "capabilities").Write(w)
			return true
		}
		if r.URL.Path != "/v1/diagram" {
			return false
		}
		var q struct {
			Source, Format  string
			Width, MaxWidth int
			Wrap            bool
		}
		if err := json.NewDecoder(r.Body).Decode(&q); err != nil {
			t.Error(err)
		}
		var own float64
		if _, err := fmt.Sscanf(q.Source, "flowchart LR\n a%f", &own); err != nil {
			w.Header().Set("Content-Type", "application/problem+json")
			w.WriteHeader(http.StatusUnprocessableEntity)
			_, _ = w.Write([]byte(`{"type":"about:blank","title":"The diagram has an error in it","status":422,"code":"invalid_diagram"}`))
			return true
		}
		if own == 2000 && q.Wrap {
			own = 500
		}
		width := own
		if q.MaxWidth > 0 {
			width = min(own, float64(q.MaxWidth))
		}
		if q.Width > 0 {
			width = float64(q.Width)
		}
		if q.Format == "svg" {
			image := fmt.Sprintf(`<svg xmlns="x" viewBox="-35.5 0 %g 90" width="%g" height="40">`, own, width)
			_ = json.NewEncoder(w).Encode(map[string]any{"image": []byte(image), "mimeType": "image/svg+xml"})
			return true
		}
		mu.Lock()
		defer mu.Unlock()
		drawn[strings.Fields(q.Source)[2]] = fmt.Sprintf("w %d max %d", q.Width, q.MaxWidth)
		_ = json.NewEncoder(w).Encode(map[string]any{"image": []byte("png"), "mimeType": "image/png"})
		return true
	})
}

// --same-text draws a page's diagrams at one scale (t476), the one the
// widest takes to fit --max-width: each is measured as an SVG first, and
// those --max-width alone would draw larger are asked for at a width.
func TestSameTextDrawsDiagramsAtOneScale(t *testing.T) {
	inTempDir(t, map[string]string{"wide.mmd": "flowchart LR\n a2000", "mid.mmd": "flowchart LR\n a1200", "small.mmd": "flowchart LR\n a300", "bad.mmd": "flowchart LR\n broken"})
	aCacheOfItsOwn(t)
	drawn := map[string]string{}
	srv := serveScaled(t, drawn)
	for _, c := range []struct{ args, want, said string }{
		{"wide.mmd mid.mmd small.mmd --max-width 500", "map[a1200:w 300 max 0 a2000:w 0 max 500 a300:w 75 max 0]",
			"every diagram is drawn at 25% of its own size, the scale wide.mmd takes to fit in 500 pixels; the rest alone would be at 42%: wrap that one (--wrap, for a long chain), turn it (TB for LR) or split it"},
		{"wide.mmd mid.mmd small.mmd --max-width 600 --wrap", "map[a1200:w 0 max 600 a2000:w 250 max 0 a300:w 150 max 0]",
			"drawn at 50% of its own size, the scale mid.mmd takes to fit in 600 pixels; the rest alone would be at 100%: turn that one (TB for LR) or split it"},
		{"mid.mmd small.mmd --max-width 1500", "map[a1200:w 0 max 1500 a300:w 0 max 1500]", "every diagram fits in 1500 pixels at its own size"},
		{"bad.mmd mid.mmd small.mmd --max-width 600", "map[a1200:w 0 max 600 a300:w 150 max 0]", "; not bad.mmd, which could not be measured"},
		// --narrow's drawing is at its own width, and sends no maxWidth.
		{"mid.mmd small.mmd --max-width 600 --narrow 200", "map[a1200:w 200 max 0 a300:w 200 max 0]", "at 50% of its own size"},
	} {
		clear(drawn)
		r := srv.chartshot(append([]string{"render", "-d", "out", "--same-text"}, strings.Fields(c.args)...)...)
		if got := fmt.Sprint(drawn); got != c.want || !strings.Contains(r.stderr, "chartshot render: --same-text: ") || !strings.Contains(r.stderr, c.said) {
			t.Errorf("%s: %s, want %s\n%s", c.args, got, c.want, r.stderr)
		}
	}
	before := len(srv.requests())
	for args, want := range map[string]string{
		"wide.mmd mid.mmd -d out":  "give --max-width PIXELS with it",
		"wide.mmd --max-width 500": "one is drawn: give every FILE of the page in one call",
	} {
		if r := srv.chartshot(append([]string{"render", "--same-text"}, strings.Fields(args)...)...); r.code != exitUsage || !strings.Contains(r.stderr, want) {
			t.Errorf("%s: %+v", args, r)
		}
	}
	if n := len(srv.requests()); n != before {
		t.Errorf("%d sent for refusals", n-before)
	}
}
