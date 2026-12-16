package cli

import (
	"strings"
	"testing"
)

// brokerExport is prices as a broker exports them: a row a day the market
// is open, newest first, an Adj Close beside the close, and the volume.
const brokerExport = "Date,Open,High,Low,Close,Adj Close,Volume\n" +
	"2026-03-09,104,106,103,105,104.1,2400000\n" +
	"2026-03-06,101,104.5,100.5,104,103.1,3100000\n" +
	"2026-03-05,102,102.5,100,101,100.1,1800000\n" +
	"2026-03-04,100,103,99.5,102,101.1,2000000\n" +
	"2026-03-03,99,100.5,98,100,99.1,1500000\n"

// A broker's export draws as candles in date order, its volume as bars
// in a panel under them coloured as each candle, and --rolling's means
// of the close over them (t282), where a run built two grids and a
// colour for each bar by hand.
func TestCSVDrawsABrokersPricesAsCandles(t *testing.T) {
	r := csvIn(brokerExport, "--type", "candlestick", "--rolling", "2,3")
	o := optionOf(t, r)
	if got := jsonOf(path(t, o, "series", 0, "data")); got != "[[99,100,98,100.5],[100,102,99.5,103],[102,101,100,102.5],[101,104,100.5,104.5],[104,105,103,106]]" {
		t.Errorf("candles, oldest first as [open, close, low, high]: %s", got)
	}
	if got := path(t, o, "series", 0, "type"); got != "candlestick" {
		t.Errorf("type %v", got)
	}
	for n, want := range map[int]string{
		1: `Close (2-day mean) [null,101,101.5,102.5,104.5]`,
		2: `Close (3-day mean) [null,null,101,102.3,103.3]`,
	} {
		if got := path(t, o, "series", n, "name").(string) + " " + jsonOf(path(t, o, "series", n, "data")); got != want {
			t.Errorf("mean %d: %s, want %s", n, got, want)
		}
	}
	if got := jsonOf(path(t, o, "series", 3, "data")); got != "[[0,1.5,1],[1,2,1],[2,1.8,-1],[3,3.1,1],[4,2.4,1]]" {
		t.Errorf("volume in millions, up 1 and down -1: %s", got)
	}
	if got := jsonOf(path(t, o, "legend", "data")); got != `["Close","Close (2-day mean)","Close (3-day mean)"]` {
		t.Errorf("the legend names the candles and their means, not the volume: %s", got)
	}
	if got := path(t, o, "graphic", 0, "style", "text"); got != "Volume, millions" {
		t.Errorf("the volume's panel is named %v", got)
	}
	if got := path(t, o, "xAxis", 1, "gridIndex"); got != 1.0 {
		t.Errorf("the volume's own x axis: %v", got)
	}
	for _, note := range []string{
		"candlestick of Open, High, Low, Close, Volume by Date (a candle a row), 5 rows\n",
		`Adj Close is not drawn: -y "Open,High,Low,Adj Close,Volume" draws Adj Close as the close` + "\n",
	} {
		if !strings.Contains(r.stderr, note) {
			t.Errorf("stderr %s\nwant %q", r.stderr, note)
		}
	}

	// -y names the columns in that order, and a candle whose low and high
	// do not hold it says the order may be wrong.
	r = csvIn(brokerExport, "--type", "candlestick", "-y", "Open,Low,High,Close")
	if !strings.Contains(r.stderr, "on lines 2, 3, 4, 5 and 6, the low and the high do not hold the open and the close") {
		t.Errorf("-y in another order: %s", r.stderr)
	}
	if got := path(t, optionOf(t, r), "series"); len(got.([]any)) != 1 {
		t.Errorf("without a volume named, one series: %v", got)
	}

	inTempDir(t, map[string]string{"ACME.csv": brokerExport})
	if got := path(t, optionOf(t, chartshot("csv", "ACME.csv", "--type", "candlestick")), "title", "text"); got != "ACME" {
		t.Errorf("an export named for its ticker is titled so: %v", got)
	}

	for args, want := range map[string]string{
		"--every week":              "leave out --every",
		"--rolling 2,3,4":           "--rolling draws one mean, or over candles two, and was given 3: 2,3,4",
		"-y Open,High":              "-y names 2 columns (Open, High): name those four in that order",
		"--rolling 9":               "--rolling 9 is a mean of 9 rows, and stdin has 5",
		"--target 100 -y Close":     "--target and --limit draw bars against a line",
		"--type line --rolling 2,3": "--rolling 2,3 draws two means of the close over candles (--type candlestick)",
	} {
		args := strings.Fields(args)
		if args[0] != "--type" {
			args = append([]string{"--type", "candlestick"}, args...)
		}
		if r := csvIn(brokerExport, args...); r.code != exitUsage || !strings.Contains(r.stderr, want) {
			t.Errorf("%v: %+v\nwant %q", args, r, want)
		}
	}
	if r := csvIn("d,o,h,l,c\n2026-01-02,1,2,0.5,1.5\n", "--type", "candlestick"); r.code != exitUsage || !strings.Contains(r.stderr, "stdin has no columns headed so: -y names them in that order") {
		t.Errorf("no columns headed open, high, low and close: %+v", r)
	}
}

// --name renames a candle's column and keeps it one (t352): the columns
// were found by the headers --name had changed, so --name Close=ACME
// refused the chart, and --name Volume=Shares drew no volume and told
// -y to draw it as the close. -y's advice names the file's headers,
// which it takes. The volume's caption is placed from the bottom, as its
// panel is, so that render -h 450 keeps it over the panel, not in the
// candles'.
func TestCSVCandlesKeepTheirColumnsRenamed(t *testing.T) {
	for name, want := range map[string][2]string{
		"Close=ACME":    {"ACME", "Volume"},
		"Volume=Shares": {"Close", "Shares"},
		"Open=Auf":      {"Close", "Volume"},
	} {
		r := csvIn(brokerExport, "--type", "candlestick", "--name", name)
		o := optionOf(t, r)
		if got := jsonOf(path(t, o, "series", 0, "data", 0)); r.code != 0 || got != "[99,100,98,100.5]" {
			t.Errorf("--name %s: %s\n%s", name, got, r.stderr)
			continue
		}
		if s0, s1 := path(t, o, "series", 0, "name"), path(t, o, "series", 1, "name"); s0 != want[0] || s1 != want[1] {
			t.Errorf("--name %s: series %v and %v, want %v", name, s0, s1, want)
		}
		if strings.Contains(r.stderr, "Shares is not drawn") {
			t.Errorf("--name %s: %s", name, r.stderr)
		}
	}
	r := csvIn(brokerExport, "--type", "candlestick", "--name", "Open=Auf")
	if !strings.Contains(r.stderr, `Adj Close is not drawn: -y "Open,High,Low,Adj Close,Volume" draws Adj Close as the close`) {
		t.Errorf("the advice: %s", r.stderr)
	}
	caption := path(t, optionOf(t, csvIn(brokerExport, "--type", "candlestick")), "graphic", 0).(map[string]any)
	if caption["top"] != nil || caption["bottom"] == nil {
		t.Errorf("the caption: %s", jsonOf(caption))
	}
}
