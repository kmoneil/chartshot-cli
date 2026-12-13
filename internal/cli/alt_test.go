package cli

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/kmoneil/chartshot-cli/internal/api"
)

// descriptionOf is the aria description of the option csv printed, of a
// chart in panels too.
func descriptionOf(t *testing.T, r result) string {
	t.Helper()
	o := optionOf(t, r)
	if inner, ok := o["option"].(map[string]any); ok {
		o = inner
	}
	said, _ := path(t, o, "aria", "label", "description").(string)
	return said
}

// Every chart csv writes says what it shows in its aria description,
// which render --html and url take as the alt text where --alt is not
// given: its title alone said nothing of the numbers (t304). Facts
// only, the numbers as its labels write them.
func TestCSVDescribesWhatItsChartShows(t *testing.T) {
	const (
		months  = "month,revenue,costs\n2026-01,10,8\n2026-02,12,9\n2026-03,3,7\n2026-04,20,11\n2026-05,16,12\n"
		regions = "region,revenue\nNorth,7\nSouth,20\nEast,31\nWest,42\nCentral,15\n"
		flows   = "from,to,amount\nBudget,People,50\nBudget,Tools,20\nPeople,Engineering,30\nPeople,Sales,20\n"
		answers = "respondent,Easy to use,Fast\n1,Agree,Strongly agree\n2,Neutral,Agree\n3,Disagree,Agree\n4,Strongly agree,Neutral\n"
	)
	for _, tc := range []struct {
		csv  string
		args []string
		want string
	}{
		// Along dates, each series' ends, and its low and its high where
		// neither is one of them, in the order they come.
		{months, nil, "Line chart of revenue and costs by month, 2026-01 to 2026-05. revenue: 10 to 16, low 3 in 2026-03, high 20 in 2026-04. costs: 8 to 12, low 7 in 2026-03."},
		{months, []string{"-y", "revenue", "--type", "bar"}, "Bar chart of revenue by month, 2026-01 to 2026-05: 10 to 16, low 3 in 2026-03, high 20 in 2026-04."},
		{months, []string{"--type", "line-stacked"}, "Stacked area chart of revenue and costs by month, 2026-01 to 2026-05. revenue: 10 to 16, low 3 in 2026-03, high 20 in 2026-04. costs: 8 to 12, low 7 in 2026-03."},
		// Names in no order: how many, the highest and the lowest.
		{regions, nil, "Bar chart of revenue by region, 5 bars: highest West 42, lowest North 7."},
		{regions, []string{"--type", "bar-horizontal"}, "Horizontal bar chart of revenue by region, 5 bars: highest West 42, lowest North 7."},
		{"region,revenue,costs\nNorth,7,3\nSouth,20,5\nEast,31,9\n", nil, "Bar chart of revenue and costs by region, 3 bars each. revenue: highest East 31, lowest North 7. costs: highest East 9, lowest North 3."},
		{regions, []string{"--type", "pie"}, "Pie chart of revenue by region, 5 slices: largest West 42, 37%."},
		// The number as its label writes it, unit and all.
		{"month,revenue\n2026-01,$1200\n2026-02,$900\n2026-03,$1500.50\n", nil, "Line chart of revenue by month, 2026-01 to 2026-03: $1,200 to $1,500.5, low $900 in 2026-02."},
		{"month,a\n2026-01,5\n2026-02,5\n", nil, "Line chart of a by month, 2026-01 to 2026-02: each 5."},
		// Past three series, three said and the rest counted.
		{"day,alpha,bravo,charlie,delta,echo\n2026-01-01,1,2,3,4,5\n2026-01-02,2,3,1,5,4\n2026-01-03,3,1,2,6,9\n", nil,
			"Line chart of 5 series by day, 2026-01-01 to 2026-01-03. alpha: 1 to 3. bravo: 2 to 1, high 3 in 2026-01-02. charlie: 3 to 2, low 1 in 2026-01-02. And 2 more series."},
		// No plain sentence: the type, what by what, and how many.
		{months, []string{"--split"}, "Line chart of revenue and costs by month in 2 panels, 2026-01 to 2026-05."},
		{months, []string{"--type", "scatter", "-x", "revenue", "-y", "costs"}, "Scatter chart of costs by revenue, 5 points."},
		{"day,9,10,11\nMon,1,2,3\nTue,4,5,6\n", []string{"--type", "heatmap"}, "Heatmap of 9, 10 and 11 by day, 2 by 3 cells."},
		{flows, []string{"--type", "sankey"}, "Sankey chart of amount by from and to, 4 flows between 5 names."},
		{answers, []string{"--type", "likert"}, "Likert chart of 2 questions (Easy to use and Fast): each a bar of the shares of its answers, Disagree to Strongly agree, of 4 rows."},
	} {
		r := csvIn(tc.csv, tc.args...)
		if got := descriptionOf(t, r); r.code != 0 || got != tc.want {
			t.Errorf("%q %v: exit %d\n got %q\nwant %q", tc.csv, tc.args, r.code, got, tc.want)
		}
	}
}

