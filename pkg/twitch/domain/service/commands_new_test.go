package service

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"marluxGitHub/twitchbot/pkg/twitch/domain/events"
	"marluxGitHub/twitchbot/pkg/twitch/domain/store"
)

func run(t *testing.T, svc CommandService, text string, perm Permission) []string {
	t.Helper()
	fake := &fakeIRC{}
	svc.HandleCommand(fake, msg(text, perm))
	return fake.sent
}

func one(t *testing.T, got []string) string {
	t.Helper()
	if len(got) != 1 {
		t.Fatalf("erwartete genau eine Antwort, bekam %v", got)
	}
	return got[0]
}

func TestTitleShowAndSet(t *testing.T) {
	api := &fakeAPI{broadcaster: true, channel: map[string]ChannelInfo{"100": {Title: "Boss-Training", Game: "Elden Ring"}}}
	svc, _, _, _ := newTestService(t, api)

	if got := one(t, run(t, svc, "!title", PermEveryone)); got != "Titel: Boss-Training" {
		t.Errorf("Titel anzeigen: %q", got)
	}
	// Viewer dürfen nicht ändern: Argument wird ignoriert, Titel nur angezeigt.
	run(t, svc, "!title Hacked", PermEveryone)
	if len(api.titles) != 0 {
		t.Fatal("Viewer konnte den Titel ändern")
	}
	if got := one(t, run(t, svc, "!title Neuer Titel", PermModerator)); got != "Titel geändert: Neuer Titel" {
		t.Errorf("Titel ändern: %q", got)
	}
	if len(api.titles) != 1 || api.titles[0] != "Neuer Titel" {
		t.Errorf("gesetzt: %v", api.titles)
	}
	if got := one(t, run(t, svc, "!title "+strings.Repeat("x", 141), PermModerator)); !strings.Contains(got, "zu lang") {
		t.Errorf("zu langer Titel: %q", got)
	}
}

func TestTitleWithoutBroadcasterExplains(t *testing.T) {
	api := &fakeAPI{channel: map[string]ChannelInfo{"100": {Title: "x"}}}
	svc, _, _, _ := newTestService(t, api)
	if got := one(t, run(t, svc, "!title Neu", PermModerator)); !strings.Contains(got, "Broadcaster-Zugang") {
		t.Errorf("erwartete Hinweis auf Broadcaster-Zugang, bekam %q", got)
	}
}

func TestTitleScopeErrorIsExplained(t *testing.T) {
	api := &fakeAPI{broadcaster: true, setTitleErr: &HelixStatusError{Status: http.StatusForbidden}, channel: map[string]ChannelInfo{"100": {}}}
	svc, _, _, _ := newTestService(t, api)
	if got := one(t, run(t, svc, "!title Neu", PermModerator)); !strings.Contains(got, "Scope") {
		t.Errorf("erwartete Scope-Hinweis, bekam %q", got)
	}
}

func TestGameShowAndSet(t *testing.T) {
	api := &fakeAPI{broadcaster: true, channel: map[string]ChannelInfo{"100": {Game: "Elden Ring"}}}
	svc, _, _, _ := newTestService(t, api)
	if got := one(t, run(t, svc, "!game", PermEveryone)); got != "Gespielt wird: Elden Ring" {
		t.Errorf("Spiel anzeigen: %q", got)
	}
	if got := one(t, run(t, svc, "!spiel hades", PermModerator)); got != "Spiel geändert: Hades" {
		t.Errorf("Spiel ändern: %q", got)
	}
}

func TestShoutoutOfficialAndFallback(t *testing.T) {
	users := map[string]UserInfo{
		"chan": {ID: "100", Login: "chan", DisplayName: "Chan"},
		"anna": {ID: "7", Login: "anna", DisplayName: "Anna"},
		"bot":  {ID: "9", Login: "bot", DisplayName: "Bot"},
	}
	api := &fakeAPI{broadcaster: true, users: users, channel: map[string]ChannelInfo{"7": {Game: "Hades"}}}
	svc, _, _, _ := newTestService(t, api)

	got := one(t, run(t, svc, "!so @Anna", PermModerator))
	if !strings.Contains(got, "@Anna") || !strings.Contains(got, "https://twitch.tv/anna") || !strings.Contains(got, "Hades") {
		t.Errorf("Shoutout-Text: %q", got)
	}
	if len(api.shoutouts) != 1 || api.shoutouts[0] != "100>7" {
		t.Errorf("offizieller Shoutout: %v", api.shoutouts)
	}

	// Scheitert der offizielle Shoutout (z. B. Cooldown), kommt trotzdem die Chat-Nachricht.
	api.shoutoutErr = &HelixStatusError{Status: http.StatusTooManyRequests}
	if got := one(t, run(t, svc, "!so anna", PermModerator)); !strings.Contains(got, "@Anna") {
		t.Errorf("Fallback-Text: %q", got)
	}

	if got := one(t, run(t, svc, "!so niemand", PermModerator)); !strings.Contains(got, "gibt es nicht") {
		t.Errorf("unbekannter Nutzer: %q", got)
	}
	if got := run(t, svc, "!so anna", PermEveryone); len(got) != 0 {
		t.Errorf("Viewer darf !so nicht nutzen: %v", got)
	}
}

