package service

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"marluxGitHub/twitchbot/pkg/twitch/domain/model"
)

type recordedReq struct {
	Method, Path, RawQuery, Auth, Body string
}

// newHelixServer startet einen Fake-Helix, der Requests aufzeichnet und
// pro "METHOD /pfad" eine feste Antwort liefert.
func newHelixServer(t *testing.T, responses map[string]struct {
	Status int
	Body   string
}) (*APIServiceImpl, func() []recordedReq) {
	t.Helper()
	var (
		mu   sync.Mutex
		reqs []recordedReq
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		mu.Lock()
		reqs = append(reqs, recordedReq{r.Method, r.URL.Path, r.URL.RawQuery, r.Header.Get("Authorization"), string(b)})
		mu.Unlock()
		resp, ok := responses[r.Method+" "+r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.WriteHeader(resp.Status)
		_, _ = io.WriteString(w, resp.Body)
	}))
	t.Cleanup(srv.Close)

	cfg := &model.Config{}
	cfg.Twitch.ClientID = "cid"
	api := NewAPIService(cfg).(*APIServiceImpl)
	api.baseURL = srv.URL
	api.SetToken("bot-token")
	api.SetBroadcasterToken("bc-token")
	return api, func() []recordedReq {
		mu.Lock()
		defer mu.Unlock()
		return append([]recordedReq(nil), reqs...)
	}
}

type resp = struct {
	Status int
	Body   string
}

func TestSetTitleUsesBroadcasterToken(t *testing.T) {
	api, reqs := newHelixServer(t, map[string]resp{"PATCH /channels": {204, ""}})
	if err := api.SetTitle(context.Background(), "42", "Neuer Titel"); err != nil {
		t.Fatal(err)
	}
	r := reqs()[0]
	if r.Auth != "Bearer bc-token" {
		t.Errorf("Auth = %q, want Broadcaster-Token", r.Auth)
	}
	var body map[string]string
	_ = json.Unmarshal([]byte(r.Body), &body)
	if r.RawQuery != "broadcaster_id=42" || body["title"] != "Neuer Titel" {
		t.Errorf("Request = %+v", r)
	}
}

func TestBroadcasterCallsFailCleanlyWithoutToken(t *testing.T) {
	api, reqs := newHelixServer(t, nil)
	api.SetBroadcasterToken("")
	if api.HasBroadcaster() {
		t.Fatal("HasBroadcaster sollte false sein")
	}
	if err := api.SetTitle(context.Background(), "42", "x"); !errors.Is(err, errNoBroadcaster) {
		t.Fatalf("err = %v, want errNoBroadcaster", err)
	}
	if len(reqs()) != 0 {
		t.Error("ohne Token darf kein Request rausgehen")
	}
}

func TestSetGameSearchesThenPatches(t *testing.T) {
	api, reqs := newHelixServer(t, map[string]resp{
		"GET /search/categories": {200, `{"data":[{"id":"1","name":"Elden Ring Nightreign"},{"id":"2","name":"Elden Ring"}]}`},
		"PATCH /channels":        {204, ""},
	})
	name, err := api.SetGame(context.Background(), "42", "elden ring")
	if err != nil {
		t.Fatal(err)
	}
	if name != "Elden Ring" {
		t.Errorf("Name = %q, want exakten Treffer „Elden Ring“", name)
	}
	patch := reqs()[1]
	if patch.Body != `{"game_id":"2"}` {
		t.Errorf("PATCH-Body = %s", patch.Body)
	}
}

func TestSetGameNoResult(t *testing.T) {
	api, _ := newHelixServer(t, map[string]resp{"GET /search/categories": {200, `{"data":[]}`}})
	if _, err := api.SetGame(context.Background(), "42", "gibtsnicht"); err == nil {
		t.Fatal("erwartete Fehler bei fehlendem Spiel")
	}
}

func TestShoutoutRateLimitIsStatusError(t *testing.T) {
	api, _ := newHelixServer(t, map[string]resp{"POST /chat/shoutouts": {429, `{"message":"too many"}`}})
	err := api.Shoutout(context.Background(), "1", "2")
	var se *HelixStatusError
	if !errors.As(err, &se) || se.Status != 429 {
		t.Fatalf("err = %v, want HelixStatusError 429", err)
	}
}

func TestFollowedSince(t *testing.T) {
	api, _ := newHelixServer(t, map[string]resp{
		"GET /channels/followers": {200, `{"data":[{"followed_at":"2024-03-01T10:00:00Z"}]}`},
	})
	since, ok, err := api.FollowedSince(context.Background(), "1", "2")
	if err != nil || !ok || !since.Equal(time.Date(2024, 3, 1, 10, 0, 0, 0, time.UTC)) {
		t.Fatalf("FollowedSince = (%v, %v, %v)", since, ok, err)
	}

	api2, _ := newHelixServer(t, map[string]resp{"GET /channels/followers": {200, `{"data":[]}`}})
	if _, ok, err := api2.FollowedSince(context.Background(), "1", "2"); err != nil || ok {
		t.Fatalf("Nicht-Follower: ok=%v err=%v", ok, err)
	}
}

func TestUserLookupIsCached(t *testing.T) {
	api, reqs := newHelixServer(t, map[string]resp{
		"GET /users": {200, `{"data":[{"id":"7","login":"anna","display_name":"Anna"}]}`},
	})
	for _, in := range []string{"Anna", "@anna", "ANNA"} {
		u, err := api.User(context.Background(), in)
		if err != nil || u.ID != "7" || u.DisplayName != "Anna" {
			t.Fatalf("User(%q) = %+v, %v", in, u, err)
		}
	}
	if n := len(reqs()); n != 1 {
		t.Errorf("Requests = %d, want 1 (Cache)", n)
	}
}

func TestTimeoutBody(t *testing.T) {
	api, reqs := newHelixServer(t, map[string]resp{"POST /moderation/bans": {200, `{}`}})
	if err := api.Timeout(context.Background(), "1", "2", "3", 30, "Link"); err != nil {
		t.Fatal(err)
	}
	r := reqs()[0]
	if r.Auth != "Bearer bot-token" {
		t.Errorf("Auth = %q, want Bot-Token", r.Auth)
	}
	var body struct {
		Data struct {
			UserID   string `json:"user_id"`
			Duration int    `json:"duration"`
			Reason   string `json:"reason"`
		} `json:"data"`
	}
	_ = json.Unmarshal([]byte(r.Body), &body)
	if body.Data.UserID != "3" || body.Data.Duration != 30 || body.Data.Reason != "Link" {
		t.Errorf("Body = %s", r.Body)
	}
}
