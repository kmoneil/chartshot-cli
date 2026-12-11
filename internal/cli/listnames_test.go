package cli

import (
	"strings"
	"testing"
)

// A name with a comma in it, as a spreadsheet writes "Boise, ID" in a
// header, is found by every option that takes names after commas, alone
// or among others, with nothing quoted (t220). --highlight "Boise, ID"
// looked for Boise and for ID, and the refusal suggested what was typed.
func TestCSVNamesWithACommaInThem(t *testing.T) {
	metros := "year,\"Boise, ID\",\"Detroit, MI\",Austin\n2020,10,20,30\n2021,12,18,33\n2022,15,17,35\n"
	series := func(o map[string]any) string {
		var names []string
		for _, s := range path(t, o, "series").([]any) {
			names = append(names, s.(map[string]any)["name"].(string))
		}
		return strings.Join(names, "|")
	}
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"-y", "Boise, ID"}, "Boise, ID"},
		{[]string{"-y", "Boise, ID,Austin"}, "Boise, ID|Austin"},
		{[]string{"-y", "Austin,Detroit, MI,Boise, ID"}, "Austin|Detroit, MI|Boise, ID"},
		{[]string{"-y", "Austin", "-y", "Boise, ID"}, "Austin|Boise, ID"},
		{[]string{"--name", "Boise, ID=Boise,Detroit, MI=Detroit"}, "Boise|Detroit|Austin"},
		{[]string{"--ratio", "Boise, ID/Detroit, MI"}, "Boise, ID / Detroit, MI"},
	} {
		r := csvIn(metros, c.args...)
		if r.code != 0 {
			t.Errorf("%q: exit %d, %s", c.args, r.code, r.stderr)
			continue
		}
		if got := series(optionOf(t, r)); got != c.want {
			t.Errorf("%q: series %s, want %s", c.args, got, c.want)
		}
	}
	r := csvIn(metros, "--highlight", "Boise, ID,Austin")
	if o := optionOf(t, r); r.code != 0 || path(t, o, "series", 1, "itemStyle", "color") == nil || path(t, o, "series", 0, "itemStyle") != nil {
		t.Errorf("--highlight: exit %d, %s\n%s", r.code, jsonOf(path(t, o, "series")), r.stderr)
	}
	if r := csvIn(metros, "--scale", "Detroit, MI=2"); !strings.Contains(r.stderr, "chartshot csv: Detroit, MI is multiplied by 2 (--scale)\n") {
		t.Errorf("--scale: %s", r.stderr)
	}
	// Names along x with commas: --order and --highlight on one series,
	// and --mark at a date written with one, and a band between two.
	cities := "city,people\n\"Boise, ID\",235\n\"Austin, TX\",975\n\"Detroit, MI\",633\n"
	if o := optionOf(t, csvIn(cities, "--order", "Detroit, MI,Boise, ID")); jsonOf(path(t, o, "xAxis", "data")) != `["Detroit, MI","Boise, ID","Austin, TX"]` {
		t.Errorf("--order: %s", jsonOf(path(t, o, "xAxis", "data")))
	}
	if r := csvIn(cities, "--highlight", "Austin, TX"); r.code != 0 {
		t.Errorf("--highlight along x: exit %d, %s", r.code, r.stderr)
	}
	days := "day,visits\n\"Nov 30, 2026\",5\n\"Dec 1, 2026\",7\n\"Dec 2, 2026\",6\n"
	for _, mark := range []string{"Dec 1, 2026=Launch, v2", "Nov 30, 2026/Dec 1, 2026=Outage"} {
		if r := csvIn(days, "--mark", mark); r.code != 0 || !strings.Contains(r.stdout, `"markLine"`) && !strings.Contains(r.stdout, `"markArea"`) {
			t.Errorf("--mark %q: exit %d, %s", mark, r.code, r.stderr)
		}
	}
	if r := csvIn(days, "--mark", "Dec 1, 2026=Launch, v2"); !strings.Contains(r.stdout, `"Launch, v2"`) {
		t.Errorf("--mark's label: %s", r.stdout)
	}
	// A name mistyped is split, and the suggestion says to give it whole.
	r = csvIn(metros, "--highlight", "Boise, IDX")
	if r.code != 1 || !strings.Contains(r.stderr, "did you mean `Boise, ID` (given whole, its comma and all)?") {
		t.Errorf("mistyped: exit %d, %s", r.code, r.stderr)
	}
}

// The commas between items are left as they are where no name has one,
// and a key is never made of a piece with an = in it.
func TestWithNameCommas(t *testing.T) {
	names := map[string]bool{"boise, id": true, "nov 30, 2026": true}
	for _, c := range []struct {
		values []string
		pairs  bool
		want   []string
	}{
		{[]string{"a,b"}, false, []string{"a", "b"}},
		{[]string{"Boise, ID"}, false, []string{"Boise, ID"}},
		{[]string{"Boise,ID"}, false, []string{"Boise", "ID"}},
		{[]string{"x,Boise, ID,y"}, false, []string{"x", "Boise, ID", "y"}},
		{[]string{"a=1,b=2"}, true, []string{"a=1", "b=2"}},
		{[]string{"Boise, ID=B,a=1"}, true, []string{"Boise, ID=B", "a=1"}},
		{[]string{"a=Boise, ID"}, true, []string{"a=Boise", " ID"}},
		{[]string{"Nov 30, 2026/Dec 2=x"}, true, []string{"Nov 30, 2026/Dec 2=x"}},
		{[]string{"a", "Boise, ID"}, false, []string{"a", "Boise, ID"}},
	} {
		got := splitList(withNameCommas(c.values, names, c.pairs))
		if strings.Join(got, "|") != strings.Join(c.want, "|") {
			t.Errorf("%q pairs %v: %q, want %q", c.values, c.pairs, got, c.want)
		}
	}
}
