package api

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/identify"
	"github.com/ALi3naTEd0/misalatv/internal/sink"
	"github.com/ALi3naTEd0/misalatv/internal/store"
)

type fakeList struct {
	name string
	list []sink.Wanted
}

func (f fakeList) Name() string                                     { return f.name }
func (f fakeList) Watchlist(context.Context) ([]sink.Wanted, error) { return f.list, nil }

type findCatalog struct{ *recCatalog }

func (findCatalog) Find(_ context.Context, id, _ string) ([]identify.Title, error) {
	if id == "tt22" {
		return []identify.Title{{Kind: identify.Movie, TMDB: 22}}, nil
	}
	return nil, nil
}

// Your list joins MiSalaTV's own with Trakt's and Plex's, drops what you
// watched, says where you can watch it, and puts what just arrived first.
func TestWatchlist(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(ctx, filepath.Join(t.TempDir(), "c.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	now := time.Date(2026, 12, 3, 20, 0, 0, 0, time.UTC)
	st.SetSubscription(ctx, store.LocalUserID, "netflix", &store.Subscription{PriceCents: 100, Currency: "MXN", Period: "month"}, now)
	cat := &recCatalog{where: map[string]map[string][]int{"movie:20": {"MX": {8}}}}
	a := &API{Store: st, Ident: &identify.Identifier{Catalog: findCatalog{cat}, Region: "MX"}, Now: func() time.Time { return now }}
	a.Seen = func(context.Context) map[string]bool { return map[string]bool{"movie:3": true} }
	a.Lists = func() []sink.Lister {
		return []sink.Lister{
			fakeList{"trakt", []sink.Wanted{{Kind: "movie", TMDB: 21}, {Kind: "movie", TMDB: 20}, {Kind: "movie", TMDB: 3}}},
			fakeList{"plex", []sink.Wanted{{Kind: "movie", IMDb: "tt22"}}},
		}
	}
	if rec := do(a, "POST", "/api/v1/watchlist", `{"kind":"movie","tmdb":20}`); rec.Code != 204 {
		t.Fatalf("add: %d %s", rec.Code, rec.Body)
	}
	get := func(q string) []ListItem {
		var out []ListItem
		json.Unmarshal(do(a, "GET", "/api/v1/watchlist"+q, "").Body.Bytes(), &out)
		return out
	}
	got := get("")
	if len(got) != 3 || got[0].TMDB != 20 || len(got[0].From) != 2 || len(got[0].Services) != 1 || got[0].Arrived != nil {
		t.Fatalf("first look: %+v", got)
	}
	if got[2].TMDB != 22 || got[2].From[0] != "plex" {
		t.Fatalf("by IMDb id: %+v", got[2])
	}
	// a day later 21 reaches Netflix: news, first
	now = now.Add(24 * time.Hour)
	cat.where["movie:21"] = map[string][]int{"MX": {8}}
	got = get("?fresh=1")
	if got[0].TMDB != 21 || got[0].Arrived == nil || got[0].NewOn != "Netflix" {
		t.Fatalf("arrival: %+v", got)
	}
	if rec := do(a, "DELETE", "/api/v1/watchlist/movie/20", ""); rec.Code != 204 {
		t.Fatalf("remove: %d", rec.Code)
	}
	for _, it := range get("") {
		if it.TMDB == 20 && (len(it.From) != 1 || it.From[0] != "trakt") {
			t.Fatalf("still yours in MiSalaTV: %+v", it)
		}
	}
}

// A service someone shares with you counts as yours, with no price.
func TestSharedServiceIsYours(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(ctx, filepath.Join(t.TempDir(), "c.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	now := time.Date(2026, 12, 3, 20, 0, 0, 0, time.UTC)
	a := &API{Store: st, Now: func() time.Time { return now }}
	st.SetSubscription(ctx, store.LocalUserID, "prime", &store.Subscription{PriceCents: 12900, Currency: "MXN", Period: "month"}, now)
	if rec := do(a, "PUT", "/api/v1/services/prime", `{"price":0,"shared":true}`); rec.Code != 200 {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	var out Services
	json.Unmarshal(do(a, "GET", "/api/v1/services", "").Body.Bytes(), &out)
	found := false
	for _, s := range out.Services {
		if s.Key == "prime" {
			found = s.Shared && s.Price == nil
		}
	}
	if !found {
		t.Fatalf("not shared: %+v", out.Services)
	}
	have, _ := a.yourServices(ctx)
	if len(have) != 1 || have[0].info.Key != "prime" {
		t.Fatalf("yours: %+v", have)
	}
	// you pay for it after all
	do(a, "PUT", "/api/v1/services/prime", `{"price":129,"currency":"MXN"}`)
	if v, _ := st.Setting(ctx, store.LocalUserID, "shared:prime", ""); v != "" {
		t.Fatal("still shared")
	}
}

// A title only on Netflix in other countries is yours with a VPN (the US
// first); one on a Plex server you play from is yours too. Both come before
// what you cannot watch.
func TestListPlexAndVPN(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(ctx, filepath.Join(t.TempDir(), "c.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	now := time.Date(2026, 12, 6, 20, 0, 0, 0, time.UTC)
	st.SetSubscription(ctx, store.LocalUserID, "netflix", &store.Subscription{PriceCents: 100, Currency: "MXN", Period: "month"}, now)
	cat := &recCatalog{where: map[string]map[string][]int{"movie:31": {"MX": {9}, "GB": {8}, "US": {8}, "BR": {8}}}}
	a := &API{Store: st, Ident: &identify.Identifier{Catalog: findCatalog{cat}, Region: "MX"}, Now: func() time.Time { return now }}
	st.SetSetting(ctx, store.LocalUserID, SettingVPN, "1")
	a.InPlex = func(context.Context) map[string]bool { return map[string]bool{"movie:32": true} }
	a.Lists = func() []sink.Lister {
		return []sink.Lister{fakeList{"trakt", []sink.Wanted{{Kind: "movie", TMDB: 30}, {Kind: "movie", TMDB: 31}, {Kind: "movie", TMDB: 32}}}}
	}
	var got []ListItem
	json.Unmarshal(do(a, "GET", "/api/v1/watchlist", "").Body.Bytes(), &got)
	if len(got) != 3 || got[2].TMDB != 30 || got[2].Plex || len(got[2].VPN) != 0 {
		t.Fatalf("order: %+v", got)
	}
	for _, it := range got {
		switch it.TMDB {
		case 31:
			if len(it.Services) != 0 || len(it.VPN) != 1 || it.VPN[0].Key != "netflix" || fmt.Sprint(it.VPN[0].Countries) != "[US BR GB]" {
				t.Fatalf("with a VPN: %+v", it)
			}
		case 32:
			if !it.Plex {
				t.Fatalf("on Plex: %+v", it)
			}
		}
	}
	// without a VPN, other countries are not yours
	st.SetSetting(ctx, store.LocalUserID, SettingVPN, "")
	got = nil
	json.Unmarshal(do(a, "GET", "/api/v1/watchlist", "").Body.Bytes(), &got)
	if len(got) != 3 || got[0].TMDB != 32 || got[1].TMDB != 30 || got[2].TMDB != 31 || len(got[2].VPN) != 0 {
		t.Fatalf("no VPN: %+v", got)
	}
}
