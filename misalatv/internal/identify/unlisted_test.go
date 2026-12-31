package identify

import (
	"context"
	"testing"

	"github.com/ALi3naTEd0/misalatv/internal/model"
	"github.com/ALi3naTEd0/misalatv/internal/store"
)

// Deadly Women 2.0 (2026-12-31): TMDB listed seven episodes of eight, and
// HBO's seventh was taken for TMDB's seventh, which is HBO's eighth.
func TestEpisodeTMDBDoesNotListYet(t *testing.T) {
	for name, c := range map[string]struct {
		others []string // the other source's names for 6, 7, 8…
		want   map[string]int
	}{
		"same order":          {[]string{"Liar Liar", "Toxic Love", "Devious Desires"}, map[string]int{"Devious Desires": 8, "Toxic Love": 7}},
		"the other way round": {[]string{"Liar Liar", "Devious Desires", "Toxic Love"}, map[string]int{"Devious Desires": 8, "Toxic Love": 7}},
		"nobody has it":       {[]string{"Liar Liar", "Toxic Love", "Episode 8"}, map[string]int{"Toxic Love": 7}},
		"another name there":  {[]string{"Liar Liar", "Toxic Love", "Bad Blood"}, map[string]int{"Toxic Love": 7}},
	} {
		cat := &fakeCatalog{
			titles: map[string]Title{"tv:341780": {Kind: Show, TMDB: 341780, TVDB: 485109, Title: "Deadly Women 2.0", Year: 2026,
				Seasons: []Season{{Number: 1, Episodes: 7}}}},
			seasons: map[string][]Episode{"341780:1": {{Number: 6, Name: "Liar Liar", AirDate: "2026-12-15"}, {Number: 7, Name: "Toxic Love", AirDate: "2026-12-22"}}},
		}
		id := &Identifier{Catalog: cat, EpisodeRuntimes: []RuntimeSource{{Name: "TheTVDB",
			Get: func(_ context.Context, it model.Item) (EpisodeFacts, error) {
				if i := it.Episode - 6; i >= 0 && i < len(c.others) {
					return EpisodeFacts{Runtime: 42, Name: c.others[i]}, nil
				}
				return EpisodeFacts{}, nil
			}}}}
		for ep, want := range c.want {
			it, how, err := id.episodeOf(t.Context(), store.LocalUserID, 341780, 0, 0, ep, "", ByMatch, true)
			if err != nil || it == nil || it.Season != 1 || it.Episode != want || it.EpisodeTitle != ep || how != ByMatch {
				t.Errorf("%s: %q is %+v %q %v, want episode %d", name, ep, it, how, err, want)
			}
		}
		if _, ok := c.want["Devious Desires"]; !ok {
			if it, err := id.unlisted(t.Context(), 341780, "Devious Desires"); it != nil || err != nil {
				t.Errorf("%s: found %+v %v", name, it, err)
			}
		}
		if name == "the other way round" {
			it, err := id.Item(t.Context(), Show, 341780, 1, 8)
			if err != nil || it.EpisodeTitle != "" {
				t.Errorf("the eighth got the seventh's name: %q %v", it.EpisodeTitle, err)
			}
			if f, _ := id.FillRuntime(t.Context(), it); f.Name != "" {
				t.Errorf("filled in with the seventh's name: %q", f.Name)
			}
		}
	}
}
