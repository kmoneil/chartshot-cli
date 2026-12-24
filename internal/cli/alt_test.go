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
		{months, nil, "Line chart of revenue and costs by month, Jan to May 2026. revenue: 10 to 16, low 3 in Mar 2026, high 20 in Apr 2026. costs: 8 to 12, low 7 in Mar 2026."},
		{months, []string{"-y", "revenue", "--type", "bar"}, "Bar chart of revenue by month, Jan to May 2026: 10 to 16, low 3 in Mar 2026, high 20 in Apr 2026."},
		{months, []string{"--type", "line-stacked"}, "Stacked area chart of revenue and costs by month, Jan to May 2026. revenue: 10 to 16, low 3 in Mar 2026, high 20 in Apr 2026. costs: 8 to 12, low 7 in Mar 2026."},
		// Names in no order: how many, the highest and the lowest.
		{regions, nil, "Bar chart of revenue by region, 5 bars: highest West 42, lowest North 7."},
		{regions, []string{"--type", "bar-horizontal"}, "Horizontal bar chart of revenue by region, 5 bars: highest West 42, lowest North 7."},
		{"region,revenue,costs\nNorth,7,3\nSouth,20,5\nEast,31,9\n", nil, "Bar chart of revenue and costs by region, 3 bars each. revenue: highest East 31, lowest North 7. costs: highest East 9, lowest North 3."},
		{regions, []string{"--type", "pie"}, "Pie chart of revenue by region, 5 slices: largest West 42, 37%."},
		// The number as its label writes it, unit and all.
		{"month,revenue\n2026-01,$1200\n2026-02,$900\n2026-03,$1500.50\n", nil, "Line chart of revenue by month, Jan to Mar 2026: $1,200 to $1,500.5, low $900 in Feb 2026."},
		{"month,a\n2026-01,5\n2026-02,5\n", nil, "Line chart of a by month, Jan to Feb 2026: each 5."},
		// Past three series, three said and the rest counted.
		{"day,alpha,bravo,charlie,delta,echo\n2026-01-01,1,2,3,4,5\n2026-01-02,2,3,1,5,4\n2026-01-03,3,1,2,6,9\n", nil,
			"Line chart of 5 series by day, 1–3 Jan 2026. alpha: 1 to 3. bravo: 2 to 1, high 3 on 2 Jan 2026. charlie: 3 to 2, low 1 on 2 Jan 2026. And 2 more series."},
		// No plain sentence: the type, what by what, and how many; a
		// sankey, how much leaves where the flows start, and its largest
		// flows (t350).
		// Panels, a heatmap and a scatter say their numbers too, as the
		// guide says each description does (t385).
		{months, []string{"--split"}, "Line chart of revenue and costs by month in 2 panels, Jan to May 2026. revenue: 10 to 16, low 3 in Mar 2026, high 20 in Apr 2026. costs: 8 to 12, low 7 in Mar 2026."},
		{months, []string{"--type", "scatter", "-x", "revenue", "-y", "costs"}, "Scatter chart of costs by revenue, 5 points: revenue 3 to 20, costs 7 to 12."},
		{"dose,a,b\n1,3,7\n2,5,9\n4,4,12\n", []string{"--type", "scatter"}, "Scatter chart of a and b by dose, 3 points each: dose 1 to 4. a: 3 to 5. b: 7 to 12."},
		{"day,9,10,11\nMon,1,2,3\nTue,4,5,6\n", []string{"--type", "heatmap"}, "Heatmap of 9, 10 and 11 by day, 2 by 3 cells: highest 6 (Tue, 11), lowest 1 (Mon, 9)."},
		{"true \\ predicted,cat,dog\ncat,40,3\ndog,7,50\n", []string{"--type", "heatmap"}, "Heatmap of cat and dog by true \\ predicted, 2 by 2 cells: highest 50 (true dog, predicted dog), lowest 3 (true cat, predicted dog)."},
		{"day,9,10\nMon,2,2\nTue,2,2\n", []string{"--type", "heatmap"}, "Heatmap of 9 and 10 by day, 2 by 2 cells: each 2."},
		{flows, []string{"--type", "sankey"}, "Sankey chart of amount by from and to, 4 flows between 5 names: 70 from Budget. Largest: Budget to People 50; People to Engineering 30; People to Sales 20."},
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
	want := "Line chart of " + long(1) + " and " + long(2) + " by day, 1–3 Jan 2026."
	if got != want || utf8.RuneCountInString(got) > altMost {
		t.Errorf("got %d: %q\nwant %q", utf8.RuneCountInString(got), got, want)
	}
	// The third's name a word longer, now that its days are 1–2 Jan 2026.
	third := long(3) + " again"
	csv = "day," + long(1) + "," + long(2) + "," + third + "\n2026-01-01,1,2,3\n2026-01-02,2,3,4\n"
	got = descriptionOf(t, csvIn(csv))
	if n := utf8.RuneCountInString(got); n > altMost || !strings.HasSuffix(got, "…") || !strings.HasPrefix(got, "Line chart of "+long(1)+", ") {
		t.Errorf("got %d: %q", n, got)
	}
	whole := "Line chart of " + long(1) + ", " + long(2) + " and " + third + " by day, 1–2 Jan 2026."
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

