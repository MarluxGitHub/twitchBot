package events

import (
	"sync"
	"sync/atomic"
)

// subscriberBuffer is the per-subscriber channel capacity. A subscriber that
// falls this far behind has further events dropped rather than stalling
// publishers.
const subscriberBuffer = 32

// Bus is an in-process publish/subscribe event bus with fan-out delivery.
//
// Publish never blocks: if a subscriber's buffer is full the event is dropped
// for that subscriber only (and counted). This keeps a slow consumer — e.g. a
// stuck OBS browser source — from stalling the IRC ingest path. Consumers that
// must not miss state should treat the bus as best-effort deltas and reconcile
// against an authoritative snapshot (see the web layer's /api/state).
type Bus interface {
	// Publish delivers ev to every current subscriber without blocking.
	Publish(ev Event)
	// Subscribe registers a new subscriber and returns its event channel plus
	// an unsubscribe function. The channel is never closed; stop reading after
	// calling unsubscribe and let it be garbage collected.
	Subscribe() (<-chan Event, func())
}

type subscriber struct {
	ch      chan Event
	dropped atomic.Uint64
}

type bus struct {
	mu   sync.RWMutex
	subs map[*subscriber]struct{}
}

// NewBus returns a ready-to-use Bus.
func NewBus() Bus {
	return &bus{subs: make(map[*subscriber]struct{})}
}

func (b *bus) Publish(ev Event) {
	b.mu.RLock()
	defer b.mu.RUnlock()
	for s := range b.subs {
		select {
		case s.ch <- ev:
		default:
			s.dropped.Add(1) // buffer full: drop for this subscriber only
		}
	}
}

func (b *bus) Subscribe() (<-chan Event, func()) {
	s := &subscriber{ch: make(chan Event, subscriberBuffer)}

	b.mu.Lock()
	b.subs[s] = struct{}{}
	b.mu.Unlock()

	var once sync.Once
	unsubscribe := func() {
		once.Do(func() {
			b.mu.Lock()
			delete(b.subs, s)
			b.mu.Unlock()
			// Deliberately do not close s.ch: a concurrent Publish may hold a
			// reference under RLock, and sending on a closed channel panics.
			// Removing it from the map stops further delivery; the channel is
			// collected once the subscriber stops referencing it.
		})
	}
	return s.ch, unsubscribe
}
