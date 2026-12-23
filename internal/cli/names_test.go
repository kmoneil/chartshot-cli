package cli

import (
	"path/filepath"
	"strings"
	"testing"
)

// A column's name is drawn with its underscores as spaces: in the
// legend, on the axes, in the title csv makes and in the description
// (t365), where p50_ms and score_out_of_10 were drawn as written, or
// each renamed with --name first. stderr names a
// column as the file writes it, and -y, --name and --highlight take
// either.
func TestCSVDrawsAColumnsNameSpaced(t *testing.T) {
	for name, want := range map[string]string{
		"p50_ms":          "p50 ms",
		"score_out_of_10": "score out of 10",
		"__id__":          "id",
		"a__b":            "a b",
		"_":               "_",
		"plain name":      "plain name",
		"Close/Last":      "Close/Last",
	} {
		if got := spaced(name); got != want {
			t.Errorf("spaced(%q) = %q, want %q", name, got, want)
		}
	}

	const latency = "hour,p50_ms,p95_ms\n01:00,80,120\n02:00,82,190\n03:00,79,150\n"
	r := csvIn(latency)
	o := optionOf(t, r)
	named := func(o map[string]any) string {
		var got []string
		for i := range path(t, o, "series").([]any) {
			got = append(got, path(t, o, "series", i, "name").(string))
		}
		return strings.Join(got, ",")
	}
	if got := named(o); got != "p50 ms,p95 ms" {
		t.Errorf("the legend's names: %s", got)
	}
	if got := descriptionOf(t, r); !strings.HasPrefix(got, "Line chart of p50 ms and p95 ms by hour, 01:00 to 03:00. p50 ms: ") {
		t.Errorf("the description: %s", got)
	}
	if !strings.HasPrefix(r.stderr, "chartshot csv: line of p50_ms, p95_ms by hour ") {
		t.Errorf("stderr names the file's columns: %s", r.stderr)
	}
	// One series is the title, and --title's axes are named, spaced.
	if got := path(t, optionOf(t, csvIn(latency, "-y", "p95_ms")), "title", "text"); got != "p95 ms" {
		t.Errorf("the title: %v", got)
	}
	const survey = "tenure_years,score_out_of_10\n1,5\n2,6\n7,8\n"
	o = optionOf(t, csvIn(survey, "--ranges", "3,6", "--mean", "--title", "Newer engineers"))
	if path(t, o, "xAxis", "name") != "tenure years" || path(t, o, "yAxis", "name") != "mean score out of 10" {
		t.Errorf("--title's axes: %v, %v", path(t, o, "xAxis", "name"), path(t, o, "yAxis", "name"))
	}
	// --name's name is drawn as given, underscores and all.
	o = optionOf(t, csvIn(latency, "--name", "p50_ms=p50_median"))
	if got := named(o); got != "p50_median,p95 ms" {
		t.Errorf("--name: %s", got)
	}
	// -y takes the name drawn, --highlight either.
	for _, args := range [][]string{{"-y", "p95 ms"}, {"-y", "p95_ms"}} {
		if got := path(t, optionOf(t, csvIn(latency, args...)), "series", 0, "name"); got != "p95 ms" {
			t.Errorf("%v: %v", args, got)
		}
	}
	for _, name := range []string{"p95_ms", "p95 ms", "P95_MS"} {
		o = optionOf(t, csvIn(latency, "--highlight", name))
		if path(t, o, "series", 0, "itemStyle", "color") != fadedColour || strings.Contains(jsonOf(path(t, o, "series", 1)), fadedColour) {
			t.Errorf("--highlight %s: %s", name, jsonOf(path(t, o, "series")))
		}
	}
	// A refusal that asks for -y names the columns as -y takes them.
	if r := csvIn(latency, "--type", "pie"); !strings.Contains(r.stderr, "(p50_ms, p95_ms): give -y one of them") {
		t.Errorf("a pie of two: %s", r.stderr)
	}
}

// -d names each column's file as the file writes the column, as before
// csv drew it spaced: a script that reads p50_ms.json still finds it
// (t365). Its tile's description names it as drawn.
func TestCSVTilesKeepTheirColumnsFileNames(t *testing.T) {
	inTempDir(t, map[string]string{"latency.csv": "hour,p50_ms,p95_ms\n01:00,80,120\n02:00,82,190\n"})
	for _, kind := range []string{"sparkline", "number"} {
		r := runCSV("latency.csv", "--type", kind, "-d", "tiles")
		suffix := map[string]string{"sparkline": "", "number": tileSuffix}[kind]
		want := filepath.Join("tiles", "p50_ms"+suffix+".json") + "\n" + filepath.Join("tiles", "p95_ms"+suffix+".json") + "\n"
		if r.code != exitOK || r.stdout != want || !strings.HasPrefix(r.stderr, "chartshot csv: "+kind+" of p50_ms, p95_ms") {
			t.Errorf("%s: exit %d\n%s%s", kind, r.code, r.stdout, r.stderr)
			continue
		}
		said, _ := path(t, chartOf(fileJSON(t, filepath.Join("tiles", "p95_ms"+suffix+".json"))), "aria", "label", "description").(string)
		if !strings.HasPrefix(said, "p95 ms") {
			t.Errorf("%s's description: %q", kind, said)
		}
	}
}

