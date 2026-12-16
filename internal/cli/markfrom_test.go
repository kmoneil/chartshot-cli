package cli

import (
	"fmt"
	"strings"
	"testing"
)

// sales is a German export with a column of comments: a word or two on
// some months, as a finance export writes why a month went as it did.
const sales = "Monat;Umsatz;Kommentar\n2026-01;120;\n2026-02;135;Preiserhöhung\n2026-03;128;\n2026-04;90;Lieferengpass\n2026-05;140;\n2026-06;150;Neuer Kunde\n2026-07;152;Sommerpause beginnt\n2026-08;110;\n"

// --mark-from COLUMN carries a column of comments onto the chart (t294):
// each cell with words a mark at its row, as --mark writes one, and the
// column drawn as nothing else, nor said to be words the chart does not
// show. Words that would run into another mark's are left off, the
// first along x kept, and stderr names their lines, the width that
// gives each room and --footnote; at that width every one is drawn.
func TestCSVMarksFromAColumnOfComments(t *testing.T) {
	r := csvIn(sales, "--mark-from", "Kommentar")
	o := optionOf(t, r)
	want := fmt.Sprintf(`[{"name":"Preiserhöhung","xAxis":%d},{"name":"Lieferengpass","xAxis":%d},{"name":"Neuer Kunde","xAxis":%d}]`,
		msOf("2026-02-01"), msOf("2026-04-01"), msOf("2026-06-01"))
	if got := jsonOf(path(t, o, "series", 0, "markLine", "data")); got != want {
		t.Errorf("the marks:\n got %s\nwant %s", got, want)
	}
	if n := len(o["series"].([]any)); n != 1 || strings.Contains(r.stderr, "Kommentar has words") {
		t.Errorf("%d series; stderr %s", n, r.stderr)
	}
	if !strings.Contains(r.stderr, "chartshot csv: --mark-from Kommentar: 1 of 4 comments is left off at 600 wide, where its words would run into another mark's (line 8): -w 800 gives each room, or --footnote carries it under the chart\n") {
		t.Errorf("stderr %s", r.stderr)
	}
	wide := chartOf(optionOf(t, csvIn(sales, "--mark-from", "Kommentar", "-w", "800")))
	if got := path(t, wide, "series", 0, "markLine", "data").([]any); len(got) != 4 || !strings.Contains(jsonOf(got), "Sommerpause beginnt") {
		t.Errorf("-w 800: %s", jsonOf(got))
	}

	// On names along x, as on bars; with --mark's by hand beside them,
	// drawn whatever, a comment that would meet one left off.
	const months = "month,signups,note\nJan,120,\nFeb,150,launch\nMar,170,\nApr,160,price change\nMay,210,\nJun,230,\n"
	r = csvIn(months, "--type", "bar", "--mark-from", "note", "--mark", "Mar=Easter sale")
	want = `[{"name":"Easter sale","xAxis":"Mar"},{"name":"launch","xAxis":"Feb"},{"name":"price change","xAxis":"Apr"}]`
	if got := jsonOf(path(t, optionOf(t, r), "series", 0, "markLine", "data")); got != want {
		t.Errorf("names:\n got %s\nwant %s\n%s", got, want, r.stderr)
	}
	r = csvIn(months, "--type", "bar", "--mark-from", "note", "--mark", "Mar=a sale that runs all of March")
	if got := jsonOf(path(t, optionOf(t, r), "series", 0, "markLine", "data")); got != `[{"name":"a sale that runs all of March","xAxis":"Mar"}]` ||
		!strings.Contains(r.stderr, "2 of 2 comments are left off at 600 wide, where their words would run into another mark's (lines 3 and 5)") {
		t.Errorf("by hand first: %s\n%s", got, r.stderr)
	}

	// A long table's names have their comments at one month: one mark,
	// their words joined, one of them said once.
	const long = "month,region,sales,note\n2026-01,North,10,\n2026-01,South,12,\n2026-02,North,11,new shop\n2026-02,South,9,storm\n2026-03,North,14,\n2026-03,South,13,storm\n"
	o = chartOf(optionOf(t, csvIn(long, "--by", "region", "--mark-from", "note", "-w", "900")))
	want = fmt.Sprintf(`[{"name":"new shop; storm","xAxis":%d},{"name":"storm","xAxis":%d}]`, msOf("2026-02-01"), msOf("2026-03-01"))
	if got := jsonOf(path(t, o, "series", 0, "markLine", "data")); got != want {
		t.Errorf("a long table:\n got %s\nwant %s", got, want)
	}

	// A comment at a row not drawn is left off and said; one too long
	// for where it stands is too, however few there are.
	const shops = "shop,sales,note\nBerlin,120,\nHamburg,150,new\nMunich,170,\nCologne,90,closed\nBonn,210,\nEssen,230,\n"
	r = csvIn(shops, "--type", "bar", "--top", "3", "--mark-from", "note")
	if !strings.Contains(r.stderr, "--mark-from note: the comments on lines 3 and 5 are at rows not drawn, and are left off\n") {
		t.Errorf("--top 3: %s", r.stderr)
	}
	ends := "Monat;Umsatz;Kommentar\n2026-01;120;\n2026-02;135;\n2026-03;110;Ein sehr langer Kommentar am Ende der Reihe\n"
	r = csvIn(ends, "--mark-from", "Kommentar")
	if o := optionOf(t, r); o["series"].([]any)[0].(map[string]any)["markLine"] != nil ||
		!strings.Contains(r.stderr, "1 of 1 comments is left off at 600 wide, where its words would run past the chart's edge (line 4): --footnote carries it under the chart\n") {
		t.Errorf("past the edge: %s", r.stderr)
	}

	for argv, wantErr := range map[string]string{
		"--mark-from Notiz":                      "--mark-from names `Notiz`, and stdin has no column called that",
		"--mark-from Monat":                      "--mark-from names Monat, which is the x column",
		"--mark-from Kommentar -y Kommentar":     "-y draws Kommentar, and --mark-from writes its cells as marks",
		"--mark-from Kommentar --every quarter":  "--mark-from writes each comment at its row, and --every puts the rows into periods",
		"--mark-from Kommentar --type pie":       "--mark-from draws a line or a band at a place along x, and a pie has no x axis",
		"--mark-from Kommentar --type heatmap":   "--mark and --mark-from draw a line across a line or bars",
		"--mark-from Kommentar --type scatter":   "--mark-from takes a date or a name along x",
		"--mark-from Kommentar --count -x Monat": "the rows are counted into a row a name",
	} {
		if r := csvIn(sales, strings.Fields(argv)...); r.code != exitUsage || !strings.Contains(r.stderr, wantErr) {
			t.Errorf("%s: %+v\nwant %q", argv, r, wantErr)
		}
	}
}

