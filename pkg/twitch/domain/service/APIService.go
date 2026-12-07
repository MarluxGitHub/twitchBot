package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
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

	// SetBroadcasterToken setzt das Token des Kanalinhabers für Schreibzugriffe
	// (Titel/Spiel, Shoutouts, Clips, Followage). Leer = nicht verfügbar.
	SetBroadcasterToken(token string)
	// HasBroadcaster meldet, ob ein Broadcaster-Token gesetzt ist.
	HasBroadcaster() bool
	// User löst einen Login auf (ID und Anzeigename).
	User(ctx context.Context, login string) (UserInfo, error)
	// ChannelInfo liefert Titel und zuletzt gespieltes Spiel – auch offline.
	ChannelInfo(ctx context.Context, broadcasterID string) (ChannelInfo, error)
	// SetTitle ändert den Stream-Titel (Scope channel:manage:broadcast).
	SetTitle(ctx context.Context, broadcasterID, title string) error
	// SetGame sucht ein Spiel per Name und setzt es; liefert den offiziellen Namen.
	SetGame(ctx context.Context, broadcasterID, name string) (string, error)
	// Shoutout löst einen offiziellen Twitch-Shoutout aus (Scope moderator:manage:shoutouts).
	Shoutout(ctx context.Context, fromID, toID string) error
	// CreateClip erzeugt einen Clip (Scope clips:edit; Kanal muss live sein).
	CreateClip(ctx context.Context, broadcasterID string) (clipID string, err error)
	// FollowedSince liefert, seit wann userID dem Kanal folgt (ok=false: folgt nicht).
	FollowedSince(ctx context.Context, broadcasterID, userID string) (since time.Time, ok bool, err error)
	// DeleteChatMessage löscht eine Chatnachricht (Scope moderator:manage:chat_messages
	// beim Bot, der dafür Moderator sein muss).
	DeleteChatMessage(ctx context.Context, broadcasterID, moderatorID, messageID string) error
	// Timeout sperrt userID für seconds Sekunden (Scope moderator:manage:banned_users).
	Timeout(ctx context.Context, broadcasterID, moderatorID, userID string, seconds int, reason string) error
}

// UserInfo sind die für den Bot relevanten Nutzerdaten.
type UserInfo struct {
	ID          string
	Login       string
	DisplayName string
}

// ChannelInfo beschreibt den aktuellen Kanalzustand (unabhängig von Live-Status).
type ChannelInfo struct {
	Title string
	Game  string
}

// helixHTTPClient hat ein Timeout; http.DefaultClient hätte keines.
var helixHTTPClient = &http.Client{Timeout: 10 * time.Second}

type APIServiceImpl struct {
	config  *model.Config
	baseURL string // Helix-Basis-URL; überschreibbar für Tests

	mu               sync.RWMutex
	token            string
	broadcasterToken string
	client           *api.Client
	users            map[string]UserInfo // Cache: Login (klein) -> Nutzer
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
	endpoint := fmt.Sprintf("%s/channels/followers?first=1&broadcaster_id=%s", t.baseURL, url.QueryEscape(broadcasterID))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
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
	return &APIServiceImpl{config: config, baseURL: helixBaseURL, users: map[string]UserInfo{}}
}
