package service

import (
	"fmt"
	"strings"
	"time"
)

// formatUptime rendert eine Dauer als "3h 12m" (bzw. "12m" unter einer Stunde).
func formatUptime(d time.Duration) string {
	d = d.Round(time.Minute)
	h := int(d.Hours())
	m := int(d.Minutes()) % 60
	if h > 0 {
		return fmt.Sprintf("%dh %dm", h, m)
	}
	return fmt.Sprintf("%dm", m)
}

// plural wählt Singular oder Plural passend zur Anzahl.
func plural(n int, one, many string) string {
	if n == 1 {
		return fmt.Sprintf("1 %s", one)
	}
	return fmt.Sprintf("%d %s", n, many)
}

// formatSince beschreibt die Zeitspanne zwischen since und now auf Deutsch,
// z. B. "1 Jahr, 2 Monaten und 3 Tagen" (Dativ, passend zu "seit …").
func formatSince(since, now time.Time) string {
	if now.Before(since) {
		now = since
	}
	years := now.Year() - since.Year()
	months := int(now.Month()) - int(since.Month())
	days := now.Day() - since.Day()
	if days < 0 {
		months--
		// Tage des Vormonats ausleihen.
		days += time.Date(now.Year(), now.Month(), 0, 0, 0, 0, 0, time.UTC).Day()
	}
	if months < 0 {
		years--
		months += 12
	}

	var parts []string
	if years > 0 {
		parts = append(parts, plural(years, "Jahr", "Jahren"))
	}
	if months > 0 {
		parts = append(parts, plural(months, "Monat", "Monaten"))
	}
	if days > 0 {
		parts = append(parts, plural(days, "Tag", "Tagen"))
	}
	switch len(parts) {
	case 0:
		return "weniger als einem Tag"
	case 1:
		return parts[0]
	default:
		return strings.Join(parts[:len(parts)-1], ", ") + " und " + parts[len(parts)-1]
	}
}
