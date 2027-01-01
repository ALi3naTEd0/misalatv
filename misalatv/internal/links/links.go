// Package links finds where a title opens in each streaming app: the
// service's own ID for it, from Wikidata (open data, kept with each title's
// TMDB ID), turned into the link the service's Android TV app opens.
//
// Wikidata knows the popular titles; one it does not know opens the app
// instead. What is asked is only TMDB IDs, the same ones TMDB is asked for.
package links

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/store"
)

// Kind is "movie" or "show".
type Kind = string

// Ref is a title by its TMDB ID.
type Ref struct {
	Kind Kind
	TMDB int
}

// Store keeps what Wikidata said, so each title is asked once a month.
type Store interface {
	Setting(ctx context.Context, userID int64, key, def string) (string, error)
	SetSetting(ctx context.Context, userID int64, key, value string) error
}

// Finder asks Wikidata and remembers.
type Finder struct {
	Store   Store
	HTTP    *http.Client
	Version string // in the User-Agent, as Wikidata asks of tools
	// Endpoint is Wikidata's SPARQL endpoint (a test server in tests).
	Endpoint string
	mu       sync.Mutex
	restTo   time.Time // it did not answer: not asked again until then
}

const (
	endpoint = "https://query.wikidata.org/sparql"
	keep     = 30 * 24 * time.Hour
	rest     = 5 * time.Minute // after a failure, so no page waits for it again and again
	prefix   = "links:"
)

// property is a Wikidata property holding a service's ID for a title, and
// the link its app opens.
type property struct {
	id      string
	service string // MiSalaTV's service key
	kind    Kind   // "" for both
	link    func(v string) string
}

var properties = []property{
	{"P1874", "netflix", "", func(v string) string { return "https://www.netflix.com/title/" + v }},
	{"P8298", "hbomax", "", func(v string) string {
		// "show/<uuid>" or "movie/<uuid>"; the older "series/urn:hbo:…" ones no longer open
		if strings.HasPrefix(v, "show/") || strings.HasPrefix(v, "movie/") {
			return "https://play.max.com/" + v
		}
		return ""
	}},
	{"P7761", "tubi", "show", func(v string) string { return "https://tubitv.com/series/" + v }},
	{"P7760", "tubi", "movie", func(v string) string { return "https://tubitv.com/movies/" + v }},
	{"P7596", "disney", "show", func(v string) string { return "https://www.disneyplus.com/series/x/" + v }},
	{"P7595", "disney", "movie", func(v string) string { return "https://www.disneyplus.com/movies/x/" + v }},
	{"P8055", "prime", "", func(v string) string { return "https://app.primevideo.com/detail?asin=" + v }},
	{"P9751", "appletv", "show", func(v string) string { return "https://tv.apple.com/show/x/" + v }},
	{"P9586", "appletv", "movie", func(v string) string { return "https://tv.apple.com/movie/x/" + v }},
}

type cached struct {
	At    time.Time         `json:"at"`
	Links map[string]string `json:"links,omitempty"` // service key → link
}

// Links gives, for each title, the link of each service Wikidata knows it
// on. Titles not asked within a month are asked in one query; if Wikidata
// does not answer, what is known is given (a title is never held up).
func (f *Finder) Links(ctx context.Context, refs []Ref) map[Ref]map[string]string {
	out := map[Ref]map[string]string{}
	var ask []Ref
	for _, r := range refs {
		if r.TMDB <= 0 || (r.Kind != "movie" && r.Kind != "show") {
			continue
		}
		v, _ := f.Store.Setting(ctx, store.LocalUserID, key(r), "")
		var c cached
		if v != "" && json.Unmarshal([]byte(v), &c) == nil && time.Since(c.At) < keep {
			if len(c.Links) > 0 {
				out[r] = c.Links
			}
			continue
		}
		ask = append(ask, r)
	}
	if len(ask) == 0 {
		return out
	}
	f.mu.Lock() // one query at a time: Wikidata asks tools to be gentle
	defer f.mu.Unlock()
	now := time.Now()
	if now.Before(f.restTo) {
		return out
	}
	got, err := f.query(ctx, ask)
	if err != nil {
		if ctx.Err() == nil { // not just a page that was closed
			f.restTo = time.Now().Add(rest)
		}
		return out
	}
	for _, r := range ask {
		c := cached{At: now, Links: got[r]}
		b, _ := json.Marshal(c)
		_ = f.Store.SetSetting(ctx, store.LocalUserID, key(r), string(b))
		if len(c.Links) > 0 {
			out[r] = c.Links
		}
	}
	return out
}

func key(r Ref) string { return fmt.Sprintf("%s%s:%d", prefix, r.Kind, r.TMDB) }

func (f *Finder) query(ctx context.Context, refs []Ref) (map[Ref]map[string]string, error) {
	var movies, shows []string
	for _, r := range refs {
		q := strconv.Quote(strconv.Itoa(r.TMDB))
		if r.Kind == "movie" {
			movies = append(movies, q)
		} else {
			shows = append(shows, q)
		}
	}
	var props []string
	for _, p := range properties {
		props = append(props, "wdt:"+p.id)
	}
	part := func(tmdbProp, kind string, ids []string) string {
		if len(ids) == 0 {
			return ""
		}
		return fmt.Sprintf(`{ VALUES ?tmdb { %s } ?item wdt:%s ?tmdb . BIND(%q AS ?kind) }`, strings.Join(ids, " "), tmdbProp, kind)
	}
	var unions []string
	for _, u := range []string{part("P4947", "movie", movies), part("P4983", "show", shows)} {
		if u != "" {
			unions = append(unions, u)
		}
	}
	q := fmt.Sprintf(`SELECT ?kind ?tmdb ?p ?v WHERE { %s VALUES ?p { %s } ?item ?p ?v . }`,
		strings.Join(unions, " UNION "), strings.Join(props, " "))
	ep := f.Endpoint
	if ep == "" {
		ep = endpoint
	}
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, ep, strings.NewReader(url.Values{"query": {q}}.Encode()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/sparql-results+json")
	req.Header.Set("User-Agent", "MiSalaTV/"+f.Version+" (https://github.com/ALi3naTEd0/misalatv)")
	hc := f.HTTP
	if hc == nil {
		hc = http.DefaultClient
	}
	resp, err := hc.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("wikidata: %s", resp.Status)
	}
	var body struct {
		Results struct {
			Bindings []map[string]struct {
				Value string `json:"value"`
			} `json:"bindings"`
		} `json:"results"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return nil, err
	}
	// a title can have several IDs on one service (versions, regions):
	// the smallest, so the link does not change between asks
	vals := map[Ref]map[string][]string{}
	for _, b := range body.Results.Bindings {
		id, _ := strconv.Atoi(b["tmdb"].Value)
		r := Ref{Kind: b["kind"].Value, TMDB: id}
		p := b["p"].Value
		p = p[strings.LastIndex(p, "/")+1:]
		for _, pr := range properties {
			if pr.id != p || (pr.kind != "" && pr.kind != r.Kind) {
				continue
			}
			link := pr.link(b["v"].Value)
			if link == "" {
				continue
			}
			if vals[r] == nil {
				vals[r] = map[string][]string{}
			}
			vals[r][pr.service] = append(vals[r][pr.service], link)
		}
	}
	out := map[Ref]map[string]string{}
	for r, m := range vals {
		out[r] = map[string]string{}
		for svc, ls := range m {
			sort.Strings(ls)
			out[r][svc] = ls[0]
		}
	}
	return out, nil
}
