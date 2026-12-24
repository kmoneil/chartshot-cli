package cli

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"
	"testing"
)

// The monthly refresh help csv recommends: this month's file drawn with
// last month's option laid over it (--over) is this month's chart, of
// every type and with every flag, where nothing in the option was edited
// (t553): February was named 1-5 Jan 2026, with January's whiskers.
func TestCSVOverLastMonthsOptionIsThisMonths(t *testing.T) {
	inTempDir(t, nil)
	month := func(row func(m, n int) string, head string, rows int) [2]string {
		var out [2]string
		for m := range 2 {
			var b strings.Builder
			b.WriteString(head + "\n")
			for n := range rows {
				b.WriteString(row(m, n) + "\n")
			}
			out[m] = b.String()
		}
		return out
	}
	days := month(func(m, n int) string {
		return fmt.Sprintf("2026-%02d-%02d,%d,%d", m+1, n+1, (n*7+m*5)%11+11+40*m, (n*5+m*3)%7+2)
	}, "day,a,b", 12)
	hours := month(func(m, n int) string {
		return fmt.Sprintf("2026-%02d-%02dT%02d:00,%d", m+1, n/4+1, 6*(n%4), (n*7+m*5)%11+11+50*m)
	}, "at,v", 24)
	names := month(func(m, n int) string {
		return fmt.Sprintf("%c,%d,%d", 'p'+n, (n*3+m*4)%9+2+30*m, (n*5+m)%6+1)
	}, "shop,a,b", 5)
	scores := month(func(m, n int) string {
		return fmt.Sprintf("%d,%.2f,%.2f", n%2, float64((n*7+m*9)%20)/20, float64((n*3+m*5)%20)/20)
	}, "label,x,y", 20)
	links := month(func(m, n int) string { return fmt.Sprintf("%c,%c,%d", 'a'+n%2, 'x'+n%3, n+11+10*m) }, "from,to,n", 6)
	deps := month(func(m, n int) string { return fmt.Sprintf("%c,%c", 'a'+n+m, 'b'+n+m) }, "from,to", 4)
	prices := month(func(m, n int) string {
		return fmt.Sprintf("2026-%02d-%02d,%d,%d,%d,%d,%d", m+1, n+1, 10+n+5*m, 14+n+5*m, 8+n+5*m, 12+(n*3)%5+5*m, 1000+n*100*(m+1))
	}, "Date,Open,High,Low,Close,Volume", 9)
	forest := month(func(m, n int) string {
		mid := float64(n-2) / 2
		return fmt.Sprintf("t%d,%.1f,%.1f,%.1f", n, mid+float64(m), mid-0.6+float64(m), mid+0.7+float64(m))
	}, "test,effect,lo,hi", 5)
	steps := month(func(m, n int) string { return fmt.Sprintf("s%d,%d", n, []int{100, -20, 15, -30}[n]*(m+1)) }, "step,n", 4)
	survey := month(func(m, n int) string {
		said := []string{"Strongly disagree", "Disagree", "Neutral", "Agree", "Strongly agree"}
		return fmt.Sprintf("p%d,%s,%s", n, said[(n+m)%5], said[(n*n+2*m)%5])
	}, "who,Easy,Fast", 12)
	paths := month(func(m, n int) string { return fmt.Sprintf("d%d/f%d,%d", n%2, n, 10*n+5+40*m) }, "path,size", 6)
	plan := month(func(m, n int) string {
		return fmt.Sprintf("task %d,2026-%02d-%02d,2026-%02d-%02d", n, m+1, n*3+1, m+1, n*3+4+m)
	}, "task,start,end", 4)

	for _, c := range []struct {
		files [2]string
		args  string
	}{
		{days, ""}, {days, "-y a"}, {days, "--type bar"}, {days, "--type bar-horizontal"}, {days, "--type stacked-bars"}, {days, "--type line-stacked"},
		{days, "--type scatter -x a -y b"}, {days, "--split"}, {days, "-y a --labels"}, {days, "-y a --type bar --labels"}, {days, "--type heatmap"},
		{days, "-y a --type calendar"}, {days, "--type parallel -x day"},
		{days, "--rolling 3"}, {days, "-y a --change"}, {days, "--rebase 100"}, {days, "--every week --mean"}, {days, "--log y"}, {days, "-y a --footnote made_by_hand"},
		{hours, "--every day --mean --spread sd"}, {hours, "--every day --mean --spread sd --type bar"}, {hours, "--every day --mean --low-high --type line"},
		{hours, "--every day --mean --low-high --type bar"}, {hours, "--every day --mean --points"}, {hours, "--every day --low-high"},
		{hours, "--limit 40"}, {hours, "--limit 70 --type line"}, {hours, "--limit 15,40 --type line"}, {days, "--split --limit a=30"}, {days, "--split --same-scale"},
		{days, "-y a --type line --log y --limit 90"}, {days, "-y a --max 90 --min 5"}, {days, "--type heatmap --max 90"}, {days, "--name a=Alpha --labels"},
		{names, "-y a --target 20 --type bar-horizontal"}, {names, "-y a --target b"}, {names, "-y a --mark q=opened"}, {names, "--split --mark q/r=closed"}, {names, "-y a --limit 25 --mark q=opened"}, {names, ""}, {names, "-y a"}, {names, "-y a --type pie"}, {names, "--type heatmap"}, {names, "--type heatmap --labels"},
		{names, "-y a --target 20"}, {names, "-y a --limit 5,25 --labels"}, {names, "-y a --sort desc --type bar-horizontal"}, {names, "--type parallel"},
		{scores, "--type roc"}, {scores, "--type pr"}, {links, "--type sankey"}, {deps, "--type dependencies"}, {prices, "--type candlestick"},
		{prices, "--type candlestick --rolling 3"}, {forest, "-y effect --low lo --high hi --target 0"}, {forest, "-y effect --low lo --high hi"},
		{steps, "--type waterfall"}, {survey, "--type likert"}, {paths, "--type treemap"}, {plan, "--type range"},
	} {
		args := strings.Fields(c.args)
		first := csvIn(c.files[0], args...)
		if first.code != 0 {
			t.Errorf("%q: month 1 alone: exit %d, %s", c.args, first.code, first.stderr)
			continue
		}
		if err := os.WriteFile("last.json", []byte(first.stdout), 0o600); err != nil {
			t.Fatal(err)
		}
		alone, over := csvIn(c.files[1], args...), csvIn(c.files[1], append(args, "--over", "last.json")...)
		if alone.code != 0 || over.code != 0 {
			t.Errorf("%q: exits %d and %d: %s%s", c.args, alone.code, over.code, alone.stderr, over.stderr)
			continue
		}
		if at, a, o := differs(t, alone.stdout, over.stdout); at != "" {
			t.Errorf("%q: %s is %s, and laid over %s", c.args, at, a, o)
		}
	}
}

