package server

import (
	"context"

	"github.com/ALi3naTEd0/misalatv/internal/model"
)

// plexApp is the Plex app on Android TV / Google TV. It is read like any
// other app; a linked Plex server is optional and only adds to it.
const plexApp = "com.plexapp.android"

// plezyApp is Plezy, an open-source Plex client: the linked server sees
// what it plays just as it sees the Plex app's.
const plezyApp = "com.edde746.plezy"

// plexApps are the box apps that play from Plex.
var plexApps = []string{plexApp, plezyApp}

func isPlexApp(id string) bool { return id == plexApp || id == plezyApp }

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
	if !isPlexApp(sess.App.ID) {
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
	return s.plexItem(ctx, with[0])
}
