package api

import (
	"context"
	"sort"
	"sync"
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/identify"
	"github.com/ALi3naTEd0/misalatv/internal/sink"
	"github.com/ALi3naTEd0/misalatv/internal/store"
)

// watchedElsewhere keeps the shows Trakt and Simkl say you watched that have
// something out lately or soon: years of history from before MiSalaTV, one
// question to TMDB for each, so it is read apart and kept for hours.
type watchedElsewhere struct {
	mu    sync.Mutex
	busy  bool
	read  bool // once at least
	next  time.Time
	tries int // reads in a row that lacked something
	shows []airingShow
	seen  map[int]map[[2]int]bool // every show's episodes; not changed once here
}

// seenElsewhere are the episodes of each show you watched outside MiSalaTV,
// as last read.
func (a *API) seenElsewhere() map[int]map[[2]int]bool {
	a.elsewhere.mu.Lock()
	defer a.elsewhere.mu.Unlock()
	return a.elsewhere.seen
}

type airingShow struct {
	sink.WatchedShow
	poster     string
	last, next *identify.Airing
	before     int // episodes in the season before the one in the news
}

const (
	elsewhereEvery = 6 * time.Hour
	elsewhereRetry = 10 * time.Minute // Trakt or Simkl did not answer
	elsewhereTries = 3                // of those, before what there is will do
	elsewhereMost  = 500              // shows asked for, the latest watched
	elsewhereLimit = 10 * time.Minute // for one read
)

// newsElsewhere is the news of the shows watched outside MiSalaTV (here: the
// ones it already looked at). whole is false until they were read once.
func (a *API) newsElsewhere(ctx context.Context, sched Schedule, here map[int]bool, today time.Time) (out []News, whole bool) {
	if a.WatchedShows == nil {
		return nil, true
	}
	e := &a.elsewhere
	e.mu.Lock()
	if !e.busy && !time.Now().Before(e.next) {
		e.busy = true
		go a.readElsewhere(sched, today)
	}
	shows, whole := e.shows, e.read
	e.mu.Unlock()
	for _, s := range shows {
		if here[s.TMDB] {
			continue
		}
		seen := map[[2]int]bool{}
		for k := range s.Seen {
			seen[k] = true
		}
		mine, err := a.Store.WatchedEpisodes(ctx, store.LocalUserID, s.TMDB)
		if err != nil {
			continue
		}
		for k := range mine {
			seen[k] = true
		}
		ep, upcoming := newsOf(s, seen, today)
		if ep == nil {
			continue
		}
		out = append(out, News{TMDB: s.TMDB, Title: s.Title, Poster: s.poster, Season: ep.Season, Episode: ep.Episode,
			EpisodeTitle: ep.Name, AirDate: ep.AirDate.Format("2006-01-02"), Upcoming: upcoming, Service: a.whereYours(ctx, s.TMDB)})
	}
	return out, whole
}

// newsOf is what a show has for someone who saw these episodes: the latest
// one, for who follows it, or a new season, for who finished the one before.
func newsOf(s airingShow, seen map[[2]int]bool, today time.Time) (ep *identify.Airing, upcoming bool) {
	of := map[int]int{} // episodes seen, by season
	top := 0
	for k := range seen {
		of[k[0]]++
		top = max(top, k[0])
	}
	newSeason := func(e *identify.Airing) bool {
		if e.Episode != 1 {
			return false
		}
		if top == 0 { // finished, without a list: what was out by then
			return s.Completed && !s.LastAt.IsZero() && e.AirDate.After(day(s.LastAt))
		}
		// all of it, or nearly: a list can lack an episode
		return top == e.Season-1 && s.before > 0 && (seen[[2]int{top, s.before}] || of[top]*5 >= s.before*4)
	}
	if l := s.last; l != nil && !seen[[2]int{l.Season, l.Episode}] && today.Sub(l.AirDate) <= newsOutSince && !l.AirDate.After(today) &&
		(newSeason(l) || (l.Episode > 1 && caughtUp(seen, top, l))) {
		return l, false
	}
	if n := s.next; n != nil && n.AirDate.Sub(today) <= newsAhead && newSeason(n) {
		return n, true
	}
	return nil, false
}

