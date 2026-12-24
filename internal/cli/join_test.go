package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kmoneil/chartshot-cli/internal/exitcode"
)

// joinFiles writes each of files, a name and its text, into a new
// directory, and makes it the working directory.
func joinFiles(t *testing.T, files map[string]string) {
	t.Helper()
	dir := t.TempDir()
	for name, text := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	t.Chdir(dir)
}

// --join puts a second file's columns of numbers beside the first's,
// their rows matched on x (t498): a share's prices and an index's, in
// two files of two forms, were merged in a script before each chart.
// Each file is read as it writes its dates and numbers; a date either
// has is a row, in date order; and a line runs through a date its file
// has none for, which is no gap of its own, while a gap of its own
// still breaks it.
func TestCSVJoinsASecondFileOnX(t *testing.T) {
	joinFiles(t, map[string]string{
		"de.csv": "day;eur\n02.01.2026;1,5\n05.01.2026;2,5\n06.01.2026;3,25\n07.01.2026;\n08.01.2026;4,0\n",
	})
	const us = "Date,usd,note\n1/13/2026,$13.50,f\n1/9/2026,$13.00,e\n1/8/2026,$12.00,d\n1/7/2026,$12.25,c\n1/5/2026,$11.00,b\n1/2/2026,$10.50,a\n"
	r := csvIn(us, "--join", "de.csv")
	o := chartOf(optionOf(t, r))
	usd, eur := path(t, o, "series", 0).(map[string]any), path(t, o, "series", 1).(map[string]any)
	if got := jsonOf(usd["name"]) + jsonOf(eur["name"]); got != `"usd""eur"` {
		t.Errorf("the series: %s", got)
	}
	var numbers []string
	for _, s := range []map[string]any{usd, eur} {
		var column []string
		for _, point := range s["data"].([]any) {
			column = append(column, jsonOf(point.([]any)[1]))
		}
		numbers = append(numbers, strings.Join(column, " "))
	}
	if got := strings.Join(numbers, " | "); got != `10.5 11 null 12.25 12 13 13.5 | 1.5 2.5 3.25 null 4 null null` {
		t.Errorf("the rows: %s", got)
	}
	// usd has no row on the 6th, which only de.csv has: its line runs
	// through. eur's blank on the 7th is de.csv's own, and breaks it.
	if usd["connectNulls"] != true || eur["connectNulls"] != nil {
		t.Errorf("connectNulls: usd %v, eur %v", usd["connectNulls"], eur["connectNulls"])
	}
	for _, want := range []string{
		"de.csv: line 2's \"1,5\" has a decimal comma, so the file's numbers are read with one\n",
		"de.csv is joined on Date, its day: 4 dates in both files, 2 only in stdin and 1 only in de.csv, where the other's line runs through; it adds eur\n",
		"usd is in $, taken off its numbers\n",
	} {
		if !strings.Contains(r.stderr, want) {
			t.Errorf("no %q in\n%s", want, r.stderr)
		}
	}
	if strings.Count(r.stderr, "taken off its numbers") != 1 {
		t.Errorf("said twice:\n%s", r.stderr)
	}
	// What the rest does, it does to the table of both.
	r = csvIn(us, "--join", "de.csv", "--rebase", "100", "--since", "2026-01-05")
	if got := jsonOf(path(t, chartOf(optionOf(t, r)), "series", 0, "data", 0, 1)) + jsonOf(path(t, chartOf(optionOf(t, r)), "series", 1, "data", 0, 1)); got != "100100" {
		t.Errorf("each an index from its first drawn, the 5th's: %s\n%s", got, r.stderr)
	}
}

