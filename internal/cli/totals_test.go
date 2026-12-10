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
