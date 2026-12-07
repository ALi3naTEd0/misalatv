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
	"github.com/ALi3naTEd0/misalatv/internal/store"
)

// A browser tab left paused does not hide what plays on the TV, whichever
// comes first; a pause shows only while nothing plays.
func TestDiscordPrefersPlaying(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(ctx, filepath.Join(t.TempDir(), "c.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	now := time.Now()
	track := func(kind, name string, app model.App, title string, state model.PlayState) deviceTracker {
		id, _ := st.EnsureDevice(ctx, store.LocalUserID, kind, name, "")
		tr, err := engine.NewTracker(ctx, st, engine.Device{ID: id, TitleMediaIDs: true}, engine.Config{}, now, log)
		if err != nil {
			t.Fatal(err)
		}
		pos := time.Minute
		for i := 0; i < 4; i++ {
			at := model.StatePlaying // it played, then (for the browser) paused
			if i == 3 {
				at = state
			}
			if _, err := tr.Observe(ctx, model.Observation{DeviceID: id, At: now.Add(time.Duration(i) * 5 * time.Second),
				State: at, App: app, Hint: model.Hint{Title: title}, Position: &pos}); err != nil {
				t.Fatal(err)
			}
		}
		return deviceTracker{id: id, kind: kind, name: name, tr: tr}
	}
	web := track("browser", "Chrome", model.App{ID: "web.usanetwork", Name: "USA Network"}, "The Boy on the Milk Carton", model.StatePaused)
	tv := track("androidtv", "TV", model.App{ID: "com.netflix.ninja", Name: "Netflix"}, "Dark", model.StatePlaying)
	s := &Server{Store: st, Config: &config.Config{}, Log: log}

	for _, order := range [][]deviceTracker{{web, tv}, {tv, web}} {
		if n := s.nowPlaying(ctx, order, nil); n == nil || n.App.ID != "com.netflix.ninja" {
			t.Fatalf("%+v", n)
		}
	}
	if n := s.nowPlaying(ctx, []deviceTracker{web}, nil); n == nil || n.State != model.StatePaused {
		t.Fatalf("alone, the pause shows: %+v", n)
	}
}
