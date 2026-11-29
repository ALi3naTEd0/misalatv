package identify

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ALi3naTEd0/couchlog/internal/store"
)

// DefaultKey is Couchlog's own TMDB key, put into release builds at compile
// time from a CI secret (-ldflags "-X .../identify.DefaultKey=..."), so
// nobody installing Couchlog sees or sets one. COUCHLOG_TMDB_KEY overrides
// it (development, or your own key).
var DefaultKey string

// PosterBase is where TMDB serves posters at the size the dashboard uses.
const PosterBase = "https://image.tmdb.org/t/p/w342"

// ErrNotFound means TMDB has no such title, season or episode.
var ErrNotFound = errors.New("identify: not found on TMDB")

// ErrBadKey means TMDB rejected the key: missing, mistyped or revoked.
var ErrBadKey = errors.New("identify: TMDB rejected the API key")

// TMDB is a small client for the parts of TMDB's v3 API that Couchlog uses.
// Responses are cached for CacheTTL: titles do not change minute to minute,
// and the shared rate limit is per app, not per user.
type TMDB struct {
	// Key is either the v4 "API Read Access Token" (sent as a Bearer token)
	// or a v3 API key (sent as api_key); both work for every v3 endpoint.
	Key      string
	Language string        // e.g. "es-MX"; "" = TMDB's default (en-US)
	BaseURL  string        // "" = https://api.themoviedb.org/3; tests point it at httptest
	HTTP     *http.Client  // nil = a client with a 20 s timeout
	CacheTTL time.Duration // 0 = 6 h

	mu    sync.Mutex
	cache map[string]cached
}

type cached struct {
	body []byte
	at   time.Time
}

func (c *TMDB) get(ctx context.Context, path string, params url.Values, out any) error {
	return c.getIn(ctx, c.Language, path, params, out)
}

// english reports whether the configured language is English already (no
// second lookup needed).
func (c *TMDB) english() bool {
	return c.Language == "" || strings.HasPrefix(strings.ToLower(c.Language), "en")
}

func (c *TMDB) getIn(ctx context.Context, lang, path string, params url.Values, out any) error {
	if params == nil {
		params = url.Values{}
	} else {
		cp := url.Values{}
		for k, v := range params {
			cp[k] = v
		}
		params = cp
	}
	if lang != "" {
		params.Set("language", lang)
	}
	bearer := strings.HasPrefix(c.Key, "eyJ") // a JWT: the v4 read token
	if !bearer && c.Key != "" {
		params.Set("api_key", c.Key)
	}
	base := c.BaseURL
	if base == "" {
		base = "https://api.themoviedb.org/3"
	}
	u := base + path + "?" + params.Encode()
	ttl := c.CacheTTL
	if ttl == 0 {
		ttl = 6 * time.Hour
	}

	c.mu.Lock()
	if e, ok := c.cache[u]; ok && time.Since(e.at) < ttl {
		c.mu.Unlock()
		return json.Unmarshal(e.body, out)
	}
	c.mu.Unlock()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	if bearer {
		req.Header.Set("Authorization", "Bearer "+c.Key)
	}
	hc := c.HTTP
	if hc == nil {
		hc = &http.Client{Timeout: 20 * time.Second}
	}
	resp, err := hc.Do(req)
	if err != nil {
		return fmt.Errorf("identify: TMDB %s: %w", path, err)
	}
	defer resp.Body.Close()
	var body json.RawMessage
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil && resp.StatusCode == http.StatusOK {
		return fmt.Errorf("identify: TMDB %s: %w", path, err)
	}
	switch {
	case resp.StatusCode == http.StatusNotFound:
		return fmt.Errorf("%w (%s)", ErrNotFound, path)
	case resp.StatusCode == http.StatusUnauthorized:
		return fmt.Errorf("%w (HTTP 401 on %s)", ErrBadKey, path)
	case resp.StatusCode != http.StatusOK:
		return fmt.Errorf("identify: TMDB %s: HTTP %d", path, resp.StatusCode)
	}
	c.mu.Lock()
	if c.cache == nil {
		c.cache = map[string]cached{}
	}
	c.cache[u] = cached{body: body, at: time.Now()}
	c.mu.Unlock()
	return json.Unmarshal(body, out)
}

// Kind is what a TMDB listing is: a movie or a whole show.
type Kind string

const (
	Movie Kind = "movie"
	Show  Kind = "tv"
)

