package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/ALi3naTEd0/misalatv/internal/identify"
	"github.com/ALi3naTEd0/misalatv/internal/links"
	"math"
	"net/http"
	"slices"
	"sort"
	"strconv"
	"sync"
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/model"
	"github.com/ALi3naTEd0/misalatv/internal/store"
)

// Insights is what the period's history adds up to.
type Insights struct {
	Days      int            `json:"days"`
	From      time.Time      `json:"from"`
	FirstSeen *time.Time     `json:"first_seen,omitempty"` // the oldest session in MiSalaTV
	Hours     float64        `json:"hours"`
	Sessions  int            `json:"sessions"`
	Movies    Count          `json:"movies"`
	Episodes  Count          `json:"episodes"`
	Sent      int            `json:"sent"` // items in every destination's history
	Services  []ServiceHours `json:"services"`
	Weeks     []Week         `json:"weeks"`
	TopShows  []ShowHours    `json:"top_shows"`
	Currency  string         `json:"currency"` // the user's own, for new prices
	// Review is "is it worth what you pay?": the subscriptions you barely
	// use, over the last 30 days (only in a 30-day Insights).
	Review     []Review         `json:"review,omitempty"`
	Subscribed map[string]Price `json:"-"`
}

// Review is a subscription you pay for and barely use.
type Review struct {
	ServiceInfo
	Verdict  string     `json:"verdict"` // unused | little | pricey
	Hours    float64    `json:"hours"`   // last 30 days
	Price    Price      `json:"price"`
	PerHour  *float64   `json:"per_hour,omitempty"`
	LastUsed *time.Time `json:"last_used,omitempty"` // the last time you watched it, ever
	// Than is the service you pay for and use whose hour costs least, and
	// Times how many of its hours one of this service's costs ("pricey").
	Than  *ServiceInfo `json:"than,omitempty"`
	Times float64      `json:"times,omitempty"`
}

const (
	reviewMinDays = 14  // MiSalaTV must have been recording this long to judge
	reviewLittle  = 3.0 // hours a month under which a service is barely used
	reviewPricey  = 2.5 // times the cheapest hour you pay for
)

// review picks, from a 30-day Insights, the subscriptions not worth their
// price: not watched at all, barely watched, or each hour costing far more
// than the cheapest one you pay for. Shared and free services have no
// price, so they never show.
func review(in *Insights, lastUsed map[string]time.Time, now time.Time) []Review {
	if in.Days != 30 || in.FirstSeen == nil || now.Sub(*in.FirstSeen) < reviewMinDays*24*time.Hour {
		return nil
	}
	var cheapest *ServiceHours
	for i := range in.Services {
		s := &in.Services[i]
		// a plan on top of something free (Plex Pass) is no yardstick: most of
		// those hours are your own files
		if s.Free == "" && s.PerHour != nil && s.Hours >= reviewLittle && (cheapest == nil || *s.PerHour < *cheapest.PerHour) {
			cheapest = s
		}
	}
	var out []Review
	for _, s := range in.Services {
		if s.Price == nil || s.Price.Monthly <= 0 {
			continue
		}
		r := Review{ServiceInfo: s.ServiceInfo, Hours: s.Hours, Price: *s.Price, PerHour: s.PerHour}
		if t, ok := lastUsed[s.Key]; ok {
			r.LastUsed = &t
		}
		switch {
		case s.Hours == 0:
			r.Verdict = "unused"
		case s.Hours < reviewLittle:
			r.Verdict = "little"
		case s.Free == "" && cheapest != nil && cheapest.Key != s.Key && s.PerHour != nil && *s.PerHour >= reviewPricey**cheapest.PerHour:
			r.Verdict = "pricey"
			info := cheapest.ServiceInfo
			r.Than, r.Times = &info, float64(int(*s.PerHour / *cheapest.PerHour * 10 + 0.5))/10
		default:
			continue
		}
		out = append(out, r)
	}
	// what you pay most for and use least first
	rank := map[string]int{"unused": 0, "little": 1, "pricey": 2}
	sort.Slice(out, func(i, j int) bool {
		if rank[out[i].Verdict] != rank[out[j].Verdict] {
			return rank[out[i].Verdict] < rank[out[j].Verdict]
		}
		return out[i].Price.Monthly > out[j].Price.Monthly
	})
	return out
}

