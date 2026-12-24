package cli

import (
	"strings"
	"testing"
	"time"
)

// --scale multiplies a column as it is read (t199): a rate a minute, a
// row every 5 minutes, summed into a tile wrote a fifth of the requests,
// and only a second CSV, multiplied by a script, put it right.
func TestCSVScalesAColumnAndSaysWhereARateIsSummed(t *testing.T) {
	const rates = "time,requests_per_min,uptime_pct,errors\n2026-12-01 00:00,1000,99.9,3\n2026-12-01 00:05,1200,99.8,1\n2026-12-01 00:10,800,100,2\n"
	r := csvIn(rates, "--type", "number", "-y", "requests_per_min")
	if !strings.Contains(r.stderr, "chartshot csv: requests_per_min is a rate a minute, its rows 5 minutes apart, and the tile adds up its rows as if each were a minute: --scale requests_per_min=5 counts each row's 5 minutes, or --mean or --last draws one\n") {
		t.Errorf("a rate summed: %s", r.stderr)
	}
	r = csvIn(rates, "--type", "number", "-y", "requests_per_min", "--scale", "requests_per_min=5")
	if !strings.Contains(r.stderr, "requests_per_min 15,000\n") || !strings.Contains(r.stderr, "chartshot csv: requests_per_min is multiplied by 5 (--scale)\n") || strings.Contains(r.stderr, "is a rate") {
		t.Errorf("scaled: %s", r.stderr)
	}
	// Its alternative text says so: it was the sum alone (t278). It names
	// the column as a chart draws it, spaced (t365), where stderr names
	// it as the file writes it.
	if got := path(t, chartOf(optionOf(t, r)), "aria", "label", "description"); got != "requests per min: 15,000, the sum of its 3 rows, each multiplied by 5" {
		t.Errorf("the tile's text: %v", got)
	}
	// A line of it is drawn as scaled, and to the places the two are
	// written to.
	o := optionOf(t, csvIn("d,ms\n2026-12-01,0.1\n2026-12-02,0.2\n", "--scale", "ms=3"))
	if got := jsonOf(path(t, o, "series", 0, "data")); !strings.Contains(got, ",0.3]") || !strings.Contains(got, ",0.6]") {
		t.Errorf("a line: %s", got)
	}
	// Percents added up are none; a mean of them is; a count is no rate.
	if r := csvIn(rates, "--type", "number", "-y", "uptime_pct"); !strings.Contains(r.stderr, "chartshot csv: uptime_pct is in %, and the tile adds up its rows: a sum of percents is none, --mean or --last draws one\n") {
		t.Errorf("percents: %s", r.stderr)
	}
	for _, args := range [][]string{{"-y", "uptime_pct", "--mean"}, {"-y", "errors"}, {"-y", "requests_per_min", "--last"}} {
		if r := csvIn(rates, append([]string{"--type", "number"}, args...)...); strings.Contains(r.stderr, "a sum of") || strings.Contains(r.stderr, "is a rate") {
			t.Errorf("%v: %s", args, r.stderr)
		}
	}
	// Drawn as a line, nothing is added up.
	if r := csvIn(rates, "-y", "requests_per_min"); strings.Contains(r.stderr, "is a rate") {
		t.Errorf("a line: %s", r.stderr)
	}
	// --every's and --sum's; a row a minute of a rate a minute is right.
	if r := csvIn("d,req_per_min\n2026-12-01 00:00,10\n2026-12-01 12:00,12\n2026-12-02 00:00,8\n", "--every", "day"); !strings.Contains(r.stderr, "--every adds up each day's rows as if each were a minute: --scale req_per_min=720 counts each row's 12 hours, or --mean averages them") {
		t.Errorf("--every: %s", r.stderr)
	}
	if r := csvIn("team,req/s\na,10\na,12\nb,8\n", "--sum"); !strings.Contains(r.stderr, "req/s is a rate a second, and --sum adds up each name's rows: a total only where each row is a second; --scale req/s=N counts N seconds a row, or --mean averages them") {
		t.Errorf("--sum: %s", r.stderr)
	}
	if r := csvIn("t,rpm\n2026-12-01 00:00,10\n2026-12-01 00:01,12\n", "--type", "number"); strings.Contains(r.stderr, "is a rate") {
		t.Errorf("a row a minute: %s", r.stderr)
	}
	for name, want := range map[string]time.Duration{"requests_per_min": time.Minute, "errors/s": time.Second, "rps": time.Second, "QPM": time.Minute, "per hour": time.Hour, "jobs_per_day": 24 * time.Hour, "percent": 0, "superman": 0, "duration_s": 0} {
		if got := rateOf(name); got != want {
			t.Errorf("rateOf(%q) = %v, want %v", name, got, want)
		}
	}
	for _, c := range []struct{ args, want string }{
		{"nope=2", "--scale names `nope`, and stdin has no column called that"},
		{"errors=0", "--scale errors takes a number to multiply by, not 0, and was given `0`"},
		{"errors", "--scale takes COLUMN=FACTOR, or a FACTOR alone for every column, and was given `errors`"},
		{"0", "--scale alone takes a number to multiply by, not 0, and was given `0`"},
		{"2,3", "--scale gives every column a factor twice, 2 and 3: give it one"},
		{"errors=2,errors=3", "--scale names `errors` twice: give it one factor"},
	} {
		if r := csvIn(rates, "--scale", c.args); r.code == 0 || !strings.Contains(r.stderr, c.want) {
			t.Errorf("--scale %s: %s", c.args, r.stderr)
		}
	}
}

