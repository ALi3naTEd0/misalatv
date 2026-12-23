package androidtv

import (
	"testing"

	"github.com/ALi3naTEd0/misalatv/internal/model"
)

// YouTube on the phone, put aside 36 s into a video, says for ever that it
// plays there: after half a minute that is a pause.
func TestAPlayerThatStandsStillIsPaused(t *testing.T) {
	const youtube = "com.google.android.youtube"
	at := func(r *reader, up float64, s Session) model.PlayState {
		s.Package, s.Title = youtube, "OLIVIA"
		var o model.Observation
		smp := applySnapshot(Snapshot{Awake: true, UptimeMS: up, Sessions: []Session{s}}, &o)
		r.rebase(&o, smp)
		r.dropStuck(&o, smp)
		return o.State
	}
	for name, c := range map[string]struct {
		s    Session
		want model.PlayState // half a minute later
	}{
		"loading":                 {Session{State: 6, Position: 36_000, Actions: 895}, model.StatePaused},
		"playing at speed 0":      {Session{State: 3, Position: 36_000, Actions: 895}, model.StatePaused},
		"in an ad":                {Session{State: 3, Position: 36_000, Actions: 639}, model.StatePlaying},
		"playing":                 {Session{State: 3, Position: 36_000, Speed: 1, Actions: 895}, model.StatePlaying},
		"playing, gives no place": {Session{State: 3, Position: 0, Actions: 895}, model.StatePlaying},
	} {
		r := &reader{}
		if got := at(r, 100_000, c.s); got != model.StatePlaying {
			t.Errorf("%s, first read: %v", name, got)
		}
		if got := at(r, 110_000, c.s); got != model.StatePlaying {
			t.Errorf("%s, 10 s on: %v", name, got)
		}
		if got := at(r, 131_000, c.s); got != c.want {
			t.Errorf("%s, 31 s on: %v, want %v", name, got, c.want)
		}
		c.s.Position += 5_000 // it moves again
		if got := at(r, 136_000, c.s); got != model.StatePlaying {
			t.Errorf("%s, moving again: %v", name, got)
		}
	}
}