// Count is a number of titles and the hours they took.
type Count struct {
	N     int     `json:"n"`
	Hours float64 `json:"hours"`
}

// ServiceHours is one service's time, and its cost when you set a price.
type ServiceHours struct {
	ServiceInfo
	Hours float64 `json:"hours"`
	Price *Price  `json:"price,omitempty"`
	// Shared: someone else pays for it, so there is no price to ask for.
	Shared bool `json:"shared,omitempty"`
	// PerHour is what each hour cost in the period: the price over the
	// period (a month's price × days/30.4) divided by the hours.
	PerHour *float64 `json:"per_hour,omitempty"`
}

// Price is a saved subscription.
type Price struct {
	Amount   float64 `json:"amount"`
	Currency string  `json:"currency"`
	Period   string  `json:"period"`
	Monthly  float64 `json:"monthly"` // a yearly price / 12
}

// Week is the hours of one calendar week (Monday to Sunday).
type Week struct {
	Start time.Time `json:"start"`
	Hours float64   `json:"hours"`
}

// ShowHours is a series and the time spent on it.
type ShowHours struct {
	TMDB     int     `json:"tmdb"`
	Title    string  `json:"title"`
	Poster   string  `json:"poster,omitempty"`
	Episodes int     `json:"episodes"`
	Hours    float64 `json:"hours"`
}

func hours(d time.Duration) float64 { return float64(int(d.Hours()*10+0.5)) / 10 }

func priceOf(s store.Subscription) *Price {
	p := &Price{Amount: float64(s.PriceCents) / 100, Currency: s.Currency, Period: s.Period}
	p.Monthly = p.Amount
	if s.Period == "year" {
		p.Monthly = p.Amount / 12
	}
	return p
}

func daysParam(r *http.Request, def int) (int, bool) {
	v := r.URL.Query().Get("days")
	if v == "" {
		return def, true
	}
	n, err := strconv.Atoi(v)
	return n, err == nil && n >= 1 && n <= 3650
}

func (a *API) insights(w http.ResponseWriter, r *http.Request) {
	days, ok := daysParam(r, 30)
	if !ok {
		badRequest(w, "days must be 1-3650")
		return
	}
	in, err := a.computeInsights(r.Context(), days)
	if err != nil {
		a.fail(w, err)
		return
	}
	writeJSON(w, in)
}

type played struct {
	sess  *model.Session
	items []model.Item
}

func (a *API) loadPlayed(ctx context.Context, since time.Time) ([]played, error) {
	list, err := a.Store.SessionsSince(ctx, store.LocalUserID, since)
	if err != nil {
		return nil, err
	}
	var out []played
	for _, s := range list {
		if s.Hidden != model.Shown {
			continue
		}
		items, err := a.Store.Items(ctx, s.ID)
		if err != nil {
			return nil, err
		}
		out = append(out, played{s, items})
	}
	return out, nil
}

// loadWatched is loadPlayed without the titles that barely showed (an app
// that went on to another show by itself): they are not what you watch.
func (a *API) loadWatched(ctx context.Context, since time.Time) ([]played, error) {
	ps, err := a.loadPlayed(ctx, since)
	if err != nil {
		return nil, err
	}
	glimpses, err := a.Store.Glimpses(ctx, store.LocalUserID)
	if err != nil {
		return nil, err
	}
	for i := range ps {
		ps[i].items = slices.DeleteFunc(ps[i].items, func(it model.Item) bool { return glimpses[it.ID] })
	}
	return ps, nil
}

