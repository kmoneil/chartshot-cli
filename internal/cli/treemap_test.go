package cli

import (
	"strings"
	"testing"
)

// du's output, a header line added: its sizes first, a directory's row
// the total of those under it, . the whole (t291).
const duOutput = "KB\tpath\n" +
	"4\t./cmd/chartshot\n4\t./cmd\n" +
	"2232\t./internal/cli\n388\t./internal/api\n3352\t./internal\n" +
	"120\t./scripts\n0\t./empty\n4000\t.\n"

// --type treemap draws a table of paths and sizes as boxes in boxes: du's
// output, its paths found where -x is not given, as its sizes come
// first. A directory's row is its total, and what of it is not under it,
// its own files, a box of its name inside it; . the whole, its own files
// a box named . among the rest. Each box has its name and size written on
// it where they fit, and one too small for a name over its boxes (cmd) is
// drawn as one.
func TestCSVDrawsPathsAndSizesAsATreemap(t *testing.T) {
	r := csvIn(duOutput, "--type", "treemap", "--unit", "KB")
	o := optionOf(t, r)
	s := path(t, o, "series", 0)
	if jsonOf(path(t, s, "levels", 0, "upperLabel")) != `{"show":false}` || path(t, s, "breadcrumb", "show") != false {
		t.Errorf("the whole has no header band, and no breadcrumb: %s", jsonOf(s))
	}
	names := []string{}
	for _, b := range path(t, s, "data").([]any) {
		names = append(names, path(t, b, "name").(string))
	}
	if strings.Join(names, " ") != "cmd internal scripts ." {
		t.Errorf("the boxes at the top: %v", names)
	}
	if got := jsonOf(path(t, s, "data", 0)); got != `{"label":{"show":false},"name":"cmd","value":4}` {
		t.Errorf("cmd, too small for its name over chartshot, drawn as one box: %s", got)
	}
	internal := path(t, s, "data", 1)
	if got := jsonOf(path(t, internal, "children")); got != `[{"label":{"formatter":"cli\n2,232 KB"},"name":"cli","value":2232},`+
		`{"label":{"formatter":"api\n388 KB"},"name":"api","value":388},{"label":{"formatter":"internal\n732 KB"},"name":"internal","value":732}]` ||
		jsonOf(path(t, internal, "label")) != `{"show":false}` {
		t.Errorf("internal holds cli, api and its own 732 KB: %s", jsonOf(internal))
	}
	if got := path(t, s, "data", 3, "value"); got != 524.0 {
		t.Errorf(". holds what of the whole is under none of the rest, 4000 less 3476: %v", got)
	}
	for _, want := range []string{
		"treemap of KB by path, split at /: 6 boxes in 2 levels, 4,000 KB in all, 8 rows\n",
		"1 row of 0 left out, as a box of nothing\n",
		"a row with paths under it is read as their total, as du's is",
	} {
		if !strings.Contains(r.stderr, want) {
			t.Errorf("stderr wants %q:\n%s", want, r.stderr)
		}
	}
	if desc := path(t, o, "aria", "label", "description").(string); !strings.HasPrefix(desc, "Treemap of KB by path, 6 boxes in 2 levels, 4,000 KB in all. internal: 3,352 KB, 84%. .: 524 KB, 13%.") {
		t.Errorf("the description: %s", desc)
	}

	// --print: a row for each box drawn, its path the names of the boxes
	// it is in.
	r = csvIn(duOutput, "--type", "treemap", "--print")
	for _, want := range []string{"path                 KB\n", "internal/cli       2232\n", "internal/internal   732\n", ".                   524\n"} {
		if !strings.Contains(r.stdout, want) {
			t.Errorf("--print wants %q:\n%s", want, r.stdout)
		}
	}
}

