package service

import (
	"context"
	"io"
	"log/slog"
	"sync"
	"testing"
	"time"

	"marluxGitHub/twitchbot/pkg/twitch/domain/events"
	"marluxGitHub/twitchbot/pkg/twitch/domain/model"
)

type syncIRC struct {
	mu   sync.Mutex
	sent []string
}

func (s *syncIRC) Connect(context.Context, string) error { return nil }
func (s *syncIRC) SetToken(string)                       {}
func (s *syncIRC) SendMessage(_, m string) {
	s.mu.Lock()
	s.sent = append(s.sent, m)
	s.mu.Unlock()
}
func (s *syncIRC) count() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.sent)
}

type fixedStats struct{ live bool }

func (f fixedStats) Run(context.Context) {}
func (f fixedStats) NoteFollower(string) {}
func (f fixedStats) Refresh()            {}
func (f fixedStats) Snapshot() StatsSnapshot {
	return StatsSnapshot{Stream: &events.StreamStats{Live: f.live}}
}

func runTimer(t *testing.T, live bool, chatLines int) int {
	t.Helper()
	cfg := &model.Config{}
	cfg.Twitch.Channel = "chan"
	cfg.Timers.Messages = []string{"hallo"}
	cfg.Timers.MinChatMessages = 2
	cfg.Normalize()

	bus := events.NewBus()
	fake := &syncIRC{}
	svc := &TimerServiceImpl{config: cfg, bus: bus, stats: fixedStats{live: live}, irc: fake, log: discardLogger(), tick: 80 * time.Millisecond}

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { svc.Run(ctx); close(done) }()
	time.Sleep(20 * time.Millisecond) // Subscribe abwarten
	for i := 0; i < chatLines; i++ {
		bus.Publish(events.NewChatActivity("u", ""))
	}
	time.Sleep(130 * time.Millisecond) // genau ein Tick
	cancel()
	<-done
	return fake.count()
}

func TestTimerPostsWhenLiveAndChatActive(t *testing.T) {
	if n := runTimer(t, true, 3); n != 1 {
		t.Errorf("gesendet = %d, want 1", n)
	}
}

func TestTimerSkipsWhenOffline(t *testing.T) {
	if n := runTimer(t, false, 3); n != 0 {
		t.Errorf("offline gesendet = %d, want 0", n)
	}
}

func TestTimerSkipsWithoutChatActivity(t *testing.T) {
	if n := runTimer(t, true, 1); n != 0 {
		t.Errorf("ohne Aktivität gesendet = %d, want 0", n)
	}
}

func discardLogger() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }
