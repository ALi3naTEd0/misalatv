package server

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/chromium"
	"github.com/ALi3naTEd0/misalatv/internal/model"
	"github.com/ALi3naTEd0/misalatv/internal/netflix"
	"github.com/ALi3naTEd0/misalatv/internal/prime"
)

// primeState is the one Prime Video client MiSalaTV uses (its cookie
// jar carries Amazon's renewals between requests) and what Amazon last
// said, so the dashboard does not ask Amazon every time it looks.
type primeState struct {
	mu           sync.Mutex
	client       *prime.Client
	connected    time.Time // the saved session's ConnectedAt the client was made for
	checked      time.Time
	active       string
	profiles     []string
	err          error
	waitUntil    time.Time     // Amazon refused: no requests before this
	refusals     int           // in a row: the wait grows 10, 20, 30 min
	fieldsLogged int           // how many history field names were last logged
	confirmed    bool          // the profile read is the TV's (you said so, or the only one)
	kick         chan struct{} // wakes primeLoop (a connect, the Auto button)
	retried      bool          // took the session again from the browser after this sign-out
	reopenedFor  int64         // the newest viewing the window was opened for by itself
	reopenAfter  time.Time     // not by itself before this: one opened not long ago, or Amazon asked to sign in
	asked        bool          // you asked (the Auto button, a connect): read even what looks settled
	nextLoop     time.Time     // when primeLoop looks again, for the dashboard
}

// primeClient is the client for the saved session, made again when you
// connect again; nil when Prime Video is not connected.
func (s *Server) primeClient() *prime.Client {
	path := prime.SessionPath(s.DataDir)
	saved, err := prime.LoadSaved(path)
	if err != nil {
		return nil
	}
	s.pv.mu.Lock()
	defer s.pv.mu.Unlock()
	s.pv.confirmed = saved.Confirmed
	if s.pv.client == nil || !saved.ConnectedAt.Equal(s.pv.connected) {
		s.pv.client = &prime.Client{Cookies: prime.SessionCookies(path), SessionPath: path, Log: s.Log.With("part", "prime").Info}
		// The wait after a refusal outlives a restart (connecting again saves
		// a session without one).
		s.pv.connected, s.pv.err, s.pv.checked, s.pv.retried = saved.ConnectedAt, nil, time.Time{}, false
		s.pv.reopenAfter = saved.ReopenAfter
		s.pv.waitUntil, s.pv.refusals = saved.WaitUntil, saved.Refusals
		if saved.SignedOutAt.After(saved.ConnectedAt) {
			s.pv.err = prime.ErrSignedOut // a restart does not ask with it again
		} else if time.Now().Before(saved.WaitUntil) {
			s.pv.err = prime.ErrRefused // still waiting: the dashboard says so
		}
	}
	return s.pv.client
}

// primeAllowed says whether asking Amazon now is wise: not after it signed
// the session out (until you connect again), nor while it refuses.
func (s *Server) primeAllowed() bool {
	// Not while the Prime window is open: it uses the same session and
	// renews its tokens; MiSalaTV takes them over when it closes.
	s.primeConn.mu.Lock()
	connecting := s.primeConn.running
	s.primeConn.mu.Unlock()
	if connecting {
		return false
	}
	s.pv.mu.Lock()
	defer s.pv.mu.Unlock()
	return !errors.Is(s.pv.err, prime.ErrSignedOut) && time.Now().After(s.pv.waitUntil)
}

// primeRefused says whether Amazon asked to wait (the session still works).
func (s *Server) primeRefused() bool {
	s.pv.mu.Lock()
	defer s.pv.mu.Unlock()
	return errors.Is(s.pv.err, prime.ErrRefused)
}

// primeSignedOut says whether Amazon signed the session out and MiSalaTV
// has not tried taking it again from its browser yet.
func (s *Server) primeSignedOut() bool {
	s.pv.mu.Lock()
	defer s.pv.mu.Unlock()
	return errors.Is(s.pv.err, prime.ErrSignedOut) && !s.pv.retried
}

// reconnectPrime takes the session again from MiSalaTV's browser profile,
// with no window: what connecting again does when the profile is still
// signed in, so you do not have to. Tried once per sign-out; when it fails,
// the dashboard asks you to connect as before.
func (s *Server) reconnectPrime(ctx context.Context) {
	s.pv.mu.Lock()
	s.pv.retried = true
	s.pv.mu.Unlock()
	c := &s.primeConn
	c.mu.Lock()
	if c.running {
		c.mu.Unlock()
		return
	}
	c.running = true
	c.mu.Unlock()
	defer func() { c.mu.Lock(); c.running = false; c.mu.Unlock() }()
	rctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	if err := prime.Reconnect(rctx, filepath.Join(s.DataDir, "prime-browser"), prime.SessionPath(s.DataDir), s.Log.With("part", "prime").Info); err != nil {
		s.Log.Info("Prime Video: no newer sign-in in the browser; a window gets the session back when a viewing needs its title", "err", err)
		return
	}
	s.Log.Info("Prime Video: session taken again from the browser", "amazon_sites", prime.SavedSites(prime.SessionPath(s.DataDir)))
	s.primeKick()
}