// A table whose row for a path is less than those under it add up to has
// each row its own size, a box of its name beside theirs; a path's rows
// are added up; the paths are -x's, or the first column with a / in it.
func TestCSVTreemapsOwnSizesAndAddsAPathsRows(t *testing.T) {
	spending := "category,amount\nfood/groceries,30\nrent,900\nfood/groceries,20\nfood,10\nfood/eating out,45\n"
	r := csvIn(spending, "--type", "treemap", "-w", "900", "-h", "600")
	o := optionOf(t, r)
	food := path(t, o, "option", "series", 0, "data", 0)
	sizes := []string{}
	for _, b := range path(t, food, "children").([]any) {
		sizes = append(sizes, jsonOf(path(t, b, "name"))+"="+jsonOf(path(t, b, "value")))
	}
	if strings.Join(sizes, " ") != `"groceries"=50 "eating out"=45 "food"=10` {
		t.Errorf("food's boxes: %v", sizes)
	}
	for _, want := range []string{
		"treemap of amount by category, split at /: 4 boxes in 2 levels, 1,005 in all, 5 rows\n",
		"1 row added to an earlier row of the same path (line 4, food/groceries)",
		"a row with paths under it is read as its own size, and they are added to it, since food's (10) is less than they add up to (95)",
	} {
		if !strings.Contains(r.stderr, want) {
			t.Errorf("stderr wants %q:\n%s", want, r.stderr)
		}
	}
	// Paths under one another's parts alone have those left off.
	r = csvIn("path,size\nsrc/a/x,3\nsrc/a/y,2\nsrc/b,4\n", "--type", "treemap")
	if !strings.Contains(r.stderr, "each path is under src, which the boxes leave off") || path(t, optionOf(t, r), "series", 0, "data", 0, "name") != "a" {
		t.Errorf("under src: %+v", r)
	}
}

func TestCSVTreemapMistakes(t *testing.T) {
	for args, want := range map[string]string{
		"--type treemap --split":           "--split is not a treemap's: its boxes are the paths, each as big as its size, inside its parent's",
		"--type treemap --rolling 3":       "--rolling is not a treemap's",
		"--type treemap --sum":             "--count, --sum and --mean put the rows of one name into one, and a treemap adds up the rows of one path itself",
		"--type treemap --max 10":          "--type treemap draws none",
		"--type treemap -y KB,files":       "a treemap draws one column of sizes, and 2 could be it (KB, files): give -y one of them",
		"--type treemap --mark ./internal": "a treemap has no x axis",
	} {
		r := csvIn("KB\tfiles\tpath\n4\t1\t./cmd\n8\t2\t./internal\n", strings.Fields(args)...)
		if r.code != exitUsage || !strings.Contains(r.stderr, want) {
			t.Errorf("%s: %+v\nwant %q", args, r, want)
		}
	}
	if r := csvIn("KB\tpath\n4\t./cmd\n-8\t./internal\n", "--type", "treemap"); r.code != 3 ||
		!strings.Contains(r.stderr, "stdin, line 3: KB is -8, and a box cannot be less than nothing") {
		t.Errorf("a size below nothing: %+v", r)
	}
}

// A box with no room for its name is said, each by name, where a few
// were left unnamed in silence, with the size that names them all; and
// a name too wide for its box on one line is broken at its spaces, where
// it was left off (t360).
func TestCSVTreemapNamesTheBoxesItLeavesUnnamed(t *testing.T) {
	const budget = "path,millions\nSafety/Police,100\nSafety/Fire and Rescue,73\nSafety/Emergency Communications,25\n" +
		"Safety/Court,9\nWorks/Water,62\nWorks/Fleet and Facilities,12\n"
	// Sized, the option is under "option", beside its width and height.
	emergency := func(o map[string]any) any {
		return path(t, o, "option", "series", 0, "data", 0, "children", 2, "label")
	}
	r := csvIn(budget, "--type", "treemap", "-w", "900", "-h", "600")
	if got := jsonOf(emergency(optionOf(t, r))); got != `{"formatter":"Emergency\nCommunications\n25"}` || strings.Contains(r.stderr, "no room") {
		t.Errorf("900x600: %s\n%s", got, r.stderr)
	}
	r = csvIn(budget, "--type", "treemap", "-w", "600", "-h", "400")
	if got := jsonOf(emergency(optionOf(t, r))); got != `{"show":false}` ||
		!strings.Contains(r.stderr, "1 of the 6 boxes has no room for a name, and is drawn with none: Emergency Communications; -w 900 -h 600 names each\n") {
		t.Errorf("600x400: %s\n%s", got, r.stderr)
	}
	// A slide's size is its own: no -w and -h to give.
	r = csvIn(budget, "--type", "treemap", "--slide", "-w", "600", "-h", "400")
	if strings.Contains(r.stderr, "names each") {
		t.Errorf("--slide: %s", r.stderr)
	}
}

// A treemap's sizes, totals and whole are written as a label rounds a
// column: sizes in KB scaled to MB were written 122.94921875 MB, where
// bars of them wrote 122.95 MB (t414).
func TestCSVTreemapRoundsItsSizesAsLabelsDo(t *testing.T) {
	r := csvIn("path\tKB\na\t148300\na/b\t22400\nc\t19700\n", "--type", "treemap", "-x", "path", "-y", "KB", "--scale", "KB=0.0009765625", "--unit", "MB")
	o := optionOf(t, r)
	if got := path(t, o, "aria", "label", "description"); got != "Treemap of KB by path, 3 boxes in 2 levels, 164.06 MB in all. a: 144.82 MB, 88%. c: 19.24 MB, 12%." {
		t.Errorf("the description: %v", got)
	}
	if got := path(t, o, "series", 0, "data", 0, "children", 1, "label", "formatter"); got != "a\n122.95 MB" {
		t.Errorf("a's own: %v", got)
	}
	if !strings.Contains(r.stderr, "3 boxes in 2 levels, 164.06 MB in all") {
		t.Errorf("stderr: %s", r.stderr)
	}
}

