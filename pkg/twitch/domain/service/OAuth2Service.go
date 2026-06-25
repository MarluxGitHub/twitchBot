package service

import (
	"context"
	"fmt"
	"sync"
	"time"

	"marluxGitHub/twitchbot/pkg/twitch/domain/model"
	"marluxGitHub/twitchbot/pkg/twitch/infrastructure/twitch/oauth2client"
)

// refreshLead is how long before expiry the token is proactively refreshed.
const refreshLead = 5 * time.Minute

// OAuth2Service obtains a Twitch user token and keeps it fresh for the lifetime
// of the process.
type OAuth2Service interface {
	// Token returns a valid access token, performing the initial
	// authorization-code exchange (first run) or a refresh of the stored token.
	Token() (string, error)
	// Run refreshes the token shortly before it expires until ctx is cancelled,
	// invoking onRefresh with each new access token. It blocks; run it in a
	// goroutine. Token must have been called successfully first.
	Run(ctx context.Context, onRefresh func(token string))
}

type OAuth2ServiceImpl struct {
	config        *model.Config
	configService ConfigService
	oauth2Client  oauth2client.OAuth2Client

	mu      sync.Mutex
	current *model.OAuth // last known token, including expiresIn
}

func (t *OAuth2ServiceImpl) Token() (string, error) {
	stored, err := t.configService.GetOAuth2Config()
	if err != nil {
		return "", err
	}

	var result *model.OAuth
	if stored == nil {
		// No token on disk yet: exchange the authorization code.
		result, err = t.oauth2Client.GetOAuth2Token()
	} else {
		// Refresh the stored token so we start with a fresh expiry window.
		result, err = t.oauth2Client.RefreshOAuth2Token(stored)
	}
	if err != nil {
		return "", err
	}

	t.configService.WriteOAuth2Config(result)
	t.mu.Lock()
	t.current = result
	t.mu.Unlock()
	return result.AccessToken, nil
}

func (t *OAuth2ServiceImpl) Run(ctx context.Context, onRefresh func(token string)) {
	for {
		t.mu.Lock()
		expiresIn := t.current.ExpiresIn
		refreshToken := t.current.RefreshToken
		t.mu.Unlock()

		wait := time.Duration(expiresIn)*time.Second - refreshLead
		if wait < time.Minute {
			wait = time.Minute
		}

		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}

		refreshed, err := t.oauth2Client.RefreshOAuth2Token(&model.OAuth{RefreshToken: refreshToken})
		if err != nil {
			fmt.Printf("oauth: token refresh failed: %v (retrying in 1m)\n", err)
			select {
			case <-ctx.Done():
				return
			case <-time.After(time.Minute):
			}
			continue
		}

		t.configService.WriteOAuth2Config(refreshed)
		t.mu.Lock()
		t.current = refreshed
		t.mu.Unlock()
		onRefresh(refreshed.AccessToken)
	}
}

func NewOAuth2Service(
	config *model.Config,
	configService ConfigService) OAuth2Service {
	return &OAuth2ServiceImpl{
		config:        config,
		configService: configService,
		oauth2Client:  oauth2client.NewOAuth2Client(config),
	}
}