// A place along x is said with the word it takes: on a day, at a time of
// day or a number, in a month, a year or a name. 'high 2,614 in
// 2026-06-15' read wrong (t350).
func TestADescriptionSaysOnADayAndAtATime(t *testing.T) {
	for csv, want := range map[string]string{
		"day,a\n2026-06-01,1\n2026-06-15,9\n2026-06-29,2\n":                              "high 9 on 15 Jun 2026.",
		"day,a\n01.06.2026,1\n15.06.2026,9\n29.06.2026,2\n":                              "high 9 on 15 Jun 2026.",
		"at,a\n2026-06-15 08:00,1\n2026-06-15 09:00,9\n2026-06-15 10:00,2\n":             "high 9 at 2026-06-15 09:00.",
		"hour,a\n08:00,1\n09:00,9\n10:00,2\n":                                            "high 9 at 09:00.",
		"dose,a\n0.5,1\n1,9\n2,2\n":                                                      "high 9 at 1.",
		"month,a\n2026-05,1\n2026-06,9\n2026-07,2\n":                                     "high 9 in Jun 2026.",
		"month,a\nMay,1\nJun,9\nJul,2\n":                                                 "high 9 in Jun.",
		"year,a\n2024,1\n2025,9\n2026,2\n":                                               "high 9 in 2025.",
		"day,a,b\n2026-06-01,1,5\n2026-06-15,9,5\n2026-06-29,2,5\n":                      "a: 1 to 2, high 9 on 15 Jun 2026. b: each 5.",
		"day,a\n2026-06-01,\n2026-06-15,9\n2026-06-29,\n":                                ": 9 on 15 Jun 2026.",
		"at,a\n2026-06-15T08:00:00Z,1\n2026-06-15T09:00:00Z,9\n2026-06-15T10:00:00Z,2\n": "high 9 at 2026-06-15T09:00:00Z.",
	} {
		if got := descriptionOf(t, csvIn(csv)); !strings.HasSuffix(got, want) {
			t.Errorf("%q:\n got %q\nwant it to end %q", csv, got, want)
		}
	}
}

// Each series is said short, its low and high left out from the last
// back, before one is left out whole: the third of three was 'And 1
// more series.' for want of room its neighbours' highs took (t350).
func TestADescriptionShortensEachSeriesBeforeLeavingOneOut(t *testing.T) {
	const downloads = "week,Linux,macOS,Windows\n2026-01-05,570,365,900\n2026-03-02,800,500,1100\n2026-06-15,2614,1954,2000\n2026-06-29,1947,1183,1700\n"
	want := "Line chart of Linux, macOS and Windows by week, 5 Jan – 29 Jun 2026. Linux: 570 to 1,947, high 2,614 on 15 Jun 2026. macOS: 365 to 1,183, high 1,954 on 15 Jun 2026. Windows: 900 to 1,700."
	if got := descriptionOf(t, csvIn(downloads)); got != want {
		t.Errorf("\n got %q\nwant %q", got, want)
	}

	lead := strings.Repeat("x", 150) + "."
	parts := []altPart{{" a: 1 to 2, high 99.", " a: 1 to 2."}, {" b: 1 to 2, high 99.", " b: 1 to 2."}, {" c: 1 to 2, high 99.", " c: 1 to 2."}}
	if got := altFitted(lead, parts); got != lead+" a: 1 to 2, high 99. b: 1 to 2. c: 1 to 2." {
		t.Errorf("the first in full, the rest short: %q", got)
	}
	lead = strings.Repeat("x", 165) + "."
	if got := altFitted(lead, parts); got != lead+" a: 1 to 2. b: 1 to 2. c: 1 to 2." {
		t.Errorf("each short: %q", got)
	}
	lead = strings.Repeat("x", 175) + "."
	if got := altFitted(lead, parts); got != lead+" a: 1 to 2. b: 1 to 2." {
		t.Errorf("two fit of three the lead names: %q", got)
	}
	if got := altFitted(lead, append(parts, parts...)); got != lead+" And 6 more series." {
		t.Errorf("none fits, of more than a lead names: %q", got)
	}
	if got := altFittedAs(strings.Repeat("x", 150)+".", parts, "box", "boxes"); !strings.HasSuffix(got, " c: 1 to 2.") {
		t.Errorf("all three fit: %q", got)
	}
	if got := altFittedAs(strings.Repeat("x", 170)+".", parts, "box", "boxes"); !strings.HasSuffix(got, ". a: 1 to 2. And 2 more boxes.") {
		t.Errorf("a treemap's boxes: %q", got)
	}
	if got := descriptionOf(t, csvIn("path,KB\na,5\nb,4\nc,3\nd,2\ne,1\n", "--type", "treemap")); !strings.HasSuffix(got, " And 2 more boxes.") {
		t.Errorf("a treemap's boxes are not series: %q", got)
	}
}

