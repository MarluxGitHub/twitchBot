package service

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"marluxGitHub/twitchbot/pkg/twitch/domain/events"
	"marluxGitHub/twitchbot/pkg/twitch/domain/model"
	"marluxGitHub/twitchbot/pkg/twitch/domain/store"

	"github.com/adeithe/go-twitch/irc"
)

const (
	// counterDeaths ist der CounterStore-Schlüssel hinter !deaths und dem Overlay.
	counterDeaths = "deaths"
	// defaultCustomCooldown bremst benutzerdefinierte Textbefehle.
	defaultCustomCooldown = 3 * time.Second
	// helixTimeout begrenzt Helix-Aufrufe aus dem Chat-Pfad.
	helixTimeout = 5 * time.Second
	// maxTitleLen ist die Twitch-Grenze für Stream-Titel.
	maxTitleLen = 140
)

type CommandService interface {
	HandleCommand(ircService IRCService, message irc.ChatMessage)
}

// Permitter erlaubt Nutzern befristet, Links zu posten (!permit). Wird von der
// Moderation bereitgestellt; ohne Moderation ist !permit wirkungslos.
type Permitter interface {
	Permit(user string, d time.Duration)
}

type CommandServiceImpl struct {
	config         *model.Config
	bus            events.Bus
	counters       store.CounterStore
	customCommands store.CommandStore
	quotes         store.QuoteStore
	overlays       store.OverlayStore
	api            APIService
	permitter      Permitter

	commands map[string]*Command // nach Name und jedem Alias (klein geschrieben)

	mu      sync.Mutex
	lastRun map[string]time.Time // Cooldown-Verwaltung, je Befehl/Custom-Schlüssel
}

func NewCommandService(
	config *model.Config,
	bus events.Bus,
	counters store.CounterStore,
	customCommands store.CommandStore,
	quotes store.QuoteStore,
	overlays store.OverlayStore,
	api APIService,
) *CommandServiceImpl {
	s := &CommandServiceImpl{
		config:         config,
		bus:            bus,
		counters:       counters,
		customCommands: customCommands,
		quotes:         quotes,
		overlays:       overlays,
		api:            api,
		commands:       map[string]*Command{},
		lastRun:        map[string]time.Time{},
	}
	s.register(s.builtins()...)
	return s
}

// IsBuiltin meldet, ob name (oder ein Alias) ein eingebauter Befehl ist.
func (t *CommandServiceImpl) IsBuiltin(name string) bool {
	_, ok := t.commands[strings.ToLower(name)]
	return ok
}

// SetPermitter verbindet !permit mit der Moderation.
func (t *CommandServiceImpl) SetPermitter(p Permitter) { t.permitter = p }

// register indexiert jeden Befehl unter Name und allen Aliasen.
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

	// Rückfall: benutzerdefinierter Textbefehl.
	if custom, ok := t.customCommands.Lookup(name); ok {
		if perm < levelPermission(custom.Level) {
			return
		}
		cooldown := defaultCustomCooldown
		if custom.Cooldown > 0 {
			cooldown = time.Duration(custom.Cooldown) * time.Second
		}
		if !t.tryCooldown("custom:"+name, cooldown, perm) {
			return
		}
		ctx.Reply(interpolate(custom.Response, t.varResolver(ctx)))
	}
	// Unbekannter Befehl: schweigen, um Chat-Spam zu vermeiden.
}

// levelPermission übersetzt die Stufe eines Custom-Commands in eine Permission.
func levelPermission(level string) Permission {
	switch strings.ToLower(level) {
	case "sub", "subscriber":
		return PermSubscriber
	case "vip":
		return PermVIP
	case "mod", "moderator":
		return PermModerator
	default:
		return PermEveryone
	}
}

// tryCooldown meldet, ob der Befehl jetzt laufen darf, und merkt sich in dem Fall
// den Zeitpunkt. Moderatoren und der Broadcaster umgehen Cooldowns komplett.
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