// Rows are matched on what x holds, a number's value or a name as a
// date's instant; a name more than one file has is each file's, named
// for it, and -y of the name draws them all: a training run's files,
// one a run, each with a step and a val_loss.
func TestCSVJoinsFilesOfTheSameColumns(t *testing.T) {
	joinFiles(t, map[string]string{
		"tuned.csv": "step,val_loss,lr\n0,8.1,0.1\n100,5.9,0.2\n200,4.0,0.3\n",
		"fast.csv":  "step;val_loss\n0;8,5\n100;nan\n300;2,5\n",
		"won.csv":   "Team,lost\nb,2\nc,4\n",
	})
	const first = "step,val_loss,lr\n0,8.3,0.1\n100,6.8,0.1\n200,5.2,0.1\n"
	r := csvIn(first, "--join", "tuned.csv", "--join", "fast.csv", "-y", "val_loss")
	o := chartOf(optionOf(t, r))
	var names []string
	for _, s := range path(t, o, "series").([]any) {
		names = append(names, s.(map[string]any)["name"].(string))
	}
	if got := strings.Join(names, ", "); got != "stdin val loss, tuned val loss, fast val loss" {
		t.Errorf("the series: %s", got)
	}
	if got := jsonOf(path(t, o, "xAxis", "data")) + jsonOf(path(t, o, "series", 2, "data")); got != `["0","100","200","300"][8.5,null,null,2.5]` {
		t.Errorf("fast's, read with its comma: %s", got)
	}
	for _, want := range []string{
		"fast.csv: val_loss: line 3's nan is no value, drawn as a gap\n",
		"tuned.csv is joined on step: 3 numbers in both files; it adds tuned val_loss, tuned lr\n",
		"fast.csv is joined on step: 2 numbers in both files, 1 only in stdin and 1 only in fast.csv, where the other's line runs through; it adds fast val_loss\n",
		"lr and val_loss are in more than one file, and each file's is named for it (stdin lr, tuned lr): -y lr draws each file's\n",
	} {
		if !strings.Contains(r.stderr, want) {
			t.Errorf("no %q in\n%s", want, r.stderr)
		}
	}
	// Names: the first file's in its order, then the joined file's own.
	r = csvIn("team,won\na,3\nb,5\n", "--join", "won.csv")
	o = chartOf(optionOf(t, r))
	if got := jsonOf(path(t, o, "xAxis", "data")) + jsonOf(path(t, o, "series", 0, "data")) + jsonOf(path(t, o, "series", 1, "data")); got != `["a","b","c"][3,5,null][null,2,4]` {
		t.Errorf("names: %s", got)
	}
	if !strings.Contains(r.stderr, "won.csv is joined on team, its Team: 1 name in both files, 1 only in stdin and 1 only in won.csv; it adds lost\n") {
		t.Errorf("stderr:\n%s", r.stderr)
	}
}

// What --join cannot match it refuses, naming the file and its lines:
// a chart of two files that met nowhere would draw as if whole.
func TestCSVJoinRefusals(t *testing.T) {
	joinFiles(t, map[string]string{
		"twice.csv": "team,lost\nb,2\nb,4\n",
		"other.csv": "team,lost\nx,2\ny,4\n",
		"dates.csv": "day,lost\n2026-01-01,2\n2026-01-02,4\n",
		"words.csv": "team,why\na,late\nb,early\n",
		"lost.csv":  "team,lost\na,1\nb,2\n",
	})
	const teams = "team,won\na,3\nb,5\n"
	for name, c := range map[string]struct {
		args []string
		code int
		want string
	}{
		"two rows for one x": {[]string{"--join", "twice.csv"}, exitcode.MalformedInput.Int(), "twice.csv has two rows for b, lines 2 and 3, and --join takes one row of a joined file for each team"},
		"none in common":     {[]string{"--join", "other.csv"}, exitcode.MalformedInput.Int(), "stdin and other.csv have no team in common to match their rows on: stdin's team starts at a, and other.csv's team at x"},
		"dates and names":    {[]string{"--join", "dates.csv"}, exitcode.MalformedInput.Int(), "--join matches the files' rows on x, and stdin's team holds labels where dates.csv's day holds dates"},
		"no numbers":         {[]string{"--join", "words.csv"}, exitcode.MalformedInput.Int(), "words.csv has no column of numbers besides team"},
		"no such file":       {[]string{"--join", "none.csv"}, exitcode.File.Int(), "none.csv could not be read"},
		"stdin twice":        {[]string{"--join", "-"}, exitUsage, "--join - reads stdin, which the first file is read from too"},
		"a long table":       {[]string{"--join", "lost.csv", "--by", "team"}, exitUsage, "--join puts each file's columns of numbers beside the first's along x, and --by reads one long table"},
		"a pie":              {[]string{"--join", "lost.csv", "--type", "pie"}, exitUsage, "for a line, bars or a scatter, and --type pie reads one file"},
		"a second file":      {[]string{"lost.csv"}, exitUsage, "reads one CSV a call, and was given 2: - lost.csv; --join lost.csv puts a second file's columns of numbers beside the first's, their rows matched on x"},
	} {
		if r := csvIn(teams, c.args...); r.code != c.code || r.stdout != "" || !strings.Contains(r.stderr, c.want) {
			t.Errorf("%s: %+v\nwant exit %d and stderr holding %q", name, r, c.code, c.want)
		}
	}
}

