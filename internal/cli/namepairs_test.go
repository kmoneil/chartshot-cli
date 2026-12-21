package cli

import (
	"strings"
	"testing"
)

// A comma in --name's new name is the name's (t475): --name 'temp=Cold,
// room' was refused for a pair ` room`. A column after a comma with no =
// is still a pair unfinished.
func TestCSVNameTakesAComma(t *testing.T) {
	const wide = "d,temp,hum\n2026-01-01,1,2\n2026-01-02,3,4\n"
	const long = "d,who,temp,hum\n2026-01-01,a,1,2\n2026-01-02,a,3,4\n2026-01-01,b,1,2\n2026-01-02,b,3,4\n"
	names := func(r result) string {
		t.Helper()
		var out []string
		for _, s := range path(t, chartOf(optionOf(t, r)), "series").([]any) {
			out = append(out, s.(map[string]any)["name"].(string))
		}
		return strings.Join(out, "|")
	}
	if got := names(csvIn(wide, "--name", "temp=Cold, room,hum=Air, outside, dry")); got != "Cold, room|Air, outside, dry" {
		t.Errorf("wide: %s", got)
	}
	if got := names(csvIn(long, "--by", "who", "-y", "temp,hum", "--name", "temp=Cold, room")); got != "Cold, room|hum|Cold, room|hum" {
		t.Errorf("in panels: %s", got)
	}
	for _, pairs := range []string{"temp=Cold,hum", "temp=Cold,", "temp"} {
		if r := csvIn(wide, "--name", pairs); r.code != exitUsage || !strings.Contains(r.stderr, "--name takes COLUMN=NAME, and was given `") {
			t.Errorf("%s: %+v", pairs, r)
		}
	}
}

// --log with no axis before another option says so (t475): -o was read
// as the axis, and x.png refused as a second file.
func TestCSVLogTakesAnAxisAndNoOption(t *testing.T) {
	const wide = "d,temp\n1,1\n2,3\n"
	if r := csvIn(wide, "--log", "-o", "x.png"); r.code != exitUsage || !strings.Contains(r.stderr, "option `--log` does not take \"-o\": it takes the axis, y, x or xy, or with --type parallel its columns") {
		t.Errorf("--log: %+v", r)
	}
	if r := csvIn(wide, "--log", "y", "--type", "line"); r.code != 0 || !strings.Contains(r.stdout, `"type": "log"`) {
		t.Errorf("--log y: %+v", r)
	}
}
