package cli

import (
	"strings"
	"testing"
)

// namesAndData is the names of o's series, and the numbers of each.
func namesAndData(t *testing.T, r result) string {
	t.Helper()
	var said []string
	for _, s := range path(t, chartOf(optionOf(t, r)), "series").([]any) {
		s := s.(map[string]any)
		said = append(said, jsonOf(s["name"])+jsonOf(s["data"]))
	}
	return strings.Join(said, " ")
}

// Two columns of one name were two series of it, one legend entry, and -y
// took the first and said nothing of the second (t565): those after the
// first are numbered, as they are drawn and as options name them.
func TestCSVNumbersColumnsOfOneName(t *testing.T) {
	const note = "chartshot csv: columns after the first of one name are numbered: "
	for _, c := range []struct{ csv, args, drawn, note string }{
		{"m,v,v\nA,1,10\n", "", `"v"[1] "v.2"[10]`, note + "column 3 is v.2, on the chart and to -y and the other options\n"},
		{"m,v,v\nA,1,10\n", "-y v.2", `"v.2"[10]`, note + "column 3 is v.2, "},
		{"m,v,v\nA,1,10\n", "--name v.2=late", `"v"[1] "late"[10]`, note + "column 3 is v.2, "},
		// A name of the file's own is not taken.
		{"m,v,v.2,v,v\nA,1,2,3,4\n", "", `"v"[1] "v.2"[2] "v.3"[3] "v.4"[4]`, note + "column 4 is v.3, column 5 is v.4, "},
		{"m,a,b\nA,1,10\n", "", `"a"[1] "b"[10]`, ""},
		// Two that only spacing makes one are kept as written.
		{"m,v_a,v a\nA,1,10\n", "", `"v_a"[1] "v a"[10]`, ""},
	} {
		r := csvIn(c.csv, strings.Fields(c.args)...)
		if got := namesAndData(t, r); got != c.drawn {
			t.Errorf("%q %s: drew %s, want %s", c.csv, c.args, got, c.drawn)
		}
		if c.note != "" && !strings.Contains(r.stderr, c.note) || c.note == "" && strings.Contains(r.stderr, "are numbered") {
			t.Errorf("%q %s: %s", c.csv, c.args, r.stderr)
		}
	}
	// --low-high knows a column by its name: the band about the first was
	// the second's.
	r := csvIn("date,v,v\n2026-01-05,100,1\n2026-01-20,300,3\n", "--every", "month", "--mean", "--low-high")
	var lows []string
	for _, s := range path(t, optionOf(t, r), "series").([]any) {
		if s := s.(map[string]any); s["stack"] != nil {
			lows = append(lows, jsonOf(s["data"]))
		}
	}
	if got := strings.Join(lows, " "); got != `[[1767225600000,100]] [[1767225600000,200]] [[1767225600000,1]] [[1767225600000,2]]` {
		t.Errorf("--low-high: %s", got)
	}
}

// --name is refused where it makes two series one name, as it is for a
// long table's; names that change places are not (t565).
func TestCSVNameGivesEachSeriesItsOwn(t *testing.T) {
	const ab = "m,a,b\nA,1,10\n"
	if r := csvIn(ab, "--name", "a=b"); r.code != 1 || !strings.Contains(r.stderr, "--name gives two of the series one name, b: give each its own") {
		t.Errorf("exit %d: %s", r.code, r.stderr)
	}
	for args, want := range map[string]string{
		"--name a=b,b=a":  `"b"[1] "a"[10]`,
		"--name a=b -y a": `"b"[1]`,
		"--name a=m":      `"m"[1] "b"[10]`,
	} {
		if got := namesAndData(t, csvIn(ab, strings.Fields(args)...)); got != want {
			t.Errorf("%s: %s, want %s", args, got, want)
		}
	}
}

// --top adds the names it folds to the file's own Other, which is not one
// of the largest however large: kept, it stood beside a second bar called
// Other (t565).
func TestCSVTopAddsToTheFilesOwnOther(t *testing.T) {
	for _, c := range []struct{ csv, args, along, drawn string }{
		{"n,v\nx,10\ny,8\nOther,50\nz,3\nw,2\n", "--top 2 --type bar", `["x","y","Other"]`, `"v"[10,8,55]`},
		{"n,v\nx,10\nother ,50\nz,3\nw,2\n", "--top 1 --type bar", `["x","Other"]`, `"v"[10,55]`},
		{"n,v\nx,10\ny,8\nSonstige,50\nz,3\n", "--top 1 --type bar --locale de", `["x","Sonstige"]`, `"v"[10,61]`},
		// One left over, or none, and Other is where the file has it.
		{"n,v\nx,10\nOther,50\ny,8\n", "--top 2 --type bar", `["x","Other","y"]`, `"v"[10,50,8]`},
		{"m,p,q,Other,r,s\nA,5,4,90,2,1\n", "--top 2", `["A"]`, `"p"[5] "q"[4] "Other"[93]`},
	} {
		r := csvIn(c.csv, strings.Fields(c.args)...)
		o := chartOf(optionOf(t, r))
		if got := namesAndData(t, r); got != c.drawn || jsonOf(path(t, o, "xAxis", "data")) != c.along {
			t.Errorf("%q %s: %s along %s", c.csv, c.args, got, jsonOf(path(t, o, "xAxis", "data")))
		}
	}
}