func (a *API) computeInsights(ctx context.Context, days int) (*Insights, error) {
	now := a.now()
	from := now.AddDate(0, 0, -days)
	ps, err := a.loadPlayed(ctx, from)
	if err != nil {
		return nil, err
	}
	subs, err := a.Store.Subscriptions(ctx, store.LocalUserID)
	if err != nil {
		return nil, err
	}
	region := ""
	if a.Ident != nil {
		region = a.Ident.Region
	}
	cur, err := a.Store.Setting(ctx, store.LocalUserID, "currency", currencyOf(region))
	if err != nil {
		return nil, err
	}
	shared, err := a.Store.SettingsWithPrefix(ctx, store.LocalUserID, "shared:")
	if err != nil {
		return nil, err
	}
	in := &Insights{Days: days, From: from, Services: []ServiceHours{}, Weeks: []Week{}, TopShows: []ShowHours{}, Currency: cur}
	if t, err := a.Store.FirstSession(ctx, store.LocalUserID); err == nil && t != nil {
		in.FirstSeen = t
	}
	var total, movies, episodes time.Duration
	svc := map[string]*ServiceHours{}
	weeks := map[time.Time]time.Duration{}
	shows := map[int]*ShowHours{}
	showDur := map[int]time.Duration{}
	// a title picked up over several sessions is one title: count each once
	seenTitle := map[string]bool{}
	for _, p := range ps {
		d := p.sess.Played
		total += d
		in.Sessions++
		info := ServiceOf(p.sess.App.ID, p.sess.App.Name)
		if notAService(p.sess.App.ID) {
			continue
		}
		if svc[info.Key] == nil {
			svc[info.Key] = &ServiceHours{ServiceInfo: info}
		}
		svc[info.Key].Hours += d.Hours()
		weeks[weekStart(p.sess.StartedAt)] += d
		if len(p.items) == 0 {
			continue
		}
		share := d / time.Duration(len(p.items))
		for _, it := range p.items {
			key := fmt.Sprintf("%s|%d|%s|%d|%d|%d", it.Kind, it.TMDB, it.Title, it.Year, it.Season, it.Episode)
			first := !seenTitle[key]
			seenTitle[key] = true
			if it.Kind == model.KindMovie {
				if first {
					in.Movies.N++
				}
				movies += share
			} else {
				if first {
					in.Episodes.N++
				}
				episodes += share
				if it.TMDB != 0 {
					sh := shows[it.TMDB]
					if sh == nil {
						sh = &ShowHours{TMDB: it.TMDB, Title: it.Title, Poster: it.Poster}
						shows[it.TMDB] = sh
					}
					if first {
						sh.Episodes++
					}
					showDur[it.TMDB] += share
					if sh.Poster == "" {
						sh.Poster = it.Poster
					}
				}
			}
			dels, err := a.deliveries(ctx, it.ID)
			if err != nil {
				return nil, err
			}
			if first && allSent(dels) {
				in.Sent++
			}
		}
	}
	in.Hours, in.Movies.Hours, in.Episodes.Hours = hours(total), hours(movies), hours(episodes)
	for key, s := range svc {
		s.Hours = float64(int(s.Hours*10+0.5)) / 10
		if sub, ok := subs[key]; ok {
			s.Price = priceOf(sub)
			if s.Hours > 0 {
				per := s.Price.Monthly * float64(days) / 30.4 / s.Hours
				per = float64(int(per*100+0.5)) / 100
				s.PerHour = &per
			}
		}
		s.Shared = s.Price == nil && shared[key] != ""
		in.Services = append(in.Services, *s)
	}
	// services you pay for but did not watch in the period still show: that is the point
	for key, sub := range subs {
		if svc[key] == nil {
			info, ok := knownInfo(key)
			if !ok {
				name, _ := a.Store.Setting(ctx, store.LocalUserID, "service:"+key, key)
				info = ServiceInfo{Key: key, Name: name}
			}
			in.Services = append(in.Services, ServiceHours{ServiceInfo: info, Price: priceOf(sub)})
		}
	}
	sort.Slice(in.Services, func(i, j int) bool { return in.Services[i].Hours > in.Services[j].Hours })
	for start, d := range weeks {
		in.Weeks = append(in.Weeks, Week{Start: start, Hours: hours(d)})
	}
	sort.Slice(in.Weeks, func(i, j int) bool { return in.Weeks[i].Start.Before(in.Weeks[j].Start) })
	for id, sh := range shows {
		sh.Hours = hours(showDur[id])
		in.TopShows = append(in.TopShows, *sh)
	}
	sort.Slice(in.TopShows, func(i, j int) bool { return in.TopShows[i].Hours > in.TopShows[j].Hours })
	if len(in.TopShows) > 6 {
		in.TopShows = in.TopShows[:6]
	}
	if days == 30 {
		apps, err := a.Store.LastUsed(ctx, store.LocalUserID)
		if err != nil {
			return nil, err
		}
		last := map[string]time.Time{} // by service: an app id per device
		for app, t := range apps {
			k := ServiceOf(app, "").Key
			if t.After(last[k]) {
				last[k] = t
			}
		}
		in.Review = review(in, last, now)
	}
	return in, nil
}

