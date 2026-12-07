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

// Deps bündelt, was der Server von der Anwendung braucht.
type Deps struct {
	Config   *model.Config
	Bus      events.Bus
	Counters store.CounterStore
	Commands store.CommandStore
	Overlays store.OverlayStore
	// IsBuiltin meldet, ob name ein eingebauter Befehl ist (darf nicht überschrieben
	// werden). Darf nil sein.
	IsBuiltin func(name string) bool
	// ExtraState liefert zusätzliche Felder für /api/state (Stream-Stats, Follower,
	// letzte Alerts). Darf nil sein.
	ExtraState func() map[string]any
}

type server struct {
	addr     string
	channel  string
	bus      events.Bus
	counters store.CounterStore
	commands store.CommandStore
	overlays store.OverlayStore
	// isBuiltin schützt eingebaute Befehle vor dem Überschreiben (kann nil sein).
	isBuiltin func(name string) bool
	// extraState contributes additional fields to /api/state (e.g. stream stats
	// and the latest follower). May be nil.
	extraState func() map[string]any
}

func NewServer(d Deps) Server {
	port := d.Config.Server.Port
	if port == 0 {
		port = defaultPort
	}
	return &server{
		addr:       fmt.Sprintf("127.0.0.1:%d", port),
		channel:    d.Config.Twitch.Channel,
		bus:        d.Bus,
		counters:   d.Counters,
		commands:   d.Commands,
		overlays:   d.Overlays,
		isBuiltin:  d.IsBuiltin,
		extraState: d.ExtraState,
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
	s.registerAPI(mux)
	registerStatic(mux) // build-tag specific: dev placeholder vs embedded SPA
	return mux
}

// handleState returns the authoritative current state so a freshly opened (or
// reconnecting) overlay can render before any bus deltas arrive.
func (s *server) handleState(w http.ResponseWriter, r *http.Request) {
	state := map[string]any{"counters": s.counters.Snapshot(), "hiddenOverlays": []string{}}
	if s.overlays != nil {
		state["hiddenOverlays"] = s.overlays.Hidden()
	}
	if s.extraState != nil {
		for k, v := range s.extraState() {
			state[k] = v
		}
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(state)
}
