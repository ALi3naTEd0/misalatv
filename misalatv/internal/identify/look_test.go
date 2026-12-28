package identify

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"unicode/utf8"
)

// The logo in your language wins, then English; SVG ones are left out, and
// a rating from a handful of votes is not shown.
func TestLook(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.URL.Query().Get("include_image_language"); got != "es,en,null" {
			t.Errorf("include_image_language %q", got)
		}
		w.Write([]byte(`{"id":7,"name":"X","first_air_date":"2021-02-03","backdrop_path":"/b.jpg","overview":"All of it",
			"genres":[{"name":"Crimen"}],"vote_average":8.1,"vote_count":3,
			"seasons":[{"season_number":0,"episode_count":4},{"season_number":1,"episode_count":8}],
			"images":{"logos":[{"file_path":"/en.png","iso_639_1":"en","vote_average":9},
				{"file_path":"/es.svg","iso_639_1":"es","vote_average":9},
				{"file_path":"/es1.png","iso_639_1":"es","vote_average":1},
				{"file_path":"/es2.png","iso_639_1":"es","vote_average":5},
				{"file_path":"/none.png","iso_639_1":null,"vote_average":9}],
				"posters":[{"file_path":"/es.jpg","iso_639_1":"es","vote_average":9},
				{"file_path":"/p1.jpg","iso_639_1":null,"vote_average":2},
				{"file_path":"/p2.jpg","iso_639_1":null,"vote_average":5}]}}`))
	}))
	defer srv.Close()
	l, err := (&TMDB{BaseURL: srv.URL, Language: "es-MX"}).Look(context.Background(), Show, 7)
	if err != nil {
		t.Fatal(err)
	}
	if l.Plain != wideBase+"/p2.jpg" {
		t.Errorf("poster with no words %q", l.Plain)
	}
	if l.Logo != logoBase+"/es2.png" || l.Backdrop != wideBase+"/b.jpg" || l.Rating != 0 || l.Seasons != 1 || l.Year != 2021 || len(l.Genres) != 1 || l.Overview != "All of it" {
		t.Errorf("%+v", l)
	}
}

func TestShorten(t *testing.T) {
	if got := shorten("corto", 10); got != "corto" {
		t.Errorf("%q", got)
	}
	got := shorten(strings.Repeat("acción ", 60), 240)
	if !utf8.ValidString(got) || !strings.HasSuffix(got, "acción…") || utf8.RuneCountInString(got) > 241 {
		t.Errorf("%q", got)
	}
}
