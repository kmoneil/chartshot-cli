package cli

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/kmoneil/chartshot-cli/internal/exitcode"
)

// A number csv works out past the largest there is is refused, by its row
// where it is one row's: +Inf went into the option, which was then no
// JSON, and was written on a tile (t567).
func TestCSVRefusesANumberPastTheLargest(t *testing.T) {
	const (
		table = "m,a,b\nx,1,1e-300\ny,1e307,2\nz,3,1e300\n"
		flows = "from,to,n\na,b,1e308\na,c,1e308\n"
	)
	for _, c := range []struct {
		in, args, detail string
	}{
		{table, "--scale a=100", "stdin, line 3: a's 1e307, multiplied by 100, is past the largest number there is"},
		{table, "--scale 100", "stdin, line 3: a's 1e307, multiplied by 100, is past the largest number there is"},
		{table, "-y b --rebase 100", "stdin, line 4: b's 1e300, as an index from 100 at 1e-300, is past the largest number there is"},
		{"m,a\nx,1e-310\ny,2\n", "--rebase 100", "stdin, line 2: a's 1e-310, as an index from 100 at 1e-310, is past the largest number there is"},
		{"m,a\nx,1e-300\nx,1e-300\ny,1e300\ny,-1e300\n", "--mean --low-high --rebase 100", "stdin: the numbers about a, as an index from 100 at 1e-300, are past the largest number there is"},
		{flows, "--type sankey", "stdin, line 3: the flows up to it add up past the largest number there is"},
		{flows, "--type waterfall", "stdin, line 3: the sizes of the steps up to it add up past the largest number there is"},
		{flows, "--type number", "stdin: the 2 rows of n add up past the largest number there is"},
		{flows, "--type number --mean", "stdin: the 2 rows of n add up past the largest number there is"},
	} {
		r := csvIn(c.in, strings.Fields(c.args)...)
		if r.code != exitcode.MalformedInput.Int() || r.stdout != "" || !strings.Contains(r.stderr, ": "+c.detail+" (invalid_csv)\nwrite the numbers in a larger unit") {
			t.Errorf("%s: exit %d, %q, want %s", c.args, r.code, r.stderr, c.detail)
		}
	}
	// What has room is drawn, a tile of the newest among it.
	for _, args := range []string{"-y a --scale 0.01", "-y a --scale 10", "-y b", "-y a --type number --last"} {
		if r := csvIn(table, strings.Fields(args)...); r.code != 0 || !json.Valid([]byte(r.stdout)) {
			t.Errorf("%s: exit %d, %s%s", args, r.code, r.stdout, r.stderr)
		}
	}
}

// Whatever type draws numbers near the largest, what csv writes is JSON.
func TestCSVWritesJSONOfTheLargestNumbers(t *testing.T) {
	for _, in := range []string{
		"m,a,b\n2026-01-01,1e308,1\n2026-01-02,1.5e308,1e-300\n2026-01-03,1.2e308,1e300\n",
		"m,g,a\n2026-01,p,1e308\n2026-01,q,1.5e308\n2026-02,p,1e308\n2026-02,q,1.2e308\n",
		"from,to,n\na,b,1e308\na,c,1e308\n",
	} {
		for _, kind := range csvTypes {
			for _, more := range []string{"", "--labels", "--mean", "--top 1", "--scale 100", "--rebase 1e9", "--every month", "--change"} {
				args := append([]string{"--type", kind}, strings.Fields(more)...)
				r := csvIn(in, args...)
				said := strings.ReplaceAll(r.stdout+r.stderr, "+,Inf", "Inf")
				if r.code > 5 || r.stdout != "" && !json.Valid([]byte(r.stdout)) || strings.Contains(said, "Inf") || strings.Contains(said, "NaN") {
					t.Errorf("%.12q %s: exit %d\n%s%s", in, args, r.code, r.stdout, r.stderr)
				}
			}
		}
	}
}

// A side no image has is refused before a file carries it (t567).
func TestCSVRefusesASizeNoImageHas(t *testing.T) {
	for _, c := range []struct{ flag, size, said string }{
		{"-w", "0", `option ` + "`-w`" + ` does not take "0": want pixels`},
		{"-w", "-5", `option ` + "`-w`" + ` does not take "-5": want pixels`},
		{"-h", "1e300in", `option ` + "`-h`" + ` does not take "1e300in": want pixels`},
		{"-w", "99999999999", `option ` + "`-w`" + ` does not take "99999999999": want pixels`},
		{"-w", "15", "-w is the image's size in pixels, 16 to 8192, and was given 15"},
		{"-h", "8193", "-h is the image's size in pixels, 16 to 8192, and was given 8193"},
		{"-h", "90in", "-h is the image's size in pixels, 16 to 8192, and was given 8640"},
	} {
		if r := csvIn(setCSV, c.flag, c.size); r.code != exitcode.Usage.Int() || r.stdout != "" || !strings.Contains(r.stderr, "chartshot csv: "+c.said) {
			t.Errorf("%s %s: exit %d, %q", c.flag, c.size, r.code, r.stderr)
		}
	}
	for _, size := range []string{"16", "8192"} {
		if r := csvIn(setCSV, "-w", size); r.code != 0 || !strings.Contains(r.stdout, `"width": `+size) {
			t.Errorf("-w %s: exit %d, %s", size, r.code, r.stderr)
		}
	}
}
