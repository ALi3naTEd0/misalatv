package api

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"testing"

	"github.com/ALi3naTEd0/misalatv/internal/identify"
	"github.com/ALi3naTEd0/misalatv/internal/model"
)

// airDates is fakeCatalog with the air dates of episodes 4 and 5.
type airDates struct {
	fakeCatalog
	four, five string
}

func (c airDates) Season(ctx context.Context, show, season int) ([]identify.Episode, error) {
	eps, err := c.fakeCatalog.Season(ctx, show, season)
	eps = append([]identify.Episode(nil), eps...)
	for i := range eps {
		switch eps[i].Number {
		case 4:
			eps[i].AirDate = c.four
		case 5:
			eps[i].AirDate = c.five
		}
	}
	return eps, err
}

// An episode TMDB lists before it is out is not next to watch.
func TestUpNextWaitsForTheEpisodeToBeOut(t *testing.T) {
	for _, c := range []struct {
		name       string
		four, five func(a *API) string
		shown      bool
	}{
		{"out", in(-9), in(-2), true},
		{"out today", in(-7), in(0), true},
		{"announced", in(-7), in(7), false},
		{"listed without a date", in(-7), undated, false},
		{"a show with no dates", undated, undated, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			a, _, _ := rig(t)
			a.Ident.Catalog = airDates{four: c.four(a), five: c.five(a)}
			if rec := do(a, "POST", "/api/v1/sessions/1/identify", `{"kind":"tv","tmdb":277831,"season":1,"episodes":[4]}`); rec.Code != 200 {
				t.Fatalf("%d %s", rec.Code, rec.Body)
			}
			var up []UpNext
			json.Unmarshal(do(a, "GET", "/api/v1/upnext", "").Body.Bytes(), &up)
			if (len(up) == 1) != c.shown {
				t.Errorf("up next %+v, shown should be %v", up, c.shown)
			}
		})
	}
}

// A planned episode that was dropped stays on TMDB with its old date: it is
// not next when TheTVDB, which has the one watched, does not know it
// (Everybody Hates S1E6).
func TestUpNextSkipsADroppedEpisode(t *testing.T) {
	for _, c := range []struct {
		name    string
		five    int
		knows   []int
		own, up bool
		err     error
	}{
		{"dropped", -30, []int{4}, true, false, nil},
		{"out: both have it", -30, []int{4, 5}, true, true, nil},
		{"out this week: TheTVDB may be late", -3, []int{4}, true, true, nil},
		{"TheTVDB has other numbers, or none", -30, nil, true, true, nil},
		{"TheTVDB does not answer", -30, []int{4}, true, true, errors.New("down")},
		{"a source that copies TMDB says nothing", -30, []int{4}, false, true, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			a, _, _ := rig(t)
			a.Ident.Catalog = airDates{four: in(-37)(a), five: in(c.five)(a)}
			a.Ident.EpisodeRuntimes = []identify.RuntimeSource{{Name: "TheTVDB", Own: c.own,
				Get: func(_ context.Context, it model.Item) (identify.EpisodeFacts, error) {
					if slices.Contains(c.knows, it.Episode) {
						return identify.EpisodeFacts{Runtime: 44, Name: "A name"}, c.err
					}
					return identify.EpisodeFacts{}, c.err
				}}}
			if rec := do(a, "POST", "/api/v1/sessions/1/identify", `{"kind":"tv","tmdb":277831,"season":1,"episodes":[4]}`); rec.Code != 200 {
				t.Fatalf("%d %s", rec.Code, rec.Body)
			}
			var up []UpNext
			json.Unmarshal(do(a, "GET", "/api/v1/upnext", "").Body.Bytes(), &up)
			if (len(up) == 1) != c.up {
				t.Errorf("up next %+v, shown should be %v", up, c.up)
			}
		})
	}
}

func in(days int) func(*API) string {
	return func(a *API) string { return a.now().AddDate(0, 0, days).Format("2006-01-02") }
}

func undated(*API) string { return "" }
