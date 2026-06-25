package application

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"sync"
	"syscall"

	"marluxGitHub/twitchbot/pkg/twitch/domain/events"
	"marluxGitHub/twitchbot/pkg/twitch/domain/model"
	"marluxGitHub/twitchbot/pkg/twitch/domain/service"
	"marluxGitHub/twitchbot/pkg/twitch/domain/store"
	"marluxGitHub/twitchbot/pkg/twitch/infrastructure/web"
)

// Persisted state lives under data/ (gitignored).
var (
	counterStorePath = filepath.Join("data", "counters.json")
	commandStorePath = filepath.Join("data", "commands.json")
	quoteStorePath   = filepath.Join("data", "quotes.json")
)

type ChatBot interface {
	Start() error
}

type ChatBotImpl struct {
	config       *model.Config
	ircService   service.IRCService
	apiService   service.APIService
	oauthService service.OAuth2Service
	statsService service.StatsService
	webServer    web.Server
}

// Start wires up shutdown, authenticates, and runs the IRC bot and overlay
// server concurrently until an OS signal arrives.
func (t *ChatBotImpl) Start() error {
	token, err := t.oauthService.Token()
	if err != nil {
		return err
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Single signal handler for the whole process.
	sc := make(chan os.Signal, 1)
	signal.Notify(sc, syscall.SIGINT, syscall.SIGTERM, syscall.SIGQUIT, syscall.SIGHUP)
	go func() {
		<-sc
		fmt.Println("Shutting down…")
		cancel()
	}()

	// Authenticate the Helix client and keep the token fresh, propagating each
	// refreshed token to the consumers that need it.
	t.apiService.SetToken(token)
	go t.oauthService.Run(ctx, func(refreshed string) {
		t.apiService.SetToken(refreshed)
		t.ircService.SetToken(refreshed)
	})

	var wg sync.WaitGroup
	wg.Add(3)

	go func() {
		defer wg.Done()
		if err := t.ircService.Connect(ctx, token); err != nil {
			fmt.Printf("irc: %v\n", err)
			cancel()
		}
	}()

	go func() {
		defer wg.Done()
		t.statsService.Run(ctx)
	}()

	go func() {
		defer wg.Done()
		if err := t.webServer.Run(ctx); err != nil {
			fmt.Printf("web: %v\n", err)
			cancel()
		}
	}()

	wg.Wait()
	return nil
}

func NewChatBot() (ChatBot, error) {
	configService := service.NewConfigService()

	config, err := configService.LoadConfig()
	if err != nil {
		return nil, err
	}

	bus := events.NewBus()

	counters, err := store.NewJSONCounterStore(counterStorePath)
	if err != nil {
		return nil, err
	}
	customCommands, err := store.NewJSONCommandStore(commandStorePath)
	if err != nil {
		return nil, err
	}
	quotes, err := store.NewJSONQuoteStore(quoteStorePath)
	if err != nil {
		return nil, err
	}

	apiService := service.NewAPIService(config)
	commandService := service.NewCommandService(config, bus, counters, customCommands, quotes, apiService)
	statsService := service.NewStatsService(config, bus, apiService)

	// /api/state serves counters plus the live stats snapshot for overlay hydration.
	extraState := func() map[string]any {
		snap := statsService.Snapshot()
		return map[string]any{"stream": snap.Stream, "latestFollower": snap.LatestFollower}
	}

	return &ChatBotImpl{
		config:       config,
		ircService:   service.NewIRCService(config, commandService, bus),
		apiService:   apiService,
		oauthService: service.NewOAuth2Service(config, configService),
		statsService: statsService,
		webServer:    web.NewServer(config, bus, counters, extraState),
	}, nil
}
