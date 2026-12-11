package prime

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/model"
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

// fakeAmazon serves the watch history of the session's profile; the
// profile switch goes through sign-in hops that replace the session token,
// as Amazon's does, and the store front it ends on refuses scripts.
func fakeAmazon(t *testing.T) (*httptest.Server, *string, *int) {
	who, token, served := "Patricia", "x", 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if c, err := r.Cookie("at-main-av"); err != nil || c.Value != token {
			http.Redirect(w, r, "/ap/signin", http.StatusFound)
			return
		}
		switch r.URL.Path {
		case "/profiles/switch":
			if r.URL.Query().Get("csrfToken") != "t" {
				http.Error(w, "csrf", 400)
				return
			}
			http.Redirect(w, r, "/auth/return?tpid="+r.URL.Query().Get("pid"), http.StatusFound)
		case "/auth/return":
			who = strings.TrimPrefix(r.URL.Query().Get("tpid"), "p-")
			token = "y" // a new token; the old one stops working
			http.SetCookie(w, &http.Cookie{Name: "at-main-av", Value: token, Path: "/"})
			http.Redirect(w, r, "/region/na/storefront?switchSuccess=1", http.StatusFound)
		case "/region/na/storefront":
			http.Error(w, "not for scripts", http.StatusServiceUnavailable)
		case "/settings/watch-history":
			served++
			if who == "Patricia" {
				w.Write([]byte(pageFor("Patricia", "Eduardo", patricia)))
			} else {
				w.Write([]byte(pageFor("Eduardo", "Patricia", eduardo)))
			}
		}
	}))
	t.Cleanup(srv.Close)
	return srv, &who, &served
}

func savedSession(t *testing.T) string {
	path := filepath.Join(t.TempDir(), "prime-session.json")
	if err := (&Saved{Cookies: map[string]string{"at-main-av": "x"}}).Save(path); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestHistoryReadsOnlyTheSessionsProfile(t *testing.T) {
	srv, who, served := fakeAmazon(t)
	c := &Client{BaseURL: srv.URL, Cookies: func() (map[string]string, error) { return map[string]string{"at-main-av": "x"}, nil }}
	h, err := c.History(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(h) != 3 || *who != "Patricia" || *served != 1 {
		t.Fatalf("read %d, profile %s, %d pages: never switch while reading", len(h), *who, *served)
	}
	if h[0].Profile != "Patricia" || h[0].EpisodeTitle != "Episode 6: SIX" || h[0].Title != "Cathedrals" || h[0].Kind != "episode" {
		t.Errorf("first: %+v", h[0])
	}
	if h[2].Kind != "movie" || h[2].Title != "The Odyssey (2026)" {
		t.Errorf("movie: %+v", h[2])
	}
}

// Amazon renews the session token: the renewal must be saved, or the next
// start reads with a token Amazon has already dropped (signed out).
func TestRenewedTokenIsSaved(t *testing.T) {
	token := "x"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if c, err := r.Cookie("at-main-av"); err != nil || c.Value != token {
			http.Redirect(w, r, "/ap/signin", http.StatusFound)
			return
		}
		if r.URL.Path == "/settings/watch-history" {
			token = "y"
			http.SetCookie(w, &http.Cookie{Name: "at-main-av", Value: token, Path: "/"})
			w.Write([]byte(pageFor("Eduardo", "Patricia", eduardo)))
		}
	}))
	defer srv.Close()
	path := savedSession(t)
	c := &Client{BaseURL: srv.URL, Cookies: SessionCookies(path), SessionPath: path}
	if _, err := c.History(context.Background()); err != nil {
		t.Fatal(err)
	}
	if s, _ := LoadSaved(path); s.Cookies["at-main-av"] != "y" {
		t.Fatalf("renewal not saved: %+v", s)
	}
	c2 := &Client{BaseURL: srv.URL, Cookies: SessionCookies(path), SessionPath: path}
	if h, err := c2.History(context.Background()); err != nil || len(h) != 1 || h[0].Profile != "Eduardo" {
		t.Fatalf("after a restart: %+v %v", h, err)
	}
}

