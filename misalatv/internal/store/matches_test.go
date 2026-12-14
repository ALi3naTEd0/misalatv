package store

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/model"
)

// A destination's answers say whether it has a title, for every viewing of it.
func TestMatches(t *testing.T) {
	ctx := context.Background()
	s := openTemp(t)
	for _, q := range []string{
		"INSERT INTO devices(id, user_id, kind, name, created_at) VALUES (1, 1, 'androidtv', 'TV', 1)",
		"INSERT INTO sessions(id, user_id, device_id, app_id, app_name, source_key, started_at, last_seen_at, last_play_at, state) VALUES (1, 1, 1, 'a', 'A', 'k', 1, 1, 1, 'closed')",
		"INSERT INTO items(id, session_id, kind, title, season, episode, tmdb) VALUES (1, 1, 'episode', 'Show', 2, 3, 55)",
		"INSERT INTO deliveries(item_id, sink, updated_at) VALUES (1, 'trakt', 1), (1, 'simkl', 1)",
	} {
		if _, err := s.DB().Exec(q); err != nil {
			t.Fatal(q, err)
		}
	}
	id := model.Identity{Kind: model.KindEpisode, TMDB: 55, Season: 2, Episode: 3}
	check := func(step string, want int) map[string]string {
		t.Helper()
		m, err := s.Matches(ctx, id)
		if err != nil || len(m) != want {
			t.Fatalf("%s: %v %v, want %d", step, m, err, want)
		}
		return m
	}
	check("nothing said", 0)
	now := time.Now()
	s.SetDelivery(ctx, 1, "trakt", model.Failed, "rate limit", now)
	check("a failure says nothing", 0)
	s.SetDelivery(ctx, 1, "trakt", model.Added, "", now)
	check("sent", 1)
	if err := s.SetMatch(ctx, "trakt", id, true, "https://trakt.tv/x"); err != nil {
		t.Fatal(err)
	}
	s.MarkWatchedLive(ctx, 1, "simkl", now)
	s.SetItemMatch(ctx, 1, "trakt", "") // knows no page: the one kept stays
	if m := check("both", 2); m["trakt"] != "https://trakt.tv/x" {
		t.Errorf("page lost: %v", m)
	}
	s.SetDelivery(ctx, 1, "simkl", model.NotFound, "", now)
	check("not on Simkl", 1)
	other := id
	other.Episode = 4
	if m, _ := s.Matches(ctx, other); len(m) != 0 {
		t.Errorf("another episode: %v", m)
	}
}

// What was sent before version 8 counts as found there.
func TestMatchesFromBefore(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "misalatv.db")
	db, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range append(append([]string{}, migrations[:7]...), "PRAGMA user_version = 7",
		"INSERT INTO devices(id, user_id, kind, name, created_at) VALUES (1, 1, 'androidtv', 'TV', 1)",
		"INSERT INTO sessions(id, user_id, device_id, app_id, app_name, source_key, started_at, last_seen_at, last_play_at, state) VALUES (1, 1, 1, 'a', 'A', 'k', 1, 1, 1, 'closed')",
		"INSERT INTO items(id, session_id, kind, title, tmdb) VALUES (1, 1, 'movie', 'Sent', 603), (2, 1, 'movie', 'Waiting', 604)",
		"INSERT INTO deliveries(item_id, sink, status, updated_at) VALUES (1, 'trakt', 'added', 1), (1, 'simkl', 'pending', 1), (2, 'trakt', 'pending', 1)",
	) {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	db.Close()
	s, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	for tmdb, want := range map[int]int{603: 1, 604: 0} {
		if m, err := s.Matches(ctx, model.Identity{Kind: model.KindMovie, TMDB: tmdb}); err != nil || len(m) != want {
			t.Errorf("%d: %v %v", tmdb, m, err)
		}
	}
}
