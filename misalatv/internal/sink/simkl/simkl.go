// Package simkl sends your history to Simkl (simkl.com) by external ID.
package simkl

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/model"
	"github.com/ALi3naTEd0/misalatv/internal/sink"
)

// Simkl is the destination. Simkl keeps whether you watched something, not
// each viewing, so Check looks at your lists and Remove unmarks the title
// or episode.
type Simkl struct {
	ClientID string
	Token    func(context.Context) (string, error)
	BaseURL  string // "" = https://api.simkl.com
	sink.Client
}

// cache holds your Simkl lists for every Simkl value of the same app (the
// deliveries, the dashboard's lists and ratings share one read). It is
// read again only when /sync/activities says something changed: Simkl
// asks apps to check that first, and the full read is heavy.
type cache struct {
	mu        sync.Mutex
	account   string // whose lists: the sign-in they were read with
	lists     *lists
	activity  map[string]string // /sync/activities when lists was read, by list
	checkedAt time.Time         // last /sync/activities call
	stale     bool              // we changed your lists since
}

// checkEvery is how often /sync/activities is asked while lists are cached:
// it counts for the daily quota too, and Simkl asks for 15 minutes or more.
const checkEvery = 15 * time.Minute

var (
	cachesMu sync.Mutex
	caches   = map[string]*cache{}
)

func (s *Simkl) cache() *cache {
	cachesMu.Lock()
	defer cachesMu.Unlock()
	k := s.base() + "|" + s.ClientID
	c := caches[k]
	if c == nil {
		c = &cache{}
		caches[k] = c
	}
	return c
}

// changed marks your lists as changed by MiSalaTV (a send, a removal, a rating).
func (s *Simkl) changed() {
	c := s.cache()
	c.mu.Lock()
	c.stale = true
	c.mu.Unlock()
}

// Name implements sink.Sink.
func (s *Simkl) Name() string { return "simkl" }

func (s *Simkl) base() string {
	if s.BaseURL != "" {
		return s.BaseURL
	}
	return "https://api.simkl.com"
}

func (s *Simkl) url(path string, q url.Values) string {
	if q == nil {
		q = url.Values{}
	}
	q.Set("client_id", s.ClientID)
	q.Set("app-name", "misalatv")
	q.Set("app-version", "1.0")
	return s.base() + path + "?" + q.Encode()
}

func (s *Simkl) auth(ctx context.Context) (map[string]string, error) {
	tok, err := s.Token(ctx)
	if err != nil {
		return nil, err
	}
	return map[string]string{"Authorization": "Bearer " + tok, "simkl-api-key": s.ClientID}, nil
}

type ids struct {
	Simkl int    `json:"simkl,omitempty"`
	IMDb  string `json:"imdb,omitempty"`
	TMDB  any    `json:"tmdb,omitempty"`
	TVDB  any    `json:"tvdb,omitempty"`
	Slug  string `json:"slug,omitempty"` // its name in simkl.com's addresses; only in answers
}

// pages are titles' addresses on simkl.com, by kind and TMDB id, as Simkl's
// answers give them (a scrobble, your lists).
var pages sync.Map // "movie:27205" → "https://simkl.com/movies/472214/inception"

// remember keeps a title's page; section is movies, tv or anime (where
// Simkl keeps anime films too, so kind says which the TMDB id is of).
func remember(kind, section, tmdb string, x ids) {
	if tmdb == "" || tmdb == "0" || x.Simkl == 0 {
		return
	}
	u := fmt.Sprintf("https://simkl.com/%s/%d", section, x.Simkl)
	if x.Slug != "" {
		u += "/" + url.PathEscape(x.Slug)
	}
	pages.Store(kind+":"+tmdb, u)
}

// KnownPage is the address of a title's page on simkl.com (an episode's when
// season and episode are given) when Simkl has already named it in some
// answer, "" when it has not: it asks nothing. kind is "movie" or "show".
func KnownPage(kind string, tmdb, season, episode int) string {
	v, ok := pages.Load(fmt.Sprintf("%s:%d", kind, tmdb))
	if !ok {
		return ""
	}
	u := v.(string)
	// an episode's address needs the title's name; Simkl numbers anime its own way
	if kind == "show" && season > 0 && episode > 0 && strings.HasPrefix(u, "https://simkl.com/tv/") && strings.Count(u, "/") == 5 {
		u += fmt.Sprintf("/season-%d/episode-%d", season, episode)
	}
	return u
}

