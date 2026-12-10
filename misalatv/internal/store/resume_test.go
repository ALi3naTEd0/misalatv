package store

import (
	"context"
	"testing"
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/model"
)

// An earlier viewing of the same episode says where the next one picks up.
func TestResumePoint(t *testing.T) {
	s, ctx := openTemp(t), context.Background()
	ph, _ := s.EnsureDevice(ctx, LocalUserID, "phoneapp", "Phone", "app:1")
	ep := model.Identity{Kind: model.KindEpisode, Title: "The Office", Season: 1, Episode: 1, TMDB: 2316}
	view := func(at time.Time, played time.Duration) {
		sess, _ := s.StartSession(ctx, ph, model.App{ID: "com.amazon.avod.thirdpartyclient", Name: "Prime Video"}, "", at)
		s.Touch(ctx, sess.ID, at.Add(played), played, true)
		s.CloseSession(ctx, sess.ID, 0, 0)
		s.Identify(ctx, sess.ID, []model.Item{{Identity: ep, RuntimeMinutes: 29}}, sinks, now)
	}
	got := func() time.Duration {
		d, err := s.ResumePoint(ctx, LocalUserID, model.KindEpisode, 2316, 1, 1, now)
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	if d := got(); d != 0 {
		t.Errorf("no earlier viewing: %v", d)
	}
	view(now.Add(-3*time.Hour), 8*time.Minute)
	if d := got(); d != 8*time.Minute {
		t.Errorf("after 8 min watched: %v", d)
	}
	view(now.Add(-time.Hour), 27*time.Minute) // finished: starts over
	if d := got(); d != 0 {
		t.Errorf("after finishing: %v", d)
	}
}
