package web

import (
	"encoding/json"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"

	"marluxGitHub/twitchbot/pkg/twitch/domain/events"
	"marluxGitHub/twitchbot/pkg/twitch/domain/store"
)

// commandNamePattern erlaubt Buchstaben (inkl. Umlaute), Ziffern und "_".
var commandNamePattern = regexp.MustCompile(`^[\p{L}0-9_]{1,30}$`)

// counterNamePattern begrenzt Zählernamen.
var counterNamePattern = regexp.MustCompile(`^[a-z0-9_-]{1,30}$`)

// isLocalHost meldet, ob ein Host-Header (mit oder ohne Port) auf diesen Rechner
// zeigt. Das verhindert DNS-Rebinding: Eine fremde Domain, die plötzlich auf
// 127.0.0.1 aufgelöst wird, schickt ihren eigenen Host-Header mit und scheitert hier.
func isLocalHost(hostport string) bool {
	host := hostport
	if h, _, err := net.SplitHostPort(hostport); err == nil {
		host = h
	}
	host = strings.Trim(host, "[]")
	return host == "localhost" || host == "127.0.0.1" || host == "::1"
}

// guard schützt schreibende Endpunkte:
//   - Host muss lokal sein (DNS-Rebinding),
//   - ein Origin-Header (Browser) muss ebenfalls lokal sein,
//   - POST/PUT brauchen Content-Type application/json – ein Formular-POST von einer
//     fremden Seite kann das nicht senden, und JSON-Requests lösen einen Preflight aus,
//     den wir nicht freigeben.
func guard(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !isLocalHost(r.Host) {
			http.Error(w, "nur lokal erreichbar", http.StatusForbidden)
			return
		}
		if origin := r.Header.Get("Origin"); origin != "" {
			if u, err := url.Parse(origin); err != nil || !isLocalHost(u.Host) {
				http.Error(w, "Origin nicht erlaubt", http.StatusForbidden)
				return
			}
		}
		if r.Method == http.MethodPost || r.Method == http.MethodPut {
			if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
				http.Error(w, "Content-Type muss application/json sein", http.StatusUnsupportedMediaType)
				return
			}
		}
		next(w, r)
	}
}

