package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sync"
	"time"

	"marluxGitHub/twitchbot/pkg/twitch/domain/events"
	"marluxGitHub/twitchbot/pkg/twitch/domain/model"

	"github.com/adeithe/go-twitch/api"
)

const helixBaseURL = "https://api.twitch.tv/helix"

// HelixStatusError ist ein Nicht-200-Ergebnis eines direkten Helix-Aufrufs.
type HelixStatusError struct {
	Endpoint string
	Status   int
	Body     string
}

func (e *HelixStatusError) Error() string {
	return fmt.Sprintf("%s: status %d: %s", e.Endpoint, e.Status, e.Body)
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
	// the result has Live=false and no error.
	StreamInfo(ctx context.Context, login string) (events.StreamStats, error)
	// UserID resolves a login name to its numeric Twitch user id.
	UserID(ctx context.Context, login string) (string, error)
	// LatestFollower returns the most recent follower of broadcasterID. ok is
	// false when the channel has no followers. Requires the moderator:read:followers
	// scope and the token's user to be a moderator of (or) the broadcaster.
	LatestFollower(ctx context.Context, broadcasterID string) (follower events.LatestFollower, ok bool, err error)
}

// helixHTTPClient hat ein Timeout; http.DefaultClient hätte keines.
var helixHTTPClient = &http.Client{Timeout: 10 * time.Second}

type APIServiceImpl struct {
	config *model.Config

	mu     sync.RWMutex
	token  string
	client *api.Client
}

func (t *APIServiceImpl) SetToken(token string) {
	client := api.New(t.config.Twitch.ClientID, api.WithDefaultBearerToken(token))
	t.mu.Lock()
	t.token = token
	t.client = client
	t.mu.Unlock()
}

func (t *APIServiceImpl) Client() *api.Client {
	t.mu.RLock()
	defer t.mu.RUnlock()
	return t.client
}

func (t *APIServiceImpl) StreamInfo(ctx context.Context, login string) (events.StreamStats, error) {
	client := t.Client()
	if client == nil {
		return events.StreamStats{}, errors.New("helix client not initialized")
	}

	resp, err := client.Streams.List().Username([]string{login}).Do(ctx)
	if err != nil {
		return events.StreamStats{}, err
	}
	if len(resp.Data) == 0 {
		return events.StreamStats{Live: false}, nil // channel is offline
	}

	s := resp.Data[0]
	return events.StreamStats{
		Live:      true,
		Viewers:   s.ViewerCount,
		StartedAt: s.StartedAt,
		Title:     s.Title,
		Game:      s.GameName,
	}, nil
}

func (t *APIServiceImpl) UserID(ctx context.Context, login string) (string, error) {
	client := t.Client()
	if client == nil {
		return "", errors.New("helix client not initialized")
	}
	resp, err := client.Users.List().Login([]string{login}).Do(ctx)
	if err != nil {
		return "", err
	}
	if len(resp.Data) == 0 {
		return "", fmt.Errorf("user %q not found", login)
	}
	return resp.Data[0].ID, nil
}

func (t *APIServiceImpl) LatestFollower(ctx context.Context, broadcasterID string) (events.LatestFollower, bool, error) {
	t.mu.RLock()
	token := t.token
	t.mu.RUnlock()
	if token == "" {
		return events.LatestFollower{}, false, errors.New("helix client not initialized")
	}

	// The go-twitch client has no followers method, so call Helix directly.
	url := fmt.Sprintf("%s/channels/followers?first=1&broadcaster_id=%s", helixBaseURL, broadcasterID)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return events.LatestFollower{}, false, err
	}
	req.Header.Set("Client-Id", t.config.Twitch.ClientID)
	req.Header.Set("Authorization", "Bearer "+token)

	resp, err := helixHTTPClient.Do(req)
	if err != nil {
		return events.LatestFollower{}, false, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return events.LatestFollower{}, false, &HelixStatusError{Endpoint: "channels/followers", Status: resp.StatusCode, Body: string(body)}
	}

	var out struct {
		Total int `json:"total"`
		Data  []struct {
			UserName string `json:"user_name"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return events.LatestFollower{}, false, err
	}
	if len(out.Data) == 0 {
		return events.LatestFollower{Total: out.Total}, false, nil
	}
	return events.LatestFollower{Name: out.Data[0].UserName, Total: out.Total}, true, nil
}

func NewAPIService(config *model.Config) APIService {
	return &APIServiceImpl{config: config}
}
