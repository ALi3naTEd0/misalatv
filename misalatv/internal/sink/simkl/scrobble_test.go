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
			w.Write([]byte(`{"id":0,"action":"start","progress":3,"movie":{"title":"Heat","year":1995,"ids":{"simkl":53992,"slug":"heat","imdb":"tt0113277","tmdb":"949"}}}`))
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
	if u := KnownPage("movie", 949, 0, 0); u != "https://simkl.com/movies/53992/heat" {
		t.Fatalf("page %q", u)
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

func TestKnownPage(t *testing.T) {
	remember("show", "tv", "990002", ids{Simkl: 2090, Slug: "the-walking-dead"})
	remember("show", "tv", "990003", ids{Simkl: 2091})
	remember("show", "anime", "990004", ids{Simkl: 831411, Slug: "kimetsu-no-yaiba"})
	for _, c := range []struct {
		kind       string
		tmdb, s, e int
		want       string
	}{
		{"show", 990002, 1, 3, "https://simkl.com/tv/2090/the-walking-dead/season-1/episode-3"},
		{"show", 990002, 0, 0, "https://simkl.com/tv/2090/the-walking-dead"},
		{"show", 990003, 1, 3, "https://simkl.com/tv/2091"},
		{"show", 990004, 1, 3, "https://simkl.com/anime/831411/kimetsu-no-yaiba"},
		{"movie", 990002, 0, 0, ""},
	} {
		if u := KnownPage(c.kind, c.tmdb, c.s, c.e); u != c.want {
			t.Errorf("%+v: %q", c, u)
		}
	}
}
