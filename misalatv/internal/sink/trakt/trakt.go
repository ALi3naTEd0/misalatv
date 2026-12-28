// Package trakt sends your history to Trakt (trakt.tv) by external ID.
package trakt

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"sync"
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/model"
	"github.com/ALi3naTEd0/misalatv/internal/sink"
)

// Window is how far a play in your Trakt history may be from an entry's
// watched time and still be that viewing (Trakt keeps the time you send,
// but plays may come from other apps, like Plex).
const Window = 12 * time.Hour

// Trakt is the destination.
type Trakt struct {
	ClientID string
	// Token returns a valid access token (MiSalaTV's device login).
	Token   func(context.Context) (string, error)
	BaseURL string // "" = https://api.trakt.tv
	sink.Client
}

// Name implements sink.Sink.
func (t *Trakt) Name() string { return "trakt" }

func (t *Trakt) base() string {
	if t.BaseURL != "" {
		return t.BaseURL
	}
	return "https://api.trakt.tv"
}

func (t *Trakt) headers(ctx context.Context, auth bool) (map[string]string, error) {
	h := map[string]string{"trakt-api-key": t.ClientID, "trakt-api-version": "2"}
	if auth {
		tok, err := t.Token(ctx)
		if err != nil {
			return nil, err
		}
		h["Authorization"] = "Bearer " + tok
	}
	return h, nil
}

type ids struct {
	Trakt int    `json:"trakt,omitempty"`
	IMDb  string `json:"imdb,omitempty"`
	TMDB  int    `json:"tmdb,omitempty"`
	TVDB  int    `json:"tvdb,omitempty"`
	Slug  string `json:"slug,omitempty"` // its name in trakt.tv's addresses
}

// slugs are the names of titles in trakt.tv's addresses, by kind and TMDB
// id, as Trakt's answers give them (a scrobble, your lists). A title's page
// then opens without asking Trakt again, also while Trakt asks to wait.
var slugs sync.Map // "movie:603" → "the-matrix-1999"

func slugKey(kind string, tmdb int) string { return fmt.Sprintf("%s:%d", kind, tmdb) }

func remember(kind string, x ids) {
	if x.TMDB != 0 && x.Slug != "" {
		slugs.Store(slugKey(kind, x.TMDB), x.Slug)
	}
}

func idsOf(it model.Item) ids {
	x := ids{IMDb: it.IMDb, TMDB: it.TMDB}
	if it.Kind == model.KindEpisode {
		x.TVDB = it.TVDB // a movie's TVDB id is not what Trakt matches on
	}
	return x
}

func (a ids) same(b ids) bool {
	return a.IMDb != "" && a.IMDb == b.IMDb || a.TMDB != 0 && a.TMDB == b.TMDB || a.TVDB != 0 && a.TVDB == b.TVDB
}

type play struct {
	ID        int64     `json:"id"`
	WatchedAt time.Time `json:"watched_at"`
	Movie     *struct {
		IDs ids `json:"ids"`
	} `json:"movie"`
	Show *struct {
		IDs ids `json:"ids"`
	} `json:"show"`
	Episode *struct {
		Season int `json:"season"`
		Number int `json:"number"`
	} `json:"episode"`
}

// history lists your plays of one kind ("movies", "episodes") in a range.
func (t *Trakt) history(ctx context.Context, kind string, from, to time.Time) ([]play, error) {
	h, err := t.headers(ctx, true)
	if err != nil {
		return nil, err
	}
	var out []play
	for page := 1; page <= 30; page++ {
		q := url.Values{"start_at": {from.UTC().Format(time.RFC3339)}, "end_at": {to.UTC().Format(time.RFC3339)},
			"page": {fmt.Sprint(page)}, "limit": {"100"}}
		var batch []play
		if err := t.Do(ctx, "GET", t.base()+"/sync/history/"+kind+"?"+q.Encode(), h, nil, &batch, false); err != nil {
			return nil, fmt.Errorf("trakt: reading your history: %w", err)
		}
		out = append(out, batch...)
		if len(batch) < 100 {
			break
		}
	}
	return out, nil
}

