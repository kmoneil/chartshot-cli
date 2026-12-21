package cli

import (
	"strings"
	"testing"
)

const byService = "day,service,requests,errors\n" +
	"2026-01-01,api,1000,5\n2026-01-01,web,2000,30\n" +
	"2026-01-02,api,1000,30\n2026-01-02,web,1000,2\n" +
	"2026-01-03,api,1000,4\n2026-01-03,web,1000,5\n"

// --ratio of a long table is a ratio for each name (t479), errors as a
// percent of requests for each service, with --every of the sums; and
// --limit's number across each panel of --split, a miss in red.
func TestCSVRatioForEachName(t *testing.T) {
	r := csvIn(byService, "--by", "service", "--ratio", "errors/requests", "--limit", "1", "--split")
	o := chartOf(optionOf(t, r))
	if n := len(path(t, o, "grid").([]any)); n != 2 || path(t, o, "series", 0, "name") != "api" || path(t, o, "series", 1, "markLine") == nil {
		t.Errorf("%d panels: %s", n, jsonOf(path(t, o, "series")))
	}
	for _, want := range []string{
		"so a series for each service (api, web), of errors as a percent of requests",
		"api: 1 of 3 is over the limit of 1", "web: 1 of 3 is over the limit of 1",
	} {
		if !strings.Contains(r.stderr, want) {
			t.Errorf("no %q: %s", want, r.stderr)
		}
	}
	// Two days a month: the ratio of the sums, 39 of 3,000 and 37 of 4,000.
	r = csvIn(byService, "--by", "service", "--ratio", "errors/requests", "--every", "month", "--type", "bar")
	o = chartOf(optionOf(t, r))
	if got := jsonOf([]any{numbersOf(path(t, o, "series", 0, "data")), numbersOf(path(t, o, "series", 1, "data"))}); got != "[[1.3],[0.925]]" && got != "[[1.3],[0.93]]" {
		t.Errorf("of the sums: %s %s", got, r.stderr)
	}
	// Found long with no --by, and one name's rows; a name given another.
	if o := optionOf(t, csvIn(byService, "--ratio", "errors/requests", "--name", "api=The API")); path(t, chartOf(o), "series", 0, "name") != "The API" {
		t.Errorf("unasked: %s", jsonOf(o))
	}
	one := "day,service,requests,errors\n2026-01-01,api,1000,5\n2026-01-02,api,1000,30\n"
	if r := csvIn(one, "--by", "service", "--ratio", "errors/requests"); r.code != 0 || !strings.Contains(r.stderr, "errors / requests") {
		t.Errorf("one name: %+v", r)
	}
	// A wide file's ratio against a number.
	if r := csvIn(one, "-x", "day", "--ratio", "errors/requests", "--limit", "1"); r.code != 0 || !strings.Contains(r.stderr, "1 of 2 is over the limit of 1") {
		t.Errorf("a limit on a ratio: %+v", r)
	}
}

func TestCSVLimitOfALongTable(t *testing.T) {
	if r := csvIn(byService, "--by", "service", "-y", "errors", "--limit", "20", "--split"); r.code != 0 || !strings.Contains(r.stderr, "web: 1 of 3 is over the limit of 20") {
		t.Errorf("a panel a name: %+v", r)
	}
	for args, want := range map[string]string{
		"--by service -y errors --limit 20":                     "and 2 are drawn: name the one with -y, or give --split for a panel each",
		"--by service -y errors,requests --limit 20":            "--limit holds one series in each panel, and -y names 2",
		"--by service -y errors,requests --limit 20 --split":    "--limit holds one series in each panel, and -y names 2",
		"--by service -y errors --limit requests --split":       "--limit holds a long table's series against a NUMBER, --limit 5, and was given `requests`",
		"--by service --ratio errors/requests --limit requests": "--limit holds a long table's series against a NUMBER",
		"--by service --ratio errors/requests,requests/errors":  "--ratio draws one ratio for each name of a long table, and was given 2",
		"--by service --count --limit 3":                        "leave out --count",
	} {
		if r := csvIn(byService, strings.Fields(args)...); r.code != exitUsage || !strings.Contains(r.stderr, want) {
			t.Errorf("%s: %+v", args, r)
		}
	}
}

// The panels of a ratio, narrow enough to share a scale as small
// multiples, are said to share it and not to have each its own; and the
// limit is written in the percent the axis is in (t489).
func TestCSVLimitOfARatioInSmallPanels(t *testing.T) {
	args := []string{"--by", "service", "--ratio", "errors/requests", "--limit", "1.5", "--split", "--across", "2"}
	const own = "each panel has its own y scale"
	r := csvIn(byService, append(args, "-w", "400", "-h", "300")...)
	if r.code != 0 || !strings.Contains(r.stderr, "small multiples, on one y scale") || strings.Contains(r.stderr, own) {
		t.Errorf("small: %+v", r)
	}
	if !strings.Contains(r.stdout, `"formatter": "limit 1.5%"`) || !strings.Contains(r.stderr, "over the limit of 1.5%") {
		t.Errorf("the limit in percent: %+v", r)
	}
	// A limit of numbers in no percent is written as it was.
	if r := csvIn(byService, "--by", "service", "-y", "errors", "--limit", "20", "--split"); !strings.Contains(r.stdout, `"formatter": "limit 20"`) {
		t.Errorf("in no percent: %s", r.stdout)
	}
}
