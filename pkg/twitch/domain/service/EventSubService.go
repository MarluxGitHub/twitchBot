package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"marluxGitHub/twitchbot/pkg/twitch/domain/events"
	"marluxGitHub/twitchbot/pkg/twitch/domain/model"

	"github.com/gorilla/websocket"
)

const (
	eventSubURL = "wss://eventsub.wss.twitch.tv/ws"
	// keepaliveSlack kommt auf das von Twitch gemeldete Keepalive-Intervall
	// obendrauf, bevor die Verbindung als tot gilt.
	keepaliveSlack = 8 * time.Second
)

// EventSubService empfängt Zuschauer-Ereignisse (Follow, Sub, Cheer, Raid,
// Kanalpunkte, Stream online/offline) über EventSub-WebSocket und veröffentlicht
// sie als Alerts auf dem Bus. Er braucht das Token des Kanalinhabers.
type EventSubService interface {
	// SetToken setzt das aktuelle Broadcaster-Token (auch nach einem Refresh).
	SetToken(token string)
	// Run blockiert bis ctx endet und hält die Verbindung inkl. Reconnect aufrecht.
	// broadcasterID ist die User-ID des Kanals; scopes die Scopes des Tokens
	// (leer = unbekannt, dann werden alle Subscriptions versucht).
	Run(ctx context.Context, broadcasterID string, scopes []string)
}

type EventSubServiceImpl struct {
	config *model.Config
	bus    events.Bus
	stats  StatsService
	log    *slog.Logger

	// Überschreibbar für Tests.
	wsURL   string
	apiBase string
	client  *http.Client

	mu    sync.RWMutex
	token string
}

func NewEventSubService(config *model.Config, bus events.Bus, stats StatsService) EventSubService {
	return &EventSubServiceImpl{
		config:  config,
		bus:     bus,
		stats:   stats,
		log:     slog.With("component", "eventsub"),
		wsURL:   eventSubURL,
		apiBase: helixBaseURL,
		client:  &http.Client{Timeout: 10 * time.Second},
	}
}

func (s *EventSubServiceImpl) SetToken(token string) {
	s.mu.Lock()
	s.token = token
	s.mu.Unlock()
}

func (s *EventSubServiceImpl) currentToken() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.token
}

func (s *EventSubServiceImpl) Run(ctx context.Context, broadcasterID string, scopes []string) {
	backoff := reconnectMin
	for ctx.Err() == nil {
		started := time.Now()
		err := s.connectLoop(ctx, broadcasterID, scopes)
		if ctx.Err() != nil {
			return
		}
		if time.Since(started) > stableAfter {
			backoff = reconnectMin
		}
		s.log.Warn("EventSub-Verbindung beendet, Reconnect geplant", "err", err, "in", backoff)
		select {
		case <-ctx.Done():
			return
		case <-time.After(backoff):
		}
		if backoff *= 2; backoff > reconnectMax {
			backoff = reconnectMax
		}
	}
}

// connectLoop folgt session_reconnect-Anweisungen von Twitch, bis die Verbindung
// endgültig abreißt.
func (s *EventSubServiceImpl) connectLoop(ctx context.Context, broadcasterID string, scopes []string) error {
	url := s.wsURL
	fresh := true // auf einer frischen Session müssen Subscriptions angelegt werden
	for {
		next, err := s.session(ctx, url, fresh, broadcasterID, scopes)
		if next == "" {
			return err
		}
		// Bei einem von Twitch angeordneten Reconnect übernimmt die neue Session
		// die bestehenden Subscriptions; neu anlegen wäre ein Fehler.
		url, fresh = next, false
	}
}

// envelope ist der gemeinsame Rahmen aller EventSub-Nachrichten.
type envelope struct {
	Metadata struct {
		MessageType      string `json:"message_type"`
		SubscriptionType string `json:"subscription_type"`
	} `json:"metadata"`
	Payload struct {
		Session struct {
			ID                      string `json:"id"`
			KeepaliveTimeoutSeconds int    `json:"keepalive_timeout_seconds"`
			ReconnectURL            string `json:"reconnect_url"`
		} `json:"session"`
		Subscription struct {
			Type   string `json:"type"`
			Status string `json:"status"`
		} `json:"subscription"`
		Event json.RawMessage `json:"event"`
	} `json:"payload"`
}

