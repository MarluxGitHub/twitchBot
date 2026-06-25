package service

import (
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	"marluxGitHub/twitchbot/pkg/twitch/domain/events"
	"marluxGitHub/twitchbot/pkg/twitch/domain/model"
	"marluxGitHub/twitchbot/pkg/twitch/domain/store"

	"github.com/adeithe/go-twitch/irc"
)

// counterDeaths is the CounterStore key backing the !deaths command and the
// death-counter overlay widget.
const counterDeaths = "deaths"

type CommandService interface {
	HandleCommand(ircService IRCService, message irc.ChatMessage)
}

type CommandServiceImpl struct {
	config   *model.Config
	bus      events.Bus
	counters store.CounterStore

	commands map[string]*Command // keyed by name and every alias (lower-case)

	mu      sync.Mutex
	lastRun map[string]time.Time // per-command cooldown tracking
}

func NewCommandService(config *model.Config, bus events.Bus, counters store.CounterStore) CommandService {
	s := &CommandServiceImpl{
		config:   config,
		bus:      bus,
		counters: counters,
		commands: map[string]*Command{},
		lastRun:  map[string]time.Time{},
	}
	s.register(s.builtins()...)
	return s
}

// register indexes each command under its name and all of its aliases.
func (t *CommandServiceImpl) register(cmds ...*Command) {
	for _, cmd := range cmds {
		t.commands[strings.ToLower(cmd.Name)] = cmd
		for _, alias := range cmd.Aliases {
			t.commands[strings.ToLower(alias)] = cmd
		}
	}
}

func (t *CommandServiceImpl) HandleCommand(ircService IRCService, message irc.ChatMessage) {
	parts := strings.Fields(strings.TrimPrefix(message.Text, "!"))
	if len(parts) == 0 {
		return
	}

	cmd, ok := t.commands[strings.ToLower(parts[0])]
	if !ok {
		return // unknown command: stay silent to avoid chat spam
	}

	perm := senderPermission(message.Sender)
	if perm < cmd.MinPermission {
		return
	}
	if !t.tryCooldown(cmd, perm) {
		return
	}

	cmd.Handler(CommandContext{
		IRC:        ircService,
		Message:    message,
		Args:       parts[1:],
		Permission: perm,
	})
}

// tryCooldown reports whether cmd may run now, recording the run time if so.
// Moderators and the broadcaster bypass cooldowns entirely.
func (t *CommandServiceImpl) tryCooldown(cmd *Command, perm Permission) bool {
	if cmd.Cooldown <= 0 || perm >= PermModerator {
		return true
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	now := time.Now()
	if last, ok := t.lastRun[cmd.Name]; ok && now.Sub(last) < cmd.Cooldown {
		return false
	}
	t.lastRun[cmd.Name] = now
	return true
}

// builtins returns the commands compiled into the bot.
func (t *CommandServiceImpl) builtins() []*Command {
	return []*Command{
		{
			Name:          "lurk",
			MinPermission: PermEveryone,
			Cooldown:      3 * time.Second,
			Handler: func(c CommandContext) {
				c.Reply(fmt.Sprintf("%s is now lurking. Enjoy the stream!", c.Message.Sender.DisplayName))
			},
		},
		{
			Name:          "deaths",
			Aliases:       []string{"death"},
			MinPermission: PermEveryone, // mutations are gated inside the handler
			Cooldown:      2 * time.Second,
			Handler:       t.handleDeaths,
		},
	}
}

// handleDeaths shows the death count for everyone; mutating it requires a
// moderator. Subcommands: "+", "-", "reset", or a number to set it directly.
func (t *CommandServiceImpl) handleDeaths(c CommandContext) {
	if len(c.Args) == 0 {
		c.Reply(fmt.Sprintf("💀 Deaths: %d", t.counters.Get(counterDeaths)))
		return
	}
	if c.Permission < PermModerator {
		return // only mods+ may change the counter
	}

	var (
		value int
		err   error
	)
	switch arg := strings.ToLower(c.Args[0]); arg {
	case "+", "add", "inc":
		value, err = t.counters.Add(counterDeaths, 1)
	case "-", "sub", "dec":
		value, err = t.counters.Add(counterDeaths, -1)
	case "reset":
		value, err = t.counters.Set(counterDeaths, 0)
	default:
		n, convErr := strconv.Atoi(arg)
		if convErr != nil {
			c.Reply("Usage: !deaths [ + | - | reset | <number> ]")
			return
		}
		value, err = t.counters.Set(counterDeaths, n)
	}
	if err != nil {
		c.Reply("Sorry, couldn't update the death counter.")
		return
	}

	t.bus.Publish(events.NewDeathCounterChanged(t.config.Twitch.Channel, counterDeaths, value))
	c.Reply(fmt.Sprintf("💀 Deaths: %d", value))
}