// primeOut says whether Amazon ended the session (and no window is open).
func (s *Server) primeOut() bool {
	s.primeConn.mu.Lock()
	connecting := s.primeConn.running
	s.primeConn.mu.Unlock()
	s.pv.mu.Lock()
	defer s.pv.mu.Unlock()
	return !connecting && errors.Is(s.pv.err, prime.ErrSignedOut)
}

// primeAskedToSign is how long MiSalaTV leaves the window alone after Amazon
// asked to sign in there and nobody did (Connect is always at hand).
const primeAskedToSign = 24 * time.Hour

// primeReopenGap is the least time between two windows MiSalaTV opens by
// itself. The limit is ours, not Amazon's: it may end a session minutes after
// giving it back, and windows one after another are a nuisance. A title that
// waits gets its window when the hour is up, or when you press Connect.
const primeReopenGap = time.Hour

// primeNoWindow is how soon to try again when the window could not open.
const primeNoWindow = 5 * time.Minute

// primeRest leaves the window alone for d, after a restart too.
func (s *Server) primeRest(d time.Duration) {
	until := time.Now().Add(d)
	prime.SetReopenAfter(prime.SessionPath(s.DataDir), until)
	s.primeClient() // a session just taken starts its state over: before setting it
	s.pv.mu.Lock()
	s.pv.reopenAfter = until
	s.pv.mu.Unlock()
}

// primeReopen says whether to get the session back now, by itself: Amazon
// ended it and a viewing waits for its title. Once per viewing, never sooner
// than primeReopenGap after the last window, and only once it has played a
// minute (Prime lists it by then). One whose name the history already gave
// needs no window.
func (s *Server) primeReopen(ctx context.Context, now time.Time) bool {
	s.primeConn.mu.Lock()
	connecting := s.primeConn.running
	s.primeConn.mu.Unlock()
	s.pv.mu.Lock()
	out, last, after := errors.Is(s.pv.err, prime.ErrSignedOut), s.pv.reopenedFor, s.pv.reopenAfter
	s.pv.mu.Unlock()
	if connecting || !out || now.Before(after) {
		return false
	}
	pending, err := s.Store.Unidentified(ctx, prime.Apps, now.AddDate(0, 0, -7))
	if err != nil {
		return false
	}
	var newest int64
	for _, p := range pending {
		if p.LastPlayAt.Sub(p.StartedAt) >= time.Minute && !primeNamed(p) {
			newest = max(newest, p.ID)
		}
	}
	if newest <= last {
		return false
	}
	s.pv.mu.Lock()
	s.pv.reopenedFor = newest
	s.pv.mu.Unlock()
	return true
}

// reopenPrime is Connect without you: a window on this computer that closes
// by itself (prime.Reopen).
func (s *Server) reopenPrime(ctx context.Context) {
	c := &s.primeConn
	c.mu.Lock()
	if c.running {
		c.mu.Unlock()
		return
	}
	c.running, c.message, c.err, c.picking = true, "Getting your Prime Video session back: a window opens on the computer with misala.tv and closes by itself", "", false
	c.mu.Unlock()
	rctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	err := prime.Reopen(rctx, filepath.Join(s.DataDir, "prime-browser"), prime.SessionPath(s.DataDir), s.Log.With("part", "prime").Info)
	c.mu.Lock()
	c.running, c.message = false, ""
	c.mu.Unlock()
	if errors.Is(err, chromium.ErrNoWindow) { // Amazon asked nothing: try again soon
		s.primeRest(primeNoWindow)
		s.pv.mu.Lock()
		s.pv.reopenedFor = 0
		s.pv.mu.Unlock()
		s.Log.Info("Prime Video: the window to get the session back could not open", "err", err, "again_in", primeNoWindow)
		return
	}
	if err != nil {
		s.primeRest(primeAskedToSign)
		s.Log.Info("Prime Video: the session did not come back by itself; connect again", "err", err)
		return
	}
	s.primeRest(primeReopenGap)
	s.Log.Info("Prime Video: the session came back by itself", "amazon_sites", prime.SavedSites(prime.SessionPath(s.DataDir)))
}

// primeBlocked says why primeAllowed is false.
func (s *Server) primeBlocked() string {
	s.primeConn.mu.Lock()
	connecting := s.primeConn.running
	s.primeConn.mu.Unlock()
	if connecting {
		return "the Prime window is open"
	}
	s.pv.mu.Lock()
	defer s.pv.mu.Unlock()
	if errors.Is(s.pv.err, prime.ErrSignedOut) {
		return "Amazon signed the session out"
	}
	return "Amazon refused; waiting until " + s.pv.waitUntil.Format(time.TimeOnly)
}

