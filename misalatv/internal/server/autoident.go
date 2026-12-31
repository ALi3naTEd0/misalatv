package server

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/api"
	"github.com/ALi3naTEd0/misalatv/internal/netflix"
	"github.com/ALi3naTEd0/misalatv/internal/prime"
)

// AutoIdentifySession runs automatic identification for one session now,
// when you ask (the Auto button): Netflix reads the viewing activity, Prime
// Video wakes its loop (which still keeps Amazon's pacing and waits), and
// every other app asks TMDB with what the device published.
func (s *Server) AutoIdentifySession(ctx context.Context, id int64) (api.AutoResult, error) {
	sess, err := s.Store.Session(ctx, id)
	if err != nil {
		return api.AutoResult{}, err
	}
	done := func() (bool, error) {
		its, err := s.Store.Items(ctx, id)
		return len(its) > 0, err
	}
	if ok, err := done(); err != nil || ok {
		return api.AutoResult{Identified: ok}, err
	}
	// In a browser the page says the title and episode (Prime's player,
	// Netflix's): asked first, before the account's history
	if (strings.HasPrefix(sess.App.ID, "web.") || slices.Contains(prime.Apps, sess.App.ID)) && sess.Hint.Title != "" && s.Ident != nil {
		if err := s.autoIdentify(ctx, sess); err == nil {
			if ok, err := done(); err != nil || ok {
				return api.AutoResult{Identified: ok}, err
			}
		}
	}
	switch {
	case slices.Contains(netflix.Apps, sess.App.ID):
		if s.nf == nil {
			return api.AutoResult{Message: "Netflix is not connected: connect it in Settings, or pick the title by hand"}, nil
		}
		s.nfRun.Lock()
		s.nfLooked = time.Time{} // you asked: the bookmarks too
		s.nfRun.Unlock()
		if _, err := s.IdentifyNetflix(ctx, s.nf); err != nil {
			s.Log.Warn("Netflix", "err", err)
			return api.AutoResult{Message: "Netflix did not answer; it is asked again every 2 minutes"}, nil
		}
		if ok, err := done(); err != nil || ok {
			return api.AutoResult{Identified: ok}, err
		}
		return api.AutoResult{Message: "Netflix does not list it for sure yet (it takes a few minutes); asked again every 2 minutes"}, nil
	case slices.Contains(prime.Apps, sess.App.ID):
		c := s.primeClient()
		switch {
		case c == nil:
			return api.AutoResult{Message: "Prime Video is not connected: connect it in Settings, or pick the title by hand"}, nil
		case s.primeOut():
			// you ask: the window opens again, even if it did for this viewing
			s.pv.mu.Lock()
			s.pv.reopenedFor, s.pv.reopenAfter = 0, time.Time{}
			s.pv.mu.Unlock()
			s.primeKick()
			return api.AutoResult{Pending: true, Message: "Getting the Prime Video session back: a window opens on the computer with misala.tv and closes by itself"}, nil
		case !s.primeAllowed():
			return api.AutoResult{Message: "Prime Video is not read now: " + s.primeBlocked()}, nil
		}
		at := c.NextRead()
		if at.Before(time.Now()) {
			at = time.Now()
		}
		s.primeKick()
		return api.AutoResult{Pending: true, Message: fmt.Sprintf("Asking Prime Video at %s (Amazon is asked at most every %d s)",
			at.Local().Format("15:04:05"), int(prime.MinGap.Seconds()))}, nil
	}
	if s.Ident == nil {
		return api.AutoResult{Message: "No TMDB key: pick the title by hand"}, nil
	}
	if sess.Hint.Title == "" {
		return api.AutoResult{Message: "The app did not say what plays: pick the title by hand"}, nil
	}
	if err := s.autoIdentify(ctx, sess); err != nil {
		return api.AutoResult{Message: "TMDB did not answer; try again in a moment"}, nil
	}
	if ok, err := done(); err != nil || ok {
		return api.AutoResult{Identified: ok}, err
	}
	return api.AutoResult{Message: fmt.Sprintf("No sure match on TMDB for “%s”: pick it by hand", sess.Hint.Title)}, nil
}

// primeKicks is the channel that wakes primeLoop before its 2 minutes.
func (s *Server) primeKicks() chan struct{} {
	s.pv.mu.Lock()
	defer s.pv.mu.Unlock()
	if s.pv.kick == nil {
		s.pv.kick = make(chan struct{}, 1)
	}
	return s.pv.kick
}

// primeKick asks primeLoop to read the history as soon as pacing allows.
func (s *Server) primeKick() {
	s.pv.mu.Lock()
	s.pv.asked = true
	s.pv.mu.Unlock()
	select {
	case s.primeKicks() <- struct{}{}:
	default: // already asked
	}
}
