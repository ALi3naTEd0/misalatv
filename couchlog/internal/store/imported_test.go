package store

import (
	"context"
	"testing"
	"time"
)

func TestImportsAndRatings(t *testing.T) {
	s := openTemp(t)
	ctx := context.Background()
	now := time.Date(2026, 12, 3, 0, 0, 0, 0, time.UTC)
	ws := []Watched{
		{Source: "tvtime", Kind: "show", TMDB: 3, Season: 1, Episode: 1, Title: "Show", WatchedAt: now},
		{Source: "tvtime", Kind: "show", TMDB: 3, Season: 1, Episode: 2, Title: "Show"},
		{Source: "letterboxd", Kind: "movie", TMDB: 2, Title: "Film"},
	}
	n, err := s.AddWatched(ctx, LocalUserID, ws)
	if err != nil || n != 3 {
		t.Fatalf("added %d, %v", n, err)
	}
	if n, _ := s.AddWatched(ctx, LocalUserID, ws); n != 0 {
		t.Fatalf("importing twice adds nothing: %d", n)
	}
	// yours in Couchlog wins over an import
	if err := s.SetRating(ctx, LocalUserID, Rating{Kind: "movie", TMDB: 2, Rating: 9, RatedAt: now}); err != nil {
		t.Fatal(err)
	}
	s.SetRating(ctx, LocalUserID, Rating{Kind: "movie", TMDB: 2, Rating: 3, Source: "letterboxd", RatedAt: now})
	s.SetRating(ctx, LocalUserID, Rating{Kind: "show", TMDB: 3, Rating: 7, Source: "tvtime", RatedAt: now})
	rs, _ := s.Ratings(ctx, LocalUserID)
	got := map[int]Rating{}
	for _, r := range rs {
		got[r.TMDB] = r
	}
	if got[2].Rating != 9 || got[2].Source != "" || got[3].Rating != 7 {
		t.Fatalf("%+v", rs)
	}
	cs, _ := s.ImportCounts(ctx, LocalUserID)
	if len(cs) != 2 || cs[1].Source != "tvtime" || cs[1].Episodes != 2 || cs[1].Shows != 1 || cs[1].Ratings != 1 || cs[0].Movies != 1 {
		t.Fatalf("%+v", cs)
	}
	if err := s.RemoveImport(ctx, LocalUserID, "tvtime"); err != nil {
		t.Fatal(err)
	}
	all, _ := s.AllWatched(ctx, LocalUserID)
	rs, _ = s.Ratings(ctx, LocalUserID)
	if len(all) != 1 || len(rs) != 1 {
		t.Fatalf("removing an import keeps the rest: %+v %+v", all, rs)
	}
}
