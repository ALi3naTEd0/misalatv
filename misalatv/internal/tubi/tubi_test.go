package tubi

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// The parts of Tubi's pages that are read (2026-12-28).
const (
	episodePage = `<meta property="og:title" content="Hoarders S01:E01 - Jennifer &amp; Ron/Jill" data-tubi-ssr=""/>
<script type="application/ld+json" data-tubi-ssr="">{"@context":"https://schema.org","@graph":[{"@type":"WebPage","name":"Hoarders S01:E01 - Jennifer & Ron/Jill"},{"@type":"BreadcrumbList","sameAs":3},{"@type":"TVEpisode","name":"S01:E01 - Jennifer & Ron/Jill","duration":"PT44M44S"}]}</script>`
	filmPage = `<meta property="og:title" content="Legend of Everfree (2016)"/>
<script type="application/ld+json">{"@graph":[{"@type":"Movie","name":"Legend of Everfree","duration":"PT1H13M11S","sameAs":["https://www.imdb.com/title/tt5474644/"]}]}</script>`
)

func TestTitle(t *testing.T) {
	asked := map[string]int{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked[r.URL.Path]++
		switch r.URL.Path {
		case "/tv-shows/1":
			fmt.Fprint(w, episodePage)
		case "/tv-shows/2": // a film's number is sent on to its page
			http.Redirect(w, r, "/movies/2/legend", http.StatusFound)
		case "/movies/2/legend":
			fmt.Fprint(w, filmPage)
		case "/tv-shows/4":
			w.WriteHeader(http.StatusServiceUnavailable)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	s := &Site{URL: srv.URL}
	ctx := context.Background()

	ep, err := s.Title(ctx, 1)
	if err != nil || ep == nil || ep.Film || ep.Show != "Hoarders" || ep.Length != 44*time.Minute+44*time.Second {
		t.Fatalf("episode %+v %v", ep, err)
	}
	if !ep.Is("S01:E01 - Jennifer & Ron/Jill") || ep.Is("S01:E02 - Linda and Steven") || ep.Is("") {
		t.Error("the page is of its own title alone")
	}
	film, err := s.Title(ctx, 2)
	if err != nil || film == nil || !film.Film || film.IMDb != "tt5474644" || film.Length != 73*time.Minute+11*time.Second {
		t.Fatalf("film %+v %v", film, err)
	}
	if x, err := s.Title(ctx, 3); x != nil || err != nil {
		t.Errorf("unknown number: %+v %v", x, err)
	}
	if x, err := s.Title(ctx, 4); x != nil || err == nil {
		t.Errorf("site down: %+v %v", x, err)
	}
	// Each is asked for once; a site that is down is left alone for minutes.
	for id := int64(1); id <= 4; id++ {
		if _, err := s.Title(ctx, id); err != nil {
			t.Errorf("%d again: %v", id, err)
		}
	}
	for p, n := range asked {
		if n != 1 {
			t.Errorf("%s asked %d times", p, n)
		}
	}
	var none *Title
	if none.Is("x") {
		t.Error("no page is of nothing")
	}
}
