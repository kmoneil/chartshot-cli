package cli

import (
	"fmt"
	"strings"
	"testing"
)

// imports is a repository's packages and what each imports, store and
// cache importing each other.
const imports = "package,imports\ncli,api\ncli,report\ncli,cred\napi,report\ncred,report\nmcp,cli\nmcp,api\nreport,exitcode\ncli,exitcode\nstore,cache\ncache,store\ncache,report\nlive,cli\n"

// --type dependencies draws an edge list as a square matrix, the names
// each after what they depend on, so every cell but a cycle's lies left
// of the diagonal; a cycle's cells are red and named (t373). An import
// list was drawn by way of a heatmap of each side's own names, nothing
// marking a cycle.
func TestCSVDrawsDependenciesAsAMatrix(t *testing.T) {
	r := csvIn(imports, "--type", "dependencies")
	o := chartOf(optionOf(t, r))
	if got := jsonOf(path(t, o, "yAxis", "data")); got != `["exitcode","report","api","cred","cli","mcp","store","cache","live"]` {
		t.Errorf("order: %s", got)
	}
	if jsonOf(path(t, o, "xAxis", "data")) != jsonOf(path(t, o, "yAxis", "data")) {
		t.Error("the columns are not the rows' names in their order")
	}
	plain := path(t, o, "series", 1, "data").([]any)
	for _, c := range plain {
		v := path(t, c, "value").([]any)
		if v[0].(float64) >= v[1].(float64) {
			t.Errorf("a cell on or over the diagonal outside a cycle: %v", v)
		}
	}
	if len(plain) != 11 || jsonOf(path(t, o, "series", 2, "data")) != `[{"value":[7,6,1]},{"value":[6,7,1]}]` ||
		jsonOf(path(t, o, "series", 2, "itemStyle", "color")) != `"#d8312e"` {
		t.Errorf("cells: %d plain, cycle's %s", len(plain), jsonOf(path(t, o, "series", 2)))
	}
	for _, want := range []string{
		"dependencies of package on imports, each row an edge from its package to the imports it depends on: 9 names, 13 edges, 13 rows",
		"1 cycle, its cells red: store → cache → store\n",
	} {
		if !strings.Contains(r.stderr, want) {
			t.Errorf("no %q in\n%s", want, r.stderr)
		}
	}
	// None, said; a name on itself, and three each reached from each by
	// the cycle said passing through two of them.
	r = csvIn("a,b\nx,y\ny,z\n", "--type", "dependencies")
	if !strings.Contains(r.stderr, "no cycles: each name is after all it depends on, and each cell lies under the diagonal\n") {
		t.Errorf("none:\n%s", r.stderr)
	}
	r = csvIn("a,b\nx,x\np,q\nq,p\nq,s\ns,q\n", "--type", "dependencies")
	if !strings.Contains(r.stderr, "2 cycles, their cells red: x → x; p → q → p (p, q and s, each reached from each)\n") {
		t.Errorf("two cycles:\n%s", r.stderr)
	}
	// -y's numbers, summed where two rows are one edge, written in the
	// cells.
	r = csvIn("from,to,calls\na,b,3\na,b,4\nb,c,1\n", "--type", "dependencies", "-y", "calls")
	o = chartOf(optionOf(t, r))
	if got := jsonOf(path(t, o, "series", 1, "data", 0)); got != `{"label":{"formatter":"7","show":true},"value":[1,2,7]}` {
		t.Errorf("a→b: %s", got)
	}
	if !strings.Contains(r.stderr, "1 row between two names already met added into their cell: each cell's number their sum\n") {
		t.Errorf("joined:\n%s", r.stderr)
	}
	// --print prints the matrix, in its order.
	r = csvIn(imports, "--type", "dependencies", "--print")
	lines := strings.Split(r.stdout, "\n")
	if len(lines) < 3 || !strings.HasPrefix(lines[0], "package   exitcode  report") || !strings.HasPrefix(lines[2], "report           1") {
		t.Errorf("--print:\n%s", r.stdout)
	}
}

// What is wrong with a dependency matrix's options is said with what to
// give.
func TestCSVDependenciesMistakes(t *testing.T) {
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"--split"}, "--split is not a dependency matrix's: its rows and its columns are the names, each after what it depends on"},
		{[]string{"--count"}, "--count, --sum and --mean put rows into one, and a dependency matrix adds up the rows between two names itself"},
		{[]string{"--to", "package"}, "--to names package, which is what depends (-x)"},
		{[]string{"--since", "2026"}, "--since 2026 draws the rows within dates, and --type dependencies's rows are not along dates"},
	} {
		if r := csvIn(imports, append([]string{"--type", "dependencies"}, c.args...)...); r.code == 0 || !strings.Contains(r.stderr, c.want) {
			t.Errorf("%v: exit %d\n%s", c.args, r.code, r.stderr)
		}
	}
}