// builtins liefert die fest eingebauten Befehle.
func (t *CommandServiceImpl) builtins() []*Command {
	return []*Command{
		{Name: "lurk", Cooldown: 3 * time.Second, Handler: func(c CommandContext) {
			c.Reply(fmt.Sprintf("%s schleicht sich in den Lurk-Modus – viel Spaß beim Zuschauen! 🐾", c.Message.Sender.DisplayName))
		}},
		{Name: "deaths", Aliases: []string{"death", "tode"}, Cooldown: 2 * time.Second, Handler: t.handleDeaths},
		{Name: "uptime", Cooldown: 5 * time.Second, Handler: t.handleUptime},
		{Name: "title", Aliases: []string{"titel"}, Cooldown: 5 * time.Second, Handler: t.handleTitle},
		{Name: "game", Aliases: []string{"spiel"}, Cooldown: 5 * time.Second, Handler: t.handleGame},
		{Name: "quote", Aliases: []string{"zitat"}, Cooldown: 3 * time.Second, Handler: t.handleQuote},
		{Name: "commands", Aliases: []string{"help", "hilfe", "befehle"}, Cooldown: 10 * time.Second, Handler: t.handleCommandsList},
		{Name: "hype", Cooldown: 5 * time.Second, Handler: t.handleHype},
		{Name: "followage", Aliases: []string{"followzeit"}, Cooldown: 10 * time.Second, Handler: t.handleFollowage},
		{Name: "clip", Cooldown: 60 * time.Second, Handler: t.handleClip},
		{Name: "dice", Aliases: []string{"würfel", "wuerfel", "roll"}, Cooldown: 3 * time.Second, Handler: t.handleDice},
		{Name: "coin", Aliases: []string{"münze", "muenze"}, Cooldown: 3 * time.Second, Handler: t.handleCoin},
		{Name: "so", Aliases: []string{"shoutout"}, MinPermission: PermModerator, Handler: t.handleShoutout},
		{Name: "addcom", MinPermission: PermModerator, Handler: t.handleAddCom},
		{Name: "editcom", MinPermission: PermModerator, Handler: t.handleEditCom},
		{Name: "delcom", MinPermission: PermModerator, Handler: t.handleDelCom},
		{Name: "permit", MinPermission: PermModerator, Handler: t.handlePermit},
		{Name: "overlay", MinPermission: PermModerator, Handler: t.handleOverlay},
		{Name: "testalert", MinPermission: PermModerator, Handler: t.handleTestAlert},
	}
}

// broadcasterID löst die User-ID des Kanals auf (gecacht in APIService.User).
func (t *CommandServiceImpl) broadcasterID(ctx context.Context) (string, error) {
	u, err := t.api.User(ctx, t.config.Twitch.Channel)
	return u.ID, err
}

func (t *CommandServiceImpl) helixCtx() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), helixTimeout)
}

// handleDeaths zeigt den Zähler für alle; Ändern ist Moderatoren vorbehalten.
// Unterbefehle: "+", "-", "reset" oder eine Zahl zum direkten Setzen.
func (t *CommandServiceImpl) handleDeaths(c CommandContext) {
	if len(c.Args) == 0 {
		c.Reply(fmt.Sprintf("💀 Tode: %d", t.counters.Get(counterDeaths)))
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
			c.Reply("Nutzung: !deaths [ + | - | reset | <zahl> ]")
			return
		}
		value, err = t.counters.Set(counterDeaths, n)
	}
	if err != nil {
		c.Reply("Der Todeszähler konnte leider nicht gespeichert werden.")
		return
	}

	t.bus.Publish(events.NewDeathCounterChanged(t.config.Twitch.Channel, counterDeaths, value))
	c.Reply(fmt.Sprintf("💀 Tode: %d", value))
}

func (t *CommandServiceImpl) streamInfo(login string) (events.StreamStats, error) {
	ctx, cancel := t.helixCtx()
	defer cancel()
	return t.api.StreamInfo(ctx, login)
}

func (t *CommandServiceImpl) handleUptime(c CommandContext) {
	info, err := t.streamInfo(t.config.Twitch.Channel)
	if err != nil {
		return
	}
	if !info.Live {
		c.Reply(fmt.Sprintf("%s ist gerade offline.", t.config.Twitch.Channel))
		return
	}
	c.Reply(fmt.Sprintf("Der Stream läuft seit %s.", formatUptime(time.Since(info.StartedAt))))
}

