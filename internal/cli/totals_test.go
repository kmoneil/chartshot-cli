package cli

import (
	"strings"
	"testing"
)

// --totals writes each side's total at its end of a Likert chart's bars
// (t201): the audience added the parts up to read '57% disagree'.
func TestCSVLikertWritesEachSidesTotalAtItsEnd(t *testing.T) {
	const answers = "id,Q\n1,Strongly disagree\n2,Disagree\n3,Disagree\n4,Neutral\n5,Agree\n"
	o := optionOf(t, csvIn(answers, "--type", "likert", "--totals"))
	series := path(t, o, "series").([]any)
	against, forSide := series[len(series)-2].(map[string]any), series[len(series)-1].(map[string]any)
	// 20% and 40% against, 20% for; the middle's 20% in neither.
	if got := jsonOf(against["data"]); got != `[{"label":{"formatter":"60%"},"value":-0.001}]` {
		t.Errorf("against: %s", got)
	}
	if got := jsonOf(forSide["data"]); got != `[{"label":{"formatter":"20%"},"value":0.001}]` {
		t.Errorf("for: %s", got)
	}
	if jsonOf(against["label"]) != `{"color":"#b8540a","fontSize":11,"fontWeight":"bold","position":"left","show":true}` || jsonOf(against["itemStyle"]) != `{"color":"rgba(0,0,0,0)"}` {
		t.Errorf("against's look: %s", jsonOf(against))
	}
	// Not in the legend, which names the answers; and the axis is wider
	// for them, its ends past the bars by the room a total takes.
	if strings.Contains(jsonOf(path(t, o, "legend")), "total") {
		t.Errorf("legend: %s", jsonOf(path(t, o, "legend")))
	}
	plain := optionOf(t, csvIn(answers, "--type", "likert"))
	if path(t, o, "xAxis", "min").(float64) >= path(t, plain, "xAxis", "min").(float64) {
		t.Errorf("no room: %v and %v", path(t, o, "xAxis", "min"), path(t, plain, "xAxis", "min"))
	}
	if len(path(t, plain, "series").([]any)) != len(series)-2 {
		t.Error("without --totals, the totals' series")
	}
	if r := csvIn(answers, "--totals"); r.code == 0 || !strings.Contains(r.stderr, "--totals writes each side's total at the ends of a Likert chart's bars: give --type likert") {
		t.Errorf("not a Likert chart: %s", r.stderr)
	}
}

// --sort orders a Likert chart's bars by the share for less the share
// against, and stderr says so (t201): frontend sat above devops, though
// devops had more for and less against, as a reader took it for the
// share against.
func TestCSVLikertSaysWhatSortOrdersBy(t *testing.T) {
	const answers = "id,Docs,Builds\n1,Agree,Disagree\n2,Agree,Agree\n3,Disagree,Disagree\n"
	r := csvIn(answers, "--type", "likert", "--sort", "asc")
	if !strings.Contains(r.stderr, "chartshot csv: --sort asc orders the bars by the share of answers for less the share against, the most against first: Builds\n") {
		t.Errorf("stderr: %s", r.stderr)
	}
	if got := jsonOf(path(t, optionOf(t, r), "yAxis", "data")); got != `["Builds","Docs"]` {
		t.Errorf("order: %s", got)
	}
}

// A side's total is of the exact shares, rounded once, and --print lists
// it (t415): 1 Agree and 1 Strongly agree of 6 are 17% each, and their
// rounded sum said 34% of 2 of 6. --sort ranks by the exact shares too.
func TestCSVLikertTotalsAreOfTheCountsAndPrinted(t *testing.T) {
	const answers = "id,Docs\n1,Agree\n2,Strongly agree\n3,Disagree\n4,Disagree\n5,Disagree\n6,Disagree\n"
	o := optionOf(t, csvIn(answers, "--type", "likert", "--totals"))
	series := path(t, o, "series").([]any)
	if got := path(t, series[len(series)-1].(map[string]any), "data", 0, "label", "formatter"); got != "33%" {
		t.Errorf("for: %v", got)
	}
	r := csvIn(answers, "--type", "likert", "--totals", "--print")
	if want := "question  Disagree  Agree  Strongly agree  total against  total for\nDocs            67     17              17             67         33\n"; !strings.HasPrefix(r.stdout, want) {
		t.Errorf("--print:\n%s", r.stdout)
	}
	// Rounded, A's 29 for less 57 against and B's 27 less 55 tie at -28,
	// and A came first as the file has it; exact, B's -27.3 is more than
	// A's -28.6.
	const two = "id,A,B\n1,Strongly agree,Strongly agree\n2,Strongly agree,Strongly agree\n3,Disagree,Strongly agree\n" +
		"4,Disagree,Disagree\n5,Disagree,Disagree\n6,Disagree,Disagree\n7,Neutral,Disagree\n8,,Disagree\n9,,Disagree\n10,,Neutral\n11,,Neutral\n"
	o = optionOf(t, csvIn(two, "--type", "likert", "--sort", "desc"))
	if got := jsonOf(path(t, o, "yAxis", "data")); got != `["B","A"]` {
		t.Errorf("--sort: %s", got)
	}
}

