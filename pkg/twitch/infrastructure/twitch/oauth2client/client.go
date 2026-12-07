package oauth2client

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"marluxGitHub/twitchbot/pkg/twitch/domain/model"
)

const (
	oauth2TokenUrl = "https://id.twitch.tv/oauth2/token"
	requestTimeout = 15 * time.Second
)

// httpClient hat ein Timeout, damit ein hängender Token-Endpoint den Bot nicht
// dauerhaft blockiert (http.DefaultClient hätte keines).
var httpClient = &http.Client{Timeout: requestTimeout}

type OAuth2Client interface {
	GetOAuth2Token() (*model.OAuth, error)
	RefreshOAuth2Token(*model.OAuth) (*model.OAuth, error)
}

type OAuth2ClientImpl struct {
	config *model.Config
}

func (t *OAuth2ClientImpl) RefreshOAuth2Token(oauth *model.OAuth) (*model.OAuth, error) {
	if oauth == nil || oauth.RefreshToken == "" {
		return nil, errors.New("kein Refresh-Token vorhanden – oAuthConf.json löschen und neu autorisieren (docs/autorisation/aut.md)")
	}
	form := url.Values{}
	form.Set("client_id", t.config.Twitch.ClientID)
	form.Set("client_secret", t.config.Twitch.ClientSecret)
	form.Set("grant_type", "refresh_token")
	form.Set("refresh_token", oauth.RefreshToken)
	return doRequest(form)
}

func (t *OAuth2ClientImpl) GetOAuth2Token() (*model.OAuth, error) {
	if strings.TrimSpace(t.config.Twitch.AuthorizationCode) == "" {
		return nil, errors.New("weder oAuthConf.json noch twitch.authorizationCode vorhanden – siehe docs/autorisation/aut.md")
	}
	form := url.Values{}
	form.Set("client_id", t.config.Twitch.ClientID)
	form.Set("client_secret", t.config.Twitch.ClientSecret)
	form.Set("code", t.config.Twitch.AuthorizationCode)
	form.Set("grant_type", "authorization_code")
	form.Set("redirect_uri", "http://localhost")
	return doRequest(form)
}

func doRequest(form url.Values) (*model.OAuth, error) {
	req, err := http.NewRequest(http.MethodPost, oauth2TokenUrl, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, err
	}

	// Twitch liefert bei Fehlern (z. B. ungültiger Refresh-Token) JSON ohne
	// Token-Felder und einen Nicht-2xx-Status. Das geben wir als Fehler weiter,
	// statt stillschweigend ein leeres Token zurückzugeben.
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("twitch oauth token request failed: status %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	var out OAuth2Response
	if err := json.Unmarshal(body, &out); err != nil {
		return nil, err
	}
	if out.AccessToken == "" {
		return nil, errors.New("twitch oauth: Antwort enthielt kein access_token")
	}

	return &model.OAuth{
		AccessToken:  out.AccessToken,
		RefreshToken: out.RefreshToken,
		ExpiresIn:    out.ExpiresIn,
	}, nil
}

func NewOAuth2Client(config *model.Config) OAuth2Client {
	return &OAuth2ClientImpl{config: config}
}
