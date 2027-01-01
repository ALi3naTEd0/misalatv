package simkl

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/model"
	"github.com/ALi3naTEd0/misalatv/internal/sink"
)

var at = time.Date(2026, 11, 24, 4, 31, 0, 0, time.UTC)

func newSimkl(t *testing.T, writes *[]string) *Simkl {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("client_id") != "cid" {
			w.WriteHeader(403)
			return
		}
		switch {
		case strings.HasPrefix(r.URL.Path, "/sync/all-items/"):
			switch strings.TrimPrefix(r.URL.Path, "/sync/all-items/") {
			case "movies":
				w.Write([]byte(`{"movies":[{"status":"completed","movie":{"ids":{"imdb":"tt45368240","tmdb":"1765072"}}}]}`))
			case "shows":
				w.Write([]byte(`{"shows":[{"status":"watching","show":{"ids":{"tmdb":340615}},"seasons":[{"number":1,"episodes":[{"number":1},{"number":2}]}]},
					{"status":"completed","show":{"ids":{"tvdb":"377278"}}}]}`))
			default:
				w.Write([]byte(`{}`))
			}
		case r.URL.Path == "/redirect":
			to := "https://simkl.com" // a title it does not have
			if q := r.URL.Query(); q.Get("tmdb") == "340615" && q.Get("type") == "show" {
				to = "https://simkl.com/tv/5/x/season-" + q.Get("season") + "/episode-" + q.Get("episode") + "/?client_id=cid"
			}
			w.Header().Set("Location", to)
			w.WriteHeader(301)
		case r.URL.Path == "/sync/history", r.URL.Path == "/sync/history/remove":
			b, _ := io.ReadAll(r.Body)
			*writes = append(*writes, r.URL.Path+" "+string(b))
			switch {
			case strings.Contains(string(b), `"404"`):
				w.Write([]byte(`{"added":{"movies":0},"not_found":{"movies":[{"ids":{"tmdb":"404"}}]}}`))
			case strings.Contains(string(b), `"777"`):
				w.WriteHeader(400)
				w.Write([]byte(`{"error":"RATE_LIMIT"}`))
			case r.URL.Path == "/sync/history/remove":
				w.Write([]byte(`{"deleted":{"movies":1,"statuses":[]}}`))
			default:
				// as Simkl answers today: "statuses" next to the counts
				w.Write([]byte(`{"added":{"movies":1,"shows":0,"episodes":0,"statuses":[{"request":{"type":"movie","ids":{"tmdb":1}},` +
					`"response":{"status":"completed","simkl_type":"movie","anime_type":null}}]},"not_found":{"movies":[],"shows":[],"episodes":[]}}`))
			}
		default:
			w.WriteHeader(404)
		}
	}))
	t.Cleanup(srv.Close)
	s := &Simkl{ClientID: "cid", BaseURL: srv.URL, Token: func(context.Context) (string, error) { return "tok", nil }}
	s.Sleep = func(context.Context, time.Duration) error { return nil }
	return s
}

func ep(id int64, tmdb, tvdb, s, e int) sink.Entry {
	return sink.Entry{Item: model.Item{ID: id, Identity: model.Identity{Kind: model.KindEpisode, Title: "x", TMDB: tmdb, TVDB: tvdb, Season: s, Episode: e}}, WatchedAt: at.UnixMilli()}
}
func mv(id int64, tmdb int, imdb string) sink.Entry {
	return sink.Entry{Item: model.Item{ID: id, Identity: model.Identity{Kind: model.KindMovie, Title: "m", Year: 2025, TMDB: tmdb, IMDb: imdb}}, WatchedAt: at.UnixMilli()}
}

func TestCheck(t *testing.T) {
	var w []string
	s := newSimkl(t, &w)
	res, err := s.Check(context.Background(), []sink.Entry{
		mv(1, 1765072, ""),     // in your list (TMDB as text there)
		ep(2, 340615, 0, 1, 2), // watched episode
		ep(3, 340615, 0, 1, 3), // on Simkl, not watched
		ep(4, 0, 377278, 4, 9), // a show completed as a whole
		mv(5, 99, ""),          // not on Simkl
	})
	if err != nil {
		t.Fatal(err)
	}
	want := []model.DeliveryStatus{model.Added, model.Added, model.Ready, model.Added, model.NotFound}
	for i, r := range res {
		if r.Status != want[i] {
			t.Errorf("entry %d: %s (%s), want %s", i, r.Status, r.Error, want[i])
		}
	}
	if res[2].Page != "https://simkl.com/tv/5/x/season-1/episode-3" {
		t.Errorf("page %q", res[2].Page)
	}
	if len(w) != 0 {
		t.Errorf("check wrote %v", w)
	}
}