// match is the play of e in plays (closest in time within Window), or nil.
func match(e sink.Entry, plays []play) *play {
	want := idsOf(e.Item)
	at := time.UnixMilli(e.WatchedAt)
	var best *play
	var bestGap time.Duration
	for i, p := range plays {
		var got ids
		if e.Item.Kind == model.KindMovie {
			if p.Movie == nil {
				continue
			}
			got = p.Movie.IDs
		} else {
			if p.Show == nil || p.Episode == nil || p.Episode.Season != e.Item.Season || p.Episode.Number != e.Item.Episode {
				continue
			}
			got = p.Show.IDs
		}
		gap := p.WatchedAt.Sub(at)
		if gap < 0 {
			gap = -gap
		}
		if gap <= Window && want.same(got) && (best == nil || gap < bestGap) {
			best, bestGap = &plays[i], gap
		}
	}
	return best
}

func kindOf(it model.Item) string {
	if it.Kind == model.KindMovie {
		return "movies"
	}
	return "episodes"
}

// plays reads your history around the entries, per kind.
func (t *Trakt) plays(ctx context.Context, entries []sink.Entry) (map[string][]play, error) {
	out := map[string][]play{}
	ranges := map[string][2]time.Time{}
	for _, e := range entries {
		k, at := kindOf(e.Item), time.UnixMilli(e.WatchedAt)
		r, ok := ranges[k]
		if !ok || at.Add(-Window).Before(r[0]) {
			r[0] = at.Add(-Window)
		}
		if !ok || at.Add(Window).After(r[1]) {
			r[1] = at.Add(Window)
		}
		ranges[k] = r
	}
	for k, r := range ranges {
		p, err := t.history(ctx, k, r[0], r[1])
		if err != nil {
			return nil, err
		}
		out[k] = p
	}
	return out, nil
}

// exists reports whether Trakt has the title (by any ID).
func (t *Trakt) exists(ctx context.Context, it model.Item) (bool, error) {
	typ := "movie"
	if it.Kind == model.KindEpisode {
		typ = "show"
	}
	h, _ := t.headers(ctx, false)
	x := idsOf(it)
	tried := false
	for _, q := range []struct{ src, id string }{{"imdb", x.IMDb}, {"tmdb", itoa(x.TMDB)}, {"tvdb", itoa(x.TVDB)}} {
		if q.id == "" {
			continue
		}
		tried = true
		var res []map[string]any
		if err := t.Do(ctx, "GET", t.base()+"/search/"+q.src+"/"+url.PathEscape(q.id)+"?type="+typ, h, nil, &res, false); err != nil {
			return false, err
		}
		// An IMDb id shared by a movie and a show answers with the movie
		// even for type=show: only a hit of the right type counts.
		for _, r := range res {
			if r["type"] == typ && r[typ] != nil {
				if m, ok := r[typ].(map[string]any); ok {
					x, _ := m["ids"].(map[string]any)
					slug, _ := x["slug"].(string)
					remember(typ, ids{TMDB: it.TMDB, Slug: slug})
				}
				return true, nil
			}
		}
	}
	if !tried {
		return false, fmt.Errorf("trakt: no external IDs")
	}
	return false, nil
}

func itoa(n int) string {
	if n == 0 {
		return ""
	}
	return fmt.Sprint(n)
}

// Check implements sink.Sink: already in your history (Added), on Trakt
// but not in your history (Ready), or not on Trakt yet (NotFound).
func (t *Trakt) Check(ctx context.Context, entries []sink.Entry) ([]sink.Result, error) {
	plays, err := t.plays(ctx, entries)
	if err != nil {
		return nil, err
	}
	out := make([]sink.Result, 0, len(entries))
	for _, e := range entries {
		r := sink.Result{ItemID: e.Item.ID}
		if match(e, plays[kindOf(e.Item)]) != nil {
			r.Status, r.Error = model.Added, "Already in your history"
		} else if ok, err := t.exists(ctx, e.Item); err != nil {
			r.Status, r.Error, r.Waits = model.Failed, err.Error(), sink.Waits(err)
		} else if ok {
			r.Status = model.Ready
		} else {
			r.Status, r.Error = model.NotFound, "Not on Trakt yet"
		}
		out = append(out, r)
	}
	return out, nil
}