func allSent(dels []model.Delivery) bool {
	if len(dels) == 0 {
		return false
	}
	for _, d := range dels {
		if d.Status != model.Added && d.Status != model.Skipped {
			return false
		}
	}
	return true
}

// weekStart is the Monday 00:00 (local time) of t's week.
func weekStart(t time.Time) time.Time {
	t = t.Local()
	wd := (int(t.Weekday()) + 6) % 7
	y, m, d := t.Date()
	return time.Date(y, m, d-wd, 0, 0, 0, 0, time.Local)
}

// ServiceRow is one line of the Services screen.
type ServiceRow struct {
	ServiceInfo
	Hours   float64  `json:"hours"` // last 30 days
	Price   *Price   `json:"price,omitempty"`
	PerHour *float64 `json:"per_hour,omitempty"`
	Devices []string `json:"devices"` // where you watched it
	// Profile is whose profile on the service this history is ("Gordo").
	// Netflix reads it from MiSalaTV's Netflix connection (ProfileFrom
	// "netflix"); other services do not say, so you type it ("you").
	Profile     string `json:"profile,omitempty"`
	ProfileFrom string `json:"profile_from,omitempty"`
	Added       bool   `json:"added,omitempty"`    // you added it by hand: you can remove it
	Shared      bool   `json:"shared,omitempty"`   // someone else pays; yours at no cost
	Lifetime    bool   `json:"lifetime,omitempty"` // its plan bought once, for life
}

// Services is the Services screen: every service seen plus every one with a price.
type Services struct {
	Currency string       `json:"currency"`
	Services []ServiceRow `json:"services"`
}

