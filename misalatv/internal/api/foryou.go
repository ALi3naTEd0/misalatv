package api

import (
	"context"
	"fmt"
	"github.com/ALi3naTEd0/misalatv/internal/links"
	"math"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/identify"
	"github.com/ALi3naTEd0/misalatv/internal/model"
	"github.com/ALi3naTEd0/misalatv/internal/store"
)

// ForYou is a title to watch next: like what you finished, not seen yet,
// and on a service you have.
type ForYou struct {
	Kind     string        `json:"kind"` // movie | show
	TMDB     int           `json:"tmdb"`
	Title    string        `json:"title"`
	Year     int           `json:"year,omitempty"`
	Poster   string        `json:"poster,omitempty"`
	Overview string        `json:"overview,omitempty"`
	Services []ServiceInfo `json:"services"`
	Because  string        `json:"because"` // the title you watched it is most like
	// Links open the title itself in the app of each of Services whose ID
	// for it is known (links.Finder): service key → link.
	Links map[string]string `json:"links,omitempty"`
}

// Recommender is a catalog that suggests titles like another (*TMDB).
type Recommender interface {
	Recommendations(ctx context.Context, k identify.Kind, id int) ([]identify.Title, error)
}

const (
	forYouTTL      = 6 * time.Hour
	forYouSeeds    = 20  // titles you watched that suggestions come from
	forYouChecked  = 45  // candidates whose services are looked up
	forYouHalfLife = 120 // days for a title you watched to count half
	hiddenKey      = "foryou:hidden"
)

type forYouCache struct {
	mu  sync.Mutex
	at  time.Time
	out []ForYou
}

// seed is a title you watched and how much it says about your taste:
// finished counts fully, abandoned early counts against what is like it.
type seed struct {
	kind   identify.Kind
	tmdb   int
	title  string
	weight float64
}

func (a *API) forYou(w http.ResponseWriter, r *http.Request) {
	out, err := a.computeForYou(r.Context(), r.URL.Query().Get("fresh") == "1")
	if err != nil {
		a.fail(w, err)
		return
	}
	if a.Links != nil && len(out) > 0 {
		out = append([]ForYou(nil), out...) // the kept list stays as it was
		refs := make([]links.Ref, len(out))
		for i, f := range out {
			refs[i] = links.Ref{Kind: f.Kind, TMDB: f.TMDB}
		}
		got := a.Links.Links(r.Context(), refs)
		for i, f := range out {
			for _, svc := range f.Services {
				if l := got[refs[i]][svc.Key]; l != "" {
					if out[i].Links == nil {
						out[i].Links = map[string]string{}
					}
					out[i].Links[svc.Key] = l
				}
			}
		}
	}
	writeJSON(w, out)
}

// hideForYou is "not interested": the title is never suggested again.
func (a *API) hideForYou(w http.ResponseWriter, r *http.Request) {
	kind, id := r.PathValue("kind"), r.PathValue("tmdb")
	n, err := strconv.Atoi(id)
	if (kind != "movie" && kind != "show") || err != nil || n <= 0 {
		badRequest(w, "kind is movie or show, tmdb a number")
		return
	}
	key := kind + ":" + id
	hidden, err := a.hiddenForYou(r.Context())
	if err != nil {
		a.fail(w, err)
		return
	}
	if !hidden[key] {
		cur, _ := a.Store.Setting(r.Context(), store.LocalUserID, hiddenKey, "")
		if cur != "" {
			cur += ","
		}
		if err := a.Store.SetSetting(r.Context(), store.LocalUserID, hiddenKey, cur+key); err != nil {
			a.fail(w, err)
			return
		}
	}
	a.fy.mu.Lock()
	a.fy.out = dropForYou(a.fy.out, kind, n)
	a.fy.mu.Unlock()
	w.WriteHeader(http.StatusNoContent)
}

func dropForYou(list []ForYou, kind string, id int) []ForYou {
	out := list[:0:0]
	for _, f := range list {
		if f.Kind != kind || f.TMDB != id {
			out = append(out, f)
		}
	}
	return out
}