// A file whose columns hold a survey's answers, drawn as csv draws a
// file, says --type likert draws them (t415): a bar per respondent was
// drawn, its questions left out unsaid.
func TestCSVSaysASurveysAnswersAreForLikert(t *testing.T) {
	const survey = "id,age,Docs are clear,CI is fast\n1,31,Agree,Disagree\n2,44,Strongly agree,Neutral\n3,29,Disagree,Agree\n"
	const hint = "Docs are clear and CI is fast hold answers on a scale, Strongly disagree to Strongly agree: --type likert draws each question as a bar of the shares of its answers"
	if r := csvIn(survey); r.code != 0 || !strings.Contains(r.stderr, "chartshot csv: "+hint+"\n") {
		t.Errorf("drawn: %s", r.stderr)
	}
	if r := csvIn(survey, "--type", "bar"); strings.Contains(r.stderr, "likert") {
		t.Errorf("--type asked: %s", r.stderr)
	}
	// Nor where -y names what to draw (t492).
	if r := csvIn(survey, "-y", "age"); r.code != 0 || strings.Contains(r.stderr, "likert") {
		t.Errorf("-y asked: %s", r.stderr)
	}
	if r := csvIn("id,Docs are clear,CI is fast\n1,Agree,Disagree\n2,Strongly agree,Neutral\n3,Disagree,Agree\n"); r.code == 0 || !strings.Contains(r.stderr, hint) {
		t.Errorf("nothing else to draw: %s", r.stderr)
	}
	// One answer is no scale: a column of Low alone is a column of names.
	if r := csvIn("id,n,level\n1,3,Low\n2,4,Low\n"); strings.Contains(r.stderr, "likert") {
		t.Errorf("one answer: %s", r.stderr)
	}
}

// --sort for and --sort against order a Likert chart's bars by one
// side's share, the most first, the middle answer in neither, as
// --totals writes them (t447): by favour alone the against figures read
// 70, 61, 63, 55, 40, unsorted. Q1 is 60 for and 40 against, Q2 40 and
// 0 with three in the middle, Q3 20 and 80. Elsewhere the words are
// refused.
func TestCSVLikertSortsByOneSide(t *testing.T) {
	const answers = "id,Q1,Q2,Q3\n1,Strongly agree,Agree,Disagree\n2,Strongly agree,Agree,Disagree\n" +
		"3,Strongly agree,Neither agree nor disagree,Disagree\n4,Strongly disagree,Neither agree nor disagree,Disagree\n" +
		"5,Strongly disagree,Neither agree nor disagree,Agree\n"
	for order, want := range map[string]string{"desc": `["Q2","Q1","Q3"]`, "for": `["Q1","Q2","Q3"]`, "against": `["Q3","Q1","Q2"]`} {
		r := csvIn(answers, "--type", "likert", "--sort", order)
		if got := jsonOf(path(t, optionOf(t, r), "yAxis", "data")); got != want {
			t.Errorf("--sort %s: %s, want %s", order, got, want)
		}
		if order != "desc" && !strings.Contains(r.stderr, "--sort "+order+" orders the bars by the share of answers "+order+", the middle answer in neither, the most first") {
			t.Errorf("--sort %s: %s", order, r.stderr)
		}
	}
	if r := csvIn("x,n\na,1\nb,2\n", "--sort", "for"); r.code != exitUsage || !strings.Contains(r.stderr, "--sort for orders a Likert chart's bars by the share of answers for, and --type likert was not given") {
		t.Errorf("not Likert: %s", r.stderr)
	}
}
