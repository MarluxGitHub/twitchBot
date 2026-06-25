package store

import (
	"path/filepath"
	"testing"
)

func TestCommandStore(t *testing.T) {
	path := filepath.Join(t.TempDir(), "commands.json")
	s, err := NewJSONCommandStore(path)
	if err != nil {
		t.Fatal(err)
	}

	if _, ok := s.Get("discord"); ok {
		t.Fatal("unexpected command before Set")
	}
	if err := s.Set("Discord", "join at $channel"); err != nil {
		t.Fatal(err)
	}
	// Case-insensitive lookup.
	if r, ok := s.Get("discord"); !ok || r != "join at $channel" {
		t.Fatalf("Get = (%q, %v), want (\"join at $channel\", true)", r, ok)
	}

	existed, err := s.Delete("DISCORD")
	if err != nil || !existed {
		t.Fatalf("Delete = (%v, %v), want (true, nil)", existed, err)
	}
	if existed, _ := s.Delete("discord"); existed {
		t.Fatal("Delete of missing command reported existed=true")
	}

	// Persistence across reopen.
	if err := s.Set("so", "hi"); err != nil {
		t.Fatal(err)
	}
	s2, err := NewJSONCommandStore(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := s2.Names(); len(got) != 1 || got[0] != "so" {
		t.Fatalf("Names after reopen = %v, want [so]", got)
	}
}

func TestQuoteStore(t *testing.T) {
	path := filepath.Join(t.TempDir(), "quotes.json")
	s, err := NewJSONQuoteStore(path)
	if err != nil {
		t.Fatal(err)
	}

	if _, _, ok := s.Random(); ok {
		t.Fatal("Random on empty store returned ok")
	}
	if id, err := s.Add("first quote"); err != nil || id != 1 {
		t.Fatalf("Add = (%d, %v), want (1, nil)", id, err)
	}
	if id, err := s.Add("second quote"); err != nil || id != 2 {
		t.Fatalf("Add = (%d, %v), want (2, nil)", id, err)
	}

	if text, ok := s.Get(2); !ok || text != "second quote" {
		t.Fatalf("Get(2) = (%q, %v), want (\"second quote\", true)", text, ok)
	}
	if _, ok := s.Get(3); ok {
		t.Fatal("Get(3) returned ok for out-of-range id")
	}

	// Reopen and check persistence + that Random returns a valid entry.
	s2, err := NewJSONQuoteStore(path)
	if err != nil {
		t.Fatal(err)
	}
	if s2.Count() != 2 {
		t.Fatalf("Count after reopen = %d, want 2", s2.Count())
	}
	id, text, ok := s2.Random()
	if !ok || id < 1 || id > 2 {
		t.Fatalf("Random = (%d, %q, %v), want a valid id in [1,2]", id, text, ok)
	}
}