// Title is one movie or show as TMDB lists it.
type Title struct {
	Kind          Kind
	TMDB          int
	Title         string
	OriginalTitle string
	// EnglishTitle is TMDB's English name when Language is another one:
	// apps publish in the TV's language, in English (HBO Max in Mexico) or
	// in the original, so a match by name counts any of the three.
	EnglishTitle string
	Year         int
	Poster       string
	Overview     string
	IMDb         string // filled by Movie/Show, not by searches
	TVDB         int
	Runtime      int      // movie minutes, or the show's usual episode length
	Seasons      []Season // shows only
}

// Season is a show's season as the show lists it.
type Season struct {
	Number   int
	Episodes int
}

// Episode is one episode of a season.
type Episode struct {
	Number  int
	Name    string
	English string // the English name when Language is another one (see EnglishTitle)
	Runtime int    // minutes, 0 if TMDB has none yet
	AirDate string
}

type listing struct {
	ID            int    `json:"id"`
	MediaType     string `json:"media_type"`
	Title         string `json:"title"`
	Name          string `json:"name"`
	OriginalTitle string `json:"original_title"`
	OriginalName  string `json:"original_name"`
	ReleaseDate   string `json:"release_date"`
	FirstAirDate  string `json:"first_air_date"`
	PosterPath    string `json:"poster_path"`
	Overview      string `json:"overview"`
	Runtime       int    `json:"runtime"`
	EpisodeRun    []int  `json:"episode_run_time"`
	Seasons       []struct {
		Number   int `json:"season_number"`
		Episodes int `json:"episode_count"`
	} `json:"seasons"`
	External struct {
		IMDb string `json:"imdb_id"`
		TVDB int    `json:"tvdb_id"`
	} `json:"external_ids"`
	IMDb string `json:"imdb_id"` // movies carry it at the top level too
}

func (l listing) title(k Kind) Title {
	t := Title{Kind: k, TMDB: l.ID, Title: l.Title, OriginalTitle: l.OriginalTitle,
		Year: yearOf(l.ReleaseDate), Overview: l.Overview, Runtime: l.Runtime,
		IMDb: l.External.IMDb, TVDB: l.External.TVDB}
	if k == Show {
		t.Title, t.OriginalTitle, t.Year = l.Name, l.OriginalName, yearOf(l.FirstAirDate)
		if len(l.EpisodeRun) > 0 {
			t.Runtime = l.EpisodeRun[0]
		}
	}
	if t.IMDb == "" {
		t.IMDb = l.IMDb
	}
	if l.PosterPath != "" {
		t.Poster = PosterBase + l.PosterPath
	}
	if len(t.Overview) > 240 {
		t.Overview = t.Overview[:240]
	}
	for _, s := range l.Seasons {
		t.Seasons = append(t.Seasons, Season{Number: s.Number, Episodes: s.Episodes})
	}
	sort.Slice(t.Seasons, func(i, j int) bool { return t.Seasons[i].Number < t.Seasons[j].Number })
	return t
}

// names are every name the title goes by: yours, the original, English.
func (t Title) names() []string {
	out := []string{t.Title}
	for _, n := range []string{t.OriginalTitle, t.EnglishTitle} {
		if n != "" && n != t.Title {
			out = append(out, n)
		}
	}
	return out
}

// Named reports whether one of the title's names, normalized, is want
// (already normalized with store.NormalizeTitle).
func (t Title) Named(want string) bool {
	for _, n := range t.names() {
		if store.NormalizeTitle(n) == want {
			return true
		}
	}
	return false
}

func (e Episode) names() []string {
	if e.English != "" && e.English != e.Name {
		return []string{e.Name, e.English}
	}
	return []string{e.Name}
}

// Named: the episode's name, in your language or English, is want.
func (e Episode) Named(want string) bool {
	for _, n := range e.names() {
		if want != "" && store.NormalizeTitle(n) == want {
			return true
		}
	}
	return false
}

func yearOf(date string) int {
	if len(date) >= 4 {
		if y, err := strconv.Atoi(date[:4]); err == nil {
			return y
		}
	}
	return 0
}

// Search finds movies and shows by title (people and the rest are left out),
// in TMDB's order, at most 10.
// With a language other than English each title also carries its English
// name, and titles found only by the English search come after.
func (c *TMDB) Search(ctx context.Context, q string) ([]Title, error) {
	params := url.Values{"query": {q}, "include_adult": {"false"}}
	search := func(lang string) ([]Title, error) {
		var r struct{ Results []listing }
		if err := c.getIn(ctx, lang, "/search/multi", params, &r); err != nil {
			return nil, err
		}
		var out []Title
		for _, l := range r.Results {
			if (l.MediaType == "movie" || l.MediaType == "tv") && len(out) < 10 {
				out = append(out, l.title(Kind(l.MediaType)))
			}
		}
		return out, nil
	}
	out, err := search(c.Language)
	if err != nil || c.english() {
		return out, err
	}
	en, err := search("en-US")
	if err != nil {
		return out, nil // the English names are a help, not a need
	}
	byID := map[string]int{}
	for i, t := range out {
		byID[fmt.Sprintf("%s:%d", t.Kind, t.TMDB)] = i
	}
	for _, t := range en {
		if i, ok := byID[fmt.Sprintf("%s:%d", t.Kind, t.TMDB)]; ok {
			out[i].EnglishTitle = t.Title
			continue
		}
		t.EnglishTitle = t.Title
		out = append(out, t)
	}
	return out, nil
}

