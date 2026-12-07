package service

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"marluxGitHub/twitchbot/pkg/twitch/domain/events"
	"marluxGitHub/twitchbot/pkg/twitch/domain/model"

	"github.com/gorilla/websocket"
)

type recordingStats struct {
	mu        sync.Mutex
	followers []string
	refreshes int
}

func (r *recordingStats) Run(context.Context)     {}
func (r *recordingStats) Snapshot() StatsSnapshot { return StatsSnapshot{} }
func (r *recordingStats) NoteFollower(name string) {
	r.mu.Lock()
	r.followers = append(r.followers, name)
	r.mu.Unlock()
}
func (r *recordingStats) Refresh() {
	r.mu.Lock()
	r.refreshes++
	r.mu.Unlock()
}

func newEventSub(bus events.Bus, stats StatsService) *EventSubServiceImpl {
	cfg := &model.Config{}
	cfg.Twitch.ClientID = "cid"
	svc := NewEventSubService(cfg, bus, stats).(*EventSubServiceImpl)
	svc.SetToken("tok")
	return svc
}

func nextAlert(t *testing.T, ch <-chan events.Event) events.Alert {
	t.Helper()
	select {
	case ev := <-ch:
		a, ok := ev.Payload.(events.Alert)
		if !ok || ev.Kind != events.KindAlert {
			t.Fatalf("erwartete Alert, bekam %s %+v", ev.Kind, ev.Payload)
		}
		return a
	case <-time.After(time.Second):
		t.Fatal("kein Alert empfangen")
		return events.Alert{}
	}
}

func TestHandleNotificationMapsEvents(t *testing.T) {
	cases := []struct {
		typ, json string
		want      events.Alert
	}{
		{"channel.subscribe", `{"user_name":"Anna","tier":"2000","is_gift":false}`, events.Alert{Type: events.AlertSub, User: "Anna", Tier: "2"}},
		{"channel.subscription.gift", `{"user_name":"Bob","total":5,"tier":"1000"}`, events.Alert{Type: events.AlertGiftSub, User: "Bob", Amount: 5, Tier: "1"}},
		{"channel.subscription.gift", `{"is_anonymous":true,"user_name":"ANONYMOUS","total":0,"tier":"1000"}`, events.Alert{Type: events.AlertGiftSub, User: "Anonym", Amount: 1, Tier: "1"}},
		{"channel.subscription.message", `{"user_name":"Cara","tier":"3000","cumulative_months":14,"message":{"text":"hi"}}`, events.Alert{Type: events.AlertResub, User: "Cara", Amount: 14, Tier: "3", Message: "hi"}},
		{"channel.cheer", `{"user_name":"Dan","bits":500,"message":"Cheer500 gg"}`, events.Alert{Type: events.AlertCheer, User: "Dan", Amount: 500, Message: "Cheer500 gg"}},
		{"channel.raid", `{"from_broadcaster_user_name":"Eve","viewers":42}`, events.Alert{Type: events.AlertRaid, User: "Eve", Amount: 42}},
		{"channel.channel_points_custom_reward_redemption.add", `{"user_name":"Finn","user_input":"yo","reward":{"title":"Hydrate!"}}`, events.Alert{Type: events.AlertRedeem, User: "Finn", Reward: "Hydrate!", Message: "yo"}},
	}
	for _, c := range cases {
		bus := events.NewBus()
		ch, unsub := bus.Subscribe()
		svc := newEventSub(bus, &recordingStats{})
		svc.handleNotification(c.typ, json.RawMessage(c.json))
		got := nextAlert(t, ch)
		unsub()
		if got != c.want {
			t.Errorf("%s: got %+v, want %+v", c.typ, got, c.want)
		}
	}
}

