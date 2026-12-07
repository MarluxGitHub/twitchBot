# TwitchBot

Ein Twitch-Chatbot **und** Overlay-System für OBS, geschrieben in Go mit einem
React-Frontend. Der Bot antwortet auf `!`-Befehle, reagiert auf Zuschauer-Ereignisse
(Follow, Sub, Cheer, Raid, Kanalpunkte) und steuert Browser-Overlays für OBS – alles
in einem einzigen Programm.

## Was kann er?

**Chat-Befehle** (alle auf Deutsch, mit deutschen Aliasen)

| Befehl | Wer | Was |
|---|---|---|
| `!commands` | alle | zeigt die Befehle, die man selbst nutzen darf |
| `!deaths` | alle; Mods: `+` `-` `reset` `<zahl>` | Todeszähler (live im Overlay) |
| `!uptime` | alle | wie lange der Stream läuft |
| `!title` / `!game` | alle; Mods mit Text: setzen* | Titel bzw. Spiel anzeigen, auch offline |
| `!quote` | alle; Mods: `add <text>` | Zitatsammlung |
| `!followage [name]` | alle | seit wann jemand folgt* |
| `!clip` | alle | erstellt einen Clip* |
| `!würfel [n]`, `!münze` | alle | kleine Zufalls-Befehle |
| `!hype` | alle | alle Katzen im Overlay jubeln |
| `!lurk` | alle | Lurk-Nachricht |
| `!so <name>` | Mods | Shoutout (offiziell*, plus Chat-Text mit zuletzt gespieltem Spiel) |
| `!addcom` `!editcom` `!delcom` | Mods | eigene Textbefehle verwalten |
| `!permit <name>` | Mods | erlaubt befristet Links (bei aktiver Moderation) |
| `!testalert <typ> [name] [menge]` | Mods | löst einen Test-Alert aus |

\* braucht den Broadcaster-Zugang, siehe [Autorisierung](docs/autorisation/aut.md).

Eigene Befehle unterstützen `$user`, `$touser`, `$args`, `$channel`, `$uptime`, `$deaths`
und Optionen: `!addcom -cd=30 -level=sub socials Folgt mir auf Insta, $user!`
(`-cd` = Cooldown in Sekunden, `-level` = `all`, `sub`, `vip` oder `mod`).

**Overlays** (OBS-Browserquellen, transparenter Hintergrund)

| Pfad | Inhalt |
|---|---|
| `/overlay/alerts` | Follow-, Sub-, Cheer-, Raid- und Kanalpunkte-Alerts mit Queue, Konfetti und Klang |
| `/overlay/chat` | Chat mit Emotes und Rollen-Akzenten |
| `/overlay/critters` | eine Katze pro Chatter, läuft am unteren Rand, Sprechblase mit der letzten Nachricht |
| `/overlay/deaths` | Todeszähler mit Ziffernwalze |
| `/overlay/stats` | Live-Status, Uptime, Zuschauer |
| `/overlay/follower` | neuester Follower |
| `/overlay/goal` | Follower-Ziel als Fortschrittsbalken |
| `/overlay/events` | Event-Ticker mit den letzten Ereignissen |

Jedes Overlay lässt sich per URL-Parameter anpassen: `theme=dark|light|neon|minimal`,
`accent=%23ff3d81`, `scale=1.5` und overlay-spezifische Parameter. Mit `demo=1` zeigt es
Fake-Daten – praktisch, um es in OBS zu positionieren, ohne live zu sein.
Die Übersichtsseite (`/`) listet alle Overlays mit Vorschau-Links.

**Dashboard** (`/dashboard`): Todeszähler steuern, Test-Alerts und Hype auslösen,
Befehle verwalten und fertige OBS-URLs mit Live-Vorschau erzeugen.

**Automatische Moderation** (optional, standardmäßig aus): Link-Filter mit `!permit`,
Caps-Filter, Wortliste, optional Timeouts.

## Schnellstart

Voraussetzungen: Go 1.24+, Node 20+.