// Get returns one movie or show with its external IDs (and seasons, for a show).
func (c *TMDB) Get(ctx context.Context, k Kind, id int) (Title, error) {
	var l listing
	if err := c.get(ctx, fmt.Sprintf("/%s/%d", k, id), url.Values{"append_to_response": {"external_ids"}}, &l); err != nil {
		return Title{}, err
	}
	return l.title(k), nil
}

// Season lists one season's episodes.
func (c *TMDB) Season(ctx context.Context, show, season int) ([]Episode, error) {
	var r struct {
		Episodes []struct {
			Number  int    `json:"episode_number"`
			Name    string `json:"name"`
			Runtime int    `json:"runtime"`
			AirDate string `json:"air_date"`
		}
	}
	path := fmt.Sprintf("/tv/%d/season/%d", show, season)
	if err := c.get(ctx, path, nil, &r); err != nil {
		return nil, err
	}
	out := make([]Episode, len(r.Episodes))
	for i, e := range r.Episodes {
		out[i] = Episode{Number: e.Number, Name: e.Name, Runtime: e.Runtime, AirDate: e.AirDate}
	}
	if !c.english() {
		var en struct {
			Episodes []struct {
				Number int    `json:"episode_number"`
				Name   string `json:"name"`
			}
		}
		if c.getIn(ctx, "en-US", path, nil, &en) == nil {
			names := map[int]string{}
			for _, e := range en.Episodes {
				names[e.Number] = e.Name
			}
			for i := range out {
				out[i].English = names[out[i].Number]
			}
		}
	}
	return out, nil
}

// Find looks a title up by an external ID: source is "imdb_id" or "tvdb_id".
func (c *TMDB) Find(ctx context.Context, id, source string) ([]Title, error) {
	var r struct {
		Movies []listing `json:"movie_results"`
		Shows  []listing `json:"tv_results"`
	}
	if err := c.get(ctx, "/find/"+url.PathEscape(id), url.Values{"external_source": {source}}, &r); err != nil {
		return nil, err
	}
	var out []Title
	// A TVDB id is almost always a show; an IMDb id more often a movie.
	first, second := r.Movies, r.Shows
	fk, sk := Movie, Show
	if source == "tvdb_id" {
		first, second, fk, sk = r.Shows, r.Movies, Show, Movie
	}
	for _, l := range first {
		out = append(out, l.title(fk))
	}
	for _, l := range second {
		out = append(out, l.title(sk))
	}
	return out, nil
}

// Providers says where a title streams, by country (ISO 3166-1, "MX"):
// the TMDB ids of services that have it in their subscription, free, or
// free with ads (TMDB's data comes from JustWatch). Rentals and purchases
// are left out.
func (c *TMDB) Providers(ctx context.Context, k Kind, id int) (map[string][]int, error) {
	var r struct {
		Results map[string]struct {
			Flatrate []struct {
				ID int `json:"provider_id"`
			} `json:"flatrate"`
			Free []struct {
				ID int `json:"provider_id"`
			} `json:"free"`
			Ads []struct {
				ID int `json:"provider_id"`
			} `json:"ads"`
		} `json:"results"`
	}
	if err := c.get(ctx, fmt.Sprintf("/%s/%d/watch/providers", k, id), nil, &r); err != nil {
		return nil, err
	}
	out := map[string][]int{}
	for region, v := range r.Results {
		for _, p := range v.Flatrate {
			out[region] = append(out[region], p.ID)
		}
		for _, p := range v.Free {
			out[region] = append(out[region], p.ID)
		}
		for _, p := range v.Ads {
			out[region] = append(out[region], p.ID)
		}
	}
	return out, nil
}

// Check asks TMDB whether the key works (ErrBadKey when it is refused).
func (c *TMDB) Check(ctx context.Context) error {
	var out struct {
		Images json.RawMessage `json:"images"`
	}
	return c.get(ctx, "/configuration", nil, &out)
}
