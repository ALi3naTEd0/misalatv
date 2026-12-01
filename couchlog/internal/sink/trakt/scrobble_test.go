package trakt

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/ALi3naTEd0/couchlog/internal/model"
)

func TestScrobbleEpisode(t *testing.T) {
	var got map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/scrobble/stop" && r.Header.Get("Authorization") == "Bearer tok" {
			json.NewDecoder(r.Body).Decode(&got)
			w.WriteHeader(201)
			json.NewEncoder(w).Encode(map[string]any{"id": 1, "action": "scrobble", "progress": 92.5})
			return
		}
		if r.URL.Path == "/scrobble/start" {
			w.WriteHeader(409) // only a stop's 409 means "already watched"
			return
		}
		w.WriteHeader(404)
	}))
	defer srv.Close()
	tr := &Trakt{ClientID: "cid", BaseURL: srv.URL, Token: func(context.Context) (string, error) { return "tok", nil }}
	tr.Interval = 1
	it := model.Item{Identity: model.Identity{Kind: model.KindEpisode, Title: "Evil Lives Here", TMDB: 315837, IMDb: "tt1", Season: 1, Episode: 7}}
	watched, err := tr.Scrobble(context.Background(), "stop", it, 92.504)
	if err != nil || !watched {
		t.Fatalf("%v %v", watched, err)
	}
	ep, _ := got["episode"].(map[string]any)
	show, _ := got["show"].(map[string]any)
	if got["progress"] != 92.5 || ep["season"] != 1.0 || ep["number"] != 7.0 || show["ids"].(map[string]any)["tmdb"] != 315837.0 {
		t.Fatalf("body %v", got)
	}
	if _, err := tr.Scrobble(context.Background(), "start", it, 1); err == nil {
		t.Fatal("a start's 409 is an error")
	}
}
