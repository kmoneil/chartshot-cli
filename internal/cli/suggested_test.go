package cli

import (
	"fmt"
	"strings"
	"testing"

	"github.com/kmoneil/chartshot-cli/internal/shell"
)

// A file's or a column's name in a command or an option that is suggested
// is one word of it: a name with a space, pasted, was two (t577).
func TestASuggestedNameIsOneWord(t *testing.T) {
	rows := func(header string, n int, row func(i int) string) string {
		var b strings.Builder
		b.WriteString(header + "\n")
		for i := range n {
			b.WriteString(row(i) + "\n")
		}
		return b.String()
	}
	minute := func(i int) string { return fmt.Sprintf("2026-01-01 %02d:%02d", i/60, i%60) }
	for _, tc := range []struct {
		csv  string
		args []string
		// option and its word, as they are to be pasted.
		option, word string
	}{
		{rows("month,big one,it's small", 6, func(i int) string { return fmt.Sprintf("2026-%02d,%d,%d", i+1, 900000+i*7000, i+3) }), []string{"--rolling", "2"}, "-y ", "big one"},
		{rows("month,big one,it's small", 6, func(i int) string { return fmt.Sprintf("2026-%02d,%d,%d", i+1, 900000+i*7000, i+3) }), []string{"--rolling", "2"}, "-y ", "it's small"},
		{rows("at,Sensor 1", 200, func(i int) string {
			v := i*37%91 + 100
			if i >= 60 && i < 120 {
				v = 42
			}
			return fmt.Sprintf("%s,%d", minute(i), v)
		}), nil, "--missing ", "Sensor 1=2026-01-01 01:00/2026-01-01 01:59"},
		{rows("day,team name,room,v", 9, func(i int) string { return fmt.Sprintf("2026-01-0%d,team %d,room %d,%d", i/3+1, i%3, i%3, i+1) }), nil, "--by ", "team name"},
		{rows("is it,score", 8, func(i int) string { return fmt.Sprintf("%s,0.%d", []string{"not spam", "a spam"}[i%2], i+1) }), []string{"--type", "roc", "-x", "is it"}, "--positive ", "a spam"},
	} {
		r := csvIn(tc.csv, tc.args...)
		if want := tc.option + shell.Word(tc.word); !strings.Contains(r.stderr, want) {
			t.Errorf("%q: want %s in\n%s", tc.args, want, r.stderr)
		}
	}
	// A line too long for a link.
	inTempDir(t, map[string]string{"my line.json": `{"xAxis":{},"yAxis":{},"series":[{"type":"line","data":[` + strings.Repeat("1,9,4,7,", 2000) + `1]}]}`})
	if r := chartshot("url", "my line.json", "--no-check"); !strings.Contains(r.stderr, "`chartshot thin "+shell.Word("my line.json")+" -n ") {
		t.Errorf("url: %s", r.stderr)
	}
}