func TestClip(t *testing.T) {
	api := &fakeAPI{}
	svc, _, _, _ := newTestService(t, api)
	if got := one(t, run(t, svc, "!clip", PermEveryone)); !strings.Contains(got, "Broadcaster-Zugang") {
		t.Errorf("ohne Broadcaster: %q", got)
	}

	api.broadcaster = true
	svc2, _, _, _ := newTestService(t, api)
	if got := one(t, run(t, svc2, "!clip", PermEveryone)); !strings.Contains(got, "https://clips.twitch.tv/ClipXYZ") {
		t.Errorf("Clip-Link fehlt: %q", got)
	}

	api.clipErr = &HelixStatusError{Status: http.StatusNotFound}
	svc3, _, _, _ := newTestService(t, api)
	if got := one(t, run(t, svc3, "!clip", PermEveryone)); !strings.Contains(got, "live") {
		t.Errorf("offline: %q", got)
	}
}

func TestFollowage(t *testing.T) {
	since := time.Now().AddDate(-1, -2, -3)
	users := map[string]UserInfo{
		"chan": {ID: "100", Login: "chan", DisplayName: "Chan"},
		"anna": {ID: "7", Login: "anna", DisplayName: "Anna"},
	}
	api := &fakeAPI{broadcaster: true, users: users, followed: map[string]time.Time{"7": since}}
	svc, _, _, _ := newTestService(t, api)

	got := one(t, run(t, svc, "!followage anna", PermEveryone))
	if !strings.Contains(got, "Anna folgt chan seit 1 Jahr, 2 Monaten und 3 Tagen") {
		t.Errorf("Followage: %q", got)
	}
	if got := one(t, run(t, svc, "!followage chan", PermModerator)); !strings.Contains(got, "Kanalinhaber") {
		t.Errorf("Kanalinhaber: %q", got)
	}
	// Der Absender selbst (ID 0 in den Test-Nachrichten) folgt nicht.
	if got := one(t, run(t, svc, "!followage", PermModerator)); !strings.Contains(got, "noch nicht") {
		t.Errorf("Nicht-Follower: %q", got)
	}
}

func TestDiceAndCoin(t *testing.T) {
	svc, _, _, _ := newTestService(t, &fakeAPI{})
	if got := one(t, run(t, svc, "!würfel 20", PermModerator)); !strings.Contains(got, "(W20)") {
		t.Errorf("W20: %q", got)
	}
	if got := one(t, run(t, svc, "!dice 1", PermModerator)); !strings.Contains(got, "Nutzung") {
		t.Errorf("ungültige Seitenzahl: %q", got)
	}
	got := one(t, run(t, svc, "!münze", PermModerator))
	if !strings.Contains(got, "Kopf") && !strings.Contains(got, "Zahl") {
		t.Errorf("Münze: %q", got)
	}
}

func TestCommandsListRespectsPermission(t *testing.T) {
	svc, _, cmds, _ := newTestService(t, &fakeAPI{})
	_ = cmds.Put("discord", store.CustomCommand{Response: "x"})
	_ = cmds.Put("modonly", store.CustomCommand{Response: "x", Level: "mod"})

	viewer := one(t, run(t, svc, "!commands", PermEveryone))
	for _, want := range []string{"!uptime", "!discord", "!clip"} {
		if !strings.Contains(viewer, want) {
			t.Errorf("Viewer-Liste ohne %s: %s", want, viewer)
		}
	}
	// Als Wörter vergleichen, damit z. B. "!so" nicht in "!sonstiges" gefunden würde.
	words := strings.Fields(viewer)
	has := func(w string) bool {
		for _, x := range words {
			if x == w {
				return true
			}
		}
		return false
	}
	for _, hidden := range []string{"!addcom", "!so", "!modonly", "!help", "!death", "!permit"} {
		if has(hidden) {
			t.Errorf("Viewer-Liste enthält %s: %s", hidden, viewer)
		}
	}
	mod := one(t, run(t, svc, "!befehle", PermModerator))
	for _, want := range []string{"!addcom", "!modonly", "!so"} {
		if !strings.Contains(mod, want) {
			t.Errorf("Mod-Liste ohne %s: %s", want, mod)
		}
	}
}