func (a *API) hiddenForYou(ctx context.Context) (map[string]bool, error) {
	v, err := a.Store.Setting(ctx, store.LocalUserID, hiddenKey, "")
	if err != nil {
		return nil, err
	}
	out := map[string]bool{}
	for _, k := range strings.Split(v, ",") {
		if k != "" {
			out[k] = true
		}
	}
	return out, nil
}

func (a *API) computeForYou(ctx context.Context, fresh bool) ([]ForYou, error) {
	out := []ForYou{}
	if a.Ident == nil {
		return out, nil
	}
	rec, ok1 := a.Ident.Catalog.(Recommender)
	prov, ok2 := a.Ident.Catalog.(identify.ProviderCatalog)
	if !ok1 || !ok2 || a.Ident.Region == "" {
		return out, nil
	}
	a.fy.mu.Lock()
	defer a.fy.mu.Unlock()
	// an empty list is not kept: right after a start TMDB or the lists may
	// not have answered yet, and the next ask tries again
	if !fresh && len(a.fy.out) > 0 && a.now().Sub(a.fy.at) < forYouTTL {
		return a.fy.out, nil
	}

	ps, err := a.loadWatched(ctx, time.Time{})
	if err != nil {
		return nil, err
	}
	seeds, seen := seedsOf(ps, a.now())
	imported, err := a.Store.AllWatched(ctx, store.LocalUserID)
	if err != nil {
		return nil, err
	}
	rated, err := a.allRatings(ctx)
	if err != nil {
		return nil, err
	}
	seeds = topSeeds(mergeSeeds(seeds, imported, rated, seen, a.now()))
	if a.Seen != nil {
		for k := range a.Seen(ctx) { // Trakt, Simkl: everything before MiSalaTV
			seen[k] = true
		}
	}
	hidden, err := a.hiddenForYou(ctx)
	if err != nil {
		return nil, err
	}
	own, err := a.Store.Watchlist(ctx, store.LocalUserID)
	if err != nil {
		return nil, err
	}
	for _, w := range own { // already on your list: it shows there
		hidden[fmt.Sprintf("%s:%d", w.Kind, w.TMDB)] = true
	}
	have, err := a.yourServices(ctx)
	if err != nil {
		return nil, err
	}
	if len(have) == 0 {
		return out, nil // nothing to narrow to: say so rather than suggest anywhere
	}

	type cand struct {
		t       identify.Title
		score   float64
		because string
		best    float64
	}
	cands := map[string]*cand{}
	for _, s := range seeds {
		list, err := rec.Recommendations(ctx, s.kind, s.tmdb)
		if err != nil {
			continue // one title's suggestions failing is not all of them failing
		}
		for i, t := range list {
			key := fmt.Sprintf("%s:%d", kindName(t.Kind), t.TMDB)
			if seen[key] || hidden[key] {
				continue
			}
			// TMDB lists the closest first
			part := s.weight * (1 - float64(i)/float64(len(list)+5))
			c := cands[key]
			if c == nil {
				c = &cand{t: t}
				cands[key] = c
			}
			c.score += part
			if part > c.best {
				c.best, c.because = part, s.title
			}
		}
	}
	ranked := make([]*cand, 0, len(cands))
	for _, c := range cands {
		if c.score > 0 && c.because != "" {
			ranked = append(ranked, c)
		}
	}
	sort.Slice(ranked, func(i, j int) bool {
		if ranked[i].score != ranked[j].score {
			return ranked[i].score > ranked[j].score
		}
		return ranked[i].t.TMDB < ranked[j].t.TMDB
	})
	if len(ranked) > forYouChecked {
		ranked = ranked[:forYouChecked]
	}
	for _, c := range ranked {
		where, err := prov.Providers(ctx, c.t.Kind, c.t.TMDB)
		if err != nil {
			continue
		}
		var on []ServiceInfo
		for _, h := range have {
			if hasProvider(where[a.Ident.Region], h.ids) {
				on = append(on, h.info)
			}
		}
		if len(on) == 0 {
			continue
		}
		out = append(out, ForYou{Kind: kindName(c.t.Kind), TMDB: c.t.TMDB, Title: c.t.Title, Year: c.t.Year,
			Poster: c.t.Poster, Overview: c.t.Overview, Services: on, Because: c.because})
		if len(out) >= 16 {
			break
		}
	}
	a.fy.out, a.fy.at = out, a.now()
	return out, nil
}

