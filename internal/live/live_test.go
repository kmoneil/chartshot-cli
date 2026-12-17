//go:build live

package live

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/kmoneil/chartshot-cli/internal/api"
	"github.com/kmoneil/chartshot-cli/internal/api/apitest"
	"github.com/kmoneil/chartshot-cli/internal/examples"
)

// EnvRecorded names the directory of a fresh set of recordings, written
// by scripts/record.sh with CHARTSHOT_RECORD_OUT. make live sets both.
const EnvRecorded = "CHARTSHOT_RECORDED"

// pace is the time between validates: under the 30 a minute an address
// may make without an account.
const pace = 2100 * time.Millisecond

func client(t *testing.T) *api.Client {
	t.Helper()
	base, err := api.ResolveBaseURL(os.Getenv(api.EnvBaseURL))
	if err != nil {
		t.Fatal(err)
	}
	return api.New(base, api.UserAgent("live-test"))
}

// Each recording the tests answer with, recorded again just now, has the
// shape it had: the same status and headers, the same fields with the
// same kinds of value, the same problem code, and an image of the same
// format. Values are not compared: a request id, a wait, or a
// renderer's pixel may change and the client read them the same.
func TestTheRecordingsStillHold(t *testing.T) {
	fresh := os.Getenv(EnvRecorded)
	if fresh == "" {
		t.Skip("set " + EnvRecorded + " to a directory scripts/record.sh wrote: make live does")
	}
	files, err := filepath.Glob(filepath.Join(apitest.Dir(t), "*.http"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no recordings: %v", err)
	}
	for _, file := range files {
		name := strings.TrimSuffix(filepath.Base(file), ".http")
		if strings.HasSuffix(name, ".byhand") {
			continue
		}
		t.Run(name, func(t *testing.T) {
			was := apitest.Load(t, name)
			now := apitest.LoadFrom(t, fresh, name)
			if now.Status != was.Status {
				t.Errorf("status %d, was %d", now.Status, was.Status)
			}
			for _, h := range []string{"Content-Type", "Cache-Control"} {
				if now.Header.Get(h) != was.Header.Get(h) {
					t.Errorf("%s %q, was %q", h, now.Header.Get(h), was.Header.Get(h))
				}
			}
			if (now.Header.Get("Retry-After") == "") != (was.Header.Get("Retry-After") == "") {
				t.Errorf("Retry-After %q, was %q", now.Header.Get("Retry-After"), was.Header.Get("Retry-After"))
			}
			sameShape(t, was.Body, now.Body)
		})
	}
}

// sameShape compares two JSON bodies by their shape, a problem's code,
// and an image's format.
func sameShape(t *testing.T, was, now []byte) {
	t.Helper()
	var a, b any
	if err := json.Unmarshal(was, &a); err != nil {
		t.Fatalf("the recording is not JSON: %v", err)
	}
	if err := json.Unmarshal(now, &b); err != nil {
		t.Fatalf("the answer is not JSON: %v: %.200s", err, now)
	}
	sa, sb := map[string]string{}, map[string]string{}
	shape(a, "", sa)
	shape(b, "", sb)
	// A field gone, or of another kind, may be one the client reads: a
	// failure. A new one is not: the client ignores a field it does not
	// know, as RFC 9457 asks of a problem document's, so it is logged for
	// make record to pick up. The dev build adds "error", the server's
	// own name for the error, to every problem document, and that is one.
	var diffs, added []string
	for path, kind := range sa {
		switch other, ok := sb[path]; {
		case !ok:
			diffs = append(diffs, path+": gone (was "+kind+")")
		case other != kind:
			diffs = append(diffs, path+": "+other+", was "+kind)
		}
	}
	for path, kind := range sb {
		if _, ok := sa[path]; !ok {
			added = append(added, path+": new ("+kind+")")
		}
	}
	sort.Strings(diffs)
	sort.Strings(added)
	for _, d := range diffs {
		t.Error(d)
	}
	for _, a := range added {
		t.Log(a)
	}
	oa, _ := a.(map[string]any)
	ob, _ := b.(map[string]any)
	if code, ok := oa["code"]; ok && ob["code"] != code {
		t.Errorf("code %v, was %v", ob["code"], code)
	}
	if mime, ok := oa["mimeType"].(string); ok {
		if ob["mimeType"] != mime {
			t.Errorf("mimeType %v, was %s", ob["mimeType"], mime)
		}
		image, _ := ob["image"].(string)
		data, err := base64.StdEncoding.DecodeString(image)
		switch {
		case err != nil:
			t.Errorf("image is not base64: %v", err)
		case mime == "image/png" && !bytes.HasPrefix(data, []byte("\x89PNG\r\n\x1a\n")):
			t.Errorf("image is not a PNG: %.16q", data)
		case mime == "image/svg+xml" && !bytes.Contains(data[:min(len(data), 200)], []byte("<svg")):
			t.Errorf("image is not an SVG: %.60q", data)
		}
	}
}

// shape records the kind of every value under path: "object", "array",
// "string", "number", "bool" or "null". An array's elements are all at
// path[], so a list of two warnings has the shape of a list of one.
func shape(v any, path string, out map[string]string) {
	switch v := v.(type) {
	case map[string]any:
		out[path] = "object"
		for k, x := range v {
			shape(x, path+"."+k, out)
		}
	case []any:
		out[path] = "array"
		for _, x := range v {
			shape(x, path+"[]", out)
		}
	case string:
		out[path] = "string"
	case float64:
		out[path] = "number"
	case bool:
		out[path] = "bool"
	case nil:
		out[path] = "null"
	}
}

// The client reads what the server says it can do, and may keep it.
func TestTheClientReadsTheCapabilities(t *testing.T) {
	raw, age, err := client(t).Capabilities(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	var c map[string]json.RawMessage
	if err := json.Unmarshal(raw, &c); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"renderer", "formats", "themes", "series", "optionKeys", "unsupported", "defaults", "plans"} {
		if _, ok := c[k]; !ok {
			t.Errorf("no %s", k)
		}
	}
	if age <= 0 {
		t.Errorf("the server says not to keep it (max-age %s)", age)
	}
}

// A \n in a label's text breaks the line: an axis's label, a bar's and a
// pie's. The guide said it drew as a space, which held until the renderer
// broke the line, and then misled (t51); it says nothing of it now, and
// this says when that is wrong. In an SVG each line is a text of its own,
// on its own baseline, which a slide importer and Preview draw (t386): it
// was a tspan, which they run into the line before. One render.
func TestANewlineInALabelBreaksTheLine(t *testing.T) {
	option := []byte(`{"grid": {"left": 40, "right": "55%"},
		"xAxis": {"type": "category", "data": ["one\nline two", "b"]}, "yAxis": {"type": "value"},
		"series": [{"type": "bar", "data": [{"value": 3, "label": {"show": true, "formatter": "top\nbottom"}}, 2]},
			{"type": "pie", "center": ["75%", "50%"], "radius": "35%", "data": [{"name": "first\nsecond", "value": 3}, {"name": "x", "value": 2}]}]}`)
	w, h := 600, 300
	a, err := client(t).Render(t.Context(), api.Request{Option: option, Width: &w, Height: &h, Format: "svg"})
	if err != nil {
		t.Fatal(err)
	}
	for _, lines := range [][2]string{{"one", "line two"}, {"top", "bottom"}, {"first", "second"}} {
		broken := regexp.MustCompile(">" + lines[0] + `</text>\s*<text [^>]*>` + lines[1] + "</text>")
		if !broken.Match(a.Image) {
			t.Errorf("%q and %q are not two lines, each a text, in the SVG", lines[0], lines[1])
		}
	}
}

// Every built-in diagram still validates with nothing to say, as its
// chart examples do below. Validates count toward the minute only.
func TestEveryDiagramExampleValidatesWithNothingToWarnAbout(t *testing.T) {
	c := client(t)
	diagrams := examples.Builtin().Diagrams()
	if len(diagrams) == 0 {
		t.Fatal("no diagrams built in")
	}
	for _, e := range diagrams {
		time.Sleep(pace)
		v, err := c.ValidateDiagram(t.Context(), api.DiagramRequest{Source: examples.Option(e)})
		switch {
		case err != nil:
			t.Errorf("%s: %v", e.Slug, err)
		case !v.OK || len(v.Warnings) > 0:
			t.Errorf("%s: ok %t, %d warnings: %+v", e.Slug, v.OK, len(v.Warnings), v.Warnings)
		}
	}
}

// Every built-in example still validates, at its own size, with nothing
// to warn about: what `chartshot examples` promises. Validates count
// toward the minute's limit only, and are paced under it.
func TestEveryExampleValidatesWithNothingToWarnAbout(t *testing.T) {
	c := client(t)
	for i, e := range examples.All() {
		if i > 0 {
			time.Sleep(pace)
		}
		w, h := e.Width, e.Height
		v, err := c.Validate(t.Context(), api.Request{Option: examples.Option(e), Width: &w, Height: &h})
		switch {
		case err != nil:
			t.Errorf("%s: %v", e.Slug, err)
		case !v.OK || len(v.Warnings) > 0:
			t.Errorf("%s: ok %t, %d warnings: %+v", e.Slug, v.OK, len(v.Warnings), v.Warnings)
		}
	}
}