func str(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return x
	case float64:
		return fmt.Sprint(int64(x))
	default:
		return fmt.Sprint(x)
	}
}

// same compares IDs as strings: Simkl sends numeric IDs as text or numbers.
func same(it model.Item, x ids) bool {
	return it.IMDb != "" && it.IMDb == x.IMDb ||
		it.TMDB != 0 && fmt.Sprint(it.TMDB) == str(x.TMDB) ||
		it.TVDB != 0 && fmt.Sprint(it.TVDB) == str(x.TVDB)
}

type listTitle struct {
	Title string `json:"title"`
	Year  int    `json:"year"`
	IDs   ids    `json:"ids"`
}

type listEntry struct {
	Status        string     `json:"status"`
	UserRating    int        `json:"user_rating"`
	LastWatchedAt string     `json:"last_watched_at"`
	Movie         *listTitle `json:"movie"`
	Show          *listTitle `json:"show"`
	Seasons       []struct {
		Number   int `json:"number"`
		Episodes []struct {
			Number int `json:"number"`
		} `json:"episodes"`
	} `json:"seasons"`
}

type lists struct {
	movies, series, anime []listEntry
	shows                 []listEntry // series and anime together
}

// all reads your Simkl lists: from the shared cache while /sync/activities
// says nothing changed, otherwise in full.
func (s *Simkl) all(ctx context.Context) (*lists, error) {
	c := s.cache()
	c.mu.Lock()
	defer c.mu.Unlock() // one read at a time: the others wait and reuse it
	h, err := s.auth(ctx)
	if err != nil {
		return nil, err
	}
	if c.account != h["Authorization"] { // signed in to another account: nothing kept is theirs
		c.account, c.lists, c.activity, c.checkedAt, c.stale = h["Authorization"], nil, nil, time.Time{}, false
	}
	if c.lists != nil && !c.stale && time.Since(c.checkedAt) < checkEvery {
		return c.lists, nil
	}
	type changed struct {
		All string `json:"all"`
	}
	var act struct {
		Movies changed `json:"movies"`
		Shows  changed `json:"tv_shows"`
		Anime  changed `json:"anime"`
	}
	if err := s.Do(ctx, "GET", s.url("/sync/activities", nil), h, nil, &act, false); err != nil {
		if c.lists != nil && !c.stale {
			return c.lists, nil // what we have is still the best answer
		}
		var rl *sink.RateLimited
		if errors.As(err, &rl) {
			return nil, fmt.Errorf("simkl: reading your lists: %w", err)
		}
		// no answer: read in full, and check again next time
	}
	c.checkedAt = time.Now()
	now := map[string]string{"movies": act.Movies.All, "shows": act.Shows.All, "anime": act.Anime.All}
	var read []string // only the lists that changed
	for _, typ := range []string{"movies", "shows", "anime"} {
		if c.lists == nil || now[typ] == "" || now[typ] != c.activity[typ] {
			read = append(read, typ)
		}
	}
	if len(read) == 0 {
		c.stale = false
		return c.lists, nil
	}
	l := &lists{}
	if c.lists != nil {
		*l = *c.lists
	}
	for _, typ := range read {
		var res map[string][]listEntry
		q := url.Values{"extended": {"full"}, "episode_watched_at": {"yes"}}
		if err := s.Do(ctx, "GET", s.url("/sync/all-items/"+typ, q), h, nil, &res, false); err != nil {
			return nil, fmt.Errorf("simkl: reading your lists: %w", err)
		}
		switch typ {
		case "movies":
			l.movies = res[typ]
		case "shows":
			l.series = res[typ]
		default:
			l.anime = res[typ]
		}
		for _, x := range res[typ] {
			switch {
			case x.Movie != nil:
				remember("movie", "movies", str(x.Movie.IDs.TMDB), x.Movie.IDs)
			case x.Show != nil && typ == "shows":
				remember("show", "tv", str(x.Show.IDs.TMDB), x.Show.IDs)
			}
		}
	}
	l.shows = slices.Concat(l.series, l.anime)
	c.lists, c.activity, c.stale = l, now, false
	return l, nil
}

func (l *lists) has(it model.Item) bool {
	if it.Kind == model.KindMovie {
		for _, x := range l.movies {
			if x.Movie != nil && (x.Status == "completed" || x.LastWatchedAt != "") && same(it, x.Movie.IDs) {
				return true
			}
		}
		return false
	}
	for _, x := range l.shows {
		if x.Show == nil || !same(it, x.Show.IDs) {
			continue
		}
		for _, se := range x.Seasons {
			if se.Number != it.Season {
				continue
			}
			for _, e := range se.Episodes {
				if e.Number == it.Episode {
					return true
				}
			}
		}
		// Simkl lists no episodes for shows marked completed as a whole.
		if x.Status == "completed" && len(x.Seasons) == 0 {
			return true
		}
	}
	return false
}

