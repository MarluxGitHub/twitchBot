package store

import (
	"encoding/json"
	"os"
	"path/filepath"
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
	if dir := filepath.Dir(path); dir != "" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, err
		}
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

// flush writes the in-memory counters to disk atomically (temp file + rename so
// a crash mid-write cannot corrupt the file). The caller must hold s.mu.
func (s *jsonCounterStore) flush() error {
	data, err := json.MarshalIndent(s.counters, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(s.path), ".counters-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName) // no-op once the rename below succeeds
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, s.path)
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
