package server

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/model"
	"github.com/ALi3naTEd0/misalatv/internal/netflix"
	"github.com/ALi3naTEd0/misalatv/internal/prime"
	"github.com/ALi3naTEd0/misalatv/internal/store"
)

// appLength is how long the app says what plays in an open session is, 0
// when it does not say.
func (s *Server) appLength(sess *model.Session) time.Duration {
	for _, d := range s.deviceTrackers() {
		if o, cur := d.tr.Last(); cur != nil && cur.ID == sess.ID && o.Duration != nil && !o.Ad && o.Hint.Title == sess.Hint.Title {
			return *o.Duration
		}
	}
	return 0
}

// autoIdentify identifies a session from what its device published, when
// identify.Auto is sure. A session that already has items is left alone.
// The error is a failed lookup, worth trying again; "no sure match" is nil.
func (s *Server) autoIdentify(ctx context.Context, sess *model.Session) error {
	items, err := s.Store.Items(ctx, sess.ID)
	if err != nil {
		return err
	}
	if len(items) > 0 {
		return nil
	}
	if it := s.jellyfinItem(ctx, sess); it != nil {
		if err := s.Store.Identify(ctx, sess.ID, []model.Item{*it}, s.Config.Sinks, time.Now()); err != nil {
			return err
		}
		s.Log.Info("identified", "session", sess.ID, "title", it.Title, "season", it.Season, "episode", it.Episode, "by", sess.App.Name)
		return nil
	}
	if it := s.plexOnBox(ctx, sess); it != nil {
		if err := s.Store.Identify(ctx, sess.ID, []model.Item{*it}, s.Config.Sinks, time.Now()); err != nil {
			return err
		}
		s.Log.Info("identified", "session", sess.ID, "title", it.Title, "season", it.Season, "episode", it.Episode, "by", "plex server")
		return nil
	}
	if it := s.plexAccountMatch(ctx, sess); it != nil {
		if err := s.Store.Identify(ctx, sess.ID, []model.Item{*it}, s.Config.Sinks, time.Now()); err != nil {
			return err
		}
		s.Log.Info("identified", "session", sess.ID, "title", it.Title, "season", it.Season, "episode", it.Episode, "by", "plex account")
		return nil
	}
	if it, err := s.tubiFilm(ctx, sess); err != nil {
		return err
	} else if it != nil {
		if err := s.Store.Identify(ctx, sess.ID, []model.Item{*it}, s.Config.Sinks, time.Now()); err != nil {
			return err
		}
		s.Log.Info("identified", "session", sess.ID, "title", it.Title, "by", "tubitv.com")
		return nil
	}
	about := *sess
	about.Length = s.appLength(sess)
	if t := s.onTubi(sess); t != nil && t.Show != "" {
		about.Hint.Title = t.Show + " " + t.Name // the app names only the episode
	}
	it, how, err := s.Ident.Auto(ctx, sess.UserID, &about)
	if err != nil {
		s.Log.Warn("identify", "session", sess.ID, "title", sess.Hint.Title, "err", err)
		return err
	}
	if it == nil {
		return nil
	}
	sinks := s.Config.Sinks
	it.Guessed = how.Guessed() // a guessed episode waits for you to confirm it before going anywhere
	if err := s.Store.Identify(ctx, sess.ID, []model.Item{*it}, sinks, time.Now()); err != nil {
		s.Log.Error("identify", "session", sess.ID, "err", err)
		return err
	}
	s.Log.Info("identified", "session", sess.ID, "title", it.Title, "season", it.Season, "episode", it.Episode, "by", how, "app_length", about.Length)
	return nil
}

// retryIdentifyLoop tries automatic identification again on the last three
// days' unidentified sessions: half a minute after start (so a new rule
// reaches sessions recorded before it) and every 15 minutes, each session
// and title at most once an hour.
func (s *Server) retryIdentifyLoop(ctx context.Context) {
	tried := map[string]time.Time{}
	wait := 30 * time.Second
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
		wait = 15 * time.Minute
		list, err := s.Store.UnidentifiedWithHint(ctx, store.LocalUserID, time.Now().Add(-72*time.Hour))
		if err != nil {
			s.Log.Warn("identify again", "err", err)
			continue
		}
		for _, sess := range list {
			key := fmt.Sprintf("%d\x00%s", sess.ID, sess.Hint.Key())
			if time.Since(tried[key]) < time.Hour {
				continue
			}
			tried[key] = time.Now()
			_ = s.autoIdentify(ctx, sess)
		}
	}
}

// profileRead is the profile history an app's sessions are matched against
// and when it was last read. Prime counts only once its profile is known to
// be the TV's: read from the wrong one, nothing would match, and the Prime
// setup says so instead.
func (s *Server) profileRead(appID string) (string, time.Time) {
	switch {
	case slices.Contains(netflix.Apps, appID):
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.nf == nil || s.nfRead.IsZero() {
			return "", time.Time{}
		}
		return "Netflix", s.nfRead
	case slices.Contains(prime.Apps, appID):
		s.pv.mu.Lock()
		c, ok := s.pv.client, s.pv.confirmed
		s.pv.mu.Unlock()
		if c == nil || !ok {
			return "", time.Time{}
		}
		if _, _, at, read := c.Last(); read {
			return "Prime Video", at
		}
	}
	return "", time.Time{}
}
