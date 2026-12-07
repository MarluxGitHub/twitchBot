package web

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"marluxGitHub/twitchbot/pkg/twitch/domain/events"
	"marluxGitHub/twitchbot/pkg/twitch/domain/store"
)

type apiEnv struct {
	ts       *httptest.Server
	bus      events.Bus
	counters store.CounterStore
	commands store.CommandStore
	overlays store.OverlayStore
}

func newAPIEnv(t *testing.T) *apiEnv {
	t.Helper()
	dir := t.TempDir()
	counters, err := store.NewJSONCounterStore(filepath.Join(dir, "counters.json"))
	if err != nil {
		t.Fatal(err)
	}
	commands, err := store.NewJSONCommandStore(filepath.Join(dir, "commands.json"))
	if err != nil {
		t.Fatal(err)
	}
	overlays, err := store.NewJSONOverlayStore(filepath.Join(dir, "overlays.json"))
	if err != nil {
		t.Fatal(err)
	}
	bus := events.NewBus()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	srv := &server{
		overlays:  overlays,
		channel:   "chan",
		bus:       bus,
		counters:  counters,
		commands:  commands,
		isBuiltin: func(n string) bool { return n == "deaths" || n == "uptime" },
	}
	ts := httptest.NewServer(srv.handler(ctx))
	t.Cleanup(ts.Close)
	return &apiEnv{ts: ts, bus: bus, counters: counters, commands: commands, overlays: overlays}
}