// --unit req/min on tiles of columns named for their services (t462):
// the sum of 288 rows a minute apart was written 2.6M req/min, neither
// the rate nor the day's requests, and nothing was said, as only a
// column's name could say it was a rate. --unit says so now, once for
// the columns in it, and a sum is written in what the rate counts.
func TestCSVSaysARateInUnitIsSummedAndWritesTheSumWithoutItsTime(t *testing.T) {
	const services = "time,gateway,auth\n2026-12-01 00:00,1000,10\n2026-12-01 00:05,1200,20\n2026-12-01 00:10,800,30\n"
	r := csvIn(services, "--type", "number", "-y", "gateway", "--unit", "req/min")
	for _, want := range []string{
		"chartshot csv: number of gateway, the sum of its 3 rows: gateway 3,000 req\n",
		"chartshot csv: gateway is in req/min, a rate a minute, its rows 5 minutes apart, and the tile adds up its rows as if each were a minute: --scale gateway=5 counts each row's 5 minutes, or --mean or --last draws one\n",
		"chartshot csv: the tile adds up its rows, so the sums are in req, not req/min, a rate\n",
	} {
		if !strings.Contains(r.stderr, want) {
			t.Errorf("stderr wants %q:\n%s", want, r.stderr)
		}
	}
	if got := path(t, chartOf(optionOf(t, r)), "title", "text"); got != "3,000 req" {
		t.Errorf("the tile: %v", got)
	}
	// Scaled, the sum is the count, and only its unit is said.
	r = csvIn(services, "--type", "number", "-y", "gateway", "--unit", "req/min", "--scale", "5")
	if got := path(t, chartOf(optionOf(t, r)), "aria", "label", "description"); got != "gateway: 15,000 req, the sum of its 3 rows, each multiplied by 5" || strings.Contains(r.stderr, "a rate a minute") {
		t.Errorf("scaled: %v\n%s", got, r.stderr)
	}
	// The newest row is a rate, and keeps it.
	r = csvIn(services, "--type", "number", "-y", "gateway", "--unit", "req/min", "--last")
	if got := path(t, chartOf(optionOf(t, r)), "title", "text"); got != "800 req/min" || strings.Contains(r.stderr, "a rate") {
		t.Errorf("--last: %v\n%s", got, r.stderr)
	}
	// One note for the columns in one unit, --scale's factor alone where
	// they are every column drawn; --every's --last adds up nothing.
	r = csvIn(services, "--every", "day", "--unit", "req/min")
	if !strings.Contains(r.stderr, "chartshot csv: gateway and auth are in req/min, a rate a minute, their rows 5 minutes apart, and --every adds up each day's rows as if each were a minute: --scale 5 counts each row's 5 minutes, or --mean averages them\n") {
		t.Errorf("--every: %s", r.stderr)
	}
	if got := path(t, optionOf(t, r), "yAxis", "axisLabel", "formatter"); got != "{value} req" {
		t.Errorf("--every's axis: %v", got)
	}
	if r := csvIn(services, "--every", "day", "--last", "--unit", "req/min"); strings.Contains(r.stderr, "adds up") {
		t.Errorf("--every --last: %s", r.stderr)
	}
	// A unit for each column: only the rate's is said and taken off.
	r = csvIn(services, "--every", "day", "--unit", "gateway=req/min,auth=ms")
	if !strings.Contains(r.stderr, "gateway is in req/min, a rate a minute, its rows 5 minutes apart, and --every adds up each day's rows as if each were a minute: --scale gateway=5 counts") || strings.Contains(r.stderr, "auth is in") {
		t.Errorf("pairs: %s", r.stderr)
	}
	if got := path(t, optionOf(t, r), "aria", "label", "description"); !strings.Contains(got.(string), "gateway: 3,000 req on") || !strings.Contains(got.(string), "auth: 60 ms on") {
		t.Errorf("pairs' description: %v", got)
	}
	// A rate with nothing left once its time is off; percents by --unit.
	if r := csvIn(services, "--type", "number", "-y", "gateway", "--unit", "rps"); !strings.Contains(r.stderr, "so the sums are written with no unit, not in rps, a rate") || !strings.Contains(r.stderr, "--scale gateway=300 counts each row's 5 minutes") {
		t.Errorf("rps: %s", r.stderr)
	}
	if r := csvIn(services, "--type", "number", "-y", "gateway", "--unit", "%"); !strings.Contains(r.stderr, "gateway is in %, and the tile adds up its rows: a sum of percents is none") {
		t.Errorf("%%: %s", r.stderr)
	}
	for unit, want := range map[string]string{"req/min": "req", "requests per minute": "requests", "req_per_s": "req", "rps": "", "{value} req/min": "{value} req", "€/h": "€", "{value}/min": "", "ms": "ms", "%": "%", "": ""} {
		if got := summedUnit(unit); got != want {
			t.Errorf("summedUnit(%q) = %q, want %q", unit, got, want)
		}
	}
}

