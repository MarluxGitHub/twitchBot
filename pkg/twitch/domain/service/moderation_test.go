package service

import (
	"strings"
	"testing"
	"time"

	"marluxGitHub/twitchbot/pkg/twitch/domain/model"

	"github.com/adeithe/go-twitch/irc"
)

func newModeration(t *testing.T, mut func(*model.ModerationConfig)) (*ModerationServiceImpl, *fakeAPI) {
	t.Helper()
	cfg := &model.Config{}
	cfg.Twitch.Channel = "chan"
	cfg.Twitch.Username = "bot"
	cfg.Moderation = model.ModerationConfig{Enabled: true, BlockLinks: true, CapsMinLength: 10, Warn: true}
	if mut != nil {
		mut(&cfg.Moderation)
	}
	cfg.Normalize()
	api := &fakeAPI{}
	m := NewModerationService(cfg, api)
	return m, api
}

func TestLinkDetection(t *testing.T) {
	cases := map[string]bool{
		"schaut mal https://example.com/x":    true,
		"www.beispiel.de ist cool":            true,
		"geht auf twitch.tv/foo":              true,
		"joins discord.gg/abc":                true,
		"z.B. so und e.g. so":                 false,
		"das war ein Super-Moment!":           false,
		"version 1.2.3 ist da":                false,
		"ich liebe dieses Spiel.Das ist toll": false,
	}
	for text, want := range cases {
		if got := linkPattern.MatchString(text); got != want {
			t.Errorf("linkPattern(%q) = %v, want %v", text, got, want)
		}
	}
}

func TestEvaluateFilters(t *testing.T) {
	m, _ := newModeration(t, func(c *model.ModerationConfig) { c.BlockedWords = []string{"Spoilerwort"} })

	check := func(text string, perm Permission, wantBad bool, wantReason string) {
		t.Helper()
		v, bad := m.evaluate(text, "anna", perm)
		if bad != wantBad || (wantBad && !strings.Contains(v.reason, wantReason)) {
			t.Errorf("evaluate(%q, perm=%d) = (%+v, %v), want bad=%v reason~%q", text, perm, v, bad, wantBad, wantReason)
		}
	}
	check("hallo zusammen", PermEveryone, false, "")
	check("schaut auf https://spam.example", PermEveryone, true, "Link")
	check("ICH SCHREIBE GANZ LAUT HIER", PermEveryone, true, "Großbuchstaben")
	check("HI LEUTE", PermEveryone, false, "") // unter capsMinLength
	check("das ist ein SPOILERWORT leider", PermEveryone, true, "Wort")
	// VIPs, Mods und Broadcaster sind ausgenommen, Subs nicht.
	check("schaut auf https://spam.example", PermVIP, false, "")
	check("schaut auf https://spam.example", PermModerator, false, "")
	check("schaut auf https://spam.example", PermSubscriber, true, "Link")
}

func TestEvaluateDisabled(t *testing.T) {
	m, _ := newModeration(t, func(c *model.ModerationConfig) { c.Enabled = false })
	if _, bad := m.evaluate("https://spam.example", "anna", PermEveryone); bad {
		t.Error("deaktivierte Moderation darf nichts beanstanden")
	}
}

func TestPermitAllowsLinksTemporarily(t *testing.T) {
	m, _ := newModeration(t, nil)
	now := time.Now()
	m.now = func() time.Time { return now }

	m.Permit("Anna", 60*time.Second)
	if _, bad := m.evaluate("https://ok.example", "anna", PermEveryone); bad {
		t.Error("Link trotz !permit beanstandet")
	}
	if _, bad := m.evaluate("https://ok.example", "bob", PermEveryone); !bad {
		t.Error("!permit gilt nur für den genannten Nutzer")
	}
	now = now.Add(61 * time.Second)
	if _, bad := m.evaluate("https://ok.example", "anna", PermEveryone); !bad {
		t.Error("Erlaubnis hätte ablaufen müssen")
	}
}

func TestCheckDeletesAndWarnsOnce(t *testing.T) {
	m, api := newModeration(t, func(c *model.ModerationConfig) { c.TimeoutSeconds = 10 })
	sender := irc.ChatSender{ID: 55, Username: "spammer", DisplayName: "Spammer"}
	bad := irc.ChatMessage{ID: "msg-1", Text: "kauft hier https://spam.example", Sender: sender, Channel: "chan"}

	warned := make(chan string, 4)
	reply := func(s string) { warned <- s }

	if !m.Check(bad, reply) {
		t.Fatal("Check sollte die Nachricht beanstanden")
	}
	select {
	case w := <-warned:
		if !strings.Contains(w, "@Spammer") {
			t.Errorf("Warnung: %q", w)
		}
	case <-time.After(time.Second):
		t.Fatal("keine Warnung")
	}

	api.mu.Lock()
	if len(api.deleted) != 1 || api.deleted[0] != "msg-1" {
		t.Errorf("gelöscht: %v", api.deleted)
	}
	if len(api.timeouts) != 1 || !strings.HasPrefix(api.timeouts[0], "55:") {
		t.Errorf("Timeouts: %v", api.timeouts)
	}
	api.mu.Unlock()

	// Zweiter Verstoß direkt danach: löschen ja, erneut warnen nein (Drosselung).
	bad.ID = "msg-2"
	m.Check(bad, reply)
	time.Sleep(100 * time.Millisecond)
	select {
	case w := <-warned:
		t.Errorf("zweite Warnung trotz Drosselung: %q", w)
	default:
	}
	api.mu.Lock()
	defer api.mu.Unlock()
	if len(api.deleted) != 2 {
		t.Errorf("zweite Nachricht nicht gelöscht: %v", api.deleted)
	}
}

func TestCheckIgnoresCleanMessages(t *testing.T) {
	m, api := newModeration(t, nil)
	msg := irc.ChatMessage{ID: "m", Text: "ein ganz normaler Satz", Sender: irc.ChatSender{Username: "anna"}}
	if m.Check(msg, func(string) {}) {
		t.Fatal("saubere Nachricht beanstandet")
	}
	time.Sleep(50 * time.Millisecond)
	api.mu.Lock()
	defer api.mu.Unlock()
	if len(api.deleted) != 0 {
		t.Errorf("unerwartet gelöscht: %v", api.deleted)
	}
}
