package service

import (
	"sync"

	"marluxGitHub/twitchbot/pkg/twitch/domain/model"

	"github.com/adeithe/go-twitch/api"
)

// APIService wraps the Twitch Helix client. The token can be rotated at runtime
// (the OAuth refresh loop calls SetToken with each new access token).
type APIService interface {
	// SetToken (re)builds the Helix client authenticated with token. Safe to
	// call repeatedly as the token is refreshed.
	SetToken(token string)
	// Client returns the current authenticated Helix client, or nil before the
	// first SetToken.
	Client() *api.Client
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

func NewAPIService(config *model.Config) APIService {
	return &APIServiceImpl{config: config}
}