// primeNote keeps what a request to Amazon said.
func (s *Server) primeNote(err error) {
	s.pv.mu.Lock()
	defer s.pv.mu.Unlock()
	s.pv.err = err
	switch {
	case errors.Is(err, prime.ErrSignedOut):
		prime.SetSignedOut(prime.SessionPath(s.DataDir), time.Now())
	case errors.Is(err, prime.ErrRefused):
		s.pv.refusals++
		wait := time.Duration(min(s.pv.refusals, 3)) * 10 * time.Minute
		s.pv.waitUntil = time.Now().Add(wait)
		prime.SetWait(prime.SessionPath(s.DataDir), s.pv.waitUntil, s.pv.refusals)
		s.Log.Info("Prime Video: Amazon refused, waiting", "minutes", wait.Minutes())
	case err == nil:
		if s.pv.refusals > 0 {
			prime.SetWait(prime.SessionPath(s.DataDir), time.Time{}, 0)
		}
		s.pv.refusals, s.pv.checked = 0, time.Now()
	}
}

// primeLoop identifies Prime Video sessions from the account's watch
// history every two minutes, asking Amazon only while Prime Video is
// connected, some session from the last week waits and Amazon has not
// refused or signed the session out.
func (s *Server) primeLoop(ctx context.Context) {
	idle := "" // why Prime Video was not read, logged when it changes
	kick := s.primeKicks()
	for {
		why := ""
		c := s.primeClient()
		switch {
		case c == nil:
			why = "not connected"
		case !s.primeAllowed():
			why = s.primeBlocked()
		}
		if why != idle {
			if why != "" {
				s.Log.Info("Prime Video not read", "why", why)
			}
			idle = why
		}
		if c != nil && s.primeSignedOut() {
			s.reconnectPrime(ctx) // once per sign-out, without a window
		}
		if c != nil && s.primeReopen(ctx, time.Now()) {
			s.reopenPrime(ctx)
			continue // reads at once if it is back
		}
		if why == "" {
			n, asked, err := s.IdentifyPrime(ctx, c)
			if err != nil {
				s.Log.Warn("Prime Video", "err", err)
			} else if n > 0 {
				s.Log.Info("Prime Video sessions identified", "count", n)
			}
			if asked && (err == nil || errors.Is(err, prime.ErrSignedOut) || errors.Is(err, prime.ErrRefused)) {
				s.primeNote(err)
			}
		}
		wait := 2 * time.Minute
		if s.primeOut() {
			wait = 20 * time.Second // the window waits only for the viewing's first minute; no request
		}
		s.pv.mu.Lock()
		if d := time.Until(s.pv.waitUntil); d > 0 && d < wait {
			wait = d + time.Second // as soon as the wait Amazon asked for is over
		}
		s.pv.nextLoop = time.Now().Add(wait)
		s.pv.mu.Unlock()
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		case <-kick:
			// asked now (a connect, the Auto button): still never sooner
			// than MinGap after the last read
			if c := s.primeClient(); c != nil {
				if d := time.Until(c.NextRead()); d > 0 {
					select {
					case <-ctx.Done():
						return
					case <-time.After(d + time.Second):
					}
				}
			}
		}
	}
}