// A factor alone multiplies every column but x, and a column named keeps
// its own (t379): a file of a dozen columns in ms had each named.
func TestCSVScalesEveryColumnWithAFactorAlone(t *testing.T) {
	const ms = "day,p50_ms,p90_ms,p99_ms\n2026-01-01,120,340,900\n2026-01-02,130,360,1200\n"
	r := csvIn(ms, "--scale", "0.001")
	o := optionOf(t, r)
	for s, want := range []string{",0.12]", ",0.34]", ",0.9]"} {
		if got := jsonOf(path(t, o, "series", s, "data")); !strings.Contains(got, want) {
			t.Errorf("series %d: %s, want %s", s, got, want)
		}
	}
	if !strings.Contains(r.stderr, "chartshot csv: each column but day is multiplied by 0.001 (--scale)\n") {
		t.Errorf("stderr: %s", r.stderr)
	}
	r = csvIn(ms, "--scale", "0.001,p99_ms=1")
	if got := jsonOf(path(t, optionOf(t, r), "series", 2, "data")); !strings.Contains(got, ",900]") {
		t.Errorf("p99_ms named: %s", got)
	}
	if !strings.Contains(r.stderr, "chartshot csv: p99_ms is multiplied by 1 (--scale)\n") || !strings.Contains(r.stderr, "each column but day and those named is multiplied by 0.001 (--scale)\n") {
		t.Errorf("stderr: %s", r.stderr)
	}
}

