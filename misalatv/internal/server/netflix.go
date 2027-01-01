package server

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/model"
	"github.com/ALi3naTEd0/misalatv/internal/netflix"
)

// netflixWaiting: a Netflix session began a short while ago and is not
// identified yet. One that stays unknown (another profile's) is left to the
// usual rounds.
func (s *Server) netflixWaiting(ctx context.Context) bool {
	open, err := s.openMine(ctx, netflix.Apps, time.Now())
	if err != nil || open == nil || time.Since(open.StartedAt) > netflixQuickFor {
		return false
	}
	its, err := s.Store.Items(ctx, open.ID)
	return err == nil && len(its) == 0
}

// netflixEvery is how often Netflix is asked, and netflixQuickFor how long
// after a session starts it is asked more often, until its title is known.
const (
	netflixEvery    = 2 * time.Minute
	netflixQuickFor = 20 * time.Minute
)

// netflixLoop identifies Netflix sessions from the account's viewing
// activity every two minutes, asking Netflix only while some from the last
// week wait (one request; titles' metadata is cached).
func (s *Server) netflixLoop(ctx context.Context, c *netflix.Client) {
	for {
		if n, err := s.IdentifyNetflix(ctx, c); err != nil {
			s.Log.Warn("Netflix", "err", err)
		} else if n > 0 {
			s.Log.Info("Netflix sessions identified", "count", n)
		}
		// Netflix writes a title into your activity a few minutes after it
		// starts: while one plays unidentified, ask every 30 s.
		every := netflixEvery
		if s.netflixWaiting(ctx) {
			every = 30 * time.Second
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(every):
		}
	}
}

// IdentifyNetflix matches unidentified Netflix sessions of the last week
// with the viewing activity and identifies the ones it is sure about.
func (s *Server) IdentifyNetflix(ctx context.Context, c *netflix.Client) (int, error) {
	s.nfRun.Lock() // the loop and the Auto button never read at once
	defer s.nfRun.Unlock()
	pending, err := s.Store.Unidentified(ctx, netflix.Apps, time.Now().AddDate(0, 0, -7))
	if err != nil {
		return 0, err
	}
	open, err := s.openMine(ctx, netflix.Apps, time.Now())
	if err != nil || (len(pending) == 0 && open == nil) {
		return 0, err
	}
	viewed, err := c.Activity(ctx, 0, 50)
	if err != nil {
		return 0, err
	}
	s.mu.Lock()
	s.nfRead = time.Now()
	s.mu.Unlock()
	n := s.correctNetflix(ctx, c, viewed) + s.splitNetflix(ctx, c, viewed)
	used := map[int64]bool{}
	identify := func(pairs []netflix.Pair, by string) error {
		for _, p := range pairs {
			used[p.Session.ID] = true
			it, err := netflix.Resolve(ctx, c, s.Ident, p.Viewed)
			if err != nil {
				s.Log.Warn("Netflix", "title", p.Viewed.Title, "err", err)
				continue
			}
			if it == nil {
				s.Log.Info("Netflix title not identified for sure", "session", p.Session.ID, "title", p.Viewed.Title, "series", p.Viewed.SeriesTitle, "by", by)
				continue
			}
			if err := s.Store.Identify(ctx, p.Session.ID, []model.Item{*it}, s.Config.Sinks, time.Now()); err != nil {
				return err
			}
			s.Log.Info("identified", "session", p.Session.ID, "title", it.Title, "season", it.Season, "episode", it.Episode, "by", by)
			n++
		}
		return nil
	}
	// Own entries first, then the bookmark (Netflix's own record of what
	// played when and where), then titles picked up mid-way by where they stopped
	// (whatever was watched in between), and only then sessions taken as the
	// newest entry: that guess is right for a title restarted from the top,
	// wrong for one picked up again after another title.
	if err := identify(netflix.Match(pending, viewed), "netflix"); err != nil {
		return n, err
	}
	// Bookmarks take a request per title: not at every quick look.
	if time.Since(s.nfLooked) < netflixEvery-time.Second {
		return n, nil
	}
	s.nfLooked = time.Now()
	if err := identify(s.netflixBookmarks(ctx, c, pending, used, viewed), "netflix (bookmark)"); err != nil {
		return n, err
	}
	m, err := s.netflixResumes(ctx, c, pending, used, viewed)
	n += m
	if err != nil {
		return n, err
	}
	var rest []*model.Session
	for _, sess := range pending {
		if !used[sess.ID] && !netflix.MidTitle(sess) {
			rest = append(rest, sess)
		}
	}
	again := s.netflixPlayed(ctx, c, netflix.Continuations(rest, viewed, nil, time.Now()))
	err = identify(again, "netflix (played again)")
	return n, err
}