// With several profiles nobody has confirmed, the dashboard asks which
// one the TV uses; choosing it in the window, a lone profile or the same
// one confirmed before count as confirmed.
func TestWhenTheProfileIsConfirmed(t *testing.T) {
	srv, _, _ := fakeAmazon(t)
	read := func() *Client {
		c := &Client{BaseURL: srv.URL, Cookies: func() (map[string]string, error) { return map[string]string{"at-main-av": "x"}, nil }}
		if _, err := c.History(context.Background()); err != nil {
			t.Fatal(err)
		}
		return c
	}
	now := time.Now()
	s := newSaved(nil, read(), nil, false, now)
	if s.Profile != "Patricia" || len(s.Profiles) != 2 || s.Confirmed {
		t.Fatalf("two profiles, none chosen: %+v", s)
	}
	if s := newSaved(nil, read(), nil, true, now); !s.Confirmed {
		t.Error("chosen in the window")
	}
	if s := newSaved(nil, read(), &Saved{Profile: "Patricia", Confirmed: true}, false, now); !s.Confirmed {
		t.Error("reconnect on the profile you confirmed")
	}
	if s := newSaved(nil, read(), &Saved{Profile: "Eduardo", Confirmed: true}, false, now); s.Confirmed {
		t.Error("reconnect landed on another profile: ask again")
	}
	refused := &Client{} // nothing read: keep what was known
	if s := newSaved(nil, refused, &Saved{Profile: "Eduardo", Profiles: []string{"Eduardo", "Patricia"}, Confirmed: true}, false, now); s.Profile != "Eduardo" || !s.Confirmed {
		t.Errorf("Amazon refused at connect: %+v", s)
	}
}

func TestRefusedAndSignedOut(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("x") == "out" {
			http.Redirect(w, r, "/ap/signin", http.StatusFound)
			return
		}
		if r.URL.Path == "/ap/signin" {
			w.Write([]byte("sign in"))
			return
		}
		http.Error(w, "robot?", http.StatusServiceUnavailable)
	}))
	defer srv.Close()
	c := &Client{BaseURL: srv.URL, Cookies: func() (map[string]string, error) { return map[string]string{"at-main-av": "x"}, nil }}
	if _, err := c.History(context.Background()); !errors.Is(err, ErrRefused) {
		t.Errorf("503: %v", err)
	}
	if _, err := c.get(context.Background(), "/settings/watch-history?x=out"); !errors.Is(err, ErrSignedOut) {
		t.Errorf("sign-in page: %v", err)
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

// Two reads in a row are what Amazon refused: the paced read says "too
// soon" and the dashboard uses what the last read said.
func TestPacedReadAndLast(t *testing.T) {
	srv, _, served := fakeAmazon(t)
	c := &Client{BaseURL: srv.URL, Cookies: func() (map[string]string, error) { return map[string]string{"at-main-av": "x"}, nil }}
	if _, _, _, ok := c.Last(); ok {
		t.Fatal("nothing read yet")
	}
	if _, err := c.HistoryPaced(context.Background()); err != nil {
		t.Fatal(err)
	}
	if _, err := c.HistoryPaced(context.Background()); !errors.Is(err, ErrTooSoon) {
		t.Fatalf("second read right after: %v", err)
	}
	active, profiles, _, ok := c.Last()
	if !ok || active != "Patricia" || len(profiles) != 2 || *served != 1 {
		t.Fatalf("%v %q %v, %d pages", ok, active, profiles, *served)
	}
}

// Callers asking together (the identify loop, the phone app, the
// dashboard) make one request: the others find the page just read.
func TestPacedReadsTogetherAskOnce(t *testing.T) {
	srv, _, served := fakeAmazon(t)
	path := savedSession(t)
	c := &Client{Cookies: SessionCookies(path), SessionPath: path, BaseURL: srv.URL}
	var wg sync.WaitGroup
	for range 5 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			c.HistoryPaced(context.Background())
		}()
	}
	wg.Wait()
	if *served != 1 {
		t.Errorf("%d requests to Amazon, want 1", *served)
	}
}