// A grid whose corner says what its rows and its columns are, true \
// predicted, names a heatmap's axes so: nothing in a confusion matrix's
// image said which side was the truth (t365).
func TestCSVHeatmapNamesItsAxesFromItsCorner(t *testing.T) {
	const matrix = "true \\ predicted,cat,dog\ncat,9,1\ndog,2,8\n"
	o := optionOf(t, csvIn(matrix, "--type", "heatmap"))
	if path(t, o, "xAxis", "name") != "predicted" || path(t, o, "xAxis", "nameLocation") != "middle" ||
		path(t, o, "yAxis", "name") != "true" || path(t, o, "yAxis", "nameGap") != 7.0*3+18 {
		t.Errorf("the axes: %s\n%s", jsonOf(path(t, o, "xAxis")), jsonOf(path(t, o, "yAxis")))
	}
	// Room over the names along the top for its name, and beside those up
	// the side.
	if path(t, o, "grid", "top") != 24.0+22 || path(t, o, "grid", "left") != 30.0+3 || path(t, o, "grid", "bottom") != 56.0 {
		t.Errorf("the grid: %s", jsonOf(path(t, o, "grid")))
	}
	// None where the corner says no such thing, or half of it.
	for _, corner := range []string{"actual", "true \\", "\\ predicted", "a \\ b \\ c"} {
		o = optionOf(t, csvIn(strings.Replace(matrix, "true \\ predicted", corner, 1), "--type", "heatmap"))
		if path(t, o, "xAxis", "name") != nil || path(t, o, "yAxis", "name") != nil {
			t.Errorf("%q: %s %s", corner, jsonOf(path(t, o, "xAxis", "name")), jsonOf(path(t, o, "yAxis", "name")))
		}
	}
}

// --unit and --highlight find a column by the file's own name once
// --name gave it another, as --rolling does, and by the new one still
// (t486): temp_c=°C beside --name temp_c=Temperature was refused.
func TestCSVFindsARenamedColumnByItsOwnName(t *testing.T) {
	const wide = "day,temp_c,damp\n2026-01-01,4,60\n2026-01-02,5,61\n2026-01-03,6,63\n"
	const long = "day,site,temp_c\n2026-01-01,N,4\n2026-01-01,S,5\n2026-01-02,N,6\n2026-01-02,S,7\n"
	for _, c := range []struct {
		csv, by string
		args    []string
	}{
		{wide, "temp_c", []string{"--name", "temp_c=Warmth"}},
		{wide, "Warmth", []string{"--name", "temp_c=Warmth"}},
		{long, "N", []string{"--by", "site", "--name", "N=North"}},
		{long, "N", []string{"--by", "site", "--split", "--name", "N=North"}},
	} {
		lit := csvIn(c.csv, append([]string{"--highlight", c.by}, c.args...)...)
		if lit.code != 0 {
			t.Errorf("--highlight %s: %+v", c.by, lit)
			continue
		}
		if got := path(t, chartOf(optionOf(t, lit)), "series", 1, "itemStyle", "color"); got == nil {
			t.Errorf("--highlight %s: the other is not faded: %s", c.by, lit.stdout)
		}
	}
	for _, by := range []string{"temp_c", "temp c", "Warmth"} {
		r := csvIn(wide, "--name", "temp_c=Warmth", "--unit", by+"=°C", "--split")
		if r.code != 0 || !strings.Contains(r.stdout, "°C") {
			t.Errorf("--unit %s=°C: %+v", by, r)
		}
	}
	// A name drawn is found before one of the file: swapped, each is the
	// one the chart shows.
	r := csvIn(wide, "--name", "temp_c=damp,damp=temp_c", "--highlight", "damp")
	if r.code != 0 || path(t, chartOf(optionOf(t, r)), "series", 1, "itemStyle", "color") == nil {
		t.Errorf("swapped: %+v", r)
	}
}

// --name names what a long table's series hold (t494): Umsatz=Revenue,
// where the regions are the series, was refused as naming no series
// drawn, and nothing renamed the title's Umsatz or the axis's mean
// Umsatz. Under --title, which takes the title's place, the axis says
// it.
func TestNameNamesALongTablesMeasure(t *testing.T) {
	const file = "Monat,Region,Umsatz\n2026-01,Nord,10\n2026-01,Sued,12\n2026-02,Nord,11\n2026-02,Sued,15\n"
	title := func(r result) any { return path(t, chartOf(optionOf(t, r)), "title", "text") }
	if got := title(csvIn(file, "--name", "Umsatz=Revenue,Nord=North")); got != "Revenue" {
		t.Errorf("title %v", got)
	}
	r := csvIn(file, "--name", "umsatz=Revenue", "--title", "Sales")
	o := chartOf(optionOf(t, r))
	if got := path(t, o, "yAxis", "name"); got != "Revenue" || strings.Contains(r.stderr, "--name COLUMN=NAME") ||
		!strings.Contains(r.stderr, "--title takes the place of csv's own, Revenue, so the axes are named\n") {
		t.Errorf("under --title: y axis %v\n%s", got, r.stderr)
	}
	if got := path(t, chartOf(optionOf(t, csvIn(file, "--title", "Sales"))), "yAxis", "name"); got != "Umsatz" {
		t.Errorf("unnamed, under --title: y axis %v", got)
	}
	if got := path(t, chartOf(optionOf(t, csvIn(file, "--mean", "--every", "year", "--name", "Umsatz=Revenue", "--title", "Sales", "--type", "bar"))), "yAxis", "name"); got != "mean Revenue" {
		t.Errorf("a mean: y axis %v", got)
	}
	for args, want := range map[string]string{
		"Umsatz=A,Umsatz=B": "--name names `Umsatz` twice, A and B: give it one name",
		"Kosten=A":          "--name names `Kosten`, and neither a series drawn (Nord and Sued) nor x (Monat) is of that column",
	} {
		if r := csvIn(file, "--name", args); r.code != 1 || !strings.Contains(r.stderr, want) {
			t.Errorf("--name %s: exit %d\n%s", args, r.code, r.stderr)
		}
	}
}
