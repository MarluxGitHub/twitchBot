package service

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"marluxGitHub/twitchbot/pkg/twitch/domain/events"
	"marluxGitHub/twitchbot/pkg/twitch/domain/model"
	"marluxGitHub/twitchbot/pkg/twitch/domain/store"

	"github.com/adeithe/go-twitch/irc"
)

const (
	// counterDeaths is the CounterStore key behind !deaths and the overlay.
	counterDeaths = "deaths"
	// defaultCustomCooldown throttles user-defined text commands.
	defaultCustomCooldown = 3 * time.Second
	// helixTimeout bounds Helix calls made from the chat path.
	helixTimeout = 5 * time.Second
)

type CommandService interface {
	HandleCommand(ircService IRCService, message irc.ChatMessage)
}

type CommandServiceImpl struct {
	config         *model.Config
	bus            events.Bus
	counters       store.CounterStore
	customCommands store.CommandStore
	quotes         store.QuoteStore
	api            APIService

	commands map[string]*Command // keyed by name and every alias (lower-case)

	mu      sync.Mutex
	lastRun map[string]time.Time // cooldown tracking, keyed by command/custom key
}

func NewCommandService(
	config *model.Config,
	bus events.Bus,
	counters store.CounterStore,
	customCommands store.CommandStore,
	quotes store.QuoteStore,
	api APIService,
) CommandService {
	s := &CommandServiceImpl{
		config:         config,
		bus:            bus,
		counters:       counters,
		customCommands: customCommands,
		quotes:         quotes,
		api:            api,
		commands:       map[string]*Command{},
		lastRun:        map[string]time.Time{},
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
	name := strings.ToLower(parts[0])
	perm := senderPermission(message.Sender)
	ctx := CommandContext{IRC: ircService, Message: message, Args: parts[1:], Permission: perm}

	if cmd, ok := t.commands[name]; ok {
		if perm < cmd.MinPermission {
			return
		}
		if !t.tryCooldown(cmd.Name, cmd.Cooldown, perm) {
			return
		}
		cmd.Handler(ctx)
		return
	}

	// Fall back to a user-defined text command.
	if response, ok := t.customCommands.Get(name); ok {
		if !t.tryCooldown("custom:"+name, defaultCustomCooldown, perm) {
			return
		}
		ctx.Reply(interpolate(response, t.varResolver(ctx)))
	}
	// Unknown command: stay silent to avoid chat spam.
}

// tryCooldown reports whether the keyed command may run now, recording the run
// time if so. Moderators and the broadcaster bypass cooldowns entirely.
func (t *CommandServiceImpl) tryCooldown(key string, cooldown time.Duration, perm Permission) bool {
	if cooldown <= 0 || perm >= PermModerator {
		return true
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	now := time.Now()
	if last, ok := t.lastRun[key]; ok && now.Sub(last) < cooldown {
		return false
	}
	t.lastRun[key] = now
	return true
}

// builtins returns the commands compiled into the bot.
func (t *CommandServiceImpl) builtins() []*Command {
	return []*Command{
		{Name: "lurk", Cooldown: 3 * time.Second, Handler: func(c CommandContext) {
			c.Reply(fmt.Sprintf("%s is now lurking. Enjoy the stream!", c.Message.Sender.DisplayName))
		}},
		{Name: "deaths", Aliases: []string{"death"}, Cooldown: 2 * time.Second, Handler: t.handleDeaths},
		{Name: "uptime", Cooldown: 5 * time.Second, Handler: t.handleUptime},
		{Name: "title", Cooldown: 5 * time.Second, Handler: t.handleTitle},
		{Name: "game", Cooldown: 5 * time.Second, Handler: t.handleGame},
		{Name: "quote", Cooldown: 3 * time.Second, Handler: t.handleQuote},
		{Name: "commands", Aliases: []string{"help"}, Cooldown: 10 * time.Second, Handler: t.handleCommandsList},
		{Name: "hype", Cooldown: 5 * time.Second, Handler: t.handleHype},
		{Name: "so", Aliases: []string{"shoutout"}, MinPermission: PermModerator, Handler: t.handleShoutout},
		{Name: "addcom", MinPermission: PermModerator, Handler: t.handleAddCom},
		{Name: "editcom", MinPermission: PermModerator, Handler: t.handleEditCom},
		{Name: "delcom", MinPermission: PermModerator, Handler: t.handleDelCom},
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
		return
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

func (t *CommandServiceImpl) handleUptime(c CommandContext) {
	info, err := t.streamInfo(t.config.Twitch.Channel)
	if err != nil {
		return
	}
	if !info.Live {
		c.Reply(fmt.Sprintf("%s is currently offline.", t.config.Twitch.Channel))
		return
	}
	c.Reply(fmt.Sprintf("Live for %s.", formatUptime(time.Since(info.StartedAt))))
}

func (t *CommandServiceImpl) handleTitle(c CommandContext) {
	info, err := t.streamInfo(t.config.Twitch.Channel)
	if err != nil {
		return
	}
	if !info.Live || info.Title == "" {
		c.Reply("Stream title is unavailable (channel offline).")
		return
	}
	c.Reply("Title: " + info.Title)
}

func (t *CommandServiceImpl) handleGame(c CommandContext) {
	info, err := t.streamInfo(t.config.Twitch.Channel)
	if err != nil {
		return
	}
	if !info.Live || info.Game == "" {
		c.Reply("Current game is unavailable (channel offline).")
		return
	}
	c.Reply("Playing: " + info.Game)
}

// handleShoutout posts a chat-message shoutout (no special scope required),
// enriched with the target's current game when they happen to be live.
func (t *CommandServiceImpl) handleShoutout(c CommandContext) {
	if len(c.Args) == 0 {
		c.Reply("Usage: !so <user>")
		return
	}
	target := strings.TrimPrefix(c.Args[0], "@")
	url := "https://twitch.tv/" + strings.ToLower(target)

	if info, err := t.streamInfo(target); err == nil && info.Live && info.Game != "" {
		c.Reply(fmt.Sprintf("Go check out @%s at %s — they were last playing %s. Give them a follow! 💜", target, url, info.Game))
		return
	}
	c.Reply(fmt.Sprintf("Go check out @%s at %s — give them a follow! 💜", target, url))
}

func (t *CommandServiceImpl) handleQuote(c CommandContext) {
	if len(c.Args) == 0 {
		id, text, ok := t.quotes.Random()
		if !ok {
			c.Reply("No quotes yet.")
			return
		}
		c.Reply(fmt.Sprintf("#%d: %s", id, text))
		return
	}

	switch strings.ToLower(c.Args[0]) {
	case "add":
		if c.Permission < PermModerator {
			return
		}
		if len(c.Args) < 2 {
			c.Reply("Usage: !quote add <text>")
			return
		}
		id, err := t.quotes.Add(strings.Join(c.Args[1:], " "))
		if err != nil {
			c.Reply("Couldn't save the quote.")
			return
		}
		c.Reply(fmt.Sprintf("Quote #%d added.", id))
	default:
		id, err := strconv.Atoi(c.Args[0])
		if err != nil {
			c.Reply("Usage: !quote [ add <text> | <id> ]")
			return
		}
		if text, ok := t.quotes.Get(id); ok {
			c.Reply(fmt.Sprintf("#%d: %s", id, text))
		} else {
			c.Reply(fmt.Sprintf("No quote #%d.", id))
		}
	}
}

// handleHype fires a hype event that makes every critter on the overlay cheer.
func (t *CommandServiceImpl) handleHype(c CommandContext) {
	t.bus.Publish(events.NewHype(c.Message.Sender.DisplayName))
	c.Reply(fmt.Sprintf("%s started a HYPE! ✨ everyone cheer!", c.Message.Sender.DisplayName))
}

func (t *CommandServiceImpl) handleCommandsList(c CommandContext) {
	names := map[string]struct{}{}
	for _, cmd := range t.commands {
		names["!"+cmd.Name] = struct{}{}
	}
	for _, n := range t.customCommands.Names() {
		names["!"+n] = struct{}{}
	}
	list := make([]string, 0, len(names))
	for n := range names {
		list = append(list, n)
	}
	sort.Strings(list)
	c.Reply("Commands: " + strings.Join(list, " "))
}

func (t *CommandServiceImpl) handleAddCom(c CommandContext) {
	name, ok := t.customCommandName(c)
	if !ok {
		c.Reply("Usage: !addcom <name> <response>")
		return
	}
	if _, exists := t.commands[name]; exists {
		c.Reply(fmt.Sprintf("!%s is a built-in command and can't be overwritten.", name))
		return
	}
	if _, exists := t.customCommands.Get(name); exists {
		c.Reply(fmt.Sprintf("!%s already exists — use !editcom to change it.", name))
		return
	}
	if err := t.customCommands.Set(name, strings.Join(c.Args[1:], " ")); err != nil {
		c.Reply("Couldn't save the command.")
		return
	}
	c.Reply(fmt.Sprintf("Command !%s added.", name))
}

func (t *CommandServiceImpl) handleEditCom(c CommandContext) {
	name, ok := t.customCommandName(c)
	if !ok {
		c.Reply("Usage: !editcom <name> <response>")
		return
	}
	if _, exists := t.customCommands.Get(name); !exists {
		c.Reply(fmt.Sprintf("!%s doesn't exist — use !addcom to create it.", name))
		return
	}
	if err := t.customCommands.Set(name, strings.Join(c.Args[1:], " ")); err != nil {
		c.Reply("Couldn't save the command.")
		return
	}
	c.Reply(fmt.Sprintf("Command !%s updated.", name))
}

func (t *CommandServiceImpl) handleDelCom(c CommandContext) {
	if len(c.Args) < 1 {
		c.Reply("Usage: !delcom <name>")
		return
	}
	name := strings.ToLower(strings.TrimPrefix(c.Args[0], "!"))
	existed, err := t.customCommands.Delete(name)
	if err != nil {
		c.Reply("Couldn't delete the command.")
		return
	}
	if !existed {
		c.Reply(fmt.Sprintf("!%s doesn't exist.", name))
		return
	}
	c.Reply(fmt.Sprintf("Command !%s deleted.", name))
}

// customCommandName extracts and validates the <name> argument shared by
// !addcom and !editcom, requiring at least a name and a response.
func (t *CommandServiceImpl) customCommandName(c CommandContext) (string, bool) {
	if len(c.Args) < 2 {
		return "", false
	}
	return strings.ToLower(strings.TrimPrefix(c.Args[0], "!")), true
}

// varResolver resolves $variables for custom command responses.
func (t *CommandServiceImpl) varResolver(c CommandContext) func(string) (string, bool) {
	return func(name string) (string, bool) {
		switch strings.ToLower(name) {
		case "user":
			return c.Message.Sender.DisplayName, true
		case "channel":
			return t.config.Twitch.Channel, true
		case "touser":
			if len(c.Args) > 0 {
				return strings.TrimPrefix(c.Args[0], "@"), true
			}
			return c.Message.Sender.DisplayName, true
		case "args":
			return strings.Join(c.Args, " "), true
		case "uptime":
			info, err := t.streamInfo(t.config.Twitch.Channel)
			if err != nil || !info.Live {
				return "offline", true
			}
			return formatUptime(time.Since(info.StartedAt)), true
		default:
			return "", false
		}
	}
}

func (t *CommandServiceImpl) streamInfo(login string) (events.StreamStats, error) {
	ctx, cancel := context.WithTimeout(context.Background(), helixTimeout)
	defer cancel()
	return t.api.StreamInfo(ctx, login)
}

// formatUptime renders a duration as "3h 12m" (or "12m" under an hour).
func formatUptime(d time.Duration) string {
	d = d.Round(time.Minute)
	h := int(d.Hours())
	m := int(d.Minutes()) % 60
	if h > 0 {
		return fmt.Sprintf("%dh %dm", h, m)
	}
	return fmt.Sprintf("%dm", m)
}
