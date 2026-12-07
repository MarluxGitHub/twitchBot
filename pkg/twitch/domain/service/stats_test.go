package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"marluxGitHub/twitchbot/pkg/twitch/domain/events"
	"marluxGitHub/twitchbot/pkg/twitch/domain/model"

	"github.com/adeithe/go-twitch/api"
)

// stubAPI lets a test control Helix responses and count follower lookups.
type stubAPI struct {
	APIService    // nicht benötigte Methoden: nil-Embed, Aufruf wäre ein Testfehler
	stats         events.StreamStats
	follower      events.LatestFollower
	followerOK    bool
	followerErr   error
	followerCalls int
}

func (s *stubAPI) SetToken(string)     {}
func (s *stubAPI) Client() *api.Client { return nil }
func (s *stubAPI) StreamInfo(context.Context, string) (events.StreamStats, error) {
	return s.stats, nil
}
func (s *stubAPI) UserID(context.Context, string) (string, error) { return "42", nil }
func (s *stubAPI) LatestFollower(context.Context, string) (events.LatestFollower, bool, error) {
	s.followerCalls++
	return s.follower, s.followerOK, s.followerErr
}

func collect(ch <-chan events.Event, d time.Duration) []events.Event {
	var out []events.Event
	deadline := time.After(d)
	for {
		select {
		case e := <-ch:
			out = append(out, e)
		case <-deadline:
			return out
		}
	}
}

func newStatsService(api APIService, bus events.Bus) *StatsServiceImpl {
	cfg := &model.Config{}
	cfg.Twitch.Channel = "chan"
	return &StatsServiceImpl{config: cfg, bus: bus, api: api, interval: time.Hour}
}

func TestStatsPollPublishesOnChange(t *testing.T) {
	api := &stubAPI{
		stats:      events.StreamStats{Live: true, Viewers: 10},
		follower:   events.LatestFollower{Name: "Alice", Total: 5},
		followerOK: true,
	}
	bus := events.NewBus()
	ch, unsub := bus.Subscribe()
	defer unsub()
	s := newStatsService(api, bus)
	disabled := false

	// First poll publishes both stream stats and the latest follower.
	s.poll(context.Background(), "42", &disabled)
	if evs := collect(ch, 100*time.Millisecond); len(evs) != 2 {
		t.Fatalf("first poll published %d events, want 2", len(evs))
	}

	// Unchanged poll publishes nothing.
	s.poll(context.Background(), "42", &disabled)
	if evs := collect(ch, 100*time.Millisecond); len(evs) != 0 {
		t.Fatalf("unchanged poll published %d events, want 0", len(evs))
	}

	// A viewer change publishes a single stream.stats event.
	api.stats = events.StreamStats{Live: true, Viewers: 11}
	s.poll(context.Background(), "42", &disabled)
	evs := collect(ch, 100*time.Millisecond)
	if len(evs) != 1 || evs[0].Kind != events.KindStreamStats {
		t.Fatalf("after viewer change, events = %v, want one stream.stats", evs)
	}

	snap := s.Snapshot()
	if snap.Stream == nil || snap.Stream.Viewers != 11 {
		t.Fatalf("snapshot stream = %+v, want viewers 11", snap.Stream)
	}
	if snap.LatestFollower == nil || snap.LatestFollower.Name != "Alice" {
		t.Fatalf("snapshot follower = %+v, want Alice", snap.LatestFollower)
	}
}

func TestStatsFollowerDegrade(t *testing.T) {
	api := &stubAPI{
		stats:       events.StreamStats{Live: false},
		followerErr: &HelixStatusError{Endpoint: "channels/followers", Status: 403, Body: "missing scope"},
	}
	bus := events.NewBus()
	s := newStatsService(api, bus)
	disabled := false

	s.poll(context.Background(), "42", &disabled)
	if !disabled {
		t.Fatal("expected follower polling to be disabled after a 403")
	}
	calls := api.followerCalls
	s.poll(context.Background(), "42", &disabled)
	if api.followerCalls != calls {
		t.Fatalf("LatestFollower called again after disable (%d -> %d)", calls, api.followerCalls)
	}
}

func TestStatsFollowerKeepsPollingOnTransientError(t *testing.T) {
	api := &stubAPI{
		stats:       events.StreamStats{Live: false},
		followerErr: errors.New("connection reset"),
	}
	s := newStatsService(api, events.NewBus())
	disabled := false

	s.poll(context.Background(), "42", &disabled)
	if disabled {
		t.Fatal("ein vorübergehender Fehler darf die Follower-Abfrage nicht dauerhaft abschalten")
	}
	s.poll(context.Background(), "42", &disabled)
	if api.followerCalls != 2 {
		t.Fatalf("LatestFollower calls = %d, want 2", api.followerCalls)
	}
}
