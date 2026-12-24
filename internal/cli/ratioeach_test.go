package cli

import (
	"strings"
	"testing"
)

// --ratio /B draws each column of numbers but x as a percent of B, under
// its own name and in its own place (t501): a cohort table's weeks as
// shares of its signups were a pair for each week, each named week_1 /
// signups, or a script. The cells of one grid are written to one number
// of decimals, and a blank stays blank.
func TestCSVRatioOfEachColumnOverOne(t *testing.T) {
	const cohorts = "cohort,signups,week_1,week_2\nc1,1513,817,678\nc2,1490,851,\nc3,1000,90,5\n"
	r := csvIn(cohorts, "--type", "heatmap", "--ratio", "/signups", "--labels")
	o := chartOf(optionOf(t, r))
	if got := jsonOf(path(t, o, "xAxis", "data")); got != `["week 1","week 2"]` {
		t.Errorf("the columns: %s", got)
	}
	var cells []string
	for _, cell := range path(t, o, "series", 0, "data").([]any) {
		cells = append(cells, jsonOf(path(t, cell, "label", "formatter")))
	}
	if got := strings.Join(cells, " "); got != `"54.0%" "44.8%" "57.1%" "9.0%" "0.5%"` {
		t.Errorf("the cells: %s", got)
	}
	if !strings.Contains(r.stderr, "each of the 2 columns is drawn as a percent of signups (--ratio /signups)\n") {
		t.Errorf("stderr:\n%s", r.stderr)
	}
	// -y names the columns drawn over it, and a pair may stand beside.
	r = csvIn(cohorts, "--ratio", "/signups,week_2/week_1", "-y", "week_1", "--type", "bar")
	o = chartOf(optionOf(t, r))
	if got := jsonOf(path(t, o, "series", 0, "data")) + jsonOf(path(t, o, "series", 0, "name")) + jsonOf(path(t, o, "series", 1, "name")); got != `[54,57.1,9]"week 1""week 2 / week 1"` {
		t.Errorf("-y's: %s", got)
	}
	// Of sums, where rows are put into one, as a pair's is.
	r = csvIn("team,won,played\na,1,2\na,2,2\nb,1,4\n", "--ratio", "/played", "--sum")
	if got := jsonOf(path(t, chartOf(optionOf(t, r)), "series", 0, "data")); got != `[75,25]` {
		t.Errorf("of sums: %s", got)
	}
	// A long table's measure over another, a series a name.
	r = csvIn(byService, "--by", "service", "--ratio", "/requests", "--every", "month")
	if got := jsonOf(path(t, chartOf(optionOf(t, r)), "series", 0, "data")); !strings.HasSuffix(got, `,1.3]]`) {
		t.Errorf("a long table's: %s\n%s", got, r.stderr)
	}
	for name, c := range map[string]struct {
		args []string
		want string
	}{
		"no such column": {[]string{"--ratio", "/signup"}, "--ratio names `signup`, and stdin has no column called that; did you mean `signups`?"},
		"none besides":   {[]string{"--ratio", "/signups", "-y", "signups"}, "--ratio /signups draws each column of numbers but x as a percent of signups, and -y names none besides it"},
		"no base":        {[]string{"--ratio", "/"}, "--ratio takes A/B, column A as a percent of column B, and was given `/`"},
		"a pair with -y": {[]string{"--ratio", "week_1/signups", "-y", "week_2"}, "leave out -y, or give --ratio /B for each of -y's as a percent of B"},
	} {
		if r := csvIn(cohorts, c.args...); r.code != exitUsage || r.stdout != "" || !strings.Contains(r.stderr, c.want) {
			t.Errorf("%s: %+v\nwant stderr holding %q", name, r, c.want)
		}
	}
}