// handleTitle zeigt den Titel (auch offline); Moderatoren können ihn mit Argument ändern.
func (t *CommandServiceImpl) handleTitle(c CommandContext) {
	ctx, cancel := t.helixCtx()
	defer cancel()
	id, err := t.broadcasterID(ctx)
	if err != nil {
		return
	}

	if len(c.Args) > 0 && c.Permission >= PermModerator {
		title := strings.Join(c.Args, " ")
		if utf8.RuneCountInString(title) > maxTitleLen {
			c.Reply(fmt.Sprintf("Der Titel ist zu lang (maximal %d Zeichen).", maxTitleLen))
			return
		}
		if !t.api.HasBroadcaster() {
			c.Reply("Zum Ändern braucht der Bot den Broadcaster-Zugang (siehe docs/autorisation/aut.md).")
			return
		}
		if err := t.api.SetTitle(ctx, id, title); err != nil {
			c.Reply(helixFailure("Der Titel konnte nicht geändert werden", err))
			return
		}
		c.Reply("Titel geändert: " + title)
		return
	}

	info, err := t.api.ChannelInfo(ctx, id)
	if err != nil || info.Title == "" {
		return
	}
	c.Reply("Titel: " + info.Title)
}

// handleGame zeigt das Spiel (auch offline); Moderatoren können es mit Argument ändern.
func (t *CommandServiceImpl) handleGame(c CommandContext) {
	ctx, cancel := t.helixCtx()
	defer cancel()
	id, err := t.broadcasterID(ctx)
	if err != nil {
		return
	}

	if len(c.Args) > 0 && c.Permission >= PermModerator {
		if !t.api.HasBroadcaster() {
			c.Reply("Zum Ändern braucht der Bot den Broadcaster-Zugang (siehe docs/autorisation/aut.md).")
			return
		}
		name, err := t.api.SetGame(ctx, id, strings.Join(c.Args, " "))
		if err != nil {
			c.Reply(helixFailure("Das Spiel konnte nicht geändert werden", err))
			return
		}
		c.Reply("Spiel geändert: " + name)
		return
	}

	info, err := t.api.ChannelInfo(ctx, id)
	if err != nil {
		return
	}
	if info.Game == "" {
		c.Reply("Es ist gerade kein Spiel eingestellt.")
		return
	}
	c.Reply("Gespielt wird: " + info.Game)
}

// helixFailure macht aus einem Helix-Fehler eine verständliche Chat-Antwort.
func helixFailure(prefix string, err error) string {
	var se *HelixStatusError
	if errors.As(err, &se) {
		switch se.Status {
		case http.StatusUnauthorized, http.StatusForbidden:
			return prefix + ": Dem Broadcaster-Token fehlt dafür ein Scope (siehe docs/autorisation/aut.md)."
		case http.StatusTooManyRequests:
			return prefix + ": Twitch bremst gerade – bitte gleich nochmal versuchen."
		}
	}
	return prefix + "."
}

// handleShoutout löst (mit Broadcaster-Zugang) einen offiziellen Twitch-Shoutout
// aus und postet zusätzlich eine Chat-Nachricht mit dem zuletzt gespielten Spiel.
func (t *CommandServiceImpl) handleShoutout(c CommandContext) {
	if len(c.Args) == 0 {
		c.Reply("Nutzung: !so <name>")
		return
	}
	ctx, cancel := t.helixCtx()
	defer cancel()

	login := strings.ToLower(strings.TrimPrefix(c.Args[0], "@"))
	target, err := t.api.User(ctx, login)
	if err != nil {
		c.Reply(fmt.Sprintf("Den Nutzer „%s“ gibt es nicht.", login))
		return
	}

	if t.api.HasBroadcaster() {
		if from, err := t.broadcasterID(ctx); err == nil {
			// Schlägt z. B. wegen des Twitch-Shoutout-Cooldowns fehl → Chat-Text genügt.
			_ = t.api.Shoutout(ctx, from, target.ID)
		}
	}

	url := "https://twitch.tv/" + target.Login
	if info, err := t.api.ChannelInfo(ctx, target.ID); err == nil && info.Game != "" {
		c.Reply(fmt.Sprintf("Schaut unbedingt bei @%s vorbei: %s – zuletzt gespielt: %s 💜", target.DisplayName, url, info.Game))
		return
	}
	c.Reply(fmt.Sprintf("Schaut unbedingt bei @%s vorbei: %s 💜", target.DisplayName, url))
}

