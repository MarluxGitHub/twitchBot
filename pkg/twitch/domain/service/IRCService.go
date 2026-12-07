package service

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"marluxGitHub/twitchbot/pkg/twitch/domain/events"
	"marluxGitHub/twitchbot/pkg/twitch/domain/model"

	"github.com/adeithe/go-twitch"
	"github.com/adeithe/go-twitch/irc"
)

const (
	// maxChatMessageLen ist die Zeichengrenze einer Twitch-Chatnachricht (500);
	// wir lassen etwas Luft für Mehrbyte-Zeichen und Präfixe.
	maxChatMessageLen = 450
	// minSendGap ist der Mindestabstand zwischen zwei ausgehenden Nachrichten.
	// Twitch erlaubt Bots ohne Mod-Status 20 Nachrichten pro 30 s.
	minSendGap = 1500 * time.Millisecond

	reconnectMin = time.Second
	reconnectMax = time.Minute
	// stableAfter: hielt eine Session so lange, wird der Backoff zurückgesetzt.
	stableAfter = 2 * time.Minute
)

type IRCService interface {
	// Connect hält die Chat-Verbindungen aufrecht (inkl. Reconnect mit Backoff)
	// und blockiert, bis ctx beendet wird.
	Connect(ctx context.Context, token string) error
	// SetToken speichert das aktuelle Access-Token für den nächsten (Re-)Connect.
	SetToken(token string)
	// SendMessage sendet message an channel (bare Name ohne '#'). Zu lange
	// Nachrichten werden an Wortgrenzen aufgeteilt.
	SendMessage(channel, message string)
}

type IRCServiceImpl struct {
	config         *model.Config
	commandService CommandService
	bus            events.Bus
	log            *slog.Logger
	moderation     ModerationService // optional

	mu     sync.RWMutex
	token  string
	writer *irc.Conn

	sendMu   sync.Mutex // serialisiert Sends und erzwingt minSendGap
	lastSend time.Time
}

// SetModeration schaltet die automatische Moderation vor die Nachrichtenverarbeitung.
// Muss vor Connect aufgerufen werden.
func (t *IRCServiceImpl) SetModeration(m ModerationService) { t.moderation = m }

func (t *IRCServiceImpl) SetToken(token string) {
	t.mu.Lock()
	t.token = token
	t.mu.Unlock()
}

func (t *IRCServiceImpl) currentToken() string {
	t.mu.RLock()
	defer t.mu.RUnlock()
	return t.token
}

func (t *IRCServiceImpl) Connect(ctx context.Context, token string) error {
	t.SetToken(token)

	backoff := reconnectMin
	for ctx.Err() == nil {
		started := time.Now()
		reason := t.session(ctx)
		if ctx.Err() != nil {
			break
		}
		if time.Since(started) > stableAfter {
			backoff = reconnectMin
		}
		t.log.Warn("IRC-Verbindung verloren, Reconnect geplant", "grund", reason, "in", backoff)
		select {
		case <-ctx.Done():
		case <-time.After(backoff):
		}
		if backoff *= 2; backoff > reconnectMax {
			backoff = reconnectMax
		}
	}
	t.log.Info("IRC beendet")
	return nil
}

// session baut Writer und Reader auf und blockiert, bis eine der Verbindungen
// abreißt oder ctx endet. Es liefert den Grund des Endes zurück.
func (t *IRCServiceImpl) session(ctx context.Context) string {
	broken := make(chan string, 4)
	signal := func(why string) {
		select {
		case broken <- why:
		default:
		}
	}

	writer := &irc.Conn{}
	// SetLogin liefert einen Fehler bei leerem Namen/Token; beides ist validiert.
	if err := writer.SetLogin(t.config.Twitch.Username, "oauth:"+t.currentToken()); err != nil {
		return fmt.Sprintf("login: %v", err)
	}
	writer.OnDisconnect(func() { signal("Writer getrennt") })
	if err := writer.Connect(); err != nil {
		return fmt.Sprintf("writer connect: %v", err)
	}

	reader := twitch.IRC()
	reader.OnShardMessage(t.onShardMessage)
	reader.OnShardDisconnect(func(int) { signal("Reader getrennt") })
	if err := reader.Join(t.config.Twitch.Channel); err != nil {
		writer.Close()
		return fmt.Sprintf("reader join %q: %v", t.config.Twitch.Channel, err)
	}

	t.mu.Lock()
	t.writer = writer
	t.mu.Unlock()
	t.log.Info("IRC verbunden", "channel", t.config.Twitch.Channel)

	var reason string
	select {
	case <-ctx.Done():
		reason = "Shutdown"
	case reason = <-broken:
	}

	t.mu.Lock()
	t.writer = nil
	t.mu.Unlock()
	reader.Close()
	writer.Close()
	return reason
}