// readElsewhere reads the shows and keeps those with something in the news.
func (a *API) readElsewhere(sched Schedule, today time.Time) {
	ctx, cancel := context.WithTimeout(context.Background(), elsewhereLimit)
	defer cancel()
	e := &a.elsewhere
	list, failed := a.WatchedShows(ctx)
	by := map[int]*sink.WatchedShow{}
	var all []*sink.WatchedShow
	for _, w := range list { // the same show on both
		h := by[w.TMDB]
		if h == nil {
			w := w
			by[w.TMDB] = &w
			all = append(all, &w)
			continue
		}
		for k := range w.Seen {
			h.Seen[k] = true
		}
		if w.LastAt.After(h.LastAt) {
			h.LastAt = w.LastAt
		}
		h.Completed, h.Dropped = h.Completed || w.Completed, h.Dropped || w.Dropped
	}
	seen := map[int]map[[2]int]bool{}
	for _, w := range all {
		seen[w.TMDB] = w.Seen
	}
	sort.SliceStable(all, func(i, j int) bool { return all[i].LastAt.After(all[j].LastAt) })
	if len(all) > elsewhereMost {
		all = all[:elsewhereMost]
	}
	var shows []airingShow
	for _, w := range all {
		if w.Dropped || (len(w.Seen) == 0 && !w.Completed) {
			continue
		}
		last, next, err := sched.Airing(ctx, w.TMDB)
		if err != nil {
			if ctx.Err() != nil {
				failed = ctx.Err()
				break
			}
			continue
		}
		s := airingShow{WatchedShow: *w}
		if last != nil && last.Season > 0 && today.Sub(last.AirDate) <= newsOutSince {
			s.last = last
			started := false // the season: then its latest episode is the news
			for k := range w.Seen {
				started = started || k[0] == last.Season
			}
			if !started {
				s.last = a.premiere(ctx, w.TMDB, last)
			}
		}
		if next != nil && next.Season > 1 && next.Episode == 1 && next.AirDate.Sub(today) <= newsAhead+elsewhereEvery {
			s.next = next
		}
		season := 0
		switch {
		case s.next != nil:
			season = s.next.Season
		case s.last != nil:
			season = s.last.Season
		default:
			continue
		}
		if s.last != nil && s.last.Episode == 1 {
			season = s.last.Season
		}
		if season > 1 {
			if eps, err := a.Ident.Catalog.Season(ctx, w.TMDB, season-1); err == nil {
				s.before = len(eps)
			}
		}
		if t, err := a.Ident.Catalog.Get(ctx, identify.Show, w.TMDB); err == nil {
			s.poster = t.Poster
			if t.Title != "" {
				s.Title = t.Title // as the rest of the dashboard calls it
			}
		}
		shows = append(shows, s)
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	e.busy = false
	e.next = time.Now().Add(elsewhereEvery)
	if failed != nil {
		e.next = time.Now().Add(elsewhereRetry)
		if e.tries++; e.read {
			return // what was read before is the better answer
		}
		// In part: shown, and after a while taken for the whole (one of the
		// two may be out for days).
		e.shows, e.seen, e.read = shows, seen, e.tries >= elsewhereTries && len(list) > 0
		return
	}
	e.shows, e.seen, e.read, e.tries = shows, seen, true, 0
}

// whereYours is the one of your services that has a show, if any.
func (a *API) whereYours(ctx context.Context, show int) ServiceInfo {
	prov, ok := a.Ident.Catalog.(identify.ProviderCatalog)
	if !ok || a.Ident.Region == "" {
		return ServiceInfo{}
	}
	yours, err := a.yourServices(ctx)
	if err != nil || len(yours) == 0 {
		return ServiceInfo{}
	}
	where, err := prov.Providers(ctx, identify.Show, show)
	if err != nil {
		return ServiceInfo{}
	}
	for _, y := range yours {
		if hasProvider(where[a.Ident.Region], y.ids) {
			return y.info
		}
	}
	return ServiceInfo{}
}
