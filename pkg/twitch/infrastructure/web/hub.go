package web

import (
	"context"
	"encoding/json"
	"net/http"

	"marluxGitHub/twitchbot/pkg/twitch/domain/events"

	"github.com/gorilla/websocket"
)

// clientSendBuffer is the per-connection outbound queue length. A browser that
// falls this far behind is dropped rather than stalling the broadcast loop.
const clientSendBuffer = 32

var upgrader = websocket.Upgrader{
	ReadBufferSize:  1024,
	WriteBufferSize: 1024,
	// The server binds to 127.0.0.1, so only local processes (OBS' embedded
	// browser, the Vite dev server) can connect. Cross-origin is therefore
	// allowed: OBS sends an Origin we don't control and there is no sensitive
	// state to protect behind same-origin.
	CheckOrigin: func(*http.Request) bool { return true },
}

// hub owns the set of connected overlay clients and fans out bus events to
// them. All access to clients happens inside run's single goroutine, so no
// mutex is needed.
type hub struct {
	bus        events.Bus
	register   chan *client
	unregister chan *client
	clients    map[*client]struct{}
	done       chan struct{}
}

func newHub(bus events.Bus) *hub {
	return &hub{
		bus:        bus,
		register:   make(chan *client),
		unregister: make(chan *client),
		clients:    make(map[*client]struct{}),
		done:       make(chan struct{}),
	}
}

// run subscribes to the event bus and drives client registration and broadcast
// until ctx is cancelled.
func (h *hub) run(ctx context.Context) {
	defer close(h.done)

	evCh, unsubscribe := h.bus.Subscribe()
	defer unsubscribe()

	for {
		select {
		case <-ctx.Done():
			for c := range h.clients {
				close(c.send)
			}
			return
		case c := <-h.register:
			h.clients[c] = struct{}{}
		case c := <-h.unregister:
			if _, ok := h.clients[c]; ok {
				delete(h.clients, c)
				close(c.send)
			}
		case ev := <-evCh:
			data, err := json.Marshal(ev)
			if err != nil {
				continue
			}
			for c := range h.clients {
				select {
				case c.send <- data:
				default:
					// Client too slow: drop it. It will reconnect and re-sync
					// via /api/state.
					delete(h.clients, c)
					close(c.send)
				}
			}
		}
	}
}

func (h *hub) handleWS(w http.ResponseWriter, r *http.Request) {
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	c := &client{hub: h, conn: conn, send: make(chan []byte, clientSendBuffer)}
	select {
	case h.register <- c:
	case <-h.done:
		conn.Close()
		return
	}
	go c.writePump()
	go c.readPump()
}
