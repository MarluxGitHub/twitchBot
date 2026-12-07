package service

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	"marluxGitHub/twitchbot/pkg/twitch/domain/events"
	"marluxGitHub/twitchbot/pkg/twitch/domain/model"
)

const defaultStatsInterval = 30 * time.Second

// StatsSnapshot is the authoritative current stats state, served via /api/state
// so a freshly opened overlay renders before the next poll/event.
type StatsSnapshot struct {
	Stream         *events.StreamStats    `json:"stream,omitempty"`
	LatestFollower *events.LatestFollower `json:"latestFollower,omitempty"`
}

// StatsService polls Helix for stream stats and the latest follower, publishing
// bus events on change and exposing the current snapshot.
type StatsService interface {
	// Run polls until ctx is cancelled. Blocks; run it in a goroutine.
	Run(ctx context.Context)
	Snapshot() StatsSnapshot
	// NoteFollower trägt einen neuen Follower sofort ein (z. B. aus EventSub),
	// ohne den nächsten Poll abzuwarten, und veröffentlicht ihn auf dem Bus.
	NoteFollower(name string)
	// Refresh stößt einen sofortigen Poll an (z. B. bei stream.online/offline).
	Refresh()
}

type StatsServiceImpl struct {
	config   *model.Config
	bus      events.Bus
	api      APIService
	interval time.Duration

	refreshCh chan struct{}

	mu             sync.RWMutex
	stream         *events.StreamStats
	latestFollower *events.LatestFollower
}

func NewStatsService(config *model.Config, bus events.Bus, api APIService) StatsService {
	return &StatsServiceImpl{
		config:    config,
		bus:       bus,
		api:       api,
		interval:  defaultStatsInterval,
		refreshCh: make(chan struct{}, 1),
	}
}

func (s *StatsServiceImpl) Run(ctx context.Context) {
	broadcasterID := s.resolveBroadcasterID(ctx)
	followersDisabled := broadcasterID == ""

	ticker := time.NewTicker(s.interval)
	defer ticker.Stop()

	s.poll(ctx, broadcasterID, &followersDisabled)
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.poll(ctx, broadcasterID, &followersDisabled)
		case <-s.refreshCh:
			s.poll(ctx, broadcasterID, &followersDisabled)
		}
	}
}

func (s *StatsServiceImpl) Refresh() {
	select {
	case s.refreshCh <- struct{}{}:
	default: // es steht bereits ein Refresh an
	}
}

func (s *StatsServiceImpl) NoteFollower(name string) {
	if name == "" {
		return
	}
	s.mu.Lock()
	total := 1
	if s.latestFollower != nil {
		total = s.latestFollower.Total + 1
	}
	f := events.LatestFollower{Name: name, Total: total}
	s.latestFollower = &f
	s.mu.Unlock()
	s.bus.Publish(events.NewLatestFollower(f))
}

func (s *StatsServiceImpl) Snapshot() StatsSnapshot {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return StatsSnapshot{Stream: s.stream, LatestFollower: s.latestFollower}
}

// resolveBroadcasterID looks up the channel's user id, retrying briefly. Returns
// "" if it cannot be resolved (the follower poll is then skipped, stats still
// run).
func (s *StatsServiceImpl) resolveBroadcasterID(ctx context.Context) string {
	for attempt := 0; attempt < 3; attempt++ {
		cctx, cancel := context.WithTimeout(ctx, helixTimeout)
		id, err := s.api.UserID(cctx, s.config.Twitch.Channel)
		cancel()
		if err == nil {
			return id
		}
		select {
		case <-ctx.Done():
			return ""
		case <-time.After(5 * time.Second):
		}
	}
	slog.Warn("Broadcaster-ID nicht auflösbar, Follower-Abfrage deaktiviert", "component", "stats")
	return ""
}

func (s *StatsServiceImpl) poll(ctx context.Context, broadcasterID string, followersDisabled *bool) {
	cctx, cancel := context.WithTimeout(ctx, helixTimeout)
	defer cancel()

	if stats, err := s.api.StreamInfo(cctx, s.config.Twitch.Channel); err == nil {
		s.mu.Lock()
		changed := s.stream == nil || *s.stream != stats
		s.stream = &stats
		s.mu.Unlock()
		if changed {
			s.bus.Publish(events.NewStreamStats(stats))
		}
	}

	if broadcasterID == "" || *followersDisabled {
		return
	}
	follower, ok, err := s.api.LatestFollower(cctx, broadcasterID)
	if err != nil {
		var statusErr *HelixStatusError
		if errors.As(err, &statusErr) && statusErr.Status == 403 {
			// Dauerhaftes Problem: Scope moderator:read:followers fehlt oder der
			// Bot ist kein Moderator. Weitere Versuche wären sinnlos.
			slog.Warn("Letzter Follower nicht verfügbar, Abfrage deaktiviert (benötigt Scope moderator:read:followers und den Bot als Moderator)", "component", "stats", "err", err)
			*followersDisabled = true
		} else {
			// Vermutlich ein vorübergehender Fehler (Netzwerk, 5xx, abgelaufenes
			// Token) – beim nächsten Poll erneut versuchen.
			slog.Warn("Follower-Abfrage fehlgeschlagen, neuer Versuch beim nächsten Poll", "component", "stats", "err", err)
		}
		return
	}
	if !ok {
		return // channel has no followers yet
	}
	s.mu.Lock()
	changed := s.latestFollower == nil || s.latestFollower.Name != follower.Name
	s.latestFollower = &follower
	s.mu.Unlock()
	if changed {
		s.bus.Publish(events.NewLatestFollower(follower))
	}
}
