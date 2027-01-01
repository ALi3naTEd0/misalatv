package server

import (
	"context"
	"slices"
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/engine"
	"github.com/ALi3naTEd0/misalatv/internal/model"
	"github.com/ALi3naTEd0/misalatv/internal/presence"
	"github.com/ALi3naTEd0/misalatv/internal/source/plex"
	"github.com/ALi3naTEd0/misalatv/internal/store"
)

type deviceTracker struct {
	id      int64
	host    string
	kind    string
	name    string
	keyFile string
	test    bool // in test mode: kept apart, never sent nor shown on Discord
	tr      *engine.Tracker
}

// notShownOnTV are apps the TV status skips: music.
var notShownOnTV = map[string]bool{"com.spotify.tv.android": true, "com.google.android.youtube.tvmusic": true}

// presenceLoop updates the Discord status every five seconds: the box
// first, then Plex on any device.
func (s *Server) presenceLoop(ctx context.Context, r *presence.Runner, px *plex.Client) {
	defer r.Close()
	for {
		// read each time: devices added from the dashboard join without a restart
		trackers := s.deviceTrackers()
		order := filterKind(trackers, playerKinds...)
		r.Show(s.nowPlaying(ctx, order, px), time.Now())
		select {
		case <-ctx.Done():
			r.Show(nil, time.Now())
			return
		case <-time.After(5 * time.Second):
		}
	}
}

// playerKinds are the devices whose plays Discord shows and Live follows:
// the box read by ADB, the TV's and the phone's own apps, the TV MiSalaTV
// itself runs on, and browsers. Each new kind goes here: the phone and the
// TV app were left out when they came (2026-12-10), and "local" until 2026-12-23.
var playerKinds = []string{"androidtv", "tvapp", "local", "phoneapp", "browser", "player"}

// filterKind keeps the devices of one kind that are yours: a device in test
// mode is never shown on Discord nor followed live by Trakt or Simkl.
func filterKind(ts []deviceTracker, kinds ...string) []deviceTracker {
	var out []deviceTracker
	for _, t := range ts {
		if slices.Contains(kinds, t.kind) && !t.test {
			out = append(out, t)
		}
	}
	return out
}

// nowPlaying is what the Discord status shows, or nil: what plays on any
// device or on Plex before anything paused (a browser tab left paused
// does not hide the TV), and a pause only while its session is open.
func (s *Server) nowPlaying(ctx context.Context, order []deviceTracker, px *plex.Client) *presence.Now {
	var paused *presence.Now
	for _, d := range order {
		o, sess := d.tr.Last()
		if o.App.ID == "" || notShownOnTV[o.App.ID] || (o.State != model.StatePlaying && o.State != model.StatePaused) {
			continue
		}
		if isPlexApp(o.App.ID) && s.plexServerSees(ctx) {
			continue // the linked server tells it, with exact IDs
		}
		if o.State == model.StatePaused && (sess == nil || paused != nil) {
			continue // a pause whose session closed, or not the first one
		}
		n := &presence.Now{App: o.App, State: o.State, Hint: o.Hint, Position: o.Position}
		if sess != nil {
			n.Played = sess.Played
			if its, err := s.Store.Items(ctx, sess.ID); err == nil && len(its) > 0 {
				n.Item = &its[len(its)-1]
			}
		}
		if o.State == model.StatePlaying {
			return n
		}
		paused = n
	}
	if pn := s.plexPresence(ctx, px); pn != nil && (pn.State == model.StatePlaying || paused == nil) {
		return pn
	}
	return paused
}

// plexPresence is what your Plex server says plays, or nil.
func (s *Server) plexPresence(ctx context.Context, px *plex.Client) *presence.Now {
	if px == nil {
		return nil
	}
	now := s.plexShowing(ctx)
	if len(now) == 0 {
		return nil
	}
	p := now[0]
	it := &model.Item{Identity: p.Identity, RuntimeMinutes: int(p.Duration.Minutes())}
	if s.Ident != nil && (it.TMDB != 0 || it.IMDb != "") {
		it.Poster = s.Ident.Poster(ctx, *it)
	}
	off := p.Offset
	return &presence.Now{App: model.App{ID: "plex", Name: "Plex"}, State: p.State, Item: it, Position: &off, Device: p.Device}
}

// openMine is your newest open session in these apps (Netflix's): a test
// device's never matches your account's activity.
func (s *Server) openMine(ctx context.Context, apps []string, before time.Time) (*model.Session, error) {
	sess, err := s.Store.OpenIn(ctx, apps, before)
	if err != nil || sess == nil || sess.UserID != store.LocalUserID {
		return nil, err
	}
	return sess, nil
}