```sh
# 1. Konfiguration anlegen
cp config/config.json.dist config/config.json   # Werte eintragen

# 2. Zugang einrichten (einmalig) – siehe docs/autorisation/aut.md

# 3. Frontend bauen und Bot als einzelne Datei starten
npm --prefix web ci
npm --prefix web run build
go run -tags embed ./cmd/bot
```

Danach laufen Overlays und Dashboard unter **`http://127.0.0.1:8080`**
(Port per `server.port` änderbar).

> **Tipp:** In OBS lieber `127.0.0.1` statt `localhost` verwenden. `localhost` löst
> manchmal zuerst zu IPv6 (`::1`) auf, wo ein anderer Dienst – z. B. Docker/OrbStack –
> denselben Port belegen kann, während der Bot nur auf `127.0.0.1` lauscht. Das
> Dashboard erzeugt die URLs bereits entsprechend.

Einzelnes Binary bauen: `go build -tags embed -o twitchbot ./cmd/bot` (nach dem Frontend-Build).

### Overlay in OBS einrichten

1. Quelle hinzufügen → **Browser**.
2. URL aus dem Dashboard (Bereich „Overlay-URL für OBS“) einfügen, Größe wie empfohlen setzen.
3. Fertig – der Hintergrund ist transparent, der Rest passiert live.

## Konfiguration

`config/config.json` (Vorlage: [`config/config.json.dist`](config/config.json.dist)):

| Bereich | Wichtigste Felder |
|---|---|
| `twitch` | `username` (Bot-Account), `clientId`, `clientSecret`, `authorizationCode`, `broadcasterAuthorizationCode` (optional), `channel` |
| `server` | `port` (Standard 8080) |
| `timers` | `intervalSeconds`, `minChatMessages`, `onlyWhenLive`, `messages` – Timer posten nur live und nur bei Chat-Aktivität |
| `moderation` | `enabled`, `blockLinks`, `capsMinLength`, `capsMaxPercent`, `blockedWords`, `permitSeconds`, `timeoutSeconds`, `warn` |
| `log` | `level` (`debug`/`info`/`warn`/`error`), `json` |

Die Config wird beim Start geprüft; fehlende Pflichtfelder werden alle auf einmal gemeldet.
Mit `TWITCHBOT_CONFIG=/pfad/config.json` lässt sich ein anderer Pfad angeben.

`config/config.json`, `oAuthConf*.json` (Tokens) und `data/` (Zähler, Befehle, Zitate)
sind per `.gitignore` ausgeschlossen und enthalten Zugangsdaten bzw. Laufzeitdaten.

## Entwicklung

```sh
go vet ./... && go test -race ./...     # Backend
cd web && npm run dev                   # Frontend auf :5173, leitet /api und /ws an :8080 weiter
```

Im Dev-Modus die Overlays unter `http://localhost:5173/overlay/…?demo=1` öffnen – ohne
laufenden Bot und ohne Twitch-Zugang.

```
cmd/bot/                         Einstiegspunkt
pkg/twitch/application/          Zusammenbau und Lebenszyklus (Composition Root)
pkg/twitch/domain/events/        Event-Bus (Rückgrat zwischen Chat, EventSub und Overlays)
pkg/twitch/domain/service/       Befehle, IRC, EventSub, Stats, Timer, Moderation, OAuth
pkg/twitch/domain/store/         dateibasierte Persistenz (Zähler, Befehle, Zitate)
pkg/twitch/infrastructure/web/   HTTP/WebSocket-Server, Dashboard-API, eingebettetes Frontend
web/                             Vite/React-Frontend (Overlays und Dashboard)
```

Die CI (`.github/workflows/ci.yml`) führt `go vet`, die Tests mit Race-Detector und den
Frontend-Build samt Produktions-Binary aus.

## Sicherheit

- Der Server lauscht nur auf `127.0.0.1`.
- Schreibende API-Endpunkte prüfen Host- und Origin-Header (Schutz vor DNS-Rebinding und
  fremden Webseiten) und akzeptieren nur `application/json`.
- Tokens werden mit Rechten `0600` atomar gespeichert. Niemals `config.json` oder
  `oAuthConf*.json` teilen oder committen.

## Lizenz

MIT