// Peek implements sink.Peeker.
func (t *Trakt) Peek(ctx context.Context, entries []sink.Entry) (map[int64]bool, error) {
	plays, err := t.plays(ctx, entries)
	if err != nil {
		return nil, err
	}
	have := map[int64]bool{}
	for _, e := range entries {
		if match(e, plays[kindOf(e.Item)]) != nil {
			have[e.Item.ID] = true
		}
	}
	return have, nil
}

// bodyFor is the /sync/history body for one play.
func bodyFor(e sink.Entry) map[string]any {
	at := time.UnixMilli(e.WatchedAt).UTC().Format("2006-01-02T15:04:05.000Z")
	if e.Item.Kind == model.KindMovie {
		return map[string]any{"movies": []any{map[string]any{"watched_at": at, "ids": idsOf(e.Item)}}}
	}
	return map[string]any{"shows": []any{map[string]any{
		"ids": idsOf(e.Item),
		"seasons": []any{map[string]any{"number": e.Item.Season,
			"episodes": []any{map[string]any{"number": e.Item.Episode, "watched_at": at}}}},
	}}}
}

// Push implements sink.Sink: one play per entry, at its watched time.
func (t *Trakt) Push(ctx context.Context, entries []sink.Entry) ([]sink.Result, error) {
	h, err := t.headers(ctx, true)
	if err != nil {
		return nil, err
	}
	out := make([]sink.Result, 0, len(entries))
	for _, e := range entries {
		r := sink.Result{ItemID: e.Item.ID}
		x := idsOf(e.Item)
		if x.IMDb == "" && x.TMDB == 0 && x.TVDB == 0 {
			r.Status, r.Error = model.NotFound, "No external IDs"
			out = append(out, r)
			continue
		}
		var res struct {
			Added    map[string]int `json:"added"`
			NotFound map[string]any `json:"not_found"`
		}
		if err := t.Do(ctx, "POST", t.base()+"/sync/history", h, bodyFor(e), &res, true); err != nil {
			r.Status, r.Error, r.Waits = model.Failed, "Trakt: "+err.Error(), sink.Waits(err)
		} else if res.Added["movies"]+res.Added["episodes"] >= 1 {
			r.Status = model.Added
		} else if notEmpty(res.NotFound) {
			r.Status, r.Error = model.NotFound, "Not on Trakt yet"
		} else {
			r.Status, r.Error = model.Failed, "Trakt added nothing"
		}
		out = append(out, r)
	}
	return out, nil
}

func notEmpty(m map[string]any) bool {
	for _, v := range m {
		if l, ok := v.([]any); ok && len(l) > 0 {
			return true
		}
	}
	return false
}

// Remove implements sink.Sink: takes out only the play at the entry's
// watched time (by its history id), never other viewings of the title.
// A play that is not there anymore counts as removed.
func (t *Trakt) Remove(ctx context.Context, entries []sink.Entry) ([]sink.Result, error) {
	plays, err := t.plays(ctx, entries)
	if err != nil {
		return nil, err
	}
	h, err := t.headers(ctx, true)
	if err != nil {
		return nil, err
	}
	out := make([]sink.Result, 0, len(entries))
	for _, e := range entries {
		r := sink.Result{ItemID: e.Item.ID, Status: model.Removed}
		p := match(e, plays[kindOf(e.Item)])
		if p == nil {
			r.Error = "Not in your Trakt history"
			out = append(out, r)
			continue
		}
		var res struct {
			Deleted map[string]int `json:"deleted"`
		}
		if err := t.Do(ctx, "POST", t.base()+"/sync/history/remove", h, map[string]any{"ids": []int64{p.ID}}, &res, true); err != nil {
			r.Status, r.Error, r.Waits = model.Failed, "Trakt: "+err.Error(), sink.Waits(err)
		}
		out = append(out, r)
	}
	return out, nil
}

