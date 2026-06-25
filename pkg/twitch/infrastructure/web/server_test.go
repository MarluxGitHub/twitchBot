package web

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"marluxGitHub/twitchbot/pkg/twitch/domain/events"
	"marluxGitHub/twitchbot/pkg/twitch/domain/store"

	"github.com/gorilla/websocket"
)

func TestServerStateAndBroadcast(t *testing.T) {
	counters, err := store.NewJSONCounterStore(filepath.Join(t.TempDir(), "counters.json"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := counters.Set("deaths", 7); err != nil {
		t.Fatal(err)
	}
	bus := events.NewBus()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	srv := &server{bus: bus, counters: counters}
	ts := httptest.NewServer(srv.handler(ctx))
	defer ts.Close()

	// /api/state returns the authoritative current snapshot.
	res, err := http.Get(ts.URL + "/api/state")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var state struct {
		Counters map[string]int `json:"counters"`
	}
	if err := json.NewDecoder(res.Body).Decode(&state); err != nil {
		t.Fatal(err)
	}
	if state.Counters["deaths"] != 7 {
		t.Fatalf("/api/state deaths = %d, want 7", state.Counters["deaths"])
	}

	// Connect a WebSocket client and confirm published events reach it.
	wsURL := "ws" + strings.TrimPrefix(ts.URL, "http") + "/ws"
	conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()

	got := make(chan events.Event, 1)
	go func() {
		for {
			_, data, err := conn.ReadMessage()
			if err != nil {
				return
			}
			var ev events.Event
			if json.Unmarshal(data, &ev) == nil && ev.Kind == events.KindDeathCounterChanged {
				got <- ev
				return
			}
		}
	}()

	// Publish repeatedly until the (asynchronously registered) client receives
	// one — registration completes slightly after Dial returns.
	deadline := time.After(3 * time.Second)
	tick := time.NewTicker(50 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case ev := <-got:
			p, ok := ev.Payload.(map[string]any)
			if !ok || p["count"] == nil {
				t.Fatalf("unexpected payload: %#v", ev.Payload)
			}
			return
		case <-deadline:
			t.Fatal("did not receive broadcast event over WebSocket")
		case <-tick.C:
			bus.Publish(events.NewDeathCounterChanged("chan", "deaths", 8))
		}
	}
}
