package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/identify"
	"github.com/ALi3naTEd0/misalatv/internal/model"
	"github.com/ALi3naTEd0/misalatv/internal/store"
)

type offerCatalog struct {
	fakeCatalog
	at   map[string]map[string]identify.Where
	down bool
}

func (c *offerCatalog) Availability(_ context.Context, k identify.Kind, id int) (map[string]identify.Where, error) {
	if c.down {
		return nil, errors.New("no network")
	}
	return c.at[fmt.Sprintf("%s:%d", k, id)], nil
}

func streams(names ...string) identify.Where {
	var w identify.Where
	for i, n := range names {
		w.Offers = append(w.Offers, identify.Offer{Provider: 900 + i, Name: n, How: "stream"})
	}
	return w
}

func queueRig(t *testing.T) (*API, *store.Store, *offerCatalog, *time.Time) {
	t.Helper()
	ctx := context.Background()
	st, err := store.Open(ctx, filepath.Join(t.TempDir(), "c.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	now := time.Date(2026, 12, 28, 20, 0, 0, 0, time.UTC)
	st.SetSubscription(ctx, store.LocalUserID, "netflix", &store.Subscription{PriceCents: 100, Currency: "MXN", Period: "month"}, now)
	st.SetSetting(ctx, store.LocalUserID, SettingVPN, "1")
	cat := &offerCatalog{at: map[string]map[string]identify.Where{}}
	return &API{Store: st, Ident: &identify.Identifier{Catalog: cat, Region: "MX"}, Now: func() time.Time { return now }}, st, cat, &now
}

func getQueue(t *testing.T, a *API) []QueueItem {
	t.Helper()
	var out []QueueItem
	rec := do(a, "GET", "/api/v1/queue", "")
	if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &out) != nil {
		t.Fatalf("queue: %d %s", rec.Code, rec.Body)
	}
	return out
}

func queueUp(t *testing.T, a *API, body string) {
	t.Helper()
	if rec := do(a, "POST", "/api/v1/queue", body); rec.Code != 200 {
		t.Fatalf("add %s: %d %s", body, rec.Code, rec.Body)
	}
}

// The place you chose is kept; when the title leaves it, the queue says so
// and where it is now; when it reaches your country, that no VPN is needed.
func TestQueueKeepsThePlaceAndSaysWhenItMoves(t *testing.T) {
	a, _, cat, _ := queueRig(t)
	cat.at["movie:20"] = map[string]identify.Where{"JP": streams("Netflix"), "GB": streams("Netflix")}
	queueUp(t, a, `{"kind":"movie","tmdb":20,"service":"Netflix","country":"JP","how":"stream"}`)
	q := getQueue(t, a)
	if len(q) != 1 || q[0].Place == nil || q[0].Place.Country != "JP" || !q[0].Place.VPN || q[0].Gone || q[0].Instead != nil {
		t.Fatalf("%+v", q)
	}
	cat.at["movie:20"] = map[string]identify.Where{"GB": streams("Netflix")}
	if q = getQueue(t, a); !q[0].Gone || q[0].Instead == nil || q[0].Instead.Country != "GB" || q[0].Place.Country != "JP" {
		t.Errorf("left Japan: %+v", q[0])
	}
	cat.at["movie:20"] = map[string]identify.Where{"JP": streams("Netflix"), "MX": streams("Netflix Standard with Ads")}
	if q = getQueue(t, a); q[0].Gone || q[0].Instead == nil || q[0].Instead.Country != "MX" || q[0].Instead.VPN {
		t.Errorf("reached Mexico: %+v", q[0])
	}
	cat.at["movie:20"] = map[string]identify.Where{}
	if q = getQueue(t, a); !q[0].Gone || q[0].Instead != nil {
		t.Errorf("nowhere: %+v", q[0])
	}
	cat.down = true // not looked up is not gone
	if q = getQueue(t, a); q[0].Gone || !q[0].Unknown || q[0].Place.Country != "JP" {
		t.Errorf("no answer: %+v", q[0])
	}
}

func TestQueuePicksThePlace(t *testing.T) {
	a, st, cat, _ := queueRig(t)
	cat.at["movie:1"] = map[string]identify.Where{"US": streams("Netflix"), "MX": streams("Netflix")}
	cat.at["movie:2"] = map[string]identify.Where{"AR": streams("Netflix"), "US": streams("Netflix", "Hulu")}
	cat.at["movie:3"] = map[string]identify.Where{"MX": {Offers: []identify.Offer{{Provider: 300, Name: "Pluto TV", How: "ads"}}}, "US": streams("Netflix")}
	cat.at["movie:4"] = map[string]identify.Where{"MX": streams("Hulu")}
	a.InPlex = func(context.Context) map[string]bool { return map[string]bool{"movie:5": true} }
	for i := 1; i <= 5; i++ {
		queueUp(t, a, fmt.Sprintf(`{"kind":"movie","tmdb":%d}`, i))
	}
	got := func() (s string) {
		for _, x := range getQueue(t, a) {
			if x.Place == nil {
				s += fmt.Sprintf("%d:- ", x.TMDB)
			} else {
				s += fmt.Sprintf("%d:%s/%s ", x.TMDB, x.Place.Service, x.Place.Country)
			}
		}
		return s
	}
	if g := got(); g != "1:Netflix/MX 2:Netflix/US 3:Pluto TV/MX 4:- 5:Plex/ " {
		t.Errorf("places %q", g)
	}
	st.SetSetting(context.Background(), store.LocalUserID, SettingVPN, "0")
	cat.at["movie:6"] = cat.at["movie:2"]
	queueUp(t, a, `{"kind":"movie","tmdb":6}`)
	if q := getQueue(t, a); q[5].Place != nil {
		t.Errorf("no VPN, still abroad: %+v", q[5].Place)
	}
	if rec := do(a, "POST", "/api/v1/queue", `{"kind":"movie","tmdb":7,"service":"Netflix","how":"stream"}`); rec.Code != 400 {
		t.Errorf("a service with no country: %d", rec.Code)
	}
}

// Your order holds; a show leaves once an episode is watched, a film only
// once it is finished; queued again, it is a new turn.
func TestQueueOrderAndLeaving(t *testing.T) {
	a, st, _, now := queueRig(t)
	ctx := context.Background()
	for i := 1; i <= 3; i++ {
		queueUp(t, a, fmt.Sprintf(`{"kind":"movie","tmdb":%d}`, i))
	}
	queueUp(t, a, `{"kind":"show","tmdb":9}`)
	ids := func() (s string) {
		for _, x := range getQueue(t, a) {
			s += fmt.Sprint(x.TMDB)
		}
		return s
	}
	if rec := do(a, "PUT", "/api/v1/queue/order", `[{"kind":"show","tmdb":9},{"kind":"movie","tmdb":3}]`); rec.Code != 204 {
		t.Fatal(rec.Code, rec.Body)
	}
	if g := ids(); g != "9312" {
		t.Fatalf("order %s", g)
	}
	queueUp(t, a, `{"kind":"movie","tmdb":3,"service":"Netflix","country":"JP","how":"stream"}`)
	if g := ids(); g != "9312" {
		t.Errorf("a new place moved it: %s", g)
	}
	dev, _ := st.EnsureDevice(ctx, store.LocalUserID, "androidtv", "Box", "")
	watch := func(it model.Item, played time.Duration) {
		t.Helper()
		*now = now.Add(4 * time.Hour)
		s, err := st.StartSession(ctx, dev, model.App{ID: "com.netflix.ninja", Name: "Netflix"}, "", *now)
		if err != nil {
			t.Fatal(err)
		}
		st.Touch(ctx, s.ID, now.Add(played), played, true)
		st.SetPosition(ctx, s.ID, played)
		it.RuntimeMinutes = 100
		if err := st.Identify(ctx, s.ID, []model.Item{it}, nil, *now); err != nil {
			t.Fatal(err)
		}
		st.CloseSession(ctx, s.ID, time.Minute, 0)
	}
	film := func(n int) model.Item {
		return model.Item{Identity: model.Identity{Kind: model.KindMovie, TMDB: n, Title: "F"}}
	}
	watch(film(1), 40*time.Minute) // left halfway
	watch(film(2), 95*time.Minute)
	watch(model.Item{Identity: model.Identity{Kind: model.KindEpisode, TMDB: 9, Title: "S", Season: 1, Episode: 1}}, 50*time.Minute)
	if g := ids(); g != "31" {
		t.Errorf("after watching: %s", g)
	}
	*now = now.Add(24 * time.Hour)
	queueUp(t, a, `{"kind":"movie","tmdb":2}`)
	if g := ids(); g != "312" {
		t.Errorf("queued again: %s", g)
	}
	if rec := do(a, "DELETE", "/api/v1/queue/movie/3", ""); rec.Code != 204 {
		t.Fatal(rec.Code)
	}
	if g := ids(); g != "12" {
		t.Errorf("taken out: %s", g)
	}
}