var _ sink.Sink = (*Trakt)(nil)

// Scrobble implements sink.Live (POST /scrobble/{start,pause,stop}).
func (t *Trakt) Scrobble(ctx context.Context, action string, it model.Item, progress float64) (bool, error) {
	h, err := t.headers(ctx, true)
	if err != nil {
		return false, err
	}
	body := map[string]any{"progress": round2(progress)}
	if it.Kind == model.KindMovie {
		body["movie"] = map[string]any{"ids": idsOf(it)}
	} else {
		body["show"] = map[string]any{"ids": idsOf(it)}
		body["episode"] = map[string]any{"season": it.Season, "number": it.Episode}
	}
	type title struct {
		IDs ids `json:"ids"`
	}
	var res struct {
		Action string `json:"action"`
		Movie  title  `json:"movie"`
		Show   title  `json:"show"`
	}
	err = t.Do(ctx, "POST", t.base()+"/scrobble/"+action, h, body, &res, true)
	var st *sink.Status
	if errors.As(err, &st) && action == "stop" && (st.Code == 409 || st.Code == 422) {
		// 409: already completed within the last hour (counted then);
		// 422: too little progress to keep. Neither is a new watch.
		return false, nil
	}
	if err != nil {
		return false, err
	}
	remember("movie", res.Movie.IDs)
	remember("show", res.Show.IDs)
	return res.Action == "scrobble", nil
}

func round2(p float64) float64 { return float64(int(p*100+0.5)) / 100 }

// Seen implements sink.Seer: the movies and shows in your Trakt watched
// lists, by TMDB id (read only).
func (t *Trakt) Seen(ctx context.Context) (map[string]bool, error) {
	h, err := t.headers(ctx, true)
	if err != nil {
		return nil, err
	}
	out := map[string]bool{}
	for _, kind := range []string{"movies", "shows"} {
		var list []struct {
			Movie *struct {
				IDs ids `json:"ids"`
			} `json:"movie"`
			Show *struct {
				IDs ids `json:"ids"`
			} `json:"show"`
		}
		q, group := "", "movies"
		if kind == "shows" {
			q, group = "?extended=noseasons", "episodes" // which episodes is not needed
		}
		if err := t.list(ctx, "/sync/watched/"+kind+q, group, "watched_at", h, &list); err != nil {
			return nil, fmt.Errorf("trakt: reading what you watched: %w", err)
		}
		for _, x := range list {
			switch {
			case x.Movie != nil && x.Movie.IDs.TMDB != 0:
				out[fmt.Sprintf("movie:%d", x.Movie.IDs.TMDB)] = true
				remember("movie", x.Movie.IDs)
			case x.Show != nil && x.Show.IDs.TMDB != 0:
				out[fmt.Sprintf("show:%d", x.Show.IDs.TMDB)] = true
				remember("show", x.Show.IDs)
			}
		}
	}
	return out, nil
}

// WatchedShows implements sink.ShowSeer: your Trakt watched shows (read only).
func (t *Trakt) WatchedShows(ctx context.Context) ([]sink.WatchedShow, error) {
	h, err := t.headers(ctx, true)
	if err != nil {
		return nil, err
	}
	var list []struct {
		LastAt time.Time `json:"last_watched_at"`
		Show   *struct {
			Title string `json:"title"`
			IDs   ids    `json:"ids"`
		} `json:"show"`
		Seasons []struct {
			Number   int `json:"number"`
			Episodes []struct {
				Number int `json:"number"`
			} `json:"episodes"`
		} `json:"seasons"`
	}
	if err := t.list(ctx, "/sync/watched/shows", "episodes", "watched_at", h, &list); err != nil {
		return nil, fmt.Errorf("trakt: reading what you watched: %w", err)
	}
	var out []sink.WatchedShow
	for _, x := range list {
		if x.Show == nil || x.Show.IDs.TMDB == 0 {
			continue
		}
		w := sink.WatchedShow{TMDB: x.Show.IDs.TMDB, Title: x.Show.Title, LastAt: x.LastAt, Seen: map[[2]int]bool{}}
		for _, se := range x.Seasons {
			for _, e := range se.Episodes {
				if se.Number > 0 {
					w.Seen[[2]int{se.Number, e.Number}] = true
				}
			}
		}
		out = append(out, w)
	}
	return out, nil
}

