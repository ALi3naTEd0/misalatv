package simkl

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/ALi3naTEd0/misalatv/internal/model"
)

func TestScrobbleMovieAndDuplicateStop(t *testing.T) {
	var got map[string]any
	stops := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("client_id") != "cid" || r.Header.Get("Authorization") != "Bearer tok" {
			w.WriteHeader(401)
			return
		}
		switch r.URL.Path {
		case "/scrobble/start":
			json.NewDecoder(r.Body).Decode(&got)
			w.WriteHeader(201)
			json.NewEncoder(w).Encode(map[string]any{"action": "start"})
		case "/scrobble/stop":
			if stops++; stops > 1 {
				w.WriteHeader(409) // watched within the last hour already
				return
			}
			w.WriteHeader(201)
			json.NewEncoder(w).Encode(map[string]any{"action": "scrobble"})
		}
	}))
	defer srv.Close()
	s := &Simkl{ClientID: "cid", BaseURL: srv.URL, Token: func(context.Context) (string, error) { return "tok", nil }}
	s.Interval = 1
	it := model.Item{Identity: model.Identity{Kind: model.KindMovie, Title: "Heat", Year: 1995, TMDB: 949, IMDb: "tt0113277"}}
	if w, err := s.Scrobble(context.Background(), "start", it, 3); err != nil || w {
		t.Fatalf("%v %v", w, err)
	}
	mv, _ := got["movie"].(map[string]any)
	if mv["title"] != "Heat" || mv["ids"].(map[string]any)["imdb"] != "tt0113277" || got["progress"] != 3.0 {
		t.Fatalf("body %v", got)
	}
	if w, err := s.Scrobble(context.Background(), "stop", it, 95); err != nil || !w {
		t.Fatalf("stop: %v %v", w, err)
	}
	// the same title stopped again within the hour: 409, not a new watch, not an error
	if w, err := s.Scrobble(context.Background(), "stop", it, 95); err != nil || w {
		t.Fatalf("second stop: %v %v", w, err)
	}
}
