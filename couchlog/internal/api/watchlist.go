package api

import (
	"context"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"sync"
	"time"

	"github.com/ALi3naTEd0/couchlog/internal/identify"
	"github.com/ALi3naTEd0/couchlog/internal/sink"
	"github.com/ALi3naTEd0/couchlog/internal/store"
)

// ListItem is a title on your list: kept in Couchlog, or on your Trakt,
// Simkl or Plex lists (read from there, never written).
type ListItem struct {
	Kind     string        `json:"kind"` // movie | show
	TMDB     int           `json:"tmdb"`
	Title    string        `json:"title"`
	Year     int           `json:"year,omitempty"`
	Poster   string        `json:"poster,omitempty"`
	Overview string        `json:"overview,omitempty"`
	From     []string      `json:"from"`     // couchlog, trakt, simkl, plex
	Services []ServiceInfo `json:"services"` // yours that have it now, in your country
	// Arrived is when the newest of those got it, if after Couchlog first
	// looked: the news ("now on Netflix"). Omitted when it was there all along.
	Arrived *time.Time `json:"arrived,omitempty"`
	NewOn   string     `json:"new_on,omitempty"` // that service's name
}

const (
	listTTL   = time.Hour
	listMax   = 200 // titles looked up
	listFresh = 14 * 24 * time.Hour
)

type listCache struct {
	mu   sync.Mutex
	at   time.Time
	out  []ListItem
	last map[string][]sink.Wanted // each list's last good read, for when it fails
}

func (a *API) watchlist(w http.ResponseWriter, r *http.Request) {
	out, err := a.computeList(r.Context(), r.URL.Query().Get("fresh") == "1")
	if err != nil {
		a.fail(w, err)
		return
	}
	writeJSON(w, out)
}

func listKind(s string) (identify.Kind, bool) {
	switch s {
	case "movie":
		return identify.Movie, true
	case "show":
		return identify.Show, true
	}
	return "", false
}

