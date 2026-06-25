package store

import (
	"encoding/json"
	"os"
	"sort"
	"strings"
	"sync"
)

// CommandStore persists custom text commands as name -> response template.
// Names are matched case-insensitively.
type CommandStore interface {
	Get(name string) (string, bool)
	Set(name, response string) error
	Delete(name string) (existed bool, err error)
	Names() []string
}

type jsonCommandStore struct {
	mu       sync.Mutex
	path     string
	commands map[string]string
}

func NewJSONCommandStore(path string) (CommandStore, error) {
	if err := ensureDir(path); err != nil {
		return nil, err
	}
	s := &jsonCommandStore{path: path, commands: map[string]string{}}
	if err := s.load(); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *jsonCommandStore) load() error {
	data, err := os.ReadFile(s.path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	if len(data) == 0 {
		return nil
	}
	return json.Unmarshal(data, &s.commands)
}

func (s *jsonCommandStore) Get(name string) (string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, ok := s.commands[strings.ToLower(name)]
	return r, ok
}

func (s *jsonCommandStore) Set(name, response string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.commands[strings.ToLower(name)] = response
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
