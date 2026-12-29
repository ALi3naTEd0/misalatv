package engine

import (
	"testing"
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/model"
)

// noTitle plays from..to in an app that says no titles, its place following
// the clock from start.
func (r *rig) noTitle(from, to, start int) *model.Session {
	r.t.Helper()
	var s *model.Session
	for sec := from; sec <= to; sec += 5 {
		s = r.at(sec, model.StatePlaying, netflix, pos(time.Duration(start+sec-from)*time.Second))
	}
	return s
}

// gone is what the app on the box reports with every player down.
func (r *rig) gone(from, to int) {
	r.t.Helper()
	for sec := from; sec <= to; sec += 5 {
		r.at(sec, model.StateIdle, "")
	}
}

// 2026-12-28: an episode paused at 25 min of 43, back to the profiles, and
// 25 s later another profile's title, first at zero, then at 47 min. When
// that one ended, another started. None of it is the first profile's show.
func TestAnotherTitleAfterThePlayerWentAway(t *testing.T) {
	r := autoplayRig(t)
	s := r.noTitle(0, 60, 0)
	r.identify(s.ID, episode(1, 43, false))
	r.noTitle(65, 1500, 65)
	r.at(1505, model.StatePaused, netflix, pos(1500*time.Second))
	r.gone(1530, 1550)
	r.noTitle(1555, 1565, 0)
	r.noTitle(1570, 2170, 47*60)
	r.gone(2175, 2180)
	r.noTitle(2185, 2400, 0)

	ss := r.wantSessions(3)
	if ss[0].Open || ss[0].Position == nil || *ss[0].Position > 1500*time.Second {
		t.Errorf("the episode: open=%v furthest %v, want closed at 25 min", ss[0].Open, ss[0].Position)
	}
	for _, s := range ss[1:] {
		if its, _ := r.st.Items(r.ctx, s.ID); len(its) != 0 || s.AutoNextFrom != nil {
			t.Errorf("session %d took the show's name: %+v", s.ID, its)
		}
	}
}

// The same title goes on where it was: at once, or after it said zero while
// it loaded.
func TestSameTitleAfterThePlayerWentAway(t *testing.T) {
	for name, loading := range map[string]bool{"at once": false, "zero while loading": true} {
		t.Run(name, func(t *testing.T) {
			r := autoplayRig(t)
			s := r.noTitle(0, 60, 0)
			r.identify(s.ID, episode(1, 43, false))
			r.noTitle(65, 1500, 65)
			r.gone(1505, 1525)
			if loading {
				r.noTitle(1530, 1540, 0)
			}
			r.noTitle(1545, 1800, 1495)
			if ss := r.wantSessions(1); !ss[0].Open || ss[0].ID != s.ID || ss[0].Position == nil || *ss[0].Position < 1700*time.Second {
				t.Errorf("session %+v", ss[0])
			}
		})
	}
}

// The next episode by itself, its player down for a moment between the two,
// is still the next one; after a while in the menus it is not taken for it.
func TestNextEpisodeAfterThePlayerWentAway(t *testing.T) {
	for name, c := range map[string]struct {
		gap  int
		next bool
	}{"autoplay": {5, true}, "menus": {40, false}} {
		t.Run(name, func(t *testing.T) {
			r := autoplayRig(t)
			s := r.noTitle(0, 60, 0)
			r.identify(s.ID, episode(1, 30, false))
			r.noTitle(65, 1750, 65)
			r.gone(1755, 1755+c.gap-5)
			r.noTitle(1755+c.gap, 1950, 0)
			ss := r.wantSessions(2)
			if got := ss[1].AutoNextFrom != nil; got != c.next {
				t.Errorf("next episode: %v, want %v", got, c.next)
			}
		})
	}
}

// The network dropped: the box was not read, which says nothing about it.
func TestBoxNotReadIsNotAnotherTitle(t *testing.T) {
	r := autoplayRig(t)
	s := r.noTitle(0, 60, 0)
	r.identify(s.ID, episode(1, 43, false))
	r.noTitle(65, 900, 65)
	r.at(905, model.StateOff, "")
	r.noTitle(935, 1000, 1200) // moved on meanwhile
	r.wantSessions(1)
}
