package api

import (
	"context"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"sync"
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/identify"
	"github.com/ALi3naTEd0/misalatv/internal/sink"
	"github.com/ALi3naTEd0/misalatv/internal/store"
)

// ListItem is a title on your list: kept in MiSalaTV, or on your Trakt,
// Simkl or Plex lists (read from there, never written).
type ListItem struct {
	Kind     string        `json:"kind"` // movie | show
	TMDB     int           `json:"tmdb"`
	Title    string        `json:"title"`
	Year     int           `json:"year,omitempty"`
	Poster   string        `json:"poster,omitempty"`
	Overview string        `json:"overview,omitempty"`
	From     []string      `json:"from"`     // misalatv, trakt, simkl, plex
	Services []ServiceInfo `json:"services"` // yours that have it now, in your country
	// VPN are yours that have it only in other countries: yours to watch
	// with a VPN set to one of them.
	VPN []VPNOffer `json:"vpn,omitempty"`
	// Plex: already on your own Plex server.
	Plex bool `json:"plex,omitempty"`
	// Arrived is when the newest of those got it, if after MiSalaTV first
	// looked: the news ("now on Netflix"). Omitted when it was there all along.
	Arrived *time.Time `json:"arrived,omitempty"`
	NewOn   string     `json:"new_on,omitempty"` // that service's name
}

// VPNOffer is one of your services that has a title in other countries,
// the US first.
type VPNOffer struct {
	ServiceInfo
	Countries []string `json:"countries"`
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

// SettingVPN is "1" when you use a VPN (Settings).
const SettingVPN = "vpn"

// usesVPN says whether you can set your connection to another country.
func (a *API) usesVPN(ctx context.Context) bool {
	v, _ := a.Store.Setting(ctx, store.LocalUserID, SettingVPN, "")
	return v == "1"
}

func (a *API) watchlist(w http.ResponseWriter, r *http.Request) {
	out, err := a.computeList(r.Context(), r.URL.Query().Get("fresh") == "1" && !crossSite(r))
	if err != nil {
		a.fail(w, err)
		return
	}
	vpn := a.usesVPN(r.Context())
	list := make([]ListItem, len(out))
	for i, it := range out {
		if !vpn { // other countries are not yours: not "with a VPN"
			it.VPN = nil
		}
		list[i] = it
	}
	a.sortList(list)
	writeJSON(w, list)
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

// addToList puts a title on your list in MiSalaTV.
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

// removeFromList takes a title off your list in MiSalaTV (Trakt, Simkl and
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
			if it.From = without(it.From, "misalatv"); len(it.From) == 0 {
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
		add("misalatv", sink.Wanted{Kind: w.Kind, TMDB: w.TMDB, Title: w.Title, Year: w.Year})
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
	ps, err := a.loadWatched(ctx, time.Time{})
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
	inPlex := map[string]bool{}
	if a.InPlex != nil {
		inPlex = a.InPlex(ctx)
	}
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
					} else if cs := elsewhere(where, a.Ident.Region, h.ids); len(cs) > 0 {
						it.VPN = append(it.VPN, VPNOffer{h.info, cs})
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
		it.Plex = inPlex[key]
		merged[key] = len(out)
		out = append(out, it)
	}
	a.wl.out, a.wl.at = out, a.now() // in the lists' own order: sorted per read
	return out, nil
}

// sortList puts what just arrived first, then what you can watch now, then
// on Plex or with a VPN, then the rest.
func (a *API) sortList(out []ListItem) {
	rank := func(it ListItem) int {
		switch {
		case it.Arrived != nil && a.now().Sub(*it.Arrived) <= listFresh:
			return 0
		case len(it.Services) > 0:
			return 1
		case it.Plex || len(it.VPN) > 0:
			return 2
		}
		return 3
	}
	sort.SliceStable(out, func(i, j int) bool {
		ri, rj := rank(out[i]), rank(out[j])
		if ri != rj {
			return ri < rj
		}
		if ri == 0 {
			return out[i].Arrived.After(*out[j].Arrived)
		}
		return false // the lists' own order (MiSalaTV's newest first)
	})
}

// elsewhere are the countries other than yours where a service has a
// title and a VPN reaches, the US first (the usual VPN), then by code.
func elsewhere(where map[string][]int, region string, ids []int) []string {
	var out []string
	for c, have := range where {
		if c != region && !noVPN[c] && hasProvider(have, ids) {
			out = append(out, c)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if (out[i] == "US") != (out[j] == "US") {
			return out[i] == "US"
		}
		return out[i] < out[j]
	})
	return out
}
