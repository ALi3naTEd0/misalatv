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
	"github.com/ALi3naTEd0/misalatv/internal/source/jellyfin"
	"github.com/ALi3naTEd0/misalatv/internal/source/kodi"
	"github.com/ALi3naTEd0/misalatv/internal/store"
)

// Kodi on the box is the box's session, told by Kodi: one session, not two.
func TestKodiOnTheBoxIsTheBoxs(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(ctx, filepath.Join(t.TempDir(), "c.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	now := time.Now()
	id, _ := st.EnsureDevice(ctx, store.LocalUserID, "androidtv", "TV", "")
	tr, err := engine.NewTracker(ctx, st, engine.Device{ID: id, TitleMediaIDs: true}, engine.Config{}, now, log)
	if err != nil {
		t.Fatal(err)
	}
	s := &Server{Store: st, Log: log, Config: &config.Config{Devices: []config.Device{
		{Kind: "androidtv", Name: "TV", Host: "192.168.1.249:5555"}, {Kind: "kodi", Name: "Kodi", Host: "192.168.1.249:8080"}}}}
	s.trackers = []deviceTracker{{id: id, kind: "androidtv", host: "192.168.1.249", tr: tr}}

	pos := 90 * time.Second
	played := model.Observation{DeviceID: 99, At: now, State: model.StatePlaying, App: kodi.App, MediaID: "/m/303.mkv",
		Hint: model.Hint{Title: "303 (2018)"}, Position: &pos}
	if o := s.toBox(played, "192.168.1.249"); o.State != model.StateIdle {
		t.Fatalf("Kodi at the box's address records nothing itself: %+v", o)
	}
	if o := s.toBox(played, "192.168.1.50"); o.State != model.StatePlaying {
		t.Fatalf("a Kodi elsewhere records its own: %+v", o)
	}

	box := s.fromApp(model.Observation{DeviceID: id, At: now, State: model.StatePlaying,
		App: model.App{ID: "org.xbmc.kodi", Name: "Kodi"}, MediaID: "303.2018.1080p.mkv", Hint: model.Hint{Title: "303.2018.1080p.mkv"}})
	if box.App != kodi.App || box.MediaID != "/m/303.mkv" || box.Hint.Title != "303 (2018)" || box.Position == nil {
		t.Fatalf("the box takes what Kodi says: %+v", box)
	}
	if _, err := tr.Observe(ctx, box); err != nil {
		t.Fatal(err)
	}

	// Emby is not set up: its box app stays as it is.
	emby := s.fromApp(model.Observation{App: model.App{ID: "tv.emby.embyatv", Name: "Embyatv"}})
	if emby.App.ID != "tv.emby.embyatv" {
		t.Fatalf("%+v", emby.App)
	}
	// Jellyfin plays where the box has its app open: the box's then too.
	s.Config.Devices = append(s.Config.Devices, config.Device{Kind: "jellyfin", Name: "Jellyfin"})
	if o := s.toBox(model.Observation{State: model.StatePlaying, App: jellyfin.App}, ""); o.State != model.StatePlaying {
		t.Fatalf("Jellyfin on a phone records its own: %+v", o)
	}
	if _, err := tr.Observe(ctx, s.fromApp(model.Observation{DeviceID: id, At: now.Add(5 * time.Second), State: model.StatePlaying,
		App: model.App{ID: "org.jellyfin.androidtv", Name: "Jellyfin"}, Hint: model.Hint{Title: "x"}})); err != nil {
		t.Fatal(err)
	}
	if o := s.toBox(model.Observation{State: model.StatePlaying, App: jellyfin.App}, ""); o.State != model.StateIdle {
		t.Fatalf("Jellyfin open on the box: %+v", o)
	}
}
