package store

import (
	"path/filepath"
	"testing"
)

func TestJSONCounterStorePersists(t *testing.T) {
	// Nested path also exercises parent-directory creation.
	path := filepath.Join(t.TempDir(), "data", "counters.json")

	s, err := NewJSONCounterStore(path)
	if err != nil {
		t.Fatalf("NewJSONCounterStore: %v", err)
	}
	if v, err := s.Add("deaths", 3); err != nil || v != 3 {
		t.Fatalf("Add = (%d, %v), want (3, nil)", v, err)
	}
	if v, err := s.Add("deaths", 1); err != nil || v != 4 {
		t.Fatalf("Add = (%d, %v), want (4, nil)", v, err)
	}
	if v, err := s.Set("deaths", 10); err != nil || v != 10 {
		t.Fatalf("Set = (%d, %v), want (10, nil)", v, err)
	}

	// Reopen from disk and confirm the value survived.
	s2, err := NewJSONCounterStore(path)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	if got := s2.Get("deaths"); got != 10 {
		t.Fatalf("after reopen Get = %d, want 10", got)
	}
	if snap := s2.Snapshot(); snap["deaths"] != 10 || len(snap) != 1 {
		t.Fatalf("Snapshot = %v, want map[deaths:10]", snap)
	}
}
