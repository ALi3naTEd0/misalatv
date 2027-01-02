package identify

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/store"
)

// DefaultKey is MiSalaTV's own TMDB key, put into release builds at compile
// time from a CI secret (-ldflags "-X .../identify.DefaultKey=..."), so
// nobody installing MiSalaTV sees or sets one. MISALATV_TMDB_KEY overrides
// it (development, or your own key).
var DefaultKey string

// PosterBase is where TMDB serves posters at the size the dashboard uses.
const PosterBase = "https://image.tmdb.org/t/p/w342"

// BackdropBase is the size of the wide images (a title's backdrop, an
// episode's still) the TV app shows: 780 px wide, enough behind a TV screen
// dimmed and blurred by the eye, a tenth of the original's bytes.
const BackdropBase = "https://image.tmdb.org/t/p/w780"

// ErrNotFound means TMDB has no such title, season or episode.
var ErrNotFound = errors.New("identify: not found on TMDB")

// ErrBadKey means TMDB rejected the key: missing, mistyped or revoked.
var ErrBadKey = errors.New("identify: TMDB rejected the API key")

// TMDB is a small client for the parts of TMDB's v3 API that MiSalaTV uses.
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
	swept time.Time // when expired answers were last dropped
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
		// The request's URL carries the key (api_key=): a network error
		// quotes it, and it would end up in the log and in reports people
		// paste in issues.
		var ue *url.Error
		if errors.As(err, &ue) {
			ue.URL = base + path
		}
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
	if now := time.Now(); now.Sub(c.swept) > ttl { // what expired goes, or the memory only grows
		maps.DeleteFunc(c.cache, func(_ string, e cached) bool { return now.Sub(e.at) >= ttl })
		c.swept = now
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
	// AltNames are its names in other languages than Language: English, and
	// the language of the text searched for when it is in another alphabet
	// (Japanese for "ブレイキング・バッド"). Apps publish in the TV's language, in
	// English (HBO Max in Mexico) or in the original, so a match by name
	// counts any of them.
	AltNames []string
	Year     int
	Released string // the day it came out (a show, its first episode), "2006-01-02"; "" if TMDB has none
	Poster   string
	Backdrop string // a wide image of it (BackdropBase), "" if TMDB has none
	Overview string
	IMDb     string // filled by Movie/Show, not by searches
	TVDB     int
	Runtime  int      // movie minutes, or the show's usual episode length
	Seasons  []Season // shows only
	Homepage string   // its official page (a Netflix film's netflix.com/title/…), filled by Get
}

// Season is a show's season as the show lists it.
type Season struct {
	Number   int
	Episodes int
}

// Episode is one episode of a season.
type Episode struct {
	Number   int
	Name     string
	AltNames []string // its names in other languages (see Title.AltNames)
	Runtime  int      // minutes, 0 if TMDB has none yet
	AirDate  string
	Still    string // a frame of it (BackdropBase), "" if TMDB has none
	Overview string // what happens in it, "" if TMDB has none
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
	BackdropPath  string `json:"backdrop_path"`
	Overview      string `json:"overview"`
	Runtime       int    `json:"runtime"`
	Homepage      string `json:"homepage"`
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
		IMDb: l.External.IMDb, TVDB: l.External.TVDB, Homepage: l.Homepage, Released: l.ReleaseDate}
	if k == Show {
		t.Released = l.FirstAirDate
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
	if l.BackdropPath != "" {
		t.Backdrop = BackdropBase + l.BackdropPath
	}
	t.Overview = shorten(t.Overview, 240)
	for _, s := range l.Seasons {
		t.Seasons = append(t.Seasons, Season{Number: s.Number, Episodes: s.Episodes})
	}
	sort.Slice(t.Seasons, func(i, j int) bool { return t.Seasons[i].Number < t.Seasons[j].Number })
	return t
}

// shorten cuts a text to at most n characters, at a word.
func shorten(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	cut := string(r[:n])
	if i := strings.LastIndexByte(cut, ' '); i > len(cut)/2 {
		cut = cut[:i]
	}
	return strings.TrimRight(cut, " ,;:.") + "…"
}

// names are every name the title goes by: yours, the original, the others.
func (t Title) names() []string {
	return addNames([]string{t.Title}, append([]string{t.OriginalTitle}, t.AltNames...)...)
}

