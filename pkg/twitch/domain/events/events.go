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
	// KindChatMessage trägt den Text einer Chatnachricht (inkl. Emotes) für das
	// Chat-Overlay und Sprechblasen im Critter-Overlay.
	KindChatMessage Kind = "chat.message"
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

// Emote beschreibt ein Twitch-Emote innerhalb einer Nachricht. Start und End
// sind Zeichenpositionen (Unicode-Codepoints, End inklusive) im Nachrichtentext.
type Emote struct {
	ID    string `json:"id"`
	Start int    `json:"start"`
	End   int    `json:"end"`
}

// ChatMessage ist die Payload für KindChatMessage.
type ChatMessage struct {
	ID       string  `json:"id"`
	User     string  `json:"user"`
	Role     string  `json:"role"`
	Color    string  `json:"color"`
	Text     string  `json:"text"`
	Emotes   []Emote `json:"emotes,omitempty"`
	IsAction bool    `json:"isAction,omitempty"`
}

// NewChatMessage baut ein KindChatMessage-Event.
func NewChatMessage(m ChatMessage) Event {
	return Event{Kind: KindChatMessage, Payload: m, Time: time.Now()}
}

// KindAlert wird für Zuschauer-Ereignisse veröffentlicht (Follow, Sub, Cheer, Raid, …),
// aus EventSub oder per Test-Endpoint, und vom Alert-Overlay angezeigt.
const KindAlert Kind = "alert"

// AlertType unterscheidet die Art eines Alerts.
type AlertType string

const (
	AlertFollow  AlertType = "follow"
	AlertSub     AlertType = "sub"
	AlertResub   AlertType = "resub"
	AlertGiftSub AlertType = "giftsub"
	AlertCheer   AlertType = "cheer"
	AlertRaid    AlertType = "raid"
	AlertRedeem  AlertType = "redeem"
)

// ValidAlertType meldet, ob t ein bekannter Alert-Typ ist.
func ValidAlertType(t AlertType) bool {
	switch t {
	case AlertFollow, AlertSub, AlertResub, AlertGiftSub, AlertCheer, AlertRaid, AlertRedeem:
		return true
	}
	return false
}

// Alert ist die Payload für KindAlert.
type Alert struct {
	Type AlertType `json:"type"`
	User string    `json:"user"`
	// Amount: Bits (cheer), Zuschauer (raid), Anzahl Subs (giftsub), Monate (resub).
	Amount int `json:"amount,omitempty"`
	// Tier ist "1", "2", "3" oder "prime".
	Tier    string `json:"tier,omitempty"`
	Message string `json:"message,omitempty"`
	// Reward ist der Titel der eingelösten Kanalpunkte-Belohnung.
	Reward string `json:"reward,omitempty"`
	// Test markiert künstlich ausgelöste Alerts.
	Test bool `json:"test,omitempty"`
}

// NewAlert baut ein KindAlert-Event.
func NewAlert(a Alert) Event {
	return Event{Kind: KindAlert, Payload: a, Time: time.Now()}
}

// KindOverlayVisibility wird veröffentlicht, wenn ein Overlay ein- oder
// ausgeblendet wird (Befehl !overlay oder Dashboard).
const KindOverlayVisibility Kind = "overlay.visibility"

// OverlayVisibility ist die Payload für KindOverlayVisibility.
type OverlayVisibility struct {
	Name    string `json:"name"`
	Visible bool   `json:"visible"`
}

// NewOverlayVisibility baut ein KindOverlayVisibility-Event.
func NewOverlayVisibility(name string, visible bool) Event {
	return Event{Kind: KindOverlayVisibility, Payload: OverlayVisibility{Name: name, Visible: visible}, Time: time.Now()}
}
