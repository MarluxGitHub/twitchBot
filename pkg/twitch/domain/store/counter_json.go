package store

import (
	"encoding/json"
	"os"
	"sync"
)

type jsonCounterStore struct {
	mu       sync.Mutex
	path     string
	counters map[string]int
}

// NewJSONCounterStore loads counters from path (creating parent dirs as needed)
// and returns a CounterStore that persists every mutation back to that file.
func NewJSONCounterStore(path string) (CounterStore, error) {
	if err := ensureDir(path); err != nil {
		return nil, err
	}
	s := &jsonCounterStore{path: path, counters: map[string]int{}}
	if err := s.load(); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *jsonCounterStore) load() error {
	data, err := os.ReadFile(s.path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil // first run: start empty
		}
		return err
	}
	if len(data) == 0 {
		return nil
	}
	return json.Unmarshal(data, &s.counters)
}

// flush writes the in-memory counters to disk atomically. Caller holds s.mu.
func (s *jsonCounterStore) flush() error {
	return writeJSONAtomic(s.path, s.counters)
}

func (s *jsonCounterStore) Get(name string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.counters[name]
}

func (s *jsonCounterStore) Set(name string, value int) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.counters[name] = value
	return value, s.flush()
}

func (s *jsonCounterStore) Add(name string, delta int) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.counters[name] += delta
	return s.counters[name], s.flush()
}

func (s *jsonCounterStore) Snapshot() map[string]int {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make(map[string]int, len(s.counters))
	for k, v := range s.counters {
		out[k] = v
	}
	return out
}
