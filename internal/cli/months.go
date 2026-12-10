package cli

import (
	"fmt"
	"strings"
	"time"
)

// monthsIn is the months' short names in each language the server has,
// as its time axis writes them (its {MMM}, read off what it drew): where
// csv writes months as labels, which the server draws as written in any
// locale, they are the names a time axis has under the same one: Mrz,
// and not Mär. Japanese and Chinese write a month as its number, 3月.
var monthsIn = map[string][12]string{
	"en":    {"Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"},
	"de":    {"Jan", "Feb", "Mrz", "Apr", "Mai", "Jun", "Jul", "Aug", "Sep", "Okt", "Nov", "Dez"},
	"es":    {"ene", "feb", "mar", "abr", "may", "jun", "jul", "ago", "sep", "oct", "nov", "dic"},
	"fr":    {"Jan", "Fév", "Mars", "Avr", "Mai", "Juin", "Juil", "Août", "Sept", "Oct", "Nov", "Déc"},
	"pt-br": {"Jan", "Fev", "Mar", "Abr", "Mai", "Jun", "Jul", "Ago", "Set", "Out", "Nov", "Dez"},
}

// monthsAs is how a month is written along x: as a date (2026-03), which
// a time axis names in the locale it is drawn under; or where named, by
// its name in locale's language, for an axis of labels.
type monthsAs struct {
	named  bool
	locale string
}

// datesName is the days from first to last as an axis is named for
// them, its months in locale's language: 7–13 Dec 2026, 30 Nov – 6 Dez
// 2026, or 29 Dec 2025 – 4 Jan 2026, each part only as often as it
// changes; in Japanese and Chinese 2026年11月30日–12月6日.
func datesName(first, last time.Time, locale string) string {
	if l := strings.ToLower(strings.TrimSpace(locale)); l == "ja" || l == "zh" {
		ymd := func(t time.Time, year, month bool) string {
			s := fmt.Sprintf("%d日", t.Day())
			if month {
				s = fmt.Sprintf("%d月", int(t.Month())) + s
			}
			if year {
				s = t.Format("2006") + "年" + s
			}
			return s
		}
		years, months := first.Year() != last.Year(), first.Month() != last.Month() || first.Year() != last.Year()
		return ymd(first, true, true) + "–" + ymd(last, years, months)
	}
	dayMonth := func(t time.Time) string { return t.Format("2") + " " + monthLabel(t, locale, false) }
	year := func(t time.Time) string { return " " + t.Format("2006") }
	switch {
	case first.Year() != last.Year():
		return dayMonth(first) + year(first) + " – " + dayMonth(last) + year(last)
	case first.Month() != last.Month():
		return dayMonth(first) + " – " + dayMonth(last) + year(last)
	case first.Day() != last.Day():
		return first.Format("2") + "–" + dayMonth(last) + year(last)
	}
	return dayMonth(last) + year(last)
}

// monthLabel is t's month as a label in locale's language: Mrz, or with
// year, Mrz 2026; in Japanese and Chinese 3月, and 2026年3月. A locale
// with no names here is written in English, as no locale is.
func monthLabel(t time.Time, locale string, year bool) string {
	locale = strings.ToLower(strings.TrimSpace(locale))
	month := int(t.Month())
	if locale == "ja" || locale == "zh" {
		if year {
			return fmt.Sprintf("%s年%d月", t.Format("2006"), month)
		}
		return fmt.Sprintf("%d月", month)
	}
	names, ok := monthsIn[locale]
	if !ok {
		names = monthsIn["en"]
	}
	if year {
		// The year as a date writes it, 0000 and not 0.
		return names[month-1] + " " + t.Format("2006")
	}
	return names[month-1]
}
