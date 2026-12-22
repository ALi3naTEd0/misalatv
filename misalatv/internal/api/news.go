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
	Service      ServiceInfo `json:"service"`  // where you watched the show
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

func (a *API) news(w http.ResponseWriter, r *http.Request) {
	out, err := a.computeNews(r.Context())
	if err != nil {
		a.fail(w, err)
		return
	}
	writeJSON(w, out)
}

func (a *API) computeNews(ctx context.Context) ([]News, error) {
	out := []News{}
	if a.Ident == nil {
		return out, nil
	}
	sched, ok := a.Ident.Catalog.(Schedule)
	if !ok {
		return out, nil
	}
	now := a.now()
	ps, err := a.loadWatched(ctx, now.AddDate(-1, 0, 0))
	if err != nil {
		return nil, err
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
	day := func(t time.Time) time.Time { return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC) }
	today := day(now)
	for _, s := range order {
		last, next, err := sched.Airing(ctx, s.tmdb)
		if err != nil {
			continue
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
	return out, nil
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
