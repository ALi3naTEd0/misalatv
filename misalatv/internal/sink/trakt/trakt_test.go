package trakt

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/model"
	"github.com/ALi3naTEd0/misalatv/internal/sink"
)

var at = time.Date(2026, 11, 24, 4, 31, 0, 0, time.UTC)

// fakeTrakt keeps a history and answers the endpoints MiSalaTV uses.
type fakeTrakt struct {
	mu      sync.Mutex
	plays   []map[string]any
	writes  []string
	removed []int64
	limited bool // first write gets a 429
}

func (f *fakeTrakt) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if r.Header.Get("trakt-api-key") != "cid" {
		w.WriteHeader(403)
		return
	}
	auth := r.Header.Get("Authorization") == "Bearer tok"
	switch {
	case strings.HasPrefix(r.URL.Path, "/sync/history/") && r.Method == "GET":
		if !auth {
			w.WriteHeader(401)
			return
		}
		kind := strings.TrimPrefix(r.URL.Path, "/sync/history/")
		var out []map[string]any
		for _, p := range f.plays {
			if (kind == "movies") == (p["movie"] != nil) {
				out = append(out, p)
			}
		}
		json.NewEncoder(w).Encode(out)
	case r.URL.Path == "/sync/history" && r.Method == "POST":
		if f.limited {
			f.limited = false
			w.Header().Set("Retry-After", "1")
			w.WriteHeader(429)
			return
		}
		b, _ := io.ReadAll(r.Body)
		f.writes = append(f.writes, string(b))
		if strings.Contains(string(b), `"tmdb":404`) {
			w.Write([]byte(`{"added":{"movies":0,"episodes":0},"not_found":{"movies":[{"ids":{"tmdb":404}}]}}`))
			return
		}
		w.Write([]byte(`{"added":{"movies":1,"episodes":0},"not_found":{"movies":[]}}`))
	case r.URL.Path == "/sync/history/remove":
		var b struct{ IDs []int64 }
		json.NewDecoder(r.Body).Decode(&b)
		f.removed = append(f.removed, b.IDs...)
		w.Write([]byte(`{"deleted":{"movies":1}}`))
	case strings.HasPrefix(r.URL.Path, "/search/"):
		// tmdb 340615 is a show; tt1 is both a movie and a show on IMDb
		if strings.Contains(r.URL.Path, "/340615") && r.URL.Query().Get("type") == "show" {
			w.Write([]byte(`[{"type":"show","show":{"ids":{"trakt":1}}}]`))
			return
		}
		if strings.Contains(r.URL.Path, "/tt1") {
			w.Write([]byte(`[{"type":"movie","movie":{"ids":{"trakt":2}}}]`))
			return
		}
		w.Write([]byte(`[]`))
	default:
		w.WriteHeader(404)
	}
}

func newTrakt(t *testing.T, f *fakeTrakt) *Trakt {
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	tr := &Trakt{ClientID: "cid", BaseURL: srv.URL, Token: func(context.Context) (string, error) { return "tok", nil }}
	tr.Sleep = func(context.Context, time.Duration) error { return nil }
	return tr
}

func episode(id int64, tmdb, s, e int) sink.Entry {
	return sink.Entry{Item: model.Item{ID: id, Identity: model.Identity{Kind: model.KindEpisode, Title: "x", TMDB: tmdb, Season: s, Episode: e}},
		WatchedAt: at.UnixMilli()}
}

func movie(id int64, tmdb int, imdb string) sink.Entry {
	return sink.Entry{Item: model.Item{ID: id, Identity: model.Identity{Kind: model.KindMovie, Title: "m", TMDB: tmdb, IMDb: imdb}},
		WatchedAt: at.UnixMilli()}
}

func TestCheck(t *testing.T) {
	f := &fakeTrakt{plays: []map[string]any{
		{"id": 11, "watched_at": at.Add(3 * time.Minute), "show": map[string]any{"ids": map[string]any{"tmdb": 340615}},
			"episode": map[string]any{"season": 1, "number": 1}},
		{"id": 12, "watched_at": at.Add(-20 * time.Hour), "show": map[string]any{"ids": map[string]any{"tmdb": 340615}},
			"episode": map[string]any{"season": 1, "number": 2}}, // another day: not this viewing
	}}
	tr := newTrakt(t, f)
	res, err := tr.Check(context.Background(), []sink.Entry{
		episode(1, 340615, 1, 1), episode(2, 340615, 1, 2), movie(3, 0, "tt1"), episode(4, 0, 1, 1), showByIMDb(5, "tt1"),
	})
	if err != nil {
		t.Fatal(err)
	}
	// tt1 is a movie on Trakt: found as a movie, not as the show sharing its IMDb id.
	want := []model.DeliveryStatus{model.Added, model.Ready, model.Ready, model.Failed, model.NotFound}
	for i, r := range res {
		if r.Status != want[i] {
			t.Errorf("entry %d: %s (%s), want %s", i, r.Status, r.Error, want[i])
		}
	}
}

