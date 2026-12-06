package store

import (
	"context"
	"testing"
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/model"
	"github.com/ALi3naTEd0/misalatv/internal/source"
)

// Plex watched on the box: Plex's history joins the box's session instead
// of adding a second viewing, and gives it its exact IDs.
func TestAttachPlay(t *testing.T) {
	s, ctx := openTemp(t), context.Background()
	box, _ := s.EnsureDevice(ctx, LocalUserID, "androidtv", "Mi Box", "box")
	px, _ := s.EnsureDevice(ctx, LocalUserID, "plex", "Plex", "http://127.0.0.1:32400")
	sess, err := s.StartSession(ctx, box, model.App{ID: "com.plexapp.android", Name: "Plex"}, "Sugarwood", now.Add(-70*time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	s.Touch(ctx, sess.ID, now.Add(-2*time.Minute), 68*time.Minute, true)
	s.CloseSession(ctx, sess.ID, 0, 0)
	// the box's guess, wrong
	s.Identify(ctx, sess.ID, []model.Item{{Identity: model.Identity{Kind: model.KindMovie, Title: "Sugarwood", TMDB: 5}}}, sinks, now)

	p := source.Play{SourceKey: "/status/sessions/history/7", DeviceID: px, StartedAt: now.Add(-60 * time.Minute), EndedAt: now.Add(-5 * time.Minute),
		Identity: model.Identity{Kind: model.KindEpisode, Title: "Ozark", Season: 1, Episode: 2, TMDB: 69740}}
	joined, err := s.AttachPlay(ctx, p, "com.plexapp.android", sinks, now)
	if err != nil || !joined {
		t.Fatalf("joined %v err %v", joined, err)
	}
	if its := items(t, s, sess.ID); len(its) != 1 || its[0].TMDB != 69740 || its[0].Episode != 2 {
		t.Errorf("items %+v", its)
	}
	// the next import sees it as done: no second session
	if again, err := s.AttachPlay(ctx, p, "com.plexapp.android", sinks, now); err != nil || !again {
		t.Errorf("again %v %v", again, err)
	}
	if added, _ := s.AddPlay(ctx, p, "plex", "Plex", sinks, now); added {
		t.Error("the play was added as a second viewing")
	}
	// watched on the phone: no box session near it, so it is added as before
	far := source.Play{SourceKey: "/status/sessions/history/8", DeviceID: px, StartedAt: now.Add(-5 * time.Hour), EndedAt: now.Add(-4 * time.Hour),
		Identity: model.Identity{Kind: model.KindMovie, Title: "Dune", TMDB: 438631}}
	if joined, _ := s.AttachPlay(ctx, far, "com.plexapp.android", sinks, now); joined {
		t.Error("a play hours away joined the box's session")
	}
}
