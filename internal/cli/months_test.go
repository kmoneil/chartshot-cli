package cli

import (
	"strings"
	"testing"
	"time"
)

// monthly is a file whose months are dates, with a plan March is over.
const monthly = "month,spend,plan\n2026-01,52,55\n2026-02,50,55\n2026-03,61,60\n"

// Months that x draws as labels are named in the chart's language
// (t142). An axis of labels is drawn as written in any locale, so under
// --locale de a file's 2026-03 stayed 2026-03 against a plan, and
// --every month's was Mar, beside 80.000 on the other axis. The names
// are the ones the server writes on a time axis in that language.
func TestCSVNamesMonthsOnLabelsInTheChartsLanguage(t *testing.T) {
	twoYears := "month,n\n2025-12,1\n2026-01,2\n"
	for _, c := range []struct {
		name, csv string
		args      []string
		axis      string
		want      string
	}{
		{"a file's months against a plan", monthly, []string{"--limit", "plan", "--locale", "de"}, "xAxis", `["Jan","Feb","Mrz"]`},
		{"with no locale", monthly, []string{"--limit", "plan"}, "xAxis", `["Jan","Feb","Mar"]`},
		{"horizontal bars", monthly, []string{"-y", "spend", "--limit", "plan", "--type", "bar-horizontal", "--locale", "fr"}, "yAxis", `["Jan","Fév","Mars"]`},
		{"a locale written in capitals", monthly, []string{"-y", "spend", "--limit", "plan", "--type", "bar-horizontal", "--locale", "PT-BR"}, "yAxis", `["Jan","Fev","Mar"]`},
		{"two years", twoYears, []string{"--target", "5", "--type", "bar-horizontal", "--locale", "de"}, "yAxis", `["Dez 2025","Jan 2026"]`},
		{"two years in Japanese", twoYears, []string{"--target", "5", "--type", "bar-horizontal", "--locale", "ja"}, "yAxis", `["2025年12月","2026年1月"]`},
		{"--every month against a limit", days("2026-01-01", 90), []string{"--every", "month", "-y", "visits", "--limit", "1000", "--locale", "de"}, "xAxis", `["Jan","Feb","Mrz"]`},
		{"--every month in its numbers' order", days("2026-01-01", 90), []string{"--every", "month", "--type", "bar", "-y", "visits", "--sort", "desc", "--locale", "es"}, "xAxis", `["mar","feb","ene"]`},
		{"--every month in Chinese", days("2026-01-01", 90), []string{"--every", "month", "-y", "visits", "--limit", "1000", "--type", "bar-horizontal", "--locale", "zh"}, "yAxis", `["1月","2月","3月"]`},
	} {
		r := csvIn(c.csv, c.args...)
		// The names' axis, the first where a column of targets has a
		// hidden one beside it (bandedTargets).
		axis := path(t, chartOf(optionOf(t, r)), c.axis)
		if list, ok := axis.([]any); ok {
			axis = list[0]
		}
		if got := jsonOf(path(t, axis, "data")); got != c.want {
			t.Errorf("%s: %s, want %s\n%s", c.name, got, c.want, r.stderr)
		}
	}
	// A pie's slices, and the note of what misses a plan.
	o := chartOf(optionOf(t, csvIn(monthly, "-y", "spend", "--type", "pie", "--locale", "ja")))
	if got := jsonOf(path(t, o, "series", 0, "data", 2)); got != `{"name":"3月","value":61}` {
		t.Errorf("a pie's slice: %s", got)
	}
	if r := csvIn(monthly, "--limit", "plan", "--locale", "de"); !strings.Contains(r.stderr, "chartshot csv: 1 of 3 is over plan, drawn in red: Mrz\n") {
		t.Errorf("the miss: %q", r.stderr)
	}
	// The language --over's file carries is the chart's, where --locale
	// gives none.
	inTempDir(t, map[string]string{"march.json": `{"option": {"title": {"text": "March"}}, "locale": "de"}`})
	if got := jsonOf(path(t, chartOf(optionOf(t, csvIn(monthly, "--limit", "plan", "--over", "march.json"))), "xAxis", 0, "data")); got != `["Jan","Feb","Mrz"]` {
		t.Errorf("--over's locale: %s", got)
	}
	// Named in any language, they are months still, as the English ones
	// are: what is said of them does not turn on the language.
	for _, locale := range []string{"en", "de", "zh"} {
		r := csvIn(days("2026-01-01", 90), "--every", "month", "-y", "visits", "--type", "scatter", "--locale", locale)
		if r.code == exitOK || !strings.Contains(r.stderr, "month holds months, years, quarters or times of day") {
			t.Errorf("a scatter of months, %s: %+v", locale, r)
		}
	}
	// On a time axis the months stay dates, which the server names; the
	// description names them as it does (t439).
	r := csvIn(monthly, "-y", "spend", "--type", "bar", "--locale", "de")
	if o := chartOf(optionOf(t, r)); path(t, o, "xAxis", "type") != "time" || strings.Contains(jsonOf(path(t, o, "series")), "Mrz") ||
		!strings.Contains(jsonOf(path(t, o, "aria")), "Jan to Mrz 2026") {
		t.Errorf("a time axis: %s", r.stdout)
	}
}