func TestHandleNotificationFollowAndStreamState(t *testing.T) {
	bus := events.NewBus()
	ch, unsub := bus.Subscribe()
	defer unsub()
	stats := &recordingStats{}
	svc := newEventSub(bus, stats)

	svc.handleNotification("channel.follow", json.RawMessage(`{"user_name":"Gina"}`))
	if a := nextAlert(t, ch); a.Type != events.AlertFollow || a.User != "Gina" {
		t.Errorf("follow alert = %+v", a)
	}
	svc.handleNotification("stream.online", json.RawMessage(`{}`))

	stats.mu.Lock()
	defer stats.mu.Unlock()
	if len(stats.followers) != 1 || stats.followers[0] != "Gina" {
		t.Errorf("NoteFollower = %v", stats.followers)
	}
	if stats.refreshes != 1 {
		t.Errorf("Refresh-Aufrufe = %d, want 1", stats.refreshes)
	}
}

func TestSubGiftRecipientIsNotDoubleAnnounced(t *testing.T) {
	bus := events.NewBus()
	ch, unsub := bus.Subscribe()
	defer unsub()
	svc := newEventSub(bus, &recordingStats{})
	svc.handleNotification("channel.subscribe", json.RawMessage(`{"user_name":"Beschenkter","tier":"1000","is_gift":true}`))
	select {
	case ev := <-ch:
		t.Fatalf("Gift-Empfänger darf keinen eigenen Alert auslösen, bekam %+v", ev)
	case <-time.After(100 * time.Millisecond):
	}
}

// Ende-zu-Ende gegen einen Fake-EventSub-Server und einen Fake-Helix-Endpoint.
func TestEventSubSessionSubscribesAndDelivers(t *testing.T) {
	var (
		mu    sync.Mutex
		types []string
		auth  string
	)
	subsDone := make(chan struct{})
	const wantSubs = 4 // follow, raid, stream.online, stream.offline (Scope-Filter)

	mux := http.NewServeMux()
	mux.HandleFunc("/eventsub/subscriptions", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Type      string `json:"type"`
			Transport struct {
				SessionID string `json:"session_id"`
			} `json:"transport"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		mu.Lock()
		types = append(types, body.Type)
		auth = r.Header.Get("Authorization")
		if body.Transport.SessionID != "sess-1" {
			t.Errorf("session_id = %q", body.Transport.SessionID)
		}
		if len(types) == wantSubs {
			close(subsDone)
		}
		mu.Unlock()
		w.WriteHeader(http.StatusAccepted)
	})
	upgrader := websocket.Upgrader{}
	mux.HandleFunc("/ws", func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer conn.Close()
		_ = conn.WriteMessage(websocket.TextMessage, []byte(`{"metadata":{"message_type":"session_welcome"},"payload":{"session":{"id":"sess-1","keepalive_timeout_seconds":10}}}`))
		<-subsDone
		_ = conn.WriteMessage(websocket.TextMessage, []byte(`{"metadata":{"message_type":"notification","subscription_type":"channel.raid"},"payload":{"event":{"from_broadcaster_user_name":"RaidLeader","viewers":7}}}`))
		// Verbindung offen halten, bis der Test endet.
		_, _, _ = conn.ReadMessage()
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	bus := events.NewBus()
	ch, unsub := bus.Subscribe()
	defer unsub()
	svc := newEventSub(bus, &recordingStats{})
	svc.wsURL = "ws" + strings.TrimPrefix(srv.URL, "http") + "/ws"
	svc.apiBase = srv.URL

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		svc.Run(ctx, "123", []string{"moderator:read:followers"})
		close(done)
	}()

	a := nextAlert(t, ch)
	if a.Type != events.AlertRaid || a.User != "RaidLeader" || a.Amount != 7 {
		t.Errorf("alert = %+v", a)
	}
	cancel()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("Run endete nicht nach Abbruch des Kontexts")
	}

	mu.Lock()
	defer mu.Unlock()
	if auth != "Bearer tok" {
		t.Errorf("Authorization = %q", auth)
	}
	got := strings.Join(types, ",")
	for _, want := range []string{"channel.follow", "channel.raid", "stream.online", "stream.offline"} {
		if !strings.Contains(got, want) {
			t.Errorf("Subscription %s fehlt (angelegt: %s)", want, got)
		}
	}
	if strings.Contains(got, "channel.cheer") || strings.Contains(got, "channel.subscribe") {
		t.Errorf("Subscriptions ohne Scope dürfen nicht angelegt werden: %s", got)
	}
}
