package service

import (
	"context"
	"log/slog"
	"time"

	"marluxGitHub/twitchbot/pkg/twitch/domain/events"
	"marluxGitHub/twitchbot/pkg/twitch/domain/model"
)

const defaultTimerMessage = "Willkommen im Stream! Gefällt dir, was du siehst? Dann lass gern einen Follow da 💜 Mit !commands siehst du, was ich kann."

// TimerService postet rotierende Nachrichten in den Chat – aber nur, wenn es
// sich lohnt: der Kanal ist live (konfigurierbar) und seit der letzten
// Timer-Nachricht wurde im Chat tatsächlich geschrieben.
type TimerService interface {
	// Run blockiert, bis ctx beendet wird.
	Run(ctx context.Context)
}

type TimerServiceImpl struct {
	config *model.Config
	bus    events.Bus
	stats  StatsService
	irc    IRCService
	log    *slog.Logger
	// tick überschreibt das konfigurierte Intervall (nur für Tests).
	tick time.Duration
}

func NewTimerService(config *model.Config, bus events.Bus, stats StatsService, irc IRCService) TimerService {
	return &TimerServiceImpl{config: config, bus: bus, stats: stats, irc: irc, log: slog.With("component", "timer")}
}

func (s *TimerServiceImpl) Run(ctx context.Context) {
	cfg := s.config.Timers
	messages := cfg.Messages
	if len(messages) == 0 {
		messages = []string{defaultTimerMessage}
	}
	interval := time.Duration(cfg.IntervalSeconds) * time.Second
	if interval <= 0 {
		interval = 10 * time.Minute
	}
	if s.tick > 0 {
		interval = s.tick
	}
	onlyLive := cfg.OnlyWhenLive == nil || *cfg.OnlyWhenLive

	evCh, unsubscribe := s.bus.Subscribe()
	defer unsubscribe()

	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	chatLines, next := 0, 0
	for {
		select {
		case <-ctx.Done():
			return
		case ev := <-evCh:
			if ev.Kind == events.KindChatActivity {
				chatLines++
			}
		case <-ticker.C:
			if onlyLive {
				if snap := s.stats.Snapshot(); snap.Stream == nil || !snap.Stream.Live {
					s.log.Debug("Timer übersprungen: Kanal offline")
					continue
				}
			}
			if chatLines < cfg.MinChatMessages {
				s.log.Debug("Timer übersprungen: zu wenig Chat-Aktivität", "nachrichten", chatLines, "minimum", cfg.MinChatMessages)
				continue
			}
			s.irc.SendMessage(s.config.Twitch.Channel, messages[next%len(messages)])
			next++
			chatLines = 0
		}
	}
}
