package api

import (
	"context"
	"net/http"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/identify"
	"github.com/ALi3naTEd0/misalatv/internal/model"
	"github.com/ALi3naTEd0/misalatv/internal/store"
)

// Place is where to watch a title: a service, in a country.
type Place struct {
	Service string `json:"service"`
	Country string `json:"country,omitempty"` // "" for your own Plex
	How     string `json:"how"`               // stream | free | buy | plex
	VPN     bool   `json:"vpn,omitempty"`     // not your country
	Logo    string `json:"logo,omitempty"`
	Link    string `json:"link,omitempty"` // TMDB's page for that country
}

// QueueItem is a title you are going to watch next, with where. Where is
// looked up again on each read (TMDB's answers are kept for hours).
type QueueItem struct {
	Kind     string `json:"kind"` // movie | show
	TMDB     int    `json:"tmdb"`
	Title    string `json:"title"`
	Year     int    `json:"year,omitempty"`
	Poster   string `json:"poster,omitempty"`
	Overview string `json:"overview,omitempty"`
	Place    *Place `json:"place,omitempty"` // nil: on nothing you have
	// Gone: it left the place you chose. Instead is then where you can watch
	// it now, if anywhere; without Gone, that service got it in your country
	// too: no VPN needed.
	Gone    bool   `json:"gone,omitempty"`
	Instead *Place `json:"instead,omitempty"`
	// Unknown: it could not be looked up now.
	Unknown bool `json:"unknown,omitempty"`
}

func (a *API) queue(w http.ResponseWriter, r *http.Request) {
	out, err := a.computeQueue(r.Context())
	if err != nil {
		a.fail(w, err)
		return
	}
	writeJSON(w, out)
}

func (a *API) computeQueue(ctx context.Context) ([]QueueItem, error) {
	all, err := a.Store.Queue(ctx, store.LocalUserID)
	if err != nil {
		return nil, err
	}
	out := []QueueItem{}
	if len(all) == 0 {
		return out, nil
	}
	first := all[0].AddedAt
	for _, q := range all {
		if q.AddedAt.Before(first) {
			first = q.AddedAt
		}
	}
	ps, err := a.loadWatched(ctx, first)
	if err != nil {
		return nil, err
	}
	all = slices.DeleteFunc(all, func(q store.Queued) bool { return watchedSince(ps, q) })
	mine, vpn := a.yourProviders(ctx), a.usesVPN(ctx)
	inPlex := map[string]bool{}
	if a.InPlex != nil {
		inPlex = a.InPlex(ctx)
	}
	out = make([]QueueItem, len(all))
	var wg sync.WaitGroup
	busy := make(chan struct{}, 4)
	for i, q := range all {
		wg.Go(func() {
			busy <- struct{}{}
			defer func() { <-busy }()
			out[i] = a.queueItem(ctx, q, mine, inPlex[q.Kind+":"+strconv.Itoa(q.TMDB)], vpn)
		})
	}
	wg.Wait()
	return out, nil
}

func (a *API) queueItem(ctx context.Context, q store.Queued, mine map[int]bool, inPlex, vpn bool) QueueItem {
	it := QueueItem{Kind: q.Kind, TMDB: q.TMDB, Title: q.Title, Year: q.Year}
	if q.Service != "" {
		it.Place = &Place{Service: q.Service, Country: q.Country, How: q.How}
	}
	k, _ := listKind(q.Kind)
	region := ""
	var w WhereTo
	known := false
	if a.Ident != nil {
		region = a.Ident.Region
		if t, err := a.Ident.Catalog.Get(ctx, k, q.TMDB); err == nil {
			it.Title, it.Year, it.Poster, it.Overview = t.Title, t.Year, t.Poster, t.Overview
		}
		if ac, ok := a.Ident.Catalog.(identify.AvailabilityCatalog); ok {
			if got, err := ac.Availability(ctx, k, q.TMDB); err == nil {
				w, known = whereTo(got, region, mine), true
			}
		}
	}
	if it.Place != nil {
		it.Place.VPN = it.Place.Country != "" && it.Place.Country != region
	}
	if !known && !inPlex {
		it.Unknown = true
		return it
	}
	best := bestPlace(w, inPlex, vpn)
	if it.Place == nil {
		it.Place = best
		return it
	}
	switch {
	case it.Place.How == "plex":
		if !inPlex { // its libraries may just not have been read
			it.Unknown = true
		}
	case !known:
		it.Unknown = true
	default:
		row := placeRow(w, *it.Place)
		if row == nil {
			it.Gone, it.Instead = true, best
			break
		}
		it.Place.Logo, it.Place.Link = row.Logo, w.Links[it.Place.Country]
		if it.Place.VPN && it.Place.How != "buy" && region != "" {
			home := Place{Service: it.Place.Service, Country: region, How: it.Place.How}
			if row := placeRow(w, home); row != nil {
				home.Logo, home.Link = row.Logo, w.Links[region]
				it.Instead = &home
			}
		}
	}
	return it
}

// placeRow is the service that has the title at p, under its name or one of
// its plans' ("Netflix Standard with Ads"), or nil.
func placeRow(w WhereTo, p Place) *WhereRow {
	brand := identify.ServiceOfProvider(p.Service)
	for i, r := range w.Rows {
		if r.Name != p.Service && (brand == "" || identify.ServiceOfProvider(r.Name) != brand) {
			continue
		}
		in := slices.Contains(r.Stream, p.Country) || slices.Contains(r.Free, p.Country)
		if p.How == "buy" {
			in = in || slices.Contains(r.Buy, p.Country)
		}
		if in {
			return &w.Rows[i]
		}
	}
	return nil
}

