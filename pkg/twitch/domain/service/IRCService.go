package service

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"marluxGitHub/twitchbot/pkg/twitch/domain/events"
	"marluxGitHub/twitchbot/pkg/twitch/domain/model"

	"github.com/adeithe/go-twitch"
	"github.com/adeithe/go-twitch/irc"
)

const (
	defaultTimerInterval = 10 * time.Minute
	defaultTimerMessage  = "Welcome to the channel! I'm ModMilli on duty. If you like what you see, feel free to follow! DinoDance"
)

type IRCService interface {
	// Connect opens the chat connections and blocks until ctx is cancelled.
	Connect(ctx context.Context, token string) error
	// SetToken stores the latest access token for use on (re)connect.
	SetToken(token string)
	// SendMessage posts message to channel (a bare channel name without '#').
	SendMessage(channel, message string)
}

type IRCServiceImpl struct {
	config         *model.Config
	commandService CommandService
	bus            events.Bus

	mu     sync.RWMutex
	token  string
	writer *irc.Conn
	reader *irc.Client
}

func (t *IRCServiceImpl) SetToken(token string) {
	t.mu.Lock()
	t.token = token
	t.mu.Unlock()
}

func (t *IRCServiceImpl) Connect(ctx context.Context, token string) error {
	t.SetToken(token)

	writer := &irc.Conn{}
	writer.SetLogin(t.config.Twitch.Username, "oauth:"+token)
	if err := writer.Connect(); err != nil {
		return fmt.Errorf("irc writer connect: %w", err)
	}

	reader := twitch.IRC()
	if err := reader.Join(t.config.Twitch.Channel); err != nil {
		writer.Close()
		return fmt.Errorf("irc reader join %q: %w", t.config.Twitch.Channel, err)
	}

	t.mu.Lock()
	t.writer = writer
	t.reader = reader
	t.mu.Unlock()

	reader.OnShardMessage(t.onShardMessage)
	fmt.Println("Connected to IRC!")

	timersDone := make(chan struct{})
	go t.runTimers(ctx, timersDone)

	<-ctx.Done()
	<-timersDone
	fmt.Println("Stopping IRC…")
	reader.Close()
	writer.Close()
	return nil
}

func (t *IRCServiceImpl) onShardMessage(shard int, message irc.ChatMessage) {
	// Never react to our own messages — prevents command/self-trigger loops.
	if strings.EqualFold(message.Sender.Username, t.config.Twitch.Username) {
		return
	}

	// Publish presence for every message so the Critter World overlay can spawn
	// and keep a per-chatter avatar alive.
	name := message.Sender.DisplayName
	if name == "" {
		name = message.Sender.Username
	}
	t.bus.Publish(events.NewChatActivity(name, roleString(senderPermission(message.Sender))))

	if strings.HasPrefix(message.Text, "!") {
		t.commandService.HandleCommand(t, message)
	}
}

// runTimers posts the configured messages round-robin, one per interval, until
// ctx is cancelled, closing done on exit. With no configured messages it falls
// back to a single default welcome message.
func (t *IRCServiceImpl) runTimers(ctx context.Context, done chan<- struct{}) {
	defer close(done)

	messages := t.config.Timers.Messages
	if len(messages) == 0 {
		messages = []string{defaultTimerMessage}
	}
	interval := time.Duration(t.config.Timers.IntervalSeconds) * time.Second
	if interval <= 0 {
		interval = defaultTimerInterval
	}

	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for i := 0; ; i++ {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			t.SendMessage(t.config.Twitch.Channel, messages[i%len(messages)])
		}
	}
}

func (t *IRCServiceImpl) SendMessage(channel, message string) {
	t.mu.RLock()
	writer := t.writer
	t.mu.RUnlock()
	if writer == nil {
		return
	}
	writer.Say(channel, message)
}

func NewIRCService(config *model.Config, commandService CommandService, bus events.Bus) IRCService {
	return &IRCServiceImpl{
		config:         config,
		commandService: commandService,
		bus:            bus,
	}
}
