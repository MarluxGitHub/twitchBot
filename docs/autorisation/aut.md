# Autorisierung

Der Bot nutzt **zwei Twitch-Identitäten**. Beide werden einmalig per Authorization-Code
eingerichtet; danach hält der Bot die Tokens selbst aktuell (Refresh vor Ablauf).

| Identität | Wofür | Config-Feld | Token-Datei |
|---|---|---|---|
| **Bot-Account** | Chat lesen/schreiben | `twitch.authorizationCode` | `oAuthConf.json` |
| **Kanalinhaber** (optional) | EventSub-Alerts, `!title`/`!game`, `!so`, `!clip`, `!followage` | `twitch.broadcasterAuthorizationCode` | `oAuthConf.broadcaster.json` |

Ohne den Broadcaster-Zugang läuft der Bot weiter (Chat, Befehle, Overlays) – nur die
Alerts und die Broadcaster-Befehle sind dann aus. Beim Start loggt der Bot in diesem
Fall die passende Autorisierungs-URL.

## 1. Bot-Account

Im Browser **mit dem Bot-Account** eingeloggt öffnen (`CLIENT_ID` ersetzen):

```
https://id.twitch.tv/oauth2/authorize
?response_type=code
&client_id=CLIENT_ID
&redirect_uri=http://localhost
&scope=chat:read+chat:edit+channel:bot+moderator:read:followers
```

Nach dem Bestätigen leitet Twitch auf `http://localhost/?code=XXXX&…` weiter (die Seite
lädt nicht – das ist normal). Den Wert von `code` in `config/config.json` unter
`twitch.authorizationCode` eintragen.

`moderator:read:followers` ist für das Follower-Overlay nötig; der Bot-Account muss
außerdem **Moderator** im Kanal sein. Ohne beides funktionieren Uptime/Zuschauer weiter.

### Zusätzlich für die automatische Moderation (optional)

Soll der Bot Nachrichten löschen (`moderation.enabled`), muss er **Moderator** sein und
der Bot-Code braucht zusätzlich die Scopes `moderator:manage:chat_messages` (Löschen)
und für Timeouts `moderator:manage:banned_users`. Die Scope-Liste der URL oben also um
`+moderator:manage:chat_messages+moderator:manage:banned_users` erweitern. VIPs,
Moderatoren und der Broadcaster sind von den Filtern ausgenommen.

## 2. Kanalinhaber (für Alerts und Broadcaster-Befehle)

Im Browser **mit dem Kanal-Account** eingeloggt öffnen:

```
https://id.twitch.tv/oauth2/authorize
?response_type=code
&client_id=CLIENT_ID
&redirect_uri=http://localhost
&scope=moderator:read:followers+channel:read:subscriptions+bits:read+channel:read:redemptions+channel:manage:broadcast+moderator:manage:shoutouts+clips:edit
```

Den `code` als `twitch.broadcasterAuthorizationCode` eintragen. Der Bot prüft beim
Start, dass das Token wirklich zum konfigurierten Kanal gehört.

| Scope | Schaltet frei |
|---|---|
| `moderator:read:followers` | Follow-Alerts, `!followage` |
| `channel:read:subscriptions` | Sub-, Resub- und Gift-Sub-Alerts |
| `bits:read` | Cheer-Alerts |
| `channel:read:redemptions` | Kanalpunkte-Alerts |
| `channel:manage:broadcast` | `!title`, `!game` setzen |
| `moderator:manage:shoutouts` | offizieller Shoutout bei `!so` |
| `clips:edit` | `!clip` |

Fehlt ein Scope, überspringt der Bot nur das betroffene Feature und loggt eine Warnung.

## Neu autorisieren

Scopes sind beim Erzeugen des Codes festgelegt. Nach Änderungen die jeweilige
Token-Datei löschen, einen neuen Code eintragen und den Bot neu starten.

## Hinweise

- Ein Authorization-Code ist **einmalig** und nur kurz gültig. Ist die Token-Datei
  einmal geschrieben, wird der Code ignoriert.
- Token-Dateien und `config.json` enthalten Zugangsdaten und sind per `.gitignore`
  ausgeschlossen. Nicht teilen oder committen.