func (a *API) services(w http.ResponseWriter, r *http.Request) {
	in, err := a.computeInsights(r.Context(), 30)
	if err != nil {
		a.fail(w, err)
		return
	}
	devs, err := a.Store.ServiceDevices(r.Context(), store.LocalUserID)
	if err != nil {
		a.fail(w, err)
		return
	}
	byKey := map[string][]string{}
	for appID, names := range devs {
		if notAService(appID) {
			continue
		}
		k := ServiceOf(appID, "").Key
		for _, n := range names {
			if !contains(byKey[k], n) {
				byKey[k] = append(byKey[k], n)
			}
		}
	}
	out := Services{Currency: in.Currency, Services: []ServiceRow{}}
	seen := map[string]bool{}
	for _, s := range in.Services {
		seen[s.Key] = true
		sort.Strings(byKey[s.Key])
		row := ServiceRow{ServiceInfo: s.ServiceInfo, Hours: s.Hours, Price: s.Price, PerHour: s.PerHour, Devices: byKey[s.Key]}
		if row.Devices == nil {
			row.Devices = []string{}
		}
		out.Services = append(out.Services, row)
	}
	// services seen before the last 30 days, with no time in them now
	for k, names := range byKey {
		if seen[k] {
			continue
		}
		info := ServiceOf(k, "")
		if info.Key != k {
			continue
		}
		out.Services = append(out.Services, ServiceRow{ServiceInfo: info, Devices: names})
	}
	// services you added yourself (one you pay for but MiSalaTV has not seen yet)
	added, err := a.Store.SettingsWithPrefix(r.Context(), store.LocalUserID, "service:")
	if err != nil {
		a.fail(w, err)
		return
	}
	have := map[string]int{}
	for i, x := range out.Services {
		have[x.Key] = i
	}
	for key, name := range added {
		if i, ok := have[key]; ok {
			out.Services[i].Added = true
			continue
		}
		info, ok := knownInfo(key)
		if !ok {
			info = ServiceInfo{Key: key, Name: name}
		}
		have[key] = len(out.Services)
		out.Services = append(out.Services, ServiceRow{ServiceInfo: info, Devices: []string{}, Added: true})
	}
	shared, err := a.Store.SettingsWithPrefix(r.Context(), store.LocalUserID, "shared:")
	if err != nil {
		a.fail(w, err)
		return
	}
	lifetime, err := a.Store.SettingsWithPrefix(r.Context(), store.LocalUserID, "lifetime:")
	if err != nil {
		a.fail(w, err)
		return
	}
	for _, yours := range []map[string]string{shared, lifetime} {
		for key := range yours { // yours but not watched yet
			if _, ok := have[key]; ok {
				continue
			}
			if info, ok := knownInfo(key); ok {
				have[key] = len(out.Services)
				out.Services = append(out.Services, ServiceRow{ServiceInfo: info, Devices: []string{}})
			}
		}
	}
	for i := range out.Services {
		out.Services[i].Shared = shared[out.Services[i].Key] != "" && out.Services[i].Price == nil
		out.Services[i].Lifetime = lifetime[out.Services[i].Key] != "" && out.Services[i].Price == nil
	}
	if err := a.fillProfiles(r.Context(), out.Services); err != nil {
		a.fail(w, err)
		return
	}
	writeJSON(w, out)
}

// fillProfiles adds each service's profile: the one you typed, else for
// Netflix the profile MiSalaTV's Netflix connection reads.
func (a *API) fillProfiles(ctx context.Context, rows []ServiceRow) error {
	for i := range rows {
		v, err := a.Store.Setting(ctx, store.LocalUserID, "profile:"+rows[i].Key, "")
		if err != nil {
			return err
		}
		if v != "" {
			rows[i].Profile, rows[i].ProfileFrom = v, "you"
			continue
		}
		if rows[i].Key == "netflix" && a.NetflixProfile != nil {
			pctx, cancel := context.WithTimeout(ctx, 8*time.Second)
			name, err := a.NetflixProfile(pctx)
			cancel()
			if err == nil && name != "" {
				rows[i].Profile, rows[i].ProfileFrom = name, "netflix"
			}
		}
	}
	return nil
}

func contains(xs []string, x string) bool {
	for _, y := range xs {
		if y == x {
			return true
		}
	}
	return false
}

// UpNext is the next episode of a show you are watching, or the last one
// when you left it unfinished.
type UpNext struct {
	TMDB         int         `json:"tmdb"`
	Title        string      `json:"title"`
	Poster       string      `json:"poster,omitempty"`
	Season       int         `json:"season"`
	Episode      int         `json:"episode"`
	EpisodeTitle string      `json:"episode_title,omitempty"`
	Service      ServiceInfo `json:"service"` // where you watched the last one
	// App is the app it played in (the Android package on a TV): the TV
	// app's button opens it there.
	App string `json:"app,omitempty"`
	// Link opens the show itself in its service's app, when the service's
	// ID for it is known (links.Finder).
	Link   string    `json:"link,omitempty"`
	LastAt time.Time `json:"last_at"`
	// Progress is how far (0-1) you got in an episode you left unfinished,
	// and Left what is left of it. Neither for one you have not started.
	Progress float64 `json:"progress,omitempty"`
	Left     int     `json:"left_min,omitempty"`
}

