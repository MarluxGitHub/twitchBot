package service

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sync"

	"marluxGitHub/twitchbot/pkg/twitch/domain/model"
)

const (
	oAuthConfFile = "oAuthConf.json"
	// configEnv überschreibt den Suchpfad der config.json.
	configEnv = "TWITCHBOT_CONFIG"
)

// configSearchPaths sind die Orte, an denen config.json gesucht wird.
var configSearchPaths = []string{
	filepath.Join("config", "config.json"),
	filepath.Join("..", "..", "config", "config.json"),
}

// oauthFileName liefert den Dateinamen der Token-Datei einer Identität: der Bot
// nutzt oAuthConf.json, weitere Identitäten (z. B. "broadcaster") oAuthConf.<name>.json.
func oauthFileName(identity string) string {
	if identity == "" {
		return oAuthConfFile
	}
	return "oAuthConf." + identity + ".json"
}

// oauthSearchPaths sind die Orte, an denen die Token-Datei gesucht wird (zuerst
// das Arbeitsverzeichnis, dann cmd/bot/).
func oauthSearchPaths(identity string) []string {
	name := oauthFileName(identity)
	return []string{name, filepath.Join("cmd", "bot", name)}
}

type ConfigService interface {
	LoadConfig() (*model.Config, error)
	// GetOAuth2Config/WriteOAuth2Config betreffen die Token-Datei des Bots.
	GetOAuth2Config() (*model.OAuth, error)
	WriteOAuth2Config(oauth2 *model.OAuth) error
	// GetOAuthFor/WriteOAuthFor betreffen die Token-Datei einer benannten
	// Identität ("" = Bot, "broadcaster" = Kanalinhaber).
	GetOAuthFor(identity string) (*model.OAuth, error)
	WriteOAuthFor(identity string, oauth2 *model.OAuth) error
}

type ConfigServiceImpl struct {
	mu sync.Mutex
	// oauthPaths merkt sich je Identität den Pfad, aus dem das Token zuletzt
	// gelesen wurde; dorthin wird auch zurückgeschrieben.
	oauthPaths map[string]string
}

func (t *ConfigServiceImpl) LoadConfig() (*model.Config, error) {
	paths := configSearchPaths
	if p := os.Getenv(configEnv); p != "" {
		paths = []string{p}
	}

	var data []byte
	var found string
	for _, p := range paths {
		b, err := os.ReadFile(p)
		if err == nil {
			data, found = b, p
			break
		}
		if !errors.Is(err, fs.ErrNotExist) {
			return nil, fmt.Errorf("config %s lesen: %w", p, err)
		}
	}
	if found == "" {
		return nil, fmt.Errorf("keine config.json gefunden (gesucht: %v) – Vorlage: config/config.json.dist", paths)
	}

	var config model.Config
	if err := json.Unmarshal(data, &config); err != nil {
		return nil, fmt.Errorf("config %s ist kein gültiges JSON: %w", found, err)
	}

	// Abwärtskompatibilität: das Feld hieß früher "autorisationCode".
	if config.Twitch.AuthorizationCode == "" {
		var legacy struct {
			Twitch struct {
				Code string `json:"autorisationCode"`
			} `json:"twitch"`
		}
		if json.Unmarshal(data, &legacy) == nil {
			config.Twitch.AuthorizationCode = legacy.Twitch.Code
		}
	}

	config.Normalize()
	if err := config.Validate(); err != nil {
		return nil, err
	}
	return &config, nil
}

func (t *ConfigServiceImpl) GetOAuth2Config() (*model.OAuth, error) { return t.GetOAuthFor("") }

func (t *ConfigServiceImpl) WriteOAuth2Config(oauth2 *model.OAuth) error {
	return t.WriteOAuthFor("", oauth2)
}

func (t *ConfigServiceImpl) GetOAuthFor(identity string) (*model.OAuth, error) {
	for _, p := range oauthSearchPaths(identity) {
		data, err := os.ReadFile(p)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("%s lesen: %w", p, err)
		}
		var oauth2 model.OAuth
		if err := json.Unmarshal(data, &oauth2); err != nil {
			return nil, fmt.Errorf("%s ist kein gültiges JSON: %w", p, err)
		}
		t.mu.Lock()
		if t.oauthPaths == nil {
			t.oauthPaths = map[string]string{}
		}
		t.oauthPaths[identity] = p
		t.mu.Unlock()
		return &oauth2, nil
	}
	// Noch kein Token gespeichert: erster Start.
	return nil, nil
}

// WriteOAuthFor speichert das Token atomar (temp + rename) mit Rechten 0600,
// da die Datei Zugangsdaten enthält.
func (t *ConfigServiceImpl) WriteOAuthFor(identity string, oauth2 *model.OAuth) error {
	t.mu.Lock()
	path := t.oauthPaths[identity]
	t.mu.Unlock()
	if path == "" {
		path = oauthFileName(identity)
	}
	data, err := json.MarshalIndent(map[string]any{
		"accessToken":  oauth2.AccessToken,
		"refreshToken": oauth2.RefreshToken,
		"expiresIn":    oauth2.ExpiresIn,
	}, "", "  ")
	if err != nil {
		return err
	}

	tmp, err := os.CreateTemp(filepath.Dir(path), ".oauth-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName) // no-op nach erfolgreichem Rename
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		return err
	}
	t.mu.Lock()
	if t.oauthPaths == nil {
		t.oauthPaths = map[string]string{}
	}
	t.oauthPaths[identity] = path
	t.mu.Unlock()
	return nil
}

func NewConfigService() ConfigService {
	return &ConfigServiceImpl{}
}
