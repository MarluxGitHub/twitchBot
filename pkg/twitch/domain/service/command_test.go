package service

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"marluxGitHub/twitchbot/pkg/twitch/domain/events"
	"marluxGitHub/twitchbot/pkg/twitch/domain/model"
	"marluxGitHub/twitchbot/pkg/twitch/domain/store"

	"github.com/adeithe/go-twitch/irc"
)

// fakeIRC captures replies instead of talking to Twitch.
type fakeIRC struct{ sent []string }

func (f *fakeIRC) Connect(ctx context.Context, token string) error { return nil }
func (f *fakeIRC) SetToken(token string)                           {}
func (f *fakeIRC) SendMessage(channel, message string)             { f.sent = append(f.sent, message) }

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
	counters, err := store.NewJSONCounterStore(filepath.Join(t.TempDir(), "counters.json"))
	if err != nil {
		t.Fatal(err)
	}
	cfg := &model.Config{}
	cfg.Twitch.Channel = "chan"

	bus := events.NewBus()
	evCh, unsub := bus.Subscribe()
	defer unsub()

	svc := NewCommandService(cfg, bus, counters)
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
