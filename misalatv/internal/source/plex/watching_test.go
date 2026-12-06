package plex

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// Two films called Hope in the library: the one this account played in
// the window is the one on the box (2026-12-06). An episode is found by
// its show's title.
func TestWatching(t *testing.T) {
	now := time.Unix(1796542711, 0)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/hubs/search":
			switch r.URL.Query().Get("query") {
			case "Hope":
				w.Write([]byte(`{"MediaContainer":{"Hub":[{"type":"movie","Metadata":[
					{"ratingKey":"495","type":"movie","title":"Hope","year":2013},
					{"ratingKey":"160154","type":"movie","title":"Hope","year":2026,"lastViewedAt":1796542711}]}]}}`))
			case "Ozark":
				w.Write([]byte(`{"MediaContainer":{"Hub":[{"type":"show","Metadata":[{"ratingKey":"9","type":"show","title":"Ozark"}]}]}}`))
			}
		case "/library/metadata/160154":
			w.Write([]byte(`{"MediaContainer":{"Metadata":[{"ratingKey":"160154","type":"movie","title":"Hope","year":2026,"Guid":[{"id":"tmdb://1058424"},{"id":"imdb://tt1"}]}]}}`))
		case "/library/metadata/9/allLeaves":
			w.Write([]byte(`{"MediaContainer":{"Metadata":[
				{"ratingKey":"91","type":"episode","title":"Sugarwood","grandparentRatingKey":"9","grandparentTitle":"Ozark","parentIndex":1,"index":1,"lastViewedAt":1796000000},
				{"ratingKey":"92","type":"episode","title":"Blue Cat","grandparentRatingKey":"9","grandparentTitle":"Ozark","parentIndex":1,"index":2,"lastViewedAt":1796542700}]}}`))
		case "/library/metadata/9":
			w.Write([]byte(`{"MediaContainer":{"Metadata":[{"ratingKey":"9","type":"show","title":"Ozark","year":2017,"Guid":[{"id":"tmdb://69740"}]}]}}`))
		default:
			w.WriteHeader(404)
		}
	}))
	defer srv.Close()
	c := &Client{URL: srv.URL, Token: "t"}
	ctx := context.Background()
	got, err := c.Watching(ctx, "Hope", now.Add(-time.Hour), now.Add(time.Minute))
	if err != nil || len(got) != 1 || got[0].TMDB != 1058424 || got[0].Year != 2026 {
		t.Fatalf("Hope: %+v %v", got, err)
	}
	got, _ = c.Watching(ctx, "Ozark", now.Add(-time.Hour), now.Add(time.Minute))
	if len(got) != 1 || got[0].Episode != 2 || got[0].TMDB != 69740 {
		t.Fatalf("Ozark: %+v", got)
	}
	if got, _ := c.Watching(ctx, "Hope", now.Add(-48*time.Hour), now.Add(-24*time.Hour)); len(got) != 0 {
		t.Fatalf("outside the window: %+v", got)
	}
}