func (t *IRCServiceImpl) onShardMessage(shard int, message irc.ChatMessage) {
	// Nie auf eigene Nachrichten reagieren – verhindert Selbst-Trigger-Schleifen.
	if strings.EqualFold(message.Sender.Username, t.config.Twitch.Username) {
		return
	}

	// Moderation zuerst: beanstandete Nachrichten erscheinen weder im Chat-Overlay
	// noch lösen sie Befehle aus.
	if t.moderation != nil && t.moderation.Check(message, func(text string) { t.SendMessage(message.Channel, text) }) {
		return
	}

	// Präsenz für jede Nachricht veröffentlichen: Critter-Overlay, Timer-Zähler.
	name := message.Sender.DisplayName
	if name == "" {
		name = message.Sender.Username
	}
	role := roleString(senderPermission(message.Sender))
	t.bus.Publish(events.NewChatActivity(name, role))
	t.bus.Publish(events.NewChatMessage(events.ChatMessage{
		ID:       message.ID,
		User:     name,
		Role:     role,
		Color:    message.Sender.Color,
		Text:     message.Text,
		Emotes:   events.ParseEmotes(message.IRCMessage.Tags["emotes"]),
		IsAction: message.IsAction,
	}))

	if strings.HasPrefix(message.Text, "!") {
		t.commandService.HandleCommand(t, message)
	}
}

func (t *IRCServiceImpl) SendMessage(channel, message string) {
	for _, part := range splitMessage(message, maxChatMessageLen) {
		t.sendOne(channel, part)
	}
}

func (t *IRCServiceImpl) sendOne(channel, message string) {
	t.sendMu.Lock()
	defer t.sendMu.Unlock()

	t.mu.RLock()
	writer := t.writer
	t.mu.RUnlock()
	if writer == nil {
		t.log.Warn("Nachricht verworfen: IRC nicht verbunden", "nachricht", truncate(message, 60))
		return
	}

	if wait := minSendGap - time.Since(t.lastSend); wait > 0 {
		time.Sleep(wait)
	}
	if err := writer.Say(channel, message); err != nil {
		t.log.Error("Senden fehlgeschlagen", "err", err)
		return
	}
	t.lastSend = time.Now()
}

// splitMessage teilt text in Stücke von höchstens limit Zeichen, bevorzugt an
// Leerzeichen.
func splitMessage(text string, limit int) []string {
	text = strings.TrimSpace(text)
	if text == "" {
		return nil
	}
	var parts []string
	for utf8.RuneCountInString(text) > limit {
		runes := []rune(text)
		cut := limit
		if i := strings.LastIndex(string(runes[:limit]), " "); i > 0 {
			cut = utf8.RuneCountInString(string(runes[:limit])[:i])
		}
		parts = append(parts, strings.TrimSpace(string(runes[:cut])))
		text = strings.TrimSpace(string(runes[cut:]))
	}
	return append(parts, text)
}

func truncate(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n]) + "…"
}

func NewIRCService(config *model.Config, commandService CommandService, bus events.Bus) *IRCServiceImpl {
	return &IRCServiceImpl{
		config:         config,
		commandService: commandService,
		bus:            bus,
		log:            slog.With("component", "irc"),
	}
}
