package server

import (
	"context"
	"testing"
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/model"
	"github.com/ALi3naTEd0/misalatv/internal/prime"
	"github.com/ALi3naTEd0/misalatv/internal/store"
)

// A name Prime's history gives and no catalog has stays on the viewing.
func TestPrimeHintKeepsTheName(t *testing.T) {
	s, _ := setupServer(t)
	ctx := context.Background()
	dev, _ := s.Store.EnsureDevice(ctx, store.LocalUserID, "androidtv", "Mi Box", "")
	hint := func(app string, was model.Hint, v prime.Viewed) model.Hint {
		sess, err := s.Store.StartSession(ctx, dev, model.App{ID: app, Name: "Prime Video"}, "", time.Now())
		if err != nil {
			t.Fatal(err)
		}
		if was.Title != "" {
			s.Store.SetHint(ctx, sess.ID, was)
			sess.Hint = was
		}
		s.Store.CloseSession(ctx, sess.ID, 0, 0) // the history may name it once it ended
		s.primeHint(ctx, sess, v)
		got, err := s.Store.Session(ctx, sess.ID)
		if err != nil {
			t.Fatal(err)
		}
		return got.Hint
	}
	film := prime.Viewed{Kind: "movie", Title: "Christmas Killers"}
	if h := hint(prime.Apps[0], model.Hint{}, film); h.Title != "Christmas Killers" || h.Subtitle != "" {
		t.Errorf("film: %+v", h)
	}
	ep := prime.Viewed{Kind: "episode", Title: "Show - Season 3", EpisodeTitle: "Episode 6: SIX"}
	if h := hint(prime.Apps[0], model.Hint{}, ep); h.Title != "Episode 6: SIX" || h.Subtitle != "Show - Season 3" || h.Episode != 0 {
		t.Errorf("episode: %+v", h)
	}
	if h := hint("web.primevideo", model.Hint{Title: "From the page"}, film); h.Title != "From the page" {
		t.Errorf("browser: %+v", h)
	}
}

// Amazon is not asked again about a viewing it already answered for.
func TestPrimeSettled(t *testing.T) {
	now := time.Now()
	ended := now.Add(-2 * time.Hour)
	named := model.Hint{Title: "Christmas Killers"}
	tv, web := model.App{ID: prime.Apps[0]}, model.App{ID: "web.primevideo"}
	for name, c := range map[string]struct {
		s    model.Session
		read time.Time
		want bool
	}{
		"plays, no name yet":           {model.Session{App: tv, LastPlayAt: now}, now.Add(-2 * time.Minute), false},
		"plays, named":                 {model.Session{App: tv, Hint: named, LastPlayAt: now}, now.Add(-2 * time.Minute), true},
		"plays, named a while ago":     {model.Session{App: tv, Hint: named, LastPlayAt: now}, now.Add(-time.Hour), true},
		"ended, named, read since":     {model.Session{App: tv, Hint: named, LastPlayAt: ended, EndedAt: &ended}, ended.Add(6 * time.Minute), true},
		"ended, named, read before":    {model.Session{App: tv, Hint: named, LastPlayAt: ended, EndedAt: &ended}, ended.Add(-time.Minute), false},
		"ended, unnamed, read soon":    {model.Session{App: tv, LastPlayAt: ended, EndedAt: &ended}, ended.Add(10 * time.Minute), false},
		"ended, unnamed, long since":   {model.Session{App: tv, LastPlayAt: ended, EndedAt: &ended}, ended.Add(31 * time.Minute), true},
		"browser: the page's own name": {model.Session{App: web, Hint: named, LastPlayAt: now}, now.Add(-2 * time.Minute), false},
	} {
		if got := primeSettled(&c.s, c.read); got != c.want {
			t.Errorf("%s: %v", name, got)
		}
	}
}
