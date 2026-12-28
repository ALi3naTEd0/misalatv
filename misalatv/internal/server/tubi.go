package server

import (
	"context"
	"sync"

	"github.com/ALi3naTEd0/misalatv/internal/identify"
	"github.com/ALi3naTEd0/misalatv/internal/model"
	"github.com/ALi3naTEd0/misalatv/internal/tubi"
)

// tubiPages is what Tubi's site said of what plays in its TV app, which
// publishes an episode's name without its show.
type tubiPages struct {
	site tubi.Site
	mu   sync.Mutex
	on   map[int64]tubiTitle // by device
}

type tubiTitle struct {
	name string // the title the app published
	page *tubi.Title
}

// fromTubi looks up what Tubi's app plays by the number it publishes, once
// per title, and adds its exact length.
func (s *Server) fromTubi(ctx context.Context, o model.Observation) model.Observation {
	if o.App.ID != tubi.App || o.ContentID == 0 || o.Hint.Title == "" {
		return o
	}
	t, err := s.tubi.site.Title(ctx, o.ContentID)
	if err != nil && ctx.Err() == nil {
		s.Log.Warn("tubitv.com", "title", o.Hint.Title, "err", err)
	}
	if !t.Is(o.Hint.Title) {
		return o // not known, or still the number of the title before
	}
	s.tubi.mu.Lock()
	if s.tubi.on == nil {
		s.tubi.on = map[int64]tubiTitle{}
	}
	s.tubi.on[o.DeviceID] = tubiTitle{o.Hint.Title, t}
	s.tubi.mu.Unlock()
	if o.Duration == nil && t.Length > 0 {
		d := t.Length
		o.Duration = &d
	}
	return o
}

// onTubi is what Tubi's site says of a session, nil when it does not.
func (s *Server) onTubi(sess *model.Session) *tubi.Title {
	if sess.App.ID != tubi.App {
		return nil
	}
	s.tubi.mu.Lock()
	defer s.tubi.mu.Unlock()
	if t := s.tubi.on[sess.DeviceID]; t.name == sess.Hint.Title {
		return t.page
	}
	return nil
}

// tubiFilm is the film a session is by the IMDb id on its Tubi page.
func (s *Server) tubiFilm(ctx context.Context, sess *model.Session) (*model.Item, error) {
	t := s.onTubi(sess)
	if t == nil || !t.Film || t.IMDb == "" || s.Ident == nil {
		return nil, nil
	}
	found, err := s.Ident.Catalog.Find(ctx, t.IMDb, "imdb_id")
	if err != nil {
		return nil, err
	}
	for _, f := range found {
		if f.Kind == identify.Movie {
			it, err := s.Ident.Item(ctx, identify.Movie, f.TMDB, 0, 0)
			if err != nil {
				return nil, err
			}
			return &it, nil
		}
	}
	return nil, nil
}
