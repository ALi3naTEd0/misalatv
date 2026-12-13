package trakt

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/ALi3naTEd0/misalatv/internal/model"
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

func TestPage(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/search/tmdb/1399" || r.URL.Query().Get("type") != "show" || r.Header.Get("Authorization") != "" {
			t.Errorf("request %s %v", r.URL, r.Header)
		}
		w.Write([]byte(`[{"type":"show","score":1000,"show":{"title":"Game of Thrones","ids":{"trakt":1390,"slug":"game-of-thrones","tmdb":1399}}}]`))
	}))
	defer srv.Close()
	tr := &Trakt{ClientID: "cid", BaseURL: srv.URL}
	u, err := tr.Page(context.Background(), "show", 1399, 1, 4)
	if err != nil || u != "https://trakt.tv/shows/game-of-thrones/seasons/1/episodes/4" {
		t.Errorf("page %q %v", u, err)
	}
}

func TestEpisodeRuntime(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/search/tmdb/345210":
			w.Write([]byte(`[{"type":"show","show":{"title":"Overkill","ids":{"trakt":250001,"tmdb":345210}}}]`))
		case "/shows/250001/seasons/1/episodes/2":
			if r.URL.Query().Get("extended") != "full" {
				t.Errorf("not extended: %s", r.URL)
			}
			w.Write([]byte(`{"season":1,"number":2,"title":"Two","runtime":44}`))
		default:
			t.Errorf("request %s", r.URL)
			w.WriteHeader(404)
		}
	}))
	defer srv.Close()
	tr := &Trakt{ClientID: "cid", BaseURL: srv.URL}
	if m, err := tr.EpisodeRuntime(context.Background(), 345210, 1, 2); err != nil || m != 44 {
		t.Errorf("runtime %d %v", m, err)
	}
}

// What a scrobble's answer names opens its page without asking again, also
// while Trakt asks to wait.
func TestPageAfterScrobble(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/scrobble/start" {
			t.Errorf("asked %s", r.URL)
			w.WriteHeader(429)
			return
		}
		w.WriteHeader(201)
		w.Write([]byte(`{"id":0,"action":"start","progress":1,"movie":{"title":"Jean-Michel Basquiat","ids":{"trakt":1,"slug":"jean-michel-basquiat-2026","tmdb":1158642}}}`))
	}))
	defer srv.Close()
	tr := &Trakt{ClientID: "cid", BaseURL: srv.URL, Token: func(context.Context) (string, error) { return "tok", nil }}
	tr.Interval = 1
	it := model.Item{Identity: model.Identity{Kind: model.KindMovie, TMDB: 1158642}}
	if _, err := tr.Scrobble(context.Background(), "start", it, 1); err != nil {
		t.Fatal(err)
	}
	u, err := tr.Page(context.Background(), "movie", 1158642, 0, 0)
	if err != nil || u != "https://trakt.tv/movies/jean-michel-basquiat-2026" {
		t.Errorf("page %q %v", u, err)
	}
}