// addToList puts a title on your list in Couchlog.
func (a *API) addToList(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Kind string `json:"kind"`
		TMDB int    `json:"tmdb"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	k, ok := listKind(req.Kind)
	if !ok || req.TMDB <= 0 {
		badRequest(w, "kind is movie or show, tmdb a number")
		return
	}
	want := store.Want{Kind: req.Kind, TMDB: req.TMDB}
	if a.Ident != nil {
		if t, err := a.Ident.Catalog.Get(r.Context(), k, req.TMDB); err == nil {
			want.Title, want.Year = t.Title, t.Year
		}
	}
	if err := a.Store.AddWant(r.Context(), store.LocalUserID, want, a.now()); err != nil {
		a.fail(w, err)
		return
	}
	a.wl.mu.Lock()
	a.wl.out = nil // looked up again on the next read
	a.wl.mu.Unlock()
	w.WriteHeader(http.StatusNoContent)
}

// removeFromList takes a title off your list in Couchlog (Trakt, Simkl and
// Plex lists are yours to change there).
func (a *API) removeFromList(w http.ResponseWriter, r *http.Request) {
	kind := r.PathValue("kind")
	n, err := strconv.Atoi(r.PathValue("tmdb"))
	if _, ok := listKind(kind); !ok || err != nil {
		badRequest(w, "kind is movie or show, tmdb a number")
		return
	}
	if err := a.Store.RemoveWant(r.Context(), store.LocalUserID, kind, n); err != nil {
		a.fail(w, err)
		return
	}
	a.wl.mu.Lock()
	out := a.wl.out[:0:0]
	for _, it := range a.wl.out {
		if it.Kind == kind && it.TMDB == n {
			if it.From = without(it.From, "couchlog"); len(it.From) == 0 {
				continue
			}
		}
		out = append(out, it)
	}
	a.wl.out = out
	a.wl.mu.Unlock()
	w.WriteHeader(http.StatusNoContent)
}

func without(list []string, s string) []string {
	out := list[:0:0]
	for _, x := range list {
		if x != s {
			out = append(out, x)
		}
	}
	return out
}

func (a *API) computeList(ctx context.Context, fresh bool) ([]ListItem, error) {
	a.wl.mu.Lock()
	defer a.wl.mu.Unlock()
	if !fresh && a.wl.out != nil && a.now().Sub(a.wl.at) < listTTL {
		return a.wl.out, nil
	}
	type entry struct {
		ListItem
		imdb string
	}
	var all []*entry
	byKey := map[string]*entry{}
	add := func(from string, x sink.Wanted) {
		key := fmt.Sprintf("%s:%d", x.Kind, x.TMDB)
		if x.TMDB == 0 {
			key = x.Kind + ":imdb:" + x.IMDb
		}
		if e := byKey[key]; e != nil {
			e.From = append(e.From, from)
			return
		}
		e := &entry{ListItem: ListItem{Kind: x.Kind, TMDB: x.TMDB, Title: x.Title, Year: x.Year, From: []string{from}, Services: []ServiceInfo{}}, imdb: x.IMDb}
		byKey[key] = e
		all = append(all, e)
	}
	own, err := a.Store.Watchlist(ctx, store.LocalUserID)
	if err != nil {
		return nil, err
	}
	for _, w := range own {
		add("couchlog", sink.Wanted{Kind: w.Kind, TMDB: w.TMDB, Title: w.Title, Year: w.Year})
	}
	if a.Lists != nil {
		for _, l := range a.Lists() {
			list, err := l.Watchlist(ctx)
			if err != nil {
				if a.Log != nil {
					a.Log.Warn("your list", "from", l.Name(), "err", err)
				}
				list = a.wl.last[l.Name()] // a network hiccup is not an empty list
			} else {
				if a.wl.last == nil {
					a.wl.last = map[string][]sink.Wanted{}
				}
				a.wl.last[l.Name()] = list
			}
			for _, x := range list {
				if x.TMDB != 0 || x.IMDb != "" {
					add(l.Name(), x)
				}
			}
		}
	}

	out := []ListItem{}
	var cat identify.Catalog
	if a.Ident != nil {
		cat = a.Ident.Catalog
	}
	ps, err := a.loadPlayed(ctx, time.Time{})
	if err != nil {
		return nil, err
	}
	_, seen := seedsOf(ps, a.now())
	if a.Seen != nil {
		for k := range a.Seen(ctx) {
			seen[k] = true
		}
	}
	have, err := a.yourServices(ctx)
	if err != nil {
		return nil, err
	}
	prov, _ := cat.(identify.ProviderCatalog)
	merged := map[string]int{} // index in out
	for i, e := range all {
		if i >= listMax {
			break
		}
		k, _ := listKind(e.Kind)
		if e.TMDB == 0 && cat != nil { // only an IMDb id (Plex, Simkl)
			if found, err := cat.Find(ctx, e.imdb, "imdb_id"); err == nil {
				for _, t := range found {
					if t.Kind == k {
						e.TMDB = t.TMDB
						break
					}
				}
			}
		}
		if e.TMDB == 0 {
			continue
		}
		key := fmt.Sprintf("%s:%d", e.Kind, e.TMDB)
		if seen[key] {
			continue // watched: not on the list any more, whatever the list says
		}
		if i, ok := merged[key]; ok { // the same title found by IMDb id
			out[i].From = append(out[i].From, e.From...)
			continue
		}
		it := e.ListItem
		if cat != nil {
			if t, err := cat.Get(ctx, k, e.TMDB); err == nil {
				it.Title, it.Year, it.Poster, it.Overview = t.Title, t.Year, t.Poster, t.Overview
			}
		}
		if prov != nil && a.Ident.Region != "" && len(have) > 0 {
			if where, err := prov.Providers(ctx, k, e.TMDB); err == nil {
				var keys []string
				for _, h := range have {
					if hasProvider(where[a.Ident.Region], h.ids) {
						it.Services = append(it.Services, h.info)
						keys = append(keys, h.info.Key)
					}
				}
				if since, err := a.Store.Arrivals(ctx, store.LocalUserID, e.Kind, e.TMDB, keys, a.now()); err == nil {
					for _, s := range it.Services {
						at := since[s.Key]
						if at.UnixMilli() > 0 && (it.Arrived == nil || at.After(*it.Arrived)) {
							t := at
							it.Arrived, it.NewOn = &t, s.Name
						}
					}
				}
			}
		}
		merged[key] = len(out)
		out = append(out, it)
	}
	// just arrived first, then what you can watch now, then the rest
	rank := func(it ListItem) int {
		switch {
		case it.Arrived != nil && a.now().Sub(*it.Arrived) <= listFresh:
			return 0
		case len(it.Services) > 0:
			return 1
		}
		return 2
	}
	sort.SliceStable(out, func(i, j int) bool {
		ri, rj := rank(out[i]), rank(out[j])
		if ri != rj {
			return ri < rj
		}
		if ri == 0 {
			return out[i].Arrived.After(*out[j].Arrived)
		}
		return false // the lists' own order (Couchlog's newest first)
	})
	a.wl.out, a.wl.at = out, a.now()
	return out, nil
}