func (s *server) registerAPI(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/test-alert", guard(s.handleTestAlert))
	mux.HandleFunc("POST /api/hype", guard(s.handleHype))
	mux.HandleFunc("POST /api/counters/{name}", guard(s.handleCounter))
	if s.overlays != nil {
		mux.HandleFunc("POST /api/overlays/{name}", guard(s.handleOverlayVisibility))
	}
	if s.commands != nil {
		mux.HandleFunc("GET /api/commands", s.handleListCommands)
		mux.HandleFunc("PUT /api/commands/{name}", guard(s.handlePutCommand))
		mux.HandleFunc("DELETE /api/commands/{name}", guard(s.handleDeleteCommand))
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func readJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(v); err != nil {
		http.Error(w, "ungültiges JSON", http.StatusBadRequest)
		return false
	}
	return true
}

// handleTestAlert löst einen künstlichen Alert aus, um Overlays ohne echtes Ereignis zu testen.
func (s *server) handleTestAlert(w http.ResponseWriter, r *http.Request) {
	var a events.Alert
	if !readJSON(w, r, &a) {
		return
	}
	if !events.ValidAlertType(a.Type) {
		http.Error(w, "unbekannter Alert-Typ", http.StatusBadRequest)
		return
	}
	if strings.TrimSpace(a.User) == "" {
		a.User = "TestUser"
	}
	a.Test = true
	s.bus.Publish(events.NewAlert(a))
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) handleHype(w http.ResponseWriter, r *http.Request) {
	s.bus.Publish(events.NewHype("Dashboard"))
	w.WriteHeader(http.StatusNoContent)
}

// handleCounter ändert einen Zähler: {"action":"add"|"set"|"reset","value":n}.
func (s *server) handleCounter(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if !counterNamePattern.MatchString(name) {
		http.Error(w, "ungültiger Zählername", http.StatusBadRequest)
		return
	}
	var body struct {
		Action string `json:"action"`
		Value  int    `json:"value"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	var (
		value int
		err   error
	)
	switch body.Action {
	case "add":
		value, err = s.counters.Add(name, body.Value)
	case "set":
		value, err = s.counters.Set(name, body.Value)
	case "reset":
		value, err = s.counters.Set(name, 0)
	default:
		http.Error(w, "action muss add, set oder reset sein", http.StatusBadRequest)
		return
	}
	if err != nil {
		http.Error(w, "Speichern fehlgeschlagen", http.StatusInternalServerError)
		return
	}
	s.bus.Publish(events.NewDeathCounterChanged(s.channel, name, value))
	writeJSON(w, http.StatusOK, map[string]int{name: value})
}

type commandDTO struct {
	Name     string `json:"name"`
	Response string `json:"response"`
	Cooldown int    `json:"cooldown"`
	Level    string `json:"level"`
}

func (s *server) handleListCommands(w http.ResponseWriter, r *http.Request) {
	out := []commandDTO{}
	for _, name := range s.commands.Names() {
		if c, ok := s.commands.Lookup(name); ok {
			out = append(out, commandDTO{Name: name, Response: c.Response, Cooldown: c.Cooldown, Level: c.Level})
		}
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *server) handlePutCommand(w http.ResponseWriter, r *http.Request) {
	name := strings.ToLower(r.PathValue("name"))
	if !commandNamePattern.MatchString(name) {
		http.Error(w, "Befehlsname: 1–30 Buchstaben, Ziffern oder _", http.StatusBadRequest)
		return
	}
	if s.isBuiltin != nil && s.isBuiltin(name) {
		http.Error(w, "eingebaute Befehle können nicht überschrieben werden", http.StatusConflict)
		return
	}
	var body store.CustomCommand
	if !readJSON(w, r, &body) {
		return
	}
	body.Response = strings.TrimSpace(body.Response)
	if body.Response == "" || len([]rune(body.Response)) > 400 {
		http.Error(w, "Antwort: 1–400 Zeichen", http.StatusBadRequest)
		return
	}
	if body.Cooldown < 0 || body.Cooldown > 3600 {
		http.Error(w, "Cooldown: 0–3600 Sekunden", http.StatusBadRequest)
		return
	}
	switch body.Level {
	case "", "sub", "vip", "mod":
	default:
		http.Error(w, "Level: leer, sub, vip oder mod", http.StatusBadRequest)
		return
	}
	if err := s.commands.Put(name, body); err != nil {
		http.Error(w, "Speichern fehlgeschlagen", http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, commandDTO{Name: name, Response: body.Response, Cooldown: body.Cooldown, Level: body.Level})
}

func (s *server) handleDeleteCommand(w http.ResponseWriter, r *http.Request) {
	existed, err := s.commands.Delete(strings.ToLower(r.PathValue("name")))
	if err != nil {
		http.Error(w, "Löschen fehlgeschlagen", http.StatusInternalServerError)
		return
	}
	if !existed {
		http.NotFound(w, r)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// handleOverlayVisibility blendet ein Overlay ein oder aus: {"visible": true|false}.
func (s *server) handleOverlayVisibility(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if !store.IsKnownOverlay(name) {
		http.Error(w, "unbekanntes Overlay", http.StatusNotFound)
		return
	}
	var body struct {
		Visible *bool `json:"visible"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	if body.Visible == nil {
		http.Error(w, "visible fehlt", http.StatusBadRequest)
		return
	}
	if err := s.overlays.SetVisible(name, *body.Visible); err != nil {
		http.Error(w, "Speichern fehlgeschlagen", http.StatusInternalServerError)
		return
	}
	s.bus.Publish(events.NewOverlayVisibility(name, *body.Visible))
	w.WriteHeader(http.StatusNoContent)
}