// A joined file's number is counted once for each x, on however many rows
// the first file has it (t541): beside two orders, a budget of 100 was
// summed as 200, and the orders a percent of that.
func TestCSVCountsAJoinedNumberOnce(t *testing.T) {
	inTempDir(t, map[string]string{
		"budget.csv": "region,budget\nN,100\nS,50\n",
		"level.csv":  "day,level\n2026-01-01,10\n2026-01-02,20\n2026-02-01,30\n2026-02-02,60\n",
	})
	const orders = "region,amount\nN,10\nN,20\nS,5\n"
	const sales = "day,sold\n2026-01-01,1\n2026-01-01,2\n2026-01-01,3\n2026-01-02,4\n2026-02-01,5\n2026-02-02,6\n"
	for _, c := range []struct {
		csv, args string
		series    int
		want      string
	}{
		{orders, "--join budget.csv --sum", 0, "[30,5]"},
		{orders, "--join budget.csv --sum", 1, "[100,50]"},
		{orders, "--join budget.csv --mean", 1, "[100,50]"},
		{orders, "--join budget.csv --sum --ratio amount/budget", 0, "[30,10]"},
		{sales, "--join level.csv --every month", 1, "[[1767225600000,30],[1769904000000,90]]"},
		{sales, "--join level.csv --every month --mean", 1, "[[1767225600000,15],[1769904000000,45]]"},
		{sales, "--join level.csv --every month --mean", 0, "[[1767225600000,2.5],[1769904000000,5.5]]"},
	} {
		r := csvIn(c.csv, strings.Fields(c.args)...)
		if got := jsonOf(path(t, chartOf(optionOf(t, r)), "series", c.series, "data")); got != c.want || strings.Contains(r.stderr, "with no number") {
			t.Errorf("%s: series %d is %s, want %s\n%s", c.args, c.series, got, c.want, r.stderr)
		}
	}
}

// Months, quarters and times of day are joined in their order, as dates
// are, and not the second file's after the first's (t542).
func TestCSVJoinsTimesInTheirOrder(t *testing.T) {
	inTempDir(t, map[string]string{
		"months.csv":   "m,b\nDec 2025,1\nJan 2026,2\nFeb 2026,3\n",
		"clock.csv":    "at,b\n08:00,1\n10:00,2\n",
		"quarters.csv": "q,b\nQ4 2025,1\nQ1 2026,2\nQ3 2026,3\n",
		"named.csv":    "m,b\nOct,1\nNov,2\nJan,3\n",
		"names.csv":    "n,b\napi,1\nweb,2\n",
	})
	for _, c := range []struct{ csv, join, want string }{
		{"m,a\nJan 2026,1\nFeb 2026,2\nMar 2026,3\n", "months.csv", `["Dec 2025","Jan 2026","Feb 2026","Mar 2026"]`},
		{"at,a\n08:00,1\n09:00,2\n11:00,3\n", "clock.csv", `["08:00","09:00","10:00","11:00"]`},
		{"q,a\nQ1 2026,1\nQ2 2026,2\n", "quarters.csv", `["Q4 2025","Q1 2026","Q2 2026","Q3 2026"]`},
		// A year that starts in October keeps its order.
		{"m,a\nNov,1\nDec,2\nJan,3\n", "named.csv", `["Oct","Nov","Dec","Jan"]`},
		// Names go as the first file has them, and then the second's.
		{"n,a\nweb,1\ndb,2\n", "names.csv", `["web","db","api"]`},
	} {
		r := csvIn(c.csv, "--join", c.join)
		if got := jsonOf(path(t, chartOf(optionOf(t, r)), "xAxis", "data")); got != c.want {
			t.Errorf("%s: %s, want %s\n%s", c.join, got, c.want, r.stderr)
		}
	}
}
