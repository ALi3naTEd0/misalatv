package prime

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ALi3naTEd0/couchlog/internal/model"
)

// pageFor builds a watch-history page as primevideo.com serves it: the
// data in a hydration script, the profiles in the navigation bar.
func pageFor(active, other string, titles string) string {
	return `<html><script id="dv-web-page-hydration-data" type="application/json">{"init":{"preparations":{"body":{` +
		`"sitewide":{"nav":{"profiles":{"activeProfile":{"id":"p-` + active + `","name":"` + active + `"},` +
		`"otherProfiles":[{"id":"p-` + other + `","name":"` + other + `","switchLink":{"partialURL":"/profiles/switch","query":{"pid":"p-` + other + `","csrfToken":"t"}}}]}}},` +
		`"widgets":[{"widgetType":"page-title"},{"widgetType":"watch-history","content":{"content":{"titles":[` + titles + `]}}}]}}}}</script></html>`
}

const patricia = `{"date":"November 24, 2026","titles":[{"gti":"s1","time":1795580939399,"title":{"text":"Cathedrals"},"titleType":"season",` +
	`"children":[{"gti":"e6","time":1795580939399,"title":{"text":"Episode 6: SIX"},"titleType":"episode"},` +
	`{"gti":"e5","time":1795578118020,"title":{"text":"Episode 5: FIVE"},"titleType":"episode"}]}]},` +
	`{"date":"November 20, 2026","titles":[{"gti":"m1","time":1795237492474,"title":{"text":"The Odyssey (2026)"},"titleType":"movie","children":[]}]}`

const eduardo = `{"date":"December 2, 2026","titles":[{"gti":"s2","time":1796264724000,"title":{"text":"Chasing a Killer: Gary Allen, Season 1"},"titleType":"season",` +
	`"children":[{"gti":"g1","time":1796264724000,"title":{"text":"Episode 1: Episode 1"},"titleType":"episode"}]}]}`

func TestHistoryReadsEveryProfile(t *testing.T) {
	who := "Patricia"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if c, err := r.Cookie("at-main-av"); err != nil || c.Value != "x" {
			http.Error(w, "no session", 403)
			return
		}
		switch r.URL.Path {
		case "/profiles/switch":
			if r.URL.Query().Get("csrfToken") != "t" {
				http.Error(w, "csrf", 400)
				return
			}
			// like Amazon: hops that set the profile, then the store front
			http.Redirect(w, r, "/auth/return?tpid="+r.URL.Query().Get("pid"), http.StatusFound)
		case "/auth/return":
			who = strings.TrimPrefix(r.URL.Query().Get("tpid"), "p-")
			http.Redirect(w, r, "/region/na/storefront?switchSuccess=1", http.StatusFound)
		case "/region/na/storefront":
			http.Error(w, "not for scripts", http.StatusServiceUnavailable)
		case "/settings/watch-history":
			if who == "Patricia" {
				w.Write([]byte(pageFor("Patricia", "Eduardo", patricia)))
			} else {
				w.Write([]byte(pageFor("Eduardo", "Patricia", eduardo)))
			}
		}
	}))
	defer srv.Close()
	c := &Client{BaseURL: srv.URL, Cookies: func() (map[string]string, error) { return map[string]string{"at-main-av": "x"}, nil }}
	h, err := c.History(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(h) != 4 {
		t.Fatalf("got %d: %+v", len(h), h)
	}
	if h[0].Profile != "Patricia" || h[0].EpisodeTitle != "Episode 6: SIX" || h[0].Title != "Cathedrals" || h[0].Kind != "episode" {
		t.Errorf("first: %+v", h[0])
	}
	if h[2].Kind != "movie" || h[2].Title != "The Odyssey (2026)" {
		t.Errorf("movie: %+v", h[2])
	}
	if h[3].Profile != "Eduardo" || h[3].Title != "Chasing a Killer: Gary Allen, Season 1" {
		t.Errorf("other profile: %+v", h[3])
	}
}

func TestNoHistoryOnASignInPage(t *testing.T) {
	if _, err := parsePage([]byte("<html>Sign in</html>")); err != ErrNoHistory {
		t.Fatal(err)
	}
}

func TestNames(t *testing.T) {
	for in, want := range map[string]struct {
		n string
		s int
	}{
		"The Lord of the Rings: The Rings of Power - Season 3": {"The Lord of the Rings: The Rings of Power", 3},
		"Chasing a Killer: Gary Allen, Season 1":               {"Chasing a Killer: Gary Allen", 1},
		"Cathedrals":                                           {"Cathedrals", 1},
		"Reacher – Temporada 2":                                {"Reacher", 2},
	} {
		if n, s := seriesName(in); n != want.n || s != want.s {
			t.Errorf("%q: %q %d", in, n, s)
		}
	}
	if n, name := episodeRef("Episode 5: The Lady of Lórien"); n != 5 || name != "The Lady of Lórien" {
		t.Errorf("%d %q", n, name)
	}
	if n, name := episodeRef("Episodio 12"); n != 12 || name != "" {
		t.Errorf("%d %q", n, name)
	}
	if n, y := movieName("The Odyssey (2026)"); n != "The Odyssey" || y != 2026 {
		t.Errorf("%q %d", n, y)
	}
}

// Prime dates a title when you stop it: 3 s after the box last saw it play.
func TestMatchByWhenItStopped(t *testing.T) {
	at := func(hm string) time.Time { tt, _ := time.ParseInLocation("15:04:05", hm, time.Local); return tt }
	ended := at("20:35:23")
	s := &model.Session{ID: 120, StartedAt: at("20:16:36"), LastPlayAt: at("20:25:21"), EndedAt: &ended}
	other := &model.Session{ID: 99, StartedAt: at("18:00:00"), LastPlayAt: at("18:40:00"), EndedAt: &ended}
	v := []Viewed{
		{Profile: "Eduardo", ID: "s2", EpisodeID: "g1", Kind: "episode", Time: at("20:25:24")},
		{Profile: "Patricia", ID: "s1", EpisodeID: "e6", Kind: "episode", Time: at("22:28:59")}, // another night
	}
	p := Match([]*model.Session{s, other}, v, at("20:40:00"))
	if len(p) != 1 || p[0].Session.ID != 120 || len(p[0].Viewed) != 1 || p[0].Viewed[0].EpisodeID != "g1" {
		t.Fatalf("%+v", p)
	}
}

func TestMatchTwoEpisodesInOneSession(t *testing.T) {
	base := time.Now().Add(-3 * time.Hour)
	s := &model.Session{ID: 1, StartedAt: base, LastPlayAt: base.Add(100 * time.Minute)}
	v := []Viewed{
		{ID: "s", EpisodeID: "e2", Kind: "episode", Time: base.Add(100 * time.Minute)},
		{ID: "s", EpisodeID: "e1", Kind: "episode", Time: base.Add(50 * time.Minute)},
	}
	p := Match([]*model.Session{s}, v, time.Now())
	if len(p) != 1 || len(p[0].Viewed) != 2 || p[0].Viewed[0].EpisodeID != "e1" {
		t.Fatalf("%+v", p)
	}
}