func TestPushAndRateLimit(t *testing.T) {
	f := &fakeTrakt{limited: true}
	tr := newTrakt(t, f)
	res, err := tr.Push(context.Background(), []sink.Entry{movie(1, 438631, "tt1160419"), movie(2, 404, ""), episode(3, 340615, 1, 3)})
	if err != nil {
		t.Fatal(err)
	}
	if res[0].Status != model.Added || res[1].Status != model.NotFound || res[2].Status != model.Added {
		t.Fatalf("results %+v", res)
	}
	if len(f.writes) != 3 || !strings.Contains(f.writes[0], `"watched_at":"2026-11-24T04:31:00.000Z"`) ||
		!strings.Contains(f.writes[0], `"imdb":"tt1160419"`) || !strings.Contains(f.writes[2], `"seasons":[{"episodes":[{"number":3`) {
		t.Errorf("writes %q", f.writes)
	}
}

func TestRemoveTakesOnlyThatPlay(t *testing.T) {
	f := &fakeTrakt{plays: []map[string]any{
		{"id": 21, "watched_at": at.Add(time.Minute), "movie": map[string]any{"ids": map[string]any{"tmdb": 111}}},
		{"id": 22, "watched_at": at.Add(-48 * time.Hour), "movie": map[string]any{"ids": map[string]any{"tmdb": 111}}}, // a rewatch: stays
	}}
	tr := newTrakt(t, f)
	res, err := tr.Remove(context.Background(), []sink.Entry{movie(1, 111, ""), movie(2, 999, "")})
	if err != nil {
		t.Fatal(err)
	}
	if res[0].Status != model.Removed || res[1].Status != model.Removed || res[1].Error == "" {
		t.Errorf("results %+v", res)
	}
	if len(f.removed) != 1 || f.removed[0] != 21 {
		t.Errorf("removed %v, want only play 21", f.removed)
	}
}

func showByIMDb(id int64, imdb string) sink.Entry {
	return sink.Entry{Item: model.Item{ID: id, Identity: model.Identity{Kind: model.KindEpisode, Title: "s", IMDb: imdb, Season: 1, Episode: 1}},
		WatchedAt: at.UnixMilli()}
}

func TestSeen(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer tok" || r.Method != "GET" {
			t.Errorf("%s %s %q", r.Method, r.URL, r.Header.Get("Authorization"))
		}
		switch r.URL.Path {
		case "/sync/last_activities":
			w.Write([]byte(`{}`))
		case "/sync/watched/movies":
			w.Write([]byte(`[{"plays":1,"movie":{"title":"A","ids":{"trakt":1,"tmdb":11}}},{"movie":{"ids":{"imdb":"tt1"}}}]`))
		case "/sync/watched/shows":
			if r.URL.Query().Get("extended") != "noseasons" {
				t.Errorf("shows without noseasons: %s", r.URL)
			}
			w.Write([]byte(`[{"show":{"title":"B","ids":{"tmdb":22}}}]`))
		default:
			t.Errorf("unexpected %s", r.URL)
		}
	}))
	defer srv.Close()
	tr := &Trakt{ClientID: "cid", BaseURL: srv.URL, Token: func(context.Context) (string, error) { return "tok", nil }}
	seen, err := tr.Seen(context.Background())
	if err != nil || len(seen) != 2 || !seen["movie:11"] || !seen["show:22"] {
		t.Fatalf("%v %v", seen, err)
	}
}

// Only the episode that was not yours loses its progress.
func TestForgetPlayback(t *testing.T) {
	var deleted []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == "GET" && r.URL.Path == "/sync/playback/episodes":
			w.Write([]byte(`[{"id":7,"progress":40,"episode":{"season":1,"number":2},"show":{"ids":{"tmdb":55}}},
				{"id":8,"progress":30,"episode":{"season":1,"number":3},"show":{"ids":{"tmdb":55}}},
				{"id":9,"progress":10,"episode":{"season":1,"number":2},"show":{"ids":{"tmdb":66}}}]`))
		case r.Method == "DELETE":
			deleted = append(deleted, r.URL.Path)
			w.WriteHeader(http.StatusNoContent)
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL)
		}
	}))
	defer srv.Close()
	tr := &Trakt{ClientID: "cid", BaseURL: srv.URL, Token: func(context.Context) (string, error) { return "tok", nil }}
	it := model.Item{Identity: model.Identity{Kind: model.KindEpisode, TMDB: 55, Season: 1, Episode: 2}}
	if err := tr.ForgetPlayback(context.Background(), it); err != nil {
		t.Fatal(err)
	}
	if len(deleted) != 1 || deleted[0] != "/sync/playback/7" {
		t.Fatalf("deleted %v", deleted)
	}
}

