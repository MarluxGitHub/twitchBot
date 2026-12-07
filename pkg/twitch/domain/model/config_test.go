package model

import (
	"strings"
	"testing"
)

func TestNormalizeSetsDefaults(t *testing.T) {
	c := Config{Twitch: TwitchConfig{Channel: " #MeinKanal "}}
	c.Normalize()
	if c.Twitch.Channel != "meinkanal" {
		t.Errorf("channel = %q, want meinkanal", c.Twitch.Channel)
	}
	if c.Server.Port != 8080 || c.Timers.IntervalSeconds != 600 || c.Timers.MinChatMessages != 5 {
		t.Errorf("defaults nicht gesetzt: %+v", c)
	}
	if c.Timers.OnlyWhenLive == nil || !*c.Timers.OnlyWhenLive {
		t.Error("OnlyWhenLive sollte standardmäßig true sein")
	}
}

func TestNormalizeKeepsExplicitOnlyWhenLiveFalse(t *testing.T) {
	f := false
	c := Config{Timers: TimerConfig{OnlyWhenLive: &f}}
	c.Normalize()
	if *c.Timers.OnlyWhenLive {
		t.Error("explizites false wurde überschrieben")
	}
}

func TestValidateReportsAllProblems(t *testing.T) {
	c := Config{Twitch: TwitchConfig{Username: "...", Channel: "x"}}
	c.Normalize()
	err := c.Validate()
	if err == nil {
		t.Fatal("Validate sollte fehlschlagen")
	}
	for _, want := range []string{"twitch.username", "twitch.clientId", "twitch.clientSecret"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("Fehler %q erwähnt %s nicht", err, want)
		}
	}
	if strings.Contains(err.Error(), "twitch.channel") {
		t.Errorf("channel ist gesetzt, darf nicht gemeldet werden: %v", err)
	}
}