// idsFor lists the unambiguous IDs first (IMDb, then TVDB for shows, then TMDB).
func idsFor(it model.Item) ids {
	x := ids{IMDb: it.IMDb}
	if it.TMDB != 0 {
		x.TMDB = fmt.Sprint(it.TMDB)
	}
	if it.TVDB != 0 && it.Kind == model.KindEpisode {
		x.TVDB = fmt.Sprint(it.TVDB)
	}
	return x
}

// titlePage is what Simkl's redirect answers for a title it has; for one it
// does not have it answers its home page.
var titlePage = regexp.MustCompile(`^https://simkl\.com/(movies|tv|anime)/\d+`)

// Find implements sink.Finder, with Simkl's redirect from another site's id
// to its own page. Simkl leaves it out of the daily quota (500 requests for
// a free account, all its apps together), so it is asked also while the
// rest has to wait.
func (s *Simkl) Find(ctx context.Context, it model.Item) (string, error) {
	x := idsFor(it)
	q := url.Values{"to": {"Simkl"}, "type": {"movie"}}
	if it.Kind == model.KindEpisode {
		q.Set("type", "show")
		if it.Season > 0 && it.Episode > 0 {
			q.Set("season", strconv.Itoa(it.Season))
			q.Set("episode", strconv.Itoa(it.Episode))
		}
	}
	hc := &http.Client{Timeout: 20 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	tried := false
	for _, id := range []struct{ src, id string }{{"imdb", x.IMDb}, {"tvdb", str(x.TVDB)}, {"tmdb", str(x.TMDB)}} {
		if id.id == "" {
			continue
		}
		tried = true
		v := maps.Clone(q)
		v.Set(id.src, id.id)
		req, err := http.NewRequestWithContext(ctx, "GET", s.url("/redirect", v), nil)
		if err != nil {
			return "", err
		}
		req.Header.Set("User-Agent", "MiSalaTV")
		resp, err := hc.Do(req)
		if err != nil {
			return "", err
		}
		resp.Body.Close()
		if resp.StatusCode < 300 || resp.StatusCode > 399 {
			return "", &sink.Status{Code: resp.StatusCode}
		}
		// it hands on what the request carried (client_id): not part of the page
		page, _, _ := strings.Cut(resp.Header.Get("Location"), "?")
		if page = strings.TrimSuffix(page, "/"); titlePage.MatchString(page) {
			return page, nil
		}
	}
	if !tried {
		return "", fmt.Errorf("simkl: no external IDs")
	}
	return "", nil
}

// Peek implements sink.Peeker.
func (s *Simkl) Peek(ctx context.Context, entries []sink.Entry) (map[int64]bool, error) {
	l, err := s.all(ctx)
	if err != nil {
		return nil, err
	}
	have := map[int64]bool{}
	for _, e := range entries {
		if l.has(e.Item) {
			have[e.Item.ID] = true
		}
	}
	return have, nil
}

// Check implements sink.Sink.
func (s *Simkl) Check(ctx context.Context, entries []sink.Entry) ([]sink.Result, error) {
	l, err := s.all(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]sink.Result, 0, len(entries))
	for _, e := range entries {
		r := sink.Result{ItemID: e.Item.ID}
		if l.has(e.Item) {
			r.Status, r.Error = model.Added, "Already in your history"
		} else if page, err := s.Find(ctx, e.Item); err != nil {
			r.Status, r.Error, r.Waits = model.Failed, err.Error(), sink.Waits(err)
		} else if page != "" {
			r.Status, r.Page = model.Ready, page
		} else {
			r.Status, r.Error = model.NotFound, "Not on Simkl yet"
		}
		out = append(out, r)
	}
	return out, nil
}

func body(e sink.Entry, withTime bool) map[string]any {
	it := e.Item
	entry := map[string]any{"title": it.Title, "ids": idsFor(it)}
	if it.Year != 0 {
		entry["year"] = it.Year
	}
	at := time.UnixMilli(e.WatchedAt).UTC().Format("2006-01-02T15:04:05Z")
	if it.Kind == model.KindMovie {
		if withTime {
			entry["watched_at"] = at
		}
		return map[string]any{"movies": []any{entry}}
	}
	ep := map[string]any{"number": it.Episode}
	if withTime {
		ep["watched_at"] = at
	}
	entry["seasons"] = []any{map[string]any{"number": it.Season, "episodes": []any{ep}}}
	return map[string]any{"shows": []any{entry}}
}