// A column --scale changes the numbers of is drawn and said without the
// unit its cells were written in, and with the one --unit gives: Umsatz
// in € times 0.001 was said as 156,73 €, on an axis of €150, where the
// file wrote 156.733,16 € (t414). What is drawn is said as a label
// rounds it, and a note about the file quotes the file's numbers.
func TestCSVScaledColumnLeavesItsUnitAndSaysTheFilesNumbers(t *testing.T) {
	const sales = "Monat;Umsatz\n01.2026;156.733,16 €\n02.2026;n.v.\n03.2026;137.590,62 €\nSumme;411.334,78 €\n"
	r := csvIn(sales, "--scale", "0.001")
	o := optionOf(t, r)
	// As the axis writes them, English unless --locale (t439).
	if got := path(t, o, "aria", "label", "description"); got != "Line chart of Umsatz by Monat, Jan to Mar 2026: 156.73 to 137.59." {
		t.Errorf("the description: %v", got)
	}
	if got := jsonOf(path(t, o, "yAxis")); strings.Contains(got, "formatter") {
		t.Errorf("the axis's unit: %s", got)
	}
	for _, want := range []string{
		"chartshot csv: Umsatz is in € in the file, and drawn with no unit, as --scale changes what its numbers are in: --unit names the one it is in\n",
		"the y axis runs about the numbers, 137,59 to 156,73, not from 0",
		"line 5's total, 411.334,78, is 117.011 more than its cells add up to, 294.323,78: line 3's n.v.",
	} {
		if !strings.Contains(r.stderr, want) {
			t.Errorf("stderr wants %q:\n%s", want, r.stderr)
		}
	}
	if strings.Contains(r.stderr, "taken off its numbers") || strings.Contains(r.stderr, "the axis writes €") {
		t.Errorf("stderr speaks of the €:\n%s", r.stderr)
	}
	// --unit names the one it is in, and nothing is said of the file's.
	r = csvIn(sales, "--scale", "0.001", "--unit", "{value} T€")
	if got := path(t, optionOf(t, r), "yAxis", "axisLabel", "formatter"); got != "{value} T€" || strings.Contains(r.stderr, "drawn with no unit") {
		t.Errorf("--unit: %v\n%s", got, r.stderr)
	}
	// A sign turned keeps the unit.
	r = csvIn(sales, "--scale", "-1")
	if got := path(t, optionOf(t, r), "yAxis", "axisLabel", "formatter"); got != "€{value}" || strings.Contains(r.stderr, "drawn with no unit") {
		t.Errorf("-1: %v\n%s", got, r.stderr)
	}
}

// Prices (t426): --rebase draws each column as an index from its first
// number, the oldest by date though the file runs newest first;
// --every PERIOD --last takes each period's last row by date; and
// --drawdown each column's fall from its highest so far, in percent.
// Each took a script: factors worked out by hand for --scale, month-end
// prices picked out, the running highest kept.
func TestCSVPricesRebasedLastAndDrawnDown(t *testing.T) {
	const prices = "Date,ACME,Index\n2026-02-27,180,5500\n2026-02-02,150,5000\n2026-01-30,160,5200\n2026-01-02,200,4000\n"
	r := csvIn(prices, "--rebase", "100")
	o := optionOf(t, r)
	if got := jsonOf(path(t, o, "series", 0, "data")); !strings.HasPrefix(got, "[[1767312000000,100],") || !strings.Contains(got, ",90]") {
		t.Errorf("ACME rebased: %s", got)
	}
	if got := jsonOf(path(t, o, "series", 1, "data")); !strings.HasPrefix(got, "[[1767312000000,100],") || !strings.Contains(got, ",137.5]") {
		t.Errorf("Index rebased: %s", got)
	}
	if !strings.Contains(r.stderr, "ACME and Index are drawn as an index from 100 at their first number (--rebase)") {
		t.Errorf("stderr: %s", r.stderr)
	}
	r = csvIn(prices, "--every", "month", "--last", "--print")
	if want := "Date     ACME  Index\n2026-01   160   5200\n2026-02   180   5500\n"; !strings.HasPrefix(r.stdout, want) {
		t.Errorf("--every month --last:\n%s%s", r.stdout, r.stderr)
	}
	o = optionOf(t, csvIn(prices, "-y", "ACME", "--drawdown"))
	if got := jsonOf(path(t, o, "series", 0, "data")); got != "[[1767312000000,0],[1769731200000,-20],[1769990400000,-25],[1772150400000,-10]]" {
		t.Errorf("--drawdown: %s", got)
	}
	for args, want := range map[string]string{
		"--rebase 100 --scale 2":      "--rebase multiplies each column so it starts at its number, and --scale by a factor of its own: give one",
		"--every month --last --mean": "--last takes each period's last row, and --mean",
		"--drawdown --rolling 2":      "--drawdown draws how far each column lies under its highest so far, and --rolling its means: give one",
		"--last":                      "with --every PERIOD, each period's last row",
	} {
		if r := csvIn(prices, strings.Fields(args)...); r.code != exitUsage || !strings.Contains(r.stderr, want) {
			t.Errorf("%s: exit %d, %s", args, r.code, r.stderr)
		}
	}
}