// addNames appends the names not there yet.
func addNames(have []string, more ...string) []string {
	for _, n := range more {
		if n != "" && !slices.Contains(have, n) {
			have = append(have, n)
		}
	}
	return have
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

func (e Episode) names() []string { return addNames([]string{e.Name}, e.AltNames...) }

// Named: one of the episode's names, in any language asked, is want.
func (e Episode) Named(want string) bool {
	for _, n := range e.names() {
		if want != "" && store.NormalizeTitle(n) == want {
			return true
		}
	}
	return false
}

// unnamed: TMDB has only stand-ins for its name ("Episode 3").
func (e Episode) unnamed() bool {
	for _, n := range e.names() {
		if !isPlaceholder(n) {
			return false
		}
	}
	return true
}

// aired: it is out by now, or its date is unknown.
func (e Episode) aired(now time.Time) bool {
	return e.AirDate == "" || e.AirDate <= now.Format("2006-01-02")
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
// Each title also carries its names in the other languages asked (see
// extraLanguages), and titles only those searches found come after.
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
	if err != nil {
		return nil, err
	}
	byID := map[string]int{}
	for i, t := range out {
		byID[fmt.Sprintf("%s:%d", t.Kind, t.TMDB)] = i
	}
	for _, lang := range c.extraLanguages(ctx, q) {
		more, err := search(lang)
		if err != nil {
			continue // other names are a help, not a need
		}
		for _, t := range more {
			k := fmt.Sprintf("%s:%d", t.Kind, t.TMDB)
			if i, ok := byID[k]; ok {
				out[i].AltNames = addNames(out[i].AltNames, t.Title)
				continue
			}
			byID[k] = len(out)
			out = append(out, t)
		}
	}
	return out, nil
}

// FilmsAlsoNamed are the films that go by q in some country while their own
// name is another: 2nd Chance (2022) is "Bulletproof" in the United Kingdom.
// The search for films looks in those names, which Search does not, and lists
// them after the films really called so: three pages are read.
func (c *TMDB) FilmsAlsoNamed(ctx context.Context, q string) ([]Title, error) {
	want := store.NormalizeTitle(q)
	var out []Title
	checked := 0
	for page := 1; page <= 3; page++ {
		var r struct {
			Results    []listing
			TotalPages int `json:"total_pages"`
		}
		params := url.Values{"query": {q}, "include_adult": {"false"}, "page": {strconv.Itoa(page)}}
		if err := c.getIn(ctx, c.Language, "/search/movie", params, &r); err != nil {
			return nil, err
		}
		for _, l := range r.Results {
			t := l.title(Movie)
			if sharesAnyWord(t, distinctiveWords(q)) || checked == 8 {
				continue // found by its own name
			}
			checked++
			alt, err := c.AltTitles(ctx, Movie, t.TMDB)
			if err != nil {
				return nil, err
			}
			if t.AltNames = addNames(t.AltNames, alt...); t.Named(want) {
				out = append(out, t)
			}
		}
		if page >= r.TotalPages {
			break
		}
	}
	return out, nil
}

// SearchYear are the titles of a kind that came out in a year in some
// country, by name.
func (c *TMDB) SearchYear(ctx context.Context, k Kind, q string, year int) ([]Title, error) {
	params := url.Values{"query": {q}, "include_adult": {"false"}, "year": {strconv.Itoa(year)}}
	var out []Title
	for i, lang := range append([]string{c.Language}, c.extraLanguages(ctx, q)...) {
		var r struct{ Results []listing }
		if err := c.getIn(ctx, lang, "/search/"+string(k), params, &r); err != nil {
			if i == 0 {
				return nil, err
			}
			continue
		}
		for _, l := range r.Results[:min(len(r.Results), 10)] {
			t := l.title(k)
			if at := slices.IndexFunc(out, func(o Title) bool { return o.TMDB == t.TMDB }); at >= 0 {
				out[at].AltNames = addNames(out[at].AltNames, t.Title)
			} else {
				out = append(out, t)
			}
		}
	}
	return out, nil
}

// extraLanguages are the languages to ask TMDB in besides yours: English
// (unless it is yours), and the languages of the text's alphabet, from the
// text searched for and the hint Auto is matching (see WithHint).
func (c *TMDB) extraLanguages(ctx context.Context, text string) []string {
	var out []string
	add := func(l string) {
		if l != "" && !strings.EqualFold(l, c.Language) && !slices.Contains(out, l) {
			out = append(out, l)
		}
	}
	if !c.english() {
		add("en-US")
	}
	for _, l := range TextLanguages(text) {
		add(l)
	}
	for _, l := range HintLanguages(ctx) {
		add(l)
	}
	return out
}

// Get returns one movie or show with its external IDs (and seasons, for a show).
func (c *TMDB) Get(ctx context.Context, k Kind, id int) (Title, error) {
	var l listing
	if err := c.get(ctx, fmt.Sprintf("/%s/%d", k, id), url.Values{"append_to_response": {"external_ids"}}, &l); err != nil {
		return Title{}, err
	}
	return l.title(k), nil
}

// Recommendations are TMDB's titles for people who liked this one (first
// page, about 20), the same kind as it.
func (c *TMDB) Recommendations(ctx context.Context, k Kind, id int) ([]Title, error) {
	var r struct{ Results []listing }
	if err := c.get(ctx, fmt.Sprintf("/%s/%d/recommendations", k, id), nil, &r); err != nil {
		return nil, err
	}
	out := make([]Title, 0, len(r.Results))
	for _, l := range r.Results {
		out = append(out, l.title(k))
	}
	return out, nil
}

// Airing is an episode with its air date.
type Airing struct {
	Season, Episode int
	Name            string
	AirDate         time.Time
}

// Airing returns a show's latest aired episode and the next one announced
// (nil when there is none).
func (c *TMDB) Airing(ctx context.Context, show int) (last, next *Airing, err error) {
	type ep struct {
		Season  int    `json:"season_number"`
		Episode int    `json:"episode_number"`
		Name    string `json:"name"`
		AirDate string `json:"air_date"`
	}
	var r struct {
		Last *ep `json:"last_episode_to_air"`
		Next *ep `json:"next_episode_to_air"`
	}
	if err := c.get(ctx, fmt.Sprintf("/tv/%d", show), nil, &r); err != nil {
		return nil, nil, err
	}
	conv := func(e *ep) *Airing {
		if e == nil {
			return nil
		}
		d, err := time.Parse("2006-01-02", e.AirDate)
		if err != nil {
			return nil
		}
		return &Airing{Season: e.Season, Episode: e.Episode, Name: e.Name, AirDate: d}
	}
	return conv(r.Last), conv(r.Next), nil
}

// Season lists one season's episodes.
func (c *TMDB) Season(ctx context.Context, show, season int) ([]Episode, error) {
	var r struct {
		Episodes []struct {
			Number  int    `json:"episode_number"`
			Name    string `json:"name"`
			Runtime int    `json:"runtime"`
			AirDate string `json:"air_date"`
			Still   string `json:"still_path"`
			About   string `json:"overview"`
		}
	}
	path := fmt.Sprintf("/tv/%d/season/%d", show, season)
	if err := c.get(ctx, path, nil, &r); err != nil {
		return nil, err
	}
	out := make([]Episode, len(r.Episodes))
	for i, e := range r.Episodes {
		out[i] = Episode{Number: e.Number, Name: e.Name, Runtime: e.Runtime, AirDate: e.AirDate, Overview: e.About}
		if e.Still != "" {
			out[i].Still = BackdropBase + e.Still
		}
	}
	for _, lang := range c.extraLanguages(ctx, "") {
		var more struct {
			Episodes []struct {
				Number int    `json:"episode_number"`
				Name   string `json:"name"`
			}
		}
		if c.getIn(ctx, lang, path, nil, &more) != nil {
			continue
		}
		names := map[int]string{}
		for _, e := range more.Episodes {
			names[e.Number] = e.Name
		}
		for i := range out {
			out[i].AltNames = addNames(out[i].AltNames, names[out[i].Number])
		}
	}
	return out, nil
}

// EpisodeNames are an episode's names in every translation TMDB has.
func (c *TMDB) EpisodeNames(ctx context.Context, show, season, episode int) ([]string, error) {
	var tr struct {
		Translations []struct {
			Data struct {
				Name string `json:"name"`
			} `json:"data"`
		} `json:"translations"`
	}
	if err := c.getIn(ctx, "", fmt.Sprintf("/tv/%d/season/%d/episode/%d/translations", show, season, episode), nil, &tr); err != nil {
		return nil, err
	}
	var out []string
	for _, t := range tr.Translations {
		out = addNames(out, t.Data.Name)
	}
	return out, nil
}

// AltTitleCatalog also knows every other name a title goes by. *TMDB is one.
type AltTitleCatalog interface {
	AltTitles(ctx context.Context, k Kind, id int) ([]string, error)
}

// AltTitles are a title's alternative titles (by country) and its names in
// every translation TMDB has.
func (c *TMDB) AltTitles(ctx context.Context, k Kind, id int) ([]string, error) {
	var alt struct {
		Titles  []struct{ Title string } `json:"titles"`  // movies
		Results []struct{ Title string } `json:"results"` // shows
	}
	if err := c.getIn(ctx, "", fmt.Sprintf("/%s/%d/alternative_titles", k, id), nil, &alt); err != nil {
		return nil, err
	}
	var out []string
	for _, t := range append(alt.Titles, alt.Results...) {
		out = addNames(out, t.Title)
	}
	var tr struct {
		Translations []struct {
			Data struct {
				Title string `json:"title"` // movies
				Name  string `json:"name"`  // shows
			} `json:"data"`
		} `json:"translations"`
	}
	if c.getIn(ctx, "", fmt.Sprintf("/%s/%d/translations", k, id), nil, &tr) == nil {
		for _, t := range tr.Translations {
			out = addNames(out, t.Data.Title, t.Data.Name)
		}
	}
	return out, nil
}

// PeopleCatalog finds the films a person made. *TMDB is one.
type PeopleCatalog interface {
	PersonMovies(ctx context.Context, name string) ([]Title, error)
}

// PersonMovies are the films of the person TMDB knows by exactly that name
// (the most popular one, when several share it): as director and in the
// cast. Nil when no one has that name.
func (c *TMDB) PersonMovies(ctx context.Context, name string) ([]Title, error) {
	var found struct {
		Results []struct {
			ID   int    `json:"id"`
			Name string `json:"name"`
		} `json:"results"`
	}
	if err := c.getIn(ctx, "", "/search/person", url.Values{"query": {name}, "include_adult": {"false"}}, &found); err != nil {
		return nil, err
	}
	want, id := store.NormalizeTitle(name), 0
	for _, p := range found.Results {
		if store.NormalizeTitle(p.Name) == want {
			id = p.ID
			break
		}
	}
	if id == 0 {
		return nil, nil
	}
	var credits struct {
		Cast []listing `json:"cast"`
		Crew []struct {
			listing
			Job string `json:"job"`
		} `json:"crew"`
	}
	if err := c.get(ctx, fmt.Sprintf("/person/%d/movie_credits", id), nil, &credits); err != nil {
		return nil, err
	}
	var out []Title
	seen := map[int]bool{}
	add := func(l listing) {
		if !seen[l.ID] {
			seen[l.ID] = true
			out = append(out, l.title(Movie))
		}
	}
	for _, l := range credits.Cast {
		add(l)
	}
	for _, l := range credits.Crew {
		if l.Job == "Director" {
			add(l.listing)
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

type provider struct {
	ID   int    `json:"provider_id"`
	Name string `json:"provider_name"`
	Logo string `json:"logo_path"`
}

// Providers says where a title streams, by country (ISO 3166-1, "MX"):
// the TMDB ids of services that have it in their subscription, free, or
// free with ads (TMDB's data comes from JustWatch). Rentals and purchases
// are left out.
func (c *TMDB) Providers(ctx context.Context, k Kind, id int) (map[string][]int, error) {
	var r struct {
		Results map[string]struct {
			Flatrate []provider `json:"flatrate"`
			Free     []provider `json:"free"`
			Ads      []provider `json:"ads"`
		} `json:"results"`
	}
	if err := c.get(ctx, fmt.Sprintf("/%s/%d/watch/providers", k, id), nil, &r); err != nil {
		return nil, err
	}
	out := map[string][]int{}
	for region, v := range r.Results {
		for _, g := range [][]provider{v.Flatrate, v.Free, v.Ads} {
			for _, p := range g {
				out[region] = append(out[region], p.ID)
				// a plan TMDB gave its own id counts as the service
				out[region] = append(out[region], ProvidersOf(ServiceOfProvider(p.Name))...)
			}
		}
	}
	return out, nil
}

// Offer is one way to watch a title in one country.
type Offer struct {
	Provider int    `json:"provider"`
	Name     string `json:"name"`
	Logo     string `json:"logo,omitempty"`
	How      string `json:"how"` // stream | free | ads | rent | buy
}

// Where is how a title is offered in one country, and TMDB's page for it.
type Where struct {
	Link   string  `json:"link,omitempty"`
	Offers []Offer `json:"offers"`
}

// AvailabilityCatalog is a catalog that knows every way a title is
// offered, in every country (*TMDB).
type AvailabilityCatalog interface {
	Availability(ctx context.Context, k Kind, id int) (map[string]Where, error)
}

// Availability is Providers with everything: names and logos, and rentals
// and purchases too, by country.
func (c *TMDB) Availability(ctx context.Context, k Kind, id int) (map[string]Where, error) {
	type prov = provider
	var r struct {
		Results map[string]struct {
			Link     string `json:"link"`
			Flatrate []prov `json:"flatrate"`
			Free     []prov `json:"free"`
			Ads      []prov `json:"ads"`
			Rent     []prov `json:"rent"`
			Buy      []prov `json:"buy"`
		} `json:"results"`
	}
	if err := c.get(ctx, fmt.Sprintf("/%s/%d/watch/providers", k, id), nil, &r); err != nil {
		return nil, err
	}
	out := map[string]Where{}
	for region, v := range r.Results {
		w := Where{Link: v.Link}
		for _, g := range []struct {
			how string
			ps  []prov
		}{{"stream", v.Flatrate}, {"free", v.Free}, {"ads", v.Ads}, {"rent", v.Rent}, {"buy", v.Buy}} {
			for _, p := range g.ps {
				o := Offer{Provider: p.ID, Name: p.Name, How: g.how}
				if p.Logo != "" {
					o.Logo = "https://image.tmdb.org/t/p/w92" + p.Logo
				}
				w.Offers = append(w.Offers, o)
			}
		}
		out[region] = w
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