// A treemap's boxes at the top are each seen as one, their border, header
// band and the gaps inside them in a shade of their colour, and a header
// says its box's total where it fits beside the name (t419): headers were
// bare text on white, and a box 4 pixels under another's read as its.
func TestCSVTreemapGroupsAreShadedAndHeadedWithTheirTotal(t *testing.T) {
	o := optionOf(t, csvIn(duOutput, "--type", "treemap", "--unit", "KB"))
	if got := jsonOf(path(t, o, "series", 0, "levels", 1)); got != `{"itemStyle":{"borderColorSaturation":0.5,"gapWidth":2}}` {
		t.Errorf("the top's level: %s", got)
	}
	var internal map[string]any
	for _, d := range path(t, o, "series", 0, "data").([]any) {
		if d.(map[string]any)["name"] == "internal" {
			internal = d.(map[string]any)
		}
	}
	if got := jsonOf(internal["upperLabel"]); got != `{"formatter":"internal  3,352 KB"}` {
		t.Errorf("internal's header: %s", got)
	}
	// Too narrow for both, the name alone, as the engine writes it.
	o = chartOf(optionOf(t, csvIn("path\tKB\nlongname/a\t10\nlongname/b\t10\nother\t2000\n", "--type", "treemap", "-w", "300", "-h", "300")))
	for _, d := range path(t, o, "series", 0, "data").([]any) {
		if m := d.(map[string]any); m["name"] == "longname" && m["upperLabel"] != nil {
			t.Errorf("a narrow header: %s", jsonOf(m))
		}
	}
}

// du's own totals are not drawn twice (t551): its row for / is the whole
// and not a box beside /usr, and one of sizes rounded up to a megabyte, a
// little less than what is under it, is their total still. A few small
// sizes of files' own are not taken for totals.
func TestCSVTreemapReadsDusTotals(t *testing.T) {
	for _, c := range []struct{ name, csv, all, note, tops string }{
		{"a root", "size,path\n400,/usr\n300,/opt\n250,/private\n50,/bin\n1000,/\n", "1,000 in all", "is read as their total, as du's is, since", "usr opt private bin"},
		{"a root with some of its own", "size,path\n400,/usr\n100,/usr/lib\n500,/\n", "500 in all", "is read as their total, as du's is, since", "usr /"},
		{"rounded up", "size,path\n40,s/doc\n30,s/man\n12,s/man/man1\n12,s/man/man3\n8,s/man/man5\n25,s/zsh\n6,s/a\n2,s/b\n100,s\n", "100 in all", "s's (100) is less than they add up to (103) by no more than rounding", "doc man zsh a b"},
		{"their own sizes", "size,path\n3,src\n2,src/a\n2,src/b\n", "7 in all", "is read as its own size, and they are added to it", "a b src"},
		{"slashes that are no root", "size,path\n4,/\n2,and\n1,or\n", "7 in all", "", "/ and or"},
	} {
		r := csvIn(c.csv, "--type", "treemap", "-x", "path", "-y", "size")
		var tops []string
		for _, b := range path(t, chartOf(optionOf(t, r)), "series", 0, "data").([]any) {
			tops = append(tops, b.(map[string]any)["name"].(string))
		}
		if got := strings.Join(tops, " "); got != c.tops || !strings.Contains(r.stderr, c.all) || !strings.Contains(r.stderr, c.note) {
			t.Errorf("%s: %s, want %s, %q and %q\n%s", c.name, got, c.tops, c.all, c.note, r.stderr)
		}
	}
	// Drawn as big as its row, which the engine takes over its boxes' sum.
	r := csvIn("size,path\n40,s/doc\n30,s/man\n12,s/man/man1\n12,s/man/man3\n8,s/man/man5\n30,s/zsh\n100,s\n", "--type", "treemap", "-x", "path", "-y", "size")
	for _, b := range path(t, optionOf(t, r), "series", 0, "data").([]any) {
		if b := b.(map[string]any); b["name"] == "man" && (b["value"] != 30.0 || b["children"] == nil) {
			t.Errorf("man is not its row's 30: %s", jsonOf(b))
		}
	}
}
