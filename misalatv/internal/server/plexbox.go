package server

import (
	"context"

	"github.com/ALi3naTEd0/misalatv/internal/identify"
	"github.com/ALi3naTEd0/misalatv/internal/model"
)

// plexApp is the Plex app on Android TV / Google TV. It is read like any
// other app; a linked Plex server is optional and only adds to it.
const plexApp = "com.plexapp.android"

// plexServerSees says whether a linked Plex server reports a play now. While
// it does, the live views (dashboard, Discord, Live scrobble) use the
// server's play, which has exact IDs, instead of the box's.
func (s *Server) plexServerSees(ctx context.Context) bool {
	return len(s.plexShowing(ctx)) > 0
}

// plexOnBox identifies a Plex session from the box with what the linked
// server plays now, when exactly one play with IDs is going: the server
// knows the title for sure, the box only shows its name. nil = no server,
// nothing playing there, or more than one play (which one is the box's is
// unknown).
func (s *Server) plexOnBox(ctx context.Context, sess *model.Session) *model.Item {
	if sess.App.ID != plexApp {
		return nil
	}
	var with []model.Identity
	for _, n := range s.plexShowing(ctx) {
		if n.Identity.TMDB != 0 || n.Identity.IMDb != "" || n.Identity.TVDB != 0 {
			with = append(with, n.Identity)
		}
	}
	if len(with) != 1 {
		return nil
	}
	id := with[0]
	if s.Ident != nil && id.TMDB != 0 {
		kind := identify.Movie
		if id.Kind == model.KindEpisode {
			kind = identify.Show
		}
		if it, err := s.Ident.Item(ctx, kind, id.TMDB, id.Season, id.Episode); err == nil {
			return &it
		}
	}
	return &model.Item{Identity: id}
}