func TestAddComOptionsAndLevels(t *testing.T) {
	svc, _, cmds, _ := newTestService(t, &fakeAPI{})

	run(t, svc, "!addcom -cd=30 -level=sub vipinfo Nur für Subs", PermModerator)
	c, ok := cmds.Lookup("vipinfo")
	if !ok || c.Response != "Nur für Subs" || c.Cooldown != 30 || c.Level != "sub" {
		t.Fatalf("gespeichert: %+v ok=%v", c, ok)
	}

	// Stufe wird durchgesetzt.
	if got := run(t, svc, "!vipinfo", PermEveryone); len(got) != 0 {
		t.Errorf("Viewer durfte Sub-Befehl nutzen: %v", got)
	}
	if got := one(t, run(t, svc, "!vipinfo", PermSubscriber)); got != "Nur für Subs" {
		t.Errorf("Sub-Antwort: %q", got)
	}

	// editcom: nur Option ändern, Text bleibt.
	run(t, svc, "!editcom -level=all vipinfo", PermModerator)
	c, _ = cmds.Lookup("vipinfo")
	if c.Response != "Nur für Subs" || c.Level != "" || c.Cooldown != 30 {
		t.Errorf("nach editcom: %+v", c)
	}

	if got := one(t, run(t, svc, "!addcom -cd=abc x y", PermModerator)); !strings.Contains(got, "Cooldown") {
		t.Errorf("ungültiger Cooldown: %q", got)
	}
	if got := one(t, run(t, svc, "!addcom -foo=1 x y", PermModerator)); !strings.Contains(got, "Unbekannte Option") {
		t.Errorf("unbekannte Option: %q", got)
	}
	if got := one(t, run(t, svc, "!addcom nur", PermModerator)); !strings.Contains(got, "Nutzung") {
		t.Errorf("fehlende Antwort: %q", got)
	}
	if _, ok := cmds.Lookup("nur"); ok {
		t.Error("Befehl ohne Antworttext wurde angelegt")
	}
}

func TestCustomCooldownApplies(t *testing.T) {
	svc, _, cmds, _ := newTestService(t, &fakeAPI{})
	_ = cmds.Put("slow", store.CustomCommand{Response: "ok", Cooldown: 60})
	fake := &fakeIRC{}
	svc.HandleCommand(fake, msg("!slow", PermEveryone))
	svc.HandleCommand(fake, msg("!slow", PermEveryone))
	if len(fake.sent) != 1 {
		t.Errorf("Cooldown ignoriert: %v", fake.sent)
	}
	svc.HandleCommand(fake, msg("!slow", PermModerator)) // Mods umgehen Cooldowns
	if len(fake.sent) != 2 {
		t.Errorf("Mod sollte Cooldown umgehen: %v", fake.sent)
	}
}

func TestTestAlertCommand(t *testing.T) {
	svc, _, _, bus := newTestService(t, &fakeAPI{})
	ch, unsub := bus.Subscribe()
	defer unsub()

	if got := run(t, svc, "!testalert cheer Anna 500", PermEveryone); len(got) != 0 {
		t.Fatalf("Viewer durfte !testalert nutzen: %v", got)
	}
	run(t, svc, "!testalert cheer @Anna 500", PermModerator)
	select {
	case ev := <-ch:
		a, ok := ev.Payload.(events.Alert)
		if !ok || a.Type != events.AlertCheer || a.User != "Anna" || a.Amount != 500 || !a.Test {
			t.Fatalf("Alert = %+v", ev.Payload)
		}
	case <-time.After(time.Second):
		t.Fatal("kein Alert")
	}
	if got := one(t, run(t, svc, "!testalert unsinn", PermModerator)); !strings.Contains(got, "Nutzung") {
		t.Errorf("ungültiger Typ: %q", got)
	}
}

type recordingPermitter struct{ users []string }

