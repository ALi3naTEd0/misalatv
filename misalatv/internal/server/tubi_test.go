package server

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/config"
	"github.com/ALi3naTEd0/misalatv/internal/identify"
	"github.com/ALi3naTEd0/misalatv/internal/model"
	"github.com/ALi3naTEd0/misalatv/internal/store"
)

type tubiCatalog struct{ catalog }

func (tubiCatalog) Search(_ context.Context, q string) ([]identify.Title, error) {
	if q == "Hoarders" {
		return []identify.Title{{Kind: identify.Show, TMDB: 30946, Title: "Hoarders"}}, nil
	}
	return nil, nil
}
func (tubiCatalog) Get(_ context.Context, k identify.Kind, id int) (identify.Title, error) {
	if k == identify.Movie {
		return identify.Title{Kind: k, TMDB: id, Title: "Legend of Everfree", Year: 2016, Runtime: 73}, nil
	}
	return identify.Title{Kind: k, TMDB: id, Title: "Hoarders", Year: 2009, Runtime: 60,
		Seasons: []identify.Season{{Number: 1, Episodes: 2}}}, nil
}
func (tubiCatalog) Season(context.Context, int, int) ([]identify.Episode, error) {
	return []identify.Episode{{Number: 1, Name: "Jennifer & Ron/Jill", Runtime: 60}, {Number: 2, Name: "Linda & Steven", Runtime: 60}}, nil
}
func (tubiCatalog) Find(_ context.Context, id, _ string) ([]identify.Title, error) {
	if id == "tt5474644" {
		return []identify.Title{{Kind: identify.Movie, TMDB: 397422}}, nil
	}
	return nil, nil
}

// Tubi's app names the episode and not its show: a new one is found by the
// number it publishes (Hoarders, 2026-12-28).
func TestTubiByItsNumber(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/tv-shows/200031883":
			fmt.Fprint(w, `<meta property="og:title" content="Hoarders S01:E01 - Jennifer and Ron/Jill"/><script type="application/ld+json">{"@graph":[{"@type":"TVEpisode","name":"S01:E01 - Jennifer and Ron/Jill","duration":"PT44M44S"}]}</script>`)
		case "/tv-shows/100032447":
			fmt.Fprint(w, `<script type="application/ld+json">{"@graph":[{"@type":"Movie","name":"Legend of Everfree","duration":"PT1H13M11S","sameAs":["https://www.imdb.com/title/tt5474644/"]}]}</script>`)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	for _, c := range []struct {
		name, title string
		id          int64
		tmdb        int
		length      time.Duration
	}{
		{"episode", "S01:E01 - Jennifer and Ron/Jill", 200031883, 30946, 44*time.Minute + 44*time.Second},
		{"film", "Legend of Everfree", 100032447, 397422, 73*time.Minute + 11*time.Second},
		{"the number of the one before", "S01:E02 - Linda and Steven", 200031883, 0, 0},
		{"no number", "S01:E01 - Jennifer and Ron/Jill", 0, 0, 0},
		{"unknown number", "S01:E01 - Jennifer and Ron/Jill", 7, 0, 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			ctx := context.Background()
			st, err := store.Open(ctx, filepath.Join(t.TempDir(), "c.db"))
			if err != nil {
				t.Fatal(err)
			}
			defer st.Close()
			dev, _ := st.EnsureDevice(ctx, store.LocalUserID, "androidtv", "box", "box")
			s := &Server{Config: &config.Config{}, Store: st, DataDir: t.TempDir(), Log: slog.New(slog.NewTextHandler(io.Discard, nil)),
				Ident: &identify.Identifier{Catalog: tubiCatalog{}, Aliases: st, History: st}}
			s.tubi.site.URL = srv.URL
			app := model.App{ID: "com.tubitv", Name: "Tubi"}
			o := s.fromTubi(ctx, model.Observation{DeviceID: dev, App: app, ContentID: c.id, Hint: model.Hint{Title: c.title}})
			if got := o.Duration; (got == nil) != (c.length == 0) || (got != nil && *got != c.length) {
				t.Errorf("length %v", got)
			}
			sess, err := st.StartSession(ctx, dev, app, c.title, time.Now())
			if err != nil {
				t.Fatal(err)
			}
			st.SetHint(ctx, sess.ID, o.Hint)
			sess, _ = st.Session(ctx, sess.ID)
			if err := s.autoIdentify(ctx, sess); err != nil {
				t.Fatal(err)
			}
			its, _ := st.Items(ctx, sess.ID)
			switch {
			case c.tmdb == 0 && len(its) == 0:
			case c.tmdb != 0 && len(its) == 1 && its[0].TMDB == c.tmdb && !its[0].Guessed:
			default:
				t.Errorf("items %+v", its)
			}
		})
	}
}
