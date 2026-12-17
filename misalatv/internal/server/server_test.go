package server

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/config"
	"github.com/ALi3naTEd0/misalatv/internal/identify"
	"github.com/ALi3naTEd0/misalatv/internal/model"
	"github.com/ALi3naTEd0/misalatv/internal/netflix"
	"github.com/ALi3naTEd0/misalatv/internal/source"
	"github.com/ALi3naTEd0/misalatv/internal/store"
)

// script is a source that plays back observations, then waits.
type script struct {
	obs  []model.Observation
	done chan struct{}
}

func (s *script) Kind() string { return "script" }
func (s *script) Run(ctx context.Context, emit func(model.Observation)) error {
	for _, o := range s.obs {
		emit(o)
	}
	close(s.done)
	<-ctx.Done()
	return nil
}

type catalog struct{}

func (catalog) Search(_ context.Context, q string) ([]identify.Title, error) {
	if q == "Ozark" {
		return []identify.Title{{Kind: identify.Show, TMDB: 69740, Title: "Ozark"}}, nil
	}
	return nil, nil
}
func (catalog) Get(_ context.Context, k identify.Kind, id int) (identify.Title, error) {
	return identify.Title{Kind: k, TMDB: id, Title: "Ozark", Year: 2017, Runtime: 60,
		Seasons: []identify.Season{{Number: 1, Episodes: 10}}}, nil
}
func (catalog) Season(context.Context, int, int) ([]identify.Episode, error) {
	return []identify.Episode{{Number: 2, Name: "Sugarwood", Runtime: 58}}, nil
}
func (catalog) Find(context.Context, string, string) ([]identify.Title, error) { return nil, nil }