// differs is the first place, its path, at which two JSON texts differ in
// what they hold, and what each has there; "" where they are alike.
func differs(t *testing.T, a, b string) (at, of, in string) {
	t.Helper()
	var x, y any
	if json.Unmarshal([]byte(a), &x) != nil || json.Unmarshal([]byte(b), &y) != nil {
		t.Fatalf("not JSON:\n%s\n%s", a, b)
	}
	return differsAt("", x, y)
}

func differsAt(at string, x, y any) (string, string, string) {
	switch x := x.(type) {
	case map[string]any:
		y, ok := y.(map[string]any)
		if !ok {
			break
		}
		keys := map[string]bool{}
		for k := range x {
			keys[k] = true
		}
		for k := range y {
			keys[k] = true
		}
		for _, k := range slices.Sorted(maps.Keys(keys)) {
			if p, a, b := differsAt(at+"."+k, x[k], y[k]); p != "" {
				return p, a, b
			}
		}
		return "", "", ""
	case []any:
		y, ok := y.([]any)
		if !ok || len(x) != len(y) {
			break
		}
		for n := range x {
			if p, a, b := differsAt(fmt.Sprintf("%s[%d]", at, n), x[n], y[n]); p != "" {
				return p, a, b
			}
		}
		return "", "", ""
	}
	if a, b := jsonOf(x), jsonOf(y); a != b {
		return at, a, b
	}
	return "", "", ""
}