// counts are the numbers in Simkl's "added" / "deleted". Only these: the
// object also carries "statuses", a list of objects, so decoding it as a map
// of numbers failed every send, after Simkl had already saved it.
type counts struct {
	Movies   int `json:"movies"`
	Shows    int `json:"shows"`
	Episodes int `json:"episodes"`
}

type syncResult struct {
	Added    counts         `json:"added"`
	Deleted  counts         `json:"deleted"`
	NotFound map[string]any `json:"not_found"`
}

func (r syncResult) notFound() bool {
	for _, v := range r.NotFound {
		if l, ok := v.([]any); ok && len(l) > 0 {
			return true
		}
	}
	return false
}

func sum(c counts) int { return c.Movies + c.Shows + c.Episodes }

func failed(err error) sink.Result {
	msg, waits := "Simkl: "+err.Error(), sink.Waits(err)
	if strings.Contains(strings.ToUpper(err.Error()), "RATE_LIMIT") {
		msg = "Simkl asks to wait a few seconds between writes; it will be retried"
		waits = true
	}
	return sink.Result{Status: model.Failed, Error: msg, Waits: waits}
}

// Push implements sink.Sink.
func (s *Simkl) Push(ctx context.Context, entries []sink.Entry) ([]sink.Result, error) {
	h, err := s.auth(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]sink.Result, 0, len(entries))
	for _, e := range entries {
		var r sink.Result
		var res syncResult
		switch {
		case e.Item.IMDb == "" && e.Item.TMDB == 0 && e.Item.TVDB == 0:
			r = sink.Result{Status: model.NotFound, Error: "No external IDs"}
		default:
			if err := s.Do(ctx, "POST", s.url("/sync/history", nil), h, body(e, true), &res, true); err != nil {
				r = failed(err)
			} else if res.notFound() {
				r = sink.Result{Status: model.NotFound, Error: "Not on Simkl yet"}
			} else if sum(res.Added) >= 1 {
				r = sink.Result{Status: model.Added}
			} else {
				r = sink.Result{Status: model.Skipped, Error: "Simkl added nothing (already marked?)"}
			}
		}
		r.ItemID = e.Item.ID
		out = append(out, r)
	}
	s.changed() // your lists changed
	return out, nil
}

// OneMark implements sink.OneMarker.
func (s *Simkl) OneMark() bool { return true }

// Remove implements sink.Sink: Simkl keeps one mark per title or episode,
// so the mark goes.
func (s *Simkl) Remove(ctx context.Context, entries []sink.Entry) ([]sink.Result, error) {
	h, err := s.auth(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]sink.Result, 0, len(entries))
	for _, e := range entries {
		r := sink.Result{Status: model.Removed}
		var res syncResult
		if err := s.Do(ctx, "POST", s.url("/sync/history/remove", nil), h, body(e, false), &res, true); err != nil {
			r = failed(err)
		} else if sum(res.Deleted) == 0 {
			r.Error = "Not in your Simkl history"
		}
		r.ItemID = e.Item.ID
		out = append(out, r)
	}
	s.changed()
	return out, nil
}

var _ sink.Sink = (*Simkl)(nil)

// Scrobble implements sink.Live (POST /scrobble/{start,pause,stop}).
func (s *Simkl) Scrobble(ctx context.Context, action string, it model.Item, progress float64) (bool, error) {
	h, err := s.auth(ctx)
	if err != nil {
		return false, err
	}
	body := map[string]any{"progress": float64(int(progress*100+0.5)) / 100}
	entry := map[string]any{"title": it.Title, "ids": idsFor(it)}
	if it.Year != 0 {
		entry["year"] = it.Year
	}
	if it.Kind == model.KindMovie {
		body["movie"] = entry
	} else {
		body["show"] = entry
		body["episode"] = map[string]any{"season": it.Season, "number": it.Episode}
	}
	var res struct {
		Action string    `json:"action"`
		Movie  listTitle `json:"movie"`
		Show   listTitle `json:"show"`
		Anime  listTitle `json:"anime"`
	}
	err = s.Do(ctx, "POST", s.url("/scrobble/"+action, nil), h, body, &res, true)
	var st *sink.Status
	if errors.As(err, &st) && action == "stop" && (st.Code == 409 || st.Code == 422) {
		// 409: already completed within the last hour (counted then);
		// 422: too little progress to keep. Neither is a new watch.
		return false, nil
	}
	if err != nil {
		return false, err
	}
	kind, tmdb := "movie", fmt.Sprint(it.TMDB)
	if it.Kind == model.KindEpisode {
		kind = "show"
	}
	remember(kind, "movies", tmdb, res.Movie.IDs)
	remember(kind, "tv", tmdb, res.Show.IDs)
	remember(kind, "anime", tmdb, res.Anime.IDs)
	return res.Action == "scrobble", nil
}

