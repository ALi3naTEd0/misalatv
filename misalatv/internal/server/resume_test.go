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

// Prime keeps one history entry per title, at the last time it was watched:
// a session left at 30 min and picked up two days later, before the first
// was matched, lost its entry. It is the title of the session that started
// where it stopped.
func TestPositionForwards(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(ctx, filepath.Join(t.TempDir(), "c.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	tv, _ := st.EnsureDevice(ctx, store.LocalUserID, "androidtv", "TV", "")
	app := model.App{ID: "com.amazon.amazonvideo.livingroom", Name: "Prime Video"}
	now := time.Now()
	add := func(start time.Time, played, pos time.Duration, title string) *model.Session {
		s, _ := st.StartSession(ctx, tv, app, "", start)
		st.Touch(ctx, s.ID, start.Add(played), played, true)
		st.SetPosition(ctx, s.ID, pos)
		st.CloseSession(ctx, s.ID, time.Minute, time.Minute)
		if title != "" {
			st.Identify(ctx, s.ID, []model.Item{{Identity: model.Identity{Kind: model.KindEpisode, Title: title, TMDB: 7, Season: 1, Episode: 3}}}, nil, now)
		}
		s, _ = st.Session(ctx, s.ID)
		return s
	}
	first := add(now.Add(-3*24*time.Hour), 30*time.Minute, 30*time.Minute, "")
	add(now.Add(-2*24*time.Hour), 20*time.Minute, 20*time.Minute, "Something else")
	add(now.Add(-time.Hour), 25*time.Minute, 56*time.Minute, "The show") // started at 31

	s := &Server{Store: st, Config: &config.Config{}, Log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	never := func(*model.Session) bool { return false }
	used := map[int64]bool{}
	if n, err := s.identifyByPosition(ctx, []string{app.ID}, []*model.Session{first}, used, "test", never, nil); err != nil || n != 1 || !used[first.ID] {
		t.Fatalf("identified %d, err %v", n, err)
	}
	items, _ := st.Items(ctx, first.ID)
	if len(items) != 1 || items[0].Title != "The show" || items[0].Episode != 3 {
		t.Fatalf("items %+v", items)
	}

	// Watched to the end: nothing picks it up, nothing to match.
	done := add(now.Add(-5*time.Hour), 2*time.Minute, 2*time.Minute, "")
	if n, _ := s.identifyByPosition(ctx, []string{app.ID}, []*model.Session{done}, used, "test", never, nil); n != 0 {
		t.Error("matched a session that stopped in the first minutes")
	}
}
