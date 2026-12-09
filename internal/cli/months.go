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