// IdentifyPrime matches unidentified Prime Video sessions of the last week
// with the watch history of the account's profiles and identifies the
// ones it is sure about.
func (s *Server) IdentifyPrime(ctx context.Context, c *prime.Client) (n int, asked bool, err error) {
	pending, err := s.Store.Unidentified(ctx, prime.Apps, time.Now().AddDate(0, 0, -7))
	if err != nil || len(pending) == 0 {
		return 0, false, err
	}
	// Where sessions start and stop needs no request, so it works while
	// Amazon refuses. It also finds a session whose history entry moved on:
	// Prime keeps one entry per title at the time it was last watched, so
	// picking the title up again before the first session was matched takes
	// its entry away.
	used := map[int64]bool{}
	if n, err = s.identifyByPosition(ctx, prime.Apps, pending, used, "prime (resumed)", func(sess *model.Session) bool {
		return time.Since(sess.StartedAt) >= netflix.ContinueAfter
	}, nil); err != nil {
		return n, false, err
	}
	var left []*model.Session
	for _, p := range pending {
		if !used[p.ID] {
			left = append(left, p)
		}
	}
	if pending = left; len(pending) == 0 {
		return n, false, nil
	}
	viewed, ok := c.ConnectRead()
	if !ok {
		s.pv.mu.Lock()
		you := s.pv.asked
		s.pv.mu.Unlock()
		if _, _, at, read := c.Last(); read && !you && !slices.ContainsFunc(pending, func(p *model.Session) bool { return !primeSettled(p, at) }) {
			return n, false, nil // asking again would say the same
		}
		viewed, err = c.HistoryPaced(ctx)
	}
	if errors.Is(err, prime.ErrTooSoon) {
		s.Log.Debug("Prime Video read moments ago")
		return n, false, nil
	}
	s.pv.mu.Lock()
	s.pv.asked = false
	s.pv.mu.Unlock()
	s.Log.Info("Prime Video history read", "entries", len(viewed), "waiting", len(pending), "err", err)
	if f := prime.Fields(); len(f) > 0 {
		s.pv.mu.Lock()
		changed := len(f) != s.pv.fieldsLogged
		s.pv.fieldsLogged = len(f) // once, and again only if Amazon adds some
		s.pv.mu.Unlock()
		if changed {
			s.Log.Info("Prime Video history fields", "names", strings.Join(f, " "))
		}
	}
	if err != nil {
		return n, true, err
	}
	pairs := prime.Match(pending, viewed, time.Now())
	if len(pairs) < len(pending) {
		// some session found nothing: say what the history's newest entries
		// are, so "not identified" can be told apart from "not listed yet"
		newest := append([]prime.Viewed(nil), viewed...)
		sort.Slice(newest, func(i, j int) bool { return newest[i].Time.After(newest[j].Time) })
		for i, v := range newest {
			if i == 3 {
				break
			}
			s.Log.Info("Prime Video history", "title", v.Title, "episode", v.EpisodeTitle, "kind", v.Kind, "watched", v.Time.Format(time.DateTime), "profile", v.Profile)
		}
	}
	for _, p := range pairs {
		var items []model.Item
		for _, v := range p.Viewed {
			it, err := prime.Resolve(ctx, s.Ident, v)
			if err != nil {
				s.Log.Warn("Prime Video", "title", v.Title, "episode", v.EpisodeTitle, "err", err)
			}
			if err == nil && it == nil {
				s.Log.Info("Prime Video title not identified for sure", "session", p.Session.ID, "title", v.Title, "episode", v.EpisodeTitle, "kind", v.Kind)
				s.primeHint(ctx, p.Session, v)
			}
			if err != nil || it == nil {
				items = nil // all or nothing: a gap would send a wrong list
				break
			}
			items = append(items, *it)
		}
		if len(items) == 0 {
			continue
		}
		if err := s.Store.Identify(ctx, p.Session.ID, items, s.Config.Sinks, time.Now()); err != nil {
			return n, true, err
		}
		for _, it := range items {
			s.Log.Info("identified", "session", p.Session.ID, "title", it.Title, "season", it.Season, "episode", it.Episode, "by", "prime", "profile", p.Viewed[0].Profile)
		}
		n++
	}
	return n, true, nil
}

// primeHint keeps on the viewing the name Prime's history gave when no
// catalog has it for sure: the dashboard shows it, Identify starts from it,
// and the catalogs are asked again by that name (retryIdentifyLoop). The
// season and number stay out: they did not agree with the episode's name.
// In a browser the page already said the name.
func (s *Server) primeHint(ctx context.Context, sess *model.Session, v prime.Viewed) {
	if strings.HasPrefix(sess.App.ID, "web.") && sess.Hint.Title != "" {
		return
	}
	h := model.Hint{Title: v.Title}
	if v.Kind == "episode" && v.EpisodeTitle != "" {
		h = model.Hint{Title: v.EpisodeTitle, Subtitle: v.Title}
	}
	if h.Title == sess.Hint.Title && h.Subtitle == sess.Hint.Subtitle {
		return
	}
	if err := s.Store.SetName(ctx, sess.ID, h.Title, h.Subtitle); err != nil {
		s.Log.Warn("Prime Video", "session", sess.ID, "err", err)
	}
}

// primeNamed says whether Prime's history already gave a viewing's name (a
// browser's page gives its own).
func primeNamed(p *model.Session) bool {
	return p.Hint.Title != "" && !strings.HasPrefix(p.App.ID, "web.")
}

// primeSettled says whether reading the history again would tell nothing
// new about a viewing, last read at read. Asking every two minutes for one
// that no catalog has is what Amazon answers with 503 (2026-12-24).
// Each read also risks the session: one was ended ten minutes after a good
// read (2026-12-24). So a named viewing is read once more only when it ends,
// for what else played in it (Try again reads at once).
func primeSettled(p *model.Session, read time.Time) bool {
	named := primeNamed(p)
	if p.EndedAt == nil {
		return named
	}
	end := p.LastPlayAt
	if end.IsZero() {
		end = *p.EndedAt
	}
	if named {
		return read.After(end.Add(prime.Window))
	}
	return read.After(end.Add(30 * time.Minute)) // not in this profile's history
}
