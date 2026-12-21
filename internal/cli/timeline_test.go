package cli

import "testing"

// A timeline with no autoPlay plays its first option alone, which the
// server does not say (t477): stderr does, for a chart drawn played, and
// says which of two timelines is read.
func TestTimelineNoteSaysWhatDoesNotPlay(t *testing.T) {
	const steps = `"options":[{},{},{}]`
	for _, c := range []struct{ option, format, want string }{
		{`{"timeline":{"data":["a"]},` + steps + `}`, "gif", "race.json: only the first of its 3 options plays, as timeline has no autoPlay: --set timeline.autoPlay=true plays all 3"},
		{`{"baseOption":{"timeline":{}},` + steps + `}`, "apng", "race.json: only the first of its 3 options plays, as baseOption.timeline has no autoPlay: --set baseOption.timeline.autoPlay=true plays all 3"},
		{`{"timeline":{"autoPlay":true},"baseOption":{"timeline":{}},` + steps + `}`, "gif", "race.json: only the first of its 3 options plays, as baseOption.timeline has no autoPlay, which is read in place of the timeline at the top: leave it out"},
		{`{"timeline":{"autoPlay":true},` + steps + `}`, "gif", ""},
		{`{"timeline":{},` + steps + `}`, "png", ""},
		{`{"timeline":{},"options":[{}]}`, "gif", ""},
		{`{"series":[]}`, "gif", ""},
		{`{"timeline":[],` + steps + `}`, "gif", ""},
	} {
		got := timelineNote("race.json", []byte(c.option), c.format)
		if c.want == "" && got != nil || c.want != "" && (len(got) != 1 || got[0] != c.want) {
			t.Errorf("%s as %s: %q", c.option, c.format, got)
		}
	}
	// Said where a chart is drawn, checked and linked to.
	inTempDir(t, map[string]string{"race.json": `{"timeline":{},` + steps + `}`})
	srv := serveRecorded(t, "validate_clean")
	for _, args := range [][]string{{"validate", "race.json", "--gif"}, {"url", "race.json", "--gif"}} {
		if r := srv.chartshot(args...); r.stderr != "chartshot "+args[0]+": race.json: only the first of its 3 options plays, as timeline has no autoPlay: --set timeline.autoPlay=true plays all 3\n" {
			t.Errorf("%v: %+v", args, r)
		}
	}
}
