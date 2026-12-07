package service

import (
	"context"
	"fmt"
	"log/slog"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode"

	"marluxGitHub/twitchbot/pkg/twitch/domain/model"

	"github.com/adeithe/go-twitch/irc"
)

// linkPattern erkennt URLs mit Schema, "www."-Adressen und nackte Domains mit
// gängiger Endung. Die Endungsliste ist bewusst begrenzt, damit Abkürzungen wie
// "z.B." oder "e.g." keine Treffer sind.
var linkPattern = regexp.MustCompile(`(?i)(?:https?://|www\.)\S+|\b[a-z0-9][a-z0-9-]*\.(?:com|net|org|de|tv|gg|io|ly|me|co|xyz|info|ru|to|app|dev|link|gl|be|fm|at|ch)\b`)

const warnCooldown = 30 * time.Second

// ModerationService prüft Chatnachrichten gegen die konfigurierten Filter und
// löscht Verstöße.
type ModerationService interface {
	Permitter
	// Check prüft eine Nachricht. Liefert true, wenn sie beanstandet wurde (dann
	// wird sie im Hintergrund gelöscht) – der Aufrufer soll sie nicht weiterverarbeiten.
	// reply postet eine Warnung in den Chat.
	Check(msg irc.ChatMessage, reply func(string)) bool
}

type ModerationServiceImpl struct {
	config *model.Config
	api    APIService
	log    *slog.Logger
	now    func() time.Time // für Tests

	mu         sync.Mutex
	permits    map[string]time.Time // Nutzer (klein) -> Ablauf der Link-Erlaubnis
	lastWarn   map[string]time.Time
	lastFailed time.Time // Drosselt Fehler-Logs
}

func NewModerationService(config *model.Config, api APIService) *ModerationServiceImpl {
	return &ModerationServiceImpl{
		config:   config,
		api:      api,
		log:      slog.With("component", "moderation"),
		now:      time.Now,
		permits:  map[string]time.Time{},
		lastWarn: map[string]time.Time{},
	}
}

func permitDuration(c *model.Config) time.Duration {
	return time.Duration(c.Moderation.PermitSeconds) * time.Second
}

func (m *ModerationServiceImpl) Permit(user string, d time.Duration) {
	m.mu.Lock()
	m.permits[strings.ToLower(user)] = m.now().Add(d)
	m.mu.Unlock()
}

func (m *ModerationServiceImpl) permitted(user string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	until, ok := m.permits[strings.ToLower(user)]
	if ok && m.now().After(until) {
		delete(m.permits, strings.ToLower(user))
		return false
	}
	return ok
}

// violation beschreibt einen Verstoß: Grund (für Log/Timeout) und Chat-Hinweis.
type violation struct {
	reason string
	hint   string
}

// evaluate entscheidet rein anhand von Text, Rolle und Konfiguration, ob ein
// Verstoß vorliegt.
func (m *ModerationServiceImpl) evaluate(text, user string, perm Permission) (violation, bool) {
	cfg := m.config.Moderation
	if !cfg.Enabled || perm >= PermVIP {
		return violation{}, false
	}

	if cfg.BlockLinks && linkPattern.MatchString(text) && !m.permitted(user) {
		return violation{"Link", "Links bitte nur nach Absprache mit einem Mod (!permit)."}, true
	}

	if cfg.CapsMinLength > 0 {
		letters, upper := 0, 0
		for _, r := range text {
			if unicode.IsLetter(r) {
				letters++
				if unicode.IsUpper(r) {
					upper++
				}
			}
		}
		if letters >= cfg.CapsMinLength && upper*100 >= cfg.CapsMaxPercent*letters {
			return violation{"zu viele Großbuchstaben", "Bitte nicht so viel in Großbuchstaben schreiben."}, true
		}
	}

	lower := strings.ToLower(text)
	for _, w := range cfg.BlockedWords {
		if w = strings.ToLower(strings.TrimSpace(w)); w != "" && strings.Contains(lower, w) {
			return violation{"verbotenes Wort", "Dieses Wort ist hier nicht erwünscht."}, true
		}
	}
	return violation{}, false
}

func (m *ModerationServiceImpl) Check(msg irc.ChatMessage, reply func(string)) bool {
	v, bad := m.evaluate(msg.Text, msg.Sender.Username, senderPermission(msg.Sender))
	if !bad {
		return false
	}
	go m.act(msg, v, reply)
	return true
}

// act löscht die Nachricht, sperrt optional und warnt (gedrosselt je Nutzer).
func (m *ModerationServiceImpl) act(msg irc.ChatMessage, v violation, reply func(string)) {
	ctx, cancel := context.WithTimeout(context.Background(), helixTimeout)
	defer cancel()

	broadcaster, err1 := m.api.User(ctx, m.config.Twitch.Channel)
	bot, err2 := m.api.User(ctx, m.config.Twitch.Username)
	if err1 != nil || err2 != nil {
		m.logFailure("IDs nicht auflösbar", fmt.Errorf("%v %v", err1, err2))
		return
	}

	if msg.ID != "" {
		if err := m.api.DeleteChatMessage(ctx, broadcaster.ID, bot.ID, msg.ID); err != nil {
			m.logFailure("Löschen fehlgeschlagen – ist der Bot Moderator und hat den Scope moderator:manage:chat_messages?", err)
		}
	}
	if secs := m.config.Moderation.TimeoutSeconds; secs > 0 && msg.Sender.ID != 0 {
		if err := m.api.Timeout(ctx, broadcaster.ID, bot.ID, fmt.Sprint(msg.Sender.ID), secs, v.reason); err != nil {
			m.logFailure("Timeout fehlgeschlagen – fehlt der Scope moderator:manage:banned_users?", err)
		}
	}

	if m.config.Moderation.Warn && m.shouldWarn(msg.Sender.Username) {
		reply(fmt.Sprintf("@%s %s", msg.Sender.DisplayName, v.hint))
	}
}

func (m *ModerationServiceImpl) shouldWarn(user string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	key := strings.ToLower(user)
	if last, ok := m.lastWarn[key]; ok && m.now().Sub(last) < warnCooldown {
		return false
	}
	m.lastWarn[key] = m.now()
	return true
}

func (m *ModerationServiceImpl) logFailure(what string, err error) {
	m.mu.Lock()
	quiet := m.now().Sub(m.lastFailed) < time.Minute
	m.lastFailed = m.now()
	m.mu.Unlock()
	if !quiet {
		m.log.Warn(what, "err", err)
	}
}
