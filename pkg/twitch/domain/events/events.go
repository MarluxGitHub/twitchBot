// Package events provides a lightweight in-process publish/subscribe bus.
//
// Producers (IRC ingest, command handlers, the stats poller, …) publish typed
// Events; consumers (the bot logic and the WebSocket hub that drives the OBS
// overlays) subscribe and react. The bus fans out to every subscriber and never
// blocks the publisher — see Bus for the back-pressure policy.
package events

import "time"

// Kind identifies the type of an Event. It doubles as the discriminator sent to
// browser overlays so a widget can react only to the kinds it cares about.
type Kind string

const (
	// KindDeathCounterChanged is published whenever a counter changes value.
	KindDeathCounterChanged Kind = "death.counter.changed"
	// KindStreamStats is published by the stats poller (M3).
	KindStreamStats Kind = "stream.stats"
)

// Event is the envelope carried on the bus and marshalled to WebSocket clients.
type Event struct {
	Kind    Kind      `json:"kind"`
	Payload any       `json:"payload"`
	Time    time.Time `json:"time"`
}

// DeathCounterChanged is the payload for KindDeathCounterChanged.
type DeathCounterChanged struct {
	Channel string `json:"channel"`
	Name    string `json:"name"`
	Count   int    `json:"count"`
}

// NewDeathCounterChanged builds a KindDeathCounterChanged event stamped now.
func NewDeathCounterChanged(channel, name string, count int) Event {
	return Event{
		Kind:    KindDeathCounterChanged,
		Payload: DeathCounterChanged{Channel: channel, Name: name, Count: count},
		Time:    time.Now(),
	}
}