// Seen implements sink.Seer: what your Simkl lists say you watched,
// started or dropped (not "plan to watch"), by TMDB id (read only).
func (s *Simkl) Seen(ctx context.Context) (map[string]bool, error) {
	l, err := s.all(ctx)
	if err != nil {
		return nil, err
	}
	out := map[string]bool{}
	add := func(kind string, x ids) {
		if id := str(x.TMDB); id != "" && id != "0" {
			out[kind+":"+id] = true
		}
	}
	for _, x := range l.movies {
		if x.Movie != nil && x.Status != "plantowatch" {
			add("movie", x.Movie.IDs)
		}
	}
	for _, x := range l.shows {
		if x.Show != nil && x.Status != "plantowatch" {
			add("show", x.Show.IDs)
		}
	}
	return out, nil
}

// WatchedShows implements sink.ShowSeer: the series in your Simkl lists
// (read only). Not the anime: Simkl counts its seasons its own way.
func (s *Simkl) WatchedShows(ctx context.Context) ([]sink.WatchedShow, error) {
	l, err := s.all(ctx)
	if err != nil {
		return nil, err
	}
	var out []sink.WatchedShow
	for _, x := range l.series {
		if x.Show == nil || x.Status == "plantowatch" {
			continue
		}
		id, _ := strconv.Atoi(str(x.Show.IDs.TMDB))
		if id == 0 {
			continue
		}
		w := sink.WatchedShow{TMDB: id, Title: x.Show.Title, Seen: map[[2]int]bool{},
			Completed: x.Status == "completed", Dropped: x.Status == "dropped"}
		w.LastAt, _ = time.Parse(time.RFC3339, x.LastWatchedAt)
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

// Watchlist implements sink.Lister: your Simkl "plan to watch" (read only).
func (s *Simkl) Watchlist(ctx context.Context) ([]sink.Wanted, error) {
	l, err := s.all(ctx)
	if err != nil {
		return nil, err
	}
	var out []sink.Wanted
	add := func(kind string, t *listTitle) {
		n, _ := strconv.Atoi(str(t.IDs.TMDB))
		out = append(out, sink.Wanted{Kind: kind, TMDB: n, IMDb: t.IDs.IMDb, Title: t.Title, Year: t.Year})
	}
	for _, x := range l.movies {
		if x.Movie != nil && x.Status == "plantowatch" {
			add("movie", x.Movie)
		}
	}
	for _, x := range l.shows {
		if x.Show != nil && x.Status == "plantowatch" {
			add("show", x.Show)
		}
	}
	return out, nil
}

// Ratings implements sink.Rater: the ratings in your Simkl lists.
func (s *Simkl) Ratings(ctx context.Context) ([]sink.Rated, error) {
	l, err := s.all(ctx)
	if err != nil {
		return nil, err
	}
	var out []sink.Rated
	add := func(kind string, t *listTitle, r int) {
		if t != nil && r >= 1 && r <= 10 {
			if id, _ := strconv.Atoi(str(t.IDs.TMDB)); id > 0 {
				out = append(out, sink.Rated{Kind: kind, TMDB: id, Rating: r, Title: t.Title, Year: t.Year})
			}
		}
	}
	for _, x := range l.movies {
		add("movie", x.Movie, x.UserRating)
	}
	for _, x := range l.shows {
		add("show", x.Show, x.UserRating)
	}
	return out, nil
}

// Rate implements sink.Rater (POST /sync/ratings, /sync/ratings/remove).
func (s *Simkl) Rate(ctx context.Context, kind string, tmdb, rating int) error {
	h, err := s.auth(ctx)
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
	if err := s.Do(ctx, "POST", s.url(path, nil), h, map[string]any{key: []any{entry}}, nil, true); err != nil {
		return fmt.Errorf("simkl: rating: %w", err)
	}
	s.changed()
	return nil
}