func kindName(k identify.Kind) string {
	if k == identify.Show {
		return "show"
	}
	return "movie"
}

func hasProvider(have, want []int) bool {
	for _, h := range have {
		for _, w := range want {
			if h == w {
				return true
			}
		}
	}
	return false
}

type yourService struct {
	info ServiceInfo
	ids  []int
}

// yourServices are the ones you pay for (a price in Services), the ones
// someone shares with you, and the free ones with ads you already watch
// (Tubi, Pluto TV).
func (a *API) yourServices(ctx context.Context) ([]yourService, error) {
	subs, err := a.Store.Subscriptions(ctx, store.LocalUserID)
	if err != nil {
		return nil, err
	}
	devs, err := a.Store.ServiceDevices(ctx, store.LocalUserID)
	if err != nil {
		return nil, err
	}
	shared, err := a.Store.SettingsWithPrefix(ctx, store.LocalUserID, "shared:")
	if err != nil {
		return nil, err
	}
	keys := map[string]bool{}
	for k := range subs {
		keys[k] = true
	}
	for k := range shared { // someone else pays: still yours to watch
		keys[k] = true
	}
	for appID := range devs {
		if info := ServiceOf(appID, ""); info.Free == "ads" && info.Plan == "" { // with a paid plan, not all of it is free
			keys[info.Key] = true
		}
	}
	var out []yourService
	for k := range keys {
		info := ServiceOf(k, "")
		if ids := identify.ProvidersOf(info.Key); len(ids) > 0 {
			out = append(out, yourService{info, ids})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].info.Name < out[j].info.Name })
	return out, nil
}

// seedsOf turns your history into the titles suggestions come from, and
// the set of everything you have seen ("movie:1", "show:2") to leave out.
//
// A film counts by how far you got: finished is a like, given up in the
// first third (at least ten minutes in, a week ago) a dislike that pulls down what
// resembles it. A show counts more the more episodes you watched. Older
// viewing counts less: half every four months.
func seedsOf(ps []played, now time.Time) ([]seed, map[string]bool) {
	seen := map[string]bool{}
	type acc struct {
		seed
		progress float64 // a film's furthest share
		minutes  float64 // and its furthest minutes
		episodes map[[2]int]bool
		last     time.Time
	}
	by := map[string]*acc{}
	for _, p := range ps {
		for _, it := range p.items {
			if it.TMDB == 0 || it.Guessed {
				continue
			}
			var k identify.Kind
			switch it.Kind {
			case model.KindMovie:
				k = identify.Movie
			case model.KindEpisode:
				k = identify.Show
			default:
				continue
			}
			key := fmt.Sprintf("%s:%d", kindName(k), it.TMDB)
			seen[key] = true
			a := by[key]
			if a == nil {
				a = &acc{seed: seed{kind: k, tmdb: it.TMDB, title: it.Title}, episodes: map[[2]int]bool{}}
				by[key] = a
			}
			if p.sess.StartedAt.After(a.last) {
				a.last = p.sess.StartedAt
			}
			if k == identify.Show {
				a.episodes[[2]int{it.Season, it.Episode}] = true
				continue
			}
			if it.RuntimeMinutes > 0 && len(p.items) == 1 {
				got := p.sess.Played
				if p.sess.Position != nil && *p.sess.Position > got {
					got = *p.sess.Position
				}
				a.progress = math.Max(a.progress, got.Minutes()/float64(it.RuntimeMinutes))
				a.minutes = math.Max(a.minutes, got.Minutes())
			} else {
				a.progress = math.Max(a.progress, 1) // several titles in one session: no share to tell
			}
		}
	}
	var out []seed
	for _, a := range by {
		w := 0.0
		if a.kind == identify.Show {
			w = math.Min(1, 0.4+0.15*float64(len(a.episodes)))
		} else {
			switch {
			case a.progress >= 0.8:
				w = 1
			case a.progress >= 0.35:
				w = 0.4
			case a.minutes >= 10 && now.Sub(a.last) > 7*24*time.Hour:
				w = -0.6 // given up, and not picked up again in a week
			}
		}
		age := now.Sub(a.last).Hours() / 24
		w *= math.Pow(0.5, age/forYouHalfLife)
		if math.Abs(w) < 0.05 {
			continue
		}
		a.weight = w
		out = append(out, a.seed)
	}
	return out, seen
}

