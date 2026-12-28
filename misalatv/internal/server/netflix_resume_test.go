package server

import (
	"context"
	"io"
	"log/slog"
	"path/filepath"
	"testing"
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/config"
	"github.com/ALi3naTEd0/misalatv/internal/model"
	"github.com/ALi3naTEd0/misalatv/internal/store"
)

// A film left half-watched weeks ago, with other titles watched since and
// on another TV, is recognized when it is picked up where it stopped; two
// titles stopped at that minute are left for the picker.
func TestNetflixResumeAfterOtherTitles(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(ctx, filepath.Join(t.TempDir(), "c.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	tvA, _ := st.EnsureDevice(ctx, store.LocalUserID, "androidtv", "Living room", "")
	tvB, _ := st.EnsureDevice(ctx, store.LocalUserID, "tvapp", "Bedroom", "")
	app := model.App{ID: "com.netflix.ninja", Name: "Netflix"}
	now := time.Now()
	add := func(dev int64, start time.Time, played, pos time.Duration, title string, tmdb int) *model.Session {
		s, err := st.StartSession(ctx, dev, app, "", start)
		if err != nil {
			t.Fatal(err)
		}
		st.Touch(ctx, s.ID, start.Add(played), played, true)
		st.SetPosition(ctx, s.ID, pos)
		st.CloseSession(ctx, s.ID, time.Minute, time.Minute)
		if title != "" {
			if err := st.Identify(ctx, s.ID, []model.Item{{Identity: model.Identity{Kind: model.KindMovie, Title: title, TMDB: tmdb}}}, nil, now); err != nil {
				t.Fatal(err)
			}
		}
		s, _ = st.Session(ctx, s.ID)
		return s
	}
	add(tvB, now.Add(-30*24*time.Hour), 51*time.Minute, 51*time.Minute, "Marcos", 1)   // left at 51 a month ago
	add(tvA, now.Add(-10*24*time.Hour), 30*time.Minute, 30*time.Minute, "Other", 2)    // something else since
	add(tvA, now.Add(-2*24*time.Hour), 90*time.Minute, 120*time.Minute, "Finished", 3) // and another
	resumed := add(tvA, now.Add(-20*time.Minute), 19*time.Minute, 71*time.Minute, "", 0)

	s := &Server{Store: st, Config: &config.Config{}, Log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	if n, err := s.netflixResumes(ctx, nil, []*model.Session{resumed}, map[int64]bool{}, nil); err != nil || n != 1 {
		t.Fatalf("identified %d, err %v", n, err)
	}
	items, _ := st.Items(ctx, resumed.ID)
	if len(items) != 1 || items[0].Title != "Marcos" {
		t.Fatalf("items %+v", items)
	}

	// Another film also stopped at 53: no way to tell which one this is.
	add(tvA, now.Add(-5*24*time.Hour), 53*time.Minute, 53*time.Minute, "Lookalike", 4)
	again := add(tvA, now.Add(-15*time.Minute), 10*time.Minute, 62*time.Minute, "", 0)
	if n, _ := s.netflixResumes(ctx, nil, []*model.Session{again}, map[int64]bool{}, nil); n != 0 {
		t.Error("guessed between two titles stopped at the same minute")
	}
}