// A chart against a target or a limit says which places miss it, after
// its lead and before its series, its numbers as its labels write them:
// a chart of spending against its plan said its series' ends and high,
// and nothing of the red bars it was drawn for (t350).
func TestADescriptionSaysWhatMissesItsTarget(t *testing.T) {
	const spend = "month,spend,plan\n2026-01,48200,55000\n2026-02,57300,55000\n2026-03,71400,55000\n2026-04,58700,56000\n2026-05,54300,56000\n"
	const ends = "Bar chart of spend by month, Jan to May 2026: 48,200 to 54,300, high 71,400 in Mar 2026."
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"--limit", "plan"}, "Bar chart of spend and plan by month, Jan to May 2026. 3 of 5 over plan: Feb 2026, Mar 2026 and Apr 2026. spend: 48,200 to 54,300, high 71,400 in Mar 2026. plan: 55,000 to 56,000."},
		{[]string{"-y", "spend", "--limit", "56000"}, ends + " 3 of 5 over the limit of 56,000: Feb 2026, Mar 2026 and Apr 2026."},
		{[]string{"-y", "spend", "--limit", "80000"}, ends + " None of the 5 over the limit of 80,000."},
		{[]string{"-y", "spend", "--limit", "50000,60000"}, ends + " 2 of 5 outside 50,000 to 60,000: Jan 2026 and Mar 2026."},
		{[]string{"-y", "spend", "--target", "50000"}, ends + " 1 of 5 under the target of 50,000: Jan 2026."},
		{[]string{"-y", "spend", "--limit", "50000"}, ends + " 4 of 5 over the limit of 50,000: Feb 2026, Mar 2026, Apr 2026 and 1 more."},
	} {
		if got := descriptionOf(t, csvIn(spend, tc.args...)); got != tc.want {
			t.Errorf("%v:\n got %q\nwant %q", tc.args, got, tc.want)
		}
	}
	if got := descriptionOf(t, csvIn("m,a\nJan,1\nFeb,9\n")); strings.Contains(got, " of 2 ") {
		t.Errorf("no target, nothing said of one: %q", got)
	}
}

// A sankey says how much leaves the names its flows start at, and its
// largest flows, as many as fit, in amounts as its labels write them: it
// said 12 flows between 13 names, and no euro (t350).
func TestASankeyDescriptionSaysItsAmounts(t *testing.T) {
	for _, tc := range []struct{ csv, want string }{
		{"from,to,n\nSalary,Account,3000\nBonus,Account,500\nAccount,Rent,1200\nAccount,Savings,900\n",
			"Sankey chart of n by from and to, 4 flows between 5 names: 3,500 from Salary and Bonus. Largest: Salary to Account 3,000; Account to Rent 1,200; Account to Savings 900."},
		{"from,to,n\na,b,5\n", "Sankey chart of n by from and to, 1 flow between 2 names: 5 from a."},
		{"from,to,n\na,x,1\nb,x,2\nc,x,3\nd,x,4\n", "Sankey chart of n by from and to, 4 flows between 5 names: 10 from 4 names. Largest: d to x 4; c to x 3; b to x 2."},
		// As many of the largest as fit: two of three here.
		{"Quelle;Ziel;Summe\nStadthaushalt 2027;Schulen;310.000,00 €\nStadthaushalt 2027;Straßen;145.500,00 €\nSchulen;Gehälter;225.000,00 €\nSchulen;Gebäude;85.000,00 €\nStraßen;Winterdienst;61.000,00 €\n",
			"Sankey chart of Summe by Quelle and Ziel, 5 flows between 6 names: 455.500 € from Stadthaushalt 2027. Largest: Stadthaushalt 2027 to Schulen 310.000 €; Schulen to Gehälter 225.000 €."},
	} {
		got := descriptionOf(t, csvIn(tc.csv, "--type", "sankey"))
		if got != tc.want || utf8.RuneCountInString(got) > altMost {
			t.Errorf("%q:\n got %q\nwant %q", tc.csv, got, tc.want)
		}
	}
}

