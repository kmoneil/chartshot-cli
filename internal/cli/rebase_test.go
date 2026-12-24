package cli

import (
	"strings"
	"testing"
)

// --rebase N draws an index whose first number drawn is N (t536): worked
// out on the file's own rows and columns, it started before --since's
// first, at one factor for a long table's names, and at one for each of
// a candle's four prices, while the note said it started at N.
func TestCSVRebasesWhatIsDrawn(t *testing.T) {
	const (
		months = "m,v\n2026-04,10\n2026-05,20\n2026-06,25\n2026-07,30\n"
		long   = "d,t,v\n2026-01-01,AAA,50\n2026-01-01,BBB,200\n2026-01-02,AAA,60\n2026-01-02,BBB,220\n"
		days   = "d,v\n2026-01-01,1\n2026-01-31,3\n2026-02-01,2\n2026-02-28,6\n"
		limit  = "d,v,lim\na,10,20\nb,30,20\nc,15,20\n"
		ends   = "d,v,lo,hi\na,5,4,8\nb,10,9,12\n"
		price  = "Date,Open,High,Low,Close,Volume\n2026-01-01,45,60,40,50,1000\n2026-01-02,50,70,50,65,2000\n"
	)
	for _, c := range []struct {
		csv, args string
		want      []string // each series' data, "" for one not asked of
		said      string
	}{
		{months, "--since 2026-06", []string{"[[1780272000000,100],[1782864000000,120]]"}, ""},
		{months, "--since 2026-06 --rolling 2", []string{"[[1780272000000,90],[1782864000000,110]]", "[[1780272000000,100],[1782864000000,120]]"}, ""},
		{long, "--by t", []string{"[[1767225600000,100],[1767312000000,120]]", "[[1767225600000,100],[1767312000000,110]]"}, "AAA and BBB are drawn as an index from 100"},
		{days, "--every month", []string{"[[1767225600000,100],[1769904000000,200]]"}, ""},
		{days, "--every month --mean --low-high", []string{"[[1767225600000,100],[1769904000000,200]]", "[[1767225600000,50],[1769904000000,100]]", "[[1767225600000,100],[1769904000000,200]]"}, ""},
		{days, "--every month --mean --points", []string{"", "[[1767225600000,50],[1767225600000,150],[1769904000000,100],[1769904000000,300]]"}, ""},
		{limit, "-y v --limit lim", []string{`[100,{"itemStyle":{"color":"#d8312e"},"value":300},150]`}, "1 of 3 is over lim, drawn in red: b"},
		{limit, "-y v --limit 200", []string{`[100,{"itemStyle":{"color":"#d8312e"},"value":300},150]`}, "1 of 3 is over the limit of 200"},
		{limit, "--ratio v/lim", []string{"[100,300,150]"}, ""},
		{price, "--type candlestick", []string{"[[90,100,80,120],[100,130,100,140]]", "[[0,1000,1],[1,2000,1]]"}, "Close is drawn as an index from 100"},
	} {
		r := csvIn(c.csv, append(strings.Fields(c.args), "--rebase", "100")...)
		o := chartOf(optionOf(t, r))
		for n, want := range c.want {
			if got := jsonOf(path(t, o, "series", n, "data")); want != "" && got != want {
				t.Errorf("%s: series %d is %s, want %s\n%s", c.args, n, got, want, r.stderr)
			}
		}
		if !strings.Contains(r.stderr, c.said) || !strings.Contains(r.stderr, "drawn as an index from 100") {
			t.Errorf("%s: %s", c.args, r.stderr)
		}
	}
	r := csvIn(ends, "-y", "v", "--low", "lo", "--high", "hi", "--rebase", "100")
	if got := jsonOf(path(t, optionOf(t, r), "series", 0, "errorBar", "data")); got != "[[80,160],[180,240]]" {
		t.Errorf("whiskers: %s", got)
	}
	// Indexes add up to nothing, and rows that are no numbers along x
	// have no first.
	for args, want := range map[string]string{
		"--top 2":         "--rebase draws each series as an index from a start of its own, and --top adds the smallest into Other",
		"--type treemap":  "--type treemap has none",
		"--type parallel": "--type parallel has none",
	} {
		if r := csvIn("d,a,b,c,e\nx,1,2,3,4\ny,2,3,4,5\n", append(strings.Fields(args), "--rebase", "100")...); r.code != 1 || !strings.Contains(r.stderr, want) {
			t.Errorf("%s: exit %d, %s", args, r.code, r.stderr)
		}
	}
}

// Of 0, or of a loss, there is no percent (t537): a running loss that
// deepened was drawn as a rise of 300%, and an index from -5 turned a
// gain into a fall, neither said.
func TestCSVTakesNoPercentOfALoss(t *testing.T) {
	const x = "2026-01-01 2026-01-02 2026-01-03 2026-01-04 2026-01-05"
	for _, c := range []struct{ values, flag, want, said string }{
		{"-5 -10 -20 -2", "--drawdown", "[null,null,null,null]", "none at 2026-01-01, 2026-01-02, 2026-01-03 and 2026-01-04, where the highest so far is 0 or less, of which there is no percent"},
		{"0 -100 -250 50 -50", "--drawdown", "[null,null,null,0,-200]", "the deepest, v's -200%, at 2026-01-05; none at 2026-01-01, 2026-01-02 and 2026-01-03, where"},
		{"5 10 -10", "--drawdown", "[0,0,-200]", "the deepest, v's -200%, at 2026-01-03\n"},
		{"-5 -10 10", "--rebase 100", "[-5,-10,10]", "v is 0 or less first, and no index starts from it: drawn as it is"},
		{"0 10 20", "--rebase 100", "[0,10,20]", "v is 0 or less first, and no index starts from it: drawn as it is"},
	} {
		csv := "d,v\n"
		for n, v := range strings.Fields(c.values) {
			csv += strings.Fields(x)[n] + "," + v + "\n"
		}
		r := csvIn(csv, strings.Fields(c.flag)...)
		data := path(t, chartOf(optionOf(t, r)), "series", 0, "data").([]any)
		numbers := make([]any, len(data))
		for n, item := range data {
			numbers[n] = item.([]any)[1]
		}
		if got := jsonOf(numbers); got != c.want || !strings.Contains(r.stderr, c.said) {
			t.Errorf("%s of %s: %s, want %s\n%s", c.flag, c.values, got, c.want, r.stderr)
		}
	}
}
