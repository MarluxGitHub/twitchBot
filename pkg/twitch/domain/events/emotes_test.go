package events

import (
	"reflect"
	"testing"
)

func TestParseEmotes(t *testing.T) {
	got := ParseEmotes("1902:12-16/25:0-4,6-10")
	want := []Emote{{"25", 0, 4}, {"25", 6, 10}, {"1902", 12, 16}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ParseEmotes = %+v, want %+v", got, want)
	}
}

func TestParseEmotesIgnoresGarbage(t *testing.T) {
	if got := ParseEmotes(""); got != nil {
		t.Errorf("leer → %v", got)
	}
	got := ParseEmotes("x:a-b/:1-2/25:5-3/25:7-9/kaputt")
	want := []Emote{{"25", 7, 9}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ParseEmotes = %+v, want %+v", got, want)
	}
}
