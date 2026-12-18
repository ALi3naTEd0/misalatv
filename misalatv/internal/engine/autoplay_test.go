package engine

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/model"
	"github.com/ALi3naTEd0/misalatv/internal/store"
)

func episode(n, runtime int, estimated bool) model.Item {
	return model.Item{Identity: model.Identity{Kind: model.KindEpisode, Title: "The Curse", TMDB: 114655, Season: 1, Episode: n},
		RuntimeMinutes: runtime, RuntimeEstimated: estimated}
}

// autoplayRig is an Android TV box whose tracker knows the next episode.
func autoplayRig(t *testing.T) *rig {
	r := newRig(t, true)
	r.tr.Sinks = []string{"trakt"}
	r.tr.Next = func(_ context.Context, cur model.Item) (model.Item, error) {
		return episode(cur.Episode+1, 30, false), nil
	}
	return r
}

// playAt plays from..to with the real position following the clock from start.
func (r *rig) playPos(from, to, start int) *model.Session {
	r.t.Helper()
	var s *model.Session
	for sec := from; sec <= to; sec += 5 {
		s = r.at(sec, model.StatePlaying, netflix, media("The Curse"), pos(time.Duration(start+sec-from)*time.Second))
	}
	return s
}

func (r *rig) identify(sid int64, it model.Item) {
	r.t.Helper()
	if err := r.st.Identify(r.ctx, sid, []model.Item{it}, []string{"trakt"}, t0); err != nil {
		r.t.Fatal(err)
	}
}

