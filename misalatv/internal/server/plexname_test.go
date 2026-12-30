package server

import (
	"context"
	"io"
	"log/slog"
	"path/filepath"
	"testing"
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/config"
	"github.com/ALi3naTEd0/misalatv/internal/engine"
	"github.com/ALi3naTEd0/misalatv/internal/model"
	"github.com/ALi3naTEd0/misalatv/internal/source/plex"
	"github.com/ALi3naTEd0/misalatv/internal/store"
)

// A Plex player on a box MiSalaTV reads takes the box's name.
func TestBoxNamed(t *testing.T) {
	s := &Server{}
	s.trackers = []deviceTracker{
		{kind: "androidtv", host: "192.168.1.249:5555", name: "Android TV"},
		{kind: "tvapp", host: "192.168.1.220", name: "Bedroom TV"},
	}
	for addr, want := range map[string]string{"192.168.1.249": "Android TV", "192.168.1.220": "", "10.0.0.5": "", "": ""} {
		if got := s.boxNamed(addr); got != want {
			t.Errorf("boxNamed(%q) = %q, want %q", addr, got, want)
		}
	}
}

// With a VPN on the box, Plex sees the VPN's address: the box is known by
// what its Plex app plays, and stays known.
func TestBoxOfWithVPN(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(ctx, filepath.Join(t.TempDir(), "c.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	now := time.Now()
	id, _ := st.EnsureDevice(ctx, store.LocalUserID, "androidtv", "Android TV", "")
	tr, err := engine.NewTracker(ctx, st, engine.Device{ID: id, TitleMediaIDs: true}, engine.Config{}, now, log)
	if err != nil {
		t.Fatal(err)
	}
	pos := time.Minute
	observe := func(at time.Time, state model.PlayState) *model.Session {
		t.Helper()
		sess, err := tr.Observe(ctx, model.Observation{DeviceID: id, At: at, State: state,
			App: model.App{ID: plexApp, Name: "Plex"}, Hint: model.Hint{Title: "Part 2"}, Position: &pos})
		if err != nil {
			t.Fatal(err)
		}
		return sess
	}
	var sess *model.Session
	for i := range 4 {
		sess = observe(now.Add(time.Duration(i-4)*5*time.Second), model.StatePlaying)
	}
	if sess == nil {
		t.Fatal("no session on the box")
	}
	ep := model.Identity{Kind: model.KindEpisode, Title: "Murder", TMDB: 283630, Season: 1, Episode: 4}
	if err := st.Identify(ctx, sess.ID, []model.Item{{Identity: ep}}, nil, now); err != nil {
		t.Fatal(err)
	}
	s := &Server{Store: st, Config: &config.Config{}, Log: log}
	s.trackers = []deviceTracker{{id: id, kind: "androidtv", host: "192.168.1.249:5555", name: "Android TV", tr: tr}}
	other := ep
	other.Episode = 5

	box := func(device, addr string, it model.Identity) string {
		return s.boxOf(ctx, plex.Now{Identity: it, Device: device, Address: addr})
	}
	for _, c := range []struct {
		what, device, addr string
		it                 model.Identity
		want               string
	}{
		{"something else away from home", "Gordo", "203.0.113.7", other, ""},
		{"the same title on another device at home", "Tablet", "192.168.1.50", ep, ""},
		{"the box behind a VPN", "Gordo", "203.0.113.7", ep, "Android TV"},
		{"the next title, not told by the box yet", "Gordo", "203.0.113.7", other, "Android TV"},
		{"another player behind the same VPN", "Phone", "203.0.113.7", other, ""},
	} {
		if got := box(c.device, c.addr, c.it); got != c.want {
			t.Errorf("%s: %q, want %q", c.what, got, c.want)
		}
	}
}
