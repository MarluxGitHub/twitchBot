package store

import (
	"encoding/json"
	"os"
	"sort"
	"sync"
)

// KnownOverlays sind die Namen aller schaltbaren Overlays (entsprechen den
// Pfaden /overlay/<name>).
var KnownOverlays = []string{"deaths", "stats", "follower", "goal", "alerts", "events", "chat", "critters"}

// IsKnownOverlay meldet, ob name ein bekanntes Overlay ist.
func IsKnownOverlay(name string) bool {
	for _, n := range KnownOverlays {
		if n == name {
			return true
		}
	}
	return false
}

// OverlayStore merkt sich, welche Overlays ausgeblendet sind. Standard ist
// sichtbar; gespeichert werden nur die ausgeblendeten Namen.
type OverlayStore interface {
	Visible(name string) bool
	// SetVisible schaltet ein Overlay ein oder aus und speichert.
	SetVisible(name string, visible bool) error
	// Hidden liefert die Namen aller ausgeblendeten Overlays (sortiert).
	Hidden() []string
}

type jsonOverlayStore struct {
	mu     sync.Mutex
	path   string
	hidden map[string]bool
}

func NewJSONOverlayStore(path string) (OverlayStore, error) {
	if err := ensureDir(path); err != nil {
		return nil, err
	}
	s := &jsonOverlayStore{path: path, hidden: map[string]bool{}}
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return s, nil
		}
		return nil, err
	}
	if len(data) == 0 {
		return s, nil
	}
	var names []string
	if err := json.Unmarshal(data, &names); err != nil {
		return nil, err
	}
	for _, n := range names {
		s.hidden[n] = true
	}
	return s, nil
}

func (s *jsonOverlayStore) Visible(name string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return !s.hidden[name]
}

func (s *jsonOverlayStore) SetVisible(name string, visible bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	was := s.hidden[name]
	if visible {
		delete(s.hidden, name)
	} else {
		s.hidden[name] = true
	}
	if err := writeJSONAtomic(s.path, s.sortedLocked()); err != nil {
		// Zustand im Speicher zurückrollen, damit er zur Datei passt.
		if was {
			s.hidden[name] = true
		} else {
			delete(s.hidden, name)
		}
		return err
	}
	return nil
}

func (s *jsonOverlayStore) Hidden() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.sortedLocked()
}

func (s *jsonOverlayStore) sortedLocked() []string {
	out := make([]string, 0, len(s.hidden))
	for n := range s.hidden {
		out = append(out, n)
	}
	sort.Strings(out)
	return out
}
