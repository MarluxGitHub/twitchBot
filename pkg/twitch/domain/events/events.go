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
	// KindStreamStats is published by the stats poller when the live status,
	// viewer count, title or game changes.
	KindStreamStats Kind = "stream.stats"
	// KindLatestFollower is published by the stats poller when a new most-recent
	// follower is detected.
	KindLatestFollower Kind = "latest.follower"
	// KindChatActivity is published for every (non-bot) chat message so presence
	// overlays (the Critter World) can spawn/refresh a per-chatter avatar.
	KindChatActivity Kind = "chat.activity"
	// KindHype is published by !hype to make the overlay react (everyone cheers).
	KindHype Kind = "hype"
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

// StreamStats is the payload for KindStreamStats. When the channel is offline
// Live is false and the remaining fields are zero. Overlays compute uptime
// client-side from StartedAt so it ticks smoothly between polls.
type StreamStats struct {
	Live      bool      `json:"live"`
	Viewers   int       `json:"viewers"`
	StartedAt time.Time `json:"startedAt"`
	Title     string    `json:"title"`
	Game      string    `json:"game"`
}

// NewStreamStats builds a KindStreamStats event stamped now.
func NewStreamStats(s StreamStats) Event {
	return Event{Kind: KindStreamStats, Payload: s, Time: time.Now()}
}

// LatestFollower is the payload for KindLatestFollower.
type LatestFollower struct {
	Name  string `json:"name"`
	Total int    `json:"total"`
}

// NewLatestFollower builds a KindLatestFollower event stamped now.
func NewLatestFollower(f LatestFollower) Event {
	return Event{Kind: KindLatestFollower, Payload: f, Time: time.Now()}
}

// ChatActivity is the payload for KindChatActivity. Role is one of
// "broadcaster", "moderator", "vip", "subscriber" or "" (a regular viewer).
type ChatActivity struct {
	User string `json:"user"`
	Role string `json:"role"`
}

// NewChatActivity builds a KindChatActivity event stamped now.
func NewChatActivity(user, role string) Event {
	return Event{Kind: KindChatActivity, Payload: ChatActivity{User: user, Role: role}, Time: time.Now()}
}

// Hype is the payload for KindHype.
type Hype struct {
	By string `json:"by"`
}

// NewHype builds a KindHype event stamped now.
func NewHype(by string) Event {
	return Event{Kind: KindHype, Payload: Hype{By: by}, Time: time.Now()}
}
