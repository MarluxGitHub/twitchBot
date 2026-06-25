package store

import (
	"encoding/json"
	"math/rand/v2"
	"os"
	"sync"
)

// QuoteStore persists chat quotes addressed by a 1-based id.
type QuoteStore interface {
	Add(text string) (id int, err error)
	Get(id int) (string, bool)
	Random() (id int, text string, ok bool)
	Count() int
}

type jsonQuoteStore struct {
	mu     sync.Mutex
	path   string
	quotes []string
}

func NewJSONQuoteStore(path string) (QuoteStore, error) {
	if err := ensureDir(path); err != nil {
		return nil, err
	}
	s := &jsonQuoteStore{path: path}
	if err := s.load(); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *jsonQuoteStore) load() error {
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
	return json.Unmarshal(data, &s.quotes)
}

func (s *jsonQuoteStore) Add(text string) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.quotes = append(s.quotes, text)
	if err := writeJSONAtomic(s.path, s.quotes); err != nil {
		s.quotes = s.quotes[:len(s.quotes)-1] // roll back on write failure
		return 0, err
	}
	return len(s.quotes), nil
}

func (s *jsonQuoteStore) Get(id int) (string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if id < 1 || id > len(s.quotes) {
		return "", false
	}
	return s.quotes[id-1], true
}

func (s *jsonQuoteStore) Random() (int, string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.quotes) == 0 {
		return 0, "", false
	}
	i := rand.IntN(len(s.quotes))
	return i + 1, s.quotes[i], true
}

func (s *jsonQuoteStore) Count() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.quotes)
}
