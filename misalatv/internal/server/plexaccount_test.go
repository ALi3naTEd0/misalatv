package server

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/config"
	"github.com/ALi3naTEd0/misalatv/internal/identify"
	"github.com/ALi3naTEd0/misalatv/internal/model"
	"github.com/ALi3naTEd0/misalatv/internal/source/plex"
)

// "Hope" on the box: of the two films called that on a server your Plex
// account plays from, the one your account played during the session is
// it. Before or after, nothing is claimed.
func TestPlexAccountMatch(t *testing.T) {
	played := time.Unix(1796542711, 0)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/hubs/search":
			w.Write([]byte(`{"MediaContainer":{"Hub":[{"type":"movie","Metadata":[
				{"ratingKey":"495","type":"movie","title":"Hope","year":2013,"lastViewedAt":1700000000},
				{"ratingKey":"160154","type":"movie","title":"Hope","year":2026,"lastViewedAt":1796542711}]}]}}`))
		case "/library/metadata/160154":
			w.Write([]byte(`{"MediaContainer":{"Metadata":[{"ratingKey":"160154","type":"movie","title":"Hope","year":2026,"Guid":[{"id":"tmdb://1058424"}]}]}}`))
		default:
			w.WriteHeader(404)
		}
	}))
	defer srv.Close()
	s := &Server{Config: &config.Config{Dir: t.TempDir()}, plex: &plex.Client{Token: "tok"}}
	s.plexAcct = plexAccount{token: "tok", at: time.Now(), servers: []*plex.Client{{URL: srv.URL, Token: "shared"}}}

	end := played.Add(10 * time.Minute)
	sess := &model.Session{App: model.App{ID: plexApp}, Hint: model.Hint{Title: "Hope"}, StartedAt: played.Add(-90 * time.Minute), EndedAt: &end}
	ctx := context.Background()
	it := s.plexAccountMatch(ctx, sess)
	if it == nil || it.TMDB != 1058424 || it.Year != 2026 {
		t.Fatalf("got %+v", it)
	}
	early := played.Add(-3 * time.Hour)
	sess.StartedAt, sess.EndedAt = early.Add(-time.Hour), &early
	if it := s.plexAccountMatch(ctx, sess); it != nil {
		t.Errorf("a session hours before the play was matched: %+v", it)
	}
	sess.App.ID = "com.netflix.ninja"
	if it := s.plexAccountMatch(ctx, sess); it != nil {
		t.Errorf("another app was matched: %+v", it)
	}
}

// Plex dates some films by their festival premiere: what the server plays
// is shown with TMDB's name and year, like the box's session, so the
// Discord status no longer flips between 2023 and 2024.
func TestPlexPlayTakesTheCatalogYear(t *testing.T) {
	s := &Server{Ident: &identify.Identifier{Catalog: catalog{}}}
	got := s.catalogNamed(context.Background(), model.Identity{Kind: model.KindEpisode, Title: "Ozark (US)", Year: 2016, TMDB: 69740, Season: 1, Episode: 2})
	if got.Title != "Ozark" || got.Year != 2017 || got.Episode != 2 {
		t.Errorf("got %+v", got)
	}
	if got := s.catalogNamed(context.Background(), model.Identity{Title: "Home video", Year: 2001}); got.Title != "Home video" || got.Year != 2001 {
		t.Errorf("no TMDB ID changed it: %+v", got)
	}
}
