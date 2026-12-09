package identify

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestTVDBEpisodeRuntime(t *testing.T) {
	logins := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/login":
			var b map[string]string
			json.NewDecoder(r.Body).Decode(&b)
			if b["apikey"] != "k" || b["pin"] != "p" {
				w.WriteHeader(401)
				return
			}
			logins++
			w.Write([]byte(`{"status":"success","data":{"token":"tok"}}`))
		case "/series/485979/episodes/default":
			if r.Header.Get("Authorization") != "Bearer tok" {
				w.WriteHeader(401)
				return
			}
			q := r.URL.Query()
			if q.Get("season") != "1" || q.Get("episodeNumber") == "" {
				t.Errorf("query %s", r.URL.RawQuery)
			}
			if q.Get("episodeNumber") == "2" {
				w.Write([]byte(`{"data":{"episodes":[{"seasonNumber":1,"number":2,"runtime":null}]}}`))
				return
			}
			w.Write([]byte(`{"data":{"episodes":[{"seasonNumber":1,"number":1,"runtime":43,"name":"Like a House on Fire"}]}}`))
		default:
			w.WriteHeader(404)
		}
	}))
	defer srv.Close()
	c := &TVDB{Key: "k", PIN: "p", BaseURL: srv.URL}
	ctx := context.Background()
	if f, err := c.Episode(ctx, 485979, 1, 1); err != nil || f.Runtime != 43 || f.Name != "Like a House on Fire" {
		t.Errorf("E1 facts: %+v %v", f, err)
	}
	if m, err := c.EpisodeRuntime(ctx, 485979, 1, 1); err != nil || m != 43 {
		t.Errorf("E1: %d %v", m, err)
	}
	if m, err := c.EpisodeRuntime(ctx, 485979, 1, 2); err != nil || m != 0 {
		t.Errorf("E2 without a length: %d %v", m, err)
	}
	if m, err := c.EpisodeRuntime(ctx, 1, 1, 1); err != nil || m != 0 {
		t.Errorf("unknown show: %d %v", m, err)
	}
	if logins != 1 {
		t.Errorf("logged in %d times", logins)
	}
	bad := &TVDB{Key: "wrong", BaseURL: srv.URL}
	if _, err := bad.EpisodeRuntime(ctx, 485979, 1, 1); err != ErrTVDBKey {
		t.Errorf("bad key: %v", err)
	}
}

// Without a key of your own, MiSalaTV's cloud answers (the length, and the
// name once the cloud sends it).
func TestTVDBRelay(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if r.URL.Path != "/tvdb/runtime" || q.Get("series") != "485979" || q.Get("season") != "1" {
			t.Errorf("request %s", r.URL)
		}
		if r.Header.Get("Authorization") != "" {
			t.Error("sent credentials to the relay")
		}
		if q.Get("episode") == "2" {
			w.Write([]byte(`{"runtime":null}`))
			return
		}
		w.Write([]byte(`{"runtime":42,"name":"Like a House on Fire"}`))
	}))
	defer srv.Close()
	c := &TVDB{Relay: srv.URL + "/"}
	ctx := context.Background()
	if f, err := c.Episode(ctx, 485979, 1, 1); err != nil || f.Runtime != 42 || f.Name != "Like a House on Fire" {
		t.Errorf("E1: %+v %v", f, err)
	}
	if m, err := c.EpisodeRuntime(ctx, 485979, 1, 1); err != nil || m != 42 {
		t.Errorf("E1: %d %v", m, err)
	}
	if m, err := c.EpisodeRuntime(ctx, 485979, 1, 2); err != nil || m != 0 {
		t.Errorf("E2: %d %v", m, err)
	}
	if m, _ := (&TVDB{}).EpisodeRuntime(ctx, 485979, 1, 1); m != 0 {
		t.Errorf("no key, no relay: %d", m)
	}
}
