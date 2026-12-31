package server

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/config"
	"github.com/ALi3naTEd0/misalatv/internal/identify"
	"github.com/ALi3naTEd0/misalatv/internal/model"
	"github.com/ALi3naTEd0/misalatv/internal/netflix"
	"github.com/ALi3naTEd0/misalatv/internal/store"
)

// A session with no entry of its own is the title before it only when its
// bookmark moved meanwhile (2026-12-31: a new title was taken for the last).
func TestNetflixPlayedAgain(t *testing.T) {
	start := time.Now().Add(-8 * time.Minute)
	for name, c := range map[string]struct {
		bookmark time.Time
		played   time.Duration
		want     int
	}{
		"stopped two minutes before": {start.Add(-2 * time.Minute), 7 * time.Minute, 0},
		"stopped seconds before":     {start.Add(-6 * time.Second), 7 * time.Minute, 0},
		"plays again":                {start.Add(7 * time.Minute), 7 * time.Minute, 1},
		"played again for a moment":  {start.Add(time.Minute), time.Minute, 1},
		"Netflix gives no bookmark":  {time.UnixMilli(0), 7 * time.Minute, 1},
	} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/settings/viewed/" {
				io.WriteString(w, `<script>netflix.reactContext = {"models":{"userInfo":{"data":{"name":"Me","authURL":"a","userGuid":"GUID1"}},"serverDefs":{"data":{"BUILD_IDENTIFIER":"v1"}}}}</script>`)
				return
			}
			fmt.Fprintf(w, `{"video":{"id":10,"type":"show","title":"High Korea","seasons":[{"seq":1,"episodes":[{"id":11,"seq":1,"bookmark":{"watchedDate":%d,"offset":668}}]}]}}`, c.bookmark.UnixMilli())
		}))
		s := &Server{Log: slog.New(slog.NewTextHandler(io.Discard, nil))}
		cl := &netflix.Client{BaseURL: srv.URL, Cookies: func() (map[string]string, string, error) {
			return map[string]string{"NetflixId": "abc"}, "test", nil
		}}
		got := s.netflixPlayed(t.Context(), cl, []netflix.Pair{{
			Session: &model.Session{ID: 1, StartedAt: start, LastPlayAt: start.Add(c.played)},
			Viewed:  netflix.Viewed{MovieID: 11, Series: 10, Title: "High Korea"}}})
		srv.Close()
		if len(got) != c.want {
			t.Errorf("%s: %d kept, want %d", name, len(got), c.want)
		}
	}
}

type netflixCatalog struct{ catalog }

var (
	highKorea  = identify.Title{Kind: identify.Show, TMDB: 1, Title: "High Korea", Year: 2026, Seasons: []identify.Season{{Number: 1, Episodes: 3}}}
	antisocial = identify.Title{Kind: identify.Movie, TMDB: 2, Title: "The Antisocial Network: Memes to Mayhem", Year: 2024, Runtime: 86}
)

func (netflixCatalog) Search(_ context.Context, q string) ([]identify.Title, error) {
	return []identify.Title{highKorea, antisocial}, nil
}
func (netflixCatalog) Get(_ context.Context, k identify.Kind, _ int) (identify.Title, error) {
	if k == identify.Show {
		return highKorea, nil
	}
	return antisocial, nil
}
func (netflixCatalog) Season(context.Context, int, int) ([]identify.Episode, error) {
	return []identify.Episode{{Number: 1, Name: "Telegram", Runtime: 71}}, nil
}