func (a *API) upNext(w http.ResponseWriter, r *http.Request) {
	out := []UpNext{}
	if a.Ident == nil {
		writeJSON(w, out)
		return
	}
	ps, err := a.loadWatched(r.Context(), a.now().AddDate(0, 0, -30))
	if err != nil {
		a.fail(w, err)
		return
	}
	// shows you hid, at the episode that was next then
	hidden, err := a.Store.SettingsWithPrefix(r.Context(), store.LocalUserID, upNextHidden)
	if err != nil {
		a.fail(w, err)
		return
	}
	devices, err := a.Store.Devices(r.Context(), store.LocalUserID)
	if err != nil {
		a.fail(w, err)
		return
	}
	// newest first: the first episode seen per show is the latest one
	type last struct {
		p  played
		it model.Item
	}
	var shows []last
	done := map[int]bool{}
	for _, p := range ps {
		for i := len(p.items) - 1; i >= 0; i-- {
			it := p.items[i]
			if it.Kind != model.KindEpisode || it.TMDB == 0 || done[it.TMDB] {
				continue
			}
			done[it.TMDB] = true
			shows = append(shows, last{p, it})
		}
	}
	// a few at a time: each may need to ask TMDB and others
	const most = 8
	for part := range slices.Chunk(shows, most) {
		rows, errs := make([]*UpNext, len(part)), make([]error, len(part))
		var wg sync.WaitGroup
		for i, x := range part {
			wg.Go(func() { rows[i], errs[i] = a.upNextOf(r.Context(), x.p, x.it, devices, hidden) })
		}
		wg.Wait()
		if err := errors.Join(errs...); err != nil {
			a.fail(w, err)
			return
		}
		for _, u := range rows {
			if u != nil && len(out) < most {
				out = append(out, *u)
			}
		}
		if len(out) >= most {
			break
		}
	}
	if a.Links != nil && len(out) > 0 {
		refs := make([]links.Ref, len(out))
		for i, u := range out {
			refs[i] = links.Ref{Kind: "show", TMDB: u.TMDB}
		}
		got := a.Links.Links(r.Context(), refs)
		for i, u := range out {
			out[i].Link = got[refs[i]][u.Service.Key]
		}
	}
	writeJSON(w, out)
}

// upNextOf is what to watch next of a show whose latest episode is it, played
// in p, or nil: the show is caught up, or you hid that episode.
func (a *API) upNextOf(ctx context.Context, p played, it model.Item, devices map[int64]store.Device, hidden map[string]string) (*UpNext, error) {
	far, half, err := a.unfinished(ctx, p, devices)
	if err != nil {
		return nil, err
	}
	hid := hidden[strconv.Itoa(it.TMDB)]
	if half { // that one before the next
		if hid == fmt.Sprintf("%d:%d", it.Season, it.Episode) {
			return nil, nil
		}
		return &UpNext{TMDB: it.TMDB, Title: it.Title, Poster: it.Poster, Season: it.Season,
			Episode: it.Episode, EpisodeTitle: it.EpisodeTitle, Service: ServiceOf(p.sess.App.ID, p.sess.App.Name),
			App: p.sess.App.ID, LastAt: p.sess.StartedAt, Progress: far,
			Left: max(1, int(math.Round(float64(it.RuntimeMinutes)*(1-far))))}, nil
	}
	// a session that is still open is not finished: what comes next is after it
	nx, err := a.Ident.Next(ctx, it)
	if err != nil || nx.Episode == 0 || !a.isOut(ctx, it, nx) {
		return nil, nil // caught up: it is back when the next one is out
	}
	if hid == fmt.Sprintf("%d:%d", nx.Season, nx.Episode) {
		return nil, nil // hidden at this episode: back once you watch another
	}
	seen, err := a.Store.WatchedEpisodes(ctx, store.LocalUserID, it.TMDB)
	if err != nil {
		return nil, err
	}
	if seen[[2]int{nx.Season, nx.Episode}] {
		return nil, nil
	}
	poster := nx.Poster
	if poster == "" {
		poster = it.Poster
	}
	return &UpNext{TMDB: it.TMDB, Title: it.Title, Poster: poster, Season: nx.Season,
		Episode: nx.Episode, EpisodeTitle: nx.EpisodeTitle, Service: ServiceOf(p.sess.App.ID, p.sess.App.Name),
		App: p.sess.App.ID, LastAt: p.sess.StartedAt}, nil
}