// ForgetPlayback implements sink.PlaybackForgetter: the paused-at progress
// Trakt keeps for the item (GET /sync/playback, DELETE /sync/playback/{id}).
// Only that item's entries go; other titles' progress stays.
func (t *Trakt) ForgetPlayback(ctx context.Context, it model.Item) error {
	h, err := t.headers(ctx, true)
	if err != nil {
		return err
	}
	kind := "movies"
	if it.Kind == model.KindEpisode {
		kind = "episodes"
	}
	var list []play
	if err := t.Do(ctx, "GET", t.base()+"/sync/playback/"+kind, h, nil, &list, false); err != nil {
		return fmt.Errorf("trakt: reading your progress: %w", err)
	}
	want := idsOf(it)
	for _, p := range list {
		var match bool
		switch {
		case it.Kind == model.KindMovie && p.Movie != nil:
			match = want.same(p.Movie.IDs)
		case it.Kind == model.KindEpisode && p.Show != nil && p.Episode != nil:
			match = want.same(p.Show.IDs) && p.Episode.Season == it.Season && p.Episode.Number == it.Episode
		}
		if !match {
			continue
		}
		err := t.Do(ctx, "DELETE", t.base()+"/sync/playback/"+fmt.Sprint(p.ID), h, nil, nil, true)
		var st *sink.Status
		if err != nil && !(errors.As(err, &st) && st.Code == 404) { // gone already
			return fmt.Errorf("trakt: removing your progress: %w", err)
		}
	}
	return nil
}

// Watchlist implements sink.Lister: your Trakt watchlist (read only).
func (t *Trakt) Watchlist(ctx context.Context) ([]sink.Wanted, error) {
	h, err := t.headers(ctx, true)
	if err != nil {
		return nil, err
	}
	type title struct {
		Title string `json:"title"`
		Year  int    `json:"year"`
		IDs   ids    `json:"ids"`
	}
	var out []sink.Wanted
	for _, kind := range []string{"movies", "shows"} {
		var list []struct {
			Movie *title `json:"movie"`
			Show  *title `json:"show"`
		}
		if err := t.list(ctx, "/sync/watchlist/"+kind, kind, "watchlisted_at", h, &list); err != nil {
			return nil, fmt.Errorf("trakt: reading your watchlist: %w", err)
		}
		for _, x := range list {
			switch {
			case x.Movie != nil:
				remember("movie", x.Movie.IDs)
				out = append(out, sink.Wanted{Kind: "movie", TMDB: x.Movie.IDs.TMDB, IMDb: x.Movie.IDs.IMDb, Title: x.Movie.Title, Year: x.Movie.Year})
			case x.Show != nil:
				remember("show", x.Show.IDs)
				out = append(out, sink.Wanted{Kind: "show", TMDB: x.Show.IDs.TMDB, IMDb: x.Show.IDs.IMDb, Title: x.Show.Title, Year: x.Show.Year})
			}
		}
	}
	return out, nil
}

