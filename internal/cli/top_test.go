package cli

import (
	"strings"
	"testing"
)

// --top N keeps the N largest series and adds the rest into Other, in
// the chart's language; with one series of bars or a pie, the N largest
// names along x (t241).
func TestCSVTopAddsTheRestIntoOther(t *testing.T) {
	const errs = "type,errors\ntimeout,120\nauth,95\nnot found,60\nrate limit,30\ndisk,8\ndns,5\ntls,4\nparse,2.5\n"
	r := csvIn(errs, "--top", "4", "--sort", "asc")
	o := optionOf(t, r)
	// Kept in their order, --sort's here, and Other last whatever it is.
	if got := jsonOf(path(t, o, "xAxis", "data")); got != `["rate limit","not found","auth","timeout","Other"]` {
		t.Errorf("names: %s", got)
	}
	if got := jsonOf(path(t, o, "series", 0, "data")); got != `[30,60,95,120,19.5]` {
		t.Errorf("numbers: %s", got)
	}
	if !strings.Contains(r.stderr, "--top 4: kept the 4 largest of 8 names along x by their sum, and added the other 4 into Other: disk, dns, tls, parse\n") {
		t.Errorf("stderr:\n%s", r.stderr)
	}
	// In the chart's language, and --highlight names it in English.
	o = chartOf(optionOf(t, csvIn(errs, "--top", "4", "--type", "pie", "--locale", "de", "--highlight", "Other")))
	if got := jsonOf(path(t, o, "series", 0, "data", 4)); !strings.HasPrefix(got, `{"name":"Sonstige",`) || !strings.Contains(got, `"value":19.5`) || strings.Contains(got, "rgba(138") {
		t.Errorf("the pie's Other: %s", got)
	}
	// Series: the largest by their sum, in the file's order.
	const wide = "month,a,b,c,d,e\n2026-01,10,1,20,2,3\n2026-02,10,1,20,,3\n"
	r = csvIn(wide, "--top", "2")
	o = optionOf(t, r)
	var names []string
	for n := range 3 {
		names = append(names, path(t, o, "series", n, "name").(string))
	}
	if got := strings.Join(names, ","); got != "a,c,Other" {
		t.Errorf("series: %s", got)
	}
	if got := jsonOf(path(t, o, "series", 2, "data")); !strings.HasSuffix(got, `,6],[1769904000000,4]]`) {
		t.Errorf("Other's: %s", got)
	}
	// Largest first, a tie in the file's order.
	if !strings.Contains(r.stderr, "kept the 2 largest of 5 series by their sum (a, c), and added the other 3 into Other: e, b, d\n") {
		t.Errorf("stderr:\n%s", r.stderr)
	}
	// One left over is drawn as itself.
	if r := csvIn(wide, "--top", "4"); !strings.Contains(r.stderr, "the one left over is drawn as itself") || strings.Contains(r.stdout, "Other") {
		t.Errorf("one left over:\n%s", r.stderr)
	}
	for _, c := range []struct {
		csv  string
		args []string
		want string
	}{
		{errs, []string{"--top", "0"}, ""},
		{errs, []string{"--top", "-1"}, "so N is 1 or more"},
		{errs, []string{"--top", "2", "--mean"}, "do not add up"},
		{errs, []string{"--top", "2", "--target", "50"}, "which has no target"},
		{errs, []string{"--top", "2", "--type", "scatter"}, "--type scatter is none of these"},
		{"day,errors\n2026-01-01,3\n2026-01-02,4\n2026-01-03,5\n", []string{"--top", "1"}, "day holds dates, which are not added up"},
		{"m,a,b,c\nx,1,$2,3%\n", []string{"--top", "1"}, "they are in different units ($, none), which do not add up"},
	} {
		r := csvIn(c.csv, c.args...)
		if c.want == "" {
			if r.code != 0 {
				t.Errorf("%v: exit %d\n%s", c.args, r.code, r.stderr)
			}
			continue
		}
		if r.code != exitUsage || !strings.Contains(r.stderr, c.want) {
			t.Errorf("%v: exit %d\n%s", c.args, r.code, r.stderr)
		}
	}
}