func (t *CommandServiceImpl) handleQuote(c CommandContext) {
	if len(c.Args) == 0 {
		id, text, ok := t.quotes.Random()
		if !ok {
			c.Reply("Es gibt noch keine Zitate.")
			return
		}
		c.Reply(fmt.Sprintf("Zitat #%d: %s", id, text))
		return
	}

	switch strings.ToLower(c.Args[0]) {
	case "add":
		if c.Permission < PermModerator {
			return
		}
		if len(c.Args) < 2 {
			c.Reply("Nutzung: !quote add <text>")
			return
		}
		id, err := t.quotes.Add(strings.Join(c.Args[1:], " "))
		if err != nil {
			c.Reply("Das Zitat konnte nicht gespeichert werden.")
			return
		}
		c.Reply(fmt.Sprintf("Zitat #%d gespeichert.", id))
	default:
		id, err := strconv.Atoi(c.Args[0])
		if err != nil {
			c.Reply("Nutzung: !quote [ add <text> | <nummer> ]")
			return
		}
		if text, ok := t.quotes.Get(id); ok {
			c.Reply(fmt.Sprintf("Zitat #%d: %s", id, text))
		} else {
			c.Reply(fmt.Sprintf("Zitat #%d gibt es nicht.", id))
		}
	}
}

// handleHype löst ein Hype-Event aus, bei dem alle Katzen im Overlay jubeln.
func (t *CommandServiceImpl) handleHype(c CommandContext) {
	t.bus.Publish(events.NewHype(c.Message.Sender.DisplayName))
	c.Reply(fmt.Sprintf("%s startet einen HYPE! ✨ Alle jubeln mit!", c.Message.Sender.DisplayName))
}

// handleFollowage nennt, wie lange der Nutzer (oder ein genannter Nutzer) folgt.
func (t *CommandServiceImpl) handleFollowage(c CommandContext) {
	if !t.api.HasBroadcaster() {
		c.Reply("!followage braucht den Broadcaster-Zugang (siehe docs/autorisation/aut.md).")
		return
	}
	ctx, cancel := t.helixCtx()
	defer cancel()

	userID := strconv.FormatInt(c.Message.Sender.ID, 10)
	display := c.Message.Sender.DisplayName
	login := c.Message.Sender.Username
	if len(c.Args) > 0 {
		u, err := t.api.User(ctx, c.Args[0])
		if err != nil {
			c.Reply(fmt.Sprintf("Den Nutzer „%s“ gibt es nicht.", strings.TrimPrefix(c.Args[0], "@")))
			return
		}
		userID, display, login = u.ID, u.DisplayName, u.Login
	}
	if strings.EqualFold(login, t.config.Twitch.Channel) {
		c.Reply(fmt.Sprintf("%s ist der Kanalinhaber – folgen geht da schlecht 😄", display))
		return
	}

	id, err := t.broadcasterID(ctx)
	if err != nil {
		return
	}
	since, ok, err := t.api.FollowedSince(ctx, id, userID)
	if err != nil {
		c.Reply(helixFailure("Die Follow-Dauer konnte nicht abgefragt werden", err))
		return
	}
	if !ok {
		c.Reply(fmt.Sprintf("%s folgt %s noch nicht.", display, t.config.Twitch.Channel))
		return
	}
	c.Reply(fmt.Sprintf("%s folgt %s seit %s. 💜", display, t.config.Twitch.Channel, formatSince(since, time.Now())))
}

// handleClip erstellt einen Clip der letzten Sekunden des Streams.
func (t *CommandServiceImpl) handleClip(c CommandContext) {
	if !t.api.HasBroadcaster() {
		c.Reply("!clip braucht den Broadcaster-Zugang (siehe docs/autorisation/aut.md).")
		return
	}
	ctx, cancel := t.helixCtx()
	defer cancel()
	id, err := t.broadcasterID(ctx)
	if err != nil {
		return
	}
	clipID, err := t.api.CreateClip(ctx, id)
	if err != nil {
		var se *HelixStatusError
		if errors.As(err, &se) && se.Status == http.StatusNotFound {
			c.Reply("Clips gehen nur, während der Stream live ist.")
			return
		}
		c.Reply(helixFailure("Der Clip konnte nicht erstellt werden", err))
		return
	}
	c.Reply("Clip erstellt: https://clips.twitch.tv/" + clipID + " (kann ein paar Sekunden dauern, bis er abspielbar ist)")
}

