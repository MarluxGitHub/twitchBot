package service

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"marluxGitHub/twitchbot/pkg/twitch/domain/events"
	"marluxGitHub/twitchbot/pkg/twitch/domain/model"
	"marluxGitHub/twitchbot/pkg/twitch/domain/store"

	"github.com/adeithe/go-twitch/api"
	"github.com/adeithe/go-twitch/irc"
)

// fakeIRC captures replies instead of talking to Twitch.
type fakeIRC struct{ sent []string }

func (f *fakeIRC) Connect(ctx context.Context, token string) error { return nil }
func (f *fakeIRC) SetToken(token string)                           {}
func (f *fakeIRC) SendMessage(channel, message string)             { f.sent = append(f.sent, message) }

// fakeAPI returns canned stream info without hitting Helix.
type fakeAPI struct {
	info events.StreamStats
	err  error
}

func (f *fakeAPI) SetToken(string)     {}
func (f *fakeAPI) Client() *api.Client { return nil }
func (f *fakeAPI) StreamInfo(context.Context, string) (events.StreamStats, error) {
	return f.info, f.err
}
func (f *fakeAPI) UserID(context.Context, string) (string, error) { return "123", nil }
func (f *fakeAPI) LatestFollower(context.Context, string) (events.LatestFollower, bool, error) {
	return events.LatestFollower{}, false, nil
}

func msg(text string, perm Permission) irc.ChatMessage {
	s := irc.ChatSender{Username: "viewer", DisplayName: "Viewer"}
	switch perm {
	case PermBroadcaster:
		s.IsBroadcaster = true
	case PermModerator:
		s.IsModerator = true
	case PermVIP:
		s.IsVIP = true
	case PermSubscriber:
		s.IsSubscriber = true
	}
	return irc.ChatMessage{Text: text, Channel: "chan", Sender: s}
}

func newTestService(t *testing.T, api APIService) (CommandService, store.CounterStore, store.CommandStore, events.Bus) {
	t.Helper()
	dir := t.TempDir()
	counters, err := store.NewJSONCounterStore(filepath.Join(dir, "counters.json"))
	if err != nil {
		t.Fatal(err)
	}
	cmds, err := store.NewJSONCommandStore(filepath.Join(dir, "commands.json"))
	if err != nil {
		t.Fatal(err)
	}
	quotes, err := store.NewJSONQuoteStore(filepath.Join(dir, "quotes.json"))
	if err != nil {
		t.Fatal(err)
	}
	cfg := &model.Config{}
	cfg.Twitch.Channel = "chan"
	bus := events.NewBus()
	svc := NewCommandService(cfg, bus, counters, cmds, quotes, api)
	return svc, counters, cmds, bus
}

func TestSenderPermission(t *testing.T) {
	cases := []struct {
		s    irc.ChatSender
		want Permission
	}{
		{irc.ChatSender{}, PermEveryone},
		{irc.ChatSender{IsSubscriber: true}, PermSubscriber},
		{irc.ChatSender{IsVIP: true}, PermVIP},
		{irc.ChatSender{IsModerator: true}, PermModerator},
		{irc.ChatSender{IsBroadcaster: true}, PermBroadcaster},
		{irc.ChatSender{IsBroadcaster: true, IsModerator: true}, PermBroadcaster},
	}
	for _, c := range cases {
		if got := senderPermission(c.s); got != c.want {
			t.Errorf("senderPermission(%+v) = %d, want %d", c.s, got, c.want)
		}
	}
}

