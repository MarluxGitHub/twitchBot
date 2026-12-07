package service

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"marluxGitHub/twitchbot/pkg/twitch/domain/model"
)

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestLoadConfigAcceptsLegacyCodeField(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	writeFile(t, path, `{"twitch":{"username":"bot","clientId":"id","clientSecret":"s","autorisationCode":"abc","channel":"#Kanal"}}`)
	t.Setenv(configEnv, path)

	cfg, err := NewConfigService().LoadConfig()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Twitch.AuthorizationCode != "abc" {
		t.Errorf("legacy autorisationCode nicht übernommen: %q", cfg.Twitch.AuthorizationCode)
	}
	if cfg.Twitch.Channel != "kanal" || cfg.Server.Port != 8080 {
		t.Errorf("Normalisierung fehlt: %+v", cfg)
	}
}

func TestLoadConfigRejectsInvalid(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	writeFile(t, path, `{"twitch":{"username":"bot"}}`)
	t.Setenv(configEnv, path)

	_, err := NewConfigService().LoadConfig()
	if err == nil || !strings.Contains(err.Error(), "twitch.clientId") {
		t.Fatalf("erwartete Validierungsfehler zu clientId, bekam %v", err)
	}
}

func TestLoadConfigMissingFileHint(t *testing.T) {
	t.Setenv(configEnv, filepath.Join(t.TempDir(), "gibt-es-nicht.json"))
	_, err := NewConfigService().LoadConfig()
	if err == nil || !strings.Contains(err.Error(), "config.json.dist") {
		t.Fatalf("erwartete Hinweis auf die Vorlage, bekam %v", err)
	}
}

func TestOAuthConfigRoundTripIsPrivate(t *testing.T) {
	t.Chdir(t.TempDir())
	svc := NewConfigService()

	if got, err := svc.GetOAuth2Config(); err != nil || got != nil {
		t.Fatalf("ohne Datei erwartet (nil, nil), bekam (%v, %v)", got, err)
	}
	want := &model.OAuth{AccessToken: "a", RefreshToken: "r", ExpiresIn: 3600}
	if err := svc.WriteOAuth2Config(want); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(oAuthConfFile)
	if err != nil {
		t.Fatal(err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Errorf("Rechte = %o, want 600", perm)
	}
	got, err := svc.GetOAuth2Config()
	if err != nil || got == nil || *got != *want {
		t.Fatalf("round trip: got (%+v, %v), want %+v", got, err, want)
	}
}

func TestSplitMessage(t *testing.T) {
	if got := splitMessage("   ", 10); got != nil {
		t.Errorf("leerer Text → %v, want nil", got)
	}
	if got := splitMessage("kurz", 10); len(got) != 1 || got[0] != "kurz" {
		t.Errorf("kurzer Text → %v", got)
	}
	got := splitMessage("eins zwei drei vier fünf", 10)
	for _, p := range got {
		if n := len([]rune(p)); n > 10 || n == 0 {
			t.Errorf("Teil %q hat %d Zeichen", p, n)
		}
	}
	if strings.Join(got, " ") != "eins zwei drei vier fünf" {
		t.Errorf("Teile ergeben nicht den Originaltext: %v", got)
	}
	// Ein einzelnes überlanges Wort wird hart getrennt, nichts geht verloren.
	long := strings.Repeat("ä", 25)
	if joined := strings.Join(splitMessage(long, 10), ""); joined != long {
		t.Errorf("überlanges Wort verändert: %q", joined)
	}
}