// isOut: next, the episode after watched, can be watched by now. TMDB lists
// episodes before they are out, first without a date (Murder: Suspect No.1
// S2E4, 2026-12-30). No date only says so when it knows the date of the one
// you watched: some shows have none at all.
func (a *API) isOut(ctx context.Context, watched, next model.Item) bool {
	find := func(it model.Item) (ep identify.Episode, listed bool) {
		eps, err := a.Ident.Catalog.Season(ctx, it.TMDB, it.Season)
		if err != nil {
			return ep, false
		}
		for _, e := range eps {
			if e.Number == it.Episode {
				return e, true
			}
		}
		return ep, false
	}
	ep, listed := find(next)
	if !listed { // another source knows it
		return true
	}
	if ep.AirDate == "" {
		was, _ := find(watched)
		return was.AirDate == ""
	}
	if ep.AirDate > a.now().Format("2006-01-02") {
		return false
	}
	// A planned episode can be dropped and stay on TMDB with its old date
	// (Everybody Hates S1E6, 2026-12-01). A week later, with no picture there
	// and unknown to a source that has the one you watched, it did not come
	// out. It is back as soon as either learns of it.
	old := ep.AirDate < a.now().AddDate(0, 0, -7).Format("2006-01-02")
	return !old || ep.Still != "" || !a.Ident.OnlyOnTMDB(ctx, watched, next)
}

const upNextHidden = "upnext:hidden:"

// hideUpNext takes a show out of Up next until you watch another of its
// episodes (its next one changes).
func (a *API) hideUpNext(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(r.PathValue("tmdb"))
	var b struct {
		Season  int `json:"season"`
		Episode int `json:"episode"`
	}
	if err != nil || id <= 0 || json.NewDecoder(r.Body).Decode(&b) != nil || b.Episode <= 0 || b.Season < 0 {
		http.Error(w, "bad show or episode", http.StatusBadRequest)
		return
	}
	if err := a.Store.SetSetting(r.Context(), store.LocalUserID, upNextHidden+strconv.Itoa(id), fmt.Sprintf("%d:%d", b.Season, b.Episode)); err != nil {
		a.fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// currencyOf is a country's currency, for prices before you pick one;
// USD where it is not known.
func currencyOf(region string) string {
	switch region {
	case "MX":
		return "MXN"
	case "CA":
		return "CAD"
	case "GB":
		return "GBP"
	case "BR":
		return "BRL"
	case "AR":
		return "ARS"
	case "CO":
		return "COP"
	case "CL":
		return "CLP"
	case "PE":
		return "PEN"
	case "AU":
		return "AUD"
	case "IN":
		return "INR"
	case "JP":
		return "JPY"
	case "CH":
		return "CHF"
	case "SE":
		return "SEK"
	case "NO":
		return "NOK"
	case "DK":
		return "DKK"
	case "PL":
		return "PLN"
	case "DE", "FR", "ES", "IT", "NL", "BE", "AT", "PT", "IE", "FI", "GR", "LU", "SK", "SI", "EE", "LV", "LT", "CY", "MT", "HR":
		return "EUR"
	}
	return "USD"
}