// Trakt gives what you watched 100 at a time (2026-12): every page is read,
// and a server that ignores the page is read once.
func TestSeenReadsEveryPage(t *testing.T) {
	ignore := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/sync/watched/movies" {
			w.Write([]byte(`[]`))
			return
		}
		page, _ := strconv.Atoi(r.URL.Query().Get("page"))
		from, n := (page-1)*100, 100
		if ignore {
			from, n = 0, 150
		} else if page == 2 {
			n = 50
		} else if page > 2 {
			n = 0
		}
		var b strings.Builder
		b.WriteString("[")
		for i := 0; i < n; i++ {
			if i > 0 {
				b.WriteString(",")
			}
			fmt.Fprintf(&b, `{"movie":{"ids":{"tmdb":%d}}}`, from+i+1)
		}
		b.WriteString("]")
		w.Write([]byte(b.String()))
	}))
	defer srv.Close()
	tr := &Trakt{ClientID: "cid", BaseURL: srv.URL, Token: func(context.Context) (string, error) { return "tok", nil }}
	for _, ig := range []bool{false, true} {
		ignore = ig
		seen, err := tr.Seen(context.Background())
		if err != nil || len(seen) != 150 || !seen["movie:150"] {
			t.Fatalf("ignore=%v: %d %v", ig, len(seen), err)
		}
	}
}

func TestEpisodeAskedOnce(t *testing.T) {
	calls := map[string]int{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls[r.URL.Path]++
		switch r.URL.Path {
		case "/search/tmdb/987001":
			w.Write([]byte(`[{"type":"show","show":{"ids":{"trakt":55,"slug":"a-show"}}}]`))
		case "/shows/55/seasons/1/episodes/2":
			w.Write([]byte(`{"runtime":42,"title":"Two"}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	tr := &Trakt{ClientID: "x", BaseURL: srv.URL}
	for range 3 {
		m, name, err := tr.Episode(context.Background(), 987001, 1, 2)
		if err != nil || m != 42 || name != "Two" {
			t.Fatalf("got %d %q %v", m, name, err)
		}
	}
	// an episode Trakt does not list: asked once too, the show not again
	for range 2 {
		if m, _, err := tr.Episode(context.Background(), 987001, 1, 9); err != nil || m != 0 {
			t.Fatalf("missing episode: %d %v", m, err)
		}
	}
	want := map[string]int{"/search/tmdb/987001": 1, "/shows/55/seasons/1/episodes/2": 1, "/shows/55/seasons/1/episodes/9": 1}
	if fmt.Sprint(calls) != fmt.Sprint(want) {
		t.Fatalf("calls %v, want %v", calls, want)
	}
}

func TestWatchedShows(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/sync/last_activities":
			w.Write([]byte(`{}`))
		case "/sync/watched/shows":
			if r.Method != "GET" || r.URL.Query().Get("extended") != "" {
				t.Errorf("%s %s", r.Method, r.URL)
			}
			w.Write([]byte(`[{"last_watched_at":"2025-08-01T10:00:00.000Z","show":{"title":"B","ids":{"tmdb":22}},
				"seasons":[{"number":0,"episodes":[{"number":1}]},{"number":1,"episodes":[{"number":1},{"number":2}]}]},
				{"show":{"title":"no TMDB","ids":{"trakt":5}}}]`))
		default:
			t.Errorf("unexpected %s", r.URL)
		}
	}))
	defer srv.Close()
	tr := &Trakt{ClientID: "cid", BaseURL: srv.URL, Token: func(context.Context) (string, error) { return "tok", nil }}
	got, err := tr.WatchedShows(context.Background())
	if err != nil || len(got) != 1 || got[0].TMDB != 22 || got[0].LastAt.Year() != 2025 || len(got[0].Seen) != 2 || !got[0].Seen[[2]int{1, 2}] {
		t.Fatalf("%+v %v", got, err)
	}
}