// session betreut eine WebSocket-Verbindung. Ist next nicht leer, soll sofort zu
// dieser URL gewechselt werden (session_reconnect).
func (s *EventSubServiceImpl) session(ctx context.Context, url string, fresh bool, broadcasterID string, scopes []string) (next string, err error) {
	dialCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	conn, _, err := websocket.DefaultDialer.DialContext(dialCtx, url, nil)
	cancel()
	if err != nil {
		return "", fmt.Errorf("verbinden: %w", err)
	}
	defer conn.Close()

	msgs := make(chan envelope)
	readErr := make(chan error, 1)
	done := make(chan struct{}) // beendet den Lese-Goroutine, sobald die Session endet
	defer close(done)
	go func() {
		for {
			_, data, err := conn.ReadMessage()
			if err != nil {
				readErr <- err
				return
			}
			var env envelope
			if err := json.Unmarshal(data, &env); err != nil {
				s.log.Debug("EventSub-Nachricht nicht lesbar", "err", err)
				continue
			}
			select {
			case msgs <- env:
			case <-done:
				return
			}
		}
	}()

	keepalive := 15 * time.Second // bis zum Welcome gilt ein Standardwert
	timer := time.NewTimer(keepalive + keepaliveSlack)
	defer timer.Stop()

	for {
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case err := <-readErr:
			return "", fmt.Errorf("lesen: %w", err)
		case <-timer.C:
			return "", errors.New("Keepalive-Timeout")
		case env := <-msgs:
			if !timer.Stop() {
				select {
				case <-timer.C:
				default:
				}
			}
			timer.Reset(keepalive + keepaliveSlack)

			switch env.Metadata.MessageType {
			case "session_welcome":
				if n := env.Payload.Session.KeepaliveTimeoutSeconds; n > 0 {
					keepalive = time.Duration(n) * time.Second
					timer.Reset(keepalive + keepaliveSlack)
				}
				s.log.Info("EventSub verbunden")
				if fresh {
					go s.subscribeAll(ctx, env.Payload.Session.ID, broadcasterID, scopes)
				}
			case "session_keepalive":
				// nur Lebenszeichen
			case "session_reconnect":
				return env.Payload.Session.ReconnectURL, nil
			case "revocation":
				s.log.Warn("EventSub-Subscription widerrufen", "typ", env.Payload.Subscription.Type, "status", env.Payload.Subscription.Status)
				if env.Payload.Subscription.Status == "authorization_revoked" {
					return "", errors.New("Autorisierung widerrufen")
				}
			case "notification":
				s.handleNotification(env.Metadata.SubscriptionType, env.Payload.Event)
			}
		}
	}
}

// subSpec beschreibt eine anzulegende Subscription.
type subSpec struct {
	typ     string
	version string
	scope   string // benötigter Scope des Tokens ("" = keiner)
	cond    func(id string) map[string]string
}

func broadcasterCond(id string) map[string]string {
	return map[string]string{"broadcaster_user_id": id}
}

var subSpecs = []subSpec{
	{"channel.follow", "2", "moderator:read:followers", func(id string) map[string]string {
		return map[string]string{"broadcaster_user_id": id, "moderator_user_id": id}
	}},
	{"channel.subscribe", "1", "channel:read:subscriptions", broadcasterCond},
	{"channel.subscription.gift", "1", "channel:read:subscriptions", broadcasterCond},
	{"channel.subscription.message", "1", "channel:read:subscriptions", broadcasterCond},
	{"channel.cheer", "1", "bits:read", broadcasterCond},
	{"channel.raid", "1", "", func(id string) map[string]string { return map[string]string{"to_broadcaster_user_id": id} }},
	{"channel.channel_points_custom_reward_redemption.add", "1", "channel:read:redemptions", broadcasterCond},
	{"stream.online", "1", "", broadcasterCond},
	{"stream.offline", "1", "", broadcasterCond},
}

func (s *EventSubServiceImpl) subscribeAll(ctx context.Context, sessionID, broadcasterID string, scopes []string) {
	have := map[string]bool{}
	for _, sc := range scopes {
		have[sc] = true
	}
	ok, failed := 0, 0
	for _, spec := range subSpecs {
		if spec.scope != "" && len(scopes) > 0 && !have[spec.scope] {
			s.log.Warn("Subscription übersprungen: Scope fehlt", "typ", spec.typ, "scope", spec.scope)
			failed++
			continue
		}
		if err := s.subscribe(ctx, spec, sessionID, broadcasterID); err != nil {
			s.log.Warn("Subscription fehlgeschlagen", "typ", spec.typ, "err", err)
			failed++
			continue
		}
		ok++
	}
	s.log.Info("EventSub-Subscriptions angelegt", "erfolgreich", ok, "fehlgeschlagen", failed)
}

