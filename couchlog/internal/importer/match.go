package importer

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"sync"
	"time"

	"github.com/ALi3naTEd0/couchlog/internal/identify"
	"github.com/ALi3naTEd0/couchlog/internal/store"
)

// Catalog finds titles: by name, or by an IMDb / TVDB id (*identify.TMDB).
type Catalog interface {
	Search(ctx context.Context, q string) ([]identify.Title, error)
	Find(ctx context.Context, id, source string) ([]identify.Title, error)
}

// Result is a file matched to TMDB.
type Result struct {
	Watched []store.Watched
	Ratings []store.Rating
	Missed  []Row // titles TMDB did not know, or that could be several
}

// Workers is how many lookups run at once (TMDB allows ~50 a second).
const Workers = 4

// Match looks up each title once and turns the rows into viewings and
// ratings to store. progress, when not nil, hears how many distinct titles
// are done out of how many.
func Match(ctx context.Context, cat Catalog, p Parsed, now time.Time, progress func(done, total int)) Result {
	type found struct {
		t  identify.Title
		ok bool
	}
	keys := map[string][]int{}
	var order []string
	for i, r := range p.Rows {
		k := keyOf(r)
		if _, ok := keys[k]; !ok {
			order = append(order, k)
		}
		keys[k] = append(keys[k], i)
	}
	res := make(map[string]found, len(order))
	var mu sync.Mutex
	done := 0
	jobs := make(chan string)
	var wg sync.WaitGroup
	for w := 0; w < Workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for k := range jobs {
				t, ok := resolve(ctx, cat, p.Rows[keys[k][0]])
				mu.Lock()
				res[k] = found{t, ok}
				done++
				if progress != nil {
					progress(done, len(order))
				}
				mu.Unlock()
			}
		}()
	}
	for _, k := range order {
		if ctx.Err() != nil {
			break
		}
		jobs <- k
	}
	close(jobs)
	wg.Wait()

	var out Result
	rated := map[string]store.Rating{}
	for _, k := range order {
		f := res[k]
		for _, i := range keys[k] {
			r := p.Rows[i]
			if !f.ok {
				out.Missed = append(out.Missed, r)
				continue
			}
			kind := "movie"
			if f.t.Kind == identify.Show {
				kind = "show"
			}
			if r.Watched {
				w := store.Watched{Source: p.Source, Kind: kind, TMDB: f.t.TMDB, Title: f.t.Title, Year: f.t.Year, WatchedAt: r.WatchedAt}
				if kind == "show" && r.Kind == "episode" && r.Season > 0 && r.Episode > 0 {
					w.Season, w.Episode = r.Season, r.Episode
				}
				if !w.WatchedAt.IsZero() && w.WatchedAt.After(now) {
					w.WatchedAt = time.Time{}
				}
				out.Watched = append(out.Watched, w)
			}
			if r.Rating > 0 && r.Kind != "episode" {
				at := r.WatchedAt
				if at.IsZero() || at.After(now) {
					at = now
				}
				rk := fmt.Sprintf("%s:%d", kind, f.t.TMDB)
				if old, ok := rated[rk]; !ok || !at.Before(old.RatedAt) { // the latest rating of a title counts
					rated[rk] = store.Rating{Kind: kind, TMDB: f.t.TMDB, Rating: r.Rating, Title: f.t.Title, Year: f.t.Year, Source: p.Source, RatedAt: at}
				}
			}
		}
	}
	for _, r := range rated {
		out.Ratings = append(out.Ratings, r)
	}
	sort.Slice(out.Ratings, func(i, j int) bool { return out.Ratings[i].RatedAt.Before(out.Ratings[j].RatedAt) })
	return out
}

func keyOf(r Row) string {
	k := r.Kind
	if k == "episode" {
		k = "show"
	}
	switch {
	case r.TMDB > 0:
		return k + ":tmdb:" + strconv.Itoa(r.TMDB)
	case r.IMDb != "" && r.Kind != "episode":
		return k + ":imdb:" + r.IMDb
	case r.TVDB != "" && (r.Kind == "episode" || r.Kind == "show"):
		return k + ":tvdb:" + r.TVDB
	}
	return k + ":" + fold(r.Title) + ":" + strconv.Itoa(r.Year)
}

// resolve finds the film or show a row is about.
func resolve(ctx context.Context, cat Catalog, r Row) (identify.Title, bool) {
	want := r.Kind
	if want == "episode" {
		want = "show"
	}
	if r.TMDB > 0 {
		k := identify.Movie
		if want == "show" {
			k = identify.Show
		}
		return identify.Title{Kind: k, TMDB: r.TMDB, Title: r.Title, Year: r.Year}, true
	}
	if r.IMDb != "" && r.Kind != "episode" {
		if ts, err := cat.Find(ctx, r.IMDb, "imdb_id"); err == nil {
			if t, ok := pick(ts, want); ok {
				return t, true
			}
		}
	}
	if r.TVDB != "" && want == "show" {
		if ts, err := cat.Find(ctx, r.TVDB, "tvdb_id"); err == nil {
			if t, ok := pick(ts, "show"); ok {
				return t, true
			}
		}
	}
	if r.Title == "" {
		return identify.Title{}, false
	}
	ts, err := cat.Search(ctx, r.Title)
	if err != nil {
		return identify.Title{}, false
	}
	return best(ts, r.Title, r.Year, want)
}

func pick(ts []identify.Title, want string) (identify.Title, bool) {
	for _, t := range ts {
		if want == "" || kindName(t.Kind) == want {
			return t, true
		}
	}
	return identify.Title{}, false
}

func kindName(k identify.Kind) string {
	if k == identify.Show {
		return "show"
	}
	return "movie"
}

// best is the search result with the same name and year. Without a name
// that matches, only a result from the same year that TMDB ranked first
// counts; without a year, only the same name.
func best(ts []identify.Title, title string, year int, want string) (identify.Title, bool) {
	name := fold(title)
	sameName := func(t identify.Title) bool {
		if fold(t.Title) == name || fold(t.OriginalTitle) == name {
			return true
		}
		for _, a := range t.AltNames {
			if fold(a) == name {
				return true
			}
		}
		return false
	}
	near := func(t identify.Title) bool { return year == 0 || t.Year == 0 || abs(t.Year-year) <= 1 }
	var cands []identify.Title
	for _, t := range ts {
		if want == "" || kindName(t.Kind) == want {
			cands = append(cands, t)
		}
	}
	for _, t := range cands {
		if sameName(t) && (year == 0 || t.Year == year) {
			return t, true
		}
	}
	for _, t := range cands {
		if sameName(t) && near(t) {
			return t, true
		}
	}
	if year > 0 && len(cands) > 0 && cands[0].Year == year {
		return cands[0], true
	}
	return identify.Title{}, false
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}
