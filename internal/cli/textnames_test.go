package cli

import (
	"encoding/json"
	"strings"
	"testing"
)

// eightServices is eight names, the widest of nine letters, and their bars.
const eightServices = "service,requests\nbilling,120\ncatalog,340\ninventory,90\nledger,75\nmailer,20\npayments,310\nprofile,45\nreports,60\n"

// sentAsText is the option csv sent to be drawn as text, and its answer.
func sentAsText(t *testing.T, args ...string) (map[string]any, result) {
	t.Helper()
	inTempDir(t, map[string]string{"s.csv": eightServices})
	srv := serveRecorded(t, "render_txt")
	r := srv.chartshot(append([]string{"csv", "s.csv"}, args...)...)
	for _, sent := range srv.requests() {
		if sent.path == "/v1/chart" {
			var body struct{ Option map[string]any }
			if err := json.Unmarshal([]byte(sent.body), &body); err != nil {
				t.Fatal(err)
			}
			return body.Option, r
		}
	}
	t.Fatalf("%q: no chart sent: %+v", args, r)
	return nil, r
}

// Text prints level words alone, so names along x are not turned in it as
// they are in a picture, which left them all out (t505): each is printed
// where the columns hold it, and where they do not, bars csv chose itself
// lie flat, and others are said to have no room.
func TestCSVKeepsNamesLevelInText(t *testing.T) {
	kindOf := func(o map[string]any) any { return path(t, o, "series", 0, "type") }
	label := func(o map[string]any) string {
		x, _ := o["xAxis"].(map[string]any)
		return jsonOf(x["axisLabel"])
	}
	for _, c := range []struct {
		args        string
		label, note string
		flat        bool
	}{
		{"--txt", "null", "", true},
		{"--ansi", "null", "", true},
		{"-o s.txt", "null", "", true},
		{"--txt --cols 100", `{"interval":0}`, "", false},
		{"--txt --type bar", "null", "the 8 names along x have no room each in 80 columns of text, and the server leaves some out: --type bar-horizontal prints each, or --cols 92 has room for them", false},
		{"--txt --type bar --cols 92", `{"interval":0}`, "", false},
		{"--txt --type bar --cols 91", "null", "have no room each in 91 columns", false},
		{"--txt --type line", "null", "leaves some out: --cols 92 has room for them", false},
	} {
		o, r := sentAsText(t, strings.Fields(c.args)...)
		y, _ := o["yAxis"].(map[string]any)
		if got := y["type"] == "category"; got != c.flat {
			t.Errorf("%s: bars lie flat: %v (%v)", c.args, got, kindOf(o))
		}
		if got := label(o); !c.flat && got != c.label {
			t.Errorf("%s: axisLabel %s, want %s", c.args, got, c.label)
		}
		if c.note != "" && !strings.Contains(r.stderr, c.note) || c.note == "" && strings.Contains(r.stderr, "names along x") {
			t.Errorf("%s: %s", c.args, r.stderr)
		}
	}
	// A picture's are turned as they were, and its bars stand.
	o := chartOf(optionOf(t, csvIn(eightServices, "-w", "300")))
	if got := jsonOf(path(t, o, "xAxis", "axisLabel")); !strings.Contains(got, `"rotate":`) {
		t.Errorf("a picture: %s", got)
	}
}