// A long table's comment is of its row's name: in a panel for each name,
// drawn in that one alone, its words shown there, and written where the
// panel's own lines do not run through them (t348). West's comment was
// written on North's panel, its line across both, and North's peak ran
// through the words at the top of a line, where all were written.
func TestCSVMarksFromPanelsPutEachCommentInItsOwn(t *testing.T) {
	const regions = "month,region,sales,cost,note\n" +
		"2026-01,North,10,8,\n2026-01,West,12,9,\n" +
		"2026-02,North,11,8,\n2026-02,West,13,9,\n" +
		"2026-03,North,13,9,launch week\n2026-03,West,30,10,trade fair\n" +
		"2026-04,North,12,9,\n2026-04,West,14,10,\n" +
		"2026-05,North,12,9,\n2026-05,West,13,10,\n"
	for _, name := range []string{"", "West=Westen"} {
		// Each panel on its own scale, where North's line runs up
		// through its words; on the one --by gives (t367) it is low.
		args := []string{"-y", "sales,cost", "--by", "region", "--mark-from", "note", "--same-scale=false"}
		if name != "" {
			// A panel renamed is the same name's: its comment goes there.
			args = append(args, "--name", name)
		}
		r := csvIn(regions, args...)
		o := chartOf(optionOf(t, r))
		north := fmt.Sprintf(`[{"label":{"formatter":"{b}","position":"insideMiddleTop"},"name":"launch week","xAxis":%d}]`, msOf("2026-03-01"))
		west := fmt.Sprintf(`[{"label":{"formatter":"{b}","position":"insideMiddleTop","show":true},"name":"trade fair","xAxis":%d}]`, msOf("2026-03-01"))
		if got := jsonOf(path(t, o, "series", 0, "markLine", "data")); got != north {
			t.Errorf("%s North's panel:\n got %s\nwant %s", name, got, north)
		}
		if got := jsonOf(path(t, o, "series", 2, "markLine", "data")); got != west {
			t.Errorf("%s West's panel:\n got %s\nwant %s", name, got, west)
		}
		if strings.Contains(r.stderr, "left off") {
			t.Errorf("%s: %s", name, r.stderr)
		}
	}

	// Three lines of a panel, at its top, its middle and its foot where
	// the comment stands: it is left off, said, as a crowded one is.
	const three = "month,region,a,b,c,note\n" +
		"2026-01,North,10,5,1,\n2026-01,West,12,6,1,\n" +
		"2026-02,North,11,5,1,\n2026-02,West,30,15,1,a fair\n" +
		"2026-03,North,13,6,1,\n2026-03,West,14,7,1,\n"
	r := csvIn(three, "-y", "a,b,c", "--by", "region", "--mark-from", "note")
	if o := chartOf(optionOf(t, r)); path(t, o, "series", 3).(map[string]any)["markLine"] != nil {
		t.Errorf("drawn where the lines cross it: %s", jsonOf(path(t, o, "series", 3, "markLine")))
	}
	if !strings.Contains(r.stderr, "--mark-from note: the comment on line 5 is left off, where its panel's lines would run through its words wherever on its line they were written: --footnote carries it under the chart\n") {
		t.Errorf("stderr %s", r.stderr)
	}
}