// --ratio /previous draws each row as a percent of the row before along
// x, the first none, under the column's own name (t501): a funnel's
// steps, a series a channel, each the share that came through from the
// step before, were worked out in a script.
func TestCSVRatioOfTheRowBefore(t *testing.T) {
	const funnel = "channel,step,users\n" +
		"organic,visited,48200\norganic,signed_up,5730\norganic,activated,2674\n" +
		"paid,visited,96500\npaid,signed_up,9006\npaid,activated,0\npaid,subscribed,12\n"
	r := csvIn(funnel, "-x", "step", "--by", "channel", "--ratio", "/previous")
	o := chartOf(optionOf(t, r))
	if got := jsonOf(path(t, o, "series", 0, "name")) + jsonOf(path(t, o, "series", 0, "type")) + jsonOf(path(t, o, "series", 0, "data")) + jsonOf(path(t, o, "series", 1, "data")); got != `"organic""bar"[null,11.89,46.67,null][null,9.33,0,null]` {
		t.Errorf("the steps: %s", got)
	}
	if got := jsonOf(path(t, o, "yAxis", "axisLabel", "formatter")); got != `"{value}%"` {
		t.Errorf("the axis: %s", got)
	}
	want := "each number is its row as a percent of the row before, the first row none (--ratio /previous): the least, paid's 0%, at activated; the most, organic's 46.67%, at activated; none at subscribed, whose row before is 0, of which there is no percent\n"
	if !strings.Contains(r.stderr, want) {
		t.Errorf("no %q in\n%s", want, r.stderr)
	}
	// A wide table's columns, each or the one named; a line where asked.
	const wide = "step,users,paid\nvisited,1000,100\nsigned,250,50\nactive,100,10\n"
	each, named := csvIn(wide, "--ratio", "/previous", "-y", "users"), csvIn(wide, "--ratio", "users/previous")
	if got := jsonOf(path(t, chartOf(optionOf(t, each)), "series", 0, "data")); got != `[null,25,40]` || each.stdout != named.stdout {
		t.Errorf("one column: %s\n%s\n%s", got, each.stdout, named.stdout)
	}
	if got := jsonOf(path(t, chartOf(optionOf(t, csvIn(wide, "--ratio", "/previous", "--type", "line"))), "series", 1, "type")); got != `"line"` {
		t.Errorf("a line: %s", got)
	}
	// A column of that name is a column, as any B is.
	r = csvIn("step,users,previous\na,10,20\nb,5,10\n", "--ratio", "users/previous")
	if got := jsonOf(path(t, chartOf(optionOf(t, r)), "series", 0, "data")); got != `[50,50]` {
		t.Errorf("a column called previous: %s", got)
	}
	for name, c := range map[string]struct {
		args []string
		want string
	}{
		"with a pair":     {[]string{"--ratio", "users/paid,/previous"}, "--ratio /previous draws each row as a percent of the row before, and `users/paid` one column as a percent of another: give one"},
		"named and not":   {[]string{"--ratio", "users/previous,/previous"}, "give it alone, or A/previous for each column"},
		"named, and -y":   {[]string{"--ratio", "users/previous", "-y", "paid"}, "--ratio users/previous names the columns it draws: leave out -y, or give --ratio /previous for each of -y's"},
		"no such column":  {[]string{"--ratio", "usrs/previous"}, "--ratio names `usrs`, and stdin has no column called that; did you mean `users`?"},
		"with --change":   {[]string{"--ratio", "/previous", "--change"}, "--ratio /previous draws each row as a percent of the row before, and --change its change from it: give one"},
		"with --rolling":  {[]string{"--ratio", "/previous", "--rolling", "2"}, "--ratio /previous draws each row as a percent of the row before, and --rolling its means: give one"},
		"a heatmap":       {[]string{"--ratio", "/previous", "--type", "heatmap"}, "--ratio /previous draws each row as a percent of the row before along x, and --type heatmap has no such rows: --type bar, or line"},
		"a unit":          {[]string{"--ratio", "/previous", "--unit", "ms"}, "--ratio draws percents, which say their unit: leave out --unit"},
		"--change's kind": {[]string{"--change", "--type", "pie"}, "--change draws each row's change from the row before along x, and --type pie has no such rows: --type bar, or line"},
	} {
		if r := csvIn(wide, c.args...); r.code != exitUsage || r.stdout != "" || !strings.Contains(r.stderr, c.want) {
			t.Errorf("%s: %+v\nwant stderr holding %q", name, r, c.want)
		}
	}
}
