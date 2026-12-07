package store

import (
	"bytes"
	"encoding/json"
	"os"
	"sort"
	"strings"
	"sync"
)

// CustomCommand ist ein benutzerdefinierter Textbefehl samt Optionen.
type CustomCommand struct {
	Response string `json:"response"`
	// Cooldown in Sekunden; 0 = Standard des Bots.
	Cooldown int `json:"cooldown,omitempty"`
	// Level schränkt die Nutzung ein: "" (alle), "sub", "vip" oder "mod".
	Level string `json:"level,omitempty"`
}

// CommandStore persistiert Textbefehle (Name -> Antwortvorlage + Optionen).
// Namen werden ohne Beachtung der Groß-/Kleinschreibung verglichen.
type CommandStore interface {
	// Get liefert nur den Antworttext (kompatible Kurzform von Lookup).
	Get(name string) (string, bool)
	// Set ändert den Antworttext und behält vorhandene Optionen.
	Set(name, response string) error
	Lookup(name string) (CustomCommand, bool)
	Put(name string, cmd CustomCommand) error
	Delete(name string) (existed bool, err error)
	Names() []string
}

type jsonCommandStore struct {
	mu       sync.Mutex
	path     string
	commands map[string]CustomCommand
}

func NewJSONCommandStore(path string) (CommandStore, error) {
	if err := ensureDir(path); err != nil {
		return nil, err
	}
	s := &jsonCommandStore{path: path, commands: map[string]CustomCommand{}}
	if err := s.load(); err != nil {
		return nil, err
	}
	return s, nil
}

// load liest beide Formate: das alte (Name -> Antworttext) und das neue
// (Name -> Objekt mit Optionen). Beim nächsten Schreiben wird auf das neue migriert.
func (s *jsonCommandStore) load() error {
	data, err := os.ReadFile(s.path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	if len(bytes.TrimSpace(data)) == 0 {
		return nil
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	for name, v := range raw {
		var legacy string
		if json.Unmarshal(v, &legacy) == nil {
			s.commands[name] = CustomCommand{Response: legacy}
			continue
		}
		var cmd CustomCommand
		if err := json.Unmarshal(v, &cmd); err != nil {
			return err
		}
		s.commands[name] = cmd
	}
	return nil
}

func (s *jsonCommandStore) Get(name string) (string, bool) {
	c, ok := s.Lookup(name)
	return c.Response, ok
}

func (s *jsonCommandStore) Lookup(name string) (CustomCommand, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, ok := s.commands[strings.ToLower(name)]
	return c, ok
}

func (s *jsonCommandStore) Set(name, response string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	key := strings.ToLower(name)
	c := s.commands[key]
	c.Response = response
	s.commands[key] = c
	return writeJSONAtomic(s.path, s.commands)
}

func (s *jsonCommandStore) Put(name string, cmd CustomCommand) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.commands[strings.ToLower(name)] = cmd
	return writeJSONAtomic(s.path, s.commands)
}

func (s *jsonCommandStore) Delete(name string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	key := strings.ToLower(name)
	if _, ok := s.commands[key]; !ok {
		return false, nil
	}
	delete(s.commands, key)
	return true, writeJSONAtomic(s.path, s.commands)
}

func (s *jsonCommandStore) Names() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]string, 0, len(s.commands))
	for k := range s.commands {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
