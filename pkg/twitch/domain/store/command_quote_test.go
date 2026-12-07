package store

import (
	"os"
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

func TestCommandStoreMigratesLegacyFormat(t *testing.T) {
	path := filepath.Join(t.TempDir(), "commands.json")
	if err := os.WriteFile(path, []byte(`{"discord":"join us","so":"hi"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	s, err := NewJSONCommandStore(path)
	if err != nil {
		t.Fatal(err)
	}
	if r, ok := s.Get("discord"); !ok || r != "join us" {
		t.Fatalf("Get(discord) = (%q, %v)", r, ok)
	}
	if c, _ := s.Lookup("so"); c.Response != "hi" || c.Cooldown != 0 || c.Level != "" {
		t.Fatalf("Lookup(so) = %+v", c)
	}

	// Optionen setzen, neu laden und prüfen, dass sie bestehen und Set sie behält.
	if err := s.Put("discord", CustomCommand{Response: "join us", Cooldown: 30, Level: "sub"}); err != nil {
		t.Fatal(err)
	}
	if err := s.Set("discord", "neuer Text"); err != nil {
		t.Fatal(err)
	}
	s2, err := NewJSONCommandStore(path)
	if err != nil {
		t.Fatal(err)
	}
	c, _ := s2.Lookup("discord")
	if c.Response != "neuer Text" || c.Cooldown != 30 || c.Level != "sub" {
		t.Fatalf("nach Reload = %+v", c)
	}
}

func TestOverlayStore(t *testing.T) {
	path := filepath.Join(t.TempDir(), "overlays.json")
	s, err := NewJSONOverlayStore(path)
	if err != nil {
		t.Fatal(err)
	}
	if !s.Visible("deaths") || len(s.Hidden()) != 0 {
		t.Fatal("Standard muss sichtbar sein")
	}
	if err := s.SetVisible("deaths", false); err != nil {
		t.Fatal(err)
	}
	if err := s.SetVisible("chat", false); err != nil {
		t.Fatal(err)
	}
	if s.Visible("deaths") || s.Visible("chat") || !s.Visible("stats") {
		t.Fatal("Sichtbarkeit falsch")
	}

	// Übersteht einen Neustart.
	s2, err := NewJSONOverlayStore(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := s2.Hidden(); len(got) != 2 || got[0] != "chat" || got[1] != "deaths" {
		t.Fatalf("Hidden nach Reload = %v", got)
	}
	if err := s2.SetVisible("deaths", true); err != nil {
		t.Fatal(err)
	}
	if !s2.Visible("deaths") || len(s2.Hidden()) != 1 {
		t.Fatalf("Wieder einblenden: %v", s2.Hidden())
	}
}

func TestIsKnownOverlay(t *testing.T) {
	if !IsKnownOverlay("critters") || IsKnownOverlay("nope") {
		t.Fatal("IsKnownOverlay falsch")
	}
}
