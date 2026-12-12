package replay

import (
	"context"
	"database/sql"
	"fmt"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/identify"
)

type fakeCat struct {
	searches map[string][]identify.Title
	titles   map[string]identify.Title
	seasons  map[string][]identify.Episode
	calls    int
}

func (f *fakeCat) Search(_ context.Context, q string) ([]identify.Title, error) {
	f.calls++
	return f.searches[q], nil
}
func (f *fakeCat) Get(_ context.Context, k identify.Kind, id int) (identify.Title, error) {
	f.calls++
	t, ok := f.titles[fmt.Sprintf("%s:%d", k, id)]
	if !ok {
		return t, identify.ErrNotFound
	}
	return t, nil
}
func (f *fakeCat) Season(_ context.Context, show, season int) ([]identify.Episode, error) {
	f.calls++
	e, ok := f.seasons[fmt.Sprintf("%d:%d", show, season)]
	if !ok {
		return nil, identify.ErrNotFound
	}
	return e, nil
}
func (f *fakeCat) Find(context.Context, string, string) ([]identify.Title, error) { return nil, nil }

func cat() *fakeCat {
	film := identify.Title{Kind: identify.Movie, TMDB: 7, Title: "Episode 1", Year: 2003}
	show := identify.Title{Kind: identify.Show, TMDB: 50, Title: "Stalked", Year: 2026, Seasons: []identify.Season{{Number: 1, Episodes: 1}}}
	return &fakeCat{
		searches: map[string][]identify.Title{"Episode 1": {film}, "Stalked": {show}, "Lone Film": {{Kind: identify.Movie, TMDB: 9, Title: "Lone Film"}}},
		titles:   map[string]identify.Title{"movie:7": film, "tv:50": show, "movie:9": {Kind: identify.Movie, TMDB: 9, Title: "Lone Film"}},
		seasons:  map[string][]identify.Episode{"50:1": {{Number: 1, Name: "Episode 1"}}},
	}
}

func hbo(day int, title, sub, was string) Case {
	at := time.Date(2026, 11, day, 20, 0, 0, 0, time.UTC)
	return Case{Key: key("com.wbd.stream", at, title, sub), App: "com.wbd.stream", Started: at, Title: title, Sub: sub, Was: was}
}

func verdicts(rs []Result) []string {
	var v []string
	for _, r := range rs {
		v = append(v, r.Verdict)
	}
	return v
}

func TestVerdicts(t *testing.T) {
	ctx := context.Background()
	cases := []Case{
		hbo(1, "Episode 1", "Stalked", "tv:50:1:1"), // right
		hbo(2, "Episode 1", "Stalked", "movie:7"),   // the truth says otherwise: WRONG
		hbo(3, "Lone Film", "", ""),                 // nobody identified it: NEW
		hbo(4, "Unknown", "", "movie:9"),            // asks: fine
	}
	rs := Run(ctx, cat(), "MX", cases, map[string]Outcome{})
	want := []string{"better", "WRONG", "NEW", "ok"}
	if got := verdicts(rs); fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("got %v want %v", got, want)
	}

	// Accepted: NEW becomes ok, better becomes ok, WRONG stays.
	base := filepath.Join(t.TempDir(), "accepted.json")
	if err := SaveBaseline(base, rs); err != nil {
		t.Fatal(err)
	}
	b, _ := LoadBaseline(base)
	if _, ok := b[cases[1].Key]; ok {
		t.Fatal("a WRONG result must never be accepted")
	}
	rs = Run(ctx, cat(), "MX", cases, b)
	if got := verdicts(rs); fmt.Sprint(got) != "[ok WRONG ok ok]" {
		t.Fatalf("after accepting: %v", got)
	}

	// A rule that stops matching: LOST.
	c := cat()
	c.seasons["50:1"] = []identify.Episode{{Number: 1, Name: "Something Else"}}
	rs = Run(ctx, c, "MX", cases[:1], b)
	if rs[0].Verdict != "LOST" || !rs[0].Failed() {
		t.Fatalf("lost a match: %+v", rs[0])
	}
}

func TestCacheAnswersTheSecondTime(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "c.json")
	inner := cat()
	c, _ := OpenCache(inner, path)
	c.Search(ctx, "Stalked")
	if _, err := c.Get(ctx, identify.Show, 999); err != identify.ErrNotFound {
		t.Fatalf("not found passes through: %v", err)
	}
	if err := c.Save(); err != nil {
		t.Fatal(err)
	}
	inner.calls = 0
	c2, _ := OpenCache(inner, path)
	got, _ := c2.Search(ctx, "Stalked")
	_, err := c2.Get(ctx, identify.Show, 999)
	if inner.calls != 0 || len(got) != 1 || got[0].TMDB != 50 || err != identify.ErrNotFound {
		t.Fatalf("calls %d, got %+v, err %v", inner.calls, got, err)
	}
}

func TestMergeKeepsTheFirstCopy(t *testing.T) {
	a := hbo(1, "X", "", "movie:1")
	b := a
	b.Started = b.Started.Add(20 * time.Second) // the same session in the old database
	b.Was, b.From = "movie:2", "tvpresence"
	got := Merge([]Case{a}, []Case{b, hbo(0, "Y", "", "")})
	if len(got) != 2 || got[0].Title != "Y" || got[1].Was != "movie:1" {
		t.Fatalf("%+v", got)
	}
}

// A session split from another on autoplay can still show the title of the
// episode before: the split named it, so its title is not a case. One whose
// title moved on is.
func TestSplitKeepsOldTitle(t *testing.T) {
	path := filepath.Join(t.TempDir(), "misalatv.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`
		CREATE TABLE sessions (id INTEGER PRIMARY KEY, app_id TEXT, started_at INTEGER, hint_title TEXT, hint_extra TEXT,
			hint_season INTEGER, hint_episode INTEGER, hidden TEXT, auto_next_from INTEGER);
		CREATE TABLE items (id INTEGER PRIMARY KEY, session_id INTEGER, kind TEXT, tmdb INTEGER, season INTEGER, episode INTEGER,
			guessed INTEGER, replaced_at INTEGER);
		INSERT INTO sessions VALUES
			(1, 'a', 1000000, 'One', 'Show • S1 E1', NULL, NULL, '', NULL),
			(2, 'a', 2000000, 'One', 'Show • S1 E1', NULL, NULL, '', 1),
			(3, 'a', 3000000, 'Three', 'Show • S1 E3', NULL, NULL, '', 2),
			(4, 'a', 4000000, 'One', 'Show • S1 E1', NULL, NULL, '', NULL);
		INSERT INTO items VALUES (1, 1, 'episode', 5, 1, 1, 0, NULL), (2, 2, 'episode', 5, 1, 2, 0, NULL),
			(3, 3, 'episode', 5, 1, 3, 0, NULL), (4, 4, 'episode', 5, 1, 1, 0, NULL)`); err != nil {
		t.Fatal(err)
	}
	db.Close()
	cases, err := FromMisalatv(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	var was []string
	for _, c := range cases {
		was = append(was, c.Was)
	}
	if want := []string{"tv:5:1:1", "tv:5:1:3", "tv:5:1:1"}; !slices.Equal(was, want) {
		t.Fatalf("cases %v, want %v", was, want)
	}
}
