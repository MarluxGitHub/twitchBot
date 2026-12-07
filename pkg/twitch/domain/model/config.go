package model

import (
	"errors"
	"fmt"
	"strings"
)

type Config struct {
	Twitch TwitchConfig `json:"twitch"`
	Server ServerConfig `json:"server"`
	Timers TimerConfig  `json:"timers"`
	Log    LogConfig    `json:"log"`
	// Moderation filtert Chatnachrichten (Links, Caps, Wörter). Standardmäßig aus.
	Moderation ModerationConfig `json:"moderation"`
}

type TwitchConfig struct {
	Username     string `json:"username"`
	ClientID     string `json:"clientId"`
	ClientSecret string `json:"clientSecret"`
	// AuthorizationCode wird nur beim allerersten Start gegen ein Token getauscht.
	// Frühere Versionen schrieben das Feld als "autorisationCode"; beides wird
	// beim Laden akzeptiert (siehe ConfigService).
	AuthorizationCode string `json:"authorizationCode"`
	// BroadcasterAuthorizationCode ist der einmalige Code des Kanalinhabers
	// (zweite OAuth-Identität). Ohne ihn laufen EventSub-Alerts und
	// broadcaster-pflichtige Befehle (!title, !game, !clip, …) nicht.
	BroadcasterAuthorizationCode string `json:"broadcasterAuthorizationCode"`
	// Channel wird ohne führendes '#' gespeichert; die IRC-Schicht ergänzt es.
	Channel string `json:"channel"`
}

// ServerConfig konfiguriert den Overlay-HTTP/WebSocket-Server.
type ServerConfig struct {
	// Port, auf dem der Overlay-Server lauscht (127.0.0.1). Standard: 8080.
	Port int `json:"port"`
}

// TimerConfig konfiguriert rotierende Chat-Nachrichten.
type TimerConfig struct {
	// IntervalSeconds zwischen zwei Nachrichten. Standard: 600 (10 Minuten).
	IntervalSeconds int `json:"intervalSeconds"`
	// MinChatMessages ist die Anzahl Chat-Nachrichten, die seit dem letzten
	// Timer mindestens gefallen sein müssen, damit der nächste gepostet wird.
	// So spammt der Bot keinen leeren Chat voll. Standard: 5.
	MinChatMessages int `json:"minChatMessages"`
	// OnlyWhenLive stoppt die Timer, solange der Kanal offline ist. Standard: true.
	OnlyWhenLive *bool `json:"onlyWhenLive"`
	// Messages werden reihum gepostet. Leer = eine Standard-Willkommensnachricht.
	Messages []string `json:"messages"`
}

// ModerationConfig konfiguriert die automatische Moderation. Der Bot braucht dafür
// Moderator-Status und die Scopes moderator:manage:chat_messages (Löschen) sowie
// moderator:manage:banned_users (Timeouts) – siehe docs/autorisation/aut.md.
// VIPs, Moderatoren und der Broadcaster sind von allen Filtern ausgenommen.
type ModerationConfig struct {
	Enabled bool `json:"enabled"`
	// BlockLinks löscht Nachrichten mit Links, außer der Nutzer hat !permit erhalten.
	BlockLinks bool `json:"blockLinks"`
	// CapsMinLength: ab so vielen Buchstaben wird der Caps-Anteil geprüft (0 = Filter aus).
	CapsMinLength int `json:"capsMinLength"`
	// CapsMaxPercent: erlaubter Anteil Großbuchstaben in Prozent. Standard: 70.
	CapsMaxPercent int `json:"capsMaxPercent"`
	// BlockedWords sind verbotene Wörter/Wortteile (ohne Groß-/Kleinschreibung).
	BlockedWords []string `json:"blockedWords"`
	// PermitSeconds: Dauer einer !permit-Erlaubnis. Standard: 60.
	PermitSeconds int `json:"permitSeconds"`
	// TimeoutSeconds: zusätzlich zum Löschen sperren (0 = nur löschen).
	TimeoutSeconds int `json:"timeoutSeconds"`
	// Warn schreibt nach dem Löschen eine kurze Erklärung in den Chat.
	Warn bool `json:"warn"`
}

// LogConfig steuert das Logging.
type LogConfig struct {
	// Level: debug, info, warn oder error. Standard: info.
	Level string `json:"level"`
	// JSON schaltet auf maschinenlesbares JSON-Logging um.
	JSON bool `json:"json"`
}

// Normalize bereinigt Eingaben und setzt Standardwerte.
func (c *Config) Normalize() {
	c.Twitch.Channel = strings.ToLower(strings.TrimPrefix(strings.TrimSpace(c.Twitch.Channel), "#"))
	c.Twitch.Username = strings.TrimSpace(c.Twitch.Username)
	if c.Server.Port == 0 {
		c.Server.Port = 8080
	}
	if c.Timers.IntervalSeconds <= 0 {
		c.Timers.IntervalSeconds = 600
	}
	if c.Timers.MinChatMessages <= 0 {
		c.Timers.MinChatMessages = 5
	}
	if c.Moderation.PermitSeconds <= 0 {
		c.Moderation.PermitSeconds = 60
	}
	if c.Moderation.CapsMaxPercent <= 0 || c.Moderation.CapsMaxPercent > 100 {
		c.Moderation.CapsMaxPercent = 70
	}
	if c.Timers.OnlyWhenLive == nil {
		t := true
		c.Timers.OnlyWhenLive = &t
	}
}

// Validate prüft Pflichtfelder und liefert alle Probleme auf einmal, damit man
// die Config in einem Rutsch korrigieren kann.
func (c *Config) Validate() error {
	var problems []string
	req := func(name, value string) {
		v := strings.TrimSpace(value)
		if v == "" || v == "..." {
			problems = append(problems, fmt.Sprintf("twitch.%s fehlt", name))
		}
	}
	req("username", c.Twitch.Username)
	req("clientId", c.Twitch.ClientID)
	req("clientSecret", c.Twitch.ClientSecret)
	req("channel", c.Twitch.Channel)
	if c.Server.Port < 1 || c.Server.Port > 65535 {
		problems = append(problems, fmt.Sprintf("server.port %d ist ungültig", c.Server.Port))
	}
	if len(problems) == 0 {
		return nil
	}
	return errors.New("ungültige config.json: " + strings.Join(problems, "; "))
}
