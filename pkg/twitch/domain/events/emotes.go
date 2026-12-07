package events

import (
	"sort"
	"strconv"
	"strings"
)

// ParseEmotes wandelt den IRC-Tag "emotes" (Format "25:0-4,6-10/1902:12-16")
// in eine nach Startposition sortierte Liste um. Ungültige Teile werden
// übersprungen.
func ParseEmotes(tag string) []Emote {
	if tag == "" {
		return nil
	}
	var out []Emote
	for _, group := range strings.Split(tag, "/") {
		id, ranges, ok := strings.Cut(group, ":")
		if !ok || id == "" {
			continue
		}
		for _, r := range strings.Split(ranges, ",") {
			from, to, ok := strings.Cut(r, "-")
			if !ok {
				continue
			}
			start, err1 := strconv.Atoi(from)
			end, err2 := strconv.Atoi(to)
			if err1 != nil || err2 != nil || start < 0 || end < start {
				continue
			}
			out = append(out, Emote{ID: id, Start: start, End: end})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Start < out[j].Start })
	return out
}