// bestPlace is where you would watch a title with nothing chosen: your own
// Plex, a service of yours in your country, a free one there, then yours
// with a VPN (the US first). Nil when none has it.
func bestPlace(w WhereTo, inPlex, vpn bool) *Place {
	if inPlex {
		return &Place{Service: "Plex", How: "plex"}
	}
	at := func(r WhereRow, country, how string) *Place {
		return &Place{Service: r.Name, Country: country, How: how, VPN: country != w.Region, Logo: r.Logo, Link: w.Links[country]}
	}
	if w.Region != "" {
		for _, r := range w.Rows {
			if r.Yours && slices.Contains(r.Stream, w.Region) {
				return at(r, w.Region, "stream")
			}
			if r.Yours && slices.Contains(r.Free, w.Region) {
				return at(r, w.Region, "free")
			}
		}
		for _, r := range w.Rows {
			if slices.Contains(r.Free, w.Region) {
				return at(r, w.Region, "free")
			}
		}
	}
	if !vpn {
		return nil
	}
	for _, us := range []bool{true, false} {
		for _, r := range w.Rows {
			if !r.Yours {
				continue
			}
			for _, x := range []struct {
				how string
				in  []string
			}{{"stream", r.Stream}, {"free", r.Free}} {
				if us && slices.Contains(x.in, "US") {
					return at(r, "US", x.how)
				}
				if !us {
					if i := slices.IndexFunc(x.in, func(c string) bool { return !noVPN[c] }); i >= 0 {
						return at(r, x.in[i], x.how)
					}
				}
			}
		}
	}
	return nil
}

// watchedSince says whether you watched a title after queueing it: any
// episode of a show (Continue watching has it from there), but a film only
// to its end: one left halfway still waits for you.
func watchedSince(ps []played, q store.Queued) bool {
	for _, p := range ps {
		if p.sess.StartedAt.Before(q.AddedAt) {
			continue
		}
		for _, it := range p.items {
			if it.TMDB != q.TMDB || it.Guessed {
				continue
			}
			if q.Kind == "show" && it.Kind == model.KindEpisode {
				return true
			}
			if q.Kind != "movie" || it.Kind != model.KindMovie {
				continue
			}
			got := p.sess.Played
			if p.sess.Position != nil {
				got = max(got, *p.sess.Position)
			}
			if !p.sess.Open && float64(got) >= watchedShare*float64(it.RuntimeMinutes)*float64(time.Minute) {
				return true
			}
		}
	}
	return false
}

// enqueue puts a title in your queue, with the place you chose or, without
// one, the best there is now.
func (a *API) enqueue(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Kind    string `json:"kind"`
		TMDB    int    `json:"tmdb"`
		Service string `json:"service"`
		Country string `json:"country"`
		How     string `json:"how"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	k, ok := listKind(req.Kind)
	if !ok || req.TMDB <= 0 {
		badRequest(w, "kind is movie or show, tmdb a number")
		return
	}
	if req.Service != "" && (len(req.Service) > 100 || !slices.Contains([]string{"stream", "free", "buy", "plex"}, req.How) ||
		(req.How != "plex" && len(req.Country) != 2)) {
		badRequest(w, "a place is a service, a country and how: stream, free, buy or plex")
		return
	}
	ctx := r.Context()
	q := store.Queued{Kind: req.Kind, TMDB: req.TMDB}
	if a.Ident != nil {
		if t, err := a.Ident.Catalog.Get(ctx, k, req.TMDB); err == nil {
			q.Title, q.Year = t.Title, t.Year
		}
	}
	if req.Service != "" {
		q.Service, q.Country, q.How = req.Service, req.Country, req.How
	} else {
		inPlex := a.InPlex != nil && a.InPlex(ctx)[req.Kind+":"+strconv.Itoa(req.TMDB)]
		if p := a.queueItem(ctx, q, a.yourProviders(ctx), inPlex, a.usesVPN(ctx)).Place; p != nil {
			q.Service, q.Country, q.How = p.Service, p.Country, p.How
		}
	}
	// watched since it was queued: this is a new turn, not that one
	if old, err := a.Store.Queue(ctx, store.LocalUserID); err == nil {
		for _, o := range old {
			if o.Kind != q.Kind || o.TMDB != q.TMDB {
				continue
			}
			if ps, err := a.loadWatched(ctx, o.AddedAt); err == nil && watchedSince(ps, o) {
				if err := a.Store.Dequeue(ctx, store.LocalUserID, q.Kind, q.TMDB); err != nil {
					a.fail(w, err)
					return
				}
			}
		}
	}
	if err := a.Store.Enqueue(ctx, store.LocalUserID, q, a.now()); err != nil {
		a.fail(w, err)
		return
	}
	a.queue(w, r)
}

func (a *API) orderQueue(w http.ResponseWriter, r *http.Request) {
	var req []struct {
		Kind string `json:"kind"`
		TMDB int    `json:"tmdb"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	order := make([]store.Queued, len(req))
	for i, x := range req {
		order[i] = store.Queued{Kind: x.Kind, TMDB: x.TMDB}
	}
	if err := a.Store.OrderQueue(r.Context(), store.LocalUserID, order); err != nil {
		a.fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *API) dequeue(w http.ResponseWriter, r *http.Request) {
	kind := r.PathValue("kind")
	n, ok := pathInt(r, "tmdb")
	if _, known := listKind(kind); !known || !ok {
		badRequest(w, "kind is movie or show, tmdb a number")
		return
	}
	if err := a.Store.Dequeue(r.Context(), store.LocalUserID, kind, n); err != nil {
		a.fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
