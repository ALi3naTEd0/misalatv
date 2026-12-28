package api

import (
	"context"
	"net/http"
	"sort"
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/identify"
	"github.com/ALi3naTEd0/misalatv/internal/model"
)

// News is a show you watch with something new: an episode out since you
// last watched it, or a new season announced.
type News struct {
	TMDB         int         `json:"tmdb"`
	Title        string      `json:"title"`
	Poster       string      `json:"poster,omitempty"`
	Season       int         `json:"season"`
	Episode      int         `json:"episode"`
	EpisodeTitle string      `json:"episode_title,omitempty"`
	AirDate      string      `json:"air_date"` // YYYY-MM-DD
	Upcoming     bool        `json:"upcoming"` // announced, not out yet
	Service      ServiceInfo `json:"service"`  // where you watched the show, or yours that has it
}

// Schedule is a catalog that knows when a show's episodes air (*TMDB).
type Schedule interface {
	Airing(ctx context.Context, show int) (last, next *identify.Airing, err error)
}

const (
	newsShows    = 40                  // most recently watched shows looked at
	newsOutSince = 45 * 24 * time.Hour // an episode out longer than this is not news
	newsAhead    = 60 * 24 * time.Hour // a premiere further ahead is not news yet
)

// news answers with what is known now. A notice asks for=notice: it has to
// tell what is new from what was not read yet, so it waits for the rest.
func (a *API) news(w http.ResponseWriter, r *http.Request) {
	notice := r.URL.Query().Get("for") == "notice"
	if notice && a.WatchedShows == nil {
		writeJSON(w, []News{}) // no Trakt nor Simkl: Up next's notices are all
		return
	}
	out, whole, err := a.computeNews(r.Context())
	if err != nil {
		a.fail(w, err)
		return
	}
	if !whole && notice {
		http.Error(w, "still reading what you watched", http.StatusServiceUnavailable)
		return
	}
	writeJSON(w, out)
}

// computeNews is the news of the shows MiSalaTV saw you watch and of those
// Trakt and Simkl say you did; whole is false while these are being read.
func (a *API) computeNews(ctx context.Context) (out []News, whole bool, err error) {
	out = []News{}
	if a.Ident == nil {
		return out, true, nil
	}
	sched, ok := a.Ident.Catalog.(Schedule)
	if !ok {
		return out, true, nil
	}
	now := a.now()
	ps, err := a.loadWatched(ctx, now.AddDate(-1, 0, 0))
	if err != nil {
		return nil, false, err
	}
	type show struct {
		tmdb      int
		title     string
		poster    string
		last      time.Time
		service   ServiceInfo
		maxSeason int
		seen      map[[2]int]bool
	}
	by := map[int]*show{}
	var order []*show
	for _, p := range ps { // newest first
		for _, it := range p.items {
			if it.Kind != model.KindEpisode || it.TMDB == 0 || it.Guessed {
				continue
			}
			s := by[it.TMDB]
			if s == nil {
				s = &show{tmdb: it.TMDB, title: it.Title, poster: it.Poster, last: p.sess.StartedAt,
					service: ServiceOf(p.sess.App.ID, p.sess.App.Name), seen: map[[2]int]bool{}}
				by[it.TMDB] = s
				order = append(order, s)
			}
			s.seen[[2]int{it.Season, it.Episode}] = true
			s.maxSeason = max(s.maxSeason, it.Season)
		}
	}
	if len(order) > newsShows {
		order = order[:newsShows]
	}
	today := day(now)
	here := map[int]bool{}
	outside := a.seenElsewhere()
	for _, s := range order {
		here[s.tmdb] = true
		for k := range outside[s.tmdb] { // a season seen again here is not the last one seen
			s.seen[k] = true
			s.maxSeason = max(s.maxSeason, k[0])
		}
		last, next, err := sched.Airing(ctx, s.tmdb)
		if err != nil {
			continue
		}
		if last != nil && last.Season == s.maxSeason+1 {
			last = a.premiere(ctx, s.tmdb, last)
		}
		n := News{TMDB: s.tmdb, Title: s.title, Poster: s.poster, Service: s.service}
		switch {
		// out since you last watched it, and you were caught up (behind,
		// Up next already says what comes next)
		case last != nil && !s.seen[[2]int{last.Season, last.Episode}] &&
			!last.AirDate.Before(day(s.last)) && today.Sub(last.AirDate) <= newsOutSince &&
			caughtUp(s.seen, s.maxSeason, last):
			n.Season, n.Episode, n.EpisodeTitle = last.Season, last.Episode, last.Name
			n.AirDate = last.AirDate.Format("2006-01-02")
		// the next season announced (after the one you watched)
		case next != nil && next.Episode == 1 && next.Season == s.maxSeason+1 && next.AirDate.Sub(today) <= newsAhead:
			n.Season, n.Episode, n.EpisodeTitle, n.Upcoming = next.Season, 1, next.Name, true
			n.AirDate = next.AirDate.Format("2006-01-02")
		default:
			continue
		}
		out = append(out, n)
	}
	more, whole := a.newsElsewhere(ctx, sched, here, today)
	out = append(out, more...)
	// out now first, newest first; then what is coming, soonest first
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Upcoming != out[j].Upcoming {
			return !out[i].Upcoming
		}
		if out[i].Upcoming {
			return out[i].AirDate < out[j].AirDate
		}
		return out[i].AirDate > out[j].AirDate
	})
	return out, whole, nil
}

func day(t time.Time) time.Time { return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC) }

// premiere is the first episode of the season last is in. A whole season out
// on one day has its end as the latest episode, and it is its start that is
// news (One Night in Idaho, 2026-12-28).
func (a *API) premiere(ctx context.Context, show int, last *identify.Airing) *identify.Airing {
	if last.Episode <= 1 {
		return last
	}
	eps, err := a.Ident.Catalog.Season(ctx, show, last.Season)
	if err != nil {
		return last
	}
	for _, e := range eps {
		if at, err := time.Parse("2006-01-02", e.AirDate); e.Number == 1 && err == nil {
			return &identify.Airing{Season: last.Season, Episode: 1, Name: e.Name, AirDate: at}
		}
	}
	return last
}

// caughtUp: you saw one of the three episodes before this one, or (a season
// premiere) the season before.
func caughtUp(seen map[[2]int]bool, maxSeason int, e *identify.Airing) bool {
	if e.Episode == 1 {
		return maxSeason == e.Season-1
	}
	for n := e.Episode - 1; n >= max(1, e.Episode-3); n-- {
		if seen[[2]int{e.Season, n}] {
			return true
		}
	}
	return false
}
