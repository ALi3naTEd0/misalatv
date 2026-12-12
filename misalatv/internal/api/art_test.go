package api

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/ALi3naTEd0/misalatv/internal/identify"
)

type artCatalog struct{ fakeCatalog }

func (artCatalog) Get(_ context.Context, k identify.Kind, id int) (identify.Title, error) {
	return identify.Title{Kind: k, TMDB: id, Backdrop: "https://img/" + string(k)}, nil
}
func (artCatalog) Season(_ context.Context, show, season int) ([]identify.Episode, error) {
	return []identify.Episode{{Number: 1}, {Number: 2, Still: "https://img/s2e2"}}, nil
}

// The TV app's images: a title's backdrop, and an episode's still.
func TestArt(t *testing.T) {
	a := &API{Ident: &identify.Identifier{Catalog: artCatalog{}}}
	h := a.Handler()
	for path, want := range map[string]Art{
		"/api/v1/art/movie/5":                   {Backdrop: "https://img/movie"},
		"/api/v1/art/show/7?season=2&episode=2": {Backdrop: "https://img/tv", Still: "https://img/s2e2"},
		"/api/v1/art/tv/7?season=2&episode=1":   {Backdrop: "https://img/tv"},
	} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		var got Art
		if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("%s: %d %s, want %+v", path, w.Code, w.Body, want)
		}
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/api/v1/art/person/5", nil))
	if w.Code != 400 {
		t.Errorf("person: %d", w.Code)
	}
}
