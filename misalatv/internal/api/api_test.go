package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/model"
	"github.com/ALi3naTEd0/misalatv/internal/sink/trakt"
	"github.com/ALi3naTEd0/misalatv/internal/store"
)

func TestQualityInPlainWords(t *testing.T) {
	cases := []struct {
		v    model.Video
		want string
	}{
		{model.Video{Codec: "HEVC", Width: 3840, Height: 2160, HDR: "SDR"}, "4K UHD · HEVC"},
		{model.Video{Codec: "AV1", Width: 3840, Height: 1606, HDR: "HDR10"}, "4K UHD · AV1 · HDR"},
		{model.Video{Codec: "HEVC", Width: 3840, Height: 2160, HDR: "DV"}, "4K UHD · HEVC · Dolby Vision"},
		{model.Video{Codec: "Dolby Vision", Width: 3840, Height: 2160}, "4K UHD · Dolby Vision"},
		{model.Video{Codec: "H.264", Width: 1440, Height: 1080, HDR: "SDR"}, "1080p HD · H.264"},
		{model.Video{Codec: "AV1", Width: 1280, Height: 720}, "720p HD · AV1"},
		{model.Video{Codec: "HEVC", Width: 1024, Height: 576}, "576p · HEVC"},
		{model.Video{HDR: "SDR"}, ""},
	}
	for _, c := range cases {
		q := QualityOf(&c.v)
		if q == nil || q.Label != c.want {
			t.Errorf("%+v: got %+v, want %q", c.v, q, c.want)
		}
	}
	if QualityOf(nil) != nil {
		t.Error("nil video should have no quality")
	}
}

func TestLinksFromIDs(t *testing.T) {
	urls := func(id model.Identity, m map[string]string) string {
		var out []string
		for _, l := range LinksOf(id, m) {
			out = append(out, l.Site+" "+l.URL)
		}
		return strings.Join(out, "\n")
	}
	ep := model.Identity{Kind: model.KindEpisode, TMDB: 277831, IMDb: "tt1", Season: 1, Episode: 4}
	base := "imdb https://www.imdb.com/title/tt1/\ntmdb https://www.themoviedb.org/tv/277831/season/1/episode/4"
	// Trakt and Simkl only when they have the title
	if got := urls(ep, nil); got != base {
		t.Errorf("no match:\n%s", got)
	}
	if got := urls(ep, map[string]string{"trakt": "https://trakt.tv/shows/x/seasons/1/episodes/4"}); got != base+"\ntrakt https://trakt.tv/shows/x/seasons/1/episodes/4" {
		t.Errorf("on Trakt only:\n%s", got)
	}
	// there, its page not known yet
	if got := urls(ep, map[string]string{"trakt": "", "simkl": ""}); got != base+"\ntrakt api/v1/open/trakt?type=show&tmdb=277831&s=1&e=4"+
		"\nsimkl https://api.simkl.com/redirect?to=Simkl&tmdb=277831&type=show" {
		t.Errorf("no pages:\n%s", got)
	}
	im := model.Identity{Kind: model.KindMovie, IMDb: "tt0113277"}
	if got := urls(im, map[string]string{"trakt": "", "simkl": ""}); got != "imdb https://www.imdb.com/title/tt0113277/\nsimkl https://api.simkl.com/redirect?to=Simkl&imdb=tt0113277" {
		t.Errorf("imdb only:\n%s", got)
	}
	if got := urls(model.Identity{Kind: model.KindMovie, Title: "x"}, nil); got != "" {
		t.Errorf("no ids: %s", got)
	}
}

// The phone's widget shows the first one: the film on the TV, not the music
// video that started later on the phone, and nothing paused before what plays.
func TestNowPutsTheMainOneFirst(t *testing.T) {
	known := []Item{{Title: "x"}}
	list := []Session{
		{ID: 1, Paused: true},
		{ID: 2}, // the newest, without a title
		{ID: 3, Paused: true, Items: known},
		{ID: 4, Items: known},
		{ID: 5, Items: known},
	}
	mainFirst(list)
	var got []int64
	for _, s := range list {
		got = append(got, s.ID)
	}
	if want := []int64{4, 5, 2, 3, 1}; !slices.Equal(got, want) {
		t.Errorf("order %v, want %v", got, want)
	}
}

