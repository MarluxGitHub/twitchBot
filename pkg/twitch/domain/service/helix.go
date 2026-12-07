package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// errNoBroadcaster wird zurückgegeben, wenn eine Funktion das Token des
// Kanalinhabers braucht, aber keines konfiguriert ist.
var errNoBroadcaster = errors.New("kein Broadcaster-Token konfiguriert")

func (t *APIServiceImpl) SetBroadcasterToken(token string) {
	t.mu.Lock()
	t.broadcasterToken = token
	t.mu.Unlock()
}

func (t *APIServiceImpl) HasBroadcaster() bool {
	t.mu.RLock()
	defer t.mu.RUnlock()
	return t.broadcasterToken != ""
}

// tokenKind wählt, mit welchem Token ein Helix-Aufruf signiert wird.
type tokenKind int

const (
	asBot tokenKind = iota
	asBroadcaster
)

// helix führt einen Helix-Aufruf aus und dekodiert (falls out != nil) die
// JSON-Antwort. Nicht-2xx-Antworten werden zu *HelixStatusError.
func (t *APIServiceImpl) helix(ctx context.Context, kind tokenKind, method, path string, query url.Values, body any, out any) error {
	t.mu.RLock()
	token := t.token
	if kind == asBroadcaster {
		token = t.broadcasterToken
	}
	t.mu.RUnlock()
	if token == "" {
		if kind == asBroadcaster {
			return errNoBroadcaster
		}
		return errors.New("helix client not initialized")
	}

	endpoint := t.baseURL + path
	if len(query) > 0 {
		endpoint += "?" + query.Encode()
	}
	var reader io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reader = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, endpoint, reader)
	if err != nil {
		return err
	}
	req.Header.Set("Client-Id", t.config.Twitch.ClientID)
	req.Header.Set("Authorization", "Bearer "+token)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := helixHTTPClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return &HelixStatusError{Endpoint: strings.TrimPrefix(path, "/"), Status: resp.StatusCode, Body: strings.TrimSpace(string(b))}
	}
	if out == nil || resp.StatusCode == http.StatusNoContent {
		return nil
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

func (t *APIServiceImpl) User(ctx context.Context, login string) (UserInfo, error) {
	key := strings.ToLower(strings.TrimPrefix(strings.TrimSpace(login), "@"))
	t.mu.RLock()
	cached, ok := t.users[key]
	t.mu.RUnlock()
	if ok {
		return cached, nil
	}
	var res struct {
		Data []struct {
			ID          string `json:"id"`
			Login       string `json:"login"`
			DisplayName string `json:"display_name"`
		} `json:"data"`
	}
	if err := t.helix(ctx, asBot, http.MethodGet, "/users", url.Values{"login": {key}}, nil, &res); err != nil {
		return UserInfo{}, err
	}
	if len(res.Data) == 0 {
		return UserInfo{}, fmt.Errorf("nutzer %q nicht gefunden", login)
	}
	u := UserInfo{ID: res.Data[0].ID, Login: res.Data[0].Login, DisplayName: res.Data[0].DisplayName}
	t.mu.Lock()
	t.users[key] = u
	t.mu.Unlock()
	return u, nil
}

func (t *APIServiceImpl) ChannelInfo(ctx context.Context, broadcasterID string) (ChannelInfo, error) {
	var res struct {
		Data []struct {
			Title    string `json:"title"`
			GameName string `json:"game_name"`
		} `json:"data"`
	}
	if err := t.helix(ctx, asBot, http.MethodGet, "/channels", url.Values{"broadcaster_id": {broadcasterID}}, nil, &res); err != nil {
		return ChannelInfo{}, err
	}
	if len(res.Data) == 0 {
		return ChannelInfo{}, errors.New("kanal nicht gefunden")
	}
	return ChannelInfo{Title: res.Data[0].Title, Game: res.Data[0].GameName}, nil
}

func (t *APIServiceImpl) SetTitle(ctx context.Context, broadcasterID, title string) error {
	return t.helix(ctx, asBroadcaster, http.MethodPatch, "/channels", url.Values{"broadcaster_id": {broadcasterID}}, map[string]string{"title": title}, nil)
}

func (t *APIServiceImpl) SetGame(ctx context.Context, broadcasterID, name string) (string, error) {
	var games struct {
		Data []struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"data"`
	}
	if err := t.helix(ctx, asBot, http.MethodGet, "/search/categories", url.Values{"query": {name}, "first": {"5"}}, nil, &games); err != nil {
		return "", err
	}
	if len(games.Data) == 0 {
		return "", fmt.Errorf("kein Spiel zu %q gefunden", name)
	}
	// Exakte Übereinstimmung (ohne Groß-/Kleinschreibung) bevorzugen, sonst Top-Treffer.
	pick := games.Data[0]
	for _, g := range games.Data {
		if strings.EqualFold(g.Name, name) {
			pick = g
			break
		}
	}
	if err := t.helix(ctx, asBroadcaster, http.MethodPatch, "/channels", url.Values{"broadcaster_id": {broadcasterID}}, map[string]string{"game_id": pick.ID}, nil); err != nil {
		return "", err
	}
	return pick.Name, nil
}

func (t *APIServiceImpl) Shoutout(ctx context.Context, fromID, toID string) error {
	// Der Kanalinhaber ist sein eigener Moderator.
	q := url.Values{"from_broadcaster_id": {fromID}, "to_broadcaster_id": {toID}, "moderator_id": {fromID}}
	return t.helix(ctx, asBroadcaster, http.MethodPost, "/chat/shoutouts", q, nil, nil)
}

func (t *APIServiceImpl) CreateClip(ctx context.Context, broadcasterID string) (string, error) {
	var res struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := t.helix(ctx, asBroadcaster, http.MethodPost, "/clips", url.Values{"broadcaster_id": {broadcasterID}}, nil, &res); err != nil {
		return "", err
	}
	if len(res.Data) == 0 {
		return "", errors.New("keine Clip-ID erhalten")
	}
	return res.Data[0].ID, nil
}

func (t *APIServiceImpl) FollowedSince(ctx context.Context, broadcasterID, userID string) (time.Time, bool, error) {
	var res struct {
		Data []struct {
			FollowedAt time.Time `json:"followed_at"`
		} `json:"data"`
	}
	q := url.Values{"broadcaster_id": {broadcasterID}, "user_id": {userID}}
	if err := t.helix(ctx, asBroadcaster, http.MethodGet, "/channels/followers", q, nil, &res); err != nil {
		return time.Time{}, false, err
	}
	if len(res.Data) == 0 {
		return time.Time{}, false, nil
	}
	return res.Data[0].FollowedAt, true, nil
}

func (t *APIServiceImpl) DeleteChatMessage(ctx context.Context, broadcasterID, moderatorID, messageID string) error {
	q := url.Values{"broadcaster_id": {broadcasterID}, "moderator_id": {moderatorID}, "message_id": {messageID}}
	return t.helix(ctx, asBot, http.MethodDelete, "/moderation/chat", q, nil, nil)
}

func (t *APIServiceImpl) Timeout(ctx context.Context, broadcasterID, moderatorID, userID string, seconds int, reason string) error {
	q := url.Values{"broadcaster_id": {broadcasterID}, "moderator_id": {moderatorID}}
	body := map[string]any{"data": map[string]any{"user_id": userID, "duration": seconds, "reason": reason}}
	return t.helix(ctx, asBot, http.MethodPost, "/moderation/bans", q, body, nil)
}