// handlerTransport serves every host from h, so a test can be Prime Video
// and Amazon's site at once.
type handlerTransport struct{ h http.Handler }

func (t handlerTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	w := httptest.NewRecorder()
	in := r.Clone(r.Context())
	in.Host = r.URL.Host // the mux matches the host the request goes to
	t.h.ServeHTTP(w, in)
	resp := w.Result()
	resp.Request = r
	return resp, nil
}

// Prime's own token runs out and Prime sends the session through Amazon's
// site, which renews it with its own cookies, as in a browser; without
// them the hop ends on the sign-in page.
func TestTokenRenewedThroughAmazonsSite(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("www.primevideo.com/settings/watch-history", func(w http.ResponseWriter, r *http.Request) {
		if c, err := r.Cookie("at-main-av"); err != nil || c.Value != "fresh" {
			http.Redirect(w, r, "https://www.amazon.com.mx/ap/auth", http.StatusFound)
			return
		}
		w.Write([]byte(pageFor("Eduardo", "Patricia", eduardo)))
	})
	mux.HandleFunc("www.primevideo.com/auth/return", func(w http.ResponseWriter, r *http.Request) {
		http.SetCookie(w, &http.Cookie{Name: "at-main-av", Value: "fresh", Path: "/", Domain: "primevideo.com"})
		http.Redirect(w, r, "/settings/watch-history", http.StatusFound)
	})
	mux.HandleFunc("www.amazon.com.mx/ap/auth", func(w http.ResponseWriter, r *http.Request) {
		if c, err := r.Cookie("at-acbmx"); err != nil || c.Value != "a1" {
			http.Redirect(w, r, "/ap/signin", http.StatusFound)
			return
		}
		http.SetCookie(w, &http.Cookie{Name: "at-acbmx", Value: "a2", Path: "/", Domain: "amazon.com.mx"})
		http.Redirect(w, r, "https://www.primevideo.com/auth/return", http.StatusFound)
	})
	mux.HandleFunc("www.amazon.com.mx/ap/signin", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("sign in")) })

	for _, withSite := range []bool{false, true} {
		path := filepath.Join(t.TempDir(), "prime-session.json")
		s := &Saved{Cookies: map[string]string{"at-main-av": "old", "x-main-av": "x"}}
		if withSite {
			s.Sites = map[string]map[string]string{"amazon.com.mx": {"at-acbmx": "a1"}}
		}
		if err := s.Save(path); err != nil {
			t.Fatal(err)
		}
		c := &Client{Cookies: SessionCookies(path), SessionPath: path, HTTP: &http.Client{Transport: handlerTransport{mux}}}
		_, err := c.History(context.Background())
		if !withSite {
			if !errors.Is(err, ErrSignedOut) {
				t.Errorf("without Amazon's site: %v, want signed out", err)
			}
			// the next sign-in covers the site that renews it
			if got, _ := LoadSaved(path); got.RenewSite != "amazon.com.mx" {
				t.Errorf("renew site %q, want amazon.com.mx", got.RenewSite)
			}
			continue
		}
		if err != nil {
			t.Fatalf("with Amazon's site: %v", err)
		}
		got, _ := LoadSaved(path)
		if got.Cookies["at-main-av"] != "fresh" || got.Sites["amazon.com.mx"]["at-acbmx"] != "a2" {
			t.Errorf("saved %v / %v, want the renewed tokens", got.Cookies["at-main-av"], got.Sites)
		}
	}
}

func TestHomeSite(t *testing.T) {
	for c, want := range map[string]string{"MX": "amazon.com.mx", "us": "amazon.com", "AT": "amazon.de", "ZZ": ""} {
		if got := HomeSite(c); got != want {
			t.Errorf("%s: %q, want %q", c, got, want)
		}
	}
}