// Ratings implements sink.Rater: your Trakt ratings of films and shows.
func (t *Trakt) Ratings(ctx context.Context) ([]sink.Rated, error) {
	h, err := t.headers(ctx, true)
	if err != nil {
		return nil, err
	}
	var out []sink.Rated
	for _, kind := range []string{"movies", "shows"} {
		var list []struct {
			Rating int `json:"rating"`
			Movie  *struct {
				Title string `json:"title"`
				Year  int    `json:"year"`
				IDs   ids    `json:"ids"`
			} `json:"movie"`
			Show *struct {
				Title string `json:"title"`
				Year  int    `json:"year"`
				IDs   ids    `json:"ids"`
			} `json:"show"`
		}
		if err := t.list(ctx, "/sync/ratings/"+kind, kind, "rated_at", h, &list); err != nil {
			return nil, fmt.Errorf("trakt: reading your ratings: %w", err)
		}
		for _, x := range list {
			if x.Rating < 1 || x.Rating > 10 {
				continue
			}
			switch {
			case x.Movie != nil && x.Movie.IDs.TMDB != 0:
				remember("movie", x.Movie.IDs)
				out = append(out, sink.Rated{Kind: "movie", TMDB: x.Movie.IDs.TMDB, Rating: x.Rating, Title: x.Movie.Title, Year: x.Movie.Year})
			case x.Show != nil && x.Show.IDs.TMDB != 0:
				remember("show", x.Show.IDs)
				out = append(out, sink.Rated{Kind: "show", TMDB: x.Show.IDs.TMDB, Rating: x.Rating, Title: x.Show.Title, Year: x.Show.Year})
			}
		}
	}
	return out, nil
}

// Rate implements sink.Rater (POST /sync/ratings, /sync/ratings/remove).
func (t *Trakt) Rate(ctx context.Context, kind string, tmdb, rating int) error {
	h, err := t.headers(ctx, true)
	if err != nil {
		return err
	}
	entry := map[string]any{"ids": map[string]any{"tmdb": tmdb}}
	path := "/sync/ratings/remove"
	if rating > 0 {
		entry["rating"] = rating
		path = "/sync/ratings"
	}
	key := "movies"
	if kind == "show" {
		key = "shows"
	}
	if err := t.Do(ctx, "POST", t.base()+path, h, map[string]any{key: []any{entry}}, nil, true); err != nil {
		return fmt.Errorf("trakt: rating: %w", err)
	}
	t.forget("/sync/ratings/")
	return nil
}

// KnownPage is the address of a title's own page on trakt.tv when Trakt has
// already named the title in some answer, "" when it has not: it asks nothing.
func KnownPage(kind string, tmdb, season, episode int) string {
	slug, ok := slugs.Load(slugKey(kind, tmdb))
	if !ok {
		return ""
	}
	u := "https://trakt.tv/" + kind + "s/" + url.PathEscape(slug.(string))
	if kind == "show" && season > 0 && episode > 0 {
		u += fmt.Sprintf("/seasons/%d/episodes/%d", season, episode)
	}
	return u
}

// Page is the address of a title's own page on trakt.tv (an episode's when
// season and episode are given), found by its TMDB id; kind is "movie" or
// "show". Trakt's site has no address by TMDB id other than a search. A
// title Trakt already named in another answer is not asked for again.
func (t *Trakt) Page(ctx context.Context, kind string, tmdb, season, episode int) (string, error) {
	if kind != "movie" && kind != "show" {
		return "", fmt.Errorf("trakt page: kind %q", kind)
	}
	if u := KnownPage(kind, tmdb, season, episode); u != "" {
		return u, nil
	}
	h, err := t.headers(ctx, false)
	if err != nil {
		return "", err
	}
	var res []map[string]json.RawMessage // {"type": "movie", "movie": {...}}
	if err := t.Do(ctx, "GET", fmt.Sprintf("%s/search/tmdb/%d?type=%s", t.base(), tmdb, kind), h, nil, &res, false); err != nil {
		return "", err
	}
	for _, r := range res {
		var it struct {
			IDs struct {
				Slug string `json:"slug"`
			} `json:"ids"`
		}
		if json.Unmarshal(r[kind], &it) != nil {
			continue
		}
		if slug := it.IDs.Slug; slug != "" {
			remember(kind, ids{TMDB: tmdb, Slug: slug})
			return KnownPage(kind, tmdb, season, episode), nil
		}
	}
	return "", errors.New("trakt page: not found")
}

