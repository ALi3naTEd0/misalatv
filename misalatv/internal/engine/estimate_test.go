package engine

import (
	"testing"
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/model"
)

func elapsed(d time.Duration) obsOpt { return func(o *model.Observation) { o.Elapsed = &d } }

// Prime played An Honest Liar saying nothing (2026-12-22): the place shown is
// where it was left the last time plus what has played, and never counts.
func TestEstimatesThePlaceOfAnAppThatDoesNotSay(t *testing.T) {
	r := newRig(t, false)
	film := model.Item{Identity: model.Identity{Kind: model.KindMovie, Title: "An Honest Liar", TMDB: 262481}, RuntimeMinutes: 90}
	first := r.play(0, 180, netflix, pos(17*time.Minute))
	r.film(first.ID, film)
	r.at(200, model.StateOff, "")
	r.at(2000, model.StateOff, "")
	r.wantSessions(1)

	// noticed 10 minutes after it began; not identified yet: no place
	s := r.play(8000, 8060, netflix, elapsed(11*time.Minute))
	if s.LivePosition != nil {
		t.Fatalf("a place before knowing the title: %v", *s.LivePosition)
	}
	r.film(s.ID, film)
	s = r.play(8065, 8125, netflix, elapsed(12*time.Minute))
	if s.LivePosition == nil || (*s.LivePosition-30*time.Minute).Abs() > 10*time.Second {
		t.Fatalf("live %v, want about 30 min", s.LivePosition)
	}
	if s.Position != nil {
		t.Errorf("an estimate counted as the furthest point: %v", *s.Position)
	}
	// the app says where it is: that is what counts, and nothing is split
	s = r.play(8130, 8140, netflix, pos(5*time.Minute))
	if s.LivePosition == nil || *s.LivePosition != 5*time.Minute || s.Position == nil {
		t.Errorf("its own place: live %v furthest %v", s.LivePosition, s.Position)
	}
	r.wantSessions(2)
}

// Sound that goes back into the viewing before is not this title's.
func TestEstimateLeavesOutSoundFromBefore(t *testing.T) {
	r := newRig(t, false)
	r.film(r.play(0, 600, netflix, pos(time.Minute)).ID, model.Item{Identity: model.Identity{Kind: model.KindMovie, Title: "Sintel", TMDB: 45745}, RuntimeMinutes: 15})
	r.at(605, model.StateOff, "")
	r.at(1000, model.StateOff, "")
	s := r.play(1200, 1260, youtube, elapsed(50*time.Minute))
	r.film(s.ID, model.Item{Identity: model.Identity{Kind: model.KindMovie, Title: "Tears of Steel", TMDB: 133701}, RuntimeMinutes: 90})
	s = r.play(1265, 1325, youtube, elapsed(52*time.Minute))
	if s.LivePosition == nil || *s.LivePosition > 3*time.Minute {
		t.Errorf("live %v, want what this session played", s.LivePosition)
	}
}

// A restart of over a minute closed the session; the film's sound never
// stopped, so it goes on in the same one, with its title and its place.
func TestSamePlaybackGoesOnAfterItWasLost(t *testing.T) {
	r := newRig(t, false)
	film := model.Item{Identity: model.Identity{Kind: model.KindMovie, Title: "An Honest Liar", TMDB: 262481}, RuntimeMinutes: 90}
	s := r.play(1000, 1600, netflix, elapsed(20*time.Minute))
	r.film(s.ID, film)
	r.at(1605, model.StateOff, "")
	r.at(1700, model.StateOff, "")
	again := r.play(1705, 1715, netflix, elapsed(32*time.Minute))
	if again.ID != s.ID {
		t.Fatalf("opened %d, want %d to go on", again.ID, s.ID)
	}
	if again.LivePosition == nil || (*again.LivePosition-32*time.Minute).Abs() > 15*time.Second {
		t.Errorf("live %v, want about 32 min", again.LivePosition)
	}
	r.at(1720, model.StateOff, "")
	r.at(1900, model.StateOff, "")
	// sound that began after it ended is a playback of its own, and picks the
	// title up where the time played left it
	next := r.play(1910, 1920, netflix, elapsed(100*time.Second))
	if next.ID == s.ID {
		t.Fatal("another playback went on in the old session")
	}
	r.film(next.ID, film)
	next = r.play(1925, 1935, netflix, elapsed(110*time.Second))
	if next.LivePosition == nil || (*next.LivePosition-12*time.Minute).Abs() > 30*time.Second {
		t.Errorf("live %v, want about 12 min", next.LivePosition)
	}
}

// Ads play in the film's own sound: they do not move the place on, and an
// estimate that runs past the film's length is dropped (2026-12-22).
func TestEstimateLeavesOutAds(t *testing.T) {
	r := newRig(t, false)
	film := model.Item{Identity: model.Identity{Kind: model.KindMovie, Title: "An Honest Liar", TMDB: 262481}, RuntimeMinutes: 90}
	ads := func(total time.Duration, now bool) obsOpt {
		return func(o *model.Observation) { o.AdTime, o.Ad = total, now }
	}
	s := r.play(0, 60, netflix, elapsed(30*time.Minute))
	r.film(s.ID, film)
	s = r.play(65, 70, netflix, elapsed(30*time.Minute), ads(4*time.Minute, false))
	if s.LivePosition == nil || (*s.LivePosition-26*time.Minute).Abs() > 15*time.Second {
		t.Fatalf("live %v, want about 26 min", s.LivePosition)
	}
	was := *s.LivePosition
	s = r.play(75, 200, netflix, elapsed(32*time.Minute), ads(6*time.Minute, true))
	if s.LivePosition == nil || (*s.LivePosition-was).Abs() > 10*time.Second {
		t.Errorf("live %v after ads, want it still at %v", s.LivePosition, was)
	}
	s = r.play(205, 205+65*60, netflix, elapsed(97*time.Minute), ads(6*time.Minute, false))
	if s.LivePosition != nil {
		t.Errorf("live %v past the film's length", *s.LivePosition)
	}
	if s.Position != nil {
		t.Errorf("an estimate counted: %v", *s.Position)
	}
}

func (r *rig) film(id int64, it model.Item) {
	r.t.Helper()
	if err := r.st.Identify(r.ctx, id, []model.Item{it}, nil, t0); err != nil {
		r.t.Fatal(err)
	}
}
