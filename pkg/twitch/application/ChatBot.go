package application

import (
	"context"
	"log/slog"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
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
	overlayStorePath = filepath.Join("data", "overlays.json")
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
	timerService service.TimerService
	// Zweite Identität (Kanalinhaber) für EventSub und broadcaster-pflichtige Helix-Aufrufe.
	broadcasterOAuth service.OAuth2Service
	eventSub         service.EventSubService
	recentAlerts     *events.RecentAlerts
	webServer        web.Server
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
		slog.Info("Fahre herunter …")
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
	wg.Add(5)
	t.startBroadcaster(ctx, &wg)

	go func() {
		defer wg.Done()
		if err := t.ircService.Connect(ctx, token); err != nil {
			slog.Error("IRC beendet", "component", "irc", "err", err)
			cancel()
		}
	}()

	go func() {
		defer wg.Done()
		t.timerService.Run(ctx)
	}()

	go func() {
		defer wg.Done()
		t.recentAlerts.Run(ctx)
	}()

	go func() {
		defer wg.Done()
		t.statsService.Run(ctx)
	}()

	go func() {
		defer wg.Done()
		if err := t.webServer.Run(ctx); err != nil {
			slog.Error("Overlay-Server beendet", "component", "web", "err", err)
			cancel()
		}
	}()

	wg.Wait()
	return nil
}

// broadcasterScopes sind die Scopes, die das Broadcaster-Token für alle Features
// braucht: EventSub-Alerts, Titel/Spiel setzen, Shoutouts, Clips, Followage.
const broadcasterScopes = "moderator:read:followers channel:read:subscriptions bits:read channel:read:redemptions channel:manage:broadcast moderator:manage:shoutouts clips:edit"

// startBroadcaster richtet die zweite Identität ein und startet EventSub. Fehlt
// der Broadcaster-Zugang oder schlägt er fehl, läuft der Bot ohne Alerts weiter.
func (t *ChatBotImpl) startBroadcaster(ctx context.Context, wg *sync.WaitGroup) {
	log := slog.With("component", "broadcaster")
	if !t.broadcasterOAuth.Available() {
		log.Info("Kein Broadcaster-Zugang konfiguriert – EventSub-Alerts und Broadcaster-Befehle sind aus. "+
			"Mit dem Kanal-Account hier autorisieren und den code als twitch.broadcasterAuthorizationCode eintragen:",
			"url", "https://id.twitch.tv/oauth2/authorize?response_type=code&client_id="+url.QueryEscape(t.config.Twitch.ClientID)+
				"&redirect_uri=http://localhost&scope="+url.QueryEscape(broadcasterScopes))
		return
	}
	token, err := t.broadcasterOAuth.Token()
	if err != nil {
		log.Warn("Broadcaster-Token nicht verfügbar – EventSub-Alerts sind aus", "err", err)
		return
	}
	info, err := t.broadcasterOAuth.Validate(token)
	if err != nil {
		log.Warn("Broadcaster-Token konnte nicht geprüft werden – EventSub-Alerts sind aus", "err", err)
		return
	}
	if !strings.EqualFold(info.Login, t.config.Twitch.Channel) {
		log.Warn("Das Broadcaster-Token gehört nicht zum konfigurierten Kanal – EventSub-Alerts sind aus",
			"token_login", info.Login, "channel", t.config.Twitch.Channel)
		return
	}

	t.eventSub.SetToken(token)
	t.apiService.SetBroadcasterToken(token)
	go t.broadcasterOAuth.Run(ctx, func(refreshed string) {
		t.eventSub.SetToken(refreshed)
		t.apiService.SetBroadcasterToken(refreshed)
	})

	wg.Add(1)
	go func() {
		defer wg.Done()
		t.eventSub.Run(ctx, info.UserID, info.Scopes)
	}()
	log.Info("Broadcaster verbunden", "login", info.Login)
}

func NewChatBot() (ChatBot, error) {
	configService := service.NewConfigService()

	config, err := configService.LoadConfig()
	if err != nil {
		return nil, err
	}

	setupLogging(config.Log)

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

	overlays, err := store.NewJSONOverlayStore(overlayStorePath)
	if err != nil {
		return nil, err
	}

	apiService := service.NewAPIService(config)
	commandService := service.NewCommandService(config, bus, counters, customCommands, quotes, overlays, apiService)
	statsService := service.NewStatsService(config, bus, apiService)

	recentAlerts := events.NewRecentAlerts(bus, 20)

	// /api/state liefert Zähler, Live-Stats und die letzten Alerts zur Overlay-Hydrierung.
	extraState := func() map[string]any {
		snap := statsService.Snapshot()
		return map[string]any{
			"stream":         snap.Stream,
			"latestFollower": snap.LatestFollower,
			"recentAlerts":   recentAlerts.Snapshot(),
		}
	}

	ircService := service.NewIRCService(config, commandService, bus)
	if config.Moderation.Enabled {
		moderation := service.NewModerationService(config, apiService)
		commandService.SetPermitter(moderation)
		ircService.SetModeration(moderation)
	}
	eventSub := service.NewEventSubService(config, bus, statsService)

	return &ChatBotImpl{
		config:           config,
		ircService:       ircService,
		timerService:     service.NewTimerService(config, bus, statsService, ircService),
		broadcasterOAuth: service.NewBroadcasterOAuth2Service(config, configService),
		eventSub:         eventSub,
		recentAlerts:     recentAlerts,
		apiService:       apiService,
		oauthService:     service.NewOAuth2Service(config, configService),
		statsService:     statsService,
		webServer: web.NewServer(web.Deps{
			Config:     config,
			Bus:        bus,
			Counters:   counters,
			Commands:   customCommands,
			Overlays:   overlays,
			IsBuiltin:  commandService.IsBuiltin,
			ExtraState: extraState,
		}),
	}, nil
}