func TestAutoplaySplitsOntoNextEpisode(t *testing.T) {
	r := autoplayRig(t)
	s := r.playPos(0, 60, 0)
	r.identify(s.ID, episode(1, 30, false))
	r.playPos(65, 1700, 65) // up to 28 min of a 30 min episode
	next := r.playPos(1705, 1800, 8)

	ss := r.wantSessions(2)
	first, second := ss[0], ss[1]
	if first.Open || second.ID != next.ID || !second.Open {
		t.Fatalf("first open=%v, second %d open=%v", first.Open, second.ID, second.Open)
	}
	if second.AutoNextFrom == nil || *second.AutoNextFrom != first.ID {
		t.Errorf("auto_next_from %v, want %d", second.AutoNextFrom, first.ID)
	}
	its, _ := r.st.Items(r.ctx, second.ID)
	if len(its) != 1 || its[0].Episode != 2 {
		t.Fatalf("next session items %+v", its)
	}
	if d, err := r.st.DeliveryOf(r.ctx, its[0].ID, "trakt"); err != nil || d.Status != model.Pending {
		t.Errorf("next episode delivery %+v %v", d, err)
	}
	if second.Played < 90*time.Second || first.Played > 1700*time.Second {
		t.Errorf("played: first %v, second %v", first.Played, second.Played)
	}
	if r.events[len(r.events)-1].Kind != AutoNext {
		t.Errorf("last event %+v, want next", r.events[len(r.events)-1])
	}

	// Undo: it was the same episode from the start; the time goes back.
	prev, err := r.st.UndoNext(r.ctx, second.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !prev.Open || prev.Played < first.Played+90*time.Second {
		t.Errorf("after undo: open=%v played %v", prev.Open, prev.Played)
	}
	r.wantSessions(1)
	if _, err := r.st.UndoNext(r.ctx, prev.ID); !errors.Is(err, store.ErrNotAutoSplit) {
		t.Errorf("undo of a session that was not split: %v", err)
	}
}

func TestAutoplayNeedsRealWatching(t *testing.T) {
	for name, c := range map[string]struct {
		item       model.Item
		watchUntil int // last second played before the jump
		jumpTo     int
	}{
		"not past 80 %":       {episode(1, 30, false), 1300, 5},
		"estimated, short":    {episode(1, 30, true), 800, 5},
		"unknown, short":      {episode(1, 0, false), 800, 5},
		"movie":               {model.Item{Identity: model.Identity{Kind: model.KindMovie, Title: "M", TMDB: 1}, RuntimeMinutes: 30}, 1700, 5},
		"restart not at zero": {episode(1, 30, false), 1700, 400},
	} {
		t.Run(name, func(t *testing.T) {
			r := autoplayRig(t)
			s := r.playPos(0, 60, 0)
			r.identify(s.ID, c.item)
			r.playPos(65, c.watchUntil, 65)
			r.playPos(c.watchUntil+5, c.watchUntil+60, c.jumpTo)
			r.wantSessions(1)
		})
	}
}

// No length anywhere (a show new on Disney+): played straight through past
// a quarter hour, then back to zero, is the next episode.
func TestAutoplayUnknownRuntime(t *testing.T) {
	r := autoplayRig(t)
	s := r.playPos(0, 60, 0)
	r.identify(s.ID, episode(1, 0, false))
	r.playPos(65, 2400, 65)
	r.playPos(2405, 2460, 5)
	ss := r.wantSessions(2)
	if ss[1].AutoNextFrom == nil || *ss[1].AutoNextFrom != ss[0].ID {
		t.Fatalf("not split: %+v", ss[1])
	}
}

// Disney+ shows a paused "next episode" screen that already reports the
// next one's start: the jump back from the end is still the next episode.
func TestAutoplayThroughPausedScreen(t *testing.T) {
	r := autoplayRig(t)
	s := r.playPos(0, 60, 0)
	r.identify(s.ID, episode(1, 30, false))
	r.playPos(65, 1700, 65)
	for sec := 1705; sec <= 1720; sec += 5 {
		r.at(sec, model.StatePaused, netflix, media("The Curse"), pos(0))
	}
	r.playPos(1725, 1800, 0)
	ss := r.wantSessions(2)
	if ss[1].AutoNextFrom == nil || *ss[1].AutoNextFrom != ss[0].ID {
		t.Fatalf("not split: %+v", ss[1])
	}
}

// MiSalaTV restarted while the next-episode screen showed the next one's
// start: the furthest point still says the episode ended.
func TestAutoplayAfterRestartOnPausedScreen(t *testing.T) {
	r := autoplayRig(t)
	s := r.playPos(0, 60, 0)
	r.identify(s.ID, episode(1, 30, false))
	r.playPos(65, 1700, 65)
	r.at(1705, model.StatePaused, netflix, media("The Curse"), pos(0))
	next := r.tr.Next
	r.restart(t0.Add(1710 * time.Second))
	r.tr.Next, r.tr.Sinks = next, []string{"trakt"}
	r.playPos(1715, 1800, 0)
	ss := r.wantSessions(2)
	if ss[1].AutoNextFrom == nil || *ss[1].AutoNextFrom != ss[0].ID {
		t.Fatalf("not split: %+v", ss[1])
	}
}

// A guessed E1 that ended at 23 min, where only E3 (24 min) fits: it was E3,
// and the next one is E4.
func TestAutoplayFitsGuess(t *testing.T) {
	r := autoplayRig(t)
	r.tr.Fit = func(_ context.Context, cur model.Item, ended time.Duration) (model.Item, bool) {
		if ended > 22*time.Minute && ended < 25*time.Minute {
			return episode(3, 24, false), true
		}
		return model.Item{}, false
	}
	s := r.playPos(0, 60, 0)
	guess := episode(1, 45, false)
	guess.Guessed = true
	r.identify(s.ID, guess)
	r.playPos(65, 1380, 65) // 23 min: under 80 % of the guess's 45
	r.playPos(1385, 1440, 5)
	ss := r.wantSessions(2)
	first, _ := r.st.Items(r.ctx, ss[0].ID)
	next, _ := r.st.Items(r.ctx, ss[1].ID)
	if len(first) != 1 || first[0].Episode != 3 || !first[0].Guessed {
		t.Errorf("first: %+v", first)
	}
	if len(next) != 1 || next[0].Episode != 4 {
		t.Errorf("next: %+v", next)
	}
}

// Netflix went back to an earlier episode while you were away and you
// skipped to its end: little was played, so that is not this one finishing.
func TestAutoplayIgnoresSkipToEnd(t *testing.T) {
	r := autoplayRig(t)
	s := r.playPos(0, 60, 0)
	r.identify(s.ID, episode(1, 30, false))
	r.playPos(65, 120, 1600) // seeked near the end: 2 min played in total
	r.playPos(125, 200, 5)
	r.wantSessions(1)
}

func TestAutoplayWithoutNextEpisodeKeepsSession(t *testing.T) {
	r := autoplayRig(t)
	r.tr.Next = func(context.Context, model.Item) (model.Item, error) { return model.Item{}, errors.New("TMDB down") }
	s := r.playPos(0, 60, 0)
	r.identify(s.ID, episode(1, 30, false))
	r.playPos(65, 1700, 65)
	r.playPos(1705, 1800, 8)
	if ss := r.wantSessions(1); !ss[0].Open {
		t.Error("session closed although the split failed")
	}
}

// The episode picked up again near its end (an earlier session had most of
// it): playing on to the next episode still splits.
func TestAutoplayAfterPickingUpAgain(t *testing.T) {
	r := autoplayRig(t)
	s := r.playPos(0, 60, 1500) // resumes at 25 min of a 30 min episode
	r.identify(s.ID, episode(1, 30, false))
	r.playPos(65, 300, 1565) // plays on to ~29:55
	r.playPos(305, 400, 5)   // the next one starts
	ss := r.wantSessions(2)
	if ss[1].AutoNextFrom == nil {
		t.Error("no split after picking the episode up again")
	}
}

// Plezy, 2026-12-11: the next episode's title came first, still with the
// place of the one before, then its own from zero. That is the start of this
// episode, not the one after it, and it got no further than its own start.
func TestAutoplayIgnoresLeftoverPosition(t *testing.T) {
	r := autoplayRig(t)
	s := r.at(0, model.StatePlaying, netflix, media("The Curse"), pos(1750*time.Second))
	r.identify(s.ID, episode(3, 30, false))
	s = r.playPos(1, 120, 0)
	ss := r.wantSessions(1)
	if ss[0].AutoNextFrom != nil {
		t.Fatal("split onto the episode after")
	}
	if s.Position == nil || *s.Position > 3*time.Minute {
		t.Errorf("furthest point %v, want this episode's own", s.Position)
	}
}

// The app's title still names this episode: back at the start is watching it
// again, not the next one.
func TestAutoplayBelievesTheTitle(t *testing.T) {
	r := autoplayRig(t)
	it := episode(1, 30, false)
	it.EpisodeTitle = "Land of Enchantment"
	named := func(o *model.Observation) {
		o.Hint = model.Hint{Title: "Land of Enchantment", Subtitle: "The Curse • S1 E1"}
	}
	var s *model.Session
	for sec := 0; sec <= 1800; sec += 5 {
		at := sec
		if sec > 1700 {
			at = sec - 1700
		}
		s = r.at(sec, model.StatePlaying, netflix, media("Land of Enchantment"), named, pos(time.Duration(at)*time.Second))
		if sec == 0 {
			r.identify(s.ID, it)
		}
	}
	r.wantSessions(1)
}

// "Water / Infamia" went back to its start near its end: still "Water",
// though TMDB calls that episode "Agua" (2026-12-18). With only the show's
// name and the season, the next one is still seen.
func TestAutoplaySameTitleIsTheSameEpisode(t *testing.T) {
	for sub, sessions := range map[string]int{"Infamia": 1, "Temporada 1": 2, "": 2} {
		r := autoplayRig(t)
		it := episode(1, 30, false)
		it.EpisodeTitle = "Agua"
		named := func(o *model.Observation) { o.Hint = model.Hint{Title: "Water", Subtitle: sub} }
		for sec := 0; sec <= 1800; sec += 5 {
			at := sec
			if sec > 1700 {
				at = sec - 1700
			}
			s := r.at(sec, model.StatePlaying, netflix, media("Water"), named, pos(time.Duration(at)*time.Second))
			if sec == 0 {
				r.identify(s.ID, it)
			}
		}
		r.wantSessions(sessions)
	}
}
