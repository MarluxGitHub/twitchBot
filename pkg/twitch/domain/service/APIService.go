package service

import (
	"context"
	"errors"
	"sync"
	"time"

	"marluxGitHub/twitchbot/pkg/twitch/domain/model"

	"github.com/adeithe/go-twitch/api"
)

// StreamInfo is a trimmed view of a Twitch stream used by chat commands and
// (later) the stats overlay.
type StreamInfo struct {
	Live      bool
	Title     string
	Game      string
	Viewers   int
	StartedAt time.Time
}

// APIService wraps the Twitch Helix client. The token can be rotated at runtime
// (the OAuth refresh loop calls SetToken with each new access token).
type APIService interface {
	// SetToken (re)builds the Helix client authenticated with token. Safe to
	// call repeatedly as the token is refreshed.
	SetToken(token string)
	// Client returns the current authenticated Helix client, or nil before the
	// first SetToken.
	Client() *api.Client
	// StreamInfo returns the live stream for login. When the channel is offline
	// the returned StreamInfo has Live=false and no error.
	StreamInfo(ctx context.Context, login string) (StreamInfo, error)
}

type APIServiceImpl struct {
	config *model.Config

	mu     sync.RWMutex
	client *api.Client
}

func (t *APIServiceImpl) SetToken(token string) {
	client := api.New(t.config.Twitch.ClientID, api.WithDefaultBearerToken(token))
	t.mu.Lock()
	t.client = client
	t.mu.Unlock()
}

func (t *APIServiceImpl) Client() *api.Client {
	t.mu.RLock()
	defer t.mu.RUnlock()
	return t.client
}

func (t *APIServiceImpl) StreamInfo(ctx context.Context, login string) (StreamInfo, error) {
	client := t.Client()
	if client == nil {
		return StreamInfo{}, errors.New("helix client not initialized")
	}

	resp, err := client.Streams.List().Username([]string{login}).Do(ctx)
	if err != nil {
		return StreamInfo{}, err
	}
	if len(resp.Data) == 0 {
		return StreamInfo{Live: false}, nil // channel is offline
	}

	s := resp.Data[0]
	return StreamInfo{
		Live:      true,
		Title:     s.Title,
		Game:      s.GameName,
		Viewers:   s.ViewerCount,
		StartedAt: s.StartedAt,
	}, nil
}

func NewAPIService(config *model.Config) APIService {
	return &APIServiceImpl{config: config}
}