func (s *EventSubServiceImpl) subscribe(ctx context.Context, spec subSpec, sessionID, broadcasterID string) error {
	body, err := json.Marshal(map[string]any{
		"type":      spec.typ,
		"version":   spec.version,
		"condition": spec.cond(broadcasterID),
		"transport": map[string]string{"method": "websocket", "session_id": sessionID},
	})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.apiBase+"/eventsub/subscriptions", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Client-Id", s.config.Twitch.ClientID)
	req.Header.Set("Authorization", "Bearer "+s.currentToken())
	req.Header.Set("Content-Type", "application/json")

	resp, err := s.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusAccepted && resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return &HelixStatusError{Endpoint: "eventsub/subscriptions", Status: resp.StatusCode, Body: strings.TrimSpace(string(b))}
	}
	return nil
}

// handleNotification übersetzt ein EventSub-Ereignis in Bus-Events.
func (s *EventSubServiceImpl) handleNotification(typ string, raw json.RawMessage) {
	var e struct {
		UserName    string `json:"user_name"`
		UserLogin   string `json:"user_login"`
		IsAnonymous bool   `json:"is_anonymous"`
		IsGift      bool   `json:"is_gift"`
		Tier        string `json:"tier"`
		Total       int    `json:"total"`
		Bits        int    `json:"bits"`
		Viewers     int    `json:"viewers"`
		FromName    string `json:"from_broadcaster_user_name"`
		CumMonths   int    `json:"cumulative_months"`
		UserInput   string `json:"user_input"`
		// message ist bei channel.cheer ein String, bei
		// channel.subscription.message ein Objekt {text, emotes}.
		Message json.RawMessage `json:"message"`
		Reward  struct {
			Title string `json:"title"`
		} `json:"reward"`
	}
	if err := json.Unmarshal(raw, &e); err != nil {
		s.log.Warn("EventSub-Ereignis nicht lesbar", "typ", typ, "err", err)
		return
	}
	text := messageText(e.Message)
	name := e.UserName
	if name == "" {
		name = e.UserLogin
	}
	if e.IsAnonymous {
		name = "Anonym"
	}

	switch typ {
	case "channel.follow":
		s.stats.NoteFollower(name)
		s.publish(events.Alert{Type: events.AlertFollow, User: name})
	case "channel.subscribe":
		if e.IsGift {
			return // der Beschenkte wird über channel.subscription.gift abgedeckt
		}
		s.publish(events.Alert{Type: events.AlertSub, User: name, Tier: tierLabel(e.Tier)})
	case "channel.subscription.gift":
		s.publish(events.Alert{Type: events.AlertGiftSub, User: name, Amount: max(e.Total, 1), Tier: tierLabel(e.Tier)})
	case "channel.subscription.message":
		s.publish(events.Alert{Type: events.AlertResub, User: name, Amount: e.CumMonths, Tier: tierLabel(e.Tier), Message: text})
	case "channel.cheer":
		s.publish(events.Alert{Type: events.AlertCheer, User: name, Amount: e.Bits, Message: text})
	case "channel.raid":
		s.publish(events.Alert{Type: events.AlertRaid, User: e.FromName, Amount: e.Viewers})
	case "channel.channel_points_custom_reward_redemption.add":
		s.publish(events.Alert{Type: events.AlertRedeem, User: name, Reward: e.Reward.Title, Message: e.UserInput})
	case "stream.online", "stream.offline":
		s.stats.Refresh()
	default:
		s.log.Debug("unbehandelter EventSub-Typ", "typ", typ)
	}
}

func (s *EventSubServiceImpl) publish(a events.Alert) {
	s.log.Info("Alert", "typ", a.Type, "user", a.User, "menge", a.Amount)
	s.bus.Publish(events.NewAlert(a))
}

// tierLabel wandelt Twitch-Tiers ("1000", "2000", "3000", "prime") in "1"/"2"/"3"/"prime".
func tierLabel(t string) string {
	switch t {
	case "1000":
		return "1"
	case "2000":
		return "2"
	case "3000":
		return "3"
	default:
		return t
	}
}

// messageText extrahiert den Nachrichtentext aus einem String oder einem
// Objekt mit "text"-Feld; alles andere ergibt "".
func messageText(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var str string
	if json.Unmarshal(raw, &str) == nil {
		return str
	}
	var obj struct {
		Text string `json:"text"`
	}
	if json.Unmarshal(raw, &obj) == nil {
		return obj.Text
	}
	return ""
}