// A description is 200 characters at most: series left out whole from
// the end, and no word cut.
func TestACSVDescriptionFitsInTwoHundredCharacters(t *testing.T) {
	long := func(n int) string { return fmt.Sprintf("a long name for the series of column %d of this file", n) }
	csv := "day," + long(1) + "," + long(2) + "\n2026-01-01,1000000,2000000\n2026-01-02,2500000,1000000\n2026-01-03,3000000,2000000\n"
	got := descriptionOf(t, csvIn(csv))
	want := "Line chart of " + long(1) + " and " + long(2) + " by day, 2026-01-01 to 2026-01-03. And 2 more series."
	if got != want || utf8.RuneCountInString(got) > altMost {
		t.Errorf("got %d: %q\nwant %q", utf8.RuneCountInString(got), got, want)
	}
	csv = "day," + long(1) + "," + long(2) + "," + long(3) + "\n2026-01-01,1,2,3\n2026-01-02,2,3,4\n"
	got = descriptionOf(t, csvIn(csv))
	if n := utf8.RuneCountInString(got); n > altMost || !strings.HasSuffix(got, "…") || !strings.HasPrefix(got, "Line chart of "+long(1)+", ") {
		t.Errorf("got %d: %q", n, got)
	}
	whole := "Line chart of " + long(1) + ", " + long(2) + " and " + long(3) + " by day, 2026-01-01 to 2026-01-02."
	if !strings.HasPrefix(whole, strings.TrimSuffix(got, "…")+" ") {
		t.Errorf("a word cut: %q", got)
	}
}

// A description written by hand is kept: --set's, and an --over file's.
// One csv wrote in an --over file says that file's numbers, and is left
// out as its data is, for csv's of the CSV it is given.
func TestCSVKeepsADescriptionWrittenByHand(t *testing.T) {
	const regions = "region,revenue\nNorth,7\nSouth,20\nEast,31\nWest,42\nCentral,15\n"
	if got := descriptionOf(t, csvIn(regions, "--set", "aria.label.description=Mine.")); got != "Mine." {
		t.Errorf("--set: %q", got)
	}
	dir := t.TempDir()
	own := dir + "/own.json"
	if err := os.WriteFile(own, []byte(`{"aria":{"label":{"description":"Revenue by region, by hand."}}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := descriptionOf(t, csvIn(regions, "--over", own)); got != "Revenue by region, by hand." {
		t.Errorf("--over a description by hand: %q", got)
	}
	saved := dir + "/saved.json"
	if err := os.WriteFile(saved, []byte(csvIn(regions).stdout), 0o600); err != nil {
		t.Fatal(err)
	}
	r := csvIn("region,revenue\nNorth,9\nSouth,8\n", "--over", saved)
	if got := descriptionOf(t, r); got != "Bar chart of revenue by region, 2 bars: highest North 9, lowest South 8." ||
		!strings.Contains(r.stderr, "left out "+saved+"'s xAxis.data, description and data of 1 series: csv draws them from the CSV\n") {
		t.Errorf("--over csv's own: %q\n%s", got, r.stderr)
	}
}

// The description is the alt text of a link to the chart; a link it
// would take past the longest that reaches the server leaves it out,
// and keeps the alt text, so what made a link before still does.
func TestALinkLeavesOutADescriptionThatWouldNotFit(t *testing.T) {
	srv := serveRecorded(t)
	inTempDir(t, map[string]string{"r.json": csvIn("region,revenue\nNorth,7\nSouth,20\n").stdout})
	r := srv.chartshot("url", "r.json", "--markdown", "--no-check")
	if r.code != 0 || !strings.HasPrefix(r.stdout, "![Bar chart of revenue by region, 2 bars: highest South 20, lowest North 7.](") {
		t.Errorf("%+v", r)
	}

	said := strings.Repeat("A description that runs on. ", 7)
	data := []string{}
	option := func(described bool) []byte {
		o := `{"series":[{"type":"bar","data":[` + strings.Join(data, ",") + `]}]`
		if described {
			o += `,"aria":{"enabled":true,"label":{"description":"` + said + `"}}`
		}
		return []byte(o + "}")
	}
	base := api.DefaultBaseURL
	for n := 0; ; n++ {
		data = append(data, fmt.Sprint(1000+n))
		if _, ok := shortLink(base, api.Request{Option: option(false)}); !ok {
			data = data[:len(data)-1]
			break
		}
	}
	if _, ok := shortLink(base, api.Request{Option: option(true)}); ok {
		t.Fatal("the option with its description fits: no test")
	}
	link, rep := linkFor(base, api.Request{Option: option(true)}, "r.json")
	if want, _ := shortLink(base, api.Request{Option: option(false)}); rep != nil || link != want {
		t.Errorf("%v\n%s", rep, link)
	}

	for given, want := range map[string]string{
		`{"aria":{"enabled":true,"label":{"description":"x"}},"a":1}`:                       `{"a":1}`,
		`{"a":1,"aria":{"label":{"description":"x","other":2},"decal":{"show":true}}}`:      `{"a":1,"aria":{"label":{"other":2},"decal":{"show":true}}}`,
		`{"a":1,"aria":{"enabled":true,"decal":{"show":true},"label":{"description":"x"}}}`: `{"a":1,"aria":{"enabled":true,"decal":{"show":true}}}`,
		`{"a":1}`:                                "",
		`{"aria":{"enabled":true}}`:              "",
		`{"aria":{"label":{"description":"x"}}}`: `{}`,
	} {
		if got := withoutDescription([]byte(given)); string(got) != want || len(got) > 0 && !json.Valid(got) {
			t.Errorf("%s: %s, want %s", given, got, want)
		}
	}
}
