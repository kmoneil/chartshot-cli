package cli

import "testing"

// A series' labels are one format where it prints what each bar's text
// did (t516), so a value edited in the JSON keeps its label right; each
// bar keeps its own text where the server's format might not print the
// same: a file or a locale that writes 1.234,5, a number that rounds
// from halfway, and along dates, where {c} is a pair.
func TestCSVLabelsAreOneFormatWhereItPrintsTheSame(t *testing.T) {
	label := func(csv string, args ...string) (string, string) {
		t.Helper()
		o := chartOf(optionOf(t, csvIn(csv, append([]string{"--type", "bar", "--labels"}, args...)...)))
		format, _ := path(t, o, "series", 0, "label").(map[string]any)["formatter"].(string)
		return format, jsonOf(path(t, o, "series", 0, "data"))
	}
	for _, c := range []struct {
		csv          string
		args         []string
		format, data string
	}{
		{"k,v\nA,1234.5\nB,987\n", nil, "{c:,.1~f}", "[1234.5,987]"},
		{"k,v\nA,1234.5\nB,987\n", []string{"--unit", "$"}, "${c:,.1~f}", "[1234.5,987]"},
		{"k,v\nA,1234\nB,987\n", []string{"--unit", "ms"}, "{c:,.0f} ms", "[1234,987]"},
		// As {c} prints them: no format.
		{"k,v\nA,12\nB,7.5\n", nil, "", "[12,7.5]"},
		// A locale that writes 1.234,5, and a file that does.
		{"k,v\nA,1234.5\nB,987\n", []string{"--locale", "de"}, "", `[{"label":{"formatter":"1,234.5"},"value":1234.5},{"label":{"formatter":"987"},"value":987}]`},
		{"k;v\nA;1.234,5\nB;987\n", nil, "", `[{"label":{"formatter":"1.234,5"},"value":1234.5},{"label":{"formatter":"987"},"value":987}]`},
		// Along dates.
		{"d,v\n2026-01-05,1234\n2026-01-06,2345\n", nil, "", `[{"label":{"formatter":"1,234"},"value":[1767571200000,1234]},{"label":{"formatter":"2,345"},"value":[1767657600000,2345]}]`},
	} {
		if format, data := label(c.csv, c.args...); format != c.format || data != c.data {
			t.Errorf("%q %v: %q %s", c.csv, c.args, format, data)
		}
	}
	// From halfway: 2.25 to one place is 2.3 by one way and 2.2 by another.
	p := csvPlot{t: &csvTable{header: []string{"k", "v"}}, kind: "bar"}
	if got := p.labelFormat(1, compact{1234.5, 2.25}, 1, true); got != "" {
		t.Errorf("from halfway: %q", got)
	}
	if got := p.labelFormat(1, compact{1234.5, 2.2}, 1, true); got != "{c:,.1f}" {
		t.Errorf("whole: %q", got)
	}
	if got := p.labelFormat(1, compact{-0.001, 2.2}, 1, true); got != "" {
		t.Errorf("a 0 under 0: %q", got)
	}
	for template, want := range map[string]string{"{c:,.1f}": "1,234.5 2.0", "${c:,.2~f}": "$1,234.5 $2", "{c} kg": "1234.5 kg 2 kg"} {
		if got := templateText(template, 1234.5) + " " + templateText(template, 2); got != want {
			t.Errorf("%s: %s", template, got)
		}
	}
}