// topSeeds keeps the titles that say most about your taste.
func topSeeds(out []seed) []seed {
	sort.Slice(out, func(i, j int) bool {
		if math.Abs(out[i].weight) != math.Abs(out[j].weight) {
			return math.Abs(out[i].weight) > math.Abs(out[j].weight)
		}
		if out[i].kind != out[j].kind {
			return out[i].kind < out[j].kind
		}
		return out[i].tmdb < out[j].tmdb
	})
	if len(out) > forYouSeeds {
		out = out[:forYouSeeds]
	}
	return out
}

// importedAge is how old a viewing counts when the app did not say when.
const importedAge = 365 * 24 * time.Hour

// mergeSeeds adds what you watched elsewhere (imports) and your ratings to
// the seeds from MiSalaTV's own history, and marks imports as seen.
//
// An imported film counts as a like a bit weaker than one finished here
// (apps log what you finished, but not how much you liked it); a show by
// its episodes, as here. A rating turns the weight: 10 makes it count half
// again as much, 5 or less pulls down what is like it, 1 fully against. A
// title you only rated (on Trakt, Simkl, an import) counts like something
// watched a while ago.
func mergeSeeds(seeds []seed, imported []store.Watched, rated map[string]RatingView, seen map[string]bool, now time.Time) []seed {
	by := map[string]int{} // index in seeds
	for i, s := range seeds {
		by[fmt.Sprintf("%s:%d", kindName(s.kind), s.tmdb)] = i
	}
	type acc struct {
		s        seed
		episodes map[[2]int]bool
		last     time.Time
	}
	imp := map[string]*acc{}
	for _, w := range imported {
		key := fmt.Sprintf("%s:%d", w.Kind, w.TMDB)
		seen[key] = true
		x := imp[key]
		if x == nil {
			k := identify.Movie
			if w.Kind == "show" {
				k = identify.Show
			}
			x = &acc{s: seed{kind: k, tmdb: w.TMDB, title: w.Title}, episodes: map[[2]int]bool{}}
			imp[key] = x
		}
		at := w.WatchedAt
		if at.IsZero() {
			at = now.Add(-importedAge)
		}
		if at.After(x.last) {
			x.last = at
		}
		if w.Kind == "show" {
			x.episodes[[2]int{w.Season, w.Episode}] = true
		}
	}
	for key, x := range imp {
		w := 0.7
		if x.s.kind == identify.Show {
			w = math.Min(1, 0.4+0.15*float64(len(x.episodes)))
		}
		w *= math.Pow(0.5, now.Sub(x.last).Hours()/24/forYouHalfLife)
		if i, ok := by[key]; ok {
			seeds[i].weight = math.Max(seeds[i].weight, w)
			continue
		}
		x.s.weight = w
		by[key] = len(seeds)
		seeds = append(seeds, x.s)
	}
	for key, r := range rated {
		f := math.Max(-1, math.Min(1, (float64(r.Rating)-5.5)/4.5))
		if i, ok := by[key]; ok {
			w := math.Max(0.15, math.Abs(seeds[i].weight))
			seeds[i].weight = math.Max(-1.5, math.Min(1.5, w*f*1.5))
			continue
		}
		kind, id, ok := splitKey(key)
		if !ok || r.Title == "" {
			continue
		}
		seen[key] = true
		by[key] = len(seeds)
		seeds = append(seeds, seed{kind: kind, tmdb: id, title: r.Title, weight: 0.4 * f})
	}
	out := seeds[:0]
	for _, s := range seeds {
		if math.Abs(s.weight) >= 0.05 {
			out = append(out, s)
		}
	}
	return out
}

func splitKey(key string) (identify.Kind, int, bool) {
	kind, id, ok := strings.Cut(key, ":")
	n, err := strconv.Atoi(id)
	if !ok || err != nil || n <= 0 {
		return identify.Movie, 0, false
	}
	if kind == "show" {
		return identify.Show, n, true
	}
	return identify.Movie, n, kind == "movie"
}