func TestServerRecordsAndIdentifies(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	st, err := store.Open(ctx, filepath.Join(t.TempDir(), "c.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	t0 := time.Now().Add(-10 * time.Minute)
	var obs []model.Observation
	for sec := 0; sec <= 300; sec += 5 {
		obs = append(obs, model.Observation{At: t0.Add(time.Duration(sec) * time.Second), State: model.StatePlaying,
			App: model.App{ID: "com.netflix.ninja", Name: "Netflix"}, MediaID: "Ozark",
			Hint: model.Hint{Title: "Ozark", Season: 1, Episode: 2}})
	}
	src := &script{obs: obs, done: make(chan struct{})}
	cfg := &config.Config{Devices: []config.Device{{Kind: "androidtv", Name: "Android TV", Host: "box"}}}
	s := &Server{Config: cfg, Store: st, Log: slog.New(slog.NewTextHandler(io.Discard, nil)),
		Ident:     &identify.Identifier{Catalog: catalog{}, Aliases: st},
		newSource: func(config.Device, int64) source.Source { return src }}
	go s.Run(ctx)
	<-src.done

	var sid int64
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		var n, played int
		st.DB().QueryRow("SELECT (SELECT COUNT(*) FROM items), COALESCE((SELECT MAX(played_ms) FROM sessions), 0)").Scan(&n, &played)
		if n > 0 && played >= 300000 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if err := st.DB().QueryRow("SELECT id FROM sessions").Scan(&sid); err != nil {
		t.Fatal(err)
	}
	sess, _ := st.Session(ctx, sid)
	if !sess.Open || sess.Played < 290*time.Second || sess.App.ID != "com.netflix.ninja" {
		t.Errorf("session %+v", sess)
	}
	its, _ := st.Items(ctx, sid)
	if len(its) != 1 || its[0].TMDB != 69740 || its[0].Episode != 2 || its[0].EpisodeTitle != "Sugarwood" {
		t.Errorf("items %+v", its)
	}
	var dev string
	st.DB().QueryRow("SELECT kind || '/' || name FROM devices").Scan(&dev)
	if dev != "androidtv/Android TV" {
		t.Errorf("device %q", dev)
	}
}

func TestFillPosters(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(ctx, filepath.Join(t.TempDir(), "c.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	dev, _ := st.EnsureDevice(ctx, store.LocalUserID, "plex", "Plex", "")
	st.AddPlay(ctx, source.Play{SourceKey: "k1", DeviceID: dev, StartedAt: time.Now().Add(-time.Hour), EndedAt: time.Now(),
		Identity: model.Identity{Kind: model.KindEpisode, Title: "Ozark", Season: 1, Episode: 2, TMDB: 69740}}, "plex", "Plex", nil, time.Now())
	s := &Server{Store: st, Ident: &identify.Identifier{Catalog: posterCatalog{}}}
	tried := map[int64]time.Time{}
	if n, err := s.FillPosters(ctx, tried); err != nil || n != 1 {
		t.Fatalf("filled %d, err %v", n, err)
	}
	var poster string
	st.DB().QueryRow("SELECT poster FROM items").Scan(&poster)
	if poster != "https://image.tmdb.org/t/p/w342/ozark.jpg" {
		t.Errorf("poster %q", poster)
	}
	if n, _ := s.FillPosters(ctx, tried); n != 0 {
		t.Error("filled again")
	}
}

type posterCatalog struct{ catalog }

func (posterCatalog) Get(_ context.Context, k identify.Kind, id int) (identify.Title, error) {
	return identify.Title{Kind: k, TMDB: id, Title: "Ozark", Poster: "https://image.tmdb.org/t/p/w342/ozark.jpg"}, nil
}

func TestAddDeviceWhileRunning(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	dir := t.TempDir()
	st, err := store.Open(ctx, filepath.Join(dir, "c.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	src := &script{obs: []model.Observation{{At: time.Now(), State: model.StateIdle, App: model.App{ID: "launcher"}}}, done: make(chan struct{})}
	cfgPath := filepath.Join(dir, "config.toml")
	s := &Server{Config: &config.Config{Listen: "off"}, Store: st, Log: slog.New(slog.NewTextHandler(io.Discard, nil)),
		DataDir: dir, ConfigPath: cfgPath, newSource: func(config.Device, int64) source.Source { return src }}
	go s.Run(ctx)
	deadline := time.Now().Add(3 * time.Second)
	for !s.running() && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	id, err := s.AddDevice(ctx, "androidtv", "192.168.1.50", "Living room")
	if err != nil || id == 0 {
		t.Fatalf("add: %d %v", id, err)
	}
	if _, err := s.AddDevice(ctx, "androidtv", "192.168.1.50", "Again"); err == nil {
		t.Error("the same host added twice")
	}
	for _, kind := range []string{"tizen", "webos"} { // LG webOS is no longer read
		if _, err := s.AddDevice(ctx, kind, "192.168.1.51", ""); err == nil {
			t.Errorf("kind %s accepted", kind)
		}
	}
	<-src.done
	time.Sleep(100 * time.Millisecond)
	if st := s.DeviceStates()[id]; st.State != "idle" {
		t.Errorf("state %+v", st)
	}
	saved, err := config.Load(cfgPath)
	if err != nil || len(saved.Devices) != 1 || saved.Devices[0].Name != "Living room" ||
		saved.Devices[0].KeyFile != filepath.Join(dir, "adbkey-192.168.1.50") { // a key of its own
		t.Errorf("saved %+v %v", saved, err)
	}
}

// A film out today has no length on TMDB: Netflix's own (TMDB's homepage
// link names the title) fills it, and TMDB's once it has one.
func TestFillFilmRuntimes(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(ctx, filepath.Join(t.TempDir(), "c.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	dev, _ := st.EnsureDevice(ctx, store.LocalUserID, "androidtv", "Box", "")
	film := func(app string, tmdb int) int64 {
		sess, _ := st.StartSession(ctx, dev, model.App{ID: app}, "", time.Now().Add(-time.Hour))
		st.Identify(ctx, sess.ID, []model.Item{{Identity: model.Identity{Kind: model.KindMovie, Title: "A Deadly Affair", TMDB: tmdb}}}, nil, time.Now())
		return sess.ID
	}
	film("com.netflix.ninja", 1831555)
	film("com.wbd.stream", 1831555)    // same link, another app: Netflix is not asked
	film("com.netflix.ninja", 1831556) // not on Netflix from here: asked again soon
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/settings/viewed/" {
			w.Write([]byte(`<script>netflix.reactContext = {"models":{"userInfo":{"data":{"name":"Gordo","authURL":"a","userGuid":"G"}},"serverDefs":{"data":{"BUILD_IDENTIFIER":"v1"}}}}</script>`))
			return
		}
		if r.URL.Path == "/nq/website/memberapi/release/metadata" && r.URL.Query().Get("movieid") == "81770985" {
			w.Write([]byte(`{"video":{"id":81770985,"type":"movie","title":"A Deadly Affair","year":2026,"runtime":5315}}`))
			return
		}
		w.WriteHeader(404)
	}))
	defer srv.Close()
	cat := &runtimeCatalog{homepage: "https://www.netflix.com/title/81770985"}
	s := &Server{Store: st, Ident: &identify.Identifier{Catalog: cat}, Log: slog.New(slog.NewTextHandler(io.Discard, nil)),
		nf: &netflix.Client{BaseURL: srv.URL, Cookies: func() (map[string]string, string, error) {
			return map[string]string{"NetflixId": "abc"}, "test", nil
		}}}
	asked := map[int64]time.Time{}
	s.fillFilmRuntimes(ctx, asked)
	runtimes := func() []int {
		var out []int
		rows, _ := st.DB().Query("SELECT COALESCE(runtime_min, 0) FROM items ORDER BY id")
		defer rows.Close()
		for rows.Next() {
			var m int
			rows.Scan(&m)
			out = append(out, m)
		}
		return out
	}
	if got := runtimes(); len(got) != 3 || got[0] != 89 || got[1] != 0 || got[2] != 0 {
		t.Fatalf("after Netflix: %v", got)
	}
	var ids []int64
	rows, _ := st.DB().Query("SELECT id FROM items ORDER BY id")
	for rows.Next() {
		var id int64
		rows.Scan(&id)
		ids = append(ids, id)
	}
	rows.Close()
	if due := asked[ids[2]].Add(6 * time.Hour); time.Until(due) > netflixRetry+time.Second {
		t.Errorf("Netflix gave none, asked again in %v", time.Until(due))
	}
	if due := asked[ids[1]].Add(6 * time.Hour); time.Until(due) < 5*time.Hour {
		t.Errorf("not a Netflix play, asked again in %v", time.Until(due))
	}
	cat.runtime = 88
	s.fillFilmRuntimes(ctx, asked) // asked a moment ago: not again yet
	if got := runtimes(); got[1] != 0 {
		t.Errorf("asked again within 6 hours: %v", got)
	}
	clear(asked)
	s.fillFilmRuntimes(ctx, asked)
	if got := runtimes(); got[0] != 89 || got[1] != 88 || got[2] != 88 {
		t.Errorf("after TMDB has it: %v", got)
	}
}

type runtimeCatalog struct {
	catalog
	runtime  int
	homepage string
}

func (c *runtimeCatalog) Get(_ context.Context, k identify.Kind, id int) (identify.Title, error) {
	home := c.homepage
	if id == 1831556 {
		home = "https://www.netflix.com/title/99" // Netflix has no metadata for it from here
	}
	return identify.Title{Kind: k, TMDB: id, Title: "A Deadly Affair", Runtime: c.runtime, Homepage: home}, nil
}