// netflixPlayed keeps the pairs whose title this profile played during the
// session, by its bookmark. A session with no entry of its own is the newest
// title started again, unless that title's bookmark stood still: then it is
// another one, which Netflix has not listed yet or plays on another profile
// (2026-12-31: a new title was taken for the one before it).
func (s *Server) netflixPlayed(ctx context.Context, c *netflix.Client, pairs []netflix.Pair) []netflix.Pair {
	var out []netflix.Pair
	for _, p := range pairs {
		id := p.Viewed.Series
		if id == 0 {
			id = p.Viewed.MovieID
		}
		md, err := c.Fresh(ctx, id)
		if err != nil {
			s.Log.Warn("Netflix bookmark", "title", p.Viewed.Title, "err", err)
			continue // asked again next round
		}
		// One title right after another: the first one's bookmark is from
		// seconds before, so with minutes played it must be from after that.
		since := p.Session.StartedAt
		if p.Session.LastPlayAt.Sub(since) >= 4*time.Minute {
			since = since.Add(3 * time.Minute)
		}
		if netflix.Untouched(md, p.Viewed.MovieID, since) {
			s.Log.Debug("Netflix: another title plays, not listed yet", "session", p.Session.ID, "not", p.Viewed.Title)
			continue
		}
		out = append(out, p)
	}
	return out
}

// bookmarkTitles is how many of the latest titles in the activity are read
// again for their bookmarks, and bookmarkTries how often a closed session is
// looked up that way (an open one is looked up every round until known).
const (
	bookmarkTitles = 8
	bookmarkTries  = 2
)

// netflixBookmarks pairs sessions with the movie or episode whose bookmark
// Netflix moved while they played, at the TV's position: what a session is
// even with no entry of its own (picked up again weeks later, started on
// another TV or at someone else's house, back to A after B), down to the
// episode. One request per title, only while a session waits.
func (s *Server) netflixBookmarks(ctx context.Context, c *netflix.Client, pending []*model.Session, used map[int64]bool, viewed []netflix.Viewed) []netflix.Pair {
	now := time.Now()
	var want []*model.Session
	for _, sess := range pending {
		if used[sess.ID] || (sess.Position == nil && sess.LivePosition == nil) || now.Sub(sess.StartedAt) < time.Minute {
			continue
		}
		if !sess.Open {
			if s.nfTried == nil {
				s.nfTried = map[int64]int{}
			}
			if s.nfTried[sess.ID] >= bookmarkTries {
				continue
			}
			s.nfTried[sess.ID]++
		}
		want = append(want, sess)
	}
	if len(want) == 0 {
		return nil
	}
	var out []netflix.Pair
	seen := map[int64]bool{}
	for _, v := range viewed {
		id := v.Series
		if id == 0 {
			id = v.MovieID
		}
		if seen[id] {
			continue
		}
		if seen[id] = true; len(seen) > bookmarkTitles {
			break
		}
		md, err := c.Fresh(ctx, id)
		if err != nil {
			s.Log.Warn("Netflix bookmark", "title", v.Title, "err", err)
			continue
		}
		left := want[:0]
		for _, sess := range want {
			if at, ok := netflix.AtBookmark(md, sess, now); ok {
				out = append(out, netflix.Pair{Session: sess, Viewed: at})
			} else {
				left = append(left, sess)
			}
		}
		if want = left; len(want) == 0 {
			break
		}
	}
	return out
}

// netflixResumes identifies Netflix sessions by where they start and stop
// (see identifyByPosition). Picking up mid-way also needs Netflix to show no
// newer entry, the hint that no new title began, and the title's bookmark to
// have moved since: a TV also plays other profiles, whose titles stop at the
// same minutes as yours and are not in your activity.
func (s *Server) netflixResumes(ctx context.Context, c *netflix.Client, pending []*model.Session, used map[int64]bool, viewed []netflix.Viewed) (int, error) {
	now := time.Now()
	return s.identifyByPosition(ctx, netflix.Apps, pending, used, "netflix (resumed)", func(sess *model.Session) bool {
		_, ok := netflix.ResumeStart(sess, viewed, now)
		return ok
	}, func(sess, earlier *model.Session) bool {
		at := netflix.Match([]*model.Session{earlier}, viewed)
		if c == nil || len(at) != 1 {
			return true // too old for the activity read: nothing to ask
		}
		id := at[0].Viewed.Series
		if id == 0 {
			id = at[0].Viewed.MovieID
		}
		md, err := c.Fresh(ctx, id)
		if err != nil {
			s.Log.Warn("Netflix bookmark", "title", at[0].Viewed.Title, "err", err)
			return false // asked again next round
		}
		if netflix.Untouched(md, at[0].Viewed.MovieID, sess.StartedAt) {
			s.Log.Debug("Netflix: not played on this profile", "session", sess.ID, "title", at[0].Viewed.Title)
			return false
		}
		return true
	})
}

