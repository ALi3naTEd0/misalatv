package deliver

import (
	"testing"
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/model"
	"github.com/ALi3naTEd0/misalatv/internal/store"
)

func TestWatchedInOrder(t *testing.T) {
	d := &Deliverer{}
	w := func(pos, played time.Duration, guessed bool) store.Watch {
		p := pos
		return store.Watch{Session: &model.Session{Position: &p, Played: played}, DeviceKind: "androidtv",
			Items: []model.Item{{Identity: model.Identity{Kind: model.KindEpisode, TMDB: 340053, Season: 1, Episode: 1}, RuntimeMinutes: 66, Guessed: guessed}}}
	}
	if _, ok := d.WatchedInOrder(w(64*time.Minute, 65*time.Minute, true)); !ok {
		t.Error("watched from the start to the end: should go")
	}
	if _, ok := d.WatchedInOrder(w(64*time.Minute, 20*time.Minute, true)); ok {
		t.Error("jumped ahead: 44 min skipped, not the next episode watched in order")
	}
	if _, ok := d.WatchedInOrder(w(30*time.Minute, 30*time.Minute, true)); ok {
		t.Error("half of it: not watched")
	}
	if _, ok := d.WatchedInOrder(w(64*time.Minute, 65*time.Minute, false)); ok {
		t.Error("not a guess: nothing to confirm")
	}
}

// A show new on Disney+ with no length anywhere: the app going on to the
// next episode by itself is what says it was watched to the end.
func TestFollowedByNextWithoutRuntime(t *testing.T) {
	d := &Deliverer{}
	w := func(pos, played time.Duration, runtime int, guessed, next bool) store.Watch {
		p := pos
		return store.Watch{Session: &model.Session{Position: &p, Played: played}, DeviceKind: "androidtv", FollowedByNext: next,
			Items: []model.Item{{Identity: model.Identity{Kind: model.KindEpisode, TMDB: 345210, Season: 1, Episode: 1}, RuntimeMinutes: runtime, Guessed: guessed}}}
	}
	if _, ok := d.WatchedInOrder(w(42*time.Minute, 42*time.Minute, 0, true, true)); !ok {
		t.Error("guess watched from the start into the next: should be confirmed")
	}
	if _, ok := d.WatchedInOrder(w(42*time.Minute, 20*time.Minute, 0, true, true)); ok {
		t.Error("skipped ahead: not confirmed")
	}
	if _, ok := d.WatchedInOrder(w(42*time.Minute, 42*time.Minute, 0, true, false)); ok {
		t.Error("no length and no next: nothing says it ended")
	}
	if ok, _ := d.Eligible(w(42*time.Minute, 42*time.Minute, 0, false, true)); !ok {
		t.Error("followed by the next, no length: should go")
	}
	if ok, note := d.Eligible(w(42*time.Minute, 42*time.Minute, 0, false, false)); ok {
		t.Errorf("no length, no next: went (%q)", note)
	}
	if ok, _ := d.Eligible(w(20*time.Minute, 20*time.Minute, 60, false, true)); ok {
		t.Error("a known length decides: a third of it does not go, next or not")
	}
	if ok, _ := d.Eligible(w(42*time.Minute, 42*time.Minute, 0, true, true)); ok {
		t.Error("a guess still waits for its confirmation")
	}
}
