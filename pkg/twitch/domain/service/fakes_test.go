package service

import (
	"context"
	"errors"
	"strings"
	"sync"
	"time"

	"marluxGitHub/twitchbot/pkg/twitch/domain/events"

	"github.com/adeithe/go-twitch/api"
)

// fakeIRC fängt Antworten ab, statt mit Twitch zu sprechen.
type fakeIRC struct{ sent []string }

func (f *fakeIRC) Connect(ctx context.Context, token string) error { return nil }
func (f *fakeIRC) SetToken(token string)                           {}
func (f *fakeIRC) SendMessage(channel, message string)             { f.sent = append(f.sent, message) }

// fakeAPI liefert vorbereitete Antworten und zeichnet Schreibzugriffe auf.
type fakeAPI struct {
	mu sync.Mutex

	info events.StreamStats // StreamInfo
	err  error

	broadcaster bool
	users       map[string]UserInfo // Login (klein) -> Nutzer; unbekannt = Fehler
	channel     map[string]ChannelInfo
	followed    map[string]time.Time // userID -> followed_at

	// Fehler, die einzelne Aufrufe erzwingen.
	setTitleErr, shoutoutErr, clipErr, deleteErr error

	// Aufzeichnung.
	titles    []string
	games     []string
	shoutouts []string // "from>to"
	clips     int
	deleted   []string
	timeouts  []string
}

func (f *fakeAPI) SetToken(string)     {}
func (f *fakeAPI) Client() *api.Client { return nil }
func (f *fakeAPI) StreamInfo(context.Context, string) (events.StreamStats, error) {
	return f.info, f.err
}
func (f *fakeAPI) UserID(context.Context, string) (string, error) { return "123", nil }
func (f *fakeAPI) LatestFollower(context.Context, string) (events.LatestFollower, bool, error) {
	return events.LatestFollower{}, false, nil
}
func (f *fakeAPI) SetBroadcasterToken(string) {}
func (f *fakeAPI) HasBroadcaster() bool       { return f.broadcaster }

func (f *fakeAPI) User(_ context.Context, login string) (UserInfo, error) {
	login = strings.ToLower(strings.TrimPrefix(login, "@"))
	if u, ok := f.users[login]; ok {
		return u, nil
	}
	if f.users == nil && login == "chan" { // Standard: der Testkanal existiert
		return UserInfo{ID: "100", Login: "chan", DisplayName: "Chan"}, nil
	}
	if login == "chan" || login == "bot" {
		return UserInfo{ID: "id-" + login, Login: login, DisplayName: strings.ToUpper(login[:1]) + login[1:]}, nil
	}
	return UserInfo{}, errors.New("nicht gefunden")
}

func (f *fakeAPI) ChannelInfo(_ context.Context, id string) (ChannelInfo, error) {
	if c, ok := f.channel[id]; ok {
		return c, nil
	}
	return ChannelInfo{}, errors.New("kein Kanal")
}

func (f *fakeAPI) SetTitle(_ context.Context, _, title string) error {
	if f.setTitleErr != nil {
		return f.setTitleErr
	}
	f.mu.Lock()
	f.titles = append(f.titles, title)
	f.mu.Unlock()
	return nil
}

func (f *fakeAPI) SetGame(_ context.Context, _, name string) (string, error) {
	f.mu.Lock()
	f.games = append(f.games, name)
	f.mu.Unlock()
	return strings.ToUpper(name[:1]) + name[1:], nil
}

func (f *fakeAPI) Shoutout(_ context.Context, from, to string) error {
	if f.shoutoutErr != nil {
		return f.shoutoutErr
	}
	f.mu.Lock()
	f.shoutouts = append(f.shoutouts, from+">"+to)
	f.mu.Unlock()
	return nil
}

func (f *fakeAPI) CreateClip(context.Context, string) (string, error) {
	if f.clipErr != nil {
		return "", f.clipErr
	}
	f.mu.Lock()
	f.clips++
	f.mu.Unlock()
	return "ClipXYZ", nil
}

func (f *fakeAPI) FollowedSince(_ context.Context, _, userID string) (time.Time, bool, error) {
	t, ok := f.followed[userID]
	return t, ok, nil
}

func (f *fakeAPI) DeleteChatMessage(_ context.Context, _, _, messageID string) error {
	if f.deleteErr != nil {
		return f.deleteErr
	}
	f.mu.Lock()
	f.deleted = append(f.deleted, messageID)
	f.mu.Unlock()
	return nil
}

func (f *fakeAPI) Timeout(_ context.Context, _, _, userID string, seconds int, reason string) error {
	f.mu.Lock()
	f.timeouts = append(f.timeouts, userID+":"+reason)
	f.mu.Unlock()
	return nil
}