func (t *CommandServiceImpl) handleDice(c CommandContext) {
	sides := 6
	if len(c.Args) > 0 {
		n, err := strconv.Atoi(c.Args[0])
		if err != nil || n < 2 || n > 1000 {
			c.Reply("Nutzung: !würfel [seiten zwischen 2 und 1000]")
			return
		}
		sides = n
	}
	c.Reply(fmt.Sprintf("🎲 %s würfelt eine %d (W%d).", c.Message.Sender.DisplayName, rand.IntN(sides)+1, sides))
}

func (t *CommandServiceImpl) handleCoin(c CommandContext) {
	side := "Zahl"
	if rand.IntN(2) == 0 {
		side = "Kopf"
	}
	c.Reply(fmt.Sprintf("🪙 %s wirft eine Münze: %s!", c.Message.Sender.DisplayName, side))
}

// handleCommandsList nennt nur Befehle, die der Fragende auch nutzen darf.
func (t *CommandServiceImpl) handleCommandsList(c CommandContext) {
	names := map[string]struct{}{}
	for _, cmd := range t.commands {
		if c.Permission >= cmd.MinPermission {
			names["!"+cmd.Name] = struct{}{} // nur Hauptnamen, keine Aliase
		}
	}
	for _, n := range t.customCommands.Names() {
		if custom, ok := t.customCommands.Lookup(n); ok && c.Permission >= levelPermission(custom.Level) {
			names["!"+n] = struct{}{}
		}
	}
	list := make([]string, 0, len(names))
	for n := range names {
		list = append(list, n)
	}
	sort.Strings(list)
	c.Reply("Befehle: " + strings.Join(list, " "))
}

// handlePermit erlaubt einem Nutzer befristet Links (nur mit aktiver Moderation).
func (t *CommandServiceImpl) handlePermit(c CommandContext) {
	if len(c.Args) == 0 {
		c.Reply("Nutzung: !permit <name>")
		return
	}
	if t.permitter == nil {
		c.Reply("Die Moderation ist nicht aktiv – Links werden ohnehin nicht gefiltert.")
		return
	}
	user := strings.ToLower(strings.TrimPrefix(c.Args[0], "@"))
	t.permitter.Permit(user, permitDuration(t.config))
	c.Reply(fmt.Sprintf("@%s darf in den nächsten %d Sekunden einen Link posten.", user, int(permitDuration(t.config).Seconds())))
}

// handleTestAlert löst einen künstlichen Alert aus, z. B. "!testalert cheer Anna 500".
func (t *CommandServiceImpl) handleTestAlert(c CommandContext) {
	usage := "Nutzung: !testalert <follow|sub|resub|giftsub|cheer|raid|redeem> [name] [menge]"
	if len(c.Args) == 0 {
		c.Reply(usage)
		return
	}
	typ := events.AlertType(strings.ToLower(c.Args[0]))
	if !events.ValidAlertType(typ) {
		c.Reply(usage)
		return
	}
	a := events.Alert{Type: typ, User: "TestUser", Amount: 1, Test: true}
	if len(c.Args) > 1 {
		a.User = strings.TrimPrefix(c.Args[1], "@")
	}
	if len(c.Args) > 2 {
		if n, err := strconv.Atoi(c.Args[2]); err == nil && n > 0 {
			a.Amount = n
		}
	}
	switch typ {
	case events.AlertSub, events.AlertResub, events.AlertGiftSub:
		a.Tier = "1"
	case events.AlertRedeem:
		a.Reward = "Test-Belohnung"
	}
	t.bus.Publish(events.NewAlert(a))
}

// overlayLabels sind die Anzeigenamen der schaltbaren Overlays (Reihenfolge = Listenreihenfolge).
var overlayLabels = []struct{ key, label string }{
	{"deaths", "Tode"}, {"stats", "Stats"}, {"follower", "Follower"}, {"goal", "Ziel"},
	{"alerts", "Alerts"}, {"events", "Ticker"}, {"chat", "Chat"}, {"critters", "Katzen"},
}