func TestPushAndRemove(t *testing.T) {
	var w []string
	s := newSimkl(t, &w)
	ctx := context.Background()
	res, _ := s.Push(ctx, []sink.Entry{mv(1, 1765072, "tt45368240"), mv(2, 404, ""), mv(3, 777, ""), ep(4, 340615, 0, 1, 3)})
	want := []model.DeliveryStatus{model.Added, model.NotFound, model.Failed, model.Added}
	for i, r := range res {
		if r.Status != want[i] {
			t.Errorf("push %d: %s (%s)", i, r.Status, r.Error)
		}
	}
	if !strings.Contains(res[2].Error, "wait") {
		t.Errorf("rate limit message %q", res[2].Error)
	}
	if !strings.Contains(w[0], `"watched_at":"2026-11-24T04:31:00Z"`) || !strings.Contains(w[0], `"imdb":"tt45368240"`) || !strings.Contains(w[0], `"year":2025`) {
		t.Errorf("movie body %s", w[0])
	}
	rr, _ := s.Remove(ctx, []sink.Entry{mv(1, 1765072, "")})
	if rr[0].Status != model.Removed || !strings.HasPrefix(w[len(w)-1], "/sync/history/remove") || strings.Contains(w[len(w)-1], "watched_at") {
		t.Errorf("remove %+v %s", rr, w[len(w)-1])
	}
}

func TestSeen(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/sync/all-items/movies":
			w.Write([]byte(`{"movies":[{"status":"completed","movie":{"ids":{"tmdb":"11"}}},{"status":"plantowatch","movie":{"ids":{"tmdb":12}}}]}`))
		case "/sync/all-items/shows":
			w.Write([]byte(`{"shows":[{"status":"dropped","show":{"ids":{"tmdb":22}}}]}`))
		default:
			w.Write([]byte(`{}`))
		}
	}))
	defer srv.Close()
	s := &Simkl{ClientID: "cid", BaseURL: srv.URL, Token: func(context.Context) (string, error) { return "tok", nil }}
	seen, err := s.Seen(context.Background())
	if err != nil || len(seen) != 2 || !seen["movie:11"] || !seen["show:22"] || seen["movie:12"] {
		t.Fatalf("%v %v", seen, err)
	}
}

// Every Simkl value of the app shares one read of your lists, and it is
// read again only when /sync/activities says something changed.
func TestListsReadOnce(t *testing.T) {
	full, checks, activity := 0, 0, "2026-12-09T10:00:00Z"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/sync/activities":
			checks++
			w.Write([]byte(`{"all":"x","movies":{"all":"` + activity + `"},"tv_shows":{"all":"a"},"anime":{"all":"a"}}`))
		case strings.HasPrefix(r.URL.Path, "/sync/all-items/"):
			full++
			w.Write([]byte(`{}`))
		}
	}))
	defer srv.Close()
	tok := func(context.Context) (string, error) { return "t", nil }
	a := &Simkl{ClientID: "cid", Token: tok, BaseURL: srv.URL}
	b := &Simkl{ClientID: "cid", Token: tok, BaseURL: srv.URL}
	ctx := context.Background()
	a.all(ctx)
	b.all(ctx)
	if full != 3 || checks != 1 {
		t.Fatalf("two values: %d full reads, %d checks; want 3 (one of each list) and 1", full, checks)
	}
	b.changed() // a send: asked again, but nothing else changed on Simkl
	a.all(ctx)
	if full != 3 || checks != 2 {
		t.Fatalf("after a send with the same activity: %d full, %d checks", full, checks)
	}
	activity = "2026-12-09T11:00:00Z"
	a.changed()
	a.all(ctx)
	if full != 4 { // only the list that changed
		t.Fatalf("a film changed: %d full reads, want 4", full)
	}
}

func TestWatchedShows(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/sync/all-items/shows" {
			w.Write([]byte(`{"shows":[
				{"status":"completed","last_watched_at":"2025-08-01T10:00:00Z","show":{"title":"A","ids":{"tmdb":"11"}}},
				{"status":"watching","show":{"title":"B","ids":{"tmdb":22}},"seasons":[{"number":2,"episodes":[{"number":3}]}]},
				{"status":"dropped","show":{"title":"C","ids":{"tmdb":33}}},
				{"status":"plantowatch","show":{"title":"D","ids":{"tmdb":44}}}]}`))
			return
		}
		w.Write([]byte(`{}`))
	}))
	defer srv.Close()
	s := &Simkl{ClientID: "cid", BaseURL: srv.URL, Token: func(context.Context) (string, error) { return "tok", nil }}
	got, err := s.WatchedShows(context.Background())
	if err != nil || len(got) != 3 || !got[0].Completed || got[0].LastAt.Year() != 2025 || !got[1].Seen[[2]int{2, 3}] || !got[2].Dropped {
		t.Fatalf("%+v %v", got, err)
	}
}

// Signed in to another account, the lists kept are not theirs.
func TestListsOfAnotherAccount(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := "11"
		if r.Header.Get("Authorization") == "Bearer two" {
			id = "99"
		}
		if r.URL.Path == "/sync/all-items/movies" {
			w.Write([]byte(`{"movies":[{"status":"completed","movie":{"ids":{"tmdb":"` + id + `"}}}]}`))
			return
		}
		w.Write([]byte(`{}`))
	}))
	defer srv.Close()
	tok := "one"
	s := &Simkl{ClientID: "cid", BaseURL: srv.URL, Token: func(context.Context) (string, error) { return tok, nil }}
	if seen, err := s.Seen(context.Background()); err != nil || !seen["movie:11"] {
		t.Fatalf("%v %v", seen, err)
	}
	tok = "two"
	if seen, err := s.Seen(context.Background()); err != nil || seen["movie:11"] || !seen["movie:99"] {
		t.Fatalf("the other account: %v %v", seen, err)
	}
}
