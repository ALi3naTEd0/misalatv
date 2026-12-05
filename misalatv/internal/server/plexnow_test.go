package server

import (
	"testing"
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/model"
	"github.com/ALi3naTEd0/misalatv/internal/source/plex"
)

func TestPlexEnded(t *testing.T) {
	d := 90 * time.Minute
	cases := []struct {
		state model.PlayState
		off   time.Duration
		want  bool
	}{
		{model.StatePaused, d, true},                   // left paused after the credits
		{model.StatePaused, d - 30*time.Second, true},  // the last seconds
		{model.StatePaused, d - 10*time.Minute, false}, // paused in the credits, may go on
		{model.StatePaused, 20 * time.Minute, false},
		{model.StatePlaying, d, false},
	}
	for _, c := range cases {
		if got := plexEnded(plex.Now{State: c.state, Offset: c.off, Duration: d}); got != c.want {
			t.Errorf("%v at %v: got %v, want %v", c.state, c.off, got, c.want)
		}
	}
	if plexEnded(plex.Now{State: model.StatePaused}) {
		t.Error("no duration: cannot tell the end")
	}
}