// EpisodeRuntime is an episode's length in minutes as Trakt lists it, for a
// show TMDB has no lengths for yet (new on a service): 0 when Trakt has none.
func (t *Trakt) EpisodeRuntime(ctx context.Context, tmdb, season, episode int) (int, error) {
	m, _, err := t.Episode(ctx, tmdb, season, episode)
	return m, err
}

// Episode is an episode's length in minutes and its title as Trakt lists them.
// Answers are kept for a while: the same episodes are asked about over and
// over (Up next on every dashboard, the week's episodes with no length, an
// episode guessed from where it ended), and Trakt's limits are per address.
func (t *Trakt) Episode(ctx context.Context, tmdb, season, episode int) (int, string, error) {
	key := [3]int{tmdb, season, episode}
	if f, ok := episodes.get(key); ok {
		return f.runtime, f.title, nil
	}
	show, err := t.showID(ctx, tmdb)
	if err != nil {
		return 0, "", err
	}
	if show == 0 {
		episodes.put(key, episodeFacts{})
		return 0, "", nil
	}
	h, err := t.headers(ctx, false)
	if err != nil {
		return 0, "", err
	}
	var ep struct {
		Runtime int    `json:"runtime"`
		Title   string `json:"title"`
	}
	err = t.Do(ctx, "GET", fmt.Sprintf("%s/shows/%d/seasons/%d/episodes/%d?extended=full", t.base(), show, season, episode), h, nil, &ep, false)
	var st *sink.Status
	if errors.As(err, &st) && st.Code == http.StatusNotFound {
		episodes.put(key, episodeFacts{}) // not listed (yet)
		return 0, "", nil
	}
	if err != nil {
		return 0, "", err
	}
	episodes.put(key, episodeFacts{runtime: ep.Runtime, title: ep.Title})
	return ep.Runtime, ep.Title, nil
}

// showID is Trakt's own id for a show, by its TMDB id (0: Trakt has none).
func (t *Trakt) showID(ctx context.Context, tmdb int) (int, error) {
	if id, ok := shows.get(tmdb); ok {
		return id, nil
	}
	h, err := t.headers(ctx, false)
	if err != nil {
		return 0, err
	}
	var res []struct {
		Show struct {
			IDs struct {
				Trakt int    `json:"trakt"`
				Slug  string `json:"slug"`
			} `json:"ids"`
		} `json:"show"`
	}
	if err := t.Do(ctx, "GET", fmt.Sprintf("%s/search/tmdb/%d?type=show", t.base(), tmdb), h, nil, &res, false); err != nil {
		return 0, err
	}
	id := 0
	if len(res) > 0 {
		id = res[0].Show.IDs.Trakt
		remember("show", ids{TMDB: tmdb, Slug: res[0].Show.IDs.Slug})
	}
	shows.put(tmdb, id)
	return id, nil
}

type episodeFacts struct {
	runtime int
	title   string
}

// What Trakt answered about shows and episodes, for answerFor: a new
// episode's length or name may show up within the day.
const answerFor = 6 * time.Hour

var (
	shows    = &answers[int, int]{}
	episodes = &answers[[3]int, episodeFacts]{}
)

// answers holds what Trakt said for answerFor.
type answers[K comparable, V any] struct {
	mu sync.Mutex
	m  map[K]keptValue[V]
}

type keptValue[V any] struct {
	v  V
	at time.Time
}

func (k *answers[K, V]) get(key K) (V, bool) {
	k.mu.Lock()
	defer k.mu.Unlock()
	x, ok := k.m[key]
	if !ok || time.Since(x.at) > answerFor {
		var zero V
		return zero, false
	}
	return x.v, true
}

func (k *answers[K, V]) put(key K, v V) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.m == nil {
		k.m = map[K]keptValue[V]{}
	}
	if len(k.m) > 5000 { // a long-running server: start over rather than grow
		k.m = map[K]keptValue[V]{}
	}
	k.m[key] = keptValue[V]{v, time.Now()}
}
