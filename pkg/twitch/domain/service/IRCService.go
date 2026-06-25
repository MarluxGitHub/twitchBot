package service

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"marluxGitHub/twitchbot/pkg/twitch/domain/model"

	"github.com/adeithe/go-twitch"
	"github.com/adeithe/go-twitch/irc"
)

const welcomeInterval = 10 * time.Minute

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

	welcomeDone := make(chan struct{})
	go t.runWelcome(ctx, welcomeDone)

	<-ctx.Done()
	<-welcomeDone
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
	if strings.HasPrefix(message.Text, "!") {
		t.commandService.HandleCommand(t, message)
	}
}

// runWelcome posts the welcome message immediately and then every
// welcomeInterval until ctx is cancelled, closing done on exit.
func (t *IRCServiceImpl) runWelcome(ctx context.Context, done chan<- struct{}) {
	defer close(done)

	ticker := time.NewTicker(welcomeInterval)
	defer ticker.Stop()

	t.sayWelcome()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			t.sayWelcome()
		}
	}
}

func (t *IRCServiceImpl) sayWelcome() {
	t.SendMessage(t.config.Twitch.Channel,
		"Welcome to the channel! I'm ModMilli on duty. If you like what you see, feel free to follow! DinoDance")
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

func NewIRCService(config *model.Config, commandService CommandService) IRCService {
	return &IRCServiceImpl{
		config:         config,
		commandService: commandService,
	}
}