// --change (t444) draws each row as its change from the row before, in
// percent, as bars, the first none: a month's return from month-end
// prices took a script. Against the size of the one before, so -10 to
// -5 is a rise; none after a gap, from 0 (said), or where no finite
// percent is (1e-300 to 1e300, which was +Inf). Labelled to one
// precision: -0.7 beside -0.96 read as another.
func TestCSVChangeFromTheRowBefore(t *testing.T) {
	const prices = "Date,ACME\n2026-02-27,180\n2026-02-02,150\n2026-01-30,160\n2026-01-02,200\n2025-12-31,199\n"
	r := csvIn(prices, "--every", "month", "--last", "--change", "--labels")
	o := chartOf(optionOf(t, r))
	if path(t, o, "series", 0, "type") != "bar" || path(t, o, "series", 0, "name") != "ACME (change)" {
		t.Errorf("series: %s", jsonOf(path(t, o, "series", 0)))
	}
	if got := jsonOf(numbersOf(path(t, o, "series", 0, "data"))); got != "[null,-19.6,12.5]" {
		t.Errorf("returns: %s", got)
	}
	if got := path(t, o, "series", 0, "data", 1, "label", "formatter"); got != "-19.6%" {
		t.Errorf("label: %v", got)
	}
	if !strings.Contains(r.stderr, "each number is its row's change from the row before, in percent, the first row none (--change): the largest rise, ACME's +12.5%, at 2026-02; the largest fall, ACME's -19.6%, at 2026-01") {
		t.Errorf("stderr: %s", r.stderr)
	}
	const profit = "month,profit\n2026-01,-10\n2026-02,-5\n2026-03,\n2026-04,20\n2026-05,0\n2026-06,4\n2026-07,1e-300\n2026-08,1e300\n"
	r = csvIn(profit, "--change")
	if got := jsonOf(numbersOf(path(t, chartOf(optionOf(t, r)), "series", 0, "data"))); got != "[null,50,null,null,-100,null,-100,null]" {
		t.Errorf("profit: %s", got)
	}
	if !strings.Contains(r.stderr, "none at 2026-06, whose row before is 0, from which a change has no percent") || strings.Contains(r.stderr, "Inf") {
		t.Errorf("profit's stderr: %s", r.stderr)
	}
	for args, want := range map[string]string{
		"--change --drawdown":   "--change draws each row's change from the row before, and --drawdown its fall from its highest so far: give one",
		"--change --rolling 2":  "--change draws each row's change from the row before, and --rolling its means: give one",
		"--change --type pie":   "--change draws each row's change from the row before along x, and --type pie has no such rows",
		"--change --rebase 100": "and --rebase an index from its first",
	} {
		if r := csvIn(prices, strings.Fields(args)...); r.code != exitUsage || !strings.Contains(r.stderr, want) {
			t.Errorf("%s: exit %d, %s", args, r.code, r.stderr)
		}
	}
}
