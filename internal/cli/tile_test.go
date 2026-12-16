package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A number tile is one column's one number, as the number-tile example
// draws one: the number alone, centred, the foot clear for the mark; its
// file carries the size it is laid out for (t149: otherwise a column is
// summed in a script and the tile's JSON written by hand).
func TestCSVDrawsANumberTile(t *testing.T) {
	r := csvIn(signupsCSV, "--type", "number", "-y", "free")
	body := optionOf(t, r)
	if body["width"] != 200.0 || body["height"] != 60.0 || len(body) != 3 {
		t.Errorf("the file: %s", r.stdout)
	}
	if got := jsonOf(chartOf(body)); got != `{"aria":{"enabled":true,"label":{"description":"free: 4,055, the sum of its 3 rows"}},"title":{"left":"center","text":"4,055","textStyle":{"fontSize":30},"top":6}}` {
		t.Errorf("the option: %s", got)
	}
	if !strings.HasPrefix(r.stderr, "chartshot csv: number of free, the sum of its 3 rows: free 4,055\n") ||
		!strings.Contains(r.stderr, "laid out for 200 by 60, which the file carries") {
		t.Errorf("stderr %q", r.stderr)
	}
	text := func(r result) string { return path(t, chartOf(optionOf(t, r)), "title", "text").(string) }
	for name, c := range map[string]struct {
		csv  string
		args []string
		want string
	}{
		"the mean, a place more":       {signupsCSV, []string{"-y", "pro", "--mean"}, "206"},
		"the mean of decimals":         {"x,n\na,1.5\nb,2\n", []string{"--mean"}, "1.75"},
		"a mean under one":             {"x,n\na,0.01\nb,0.04\nc,0.04\n", []string{"--mean"}, "0.03"},
		"the newest":                   {signupsCSV, []string{"-y", "team", "--last"}, "31"},
		"the newest, by date":          {"d,n\n2026-01-06,5\n2026-01-05,9\n2026-01-04,\n", []string{"--last"}, "5"},
		"the newest number, past gaps": {"d,n\n2026-01-05,9\n2026-01-06,\n", []string{"--last"}, "9"},
		"the file's unit":              {"d,r\n2026-01-05,$1200\n2026-01-06,$1446\n", nil, "$2,646"},
		"short past a million":         {"d,r\n2026-01-05,$1200000\n2026-01-06,$1446517\n", nil, "$2.6M"},
		"--full, whole":                {"d,r\n2026-01-05,$1200000\n2026-01-06,$1446517\n", []string{"--full"}, "$2,646,517"},
		"a decimal comma":              {"d;r\n2026-01-05;1200000\n2026-01-06;1446517\n", nil, "2,6M"},
		// Three figures, a decimal under a hundred and its 0 kept (t180):
		// 26M dropped 465,170, and 3M 36,300.
		"past ten million":          {"d,r\n2026-01-05,26465170\n", nil, "26.5M"},
		"its 0 kept":                {"d,r\n2026-01-05,3036300\n", nil, "3.0M"},
		"past a hundred million":    {"d,r\n2026-01-05,132325850\n", nil, "132M"},
		"a thousand million is a B": {"d,r\n2026-01-05,999960000\n", nil, "1.0B"},
		"one tile under a million":  {"d,r\n2026-01-05,886165\n", nil, "886,165"},
	} {
		if got := text(csvIn(c.csv, append([]string{"--type", "number"}, c.args...)...)); got != c.want {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
	// A number too long for the tile is drawn smaller; -w or -h gives
	// another size, and the number goes with the height.
	if o := chartOf(optionOf(t, csvIn("d,r\n2026-01-05,123456789012\n", "--type", "number", "--full"))); path(t, o, "title", "textStyle", "fontSize") != 24.0 {
		t.Errorf("a long number: %s", jsonOf(o))
	}
	if o := chartOf(optionOf(t, csvIn(signupsCSV, "--type", "number", "-y", "free", "-w", "320", "-h", "100"))); jsonOf(path(t, o, "title")) != `{"left":"center","text":"4,055","textStyle":{"fontSize":60},"top":12}` {
		t.Errorf("320 by 100: %s", jsonOf(o))
	}
	r = csvIn("d,r\n2026-01-05,$1200000\n2026-01-06,$1446517\n", "--type", "number")
	if !strings.Contains(r.stderr, "chartshot csv: written short past a million, $2.6M of $2,646,517: --full writes it whole\n") {
		t.Errorf("short: stderr %q", r.stderr)
	}
	if r := csvIn(signupsCSV, "--type", "number", "-y", "team", "--last"); !strings.HasPrefix(r.stderr, "chartshot csv: number of team, the newest number of its 3 rows: team 31 at Mar\n") {
		t.Errorf("--last: stderr %q", r.stderr)
	}
}

// -d writes a tile for each column, each named as its column and
// -number, so that a column's sparkline and its tile share a directory.
func TestCSVWritesANumberTileAColumn(t *testing.T) {
	inTempDir(t, map[string]string{"signups.csv": signupsCSV})
	if r := runCSV("signups.csv", "--type", "sparkline", "-d", "tiles"); r.code != exitOK {
		t.Fatalf("sparklines: exit %d, %q", r.code, r.stderr)
	}
	r := runCSV("signups.csv", "--type", "number", "-d", "tiles")
	want := []string{filepath.Join("tiles", "free-number.json"), filepath.Join("tiles", "pro-number.json"), filepath.Join("tiles", "team-number.json")}
	if r.code != exitOK || r.stdout != strings.Join(want, "\n")+"\n" ||
		!strings.HasPrefix(r.stderr, "chartshot csv: number of free, pro, team, the sum of each column's 3 rows: free 4,055, pro 618, team 78\n") {
		t.Fatalf("exit %d, stdout %q, stderr %q", r.code, r.stdout, r.stderr)
	}
	if got := path(t, chartOf(fileJSON(t, want[1])), "title", "text"); got != "618" {
		t.Errorf("pro: %v", got)
	}
	if _, err := os.Stat(filepath.Join("tiles", "pro.json")); err != nil {
		t.Errorf("the sparkline beside it: %v", err)
	}
}

// A sparkline is 240 wide and a tile 200, so a page that stacks a set
// of both in one column was ragged (t322): -w given to each call is the
// width every file of both sets carries, and help's tiles part says so.
func TestCSVSparklinesAndTilesOfASetAtOneWidth(t *testing.T) {
	inTempDir(t, map[string]string{"signups.csv": signupsCSV})
	widths := map[string]float64{}
	for _, kind := range []string{"sparkline", "number"} {
		if r := runCSV("signups.csv", "--type", kind, "-d", "tiles", "-w", "240"); r.code != exitOK {
			t.Fatalf("%s: exit %d, %q", kind, r.code, r.stderr)
		}
	}
	for _, name := range []string{"free", "pro", "team", "free-number", "pro-number", "team-number"} {
		widths[name], _ = fileJSON(t, filepath.Join("tiles", name+".json"))["width"].(float64)
	}
	for name, w := range widths {
		if w != 240 {
			t.Errorf("%s is %v wide: %v", name, w, widths)
		}
	}
	if r := chartshot("help", "csv", "tiles"); !strings.Contains(r.stdout, "A column of both lines up at one width: give each\ncall the same -w (-w 240)") {
		t.Errorf("help csv tiles:\n%s", r.stdout)
	}
}

// A set of tiles is written in one style: with one past a million, those
// past a hundred thousand are short too, 886K beside 13.2M, where they
// were whole beside it (t180). A smaller one stays whole.
func TestCSVNumberTilesOfASetAreWrittenAlike(t *testing.T) {
	inTempDir(t, map[string]string{"ops.csv": "d,requests,users,p95_ms\n2026-01-05,13232585,886165,4512\n"})
	r := runCSV("ops.csv", "--type", "number", "-d", "tiles")
	if r.code != exitOK {
		t.Fatalf("%+v", r)
	}
	for name, want := range map[string]string{"requests": "13.2M", "users": "886K", "p95_ms": "4,512"} {
		if got := path(t, chartOf(fileJSON(t, filepath.Join("tiles", name+"-number.json"))), "title", "text"); got != want {
			t.Errorf("%s: %v, want %s", name, got, want)
		}
	}
	if !strings.Contains(r.stderr, "chartshot csv: written short past a million, and past a hundred thousand beside them, one style for the set, 13.2M of 13,232,585, 886K of 886,165: --full writes them whole\n") {
		t.Errorf("stderr %q", r.stderr)
	}
	// With none past a million, each is whole, as alone.
	if r := runCSV("ops.csv", "--type", "number", "-d", "few", "-y", "users,p95_ms"); r.code != exitOK || strings.Contains(r.stderr, "written short") ||
		path(t, chartOf(fileJSON(t, filepath.Join("few", "users-number.json"))), "title", "text") != "886,165" {
		t.Errorf("none past a million: %+v", r)
	}
}

func TestCSVNumberTileMistakes(t *testing.T) {
	inTempDir(t, map[string]string{"signups.csv": signupsCSV})
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"--type", "number"}, "a number tile is of one column, and 3 are to be drawn (free, pro, team): -d DIR writes one for each into DIR, or give -y one of them"},
		{[]string{"--type", "number", "-y", "pro", "--title", "Pro"}, "--title is not a number tile's: it is one number of a whole column"},
		{[]string{"--type", "number", "-y", "pro", "--every", "month"}, "--every is not a number tile's"},
		{[]string{"--type", "number", "--ratio", "pro/free"}, "--ratio is not a number tile's"},
		{[]string{"--type", "number", "-y", "pro", "--last", "--mean"}, "--last writes each column's newest number, and --mean and --sum are of all its rows: give one"},
		{[]string{"--type", "number", "-y", "pro", "--mark", "Feb=launch"}, "--mark draws on an x axis, and a number tile is one number"},
		{[]string{"--type", "number", "-y", "pro", "--target", "200"}, "--target and --limit draw bars against a line"},
		{[]string{"-y", "pro", "--last"}, "--last writes a number tile of each column's newest number, and --type is not number"},
		{[]string{"-y", "pro", "--full"}, "--full writes a number tile's number whole, and --type is not number"},
	} {
		r := runCSV(append([]string{"signups.csv"}, c.args...)...)
		if r.code != exitUsage || r.stdout != "" || !strings.Contains(r.stderr, c.want) {
			t.Errorf("%q: exit %d, stdout %q, stderr %q; want exit %d and %q", c.args, r.code, r.stdout, r.stderr, exitUsage, c.want)
		}
	}
}
