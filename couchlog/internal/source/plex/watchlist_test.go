package plex

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestWatchlist(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Plex-Token") != "tok" {
			t.Errorf("no token on %s", r.URL)
		}
		switch r.URL.Path {
		case "/library/sections/watchlist/all":
			w.Write([]byte(`{"MediaContainer":{"totalSize":3,"Metadata":[
				{"type":"movie","title":"A Film","year":2024,"guid":"plex://movie/abc"},
				{"type":"show","title":"A Show","year":2025,"guid":"plex://show/def"},
				{"type":"season","title":"Skip","guid":"plex://season/x"}]}}`))
		case "/library/metadata/abc":
			w.Write([]byte(`{"MediaContainer":{"Metadata":[{"title":"A Film","Guid":[{"id":"imdb://tt1"},{"id":"tmdb://11"}]}]}}`))
		case "/library/metadata/def":
			w.Write([]byte(`{"MediaContainer":{"Metadata":[{"title":"A Show","Guid":[{"id":"tmdb://22"}]}]}}`))
		default:
			t.Errorf("unexpected %s", r.URL)
		}
	}))
	defer srv.Close()
	c := &Client{Token: "tok", ProviderURL: srv.URL}
	got, err := c.Watchlist(context.Background())
	if err != nil || len(got) != 2 || got[0].TMDB != 11 || got[0].IMDb != "tt1" || got[1].Kind != "show" || got[1].TMDB != 22 {
		t.Fatalf("%+v %v", got, err)
	}
}
