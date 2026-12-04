package api

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/identify"
	"github.com/ALi3naTEd0/misalatv/internal/model"
	"github.com/ALi3naTEd0/misalatv/internal/store"
)

// recCatalog suggests titles and says where they stream.
type recCatalog struct {
	fakeCatalog
	recs  map[string][]identify.Title // "movie:1" → suggestions
	where map[string]map[string][]int // "movie:1" → region → provider ids
	calls int
}

func (c *recCatalog) Recommendations(_ context.Context, k identify.Kind, id int) ([]identify.Title, error) {
	c.calls++
	return c.recs[fmt.Sprintf("%s:%d", k, id)], nil
}

func (c *recCatalog) Providers(_ context.Context, k identify.Kind, id int) (map[string][]int, error) {
	return c.where[fmt.Sprintf("%s:%d", k, id)], nil
}

func TestForYou(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(ctx, filepath.Join(t.TempDir(), "c.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	now := time.Now()
	dev, _ := st.EnsureDevice(ctx, store.LocalUserID, "androidtv", "Box", "")
	watch := func(tmdb int, title string, played time.Duration, daysAgo int) {
		at := now.AddDate(0, 0, -daysAgo)
		s, _ := st.StartSession(ctx, dev, model.App{ID: "com.netflix.ninja", Name: "Netflix"}, "", at)
		st.Touch(ctx, s.ID, at.Add(played), played, true)
		st.CloseSession(ctx, s.ID, time.Minute, 0)
		it := model.Item{Identity: model.Identity{Kind: model.KindMovie, TMDB: tmdb, Title: title}, RuntimeMinutes: 100}
		if err := st.Identify(ctx, s.ID, []model.Item{it}, nil, now); err != nil {
			t.Fatal(err)
		}
	}
	watch(1, "Liked", 95*time.Minute, 3)    // finished
	watch(2, "Dropped", 15*time.Minute, 10) // given up early
	watch(3, "Seen", 100*time.Minute, 30)
	st.SetSubscription(ctx, store.LocalUserID, "netflix", &store.Subscription{PriceCents: 100, Currency: "MXN", Period: "month"}, now)

	x := identify.Title{Kind: identify.Movie, TMDB: 10, Title: "Like Liked"}
	w := identify.Title{Kind: identify.Movie, TMDB: 11, Title: "Like Both"}
	y := identify.Title{Kind: identify.Movie, TMDB: 12, Title: "On Prime"}
	seen := identify.Title{Kind: identify.Movie, TMDB: 3, Title: "Seen"}
	cat := &recCatalog{
		recs: map[string][]identify.Title{"movie:1": {x, w, y, seen}, "movie:2": {w}},
		where: map[string]map[string][]int{
			"movie:10": {"MX": {8}}, "movie:11": {"MX": {8}}, "movie:12": {"MX": {119}}, "movie:3": {"MX": {8}},
		},
	}
	a := &API{Store: st, Ident: &identify.Identifier{Catalog: cat, Region: "MX"}, Now: func() time.Time { return now }}

	get := func() []ForYou {
		rec := do(a, "GET", "/api/v1/foryou", "")
		var out []ForYou
		json.Unmarshal(rec.Body.Bytes(), &out)
		return out
	}
	got := get()
	if len(got) != 2 || got[0].TMDB != 10 || got[1].TMDB != 11 || got[0].Because != "Liked" ||
		len(got[0].Services) != 1 || got[0].Services[0].Key != "netflix" {
		t.Fatalf("%+v", got)
	}
	// cached: TMDB is not asked again
	calls := cat.calls
	get()
	if cat.calls != calls {
		t.Fatal("asked TMDB again within the cache time")
	}
	// not interested
	if rec := do(a, "POST", "/api/v1/foryou/movie/10/hide", ""); rec.Code != 204 {
		t.Fatalf("hide: %d %s", rec.Code, rec.Body)
	}
	if got := get(); len(got) != 1 || got[0].TMDB != 11 {
		t.Fatalf("after hiding: %+v", got)
	}
	rec := do(a, "GET", "/api/v1/foryou?fresh=1", "")
	var out []ForYou
	json.Unmarshal(rec.Body.Bytes(), &out)
	if len(out) != 1 || out[0].TMDB != 11 {
		t.Fatalf("hidden came back: %+v", out)
	}
}

// schedCatalog says when episodes air.
type schedCatalog struct {
	fakeCatalog
	air map[int][2]*identify.Airing // show → last, next
}

func (c *schedCatalog) Airing(_ context.Context, show int) (*identify.Airing, *identify.Airing, error) {
	a := c.air[show]
	return a[0], a[1], nil
}

func TestNews(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(ctx, filepath.Join(t.TempDir(), "c.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	now := time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)
	dev, _ := st.EnsureDevice(ctx, store.LocalUserID, "androidtv", "Box", "")
	watch := func(show, season, ep int, daysAgo int) {
		at := now.AddDate(0, 0, -daysAgo)
		s, _ := st.StartSession(ctx, dev, model.App{ID: "com.wbd.stream", Name: "HBO Max"}, "", at)
		st.Touch(ctx, s.ID, at.Add(40*time.Minute), 40*time.Minute, true)
		st.CloseSession(ctx, s.ID, time.Minute, 0)
		it := model.Item{Identity: model.Identity{Kind: model.KindEpisode, TMDB: show, Title: fmt.Sprint("Show ", show), Season: season, Episode: ep}}
		st.Identify(ctx, s.ID, []model.Item{it}, nil, now)
	}
	day := func(d int) time.Time { return time.Date(2026, 12, 3+d, 0, 0, 0, 0, time.UTC) }
	watch(1, 2, 4, 6)  // caught up on show 1; E5 came out yesterday
	watch(2, 1, 2, 6)  // behind on show 2: E8 is out, not news
	watch(3, 1, 8, 20) // show 3's season 2 starts in 10 days
	watch(4, 3, 9, 3)  // seen show 4's latest
	cat := &schedCatalog{air: map[int][2]*identify.Airing{
		1: {{Season: 2, Episode: 5, Name: "Five", AirDate: day(-1)}, {Season: 2, Episode: 6, AirDate: day(6)}},
		2: {{Season: 1, Episode: 8, AirDate: day(-2)}, nil},
		3: {{Season: 1, Episode: 8, AirDate: day(-30)}, {Season: 2, Episode: 1, Name: "Back", AirDate: day(10)}},
		4: {{Season: 3, Episode: 9, AirDate: day(-4)}, nil},
	}}
	a := &API{Store: st, Ident: &identify.Identifier{Catalog: cat}, Now: func() time.Time { return now }}
	rec := do(a, "GET", "/api/v1/news", "")
	var out []News
	json.Unmarshal(rec.Body.Bytes(), &out)
	if len(out) != 2 || out[0].TMDB != 1 || out[0].Episode != 5 || out[0].Upcoming || out[0].Service.Key != "hbomax" ||
		out[1].TMDB != 3 || !out[1].Upcoming || out[1].Season != 2 || out[1].AirDate != "2026-12-13" {
		t.Fatalf("%+v", out)
	}
}

func TestRecap(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(ctx, filepath.Join(t.TempDir(), "c.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	dev, _ := st.EnsureDevice(ctx, store.LocalUserID, "androidtv", "Box", "")
	at := func(m time.Month, d, h int) time.Time { return time.Date(2026, m, d, h, 0, 0, 0, time.Local) }
	watch := func(start time.Time, played time.Duration, it model.Item) {
		s, _ := st.StartSession(ctx, dev, model.App{ID: "com.wbd.stream", Name: "HBO Max"}, "", start)
		st.Touch(ctx, s.ID, start.Add(played), played, true)
		st.CloseSession(ctx, s.ID, time.Minute, 0)
		st.Identify(ctx, s.ID, []model.Item{it}, nil, start)
	}
	ep := func(n int) model.Item {
		return model.Item{Identity: model.Identity{Kind: model.KindEpisode, TMDB: 7, Title: "Show", Season: 1, Episode: n}}
	}
	film := model.Item{Identity: model.Identity{Kind: model.KindMovie, TMDB: 9, Title: "Film", Year: 2020}}
	watch(at(3, 1, 22), time.Hour, ep(1))
	watch(at(3, 2, 1), time.Hour, ep(2)) // 1 am: still the night of March 1
	watch(at(3, 2, 21), 2*time.Hour, film)
	watch(at(3, 3, 22), time.Hour, ep(3))
	watch(at(3, 3, 23), time.Hour, ep(3)) // the same episode again counts once
	watch(at(6, 10, 22), time.Hour, ep(4))
	watch(time.Date(2025, 12, 30, 22, 0, 0, 0, time.Local), time.Hour, ep(5)) // last year

	a := &API{Store: st, Now: func() time.Time { return at(12, 3, 12) }}
	rec := do(a, "GET", "/api/v1/recap?year=2026", "")
	var rc Recap
	json.Unmarshal(rec.Body.Bytes(), &rc)
	if rc.Hours != 7 || rc.Episodes.N != 4 || rc.Movies.N != 1 || rc.Shows != 1 || rc.Days != 4 || rc.Streak != 3 {
		t.Fatalf("%+v", rc)
	}
	if rc.BusiestDay == nil || rc.BusiestDay.Date != "2026-03-01" && rc.BusiestDay.Date != "2026-03-02" && rc.BusiestDay.Date != "2026-03-03" ||
		rc.BusiestDay.Hours != 2 || rc.Month == nil || rc.Month.Month != 3 || rc.Month.Hours != 6 ||
		len(rc.TopShows) != 1 || rc.TopShows[0].Episodes != 4 || len(rc.TopMovies) != 1 || rc.PeakHour == nil || *rc.PeakHour != 22 {
		t.Fatalf("%+v %+v %+v", rc, rc.BusiestDay, rc.Month)
	}
}

func TestMergeSeeds(t *testing.T) {
	now := time.Date(2026, 12, 3, 0, 0, 0, 0, time.UTC)
	own := []seed{{kind: identify.Movie, tmdb: 1, title: "Mine", weight: 1}}
	seen := map[string]bool{}
	imported := []store.Watched{
		{Source: "letterboxd", Kind: "movie", TMDB: 2, Title: "Imported", WatchedAt: now.AddDate(0, -1, 0)},
		{Source: "tvtime", Kind: "show", TMDB: 3, Season: 1, Episode: 1, Title: "Show"},
		{Source: "tvtime", Kind: "show", TMDB: 3, Season: 1, Episode: 2, Title: "Show"},
	}
	rated := map[string]RatingView{
		"movie:1": {Rating: 2, Source: ""}, // watched here, disliked
		"movie:4": {Rating: 10, Source: "trakt", Title: "Rated only"},
		"movie:5": {Rating: 9, Source: "trakt"}, // no title: cannot say "because"
	}
	out := mergeSeeds(own, imported, rated, seen, now)
	w := map[int]float64{}
	for _, s := range out {
		w[s.tmdb] = s.weight
	}
	if w[1] >= 0 {
		t.Errorf("a low rating pulls a title you finished down: %v", w[1])
	}
	if w[2] <= 0.5 || w[2] >= 0.7 {
		t.Errorf("an imported film a month old: %v", w[2])
	}
	if w[3] <= 0 || w[3] >= 0.4 {
		t.Errorf("a show seen a year ago (no date): %v", w[3])
	}
	if w[4] != 0.4 {
		t.Errorf("a title only rated 10: %v", w[4])
	}
	if _, ok := w[5]; ok {
		t.Error("a rating without a title is no reason to give")
	}
	for _, k := range []string{"movie:2", "show:3", "movie:4"} {
		if !seen[k] {
			t.Errorf("%s should count as seen", k)
		}
	}
}
