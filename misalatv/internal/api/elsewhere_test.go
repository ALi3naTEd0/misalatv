package api

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/identify"
	"github.com/ALi3naTEd0/misalatv/internal/model"
	"github.com/ALi3naTEd0/misalatv/internal/sink"
	"github.com/ALi3naTEd0/misalatv/internal/store"
)

type datedCatalog struct {
	schedCatalog
	seasons map[[2]int][]string // {show, season} → air dates
}

func (c *datedCatalog) Season(_ context.Context, show, season int) (out []identify.Episode, _ error) {
	for i, d := range c.seasons[[2]int{show, season}] {
		out = append(out, identify.Episode{Number: i + 1, AirDate: d})
	}
	return out, nil
}

func (c *datedCatalog) Get(_ context.Context, k identify.Kind, id int) (identify.Title, error) {
	return identify.Title{Kind: k, TMDB: id, Poster: "/p.jpg"}, nil
}

func eps(season, n int) map[[2]int]bool {
	m := map[[2]int]bool{}
	for e := 1; e <= n; e++ {
		m[[2]int{season, e}] = true
	}
	return m
}

func TestNewsElsewhere(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(ctx, filepath.Join(t.TempDir(), "c.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	now := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	d := func(s string) time.Time { x, _ := time.Parse("2006-01-02", s); return x }
	four := []string{"2025-07-11", "2025-07-11", "2025-07-11", "2025-07-11"}
	three := []string{"2026-12-28", "2026-12-28", "2026-12-28"}
	cat := &datedCatalog{seasons: map[[2]int][]string{}}
	cat.air = map[int][2]*identify.Airing{}
	for show := 1; show <= 9; show++ { // each: season 2 out today, all of it
		cat.air[show] = [2]*identify.Airing{{Season: 2, Episode: 3, AirDate: d("2026-12-28")}, nil}
		cat.seasons[[2]int{show, 1}], cat.seasons[[2]int{show, 2}] = four, three
	}
	cat.air[7] = [2]*identify.Airing{{Season: 1, Episode: 4, AirDate: d("2025-07-11")}, {Season: 2, Episode: 1, AirDate: d("2027-01-20")}}
	cat.air[8] = [2]*identify.Airing{{Season: 1, Episode: 4, AirDate: d("2025-07-11")}, nil}
	last := d("2025-08-01")
	shows := []sink.WatchedShow{
		{TMDB: 1, Title: "Finished", LastAt: last, Seen: eps(1, 4)},
		{TMDB: 2, Title: "Completed, no list", LastAt: last, Seen: map[[2]int]bool{}, Completed: true},
		{TMDB: 3, Title: "Left midway", LastAt: last, Seen: eps(1, 2)},
		{TMDB: 4, Title: "Dropped", LastAt: last, Seen: eps(1, 4), Dropped: true},
		{TMDB: 5, Title: "Already seen", LastAt: now, Seen: eps(2, 3)},
		{TMDB: 6, Title: "Completed today", LastAt: now, Seen: map[[2]int]bool{}, Completed: true},
		{TMDB: 7, Title: "Coming", LastAt: last, Seen: eps(1, 4)},
		{TMDB: 8, Title: "Nothing new", LastAt: last, Seen: eps(1, 4)},
		{TMDB: 9, Title: "Again here", LastAt: last, Seen: eps(2, 3)},
	}
	// season 1 of show 9 seen again here: season 2 was seen before MiSalaTV
	dev, _ := st.EnsureDevice(ctx, store.LocalUserID, "androidtv", "Box", "")
	at := now.AddDate(0, 0, -5)
	s, _ := st.StartSession(ctx, dev, model.App{ID: "com.wbd.stream", Name: "HBO Max"}, "", at)
	st.Touch(ctx, s.ID, at.Add(40*time.Minute), 40*time.Minute, true)
	st.CloseSession(ctx, s.ID, time.Minute, 0)
	st.Identify(ctx, s.ID, []model.Item{{Identity: model.Identity{Kind: model.KindEpisode, TMDB: 9, Title: "Again here", Season: 1, Episode: 4}}}, nil, now)

	a := &API{Store: st, Ident: &identify.Identifier{Catalog: cat}, Now: func() time.Time { return now },
		WatchedShows: func(context.Context) ([]sink.WatchedShow, error) { return shows, nil }}
	if rec := do(a, "GET", "/api/v1/news?for=notice", ""); rec.Code != 503 {
		t.Fatalf("a notice before the shows were read: %d %s", rec.Code, rec.Body)
	}
	var out []News
	for i := 0; ; i++ {
		rec := do(a, "GET", "/api/v1/news?for=notice", "")
		if rec.Code == 200 {
			json.Unmarshal(rec.Body.Bytes(), &out)
			break
		}
		if i > 200 {
			t.Fatal("never read")
		}
		time.Sleep(10 * time.Millisecond)
	}
	got := map[int]News{}
	for _, n := range out {
		got[n.TMDB] = n
	}
	if len(out) != 3 || got[1].Season != 2 || got[1].Episode != 1 || got[1].Upcoming || got[1].Poster != "/p.jpg" ||
		got[2].Episode != 1 || !got[7].Upcoming || got[7].AirDate != "2027-01-20" {
		t.Fatalf("%+v", out)
	}

	// neither Trakt nor Simkl: nothing for the phone, and no waiting
	b := &API{Store: st, Ident: a.Ident, Now: a.Now}
	if rec := do(b, "GET", "/api/v1/news?for=notice", ""); rec.Code != 200 || rec.Body.String()[:2] != "[]" {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
}

// One that fails does not count as "nothing watched", nor drop what was read.
func TestReadElsewhereFails(t *testing.T) {
	cat := &datedCatalog{seasons: map[[2]int][]string{}}
	today := time.Date(2026, 12, 28, 0, 0, 0, 0, time.UTC)
	cat.air = map[int][2]*identify.Airing{1: {{Season: 1, Episode: 3, AirDate: today}, nil}}
	var list []sink.WatchedShow
	fail := errors.New("down")
	a := &API{Ident: &identify.Identifier{Catalog: cat},
		WatchedShows: func(context.Context) ([]sink.WatchedShow, error) { return list, fail }}
	for range 5 {
		a.readElsewhere(cat, today)
	}
	if a.elsewhere.read {
		t.Fatal("read with nothing answered")
	}
	list, fail = []sink.WatchedShow{{TMDB: 1, Seen: eps(1, 2)}}, nil
	a.readElsewhere(cat, today)
	list, fail = nil, errors.New("down")
	a.readElsewhere(cat, today)
	if !a.elsewhere.read || len(a.elsewhere.shows) != 1 || a.elsewhere.seen[1] == nil {
		t.Fatalf("%+v", a.elsewhere.shows)
	}
}
