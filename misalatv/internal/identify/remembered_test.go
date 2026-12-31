package identify

import (
	"context"
	"errors"
	"testing"

	"github.com/ALi3naTEd0/misalatv/internal/model"
)

// An answer is asked once, also "there is none"; a failure is asked again.
func TestRememberedAsksOnce(t *testing.T) {
	asked := map[int]int{}
	src := Remembered(RuntimeSource{Name: "TheTVDB", Get: func(_ context.Context, it model.Item) (EpisodeFacts, error) {
		asked[it.Episode]++
		switch it.Episode {
		case 1:
			return EpisodeFacts{Runtime: 42, Name: "Pilot"}, nil
		case 2:
			return EpisodeFacts{}, nil
		}
		return EpisodeFacts{}, errors.New("down")
	}})
	if src.Name != "TheTVDB" {
		t.Errorf("name %q", src.Name)
	}
	for range 3 {
		for ep := 1; ep <= 3; ep++ {
			f, err := src.Get(t.Context(), model.Item{Identity: model.Identity{TMDB: 7, Season: 1, Episode: ep}})
			if (err != nil) != (ep == 3) || (ep == 1 && f.Runtime != 42) {
				t.Errorf("episode %d: %+v %v", ep, f, err)
			}
		}
	}
	if asked[1] != 1 || asked[2] != 1 || asked[3] != 3 {
		t.Errorf("asked %v", asked)
	}
	src.Get(t.Context(), model.Item{Identity: model.Identity{TMDB: 8, Season: 1, Episode: 1}})
	if asked[1] != 2 {
		t.Error("another show got the first one's answer")
	}
}