func (e *apiEnv) do(t *testing.T, method, path, contentType, body string, mut func(*http.Request)) (int, string) {
	t.Helper()
	req, err := http.NewRequest(method, e.ts.URL+path, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	if mut != nil {
		mut(req)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return res.StatusCode, string(b)
}

func (e *apiEnv) json(t *testing.T, method, path, body string) (int, string) {
	return e.do(t, method, path, "application/json", body, nil)
}

func TestCommandsCRUD(t *testing.T) {
	e := newAPIEnv(t)

	if code, _ := e.json(t, http.MethodPut, "/api/commands/Discord", `{"response":"join us","cooldown":30,"level":"sub"}`); code != http.StatusOK {
		t.Fatalf("PUT: %d", code)
	}
	c, ok := e.commands.Lookup("discord")
	if !ok || c.Response != "join us" || c.Cooldown != 30 || c.Level != "sub" {
		t.Fatalf("gespeichert: %+v ok=%v", c, ok)
	}

	code, body := e.do(t, http.MethodGet, "/api/commands", "", "", nil)
	var list []commandDTO
	if code != http.StatusOK || json.Unmarshal([]byte(body), &list) != nil || len(list) != 1 || list[0].Name != "discord" {
		t.Fatalf("GET: %d %s", code, body)
	}

	if code, _ := e.do(t, http.MethodDelete, "/api/commands/discord", "", "", nil); code != http.StatusNoContent {
		t.Fatalf("DELETE: %d", code)
	}
	if code, _ := e.do(t, http.MethodDelete, "/api/commands/discord", "", "", nil); code != http.StatusNotFound {
		t.Fatalf("zweites DELETE: %d, want 404", code)
	}
}

func TestPutCommandValidation(t *testing.T) {
	e := newAPIEnv(t)
	cases := []struct {
		name, path, body string
		want             int
	}{
		{"eingebauter Befehl", "/api/commands/deaths", `{"response":"x"}`, http.StatusConflict},
		{"ungültiger Name", "/api/commands/hallo%20welt", `{"response":"x"}`, http.StatusBadRequest},
		{"leere Antwort", "/api/commands/ok", `{"response":"  "}`, http.StatusBadRequest},
		{"Cooldown zu groß", "/api/commands/ok", `{"response":"x","cooldown":99999}`, http.StatusBadRequest},
		{"ungültiges Level", "/api/commands/ok", `{"response":"x","level":"god"}`, http.StatusBadRequest},
		{"kaputtes JSON", "/api/commands/ok", `{`, http.StatusBadRequest},
		{"Umlaut-Name erlaubt", "/api/commands/m%C3%BCnze2", `{"response":"x"}`, http.StatusOK},
	}
	for _, c := range cases {
		if code, _ := e.json(t, http.MethodPut, c.path, c.body); code != c.want {
			t.Errorf("%s: status %d, want %d", c.name, code, c.want)
		}
	}
}

func TestCounterEndpointPublishesEvent(t *testing.T) {
	e := newAPIEnv(t)
	ch, unsub := e.bus.Subscribe()
	defer unsub()

	code, body := e.json(t, http.MethodPost, "/api/counters/deaths", `{"action":"add","value":3}`)
	if code != http.StatusOK || !strings.Contains(body, `"deaths":3`) {
		t.Fatalf("add: %d %s", code, body)
	}
	select {
	case ev := <-ch:
		p, ok := ev.Payload.(events.DeathCounterChanged)
		if ev.Kind != events.KindDeathCounterChanged || !ok || p.Count != 3 || p.Channel != "chan" {
			t.Fatalf("Event: %+v", ev)
		}
	case <-time.After(time.Second):
		t.Fatal("kein Event")
	}

	e.json(t, http.MethodPost, "/api/counters/deaths", `{"action":"set","value":10}`)
	if got := e.counters.Get("deaths"); got != 10 {
		t.Errorf("set: %d", got)
	}
	e.json(t, http.MethodPost, "/api/counters/deaths", `{"action":"reset"}`)
	if got := e.counters.Get("deaths"); got != 0 {
		t.Errorf("reset: %d", got)
	}
	if code, _ := e.json(t, http.MethodPost, "/api/counters/deaths", `{"action":"explode"}`); code != http.StatusBadRequest {
		t.Errorf("unbekannte Aktion: %d", code)
	}
	if code, _ := e.json(t, http.MethodPost, "/api/counters/BAD%20NAME", `{"action":"reset"}`); code != http.StatusBadRequest {
		t.Errorf("ungültiger Name: %d", code)
	}
}

func TestHypeEndpoint(t *testing.T) {
	e := newAPIEnv(t)
	ch, unsub := e.bus.Subscribe()
	defer unsub()
	if code, _ := e.json(t, http.MethodPost, "/api/hype", `{}`); code != http.StatusNoContent {
		t.Fatalf("status %d", code)
	}
	select {
	case ev := <-ch:
		if ev.Kind != events.KindHype {
			t.Fatalf("Kind = %s", ev.Kind)
		}
	case <-time.After(time.Second):
		t.Fatal("kein Hype-Event")
	}
}

// Schreibende Endpunkte müssen gegen Angriffe aus dem Browser geschützt sein.
func TestWriteEndpointsRejectForeignRequests(t *testing.T) {
	e := newAPIEnv(t)

	t.Run("fremder Host (DNS-Rebinding)", func(t *testing.T) {
		code, _ := e.do(t, http.MethodPost, "/api/hype", "application/json", `{}`, func(r *http.Request) { r.Host = "evil.example:8080" })
		if code != http.StatusForbidden {
			t.Errorf("status %d, want 403", code)
		}
	})
	t.Run("fremder Origin", func(t *testing.T) {
		code, _ := e.do(t, http.MethodPut, "/api/commands/x", "application/json", `{"response":"x"}`, func(r *http.Request) { r.Header.Set("Origin", "https://evil.example") })
		if code != http.StatusForbidden {
			t.Errorf("status %d, want 403", code)
		}
		if _, ok := e.commands.Lookup("x"); ok {
			t.Error("Befehl trotz fremdem Origin angelegt")
		}
	})
	t.Run("lokaler Origin ist erlaubt", func(t *testing.T) {
		code, _ := e.do(t, http.MethodPost, "/api/hype", "application/json", `{}`, func(r *http.Request) { r.Header.Set("Origin", "http://localhost:5173") })
		if code != http.StatusNoContent {
			t.Errorf("status %d, want 204", code)
		}
	})
	t.Run("Formular-POST", func(t *testing.T) {
		code, _ := e.do(t, http.MethodPost, "/api/counters/deaths", "application/x-www-form-urlencoded", `action=reset`, nil)
		if code != http.StatusUnsupportedMediaType {
			t.Errorf("status %d, want 415", code)
		}
	})
}

func TestIsLocalHost(t *testing.T) {
	for h, want := range map[string]bool{
		"localhost": true, "localhost:8080": true, "127.0.0.1:5173": true, "[::1]:8080": true,
		"evil.example": false, "evil.example:8080": false, "127.0.0.1.evil.example": false, "": false,
	} {
		if got := isLocalHost(h); got != want {
			t.Errorf("isLocalHost(%q) = %v, want %v", h, got, want)
		}
	}
}

func TestOverlayVisibilityEndpoint(t *testing.T) {
	e := newAPIEnv(t)
	ch, unsub := e.bus.Subscribe()
	defer unsub()

	if code, _ := e.json(t, http.MethodPost, "/api/overlays/deaths", `{"visible":false}`); code != http.StatusNoContent {
		t.Fatalf("ausblenden: %d", code)
	}
	select {
	case ev := <-ch:
		p, ok := ev.Payload.(events.OverlayVisibility)
		if ev.Kind != events.KindOverlayVisibility || !ok || p.Name != "deaths" || p.Visible {
			t.Fatalf("Event = %+v", ev)
		}
	case <-time.After(time.Second):
		t.Fatal("kein Event")
	}
	if e.overlays.Visible("deaths") {
		t.Fatal("nicht gespeichert")
	}

	// /api/state nennt die ausgeblendeten Overlays für frisch geladene Quellen.
	code, body := e.do(t, http.MethodGet, "/api/state", "", "", nil)
	var state struct {
		Hidden []string `json:"hiddenOverlays"`
	}
	if code != http.StatusOK || json.Unmarshal([]byte(body), &state) != nil || len(state.Hidden) != 1 || state.Hidden[0] != "deaths" {
		t.Fatalf("/api/state: %d %s", code, body)
	}

	if code, _ := e.json(t, http.MethodPost, "/api/overlays/unsinn", `{"visible":true}`); code != http.StatusNotFound {
		t.Errorf("unbekanntes Overlay: %d", code)
	}
	if code, _ := e.json(t, http.MethodPost, "/api/overlays/deaths", `{}`); code != http.StatusBadRequest {
		t.Errorf("fehlendes visible: %d", code)
	}
	if code, _ := e.json(t, http.MethodPost, "/api/overlays/deaths", `{"visible":true}`); code != http.StatusNoContent || !e.overlays.Visible("deaths") {
		t.Errorf("wieder einblenden: %d", code)
	}
}