// --limit, --target and --mark given in the call win over the file's, as
// --title does, and what was typed into the file by hand stays (t553):
// limit 4 was drawn and named over --limit 5, its bars red by 5.
func TestCSVOverKeepsAHandsPartAndNotTheCalls(t *testing.T) {
	const jan = "day,n\n2026-01-01,3\n2026-01-02,6\n2026-01-03,9\n2026-01-04,2\n"
	const feb = "day,n\n2026-02-01,4\n2026-02-02,7\n2026-02-03,18\n2026-02-04,1\n"
	inTempDir(t, nil)
	save := func(o any) {
		t.Helper()
		if err := os.WriteFile("last.json", []byte(jsonOf(o)), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	first := chartOf(optionOf(t, csvIn(jan, "--type", "bar", "--limit", "4", "--mark", "2026-01-02=v1.0")))
	save(first)
	r := csvIn(feb, "--type", "bar", "--limit", "5", "--mark", "2026-02-03=v1.1", "--over", "last.json")
	alone := csvIn(feb, "--type", "bar", "--limit", "5", "--mark", "2026-02-03=v1.1")
	if at, a, o := differs(t, alone.stdout, r.stdout); at != "" {
		t.Errorf("--limit 5 and v1.1: %s is %s, and laid over %s", at, a, o)
	}
	if want := "left out last.json's description, xAxis.data, series.markLine.data and data of 1 series: csv draws them from the CSV"; !strings.Contains(r.stderr, want) {
		t.Errorf("the note, want %q: %s", want, r.stderr)
	}

	// By hand: a colour, an axis's name and end, a line's place, a band.
	hand := chartOf(optionOf(t, csvIn(jan, "--type", "line")))
	hand["xAxis"].(map[string]any)["name"] = "day of the month"
	hand["yAxis"].(map[string]any)["max"] = 40
	s := hand["series"].([]any)[0].(map[string]any)
	s["itemStyle"] = map[string]any{"color": "#123456"}
	s["markLine"] = map[string]any{"data": []any{map[string]any{"name": "opened", "xAxis": "2026-02-02"}}}
	s["markArea"] = map[string]any{"data": []any{[]any{map[string]any{"xAxis": "2026-02-02"}, map[string]any{"xAxis": "2026-02-03"}}}}
	save(hand)
	for _, args := range [][]string{nil, {"--limit", "5"}} {
		r = csvIn(feb, append([]string{"--type", "line", "--over", "last.json"}, args...)...)
		o := chartOf(optionOf(t, r))
		one := path(t, o, "series", 0)
		if path(t, o, "xAxis", "name") != "day of the month" || path(t, o, "yAxis", "max") != 40.0 || path(t, one, "itemStyle", "color") != "#123456" ||
			!strings.Contains(jsonOf(path(t, one, "markLine", "data")), `{"name":"opened","xAxis":"2026-02-02"}`) ||
			!strings.Contains(jsonOf(path(t, one, "markArea", "data")), `[{"xAxis":"2026-02-02"},{"xAxis":"2026-02-03"}]`) {
			t.Errorf("%v: a hand's part is gone: %s", args, jsonOf(o))
		}
		if args != nil && !strings.Contains(jsonOf(path(t, one, "markLine")), `"yAxis":5`) {
			t.Errorf("no limit beside the hand's line: %s", jsonOf(one))
		}
	}

	// A part of an option has no month in it: its ends hold, but for
	// those the call gives.
	save(map[string]any{"visualMap": map[string]any{"max": 100}, "yAxis": map[string]any{"max": 100, "name": "2026"}})
	const grid = "shop,mon,tue\na,1,2\nb,3,9\n"
	for want, args := range map[float64][]string{100: {"--type", "heatmap"}, 50: {"--type", "heatmap", "--max", "50"}} {
		if got := path(t, chartOf(optionOf(t, csvIn(grid, append(args, "--over", "last.json")...))), "visualMap", "max"); got != want {
			t.Errorf("%v: a scale to %v, want %v", args, got, want)
		}
	}
	for want, args := range map[float64][]string{100: nil, 50: {"--max", "50"}} {
		o := chartOf(optionOf(t, csvIn(feb, append(args, "--over", "last.json")...)))
		if got := path(t, o, "yAxis", "max"); got != want || path(t, o, "yAxis", "name") != "2026" {
			t.Errorf("%v: an axis to %v, want %v", args, got, want)
		}
	}
}