// A forest plot is described as one: its rows, each with its interval,
// against the line, those lying wholly to one side of it with their
// numbers, and how many cross it (t416). It was a horizontal bar chart
// whose highest point, the least certain, was its headline.
func TestCSVDescribesAForestPlotByItsIntervals(t *testing.T) {
	const ab = "comparison,lift,low,high\nA: visits,1.2,-2.0,4.1\nB: sign-ups,12.4,8.0,17.0\nC: paying,20.4,-9.3,59.9\nD: churn,-4.1,-6.0,-2.2\n"
	o := optionOf(t, csvIn(ab, "--type", "bar-horizontal", "--low", "low", "--high", "high", "--target", "0", "--unit", "%"))
	want := "Forest plot of lift by comparison, 4 rows, each with its interval, against 0%, 2 crossing it. B: sign-ups lies wholly over 0%: 12.4%, 8% to 17%. D: churn lies wholly under 0%: -4.1%, -6% to -2.2%."
	if got := path(t, o, "aria", "label", "description"); got != want {
		t.Errorf("got  %v\nwant %s", got, want)
	}
	o = optionOf(t, csvIn("comparison,lift,low,high\nA,1.2,-2.0,4.1\nC,20.4,-9.3,59.9\n", "--low", "low", "--high", "high", "--target", "0"))
	if got := path(t, o, "aria", "label", "description"); got != "Forest plot of lift by comparison, 2 rows, each with its interval, against 0: every interval crosses it." {
		t.Errorf("all crossing: %v", got)
	}
}

// What --mark draws is said in the description, each mark's name and
// where it stands (t416): the releases a chart of downloads was drawn to
// show were in no word of it.
func TestCSVDescriptionSaysWhatIsMarked(t *testing.T) {
	const weeks = "week,downloads\n2026-01-05,570\n2026-03-02,900\n2026-06-15,2614\n2026-06-29,1947\n"
	o := optionOf(t, csvIn(weeks, "--mark", "2026-03-02=v1.0", "--mark", "2026-06-15=v1.1", "--mark", "2026-01-05/2026-01-12=outage", "--mark", "2026-06-29"))
	got, _ := path(t, o, "aria", "label", "description").(string)
	if !strings.HasSuffix(got, " Marked: v1.0 (2026-03-02), v1.1 (2026-06-15) and outage (2026-01-05 to 2026-01-12).") {
		t.Errorf("got %s", got)
	}
	o = optionOf(t, csvIn(weeks))
	if got, _ := path(t, o, "aria", "label", "description").(string); strings.Contains(got, "Marked") {
		t.Errorf("unmarked: %s", got)
	}
}

// A description writes numbers and dates as the axis does, in the
// chart's locale, where the labels keep the file's way (t439): an
// English chart was described as 'Betrag: 156.733,16 € to 137.590,62 €',
// its months as the file has them (2026-01, where the axis said Jan).
// A title given leads it; csv's own does not.
func TestADescriptionFollowsTheAxisAndItsTitle(t *testing.T) {
	const betrag = "Monat;Betrag\n2026-01;156.733,16 €\n2026-02;140.002,50 €\n2026-03;137.590,62 €\n"
	for locale, want := range map[string]string{
		"":   "Line chart of Betrag by Monat, Jan to Mar 2026: €156,733.16 to €137,590.62.",
		"de": "Line chart of Betrag by Monat, Jan to Mrz 2026: 156.733,16 € to 137.590,62 €.",
		"fr": "Line chart of Betrag by Monat, Jan to Mars 2026: 156\u00a0733,16 € to 137\u00a0590,62 €.",
	} {
		args := []string{}
		if locale != "" {
			args = []string{"--locale", locale}
		}
		if got := descriptionOf(t, csvIn(betrag, args...)); got != want {
			t.Errorf("--locale %q: %q, want %q", locale, got, want)
		}
	}
	if got := descriptionOf(t, csvIn(betrag, "--title", "Umsatz 2026")); !strings.HasPrefix(got, "Umsatz 2026. Line chart of Betrag by Monat,") {
		t.Errorf("titled: %q", got)
	}
	const flows = "Von,Nach,Betrag\nA,B,1200\nA,C,800\n"
	if got := descriptionOf(t, csvIn(flows, "--type", "sankey", "--title", "Geldfluss")); !strings.HasPrefix(got, "Geldfluss. Sankey chart of Betrag by Von and Nach") {
		t.Errorf("a sankey titled: %q", got)
	}
}