func TestDeathsCommand(t *testing.T) {
	svc, counters, _, bus := newTestService(t, &fakeAPI{})
	evCh, unsub := bus.Subscribe()
	defer unsub()
	fake := &fakeIRC{}

	// A viewer must not be able to change the counter.
	svc.HandleCommand(fake, msg("!deaths +", PermEveryone))
	if got := counters.Get(counterDeaths); got != 0 {
		t.Fatalf("viewer changed counter to %d, want 0", got)
	}

	// A moderator increments it.
	svc.HandleCommand(fake, msg("!deaths +", PermModerator))
	if got := counters.Get(counterDeaths); got != 1 {
		t.Fatalf("after mod +, counter = %d, want 1", got)
	}

	// ...and a change publishes an event for the overlay.
	select {
	case ev := <-evCh:
		if ev.Kind != events.KindDeathCounterChanged {
			t.Fatalf("event kind = %q, want %q", ev.Kind, events.KindDeathCounterChanged)
		}
		p, ok := ev.Payload.(events.DeathCounterChanged)
		if !ok || p.Count != 1 {
			t.Fatalf("event payload = %+v, want count 1", ev.Payload)
		}
	case <-time.After(time.Second):
		t.Fatal("expected a death.counter.changed event")
	}

	// Setting an explicit value.
	svc.HandleCommand(fake, msg("!deaths 10", PermBroadcaster))
	if got := counters.Get(counterDeaths); got != 10 {
		t.Fatalf("after set, counter = %d, want 10", got)
	}
}

func TestCustomCommands(t *testing.T) {
	svc, _, cmds, _ := newTestService(t, &fakeAPI{})
	fake := &fakeIRC{}

	// A viewer cannot add a command.
	svc.HandleCommand(fake, msg("!addcom hi hello $user", PermEveryone))
	if _, ok := cmds.Get("hi"); ok {
		t.Fatal("viewer was able to add a command")
	}

	// A moderator adds it, then anyone can invoke it (with interpolation).
	svc.HandleCommand(fake, msg("!addcom hi hello $user", PermModerator))
	if r, ok := cmds.Get("hi"); !ok || r != "hello $user" {
		t.Fatalf("stored response = (%q, %v), want (\"hello $user\", true)", r, ok)
	}
	fake.sent = nil
	svc.HandleCommand(fake, msg("!hi", PermEveryone))
	if len(fake.sent) != 1 || fake.sent[0] != "hello Viewer" {
		t.Fatalf("custom command sent %v, want [hello Viewer]", fake.sent)
	}

	// Built-ins cannot be shadowed by custom commands.
	svc.HandleCommand(fake, msg("!addcom deaths nope", PermModerator))
	if _, ok := cmds.Get("deaths"); ok {
		t.Fatal("a built-in command was overwritten")
	}

	// Deleting works.
	svc.HandleCommand(fake, msg("!delcom hi", PermModerator))
	if _, ok := cmds.Get("hi"); ok {
		t.Fatal("delcom did not remove the command")
	}
}

func TestHypeCommand(t *testing.T) {
	svc, _, _, bus := newTestService(t, &fakeAPI{})
	evCh, unsub := bus.Subscribe()
	defer unsub()
	fake := &fakeIRC{}

	svc.HandleCommand(fake, msg("!hype", PermEveryone))
	select {
	case ev := <-evCh:
		if ev.Kind != events.KindHype {
			t.Fatalf("event kind = %q, want %q", ev.Kind, events.KindHype)
		}
	case <-time.After(time.Second):
		t.Fatal("expected a hype event")
	}
}

func TestRoleString(t *testing.T) {
	cases := map[Permission]string{
		PermBroadcaster: "broadcaster",
		PermModerator:   "moderator",
		PermVIP:         "vip",
		PermSubscriber:  "subscriber",
		PermEveryone:    "",
	}
	for p, want := range cases {
		if got := roleString(p); got != want {
			t.Errorf("roleString(%d) = %q, want %q", p, got, want)
		}
	}
}

func TestUptimeCommand(t *testing.T) {
	started := time.Now().Add(-90 * time.Minute)
	svc, _, _, _ := newTestService(t, &fakeAPI{info: events.StreamStats{Live: true, StartedAt: started}})
	fake := &fakeIRC{}

	svc.HandleCommand(fake, msg("!uptime", PermEveryone))
	if len(fake.sent) != 1 || fake.sent[0] != "Live for 1h 30m." {
		t.Fatalf("uptime sent %v, want [Live for 1h 30m.]", fake.sent)
	}

	// Offline path.
	svcOff, _, _, _ := newTestService(t, &fakeAPI{info: events.StreamStats{Live: false}})
	off := &fakeIRC{}
	svcOff.HandleCommand(off, msg("!uptime", PermEveryone))
	if len(off.sent) != 1 || off.sent[0] != "chan is currently offline." {
		t.Fatalf("offline uptime sent %v", off.sent)
	}
}