// overlayAliases ordnen Eingaben (deutsch wie englisch) dem Overlay-Namen zu.
var overlayAliases = map[string]string{
	"tode": "deaths", "deaths": "deaths", "death": "deaths",
	"stats": "stats", "status": "stats", "live": "stats",
	"follower": "follower",
	"ziel":     "goal", "goal": "goal", "followerziel": "goal",
	"alerts": "alerts", "alert": "alerts",
	"ticker": "events", "events": "events", "ereignisse": "events",
	"chat":   "chat",
	"katzen": "critters", "critters": "critters", "cats": "critters",
}

// parseOnOff liest "an"/"aus" & Co. ok=false bei anderen Eingaben.
func parseOnOff(s string) (on, ok bool) {
	switch strings.ToLower(s) {
	case "an", "ein", "on", "1", "true", "show", "zeigen":
		return true, true
	case "aus", "off", "0", "false", "hide", "verstecken":
		return false, true
	}
	return false, false
}

// handleOverlay blendet Overlays ein oder aus: "!overlay" listet den Zustand,
// "!overlay tode aus" schaltet, "!overlay tode" wechselt, "!overlay alle aus" betrifft alle.
func (t *CommandServiceImpl) handleOverlay(c CommandContext) {
	if t.overlays == nil {
		return
	}
	if len(c.Args) == 0 {
		parts := make([]string, 0, len(overlayLabels))
		for _, o := range overlayLabels {
			mark := "✓"
			if !t.overlays.Visible(o.key) {
				mark = "✗"
			}
			parts = append(parts, o.label+" "+mark)
		}
		c.Reply("Overlays: " + strings.Join(parts, " · ") + " – ändern mit !overlay <name> an|aus")
		return
	}

	name := strings.ToLower(c.Args[0])
	var targets []string
	if name == "alle" || name == "all" {
		for _, o := range overlayLabels {
			targets = append(targets, o.key)
		}
	} else if key, ok := overlayAliases[name]; ok {
		targets = []string{key}
	} else {
		c.Reply("Das Overlay „" + c.Args[0] + "“ kenne ich nicht. Möglich: tode, stats, follower, ziel, alerts, ticker, chat, katzen, alle.")
		return
	}

	var want *bool
	if len(c.Args) > 1 {
		on, ok := parseOnOff(c.Args[1])
		if !ok {
			c.Reply("Nutzung: !overlay <name> [an|aus]")
			return
		}
		want = &on
	}

	for _, key := range targets {
		visible := !t.overlays.Visible(key) // ohne Angabe: umschalten
		if want != nil {
			visible = *want
		}
		if err := t.overlays.SetVisible(key, visible); err != nil {
			c.Reply("Der Zustand konnte nicht gespeichert werden.")
			return
		}
		t.bus.Publish(events.NewOverlayVisibility(key, visible))
	}

	label := func(key string) string {
		for _, o := range overlayLabels {
			if o.key == key {
				return o.label
			}
		}
		return key
	}
	if len(targets) > 1 {
		state := "aus"
		if want != nil && *want {
			state = "an"
		}
		c.Reply("Alle Overlays sind jetzt " + state + ".")
		return
	}
	state := "aus"
	if t.overlays.Visible(targets[0]) {
		state = "an"
	}
	c.Reply(fmt.Sprintf("Overlay %s ist jetzt %s.", label(targets[0]), state))
}

// customOptions sind die per Flag setzbaren Optionen von !addcom/!editcom.
type customOptions struct {
	cooldown    *int
	level       *string
	name        string
	response    string
	parseErrMsg string
}