// --highlight takes a month by the name it is drawn with, by its English
// one and by its date, and a miss offers the names drawn.
func TestCSVHighlightTakesAMonthInTheChartsLanguage(t *testing.T) {
	args := []string{"-y", "spend", "--type", "bar-horizontal", "--locale", "de", "--highlight"}
	byDate := csvIn(monthly, append(args, "2026-03")...)
	if byDate.code != exitOK || !strings.Contains(byDate.stdout, `"itemStyle"`) {
		t.Fatalf("--highlight 2026-03: %+v", byDate)
	}
	for _, name := range []string{"Mrz", "mrz", "Mar"} {
		if r := csvIn(monthly, append(args, name)...); r.code != exitOK || r.stdout != byDate.stdout {
			t.Errorf("--highlight %s: exit %d, %s; want what --highlight 2026-03 draws", name, r.code, r.stdout)
		}
	}
	r := csvIn(monthly, append(args, "März")...)
	if r.code != exitUsage || !strings.Contains(r.stderr, "did you mean `Mrz`?") || !strings.Contains(r.stderr, "the names along x Jan, Feb and Mrz") {
		t.Errorf("--highlight März: %+v", r)
	}
}

// Every language the server draws in has its months, as the server's
// time axis writes them: a name of csv's own beside one of the server's
// would be two spellings of a month on one page.
func TestEveryLocaleHasItsMonths(t *testing.T) {
	march, december := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC), time.Date(2025, 12, 1, 0, 0, 0, 0, time.UTC)
	for locale, want := range map[string][2]string{
		"":      {"Mar", "Dec 2025"},
		"en":    {"Mar", "Dec 2025"},
		"de":    {"Mrz", "Dez 2025"},
		"es":    {"mar", "dic 2025"},
		"fr":    {"Mars", "Déc 2025"},
		"ja":    {"3月", "2025年12月"},
		"pt-br": {"Mar", "Dez 2025"},
		"zh":    {"3月", "2025年12月"},
	} {
		if got := [2]string{monthLabel(march, locale, false), monthLabel(december, locale, true)}; got != want {
			t.Errorf("%q: %v, want %v", locale, got, want)
		}
	}
	// A year is written as a date writes it: the year 0000, which a date
	// can be, is not 0 (found by FuzzCSV).
	first := time.Date(0, 1, 1, 0, 0, 0, 0, time.UTC)
	if got := [2]string{monthLabel(first, "", true), monthLabel(first, "ja", true)}; got != [2]string{"Jan 0000", "0000年1月"} {
		t.Errorf("the year 0000: %v", got)
	}
	for locale, names := range monthsIn {
		for m, name := range names {
			if name == "" {
				t.Errorf("%s has no name for month %d", locale, m+1)
			}
		}
	}
}

// --locale is a language the server writes in, checked as given (t349):
// csv --locale xx wrote a file the server refused, and url's link drew
// nothing. It may be written in capitals or with _; a language and its
// country is told to give the language. On a sankey or a treemap, whose
// labels csv writes as the file writes its numbers, it changes nothing
// drawn, and says so.
func TestLocaleIsALanguageTheServerWrites(t *testing.T) {
	for given, want := range map[string]string{"DE": "de", "pt_BR": "pt-br", "zh": "zh"} {
		r := csvIn(monthly, "--locale", given)
		if r.code != 0 || !strings.Contains(r.stdout, `"locale": "`+want+`"`) {
			t.Errorf("--locale %s: %+v", given, r)
		}
	}
	for given, want := range map[string]string{
		"xx":    "option `--locale` does not take \"xx\": want a language the server writes: en, de, es, fr, ja, pt-br or zh\n",
		"de-DE": "option `--locale` does not take \"de-DE\": want the language alone, de: the server writes en, de, es, fr, ja, pt-br or zh\n",
	} {
		if r := csvIn(monthly, "--locale", given); r.code != exitUsage || !strings.Contains(r.stderr, "chartshot csv: "+want) {
			t.Errorf("csv --locale %s: %+v", given, r)
		}
		for _, command := range []string{"render", "url"} {
			if r := chartshot(command, "a.json", "--locale", given); r.code != exitUsage || !strings.Contains(r.stderr, "chartshot "+command+": "+want) {
				t.Errorf("%s --locale %s: %+v", command, given, r)
			}
		}
	}
	const flows = "from,to,amount\nBudget,Rent,1200.5\nBudget,Food,800\n"
	for _, kind := range []string{"sankey", "treemap"} {
		if r := csvIn(flows, "--type", kind, "--locale", "de"); !strings.Contains(r.stderr, "chartshot csv: --locale de changes nothing drawn on a "+kind+": it has no axis, and its labels are csv's, written as the file writes its numbers\n") {
			t.Errorf("%s: %s", kind, r.stderr)
		}
		if r := csvIn(flows, "--type", kind); strings.Contains(r.stderr, "--locale") {
			t.Errorf("%s with no --locale: %s", kind, r.stderr)
		}
	}
}