func TestNowShowsWhenItEnds(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(ctx, filepath.Join(t.TempDir(), "c.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	now := time.Date(2026, 11, 27, 1, 40, 0, 0, time.UTC)
	dev, _ := st.EnsureDevice(ctx, store.LocalUserID, "androidtv", "Box", "")
	sess, err := st.StartSession(ctx, dev, model.App{ID: "com.wbd.stream", Name: "HBO Max"}, "", now.Add(-10*time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	st.SetVideo(ctx, sess.ID, model.Video{Codec: "HEVC", Width: 3840, Height: 2160, HDR: "SDR"})
	st.SetPosition(ctx, sess.ID, 20*time.Minute)
	it := model.Item{Identity: model.Identity{Kind: model.KindEpisode, Title: "The Yogurt Shop Murders", Season: 1,
		Episode: 4, EpisodeTitle: "In Your Time", TMDB: 277831}, RuntimeMinutes: 60}
	if err := st.Identify(ctx, sess.ID, []model.Item{it}, []string{"trakt"}, now); err != nil {
		t.Fatal(err)
	}
	a := &API{Store: st, Sinks: []string{"trakt"}, Version: "test", Now: func() time.Time { return now }}
	rec := httptest.NewRecorder()
	a.Handler().ServeHTTP(rec, httptest.NewRequest("GET", "/api/v1/now", nil))
	if rec.Code != 200 {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	var got Sessions
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if len(got.Sessions) != 1 {
		t.Fatalf("%+v", got)
	}
	s := got.Sessions[0]
	if s.Quality == nil || s.Quality.Label != "4K UHD · HEVC" || s.Device.Name != "Box" || s.App.Name != "HBO Max" {
		t.Errorf("session: %+v", s)
	}
	if s.EndsAt == nil || !s.EndsAt.Equal(now.Add(40*time.Minute)) {
		t.Errorf("ends at %v, want %v", s.EndsAt, now.Add(40*time.Minute))
	}
	if len(s.Items) != 1 || s.Items[0].Deliveries["trakt"].Status != "pending" || len(s.Items[0].Links) != 1 {
		t.Errorf("items: %+v", s.Items)
	}
	if s.Paused {
		t.Error("paused without a Paused hook")
	}
	// A browser's video says its own length: it wins over TMDB's runtime.
	a.LiveDuration = func(id int64) *time.Duration { d := 50 * time.Minute; return &d }
	rec = httptest.NewRecorder()
	a.Handler().ServeHTTP(rec, httptest.NewRequest("GET", "/api/v1/now", nil))
	got = Sessions{}
	json.Unmarshal(rec.Body.Bytes(), &got)
	if s := got.Sessions[0]; s.DurationSecs == nil || *s.DurationSecs != 3000 || s.Progress == nil || *s.Progress != 0.4 ||
		!s.EndsAt.Equal(now.Add(30*time.Minute)) {
		t.Errorf("browser length: %s", rec.Body)
	}
	a.LiveDuration = nil
	// Paused on the TV: the dashboard stops its clock.
	a.Paused = func(id int64) bool { return id == sess.ID }
	rec = httptest.NewRecorder()
	a.Handler().ServeHTTP(rec, httptest.NewRequest("GET", "/api/v1/now", nil))
	got = Sessions{}
	json.Unmarshal(rec.Body.Bytes(), &got)
	if len(got.Sessions) != 1 || !got.Sessions[0].Paused {
		t.Errorf("not paused: %s", rec.Body)
	}
	rec = httptest.NewRecorder()
	a.Handler().ServeHTTP(rec, httptest.NewRequest("GET", "/api/v1/history?days=abc", nil))
	if rec.Code != 400 {
		t.Errorf("bad days: %d", rec.Code)
	}
	rec = httptest.NewRecorder()
	a.Handler().ServeHTTP(rec, httptest.NewRequest("GET", "/api/v1/sessions/999", nil))
	if rec.Code != 404 {
		t.Errorf("missing session: %d", rec.Code)
	}
}

// Once Trakt has named a title, its link is the page's own address.
func TestTraktLinkDirect(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`[{"type":"show","show":{"ids":{"slug":"some-show","tmdb":990001}}}]`))
	}))
	defer srv.Close()
	id := model.Identity{Kind: model.KindEpisode, TMDB: 990001, Season: 2, Episode: 3}
	link := func(id model.Identity) string {
		for _, l := range LinksOf(id, map[string]string{"trakt": ""}) {
			if l.Site == "trakt" {
				return l.URL
			}
		}
		return ""
	}
	if u := link(id); u != "api/v1/open/trakt?type=show&tmdb=990001&s=2&e=3" {
		t.Errorf("before: %q", u)
	}
	tr := &trakt.Trakt{ClientID: "cid", BaseURL: srv.URL}
	if _, err := tr.Page(context.Background(), "show", 990001, 2, 3); err != nil {
		t.Fatal(err)
	}
	if u := link(id); u != "https://trakt.tv/shows/some-show/seasons/2/episodes/3" {
		t.Errorf("after: %q", u)
	}
	// a movie can have the same number: it is another title
	if u := link(model.Identity{Kind: model.KindMovie, TMDB: 990001}); u != "api/v1/open/trakt?type=movie&tmdb=990001" {
		t.Errorf("movie: %q", u)
	}
}

func TestOpenTrakt(t *testing.T) {
	calls := 0
	a := &API{TraktPage: func(ctx context.Context, kind string, tmdb, s, e int) (string, error) {
		calls++
		if tmdb == 1 {
			return "", errors.New("not found")
		}
		return fmt.Sprintf("https://trakt.tv/%ss/x/seasons/%d/episodes/%d", kind, s, e), nil
	}}
	h := a.Handler()
	get := func(q string) string {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", "/api/v1/open/trakt?"+q, nil))
		m := regexp.MustCompile(`url=([^"]+)"`).FindStringSubmatch(w.Body.String())
		if w.Code != http.StatusOK || m == nil {
			t.Fatalf("%s: %d %s", q, w.Code, w.Body)
		}
		return html.UnescapeString(m[1])
	}
	if u := get("type=show&tmdb=2&s=1&e=4"); u != "https://trakt.tv/shows/x/seasons/1/episodes/4" {
		t.Errorf("page %q", u)
	}
	get("type=show&tmdb=2&s=1&e=4")
	if calls != 1 {
		t.Errorf("looked up %d times, want once", calls)
	}
	if u := get("type=movie&tmdb=1"); u != "https://trakt.tv/search/tmdb/1?id_type=movie" {
		t.Errorf("fallback %q", u)
	}
}
