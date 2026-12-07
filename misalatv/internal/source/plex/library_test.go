package plex

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

// A server's movie and show libraries, by TMDB ID; music is left out and a
// film with only a legacy agent's guid still counts.
func TestLibrary(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/library/sections":
			w.Write([]byte(`{"MediaContainer":{"Directory":[{"key":"1","type":"movie"},{"key":"2","type":"show"},{"key":"3","type":"artist"}]}}`))
		case "/library/sections/1/all":
			w.Write([]byte(`{"MediaContainer":{"Metadata":[
				{"type":"movie","title":"Hope","Guid":[{"id":"tmdb://1058424"}]},
				{"type":"movie","title":"Old","guid":"com.plexapp.agents.themoviedb://603?lang=en"},
				{"type":"movie","title":"No ids"}]}}`))
		case "/library/sections/2/all":
			w.Write([]byte(`{"MediaContainer":{"Metadata":[{"type":"show","title":"Ozark","Guid":[{"id":"tmdb://69740"}]}]}}`))
		default:
			t.Errorf("asked for %s", r.URL.Path)
			w.WriteHeader(404)
		}
	}))
	defer srv.Close()
	got, err := (&Client{URL: srv.URL, Token: "t"}).Library(context.Background())
	if err != nil || len(got) != 3 || !got["movie:1058424"] || !got["movie:603"] || !got["show:69740"] {
		t.Fatalf("%v %v", got, err)
	}
}