// netflixRetry is how soon a film's length is asked of Netflix again when
// it gave none.
const netflixRetry = 15 * time.Minute

// correctNetflix gives the open session its own title when it was taken for
// the one before it played again: Netflix since listed another that began
// with the session, and this profile played it meanwhile. splitNetflix is
// for titles that begin later on in it.
func (s *Server) correctNetflix(ctx context.Context, c *netflix.Client, viewed []netflix.Viewed) int {
	if len(viewed) == 0 {
		return 0
	}
	newest := slices.MaxFunc(viewed, func(a, b netflix.Viewed) int { return cmp.Compare(a.DateMS, b.DateMS) })
	sess, err := s.openMine(ctx, netflix.Apps, time.Now())
	if err != nil || sess == nil || newest.Started().Sub(sess.StartedAt).Abs() > netflix.Window {
		return 0
	}
	items, err := s.Store.Items(ctx, sess.ID)
	if err != nil || len(items) != 1 {
		return 0
	}
	// only what could be that guess: any other title was read or chosen by you
	before, err := s.Store.ItemsBefore(ctx, sess)
	if err != nil || len(before) == 0 || !before[len(before)-1].SameTitle(items[0].Identity) {
		return 0
	}
	it, err := netflix.Resolve(ctx, c, s.Ident, newest)
	if err != nil {
		s.Log.Warn("Netflix", "title", newest.Title, "err", err)
		return 0
	}
	if it == nil || it.SameTitle(items[0].Identity) ||
		len(s.netflixPlayed(ctx, c, []netflix.Pair{{Session: sess, Viewed: newest}})) == 0 {
		return 0
	}
	if err := s.Store.Identify(ctx, sess.ID, []model.Item{*it}, s.Config.Sinks, time.Now()); err != nil {
		s.Log.Warn("Netflix", "session", sess.ID, "err", err)
		return 0
	}
	s.Log.Info("identified", "session", sess.ID, "title", it.Title, "season", it.Season, "episode", it.Episode, "by", "netflix", "instead_of", items[0].Title)
	return 1
}

// splitNetflix: Netflix moved on to another title inside the session that
// is playing (an autoplay, or another movie or documentary picked from the
// menu, which a box running Netflix does not show): its newest entry started
// after the session did. The session is split there onto that title, as
// the autoplay split would.
func (s *Server) splitNetflix(ctx context.Context, c *netflix.Client, viewed []netflix.Viewed) int {
	if len(viewed) == 0 {
		return 0
	}
	newest := viewed[0]
	for _, v := range viewed {
		if v.DateMS > newest.DateMS {
			newest = v
		}
	}
	sess, err := s.openMine(ctx, netflix.Apps, newest.Started().Add(-netflix.Window))
	if err != nil || sess == nil {
		return 0
	}
	key := fmt.Sprintf("%d/%d", sess.ID, newest.DateMS)
	s.mu.Lock()
	if s.splitDone == nil {
		s.splitDone = map[string]bool{}
	}
	done := s.splitDone[key]
	s.mu.Unlock()
	if done {
		return 0
	}
	items, err := s.Store.Items(ctx, sess.ID)
	if err != nil || len(items) == 0 {
		return 0 // unidentified: the usual matching names it
	}
	it, err := netflix.Resolve(ctx, c, s.Ident, newest)
	if err != nil {
		s.Log.Warn("Netflix", "title", newest.Title, "err", err)
		return 0 // asked again next round
	}
	s.mu.Lock()
	s.splitDone[key] = true
	s.mu.Unlock()
	if it == nil || items[len(items)-1].SameTitle(it.Identity) {
		return 0
	}
	// split where the new title started, not when Netflix got around to listing it
	ns, err := s.Store.SplitNextAt(ctx, sess.ID, *it, s.Config.Sinks, newest.Started(), time.Now())
	if err != nil {
		s.Log.Warn("Netflix split", "session", sess.ID, "err", err)
		return 0
	}
	s.Log.Info("Netflix moved on to another title", "session", sess.ID, "new", ns.ID, "title", it.Title, "season", it.Season, "episode", it.Episode)
	return 1
}
