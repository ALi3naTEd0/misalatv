package store

import (
	"context"
	"testing"

	"github.com/ALi3naTEd0/misalatv/internal/model"
)

func TestLiveWatchedAndPlexRuntime(t *testing.T) {
	s, ctx := openTemp(t), context.Background()
	sid := newSession(t, s)
	if err := s.Identify(ctx, sid, []model.Item{movie("Dune", 2021, 438631)}, sinks, now); err != nil {
		t.Fatal(err)
	}
	it := items(t, s, sid)[0]
	setStatus(t, s, it.ID, "simkl", model.Remove)
	if err := s.MarkWatchedLive(ctx, it.ID, "trakt", now); err != nil {
		t.Fatal(err)
	}
	s.MarkWatchedLive(ctx, it.ID, "simkl", now)
	if st := status(t, s, it.ID, "trakt"); st != model.Added {
		t.Errorf("trakt %s, want added", st)
	}
	if st := status(t, s, it.ID, "simkl"); st != model.Remove {
		t.Errorf("simkl %s, want a removal left alone", st)
	}

	if err := s.SetRuntime(ctx, it.ID, 52); err != nil {
		t.Fatal(err)
	}
	if got := items(t, s, sid)[0]; got.RuntimeMinutes != 52 || got.RuntimeEstimated {
		t.Errorf("runtime %d (estimated %v), want 52 from Plex", got.RuntimeMinutes, got.RuntimeEstimated)
	}
	s.SetRuntime(ctx, it.ID, 60) // a known one stays
	if got := items(t, s, sid)[0]; got.RuntimeMinutes != 52 {
		t.Errorf("runtime %d, want the known 52 kept", got.RuntimeMinutes)
	}
	// the player's own goes before a known one, and a listed one found later
	// does not take its place
	if err := s.SetPlayerRuntime(ctx, it.ID, 54); err != nil {
		t.Fatal(err)
	}
	s.SetRuntime(ctx, it.ID, 60)
	if got := items(t, s, sid)[0]; got.RuntimeMinutes != 54 {
		t.Errorf("runtime %d, want the player's 54", got.RuntimeMinutes)
	}
}