// Many names are laid out wider where -w gives no width, each name with
// room; where -w and -h leave rows narrower than a name's line, one name
// in two or more is written, in small type; where the matrix runs past
// the page's foot its legend is left out; and --slide keeps the layout,
// which forSlide's 16-point labels would put each over the next.
func TestCSVDependenciesMakeRoomForTheirNames(t *testing.T) {
	var b strings.Builder
	b.WriteString("package,imports\n")
	for i := 1; i < 42; i++ {
		fmt.Fprintf(&b, "service-%02d,service-%02d\n", i, i-1)
	}
	r := csvIn(b.String(), "--type", "dependencies")
	o := optionOf(t, r)
	if jsonOf(path(t, o, "width")) != "750" || !strings.Contains(r.stderr, "42 names: laid out 750 wide, which the file carries, for room for each name") {
		t.Errorf("laid out:\n%s", r.stderr)
	}
	r = csvIn(b.String(), "--type", "dependencies", "-w", "1000", "-h", "500")
	o = chartOf(optionOf(t, r))
	if jsonOf(path(t, o, "yAxis", "axisLabel")) != `{"fontSize":7,"interval":1}` ||
		!strings.Contains(r.stderr, "42 names leave each cell 8 pixels at 1000 by 500, one name in 2 written, in small type: csv -w 1000 -h 800 gives each room") {
		t.Errorf("thinned: %s\n%s", jsonOf(path(t, o, "yAxis", "axisLabel")), r.stderr)
	}
	r = csvIn(b.String(), "--type", "dependencies", "-w", "400", "-h", "300")
	if o = chartOf(optionOf(t, r)); o["legend"] != nil || !strings.Contains(r.stderr, "and the matrix runs past the page, its legend left out: csv -w 400 -h 350 draws it whole") {
		t.Errorf("past the foot:\n%s", r.stderr)
	}
	r = csvIn(b.String(), "--type", "dependencies", "--slide")
	o = chartOf(optionOf(t, r))
	if got := jsonOf(path(t, o, "xAxis", "axisLabel", "fontSize")); got == "16" {
		t.Errorf("--slide's labels are 16, over each other:\n%s", r.stderr)
	}
}

// A dependency matrix's legend says what its cells are in words of the
// chart, an edge, one in a cycle and the grey diagonal, each name on
// itself (t428): it named them by the file's headers, 'module →
// depends_on, in a cycle', and the diagonal not at all.
func TestCSVDependencyLegendSaysWhatEachCellIs(t *testing.T) {
	o := chartOf(optionOf(t, csvIn("module,depends_on\na,b\nb,c\nc,a\nd,a\n", "--type", "dependencies")))
	if got := jsonOf(path(t, o, "legend", "data")); got != `["depends on","depends on, in a cycle","itself"]` {
		t.Errorf("legend: %s", got)
	}
	if got := path(t, o, "series", 0, "name"); got != "itself" {
		t.Errorf("the diagonal's name: %v", got)
	}
	if r := csvIn("module,depends_on\na,b\nb,c\n", "--type", "dependencies", "--print"); strings.Contains(r.stdout, "itself") {
		t.Errorf("--print lists the diagonal: %s", r.stdout)
	}
}

// Edges written a -> b, a line each and no header, are read as they are
// meant (t485): divided by spaces, the first was the header, and -> the
// name every other depended on.
func TestCSVReadsEdgesWrittenWithAnArrow(t *testing.T) {
	const comma = "from,to\n@acme/api,@acme/auth\n@acme/web app,@acme/api\ncli,@acme/api\n"
	want := path(t, optionOf(t, csvIn(comma, "--type", "dependencies")), "series")
	for _, sign := range []string{"->", "-->", "=>", "→", "  ->  ", ""} {
		between := " " + sign + " "
		if sign == "" {
			between = "->"
		}
		in := strings.NewReplacer(" -> ", between).Replace("@acme/api -> @acme/auth\n\n@acme/web app -> @acme/api\r\ncli -> @acme/api\n")
		r := csvIn(in, "--type", "dependencies")
		if r.code != 0 || !strings.Contains(r.stderr, "4 names, 3 edges, 3 rows") ||
			!strings.Contains(r.stderr, "read as edges, a name -> a name each, 3 rows of 2 columns") {
			t.Errorf("%s: %+v", sign, r)
			continue
		}
		if got := path(t, optionOf(t, r), "series"); jsonOf(got) != jsonOf(want) {
			t.Errorf("%s: %s, want %s", sign, jsonOf(got), jsonOf(want))
		}
	}
	// A file one of whose lines is no edge, or two, is read as it was.
	for _, in := range []string{"a -> b\nb\n", "a -> b -> c\nb -> c -> d\n", "a -> b, 3\nb -> c, 4\n", "step,note\n1,a -> b\n2,b -> c\n"} {
		if r := csvIn(in, "--columns"); strings.Contains(r.stderr+r.stdout, "read as edges") {
			t.Errorf("%q: %+v", in, r)
		}
	}
}
