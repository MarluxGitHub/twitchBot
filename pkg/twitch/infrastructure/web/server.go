// Package web hosts the HTTP/WebSocket server that drives the OBS overlay
// widgets. It serves the built frontend (embedded in prod builds), exposes a
// /api/state snapshot for hydration, and pushes bus events to connected
// browsers over /ws.
package web

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"marluxGitHub/twitchbot/pkg/twitch/domain/events"
	"marluxGitHub/twitchbot/pkg/twitch/domain/model"
	"marluxGitHub/twitchbot/pkg/twitch/domain/store"
)

const defaultPort = 8080

// Server runs the overlay HTTP/WebSocket server until its context is cancelled.
type Server interface {
	Run(ctx context.Context) error
}

type server struct {
	addr     string
	bus      events.Bus
	counters store.CounterStore
	// extraState contributes additional fields to /api/state (e.g. stream stats
	// and the latest follower). May be nil.
	extraState func() map[string]any
}

func NewServer(config *model.Config, bus events.Bus, counters store.CounterStore, extraState func() map[string]any) Server {
	port := config.Server.Port
	if port == 0 {
		port = defaultPort
	}
	return &server{
		addr:       fmt.Sprintf("127.0.0.1:%d", port),
		bus:        bus,
		counters:   counters,
		extraState: extraState,
	}
}

func (s *server) Run(ctx context.Context) error {
	httpServer := &http.Server{Addr: s.addr, Handler: s.handler(ctx)}

	errc := make(chan error, 1)
	go func() {
		slog.Info("Overlay-Server gestartet", "component", "web", "url", "http://"+s.addr)
		if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errc <- err
		}
	}()

	select {
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return httpServer.Shutdown(shutdownCtx)
	case err := <-errc:
		return err
	}
}

// handler starts the broadcast hub (tied to ctx) and returns the HTTP routes.
func (s *server) handler(ctx context.Context) http.Handler {
	hub := newHub(s.bus)
	go hub.run(ctx)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /ws", hub.handleWS)
	mux.HandleFunc("GET /api/state", s.handleState)
	mux.HandleFunc("POST /api/test-alert", s.handleTestAlert)
	registerStatic(mux) // build-tag specific: dev placeholder vs embedded SPA
	return mux
}

// handleState returns the authoritative current state so a freshly opened (or
// reconnecting) overlay can render before any bus deltas arrive.
func (s *server) handleState(w http.ResponseWriter, r *http.Request) {
	state := map[string]any{"counters": s.counters.Snapshot()}
	if s.extraState != nil {
		for k, v := range s.extraState() {
			state[k] = v
		}
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(state)
}

// handleTestAlert löst einen künstlichen Alert aus, um Overlays ohne echtes
// Ereignis zu testen. Der Content-Type-Zwang (application/json) verhindert, dass
// beliebige Webseiten im Browser per einfachem Formular-POST Alerts auslösen
// können: Cross-Origin-JSON-Requests brauchen einen Preflight, den wir nicht
// freigeben.
func (s *server) handleTestAlert(w http.ResponseWriter, r *http.Request) {
	if ct := r.Header.Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		http.Error(w, "Content-Type muss application/json sein", http.StatusUnsupportedMediaType)
		return
	}
	var a events.Alert
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&a); err != nil {
		http.Error(w, "ungültiges JSON", http.StatusBadRequest)
		return
	}
	if !events.ValidAlertType(a.Type) {
		http.Error(w, "unbekannter Alert-Typ", http.StatusBadRequest)
		return
	}
	if strings.TrimSpace(a.User) == "" {
		a.User = "TestUser"
	}
	a.Test = true
	s.bus.Publish(events.NewAlert(a))
	w.WriteHeader(http.StatusNoContent)
}