// parseCustomArgs liest "[-cd=30] [-level=mod] <name> <antwort …>".
func parseCustomArgs(args []string) customOptions {
	var o customOptions
	i := 0
	for ; i < len(args) && strings.HasPrefix(args[i], "-"); i++ {
		key, val, _ := strings.Cut(strings.TrimPrefix(args[i], "-"), "=")
		switch strings.ToLower(key) {
		case "cd", "cooldown":
			n, err := strconv.Atoi(val)
			if err != nil || n < 0 || n > 3600 {
				o.parseErrMsg = "Der Cooldown (-cd=<sekunden>) muss zwischen 0 und 3600 liegen."
				return o
			}
			o.cooldown = &n
		case "level", "ul":
			switch strings.ToLower(val) {
			case "", "all", "alle":
				v := ""
				o.level = &v
			case "sub", "vip", "mod":
				v := strings.ToLower(val)
				o.level = &v
			default:
				o.parseErrMsg = "Die Stufe (-level=…) muss all, sub, vip oder mod sein."
				return o
			}
		default:
			o.parseErrMsg = fmt.Sprintf("Unbekannte Option „-%s“. Möglich: -cd=<sekunden>, -level=<all|sub|vip|mod>.", key)
			return o
		}
	}
	rest := args[i:]
	if len(rest) >= 1 {
		o.name = strings.ToLower(strings.TrimPrefix(rest[0], "!"))
	}
	if len(rest) >= 2 {
		o.response = strings.Join(rest[1:], " ")
	}
	return o
}

const addcomUsage = "Nutzung: !addcom [-cd=<sekunden>] [-level=<all|sub|vip|mod>] <name> <antwort>"

func (t *CommandServiceImpl) handleAddCom(c CommandContext) {
	o := parseCustomArgs(c.Args)
	if o.parseErrMsg != "" {
		c.Reply(o.parseErrMsg)
		return
	}
	if o.name == "" || o.response == "" {
		c.Reply(addcomUsage)
		return
	}
	if _, exists := t.commands[o.name]; exists {
		c.Reply(fmt.Sprintf("!%s ist ein eingebauter Befehl und kann nicht überschrieben werden.", o.name))
		return
	}
	if _, exists := t.customCommands.Lookup(o.name); exists {
		c.Reply(fmt.Sprintf("!%s gibt es schon – mit !editcom änderst du ihn.", o.name))
		return
	}
	cmd := store.CustomCommand{Response: o.response}
	if o.cooldown != nil {
		cmd.Cooldown = *o.cooldown
	}
	if o.level != nil {
		cmd.Level = *o.level
	}
	if err := t.customCommands.Put(o.name, cmd); err != nil {
		c.Reply("Der Befehl konnte nicht gespeichert werden.")
		return
	}
	c.Reply(fmt.Sprintf("Befehl !%s hinzugefügt.", o.name))
}

func (t *CommandServiceImpl) handleEditCom(c CommandContext) {
	o := parseCustomArgs(c.Args)
	if o.parseErrMsg != "" {
		c.Reply(o.parseErrMsg)
		return
	}
	if o.name == "" || (o.response == "" && o.cooldown == nil && o.level == nil) {
		c.Reply("Nutzung: !editcom [-cd=<sekunden>] [-level=<all|sub|vip|mod>] <name> [neue antwort]")
		return
	}
	cmd, exists := t.customCommands.Lookup(o.name)
	if !exists {
		c.Reply(fmt.Sprintf("!%s gibt es nicht – mit !addcom legst du ihn an.", o.name))
		return
	}
	if o.response != "" {
		cmd.Response = o.response
	}
	if o.cooldown != nil {
		cmd.Cooldown = *o.cooldown
	}
	if o.level != nil {
		cmd.Level = *o.level
	}
	if err := t.customCommands.Put(o.name, cmd); err != nil {
		c.Reply("Der Befehl konnte nicht gespeichert werden.")
		return
	}
	c.Reply(fmt.Sprintf("Befehl !%s aktualisiert.", o.name))
}

func (t *CommandServiceImpl) handleDelCom(c CommandContext) {
	if len(c.Args) < 1 {
		c.Reply("Nutzung: !delcom <name>")
		return
	}
	name := strings.ToLower(strings.TrimPrefix(c.Args[0], "!"))
	existed, err := t.customCommands.Delete(name)
	if err != nil {
		c.Reply("Der Befehl konnte nicht gelöscht werden.")
		return
	}
	if !existed {
		c.Reply(fmt.Sprintf("!%s gibt es nicht.", name))
		return
	}
	c.Reply(fmt.Sprintf("Befehl !%s gelöscht.", name))
}

// varResolver löst $Variablen in Custom-Command-Antworten auf.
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
		case "deaths":
			return strconv.Itoa(t.counters.Get(counterDeaths)), true
		default:
			return "", false
		}
	}
}