func (r *recordingPermitter) Permit(user string, _ time.Duration) { r.users = append(r.users, user) }

func TestPermitCommand(t *testing.T) {
	svc, _, _, _ := newTestService(t, &fakeAPI{})
	if got := one(t, run(t, svc, "!permit anna", PermModerator)); !strings.Contains(got, "nicht aktiv") {
		t.Errorf("ohne Moderation: %q", got)
	}
	p := &recordingPermitter{}
	svc.SetPermitter(p)
	svc.config.Moderation.PermitSeconds = 45
	if got := one(t, run(t, svc, "!permit @Anna", PermModerator)); !strings.Contains(got, "45 Sekunden") {
		t.Errorf("Bestätigung: %q", got)
	}
	if len(p.users) != 1 || p.users[0] != "anna" {
		t.Errorf("Permit-Aufruf: %v", p.users)
	}
}

func TestFormatSince(t *testing.T) {
	now := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
	cases := []struct {
		since time.Time
		want  string
	}{
		{now.Add(-3 * time.Hour), "weniger als einem Tag"},
		{time.Date(2026, 12, 6, 0, 0, 0, 0, time.UTC), "1 Tag"},
		{time.Date(2026, 11, 7, 0, 0, 0, 0, time.UTC), "1 Monat"},
		{time.Date(2025, 12, 7, 0, 0, 0, 0, time.UTC), "1 Jahr"},
		{time.Date(2024, 9, 4, 0, 0, 0, 0, time.UTC), "2 Jahren, 3 Monaten und 3 Tagen"},
		{time.Date(2026, 5, 7, 0, 0, 0, 0, time.UTC), "7 Monaten"},
		{time.Date(2025, 12, 31, 0, 0, 0, 0, time.UTC), "11 Monaten und 6 Tagen"},
	}
	for _, c := range cases {
		if got := formatSince(c.since, now); got != c.want {
			t.Errorf("formatSince(%s) = %q, want %q", c.since.Format("2006-01-02"), got, c.want)
		}
	}
}

func TestOverlayCommand(t *testing.T) {
	svc, _, _, bus := newTestService(t, &fakeAPI{})
	ch, unsub := bus.Subscribe()
	defer unsub()

	if got := run(t, svc, "!overlay tode aus", PermEveryone); len(got) != 0 {
		t.Fatalf("Viewer durfte schalten: %v", got)
	}
	if got := one(t, run(t, svc, "!overlay tode aus", PermModerator)); got != "Overlay Tode ist jetzt aus." {
		t.Errorf("ausschalten: %q", got)
	}
	select {
	case ev := <-ch:
		p, ok := ev.Payload.(events.OverlayVisibility)
		if ev.Kind != events.KindOverlayVisibility || !ok || p.Name != "deaths" || p.Visible {
			t.Fatalf("Event = %+v", ev)
		}
	case <-time.After(time.Second):
		t.Fatal("kein Event")
	}
	if svc.overlays.Visible("deaths") {
		t.Fatal("Zustand nicht gespeichert")
	}

	// Ohne Angabe wird umgeschaltet; Aliase (deutsch/englisch) funktionieren.
	if got := one(t, run(t, svc, "!overlay deaths", PermModerator)); got != "Overlay Tode ist jetzt an." {
		t.Errorf("umschalten: %q", got)
	}
	if got := one(t, run(t, svc, "!overlay katzen off", PermModerator)); got != "Overlay Katzen ist jetzt aus." {
		t.Errorf("Alias: %q", got)
	}

	list := one(t, run(t, svc, "!overlay", PermModerator))
	if !strings.Contains(list, "Katzen ✗") || !strings.Contains(list, "Tode ✓") {
		t.Errorf("Liste: %q", list)
	}

	if got := one(t, run(t, svc, "!overlay alle aus", PermModerator)); got != "Alle Overlays sind jetzt aus." {
		t.Errorf("alle aus: %q", got)
	}
	if len(svc.overlays.Hidden()) != 8 {
		t.Errorf("Hidden = %v", svc.overlays.Hidden())
	}
	if got := one(t, run(t, svc, "!overlay unsinn", PermModerator)); !strings.Contains(got, "kenne ich nicht") {
		t.Errorf("unbekannt: %q", got)
	}
	if got := one(t, run(t, svc, "!overlay chat vielleicht", PermModerator)); !strings.Contains(got, "Nutzung") {
		t.Errorf("ungültiger Zustand: %q", got)
	}
}
