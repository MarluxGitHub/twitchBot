package service

import (
	"time"

	"github.com/adeithe/go-twitch/irc"
)

// Permission is the minimum viewer role required to run a command. Levels form
// a ladder: a higher role satisfies any lower requirement.
type Permission int

const (
	PermEveryone Permission = iota
	PermSubscriber
	PermVIP
	PermModerator
	PermBroadcaster
)

// roleString renders a Permission as a lower-case role label for overlays
// ("" for a regular viewer).
func roleString(p Permission) string {
	switch p {
	case PermBroadcaster:
		return "broadcaster"
	case PermModerator:
		return "moderator"
	case PermVIP:
		return "vip"
	case PermSubscriber:
		return "subscriber"
	default:
		return ""
	}
}

// senderPermission maps a chat sender's badges to the highest role they hold.
func senderPermission(s irc.ChatSender) Permission {
	switch {
	case s.IsBroadcaster:
		return PermBroadcaster
	case s.IsModerator:
		return PermModerator
	case s.IsVIP:
		return PermVIP
	case s.IsSubscriber:
		return PermSubscriber
	default:
		return PermEveryone
	}
}

// CommandContext carries everything a command handler needs to react to an
// invocation. It is passed by value; use Reply to talk back to chat.
type CommandContext struct {
	IRC        IRCService
	Message    irc.ChatMessage
	Args       []string   // tokens after the command name
	Permission Permission // the invoking sender's role
}

// Reply sends message to the channel the command came from.
func (c CommandContext) Reply(message string) {
	c.IRC.SendMessage(c.Message.Channel, message)
}

// Command is a registered chat command.
type Command struct {
	Name          string
	Aliases       []string
	MinPermission Permission
	Cooldown      time.Duration // ignored for moderators and the broadcaster
	Handler       func(CommandContext)
}