// The whole way, as on 2026-12-31: a series stopped, a film started right
// after, and Netflix lists the film only later.
func TestNetflixNewTitleListedLate(t *testing.T) {
	ctx, now := t.Context(), time.Now()
	seriesAt, filmAt := now.Add(-20*time.Minute), now.Add(-8*time.Minute)
	setup := func(t *testing.T, listed *bool, filmMoved time.Time) (*Server, *netflix.Client, *model.Session) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch {
			case r.URL.Path == "/settings/viewed/":
				io.WriteString(w, `<script>netflix.reactContext = {"models":{"userInfo":{"data":{"name":"Me","authURL":"a","userGuid":"GUID1"}},"serverDefs":{"data":{"BUILD_IDENTIFIER":"v1"}}}}</script>`)
			case strings.HasPrefix(r.URL.Path, "/api/aui/pathEvaluator"):
				film := ""
				if *listed {
					film = fmt.Sprintf(`{"movieID":20,"title":"The Antisocial Network: Memes to Mayhem","date":%d},`, filmAt.Add(-3*time.Second).UnixMilli())
				}
				fmt.Fprintf(w, `{"jsonGraph":{"aui":{"viewingActivity":{"value":{"viewedItems":[%s{"movieID":11,"series":10,"seriesTitle":"High Korea","title":"High Korea","date":%d}]}}}}}`, film, seriesAt.UnixMilli())
			case r.URL.Query().Get("movieid") == "10":
				fmt.Fprintf(w, `{"video":{"id":10,"type":"show","title":"High Korea","year":2026,"seasons":[{"seq":1,"episodes":[{"id":11,"seq":1,"runtime":4260,"bookmark":{"watchedDate":%d,"offset":668}}]}]}}`, filmAt.Add(-8*time.Second).UnixMilli())
			case r.URL.Query().Get("movieid") == "20":
				fmt.Fprintf(w, `{"video":{"id":20,"type":"movie","title":"The Antisocial Network: Memes to Mayhem","year":2024,"runtime":5160,"bookmark":{"watchedDate":%d,"offset":440}}}`, filmMoved.UnixMilli())
			}
		}))
		t.Cleanup(srv.Close)
		st, err := store.Open(ctx, filepath.Join(t.TempDir(), "c.db"))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { st.Close() })
		dev, _ := st.EnsureDevice(ctx, store.LocalUserID, "androidtv", "TV", "")
		app := model.App{ID: "com.netflix.ninja", Name: "Netflix"}
		first, _ := st.StartSession(ctx, dev, app, "", seriesAt)
		st.Touch(ctx, first.ID, seriesAt.Add(11*time.Minute), 11*time.Minute, true)
		st.CloseSession(ctx, first.ID, time.Minute, time.Minute)
		st.Identify(ctx, first.ID, []model.Item{highKoreaE1}, nil, now)
		film, err := st.StartSession(ctx, dev, app, "", filmAt)
		if err != nil {
			t.Fatal(err)
		}
		st.Touch(ctx, film.ID, now, 7*time.Minute, true)
		st.SetPosition(ctx, film.ID, 7*time.Minute)
		s := &Server{Store: st, Config: &config.Config{}, Log: slog.New(slog.NewTextHandler(io.Discard, nil)),
			Ident: &identify.Identifier{Catalog: netflixCatalog{}}}
		return s, &netflix.Client{BaseURL: srv.URL, Cookies: func() (map[string]string, string, error) {
			return map[string]string{"NetflixId": "abc"}, "test", nil
		}}, film
	}
	is := func(t *testing.T, s *Server, c *netflix.Client, film *model.Session, want string) {
		t.Helper()
		if _, err := s.IdentifyNetflix(ctx, c); err != nil {
			t.Fatal(err)
		}
		items, _ := s.Store.Items(ctx, film.ID)
		got := ""
		if len(items) == 1 {
			got = items[0].Title
		}
		if got != want {
			t.Errorf("the session is %q (%d items), want %q", got, len(items), want)
		}
		if open, _ := s.openMine(ctx, netflix.Apps, time.Now().Add(time.Minute)); open == nil || open.ID != film.ID {
			t.Error("the session was split")
		}
	}

	t.Run("waits, then knows it", func(t *testing.T) {
		listed := false
		s, c, film := setup(t, &listed, now)
		is(t, s, c, film, "")
		listed = true // a quick look, seconds later
		is(t, s, c, film, antisocial.Title)
	})
	t.Run("a wrong guess is put right", func(t *testing.T) {
		listed := false
		s, c, film := setup(t, &listed, now)
		s.Store.Identify(ctx, film.ID, []model.Item{highKoreaE1}, nil, now)
		is(t, s, c, film, highKorea.Title)
		listed = true
		is(t, s, c, film, antisocial.Title)
	})
	t.Run("what you chose stays", func(t *testing.T) {
		listed := true
		s, c, film := setup(t, &listed, now)
		s.Store.Identify(ctx, film.ID, []model.Item{{Identity: model.Identity{Kind: model.KindMovie, Title: "Mine", TMDB: 3}}}, nil, now)
		is(t, s, c, film, "Mine")
	})
	t.Run("a film left at once, back to the series", func(t *testing.T) {
		listed := true
		s, c, film := setup(t, &listed, filmAt.Add(-2*time.Second))
		s.Store.Identify(ctx, film.ID, []model.Item{highKoreaE1}, nil, now)
		is(t, s, c, film, highKorea.Title)
	})
}

var highKoreaE1 = model.Item{Identity: model.Identity{Kind: model.KindEpisode, Title: "High Korea", TMDB: 1, Season: 1, Episode: 1}}
